package edit

import (
	"errors"
	"math"
	"strconv"
	"testing"
)

func grid(rows, cols int, f func(r, c int) float64) [][]float64 {
	g := make([][]float64, rows)
	for r := range g {
		g[r] = make([]float64, cols)
		for c := range g[r] {
			g[r][c] = f(r, c)
		}
	}
	return g
}

// apply writes targets into a copy of g, for checking results as a grid.
func apply(g [][]float64, ts []Target) [][]float64 {
	out := grid(len(g), len(g[0]), func(r, c int) float64 { return g[r][c] })
	for _, t := range ts {
		out[t.Row][t.Col] = t.Value
	}
	return out
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestSelection(t *testing.T) {
	s := Rect(2, 3, 0, 1) // corners in any order
	if s != (Selection{R0: 0, C0: 1, R1: 2, C1: 3}) || s.Rows() != 3 || s.Cols() != 3 || s.Len() != 9 {
		t.Errorf("Rect = %+v", s)
	}
	if !s.Contains(1, 2) || s.Contains(3, 2) || s.Contains(1, 0) {
		t.Error("Contains")
	}
	if c := Single(4, 5).Cells(); len(c) != 1 || c[0] != (Cell{4, 5}) {
		t.Errorf("Single cells = %v", c)
	}
	if got := Rect(0, 0, 1, 1).Cells(); len(got) != 4 || got[1] != (Cell{0, 1}) {
		t.Errorf("Cells order = %v", got)
	}
	if All(3, 4) != Rect(0, 0, 2, 3) {
		t.Error("All")
	}
	if s := Rect(-1, 0, 9, 9).Clip(3, 4); s != Rect(0, 0, 2, 3) {
		t.Errorf("Clip = %+v", s)
	}
}

func TestArithmetic(t *testing.T) {
	g := grid(2, 3, func(r, c int) float64 { return float64(10*r + c) })
	sel := Rect(0, 1, 1, 2)
	cases := []struct {
		name string
		op   Op
		want [][]float64
	}{
		{"set", Set(7), [][]float64{{0, 7, 7}, {10, 7, 7}}},
		{"add", Add(-1), [][]float64{{0, 0, 1}, {10, 10, 11}}},
		{"multiply", Multiply(2), [][]float64{{0, 2, 4}, {10, 22, 24}}},
		{"percent", Percent(50), [][]float64{{0, 1.5, 3}, {10, 16.5, 18}}},
		{"step", Step(2, 0.5), [][]float64{{0, 2, 3}, {10, 12, 13}}},
	}
	for _, c := range cases {
		ts, err := c.op.Apply(g, sel)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(ts) != sel.Len() {
			t.Errorf("%s: %d targets", c.name, len(ts))
		}
		got := apply(g, ts)
		for r := range got {
			for col := range got[r] {
				if !near(got[r][col], c.want[r][col]) {
					t.Fatalf("%s: got %v, want %v", c.name, got, c.want)
				}
			}
		}
		if c.op.String() == "" {
			t.Errorf("%s has no description", c.name)
		}
	}
}

func TestInterpolate(t *testing.T) {
	g := grid(4, 4, func(r, c int) float64 { return 0 })
	g[0][0], g[0][3], g[3][0], g[3][3] = 0, 30, 60, 90
	g[1][0], g[2][0] = 99, 99 // overwritten by the column interpolation

	ts, err := Interpolate(Rows).Apply(g, Rect(0, 0, 3, 0))
	if err != nil {
		t.Fatal(err)
	}
	got := apply(g, ts)
	if got[1][0] != 20 || got[2][0] != 40 || got[0][0] != 0 || got[3][0] != 60 {
		t.Errorf("down the rows: %v", got)
	}

	ts, _ = Interpolate(Cols).Apply(g, Rect(0, 0, 0, 3))
	got = apply(g, ts)
	if got[0][1] != 10 || got[0][2] != 20 {
		t.Errorf("across the columns: %v", got[0])
	}

	ts, _ = Interpolate(Both).Apply(g, Rect(0, 0, 3, 3))
	got = apply(g, ts)
	// Bilinear from the corners: (r, c) = 20r + 10c.
	for r := range 4 {
		for c := range 4 {
			if !near(got[r][c], float64(20*r+10*c)) {
				t.Fatalf("bilinear: %v", got)
			}
		}
	}

	for _, c := range []struct {
		d   Direction
		sel Selection
	}{{Rows, Rect(1, 0, 1, 3)}, {Cols, Rect(0, 1, 3, 1)}, {Both, Rect(0, 0, 0, 3)}} {
		if _, err := Interpolate(c.d).Apply(g, c.sel); !errors.Is(err, ErrSelection) {
			t.Errorf("%v over %+v: %v", c.d, c.sel, err)
		}
	}
	if Rows.String() != "rows" || Cols.String() != "columns" || Both.String() != "rows and columns" {
		t.Error("Direction.String")
	}
}

func TestSmooth(t *testing.T) {
	g := grid(3, 3, func(r, c int) float64 { return 0 })
	g[1][1] = 9
	ts, err := Smooth().Apply(g, All(3, 3))
	if err != nil {
		t.Fatal(err)
	}
	got := apply(g, ts)
	// Every 3×3 neighbourhood (clipped at the edges) holds the 9 once.
	if !near(got[1][1], 1) || !near(got[0][0], 9.0/4) || !near(got[0][1], 9.0/6) {
		t.Errorf("smooth = %v", got)
	}
	// Uses the original values, not ones already smoothed.
	line := [][]float64{{0, 0, 3, 0, 0}}
	ts, _ = Smooth().Apply(line, All(1, 5))
	got = apply(line, ts)
	if !near(got[0][1], 1) || !near(got[0][2], 1) || !near(got[0][3], 1) {
		t.Errorf("1D smooth = %v", got)
	}
}

func TestCopyPasteRevert(t *testing.T) {
	g := grid(3, 3, func(r, c int) float64 { return float64(r*3 + c) })
	clip := Copy(g, Rect(0, 0, 1, 1))
	if len(clip) != 2 || clip[1][1] != 4 {
		t.Fatalf("clip = %v", clip)
	}
	// Pasting at the bottom-right corner clips what doesn't fit.
	ts, err := Paste(clip).Apply(g, Single(2, 2))
	if err != nil || len(ts) != 1 || ts[0] != (Target{Cell{2, 2}, 0}) {
		t.Errorf("paste at the corner = %v, %v", ts, err)
	}
	ts, _ = Paste(clip).Apply(g, Single(1, 1))
	if got := apply(g, ts); got[2][2] != 4 || got[1][1] != 0 {
		t.Errorf("paste = %v", got)
	}
	if _, err := Paste(nil).Apply(g, Single(0, 0)); !errors.Is(err, ErrSelection) {
		t.Errorf("empty clipboard: %v", err)
	}

	stock := grid(3, 3, func(r, c int) float64 { return -1 })
	ts, err = Revert(stock).Apply(g, Rect(0, 0, 0, 2))
	if err != nil || len(ts) != 3 || ts[2].Value != -1 {
		t.Errorf("revert = %v, %v", ts, err)
	}
	if _, err := Revert(stock[:1]).Apply(g, All(3, 3)); !errors.Is(err, ErrSelection) {
		t.Errorf("revert with a short stock grid: %v", err)
	}

	tsv := FormatTSV(clip, func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) })
	if tsv != "0.0\t1.0\n3.0\t4.0\n" {
		t.Errorf("TSV = %q", tsv)
	}
	back, err := ParseTSV(" 1\t2,5\n3 \t-4\n\n")
	if err != nil || len(back) != 2 || back[0][1] != 2.5 || back[1][1] != -4 {
		t.Errorf("ParseTSV = %v, %v", back, err)
	}
	for _, bad := range []string{"", "1\tx", "1\t2\n3"} {
		if _, err := ParseTSV(bad); err == nil {
			t.Errorf("ParseTSV(%q) parsed", bad)
		}
	}
}

