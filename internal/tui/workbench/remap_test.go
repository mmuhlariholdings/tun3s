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
	if hs.s.nav.group == g || hs.s.input == inputLeader {
		t.Errorf("Space in the list should group: %v %v", hs.s.nav.group, hs.s.input)
	}
	hs.press("<Tab><Space>")
	if hs.s.input != inputLeader {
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
	for _, k := range []string{"x", "space", "ctrl+b", " ", "é"} {
		if _, ok := parseKey(k); !ok {
			t.Errorf("parseKey(%q) refused", k)
		}
	}
	for _, k := range []string{"", "ab", "ctrl+1", "\t", "alt+x"} {
		if _, ok := parseKey(k); ok {
			t.Errorf("parseKey(%q) accepted", k)
		}
	}
	lines := strings.Join(KeymapLines(map[string]string{"table.overlay": "w"}), "\n")
	if !strings.Contains(lines, "table.overlay") || !strings.Contains(lines, "w (default o)") || !strings.Contains(lines, "palette.alt") {
		t.Errorf("KeymapLines:\n%s", lines)
	}
}
