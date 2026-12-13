package expr

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func eval(t *testing.T, src string, x float64) float64 {
	t.Helper()
	e, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse(%q): %v", src, err)
	}
	v, err := e.Eval(x)
	if err != nil {
		t.Fatalf("Eval(%q, %v): %v", src, x, err)
	}
	return v
}

func TestEval(t *testing.T) {
	cases := []struct {
		src  string
		x    float64
		want float64
	}{
		{"X", 42, 42},
		{"x", 42, 42},
		{"X*0.1", 1234, 123.4},
		{"(X-32768)/327.68", 65535, 99.99694824218749},
		{"X/2.55", 255, 100},
		{"(X-128)^2", 120, 64},
		{"0x10 + X", 1, 17},
		{"0X1f", 0, 31},
		{"1.5e2", 0, 150},
		{".5*X", 4, 2},
		{"-X", 3, -3},
		{"--X", 3, 3},
		{"+X", 3, 3},
		{"-X^2", 3, -9},
		{"2^3^2", 0, 512},
		{"2^-1", 0, 0.5},
		{"10 % 4", 0, 2},
		{"1 - 2 - 3", 0, -4},
		{"8 / 4 / 2", 0, 1},
		{"2 + 3 * 4", 0, 14},
		{"(2 + 3) * 4", 0, 20},
		{"abs(-X)", 5, 5},
		{"min(X, 3)", 5, 3},
		{"max(X, 3, 9)", 5, 9},
		{"sqrt(X)", 16, 4},
		{"exp(0)", 0, 1},
		{"log(exp(2))", 0, 2},
		{"pow(X, 2)", 3, 9},
		{"ABS(X - 10)", 4, 6},
		{" X  *\t2 ", 4, 8},
	}
	for _, c := range cases {
		if got := eval(t, c.src, c.x); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%q at X=%v = %v, want %v", c.src, c.x, got, c.want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"":           "empty",
		"X +":        "unexpected end",
		"(X":         "expected )",
		"X)":         "unexpected",
		"foo(X)":     "unknown function",
		"sqrt()":     "argument",
		"sqrt(1, 2)": "argument",
		"pow(1)":     "argument",
		"min()":      "argument",
		"X $ 2":      "unexpected character",
		"0x":         "number",
		"1e":         "number",
		"X 2":        "unexpected",
		"Y + 1":      "variable Y",
		"sqrt":       "expected (",
		"1..2":       "number",
		"max(1,":     "unexpected end",
		strings.Repeat("(", 300) + "X" + strings.Repeat(")", 300): "too deep",
	}
	for src, want := range cases {
		_, err := Parse(src)
		if err == nil {
			t.Errorf("Parse(%q) succeeded, want an error with %q", src, want)
			continue
		}
		var pe *Error
		if !errors.As(err, &pe) {
			t.Errorf("Parse(%q) error %T, want *Error", src, err)
		}
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) = %q, want it to mention %q", src, err, want)
		}
	}
}

func TestVariables(t *testing.T) {
	e, err := Parse("X + Y*2", "Y")
	if err != nil {
		t.Fatal(err)
	}
	if got := e.Vars(); len(got) != 1 || got[0] != "Y" {
		t.Errorf("Vars() = %v", got)
	}
	if _, err := e.Eval(1); err == nil || !strings.Contains(err.Error(), "Y") {
		t.Errorf("Eval without Y: %v", err)
	}
	v, err := e.EvalWith(1, map[string]float64{"Y": 3})
	if err != nil || v != 7 {
		t.Errorf("EvalWith = %v, %v", v, err)
	}
	if e.UsesOnlyX() {
		t.Error("UsesOnlyX true for X + Y")
	}
	x, _ := Parse("X*2")
	if !x.UsesOnlyX() || len(x.Vars()) != 0 {
		t.Error("X*2 should use only X")
	}
}

func TestEvalErrors(t *testing.T) {
	for _, src := range []string{"1/X", "log(X)", "sqrt(X-1)", "10 % X"} {
		e, err := Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.Eval(0); err == nil {
			t.Errorf("%q at 0: want a non-finite error", src)
		}
	}
}

func TestString(t *testing.T) {
	e, _ := Parse("  (X-32768) / 327.68 ")
	if e.String() != "(X-32768) / 327.68" {
		t.Errorf("String() = %q", e.String())
	}
}

func TestAnalyze(t *testing.T) {
	u8 := Domain{Min: 0, Max: 255, Integer: true}
	u16 := Domain{Min: 0, Max: 65535, Integer: true}
	s16 := Domain{Min: -32768, Max: 32767, Integer: true}
	u32 := Domain{Min: 0, Max: math.MaxUint32, Integer: true}
	f32 := Domain{Min: -math.MaxFloat32, Max: math.MaxFloat32}

	cases := []struct {
		src  string
		d    Domain
		want Shape
	}{
		{"X", u8, Linear},
		{"X*0.1", u16, Linear},
		{"(X-32768)/327.68", u16, Linear},
		{"X/2.55", s16, Linear},
		{"-X", u8, Linear},
		{"X", u32, Linear},
		{"X", f32, Linear},
		{"(X-128)^2", u8, NonMonotonic},
		{"X^2", s16, NonMonotonic},
		{"X^2", u16, Monotonic},
		{"sqrt(X)", u16, Monotonic},
		{"log(X+1)", u32, Monotonic},
		{"5", u8, Constant},
		{"1/X", u8, Invalid},
		{"Y", u8, Invalid},
	}
	for _, c := range cases {
		var e *Expr
		var err error
		if c.src == "Y" {
			e, err = Parse(c.src, "Y")
		} else {
			e, err = Parse(c.src)
		}
		if err != nil {
			t.Fatal(err)
		}
		a := e.Analyze(c.d)
		if a.Shape != c.want {
			t.Errorf("Analyze(%q, %+v) = %v (%s), want %v", c.src, c.d, a.Shape, a.Reason, c.want)
		}
		if a.Writable() != (c.want == Linear || c.want == Monotonic) {
			t.Errorf("%q Writable() = %v for %v", c.src, a.Writable(), a.Shape)
		}
		if !a.Writable() && a.Reason == "" {
			t.Errorf("%q: read-only without a reason", c.src)
		}
	}

	a := mustParse(t, "(X-32768)/327.68").Analyze(u16)
	if math.Abs(a.Slope-1/327.68) > 1e-12 || math.Abs(a.Intercept+100) > 1e-9 {
		t.Errorf("linear coefficients = %v, %v", a.Slope, a.Intercept)
	}
	if s := a.Shape.String(); s != "linear" {
		t.Errorf("Shape.String() = %q", s)
	}
	if Shape(99).String() == "" {
		t.Error("unknown shape has no name")
	}
}

func mustParse(t *testing.T, src string) *Expr {
	t.Helper()
	e, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"X", "(X-32768)/327.68", "max(X,1)", "2^-X", "0x1F*X"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		e, err := Parse(src)
		if err != nil {
			return
		}
		_, _ = e.Eval(1)
		_ = e.Analyze(Domain{Min: 0, Max: 255, Integer: true})
	})
}
