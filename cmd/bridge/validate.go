package main

import (
	"fmt"
	"io"
	"time"

	"github.com/mikeyb20/bms-bridge/internal/config"
	"github.com/mikeyb20/bms-bridge/internal/driver"
	"github.com/mikeyb20/bms-bridge/internal/planner"
)

// loadAndPlan is shared by `validate` and `run`: the same loader and the
// same planner, so a passing validate means the bridge will start with
// exactly this read plan (design/15 S9). It never opens a socket.
func loadAndPlan(dir string) (*config.Config, map[*config.Device][]planner.PollGroup, error) {
	cfg, err := config.Load(dir)
	if err != nil {
		return nil, nil, err
	}
	plans := map[*config.Device][]planner.PollGroup{}
	var errs config.Errors
	for _, d := range cfg.Devices {
		drv, _ := driver.Lookup(d.Driver) // config.Load already checked it exists
		groups, err := planner.ForDevice(d, drv.Limits())
		if err != nil {
			errs = append(errs, &config.FieldError{File: d.File, Path: "/points", Msg: err.Error()})
			continue
		}
		plans[d] = groups
	}
	if len(errs) > 0 {
		return nil, nil, errs
	}
	return cfg, plans, nil
}

// printPlan writes the per-endpoint read plan a technician checks before
// going live: devices, points, requests per poll, the largest request, and
// the time the requests take at min_request_gap.
func printPlan(w io.Writer, cfg *config.Config, plans map[*config.Device][]planner.PollGroup) {
	points := 0
	for _, d := range cfg.Devices {
		points += len(d.Points)
	}
	fmt.Fprintf(w, "config %s: %d files, %d devices, %d points, %d endpoints\n", cfg.Dir, len(cfg.Files), len(cfg.Devices), points, len(cfg.Endpoints))
	fmt.Fprintf(w, "config hash %s\n", cfg.Hash)
	for _, ep := range cfg.Endpoints {
		c := ep.Config
		fmt.Fprintf(w, "\nendpoint %s/%s  %s  max_conns=%d min_request_gap=%s timeout=%s\n",
			ep.Site, c.ID, c.Address, c.MaxConns, c.MinRequestGap, c.Timeout)
		total, largest := 0, 0
		var fastest time.Duration
		for _, d := range ep.Devices {
			fmt.Fprintf(w, "  device %s  unit %d  %s/%s  %d points\n", d.Key(), d.UnitID, d.Family, d.Driver, len(d.Points))
			for _, g := range plans[d] {
				l := planner.Largest(g.Requests)
				fmt.Fprintf(w, "    every %-6s %2d points  %2d requests  largest %d\n", g.Interval, len(g.Points), len(g.Requests), l)
				for _, r := range g.Requests {
					fmt.Fprintf(w, "      %s\n", r)
				}
				total += len(g.Requests)
				largest = max(largest, l)
				if fastest == 0 || g.Interval < fastest {
					fastest = g.Interval
				}
			}
		}
		est := time.Duration(max(total-1, 0)) * c.MinRequestGap
		fmt.Fprintf(w, "  requests per poll %d, largest request %d, paced time >= %s\n", total, largest, est)
		if fastest > 0 && est >= fastest {
			fmt.Fprintf(w, "  WARN: pacing alone takes %s, longer than the %s poll interval: polls will overrun\n", est, fastest)
		}
	}
}
