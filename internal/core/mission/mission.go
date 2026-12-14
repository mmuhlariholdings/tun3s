// Package mission is the training mode's rules (SPEC M8): a mission is a
// briefing, a goal the program checks, hints and a debrief, played on the
// synthetic training car. Check judges a goal against the current and stock
// values and, when the goal isn't met, says what is wrong in words a
// beginner can act on. Progress records missions done, best times and the
// daily streak.
package mission

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// Goal kinds.
const (
	Open        = "open"   // the parameter is open in the active tab
	Scalar      = "scalar" // a scalar changed by Change, or set to Value
	TableChange = "table"  // the cells in Region changed by Percent or Delta, the rest unchanged
	Smooth      = "smooth" // no step between neighbours along a row larger than MaxStep
)

// Mission is one assignment.
type Mission struct {
	ID       string   `yaml:"id"`
	Title    string   `yaml:"title"`
	Briefing string   `yaml:"briefing"` // Markdown
	Hints    []string `yaml:"hints"`
	Debrief  string   `yaml:"debrief"` // Markdown
	Goal     Goal     `yaml:"goal"`
}

// Goal is what the program checks.
type Goal struct {
	Kind      string   `yaml:"kind"`
	Param     string   `yaml:"param"` // the parameter's title
	Change    *float64 `yaml:"change,omitempty"`
	Value     *float64 `yaml:"value,omitempty"`
	Percent   *float64 `yaml:"percent,omitempty"`
	Delta     *float64 `yaml:"delta,omitempty"`
	Region    Region   `yaml:"region,omitempty"`
	MaxStep   float64  `yaml:"max_step,omitempty"`
	KeepEnds  bool     `yaml:"keep_ends,omitempty"`
	Tolerance float64  `yaml:"tolerance,omitempty"`
}

// Region bounds a table by axis values, inclusive; nil is unbounded.
type Region struct {
	XMin *float64 `yaml:"x_min,omitempty"`
	XMax *float64 `yaml:"x_max,omitempty"`
	YMin *float64 `yaml:"y_min,omitempty"`
	YMax *float64 `yaml:"y_max,omitempty"`
}

func (r Region) has(x, y float64) bool {
	in := func(v float64, lo, hi *float64) bool {
		return (lo == nil || v >= *lo-1e-9) && (hi == nil || v <= *hi+1e-9)
	}
	return in(x, r.XMin, r.XMax) && in(y, r.YMin, r.YMax)
}

// Validate reports a mission that can't be played.
func (m Mission) Validate() error {
	g := m.Goal
	switch {
	case m.ID == "" || m.Title == "":
		return errors.New("a mission needs an id and a title")
	case g.Param == "":
		return fmt.Errorf("mission %s: the goal names no parameter", m.ID)
	}
	switch g.Kind {
	case Open:
	case Scalar:
		if g.Change == nil && g.Value == nil {
			return fmt.Errorf("mission %s: a scalar goal needs change or value", m.ID)
		}
	case TableChange:
		if g.Percent == nil && g.Delta == nil {
			return fmt.Errorf("mission %s: a table goal needs percent or delta", m.ID)
		}
	case Smooth:
		if g.MaxStep <= 0 {
			return fmt.Errorf("mission %s: a smooth goal needs max_step", m.ID)
		}
	default:
		return fmt.Errorf("mission %s: unknown goal kind %q", m.ID, g.Kind)
	}
	return nil
}

// Table is a table's values as the checker sees them.
type Table struct {
	X, Y         []float64 // breakpoints
	XUnit, YUnit string
	Cur, Stock   [][]float64 // [row][col]
}

// State is what the checker reads: the open parameter and values by title.
type State interface {
	Open() string
	Scalar(title string) (cur, stock float64, ok bool)
	Table(title string) (Table, bool)
}

// Result is a check's verdict; Hint says what to do when it isn't Done.
type Result struct {
	Done bool
	Hint string
}

func hint(format string, a ...any) Result { return Result{Hint: fmt.Sprintf(format, a...)} }

// Check judges g against s.
func Check(g Goal, s State) Result {
	switch g.Kind {
	case Open:
		switch o := s.Open(); o {
		case g.Param:
			return Result{Done: true}
		case "":
			return hint("Open %s: Ctrl+P finds it by name, Enter opens it.", g.Param)
		default:
			return hint("%s is open; the goal is %s. Ctrl+P finds it by name.", o, g.Param)
		}
	case Scalar:
		return checkScalar(g, s)
	case TableChange, Smooth:
		t, ok := s.Table(g.Param)
		if !ok {
			return hint("The training car has no parameter called %s.", g.Param)
		}
		if unchanged(t) {
			return hint("%s hasn't changed yet.", g.Param)
		}
		if g.Kind == Smooth {
			return checkSmooth(g, t)
		}
		return checkTable(g, t)
	}
	return hint("This mission's goal (%q) isn't one tun3s knows.", g.Kind)
}

func near(a, b, tol float64) bool {
	if tol <= 0 {
		tol = 1e-9 * math.Max(1, math.Abs(b))
	}
	return math.Abs(a-b) <= tol
}

func num(v float64) string { return fmt.Sprintf("%g", math.Round(v*100)/100) }

func signed(v float64) string {
	if v >= 0 {
		return "+" + num(v)
	}
	return num(v)
}

