package expr

import (
	"errors"
	"math"
	"testing"
)

var (
	u8  = Domain{Min: 0, Max: 255, Integer: true}
	s8  = Domain{Min: -128, Max: 127, Integer: true}
	u16 = Domain{Min: 0, Max: 65535, Integer: true}
	s16 = Domain{Min: -32768, Max: 32767, Integer: true}
	u32 = Domain{Min: 0, Max: 4294967295, Integer: true}
	f32 = Domain{Min: -math.MaxFloat32, Max: math.MaxFloat32}
)

func inverter(t *testing.T, src string, d Domain) *Inverter {
	t.Helper()
	e, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	v, err := e.Inverter(d)
	if err != nil {
		t.Fatalf("%s over %v: %v", src, d, err)
	}
	return v
}

func TestInvertLinear(t *testing.T) {
	v := inverter(t, "X*0.1", u8)
	if lo, hi := v.Range(); lo != 0 || hi != 25.5 {
		t.Errorf("Range = %v, %v", lo, hi)
	}
	raw, stored, err := v.Invert(12.34)
	if err != nil || raw != 123 || math.Abs(stored-12.3) > 1e-12 {
		t.Errorf("Invert(12.34) = %v, %v, %v", raw, stored, err)
	}
	// The top of the range, within half a step.
	if raw, _, err := v.Invert(25.54); err != nil || raw != 255 {
		t.Errorf("Invert(25.54) = %v, %v", raw, err)
	}
	for _, y := range []float64{25.6, 30, -0.06, math.NaN(), math.Inf(1)} {
		if _, _, err := v.Invert(y); !errors.Is(err, ErrOutOfRange) {
			t.Errorf("Invert(%v) error = %v, want ErrOutOfRange", y, err)
		}
	}
	// Decreasing and offset.
	v = inverter(t, "100-X*0.5", u8)
	if raw, stored, err := v.Invert(80); err != nil || raw != 40 || stored != 80 {
		t.Errorf("decreasing Invert(80) = %v, %v, %v", raw, stored, err)
	}
	v = inverter(t, "(X-32768)/327.68", u16)
	if raw, _, err := v.Invert(50); err != nil || raw != 49152 {
		t.Errorf("offset Invert(50) = %v, %v", raw, err)
	}
}

func TestInvertFloat(t *testing.T) {
	v := inverter(t, "X*2", f32)
	if raw, stored, err := v.Invert(3); err != nil || raw != 1.5 || stored != 3 {
		t.Errorf("float Invert(3) = %v, %v, %v", raw, stored, err)
	}
	v = inverter(t, "X", f32)
	if raw, _, err := v.Invert(-1e30); err != nil || raw != -1e30 {
		t.Errorf("float identity = %v, %v", raw, err)
	}
	if _, _, err := v.Invert(1e39); !errors.Is(err, ErrOutOfRange) {
		t.Errorf("float out of range: %v", err)
	}
	// A non-linear float equation is solved by bisection.
	v = inverter(t, "exp(X)", Domain{Min: -10, Max: 10})
	if raw, _, err := v.Invert(math.E); err != nil || math.Abs(raw-1) > 1e-9 {
		t.Errorf("exp Invert(e) = %v, %v", raw, err)
	}
}

func TestInvertMonotonic(t *testing.T) {
	v := inverter(t, "sqrt(X)", u16)
	if raw, stored, err := v.Invert(100); err != nil || raw != 10000 || stored != 100 {
		t.Errorf("sqrt Invert(100) = %v, %v, %v", raw, stored, err)
	}
	// Nearest raw value: sqrt(10100)=100.4988 is closer than sqrt(10101)=100.5037.
	if raw, _, err := v.Invert(100.5); err != nil || raw != 10100 {
		t.Errorf("sqrt Invert(100.5) = %v, %v", raw, err)
	}
	v = inverter(t, "1000/(X+1)", u8) // decreasing, non-linear
	if raw, _, err := v.Invert(10); err != nil || raw != 99 {
		t.Errorf("decreasing Invert(10) = %v, %v", raw, err)
	}
	if _, _, err := v.Invert(2000); !errors.Is(err, ErrOutOfRange) {
		t.Errorf("above the top: %v", err)
	}
	// 32-bit domains use bisection.
	v = inverter(t, "sqrt(X)", u32)
	if raw, _, err := v.Invert(1000); err != nil || raw != 1000000 {
		t.Errorf("u32 sqrt Invert(1000) = %v, %v", raw, err)
	}
	if raw, _, err := v.Invert(math.Sqrt(4294967295)); err != nil || raw != 4294967295 {
		t.Errorf("u32 top = %v, %v", raw, err)
	}
}

func TestInverterRefuses(t *testing.T) {
	for _, src := range []string{"(X-128)^2", "5", "1/(X-3)"} {
		e, err := Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.Inverter(u8); !errors.Is(err, ErrNotInvertible) {
			t.Errorf("%s: %v, want ErrNotInvertible", src, err)
		}
	}
}

// TestInverseRoundTrip is ADR-0008's property: for every raw value r of 8-
// and 16-bit layouts, Forward(Inverse(Forward(r))) == Forward(r).
func TestInverseRoundTrip(t *testing.T) {
	cases := []struct {
		src string
		d   Domain
	}{
		{"X", u8},
		{"X", s8},
		{"X*0.1", u16},
		{"(X-32768)/327.68", u16},
		{"X/2.55", s16},
		{"X*0.75+40", u8},
		{"100-X*0.5", s16},
		{"sqrt(X)", u16},
		{"log(X+1)", u16},
		{"X*X/1000", u8},
		{"exp(X/100)", s8},
		{"1000/(X+1)", u8},
		{"pow(X, 1.5)", u16},
	}
	for _, c := range cases {
		v := inverter(t, c.src, c.d)
		e := v.e
		for r := c.d.Min; r <= c.d.Max; r++ {
			y, err := e.Eval(r)
			if err != nil {
				t.Fatal(err)
			}
			raw, stored, err := v.Invert(y)
			if err != nil {
				t.Fatalf("%s: Invert(f(%v)=%v): %v", c.src, r, y, err)
			}
			back, _ := e.Eval(raw)
			if back != y || stored != y {
				t.Fatalf("%s: r=%v y=%v → raw %v, f(raw)=%v, stored %v", c.src, r, y, raw, back, stored)
			}
		}
	}
}
