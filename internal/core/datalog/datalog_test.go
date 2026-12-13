package datalog

import (
	"errors"
	"math"
	"testing"
)

var nan = math.NaN()

func frame(t *testing.T) *Frame {
	t.Helper()
	f := &Frame{
		Name: "pull.csv",
		Time: []float64{0, 0.1, 0.2, 0.3, 0.4, 0.5},
		Channels: []*Channel{
			{Name: "RPM", Unit: "rpm", Values: []float64{2000, 2500, 3000, 3500, 4000, 4500}},
			{Name: "Boost", Unit: "psi", Values: []float64{1, nan, 8, 12, 15, 14}},
			{Name: "Gear", Values: []float64{nan, nan, nan, nan, nan, nan}},
		},
	}
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name string
		f    Frame
		want error
	}{
		{"empty", Frame{}, ErrEmpty},
		{"no channels", Frame{Time: []float64{0}}, ErrEmpty},
		{"length", Frame{Time: []float64{0, 1}, Channels: []*Channel{{Name: "a", Values: []float64{1}}}}, ErrLength},
		{"backwards", Frame{Time: []float64{0, 2, 1}, Channels: []*Channel{{Name: "a", Values: []float64{1, 2, 3}}}}, ErrTime},
		{"nan time", Frame{Time: []float64{0, nan}, Channels: []*Channel{{Name: "a", Values: []float64{1, 2}}}}, ErrTime},
	}
	for _, c := range cases {
		if err := c.f.Validate(); !errors.Is(err, c.want) {
			t.Errorf("%s: Validate() = %v, want %v", c.name, err, c.want)
		}
	}
}

func TestBasics(t *testing.T) {
	f := frame(t)
	if f.Len() != 6 {
		t.Errorf("Len = %d", f.Len())
	}
	if f.Duration() != 0.5 {
		t.Errorf("Duration = %v", f.Duration())
	}
	if c := f.Channel("boost"); c == nil || c.Unit != "psi" {
		t.Errorf("Channel(boost) = %v", c)
	}
	if f.Channel("nope") != nil {
		t.Error("unknown channel should be nil")
	}
	if (&Frame{}).Duration() != 0 {
		t.Error("empty frame has no duration")
	}
}

func TestIndex(t *testing.T) {
	f := frame(t)
	for _, c := range []struct {
		t    float64
		want int
	}{{-1, 0}, {0, 0}, {0.14, 1}, {0.16, 2}, {0.5, 5}, {9, 5}} {
		if got := f.Index(c.t); got != c.want {
			t.Errorf("Index(%v) = %d, want %d", c.t, got, c.want)
		}
	}
	if (&Frame{}).Index(1) != -1 {
		t.Error("Index on empty frame should be -1")
	}
}

func TestSpan(t *testing.T) {
	f := frame(t)
	i, j := f.Span(0.1, 0.35)
	if i != 1 || j != 4 {
		t.Errorf("Span = %d,%d, want 1,4", i, j)
	}
	i, j = f.Span(2, 3)
	if i != j {
		t.Errorf("Span outside the log should be empty, got %d,%d", i, j)
	}
}

func TestStats(t *testing.T) {
	f := frame(t)
	b := f.Channels[1]
	lo, hi, ok := b.Range()
	if !ok || lo != 1 || hi != 15 {
		t.Errorf("Range = %v %v %v", lo, hi, ok)
	}
	lo, hi, ok = b.RangeIn(2, 4)
	if !ok || lo != 8 || hi != 12 {
		t.Errorf("RangeIn = %v %v %v", lo, hi, ok)
	}
	if m, ok := b.MeanIn(0, 3); !ok || m != 4.5 {
		t.Errorf("MeanIn = %v %v", m, ok)
	}
	if _, _, ok := f.Channels[2].Range(); ok {
		t.Error("all-NaN channel has no range")
	}
	if _, ok := f.Channels[2].MeanIn(0, 6); ok {
		t.Error("all-NaN channel has no mean")
	}
	if _, _, ok := b.RangeIn(4, 99); !ok {
		t.Error("RangeIn should clamp its end")
	}
}

func TestValueAt(t *testing.T) {
	f := frame(t)
	if v, ok := f.Channels[0].ValueAt(f, 0.21); !ok || v != 3000 {
		t.Errorf("ValueAt = %v %v", v, ok)
	}
	// A gap returns the last good value before it.
	if v, ok := f.Channels[1].ValueAt(f, 0.1); !ok || v != 1 {
		t.Errorf("ValueAt over a gap = %v %v", v, ok)
	}
	if _, ok := f.Channels[2].ValueAt(f, 0.3); ok {
		t.Error("all-NaN channel has no value")
	}
}

func TestEnvelope(t *testing.T) {
	f := frame(t)
	env := f.Channels[0].Envelope(f, 0, 0.6, 3)
	if len(env) != 3 {
		t.Fatalf("len = %d", len(env))
	}
	want := []Bucket{
		{Min: 2000, Max: 2500, First: 2000, Last: 2500, OK: true},
		{Min: 3000, Max: 3500, First: 3000, Last: 3500, OK: true},
		{Min: 4000, Max: 4500, First: 4000, Last: 4500, OK: true},
	}
	for i := range want {
		if env[i] != want[i] {
			t.Errorf("bucket %d = %+v, want %+v", i, env[i], want[i])
		}
	}
	// More buckets than samples leaves gaps rather than inventing data.
	env = f.Channels[0].Envelope(f, 0, 0.6, 12)
	empty := 0
	for _, b := range env {
		if !b.OK {
			empty++
		}
	}
	if empty == 0 {
		t.Error("expected empty buckets between samples")
	}
	if f.Channels[0].Envelope(f, 1, 1, 4) != nil {
		t.Error("empty window should give no buckets")
	}
}

func TestSuggest(t *testing.T) {
	f := &Frame{
		Time: []float64{0, 1},
		Channels: []*Channel{
			{Name: "Ambient pressure", Values: []float64{1, 1}},
			{Name: "Gear", Values: []float64{3, 3}},
			{Name: "Throttle", Values: []float64{10, 90}},
			{Name: "Boost target", Values: []float64{1, 22}},
			{Name: "Boost actual", Values: []float64{1, 20}},
			{Name: "Engine speed", Values: []float64{2000, 6000}},
			{Name: "Empty", Values: []float64{nan, nan}},
		},
	}
	got := f.Suggest(3)
	want := []int{5, 4, 2} // rpm, measured boost, throttle: in priority order
	if len(got) != len(want) {
		t.Fatalf("Suggest = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Suggest = %v, want %v", got, want)
		}
	}
	// With nothing recognisable it falls back to channels that change.
	g := &Frame{Time: []float64{0, 1}, Channels: []*Channel{
		{Name: "a", Values: []float64{1, 1}}, {Name: "b", Values: []float64{1, 2}}, {Name: "c", Values: []float64{nan, nan}},
	}}
	if s := g.Suggest(2); len(s) != 2 || s[0] != 1 || s[1] != 0 {
		t.Errorf("fallback Suggest = %v, want [1 0]", s)
	}
}
