// Package modbus is a read-only Modbus TCP client (ADR 0002).
//
// One session per endpoint (host:port). Devices behind a gateway share the
// session and are told apart by unit ID. The session keeps at most MaxConns
// TCP connections open, waits MinRequestGap between requests (slow gateways
// drop requests that arrive back to back), and gives every request Timeout.
package modbus

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mikeyb20/bms-bridge/internal/driver"
)

// Name is the YAML device.driver value.
const Name = "modbus-tcp"

// DefaultTimeout applies when the endpoint sets none [ASSUMED].
const DefaultTimeout = time.Second

func init() { driver.Register(Driver{}) }

// Driver implements driver.Driver for Modbus TCP.
type Driver struct {
	// Dial is used to open connections; nil means net.Dialer. Tests inject it.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
}

func (Driver) Name() string { return Name }

func (Driver) Limits() driver.ReadLimits {
	return driver.ReadLimits{Bits: MaxBits, Registers: MaxRegisters}
}

// Open returns a session. It does not connect: the first Read does, so a
// device that is down at start-up shows as comm loss, not a start failure.
func (d Driver) Open(_ context.Context, ep driver.EndpointConfig) (driver.Session, error) {
	if _, _, err := net.SplitHostPort(ep.Address); err != nil {
		return nil, fmt.Errorf("modbus: endpoint %q address %q: %w", ep.ID, ep.Address, err)
	}
	if ep.MaxConns < 1 {
		ep.MaxConns = 1
	}
	if ep.Timeout <= 0 {
		ep.Timeout = DefaultTimeout
	}
	dial := d.Dial
	if dial == nil {
		var nd net.Dialer
		dial = nd.DialContext
	}
	s := &session{cfg: ep, dial: dial, slots: make(chan *conn, ep.MaxConns)}
	for i := 0; i < ep.MaxConns; i++ {
		s.slots <- &conn{}
	}
	s.health.State = driver.LinkUnknown
	return s, nil
}

type conn struct {
	nc     net.Conn
	dialed bool // has ever been connected (for the reconnect counter)
}

type session struct {
	cfg   driver.EndpointConfig
	dial  func(ctx context.Context, network, addr string) (net.Conn, error)
	slots chan *conn // one token per allowed connection (max_conns)

	tid    atomic.Uint32
	closed atomic.Bool

	paceMu   sync.Mutex
	nextSend time.Time

	mu     sync.Mutex
	health driver.LinkHealth
}

var errClosed = errors.New("modbus: session closed")

func (s *session) Read(ctx context.Context, unit driver.UnitID, reqs []driver.ReadRequest) ([]driver.RawResult, error) {
	if s.closed.Load() {
		return nil, errClosed
	}
	var c *conn
	select {
	case c = <-s.slots:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { s.slots <- c }()

	out := make([]driver.RawResult, 0, len(reqs))
	for _, r := range reqs {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if s.closed.Load() {
			return out, errClosed
		}
		res, err := s.do(ctx, c, unit, r)
		if err != nil {
			// Transport or framing failure: this connection can't be trusted
			// (a late reply could be read as the next answer). Drop it.
			s.drop(c)
			s.recordError(err)
			return out, fmt.Errorf("modbus %s (%s) unit %d %v: %w", s.cfg.ID, s.cfg.Address, unit, r, err)
		}
		out = append(out, res)
	}
	return out, nil
}

func (s *session) do(ctx context.Context, c *conn, unit driver.UnitID, r driver.ReadRequest) (driver.RawResult, error) {
	res := driver.RawResult{Req: r}
	tid := uint16(s.tid.Add(1))
	adu, err := encodeRequest(tid, unit, r)
	if err != nil {
		return res, err
	}
	if c.nc == nil {
		if err := s.connect(ctx, c); err != nil {
			return res, err
		}
	}
	if err := s.pace(ctx); err != nil {
		return res, err
	}

	deadline := time.Now().Add(s.cfg.Timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = c.nc.SetDeadline(deadline)
	s.count(func(h *driver.LinkHealth) { h.Requests++ })

	if _, err := c.nc.Write(adu); err != nil {
		return res, err
	}
	var hb [mbapLen]byte
	if _, err := io.ReadFull(c.nc, hb[:]); err != nil {
		return res, err
	}
	h, err := decodeHeader(hb[:])
	if err != nil {
		return res, err
	}
	pdu := make([]byte, int(h.length)-1)
	if _, err := io.ReadFull(c.nc, pdu); err != nil {
		return res, err
	}
	if h.tid != tid {
		return res, &FrameError{fmt.Sprintf("transaction id %d, want %d", h.tid, tid)}
	}
	if h.unit != byte(unit) {
		return res, &FrameError{fmt.Sprintf("unit id %d, want %d", h.unit, unit)}
	}
	res.At = time.Now()
	res.Bits, res.Registers, res.Err = decodePDU(pdu, r)
	var fe *FrameError
	if errors.As(res.Err, &fe) {
		return res, res.Err
	}
	s.recordGood(res.Err)
	return res, nil
}

func (s *session) connect(ctx context.Context, c *conn) error {
	dctx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer cancel()
	nc, err := s.dial(dctx, "tcp", s.cfg.Address)
	if err != nil {
		return err
	}
	if c.dialed {
		s.count(func(h *driver.LinkHealth) { h.Reconnects++ })
	}
	c.nc, c.dialed = nc, true
	return nil
}

// pace enforces min_request_gap across all connections of the endpoint.
func (s *session) pace(ctx context.Context) error {
	if s.cfg.MinRequestGap <= 0 {
		return nil
	}
	s.paceMu.Lock()
	now := time.Now()
	at := s.nextSend
	if at.Before(now) {
		at = now
	}
	s.nextSend = at.Add(s.cfg.MinRequestGap)
	s.paceMu.Unlock()

	if wait := time.Until(at); wait > 0 {
		t := time.NewTimer(wait)
		defer t.Stop()
		select {
		case <-t.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (s *session) drop(c *conn) {
	if c.nc != nil {
		_ = c.nc.Close()
		c.nc = nil
	}
}

func (s *session) count(f func(*driver.LinkHealth)) {
	s.mu.Lock()
	f(&s.health)
	s.mu.Unlock()
}

func (s *session) recordGood(reqErr error) {
	s.count(func(h *driver.LinkHealth) {
		h.State = driver.LinkUp
		h.LastGood = time.Now()
		if reqErr != nil {
			h.Exceptions++
		}
	})
}

func (s *session) recordError(err error) {
	var ne net.Error
	timeout := errors.As(err, &ne) && ne.Timeout()
	s.count(func(h *driver.LinkHealth) {
		h.State = driver.LinkDown
		h.Errors++
		if timeout {
			h.Timeouts++
		}
		h.LastError = err.Error()
	})
}

func (s *session) Health() driver.LinkHealth {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.health
}

// Close stops new reads, waits for reads in flight (each bounded by
// Timeout) and closes every connection.
func (s *session) Close() error {
	if s.closed.Swap(true) {
		return nil
	}
	for i := 0; i < cap(s.slots); i++ {
		c := <-s.slots
		s.drop(c)
		defer func(c *conn) { s.slots <- c }(c)
	}
	return nil
}
