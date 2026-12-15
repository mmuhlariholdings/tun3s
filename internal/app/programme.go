package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
	"github.com/mmuhlariholdings/tun3s/internal/core/finding"
	"github.com/mmuhlariholdings/tun3s/internal/core/guard"
	"github.com/mmuhlariholdings/tun3s/internal/core/image"
	"github.com/mmuhlariholdings/tun3s/internal/core/programme"
)

// ProgrammesDir holds programme runs, one JSON file each, and index.json
// listing them (ADR-0024 §3). Everything in it is committed.
const ProgrammesDir = "programmes"

// SafetyStatement is SPEC §9.6's statement, for every programme screen.
const SafetyStatement = "tun3s doesn't check whether a tune is safe for your engine: you review every change, and you're responsible for what you flash."

// Errors about programmes.
var (
	ErrNoProgramme = errors.New("no such programme")
	ErrNoRun       = errors.New("no programme is running")
	ErrRunning     = errors.New("a programme is already running")
	ErrNoAIStep    = errors.New("this step needs no AI")
)

// Run statuses.
const (
	RunRunning = "running"
	RunDone    = "done"
	RunStopped = "stopped"
)

// Step modes: what a step did with its log.
const (
	ModeStep     = "step"      // one step toward the goal
	ModeFixFirst = "fix first" // the log wasn't clean: conservative fixes only
	ModeBackOff  = "back off"  // the log got worse: undo the last step
	ModeRefused  = "refused"   // the log can't be used
	ModeDone     = "done"      // the target is reached
	ModeAtCap    = "at cap"    // nothing may move further
)

// Run is one programme, from the declaration to its end.
type Run struct {
	ID        string                `json:"id"`
	Programme programme.ID          `json:"programme"`
	Declared  programme.Declaration `json:"declared"`
	Started   time.Time             `json:"started"`
	Status    string                `json:"status"`
	Ended     string                `json:"ended,omitempty"` // why it ended
	Steps     []Step                `json:"steps,omitempty"`
}

// Step is one log checked, and what came of it.
type Step struct {
	N           int              `json:"n"`
	At          time.Time        `json:"at"`
	Log         string           `json:"log,omitempty"`
	Mode        string           `json:"mode"`
	Note        string           `json:"note"`
	Seen        []programme.Seen `json:"seen,omitempty"`
	Regressions []string         `json:"regressions,omitempty"`
	Set         string           `json:"set,omitempty"`  // the proposal set, if any
	Base        string           `json:"base,omitempty"` // the latest revision when proposed
}

// Prog is the run's programme.
func (r *Run) Prog() programme.Programme { return r.Programme.Programme() }

// Rel is the run's file in the workspace.
func (r *Run) Rel() string { return ProgrammesDir + "/" + r.ID + ".json" }

// Active reports whether the run is still going.
func (r *Run) Active() bool { return r.Status == RunRunning }

// last is the latest step with a usable log, or nil.
func (r *Run) last() *Step {
	for i := len(r.Steps) - 1; i >= 0; i-- {
		if r.Steps[i].Mode != ModeRefused {
			return &r.Steps[i]
		}
	}
	return nil
}

// stepped is the latest step that proposed a move toward the goal, the
// one a back-off undoes, or nil.
func (r *Run) stepped() *Step {
	for i := len(r.Steps) - 1; i >= 0; i-- {
		s := &r.Steps[i]
		if s.Mode == ModeBackOff {
			return nil // already backed off: nothing newer to undo
		}
		if s.Mode == ModeStep && s.Set != "" {
			return s
		}
	}
	return nil
}

// --- starting and stopping -------------------------------------------------------

