package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/diff"
	"github.com/mmuhlariholdings/tun3s/internal/core/edit"
	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
	"github.com/mmuhlariholdings/tun3s/internal/core/finding"
	"github.com/mmuhlariholdings/tun3s/internal/core/guard"
	"github.com/mmuhlariholdings/tun3s/internal/core/overlay"
	"github.com/mmuhlariholdings/tun3s/internal/core/values"
)

// Errors about proposals.
var (
	ErrNoProposal   = errors.New("no such proposal")
	ErrNotOpen      = errors.New("the proposal was already reviewed")
	ErrNoFindings   = errors.New("the log shows nothing to fix")
	ErrNoCandidates = errors.New("no parameter to propose for")
)

// ProposalsDir holds proposal sets, one JSON file each, and index.json
// listing them (ADR-0024 §2). Everything in it is committed.
const ProposalsDir = "proposals"

// Proposal sources.
const (
	SourceRules = "rules" // tun3s's rule-based baseline, offline
	SourceAI    = "ai"
)

// Proposal statuses.
const (
	StatusOpen     = "open"
	StatusAccepted = "accepted"
	StatusPartly   = "partly accepted"
	StatusRejected = "rejected"
)

// ProposedCell is one cell of a proposal, in the parameter's units, with
// its value when proposed and in stock.
type ProposedCell struct {
	Row     int     `json:"row"`
	Col     int     `json:"col"`
	Current float64 `json:"current"`
	Stock   float64 `json:"stock"`
	New     float64 `json:"new"`
}

// AcceptedCell is a value the user accepted, after any edit.
type AcceptedCell struct {
	Row   int     `json:"row"`
	Col   int     `json:"col"`
	Value float64 `json:"value"`
}

// Proposal is a change to one parameter that passed the guardrails.
type Proposal struct {
	ID        string         `json:"id"` // p1, p2, …
	ParamID   def.ID         `json:"param_id"`
	Param     string         `json:"param"`
	Family    string         `json:"family"`
	Unit      string         `json:"unit,omitempty"`
	Direction string         `json:"direction,omitempty"` // lower, raise
	Rule      string         `json:"rule,omitempty"`      // why: "fixing knock may only retard timing"
	Cells     []ProposedCell `json:"cells"`
	Reason    string         `json:"reason"`
	Findings  []string       `json:"findings,omitempty"`
	Status    string         `json:"status"`
	Accepted  []AcceptedCell `json:"accepted,omitempty"`
}

// Dropped is a proposal the guardrails turned down.
type Dropped struct {
	Param string `json:"param"`
	Why   string `json:"why"`
}

// ProposalSet is one round of proposals from one log, and the exchange
// that produced it.
type ProposalSet struct {
	ID        string     `json:"id"`
	Created   time.Time  `json:"created"`
	Source    string     `json:"source"` // rules or ai
	Model     string     `json:"model,omitempty"`
	Log       string     `json:"log"`
	Findings  []string   `json:"findings"`
	Proposals []Proposal `json:"proposals"`
	Dropped   []Dropped  `json:"dropped,omitempty"`
	// Programme sets: the run, and the step's mode (programme.go).
	Run    string `json:"run,omitempty"`
	Mode   string `json:"mode,omitempty"`
	Notes  string `json:"notes,omitempty"`  // what the model added
	Prompt string `json:"prompt,omitempty"` // the exchange, AI only
	Answer string `json:"answer,omitempty"`
}

// Rel is the set's file in the workspace.
func (ps *ProposalSet) Rel() string { return ProposalsDir + "/" + ps.ID + ".json" }

// Find returns the proposal with id, or nil.
func (ps *ProposalSet) Find(id string) *Proposal {
	for i := range ps.Proposals {
		if strings.EqualFold(ps.Proposals[i].ID, id) {
			return &ps.Proposals[i]
		}
	}
	return nil
}

// Open counts the proposals not yet reviewed.
func (ps *ProposalSet) Open() int {
	n := 0
	for _, p := range ps.Proposals {
		if p.Status == StatusOpen {
			n++
		}
	}
	return n
}

// SourceText says who made the set: "tun3s's rules" or "AI (model)".
func (ps *ProposalSet) SourceText() string {
	if ps.Source == SourceAI {
		return "AI (" + ps.Model + ")"
	}
	return "tun3s's rules"
}

