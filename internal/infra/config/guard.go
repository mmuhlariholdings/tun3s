package config

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
	"github.com/mmuhlariholdings/tun3s/internal/core/guard"
)

// guardFamilies names the families the guardrails: section of config.yaml
// may lower limits for.
var guardFamilies = map[string]explain.Family{
	"ignition": explain.Ignition,
	"fuel":     explain.Fuel,
	"boost":    explain.Boost,
	"torque":   explain.Torque,
	"pedal":    explain.Pedal,
}

// GuardLimits reads the guardrails: section of config.yaml (ADR-0024 §2):
//
//	guardrails:
//	  ignition: {step: 1, cap: 4}          # degrees
//	  boost:    {step: 30, cap: 100}       # hPa
//	  fuel:     {step_pct: 3, cap_pct: 10} # percent
//
// The values can only lower tun3s's limits; app ignores raises. A missing
// section is no change.
func (r Registry) GuardLimits() (map[explain.Family]guard.Limit, error) {
	return r.limitSection("guardrails", false)
}

// limitSection reads a section of per-family limits. With confirmed, each
// family also carries the phrase the user typed.
func (r Registry) limitSection(section string, confirmed bool) (map[explain.Family]guard.Limit, error) {
	m, err := load(r.configFile())
	if err != nil {
		return nil, err
	}
	v, ok := m[section]
	if !ok || v == nil {
		return nil, nil
	}
	gm, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: %s: should be a map of families", r.configFile(), section)
	}
	out := map[explain.Family]guard.Limit{}
	for name, lv := range gm {
		where := fmt.Sprintf("%s: %s.%s", r.configFile(), section, name)
		fam, ok := guardFamilies[strings.ToLower(name)]
		if !ok {
			return nil, fmt.Errorf("%s: not a family (ignition, fuel, boost, torque, pedal)", where)
		}
		lm, ok := lv.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s: should be a map", where)
		}
		var l guard.Limit
		phrase := ""
		for k, x := range lm {
			if confirmed && k == "confirmed" {
				phrase, _ = x.(string)
				continue
			}
			f, ok := number(x)
			if !ok || f < 0 {
				return nil, fmt.Errorf("%s.%s: should be a number ≥ 0", where, k)
			}
			switch k {
			case "step":
				l.AbsStep = f
			case "cap":
				l.AbsCap = f
			case "step_pct":
				l.RelStep = f
			case "cap_pct":
				l.RelCap = f
			default:
				return nil, fmt.Errorf("%s.%s: use step, cap, step_pct or cap_pct", where, k)
			}
		}
		if confirmed {
			want := guard.ExpertPhrase(fam, l)
			if !strings.EqualFold(strings.Join(strings.Fields(phrase), " "), want) {
				return nil, fmt.Errorf("%s: confirmed should be %q, typed by you: until it is, nothing is widened", where, want)
			}
		}
		out[fam] = l
	}
	return out, nil
}

// ExpertBounds reads the expert_bounds: section of config.yaml (ADR-0024
// §4): limits widened per family, up to tun3s's hard ceilings, each with
// the phrase the user typed to confirm it:
//
//	expert_bounds:
//	  ignition: {step: 3, cap: 8, confirmed: "widen ignition timing to 3 a step and 8 in all"}
//
// A family whose phrase doesn't match its limits is an error, and app then
// widens nothing.
func (r Registry) ExpertBounds() (map[explain.Family]guard.Limit, error) {
	return r.limitSection("expert_bounds", true)
}

// SaveExpertBound records expert bounds for a family with the phrase the
// user typed, which must be guard.ExpertPhrase's. A zero limit removes the
// family's bounds.
func (r Registry) SaveExpertBound(f explain.Family, l guard.Limit, typed string) error {
	name := ""
	for n, fam := range guardFamilies {
		if fam == f {
			name = n
		}
	}
	if name == "" {
		return fmt.Errorf("%s: proposals may never touch this family, so it has no limits to widen", f)
	}
	m, err := load(r.configFile())
	if err != nil {
		return err
	}
	sec, _ := m["expert_bounds"].(map[string]any)
	if sec == nil {
		sec = map[string]any{}
	}
	if l == (guard.Limit{}) {
		delete(sec, name)
	} else {
		want := guard.ExpertPhrase(f, l)
		if !strings.EqualFold(strings.Join(strings.Fields(typed), " "), want) {
			return fmt.Errorf("%w: type %q to confirm", ErrNotConfirmed, want)
		}
		e := map[string]any{"confirmed": want}
		for k, v := range map[string]float64{"step": l.AbsStep, "cap": l.AbsCap, "step_pct": l.RelStep, "cap_pct": l.RelCap} {
			if v > 0 {
				e[k] = v
			}
		}
		sec[name] = e
	}
	if len(sec) == 0 {
		delete(m, "expert_bounds")
	} else {
		m["expert_bounds"] = sec
	}
	return save(r.configFile(), m)
}

// ErrNotConfirmed is expert bounds without the phrase typed.
var ErrNotConfirmed = errors.New("expert bounds need your typed confirmation")

// GuardFamily is the family a guardrails: or expert_bounds: key names.
func GuardFamily(name string) (explain.Family, bool) {
	f, ok := guardFamilies[strings.ToLower(strings.TrimSpace(name))]
	return f, ok
}

func number(x any) (float64, bool) {
	switch v := x.(type) {
	case int:
		return float64(v), true
	case float64:
		return v, true
	}
	return 0, false
}
