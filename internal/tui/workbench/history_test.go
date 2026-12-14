package workbench

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/infra/config"
	"github.com/mmuhlariholdings/tun3s/internal/infra/fsx"
	"github.com/mmuhlariholdings/tun3s/internal/infra/gitstore"
	"github.com/mmuhlariholdings/tun3s/internal/infra/xdf"
)

// The workspace tests use the real adapters in temporary directories, as
// tun3s does (test code may import infra; archtest checks only packages).

var wsFixtures = filepath.Join("..", "..", "..", "testdata", "fixtures")

func wsEnv(t *testing.T) app.Env {
	t.Helper()
	home := t.TempDir()
	return app.Env{
		Loaders:  app.Loaders{Definition: xdf.Load, Bin: fsx.ReadBin},
		Files:    fsx.Files{},
		Repos:    app.Repos{Init: gitstore.Init, Open: gitstore.Open},
		Registry: config.Registry{P: config.Resolve(func(string) string { return "" }, home)},
		Codec:    config.Codec,
		Now:      func() time.Time { return time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC) },
	}
}

// newWorkspaceHarness runs the workbench on a fresh workspace with the
// synthetic stock ROM and definition, like bare `tun3s`.
func newWorkspaceHarness(t *testing.T, w, h int) (*harness, *app.Workspace) {
	t.Helper()
	return newWorkspaceHarnessIn(t, wsEnv(t), w, h)
}