// ProposalNote is what every proposal screen says (ADR-0024 §5).
const ProposalNote = "Proposals passed tun3s's guardrails, which are general starting points, not limits for your engine. Passing them doesn't make a change safe: tun3s doesn't judge that. Review every cell before accepting."

// --- guardrail context -------------------------------------------------------

// candidate is a table or scalar a proposal may change, with what the
// guardrails need to know about it.
type candidate struct {
	p       def.Parameter
	family  explain.Family
	unit    string
	cur     [][]float64
	stock   [][]float64
	ctx     guard.Context
	hits    [][]float64 // samples per cell inside the findings' windows; nil for a scalar
	mean    [][]float64 // the rule's channel averaged per cell, NaN where none
	findIDs []string
	xs, ys  []string // axis labels as read
}

// Limits are the guardrails in force: the defaults, widened by any expert
// bounds the user confirmed, then lowered by the guardrails: section.
func Limits(e Env) guard.Limits {
	l := guard.Defaults()
	if e.ExpertBounds != nil {
		if wide, err := e.ExpertBounds(); err == nil {
			l, _ = l.Expert(wide)
		}
	}
	if e.GuardLimits != nil {
		if over, err := e.GuardLimits(); err == nil {
			l, _ = l.With(over)
		}
	}
	return l
}

func (w *Workspace) limits() guard.Limits { return Limits(w.env) }

// Limits are the guardrails in force for this workspace's proposals.
func (w *Workspace) Limits() guard.Limits { return w.limits() }

// paramContext is the guardrail context for p: locks, whether it can be
// written, and its limits.
func paramContext(s *Session, p def.Parameter) guard.Context {
	c := p.Base()
	ctx := guard.Context{Locked: s.Locked(c.ID), Lo: math.Inf(-1), Hi: math.Inf(1)}
	_, _, _, l, sc, bounds, ok := cells(p)
	if !ok {
		ctx.ReadOnly = "only tables and scalars can be proposed for"
		return ctx
	}
	inv, err := s.inverter(c.ID, sc, l)
	if err != nil {
		ctx.ReadOnly = err.Error()
		return ctx
	}
	ctx.Lo, ctx.Hi = limits(inv, bounds)
	return ctx
}

// grids reads p now and in the baseline.
func grids(s *Session, p def.Parameter) (cur, stock [][]float64, err error) {
	rows, cols, addr, l, sc, _, ok := cells(p)
	if !ok {
		return nil, nil, fmt.Errorf("%s: %w", p.Base().Title, ErrReadOnly)
	}
	if cur, err = grid(s.Image, rows, cols, addr, l, sc); err != nil {
		return nil, nil, err
	}
	stock, err = grid(s.Baseline(), rows, cols, addr, l, sc)
	return cur, stock, err
}

// directionFor is the direction rule for a family when fixing a finding,
// and why (ADR-0024 §2): fixes only make the tune more conservative.
func directionFor(k finding.Kind, f explain.Family, unit string) (guard.Direction, string) {
	switch f {
	case explain.Ignition:
		return guard.Down, "fixing " + kindText(k) + " may only retard timing"
	case explain.Fuel:
		if mixtureUnit(unit) {
			return guard.Down, "fixing lean may only add fuel: a lower lambda or AFR target"
		}
		return guard.Up, "fixing lean may only add fuel"
	case explain.Boost:
		return guard.Down, "fixing " + kindText(k) + " may only lower boost targets or duty"
	case explain.Torque, explain.Pedal:
		return guard.Down, "fixing " + kindText(k) + " may only lower torque or pedal demand"
	}
	return guard.Any, ""
}

func kindText(k finding.Kind) string {
	if k == "" {
		return "a log issue"
	}
	return strings.ReplaceAll(string(k), "-", " ")
}

func mixtureUnit(unit string) bool {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "λ", "lambda", "afr", "a/f":
		return true
	}
	return false
}

// keepWindows is a mask of the samples inside any of the windows.
func keepWindows(t []float64, ws []finding.Window) []bool {
	keep := make([]bool, len(t))
	for i, x := range t {
		for _, w := range ws {
			if x >= w.From-1e-9 && x <= w.To+1e-9 {
				keep[i] = true
				break
			}
		}
	}
	return keep
}