// StartProgramme starts a programme by ID or title with the user's
// declaration. Only one runs at a time.
func (w *Workspace) StartProgramme(name string, d programme.Declaration) (*Run, error) {
	prog, ok := programme.Lookup(name)
	if !ok {
		var ids []string
		for _, p := range programme.All() {
			ids = append(ids, string(p.ID))
		}
		return nil, fmt.Errorf("%w: %q (use %s)", ErrNoProgramme, name, strings.Join(ids, ", "))
	}
	if err := prog.Validate(d); err != nil {
		return nil, err
	}
	if run, err := w.ActiveRun(); err == nil {
		return nil, fmt.Errorf("%w: %s (stop it first)", ErrRunning, run.Prog().Title)
	} else if !errors.Is(err, ErrNoRun) {
		return nil, err
	}
	now := w.env.now()
	ids, err := w.runIndex()
	if err != nil {
		return nil, err
	}
	id := now.Format("2006-01-02-150405") + "-" + string(prog.ID)
	for n, base := 2, id; contains(ids, id); n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	run := &Run{ID: id, Programme: prog.ID, Declared: d, Started: now.UTC().Truncate(time.Second), Status: RunRunning}
	return run, w.saveRun(run, "programme: start "+prog.Title)
}

// StopProgramme stops the running programme; why says why, or "".
func (w *Workspace) StopProgramme(why string) (*Run, error) {
	run, err := w.ActiveRun()
	if err != nil {
		return nil, err
	}
	run.Status, run.Ended = RunStopped, strings.TrimSpace(why)
	if run.Ended == "" {
		run.Ended = "stopped by you"
	}
	return run, w.saveRun(run, "programme: stop "+run.ID)
}

// --- a step ----------------------------------------------------------------------

// stepPlan is what a log means for the running programme, before any
// proposal is saved.
type stepPlan struct {
	run    *Run
	prog   programme.Programme
	step   Step
	lim    guard.Limits
	r      finding.Result
	props  []built     // tun3s's rules
	cands  []candidate // what a model may change
	ai     bool        // a step a model may propose
	finish string      // the run's status after the step, or ""
	reason string      // what the step is for, for a model
}

// plan checks a log against the running programme and works out the
// step: refused, back off, done, fix first, or one step toward the goal.
func (w *Workspace) plan(s *Session, l *Log) (*stepPlan, error) {
	run, err := w.ActiveRun()
	if err != nil {
		return nil, err
	}
	if s.Image == nil {
		return nil, ErrNoImage
	}
	if l == nil || l.Frame == nil {
		return nil, ErrNoLog
	}
	prog := run.Prog()
	r := Findings(l)
	info := programme.LogInfo{Channels: map[string]bool{}, Samples: len(l.Frame.Time), Findings: r}
	for sem := range l.Mapping {
		info.Channels[sem] = true
	}
	p := &stepPlan{
		run: run, prog: prog, r: r,
		step: Step{N: len(run.Steps) + 1, At: w.env.now().UTC().Truncate(time.Second), Log: l.Name},
		lim:  w.limits().Scale(prog.Scale(run.Declared)),
	}
	if head, err := w.Head(); err == nil {
		p.step.Base = head.ID
	}
	chk := prog.Check(info)
	if !chk.Usable {
		p.step.Mode, p.step.Note = ModeRefused, sentence(chk.Why())
		return p, nil
	}
	p.step.Seen = programme.Summarize(r)
	var regs []string
	if prev := run.last(); prev != nil {
		for _, x := range programme.Compare(prev.Seen, p.step.Seen) {
			regs = append(regs, x.String())
		}
	}
	p.step.Regressions = regs
	if len(regs) > 0 && prog.ID != programme.Fix {
		p.step.Mode = ModeBackOff
		return p, w.backOff(s, p)
	}
	if done, why := prog.Reached(p.step.Seen); done {
		p.step.Mode, p.step.Note, p.finish = ModeDone, "Target reached: "+why+".", RunDone
		return p, nil
	}
	switch {
	case prog.ID == programme.Fix:
		p.step.Mode = ModeStep
		p.step.Note = "One conservative step toward clearing what the log shows."
		if len(regs) > 0 {
			p.step.Note = "The log got worse (" + strings.Join(regs, ", ") + ") after a more conservative step, so the cause may not be the tune: check fuel, hardware and conditions. " + p.step.Note
		}
		p.fix(w, s, l, r)
	case !chk.Clean:
		p.step.Mode, p.step.Note = ModeFixFirst, sentence(chk.Why())+" Only conservative fixes until it is."
		p.fix(w, s, l, finding.Result{Findings: chk.Dirty})
	case prog.ID == programme.Wheelspin:
		w.wheelspinStep(s, l, p)
	case prog.ID == programme.Throttle:
		w.throttleStep(s, p)
	}
	return p, nil
}

