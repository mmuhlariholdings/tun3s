package workbench

import (
	"math"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/edit"
)

// embedded opens the 8×8 embedded-axes table (u16 LE, X*0.1, limits
// 0–6553.5) of the fixture session.
func embedded(t *testing.T) (*harness, *tab) {
	t.Helper()
	hs := newFixtureHarness(t, 120, 40, true)
	hs.press("/embedded<Enter>")
	tb := hs.s.activeTab()
	if tb == nil || tb.ed == nil || tb.p.ID != "xdf:0x3002" {
		t.Fatal("the embedded table should be open")
	}
	return hs, tb
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func (hs *harness) wantToast(sub string) {
	hs.t.Helper()
	if !strings.Contains(hs.s.toast, sub) {
		hs.t.Fatalf("toast %q should contain %q", hs.s.toast, sub)
	}
}

func TestSelection(t *testing.T) {
	hs, tb := embedded(t)
	ed := tb.ed
	want := func(keys string, sel edit.Selection) {
		t.Helper()
		hs.press(keys)
		if got := ed.selection(); got != sel {
			t.Fatalf("after %q the selection is %+v, want %+v", keys, got, sel)
		}
	}
	want("", edit.Single(0, 0))
	want("vjl", edit.Rect(0, 0, 1, 1))
	hs.wantScreen("2×2 selected")
	want("<Esc>", edit.Single(1, 1))
	if hs.s.focus != focusMain {
		t.Fatal("Esc should clear the selection before leaving the table")
	}
	want("V", edit.Rect(1, 0, 1, 7))
	want("v", edit.Single(1, 7))
	want("<C-v>", edit.Rect(0, 7, 7, 7))
	want("<Esc>ga", edit.Rect(0, 0, 7, 7))
	want("<Esc>gg0", edit.Single(0, 7)) // 0 is not a key; the cursor stays
	want("<S-Left><S-Down>", edit.Rect(0, 6, 1, 7))
}

func TestEditPromptUndoRedo(t *testing.T) {
	hs, tb := embedded(t)
	p := tb.p
	before := p.Cur[0][0]
	hs.press("=55")
	hs.wantScreen("Set to", "› 55", "0.0 – 6553.5 hPa")
	if hs.s.statusMode() != "EDIT" {
		t.Fatal("the prompt should show EDIT")
	}
	hs.press("<Enter>")
	if !near(p.Cur[0][0], 55) || hs.s.input != inputNone {
		t.Fatalf("= 55 should set the cell, got %v", p.Cur[0][0])
	}
	hs.wantToast("= 55: 1 cell")
	hs.wantScreen("● unsaved")
	if hs.s.activeTab().p != p {
		t.Fatal("the tab should keep its parameter")
	}

	hs.press("u")
	if !near(p.Cur[0][0], before) {
		t.Fatal("u should undo")
	}
	hs.wantToast("Undid Embedded axes 8x8 = 55")
	hs.wantScreen("saved")
	hs.press("U")
	if !near(p.Cur[0][0], 55) {
		t.Fatal("U should redo")
	}
	hs.press("u<C-r>")
	if !near(p.Cur[0][0], 55) {
		t.Fatal("Ctrl+R should redo")
	}
	hs.press("<C-r>")
	hs.wantToast("Nothing to redo")
	hs.press("uuu")
	hs.wantToast("Nothing to undo")
}

func TestEditOps(t *testing.T) {
	hs, tb := embedded(t)
	p := tb.p
	hs.press("j") // row 1: 10.0 10.1 … 10.7
	for _, c := range []struct {
		keys string
		want float64
	}{
		{"+2.5<Enter>", 12.5},
		{"-0,5<Enter>", 12},
		{"*2<Enter>", 24},
		{"%-50<Enter>", 12},
		{"]", 12.1},
		{"[[", 11.9},
		{"r", 10},
	} {
		hs.press(c.keys)
		if !near(p.Cur[1][0], c.want) {
			t.Fatalf("after %q the cell is %v, want %v (%s)", c.keys, p.Cur[1][0], c.want, hs.s.toast)
		}
	}

	// Interpolate a row: one row selected goes straight along it.
	hs.press("=0<Enter>L=7<Enter>HvLi")
	for c := range 8 {
		if !near(p.Cur[1][c], float64(c)) {
			t.Fatalf("interpolated row: cell %d is %v", c, p.Cur[1][c])
		}
	}
	// A block asks for the direction.
	hs.press("<Esc>Hvjjli")
	hs.wantScreen("along rows")
	hs.press("x")
	if hs.s.input != inputNone {
		t.Fatal("another key should cancel the direction prompt")
	}
	hs.press("ic")
	hs.wantToast("interpolate columns")
	hs.press("<Esc>i")
	hs.wantToast("select a range first")

	// Smooth, copy and paste.
	hs.press("ggvjjllS")
	hs.wantToast("smooth: 9 cells")
	hs.press("<Esc>ggH=1<Enter>l=2<Enter>hvly<Esc>Hjjp")
	hs.wantToast("paste: 2 cells")
	if !near(p.Cur[2][0], 1) || !near(p.Cur[2][1], 2) {
		t.Fatalf("paste should copy 1 2 to row 2, got %v %v", p.Cur[2][0], p.Cur[2][1])
	}
}

func TestEditLimitsAndForce(t *testing.T) {
	hs, tb := embedded(t)
	p := tb.p
	hs.press("=99999<Enter>")
	hs.wantToast("confirm with ! to clamp")
	if hs.s.input != inputPrompt || !near(p.Cur[0][0], 0) {
		t.Fatal("an out-of-range value should leave the prompt open and change nothing")
	}
	hs.press("!<Enter>")
	if !near(p.Cur[0][0], 6553.5) {
		t.Fatalf("! should clamp to the maximum, got %v", p.Cur[0][0])
	}
	hs.wantToast("1 clamped")

	hs.press("=<Enter>")
	hs.wantToast("type a number")
	hs.press("abc<BS><Esc>")
	if hs.s.input != inputNone {
		t.Fatal("Esc should close the prompt")
	}
}

func TestEditRefusals(t *testing.T) {
	hs, _ := embedded(t)
	hs.press(":raw<Enter>=")
	hs.wantToast("turn off Show raw values")
	hs.press(":raw<Enter>p")
	hs.wantToast("Nothing to paste")

	hs.press(":lock<Enter>")
	hs.wantToast("is locked")
	hs.wantScreen("locked")
	hs.press("]")
	hs.wantToast("unlock it first")
	hs.press(":lock<Enter>")
	hs.wantToast("is unlocked")

	hs.press("<Esc><Esc>/non-mono<Enter>=")
	hs.wantToast("is read-only")

	demo := newHarness(t, 120, 40)
	demo.press("<Enter>=")
	demo.wantToast("read-only")
	demo.press("u")
	demo.wantToast("nothing to undo")
	demo.press(":lock<Enter>")
	demo.wantToast("nothing to lock")
	demo.press("<Space>w")
	demo.wantToast("nothing to save")
	demo.press("y")
	demo.wantToast("Copied 1 cell")
}

func TestEditScalarAndFlag(t *testing.T) {
	hs := newFixtureHarness(t, 120, 40, true)
	hs.press("/u16 be<Enter>")
	p := hs.s.activeTab().p
	hs.press("=1400<Enter>")
	if !near(p.CurVal, 1400) {
		t.Fatalf("= should set the scalar, got %v", p.CurVal)
	}
	hs.press("]")
	if !near(p.CurVal, 1400.1) {
		t.Fatalf("] should step by one display unit, got %v", p.CurVal)
	}
	hs.press("r")
	if !near(p.CurVal, 1234.5) {
		t.Fatalf("r should revert to stock, got %v", p.CurVal)
	}
	hs.press("S") // not a scalar key
	if hs.s.toast != "" {
		t.Fatalf("S on a scalar should do nothing, got %q", hs.s.toast)
	}

	hs.press("<Esc><Esc>/mask 0x80<Enter>")
	f := hs.s.activeTab().p
	on := f.CurOn
	hs.press("<Enter>")
	if f.CurOn == on {
		t.Fatal("Enter should toggle the flag")
	}
	hs.press("=")
	if f.CurOn != on {
		t.Fatal("= should toggle the flag back")
	}
	hs.press("r")
	if f.CurOn != f.StockOn {
		t.Fatal("r should revert the flag to stock")
	}
	hs.press("+")
	if hs.s.input != inputNone {
		t.Fatal("+ should not prompt on a flag")
	}
}

func TestEditRefreshesHexAndList(t *testing.T) {
	hs, tb := embedded(t)
	hs.press("<Space>h")
	hx := hs.s.activeTab().hx
	before := hx.rom[tb.p.Start]
	hs.press("{=100<Enter>")
	if hx.rom[tb.p.Start] == before {
		t.Fatal("the hex view should show the edited bytes")
	}
	// Undo every change of the tune: the list and start screen follow.
	hs.press("u<Esc><Esc>/u16 be<Enter>r<Esc><Esc>/mask 0x80<Enter>r<Esc><Esc>/embedded<Enter>gar")
	hs.press("<Esc><Esc><Space>s")
	hs.wantScreen("0 changes from stock")
}

func TestSaveAndQuit(t *testing.T) {
	hs, _ := embedded(t)
	hs.press("q")
	if hs.quits != 1 {
		t.Fatal("q should quit straight away with nothing unsaved")
	}
	hs.press("=1<Enter>q")
	if hs.quits != 1 {
		t.Fatal("q should ask first when there are unsaved changes")
	}
	hs.wantToast("unsaved changes")
	hs.press("j") // anything else disarms
	hs.press("q")
	if hs.quits != 1 {
		t.Fatal("q after another key should ask again")
	}
	hs.press("<Space>w")
	hs.wantToast("Saved to tune.working.bin")
	if len(hs.saved["tune.working.bin"]) == 0 {
		t.Fatalf("Space w should write tune.working.bin, wrote %v", hs.saved)
	}
	hs.wantScreen("saved")
	hs.press("q")
	if hs.quits != 2 {
		t.Fatal("q should quit once saved")
	}
	hs.press("=2<Enter>qq")
	if hs.quits != 3 {
		t.Fatal("q twice should quit without saving")
	}

	// Without a saver, saving explains instead.
	hs.s.be.save = nil
	hs.press("<Space>w")
	hs.wantToast("Not saved")
}

func TestEditRefreshesLinkedAxis(t *testing.T) {
	hs := newFixtureHarness(t, 120, 40, true)
	linked := byID(hs.s.ds, "xdf:0x3006")
	hs.press("/rpm breakpoints<Enter>")
	if tb := hs.s.activeTab(); tb == nil || tb.p.ID != "xdf:0x3005" {
		t.Fatal("the axis table should be open")
	}
	hs.press("=1500<Enter>")
	if got := linked.X.Label(0); got != "1500" {
		t.Fatalf("the linked axis should follow the edit, got %q", got)
	}
}

func TestEditWithoutStock(t *testing.T) {
	hs := newFixtureHarness(t, 120, 40, false)
	hs.press("/embedded<Enter>=5<Enter>")
	p := hs.s.activeTab().p
	if !p.Modified() {
		t.Fatal("without a stock ROM, an edit should show against the ROM as opened")
	}
	hs.press("r")
	hs.wantToast("revert to the ROM as opened")
	if p.Modified() {
		t.Fatal("r should go back to the ROM as opened")
	}
}
