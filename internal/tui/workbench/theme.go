package workbench

import (
	"math"

	"github.com/gdamore/tcell/v2"
)

// Colours. The background is the terminal's own (ColorDefault).
var (
	colBG       = tcell.ColorDefault
	colText     = tcell.NewRGBColor(0xd9, 0xdd, 0xe3)
	colDim      = tcell.NewRGBColor(0x7d, 0x86, 0x93)
	colAccent   = tcell.NewRGBColor(0xf2, 0xa9, 0x3b)
	colInfo     = tcell.NewRGBColor(0x9d, 0xbc, 0xf0)
	colOK       = tcell.NewRGBColor(0x7f, 0xcf, 0x8f)
	colError    = tcell.NewRGBColor(0xf0, 0x7a, 0x7a)
	colBorder   = tcell.NewRGBColor(0x4a, 0x7f, 0xb5)
	colSelectBG = tcell.NewRGBColor(0x2d, 0x4a, 0x6e)
	colHeaderBG = tcell.NewRGBColor(0x1e, 0x24, 0x2c)
	colBarBG    = tcell.NewRGBColor(0x16, 0x1b, 0x22)
	colPopupBG  = tcell.NewRGBColor(0x1b, 0x21, 0x29)
	colQuiet    = tcell.NewRGBColor(0x3a, 0x42, 0x4e)
	colSelectLo = tcell.NewRGBColor(0x23, 0x2b, 0x36)
	colTabFG    = tcell.NewRGBColor(0x11, 0x11, 0x11)
)

// Colour-tag strings for tview text.
const (
	tagText   = "[#d9dde3]"
	tagDim    = "[#7d8693]"
	tagAccent = "[#f2a93b]"
	tagInfo   = "[#9dbcf0]"
	tagOK     = "[#7fcf8f]"
	tagBad    = "[#f07a6a]"
	tagReset  = "[-]"
)

// thermal is the default heatmap palette (ADR-0009): blue → cyan → green → yellow → red.
var thermal = [][3]float64{{38, 70, 200}, {20, 160, 200}, {40, 175, 90}, {235, 205, 40}, {220, 50, 40}}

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

// heatStyle returns the cell style for position t in 0..1 on the thermal scale,
// with black or white text chosen by luminance.
func heatStyle(t float64) tcell.Style {
	c := lerpStops(thermal, t)
	return tcell.StyleDefault.Background(rgb(c)).Foreground(contrast(c))
}

// deltaStyle colours a change from stock: blue for lower, red for higher,
// neutral for unchanged. t is in -1..1.
func deltaStyle(t float64) tcell.Style {
	if t == 0 {
		return tcell.StyleDefault.Background(tcell.NewRGBColor(0x26, 0x2b, 0x33)).Foreground(colDim)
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

func contrast(c [3]float64) tcell.Color {
	if 0.2126*c[0]+0.7152*c[1]+0.0722*c[2] > 140 {
		return tcell.NewRGBColor(0x11, 0x11, 0x11)
	}
	return tcell.ColorWhite
}