// fix plans conservative fixes for findings, as Propose fixes does.
func (p *stepPlan) fix(w *Workspace, s *Session, l *Log, r finding.Result) {
	p.props = w.ruleProposals(s, l, r, p.lim)
	p.cands = w.aiCandidates(s, l, r)
	p.ai = len(p.cands) > 0
	p.reason = "Fix what the log shows first: propose only conservative fixes for the findings, nothing toward the programme's goal."
	if p.prog.ID == programme.Fix {
		p.reason = "Propose one conservative step toward clearing the findings."
	}
}

// backOff plans putting back the cells the last step changed, to their
// values before it.
func (w *Workspace) backOff(s *Session, p *stepPlan) error {
	regs := strings.Join(p.step.Regressions, ", ")
	from := p.run.stepped()
	if from == nil {
		p.step.Note = "The log got worse (" + regs + "), but the programme has no step to back off: the cause is elsewhere, so check the car and how the log was taken."
		return nil
	}
	set, err := w.ProposalSet(from.Set)
	if err != nil {
		return err
	}
	was := s.Baseline()
	if from.Base != "" {
		b, err := w.Image(from.Base)
		if err != nil {
			return err
		}
		was = image.New(b)
	}
	for _, pr := range set.Proposals {
		prm := s.Def.Lookup(pr.ParamID)
		if prm == nil || len(pr.Accepted) == 0 {
			continue
		}
		cur, stock, err := grids(s, prm)
		if err != nil {
			continue
		}
		rows, cols, addr, lay, sc, _, _ := cells(prm)
		before, err := grid(was, rows, cols, addr, lay, sc)
		if err != nil {
			continue
		}
		fam := explain.Explain(s.Def, prm).Family
		ctx := paramContext(s, prm)
		ctx.Direction, ctx.Because = backOffRule(p.prog, fam, p.run.Declared)
		var gc []guard.Cell
		for _, a := range pr.Accepted {
			i, j := a.Row, a.Col
			if i < rows && j < cols && !sameValue(cur[i][j], before[i][j]) {
				gc = append(gc, guard.Cell{Row: i, Col: j, Current: cur[i][j], Stock: stock[i][j], New: before[i][j]})
			}
		}
		if len(gc) == 0 {
			continue
		}
		c := candidate{p: prm, family: fam, unit: prm.Base().Unit, cur: cur, stock: stock, ctx: ctx, findIDs: p.step.Regressions}
		p.props = append(p.props, built{c, gc, fmt.Sprintf("The log got worse after step %d (%s): put these cells back to their values before it.", from.N, regs)})
	}
	p.step.Note = fmt.Sprintf("The log got worse after step %d (%s): back off to the values before it.", from.N, regs)
	if len(p.props) == 0 {
		p.step.Note = fmt.Sprintf("The log got worse after step %d (%s), but nothing it changed is still in the ROM: the cause is elsewhere.", from.N, regs)
	}
	return nil
}

// backOffRule is the direction a back-off may move a family: the opposite
// of the programme's own.
func backOffRule(prog programme.Programme, f explain.Family, d programme.Declaration) (guard.Direction, string) {
	dir, _, ok := prog.Direction(f, d)
	switch {
	case !ok:
		return guard.Any, ""
	case dir == guard.Down:
		return guard.Up, "backing off may only undo the last step: raise values back"
	case dir == guard.Up:
		return guard.Down, "backing off may only undo the last step: lower values back"
	}
	return guard.Any, ""
}

