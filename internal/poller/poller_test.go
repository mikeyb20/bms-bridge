package poller

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mikeyb20/bms-bridge/internal/clock"
	"github.com/mikeyb20/bms-bridge/internal/config"
	"github.com/mikeyb20/bms-bridge/internal/driver"
	_ "github.com/mikeyb20/bms-bridge/internal/driver/modbus"
	"github.com/mikeyb20/bms-bridge/internal/planner"
	"github.com/mikeyb20/bms-bridge/internal/pointstore"
	"github.com/mikeyb20/bms-bridge/internal/testutil/modbussim"
)

// A cut-down ahu-1 map (same addresses and encoding as configs/demo).
const ahuMap = `schema_version: 2
device:
  id: ahu-1
  site: site-001
  family: ahu
  driver: modbus-tcp
  endpoint: {id: ahu-1, address: "ADDR", max_conns: 1, timeout: 300ms}
  unit_id: 2
  poll: {interval: 50ms, max_gap: 8}
  encoding: {byte_order: big, word_order: big}
  timezone: America/Toronto
points:
  - id: sat
    source: {table: input, address: 100, type: float32}
    units: degC
  - id: filter_dp
    source: {table: input, address: 110, type: int16}
    scale: 0.1
    units: Pa
  - id: freeze_stat
    source: {table: discrete, address: 3, type: bool}
    invert: true
  - id: occ_mode
    source: {table: holding, address: 120, type: uint16}
    states: {0: unoccupied, 1: occupied}
`

func setup(t *testing.T, addr string) (*Poller, *pointstore.MutexStore) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ahu-1.yaml"), []byte(strings.Replace(ahuMap, "ADDR", addr, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	plans := map[*config.Device][]planner.PollGroup{}
	for _, d := range cfg.Devices {
		drv, _ := driver.Lookup(d.Driver)
		g, err := planner.ForDevice(d, drv.Limits())
		if err != nil {
			t.Fatal(err)
		}
		plans[d] = g
	}
	st := pointstore.New()
	p := &Poller{
		Config: cfg, Plans: plans, Store: st, Clock: clock.System{},
		Log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		Jitter: func(time.Duration) time.Duration { return 0 },
	}
	p.Register()
	return p, st
}

func run(t *testing.T, p *Poller) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = p.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
}

// waitFor polls the store until cond holds or 3 s pass.
func waitFor(t *testing.T, st *pointstore.MutexStore, what string, cond func(pointstore.DeviceState) bool) pointstore.DeviceState {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		d, _ := st.Device("site-001/ahu-1")
		if cond(d) {
			return d
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s; device state %+v", what, d)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRegisterStartsStale(t *testing.T) {
	p, st := setup(t, "127.0.0.1:1")
	_ = p
	d, ok := st.Device("site-001/ahu-1")
	if !ok || len(d.Points) != 4 || d.Link != pointstore.LinkConnecting {
		t.Fatalf("%+v", d)
	}
	for _, pt := range d.Points {
		if pt.Quality != pointstore.Stale || pt.Value != nil {
			t.Fatalf("point %s before first poll: %+v", pt.ID, pt)
		}
	}
	if d.Timezone != "America/Toronto" || d.EndpointID != "ahu-1" {
		t.Fatalf("%+v", d)
	}
}

func TestPollDecodesIntoStore(t *testing.T) {
	sim := modbussim.Start(t, 2)
	sim.SetFloat32(100, 21.5)
	sim.SetInput(110, uint16(0xFFFF&-123)) // int16 -123 → -12.3 Pa
	sim.SetDiscrete(3, true)               // NC freeze stat closed → healthy (false after invert)
	sim.SetHolding(120, 1)
	p, st := setup(t, sim.Addr)
	run(t, p)

	d := waitFor(t, st, "first good poll", func(d pointstore.DeviceState) bool { return d.Polls > 0 })
	if d.Link != pointstore.LinkUp || d.LastGoodRead == nil || d.Quality() != pointstore.Good {
		t.Fatalf("device %+v", d)
	}
	want := map[string]any{"sat": 21.5, "filter_dp": -12.3, "freeze_stat": false, "occ_mode": float64(1)}
	for id, w := range want {
		pt, _ := d.Point(id)
		if pt.Quality != pointstore.Good {
			t.Errorf("%s quality %s (%s)", id, pt.Quality, pt.Err)
		}
		switch w := w.(type) {
		case float64:
			got, ok := pt.Value.(float64)
			if !ok || got < w-1e-6 || got > w+1e-6 {
				t.Errorf("%s = %v, want %v", id, pt.Value, w)
			}
		default:
			if pt.Value != w {
				t.Errorf("%s = %v, want %v", id, pt.Value, w)
			}
		}
	}
	if pt, _ := d.Point("occ_mode"); pt.Text == nil || *pt.Text != "occupied" {
		t.Errorf("occ_mode text %v", pt.Text)
	}
	if sim.Writes() != 0 {
		t.Fatalf("bridge sent %d writes", sim.Writes())
	}
}

// A dead endpoint marks every point comm_fail and the link down, but keeps
// the last known value visible.
func TestLinkLossMarksCommFailAndKeepsLastValue(t *testing.T) {
	sim := modbussim.Start(t, 2)
	sim.SetFloat32(100, 18)
	p, st := setup(t, sim.Addr)
	run(t, p)
	waitFor(t, st, "first good poll", func(d pointstore.DeviceState) bool { return d.Link == pointstore.LinkUp })

	sim.SetGatewayDown(true)
	d := waitFor(t, st, "downstream_down", func(d pointstore.DeviceState) bool { return d.Link == pointstore.LinkDownstreamDown })
	sat, _ := d.Point("sat")
	if sat.Quality != pointstore.CommFail || sat.Value != 18.0 {
		t.Fatalf("sat after gateway exception: %+v", sat)
	}

	sim.SetGatewayDown(false)
	waitFor(t, st, "recovery", func(d pointstore.DeviceState) bool {
		s, _ := d.Point("sat")
		return d.Link == pointstore.LinkUp && s.Quality == pointstore.Good
	})
}

func TestEndpointUnreachable(t *testing.T) {
	p, st := setup(t, "127.0.0.1:1") // nothing listens on port 1
	run(t, p)
	d := waitFor(t, st, "link down", func(d pointstore.DeviceState) bool { return d.Link == pointstore.LinkDown })
	if d.PollErrors == 0 || d.LastGoodRead != nil {
		t.Fatalf("%+v", d)
	}
	for _, pt := range d.Points {
		if pt.Quality != pointstore.CommFail || pt.Value != nil {
			t.Fatalf("%s: %+v", pt.ID, pt)
		}
	}
}

func TestJitterWithinInterval(t *testing.T) {
	p := &Poller{}
	for range 1000 {
		if j := p.jitter(time.Second); j < 0 || j >= time.Second {
			t.Fatalf("jitter %v outside [0, 1s)", j)
		}
	}
}
