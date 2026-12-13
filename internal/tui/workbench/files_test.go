package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/infra/fsx"
	"github.com/mmuhlariholdings/tun3s/internal/infra/logcsv"
	"github.com/mmuhlariholdings/tun3s/internal/infra/xdf"
)

// fileDir is a folder of synthetic files to open: the definition, the stock
// ROM, a tuned ROM and a log. The originals are made read-only, so a write
// to any of them fails the test.
func fileDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	d, err := xdf.Load(filepath.Join(fixtures, "synthetic.xdf"))
	if err != nil {
		t.Fatal(err)
	}
	stock, err := os.ReadFile(filepath.Join(fixtures, "synthetic.bin"))
	if err != nil {
		t.Fatal(err)
	}
	xdfBytes, err := os.ReadFile(filepath.Join(fixtures, "synthetic.xdf"))
	if err != nil {
		t.Fatal(err)
	}
	logBytes, err := os.ReadFile(filepath.Join(fixtures, "synthetic-log.csv"))
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{
		"car.xdf": xdfBytes, "stock.bin": stock, "tune.bin": tune(t, d, stock), "pull.csv": logBytes, "notes.md": []byte("x"),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o444); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "older"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

type recents struct{ list []app.RecentSession }

func (r *recents) get() ([]app.RecentSession, error) { return r.list, nil }
func (r *recents) add(s app.RecentSession) error {
	r.list = app.AddRecent(r.list, s)
	return nil
}

// withHost gives the harness's shell a host that opens files from dir.
func withHost(hs *harness, dir string, saved map[string][]byte) *recents {
	rec := &recents{}
	hs.s.Configure(Settings{Host: &Host{
		Loaders:   app.Loaders{Definition: xdf.Load, Bin: fsx.ReadBin},
		LoadLog:   logcsv.Load,
		ReadDir:   fsx.ReadDir,
		Recent:    rec.get,
		AddRecent: rec.add,
		Save: func(path string, data []byte) error {
			saved[path] = data
			return nil
		},
		Dir: dir,
	}})
	return rec
}

// TestOpenFilesFromDemo grows the demo into an editable session one file at
// a time: a definition, then a ROM, then a stock ROM, then a log.
func TestOpenFilesFromDemo(t *testing.T) {
	dir := fileDir(t)
	hs := newHarness(t, 120, 40)
	saved := map[string][]byte{}
	rec := withHost(hs, dir, saved)

	hs.press("<C-o>")
	hs.wantScreen("Open a file", "car.xdf", "stock.bin", "tune.bin", "pull.csv", "older/")
	hs.noScreen("notes.md")
	hs.press("<Tab>")
	hs.wantScreen("notes.md", "all files")
	hs.press("<Tab>")

	// A ROM first: it waits for a definition.
	hs.press("tune<Enter>")
	hs.wantScreen("Open tune.bin", "Edit it as the ROM", "Read the ROM with it as the definition")
	hs.press("<Enter>")
	hs.wantToast("Now open a definition")
	if hs.s.paths.rom != filepath.Join(dir, "tune.bin") {
		t.Fatalf("pending ROM = %q", hs.s.paths.rom)
	}

	hs.press("<C-o>car<Enter>")
	if hs.s.pk.roles[hs.s.pk.roleSel] != roleDef {
		t.Fatal("an .xdf should default to the definition role")
	}
	hs.press("<Enter>")
	hs.wantToast("Opened tune.bin with car.xdf")
	if hs.s.be == nil || hs.s.ds.ROM != "tune.bin" {
		t.Fatalf("not an editable session: ROM %q", hs.s.ds.ROM)
	}

	hs.press("<C-o>stock<Enter>s")
	hs.wantToast("Comparing with stock.bin")
	if hs.s.ds.Stock != "stock.bin" || len(hs.s.welcome.changes) == 0 {
		t.Fatalf("stock %q, %d changes", hs.s.ds.Stock, len(hs.s.welcome.changes))
	}

	hs.press("<C-o>pull<Enter><Enter>")
	hs.wantTab("pull.csv")
	if hs.navHas("3rd gear pull") {
		t.Fatal("the demo's sample log followed into a real session")
	}
	if len(rec.list) == 0 || rec.list[0].ROM != filepath.Join(dir, "tune.bin") {
		t.Fatalf("recent = %+v", rec.list)
	}
	hs.press("<C-o>")
	hs.wantScreen("★ tune.bin")
	hs.press("<Esc>")
	if hs.s.input != inputNone {
		t.Fatal("Esc should close the picker")
	}
}