// wheelspinStep lowers torque, boost and pedal demand one step in the
// cells the wheels spun in.
func (w *Workspace) wheelspinStep(s *Session, l *Log, p *stepPlan) {
	var spin finding.Finding
	for _, fd := range p.r.Findings {
		if fd.Kind == finding.Wheelspin {
			spin = fd
		}
	}
	p.step.Mode = ModeStep
	p.reason = "Lower torque, boost or pedal demand one step where the wheels spun, and nowhere else."
	for _, c := range w.candidates(s, l, spin, nil) {
		dir, why, ok := p.prog.Direction(c.family, p.run.Declared)
		if !ok {
			continue
		}
		c.ctx.Direction, c.ctx.Because = dir, why
		p.cands = append(p.cands, c)
		hit := func(i, j int) bool { return c.hits[i][j] > 0 }
		if cells := stepCells(c, p.lim, hit, nil); len(cells) > 0 {
			p.props = append(p.props, built{c, cells, fmt.Sprintf("Engine speed ran up to %s%% ahead of road speed in these cells: lower them one step.", fnum(spin.Peak, 0))})
		}
	}
	p.ai = len(p.cands) > 0
	switch {
	case len(p.cands) == 0:
		p.step.Mode = ModeRefused
		p.step.Note = "No torque, boost or pedal table has axes that map to this log, so the programme can't tell where the wheels spun: map the axes and try again."
	case len(p.props) == 0:
		p.step.Mode, p.finish, p.ai = ModeAtCap, RunStopped, false
		p.step.Note = "The cells where the wheels spun are at the programme's caps, so it stops here. What's left is for traction control, tyres or how the car is driven."
	default:
		p.step.Note = "One step lower where the wheels spun."
	}
}

// partPedal is the part-pedal range the throttle programme shapes.
const partPedalLo, partPedalHi = 10, 60

// throttleStep moves part-pedal demand one step, sharper or softer, and
// keeps each row rising with the pedal.
func (w *Workspace) throttleStep(s *Session, p *stepPlan) {
	p.step.Mode = ModeStep
	sharper := strings.EqualFold(strings.TrimSpace(p.run.Declared.Feel), "sharper")
	word := "softer: lower"
	if sharper {
		word = "sharper: raise"
	}
	p.reason = fmt.Sprintf("Make the pedal %s part-pedal demand (%d to %d %% pedal) one step, keeping each row rising with the pedal.", word, partPedalLo, partPedalHi)
	for _, prm := range s.Def.Params {
		t, ok := prm.(*def.Table)
		if !ok {
			continue
		}
		fam := explain.Explain(s.Def, prm).Family
		dir, why, ok := p.prog.Direction(fam, p.run.Declared)
		if !ok || guard.Never(t.Title, fam) {
			continue
		}
		rd, err := s.Read(t)
		if err != nil || !rd.Table.X.Numeric {
			continue
		}
		cur, stock, err := grids(s, prm)
		if err != nil {
			continue
		}
		xs := rd.Table.X.Values
		part := func(_, j int) bool { return j < len(xs) && xs[j] >= partPedalLo && xs[j] <= partPedalHi }
		ctx := paramContext(s, prm)
		ctx.Direction, ctx.Because, ctx.Allowed = dir, why, part
		c := candidate{p: prm, family: fam, unit: t.Unit, cur: cur, stock: stock, ctx: ctx, xs: rd.Table.X.Labels, ys: rd.Table.Y.Labels}
		p.cands = append(p.cands, c)
		// Keep each row monotonic: no higher than the next column, no
		// lower than the one before.
		keep := func(i, j int, v float64) float64 {
			if sharper && j+1 < len(cur[i]) {
				return math.Min(v, cur[i][j+1])
			}
			if !sharper && j > 0 {
				return math.Max(v, cur[i][j-1])
			}
			return v
		}
		if cells := stepCells(c, p.lim, part, keep); len(cells) > 0 {
			p.props = append(p.props, built{c, cells, "Part-pedal demand, one step " + map[bool]string{true: "up for a sharper pedal", false: "down for a softer pedal"}[sharper] + "."})
		}
	}
	p.ai = len(p.cands) > 0
	switch {
	case len(p.cands) == 0:
		p.step.Mode, p.finish = ModeRefused, RunStopped
		p.step.Note = "The definition has no pedal map with a pedal axis tun3s can read, so there is nothing to shape."
	case len(p.props) == 0:
		p.step.Mode, p.finish, p.ai = ModeAtCap, RunStopped, false
		p.step.Note = "Part-pedal demand is at the programme's caps, so it stops here."
	default:
		p.step.Note = "One step " + map[bool]string{true: "sharper", false: "softer"}[sharper] + ". A log can't measure feel: drive it, then step again or stop."
	}
}

