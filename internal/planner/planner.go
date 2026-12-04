// Package planner turns a device's point addresses into as few read
// requests as the device allows (design/02, F-02).
//
// Points are grouped by table, sorted by address, and merged into one
// request while (a) the request stays within the driver's Limits() and
// (b) the run of unmapped addresses between two points is at most max_gap.
// Rule (b) exists because many devices answer exception 02 (illegal data
// address) when a read spans addresses they don't implement (review A4).
// max_gap 0 never reads an unmapped address.
package planner

import (
	"fmt"
	"sort"

	"github.com/mikeyb20/bms-bridge/internal/driver"
)

// Item is one point's footprint: Count registers (1 for 16-bit, 2 for
// 32-bit) or 1 bit.
type Item struct {
	Table   driver.Table
	Address uint16
	Count   uint16
}

func (it Item) end() int { return int(it.Address) + int(it.Count) } // exclusive

// Plan returns read requests covering every item, ordered by table then
// address. Overlapping or duplicate items share a request.
func Plan(items []Item, lim driver.ReadLimits, maxGap int) ([]driver.ReadRequest, error) {
	if maxGap < 0 {
		return nil, fmt.Errorf("planner: max_gap %d < 0", maxGap)
	}
	sorted := append([]Item(nil), items...)
	sort.Slice(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.Table != b.Table {
			return a.Table < b.Table
		}
		if a.Address != b.Address {
			return a.Address < b.Address
		}
		return a.Count > b.Count
	})

	var out []driver.ReadRequest
	var cur *driver.ReadRequest
	var curEnd int
	for _, it := range sorted {
		limit := lim.For(it.Table)
		if it.Count == 0 {
			return nil, fmt.Errorf("planner: %s address %d has zero width", it.Table, it.Address)
		}
		if int(it.Count) > limit {
			return nil, fmt.Errorf("planner: %s address %d needs %d, driver limit is %d", it.Table, it.Address, it.Count, limit)
		}
		if it.end() > 65536 {
			return nil, fmt.Errorf("planner: %s address %d width %d runs past 65535", it.Table, it.Address, it.Count)
		}
		if cur != nil && cur.Table == it.Table {
			gap := int(it.Address) - curEnd // unmapped addresses in between; <= 0 means overlap
			newEnd := max(curEnd, it.end())
			if gap <= maxGap && newEnd-int(cur.Start) <= limit {
				curEnd = newEnd
				cur.Count = uint16(curEnd - int(cur.Start))
				continue
			}
		}
		out = append(out, driver.ReadRequest{Table: it.Table, Start: it.Address, Count: it.Count})
		cur = &out[len(out)-1]
		curEnd = it.end()
	}
	return out, nil
}

// Largest returns the biggest request in reqs (0 if none).
func Largest(reqs []driver.ReadRequest) int {
	n := 0
	for _, r := range reqs {
		n = max(n, int(r.Count))
	}
	return n
}