// TestSwitchKeepsEdits never loses an unsaved edit: a new definition keeps
// it, and a new ROM asks first.
func TestSwitchKeepsEdits(t *testing.T) {
	dir := fileDir(t)
	hs := newHarness(t, 120, 40)
	saved := map[string][]byte{}
	withHost(hs, dir, saved)
	hs.s.openPaths(sessionPaths{def: filepath.Join(dir, "car.xdf"), rom: filepath.Join(dir, "stock.bin")})
	hs.press("/u16 BE scaled<Enter>=1500<Enter>")
	if !hs.s.be.s.Dirty() {
		t.Fatal("the edit didn't apply")
	}

	hs.press("<C-o>car<Enter>d")
	if !hs.s.be.s.Dirty() || !hs.s.be.s.CanUndo() {
		t.Fatal("switching the definition lost the edit")
	}
	hs.wantToast("your edits are kept")

	hs.press("<C-o>tune<Enter>r")
	hs.wantScreen("Unsaved changes", "w save", "d discard")
	hs.press("<Esc>")
	if hs.s.ds.ROM != "stock.bin" || !hs.s.be.s.Dirty() {
		t.Fatal("Esc should cancel and keep the edit")
	}

	hs.press("<C-o>tune<Enter>rw")
	if hs.s.ds.ROM != "tune.bin" {
		t.Fatalf("ROM = %q after saving first", hs.s.ds.ROM)
	}
	if _, ok := saved[filepath.Join(dir, "stock.working.bin")]; !ok {
		t.Fatalf("w should save the working ROM first; saved %v", keys(saved))
	}

	hs.press("/u16 BE scaled<Enter>=1600<Enter><C-o>stock<Enter>rd")
	if hs.s.ds.ROM != "stock.bin" || hs.s.be.s.Dirty() {
		t.Fatal("d should discard and switch")
	}
}

func keys(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestOpenFilesIntoWorkspace imports what is opened, so the workspace's
// originals stay read-only and revisions keep working.
func TestOpenFilesIntoWorkspace(t *testing.T) {
	dir := fileDir(t)
	env := wsEnv(t)
	env.LogLoader = logcsv.Load
	hs, ws := newWorkspaceHarnessIn(t, env, 120, 40)
	withHost(hs, dir, map[string][]byte{})
	hs.press("<C-o>tune<Enter>r")
	hs.wantToast("Imported tune.bin as the ROM")
	if hs.s.workspace() == nil || len(hs.s.welcome.changes) == 0 {
		t.Fatalf("workspace %v, %d changes", hs.s.workspace(), len(hs.s.welcome.changes))
	}
	hs.press("<C-o>pull<Enter>l")
	hs.wantTab("pull.csv")
	if logs := hs.s.workspace().Logs(); len(logs) != 1 {
		t.Fatalf("workspace logs = %v", logs)
	}
	_ = ws
}

// TestPickerPaths goes up with Backspace, into folders with Enter, and to a
// typed path.
func TestPickerPaths(t *testing.T) {
	dir := fileDir(t)
	hs := newHarness(t, 120, 40)
	withHost(hs, dir, map[string][]byte{})
	hs.press("<C-o>older<Enter>")
	if hs.s.pk.dir != filepath.Join(dir, "older") {
		t.Fatalf("dir = %q", hs.s.pk.dir)
	}
	hs.wantScreen("↰ ..")
	hs.press("<BS>")
	if hs.s.pk.dir != dir {
		t.Fatalf("Backspace: dir = %q", hs.s.pk.dir)
	}
	hs.press(filepath.Join(dir, "older") + "<Enter>")
	if hs.s.pk.dir != filepath.Join(dir, "older") {
		t.Fatalf("typed path: dir = %q", hs.s.pk.dir)
	}
	hs.press("<Esc><C-o>")
	if hs.s.pk.dir != filepath.Join(dir, "older") {
		t.Fatal("the picker should reopen where it was")
	}
}

func TestOpenFilesUnavailable(t *testing.T) {
	hs := newHarness(t, 80, 24)
	hs.press("<C-o>")
	if hs.s.input != inputNone || !strings.Contains(hs.s.toast, "isn't available") {
		t.Fatalf("input %v, toast %q", hs.s.input, hs.s.toast)
	}
}

// TestPickerLongRecentFolder keeps a recent file's name visible when its
// folder is long, as macOS temporary folders are.
func TestPickerLongRecentFolder(t *testing.T) {
	dir := fileDir(t)
	deep := filepath.Join(dir, strings.Repeat("a-very-long-folder-name-", 4))
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	hs := newHarness(t, 120, 40)
	rec := withHost(hs, dir, map[string][]byte{})
	rec.list = []app.RecentSession{{Def: filepath.Join(deep, "car.xdf"), ROM: filepath.Join(deep, "tune.bin")}}
	hs.press("<C-o>")
	hs.wantScreen("★ tune.bin", "★ car.xdf", "…")
}
