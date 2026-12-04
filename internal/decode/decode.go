// Package decode turns raw Modbus bits and registers into engineering
// values (design/06): type, byte and word order, scale, offset, invert and
// enum state names.
//
// Byte and word order, as field technicians name them for a 32-bit value
// whose bytes are A (most significant) to D:
//
//	byte_order big,    word_order big    ABCD  (Modbus default)
//	byte_order big,    word_order little CDAB  (common on gateways)
//	byte_order little, word_order big    BADC
//	byte_order little, word_order little DCBA
//
// byte_order applies to every register, so a 16-bit value from a
// byte-swapped device is swapped too.
package decode

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"

	"github.com/mikeyb20/bms-bridge/internal/config"
)

// Value is a decoded point value.
type Value struct {
	Value any     // bool, float64 for numbers
	Text  *string // enum state name, when the point has states
}

// Bits decodes a bool point from a coil or discrete input.
func Bits(p *config.Point, bit bool) Value {
	return Value{Value: bit != p.Invert}
}

// Registers decodes a point from its registers (1 for 16-bit types and
// bit-in-register bools, 2 for 32-bit types).
func Registers(p *config.Point, enc config.Encoding, regs []uint16) (Value, error) {
	if len(regs) != int(p.Width()) {
		return Value{}, fmt.Errorf("decode %s: %d registers, want %d", p.ID, len(regs), p.Width())
	}
	r := make([]uint16, len(regs))
	for i, v := range regs {
		if enc.ByteOrder == "little" {
			v = v<<8 | v>>8
		}
		r[i] = v
	}

	if p.Type == "bool" { // bit within a register (diagnostic tier)
		if p.Bit == nil {
			return Value{}, fmt.Errorf("decode %s: bool in a register needs bit", p.ID)
		}
		on := r[0]&(1<<uint(*p.Bit)) != 0
		return Value{Value: on != p.Invert}, nil
	}

	var raw float64
	switch p.Type {
	case "uint16":
		raw = float64(r[0])
	case "int16":
		raw = float64(int16(r[0]))
	case "uint32", "int32", "float32":
		hi, lo := r[0], r[1]
		if enc.WordOrder == "little" {
			hi, lo = lo, hi
		}
		var b [4]byte
		binary.BigEndian.PutUint16(b[0:], hi)
		binary.BigEndian.PutUint16(b[2:], lo)
		u := binary.BigEndian.Uint32(b[:])
		switch p.Type {
		case "uint32":
			raw = float64(u)
		case "int32":
			raw = float64(int32(u))
		default:
			f := math.Float32frombits(u)
			if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
				return Value{}, fmt.Errorf("decode %s: float32 is %v", p.ID, f)
			}
			// float64(f) would print as 12.854582786560059; the device
			// sent 12.854583. Keep the shortest decimal that round-trips
			// to the same float32, so status and webhooks show that.
			raw, _ = strconv.ParseFloat(strconv.FormatFloat(float64(f), 'g', -1, 32), 64)
		}
	default:
		return Value{}, fmt.Errorf("decode %s: unknown type %q", p.ID, p.Type)
	}

	eng := raw*p.Scale + p.Offset
	if p.RawMin != nil && p.RawMax != nil && p.Range != nil && p.Range.Min != nil && p.Range.Max != nil {
		var err error
		if eng, err = span(p, raw); err != nil {
			return Value{}, err
		}
	}
	v := Value{Value: tidy(eng)}
	if len(p.States) > 0 {
		// Enum points: the state table is keyed by the raw integer.
		if name, ok := p.States[int(raw)]; ok && raw == math.Trunc(raw) {
			v.Text = &name
		} else {
			unknown := fmt.Sprintf("unknown(%d)", int64(raw))
			v.Text = &unknown
		}
	}
	return v, nil
}

// tidy drops binary floating-point noise from scaling (-123 x 0.1 is
// -12.300000000000001 in float64) by rounding to 12 significant digits.
// Every int32/uint32 raw value has at most 10, so nothing real is lost.
func tidy(x float64) float64 {
	r, err := strconv.ParseFloat(strconv.FormatFloat(x, 'g', 12, 64), 64)
	if err != nil {
		return x
	}
	return r
}

// RawTolerancePct is how far (as % of the raw span) a raw count may sit
// outside raw_min..raw_max before the point is bad (D-41, default 2.5 %
// [ASSUMED]). Per-point raw_tolerance_pct arrives with the D-41 contract.
const RawTolerancePct = 2.5

// span maps raw linearly from raw_min..raw_max onto range.min..range.max
// (D-41). A count well outside the span is an open or shorted loop or a
// dead transmitter, so it is an error (quality bad), not a value.
func span(p *config.Point, raw float64) (float64, error) {
	lo, hi := *p.RawMin, *p.RawMax
	tol := (hi - lo) * RawTolerancePct / 100
	if raw < lo-tol || raw > hi+tol {
		return 0, fmt.Errorf("decode %s: raw %v outside raw span %v..%v (+/-%v%%): check loop wiring and transmitter", p.ID, raw, lo, hi, RawTolerancePct)
	}
	emin, emax := *p.Range.Min, *p.Range.Max
	return emin + (raw-lo)*(emax-emin)/(hi-lo), nil
}
