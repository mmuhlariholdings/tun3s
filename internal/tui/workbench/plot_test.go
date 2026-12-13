package workbench

import "testing"

func TestTablePlot(t *testing.T) {
	hs := newFixtureHarness(t, 120, 40, true)
	hs.press("/gear labels<Enter>")
	hs.wantScreen("Plot · 10.0 – 80.0   ━ current", "⠁")
	hs.press("P")
	hs.noScreen("━ current")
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

// The range sits in the label column when there is one, so a narrow pane
// never shows it cut short.
func TestPlotRangeLabels(t *testing.T) {
	hs := newFixtureHarness(t, 120, 40, true)
	hs.press("/embedded<Enter>jjP")
	hs.wantScreen("   20.6", "   20.0")
	hs.noScreen("2…", "Plot · 20.0")
}
