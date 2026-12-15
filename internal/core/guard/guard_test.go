package guard

import (
	"math"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
)

func ign(cells ...Cell) Proposal {
	return Proposal{Param: "Ignition base", Family: explain.Ignition, Unit: "°", Cells: cells}
}

func ctx() Context { return Context{Lo: -20, Hi: 60} }

func wantReject(t *testing.T, name string, got []Problem, want string) {
	t.Helper()
	if len(got) == 0 {
		t.Fatalf("%s: passed, want a problem with %q", name, want)
	}
	for _, p := range got {
		if strings.Contains(p.Why, want) {
			return
		}
	}
	t.Errorf("%s: problems %v, want one with %q", name, got, want)
}

func TestCheckPasses(t *testing.T) {
	p := ign(Cell{0, 0, 30, 30, 28.5}, Cell{0, 1, 31, 30, 29})
	if got := Check(p, ctx(), Defaults()); len(got) != 0 {
		t.Errorf("problems: %v", got)
	}
}

func TestStepLimits(t *testing.T) {
	lim := Defaults()
	// Ignition: ±2° a step, absolute.
	wantReject(t, "ignition step", Check(ign(Cell{0, 0, 30, 30, 27.5}), ctx(), lim), "at most 2° a step")
	// Fuel: ±5 % of the current value.
	fuel := Proposal{Param: "Fuel map", Family: explain.Fuel, Unit: "mg/stk", Cells: []Cell{{0, 0, 100, 100, 104.9}}}
	if got := Check(fuel, ctx0(200), lim); len(got) != 0 {
		t.Errorf("fuel within 5%%: %v", got)
	}
	fuel.Cells[0].New = 106
	wantReject(t, "fuel step", Check(fuel, ctx0(200), lim), "at most 5% a step")
	// Boost in hPa: ±50 hPa; in kPa the same pressure is 5 kPa.
	boost := Proposal{Param: "Boost target", Family: explain.Boost, Unit: "hPa", Cells: []Cell{{0, 0, 2000, 2000, 2060}}}
	wantReject(t, "boost hPa", Check(boost, ctx0(3000), lim), "at most 50 hPa a step")
	boost.Unit, boost.Cells[0] = "kPa", Cell{0, 0, 200, 200, 204}
	if got := Check(boost, ctx0(300), lim); len(got) != 0 {
		t.Errorf("4 kPa: %v", got)
	}
	boost.Cells[0].New = 206
	wantReject(t, "boost kPa", Check(boost, ctx0(300), lim), "at most 5 kPa a step")
	// A boost parameter without a pressure unit (wastegate duty) is limited by percent.
	duty := Proposal{Param: "WGDC base", Family: explain.Boost, Unit: "%", Cells: []Cell{{0, 0, 80, 80, 90}}}
	wantReject(t, "duty", Check(duty, ctx0(100), lim), "at most 5% a step")
	// A relative limit can't move a zero.
	duty.Cells[0] = Cell{0, 0, 0, 0, 1}
	wantReject(t, "zero", Check(duty, ctx0(100), lim), "is 0")
}

func ctx0(hi float64) Context { return Context{Lo: 0, Hi: hi} }

func TestCumulativeCap(t *testing.T) {
	lim := Defaults()
	// 2° a step, but at most 6° from stock in all.
	wantReject(t, "past cap", Check(ign(Cell{0, 0, 25, 30, 23.5}), ctx(), lim), "at most 6° from stock")
	// Already past the cap by the user's own hand: moving back toward stock passes.
	if got := Check(ign(Cell{0, 0, 40, 30, 38}), ctx(), lim); len(got) != 0 {
		t.Errorf("toward stock: %v", got)
	}
}

func TestDirection(t *testing.T) {
	c := ctx()
	c.Direction = Down
	c.Because = "fixing knock may only retard timing"
	wantReject(t, "up when down", Check(ign(Cell{0, 0, 30, 30, 31}), c, Defaults()), "fixing knock may only retard timing")
	c.Direction, c.Because = Up, ""
	wantReject(t, "down when up", Check(ign(Cell{0, 0, 30, 30, 29}), c, Defaults()), "may only raise")
	if Down.String() != "lower" || Up.String() != "raise" || Any.String() != "either way" {
		t.Error("direction names")
	}
}