func checkScalar(g Goal, s State) Result {
	cur, stock, ok := s.Scalar(g.Param)
	switch {
	case !ok:
		return hint("The training car has no parameter called %s.", g.Param)
	case g.Change == nil && g.Value == nil:
		return hint("This mission's goal has no target value.")
	}
	want := stock
	if g.Value != nil {
		want = *g.Value
	} else {
		want += *g.Change
	}
	switch {
	case near(cur, want, g.Tolerance):
		return Result{Done: true}
	case cur == stock:
		return hint("%s hasn't changed yet: it's still %s.", g.Param, num(cur))
	case g.Value != nil:
		return hint("%s is %s; the goal is %s.", g.Param, num(cur), num(want))
	}
	d, dir := cur-stock, "above"
	if d < 0 {
		d, dir = -d, "below"
	}
	goalDir := "above"
	if *g.Change < 0 {
		goalDir = "below"
	}
	return hint("%s is %s, %s %s stock; the goal is %s %s.", g.Param, num(cur), num(d), dir, num(math.Abs(*g.Change)), goalDir)
}

func unchanged(t Table) bool {
	for r := range t.Cur {
		for c := range t.Cur[r] {
			if t.Cur[r][c] != t.Stock[r][c] {
				return false
			}
		}
	}
	return true
}

func at(t Table, r int) float64 {
	if r < len(t.Y) {
		return t.Y[r]
	}
	return 0
}

func where(t Table, r, c int) string {
	x := num(t.X[c])
	if t.XUnit != "" {
		x += " " + t.XUnit
	}
	if len(t.Cur) <= 1 {
		return x
	}
	y := num(at(t, r))
	if t.YUnit != "" {
		y = t.YUnit + " " + y
	}
	return x + ", " + y
}

func checkTable(g Goal, t Table) Result {
	if g.Percent == nil && g.Delta == nil {
		return hint("This mission's goal has no target change.")
	}
	outside, wrong := 0, 0
	var firstOut, firstWrong string
	for r := range t.Cur {
		for c := range t.Cur[r] {
			cur, stock := t.Cur[r][c], t.Stock[r][c]
			if !g.Region.has(t.X[c], at(t, r)) {
				if !near(cur, stock, g.Tolerance) {
					if outside == 0 {
						firstOut = where(t, r, c)
					}
					outside++
				}
				continue
			}
			var want float64
			var got, goal string
			if g.Percent != nil {
				want = stock * (1 + *g.Percent/100)
				pct := 0.0
				if stock != 0 {
					pct = (cur/stock - 1) * 100
				}
				got, goal = fmt.Sprintf("%+.1f %%", pct), signed(*g.Percent)+" %"
			} else {
				want = stock + *g.Delta
				got, goal = signed(cur-stock), signed(*g.Delta)
			}
			if !near(cur, want, g.Tolerance) {
				if wrong == 0 {
					firstWrong = fmt.Sprintf("at %s it's %s, the goal is %s", where(t, r, c), got, goal)
				}
				wrong++
			}
		}
	}
	switch {
	case outside > 0:
		return hint("%s outside the region changed, such as at %s. Select them and press r to revert them to stock.", cells(outside), firstOut)
	case wrong > 0:
		return hint("%s in the region %s off: %s.", cells(wrong), isAre(wrong), firstWrong)
	}
	return Result{Done: true}
}

func cells(n int) string {
	if n == 1 {
		return "1 cell"
	}
	return fmt.Sprintf("%d cells", n)
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

func checkSmooth(g Goal, t Table) Result {
	if g.KeepEnds {
		for r := range t.Cur {
			n := len(t.Cur[r]) - 1
			if t.Cur[r][0] != t.Stock[r][0] || t.Cur[r][n] != t.Stock[r][n] {
				return hint("Keep the ends where they are: the first and last cells of each row should stay at stock. Select the row with V and interpolate with i.")
			}
		}
	}
	for r := range t.Cur {
		for c := 1; c < len(t.Cur[r]); c++ {
			if step := math.Abs(t.Cur[r][c] - t.Cur[r][c-1]); step > g.MaxStep+1e-9 {
				return hint("The step between %s and %s is %s; keep every step at %s or less.",
					strings.TrimSpace(where(t, r, c-1)), strings.TrimSpace(where(t, r, c)), num(step), num(g.MaxStep))
			}
		}
	}
	return Result{Done: true}
}

// Record is one mission's history.
type Record struct {
	Completed int    `yaml:"completed"`
	Best      int    `yaml:"best_seconds"` // fastest completion
	Last      string `yaml:"last"`         // date of the last completion, YYYY-MM-DD
}

// Progress is what the player has done, stored in the config directory.
type Progress struct {
	Missions map[string]Record `yaml:"missions"`
	Streak   int               `yaml:"streak"`   // consecutive days with a mission done
	LastDay  string            `yaml:"last_day"` // YYYY-MM-DD
}

// Done reports whether the mission was ever completed.
func (p *Progress) Done(id string) bool { return p.Missions[id].Completed > 0 }

// Complete records a completion that took d, finished at now. It reports
// whether d is a new best time.
func (p *Progress) Complete(id string, d time.Duration, now time.Time) bool {
	if p.Missions == nil {
		p.Missions = map[string]Record{}
	}
	day := now.Format(time.DateOnly)
	r := p.Missions[id]
	secs := max(1, int(d.Round(time.Second)/time.Second))
	best := r.Completed == 0 || secs < r.Best
	if best {
		r.Best = secs
	}
	r.Completed++
	r.Last = day
	p.Missions[id] = r

	switch {
	case p.LastDay == day:
		p.Streak = max(p.Streak, 1)
	case p.LastDay == now.AddDate(0, 0, -1).Format(time.DateOnly):
		p.Streak++
	default:
		p.Streak = 1
	}
	p.LastDay = day
	return best
}
