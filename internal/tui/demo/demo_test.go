package demo

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

var update = flag.Bool("update", false, "rewrite golden snapshots")

type harness struct {
	t     *testing.T
	s     *Shell
	sim   tcell.SimulationScreen
	quits int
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
// <Tab>, <BTab>, <BS>, <Up>, <Down>, <Left>, <Right>, <Home>, <End> and <C-c>
// are special keys.
func (hs *harness) press(keys string) *harness {
	special := map[string]tcell.Key{
		"Enter": tcell.KeyEnter, "Esc": tcell.KeyEscape, "Tab": tcell.KeyTab, "BTab": tcell.KeyBacktab,
		"BS": tcell.KeyBackspace2, "Space": tcell.KeyRune, "Up": tcell.KeyUp, "Down": tcell.KeyDown, "Left": tcell.KeyLeft,
		"Right": tcell.KeyRight, "Home": tcell.KeyHome, "End": tcell.KeyEnd, "C-c": tcell.KeyCtrlC,
	}
	for len(keys) > 0 {
		if keys[0] == '<' {
			if end := strings.IndexByte(keys, '>'); end > 1 {
				if k, ok := special[keys[1:end]]; ok {
					r := rune(0)
					if k == tcell.KeyRune {
						r = ' '
					}
					hs.s.HandleKey(tcell.NewEventKey(k, r, tcell.ModNone))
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

func (hs *harness) crumbs() string { return strings.Join(hs.s.Crumbs(), " > ") }

func (hs *harness) wantCrumbs(want string) {
	hs.t.Helper()
	if got := hs.crumbs(); got != want {
		hs.t.Fatalf("crumbs = %q, want %q", got, want)
	}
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

func (hs *harness) list() *listView {
	hs.t.Helper()
	v, ok := hs.s.top().(*listView)
	if !ok {
		hs.t.Fatalf("top view is %T, want a list", hs.s.top())
	}
	return v
}

func count(ds *Dataset, k Kind) int {
	n := 0
	for _, p := range ds.Params {
		if p.Kind == k {
			n++
		}
	}
	return n
}

func TestStartsOnTables(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.wantCrumbs("tables")
	n := count(Sample(), KindTable)
	hs.wantScreen(fmt.Sprintf("tables(all)[%d]", n), "Boost target", "Vehicle", "ROM", "Stock", "Revision", "1 Tables")
}

func TestCommandsSwitchViews(t *testing.T) {
	ds := Sample()
	cases := []struct {
		keys, crumb, title string
	}{
		{":scalars<Enter>", "scalars", fmt.Sprintf("scalars(all)[%d]", count(ds, KindScalar))},
		{":s<Enter>", "scalars", "Rev limiter"},
		{":f<Enter>", "flags", fmt.Sprintf("flags(all)[%d]", count(ds, KindFlag))},
		{":all<Enter>", "all", fmt.Sprintf("all(all)[%d]", len(ds.Params))},
		{":cat<Enter>", "categories", "categories["},
		{":diff<Enter>", "diff", "diff(all)["},
		{":t<Enter>", "tables", "tables(all)"},
	}
	hs := newHarness(t, 120, 40)
	for _, c := range cases {
		hs.press(c.keys)
		hs.wantCrumbs(c.crumb)
		hs.wantScreen(c.title)
	}
}

func TestCommandResetsStack(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("<Enter>d")
	hs.wantCrumbs("tables > Boost target > describe: Boost target")
	hs.press(":flags<Enter>")
	hs.wantCrumbs("flags")
}

func TestTabCompletesCommand(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press(":sca")
	hs.wantScreen(":scalars", "scalar list") // palette suggestion
	hs.press("<Tab>")
	if hs.s.promptText != "scalars" {
		t.Fatalf("Tab completed to %q", hs.s.promptText)
	}
	hs.press("<Enter>")
	hs.wantCrumbs("scalars")
}

func TestNumberKeysSwitchViews(t *testing.T) {
	hs := newHarness(t, 120, 40)
	for _, c := range []struct{ key, crumb string }{
		{"2", "scalars"}, {"3", "flags"}, {"4", "all"}, {"5", "diff"}, {"6", "categories"}, {"1", "tables"},
	} {
		hs.press(c.key)
		hs.wantCrumbs(c.crumb)
	}
	hs.press("<Enter>3") // from inside the editor, a number resets the stack
	hs.wantCrumbs("flags")
}

func TestPaletteJumpsToParameter(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("2")
	hs.wantCrumbs("scalars")
	hs.press(":ign")
	hs.wantScreen("Ignition timing main", "table · Ignition")
	hs.press("<Enter>")
	hs.wantCrumbs("tables > Ignition timing main")
	hs.press("<Esc>")
	if got := hs.list().selected().Name; got != "Ignition timing main" {
		t.Fatalf("back from a jump should land on the parameter, got %q", got)
	}

	hs.press(":boost limit<Enter>") // spaces: a parameter search, not command args
	hs.wantCrumbs("tables > Boost limit by gear")

	hs.press(":ign<Down><Enter>") // second suggestion
	hs.wantCrumbs("tables > Ignition timing cold")

	hs.press(":rev limiter<Enter>") // scalars open in describe
	hs.wantCrumbs("scalars > describe: Rev limiter")
}

func TestPaletteListsCommandsWhenEmpty(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press(":")
	hs.wantScreen(":tables", ":scalars", ":diff", "changes against stock", ":quit")
	hs.press("<Esc>")
	if hs.s.promptMode != 0 {
		t.Fatal("Esc should close the palette")
	}
}

func TestUnknownAndLaterCommands(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press(":zzqx<Enter>")
	hs.wantScreen("Unknown command :zzqx")
	hs.press(":logs<Enter>")
	hs.wantScreen(":logs arrives in M5")
	hs.wantCrumbs("tables")
}

func TestQuit(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press(":q<Enter>")
	hs.press("<C-c>")
	if hs.quits != 2 {
		t.Fatalf("quit called %d times, want 2", hs.quits)
	}
}

func TestFilter(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("/boost")
	v := hs.list()
	if len(v.rows) == 0 || v.rows[0].Name != "Boost target" {
		t.Fatalf("live filter: rows = %v", names(v.rows))
	}
	hs.wantScreen("tables(/boost)", "filter")
	hs.press("<Enter>")
	if v.filter() != "boost" {
		t.Fatalf("filter after Enter = %q", v.filter())
	}
	// Esc clears the filter first, then (at the root) does nothing harmful.
	hs.press("<Esc>")
	if v.filter() != "" {
		t.Fatalf("Esc should clear the filter, got %q", v.filter())
	}
	hs.press("<Esc>")
	hs.wantCrumbs("tables")
	hs.wantScreen("Already at the top")
}

func TestFilterEscRestoresPrevious(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("/fuel<Enter>/xyz<Esc>")
	if f := hs.list().filter(); f != "fuel" {
		t.Fatalf("Esc in the prompt should restore %q, got %q", "fuel", f)
	}
}

func TestFilterPrefixes(t *testing.T) {
	ds := Sample()
	all := ds.Params
	cases := []struct {
		q    string
		keep func(p *Param) bool
	}{
		{"c:fuel", func(p *Param) bool { return p.Category == "Fuel" }},
		{"k:scalar", func(p *Param) bool { return p.Kind == KindScalar }},
		{"u:rpm", func(p *Param) bool { return p.Unit == "rpm" }},
		{"m:", func(p *Param) bool { return p.Modified() }},
		{"c:ignition !cold", func(p *Param) bool { return p.Category == "Ignition" && !strings.Contains(p.Name, "cold") }},
	}
	for _, c := range cases {
		got := parseQuery(c.q).apply(all)
		var want []*Param
		for _, p := range all {
			if c.keep(p) {
				want = append(want, p)
			}
		}
		if strings.Join(names(got), ",") != strings.Join(names(want), ",") {
			t.Errorf("%q: got %v, want %v", c.q, names(got), names(want))
		}
		if len(want) == 0 {
			t.Errorf("%q: sample data should have matches", c.q)
		}
	}
}

func names(ps []*Param) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Name
	}
	return out
}

func TestCommandArgumentFilters(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press(":all ignition<Enter>")
	hs.wantCrumbs("all")
	if f := hs.list().filter(); f != "ignition" {
		t.Fatalf("filter = %q", f)
	}
}

func TestDrillIntoTableAndBack(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("jj") // third table
	want := hs.list().selected().Name
	hs.press("<Enter>")
	hs.wantCrumbs("tables > " + want)
	ed, ok := hs.s.top().(*tableEditor)
	if !ok {
		t.Fatalf("top view is %T", hs.s.top())
	}
	hs.press("ljjl")
	if ed.row != 2 || ed.col != 2 {
		t.Fatalf("cursor = %d,%d, want 2,2", ed.row, ed.col)
	}
	hs.press("G")
	if ed.row != ed.p.Rows()-1 {
		t.Fatalf("G: row = %d", ed.row)
	}
	hs.press("gg")
	if ed.row != 0 {
		t.Fatalf("gg: row = %d", ed.row)
	}
	hs.press("L")
	if ed.col != ed.p.Cols()-1 {
		t.Fatalf("L: col = %d", ed.col)
	}
	hs.press("hhhhhhhhhhhhhhhhhhhhhhhh") // clamps at 0
	if ed.col != 0 {
		t.Fatalf("clamp: col = %d", ed.col)
	}
	hs.press("<Esc>")
	hs.wantCrumbs("tables")
	if got := hs.list().selected().Name; got != want {
		t.Fatalf("selection after back = %q, want %q", got, want)
	}
}

func TestEditorModesAndStatus(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("<Enter>") // Boost target
	ed := hs.s.top().(*tableEditor)
	hs.wantScreen("Boost target", "Value", "Stock", "load (%) →", "rpm ↓", "rpm 1000 · load 20", "unchanged", "Limits")
	// Boost target rows 3..6, cols 4..7 are +3% in the sample.
	hs.press("jjjjllll")
	hs.wantScreen("rpm 3000 · load 100", "+51 hPa  +3.0%", "16 of 64 cells")
	for _, mode := range []int{modeDelta, modeDeltaPct, modeStock, modeValue} {
		hs.press("<Tab>")
		if ed.mode != mode {
			t.Fatalf("mode = %d, want %d", ed.mode, mode)
		}
	}
	hs.press("<BTab>")
	if ed.mode != modeStock {
		t.Fatalf("Shift+Tab: mode = %d", ed.mode)
	}
	hs.press("<Tab><Tab>")
	hs.wantScreen("−71", "+71") // the colour scale switches to the change range
}

func TestEditorIsReadOnly(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("<Enter>=")
	hs.wantScreen("Editing (=) arrives in M3")
}

func TestScrollingLargeTable(t *testing.T) {
	hs := newHarness(t, 80, 24)
	hs.press("/ignition timing main<Enter><Enter>")
	ed := hs.s.top().(*tableEditor)
	hs.press("GL")
	scr := hs.screen()
	last := trimFloat(ed.p.Y.Values[ed.p.Rows()-1])
	lastCol := trimFloat(ed.p.X.Values[ed.p.Cols()-1])
	if !strings.Contains(scr, " "+last+" ") || !strings.Contains(scr, " "+lastCol) {
		t.Fatalf("scrolled view should show row %s and column %s:\n%s", last, lastCol, scr)
	}
}

func TestDescribeAndHelp(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press(":s<Enter>d")
	hs.wantCrumbs("scalars > describe: Rev limiter")
	hs.wantScreen("Address:", "0x", "Stock:")
	hs.press("d") // describing a describe view is a no-op
	hs.wantCrumbs("scalars > describe: Rev limiter")
	hs.press("?") // help is an overlay, not another level
	hs.wantCrumbs("scalars > describe: Rev limiter")
	hs.wantScreen("Everywhere", "Esc or ? closes")
	hs.press("j2") // keys go to the help window while it is open
	hs.wantCrumbs("scalars > describe: Rev limiter")
	hs.press("?")
	if hs.s.help != nil {
		t.Fatal("? should close help")
	}
	hs.press(":help<Enter>")
	if hs.s.help == nil {
		t.Fatal(":help should open help")
	}
	hs.press("<Esc>q")
	hs.wantCrumbs("scalars")
	hs.press("<Enter>") // scalars open describe
	hs.wantCrumbs("scalars > describe: Rev limiter")
}

func TestGroupingAndFolding(t *testing.T) {
	hs := newHarness(t, 120, 40)
	v := hs.list()
	if v.items[0].p != nil || v.items[0].group != "Boost" {
		t.Fatalf("tables should start grouped by category, first row %+v", v.items[0])
	}
	hs.wantScreen("by category", "▾ Boost (4)")
	n := len(v.items)

	hs.press("h") // fold the group the cursor is in
	if !v.folded["Boost"] || hs.list().selected() != nil || len(v.items) != n-4 {
		t.Fatalf("h should fold Boost and land on its header (items %d → %d)", n, len(v.items))
	}
	hs.wantScreen("▸ Boost (4)")
	hs.press("d")
	hs.wantScreen("Nothing selected to describe")
	hs.press("<Enter>") // unfold
	if v.folded["Boost"] || len(v.items) != n {
		t.Fatal("Enter on a folded header should unfold it")
	}
	hs.press("<Space>")
	if !v.folded["Boost"] {
		t.Fatal("Space on a header should fold it")
	}
	hs.press("l")
	if v.folded["Boost"] {
		t.Fatal("l should unfold")
	}

	// Filtering shows matches even inside folded groups.
	hs.press("h/wastegate p")
	if got := v.selected(); got == nil || got.Name != "Wastegate P gain" {
		t.Fatalf("filter should reach into folded groups, selected %v", got)
	}
	hs.press("<Enter><Esc>")

	hs.press("o") // a single-kind list goes category → none
	if v.group != groupNone || v.items[0].p == nil {
		t.Fatalf("o: group = %v", v.group)
	}
	hs.wantScreen("Organised by none", "CATEGORY")
	hs.press("o")
	if v.group != groupCategory {
		t.Fatalf("o again: group = %v", v.group)
	}

	hs.press("4") // the all view also offers type
	all := hs.list()
	hs.press("o")
	if all.group != groupKind || all.items[0].group != "Tables" {
		t.Fatalf("all view o: group %v first %+v", all.group, all.items[0])
	}
	hs.wantScreen("▾ Scalars (", "▾ Flags (")
}

func TestPreviewPane(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.wantScreen("preview", "Range", "16 of 64 cells, max +71 hPa", "rpm 1000–4500 ↓")
	hs.press("2")
	hs.wantScreen("preview", "Value", "+200 rpm  +2.9%", "Fuel cut engine speed.")
	hs.press("3")
	hs.wantScreen("State", "Mask")
	hs.press("p")
	if hs.s.prefs.preview || strings.Contains(hs.screen(), "┌ preview") {
		t.Fatal("p should hide the preview")
	}
	hs.press("1") // the setting is shared by every list
	if strings.Contains(hs.screen(), "┌ preview") {
		t.Fatal("preview setting should carry across views")
	}

	narrow := newHarness(t, 80, 24)
	if strings.Contains(narrow.screen(), "┌ preview") {
		t.Fatal("no preview below 100 columns")
	}
	narrow.press("pp")
	narrow.wantScreen("needs a terminal at least 100 columns wide")
}

// TestHintsAligned checks that every description in a hint column starts in
// the same screen column.
func TestHintsAligned(t *testing.T) {
	for _, keys := range []string{"", "<Enter>", ":s<Enter>d"} {
		hs := newHarness(t, 120, 40).press(keys)
		lines := strings.Split(hs.screen(), "\n")[:headerRows]
		var descCols []int
		for _, ht := range hs.s.top().hints() {
			for _, l := range lines {
				r := []rune(l)
				key := []rune("<" + ht.key + ">")
				if i := strings.Index(l, string(key)); i >= 0 {
					col := len([]rune(l[:i])) + len(key)
					for col < len(r) && r[col] == ' ' {
						col++
					}
					descCols = append(descCols, col)
					break
				}
			}
		}
		for _, c := range descCols {
			if c != descCols[0] {
				t.Fatalf("%q: descriptions start at columns %v", keys, descCols)
			}
		}
	}
}

func TestCategoriesDrillDown(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press(":cat<Enter><Enter>") // first category: Boost
	hs.wantCrumbs("categories > all")
	v := hs.list()
	if v.filter() != "c:boost" || len(v.rows) == 0 {
		t.Fatalf("filter %q, rows %v", v.filter(), names(v.rows))
	}
	for _, p := range v.rows {
		if p.Category != "Boost" {
			t.Fatalf("unexpected %s in Boost", p.Name)
		}
	}
	hs.press("<Esc><Esc>") // clear filter, then back
	hs.wantCrumbs("categories")
}

func TestDiffOpensInDeltaMode(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press(":diff<Enter>")
	for _, p := range hs.list().rows {
		if !p.Modified() {
			t.Fatalf("%s is not modified", p.Name)
		}
	}
	hs.press("<Enter>")
	if ed, ok := hs.s.top().(*tableEditor); !ok || ed.mode != modeDelta {
		t.Fatalf("diff should open tables in Δ mode, got %T", hs.s.top())
	}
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

// TestGolden snapshots each main view at 80×24 and 120×40 (ADR-0013, ADR-0016).
// Run `make golden-update` to rewrite them after an intended UI change.
func TestGolden(t *testing.T) {
	views := []struct{ name, keys string }{
		{"tables", ""},
		{"scalars", ":scalars<Enter>"},
		{"flags", ":flags<Enter>"},
		{"categories", ":cat<Enter>"},
		{"editor", "<Enter>jjjjllll"},
		{"editor-delta", "<Enter>jjjjllll<Tab>"},
		{"editor-large", ":lambda<Enter>GL"},
		{"describe", ":s<Enter>d"},
		{"filter", "/c:fuel"},
		{"palette", ":ign"},
		{"help", "?"},
		{"folded", "h"},
		{"by-type", "4o"},
		{"diff", "5"},
	}
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		for _, v := range views {
			name := fmt.Sprintf("%s-%dx%d", v.name, size[0], size[1])
			t.Run(name, func(t *testing.T) {
				got := newHarness(t, size[0], size[1]).press(v.keys).screen()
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
			})
		}
	}
}
