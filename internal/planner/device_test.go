package planner

import (
	"testing"
	"time"

	"github.com/mikeyb20/bms-bridge/internal/config"
	"github.com/mikeyb20/bms-bridge/internal/driver"
	_ "github.com/mikeyb20/bms-bridge/internal/driver/modbus"
)

func TestForDeviceDemoMaps(t *testing.T) {
	cfg, err := config.Load("../../configs/demo")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		// ahu-1: input 100-101 + 110 (gap 8 → merged), holding 100-101, coil 0, discrete 0 + 3 (gap 2 → merged)
		"site-001/ahu-1": 4,
		// elevator-1: input 0-5 and 10-17 (gap 4 → merged), discrete 0-3
		"site-001/elevator-1": 2,
	}
	for _, d := range cfg.Devices {
		groups, err := ForDevice(d, modbusLimits)
		if err != nil {
			t.Fatal(err)
		}
		if len(groups) != 1 || groups[0].Interval != d.Poll.Interval {
			t.Fatalf("%s: groups %+v", d.Key(), groups)
		}
		if got := len(groups[0].Requests); got != want[d.Key()] {
			t.Fatalf("%s: %d requests %v, want %d", d.Key(), got, groups[0].Requests, want[d.Key()])
		}
	}
}

func TestForDeviceSplitsGroups(t *testing.T) {
	d := &config.Device{Site: "s", ID: "d", Poll: config.Poll{Interval: 5 * time.Second, MaxGap: 100}, Points: []*config.Point{
		{ID: "a", Table: driver.Input, Address: 0, Type: "uint16", Interval: 5 * time.Second},
		{ID: "b", Table: driver.Input, Address: 2, Type: "uint32", Interval: time.Minute},
	}}
	groups, err := ForDevice(d, modbusLimits)
	if err != nil || len(groups) != 2 || groups[1].Requests[0].Count != 2 {
		t.Fatalf("groups %+v err %v", groups, err)
	}
}