func newWorkspaceHarnessIn(t *testing.T, env app.Env, w, h int) (*harness, *app.Workspace) {
	t.Helper()
	ws, err := app.Init(env, "golf", "", "mhd")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ws.ImportBin(filepath.Join(wsFixtures, "synthetic.bin"), true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ws.ImportXDF(filepath.Join(wsFixtures, "synthetic.xdf")); err != nil {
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

func TestWorkspaceSaveRevision(t *testing.T) {
	hs, ws := newWorkspaceHarness(t, 120, 40)
	hs.wantScreen("tun3s synthetic fixture", "import:", "delegated (MHD)")
	hs.press("<Space>w")
	hs.wantToast("Nothing to save")

	hs.press("/u8 raw<Enter>=201<Enter>")
	hs.press("<Space>w")
	if hs.s.input != inputMessage || hs.s.line != "edit: u8 raw" {
		t.Fatalf("message prompt: %v %q", hs.s.input, hs.s.line)
	}
	hs.wantScreen("Save a revision", "› edit: u8 raw", "u8 raw: 200 → 201", "SAVE")
	hs.press("<BS><C-u><Enter>")
	hs.wantToast("Type a message")
	hs.press("more revs<Enter>")
	hs.wantToast("Saved revision")
	head, err := ws.Head()
	if err != nil || head.Message != "more revs" || !strings.Contains(head.Body, "200 → 201") {
		t.Fatalf("head: %+v %v", head, err)
	}
	hs.wantScreen("● 1 changed · "+head.Short()+" more revs", "saved")
	if hs.s.be.dirty {
		t.Error("still dirty after saving")
	}

	// Esc cancels the prompt and saves nothing.
	hs.press("=202<Enter><Space>w<Esc>")
	if h2, _ := ws.Head(); h2.ID != head.ID || hs.s.input != inputNone {
		t.Error("Esc should cancel the revision")
	}
	// q asks first while there are unsaved edits.
	hs.press("<Esc>q")
	if hs.quits != 0 {
		t.Error("q quit with unsaved changes")
	}
}

func TestWorkspaceLocks(t *testing.T) {
	hs, ws := newWorkspaceHarness(t, 120, 40)
	hs.press("/u8 raw<Esc>:lock<Enter>")
	hs.wantToast("is locked")
	if len(ws.Config.Locked) != 1 || ws.Config.Locked[0] != "xdf:0x1001" {
		t.Fatalf("locks: %v", ws.Config.Locked)
	}
	// A lock alone is worth a revision: workspace.yaml changed.
	hs.press("<Space>w")
	if hs.s.input != inputMessage || hs.s.line != "edit: settings" {
		t.Fatalf("lock revision: %v %q", hs.s.input, hs.s.line)
	}
	hs.press("<Enter>")
	// Reopened, the lock is still there.
	ws2, err := ws.Open("golf")
	if err != nil {
		t.Fatal(err)
	}
	s2, err := ws2.Session()
	if err != nil {
		t.Fatal(err)
	}
	if ds := NewWorkspaceShell(ws2, s2, nil).ds; !findParam(ds, "u8 raw").Locked {
		t.Error("the lock didn't survive reopening")
	}
}

func findParam(ds *Dataset, name string) *Param {
	for _, p := range ds.Params {
		if p.Name == name {
			return p
		}
	}
	return nil
}

func TestWorkspaceHistoryAndDiff(t *testing.T) {
	hs, _ := newWorkspaceHarness(t, 120, 40)
	hs.press("/embedded<Enter>vjl+1<Enter><Space>w<Enter>")
	hs.press("<Esc>/<C-u>u16 be<Enter>=1300<Enter><Space>wboost<Enter>")
	hs.press("<Space>r")
	tb := hs.s.activeTab()
	if tb == nil || tb.rv == nil || len(tb.rv.revs) != 5 {
		t.Fatalf("history tab: %+v", tb)
	}
	hs.wantScreen("HISTORY", "5 revisions", "boost", "edit: Embedded axes 8x8", "init: golf")
	// Enter: what the newest revision changed.
	hs.press("<Enter>")
	df := hs.s.activeTab().df
	if df == nil || len(df.res.Changes) != 1 || df.res.Changes[0].Title != "u16 BE scaled" {
		t.Fatalf("diff: %+v", df)
	}
	hs.wantScreen("DIFF", "1 parameter", "1234.5 → 1300.0 hPa")
	hs.press("<Enter>")
	hs.wantToast("1234.5 → 1300.0")
	// Mark the stock import, compare with the newest: both edits.
	hs.press("<Space>r")
	hs.press("jjjm")
	hs.wantToast("Marked")
	hs.press("ggk<Enter>")
	df = hs.s.activeTab().df
	if df == nil || len(df.res.Changes) != 2 {
		t.Fatalf("marked diff: %+v", df)
	}
	// Enter on the table (listed by address, last) opens its cell diff,
	// read-only, in Δ mode.
	hs.press("G<Enter>")
	tb = hs.s.activeTab()
	if !tb.cmp || tb.ed == nil || tb.ed.mode != modeDelta || tb.ed.row != 0 || tb.ed.col != 0 {
		t.Fatalf("cell diff: %+v", tb)
	}
	hs.wantScreen("COMPARE", "0.1")
	hs.press("=5<Enter>")
	if hs.s.input == inputPrompt {
		t.Error("a comparison opened the edit prompt")
	}
	// s compares with stock; the first revision has nothing before it.
	hs.press("<Space>rs")
	if df := hs.s.activeTab().df; df == nil || df.labelA != "stock" {
		t.Error("s should compare with stock")
	}
	// The mark is still on the stock import; init, before it, has no ROM.
	hs.press("<Space>rG<Enter>")
	hs.wantToast("no ROM yet")
	hs.press("km")
	hs.wantToast("Mark cleared")
	hs.press("G<Enter>")
	hs.wantToast("first revision")
}

func TestWorkspaceExport(t *testing.T) {
	hs, ws := newWorkspaceHarness(t, 120, 40)
	out := t.TempDir()
	t.Chdir(out)
	hs.press("/u8 raw<Enter>=210<Enter><Space>e")
	hs.wantToast("Save a revision first")
	hs.press("<Space>w<Enter><Space>e")
	if hs.s.input != inputExport || !strings.HasPrefix(hs.s.line, filepath.Join(out, "golf-")) {
		t.Fatalf("export prompt: %v %q", hs.s.input, hs.s.line)
	}
	hs.wantScreen("Export ROM for flashing", "EXPORT")
	// A path inside the workspace is refused; the prompt stays open.
	hs.press(ws.Path("x.bin") + "<Enter>")
	hs.wantToast("Can't export")
	path := filepath.Join(out, "flash.bin")
	hs.press("<C-u>" + path + "<Enter>")
	hs.wantScreen("Export tun3s synthetic fixture", "delegated (MHD)", "1 parameter", "u8 raw: 200 → 210", "safe for your engine", "export and tag flashed-2026-12-13")
	hs.press("<Esc>")
	hs.wantToast("Not exported")
	if _, err := os.Stat(path); err == nil {
		t.Fatal("Esc wrote the file")
	}
	hs.press("<Space>e" + path + "<Enter>f")
	hs.wantToast("Tagged flashed-2026-12-13")
	b, err := os.ReadFile(path)
	if err != nil || len(b) != 4096 {
		t.Fatalf("exported: %v", err)
	}
	if head, _ := ws.Head(); len(head.Tags) != 1 {
		t.Errorf("tags: %+v", head)
	}
}

func TestWorkspaceSwitch(t *testing.T) {
	env := wsEnv(t)
	hs, _ := newWorkspaceHarnessIn(t, env, 120, 40)
	if _, err := app.Init(env, "polo", "", ""); err != nil {
		t.Fatal(err)
	}
	hs.press(":ws<Enter>")
	if hs.s.input != inputWorkspaces || len(hs.s.wsNames) != 2 {
		t.Fatalf("workspaces: %v %v", hs.s.input, hs.s.wsNames)
	}
	hs.wantScreen("Workspaces", "● golf", "polo")
	hs.press("<Enter>")
	hs.wantToast("Already in golf")
	// polo has no ROM or definition yet.
	hs.press(":ws<Enter>j<Enter>")
	hs.wantToast("Can't open polo")
	// Unsaved edits block switching.
	hs.press("/u8 raw<Enter>=201<Enter>:ws<Enter>j<Enter>")
	hs.wantToast("Save a revision first")
}

func TestAdHocHasNoWorkspace(t *testing.T) {
	hs := newFixtureHarness(t, 120, 40, true)
	for _, k := range []string{"<Space>r", "<Space>e"} {
		hs.press(k)
		hs.wantToast("needs a workspace")
	}
	hs.press(":ws<Enter>")
	hs.wantToast("opened directly")
}

var (
	revHash = regexp.MustCompile(`\b[0-9a-f]{7}\b`)
	revTime = regexp.MustCompile(`\d{4}-\d\d-\d\d \d\d:\d\d`)
)

// TestGoldenWorkspace snapshots the workspace views; revision hashes and
// times differ per run and are masked.
func TestGoldenWorkspace(t *testing.T) {
	edits := "/embedded<Enter>vjl+1<Enter><Space>w<Enter><Esc>/<C-u>u16 be<Enter>=1300<Enter><Space>wboost<Enter>"
	views := []struct{ name, keys string }{
		{"ws-welcome", ""},
		{"ws-message", "/u8 raw<Enter>=201<Enter><Space>w"},
		{"ws-history", edits + "<Space>r"},
		{"ws-diff", edits + "<Space>rjjjmgg<Enter>"},
		{"ws-celldiff", edits + "<Space>rjjjmgg<Enter>G<Enter>"},
		{"ws-export", edits + "<Space>e/tmp/out.bin<Enter>"},
	}
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		for _, v := range views {
			name := fmt.Sprintf("%s-%dx%d", v.name, size[0], size[1])
			t.Run(name, func(t *testing.T) {
				hs, _ := newWorkspaceHarness(t, size[0], size[1])
				got := hs.press(v.keys).screen()
				got = revTime.ReplaceAllString(revHash.ReplaceAllString(got, "#######"), "YYYY-MM-DD hh:mm")
				golden(t, filepath.Join("..", "..", "..", "testdata", "golden", "workbench", name+".txt"), got)
			})
		}
	}
}

// Esc steps back through the tabs a drill-down opened: cell diff → diff →
// revisions → the list.
func TestEscapeReturnsToOpener(t *testing.T) {
	hs, _ := newWorkspaceHarness(t, 120, 40)
	hs.press("/embedded<Enter>vjl+1<Enter><Space>w<Enter><Esc><Esc>")
	hs.press("<Space>r")
	revs := hs.s.activeTab()
	hs.press("<Enter>")
	diffTab := hs.s.activeTab()
	hs.press("<Enter>")
	cells := hs.s.activeTab()
	if revs.rv == nil || diffTab.df == nil || !cells.cmp {
		t.Fatalf("drill-down: %+v %+v %+v", revs, diffTab, cells)
	}
	hs.press("vl<Esc>") // the first Esc clears the selection
	if hs.s.activeTab() != cells {
		t.Fatal("Esc with a selection should only clear it")
	}
	for _, want := range []*tab{diffTab, revs} {
		hs.press("<Esc>")
		if hs.s.activeTab() != want || hs.s.focus != focusMain {
			t.Fatalf("Esc went to %q, want %q", hs.s.activeTab().p.Name, want.p.Name)
		}
	}
	hs.press("<Esc>")
	if hs.s.focus != focusNav {
		t.Fatal("Esc on the revisions tab should go to the list")
	}
	// With its opener closed, a tab's Esc goes to the list.
	hs.press("<Tab>}") // back to the main pane, then the diff tab
	if hs.s.activeTab() != diffTab {
		t.Fatalf("} should reach the diff tab, got %q", hs.s.activeTab().p.Name)
	}
	hs.press("{x") // close the revisions tab; the diff, to its right, is active
	if hs.s.activeTab() != diffTab {
		t.Fatalf("after closing revisions: %q", hs.s.activeTab().p.Name)
	}
	hs.press("<Esc>")
	if hs.s.focus != focusNav {
		t.Error("Esc should go to the list once the opener is closed")
	}
}
