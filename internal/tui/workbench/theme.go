package workbench

import (
	"fmt"
	"math"

	"github.com/gdamore/tcell/v2"

	"github.com/mmuhlariholdings/tun3s/internal/tui/logview"
)

// Colours of the current theme (applyTheme). Each theme paints its own
// background: on the terminal's own, a light theme's text vanished on a dark
// terminal and a dark theme's on a light one.
var (
	colBG                                                tcell.Color
	colText, colDim, colAccent, colInfo, colOK, colError tcell.Color
	colBorder, colSelectBG, colHeaderBG, colBarBG        tcell.Color
	colPopupBG, colQuiet, colSelectLo, colTabFG          tcell.Color
	colCursorFG, colCursorBG, colDeltaZero               tcell.Color
	colAI                                                tcell.Color // proposed cells (ADR-0024)
)

// Colour-tag strings for tview text, set with the theme.
var tagText, tagDim, tagAccent, tagInfo string

type theme struct {
	channels                                                                                                                                    []int32 // log channel colours
	bg, text, dim, accent, info, ok, err, border, selectBG, headerBG, barBG, popupBG, quiet, selectLo, tabFG, cursorFG, cursorBG, deltaZero, ai int32
}

// themes are the workbench colours. Dark is the default.
var themes = map[string]theme{
	"dark": {
		channels: []int32{0xf2a93b, 0x6cb6ff, 0x7fcf8f, 0xe58ac9, 0x56d4dd, 0xf0776a, 0xb392f0, 0xe3d26f},
		bg:       0x0d1117, text: 0xd9dde3, dim: 0x7d8693, accent: 0xf2a93b, info: 0x9dbcf0, ok: 0x7fcf8f, err: 0xf07a7a,
		border: 0x4a7fb5, selectBG: 0x2d4a6e, headerBG: 0x1e242c, barBG: 0x161b22, popupBG: 0x1b2129,
		quiet: 0x3a424e, selectLo: 0x232b36, tabFG: 0x111111, cursorFG: 0x000000, cursorBG: 0xffffff, deltaZero: 0x262b33, ai: 0xc792ea,
	},
	"light": {
		channels: []int32{0xa04f00, 0x0b5cad, 0x1a7f37, 0xa8327a, 0x0a7480, 0xc22a2a, 0x6639ba, 0x7d6608},
		bg:       0xffffff, text: 0x1f2328, dim: 0x5f6873, accent: 0xa04f00, info: 0x0b5cad, ok: 0x1a7f37, err: 0xc22a2a,
		border: 0x3b6ea8, selectBG: 0xc8dcf3, headerBG: 0xe6eaef, barBG: 0xeef1f4, popupBG: 0xf6f8fa,
		quiet: 0xc3c9d1, selectLo: 0xdde3ea, tabFG: 0xffffff, cursorFG: 0xffffff, cursorBG: 0x111111, deltaZero: 0xe3e7ec, ai: 0x8250df,
	},
}

// Heatmap palettes (ADR-0009): thermal (default) runs blue → cyan → green →
// yellow → red; viridis is colour-blind-safe; mono draws no background and
// shows the value band by dim, plain or bold text.
var heatmaps = map[string][][3]float64{
	"thermal": {{38, 70, 200}, {20, 160, 200}, {40, 175, 90}, {235, 205, 40}, {220, 50, 40}},
	"viridis": {{68, 1, 84}, {59, 82, 139}, {33, 145, 140}, {94, 201, 98}, {253, 231, 37}},
	"mono":    nil,
}

// The current theme and heatmap.
var (
	themeName, heatName = "dark", "thermal"
	heat                [][3]float64
)

// themeNames and heatNames list the choices, in the order Space v m shows them.
var (
	themeNames = []string{"dark", "light"}
	heatNames  = []string{"thermal", "viridis", "mono"}
)

func init() { applyTheme("dark", "thermal") }

