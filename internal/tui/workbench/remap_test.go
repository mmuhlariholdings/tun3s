package workbench

import (
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

func TestKeymapOverrides(t *testing.T) {
	hs := newFixtureHarness(t, 120, 40, true)
	hs.s.Configure(Settings{UI: app.UI{Keymap: map[string]string{
		"table.overlay.settings": "w", // no workspace: says so
		"table.down":             "n",
		"palette":                "ctrl+k",
		"zoom":                   "Z",
		"list.group":             "space", // the list's group key; Space still opens the menu elsewhere
	}}})
	hs.press("<C-k>")
	if hs.s.input != inputPalette {
		t.Fatalf("ctrl+k should open the palette: %v", hs.s.input)
	}
	hs.press("<Esc>/embedded<Enter>n")
	if e := hs.s.activeTab().ed; e.row != 1 {
		t.Errorf("n should move down a row: %d", e.row)
	}
	hs.press("j") // the default still works
	if e := hs.s.activeTab().ed; e.row != 2 {
		t.Errorf("j: %d", e.row)
	}
	hs.press("w")
	hs.wantToast("needs a workspace")
	hs.press("Z")
	if !hs.s.zoom {
		t.Error("Z should zoom")
	}
	hs.press("z<Esc>")
	g := hs.s.nav.group
	hs.press("<Space>")
	if hs.s.nav.group == g || hs.s.input == inputMenu {
		t.Errorf("Space in the list should group: %v %v", hs.s.nav.group, hs.s.input)
	}
	hs.press("<Tab><Space>")
	if hs.s.input != inputMenu {
		t.Errorf("Space in a table still opens the menu: %v", hs.s.input)
	}
}

func TestBuildKeymapProblems(t *testing.T) {
	_, problems := buildKeymap(map[string]string{
		"teleport":       "t",
		"table.copy":     "copy",
		"table.add":      "w",
		"table.subtract": "w",
		"zoom":           "y",     // global, so it would take table.copy's y in tables
		"table.plot":     "j",     // table.down's key
		"list.group":     "space", // a list key may take a global key in the list
		"tab.close":      "W",
		"table.paste":    "W", // global W is live in tables too
	})
	got := strings.Join(problems, "\n")
	for _, want := range []string{
		`no action called "teleport"`, `"copy" is not a key`, "table.add and table.subtract both want w", "both want W",
		"zoom: y is table.copy's key", "table.plot: j is table.down's key",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("problems lack %q:\n%s", want, got)
		}
	}
	if len(problems) != 6 {
		t.Errorf("%d problems:\n%s", len(problems), got)
	}
	for _, k := range []string{"x", "space", "ctrl+b", " ", "é", "alt+x", "esc", "Tab", "shift+tab", "f10", "PgUp", "ctrl+i"} {
		if _, ok := parseKey(k); !ok {
			t.Errorf("parseKey(%q) refused", k)
		}
	}
	for _, k := range []string{"", "ab", "ctrl+1", "\t", "alt+1", "f13", "hyper+x"} {
		if _, ok := parseKey(k); ok {
			t.Errorf("parseKey(%q) accepted", k)
		}
	}
	lines := strings.Join(KeymapLines(map[string]string{"table.overlay": "w"}), "\n")
	if !strings.Contains(lines, "table.overlay") || !strings.Contains(lines, "w (default o)") || !strings.Contains(lines, "palette.alt") {
		t.Errorf("KeymapLines:\n%s", lines)
	}
}

// limitedKeymap is KEYMAP.md's example for keyboards without Esc, Tab,
// arrows, F-keys or brackets (ADR-0020).
var limitedKeymap = map[string]string{
	"back": "ctrl+g", "pane.next": "ctrl+w", "pane.prev": "ctrl+b", "tab.prev": ",", "tab.next": ".",
	"table.set": "s", "table.step.down": "(", "table.step.up": ")", "menubar": "alt+m",
}

