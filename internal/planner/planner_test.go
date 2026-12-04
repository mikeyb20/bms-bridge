package planner

import (
	"math/rand"
	"testing"

	"github.com/mikeyb20/bms-bridge/internal/driver"
)

var modbusLimits = driver.ReadLimits{Bits: 2000, Registers: 125}

func regRange(t driver.Table, from, to int) []Item {
	var out []Item
	for a := from; a <= to; a++ {
		out = append(out, Item{Table: t, Address: uint16(a), Count: 1})
	}
	return out
}

// AC-03: input registers 0–9 and 20–29 leave 10 unmapped addresses between
// them. max_gap 8 → 2 requests; max_gap 10 → 1 request.
func TestAC03MaxGap(t *testing.T) {
	items := append(regRange(driver.Input, 0, 9), regRange(driver.Input, 20, 29)...)
	cases := []struct {
		maxGap int
		want   []driver.ReadRequest
	}{
		{8, []driver.ReadRequest{{Table: driver.Input, Start: 0, Count: 10}, {Table: driver.Input, Start: 20, Count: 10}}},
		{9, []driver.ReadRequest{{Table: driver.Input, Start: 0, Count: 10}, {Table: driver.Input, Start: 20, Count: 10}}},
		{10, []driver.ReadRequest{{Table: driver.Input, Start: 0, Count: 30}}},
	}
	for _, c := range cases {
		got, err := Plan(items, modbusLimits, c.maxGap)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(c.want) {
			t.Fatalf("max_gap %d: %v, want %v", c.maxGap, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("max_gap %d: %v, want %v", c.maxGap, got, c.want)
			}
		}
	}
}

func TestTablesNeverMerge(t *testing.T) {
	items := []Item{
		{driver.Holding, 100, 2}, {driver.Input, 100, 2}, {driver.Coil, 0, 1}, {driver.Discrete, 0, 1},
	}
	got, _ := Plan(items, modbusLimits, 100)
	if len(got) != 4 {
		t.Fatalf("%v", got)
	}
}

func TestOverlapAndDuplicatesShareARequest(t *testing.T) {
	items := []Item{{driver.Holding, 10, 2}, {driver.Holding, 11, 1}, {driver.Holding, 10, 2}, {driver.Holding, 12, 1}}
	got, _ := Plan(items, modbusLimits, 0)
	if len(got) != 1 || got[0] != (driver.ReadRequest{Table: driver.Holding, Start: 10, Count: 3}) {
		t.Fatalf("%v", got)
	}
}

func TestZeroGapNeverReadsUnmapped(t *testing.T) {
	items := []Item{{driver.Input, 0, 1}, {driver.Input, 2, 1}}
	got, _ := Plan(items, modbusLimits, 0)
	if len(got) != 2 {
		t.Fatalf("%v", got)
	}
}

func TestRejectsImpossibleItems(t *testing.T) {
	bad := [][]Item{
		{{driver.Input, 0, 0}},
		{{driver.Input, 65535, 2}},
		{{driver.Input, 0, 2}}, // limit 1 register below
	}
	lim := driver.ReadLimits{Bits: 2000, Registers: 125}
	for i, items := range bad {
		l := lim
		if i == 2 {
			l.Registers = 1
		}
		if _, err := Plan(items, l, 0); err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
	if _, err := Plan(nil, lim, -1); err == nil {
		t.Error("negative max_gap accepted")
	}
}

// AC-04: for any map, no planned request exceeds the driver's limits, every
// item is covered, and no request bridges more than max_gap unmapped
// addresses. Property test over random maps, fixed seeds.
func TestAC04NeverExceedsLimitsProperty(t *testing.T) {
	limits := []driver.ReadLimits{modbusLimits, {Bits: 16, Registers: 4}, {Bits: 1, Registers: 2}}
	for seed := int64(1); seed <= 300; seed++ {
		r := rand.New(rand.NewSource(seed))
		lim := limits[int(seed)%len(limits)]
		maxGap := r.Intn(20)
		var items []Item
		for i := 0; i < 1+r.Intn(300); i++ {
			tbl := driver.Table(1 + r.Intn(4))
			cnt := uint16(1)
			if !tbl.IsBits() && r.Intn(3) == 0 {
				cnt = 2
			}
			addr := uint16(r.Intn(1000))
			if seed%10 == 0 {
				addr = uint16(65534 - r.Intn(50)) // near the top of the address space
			}
			items = append(items, Item{tbl, addr, cnt})
		}
		reqs, err := Plan(items, lim, maxGap)
		if err != nil {
			continue // only items that can never fit return errors; checked above
		}
		for _, q := range reqs {
			if int(q.Count) > lim.For(q.Table) || q.Count == 0 || int(q.Start)+int(q.Count) > 65536 {
				t.Fatalf("seed %d: request %v breaks limits %+v", seed, q, lim)
			}
		}
		// Coverage and gap rule.
		mapped := map[driver.Table]map[int]bool{}
		for _, it := range items {
			if mapped[it.Table] == nil {
				mapped[it.Table] = map[int]bool{}
			}
			for a := int(it.Address); a < it.end(); a++ {
				mapped[it.Table][a] = true
			}
			covered := false
			for _, q := range reqs {
				if q.Table == it.Table && int(q.Start) <= int(it.Address) && it.end() <= int(q.Start)+int(q.Count) {
					covered = true
					break
				}
			}
			if !covered {
				t.Fatalf("seed %d: item %+v not covered by %v", seed, it, reqs)
			}
		}
		for _, q := range reqs {
			run := 0
			for a := int(q.Start); a < int(q.Start)+int(q.Count); a++ {
				if mapped[q.Table][a] {
					run = 0
					continue
				}
				run++
				if run > maxGap {
					t.Fatalf("seed %d: %v bridges %d unmapped addresses, max_gap %d", seed, q, run, maxGap)
				}
			}
		}
	}
}
