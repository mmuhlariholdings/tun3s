// Package guard checks proposed edits against tun3s's guardrails before a
// person sees them (ADR-0024 §2): the parameter can be written, the values
// are within the definition's limits, each cell moves no more than a step
// limit and no further from stock than a cap, in the direction the fix
// allows, only in the cells the findings cover, and never in the families
// no proposal may touch (limiters, knock control, component protection,
// emissions systems). A proposal that fails any of them is dropped whole.
//
// Passing doesn't make a proposal safe: tun3s can't judge that (SPEC §9.6).
// The limits are general starting points, not values for any engine.
package guard

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
)

// Cell is one proposed cell: where it is, its value now and in stock, and
// the value proposed, in the parameter's scaled units.
type Cell struct {
	Row, Col            int
	Current, Stock, New float64
}

// Proposal is a change to one parameter.
type Proposal struct {
	Param  string // the parameter's title
	Family explain.Family
	Unit   string
	Cells  []Cell
}

// Direction is the way a fix may move values.
type Direction int

const (
	Any  Direction = iota
	Down           // values may only fall
	Up             // values may only rise
)

func (d Direction) String() string {
	switch d {
	case Down:
		return "lower"
	case Up:
		return "raise"
	}
	return "either way"
}

// Context is what the caller knows about the parameter and the fix.
type Context struct {
	Locked   bool
	ReadOnly string  // why the parameter can't be written, or ""
	Lo, Hi   float64 // the values the definition and the codec allow
	// Direction and Because: the direction rule, and why, for the message.
	Direction Direction
	Because   string
	// Allowed reports whether a cell is near the cells the findings cover;
	// nil allows every cell.
	Allowed func(row, col int) bool
}

// Limit is how far one step and all steps together may move a cell. The
// absolute limits apply in the family's own unit (crank degrees for timing,
// hPa for boost pressure, converted to the parameter's pressure unit);
// otherwise the relative limits apply, in percent of the current value (a
// step) and of stock (the cap).
type Limit struct {
	AbsStep, AbsCap float64
	RelStep, RelCap float64
}

// Limits are the limits per family. A family with no limit can't be
// proposed for.
type Limits map[explain.Family]Limit

// ceilings are the most any limit may be: config can lower limits, not
// raise them past these (ADR-0024 §2). Placeholders until real logs set
// them (SPEC open question 22).
var ceilings = Limits{
	explain.Ignition: {AbsStep: 2, AbsCap: 6, RelStep: 5, RelCap: 15},
	explain.Fuel:     {RelStep: 5, RelCap: 15},
	explain.Boost:    {AbsStep: 50, AbsCap: 200, RelStep: 5, RelCap: 15},
	explain.Torque:   {RelStep: 5, RelCap: 15},
	explain.Pedal:    {RelStep: 5, RelCap: 15},
}

// Defaults are the starting limits: the ceilings.
func Defaults() Limits {
	l := Limits{}
	for f, v := range ceilings {
		l[f] = v
	}
	return l
}

// With returns l with the given limits lowered. A value of 0 keeps the
// current one; a value above it is ignored, as is any limit for a family
// no proposal may touch. Notes say what was ignored.
func (l Limits) With(over map[explain.Family]Limit) (Limits, []string) {
	out := Limits{}
	for f, v := range l {
		out[f] = v
	}
	var notes []string
	fams := make([]string, 0, len(over))
	for f := range over {
		fams = append(fams, string(f))
	}
	sort.Strings(fams)
	for _, name := range fams {
		f := explain.Family(name)
		o := over[f]
		cur, ok := out[f]
		if !ok {
			notes = append(notes, fmt.Sprintf("%s: proposals may never touch this family, so it has no limits to set", nameOf(f)))
			continue
		}
		raised := false
		lower := func(cur *float64, v float64) {
			switch {
			case v <= 0:
			case v > *cur:
				raised = true
			default:
				*cur = v
			}
		}
		lower(&cur.AbsStep, o.AbsStep)
		lower(&cur.AbsCap, o.AbsCap)
		lower(&cur.RelStep, o.RelStep)
		lower(&cur.RelCap, o.RelCap)
		if raised {
			notes = append(notes, fmt.Sprintf("%s: limits can't be raised above the defaults; kept the lower value", nameOf(f)))
		}
		out[f] = cur
	}
	return out, notes
}

