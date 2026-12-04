package modbus

// Modbus TCP framing for the four read function codes, and nothing else.
//
// ADU = MBAP header (7 bytes) + PDU.
//
//	MBAP: transaction id (2) | protocol id = 0 (2) | length (2) | unit id (1)
//	      length counts the unit id plus the PDU.
//	Request PDU:  function (1) | start address (2) | quantity (2)
//	Response PDU: function (1) | byte count (1) | data (byte count)
//	Exception:    function|0x80 (1) | exception code (1)
//
// All fields are big-endian. Reference: Modbus Application Protocol v1.1b3
// §6.1–6.4 and Modbus Messaging on TCP/IP Implementation Guide v1.0b.
//
// READ-ONLY BY CONSTRUCTION (NF-01, AC-01, D-34): this file is the only place
// a function code is chosen, and functionFor can return only 0x01–0x04.
// There is deliberately no constant, table entry or code path for the write
// codes 0x05, 0x06, 0x0F, 0x10, 0x16 or 0x17. TestNoWriteFunctionCodes keeps
// it that way.

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/mikeyb20/bms-bridge/internal/driver"
)

const (
	fcReadCoils            byte = 0x01
	fcReadDiscreteInputs   byte = 0x02
	fcReadHoldingRegisters byte = 0x03
	fcReadInputRegisters   byte = 0x04

	mbapLen = 7
	// Largest Modbus TCP ADU is 260 bytes: 7 MBAP + 253 PDU.
	maxPDU = 253

	// Per-request quantity limits from the Modbus spec (Q-07 [VERIFY]).
	MaxBits      = 2000
	MaxRegisters = 125
)

func functionFor(t driver.Table) (byte, error) {
	switch t {
	case driver.Coil:
		return fcReadCoils, nil
	case driver.Discrete:
		return fcReadDiscreteInputs, nil
	case driver.Holding:
		return fcReadHoldingRegisters, nil
	case driver.Input:
		return fcReadInputRegisters, nil
	}
	return 0, fmt.Errorf("modbus: no read function for %v", t)
}

// encodeRequest builds a complete ADU for one read.
func encodeRequest(tid uint16, unit driver.UnitID, r driver.ReadRequest) ([]byte, error) {
	fc, err := functionFor(r.Table)
	if err != nil {
		return nil, err
	}
	limit := MaxRegisters
	if r.Table.IsBits() {
		limit = MaxBits
	}
	if r.Count == 0 || int(r.Count) > limit {
		return nil, fmt.Errorf("modbus: %v quantity %d outside 1..%d", r, r.Count, limit)
	}
	if int(r.Start)+int(r.Count) > 65536 {
		return nil, fmt.Errorf("modbus: %v runs past address 65535", r)
	}
	b := make([]byte, mbapLen+5)
	binary.BigEndian.PutUint16(b[0:], tid)
	binary.BigEndian.PutUint16(b[2:], 0) // protocol id: Modbus
	binary.BigEndian.PutUint16(b[4:], 6) // unit id + 5-byte PDU
	b[6] = byte(unit)
	b[7] = fc
	binary.BigEndian.PutUint16(b[8:], r.Start)
	binary.BigEndian.PutUint16(b[10:], r.Count)
	return b, nil
}

// header is a decoded MBAP header.
type header struct {
	tid      uint16
	protocol uint16
	length   uint16
	unit     byte
}

func decodeHeader(b []byte) (header, error) {
	h := header{
		tid:      binary.BigEndian.Uint16(b[0:]),
		protocol: binary.BigEndian.Uint16(b[2:]),
		length:   binary.BigEndian.Uint16(b[4:]),
		unit:     b[6],
	}
	if h.protocol != 0 {
		return h, &FrameError{fmt.Sprintf("protocol id %d, want 0", h.protocol)}
	}
	// length = unit id (1) + PDU (at least 2 bytes: fc + exception code).
	if h.length < 3 || int(h.length)-1 > maxPDU {
		return h, &FrameError{fmt.Sprintf("MBAP length %d outside 3..%d", h.length, maxPDU+1)}
	}
	return h, nil
}

// decodePDU checks a response PDU against its request and returns the data.
func decodePDU(pdu []byte, r driver.ReadRequest) (bits []bool, regs []uint16, err error) {
	want, _ := functionFor(r.Table)
	if len(pdu) < 2 {
		return nil, nil, &FrameError{"PDU shorter than 2 bytes"}
	}
	fc := pdu[0]
	if fc == want|0x80 {
		if len(pdu) != 2 {
			return nil, nil, &FrameError{fmt.Sprintf("exception PDU is %d bytes, want 2", len(pdu))}
		}
		return nil, nil, &ExceptionError{Function: want, Code: pdu[1]}
	}
	if fc != want {
		return nil, nil, &FrameError{fmt.Sprintf("function 0x%02x in reply to 0x%02x", fc, want)}
	}
	n := int(pdu[1])
	var wantBytes int
	if r.Table.IsBits() {
		wantBytes = (int(r.Count) + 7) / 8
	} else {
		wantBytes = 2 * int(r.Count)
	}
	if n != wantBytes || len(pdu) != 2+n {
		return nil, nil, &FrameError{fmt.Sprintf("byte count %d (PDU %d bytes), want %d for %v", n, len(pdu), wantBytes, r)}
	}
	data := pdu[2:]
	if r.Table.IsBits() {
		bits = make([]bool, r.Count)
		for i := range bits {
			bits[i] = data[i/8]&(1<<(uint(i)%8)) != 0 // LSB of first byte = first bit
		}
		return bits, nil, nil
	}
	regs = make([]uint16, r.Count)
	for i := range regs {
		regs[i] = binary.BigEndian.Uint16(data[2*i:])
	}
	return nil, regs, nil
}

// ExceptionError is a Modbus exception response. The link is fine; the
// device refused this one request.
type ExceptionError struct {
	Function byte
	Code     byte
}

func (e *ExceptionError) Error() string {
	return fmt.Sprintf("modbus exception 0x%02x (%s) to function 0x%02x", e.Code, ExceptionName(e.Code), e.Function)
}

// GatewayPath reports exceptions 0x0A and 0x0B: the gateway answered but
// cannot reach the device behind it (the "downstream link lost" fault).
func (e *ExceptionError) GatewayPath() bool { return e.Code == 0x0A || e.Code == 0x0B }

// ExceptionName gives the spec name of an exception code.
func ExceptionName(code byte) string {
	switch code {
	case 0x01:
		return "illegal function"
	case 0x02:
		return "illegal data address"
	case 0x03:
		return "illegal data value"
	case 0x04:
		return "server device failure"
	case 0x05:
		return "acknowledge"
	case 0x06:
		return "server device busy"
	case 0x08:
		return "memory parity error"
	case 0x0A:
		return "gateway path unavailable"
	case 0x0B:
		return "gateway target device failed to respond"
	}
	return "unknown"
}

// FrameError is a malformed or mismatched reply. The connection is no
// longer trustworthy and is closed.
type FrameError struct{ msg string }

func (e *FrameError) Error() string { return "modbus frame: " + e.msg }

// IsException reports whether err is (or wraps) a Modbus exception.
func IsException(err error) bool {
	var ex *ExceptionError
	return errors.As(err, &ex)
}
