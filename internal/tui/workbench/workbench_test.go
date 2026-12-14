package workbench

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/infra/fsx"
)

var update = flag.Bool("update", false, "rewrite golden snapshots")

type harness struct {
	t     *testing.T
	s     *Shell
	sim   tcell.SimulationScreen
	quits int
	saved map[string][]byte // what the saver wrote, by path
}

func newHarness(t *testing.T, w, h int) *harness {
	t.Helper()
	sim := tcell.NewSimulationScreen("UTF-8")
	if err := sim.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sim.Fini)
	sim.SetSize(w, h)
	hs := &harness{t: t, s: NewShell(Sample()), sim: sim}
	hs.s.Quit = func() { hs.quits++ }
	return hs
}

// press sends keys. Plain characters are typed as runes; <Enter>, <Esc>,
// <Tab>, <BTab>, <BS>, <Space>, <Up>, <Down>, <Left>, <Right>, <Home>, <End>,
// <PgUp>, <PgDn>, <C-c>, <C-n>, <C-p>, <C-r>, <C-s>, <C-u>, <C-v> and <S-Left>, <S-Right>,
// <S-Up>, <S-Down> are special keys.
func (hs *harness) press(keys string) *harness {
	special := map[string]tcell.Key{
		"Enter": tcell.KeyEnter, "Esc": tcell.KeyEscape, "Tab": tcell.KeyTab, "BTab": tcell.KeyBacktab,
		"BS": tcell.KeyBackspace2, "Space": tcell.KeyRune, "Up": tcell.KeyUp, "Down": tcell.KeyDown, "Left": tcell.KeyLeft,
		"Right": tcell.KeyRight, "Home": tcell.KeyHome, "End": tcell.KeyEnd, "C-c": tcell.KeyCtrlC,
		"C-p": tcell.KeyCtrlP, "C-n": tcell.KeyCtrlN, "PgDn": tcell.KeyPgDn, "PgUp": tcell.KeyPgUp,
		"C-r": tcell.KeyCtrlR, "C-u": tcell.KeyCtrlU, "C-v": tcell.KeyCtrlV, "C-k": tcell.KeyCtrlK,
		"C-o": tcell.KeyCtrlO, "C-a": tcell.KeyCtrlA, "C-g": tcell.KeyCtrlG, "C-w": tcell.KeyCtrlW, "C-b": tcell.KeyCtrlB, "C-d": tcell.KeyCtrlD, "C-s": tcell.KeyCtrlS, "F10": tcell.KeyF10, "F1": tcell.KeyF1,
		"S-Left": tcell.KeyLeft, "S-Right": tcell.KeyRight, "S-Up": tcell.KeyUp, "S-Down": tcell.KeyDown,
	}
	for len(keys) > 0 {
		if keys[0] == '<' {
			if end := strings.IndexByte(keys, '>'); end > 1 {
				if name := keys[1:end]; strings.HasPrefix(name, "A-") && len(name) == 3 { // Alt+letter
					hs.s.HandleKey(tcell.NewEventKey(tcell.KeyRune, rune(name[2]), tcell.ModAlt))
					keys = keys[end+1:]
					continue
				}
				if k, ok := special[keys[1:end]]; ok {
					r := rune(0)
					if k == tcell.KeyRune {
						r = ' '
					}
					mod := tcell.ModNone
					if strings.HasPrefix(keys, "<S-") {
						mod = tcell.ModShift
					}
					hs.s.HandleKey(tcell.NewEventKey(k, r, mod))
					keys = keys[end+1:]
					continue
				}
			}
		}
		r := []rune(keys)[0]
		hs.s.HandleKey(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
		keys = keys[len(string(r)):]
	}
	return hs
}

// screen draws the shell and returns the screen text, one line per row.
func (hs *harness) screen() string {
	w, h := hs.sim.Size()
	hs.sim.Clear()
	root := hs.s.Root()
	root.SetRect(0, 0, w, h)
	root.Draw(hs.sim)
	hs.sim.Show()
	cells, cw, ch := hs.sim.GetContents()
	var b strings.Builder
	for y := range ch {
		var line strings.Builder
		for x := range cw {
			c := cells[y*cw+x]
			if len(c.Runes) == 0 || c.Runes[0] == 0 {
				line.WriteRune(' ')
			} else {
				line.WriteRune(c.Runes[0])
			}
		}
		b.WriteString(strings.TrimRight(line.String(), " "))
		b.WriteByte('\n')
	}
	return b.String()
}

// newLogHarness is a session like `tun3s log FILE`: one log and no ROM.
func newLogHarness(t *testing.T, w, h int) *harness {
	t.Helper()
	hs := newHarness(t, w, h)
	hs.s = NewShell(LogDataset(sampleLog()))
	hs.s.Quit = func() { hs.quits++ }
	hs.s.open(hs.s.ds.Params[0])
	return hs
}

func (hs *harness) wantScreen(substr ...string) {
	hs.t.Helper()
	scr := hs.screen()
	for _, s := range substr {
		if !strings.Contains(scr, s) {
			hs.t.Fatalf("screen does not contain %q:\n%s", s, scr)
		}
	}
}

func (hs *harness) noScreen(substr ...string) {
	hs.t.Helper()
	scr := hs.screen()
	for _, s := range substr {
		if strings.Contains(scr, s) {
			hs.t.Fatalf("screen unexpectedly contains %q:\n%s", s, scr)
		}
	}
}

// click draws first, so pane geometry is current, then clicks at x, y.
func (hs *harness) click(x, y int) *harness {
	hs.screen()
	hs.s.HandleMouse(tview.MouseLeftClick, x, y)
	return hs
}

// find returns the screen position of the first occurrence of substr.
func (hs *harness) find(substr string) (int, int) {
	hs.t.Helper()
	scr := hs.screen()
	for y, line := range strings.Split(scr, "\n") {
		if i := strings.Index(line, substr); i >= 0 {
			return len([]rune(line[:i])), y
		}
	}
	hs.t.Fatalf("%q not on screen:\n%s", substr, scr)
	return 0, 0
}

func (hs *harness) wantTab(name string) {
	hs.t.Helper()
	t := hs.s.activeTab()
	if t == nil || t.p.Name != name {
		got := "<none>"
		if t != nil {
			got = t.p.Name
		}
		hs.t.Fatalf("active tab = %s, want %s\n%s", got, name, hs.screen())
	}
}

// navNames lists the parameters visible in the navigator, in order.
func (hs *harness) navNames() []string {
	var out []string
	for _, it := range hs.s.nav.items {
		if it.p != nil {
			out = append(out, it.p.Name)
		}
	}
	return out
}

func (hs *harness) navHas(name string) bool {
	return slices.Contains(hs.navNames(), name)
}

func (hs *harness) wantFocus(f focus) {
	hs.t.Helper()
	if hs.s.focus != f {
		hs.t.Fatalf("focus = %d, want %d", hs.s.focus, f)
	}
}

func TestStartsOnWelcome(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.wantFocus(focusNav)
	if hs.s.activeTab() != nil {
		t.Fatal("no tab should be open at start")
	}
	hs.wantScreen("tun3s", "Parameters", "Boost", "changes from stock", "LIST", "read-only demo")
}

func TestOpenFromNavigator(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("<Enter>") // first parameter
	hs.wantTab("Boost target")
	hs.wantFocus(focusMain)
	hs.wantScreen("TABLE", "Boost target", "Value")
	hs.press("<Esc>")
	hs.wantFocus(focusNav)
	if hs.s.activeTab() == nil {
		t.Fatal("Esc should keep the tab open")
	}
}

func TestTabs(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("<Enter><Esc>j<Enter><Esc>j<Enter>")
	if len(hs.s.tabs) != 3 {
		t.Fatalf("tabs = %d, want 3", len(hs.s.tabs))
	}
	hs.wantTab("Wastegate duty base")
	hs.press("{")
	hs.wantTab("Boost limit by gear")
	hs.press("}}")
	hs.wantTab("Boost target")
	// Opening an already-open parameter reuses its tab.
	hs.press("<Esc>gg<Enter>")
	if len(hs.s.tabs) != 3 {
		t.Fatalf("reopening made a new tab: %d", len(hs.s.tabs))
	}
	hs.press("x")
	if len(hs.s.tabs) != 2 {
		t.Fatalf("x should close a tab: %d left", len(hs.s.tabs))
	}
	hs.press("xx")
	if hs.s.activeTab() != nil {
		t.Fatal("all tabs should be closed")
	}
	hs.press("x")
	hs.wantScreen("No tab is open")
}

func TestFocusCycles(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("<Tab>")
	hs.wantFocus(focusMain)
	hs.wantScreen("START")
	hs.press("<BTab>")
	hs.wantFocus(focusNav)
}

func TestWelcomeOpensChange(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("<Tab><Enter>")
	if hs.s.activeTab() == nil || !hs.s.activeTab().p.Modified() {
		t.Fatal("Enter on the start screen should open a changed parameter")
	}
}

func TestQuit(t *testing.T) {
	hs := newHarness(t, 80, 24)
	hs.press("<Esc>")
	if hs.quits != 0 {
		t.Fatal("Esc must not quit")
	}
	hs.wantScreen("Press q to quit")
	hs.press("q<C-c>")
	if hs.quits != 2 {
		t.Fatalf("quits = %d, want 2", hs.quits)
	}
}

func TestFilter(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("/ign")
	hs.wantScreen("FILTER", "Ignition timing main")
	if hs.navHas("Boost target") {
		t.Fatalf("filter should hide non-matches: %v", hs.navNames())
	}
	hs.press("<Down><Enter>")
	hs.wantTab("Ignition timing cold")
	if hs.s.nav.q != "ign" {
		t.Fatalf("Enter should keep the filter, got %q", hs.s.nav.q)
	}
	hs.press("<Esc><Esc>")
	if hs.s.nav.q != "" {
		t.Fatal("Esc in the list should clear the filter")
	}
	hs.press("/xyz<Esc>")
	if hs.s.nav.q != "" || hs.s.input != inputNone {
		t.Fatal("Esc while typing should clear and leave the filter")
	}
}

func TestFilterPrefixes(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("/k:flag")
	for _, n := range hs.navNames() {
		if p := param(hs.s.ds, n); p.Kind != KindFlag {
			t.Fatalf("k:flag listed %s", n)
		}
	}
	if !hs.navHas("Launch control") {
		t.Fatal("k:flag should list Launch control")
	}
	hs.press("<BS><BS><BS><BS><BS><BS><BS>")
	if hs.s.input != inputNone {
		t.Fatal("backspace past empty should leave the filter")
	}
}

func TestGrouping(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("c")
	if hs.s.nav.group != groupKind {
		t.Fatalf("c should group by type, got %d", hs.s.nav.group)
	}
	hs.wantScreen("Tables", "Scalars", "Flags")
	hs.press("c")
	for _, n := range hs.navNames() {
		if !param(hs.s.ds, n).Modified() {
			t.Fatalf("Changed grouping listed unchanged %s", n)
		}
	}
	hs.press("c")
	if hs.s.nav.group != groupCategory {
		t.Fatal("c should cycle back to category")
	}
}

func TestFolding(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("h") // fold Boost
	hs.wantScreen("▸ Boost")
	if hs.navHas("Boost target") {
		t.Fatal("folded group should hide its parameters")
	}
	hs.press("l")
	hs.wantScreen("▾ Boost")
	if !hs.navHas("Boost target") {
		t.Fatal("l should unfold")
	}
}

func TestPalette(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press(":")
	hs.wantScreen("Find anything", "FIND")
	hs.press("lambda<Enter>")
	hs.wantTab("Lambda target")
	hs.press("<C-p>close<Enter>")
	if hs.s.activeTab() != nil {
		t.Fatal("palette action should close the tab")
	}
	hs.press(":<Esc>")
	if hs.s.input != inputNone {
		t.Fatal("Esc should close the palette")
	}
}

func TestPaletteLaterMilestone(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.s.runAction(action{title: "Teleport", milestone: "M9"})
	hs.wantScreen("Teleport arrives in M9")
	hs.press(":overlay<Enter>")
	hs.wantScreen("needs a workspace")
	hs.press(":export<Enter>")
	hs.wantScreen("needs a workspace")
}

func TestSpaceMenu(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("<Space>")
	hs.wantScreen("MENU", "f e v t l a h")
	hs.press("vc")
	if hs.s.nav.group != groupChanged {
		t.Fatal("Space v c should show changed parameters")
	}
	hs.press("<Space>vn")
	if hs.s.showNav {
		t.Fatal("Space v n should hide the list")
	}
	hs.press("<Space>vn<Space>h?")
	hs.wantScreen("HELP")
	hs.press("<Esc><Space><Esc>")
	if hs.s.input != inputNone {
		t.Fatal("Esc should cancel the menu")
	}
}

func TestHelp(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("?")
	hs.wantScreen("Anywhere", "Table")
	hs.press("jjjjjjjjjjjjjjjjjjjj")
	hs.wantScreen("Editing", "Mouse")
	hs.press("<Esc>")
	hs.noScreen("Anywhere")
}

func TestEditorModesAndStatus(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("<Enter>jjll")
	ed := hs.s.activeTab().ed
	if ed.row != 2 || ed.col != 2 {
		t.Fatalf("cursor = %d,%d, want 2,2", ed.row, ed.col)
	}
	hs.press("2")
	if ed.mode != modeDelta {
		t.Fatal("2 should select Δ mode")
	}
	hs.press("m")
	if ed.mode != modeDeltaPct {
		t.Fatal("m should cycle modes")
	}
	hs.press("M1")
	if ed.mode != modeValue {
		t.Fatal("1 should select Value mode")
	}
	hs.press("G")
	if ed.row != hs.s.activeTab().p.Rows()-1 {
		t.Fatal("G should jump to the last row")
	}
	hs.press("gg")
	if ed.row != 0 {
		t.Fatal("gg should jump to the first row")
	}
}

func TestEditorIsReadOnly(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("<Enter>+")
	hs.wantScreen("read-only")
	hs.press("j")
	hs.noScreen("Open a ROM")
}

func TestScalarCard(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("/rev limiter<Enter>")
	hs.wantTab("Rev limiter")
	hs.wantScreen("SCALAR", "Stock", "Change")
	hs.press("<Esc><Esc>/launch control<Enter>")
	hs.wantScreen("FLAG", "On", "Off")
}

func TestZoomAndPanes(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.screen()
	if hs.s.inspRect.empty() || hs.s.navRect.empty() {
		t.Fatal("120 columns should show all three panes")
	}
	hs.press("<Enter>z")
	hs.screen()
	if !hs.s.navRect.empty() || !hs.s.inspRect.empty() {
		t.Fatal("zoom should show only the editor")
	}
	hs.press("<Esc>")
	if hs.s.zoom {
		t.Fatal("Esc should leave zoom first")
	}
	hs.press("<Space>vi")
	hs.screen()
	if !hs.s.inspRect.empty() {
		t.Fatal("Space i should hide the inspector")
	}
}

func TestResponsive(t *testing.T) {
	hs := newHarness(t, 80, 24)
	hs.screen()
	if !hs.s.inspRect.empty() {
		t.Fatal("80 columns has no room for the inspector")
	}
	hs.press("<Enter>")
	hs.screen()
	if !hs.s.navRect.empty() {
		t.Fatal("below 100 columns an open editor takes the full width")
	}
	hs.press("<Esc>")
	hs.screen()
	if hs.s.navRect.empty() {
		t.Fatal("the list comes back when it has focus")
	}
}

func TestInspectorFollowsSelection(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("j")
	hs.wantScreen("Address")
	hs.press("<Enter>")
	hs.wantScreen("Cell")
}

func TestMouse(t *testing.T) {
	hs := newHarness(t, 120, 40)
	x, y := hs.find("Lambda target")
	hs.click(x, y)
	hs.wantTab("Lambda target")
	// Click a mode segment in the toolbar.
	x, y = hs.find("Δ%")
	hs.click(x, y)
	if hs.s.activeTab().ed.mode != modeDeltaPct {
		t.Fatal("clicking Δ% should select that mode")
	}
	// Open a second tab, then click the first tab's title.
	x, y = hs.find("Boost target")
	hs.click(x, y)
	hs.wantTab("Boost target")
	x, y = hs.find("Lambda target ")
	hs.click(x, y)
	hs.wantTab("Lambda target")
	// Wheel scrolls the table.
	hs.s.HandleMouse(tview.MouseScrollDown, hs.s.mainRect.x+5, hs.s.mainRect.y+5)
	if hs.s.activeTab().ed.row != 3 {
		t.Fatalf("wheel should move the cursor, row = %d", hs.s.activeTab().ed.row)
	}
	// Clicking outside the palette closes it.
	hs.press(":")
	hs.click(1, 1)
	if hs.s.input != inputNone {
		t.Fatal("clicking outside should close the palette")
	}
}

func TestKeyBarFollowsContext(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.wantScreen("Enter open")
	hs.press("<Enter>")
	hs.wantScreen("hjkl move", "1-4 mode")
}

func TestTooSmall(t *testing.T) {
	hs := newHarness(t, 60, 20)
	hs.wantScreen("tun3s needs at least 80×24")
}

func TestSampleData(t *testing.T) {
	ds := Sample()
	seen := map[string]bool{}
	for _, p := range ds.Params {
		if seen[p.Name] {
			t.Errorf("duplicate parameter %q", p.Name)
		}
		seen[p.Name] = true
		if p.Kind == KindTable {
			if p.Rows() != len(p.Y.Values) || p.Cols() != len(p.X.Values) {
				t.Errorf("%s: %dx%d grid but axes %d/%d", p.Name, p.Rows(), p.Cols(), len(p.Y.Values), len(p.X.Values))
			}
		}
	}
	for _, k := range []Kind{KindTable, KindScalar, KindFlag} {
		mod := false
		for _, p := range ds.Params {
			if p.Kind == k && p.Modified() {
				mod = true
			}
		}
		if !mod {
			t.Errorf("sample data should include a modified %s", k)
		}
	}
}

// TestGolden snapshots each screen at 80×24 and 120×40 (ADR-0013, ADR-0016).
// Run `make golden-update` to rewrite them after an intended UI change.
func TestGolden(t *testing.T) {
	views := []struct{ name, keys string }{
		{"welcome", ""},
		{"table", "<Enter>jjjjllll"},
		{"table-delta", "<Enter>jjjjllll2"},
		{"table-large", "/lambda<Enter>GL"},
		{"scalar", "/rev limiter<Enter>"},
		{"flag", "/launch control<Enter>"},
		{"tabs", "<Enter><Esc>j<Enter><Esc>/torque req<Enter>"},
		{"filter", "/c:fuel"},
		{"by-type", "o"},
		{"changed", "oo"},
		{"palette", ":ign"},
		{"menu-bar", "<Space>"},
		{"theme", "<Space>vmjjj"},
		{"help", "?"},
		{"zoom", "<Enter>z"},
		{"log", "<Space>fl"},
		{"log-overlay", "<Space>fl2lllllll"},
		{"log-picker", "<Space>flc"},
		{"log-zoom", "<Space>flzLLL++"},
		{"log-only", ""},
		{"files", "<C-o>"},
		{"files-role", "<C-o>synthetic.bin<Enter>"},
		{"launcher", ""},
		{"menu-file", "<Space>f"},
		{"menu-edit", "<Enter><Space>e"},
		{"menu-view", "<Space>v"},
		{"learn", "<Space>lc"},
		{"learn-article", "<Space>lcjjj<Enter>"},
		{"new-workspace", "<Enter>golf<Enter>"},
	}
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		for _, v := range views {
			name := fmt.Sprintf("%s-%dx%d", v.name, size[0], size[1])
			t.Run(name, func(t *testing.T) {
				resetTheme(t) // the theme view previews another theme
				hs := newHarness(t, size[0], size[1])
				if v.name == "log-only" {
					hs = newLogHarness(t, size[0], size[1])
				}
				if strings.HasPrefix(v.name, "files") {
					hs.s.st.Host = &Host{ReadDir: fsx.ReadDir, Dir: fixtures}
				}
				if v.name == "launcher" || v.name == "new-workspace" {
					hs.s = NewLauncherShell()
					hs.s.Configure(Settings{Host: &Host{ReadDir: fsx.ReadDir, Dir: fixtures, Env: &app.Env{}}})
				}
				got := hs.press(v.keys).screen()
				checkGolden(t, name, got)
			})
		}
	}
}

