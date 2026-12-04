package modbus

import (
	"context"
	"encoding/binary"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mbref "github.com/simonvetter/modbus" // test-only reference peer (ADR 0002)

	"github.com/mikeyb20/bms-bridge/internal/driver"
	"github.com/mikeyb20/bms-bridge/internal/testutil"
)

// refHandler serves fixed data from the reference server: register i holds
// 1000+i, coil i is on when i%3==0, discrete i is on when i%2==1. Address
// 500 and up answer "illegal data address"; unit 9 answers "gateway target
// failed to respond".
type refHandler struct{ writes atomic.Int32 }

func (h *refHandler) check(unit uint8, addr, qty uint16) error {
	if unit == 9 {
		return mbref.ErrGWTargetFailedToRespond
	}
	if int(addr)+int(qty) > 500 {
		return mbref.ErrIllegalDataAddress
	}
	return nil
}

func (h *refHandler) HandleCoils(r *mbref.CoilsRequest) ([]bool, error) {
	if r.IsWrite {
		h.writes.Add(1)
		return nil, mbref.ErrIllegalFunction
	}
	if err := h.check(r.UnitId, r.Addr, r.Quantity); err != nil {
		return nil, err
	}
	out := make([]bool, r.Quantity)
	for i := range out {
		out[i] = (int(r.Addr)+i)%3 == 0
	}
	return out, nil
}

func (h *refHandler) HandleDiscreteInputs(r *mbref.DiscreteInputsRequest) ([]bool, error) {
	if err := h.check(r.UnitId, r.Addr, r.Quantity); err != nil {
		return nil, err
	}
	out := make([]bool, r.Quantity)
	for i := range out {
		out[i] = (int(r.Addr)+i)%2 == 1
	}
	return out, nil
}

func regs(addr, qty uint16) []uint16 {
	out := make([]uint16, qty)
	for i := range out {
		out[i] = 1000 + addr + uint16(i)
	}
	return out
}

func (h *refHandler) HandleHoldingRegisters(r *mbref.HoldingRegistersRequest) ([]uint16, error) {
	if r.IsWrite {
		h.writes.Add(1)
		return nil, mbref.ErrIllegalFunction
	}
	if err := h.check(r.UnitId, r.Addr, r.Quantity); err != nil {
		return nil, err
	}
	return regs(r.Addr, r.Quantity), nil
}

func (h *refHandler) HandleInputRegisters(r *mbref.InputRegistersRequest) ([]uint16, error) {
	if err := h.check(r.UnitId, r.Addr, r.Quantity); err != nil {
		return nil, err
	}
	return regs(r.Addr, r.Quantity), nil
}

// wireLog records every request frame the client sends and tracks how many
// connections are open at once.
type wireLog struct {
	mu      sync.Mutex
	frames  [][]byte
	open    int
	maxOpen int
}

type loggedConn struct {
	net.Conn
	log  *wireLog
	once sync.Once
}

func (c *loggedConn) Write(p []byte) (int, error) {
	c.log.mu.Lock()
	c.log.frames = append(c.log.frames, append([]byte(nil), p...))
	c.log.mu.Unlock()
	return c.Conn.Write(p)
}

func (c *loggedConn) Close() error {
	c.once.Do(func() {
		c.log.mu.Lock()
		c.log.open--
		c.log.mu.Unlock()
	})
	return c.Conn.Close()
}

func (l *wireLog) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	var d net.Dialer
	nc, err := d.DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	l.open++
	if l.open > l.maxOpen {
		l.maxOpen = l.open
	}
	l.mu.Unlock()
	return &loggedConn{Conn: nc, log: l}, nil
}

func startRef(t *testing.T) (addr string, h *refHandler) {
	t.Helper()
	addr = testutil.FreeAddr(t)
	h = &refHandler{}
	srv, err := mbref.NewServer(&mbref.ServerConfiguration{URL: "tcp://" + addr, MaxClients: 10, Timeout: 30 * time.Second}, h)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Stop() })
	return addr, h
}

