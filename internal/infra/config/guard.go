package config

import (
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
	m, err := load(r.configFile())
	if err != nil {
		return nil, err
	}
	v, ok := m["guardrails"]
	if !ok || v == nil {
		return nil, nil
	}
	gm, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: guardrails: should be a map of families", r.configFile())
	}
	out := map[explain.Family]guard.Limit{}
	for name, lv := range gm {
		fam, ok := guardFamilies[strings.ToLower(name)]
		if !ok {
			return nil, fmt.Errorf("%s: guardrails.%s: not a family (ignition, fuel, boost, torque, pedal)", r.configFile(), name)
		}
		lm, ok := lv.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s: guardrails.%s: should be a map", r.configFile(), name)
		}
		var l guard.Limit
		for k, x := range lm {
			f, ok := number(x)
			if !ok || f < 0 {
				return nil, fmt.Errorf("%s: guardrails.%s.%s: should be a number ≥ 0", r.configFile(), name, k)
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
				return nil, fmt.Errorf("%s: guardrails.%s.%s: use step, cap, step_pct or cap_pct", r.configFile(), name, k)
			}
		}
		out[fam] = l
	}
	return out, nil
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