// hardCeilings are the most expert bounds may widen a limit to (ADR-0024
// §4): the user may go past the defaults, never past these. Placeholders,
// like the defaults (SPEC open question 22).
var hardCeilings = Limits{
	explain.Ignition: {AbsStep: 4, AbsCap: 10, RelStep: 10, RelCap: 25},
	explain.Fuel:     {RelStep: 10, RelCap: 25},
	explain.Boost:    {AbsStep: 100, AbsCap: 400, RelStep: 10, RelCap: 25},
	explain.Torque:   {RelStep: 10, RelCap: 25},
	explain.Pedal:    {RelStep: 10, RelCap: 25},
}

// HardCeilings returns a copy of the hard ceilings.
func HardCeilings() Limits { return hardCeilings.copy() }

func (l Limits) copy() Limits {
	out := Limits{}
	for f, v := range l {
		out[f] = v
	}
	return out
}

// Expert widens limits per family, up to the hard ceilings (ADR-0024 §4,
// expert bounds). A zero value keeps the current limit; a value below it
// lowers it. Families no proposal may touch get no limits. The notes say
// what was cut.
func (l Limits) Expert(over map[explain.Family]Limit) (Limits, []string) {
	out := l.copy()
	var notes []string
	fams := make([]string, 0, len(over))
	for f := range over {
		fams = append(fams, string(f))
	}
	sort.Strings(fams)
	for _, name := range fams {
		f := explain.Family(name)
		o, h := over[f], hardCeilings[f]
		cur, ok := out[f]
		if !ok {
			notes = append(notes, fmt.Sprintf("%s: proposals may never touch this family, so it has no limits to widen", nameOf(f)))
			continue
		}
		cut := false
		set := func(cur *float64, v, ceil float64) {
			switch {
			case v <= 0:
			case v > ceil:
				*cur, cut = ceil, true
			default:
				*cur = v
			}
		}
		set(&cur.AbsStep, o.AbsStep, h.AbsStep)
		set(&cur.AbsCap, o.AbsCap, h.AbsCap)
		set(&cur.RelStep, o.RelStep, h.RelStep)
		set(&cur.RelCap, o.RelCap, h.RelCap)
		if cut {
			notes = append(notes, fmt.Sprintf("%s: expert bounds stop at the hard ceiling", nameOf(f)))
		}
		out[f] = cur
	}
	return out, notes
}

// ExpertPhrase is what the user types to confirm expert bounds for a
// family: "widen ignition timing to 3 a step and 8 in all". The absolute
// limits are in the family's own unit; relative ones in percent.
func ExpertPhrase(f explain.Family, l Limit) string {
	name := strings.ToLower(nameOf(f))
	if l.AbsStep > 0 || l.AbsCap > 0 {
		return fmt.Sprintf("widen %s to %s a step and %s in all", name, fmtNum(l.AbsStep), fmtNum(l.AbsCap))
	}
	return fmt.Sprintf("widen %s to %s%% a step and %s%% in all", name, fmtNum(l.RelStep), fmtNum(l.RelCap))
}

