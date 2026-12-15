package app_test

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/edit"
	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
	"github.com/mmuhlariholdings/tun3s/internal/core/guard"
	"github.com/mmuhlariholdings/tun3s/internal/infra/config"
	"github.com/mmuhlariholdings/tun3s/internal/infra/logcsv"
)

var trainingCar = filepath.Join("..", "..", "training", "car")

// trainingWorkspace is the training car as a workspace with its log: the
// log knocks between 4000 and 5000 rpm at high load, and runs lean above
// 5400 rpm in 4th.
func trainingWorkspace(t *testing.T, opt func(*app.Env)) (*app.Workspace, *app.Session, *app.Log) {
	t.Helper()
	e, _ := env(t)
	e.LogLoader = logcsv.Load
	e.Profiles = config.Registry{P: config.Paths{Config: t.TempDir()}}.Profiles
	if opt != nil {
		opt(&e)
	}
	w, err := app.Init(e, "trainer", "", "mhd")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.ImportBin(filepath.Join(trainingCar, "training.bin"), true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.ImportXDF(filepath.Join(trainingCar, "training.xdf")); err != nil {
		t.Fatal(err)
	}
	_, l, err := w.ImportLog(filepath.Join(trainingCar, "training-log.csv"), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := w.Session()
	if err != nil {
		t.Fatal(err)
	}
	return w, s, l
}

func TestProposeRules(t *testing.T) {
	w, s, l := trainingWorkspace(t, nil)
	set, err := w.ProposeRules(s, l)
	if err != nil {
		t.Fatal(err)
	}
	if set.Source != app.SourceRules || set.SourceText() != "tun3s's rules" || set.Log != "training-log.csv" || len(set.Findings) != 2 {
		t.Errorf("set: %+v", set)
	}
	if len(set.Proposals) != 2 || len(set.Dropped) != 0 {
		t.Fatalf("proposals %+v dropped %+v", set.Proposals, set.Dropped)
	}
	// Lean is the worse finding, so its fix comes first.
	lam, ign := set.Proposals[0], set.Proposals[1]
	if lam.Param != "Lambda target" || lam.Direction != "lower" || lam.Status != app.StatusOpen {
		t.Errorf("lambda: %+v", lam)
	}
	if ign.Param != "Ignition advance" || ign.Direction != "lower" || !strings.Contains(ign.Reason, "Knock retard up to 2.5°") {
		t.Errorf("ignition: %+v", ign)
	}
	for _, c := range ign.Cells {
		// Rows are rpm from 1500 in 500s: knock was logged from about 3900 to 5100.
		if c.New >= c.Current || c.Current-c.New > 2+1e-9 || c.Row < 4 || c.Row > 7 {
			t.Errorf("ignition cell %+v", c)
		}
	}
	for _, c := range lam.Cells {
		// At most 5 % richer a step, only at 90 % load and up, from 5000 rpm.
		if c.New >= c.Current || c.Current-c.New > 0.05*c.Current+1e-9 || c.Col < 7 || c.Row < 7 {
			t.Errorf("lambda cell %+v", c)
		}
	}
	if set.Open() != 2 || set.Find("P2") == nil || set.Find("p9") != nil {
		t.Error("Open/Find")
	}

	// Stored, listed and committed.
	sets, err := w.ProposalSets()
	if err != nil || len(sets) != 1 || sets[0].ID != set.ID || len(sets[0].Proposals) != 2 {
		t.Fatalf("sets: %v %v", sets, err)
	}
	if got, err := w.ProposalSet("last"); err != nil || got.ID != set.ID {
		t.Errorf("last: %v", err)
	}
	if _, err := w.ProposalSet("nope"); !errors.Is(err, app.ErrNoProposal) {
		t.Errorf("unknown set: %v", err)
	}
	revs, _ := w.Revisions()
	if len(revs) == 0 || !strings.HasPrefix(revs[0].Message, "proposals: "+set.ID) {
		t.Errorf("not committed: %+v", revs[:1])
	}
	// A second set in the same second gets its own ID.
	again, err := w.ProposeRules(s, l)
	if err != nil || again.ID != set.ID+"-2" {
		t.Errorf("second set: %v %v", again, err)
	}
	if sets, _ := w.ProposalSets(); len(sets) != 2 {
		t.Errorf("sets: %d", len(sets))
	}
}

func TestAcceptRejectAndProvenance(t *testing.T) {
	w, s, l := trainingWorkspace(t, nil)
	set, err := w.ProposeRules(s, l)
	if err != nil {
		t.Fatal(err)
	}
	ign := set.Find("p2")
	first := edit.Cell{Row: ign.Cells[0].Row, Col: ign.Cells[0].Col}

	// Edits outside the guardrails are refused, whichever path they take.
	var ge *app.GuardError
	if _, err := w.Accept(s, set, "p2", nil, map[edit.Cell]float64{first: ign.Cells[0].Current - 5}); !errors.As(err, &ge) || !strings.Contains(err.Error(), "at most 2° a step") {
		t.Errorf("too far: %v", err)
	}
	if _, err := w.Accept(s, set, "p2", nil, map[edit.Cell]float64{first: ign.Cells[0].Current + 1}); !errors.As(err, &ge) || !strings.Contains(err.Error(), "may only retard timing") {
		t.Errorf("wrong way: %v", err)
	}
	if _, err := w.Accept(s, set, "p2", []edit.Cell{{Row: 0, Col: 0}}, nil); err == nil || !strings.Contains(err.Error(), "isn't part of p2") {
		t.Errorf("foreign cell: %v", err)
	}
	if _, err := w.Accept(s, set, "p2", nil, map[edit.Cell]float64{{Row: 0, Col: 0}: 1}); err == nil || !strings.Contains(err.Error(), "isn't part of p2") {
		t.Errorf("foreign edit: %v", err)
	}
	p, _ := s.Find("Ignition advance")
	s.Lock(p.Base().ID, true)
	if _, err := w.Accept(s, set, "p2", nil, nil); !errors.As(err, &ge) || !strings.Contains(err.Error(), "locked") {
		t.Errorf("locked: %v", err)
	}
	s.Lock(p.Base().ID, false)
	if s.Dirty() {
		t.Fatal("a refused accept changed the ROM")
	}

	// Accept two cells, one edited.
	second := edit.Cell{Row: ign.Cells[1].Row, Col: ign.Cells[1].Col}
	edited := ign.Cells[1].Current - 0.5
	res, err := w.Accept(s, set, "p2", []edit.Cell{first, second}, map[edit.Cell]float64{second: edited})
	if err != nil || res.Cells != 2 {
		t.Fatalf("accept: %+v %v", res, err)
	}
	if got := set.Find("p2"); got.Status != app.StatusPartly || len(got.Accepted) != 2 || got.Accepted[1].Value != edited {
		t.Errorf("recorded: %+v", got)
	}
	if _, err := w.Accept(s, set, "p2", nil, nil); !errors.Is(err, app.ErrNotOpen) {
		t.Errorf("twice: %v", err)
	}
	marks, err := w.Provenance(s, nil)
	if err != nil || len(marks[p.Base().ID]) != 2 || marks[p.Base().ID][first].Proposal != "p2" {
		t.Fatalf("provenance: %v %v", marks, err)
	}

	// Undo clears the marks; redo brings them back.
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	if marks, _ := w.Provenance(s, nil); len(marks) != 0 {
		t.Errorf("after undo: %v", marks)
	}
	if _, err := s.Redo(); err != nil {
		t.Fatal(err)
	}

	// Saved as a revision, it survives reopening the workspace.
	if err := w.Reject(set, "p1"); err != nil {
		t.Fatal(err)
	}
	if err := w.Reject(set, "p1"); !errors.Is(err, app.ErrNotOpen) {
		t.Errorf("reject twice: %v", err)
	}
	if _, _, err := w.SaveRevision(s, ""); err != nil {
		t.Fatal(err)
	}
	w2, err := w.Open(w.Dir)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := w2.Session()
	if err != nil {
		t.Fatal(err)
	}
	if marks, _ := w2.Provenance(s2, nil); len(marks[p.Base().ID]) != 2 {
		t.Errorf("after reopening: %v", marks)
	}
	got, _ := w2.ProposalSet(set.ID)
	if got.Find("p1").Status != app.StatusRejected {
		t.Errorf("reject not kept: %+v", got.Find("p1"))
	}
	// Against stock, nothing is AI-proposed.
	stock, _ := w2.Image(app.RevStock)
	if marks, _ := w2.Provenance(s2, stock); len(marks) != 0 {
		t.Errorf("stock: %v", marks)
	}
}

func TestProposeRulesLimitsAndNothingToDo(t *testing.T) {
	// Lowered limits shrink the rules' steps.
	w, s, l := trainingWorkspace(t, func(e *app.Env) {
		e.GuardLimits = func() (map[explain.Family]guard.Limit, error) {
			return map[explain.Family]guard.Limit{explain.Ignition: {AbsStep: 0.5}}, nil
		}
	})
	set, err := w.ProposeRules(s, l)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range set.Find("p2").Cells {
		if c.Current-c.New > 0.5+1e-9 {
			t.Errorf("step %v", c)
		}
	}
	// A log with no findings has nothing to propose.
	w, s, _ = logWorkspace(t)
	_, clean, err := w.ImportLog(filepath.Join(fixtures, "synthetic-log.csv"), "", nil)
	if err == nil {
		if _, err := w.ProposeRules(s, clean); !errors.Is(err, app.ErrNoFindings) && !errors.Is(err, app.ErrNoCandidates) {
			t.Errorf("clean log: %v", err)
		}
	}
	// Findings, but no table in the families that maps to the log.
	_, findLog, err := w.ImportLog(filepath.Join(fixtures, "synthetic-findings-log.csv"), "generic", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.ProposeRules(s, findLog); !errors.Is(err, app.ErrNoCandidates) {
		t.Errorf("no candidates: %v", err)
	}
}
