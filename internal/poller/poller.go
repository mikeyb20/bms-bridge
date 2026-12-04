// Package poller reads every device on its schedule and writes decoded
// values into the PointStore (F-03, F-04).
//
// One goroutine per device poll group. Each starts after a random delay
// within its interval, so many devices don't all hit the network at the
// same instant (A8). Endpoint sessions are shared by the devices behind
// them, which is how max_conns and min_request_gap hold per gateway.
package poller

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/mikeyb20/bms-bridge/internal/clock"
	"github.com/mikeyb20/bms-bridge/internal/config"
	"github.com/mikeyb20/bms-bridge/internal/decode"
	"github.com/mikeyb20/bms-bridge/internal/driver"
	"github.com/mikeyb20/bms-bridge/internal/driver/modbus"
	"github.com/mikeyb20/bms-bridge/internal/planner"
	"github.com/mikeyb20/bms-bridge/internal/pointstore"
)

// Poller owns the sessions and poll loops.
type Poller struct {
	Config *config.Config
	Plans  map[*config.Device][]planner.PollGroup
	Store  pointstore.PointStore
	Clock  clock.Clock
	Log    *slog.Logger
	// Jitter returns the start delay for a loop; nil means uniform random
	// within the interval. Tests set it to zero.
	Jitter func(interval time.Duration) time.Duration

	sessions map[*config.Endpoint]driver.Session
}

// Register puts every device and point into the store (quality stale until
// the first poll), so /status is complete from the first request.
func (p *Poller) Register() {
	for _, d := range p.Config.Devices {
		tz := ""
		if d.Timezone != nil {
			tz = d.Timezone.String()
		}
		st := pointstore.DeviceState{
			Key: d.Key(), Site: d.Site, Family: d.Family, AccessTier: d.AccessTier,
			EndpointID: d.Endpoint.Config.ID, Timezone: tz, Link: pointstore.LinkConnecting,
		}
		for _, pt := range d.Points {
			st.Points = append(st.Points, pointstore.PointValue{
				ID: pt.ID, Units: pt.Units, Subsystem: pt.Subsys, Quality: pointstore.Stale, Err: "not read yet",
			})
		}
		p.Store.Register(st)
	}
}

// Run opens one session per endpoint and polls until ctx ends.
func (p *Poller) Run(ctx context.Context) error {
	p.sessions = map[*config.Endpoint]driver.Session{}
	defer func() {
		for _, s := range p.sessions {
			_ = s.Close()
		}
	}()
	for _, ep := range p.Config.Endpoints {
		drv, ok := driver.Lookup(ep.Driver)
		if !ok {
			return fmt.Errorf("endpoint %s: driver %q not built in", ep.Config.ID, ep.Driver)
		}
		s, err := drv.Open(ctx, ep.Config)
		if err != nil {
			return err
		}
		p.sessions[ep] = s
	}

	var wg sync.WaitGroup
	for _, d := range p.Config.Devices {
		for _, g := range p.Plans[d] {
			wg.Add(1)
			go func(d *config.Device, g planner.PollGroup) {
				defer wg.Done()
				p.loop(ctx, d, g)
			}(d, g)
		}
	}
	wg.Wait()
	return nil
}

func (p *Poller) jitter(iv time.Duration) time.Duration {
	if p.Jitter != nil {
		return p.Jitter(iv)
	}
	return rand.N(iv)
}

func (p *Poller) loop(ctx context.Context, d *config.Device, g planner.PollGroup) {
	idx := index(g)
	sess := p.sessions[d.Endpoint]
	t := time.NewTimer(p.jitter(g.Interval))
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		start := time.Now()
		p.pollOnce(ctx, d, g, idx, sess)
		took := time.Since(start)
		next := g.Interval - took
		if next <= 0 {
			// Overrun: the poll took longer than its interval. Count it and
			// start the next one immediately rather than queueing a backlog.
			p.Store.Update(d.Key(), func(s *pointstore.DeviceState) { s.PollOverruns++ })
			next = 0
		}
		t.Reset(next)
	}
}

