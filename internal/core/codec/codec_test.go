package codec

import (
	"bytes"
	"errors"
	"math"
	"math/rand/v2"
	"testing"
)

var (
	u8    = Layout{SizeBits: 8}
	s8    = Layout{SizeBits: 8, Signed: true}
	u16be = Layout{SizeBits: 16}
	u16le = Layout{SizeBits: 16, LittleEndian: true}
	s16le = Layout{SizeBits: 16, Signed: true, LittleEndian: true}
	s16be = Layout{SizeBits: 16, Signed: true}
	u32le = Layout{SizeBits: 32, LittleEndian: true}
	u32be = Layout{SizeBits: 32}
	s32le = Layout{SizeBits: 32, Signed: true, LittleEndian: true}
	f32le = Layout{SizeBits: 32, Float: true, LittleEndian: true}
	f32be = Layout{SizeBits: 32, Float: true}
)

var all = []Layout{u8, s8, u16be, u16le, s16le, s16be, u32le, u32be, s32le, f32le, f32be}

func TestRead(t *testing.T) {
	b := []byte{0x00, 0xFE, 0x12, 0x34, 0x80, 0x00, 0x00, 0x00, 0x3F, 0x80, 0x00, 0x00}
	cases := []struct {
		l    Layout
		addr int64
		want float64
	}{
		{u8, 1, 254},
		{s8, 1, -2},
		{u16be, 2, 0x1234},
		{u16le, 2, 0x3412},
		{s16be, 4, -32768},
		{s16le, 3, -32716}, // 0x34, 0x80 → 0x8034
		{u32be, 2, 0x12348000},
		{u32le, 4, 0x80},
		{s32le, 1, -2144070914}, // 0x803412FE
		{f32be, 8, 1},
		{f32le, 8, float64(math.Float32frombits(0x0000803F))},
	}
	for _, c := range cases {
		got, err := Read(b, c.addr, c.l)
		if err != nil {
			t.Errorf("Read(%v @%d): %v", c.l, c.addr, err)
			continue
		}
		if got != c.want {
			t.Errorf("Read(%v @%d) = %v, want %v", c.l, c.addr, got, c.want)
		}
	}
}

func TestS32Value(t *testing.T) {
	b := []byte{0x00, 0x00, 0x00, 0x80}
	if v, _ := Read(b, 0, s32le); v != math.MinInt32 {
		t.Errorf("s32 LE min = %v", v)
	}
}

func TestBounds(t *testing.T) {
	b := make([]byte, 4)
	for _, c := range []struct {
		addr int64
		l    Layout
	}{{-1, u8}, {4, u8}, {3, u16le}, {1, u32le}} {
		if _, err := Read(b, c.addr, c.l); !errors.Is(err, ErrOutOfBounds) {
			t.Errorf("Read @%d %v: %v, want ErrOutOfBounds", c.addr, c.l, err)
		}
		if err := Write(b, c.addr, c.l, 0); !errors.Is(err, ErrOutOfBounds) {
			t.Errorf("Write @%d %v: %v, want ErrOutOfBounds", c.addr, c.l, err)
		}
	}
}

func TestInvalidLayout(t *testing.T) {
	b := make([]byte, 8)
	for _, l := range []Layout{{SizeBits: 12}, {SizeBits: 0}, {SizeBits: 16, Float: true}, {SizeBits: 64}} {
		if err := l.Validate(); !errors.Is(err, ErrLayout) {
			t.Errorf("Validate(%+v) = %v", l, err)
		}
		if _, err := Read(b, 0, l); !errors.Is(err, ErrLayout) {
			t.Errorf("Read(%+v) = %v", l, err)
		}
		if err := Write(b, 0, l, 0); !errors.Is(err, ErrLayout) {
			t.Errorf("Write(%+v) = %v", l, err)
		}
	}
}

func TestWriteRange(t *testing.T) {
	b := make([]byte, 4)
	bad := []struct {
		l   Layout
		raw float64
	}{
		{u8, 256},
		{u8, -1},
		{s8, 128},
		{s8, -129},
		{u8, 1.5},
		{u16le, 65536},
		{s16le, -32769},
		{u32le, 1 << 32},
		{s32le, 1 << 31},
		{u8, math.NaN()},
		{f32le, math.Inf(1)},
		{f32le, 1e39},
	}
	for _, c := range bad {
		if err := Write(b, 0, c.l, c.raw); !errors.Is(err, ErrRange) {
			t.Errorf("Write(%v, %v) = %v, want ErrRange", c.l, c.raw, err)
		}
	}
}

func TestRoundTripRaw(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	b := make([]byte, 8)
	for _, l := range all {
		lo, hi := l.Range()
		for range 2000 {
			var raw float64
			if l.Float {
				raw = float64(float32(r.NormFloat64() * 1e6))
			} else {
				raw = math.Floor(lo + r.Float64()*(hi-lo+1))
				raw = math.Min(raw, hi)
			}
			if err := Write(b, 2, l, raw); err != nil {
				t.Fatalf("Write(%v, %v): %v", l, raw, err)
			}
			got, err := Read(b, 2, l)
			if err != nil || got != raw {
				t.Fatalf("%v: wrote %v, read %v (%v)", l, raw, got, err)
			}
		}
		for _, edge := range []float64{lo, hi} {
			if l.Float {
				continue
			}
			if err := Write(b, 0, l, edge); err != nil {
				t.Errorf("Write(%v, %v): %v", l, edge, err)
			}
		}
	}
}

// Decoding then re-encoding any bytes leaves them unchanged (NFR-4).
func TestRoundTripBytes(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for _, l := range all {
		for range 2000 {
			b := make([]byte, 6)
			for i := range b {
				b[i] = byte(r.Uint32())
			}
			orig := bytes.Clone(b)
			raw, err := Read(b, 1, l)
			if err != nil {
				t.Fatal(err)
			}
			if math.IsNaN(raw) || math.IsInf(raw, 0) {
				continue // NaN and Inf payloads aren't re-encodable through float64
			}
			if err := Write(b, 1, l, raw); err != nil {
				t.Fatalf("%v: re-encoding %v: %v", l, raw, err)
			}
			if !bytes.Equal(b, orig) {
				t.Fatalf("%v: % x became % x", l, orig, b)
			}
		}
	}
}

func TestLayoutInfo(t *testing.T) {
	cases := map[Layout]string{
		u8: "u8", s8: "s8", u16be: "u16 BE", s16le: "s16 LE", u32le: "u32 LE", f32be: "f32 BE",
		{SizeBits: 12}: "invalid layout (12 bits)",
	}
	for l, want := range cases {
		if got := l.String(); got != want {
			t.Errorf("String(%+v) = %q, want %q", l, got, want)
		}
	}
	if u16le.Bytes() != 2 || u32le.Bytes() != 4 || u8.Bytes() != 1 {
		t.Error("Bytes()")
	}
	ranges := map[Layout][2]float64{
		u8: {0, 255}, s8: {-128, 127}, u16le: {0, 65535}, s16le: {-32768, 32767},
		u32le: {0, math.MaxUint32}, s32le: {math.MinInt32, math.MaxInt32},
		f32le: {-math.MaxFloat32, math.MaxFloat32},
	}
	for l, want := range ranges {
		if lo, hi := l.Range(); lo != want[0] || hi != want[1] {
			t.Errorf("Range(%v) = %v, %v", l, lo, hi)
		}
	}
	if !u8.Integer() || f32le.Integer() {
		t.Error("Integer()")
	}
}