// coverTable bins the samples inside the windows over a table's axes. It
// returns hits per cell and, with a value series, its mean per cell (NaN
// where no sample had one). ok is false when the axes can't be mapped to
// the log.
func (w *Workspace) coverTable(t *def.Table, tb *values.Table, l *Log, ws []finding.Window, value []float64) (hits, mean [][]float64, ok bool) {
	oneD := tb.Rows == 1 && t.Y.Source == def.AxisIndex
	refs, _ := w.AxisRefs(t)
	xc := l.Channel(refs.X)
	if !tb.X.Numeric || xc == nil {
		return nil, nil, false
	}
	in := overlay.Input{X: tb.X.Values, XS: xc.Values, Time: l.Frame.Time, Keep: keepWindows(l.Frame.Time, ws), Value: value}
	if oneD {
		in.Y = []float64{0}
	} else {
		yc := l.Channel(refs.Y)
		if !tb.Y.Numeric || yc == nil {
			return nil, nil, false
		}
		in.Y, in.YS = tb.Y.Values, yc.Values
	}
	r, err := overlay.Bin(in)
	if err != nil {
		return nil, nil, false
	}
	hits, mean = make([][]float64, tb.Rows), make([][]float64, tb.Rows)
	visited := false
	for i := range hits {
		hits[i], mean[i] = make([]float64, tb.Cols), make([]float64, tb.Cols)
		for j := range hits[i] {
			c := r.Cells[i][j]
			hits[i][j] = c.Hits
			mean[i][j] = math.NaN()
			if m, ok := c.Mean(); ok {
				mean[i][j] = m
			}
			visited = visited || c.Hits > 0
		}
	}
	return hits, mean, visited
}

// near allows the cells with hits and their neighbours (ADR-0024 §2: give
// or take interpolation into neighbours).
func near(hits [][]float64) func(r, c int) bool {
	return func(r, c int) bool {
		for i := r - 1; i <= r+1; i++ {
			for j := c - 1; j <= c+1; j++ {
				if i >= 0 && i < len(hits) && j >= 0 && j < len(hits[i]) && hits[i][j] > 0 {
					return true
				}
			}
		}
		return false
	}
}

// candidates are the tables in the families a finding points to whose axes
// map to the log and were visited inside its windows. Parameters no
// proposal may touch are left out.
func (w *Workspace) candidates(s *Session, l *Log, fd finding.Finding, value []float64) []candidate {
	var out []candidate
	fams := map[explain.Family]bool{}
	for _, f := range relatedFamilies[fd.Kind] {
		fams[f] = true
	}
	for _, p := range s.Def.Params {
		t, ok := p.(*def.Table)
		if !ok {
			continue
		}
		c := t.Base()
		fam := explain.Explain(s.Def, p).Family
		if !fams[fam] || guard.Never(c.Title, fam) {
			continue
		}
		rd, err := s.Read(t)
		if err != nil {
			continue
		}
		hits, mean, ok := w.coverTable(t, rd.Table, l, fd.Windows, value)
		if !ok {
			continue
		}
		cur, stock, err := grids(s, p)
		if err != nil {
			continue
		}
		ctx := paramContext(s, p)
		ctx.Direction, ctx.Because = directionFor(fd.Kind, fam, c.Unit)
		ctx.Allowed = near(hits)
		out = append(out, candidate{
			p: p, family: fam, unit: c.Unit, cur: cur, stock: stock, ctx: ctx, hits: hits, mean: mean,
			findIDs: []string{fd.Title}, xs: rd.Table.X.Labels, ys: rd.Table.Y.Labels,
		})
	}
	return out
}

// --- the rule-based baseline -------------------------------------------------

// knockSeries is the largest knock retard across the knock channels at
// each sample, or nil when the log has none.
func knockSeries(l *Log) []float64 {
	var chans [][]float64
	for sem, i := range l.Mapping {
		if (sem == "knock" || strings.HasPrefix(sem, "knock_cyl[")) && i < len(l.Frame.Channels) {
			chans = append(chans, l.Frame.Channels[i].Values)
		}
	}
	if len(chans) == 0 {
		return nil
	}
	out := make([]float64, len(l.Frame.Time))
	for i := range out {
		for _, c := range chans {
			if i < len(c) && !math.IsNaN(c[i]) {
				out[i] = math.Max(out[i], math.Abs(c[i]))
			}
		}
	}
	return out
}