// slot locates a point inside a poll group's requests.
type slot struct {
	point  *config.Point
	req    int
	offset int
	pos    int // position in the device's point list
}

func index(g planner.PollGroup) []slot {
	var out []slot
	for _, pt := range g.Points {
		for i, r := range g.Requests {
			if r.Table == pt.Table && pt.Address >= r.Start && int(pt.Address)+int(pt.Width()) <= int(r.Start)+int(r.Count) {
				out = append(out, slot{point: pt, req: i, offset: int(pt.Address - r.Start)})
				break
			}
		}
	}
	return out
}

func (p *Poller) pollOnce(ctx context.Context, d *config.Device, g planner.PollGroup, idx []slot, sess driver.Session) {
	start := time.Now()
	results, err := sess.Read(ctx, d.UnitID, g.Requests)
	if ctx.Err() != nil {
		return // shutting down: don't mark anything
	}
	now := p.Clock.Now()
	took := time.Since(start)

	var ex *modbus.ExceptionError
	gatewayDown := len(results) > 0
	for _, r := range results {
		if !(errors.As(r.Err, &ex) && ex.GatewayPath()) {
			gatewayDown = false
		}
	}

	updates := map[string]pointstore.PointValue{}
	for _, s := range idx {
		pv := pointstore.PointValue{ID: s.point.ID, Units: s.point.Units, Subsystem: s.point.Subsys, UpdatedAt: now}
		switch {
		case s.req >= len(results):
			pv.Quality, pv.Err = pointstore.CommFail, errString(err)
		case results[s.req].Err != nil:
			rerr := results[s.req].Err
			pv.Err = rerr.Error()
			if errors.As(rerr, &ex) && ex.GatewayPath() {
				pv.Quality = pointstore.CommFail
			} else {
				pv.Quality = pointstore.Bad
			}
		default:
			res := results[s.req]
			if s.point.Table.IsBits() {
				bit := res.Bits[s.offset]
				v := decode.Bits(s.point, bit)
				pv.Value, pv.RawBit, pv.Quality = v.Value, &bit, pointstore.Good
			} else {
				raw := append([]uint16(nil), res.Registers[s.offset:s.offset+int(s.point.Width())]...)
				v, derr := decode.Registers(s.point, d.Encoding, raw)
				pv.Raw = raw
				if derr != nil {
					pv.Quality, pv.Err = pointstore.Bad, derr.Error()
				} else {
					pv.Value, pv.Text, pv.Quality = v.Value, v.Text, pointstore.Good
				}
			}
		}
		updates[s.point.ID] = pv
	}

	p.Store.Update(d.Key(), func(st *pointstore.DeviceState) {
		st.Polls++
		st.LastPollTime = took
		switch {
		case err != nil:
			st.PollErrors++
			st.Link = pointstore.LinkDown
		case gatewayDown:
			st.Link = pointstore.LinkDownstreamDown
		default:
			st.Link = pointstore.LinkUp
		}
		anyGood := false
		for i := range st.Points {
			nv, ok := updates[st.Points[i].ID]
			if !ok {
				continue
			}
			if nv.Quality != pointstore.Good && st.Points[i].Value != nil {
				// Keep the last known value so operators can see what it
				// was; the quality says it is no longer current.
				nv.Value, nv.Text = st.Points[i].Value, st.Points[i].Text
			}
			if nv.Quality == pointstore.Good {
				anyGood = true
			}
			st.Points[i] = nv
		}
		if anyGood {
			t := now
			st.LastGoodRead = &t
		}
	})
	if err != nil {
		p.Log.Warn("poll failed", "site", d.Site, "device", d.ID, "interval", g.Interval.String(), "error", err)
	}
}

func errString(err error) string {
	if err == nil {
		return "no result"
	}
	return err.Error()
}
