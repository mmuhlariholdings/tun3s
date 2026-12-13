// Package explain says, offline, what a parameter probably is: from the
// definition's own description when there is one, otherwise from
// heuristics over its name, categories, unit and axes. Every heuristic
// answer is labelled a guess and carries its reasons. It also flags
// parameters that look like custom or template entries rather than the
// definition's normal maps (SPEC M8).
package explain

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/mmuhlariholdings/tun3s/internal/core/definition"
)

// Family is the kind of thing a parameter controls.
type Family string

const (
	Unknown  Family = ""
	Boost    Family = "Boost"
	Fuel     Family = "Fuelling"
	Ignition Family = "Ignition timing"
	Knock    Family = "Knock control"
	Torque   Family = "Torque"
	Pedal    Family = "Pedal and throttle"
	Limiter  Family = "Limiter"
	Idle     Family = "Idle"
)

// Explanation is what Explain found.
type Explanation struct {
	Family      Family
	Summary     string   // what a parameter of this family does, in plain words
	Description string   // the definition's own description, if any
	Guess       bool     // true unless the description says what it is
	Reasons     []string // why the family was chosen
	Article     string   // the help-centre article to read next (docs/learn ID)

	Custom        bool     // looks like a custom or template entry
	CustomReasons []string // why
}

// clue is a pattern that votes for a family.
type clue struct {
	family Family
	re     *regexp.Regexp
	why    string
}

func words(family Family, why string, pattern string) clue {
	return clue{family, regexp.MustCompile(`(?i)` + pattern), why}
}

// Name and category clues, strongest first: knock control decides over
// "limit", and "limit" over the quantity limited, unless the unit agrees
// with that quantity.
var nameClues = []clue{
	words(Knock, "the name mentions knock", `knock|\bklr\b|detonat`),
	words(Limiter, "the name says it limits something", `\b(limit(er)?|max(imum)?|cut(off)?|cap)\b`),
	words(Boost, "the name mentions wastegate control", `wastegate|\bwgdc\b|\bwg\b`),
	words(Boost, "the name mentions boost or charge pressure", `boost|turbo|charge press|manifold press|\bmap\s*target`),
	words(Fuel, "the name mentions lambda or fuel", `lambda|\bafr\b|fuel|inject|enrich|\brail\b|\bstft\b|\bltft\b`),
	words(Ignition, "the name mentions ignition timing", `ignition|\bign\b|timing|spark|advance`),
	words(Torque, "the name mentions torque", `torque|\bnm\b`),
	words(Pedal, "the name mentions the pedal or throttle", `pedal|throttle|accel`),
	words(Idle, "the name mentions idle", `idle`),
}

// Unit clues: weaker, because a unit is shared by many families.
var unitClues = []struct {
	family Family
	units  []string
	why    string
}{
	{Boost, []string{"hpa", "mbar", "kpa", "psi", "bar"}, "the unit is a pressure"},
	{Fuel, []string{"λ", "lambda", "afr", "cc/min", "ml/min", "mg/stk", "mg/hub", "ms"}, "the unit is a mixture or fuel quantity"},
	{Ignition, []string{"°", "°crk", "°kw", "deg", "°btdc"}, "the unit is crank degrees"},
	{Torque, []string{"nm", "lb-ft", "lbft"}, "the unit is a torque"},
}

var articles = map[Family]string{
	Boost: "04-boost", Fuel: "05-fuelling-and-lambda", Ignition: "06-ignition-and-knock", Knock: "06-ignition-and-knock",
	Torque: "03-torque-based-management", Pedal: "03-torque-based-management", Limiter: "07-limiters", Idle: "02-reading-a-map",
	Unknown: "02-reading-a-map",
}

// Explain describes p. d, when given, is used to find overlaps with other
// parameters.
func Explain(d *definition.Definition, p definition.Parameter) Explanation {
	c := p.Base()
	e := Explanation{Description: strings.TrimSpace(c.Description), Guess: true}
	text := c.Title + " " + strings.Join(c.Categories, " ")

	scores := map[Family]int{}
	reasons := map[Family][]string{}
	for i, cl := range nameClues {
		if cl.re.MatchString(text) {
			scores[cl.family] += 10 - i/2 // earlier clues weigh a little more
			reasons[cl.family] = append(reasons[cl.family], cl.why)
		}
	}
	unit := strings.ToLower(strings.TrimSpace(c.Unit))
	for _, uc := range unitClues {
		for _, u := range uc.units {
			if unit == u {
				scores[uc.family] += 4
				reasons[uc.family] = append(reasons[uc.family], uc.why+" ("+c.Unit+")")
			}
		}
	}
	e.Family = best(scores)
	e.Reasons = reasons[e.Family]
	if e.Family == Unknown {
		e.Reasons = []string{"nothing in its name, category or unit matches a known family"}
	}
	if e.Description != "" {
		e.Guess = false
	}
	e.Summary = summary(e.Family, c, p)
	e.Article = articles[e.Family]
	e.Custom, e.CustomReasons = custom(d, p)
	return e
}