// rules builds the cells of one rule proposal for a candidate: want gives
// the value a cell should take, from its current value and the rule's
// per-cell mean; NaN skips the cell.
func rules(c candidate, lim guard.Limits, want func(cur, mean float64) float64) []guard.Cell {
	var out []guard.Cell
	for i := range c.cur {
		for j := range c.cur[i] {
			if c.hits == nil || c.hits[i][j] == 0 || math.IsNaN(c.mean[i][j]) {
				continue
			}
			cur, stock := c.cur[i][j], c.stock[i][j]
			v := want(cur, c.mean[i][j])
			if math.IsNaN(v) || v == cur {
				continue
			}
			room := lim.MaxStep(c.family, c.unit, cur, stock, c.ctx.Direction)
			if room <= 0 {
				continue
			}
			v = cur + math.Copysign(math.Min(math.Abs(v-cur), room), v-cur)
			v = math.Max(c.ctx.Lo, math.Min(c.ctx.Hi, v))
			out = append(out, guard.Cell{Row: i, Col: j, Current: cur, Stock: stock, New: round(v, cur)})
		}
	}
	return out
}

// round keeps a proposed value to a sensible number of digits for its size.
func round(v, ref float64) float64 {
	scale := math.Pow(10, 3-math.Floor(math.Log10(math.Max(math.Abs(ref), 1e-6))))
	return math.Round(v*scale) / scale
}

// ProposeRules runs the rule-based baseline on a log and saves the set
// (proposals need a workspace: ADR-0024 §2). It works with AI off, and
// proposes the two fixes a tuner would start with: take timing out where
// knock was logged, by the knock retard seen in each cell; and richen
// lambda targets where the log ran lean, by the lambda error. Each step is
// cut to the guardrails' step and cap.
func (w *Workspace) ProposeRules(s *Session, l *Log) (*ProposalSet, error) {
	if s.Image == nil {
		return nil, ErrNoImage
	}
	r := Findings(l)
	if len(r.Findings) == 0 {
		return nil, ErrNoFindings
	}
	lim := w.limits()
	set := w.newSet(SourceRules, l, r)
	props := w.ruleProposals(s, l, r, lim)
	w.check(set, props, lim)
	if len(set.Proposals) == 0 && len(set.Dropped) == 0 {
		return nil, fmt.Errorf("%w: %s", ErrNoCandidates, rulesCover)
	}
	return set, w.saveSet(set, "proposals: "+set.ID+" from "+set.SourceText())
}

// rulesCover says what the rule-based baseline can fix.
const rulesCover = "tun3s's rules only retard timing where knock was logged and richen lambda targets where the log ran lean, in tables whose axes map to the log"

// ruleProposals are the baseline's fixes for a log's findings, cut to lim.
func (w *Workspace) ruleProposals(s *Session, l *Log, r finding.Result, lim guard.Limits) []built {
	var props []built
	for _, fd := range r.Findings {
		switch fd.Kind {
		case finding.Knock, finding.TimingPull:
			knock := knockSeries(l)
			if knock == nil {
				continue
			}
			for _, c := range w.candidates(s, l, fd, knock) {
				if c.family != explain.Ignition {
					continue
				}
				cells := rules(c, lim, func(cur, k float64) float64 {
					if k <= 0 {
						return math.NaN()
					}
					return cur - k
				})
				props = append(props, built{c, cells, fmt.Sprintf("Knock retard up to %s° was logged in these cells: take that much timing out, at most one step.", fnum(fd.Peak, 1))})
			}
		case finding.Lean:
			lam := l.Channel("lambda")
			if lam == nil {
				continue
			}
			for _, c := range w.candidates(s, l, fd, lam.Values) {
				if c.family != explain.Fuel || !mixtureUnit(c.unit) {
					continue
				}
				cells := rules(c, lim, func(cur, actual float64) float64 {
					if actual <= cur {
						return math.NaN()
					}
					return cur * cur / actual // richen by the lambda error
				})
				props = append(props, built{c, cells, fmt.Sprintf("Lambda ran up to %s, leaner than these targets: lower them by the error, at most one step.", fnum(fd.Peak, 2))})
			}
		}
	}
	return props
}