// stepCells moves the cells pick allows one full step in the candidate's
// direction, within the limits and the definition, then through clamp.
func stepCells(c candidate, lim guard.Limits, pick func(i, j int) bool, clamp func(i, j int, v float64) float64) []guard.Cell {
	var out []guard.Cell
	for i := range c.cur {
		for j := range c.cur[i] {
			if !pick(i, j) {
				continue
			}
			cur, stock := c.cur[i][j], c.stock[i][j]
			room := lim.MaxStep(c.family, c.unit, cur, stock, c.ctx.Direction)
			if room <= 0 {
				continue
			}
			v := cur - room
			if c.ctx.Direction == guard.Up {
				v = cur + room
			}
			v = math.Max(c.ctx.Lo, math.Min(c.ctx.Hi, v))
			if clamp != nil {
				v = clamp(i, j, v)
			}
			// A move too small to store is no move: without this a run
			// near its cap would propose the same nothing for ever.
			if v = roundIn(v, cur); math.Abs(v-cur) >= 1e-3*math.Max(1, math.Abs(cur)) {
				out = append(out, guard.Cell{Row: i, Col: j, Current: cur, Stock: stock, New: v})
			}
		}
	}
	return out
}

// roundIn rounds v toward cur to a sensible number of digits, so rounding
// never takes a step past its limit.
func roundIn(v, cur float64) float64 {
	scale := math.Pow(10, 3-math.Floor(math.Log10(math.Max(math.Abs(cur), 1e-6))))
	return cur + math.Trunc((v-cur)*scale)/scale
}

// ProgrammeStep takes the running programme's next step from a log, with
// tun3s's rules: it checks the log, then saves the step and any proposals.
// A log that can't be used is recorded with the reason and changes
// nothing.
func (w *Workspace) ProgrammeStep(s *Session, l *Log) (*Run, *ProposalSet, error) {
	p, err := w.plan(s, l)
	if err != nil {
		return nil, nil, err
	}
	var set *ProposalSet
	if len(p.props) > 0 {
		set = w.newSet(SourceRules, l, p.r)
		set.Run, set.Mode = p.run.ID, p.step.Mode
		w.check(set, p.props, p.lim)
		if err := w.saveSet(set, "proposals: "+set.ID+" for "+p.run.ID); err != nil {
			return nil, nil, err
		}
		p.step.Set = set.ID
	} else if p.ai && (p.step.Mode == ModeStep || p.step.Mode == ModeFixFirst) {
		p.step.Note += " tun3s's rules have nothing to propose here (" + rulesCover + "): ask the AI, or change it yourself, then log again."
	}
	return p.run, set, w.record(p)
}

// aiProgrammeSystem is the system prompt for a programme step.
const aiProgrammeSystem = `You help people tune their own car one supervised step at a time, in tun3s, a calibration editor for TunerPro definitions. You get the programme the person chose, what they declared about the car, the steps so far, a summary of the latest log (its channels, each full-throttle pull, the problems tun3s's offline checks found and the samples around them), and the parameters you may change: for each, the cells you may change with their current values, the direction they may move, and how far one step may go.

Propose this one step, as the prompt describes it: only in the parameters and cells listed, only in the direction given, within the limits given. When the step is to fix the log first, only make the tune more conservative. Fewer changes are better than many. Propose nothing you can't justify from the log and say why in the notes. tun3s checks every proposal against the same limits and drops any that breaks one, and the person reviews each cell before anything changes, so stay inside them.

Rows and columns are the numbers shown in the tables (from 1). Give each value in the parameter's unit. In each reason, say what the change is for and why this much. In the notes, say what to log next and what this log can't tell. Never call a change safe: tun3s doesn't judge that, and neither can you without seeing the engine.`

