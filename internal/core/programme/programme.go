// Package programme defines tuning programmes (ADR-0024 §3): a goal plus
// its rules — the parameter families it may touch, the direction they may
// move, the log channels it needs, what counts as a clean log, and when it
// is done. A programme runs as a loop the user drives: declare, log, check,
// propose one step, review and flash, repeat or stop. This package holds
// the rules; app runs the loop.
//
// Nothing here makes a tune safe: tun3s can't judge that (SPEC §9.6).
package programme

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
	"github.com/mmuhlariholdings/tun3s/internal/core/finding"
	"github.com/mmuhlariholdings/tun3s/internal/core/guard"
)

// ID names a programme.
type ID string

// The programmes, least risk first. Better launch and More power wait for
// a later milestone (SPEC open question 22).
const (
	Fix       ID = "fix"
	Wheelspin ID = "wheelspin"
	Throttle  ID = "throttle"
)

// Programme is a goal and its rules.
type Programme struct {
	ID     ID
	Title  string
	Goal   string
	Risk   int              // 1 is the least
	Logs   string           // the pulls to log for each step
	Target string           // what done means
	Fams   []explain.Family // the families it may touch; nil: those the findings name
	Needs  []string         // semantic channels; "knock" is met by knock_cyl[n] too
}

var catalogue = []Programme{
	{
		ID: Fix, Title: "Fix log issues", Risk: 1,
		Goal:   "Clear what the log shows: knock, timing pulled, lean, boost off target. Only ever more conservative.",
		Logs:   "Log the conditions where the issue showed, the same way as before.",
		Target: "Done when the log shows nothing to fix.",
		Needs:  []string{"rpm"},
	},
	{
		ID: Wheelspin, Title: "Less wheelspin", Risk: 2,
		Goal:   "Smoother torque delivery in the low gears, by lowering torque, boost and pedal demand where the wheels spun.",
		Logs:   "Log full-throttle pulls from low speed in 1st, 2nd and 3rd gear, on the same road surface each time.",
		Target: "Done when the log shows no wheelspin.",
		Fams:   []explain.Family{explain.Torque, explain.Boost, explain.Pedal},
		Needs:  []string{"rpm", "gear", "speed"},
	},
	{
		ID: Throttle, Title: "Throttle response", Risk: 3,
		Goal:   "Change how the pedal feels: sharper raises the pedal map's part-pedal demand, softer lowers it.",
		Logs:   "Log gentle and medium pedal inputs through the rev range, in a middle gear, with the pedal channel.",
		Target: "A log can't measure feel: it steps until you stop it or it reaches its cap.",
		Fams:   []explain.Family{explain.Pedal},
		Needs:  []string{"rpm", "throttle"},
	},
}

// All lists the programmes, least risk first.
func All() []Programme { return append([]Programme(nil), catalogue...) }

// Lookup finds a programme by ID or title, ignoring case.
func Lookup(name string) (Programme, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, p := range catalogue {
		if string(p.ID) == n || strings.ToLower(p.Title) == n {
			return p, true
		}
	}
	return Programme{}, false
}

// Programme returns the programme the ID names (the zero Programme for an
// unknown ID).
func (id ID) Programme() Programme {
	p, _ := Lookup(string(id))
	return p
}

// Touches reports whether the programme may change parameters of family f.
// Fix may touch any family the findings name, which app works out; families
// no proposal may touch stay off-limits in guard.
func (id ID) Touches(f explain.Family) bool { return id.Programme().Touches(f) }

// Touches reports whether p may change parameters of family f.
func (p Programme) Touches(f explain.Family) bool {
	if p.Fams == nil {
		return f != explain.Unknown
	}
	for _, x := range p.Fams {
		if x == f {
			return true
		}
	}
	return false
}

// --- declaration ----------------------------------------------------------------

