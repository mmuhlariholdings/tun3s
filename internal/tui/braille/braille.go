// Package braille draws line plots with Unicode braille characters: each
// terminal cell holds 2×4 dots (ADR-0009). The log viewer and the table
// plot share it.
package braille

import "github.com/gdamore/tcell/v2"

// Canvas is a grid of braille cells. A w×h cell canvas is 2w×4h dots. A
// cell has one colour: the last one drawn into it.
type Canvas struct {
	W, H int
	bits []uint8
	col  []tcell.Color
}

// New makes a w×h cell canvas.
func New(w, h int) *Canvas {
	w, h = max(0, w), max(0, h)
	return &Canvas{W: w, H: h, bits: make([]uint8, w*h), col: make([]tcell.Color, w*h)}
}

// dot bit for pixel (x%2, y%4) in a braille cell (Unicode U+2800 block).
var dotBits = [4][2]uint8{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

// Set turns on the dot at px, py; dots outside the canvas are ignored.
func (c *Canvas) Set(px, py int, col tcell.Color) {
	if px < 0 || py < 0 || px >= c.W*2 || py >= c.H*4 {
		return
	}
	i := (py/4)*c.W + px/2
	c.bits[i] |= dotBits[py%4][px%2]
	c.col[i] = col
}

// VLine sets dots y0..y1 (inclusive, any order) in column px.
func (c *Canvas) VLine(px, y0, y1 int, col tcell.Color) {
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	for y := y0; y <= y1; y++ {
		c.Set(px, y, col)
	}
}

// Line joins two dots with no gaps: one column at a time, a vertical run
// to the next column's height.
func (c *Canvas) Line(x0, y0, x1, y1 int, col tcell.Color) {
	if x0 > x1 {
		x0, y0, x1, y1 = x1, y1, x0, y0
	}
	if x0 == x1 {
		c.VLine(x0, y0, y1, col)
		return
	}
	prev := y0
	for x := x0; x <= x1; x++ {
		y := y0 + (y1-y0)*(x-x0)/(x1-x0)
		c.VLine(x, prev, y, col)
		prev = y
	}
}

// Draw puts the canvas on screen at x, y. Empty cells are left alone, so
// the caller's background shows through.
func (c *Canvas) Draw(screen tcell.Screen, x, y int, bg tcell.Color) {
	for cy := range c.H {
		for cx := range c.W {
			i := cy*c.W + cx
			if c.bits[i] == 0 {
				continue
			}
			screen.SetContent(x+cx, y+cy, rune(0x2800+int(c.bits[i])), nil,
				tcell.StyleDefault.Foreground(c.col[i]).Background(bg))
		}
	}
}

// Cell returns the dots set in cell cx, cy, as the low byte of its braille
// character (0 for none).
func (c *Canvas) Cell(cx, cy int) uint8 {
	if cx < 0 || cy < 0 || cx >= c.W || cy >= c.H {
		return 0
	}
	return c.bits[cy*c.W+cx]
}
