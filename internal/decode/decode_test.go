package decode

import (
	"math"
	"testing"

	"github.com/mikeyb20/bms-bridge/internal/config"
)

func pt(typ string) *config.Point { return &config.Point{ID: "p", Type: typ, Scale: 1} }

// 21.5 as float32 is 0x41AC0000: A=41 B=AC C=00 D=00.
func TestFloat32AllOrders(t *testing.T) {
	cases := []struct {
		byteOrder, wordOrder string
		regs                 []uint16
	}{
		{"big", "big", []uint16{0x41AC, 0x0000}},       // ABCD
		{"big", "little", []uint16{0x0000, 0x41AC}},    // CDAB
		{"little", "big", []uint16{0xAC41, 0x0000}},    // BADC
		{"little", "little", []uint16{0x0000, 0xAC41}}, // DCBA
	}
	for _, c := range cases {
		v, err := Registers(pt("float32"), config.Encoding{ByteOrder: c.byteOrder, WordOrder: c.wordOrder}, c.regs)
		if err != nil || v.Value != 21.5 {
			t.Errorf("%s/%s %04x: %v %v", c.byteOrder, c.wordOrder, c.regs, v.Value, err)
		}
	}
	// The classic fault: CDAB data read as ABCD gives garbage, not an error.
	v, _ := Registers(pt("float32"), config.Encoding{ByteOrder: "big", WordOrder: "big"}, []uint16{0x0000, 0x41AC})
	if v.Value == 21.5 {
		t.Fatal("word swap should change the value")
	}
}

func TestIntegers(t *testing.T) {
	be := config.Encoding{ByteOrder: "big", WordOrder: "big"}
	cdab := config.Encoding{ByteOrder: "big", WordOrder: "little"}
	cases := []struct {
		typ  string
		enc  config.Encoding
		regs []uint16
		want float64
	}{
		{"uint16", be, []uint16{0xFFFF}, 65535},
		{"int16", be, []uint16{0xFFFF}, -1},
		{"int16", be, []uint16{0x8000}, -32768},
		{"uint32", be, []uint16{0x0001, 0x0002}, 65538},
		{"uint32", cdab, []uint16{0x0002, 0x0001}, 65538},
		{"int32", be, []uint16{0xFFFF, 0xFFFE}, -2},
		{"uint16", config.Encoding{ByteOrder: "little", WordOrder: "big"}, []uint16{0x3412}, 0x1234},
	}
	for _, c := range cases {
		v, err := Registers(pt(c.typ), c.enc, c.regs)
		if err != nil || v.Value != c.want {
			t.Errorf("%s %+v %04x: got %v %v, want %v", c.typ, c.enc, c.regs, v.Value, err, c.want)
		}
	}
}

func TestScaleOffset(t *testing.T) {
	p := pt("int16")
	p.Scale, p.Offset = 0.1, -5
	v, _ := Registers(p, config.Encoding{ByteOrder: "big", WordOrder: "big"}, []uint16{250})
	if math.Abs(v.Value.(float64)-20) > 1e-9 {
		t.Fatalf("%v", v.Value)
	}
}

func TestBoolsAndInvert(t *testing.T) {
	p := pt("bool")
	if Bits(p, true).Value != true {
		t.Fatal("plain")
	}
	p.Invert = true // NC contact: open (false) = tripped (true)
	if Bits(p, false).Value != true || Bits(p, true).Value != false {
		t.Fatal("invert")
	}
	bit := 3
	q := pt("bool")
	q.Bit = &bit
	v, _ := Registers(q, config.Encoding{ByteOrder: "big", WordOrder: "big"}, []uint16{0x0008})
	if v.Value != true {
		t.Fatal("bit 3")
	}
}

func TestStates(t *testing.T) {
	p := pt("uint16")
	p.States = map[int]string{0: "idle", 1: "up"}
	v, _ := Registers(p, config.Encoding{ByteOrder: "big", WordOrder: "big"}, []uint16{1})
	if v.Text == nil || *v.Text != "up" || v.Value != 1.0 {
		t.Fatalf("%+v", v)
	}
	v, _ = Registers(p, config.Encoding{ByteOrder: "big", WordOrder: "big"}, []uint16{7})
	if v.Text == nil || *v.Text != "unknown(7)" {
		t.Fatalf("%+v", v)
	}
}

func TestErrors(t *testing.T) {
	be := config.Encoding{ByteOrder: "big", WordOrder: "big"}
	if _, err := Registers(pt("float32"), be, []uint16{1}); err == nil {
		t.Error("short")
	}
	if _, err := Registers(pt("float32"), be, []uint16{0x7FC0, 0}); err == nil {
		t.Error("NaN accepted")
	}
	if _, err := Registers(pt("bool"), be, []uint16{1}); err == nil {
		t.Error("bool without bit")
	}
}

func TestValuesCarryNoFloatNoise(t *testing.T) {
	f := math.Float32bits(12.854583)
	p := &config.Point{ID: "sat", Type: "float32", Scale: 1}
	v, err := Registers(p, config.Encoding{}, []uint16{uint16(f >> 16), uint16(f)})
	if err != nil || v.Value != 12.854583 {
		t.Fatalf("float32 = %v (%v), want 12.854583", v.Value, err)
	}
	p = &config.Point{ID: "dp", Type: "int16", Scale: 0.1}
	v, _ = Registers(p, config.Encoding{}, []uint16{uint16(0xFFFF & -123)})
	if v.Value != -12.3 {
		t.Fatalf("int16 x0.1 = %v, want -12.3", v.Value)
	}
	p = &config.Point{ID: "hours", Type: "uint32", Scale: 1}
	v, _ = Registers(p, config.Encoding{}, []uint16{0xFFFF, 0xFFFF})
	if v.Value != float64(math.MaxUint32) {
		t.Fatalf("uint32 max = %v", v.Value)
	}
}