// Declaration is what tun3s can't know about the car (ADR-0024 §3): it
// narrows the limits and goes into every prompt.
type Declaration struct {
	Fuel      string `json:"fuel,omitempty"`      // "98 RON", "E30"
	Hardware  string `json:"hardware,omitempty"`  // turbo, intercooler, intake, exhaust, fuel pump
	Condition string `json:"condition,omitempty"` // mileage, known faults
	Use       string `json:"use,omitempty"`       // road, track, towing
	Feel      string `json:"feel,omitempty"`      // throttle response: sharper or softer
}

// Missing lists the general questions left unanswered.
func (p Programme) Missing(d Declaration) []string {
	var out []string
	for _, q := range []struct{ name, v string }{
		{"fuel", d.Fuel}, {"hardware", d.Hardware}, {"condition", d.Condition}, {"use", d.Use},
	} {
		if strings.TrimSpace(q.v) == "" {
			out = append(out, q.name)
		}
	}
	return out
}

// Scale is the share of the guardrails' limits the programme uses: half
// while any question is unanswered (missing answers mean the conservative
// caps), all of them once every one is.
func (p Programme) Scale(d Declaration) float64 {
	if len(p.Missing(d)) > 0 {
		return 0.5
	}
	return 1
}

// Validate checks the answers a programme can't start without.
func (p Programme) Validate(d Declaration) error {
	if p.ID == Throttle {
		switch feel(d) {
		case "sharper", "softer":
		case "":
			return errors.New("throttle response needs a feel: sharper or softer")
		default:
			return fmt.Errorf("feel %q: use sharper or softer", d.Feel)
		}
	}
	return nil
}

func feel(d Declaration) string { return strings.ToLower(strings.TrimSpace(d.Feel)) }

// Summary is the declaration in one line, for prompts and status.
func (d Declaration) Summary() string {
	var parts []string
	for _, q := range []struct{ name, v string }{
		{"fuel", d.Fuel}, {"hardware", d.Hardware}, {"condition", d.Condition}, {"use", d.Use}, {"feel", d.Feel},
	} {
		if v := strings.TrimSpace(q.v); v != "" {
			parts = append(parts, q.name+": "+v)
		}
	}
	if len(parts) == 0 {
		return "nothing declared"
	}
	return strings.Join(parts, "; ")
}

// Direction is the way the programme may move family f, and why. ok is
// false when the programme has no rule of its own for f: Fix leaves it to
// the finding being fixed, and other programmes don't touch f.
func (p Programme) Direction(f explain.Family, d Declaration) (dir guard.Direction, why string, ok bool) {
	if p.ID == Fix || !p.Touches(f) {
		return guard.Any, "", false
	}
	switch p.ID {
	case Wheelspin:
		return guard.Down, "less wheelspin may only lower torque, boost or pedal demand", true
	case Throttle:
		if feel(d) == "softer" {
			return guard.Down, "a softer pedal may only lower pedal demand", true
		}
		return guard.Up, "a sharper pedal may only raise pedal demand", true
	}
	return guard.Any, "", false
}

// --- checking a log -------------------------------------------------------------

// MinSamples is the fewest samples a usable log has.
const MinSamples = 50

// LogInfo is what Check needs from a log: its semantic channels, its
// length and its findings.
type LogInfo struct {
	Channels map[string]bool
	Samples  int
	Findings finding.Result
}

// Check is whether a log can drive a step.
type Check struct {
	Usable   bool
	Missing  []string // required channels the log lacks
	TooShort bool
	Clean    bool              // no knock, timing pulled, lean, or intake temperature out of range
	Dirty    []finding.Finding // what makes it not clean
}

// Check tests a log against the programme: usable (its channels, enough
// samples) and clean. A log that isn't clean turns the programme into
// fixing it first.
func (p Programme) Check(l LogInfo) Check {
	var c Check
	for _, need := range p.Needs {
		if !has(l.Channels, need) {
			c.Missing = append(c.Missing, need)
		}
	}
	c.TooShort = l.Samples < MinSamples
	c.Usable = len(c.Missing) == 0 && !c.TooShort
	for _, f := range l.Findings.Findings {
		if dirty(f) {
			c.Dirty = append(c.Dirty, f)
		}
	}
	c.Clean = len(c.Dirty) == 0
	return c
}