// built is a proposal before the guardrails.
type built struct {
	c      candidate
	cells  []guard.Cell
	reason string
}

// check runs each built proposal through the guardrails, merging proposals
// for the same parameter (the first reason wins), and files it in set as
// kept or dropped.
func (w *Workspace) check(set *ProposalSet, props []built, lim guard.Limits) {
	merged := map[def.ID]int{}
	var order []built
	for _, b := range props {
		id := b.c.p.Base().ID
		if i, ok := merged[id]; ok {
			seen := map[[2]int]bool{}
			for _, x := range order[i].cells {
				seen[[2]int{x.Row, x.Col}] = true
			}
			for _, x := range b.cells {
				if !seen[[2]int{x.Row, x.Col}] {
					order[i].cells = append(order[i].cells, x)
				}
			}
			order[i].c.findIDs = appendNew(order[i].c.findIDs, b.c.findIDs...)
			continue
		}
		merged[id] = len(order)
		order = append(order, b)
	}
	for _, b := range order {
		c := b.c.p.Base()
		gp := guard.Proposal{Param: c.Title, Family: b.c.family, Unit: c.Unit, Cells: b.cells}
		gp, probs := guard.Clean(gp, b.c.ctx, lim)
		if len(probs) > 0 {
			set.Dropped = append(set.Dropped, Dropped{Param: c.Title, Why: problemsText(probs)})
			continue
		}
		p := Proposal{
			ID: fmt.Sprintf("p%d", len(set.Proposals)+1), ParamID: c.ID, Param: c.Title,
			Family: string(b.c.family), Unit: c.Unit, Reason: b.reason, Findings: b.c.findIDs, Status: StatusOpen,
		}
		if b.c.ctx.Direction != guard.Any {
			p.Direction, p.Rule = b.c.ctx.Direction.String(), b.c.ctx.Because
		}
		sort.Slice(gp.Cells, func(i, j int) bool {
			a, b := gp.Cells[i], gp.Cells[j]
			return a.Row < b.Row || a.Row == b.Row && a.Col < b.Col
		})
		for _, x := range gp.Cells {
			p.Cells = append(p.Cells, ProposedCell{Row: x.Row, Col: x.Col, Current: x.Current, Stock: x.Stock, New: x.New})
		}
		set.Proposals = append(set.Proposals, p)
	}
}

func appendNew(list []string, more ...string) []string {
	for _, m := range more {
		found := false
		for _, x := range list {
			found = found || x == m
		}
		if !found {
			list = append(list, m)
		}
	}
	return list
}

// problemsText is the first few problems, for a dropped proposal.
func problemsText(ps []guard.Problem) string {
	var b strings.Builder
	for i, p := range ps {
		if i == 3 {
			fmt.Fprintf(&b, "; and %d more", len(ps)-3)
			break
		}
		if i > 0 {
			b.WriteString("; ")
		}
		s := p.String()
		b.WriteString(strings.TrimPrefix(s, p.Param+": "))
	}
	return b.String()
}

// newSet starts a proposal set named by the time and source.
func (w *Workspace) newSet(source string, l *Log, r finding.Result) *ProposalSet {
	now := w.env.now()
	id := now.Format("2006-01-02-150405") + "-" + source
	// Two sets in the same second get -2, -3, … rather than overwrite.
	ids, _ := w.proposalIndex()
	taken := map[string]bool{}
	for _, x := range ids {
		taken[x] = true
	}
	for n, base := 2, id; taken[id]; n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	set := &ProposalSet{ID: id, Created: now.UTC().Truncate(time.Second), Source: source}
	if l != nil {
		set.Log = l.Name
	}
	for _, fd := range r.Findings {
		set.Findings = append(set.Findings, fd.Severity.String()+": "+fd.Title+": "+fd.Detail)
	}
	return set
}

// --- storage -------------------------------------------------------------------

func (w *Workspace) indexRel() string { return ProposalsDir + "/index.json" }

// ProposalSets lists the workspace's proposal sets, oldest first.
func (w *Workspace) ProposalSets() ([]*ProposalSet, error) {
	ids, err := w.proposalIndex()
	if err != nil {
		return nil, err
	}
	out := make([]*ProposalSet, 0, len(ids))
	for _, id := range ids {
		set, err := w.ProposalSet(id)
		if err != nil {
			return nil, err
		}
		out = append(out, set)
	}
	return out, nil
}

