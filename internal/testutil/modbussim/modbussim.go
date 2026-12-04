// Package modbussim is a tiny in-process Modbus TCP server for tests, built
// on the simonvetter/modbus reference server (ADR 0002: test-only peer).
// Never import it from non-test code; cmd/bridge/deps_test.go checks that.
package modbussim

import (
	"math"
	"sync"
	"testing"
	"time"

	mbref "github.com/simonvetter/modbus"

	"github.com/mikeyb20/bms-bridge/internal/testutil"
)

// Sim serves whatever values a test sets. Unset addresses read as 0.
// Writes are refused and counted.
type Sim struct {
	Addr string

	mu       sync.Mutex
	unit     uint8
	coils    map[uint16]bool
	discrete map[uint16]bool
	holding  map[uint16]uint16
	input    map[uint16]uint16
	writes   int
	// GatewayDown makes every request answer exception 0x0B, as a gateway
	// does when the controller behind it is silent.
	gatewayDown bool
}

// Start runs a sim for unit on a free loopback port until the test ends.
func Start(t *testing.T, unit uint8) *Sim {
	t.Helper()
	s := &Sim{
		Addr: testutil.FreeAddr(t), unit: unit,
		coils: map[uint16]bool{}, discrete: map[uint16]bool{},
		holding: map[uint16]uint16{}, input: map[uint16]uint16{},
	}
	srv, err := mbref.NewServer(&mbref.ServerConfiguration{URL: "tcp://" + s.Addr, MaxClients: 10, Timeout: 30 * time.Second}, s)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Stop() })
	return s
}

// SetFloat32 stores v at input register addr as ABCD (big-endian words).
func (s *Sim) SetFloat32(addr uint16, v float32) {
	b := math.Float32bits(v)
	s.SetInput(addr, uint16(b>>16), uint16(b))
}

// SetInput stores consecutive input registers from addr.
func (s *Sim) SetInput(addr uint16, regs ...uint16) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, r := range regs {
		s.input[addr+uint16(i)] = r
	}
}

// SetHolding stores consecutive holding registers from addr.
func (s *Sim) SetHolding(addr uint16, regs ...uint16) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, r := range regs {
		s.holding[addr+uint16(i)] = r
	}
}

// SetDiscrete sets one discrete input.
func (s *Sim) SetDiscrete(addr uint16, v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.discrete[addr] = v
}

// SetGatewayDown switches exception-0x0B mode on or off.
func (s *Sim) SetGatewayDown(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gatewayDown = v
}

// Writes is how many write requests the sim has refused.
func (s *Sim) Writes() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writes
}

func (s *Sim) check(unit uint8) error {
	if s.gatewayDown {
		return mbref.ErrGWTargetFailedToRespond
	}
	if unit != s.unit {
		return mbref.ErrGWTargetFailedToRespond
	}
	return nil
}

func (s *Sim) HandleCoils(r *mbref.CoilsRequest) ([]bool, error) {
	return s.bits(r.UnitId, r.IsWrite, r.Addr, r.Quantity, s.coils)
}

func (s *Sim) HandleDiscreteInputs(r *mbref.DiscreteInputsRequest) ([]bool, error) {
	return s.bits(r.UnitId, false, r.Addr, r.Quantity, s.discrete)
}

func (s *Sim) HandleHoldingRegisters(r *mbref.HoldingRegistersRequest) ([]uint16, error) {
	return s.regs(r.UnitId, r.IsWrite, r.Addr, r.Quantity, s.holding)
}

func (s *Sim) HandleInputRegisters(r *mbref.InputRegistersRequest) ([]uint16, error) {
	return s.regs(r.UnitId, false, r.Addr, r.Quantity, s.input)
}

func (s *Sim) bits(unit uint8, write bool, addr, qty uint16, m map[uint16]bool) ([]bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if write {
		s.writes++
		return nil, mbref.ErrIllegalFunction
	}
	if err := s.check(unit); err != nil {
		return nil, err
	}
	out := make([]bool, qty)
	for i := range out {
		out[i] = m[addr+uint16(i)]
	}
	return out, nil
}

func (s *Sim) regs(unit uint8, write bool, addr, qty uint16, m map[uint16]uint16) ([]uint16, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if write {
		s.writes++
		return nil, mbref.ErrIllegalFunction
	}
	if err := s.check(unit); err != nil {
		return nil, err
	}
	out := make([]uint16, qty)
	for i := range out {
		out[i] = m[addr+uint16(i)]
	}
	return out, nil
}