func TestNeverTouched(t *testing.T) {
	for _, p := range []Proposal{
		{Param: "Rev limiter", Family: explain.Limiter},
		{Param: "Knock threshold", Family: explain.Knock},
		{Param: "Component protection lambda", Family: explain.Fuel},
		{Param: "EGT protection enrichment", Family: explain.Fuel},
		{Param: "Catalyst heating timing", Family: explain.Ignition},
		{Param: "EGR rate", Family: explain.Boost},
		{Param: "DPF regeneration", Family: explain.Fuel},
		{Param: "Mystery 7", Family: explain.Unknown},
	} {
		p.Cells = []Cell{{0, 0, 1, 1, 1.01}}
		got := Check(p, ctx(), Defaults())
		if len(got) == 0 || !got[0].Never && p.Family != explain.Unknown {
			t.Errorf("%s: %v, want never", p.Param, got)
		}
	}
	if !Never("Overtemp protection", explain.Fuel) || Never("Fuel map", explain.Fuel) {
		t.Error("Never")
	}
}

func TestLockedLimitsCellsAndRepresentable(t *testing.T) {
	c := ctx()
	c.Locked = true
	wantReject(t, "locked", Check(ign(Cell{0, 0, 30, 30, 29}), c, Defaults()), "locked")
	c = Context{Lo: 0, Hi: 29.5}
	wantReject(t, "above max", Check(ign(Cell{0, 0, 29, 29, 30}), c, Defaults()), "above the definition's maximum 29.5")
	c = Context{Lo: 29.5, Hi: 40}
	wantReject(t, "below min", Check(ign(Cell{0, 0, 30, 30, 29}), c, Defaults()), "below the definition's minimum 29.5")
	c = ctx()
	c.Allowed = func(r, col int) bool { return r == 0 && col <= 1 }
	wantReject(t, "cells", Check(ign(Cell{3, 3, 30, 30, 29}), c, Defaults()), "not near the cells the findings cover")
	c = ctx()
	c.ReadOnly = "its equation can't be inverted"
	wantReject(t, "read-only", Check(ign(Cell{0, 0, 30, 30, 29}), c, Defaults()), "can't be inverted")
	wantReject(t, "empty", Check(ign(), ctx(), Defaults()), "changes nothing")
	wantReject(t, "nan", Check(ign(Cell{0, 0, 30, 30, nan()}), ctx(), Defaults()), "not a number")
}

func TestUnchangedCellsAreDropped(t *testing.T) {
	p := ign(Cell{0, 0, 30, 30, 30}, Cell{0, 1, 30, 30, 29})
	got, probs := Clean(p, ctx(), Defaults())
	if len(probs) != 0 || len(got.Cells) != 1 || got.Cells[0].Col != 1 {
		t.Errorf("clean: %+v %v", got, probs)
	}
}

func TestLimitsCanOnlyBeLowered(t *testing.T) {
	lim := Defaults()
	lowered, notes := lim.With(map[explain.Family]Limit{
		explain.Ignition: {AbsStep: 1, AbsCap: 3},
		explain.Fuel:     {RelStep: 20, RelCap: 50}, // above the ceiling
		explain.Limiter:  {AbsStep: 100},            // never touched: ignored
	})
	if lowered[explain.Ignition].AbsStep != 1 || lowered[explain.Ignition].AbsCap != 3 {
		t.Errorf("ignition: %+v", lowered[explain.Ignition])
	}
	if lowered[explain.Fuel] != lim[explain.Fuel] {
		t.Errorf("fuel raised: %+v", lowered[explain.Fuel])
	}
	if _, ok := lowered[explain.Limiter]; ok {
		t.Error("limiter got a limit")
	}
	if len(notes) != 2 || !strings.Contains(strings.Join(notes, "\n"), "can't be raised") || !strings.Contains(strings.Join(notes, "\n"), "never") {
		t.Errorf("notes: %v", notes)
	}
	wantReject(t, "lowered", Check(ign(Cell{0, 0, 30, 30, 28.5}), ctx(), lowered), "at most 1° a step")
}

func TestProblemText(t *testing.T) {
	got := Check(ign(Cell{2, 3, 30, 30, 26}), ctx(), Defaults())
	if len(got) == 0 || got[0].String() != "Ignition base: cell row 3, column 4: 26 is 4° from 30, at most 2° a step" {
		t.Errorf("text: %v", got)
	}
	whole := Problem{Param: "Fuel", Why: "it's locked", Row: -1}
	if whole.String() != "Fuel: it's locked" {
		t.Errorf("whole: %q", whole.String())
	}
}

