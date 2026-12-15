package config

import (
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
