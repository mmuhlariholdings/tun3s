package workbench

import (
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
)

func TestInspectorExplains(t *testing.T) {
	hs := newFixtureHarness(t, 120, 50, true)
	hs.press("/custom<Enter>")
	hs.wantScreen("What is this?", "⚠ Custom or template entry", "it sits at address 0")

	hs = newFixtureHarness(t, 120, 50, true)
	hs.press("/u16 be<Enter>")
	hs.wantScreen("What is this?", "Boost (a guess)", "Read: Boost (Space l a)")
	hs.noScreen("custom or template")
	hs.press("<Space>la")
	hs.wantTab("Help centre")
	hs.wantScreen("Absolute and relative pressure")

	// The demo has no definition: the explainer works from names alone.
	hs = newHarness(t, 120, 40)
	if p := hs.s.target(); p == nil || p.explanation() == nil {
		t.Fatal("the demo's first parameter should have an explanation")
	}
	hs.press("<Space>la")
	if lc := hs.s.activeTab().lc; lc == nil || lc.open < 0 {
		t.Fatal("Space a should open an article")
	}
}

func TestExplanationForDemoParams(t *testing.T) {
	ds := Sample()
	fams := map[explain.Family]int{}
	for _, p := range ds.Params {
		if e := p.explanation(); e != nil {
			fams[e.Family]++
			if e.Custom {
				t.Errorf("%s flagged as custom: %v", p.Name, e.CustomReasons)
			}
		}
	}
	if fams[explain.Boost] == 0 || fams[explain.Ignition] == 0 {
		t.Errorf("demo families = %v, want boost and ignition among them", fams)
	}
	log := &Param{Kind: KindLog}
	if log.explanation() != nil {
		t.Error("logs have no explanation")
	}
	if join([]string{"a", "b", "c"}) != "a, b and c" || join(nil) != "" {
		t.Error("join")
	}
}