func fmtNum(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// Scale multiplies every limit by k, up to 1: programmes use it for the
// conservative limits of an incomplete declaration (ADR-0024 §3).
func (l Limits) Scale(k float64) Limits {
	k = math.Min(1, math.Max(0, k))
	out := Limits{}
	for f, v := range l {
		out[f] = Limit{AbsStep: v.AbsStep * k, AbsCap: v.AbsCap * k, RelStep: v.RelStep * k, RelCap: v.RelCap * k}
	}
	return out
}

func nameOf(f explain.Family) string {
	if f == explain.Unknown {
		return "Unknown"
	}
	return string(f)
}

// Problem is why a proposal was dropped. Row is -1 for the whole proposal.
type Problem struct {
	Param    string
	Row, Col int
	Why      string
	Never    bool // the parameter is in a family no proposal may touch
}

func (p Problem) String() string {
	if p.Row < 0 {
		return p.Param + ": " + p.Why
	}
	return fmt.Sprintf("%s: cell row %d, column %d: %s", p.Param, p.Row+1, p.Col+1, p.Why)
}

// never matches parameters for component protection and emissions systems,
// whatever family their name otherwise suggests.
var never = regexp.MustCompile(`(?i)protect|component|over-?temp|\begt\b|exhaust gas temp|catalyst|\bcat\b|\bcat(alytic)? ?heat|\begr\b|\bdpf\b|\bopf\b|\bgpf\b|particulate|\bevap|purge|secondary air|adblue|\bscr\b|\bnox\b|emission|readiness|\bmil\b|\bdtc\b|o2 sensor|lambda (probe|sensor)|post.?cat`)

// Never reports whether a parameter is one no proposal may touch:
// limiters, knock control, component protection and emissions systems.
func Never(title string, f explain.Family) bool {
	return f == explain.Limiter || f == explain.Knock || never.MatchString(title)
}

// Clean drops cells p doesn't change, then checks what's left.
func Clean(p Proposal, c Context, l Limits) (Proposal, []Problem) {
	kept := p.Cells[:0:0]
	for _, cell := range p.Cells {
		if cell.New != cell.Current {
			kept = append(kept, cell)
		}
	}
	p.Cells = kept
	return p, Check(p, c, l)
}

// Check returns every reason p can't be offered; none means it passes.
func Check(p Proposal, c Context, l Limits) []Problem {
	whole := func(why string, never bool) []Problem {
		return []Problem{{Param: p.Param, Row: -1, Why: why, Never: never}}
	}
	switch {
	case Never(p.Param, p.Family):
		what := "limiters, knock control, component protection and emissions systems"
		return whole("proposals may never touch "+what, true)
	case p.Family == explain.Unknown:
		return whole("tun3s can't tell what it controls, so it has no limits for it", false)
	case c.Locked:
		return whole("it's locked", false)
	case c.ReadOnly != "":
		return whole("it's read-only: "+c.ReadOnly, false)
	case len(p.Cells) == 0:
		return whole("it changes nothing", false)
	}
	lim, ok := l[p.Family]
	if !ok {
		return whole("proposals may not touch "+string(p.Family), false)
	}
	abs, scale, unit := absolute(p.Family, p.Unit)
	var out []Problem
	for _, cell := range p.Cells {
		bad := func(format string, a ...any) {
			out = append(out, Problem{Param: p.Param, Row: cell.Row, Col: cell.Col, Why: fmt.Sprintf(format, a...)})
		}
		v, cur, stock := cell.New, cell.Current, cell.Stock
		if math.IsNaN(v) || math.IsInf(v, 0) {
			bad("the proposed value is not a number")
			continue
		}
		if c.Allowed != nil && !c.Allowed(cell.Row, cell.Col) {
			bad("not near the cells the findings cover")
		}
		if v > c.Hi {
			bad("%s is above the definition's maximum %s", num(v), num(c.Hi))
		}
		if v < c.Lo {
			bad("%s is below the definition's minimum %s", num(v), num(c.Lo))
		}
		switch {
		case c.Direction == Down && v > cur, c.Direction == Up && v < cur:
			why := c.Because
			if why == "" {
				why = "this fix may only " + c.Direction.String() + " values"
			}
			bad("%s from %s: %s", num(v), num(cur), why)
		}
		// The step limit, from the current value.
		d := math.Abs(v - cur)
		if abs {
			if step := lim.AbsStep * scale; d > step+eps(step) {
				bad("%s is %s%s from %s, at most %s%s a step", num(v), num(d), unit, num(cur), num(step), unit)
			}
		} else {
			switch {
			case cur == 0:
				bad("the current value is 0, and a step is limited to a percentage of it")
			case d > math.Abs(cur)*lim.RelStep/100+eps(cur):
				bad("%s is %s%% from %s, at most %s%% a step", num(v), num(100*d/math.Abs(cur)), num(cur), num(lim.RelStep))
			}
		}
		// The cap, from stock: only when the step moves further from stock
		// than the cell already is (the user's own edits may be past it).
		far, was := math.Abs(v-stock), math.Abs(cur-stock)
		if far > was {
			if abs {
				if capv := lim.AbsCap * scale; far > capv+eps(capv) {
					bad("%s is %s%s from stock %s, at most %s%s from stock in all", num(v), num(far), unit, num(stock), num(capv), unit)
				}
			} else if stock != 0 && far > math.Abs(stock)*lim.RelCap/100+eps(stock) {
				bad("%s is %s%% from stock %s, at most %s%% from stock in all", num(v), num(100*far/math.Abs(stock)), num(stock), num(lim.RelCap))
			}
		}
	}
	return out
}

// absolute says whether a family's absolute limits apply to a parameter
// in unit, the factor from the family's unit, and the unit to print.
func absolute(f explain.Family, unit string) (bool, float64, string) {
	u := strings.ToLower(strings.TrimSpace(unit))
	switch f {
	case explain.Ignition:
		// Timing tables often leave the unit out; they're in degrees.
		if u == "" || strings.HasPrefix(u, "°") || strings.HasPrefix(u, "deg") {
			return true, 1, "°"
		}
	case explain.Boost:
		if s, ok := pressure[u]; ok {
			return true, s, " " + unit
		}
	}
	return false, 1, ""
}

// pressure converts from hPa to each unit.
var pressure = map[string]float64{"hpa": 1, "mbar": 1, "kpa": 0.1, "bar": 0.001, "psi": 0.0145038}

func eps(v float64) float64 { return 1e-9 * math.Max(1, math.Abs(v)) }

func num(v float64) string { return strconv.FormatFloat(v, 'g', 6, 64) }

// MaxStep is the most one step may move a cell of a parameter in family f
// and unit from current and stock values: the step limit, and no further
// from stock than the cap allows. It is 0 when nothing may move.
func (l Limits) MaxStep(f explain.Family, unit string, current, stock float64, dir Direction) float64 {
	lim, ok := l[f]
	if !ok {
		return 0
	}
	abs, scale, _ := absolute(f, unit)
	var step, capv float64
	if abs {
		step, capv = lim.AbsStep*scale, lim.AbsCap*scale
	} else {
		step, capv = math.Abs(current)*lim.RelStep/100, math.Abs(stock)*lim.RelCap/100
	}
	// Room left before the cap, in the direction asked.
	var room float64
	switch dir {
	case Down:
		room = current - (stock - capv)
	case Up:
		room = (stock + capv) - current
	default:
		room = capv - math.Abs(current-stock)
	}
	return math.Max(0, math.Min(step, room))
}

// Describe says, in words, how far a parameter in family f and unit may
// move: "at most 2° a step and 6° from stock in all".
func (l Limits) Describe(f explain.Family, unit string) string {
	lim, ok := l[f]
	if !ok {
		return "no changes allowed"
	}
	if abs, scale, u := absolute(f, unit); abs {
		return fmt.Sprintf("at most %s%s a step and %s%s from stock in all", num(lim.AbsStep*scale), u, num(lim.AbsCap*scale), u)
	}
	return fmt.Sprintf("at most %s%% of the current value a step and %s%% of stock in all", num(lim.RelStep), num(lim.RelCap))
}
