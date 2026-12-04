// Package driver defines the protocol plugin interfaces (design/02).
//
// A Driver opens one Session per endpoint (host:port), not per device:
// devices behind one gateway share it and are addressed by unit ID. Drivers
// are read-only by construction: Session has no write method, and no driver
// may contain code that builds a write request (NF-01, AC-01).
package driver

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Table is a protocol data table. The names follow Modbus; BACnet (v2) maps
// its object types onto the same read model.
type Table uint8

const (
	Coil     Table = iota + 1 // read/write bits (we only read)
	Discrete                  // read-only bits
	Holding                   // read/write 16-bit registers (we only read)
	Input                     // read-only 16-bit registers
)

func (t Table) String() string {
	switch t {
	case Coil:
		return "coil"
	case Discrete:
		return "discrete"
	case Holding:
		return "holding"
	case Input:
		return "input"
	}
	return fmt.Sprintf("table(%d)", uint8(t))
}

// IsBits reports whether the table holds single bits rather than registers.
func (t Table) IsBits() bool { return t == Coil || t == Discrete }

// ParseTable maps the YAML name to a Table.
func ParseTable(s string) (Table, error) {
	switch s {
	case "coil":
		return Coil, nil
	case "discrete":
		return Discrete, nil
	case "holding":
		return Holding, nil
	case "input":
		return Input, nil
	}
	return 0, fmt.Errorf("unknown table %q", s)
}

// ReadLimits caps one request. Modbus: 2000 bits, 125 registers (Q-07).
type ReadLimits struct {
	Bits      int
	Registers int
}

// For returns the limit that applies to table t.
func (l ReadLimits) For(t Table) int {
	if t.IsBits() {
		return l.Bits
	}
	return l.Registers
}

// UnitID addresses one device behind an endpoint (Modbus unit identifier).
type UnitID uint8

// ReadRequest is one contiguous read, built by the read planner.
type ReadRequest struct {
	Table Table
	Start uint16
	Count uint16 // bits for coil/discrete, registers for holding/input
}

func (r ReadRequest) String() string {
	return fmt.Sprintf("%s[%d..%d]", r.Table, r.Start, int(r.Start)+int(r.Count)-1)
}

// RawResult is the answer to one ReadRequest. Exactly one of Bits or
// Registers is set when Err is nil. Err holds a per-request failure such as a
// protocol exception; a broken link is returned by Read itself.
type RawResult struct {
	Req       ReadRequest
	Bits      []bool
	Registers []uint16
	Err       error
	At        time.Time
}

// LinkState is the health of one endpoint session.
type LinkState string

const (
	LinkUnknown LinkState = "unknown" // never connected yet
	LinkUp      LinkState = "up"
	LinkDown    LinkState = "down"
)

// LinkHealth is a snapshot of an endpoint session's counters.
type LinkHealth struct {
	State      LinkState
	LastGood   time.Time
	LastError  string
	Requests   uint64
	Errors     uint64 // transport errors (dial, I/O, timeout, framing)
	Timeouts   uint64
	Exceptions uint64 // protocol exception responses
	Reconnects uint64
}

// EndpointConfig is one gateway or controller address.
type EndpointConfig struct {
	ID            string
	Address       string // host:port
	MaxConns      int    // default 1; many gateways allow only a few
	MinRequestGap time.Duration
	Timeout       time.Duration
}

// Session talks to one endpoint.
type Session interface {
	// Read executes requests already built by the read planner. It returns
	// one RawResult per request in order. A non-nil error means the link
	// failed; results gathered before the failure are still returned.
	Read(ctx context.Context, unit UnitID, reqs []ReadRequest) ([]RawResult, error)
	Health() LinkHealth
	Close() error
	// No write method. Writes are not compiled into any driver (NF-01).
}

// Driver is a protocol plugin.
type Driver interface {
	Name() string // matches YAML device.driver
	Limits() ReadLimits
	Open(ctx context.Context, ep EndpointConfig) (Session, error)
}

var (
	regMu    sync.RWMutex
	registry = map[string]Driver{}
)

// Register adds a driver at init time (compile-time plugin registry).
func Register(d Driver) {
	regMu.Lock()
	defer regMu.Unlock()
	if _, dup := registry[d.Name()]; dup {
		panic("driver: duplicate registration of " + d.Name())
	}
	registry[d.Name()] = d
}

// Lookup returns the driver registered under name.
func Lookup(name string) (Driver, bool) {
	regMu.RLock()
	defer regMu.RUnlock()
	d, ok := registry[name]
	return d, ok
}

// Names lists registered drivers, sorted.
func Names() []string {
	regMu.RLock()
	defer regMu.RUnlock()
	out := make([]string, 0, len(registry))
	for n := range registry {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
