package braille

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestCanvas(t *testing.T) {
	c := New(2, 1)
	c.Set(0, 0, tcell.ColorRed)
	c.Set(3, 3, tcell.ColorBlue)
	c.Set(-1, 0, tcell.ColorRed) // outside: ignored
	c.Set(4, 0, tcell.ColorRed)
	if c.bits[0] != 0x01 || c.bits[1] != 0x80 || c.col[1] != tcell.ColorBlue {
		t.Fatalf("bits %x cols %v", c.bits, c.col)
	}
	l := New(3, 1)
	l.Line(5, 0, 0, 3, tcell.ColorGreen) // right to left, rising
	for x := 0; x <= 5; x++ {
		lit := false
		for y := range 4 {
			if l.bits[x/2]&dotBits[y][x%2] != 0 {
				lit = true
			}
		}
		if !lit {
			t.Errorf("column %d has no dot", x)
		}
	}
	v := New(1, 2)
	v.Line(1, 7, 1, 0, tcell.ColorGreen)
	if v.bits[0] != 0x08|0x10|0x20|0x80 || v.bits[1] != v.bits[0] {
		t.Errorf("vertical line: %x", v.bits)
	}

	s := tcell.NewSimulationScreen("")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	s.SetSize(4, 2)
	c.Draw(s, 1, 1, tcell.ColorDefault)
	if r, _, _ := s.Get(1, 1); r != "\u2801" {
		t.Errorf("drawn %q", r)
	}
	if r, _, _ := s.Get(0, 0); r != " " {
		t.Errorf("drew outside: %q", r)
	}
	if c.Cell(1, 0) != 0x80 || c.Cell(5, 0) != 0 {
		t.Error("Cell")
	}
	if New(-1, 2).W != 0 {
		t.Error("negative width")
	}
}
