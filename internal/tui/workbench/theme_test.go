package workbench

import (
	"math"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/mmuhlariholdings/tun3s/internal/tui/logview"
)

// contrastRatio is the WCAG contrast ratio of two colours (1 to 21).
func contrastRatio(a, b tcell.Color) float64 {
	lum := func(c tcell.Color) float64 {
		r, g, bl := c.RGB()
		lin := func(v int32) float64 {
			s := float64(v) / 255
			if s <= 0.03928 {
				return s / 12.92
			}
			return math.Pow((s+0.055)/1.055, 2.4)
		}
		return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(bl)
	}
	la, lb := lum(a), lum(b)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

// Each theme paints its own background, so its text reads the same on a
// dark or a light terminal.
func TestThemesPaintTheirBackground(t *testing.T) {
	resetTheme(t)
	for _, name := range themeNames {
		applyTheme(name, "thermal")
		if colBG == tcell.ColorDefault {
			t.Errorf("%s: background is the terminal's", name)
			continue
		}
		for _, c := range []struct {
			what string
			col  tcell.Color
			min  float64
		}{
			{"text", colText, 7},
			{"dim", colDim, 4.5},
			{"accent", colAccent, 4.5},
			{"info", colInfo, 4.5},
			{"border", colBorder, 3},
			{"text on bars", colText, 7},
		} {
			bg := colBG
			if c.what == "text on bars" {
				bg = colBarBG
			}
			if r := contrastRatio(c.col, bg); r < c.min {
				t.Errorf("%s: %s contrast %.1f, want ≥ %.1f", name, c.what, r, c.min)
			}
		}
		for i, ch := range logview.Palette {
			if r := contrastRatio(ch, colBG); r < 3 {
				t.Errorf("%s: log channel %d contrast %.1f, want ≥ 3", name, i, r)
			}
		}
	}
}

// The heatmap only colours tables, so the picker says so when none shows.
func TestThemePickerSaysWhereHeatmapsShow(t *testing.T) {
	resetTheme(t)
	hs := newHarness(t, 120, 40)
	hs.press("<Space>vm")
	hs.wantScreen("Heatmaps colour tables")
	hs.press("<Esc>/boost<Enter><Space>vm")
	hs.noScreen("Heatmaps colour tables")
}

// No cell is left on the terminal's background, whatever the theme.
func TestThemeCoversTheScreen(t *testing.T) {
	resetTheme(t)
	for _, name := range themeNames {
		applyTheme(name, "viridis")
		hs := newFixtureHarness(t, 120, 40, true)
		hs.press("/embedded<Enter>P<Space>")
		wantCovered(t, hs, name+" table")
		lv := newHarness(t, 120, 40)
		lv.press("<Space>fl") // the log viewer, with its own drawing code
		lv.wantScreen("LOG")
		wantCovered(t, lv, name+" log viewer")
	}
}

func wantCovered(t *testing.T, hs *harness, what string) {
	t.Helper()
	hs.screen() // draws
	cells, w, _ := hs.sim.GetContents()
	for i, c := range cells {
		if _, bg, _ := c.Style.Decompose(); bg == tcell.ColorDefault {
			t.Errorf("%s: cell (%d,%d) %q is on the terminal's background", what, i%w, i/w, string(c.Runes))
			return
		}
	}
}

// Each row of the theme picker shows its own heatmap, not the current one.
func TestThemePickerSwatches(t *testing.T) {
	resetTheme(t)
	hs := newHarness(t, 120, 40)
	hs.press("<Space>vm")
	x, y := hs.find("› dark   · thermal")
	hs.screen()
	cells, w, _ := hs.sim.GetContents()
	// The swatch ends 3 cells before the dialog's right border; take its
	// middle cell on each row.
	swatch := func(row int) (rune, tcell.Color) {
		for cx := x; cx < w; cx++ {
			if c := cells[(y+row)*w+cx]; len(c.Runes) > 0 && c.Runes[0] == '│' {
				mid := cells[(y+row)*w+cx-8]
				_, bg, _ := mid.Style.Decompose()
				return mid.Runes[0], bg
			}
		}
		t.Fatalf("no dialog border on row %d", row)
		return 0, 0
	}
	_, thermal := swatch(0)
	_, viridis := swatch(1)
	mono, _ := swatch(2)
	if thermal == viridis {
		t.Errorf("thermal and viridis rows show the same colour %v", thermal)
	}
	if mono == ' ' {
		t.Error("the mono row should show shades, not colour")
	}
}