// best is the family with the highest score; ties go to the family listed
// first among the name clues.
func best(scores map[Family]int) Family {
	order := map[Family]int{}
	for i, cl := range nameClues {
		if _, ok := order[cl.family]; !ok {
			order[cl.family] = i
		}
	}
	var fams []Family
	for f, s := range scores {
		if s > 0 {
			fams = append(fams, f)
		}
	}
	if len(fams) == 0 {
		return Unknown
	}
	sort.Slice(fams, func(i, j int) bool {
		if scores[fams[i]] != scores[fams[j]] {
			return scores[fams[i]] > scores[fams[j]]
		}
		return order[fams[i]] < order[fams[j]]
	})
	return fams[0]
}

var familyText = map[Family]string{
	Boost:    "It is probably part of boost control: the pressure the turbo builds, its targets and limits, or the wastegate that controls it.",
	Fuel:     "It is probably part of fuelling: the mixture the engine aims for (lambda), or how the ECU delivers fuel through the injectors.",
	Ignition: "It probably sets ignition timing: how many crank degrees before top dead centre the spark fires. More advance gives more torque until the engine knocks.",
	Knock:    "It is probably part of knock control: how the ECU detects knock and how much timing it retards and restores.",
	Torque:   "It probably belongs to the torque model: what torque is requested, allowed or delivered. In torque-based ECUs, torque limits cap everything else.",
	Pedal:    "It probably maps the accelerator pedal or throttle: how a pedal position becomes a torque request or a throttle opening.",
	Idle:     "It probably controls idle: the engine speed or air the ECU holds when you are off the pedal.",
	Unknown:  "tun3s can't tell what this is from its name, unit or category. Look for a description in another definition for the same ECU, or compare it with stock in a log.",
}

func summary(f Family, c *definition.Common, p definition.Parameter) string {
	s := familyText[f]
	if f == Limiter {
		what := "a value"
		switch strings.ToLower(c.Unit) {
		case "rpm", "1/min":
			what = "engine speed"
		case "km/h", "mph":
			what = "road speed"
		case "°c", "°f", "k":
			what = "a temperature"
		case "nm", "lb-ft":
			what = "torque"
		case "hpa", "mbar", "kpa", "psi", "bar":
			what = "a pressure"
		case "%":
			what = "a percentage, such as load or duty"
		}
		s = "It probably limits " + what + ": a bound the ECU enforces to protect the engine or car. Know what it protects before changing it."
	}
	if t, ok := p.(*definition.Table); ok {
		var axes []string
		for _, a := range []definition.Axis{t.Y, t.X} {
			if a.Count > 1 && a.Unit != "" {
				axes = append(axes, axisName(a.Unit))
			}
		}
		if len(axes) > 0 {
			s += " It varies with " + strings.Join(axes, " and ") + "."
		}
	}
	if f != Unknown && c.Unit != "" {
		s += fmt.Sprintf(" Its values are in %s.", c.Unit)
	}
	return s
}

func axisName(unit string) string {
	switch u := strings.ToLower(unit); {
	case u == "rpm" || u == "1/min":
		return "rpm"
	case strings.Contains(u, "gear"):
		return "gear"
	case u == "%":
		return "load or pedal (%)"
	case u == "°c":
		return "temperature"
	case u == "hpa" || u == "mbar" || u == "kpa":
		return "pressure"
	}
	return unit
}

var customRE = regexp.MustCompile(`(?i)\b(custom|template|user|placeholder|unused|untitled|generic|new (table|constant|scalar|flag|map))\b`)

// minOverlaps is how many other parameters a parameter must overlap to
// look like a template laid over the normal maps.
const minOverlaps = 3

// custom reports whether p looks like a custom or template entry.
func custom(d *definition.Definition, p definition.Parameter) (bool, []string) {
	c := p.Base()
	var why []string
	if customRE.MatchString(c.Title) {
		why = append(why, "its name says custom or template")
	}
	for _, cat := range c.Categories {
		if customRE.MatchString(cat) {
			why = append(why, "its category ("+cat+") says custom or template")
			break
		}
	}
	for _, r := range p.Ranges() {
		if r.Start == 0 {
			why = append(why, "it sits at address 0, where definitions put entries not yet placed")
			break
		}
	}
	if d != nil {
		n := 0
		for _, q := range d.Params {
			if q != p && overlap(p.Ranges(), q.Ranges()) {
				n++
			}
		}
		if n >= minOverlaps {
			why = append(why, fmt.Sprintf("it overlaps %d other parameters", n))
		}
	}
	return len(why) > 0, why
}

func overlap(a, b []definition.Range) bool {
	for _, x := range a {
		for _, y := range b {
			if x.Start < y.End && y.Start < x.End {
				return true
			}
		}
	}
	return false
}
