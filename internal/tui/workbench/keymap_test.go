package workbench

import (
	"testing"

	"github.com/rivo/tview"
)

// TestM2Keymap is the M2 acceptance check (SPEC §10): every binding that
// KEYMAP.md marks M2 works on a real session (the synthetic fixtures with a
// stock ROM). Each case starts from a fresh workbench.
func TestM2Keymap(t *testing.T) {
	fresh := func(t *testing.T) *harness {
		t.Helper()
		hs := newFixtureHarness(t, 120, 40, true)
		hs.screen() // lay out panes, for the mouse cases
		return hs
	}
	// openTable opens the 8×8 table and returns its editor.
	openTable := func(hs *harness) *tableEditor {
		hs.press("/embedded<Enter>")
		hs.screen() // paging needs the visible height
		return hs.s.activeTab().ed
	}
	check := func(t *testing.T, ok bool, what string, hs *harness) {
		t.Helper()
		if !ok {
			t.Fatalf("%s\n%s", what, hs.screen())
		}
	}

	t.Run("global", func(t *testing.T) {
		cases := []struct {
			name, keys string
			ok         func(hs *harness) bool
		}{
			{"Ctrl+P palette", "<C-p>", func(hs *harness) bool { return hs.s.input == inputPalette }},
			{": palette", ":", func(hs *harness) bool { return hs.s.input == inputPalette }},
			{"Space menu", "<Space>", func(hs *harness) bool { return hs.s.input == inputMenu && hs.s.mb != nil && !hs.s.mb.open }},
			{"/ filter", "/", func(hs *harness) bool { return hs.s.input == inputFilter && hs.s.focus == focusNav }},
			{"Tab next pane", "<Tab>", func(hs *harness) bool { return hs.s.focus == focusMain }},
			{"Shift+Tab previous pane", "<Tab><BTab>", func(hs *harness) bool { return hs.s.focus == focusNav }},
			{"? help", "?", func(hs *harness) bool { return hs.s.input == inputHelp }},
			{"Esc closes help", "?<Esc>", func(hs *harness) bool { return hs.s.input == inputNone }},
			{"q quit", "q", func(hs *harness) bool { return hs.quits == 1 }},
			{"Ctrl+C quit", "<C-c>", func(hs *harness) bool { return hs.quits == 1 }},
			{"z zoom", "z", func(hs *harness) bool { return hs.s.zoom }},
			{"z again restores", "zz", func(hs *harness) bool { return !hs.s.zoom }},
			{"Esc leaves zoom", "z<Esc>", func(hs *harness) bool { return !hs.s.zoom }},
			{"Esc: editor to list", "/embedded<Enter><Esc>", func(hs *harness) bool { return hs.s.focus == focusNav && len(hs.s.tabs) == 1 }},
			{"Esc then clears the filter", "/embedded<Enter><Esc><Esc>", func(hs *harness) bool { return hs.s.nav.q == "" }},
			{"x close tab", "/embedded<Enter>x", func(hs *harness) bool { return len(hs.s.tabs) == 0 }},
			{"{ previous tab", "/embedded<Enter><Esc><Esc>/linked<Enter>{", func(hs *harness) bool { return hs.s.active == 0 }},
			{"} next tab", "/embedded<Enter><Esc><Esc>/linked<Enter>{}", func(hs *harness) bool { return hs.s.active == 1 }},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				hs := fresh(t).press(c.keys)
				check(t, c.ok(hs), c.name, hs)
			})
		}
	})

	t.Run("space menu", func(t *testing.T) {
		cases := []struct {
			name, keys string
			ok         func(hs *harness) bool
		}{
			{"f find", "<Space>hf", func(hs *harness) bool { return hs.s.input == inputPalette }},
			{"/ filter", "<Space>v/", func(hs *harness) bool { return hs.s.input == inputFilter }},
			{"c changed only", "<Space>vc", func(hs *harness) bool { return hs.s.nav.group == groupChanged && len(hs.s.nav.rows) == 3 }},
			{"g by category", "o<Space>vg", func(hs *harness) bool { return hs.s.nav.group == groupCategory }},
			{"k by type", "<Space>vt", func(hs *harness) bool { return hs.s.nav.group == groupKind }},
			{"s start screen", "/embedded<Enter><Space>vs", func(hs *harness) bool { return hs.s.active == -1 && hs.s.focus == focusMain }},
			{"x close tab", "/embedded<Enter><Space>vx", func(hs *harness) bool { return len(hs.s.tabs) == 0 }},
			{"n toggles the list", "<Space>vn", func(hs *harness) bool { return !hs.s.showNav }},
			{"i toggles the inspector", "<Space>vi", func(hs *harness) bool { return !hs.s.showInspector }},
			{"z zoom", "<Space>vz", func(hs *harness) bool { return hs.s.zoom }},
			{"h hex view", "/embedded<Enter><Space>vh", func(hs *harness) bool { return hs.s.activeTab().hx != nil }},
			{"? help", "<Space>h?", func(hs *harness) bool { return hs.s.input == inputHelp }},
			{"q quit", "<Space>fq", func(hs *harness) bool { return hs.quits == 1 }},
			{"Esc cancels", "<Space><Esc>", func(hs *harness) bool { return hs.s.input == inputNone }},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				hs := fresh(t).press(c.keys)
				check(t, c.ok(hs), c.name, hs)
			})
		}
	})

	t.Run("parameter list", func(t *testing.T) {
		hs := fresh(t)
		n := hs.s.nav
		start := n.sel
		for _, k := range []string{"j", "<Down>"} {
			before := n.sel
			hs.press(k)
			check(t, n.sel == before+1, k+" moves down", hs)
		}
		for _, k := range []string{"k", "<Up>"} {
			before := n.sel
			hs.press(k)
			check(t, n.sel == before-1, k+" moves up", hs)
		}
		check(t, n.sel == start, "back at the start", hs)
		hs.press("<PgDn>")
		check(t, n.sel > start+1, "PgDn pages down", hs)
		hs.press("<PgUp>")
		check(t, n.sel < start+2, "PgUp pages up", hs)
		hs.press("G")
		check(t, n.sel == len(n.items)-1, "G goes to the bottom", hs)
		hs.press("g")
		check(t, n.sel == 0, "g goes to the top", hs)
		hs.press("<End>")
		check(t, n.sel == len(n.items)-1, "End goes to the bottom", hs)
		hs.press("<Home>")
		check(t, n.sel == 0 && n.selected() == nil, "Home goes to the top (a group)", hs)

		hs.press("<Enter>")
		check(t, n.folded["Scalars"], "Enter on a group folds it", hs)
		hs.press("<Enter>")
		check(t, !n.folded["Scalars"], "Enter again unfolds it", hs)
		hs.press("h")
		check(t, n.folded["Scalars"], "h folds the group", hs)
		hs.press("l")
		check(t, !n.folded["Scalars"], "l unfolds the group", hs)
		hs.press("<Left>")
		check(t, n.folded["Scalars"], "← folds the group", hs)
		hs.press("<Right>")
		check(t, !n.folded["Scalars"], "→ unfolds the group", hs)

		for _, k := range []string{"<Enter>", "l", "<Right>"} {
			hs := fresh(t)
			hs.press("<Home>j" + k)
			check(t, hs.s.activeTab() != nil && hs.s.activeTab().p.Name == "u8 raw", k+" opens the parameter", hs)
		}

		hs = fresh(t)
		hs.press("c")
		check(t, hs.s.nav.group == groupKind, "c groups by type", hs)
		hs.press("c")
		check(t, hs.s.nav.group == groupChanged, "c again groups by changed", hs)
		hs.press("c")
		check(t, hs.s.nav.group == groupCategory, "c cycles back to category", hs)
	})

	t.Run("filter", func(t *testing.T) {
		hs := fresh(t).press("/mask")
		n := hs.s.nav
		check(t, len(n.rows) == 3, "typing narrows the list", hs)
		sel := n.sel
		hs.press("<Down>")
		check(t, n.sel == sel+1, "↓ moves", hs)
		hs.press("<Up>")
		check(t, n.sel == sel, "↑ moves", hs)
		hs.press("<C-n>")
		check(t, n.sel == sel+1, "Ctrl+N moves", hs)
		hs.press("<C-p>")
		check(t, n.sel == sel, "Ctrl+P moves", hs)
		hs.press("<Enter>")
		check(t, hs.s.activeTab() != nil && n.q == "mask" && hs.s.input == inputNone, "Enter opens and keeps the filter", hs)
		hs.press("/<Esc>")
		check(t, n.q == "" && hs.s.input == inputNone, "Esc clears the filter", hs)
		hs.press("/x<BS><BS>")
		check(t, hs.s.input == inputNone, "Backspace on an empty filter leaves it", hs)
	})

	t.Run("table editor", func(t *testing.T) {
		hs := fresh(t)
		e := openTable(hs)
		moves := []struct {
			keys     string
			row, col int
		}{
			{"l", 0, 1},
			{"j", 1, 1},
			{"h", 1, 0},
			{"k", 0, 0},
			{"<Right>", 0, 1},
			{"<Down>", 1, 1},
			{"<Left>", 1, 0},
			{"<Up>", 0, 0},
			{"L", 0, 7},
			{"H", 0, 0},
			{"<End>", 0, 7},
			{"<Home>", 0, 0},
			{"G", 7, 0},
			{"gg", 0, 0},
			{"<PgDn>", 7, 0},
			{"<PgUp>", 0, 0},
		}
		for _, m := range moves {
			hs.press(m.keys)
			check(t, e.row == m.row && e.col == m.col, m.keys+" moves the cursor", hs)
		}
		for i, k := range []string{"1", "2", "3", "4"} {
			hs.press(k)
			check(t, e.mode == i, k+" picks "+modeNames[i], hs)
		}
		hs.press("m")
		check(t, e.mode == modeValue, "m cycles to the next mode", hs)
		hs.press("M")
		check(t, e.mode == modeStock, "M cycles to the previous mode", hs)
	})

	t.Run("palette raw values", func(t *testing.T) {
		hs := fresh(t)
		e := openTable(hs)
		hs.press(":raw<Enter>")
		check(t, e.raw, "the palette action shows raw values", hs)
	})

	t.Run("mouse", func(t *testing.T) {
		hs := fresh(t)
		x, y := hs.find("Embedded axes 8x8")
		hs.click(x, y)
		check(t, hs.s.activeTab() != nil && hs.s.activeTab().p.Name == "Embedded axes 8x8", "clicking a parameter opens it", hs)
		e := hs.s.activeTab().ed

		x, y = hs.find(" Δ% ")
		hs.click(x+1, y)
		check(t, e.mode == modeDeltaPct, "clicking a mode switches to it", hs)

		x, y = hs.find("4500")
		hs.click(x+14, y) // past the axis label, into the second column
		check(t, e.row == 7 && e.col > 0, "clicking a cell moves the cursor", hs)

		x, y = hs.find("u8 raw")
		hs.click(x, y)
		x, y = hs.find("Embedded axes 8x8 ●")
		hs.click(x, y)
		check(t, hs.s.activeTab().p.Name == "Embedded axes 8x8", "clicking a tab switches to it", hs)

		x, y = hs.find(" Type ")
		hs.click(x+1, y)
		check(t, hs.s.nav.group == groupKind, "clicking a grouping segment switches to it", hs)

		e.row = 0
		hs.screen()
		hs.s.HandleMouse(tview.MouseScrollDown, hs.s.mainRect.x+10, hs.s.mainRect.y+8)
		check(t, e.row > 0, "the wheel scrolls the pane under the pointer", hs)
		before := hs.s.nav.sel
		hs.s.HandleMouse(tview.MouseScrollDown, hs.s.navRect.x+5, hs.s.navRect.y+8)
		check(t, hs.s.nav.sel != before, "the wheel scrolls the list", hs)

		hs.press(":")
		hs.click(1, 1)
		check(t, hs.s.input == inputNone, "clicking outside an overlay closes it", hs)
	})
}
