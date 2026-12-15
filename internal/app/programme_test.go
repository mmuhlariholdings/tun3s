package app_test

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
	"github.com/mmuhlariholdings/tun3s/internal/core/edit"
	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
	"github.com/mmuhlariholdings/tun3s/internal/core/guard"
	"github.com/mmuhlariholdings/tun3s/internal/core/programme"
)

// declared answers every general question, so programmes use their full
// limits.
var declared = programme.Declaration{Fuel: "98 RON", Hardware: "stock", Condition: "60 000 km, no faults", Use: "road"}

// drive is how the simulated training car behaves for one log.
type drive struct {
	grip    map[int]float64 // boost target above this spins the wheels, per gear
	knock   bool            // 3° of knock retard above 4000 rpm
	noSpeed bool            // the log has no speed channel
}

// gearRatio is rpm per km/h in each gear.
var gearRatio = map[int]float64{1: 120, 2: 70, 3: 50}

// simLog drives the training car as its ROM is now and logs it: in each of
// 1st to 3rd gear, a part-pedal cruise at 2000 rpm, then a full-throttle
// pull from 2000 to 6000 rpm. The wheels spin wherever the boost target
// is above the gear's grip. All synthetic.
func simLog(t *testing.T, w *app.Workspace, s *app.Session, name string, d drive) *app.Log {
	t.Helper()
	p, err := s.Find("Boost target")
	if err != nil {
		t.Fatal(err)
	}
	rd, err := s.Read(p)
	if err != nil {
		t.Fatal(err)
	}
	boostAt := func(rpm float64, gear int) float64 {
		tb := rd.Table
		c := 0
		for j, x := range tb.X.Values {
			if math.Abs(x-rpm) < math.Abs(tb.X.Values[c]-rpm) {
				c = j
			}
		}
		return tb.Values[gear-1][c]
	}
	cols := []string{"RPM", "Load", "Pedal", "Boost", "Gear", "Speed", "Lambda", "Knock cyl 1"}
	if d.noSpeed {
		cols = append(cols[:5], cols[6:]...)
	}
	f := &datalog.Frame{Name: name}
	for _, c := range cols {
		f.Channels = append(f.Channels, &datalog.Channel{Name: c})
	}
	add := func(rpm, pedal float64, gear int) {
		boost := boostAt(rpm, gear)
		speed := rpm / gearRatio[gear]
		if g, ok := d.grip[gear]; ok && pedal == 100 && boost > g {
			speed /= 1.3 // the wheels turn faster than the car goes
		}
		knock := 0.0
		if d.knock && pedal == 100 && rpm > 4000 {
			knock = 3
		}
		row := map[string]float64{
			"RPM": rpm, "Load": pedal, "Pedal": pedal, "Boost": boost, "Gear": float64(gear),
			"Speed": speed, "Lambda": 0.85, "Knock cyl 1": knock,
		}
		f.Time = append(f.Time, float64(len(f.Time))*0.05)
		for _, c := range f.Channels {
			c.Values = append(c.Values, row[c.Name])
		}
	}
	for gear := 1; gear <= 3; gear++ {
		for range 60 {
			add(2000, 20, gear)
		}
		for i := range 81 {
			add(2000+50*float64(i), 100, gear)
		}
	}
	l, err := w.MapFrame(f)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// acceptAll accepts every proposal in a set and saves a revision, as a
// user would before flashing and logging again.
func acceptAll(t *testing.T, w *app.Workspace, s *app.Session, set *app.ProposalSet) {
	t.Helper()
	if set == nil {
		return
	}
	for _, pr := range set.Proposals {
		if _, err := w.Accept(s, set, pr.ID, nil, nil); err != nil {
			t.Fatalf("accept %s: %v", pr.ID, err)
		}
	}
	if _, _, err := w.SaveRevision(s, "step"); err != nil && !errors.Is(err, app.ErrNoChanges) {
		t.Fatal(err)
	}
}

func boostRow(t *testing.T, s *app.Session, gear int) []float64 {
	t.Helper()
	p, _ := s.Find("Boost target")
	rd, err := s.Read(p)
	if err != nil {
		t.Fatal(err)
	}
	return append([]float64(nil), rd.Table.Values[gear-1]...)
}

// runUntil steps a programme on simulated logs, accepting every proposal,
// until the run ends.
func runUntil(t *testing.T, w *app.Workspace, s *app.Session, d drive, max int) *app.Run {
	t.Helper()
	for i := 1; i <= max; i++ {
		run, set, err := w.ProgrammeStep(s, simLog(t, w, s, fmt.Sprintf("step%d.csv", i), d))
		if err != nil {
			t.Fatal(err)
		}
		if !run.Active() {
			return run
		}
		if set == nil || len(set.Proposals) == 0 {
			t.Fatalf("step %d proposed nothing and the run goes on: %+v", i, run.Steps[len(run.Steps)-1])
		}
		acceptAll(t, w, s, set)
	}
	t.Fatalf("the run didn't end in %d steps", max)
	return nil
}

func TestProgrammeWheelspinReachesTarget(t *testing.T) {
	w, s, _ := trainingWorkspace(t, nil)
	if _, err := w.StartProgramme("less wheelspin", declared); err != nil {
		t.Fatal(err)
	}
	stock := boostRow(t, s, 1)
	run := runUntil(t, w, s, drive{grip: map[int]float64{1: 1425}}, 8)
	last := run.Steps[len(run.Steps)-1]
	if run.Status != app.RunDone || last.Mode != app.ModeDone || !strings.Contains(last.Note, "no wheelspin") || len(run.Steps) < 2 {
		t.Fatalf("run: %+v", run)
	}
	now := boostRow(t, s, 1)
	for j := range now {
		if now[j] > stock[j] || stock[j]-now[j] > 200 || now[j] > 1425 && stock[j] > 1425 {
			t.Errorf("boost gear 1 col %d: %g → %g", j+1, stock[j], now[j])
		}
	}
	// Every step only lowered, within one step of 50 hPa or 5 %.
	for _, st := range run.Steps[:len(run.Steps)-1] {
		set, err := w.ProposalSet(st.Set)
		if err != nil {
			t.Fatal(err)
		}
		if set.Run != run.ID || set.Mode != app.ModeStep {
			t.Errorf("set %s: run %q mode %q", set.ID, set.Run, set.Mode)
		}
		for _, pr := range set.Proposals {
			if pr.Direction != "lower" || !strings.Contains(pr.Rule, "less wheelspin") {
				t.Errorf("%s %s: %s %q", set.ID, pr.Param, pr.Direction, pr.Rule)
			}
		}
	}
	// The run is over: a new step has nothing to run.
	if _, _, err := w.ProgrammeStep(s, simLog(t, w, s, "late.csv", drive{})); !errors.Is(err, app.ErrNoRun) {
		t.Errorf("after the end: %v", err)
	}
}

func TestProgrammeWheelspinStopsAtCap(t *testing.T) {
	w, s, _ := trainingWorkspace(t, nil)
	if _, err := w.StartProgramme("wheelspin", declared); err != nil {
		t.Fatal(err)
	}
	stock := boostRow(t, s, 1)
	run := runUntil(t, w, s, drive{grip: map[int]float64{1: 1250}}, 10)
	last := run.Steps[len(run.Steps)-1]
	if run.Status != app.RunStopped || last.Mode != app.ModeAtCap || !strings.Contains(run.Ended, "caps") {
		t.Fatalf("run: %+v", run)
	}
	now := boostRow(t, s, 1)
	for j := range now {
		if stock[j]-now[j] > 200+1e-9 {
			t.Errorf("col %d went past the cap: %g → %g", j+1, stock[j], now[j])
		}
	}
	if stock[4]-now[4] != 200 {
		t.Errorf("the worst cell should be at the cap: %g → %g", stock[4], now[4])
	}
}

func TestProgrammeMissingChannel(t *testing.T) {
	w, s, _ := trainingWorkspace(t, nil)
	if _, err := w.StartProgramme("wheelspin", programme.Declaration{}); err != nil {
		t.Fatal(err)
	}
	run, set, err := w.ProgrammeStep(s, simLog(t, w, s, "nospeed.csv", drive{noSpeed: true}))
	if err != nil {
		t.Fatal(err)
	}
	st := run.Steps[0]
	if set != nil || st.Mode != app.ModeRefused || !strings.Contains(st.Note, "The log has no speed channel") || !run.Active() {
		t.Errorf("run %+v set %+v", run, set)
	}
	if _, err := w.PromptProgramme(s, simLog(t, w, s, "nospeed.csv", drive{noSpeed: true})); !errors.Is(err, app.ErrNoAIStep) {
		t.Errorf("AI on a refused log: %v", err)
	}
}

func TestProgrammeBackOff(t *testing.T) {
	w, s, _ := trainingWorkspace(t, nil)
	if _, err := w.StartProgramme("wheelspin", declared); err != nil {
		t.Fatal(err)
	}
	before := boostRow(t, s, 1)
	grip := map[int]float64{1: 1425}
	_, set, err := w.ProgrammeStep(s, simLog(t, w, s, "a.csv", drive{grip: grip}))
	if err != nil {
		t.Fatal(err)
	}
	acceptAll(t, w, s, set)
	if after := boostRow(t, s, 1); after[4] >= before[4] {
		t.Fatalf("step 1 didn't lower boost: %v → %v", before, after)
	}
	// The next log knocks: back off.
	run, set, err := w.ProgrammeStep(s, simLog(t, w, s, "b.csv", drive{grip: grip, knock: true}))
	if err != nil {
		t.Fatal(err)
	}
	st := run.Steps[1]
	if st.Mode != app.ModeBackOff || len(st.Regressions) == 0 || !strings.Contains(st.Regressions[0], "(new)") || !strings.Contains(st.Note, "back off") {
		t.Fatalf("step 2: %+v", st)
	}
	if set == nil || set.Mode != app.ModeBackOff || len(set.Proposals) == 0 {
		t.Fatalf("back-off set: %+v", set)
	}
	for _, pr := range set.Proposals {
		if pr.Direction != "raise" {
			t.Errorf("%s: %s", pr.Param, pr.Direction)
		}
	}
	acceptAll(t, w, s, set)
	if got := boostRow(t, s, 1); fmt.Sprint(got) != fmt.Sprint(before) {
		t.Errorf("back-off should restore %v, got %v", before, got)
	}
	// The same knock again isn't worse than the last log, and there is no
	// newer step to undo: the log isn't clean, so the programme fixes it
	// first, conservatively.
	run, set, err = w.ProgrammeStep(s, simLog(t, w, s, "c.csv", drive{grip: grip, knock: true}))
	if err != nil {
		t.Fatal(err)
	}
	if st := run.Steps[2]; st.Mode != app.ModeFixFirst || set == nil || len(set.Proposals) != 1 || set.Proposals[0].Param != "Ignition advance" || set.Proposals[0].Direction != "lower" {
		t.Errorf("step 3: %+v set %+v", st, set)
	}
}

func TestProgrammeThrottle(t *testing.T) {
	w, s, _ := trainingWorkspace(t, nil)
	if _, err := w.StartProgramme("throttle", programme.Declaration{}); err == nil || !strings.Contains(err.Error(), "sharper or softer") {
		t.Errorf("no feel: %v", err)
	}
	if _, err := w.StartProgramme("nitrous", declared); !errors.Is(err, app.ErrNoProgramme) {
		t.Errorf("unknown: %v", err)
	}
	if _, err := w.StartProgramme("Throttle response", programme.Declaration{Feel: "sharper"}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.StartProgramme("fix", declared); !errors.Is(err, app.ErrRunning) {
		t.Errorf("second run: %v", err)
	}
	p, _ := s.Find("Pedal map")
	read := func() [][]float64 {
		rd, err := s.Read(p)
		if err != nil {
			t.Fatal(err)
		}
		out := make([][]float64, len(rd.Table.Values))
		for i := range out {
			out[i] = append([]float64(nil), rd.Table.Values[i]...)
		}
		return out
	}
	stock := read()
	run := runUntil(t, w, s, drive{}, 12)
	last := run.Steps[len(run.Steps)-1]
	if run.Status != app.RunStopped || last.Mode != app.ModeAtCap || len(run.Steps) < 3 {
		t.Fatalf("run: %+v", run)
	}
	// Half limits (nothing declared): at most 7.5 % above stock, only in
	// the 10 to 60 % pedal columns, and each row still rises with pedal.
	now := read()
	for i := range now {
		for j := range now[i] {
			part := j >= 1 && j <= 5
			switch {
			case !part && now[i][j] != stock[i][j]:
				t.Errorf("row %d col %d outside part pedal moved: %g → %g", i, j, stock[i][j], now[i][j])
			case now[i][j] < stock[i][j] || now[i][j] > stock[i][j]*1.075+0.011:
				t.Errorf("row %d col %d: %g → %g", i, j, stock[i][j], now[i][j])
			}
			if j > 0 && now[i][j] < now[i][j-1] {
				t.Errorf("row %d isn't monotonic at col %d: %v", i, j, now[i])
			}
		}
	}
	if now[5][3] <= stock[5][3] {
		t.Errorf("part pedal didn't move: %v", now[5])
	}
}

func TestProgrammeFixAndStop(t *testing.T) {
	w, s, l := trainingWorkspace(t, nil)
	if _, err := w.StopProgramme(""); !errors.Is(err, app.ErrNoRun) {
		t.Errorf("stop with none: %v", err)
	}
	if _, err := w.StartProgramme("fix", programme.Declaration{}); err != nil {
		t.Fatal(err)
	}
	run, set, err := w.ProgrammeStep(s, l)
	if err != nil {
		t.Fatal(err)
	}
	if run.Steps[0].Mode != app.ModeStep || set == nil || len(set.Proposals) != 2 || set.Mode != app.ModeStep {
		t.Fatalf("fix step: %+v set %+v", run.Steps[0], set)
	}
	for _, pr := range set.Proposals {
		if pr.Direction != "lower" {
			t.Errorf("%s: %s", pr.Param, pr.Direction)
		}
	}
	acceptAll(t, w, s, set)
	run, set, err = w.ProgrammeStep(s, simLog(t, w, s, "clean.csv", drive{}))
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != app.RunDone || set != nil || !strings.Contains(run.Ended, "nothing to fix") {
		t.Errorf("clean log: %+v", run)
	}
	// Stopping by hand.
	if _, err := w.StartProgramme("wheelspin", declared); err != nil {
		t.Fatal(err)
	}
	run, err = w.StopProgramme("")
	if err != nil || run.Status != app.RunStopped || run.Ended != "stopped by you" {
		t.Errorf("stop: %+v %v", run, err)
	}
	runs, err := w.Runs()
	if err != nil || len(runs) != 2 || runs[1].ID == runs[0].ID {
		t.Errorf("runs: %v %v", runs, err)
	}
	if r, err := w.Run("last"); err != nil || r.ID != runs[1].ID {
		t.Errorf("last: %v %v", r, err)
	}
}

func TestProgrammeFixFirstAndAI(t *testing.T) {
	w, s, _ := trainingWorkspace(t, nil)
	if _, err := w.StartProgramme("wheelspin", declared); err != nil {
		t.Fatal(err)
	}
	// The first log knocks, so the programme fixes that first,
	// conservatively, before any step toward its goal.
	l := simLog(t, w, s, "knock.csv", drive{grip: map[int]float64{1: 1425}, knock: true})
	req, err := w.PromptProgramme(s, l)
	if err == nil {
		for _, want := range []string{"Programme: Less wheelspin", "Fix what the log shows first", "Ignition advance", "Declared about the car: fuel: 98 RON"} {
			if !strings.Contains(req.Prompt, want) {
				t.Errorf("prompt lacks %q", want)
			}
		}
		if strings.Contains(strings.ToLower(req.System), "is safe") {
			t.Error("the system prompt must not call changes safe")
		}
	} else {
		t.Fatal(err)
	}
	// A model's answer: one fix that retards timing, and a boost change
	// it wasn't offered.
	ans := app.AIAnswer{Model: "test", Text: `{"proposals":[
		{"parameter":"Ignition advance","cells":[{"row":6,"col":9,"value":15.5}],"reason":"less timing where it knocked","findings":["Knock on cylinder 1"]},
		{"parameter":"Boost target","cells":[{"row":1,"col":5,"value":1400}],"reason":"less boost","findings":[]}
	],"notes":"log again"}`}
	run, set, err := w.SaveProgrammeAI(s, l, req, ans)
	if err != nil {
		t.Fatal(err)
	}
	if run.Steps[0].Mode != app.ModeFixFirst || set.Source != app.SourceAI || set.Run != run.ID || set.Mode != app.ModeFixFirst {
		t.Fatalf("step %+v set %+v", run.Steps[0], set)
	}
	if len(set.Proposals) != 1 || len(set.Dropped) != 1 || set.Dropped[0].Param != "Boost target" || !strings.Contains(set.Dropped[0].Why, "wasn't one of the parameters offered") {
		t.Errorf("fix first offers only the fixes: %+v / %+v", set.Proposals, set.Dropped)
	}
	// Accepting a fix-first proposal keeps the conservative rule even if
	// the value is edited.
	if len(set.Proposals) > 0 {
		pr := set.Proposals[0]
		c := pr.Cells[0]
		_, err := w.Accept(s, set, pr.ID, nil, map[edit.Cell]float64{{Row: c.Row, Col: c.Col}: c.Current + 1})
		var ge *app.GuardError
		if !errors.As(err, &ge) {
			t.Errorf("raising timing in a fix-first step: %v", err)
		}
	}
}

func TestLimitsExpertThenLowered(t *testing.T) {
	e := app.Env{
		ExpertBounds: func() (map[explain.Family]guard.Limit, error) {
			return map[explain.Family]guard.Limit{explain.Ignition: {AbsStep: 3, AbsCap: 20}}, nil
		},
		GuardLimits: func() (map[explain.Family]guard.Limit, error) {
			return map[explain.Family]guard.Limit{explain.Ignition: {AbsCap: 7}}, nil
		},
	}
	// Widened to 3 a step, cut to the hard ceiling of 10, then lowered to 7.
	if got := app.Limits(e)[explain.Ignition]; got.AbsStep != 3 || got.AbsCap != 7 {
		t.Errorf("ignition: %+v", got)
	}
	if got := app.Limits(app.Env{})[explain.Ignition]; got != guard.Defaults()[explain.Ignition] {
		t.Errorf("defaults: %+v", got)
	}
}
