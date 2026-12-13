package logview

import (
	"github.com/gdamore/tcell/v2"
)

// canvas is a grid of braille cells. Each cell holds 2×4 dots, so a w×h cell
// canvas is 2w×4h pixels. A cell has one colour: the last one drawn into it.
type canvas struct {
	w, h int
	bits []uint8
	col  []tcell.Color
}

func newCanvas(w, h int) *canvas {
	return &canvas{w: w, h: h, bits: make([]uint8, w*h), col: make([]tcell.Color, w*h)}
}

// dot bit for pixel (x%2, y%4) in a braille cell (Unicode U+2800 block).
var dotBits = [4][2]uint8{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

func (c *canvas) set(px, py int, col tcell.Color) {
	if px < 0 || py < 0 || px >= c.w*2 || py >= c.h*4 {
		return
	}
	i := (py/4)*c.w + px/2
	c.bits[i] |= dotBits[py%4][px%2]
	c.col[i] = col
}

// vline sets pixels y0..y1 (inclusive, any order) in column px.
func (c *canvas) vline(px, y0, y1 int, col tcell.Color) {
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	for y := y0; y <= y1; y++ {
		c.set(px, y, col)
	}
}

// draw puts the canvas on screen at x, y. Empty cells are left alone, so the
// caller's background shows through.
func (c *canvas) draw(screen tcell.Screen, x, y int, bg tcell.Color) {
	for cy := range c.h {
		for cx := range c.w {
			i := cy*c.w + cx
			if c.bits[i] == 0 {
				continue
			}
			screen.SetContent(x+cx, y+cy, rune(0x2800+int(c.bits[i])), nil,
				tcell.StyleDefault.Foreground(c.col[i]).Background(bg))
		}
	}
}