func nan() float64 { return math.NaN() }

func TestMaxStep(t *testing.T) {
	l := Defaults()
	for _, c := range []struct {
		name             string
		f                explain.Family
		unit             string
		cur, stock, want float64
		dir              Direction
	}{
		{"ignition step", explain.Ignition, "°", 30, 30, 2, Down},
		{"ignition near cap", explain.Ignition, "°", 25, 30, 1, Down},
		{"ignition past cap", explain.Ignition, "°", 20, 30, 0, Down},
		{"fuel relative", explain.Fuel, "λ", 0.8, 0.8, 0.04, Down},
		{"boost kPa", explain.Boost, "kPa", 200, 200, 5, Up},
		{"either way", explain.Ignition, "°", 31, 30, 2, Any},
		{"no limit", explain.Limiter, "rpm", 6500, 6500, 0, Down},
	} {
		if got := l.MaxStep(c.f, c.unit, c.cur, c.stock, c.dir); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestDescribe(t *testing.T) {
	l := Defaults()
	for _, c := range []struct {
		f          explain.Family
		unit, want string
	}{
		{explain.Ignition, "°", "at most 2° a step and 6° from stock in all"},
		{explain.Boost, "kPa", "at most 5 kPa a step and 20 kPa from stock in all"},
		{explain.Fuel, "λ", "at most 5% of the current value a step and 15% of stock in all"},
		{explain.Limiter, "rpm", "no changes allowed"},
	} {
		if got := l.Describe(c.f, c.unit); got != c.want {
			t.Errorf("%s: %q, want %q", c.f, got, c.want)
		}
	}
}

func TestExpertBounds(t *testing.T) {
	d := Defaults()
	got, notes := d.Expert(map[explain.Family]Limit{
		explain.Ignition: {AbsStep: 3, AbsCap: 50}, // cap past the hard ceiling
		explain.Fuel:     {RelStep: 1},             // lower than the default: kept lower
		explain.Knock:    {AbsStep: 1},             // never touched
	})
	if got[explain.Ignition].AbsStep != 3 || got[explain.Ignition].AbsCap != HardCeilings()[explain.Ignition].AbsCap {
		t.Errorf("ignition: %+v", got[explain.Ignition])
	}
	if got[explain.Fuel].RelStep != 1 || got[explain.Fuel].RelCap != d[explain.Fuel].RelCap {
		t.Errorf("fuel: %+v", got[explain.Fuel])
	}
	if _, ok := got[explain.Knock]; ok {
		t.Error("knock control can't get limits")
	}
	if len(notes) != 2 || !strings.Contains(notes[0], "hard ceiling") || !strings.Contains(notes[1], "never touch") {
		t.Errorf("notes: %q", notes)
	}
	if d[explain.Ignition].AbsStep != 2 {
		t.Error("Expert changed the receiver")
	}
	for f, h := range HardCeilings() {
		c := d[f]
		if h.AbsStep < c.AbsStep || h.AbsCap < c.AbsCap || h.RelStep < c.RelStep || h.RelCap < c.RelCap {
			t.Errorf("%s: hard ceiling below the default", f)
		}
	}
}

func TestExpertPhrase(t *testing.T) {
	if got := ExpertPhrase(explain.Ignition, Limit{AbsStep: 3, AbsCap: 8}); got != "widen ignition timing to 3 a step and 8 in all" {
		t.Errorf("abs: %q", got)
	}
	if got := ExpertPhrase(explain.Fuel, Limit{RelStep: 7, RelCap: 20}); got != "widen fuelling to 7% a step and 20% in all" {
		t.Errorf("rel: %q", got)
	}
}

func TestScale(t *testing.T) {
	half := Defaults().Scale(0.5)
	if half[explain.Ignition] != (Limit{AbsStep: 1, AbsCap: 3, RelStep: 2.5, RelCap: 7.5}) {
		t.Errorf("half: %+v", half[explain.Ignition])
	}
	if Defaults().Scale(2)[explain.Boost] != Defaults()[explain.Boost] {
		t.Error("Scale never widens")
	}
}