func has(chans map[string]bool, need string) bool {
	if chans[need] {
		return true
	}
	if need == "knock" || need == "timing" {
		for c := range chans {
			if strings.HasPrefix(c, need+"_cyl[") {
				return true
			}
		}
	}
	return false
}

// dirty reports whether a finding makes a log unfit to step from: knock or
// timing pulled, lean, or intake temperature out of range.
func dirty(f finding.Finding) bool {
	switch f.Kind {
	case finding.Knock, finding.TimingPull, finding.Lean:
		return true
	case finding.HeatSoak:
		return f.Severity == finding.Severe
	}
	return false
}

// Why explains a check that failed, or "" for a usable, clean log.
func (c Check) Why() string {
	switch {
	case len(c.Missing) > 0:
		return "the log has no " + strings.Join(c.Missing, ", ") + " channel: log it, or map it with a profile, and try again"
	case c.TooShort:
		return fmt.Sprintf("the log is too short: it needs at least %d samples", MinSamples)
	case !c.Clean:
		var t []string
		for _, f := range c.Dirty {
			t = append(t, f.Title)
		}
		return "the log isn't clean (" + strings.Join(t, ", ") + "): fix that first"
	}
	return ""
}

// --- comparing logs ---------------------------------------------------------------

// Seen is a finding as a run keeps it between steps.
type Seen struct {
	Kind   finding.Kind `json:"kind"`
	Title  string       `json:"title"`
	Peak   float64      `json:"peak"`
	Severe bool         `json:"severe,omitempty"`
}

// Summarize keeps what Compare and Reached need from a result.
func Summarize(r finding.Result) []Seen {
	out := make([]Seen, 0, len(r.Findings))
	for _, f := range r.Findings {
		out = append(out, Seen{Kind: f.Kind, Title: f.Title, Peak: f.Peak, Severe: f.Severity == finding.Severe})
	}
	return out
}

// Regression is a finding that is new, or more than a tenth worse, since
// the last step's log.
type Regression struct {
	Kind     finding.Kind
	Title    string
	Was, Now float64
	New      bool
}

func (r Regression) String() string {
	if r.New {
		return r.Title + " (new)"
	}
	return fmt.Sprintf("%s (%s → %s)", r.Title, num(r.Was), num(r.Now))
}

func num(v float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

// regresses are the kinds that count as a regression: new knock, lean or
// overshoot (ADR-0024 §3).
var regresses = map[finding.Kind]bool{
	finding.Knock: true, finding.TimingPull: true, finding.Lean: true, finding.BoostOver: true,
}

// Compare lists what got worse from prev to cur.
func Compare(prev, cur []Seen) []Regression {
	was := map[string]Seen{}
	for _, s := range prev {
		was[s.Title] = s
	}
	var out []Regression
	for _, s := range cur {
		if !regresses[s.Kind] {
			continue
		}
		p, ok := was[s.Title]
		switch {
		case !ok:
			out = append(out, Regression{Kind: s.Kind, Title: s.Title, Now: s.Peak, New: true})
		case worse(p.Peak, s.Peak):
			out = append(out, Regression{Kind: s.Kind, Title: s.Title, Was: p.Peak, Now: s.Peak})
		}
	}
	return out
}

func worse(was, now float64) bool {
	if was < 0 {
		was, now = -was, -now
	}
	return now > was*1.1
}

// Reached reports whether the latest log meets the programme's target, and
// says so. Throttle response has no target a log can show.
func (p Programme) Reached(cur []Seen) (bool, string) {
	switch p.ID {
	case Fix:
		if len(cur) == 0 {
			return true, "the log shows nothing to fix"
		}
	case Wheelspin:
		for _, s := range cur {
			if s.Kind == finding.Wheelspin {
				return false, ""
			}
		}
		return true, "the log shows no wheelspin"
	}
	return false, ""
}
