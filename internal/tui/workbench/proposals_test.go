package workbench

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/edit"
	"github.com/mmuhlariholdings/tun3s/internal/infra/config"
	"github.com/mmuhlariholdings/tun3s/internal/infra/logcsv"
)

var trainingCar = filepath.Join("..", "..", "..", "training", "car")

// trainingHarness runs the workbench on a workspace made from the
// synthetic training car and its log.
func trainingHarness(t *testing.T, w, h int) (*harness, *app.Workspace) {
	t.Helper()
	env := wsEnv(t)
	env.LogLoader = logcsv.Load
	env.Profiles = config.Registry{P: config.Paths{Config: t.TempDir()}}.Profiles
	ws, err := app.Init(env, "trainer", "", "mhd")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ws.ImportBin(filepath.Join(trainingCar, "training.bin"), true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ws.ImportXDF(filepath.Join(trainingCar, "training.xdf")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ws.ImportLog(filepath.Join(trainingCar, "training-log.csv"), "", nil); err != nil {
		t.Fatal(err)
	}
	s, err := ws.Session()
	if err != nil {
		t.Fatal(err)
	}
	hs := newHarness(t, w, h)
	hs.s = NewWorkspaceShell(ws, s, nil)
	hs.s.Quit = func() { hs.quits++ }
	return hs, ws
}

func TestProposalsReview(t *testing.T) {
	hs, ws := trainingHarness(t, 120, 40)
	hs.press("<Space>ar")
	hs.wantToast("No proposals yet")

	hs.press("<Space>af")
	hs.wantTab("Proposals")
	hs.wantScreen("From tun3s's rules", "✧ p1 Lambda target", "lower only", "✧ p2 Ignition advance", "0.85 → 0.8075 λ", "not limits for your engine")
	if strings.Contains(strings.ToLower(hs.screen()), "safe to") {
		t.Error("a proposal is never called safe")
	}

	// p1's cell: a value past the guardrails is refused on accept; one
	// inside them is accepted.
	hs.press("je0.5<Enter>")
	hs.wantScreen("0.5 λ (changed)")
	hs.press("a")
	hs.wantToast("outside the guardrails")
	hs.press("e<C-u>0.84<Enter>a")
	hs.wantToast("accept proposal p1")
	set, _ := ws.ProposalSet("last")
	if p1 := set.Find("p1"); p1.Status != app.StatusAccepted || p1.Accepted[0].Value != 0.84 {
		t.Fatalf("p1: %+v", p1)
	}

	// p2 with its first cell left out.
	hs.press("jjs")
	hs.wantScreen("[ ] 6:8")
	hs.press("a")
	hs.wantToast("3 cells")
	set, _ = ws.ProposalSet("last")
	if p2 := set.Find("p2"); p2.Status != app.StatusPartly || len(p2.Accepted) != 3 {
		t.Fatalf("p2: %+v", p2)
	}
	hs.press("a")
	hs.wantToast("partly accepted already")

	// The table shows the badges: accepted ✦, still proposed nowhere.
	hs.press("<Enter>")
	ed := hs.s.activeTab().ed
	if ed == nil || ed.p.Name != "Ignition advance" || ed.row != 5 || ed.col != 7 {
		t.Fatalf("Enter opens the table at the cell: %+v", ed)
	}
	hs.screen()
	if m, ok := ed.marks[edit.Cell{Row: 6, Col: 8}]; !ok || m.open {
		t.Errorf("accepted mark: %+v %v", m, ok)
	}
	if _, ok := ed.marks[edit.Cell{Row: 5, Col: 7}]; ok {
		t.Error("the left-out cell has no mark")
	}
	hs.press("jl")
	hs.wantScreen("✦ Accepted proposal", "tun3s's rules")

	// A second set; r rejects, [ ] switch sets.
	hs.press("<Space>af")
	hs.wantScreen("set 2 of 2")
	hs.press("r")
	hs.wantToast("Rejected p1")
	hs.press("[")
	hs.wantScreen("set 1 of 2")

	// Saved with the trailer; the revision list shows the badge.
	hs.press("<C-s><Enter>")
	revs, _ := ws.Revisions()
	if len(revs) == 0 || !strings.Contains(revs[0].Body, "Proposed-by-rules:") {
		t.Fatalf("revision: %+v", revs)
	}
	hs.press("<Space>fr")
	hs.wantScreen("✦ rules")

	// Export asks a second time.
	out := filepath.Join(t.TempDir(), "out.bin")
	hs.press("<Space>fe<C-u>" + out + "<Enter>")
	hs.wantScreen("✦ From proposals: 4 cells")
	hs.press("y")
	hs.wantScreen("came from proposals, not from you")
	if _, err := os.Stat(out); err == nil {
		t.Fatal("exported before the second confirmation")
	}
	hs.press("y")
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("not exported: %v", err)
	}
}

type proposeExplainer struct {
	answer string
	got    []app.AIRequest
}

func (f *proposeExplainer) Explain(_ context.Context, r app.AIRequest) (app.AIAnswer, error) {
	f.got = append(f.got, r)
	return app.AIAnswer{Text: f.answer, Model: "fake-model"}, nil
}
func (f *proposeExplainer) Test(context.Context) error { return nil }

func TestProposalsAI(t *testing.T) {
	hs, _ := trainingHarness(t, 120, 40)
	ex := &proposeExplainer{answer: `{"proposals":[{"parameter":"Ignition advance","cells":[{"row":7,"col":8,"value":17.5}],"reason":"1.5° less where it knocked.","findings":["Knock"]}],"notes":""}`}
	st := &aiStore{}
	hs.s.Configure(Settings{AI: st.ports(ex)})

	hs.press("<Space>aF")
	hs.wantTab("AI: Propose fixes for this log")
	if v := hs.s.activeTab().ai; v.req.Schema == "" || !strings.Contains(v.req.Clipboard(), "Answer with JSON only") {
		t.Errorf("request: %+v", v.req)
	}
	st.cfg, st.key = app.AIConfig{Enabled: true, Model: "fake-model"}, "k"
	hs.press("<Space>aF<Enter>")
	if len(ex.got) != 1 || ex.got[0].Schema == "" {
		t.Fatalf("sent: %+v", ex.got)
	}
	hs.wantTab("Proposals")
	hs.wantScreen("From AI (fake-model)", "✧ p1 Ignition advance", "19.5 → 17.5 °")

	ex.answer = "Take some timing out."
	hs.press("<Space>aF<Enter>")
	hs.wantTab("AI: Propose fixes for this log")
	hs.wantScreen("isn't in the format", "asked for")
}

func TestGoldenProposals(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		for _, v := range []struct{ name, keys string }{
			{"proposals", "<Space>af"},
			{"proposals-table", "<Space>afjja<Enter>"},
		} {
			name := fmt.Sprintf("%s-%dx%d", v.name, size[0], size[1])
			t.Run(name, func(t *testing.T) {
				resetTheme(t)
				hs, _ := trainingHarness(t, size[0], size[1])
				got := hs.press(v.keys).screen()
				got = revTime.ReplaceAllString(revHash.ReplaceAllString(got, "#######"), "YYYY-MM-DD hh:mm")
				golden(t, filepath.Join("..", "..", "..", "testdata", "golden", "workbench", name+".txt"), got)
			})
		}
	}
}
