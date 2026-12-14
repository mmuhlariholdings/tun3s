package explain

import (
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/definition"
)

func scalar(id, title, unit string, cats []string, addr int64) *definition.Scalar {
	return &definition.Scalar{
		Common: definition.Common{ID: definition.ID(id), Title: title, Unit: unit, Categories: cats},
		Addr:   addr, Layout: definition.Layout{SizeBits: 16},
	}
}

func table(id, title, unit, xUnit, yUnit string, addr int64) *definition.Table {
	return &definition.Table{
		Common: definition.Common{ID: definition.ID(id), Title: title, Unit: unit},
		X:      definition.Axis{Count: 8, Unit: xUnit},
		Y:      definition.Axis{Count: 8, Unit: yUnit},
		Data:   definition.Grid{Addr: addr, Rows: 8, Cols: 8, Layout: definition.Layout{SizeBits: 16}},
	}
}

func TestFamilies(t *testing.T) {
	for _, c := range []struct {
		p      definition.Parameter
		family Family
		says   []string
	}{
		{table("a", "Boost target", "hPa", "%", "rpm", 0x100), Boost, []string{"boost", "rpm"}},
		{table("b", "WGDC base", "%", "rpm", "hPa", 0x200), Boost, []string{"wastegate"}},
		{table("c", "Lambda target", "λ", "%", "rpm", 0x300), Fuel, []string{"lambda"}},
		{table("d", "Ignition timing main", "°CRK", "%", "rpm", 0x400), Ignition, []string{"degrees"}},
		{scalar("e", "Knock retard limit", "°", nil, 0x500), Knock, []string{"knock"}},
		{table("f", "Torque limit by gear", "Nm", "gear", "rpm", 0x600), Torque, []string{"gear"}},
		{scalar("g", "Rev limiter", "rpm", nil, 0x700), Limiter, []string{"engine speed"}},
		{scalar("h", "Max coolant temp", "°C", []string{"Limits"}, 0x710), Limiter, []string{"temperature"}},
		{scalar("i", "Idle speed (warm)", "rpm", nil, 0x720), Idle, nil},
		{table("j", "Pedal map", "%", "%", "rpm", 0x800), Pedal, []string{"pedal"}},
		{scalar("k", "Injector flow rate", "cc/min", nil, 0x900), Fuel, []string{"injector"}},
		{scalar("l", "Speed limiter", "km/h", nil, 0x910), Limiter, []string{"road speed"}},
	} {
		e := Explain(nil, c.p)
		if e.Family != c.family {
			t.Errorf("%s: family %q, want %q (reasons %v)", c.p.Base().Title, e.Family, c.family, e.Reasons)
		}
		if !e.Guess || len(e.Reasons) == 0 {
			t.Errorf("%s: a heuristic answer must be a labelled guess with reasons: %+v", c.p.Base().Title, e)
		}
		low := strings.ToLower(e.Summary)
		for _, w := range c.says {
			if !strings.Contains(low, w) {
				t.Errorf("%s: summary lacks %q: %s", c.p.Base().Title, w, e.Summary)
			}
		}
		if e.Article == "" {
			t.Errorf("%s: no article", c.p.Base().Title)
		}
	}
}

func TestUnknownAndDescription(t *testing.T) {
	e := Explain(nil, scalar("x", "ZZ_FAC_17", "", nil, 0x10))
	if e.Family != Unknown || !e.Guess || !strings.Contains(e.Summary, "can't tell") {
		t.Errorf("unknown: %+v", e)
	}
	s := scalar("y", "Boost cut threshold", "hPa", nil, 0x20)
	s.Description = "Fuel is cut above this pressure."
	e = Explain(nil, s)
	if e.Guess || e.Description != "Fuel is cut above this pressure." || e.Family != Boost {
		t.Errorf("described: %+v", e)
	}
}

func TestCustomTemplates(t *testing.T) {
	stock := []definition.Parameter{
		table("a", "Boost target", "hPa", "%", "rpm", 0x400),
		scalar("b", "Rev limiter", "rpm", nil, 0x110),
		scalar("c", "Speed limiter", "km/h", nil, 0x120),
		scalar("d", "Idle speed", "rpm", nil, 0x130),
		scalar("e", "Max coolant temp", "°C", nil, 0x140),
	}
	custom := table("z", "Custom map 1", "", "", "", 0x100) // 8x8x2 bytes: over b, c, d and e
	d := &definition.Definition{Params: append(stock, custom, scalar("t", "Template", "", []string{"Custom"}, 0))}

	e := Explain(d, custom)
	if !e.Custom || !has(e.CustomReasons, "custom") || !has(e.CustomReasons, "overlaps 4 other parameters") {
		t.Errorf("custom map: %+v", e)
	}
	e = Explain(d, d.Params[6])
	if !e.Custom || !has(e.CustomReasons, "address 0") || !has(e.CustomReasons, "category") {
		t.Errorf("template at 0: %+v", e)
	}
	e = Explain(d, stock[1])
	if e.Custom {
		t.Errorf("a normal scalar inside a custom map's range is not custom: %+v", e.CustomReasons)
	}
	e = Explain(d, stock[0])
	if e.Custom {
		t.Errorf("one overlap doesn't make a stock map custom: %+v", e.CustomReasons)
	}
}

func has(list []string, sub string) bool {
	for _, s := range list {
		if strings.Contains(strings.ToLower(s), strings.ToLower(sub)) {
			return true
		}
	}
	return false
}