func param(ds *Dataset, name string) *Param {
	for _, p := range ds.Params {
		if p.Name == name {
			return p
		}
	}
	return nil
}

func TestLogViewer(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("<Space>fl")
	hs.wantTab("3rd gear pull")
	hs.wantScreen("LOG", "Stacked", "Overlay", "Engine speed", "Cursor", "Window · Engine speed", "20 Hz")
	lv := hs.s.activeTab().lv
	hs.press("lll")
	if lv.Cursor <= 0 {
		t.Fatal("l should move the log cursor")
	}
	hs.press("+")
	if !lv.Zoomed() {
		t.Fatal("+ should zoom")
	}
	hs.press("2")
	if lv.Mode != 1 {
		t.Fatal("2 should switch to overlay")
	}
	hs.press("a")
	hs.wantScreen("Y axes now fit")
}

func TestLogPickerCapturesKeys(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("<Space>flc")
	hs.wantScreen("CHANNELS", "search channels")
	hs.press("qx/?")
	if hs.quits != 0 || len(hs.s.tabs) != 1 || hs.s.input != inputNone {
		t.Fatal("keys typed into the picker must not reach the workbench")
	}
	hs.press("<Esc>")
	if hs.s.activeTab().lv.Picking {
		t.Fatal("Esc should close the picker")
	}
	hs.press("<Esc>")
	hs.wantFocus(focusNav)
}