func (w *Workspace) proposalIndex() ([]string, error) {
	path := w.Path(w.indexRel())
	if !w.env.Files.Exists(path) {
		return nil, nil
	}
	b, err := w.env.Files.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var ids []string
	if err := json.Unmarshal(b, &ids); err != nil {
		return nil, fmt.Errorf("%s: %w", w.indexRel(), err)
	}
	return ids, nil
}

// ProposalSet reads one set; id may be a unique prefix, or "last".
func (w *Workspace) ProposalSet(id string) (*ProposalSet, error) {
	ids, err := w.proposalIndex()
	if err != nil {
		return nil, err
	}
	match := ""
	for _, x := range ids {
		if x == id {
			match = x
			break
		}
		if strings.HasPrefix(x, id) && id != "" {
			if match != "" {
				return nil, fmt.Errorf("%w: %q matches more than one set", ErrNoProposal, id)
			}
			match = x
		}
	}
	if id == "last" && len(ids) > 0 {
		match = ids[len(ids)-1]
	}
	if match == "" {
		return nil, fmt.Errorf("%w: no proposal set %q", ErrNoProposal, id)
	}
	b, err := w.env.Files.ReadFile(w.Path(ProposalsDir + "/" + match + ".json"))
	if err != nil {
		return nil, err
	}
	var set ProposalSet
	if err := json.Unmarshal(b, &set); err != nil {
		return nil, fmt.Errorf("%s: %w", match, err)
	}
	return &set, nil
}

// saveSet writes a set, adds it to the index, and commits both.
func (w *Workspace) saveSet(set *ProposalSet, message string) error {
	if err := w.env.Files.MkdirAll(w.Path(ProposalsDir)); err != nil {
		return err
	}
	b, err := json.MarshalIndent(set, "", "  ")
	if err != nil {
		return err
	}
	if err := w.env.Files.WriteFile(w.Path(set.Rel()), append(b, '\n')); err != nil {
		return err
	}
	ids, err := w.proposalIndex()
	if err != nil {
		return err
	}
	found := false
	for _, x := range ids {
		found = found || x == set.ID
	}
	if !found {
		ids = append(ids, set.ID)
		ib, _ := json.MarshalIndent(ids, "", "  ")
		if err := w.env.Files.WriteFile(w.Path(w.indexRel()), append(ib, '\n')); err != nil {
			return err
		}
	}
	if _, err := w.repo.Commit(message, set.Rel(), w.indexRel()); err != nil && !errors.Is(err, ErrNoChanges) {
		return err
	}
	return nil
}

// --- review ----------------------------------------------------------------------

