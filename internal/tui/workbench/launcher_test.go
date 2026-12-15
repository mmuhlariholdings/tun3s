package workbench

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/infra/fsx"
	"github.com/mmuhlariholdings/tun3s/internal/infra/logcsv"
	"github.com/mmuhlariholdings/tun3s/internal/infra/xdf"
)

// launcherHarness runs the launcher with a host that opens files from dir
// and creates workspaces in a temporary home.
func launcherHarness(t *testing.T, dir string, rec *recents) *harness {
	t.Helper()
	env := wsEnv(t)
	env.LogLoader = logcsv.Load
	hs := newHarness(t, 120, 40)
	hs.s = NewLauncherShell()
	hs.s.Quit = func() { hs.quits++ }
	hs.s.Configure(Settings{Host: &Host{
		Loaders:   app.Loaders{Definition: xdf.Load, Bin: fsx.ReadBin},
		LoadLog:   logcsv.Load,
		ReadDir:   fsx.ReadDir,
		Recent:    rec.get,
		AddRecent: rec.add,
		Env:       &env,
		Dir:       dir,
	}})
	return hs
}

// TestLauncherNewWorkspace creates a workspace from the launcher: a name,
// then each file from the picker.
func TestLauncherNewWorkspace(t *testing.T) {
	dir := fileDir(t)
	rec := &recents{}
	hs := launcherHarness(t, dir, rec)
	hs.wantScreen("Nothing is open yet", "New workspace", "Open files", "Try the demo")
	hs.noScreen("PARAMETERS")

	hs.press("<Enter>")
	hs.wantScreen("New workspace", "Definition", "Stock ROM", "ROM to tune", "Create workspace")
	hs.press("<Down><Down><Down><Down><Down><Enter>")
	hs.wantScreen("Give the workspace a name")

	hs.press("golf<Enter>")
	hs.wantScreen("Saved in")
	hs.press("<Enter>")
	hs.wantScreen("Definition (.xdf)")
	hs.press("car<Enter>")
	if hs.s.input != inputNewWS || !strings.HasSuffix(hs.s.nw.def, "car.xdf") || hs.s.nw.field != nwStock {
		t.Fatalf("input %v, form %+v", hs.s.input, hs.s.nw)
	}
	hs.press("<Enter><Esc>")
	if hs.s.input != inputNewWS || hs.s.nw.stock != "" {
		t.Fatal("Esc in the picker should go back to the form")
	}
	hs.press("<Enter>stock<Enter><Enter>tune<Enter><Enter>pull<Enter>")
	if len(hs.s.nw.logs) != 1 || hs.s.nw.field != nwLogs {
		t.Fatalf("form %+v", hs.s.nw)
	}
	hs.press("<Down><Enter>")
	hs.wantToast("Created the workspace golf")
	w := hs.s.workspace()
	if w == nil || len(hs.s.welcome.changes) == 0 {
		t.Fatalf("workspace %v, ROM %q, %d changes", w, hs.s.ds.ROM, len(hs.s.welcome.changes))
	}
	if logs := w.Logs(); len(logs) != 1 {
		t.Fatalf("logs = %v", logs)
	}
	// The log chosen in the form is listed and opens from the File menu.
	if hs.s.ds.logNamed("pull.csv") == nil {
		t.Fatal("the imported log isn't listed under Logs")
	}
	hs.press("<Space>fl")
	if tb := hs.s.activeTab(); tb == nil || tb.lv == nil || tb.p.Name != "pull.csv" {
		t.Fatalf("Space f l didn't open the log: %+v", tb)
	}
	hs.press("<Esc>")
	// The same workspace as tun3s init and import on the same files.
	ref, err := app.Init(wsEnv(t), "golf", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ref.ImportBin(filepath.Join(dir, "stock.bin"), true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ref.ImportXDF(filepath.Join(dir, "car.xdf")); err != nil {
		t.Fatal(err)
	}
	if _, err := ref.ImportBin(filepath.Join(dir, "tune.bin"), false); err != nil {
		t.Fatal(err)
	}
	refEnv := wsEnv(t)
	refEnv.LogLoader = logcsv.Load
	if ref, err = app.OpenWorkspace(refEnv, ref.Dir); err == nil {
		_, _, err = ref.ImportLog(filepath.Join(dir, "pull.csv"), "", nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	if got, want := fmt.Sprintf("%+v", w.Config), fmt.Sprintf("%+v", ref.Config); got != want {
		t.Errorf("workspace.yaml differs from init + import:\n got %s\nwant %s", got, want)
	}
	if len(rec.list) == 0 || rec.list[0].Workspace != "golf" {
		t.Fatalf("recent = %+v", rec.list)
	}
	if !hs.s.showNav {
		t.Fatal("the workbench should show the parameter list again")
	}
}

// TestOpenLogWithoutLogs: with no log yet, File > Open a log opens the
// file picker; the log chosen is imported into the workspace and opened.
func TestOpenLogWithoutLogs(t *testing.T) {
	dir := fileDir(t)
	hs := launcherHarness(t, dir, &recents{})
	hs.press("<Enter>golf<Enter><Enter>car<Enter><Enter>stock<Enter><Down><Down><Enter>")
	hs.wantToast("Created the workspace golf")
	hs.press("<Space>fl")
	if hs.s.input != inputFiles || hs.s.pk == nil || hs.s.pk.title != "Open a log" {
		t.Fatalf("no picker: input %v", hs.s.input)
	}
	hs.press("pull<Enter>")
	if w := hs.s.workspace(); w == nil || len(w.Logs()) != 1 {
		t.Fatal("the log wasn't imported")
	}
	if tb := hs.s.activeTab(); tb == nil || tb.lv == nil {
		t.Fatal("the log didn't open")
	}
	// Reopened, the workspace lists it once.
	hs.s.reloadWorkspace(hs.s.workspace(), "again")
	n := 0
	for _, p := range hs.s.ds.Params {
		if p.Kind == KindLog {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d logs listed, want 1", n)
	}
}

// TestNewWorkspaceBadFiles creates nothing when the files don't go together.
// TestInitOpensForm is tun3s init with no NAME: the launcher opens on the
// new-workspace form, and Esc leaves it for the launcher.
func TestInitOpensForm(t *testing.T) {
	hs := launcherHarness(t, fileDir(t), &recents{})
	hs.s.newWorkspace()
	if hs.s.input != inputNewWS {
		t.Fatal("the new-workspace form isn't open")
	}
	hs.wantScreen("New workspace")
	hs.press("<Esc>")
	hs.wantScreen("Nothing is open yet")
}

func TestNewWorkspaceBadFiles(t *testing.T) {
	dir := fileDir(t)
	hs := launcherHarness(t, dir, &recents{})
	hs.press("<Enter>golf<Enter><Enter>pull<Enter><Enter>stock<Enter><Down><Down><Enter>")
	hs.wantScreen("Can't open")
	if hs.s.workspace() != nil || hs.s.input != inputNewWS {
		t.Fatal("a bad definition should keep the form open")
	}
	hs.press("<Esc>")
	hs.wantScreen("Nothing is open yet")
}

// TestLauncherRecent reopens a recent session, and opens a log or the demo.
func TestLauncherRecent(t *testing.T) {
	dir := fileDir(t)
	rec := &recents{list: []app.RecentSession{{Def: filepath.Join(dir, "car.xdf"), ROM: filepath.Join(dir, "tune.bin"), Stock: filepath.Join(dir, "stock.bin")}}}
	hs := launcherHarness(t, dir, rec)
	hs.wantScreen("★ tune.bin vs stock.bin · car.xdf")
	hs.press("<End><Enter>")
	if hs.s.be == nil || hs.s.ds.Stock != "stock.bin" {
		t.Fatalf("not reopened: ROM %q stock %q", hs.s.ds.ROM, hs.s.ds.Stock)
	}

	hs = launcherHarness(t, dir, &recents{})
	hs.press("<Down><Enter>pull<Enter><Enter>")
	hs.wantTab("pull.csv")
	if !hs.s.ds.logOnly() {
		t.Fatal("a log from the launcher opens the log viewer")
	}

	hs = launcherHarness(t, dir, &recents{})
	hs.press("<Down><Down><Enter>")
	if !hs.s.ds.Demo {
		t.Fatal("Try the demo should open the demo")
	}
}
