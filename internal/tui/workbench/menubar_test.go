package workbench

import "testing"

func TestMenuBarKeys(t *testing.T) {
	hs := newHarness(t, 160, 40)
	hs.wantScreen("File", "Edit", "View", "Table", "Log", "Learn", "Help")
	hs.noScreen("≡ Menu")
	hs.press("<F10>")
	hs.wantScreen("Open a file", "Ctrl+O", "New workspace", "Quit")
	hs.press("<Right>")
	hs.wantScreen("Undo", "Set the selected values")
	hs.press("<Left><Left>")
	hs.wantScreen("Keys and help")
	hs.press("<Esc>")
	if hs.s.input != inputNone {
		t.Fatal("Esc should close the menu")
	}

	// Alt+letter opens a menu; Enter runs the item.
	hs.press("<A-v>")
	if hs.s.mb == nil || menus[hs.s.mb.menu].name != "View" {
		t.Fatal("Alt+v should open View")
	}
	for hs.s.mb.items[hs.s.mb.sel].title != "Toggle the inspector" {
		hs.press("<Down>")
	}
	hs.press("<Enter>")
	if hs.s.showInspector || hs.s.input != inputNone {
		t.Fatal("the menu item should run and close the menu")
	}

	// Edit items act on the open table, as their keys would.
	hs.press("<Enter><A-e>")
	for hs.s.mb.items[hs.s.mb.sel].title != "Set the selected values" {
		hs.press("<Down>")
	}
	hs.press("<Enter>")
	hs.wantToast("read-only") // the demo
	hs = newFixtureHarness(t, 160, 40, true)
	hs.press("/u16 BE scaled<Enter><A-e>")
	for hs.s.mb.items[hs.s.mb.sel].title != "Set the selected values" {
		hs.press("<Down>")
	}
	hs.press("<Enter>")
	hs.wantScreen("Set to")

	// Missions need the training car, which this host doesn't offer.
	hs.press("<Esc><Esc><A-l><Down><Down><Enter>")
	hs.wantToast("training car")
}

func TestMenuBarNarrowAndMouse(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.wantScreen("≡ Menu")
	x, y := hs.find("≡ Menu")
	hs.click(x, y)
	hs.wantScreen("◂ File ▸", "Open a file")
	hs.press("<Right>")
	hs.wantScreen("◂ Edit ▸")
	hs.click(x, y)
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
	hs.press("<A-h>")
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
