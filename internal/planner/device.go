package planner

import (
	"fmt"
	"sort"
	"time"

	"github.com/mikeyb20/bms-bridge/internal/config"
	"github.com/mikeyb20/bms-bridge/internal/driver"
)

// PollGroup is the set of requests read together at one interval. A device
// has one per distinct interval (its own poll interval plus any group
// override such as 60 s counters).
type PollGroup struct {
	Interval time.Duration
	Points   []*config.Point
	Requests []driver.ReadRequest
}

// ForDevice plans every poll group of a device.
func ForDevice(d *config.Device, lim driver.ReadLimits) ([]PollGroup, error) {
	byInterval := map[time.Duration][]*config.Point{}
	for _, p := range d.Points {
		byInterval[p.Interval] = append(byInterval[p.Interval], p)
	}
	intervals := make([]time.Duration, 0, len(byInterval))
	for iv := range byInterval {
		intervals = append(intervals, iv)
	}
	sort.Slice(intervals, func(i, j int) bool { return intervals[i] < intervals[j] })

	out := make([]PollGroup, 0, len(intervals))
	for _, iv := range intervals {
		pts := byInterval[iv]
		items := make([]Item, len(pts))
		for i, p := range pts {
			items[i] = Item{Table: p.Table, Address: p.Address, Count: p.Width()}
		}
		reqs, err := Plan(items, lim, d.Poll.MaxGap)
		if err != nil {
			return nil, fmt.Errorf("%s: %s poll group: %w", d.Key(), iv, err)
		}
		out = append(out, PollGroup{Interval: iv, Points: pts, Requests: reqs})
	}
	return out, nil
}