// Accept applies a proposal, or the cells listed of it, as one undoable
// edit whose patches name the proposal as their source. edits gives new
// values for some cells (edit before accepting); they go through the
// guardrails like the proposal's own. The guardrails are checked again
// against the ROM as it is now, so nothing outside them is applied by any
// path. The set records what was accepted, and is committed; the ROM is
// saved with the next revision.
func (w *Workspace) Accept(s *Session, set *ProposalSet, id string, only []edit.Cell, edits map[edit.Cell]float64) (EditResult, error) {
	pr := set.Find(id)
	if pr == nil {
		return EditResult{}, fmt.Errorf("%w: %s has no %s", ErrNoProposal, set.ID, id)
	}
	if pr.Status != StatusOpen {
		return EditResult{}, fmt.Errorf("%s: %w (%s)", pr.ID, ErrNotOpen, pr.Status)
	}
	p := s.Def.Lookup(pr.ParamID)
	if p == nil {
		return EditResult{}, fmt.Errorf("%w: %s is not in this definition", ErrNotFound, pr.Param)
	}
	want := map[edit.Cell]bool{}
	for _, c := range only {
		want[c] = true
	}
	cur, stock, err := grids(s, p)
	if err != nil {
		return EditResult{}, err
	}
	fam := explain.Family(pr.Family)
	if f := explain.Explain(s.Def, p).Family; f != fam {
		fam = f // the definition is the authority, not the file
	}
	// The direction comes from the parameter's family, not the file, so an
	// edited file can't loosen it; the file's wording is kept for messages.
	ctx := paramContext(s, p)
	lim, err := w.setRules(set, fam, p.Base().Unit, &ctx)
	if err != nil {
		return EditResult{}, err
	}
	if pr.Rule != "" && ctx.Direction != guard.Any {
		ctx.Because = pr.Rule
	}
	allowed := map[edit.Cell]bool{}
	gp := guard.Proposal{Param: p.Base().Title, Family: fam, Unit: p.Base().Unit}
	for _, pc := range pr.Cells {
		cell := edit.Cell{Row: pc.Row, Col: pc.Col}
		allowed[cell] = true
		if len(want) > 0 && !want[cell] {
			continue
		}
		if pc.Row >= len(cur) || pc.Col >= len(cur[pc.Row]) {
			return EditResult{}, fmt.Errorf("%s: cell %d,%d is outside the table", pr.Param, pc.Row+1, pc.Col+1)
		}
		v := pc.New
		if e, ok := edits[cell]; ok {
			v = e
		}
		gp.Cells = append(gp.Cells, guard.Cell{Row: pc.Row, Col: pc.Col, Current: cur[pc.Row][pc.Col], Stock: stock[pc.Row][pc.Col], New: v})
	}
	for c := range want {
		if !allowed[c] {
			return EditResult{}, fmt.Errorf("%s: cell %d,%d isn't part of %s", pr.Param, c.Row+1, c.Col+1, pr.ID)
		}
	}
	for c := range edits {
		if !allowed[c] {
			return EditResult{}, fmt.Errorf("%s: cell %d,%d isn't part of %s", pr.Param, c.Row+1, c.Col+1, pr.ID)
		}
	}
	ctx.Allowed = func(r, c int) bool { return allowed[edit.Cell{Row: r, Col: c}] }
	gp, probs := guard.Clean(gp, ctx, lim)
	if len(probs) > 0 {
		return EditResult{}, &GuardError{Problems: probs}
	}
	targets := make([]edit.Target, 0, len(gp.Cells))
	sel := edit.Selection{R0: math.MaxInt, C0: math.MaxInt, R1: -1, C1: -1}
	for _, x := range gp.Cells {
		targets = append(targets, edit.Target{Cell: edit.Cell{Row: x.Row, Col: x.Col}, Value: x.New})
		sel.R0, sel.C0 = min(sel.R0, x.Row), min(sel.C0, x.Col)
		sel.R1, sel.C1 = max(sel.R1, x.Row), max(sel.C1, x.Col)
	}
	label := "accept proposal " + pr.ID
	res, err := s.edit(p, sel, edit.Values(label, targets), false, "proposal "+set.ID+"/"+pr.ID)
	if err != nil {
		return EditResult{}, err
	}
	// Record what the cells hold now, after rounding to what they can store.
	after, _, err := grids(s, p)
	if err != nil {
		return EditResult{}, err
	}
	for _, x := range gp.Cells {
		pr.Accepted = append(pr.Accepted, AcceptedCell{Row: x.Row, Col: x.Col, Value: after[x.Row][x.Col]})
	}
	pr.Status = StatusAccepted
	if len(gp.Cells) < len(pr.Cells) {
		pr.Status = StatusPartly
	}
	return res, w.saveSet(set, fmt.Sprintf("proposals: %s %s %s", set.ID, pr.Status, pr.ID))
}

// Reject marks a proposal rejected, and commits the set.
func (w *Workspace) Reject(set *ProposalSet, id string) error {
	pr := set.Find(id)
	if pr == nil {
		return fmt.Errorf("%w: %s has no %s", ErrNoProposal, set.ID, id)
	}
	if pr.Status != StatusOpen {
		return fmt.Errorf("%s: %w (%s)", pr.ID, ErrNotOpen, pr.Status)
	}
	pr.Status = StatusRejected
	return w.saveSet(set, fmt.Sprintf("proposals: %s rejected %s", set.ID, pr.ID))
}

// GuardError is a proposal, or an edit of one, that fails the guardrails.
type GuardError struct{ Problems []guard.Problem }

func (e *GuardError) Error() string {
	return "outside the guardrails: " + problemsText(e.Problems)
}

