package workbench

import (
	"strings"
	"testing"
)

// manyChanges changes every parameter so the start screen lists more changes
// than fit on an 80×24 screen.
func manyChanges(hs *harness) {
	for _, p := range hs.s.ds.Params {
		switch p.Kind {
		case KindScalar:
			p.CurVal = p.StockVal + 1
		case KindTable:
			p.Cur[0][0] = p.Stock[0][0] + 1
		case KindFlag:
			p.CurOn = !p.StockOn
		}
	}
	hs.s.welcome = newWelcome(hs.s.ds)
}

// TestWelcomeScrolls keeps the selected change on screen when the list is
// longer than the pane.
func TestWelcomeScrolls(t *testing.T) {
	hs := newHarness(t, 80, 24)
	manyChanges(hs)
	hs.press("<Tab>") // focus the start screen
	n := len(hs.s.welcome.changes)
	if n < 20 {
		t.Fatalf("want more changes than rows, got %d", n)
	}
	visible := func() {
		t.Helper()
		name := []rune(hs.s.welcome.selected().Name)
		name = name[:min(len(name), 12)] // long names are cut short
		if !strings.Contains(hs.screen(), string(name)) {
			t.Fatalf("selected %q (%d of %d) is off screen:\n%s", name, hs.s.welcome.sel+1, n, hs.screen())
		}
	}
	for range n - 1 {
		hs.press("j")
		visible()
	}
	if hs.s.welcome.sel != n-1 {
		t.Fatalf("j: sel = %d, want %d", hs.s.welcome.sel, n-1)
	}
	hs.wantScreen("showing")
	for range n - 1 {
		hs.press("k")
		visible()
	}
	hs.press("<End>")
	if hs.s.welcome.sel != n-1 {
		t.Fatalf("End: sel = %d, want %d", hs.s.welcome.sel, n-1)
	}
	visible()
	hs.press("<Home>")
	if hs.s.welcome.sel != 0 {
		t.Fatalf("Home: sel = %d", hs.s.welcome.sel)
	}
	hs.press("<PgDn>")
	if hs.s.welcome.sel == 0 {
		t.Fatal("PgDn did not move")
	}
	visible()
	hs.press("<PgUp>")
	if hs.s.welcome.sel != 0 {
		t.Fatalf("PgUp: sel = %d", hs.s.welcome.sel)
	}
}

// TestWelcomeClickScrolled maps a click to the row drawn there, not to the
// row's position from the top of the list.
func TestWelcomeClickScrolled(t *testing.T) {
	hs := newHarness(t, 80, 24)
	manyChanges(hs)
	hs.press("<Tab><End>")
	hs.screen()
	w := hs.s.welcome
	want := w.changes[w.off]
	if got := w.click(w.rowsRect.x+2, w.rowsRect.y); got != want {
		t.Fatalf("click on first visible row opened %v, want %q", got, want.Name)
	}
}