func openSession(t *testing.T, ep driver.EndpointConfig, log *wireLog) driver.Session {
	t.Helper()
	d := Driver{}
	if log != nil {
		d.Dial = log.dial
	}
	s, err := d.Open(context.Background(), ep)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// Every frame the client ever sent must carry a read function code (AC-01,
// D-34: never 05, 06, 15, 16, 22, 23).
func assertOnlyReadFrames(t *testing.T, log *wireLog) {
	t.Helper()
	log.mu.Lock()
	defer log.mu.Unlock()
	if len(log.frames) == 0 {
		t.Fatal("no frames recorded")
	}
	for _, f := range log.frames {
		if len(f) < 8 || f[7] < 0x01 || f[7] > 0x04 {
			t.Fatalf("client sent a non-read frame: % x", f)
		}
	}
}

func TestReadAllTablesAgainstReferenceServer(t *testing.T) {
	addr, h := startRef(t)
	log := &wireLog{}
	s := openSession(t, driver.EndpointConfig{ID: "ep", Address: addr}, log)

	reqs := []driver.ReadRequest{
		{Table: driver.Coil, Start: 0, Count: 19},       // spans 3 bytes, odd bit count
		{Table: driver.Discrete, Start: 7, Count: 2000}, // spec max bits, but past address 500: exception
		{Table: driver.Discrete, Start: 7, Count: 9},
		{Table: driver.Holding, Start: 100, Count: 125},
		{Table: driver.Input, Start: 10, Count: 4},
	}
	res, err := s.Read(context.Background(), 2, reqs)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != len(reqs) {
		t.Fatalf("%d results for %d requests", len(res), len(reqs))
	}
	for i, b := range res[0].Bits {
		if b != (i%3 == 0) {
			t.Fatalf("coil %d = %v", i, b)
		}
	}
	var ex *ExceptionError
	if !errors.As(res[1].Err, &ex) || ex.Code != 0x02 {
		t.Fatalf("want illegal data address, got %v", res[1].Err)
	}
	for i, b := range res[2].Bits {
		if b != ((7+i)%2 == 1) {
			t.Fatalf("discrete %d = %v", 7+i, b)
		}
	}
	if len(res[3].Registers) != 125 || res[3].Registers[0] != 1100 || res[3].Registers[124] != 1224 {
		t.Fatalf("holding: %v", res[3].Registers)
	}
	if got := res[4].Registers; len(got) != 4 || got[0] != 1010 || got[3] != 1013 {
		t.Fatalf("input: %v", got)
	}
	hl := s.Health()
	if hl.State != driver.LinkUp || hl.Exceptions != 1 || hl.Errors != 0 || hl.Requests != 5 {
		t.Fatalf("health %+v", hl)
	}
	if h.writes.Load() != 0 {
		t.Fatal("reference server saw a write")
	}
	assertOnlyReadFrames(t, log)
}

func TestGatewayPathException(t *testing.T) {
	addr, _ := startRef(t)
	s := openSession(t, driver.EndpointConfig{ID: "gw", Address: addr}, nil)
	res, err := s.Read(context.Background(), 9, []driver.ReadRequest{{Table: driver.Input, Start: 0, Count: 1}})
	if err != nil {
		t.Fatal(err)
	}
	var ex *ExceptionError
	if !errors.As(res[0].Err, &ex) || !ex.GatewayPath() {
		t.Fatalf("want gateway-path exception, got %v", res[0].Err)
	}
	// The gateway itself answered, so the endpoint link is up.
	if s.Health().State != driver.LinkUp {
		t.Fatalf("health %+v", s.Health())
	}
}

// AC-02 (bridge side): two devices on one endpoint with max_conns 1 never
// open more than one TCP connection, even when they poll at the same time.
func TestMaxConnsOneSharedByTwoUnits(t *testing.T) {
	addr, _ := startRef(t)
	log := &wireLog{}
	s := openSession(t, driver.EndpointConfig{ID: "gw", Address: addr, MaxConns: 1}, log)

	var wg sync.WaitGroup
	for unit := 1; unit <= 2; unit++ {
		wg.Add(1)
		go func(u driver.UnitID) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				if _, err := s.Read(context.Background(), u, []driver.ReadRequest{{Table: driver.Input, Start: 0, Count: 2}}); err != nil {
					t.Error(err)
					return
				}
			}
		}(driver.UnitID(unit))
	}
	wg.Wait()
	if log.maxOpen != 1 {
		t.Fatalf("max concurrent connections %d, want 1", log.maxOpen)
	}
}