func TestLogFindAndFilter(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press(":pull<Enter>")
	hs.wantTab("3rd gear pull")
	hs.press("<Esc>/k:log")
	if names := hs.navNames(); len(names) != 1 || names[0] != "3rd gear pull" {
		t.Fatalf("k:log lists %v", names)
	}
	hs.press("<Esc><Esc>o")
	hs.wantScreen("Logs")
}

func TestLogMouse(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("<Space>fl")
	hs.screen()
	lv := hs.s.activeTab().lv
	x, y := hs.find("Overlay")
	hs.click(x, y)
	if lv.Mode != 1 {
		t.Fatal("clicking Overlay should switch mode")
	}
	m := hs.s.mainRect
	hs.s.HandleMouse(tview.MouseScrollUp, m.x+m.w/2, m.y+m.h/2)
	if !lv.Zoomed() {
		t.Fatal("wheel over the chart should zoom")
	}
	hs.press("c")
	hs.click(1, 1)
	if lv.Picking {
		t.Fatal("clicking outside the picker closes it")
	}
}

func TestLogOnlySession(t *testing.T) {
	hs := newLogHarness(t, 120, 40)
	hs.wantScreen("3rd-gear-pull.csv", "14 channels", "read-only", "Logs")
	hs.press("x")
	hs.wantScreen("Log viewer", "Open logs")
	hs.press("<Tab><Enter>")
	hs.wantTab("3rd-gear-pull.csv")
	hs.press("<Space>fl")
	hs.wantTab("3rd-gear-pull.csv")
}

// checkGolden compares a screen with testdata/golden/demo/NAME.txt, or
// writes it with -update.
func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("..", "..", "..", "testdata", "golden", "demo", name+".txt")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("missing golden file (run make golden-update): %v", err)
	}
	if got != string(want) {
		t.Errorf("snapshot %s differs (run make golden-update if intended)\n--- got\n%s--- want\n%s", name, got, want)
	}
}