// applyTheme switches the colours. Unknown names keep the defaults; check
// them first with checkUI.
func applyTheme(name, heatmap string) {
	th, ok := themes[name]
	if !ok {
		name, th = "dark", themes["dark"]
	}
	if _, ok := heatmaps[heatmap]; !ok {
		heatmap = "thermal"
	}
	themeName, heatName, heat = name, heatmap, heatmaps[heatmap]
	c := tcell.NewHexColor
	colBG = c(th.bg)
	colText, colDim, colAccent, colInfo, colOK, colError = c(th.text), c(th.dim), c(th.accent), c(th.info), c(th.ok), c(th.err)
	colBorder, colSelectBG, colHeaderBG, colBarBG = c(th.border), c(th.selectBG), c(th.headerBG), c(th.barBG)
	colPopupBG, colQuiet, colSelectLo, colTabFG = c(th.popupBG), c(th.quiet), c(th.selectLo), c(th.tabFG)
	colCursorFG, colCursorBG, colDeltaZero = c(th.cursorFG), c(th.cursorBG), c(th.deltaZero)
	colAI = c(th.ai)
	chans := make([]tcell.Color, len(th.channels))
	for i, v := range th.channels {
		chans[i] = c(v)
	}
	logview.SetColors(logview.Colors{
		BG: colBG, Text: colText, Dim: colDim, Quiet: colQuiet, Accent: colAccent, Info: colInfo, Border: colBorder,
		SelectLo: colSelectLo, SelectBG: colSelectBG, PopupBG: colPopupBG, TabFG: colTabFG, Channels: chans,
	})
	tag := func(v int32) string { return fmt.Sprintf("[#%06x]", v) }
	tagText, tagDim, tagAccent, tagInfo = tag(th.text), tag(th.dim), tag(th.accent), tag(th.info)
}

func monoHeat() bool { return heat == nil }

func lerpStops(stops [][3]float64, t float64) [3]float64 {
	t = math.Max(0, math.Min(1, t)) * float64(len(stops)-1)
	i := int(t)
	if i >= len(stops)-1 {
		i = len(stops) - 2
	}
	f := t - float64(i)
	var out [3]float64
	for k := range out {
		out[k] = stops[i][k] + (stops[i+1][k]-stops[i][k])*f
	}
	return out
}

func rgb(c [3]float64) tcell.Color {
	return tcell.NewRGBColor(int32(c[0]), int32(c[1]), int32(c[2]))
}

// heatStyle returns the cell style for position t in 0..1 on the heatmap,
// with black or white text chosen by luminance.
func heatStyle(t float64) tcell.Style {
	if monoHeat() {
		switch {
		case t < 1.0/3:
			return fg(colDim)
		case t < 2.0/3:
			return fg(colText)
		default:
			return fg(colText).Bold(true)
		}
	}
	c := lerpStops(heat, t)
	return tcell.StyleDefault.Background(rgb(c)).Foreground(contrast(c))
}

// swatchCell is one cell of a sample of the named heatmap at position t, on
// background bg: a coloured space, or for mono a shade character.
func swatchCell(name string, t float64, bg tcell.Color) (rune, tcell.Style) {
	stops := heatmaps[name]
	if stops == nil {
		shades := []rune("░▒▓█")
		return shades[min(len(shades)-1, int(math.Max(0, t)*float64(len(shades))))], fgbg(colText, bg)
	}
	c := lerpStops(stops, t)
	return ' ', tcell.StyleDefault.Background(rgb(c))
}

// deltaStyle colours a change from stock: blue for lower, red for higher,
// neutral for unchanged. t is in -1..1. In mono, changes are bold.
func deltaStyle(t float64) tcell.Style {
	if t == 0 {
		if monoHeat() {
			return fg(colDim)
		}
		return tcell.StyleDefault.Background(colDeltaZero).Foreground(colDim)
	}
	if monoHeat() {
		return fg(colText).Bold(true)
	}
	neutral := [3]float64{60, 66, 76}
	end := [3]float64{220, 60, 45}
	if t < 0 {
		end = [3]float64{45, 95, 215}
		t = -t
	}
	t = 0.35 + 0.65*math.Min(1, t)
	var c [3]float64
	for k := range c {
		c[k] = neutral[k] + (end[k]-neutral[k])*t
	}
	return tcell.StyleDefault.Background(rgb(c)).Foreground(contrast(c))
}

// scaleCell is one cell of a colour scale bar at position t: a coloured
// space, or in mono a shade character.
func scaleCell(t float64, style func(float64) tcell.Style) (rune, tcell.Style) {
	if monoHeat() {
		shades := []rune("░▒▓█")
		return shades[min(len(shades)-1, int(math.Max(0, t)*float64(len(shades))))], fg(colText)
	}
	return ' ', style(t)
}

func contrast(c [3]float64) tcell.Color {
	if 0.2126*c[0]+0.7152*c[1]+0.0722*c[2] > 140 {
		return tcell.NewRGBColor(0x11, 0x11, 0x11)
	}
	return tcell.ColorWhite
}