func TestMaxConnsTwoAllowsTwo(t *testing.T) {
	addr, _ := startRef(t)
	log := &wireLog{}
	s := openSession(t, driver.EndpointConfig{ID: "gw", Address: addr, MaxConns: 2, MinRequestGap: 5 * time.Millisecond}, log)
	var wg sync.WaitGroup
	for u := 1; u <= 4; u++ {
		wg.Add(1)
		go func(u driver.UnitID) {
			defer wg.Done()
			for i := 0; i < 5; i++ {
				if _, err := s.Read(context.Background(), u, []driver.ReadRequest{{Table: driver.Input, Start: 0, Count: 1}}); err != nil {
					t.Error(err)
				}
			}
		}(driver.UnitID(u))
	}
	wg.Wait()
	if log.maxOpen > 2 {
		t.Fatalf("max concurrent connections %d, want <= 2", log.maxOpen)
	}
}

func TestMinRequestGap(t *testing.T) {
	addr, _ := startRef(t)
	s := openSession(t, driver.EndpointConfig{ID: "gw", Address: addr, MinRequestGap: 25 * time.Millisecond}, nil)
	reqs := make([]driver.ReadRequest, 5)
	for i := range reqs {
		reqs[i] = driver.ReadRequest{Table: driver.Input, Start: uint16(i), Count: 1}
	}
	start := time.Now()
	if _, err := s.Read(context.Background(), 1, reqs); err != nil {
		t.Fatal(err)
	}
	// 5 requests, 4 gaps of 25 ms between them.
	if el := time.Since(start); el < 100*time.Millisecond {
		t.Fatalf("5 requests took %v, want >= 100ms", el)
	}
}

// silentServer accepts connections and reads requests but never answers.
func silentServer(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(io.Discard, c); c.Close() }()
		}
	}()
	return ln.Addr().String()
}

func TestTimeoutMarksLinkDownAndReconnects(t *testing.T) {
	addr := silentServer(t)
	s := openSession(t, driver.EndpointConfig{ID: "dead", Address: addr, Timeout: 50 * time.Millisecond}, nil)
	req := []driver.ReadRequest{{Table: driver.Input, Start: 0, Count: 1}}
	for i := 0; i < 2; i++ {
		_, err := s.Read(context.Background(), 1, req)
		var ne net.Error
		if !errors.As(err, &ne) || !ne.Timeout() {
			t.Fatalf("read %d: want timeout, got %v", i, err)
		}
	}
	h := s.Health()
	if h.State != driver.LinkDown || h.Timeouts != 2 || h.Errors != 2 || h.Reconnects != 1 {
		t.Fatalf("health %+v", h)
	}
}

func TestConnectionRefused(t *testing.T) {
	addr := testutil.FreeAddr(t) // nothing listens
	s := openSession(t, driver.EndpointConfig{ID: "x", Address: addr, Timeout: 200 * time.Millisecond}, nil)
	if _, err := s.Read(context.Background(), 1, []driver.ReadRequest{{Table: driver.Coil, Start: 0, Count: 1}}); err == nil {
		t.Fatal("want error")
	}
	if s.Health().State != driver.LinkDown {
		t.Fatalf("health %+v", s.Health())
	}
}

// fakeServer answers each request with reply(request ADU).
func fakeServer(t *testing.T, reply func(req []byte) []byte) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				buf := make([]byte, 12)
				for {
					if _, err := io.ReadFull(c, buf); err != nil {
						return
					}
					if _, err := c.Write(reply(buf)); err != nil {
						return
					}
				}
			}()
		}
	}()
	return ln.Addr().String()
}

func okReply(req []byte) []byte {
	b := make([]byte, 0, 11)
	b = append(b, req[0], req[1], 0, 0, 0, 5, req[6], req[7], 2, 0x12, 0x34)
	return b
}

func TestFramingErrorsDropTheConnection(t *testing.T) {
	cases := map[string]func([]byte) []byte{
		"wrong transaction id": func(req []byte) []byte {
			b := okReply(req)
			binary.BigEndian.PutUint16(b, binary.BigEndian.Uint16(req)+7)
			return b
		},
		"wrong unit":        func(req []byte) []byte { b := okReply(req); b[6]++; return b },
		"wrong protocol id": func(req []byte) []byte { b := okReply(req); b[3] = 1; return b },
		"wrong function":    func(req []byte) []byte { b := okReply(req); b[7] = 0x03; return b },
		"short byte count": func(req []byte) []byte {
			return []byte{req[0], req[1], 0, 0, 0, 4, req[6], req[7], 1, 0x12}
		},
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			addr := fakeServer(t, reply)
			s := openSession(t, driver.EndpointConfig{ID: "f", Address: addr, Timeout: time.Second}, nil)
			_, err := s.Read(context.Background(), 1, []driver.ReadRequest{{Table: driver.Input, Start: 0, Count: 1}})
			var fe *FrameError
			if !errors.As(err, &fe) {
				t.Fatalf("want FrameError, got %v", err)
			}
			if s.Health().State != driver.LinkDown {
				t.Fatalf("health %+v", s.Health())
			}
		})
	}
	// Sanity: the well-formed reply decodes.
	addr := fakeServer(t, okReply)
	s := openSession(t, driver.EndpointConfig{ID: "ok", Address: addr}, nil)
	res, err := s.Read(context.Background(), 1, []driver.ReadRequest{{Table: driver.Input, Start: 0, Count: 1}})
	if err != nil || res[0].Registers[0] != 0x1234 {
		t.Fatalf("res %+v err %v", res, err)
	}
}

