package workbench

import "testing"

func TestSplitView(t *testing.T) {
	hs := newFixtureHarness(t, 120, 40, true)
	hs.press("/embedded<Enter>:split<Enter>")
	hs.wantToast("Open two tabs")
	hs.press("<Esc>/<C-u>gear labels<Enter><Esc>/<C-u>u16 be<Enter>")
	gear, emb, u16 := hs.s.tabs[1], hs.s.tabs[0], hs.s.tabs[2]
	hs.press(":split<Enter>")
	if !hs.s.split || hs.s.activeTab() != u16 || hs.s.splitOther != gear || hs.s.splitRight {
		t.Fatalf("split: %v active %s other %v right %v", hs.s.split, hs.s.activeTab().p.Name, hs.s.splitOther, hs.s.splitRight)
	}
	hs.wantScreen("▦ Gear labels 1x8", "# u16 BE", "Plot")

	// Tab: right half, then the list, then the left half again.
	hs.press("<Tab>")
	if hs.s.activeTab() != gear || !hs.s.splitRight || hs.s.focus != focusMain {
		t.Errorf("Tab to the right half: %s %v", hs.s.activeTab().p.Name, hs.s.splitRight)
	}
	hs.press("<Tab>")
	if hs.s.focus != focusNav {
		t.Error("Tab from the right half goes to the list")
	}
	hs.press("<Tab>")
	if hs.s.activeTab() != u16 || hs.s.splitRight {
		t.Errorf("Tab from the list lands on the left: %s %v", hs.s.activeTab().p.Name, hs.s.splitRight)
	}
	hs.press("<BTab>")
	if hs.s.focus != focusNav {
		t.Error("Shift+Tab from the left half goes to the list")
	}
	hs.press("<BTab>")
	if !hs.s.splitRight || hs.s.activeTab() != gear {
		t.Error("Shift+Tab from the list lands on the right")
	}

	// } changes the focused half and skips the other half's tab.
	hs.press("}")
	if hs.s.activeTab() != emb || hs.s.splitOther != u16 {
		t.Errorf("}: %s other %s", hs.s.activeTab().p.Name, hs.s.splitOther.p.Name)
	}
	// Opening the tab in the other half moves focus there.
	hs.press("<Esc>/<C-u>u16 be<Enter>")
	if hs.s.activeTab() != u16 || hs.s.splitRight {
		t.Errorf("open the other half's tab: %s right %v", hs.s.activeTab().p.Name, hs.s.splitRight)
	}
	// Clicking a half focuses it.
	x, y := hs.find("Embedded axes 8x8 ")
	hs.click(x, y+3)
	if hs.s.activeTab() != emb {
		t.Errorf("click: %s", hs.s.activeTab().p.Name)
	}
	// Closing a tab keeps the split while two tabs are left, then ends it.
	hs.press("x")
	if !hs.s.splitOK() || len(hs.s.tabs) != 2 {
		t.Errorf("two tabs left: split %v", hs.s.split)
	}
	hs.press("x")
	if hs.s.splitOK() {
		t.Error("one tab left should end the split")
	}
	hs.press("<Esc>/<C-u>embedded<Enter>:split<Enter>")
	if !hs.s.split {
		t.Fatal("split with two tabs")
	}
	hs.press(":split<Enter>")
	if hs.s.split {
		t.Error(":split twice should end it")
	}
	hs.wantToast("One tab at a time")

	// Too narrow for two halves: one tab shows.
	hs = newFixtureHarness(t, 80, 24, true)
	hs.press("/embedded<Enter><Esc>/<C-u>u16 be<Enter>:split<Enter>z")
	hs.wantScreen("u16 BE")
}