// PromptProgramme asks a model for the running programme's next step from
// a log. A step tun3s decides on its own (a log it can't use, a back-off,
// the target reached, the caps) is ErrNoAIStep: take it with
// ProgrammeStep.
func (w *Workspace) PromptProgramme(s *Session, l *Log) (AIRequest, error) {
	p, err := w.plan(s, l)
	if err != nil {
		return AIRequest{}, err
	}
	if !p.ai {
		return AIRequest{}, fmt.Errorf("%w: %s", ErrNoAIStep, p.step.Note)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Programme: %s. %s\nDeclared about the car: %s.\n", p.prog.Title, p.prog.Goal, p.run.Declared.Summary())
	if miss := p.prog.Missing(p.run.Declared); len(miss) > 0 {
		fmt.Fprintf(&b, "Not declared: %s, so the limits below are halved.\n", strings.Join(miss, ", "))
	}
	for _, st := range p.run.Steps {
		fmt.Fprintf(&b, "Step %d (%s): %s\n", st.N, st.Mode, st.Note)
	}
	fmt.Fprintf(&b, "This is step %d. %s\n\n", p.step.N, p.reason)
	logSummary(&b, l, p.r, s, w.Config.Vehicle)
	b.WriteString("\nParameters you may change, and only these. Values are the ROM's now; cells marked · can't be changed in this step.\n")
	for _, c := range p.cands {
		writeCandidate(&b, c, p.lim)
	}
	b.WriteString("\nPropose this one step, within the rules and limits above, as JSON.")
	return AIRequest{Title: "Programme step: " + p.prog.Title, System: aiProgrammeSystem, Prompt: b.String(), Schema: proposeSchema}, nil
}

// SaveProgrammeAI checks a model's answer to PromptProgramme, saves its
// proposals through the guardrails, and records the step.
func (w *Workspace) SaveProgrammeAI(s *Session, l *Log, req AIRequest, ans AIAnswer) (*Run, *ProposalSet, error) {
	a, err := parseAnswer(ans.Text)
	if err != nil {
		return nil, nil, err
	}
	p, err := w.plan(s, l)
	if err != nil {
		return nil, nil, err
	}
	if !p.ai {
		return nil, nil, fmt.Errorf("%w: %s", ErrNoAIStep, p.step.Note)
	}
	set := w.newSet(SourceAI, l, p.r)
	set.Run, set.Mode = p.run.ID, p.step.Mode
	if err := w.saveAI(s, p.r, p.cands, p.lim, set, req, ans, a); err != nil {
		return nil, nil, err
	}
	p.step.Set = set.ID
	return p.run, set, w.record(p)
}

// record adds the step to the run, ends the run if the step did, and
// commits it.
func (w *Workspace) record(p *stepPlan) error {
	run := p.run
	run.Steps = append(run.Steps, p.step)
	if p.finish != "" {
		run.Status, run.Ended = p.finish, p.step.Note
	}
	return w.saveRun(run, fmt.Sprintf("programme: %s step %d (%s)", run.ID, p.step.N, p.step.Mode))
}

// setRules are the limits and direction for accepting a proposal from
// set: a programme's set keeps its programme's scaled limits and rules.
// The direction comes from the family and the run, never the file alone.
func (w *Workspace) setRules(set *ProposalSet, fam explain.Family, unit string, ctx *guard.Context) (guard.Limits, error) {
	ctx.Direction, ctx.Because = directionFor("", fam, unit)
	if set.Run == "" {
		return w.limits(), nil
	}
	run, err := w.Run(set.Run)
	if err != nil {
		return nil, err
	}
	prog := run.Prog()
	lim := w.limits().Scale(prog.Scale(run.Declared))
	switch set.Mode {
	case ModeBackOff:
		ctx.Direction, ctx.Because = backOffRule(prog, fam, run.Declared)
	case ModeStep:
		if dir, why, ok := prog.Direction(fam, run.Declared); ok {
			ctx.Direction, ctx.Because = dir, why
		} else if prog.ID != programme.Fix {
			return nil, &GuardError{Problems: []guard.Problem{{Param: string(fam), Row: -1, Why: prog.Title + " may not change " + string(fam)}}}
		}
	}
	return lim, nil
}

func sentence(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// --- storage -------------------------------------------------------------------

func (w *Workspace) runIndexRel() string { return ProgrammesDir + "/index.json" }

func (w *Workspace) runIndex() ([]string, error) {
	path := w.Path(w.runIndexRel())
	if !w.env.Files.Exists(path) {
		return nil, nil
	}
	b, err := w.env.Files.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var ids []string
	if err := json.Unmarshal(b, &ids); err != nil {
		return nil, fmt.Errorf("%s: %w", w.runIndexRel(), err)
	}
	return ids, nil
}

// Runs lists the workspace's programme runs, oldest first.
func (w *Workspace) Runs() ([]*Run, error) {
	ids, err := w.runIndex()
	if err != nil {
		return nil, err
	}
	out := make([]*Run, 0, len(ids))
	for _, id := range ids {
		r, err := w.Run(id)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// Run reads one run by ID, or "last".
func (w *Workspace) Run(id string) (*Run, error) {
	ids, err := w.runIndex()
	if err != nil {
		return nil, err
	}
	if id == "last" && len(ids) > 0 {
		id = ids[len(ids)-1]
	}
	if !contains(ids, id) {
		return nil, fmt.Errorf("%w: no run %q", ErrNoRun, id)
	}
	b, err := w.env.Files.ReadFile(w.Path(ProgrammesDir + "/" + id + ".json"))
	if err != nil {
		return nil, err
	}
	var r Run
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	return &r, nil
}

// ActiveRun is the running programme, or ErrNoRun.
func (w *Workspace) ActiveRun() (*Run, error) {
	ids, err := w.runIndex()
	if err != nil {
		return nil, err
	}
	for i := len(ids) - 1; i >= 0; i-- {
		r, err := w.Run(ids[i])
		if err != nil {
			return nil, err
		}
		if r.Active() {
			return r, nil
		}
	}
	return nil, ErrNoRun
}

// saveRun writes a run, adds it to the index, and commits both.
func (w *Workspace) saveRun(r *Run, message string) error {
	if err := w.env.Files.MkdirAll(w.Path(ProgrammesDir)); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := w.env.Files.WriteFile(w.Path(r.Rel()), append(b, '\n')); err != nil {
		return err
	}
	ids, err := w.runIndex()
	if err != nil {
		return err
	}
	if !contains(ids, r.ID) {
		ib, _ := json.MarshalIndent(append(ids, r.ID), "", "  ")
		if err := w.env.Files.WriteFile(w.Path(w.runIndexRel()), append(ib, '\n')); err != nil {
			return err
		}
	}
	if _, err := w.repo.Commit(message, r.Rel(), w.runIndexRel()); err != nil && !errors.Is(err, ErrNoChanges) {
		return err
	}
	return nil
}

// GuardFamily is a family the guardrails cover: its name in config.yaml
// and on the command line, and the unit its limits are shown in.
type GuardFamily struct {
	Name   string
	Family explain.Family
	Unit   string
}

// GuardFamilies are the families proposals may touch, in display order.
var GuardFamilies = []GuardFamily{
	{"ignition", explain.Ignition, "°"},
	{"fuel", explain.Fuel, ""},
	{"boost", explain.Boost, "hPa"},
	{"torque", explain.Torque, ""},
	{"pedal", explain.Pedal, ""},
}

// LookupGuardFamily finds a family by its name.
func LookupGuardFamily(name string) (GuardFamily, bool) {
	for _, g := range GuardFamilies {
		if strings.EqualFold(strings.TrimSpace(name), g.Name) {
			return g, true
		}
	}
	return GuardFamily{}, false
}

// ExpertWarnings explains why expert bounds widen nothing: they don't
// match their typed confirmation, or can't be read.
func ExpertWarnings(e Env) error {
	if e.ExpertBounds == nil {
		return nil
	}
	_, err := e.ExpertBounds()
	return err
}