func TestEncodeRejectsBadQuantities(t *testing.T) {
	bad := []driver.ReadRequest{
		{Table: driver.Input, Start: 0, Count: 0},
		{Table: driver.Input, Start: 0, Count: MaxRegisters + 1},
		{Table: driver.Coil, Start: 0, Count: MaxBits + 1},
		{Table: driver.Holding, Start: 65535, Count: 2},
		{Table: 0, Start: 0, Count: 1},
	}
	for _, r := range bad {
		if _, err := encodeRequest(1, 1, r); err == nil {
			t.Errorf("%+v accepted", r)
		}
	}
	if _, err := encodeRequest(1, 1, driver.ReadRequest{Table: driver.Coil, Start: 0, Count: MaxBits}); err != nil {
		t.Errorf("max bits rejected: %v", err)
	}
}

func TestCloseIsIdempotentAndStopsReads(t *testing.T) {
	addr, _ := startRef(t)
	s := openSession(t, driver.EndpointConfig{ID: "c", Address: addr}, nil)
	if _, err := s.Read(context.Background(), 1, []driver.ReadRequest{{Table: driver.Input, Start: 0, Count: 1}}); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	_ = s.Close()
	if _, err := s.Read(context.Background(), 1, []driver.ReadRequest{{Table: driver.Input, Start: 0, Count: 1}}); err == nil {
		t.Fatal("read after close succeeded")
	}
}

// NF-01 / AC-01 / D-34: the driver can only ever choose function codes
// 0x01–0x04, and declares no other function-code constant.
func TestNoWriteFunctionCodes(t *testing.T) {
	for v := 0; v < 256; v++ {
		fc, err := functionFor(driver.Table(v))
		if err == nil && (fc < 0x01 || fc > 0x04) {
			t.Fatalf("functionFor(%d) = 0x%02x", v, fc)
		}
	}
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range pkgs {
		for fname, f := range pkg.Files {
			ast.Inspect(f, func(n ast.Node) bool {
				vs, ok := n.(*ast.ValueSpec)
				if !ok {
					return true
				}
				for i, name := range vs.Names {
					if len(name.Name) < 2 || name.Name[:2] != "fc" || i >= len(vs.Values) {
						continue
					}
					lit, ok := vs.Values[i].(*ast.BasicLit)
					if !ok {
						t.Errorf("%s: %s is not a literal", fname, name.Name)
						continue
					}
					switch lit.Value {
					case "0x01", "0x02", "0x03", "0x04":
					default:
						t.Errorf("%s: function code constant %s = %s is not a read code", fname, name.Name, lit.Value)
					}
				}
				return true
			})
		}
	}
}

func FuzzDecode(f *testing.F) {
	f.Add([]byte{0, 1, 0, 0, 0, 5, 1, 4, 2, 0x12, 0x34}, uint8(4), uint16(1))
	f.Add([]byte{0, 1, 0, 0, 0, 3, 1, 0x84, 2}, uint8(4), uint16(1))
	f.Fuzz(func(t *testing.T, b []byte, table uint8, count uint16) {
		if len(b) < mbapLen {
			return
		}
		h, err := decodeHeader(b[:mbapLen])
		if err != nil {
			return
		}
		pdu := b[mbapLen:]
		if int(h.length)-1 < len(pdu) {
			pdu = pdu[:int(h.length)-1]
		}
		req := driver.ReadRequest{Table: driver.Table(table%4 + 1), Count: count%200 + 1}
		bits, regs, err := decodePDU(pdu, req)
		if err == nil && len(bits) != int(req.Count) && len(regs) != int(req.Count) {
			t.Fatalf("decoded %d bits / %d regs for count %d", len(bits), len(regs), req.Count)
		}
	})
}