// --- provenance ------------------------------------------------------------------

// AIMark is an accepted cell that still holds the value accepted.
type AIMark struct {
	Set, Proposal string
	Source        string // the set's SourceText
}

// Provenance maps each parameter to its cells that still hold a value
// accepted from a proposal, in img (the session's ROM when nil). A cell
// edited again, or undone, no longer counts (ADR-0024 §2).
func (w *Workspace) Provenance(s *Session, img []byte) (map[def.ID]map[edit.Cell]AIMark, error) {
	sets, err := w.ProposalSets()
	if err != nil {
		return nil, err
	}
	out := map[def.ID]map[edit.Cell]AIMark{}
	if s.Image == nil {
		return out, nil
	}
	read := s.Read
	if img != nil {
		read = func(p def.Parameter) (*Reading, error) { return s.ReadImage(p, img) }
	}
	cache := map[def.ID][][]float64{}
	for _, set := range sets {
		for _, pr := range set.Proposals {
			if len(pr.Accepted) == 0 {
				continue
			}
			p := s.Def.Lookup(pr.ParamID)
			if p == nil {
				continue
			}
			g, ok := cache[pr.ParamID]
			if !ok {
				rd, err := read(p)
				if err != nil {
					continue
				}
				switch {
				case rd.Table != nil:
					g = rd.Table.Values
				case rd.Scalar != nil:
					g = [][]float64{{rd.Scalar.Value}}
				}
				cache[pr.ParamID] = g
			}
			for _, a := range pr.Accepted {
				if a.Row < len(g) && a.Col < len(g[a.Row]) && sameValue(g[a.Row][a.Col], a.Value) {
					if out[pr.ParamID] == nil {
						out[pr.ParamID] = map[edit.Cell]AIMark{}
					}
					out[pr.ParamID][edit.Cell{Row: a.Row, Col: a.Col}] = AIMark{Set: set.ID, Proposal: pr.ID, Source: set.SourceText()}
				}
			}
		}
	}
	return out, nil
}

func sameValue(a, b float64) bool { return math.Abs(a-b) <= 1e-6*math.Max(1, math.Abs(b)) }

// AICount is how many changed cells hold accepted proposal values, where,
// and from whom.
type AICount struct {
	Cells   int
	Params  []string // titles, in definition order
	Sources []string // e.g. "AI (model)", "tun3s's rules"
	Sets    []string
}

// CountAI counts the cells in d's changes that are marked.
func CountAI(d diff.Result, marks map[def.ID]map[edit.Cell]AIMark) AICount {
	var c AICount
	for _, ch := range d.Changes {
		m := marks[ch.ID]
		if len(m) == 0 {
			continue
		}
		n := 0
		if len(ch.CellDiffs) == 0 {
			if mk, ok := m[edit.Cell{}]; ok {
				n = 1
				c.Sources, c.Sets = appendNew(c.Sources, mk.Source), appendNew(c.Sets, mk.Set)
			}
		}
		for _, cd := range ch.CellDiffs {
			if mk, ok := m[edit.Cell{Row: cd.Row, Col: cd.Col}]; ok {
				n++
				c.Sources, c.Sets = appendNew(c.Sources, mk.Source), appendNew(c.Sets, mk.Set)
			}
		}
		if n > 0 {
			c.Cells += n
			c.Params = append(c.Params, ch.Title)
		}
	}
	return c
}

// Summary is "3 cells in Ignition advance, from AI (model)", or "".
func (c AICount) Summary() string {
	if c.Cells == 0 {
		return ""
	}
	return fmt.Sprintf("%s in %s, from %s", plural(c.Cells, "cell"), strings.Join(c.Params, ", "), strings.Join(c.Sources, " and "))
}

// Trailer is the revision trailer naming proposed changes (ADR-0024 §2):
// AI-proposed when an AI made any of them, Proposed-by-rules when only
// tun3s's rules did; "" when there are none.
func (c AICount) Trailer() string {
	if c.Cells == 0 {
		return ""
	}
	name := "Proposed-by-rules"
	for _, src := range c.Sources {
		if strings.HasPrefix(src, "AI") {
			name = "AI-proposed"
		}
	}
	return name + ": " + c.Summary() + " (proposals " + strings.Join(c.Sets, ", ") + ")"
}