// TestLimitedKeyboard is the ADR-0020 acceptance session: it never sends
// Esc, Tab, arrows, F-keys or = [ ] { }.
func TestLimitedKeyboard(t *testing.T) {
	if _, problems := buildKeymap(limitedKeymap); len(problems) > 0 {
		t.Fatalf("the example keymap has problems: %v", problems)
	}
	dir := fileDir(t)
	hs := newHarness(t, 120, 40)
	saved := map[string][]byte{}
	withHost(hs, dir, saved)
	host := hs.s.st.Host
	hs.s.Configure(Settings{Host: host, UI: app.UI{Keymap: limitedKeymap}})
	press := func(keys string) {
		t.Helper()
		for _, bad := range []string{"<Esc>", "<Tab>", "<BTab>", "<Up>", "<Down>", "<Left>", "<Right>", "<F10>", "=", "[", "]", "{", "}"} {
			if strings.Contains(keys, bad) {
				t.Fatalf("the script sends %s", bad)
			}
		}
		hs.press(keys)
	}

	// Open files: the picker closes with the back key, then opens them.
	press("<C-o>")
	hs.wantScreen("Open a file")
	press("<C-g>")
	if hs.s.input != inputNone {
		t.Fatal("ctrl+g should close the picker")
	}
	press("<C-o>car<Enter><Enter><C-o>stock<Enter><Enter>")
	if hs.s.be == nil {
		t.Fatalf("not an editable session: %q", hs.s.toast)
	}

	// Edit a table: s sets, ( and ) step.
	press("/u16 BE scaled<Enter>s1500<Enter>")
	if !hs.s.be.s.Dirty() {
		t.Fatal("s should set the value")
	}
	before := hs.s.target().CurVal
	press(")")
	if hs.s.target().CurVal <= before {
		t.Fatal(") should step up")
	}

	// Step back out of every dialog.
	for _, open := range []string{":", "<Space>", "?", "s", "/", "<A-m>", "<Space>f"} {
		press(open)
		if hs.s.input == inputNone {
			t.Fatalf("%s opened nothing", open)
		}
		if open == "<Space>f" { // an open menu steps back to the titles first
			press("<C-g>")
			if hs.s.input != inputMenu || hs.s.mb.open {
				t.Fatalf("ctrl+g should step back from File to the titles: %v", hs.s.input)
			}
		}
		press("<C-g>")
		if hs.s.input != inputNone {
			t.Fatalf("ctrl+g didn't close what %s opened: %v", open, hs.s.input)
		}
	}

	// Switch panes and tabs.
	press("<C-g>")
	if hs.s.focus != focusNav {
		t.Fatal("ctrl+g should step back to the list")
	}
	press("<C-w>")
	if hs.s.focus != focusMain {
		t.Fatal("ctrl+w should move to the next pane")
	}
	press("<C-b>")
	if hs.s.focus != focusNav {
		t.Fatal("ctrl+b should move to the previous pane")
	}
	press("/u8 raw<Enter>")
	first := hs.s.active
	press(",")
	if hs.s.active == first {
		t.Fatal(", should go to the previous tab")
	}
	press(".")
	if hs.s.active != first {
		t.Fatal(". should go to the next tab")
	}

	// The menu bar, and the hints show the user's keys.
	press("<A-m>") // menubar, the name from before ADR-0022, still works
	if hs.s.input != inputMenu {
		t.Fatal("alt+m should open the menu bar")
	}
	press("<C-g>")
	hs.wantScreen("Ctrl+G")
	press("<Space>e")
	hs.wantScreen("Set the selected values", "Step up")
	// The item keeps its letter on the left; its key on the right is the user's.
	if line := menuLine(hs.screen(), "Step up"); !strings.Contains(line, ") │") {
		t.Errorf("the Edit menu should show ) for Step up:\n%s", line)
	}
}

func menuLine(screen, item string) string {
	for _, l := range strings.Split(screen, "\n") {
		if strings.Contains(l, item) {
			return l
		}
	}
	return ""
}

// TestKeymapV2 is ADR-0022: no default uses an F-key, the help centre can
// still be given a key, and paging never takes Space.
func TestKeymapV2(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("<F10><F1>")
	if hs.s.input != inputNone || hs.s.activeTab() != nil && hs.s.activeTab().lc != nil {
		t.Fatal("F10 and F1 do nothing by default")
	}
	hs.s.Configure(Settings{UI: app.UI{Keymap: map[string]string{"help.centre": "f1"}}})
	hs.press("<F1>")
	if tb := hs.s.activeTab(); tb == nil || tb.lc == nil {
		t.Fatal("help.centre: f1 should open the help centre")
	}
	hs.press("<Enter>") // read the first article
	before := hs.s.activeTab().lc.scroll
	hs.press("<C-d>")
	if hs.s.activeTab().lc.scroll <= before {
		t.Error("Ctrl+D should page down an article")
	}
	hs.press("<Space>")
	if hs.s.input != inputMenu {
		t.Error("Space opens the menu in an article too")
	}
	if lines := KeymapLines(map[string]string{"menubar": "alt+m"}); !strings.Contains(strings.Join(lines, "\n"), "alt+m (default space)") {
		t.Errorf("menubar should read as menu:\n%s", strings.Join(lines, "\n"))
	}
}