func TestSelectionOutsideGrid(t *testing.T) {
	g := grid(2, 2, func(r, c int) float64 { return 1 })
	if _, err := Set(1).Apply(g, Rect(0, 0, 2, 2)); !errors.Is(err, ErrSelection) {
		t.Errorf("selection past the grid: %v", err)
	}
	if _, err := Set(1).Apply(nil, Single(0, 0)); !errors.Is(err, ErrSelection) {
		t.Errorf("empty grid: %v", err)
	}
}

func TestValues(t *testing.T) {
	g := [][]float64{{1, 2, 3}, {4, 5, 6}}
	op := Values("accept p1", []Target{{Cell{0, 1}, 20}, {Cell{1, 2}, 60}, {Cell{1, 0}, 40}})
	if op.String() != "accept p1" {
		t.Errorf("name %q", op.String())
	}
	// Only the targets inside the selection.
	got, err := op.Apply(g, Rect(0, 1, 1, 2))
	if err != nil || len(got) != 2 || got[0].Value != 20 || got[1].Value != 60 {
		t.Errorf("apply: %v %v", got, err)
	}
	if _, err := Values("x", []Target{{Cell{5, 5}, 1}}).Apply(g, All(2, 3)); err == nil {
		t.Error("a target outside the grid")
	}
	if _, err := op.Apply(g, Rect(0, 0, 4, 4)); err == nil {
		t.Error("a selection outside the grid")
	}
}
