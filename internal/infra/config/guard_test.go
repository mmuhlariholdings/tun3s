package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
	"github.com/mmuhlariholdings/tun3s/internal/core/guard"
)

func TestGuardLimits(t *testing.T) {
	dir := t.TempDir()
	r := Registry{P: Paths{Config: dir}}
	if l, err := r.GuardLimits(); err != nil || l != nil {
		t.Fatalf("no config: %v %v", l, err)
	}
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("guardrails:\n  Ignition: {step: 1, cap: 4.5}\n  fuel: {step_pct: 3, cap_pct: 10}\n")
	l, err := r.GuardLimits()
	if err != nil {
		t.Fatal(err)
	}
	if l[explain.Ignition] != (guard.Limit{AbsStep: 1, AbsCap: 4.5}) || l[explain.Fuel] != (guard.Limit{RelStep: 3, RelCap: 10}) {
		t.Errorf("limits: %+v", l)
	}
	for yaml, want := range map[string]string{
		"guardrails: 3\n":                     "map of families",
		"guardrails:\n  knock: {step: 1}\n":   "not a family",
		"guardrails:\n  boost: 5\n":           "should be a map",
		"guardrails:\n  boost: {step: -1}\n":  "number ≥ 0",
		"guardrails:\n  boost: {step: big}\n": "number ≥ 0",
		"guardrails:\n  boost: {limit: 1}\n":  "use step",
	} {
		write(yaml)
		if _, err := r.GuardLimits(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", yaml, err, want)
		}
	}
}

func TestExpertBounds(t *testing.T) {
	dir := t.TempDir()
	r := Registry{P: Paths{Config: dir}}
	if l, err := r.ExpertBounds(); err != nil || l != nil {
		t.Fatalf("no config: %v %v", l, err)
	}
	ign := guard.Limit{AbsStep: 3, AbsCap: 8}
	if err := r.SaveExpertBound(explain.Ignition, ign, "widen it"); !errors.Is(err, ErrNotConfirmed) || !strings.Contains(err.Error(), "widen ignition timing to 3 a step and 8 in all") {
		t.Errorf("unconfirmed: %v", err)
	}
	if err := r.SaveExpertBound(explain.Ignition, ign, "  Widen ignition timing to 3 a step  and 8 in all "); err != nil {
		t.Fatal(err)
	}
	if err := r.SaveExpertBound(explain.Fuel, guard.Limit{RelStep: 7, RelCap: 20}, "widen fuelling to 7% a step and 20% in all"); err != nil {
		t.Fatal(err)
	}
	if err := r.SaveExpertBound(explain.Knock, ign, ""); err == nil {
		t.Error("knock control has no bounds to widen")
	}
	l, err := r.ExpertBounds()
	if err != nil || l[explain.Ignition] != ign || l[explain.Fuel] != (guard.Limit{RelStep: 7, RelCap: 20}) {
		t.Fatalf("bounds %+v %v", l, err)
	}
	// Editing the numbers without typing the phrase again widens nothing.
	b, _ := os.ReadFile(filepath.Join(dir, "config.yaml"))
	edited := strings.Replace(string(b), "cap: 8", "cap: 10", 1)
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ExpertBounds(); err == nil || !strings.Contains(err.Error(), "nothing is widened") {
		t.Errorf("edited: %v", err)
	}
	if err := r.SaveExpertBound(explain.Ignition, guard.Limit{}, ""); err != nil {
		t.Fatal(err)
	}
	if err := r.SaveExpertBound(explain.Fuel, guard.Limit{}, ""); err != nil {
		t.Fatal(err)
	}
	if l, err := r.ExpertBounds(); err != nil || l != nil {
		t.Errorf("cleared: %+v %v", l, err)
	}
	if f, ok := GuardFamily(" Boost "); !ok || f != explain.Boost {
		t.Errorf("family: %v %v", f, ok)
	}
}
