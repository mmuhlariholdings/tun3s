package workbench

import (
	"strings"
	"testing"
)

// TestMenuBarKeys is ADR-0022's menu: Space gives the bar focus, a menu's
// letter opens it, an item's letter runs it, and Esc steps back a level.
func TestMenuBarKeys(t *testing.T) {
	hs := newHarness(t, 160, 40)
	hs.wantScreen("File", "Edit", "View", "Table", "Learn", "Help")
	hs.noScreen(" Log ", "≡ Menu")
	hs.press("<Space>")
	if hs.s.input != inputMenu || hs.s.mb.open {
		t.Fatal("Space should give the bar focus, with no menu open")
	}
	hs.wantScreen("f e v t l a h", "open a menu")
	hs.press("x")
	hs.wantToast("No menu on x")
	hs.press("f")
	hs.wantScreen("Open a file", "Ctrl+O", "New workspace", "Ctrl+S", "Quit")
	hs.press("<Right>")
	hs.wantScreen("Undo", "Set the selected values")
	hs.press("<Left><Left>")
	hs.wantScreen("Keys and help")
	hs.press("<Esc>")
	if hs.s.input != inputMenu || hs.s.mb.open {
		t.Fatal("Esc in a menu should step back to the titles")
	}
	hs.press("<Esc>")
	if hs.s.input != inputNone {
		t.Fatal("Esc on the titles should close the bar")
	}
	hs.press("<Space><Space>")
	if hs.s.input != inputNone {
		t.Fatal("Space again should close the bar")
	}

	// An item's letter runs it: Space v i toggles the inspector.
	hs.press("<Space>vi")
	if hs.s.showInspector || hs.s.input != inputNone {
		t.Fatal("the item's letter should run it and close the menu")
	}
	hs.press("<Space>vq")
	hs.wantToast("Nothing on q in View")
	hs.press("<Esc><Esc>")

	// Arrows and Enter work too.
	hs.press("<Space><Right><Right><Enter>")
	if menus[hs.s.mb.menu].name != "View" || !hs.s.mb.open {
		t.Fatal("→ → Enter should open View")
	}
	for hs.s.mb.items[hs.s.mb.sel].title != "Toggle the inspector" {
		hs.press("<Down>")
	}
	hs.press("<Enter>")
	if !hs.s.showInspector || hs.s.input != inputNone {
		t.Fatal("Enter should run the item and close the menu")
	}

	// Edit items act on the open table, as their keys would.
	hs.press("<Enter><Space>e=")
	hs.wantToast("read-only") // the demo
	hs = newFixtureHarness(t, 160, 40, true)
	hs.press("/u16 BE scaled<Enter><Space>e=")
	hs.wantScreen("Set to")

	// Missions need the training car, which this host doesn't offer.
	hs.press("<Esc><Esc><Space>lm")
	hs.wantToast("training car")
}

// TestEveryMenuItemHasALetter keeps ADR-0022's promise: every item can be
// run by its letter, and no two items of a menu share one.
func TestEveryMenuItemHasALetter(t *testing.T) {
	seen := map[rune]bool{}
	for _, m := range menus {
		if seen[m.letter] {
			t.Errorf("two menus on %c", m.letter)
		}
		seen[m.letter] = true
	}
	// The AI menu changes with AI on or off: check both.
	hs, _, st, _ := aiHarness(t, 120, 40)
	for _, on := range []bool{false, true} {
		st.cfg.Enabled, st.key = on, "sk"
		for i, m := range menus {
			letters := map[rune]string{}
			items := hs.s.menuItems(i)
			if len(items) == 0 {
				t.Errorf("%s is empty (AI on: %v)", m.name, on)
			}
			for _, a := range items {
				if a.letter == 0 {
					t.Errorf("%s: %q has no letter", m.name, a.title)
				}
				if other, ok := letters[a.letter]; ok {
					t.Errorf("%s: %q and %q share %c (AI on: %v)", m.name, other, a.title, a.letter, on)
				}
				letters[a.letter] = a.title
			}
		}
	}
	for _, a := range actions {
		if a.menu == "" {
			t.Errorf("%q is in no menu", a.title)
		}
	}
}

func TestMenuBarNarrowAndMouse(t *testing.T) {
	// The titles never collapse (ADR-0021); the file state is on the
	// status line, shortened at 80 columns but never without the ROM.
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		hs := newHarness(t, size[0], size[1])
		if top := strings.SplitN(hs.screen(), "\n", 2)[0]; !strings.Contains(top, " File  Edit  View  Table  Learn  AI  Help ") || strings.Contains(top, "≡") {
			t.Fatalf("%v top bar: %q", size, top)
		}
		hs.wantScreen("tune.bin ● 7", "read-only demo")
	}
	hs := newHarness(t, 160, 40)
	hs.wantScreen("tune.bin ● 7 changed · vs stock.bin · r3 · Stage 1 boost · checksum: fixed by flash tool · read-only demo")
	hs = newHarness(t, 120, 40) // the stock ROM gives way first
	hs.wantScreen("Boost target  tune.bin ● 7 changed · r3 · Stage 1 boost · checksum: fixed by flash tool · read-only demo")

	hs = newHarness(t, 80, 24)
	x, y := hs.find(" File ")
	hs.click(x+1, y)
	hs.wantScreen("Open a file")
	hs.press("<Right>")
	if hs.s.mb == nil || hs.s.mb.menu != 1 {
		t.Fatal("→ should open Edit")
	}
	x, y = hs.find(" Edit ")
	hs.click(x+1, y)
	if hs.s.input != inputNone {
		t.Fatal("clicking the open title should close it")
	}

	hs = newHarness(t, 160, 40)
	x, y = hs.find(" View ")
	hs.click(x+1, y)
	x, y = hs.find("Toggle the parameter list")
	hs.click(x, y)
	if hs.s.showNav {
		t.Fatal("clicking an item should run it")
	}
	hs.press("<Space>h")
	hs.click(150, 30)
	if hs.s.input != inputNone {
		t.Fatal("clicking elsewhere should close the menu")
	}
}

func TestEditItemWithoutParameter(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.s.sendKey('=')
	hs.wantToast("Open a parameter first")
}
