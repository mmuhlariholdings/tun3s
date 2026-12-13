package workbench

import "testing"

func TestTablePlot(t *testing.T) {
	hs := newFixtureHarness(t, 120, 40, true)
	hs.press("/gear labels<Enter>")
	hs.wantScreen("Plot   ━ current", "⠁")
	hs.press("P")
	hs.noScreen("Plot   ━ current")
	hs.press("<Esc>/<C-u>embedded<Enter>")
	hs.noScreen("Plot ·")
	hs.press("jjP")
	hs.wantScreen("Plot · rpm 2000", "━ stock")
	// No room: the plot steps aside rather than squeeze the grid.
	if h := hs.s.activeTab().ed.plotHeight(5); h != 0 {
		t.Errorf("plotHeight(5) = %d", h)
	}
	e := newTableEditor(hs.s.activeTab().p)
	if e.plot || e.plotHeight(30) != 0 {
		t.Error("a table with rows starts without a plot")
	}
}
