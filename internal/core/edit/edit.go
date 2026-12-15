// Package edit computes the values an edit operation (FR-UI-5) gives to a
// selection of cells. It works on engineering values and changes nothing:
// the app layer converts the targets to raw values and records the patch.
package edit

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrSelection means the selection doesn't fit the operation or the grid.
var ErrSelection = errors.New("selection")

// Cell is a position in a grid.
type Cell struct{ Row, Col int }

// Selection is a rectangle of cells, corners inclusive, with R0 ≤ R1 and C0 ≤ C1.
type Selection struct{ R0, C0, R1, C1 int }

// Rect is the selection between two corners given in any order.
func Rect(r0, c0, r1, c1 int) Selection {
	return Selection{min(r0, r1), min(c0, c1), max(r0, r1), max(c0, c1)}
}

// Single is one cell.
func Single(r, c int) Selection { return Selection{r, c, r, c} }

// All is every cell of a rows×cols grid.
func All(rows, cols int) Selection { return Selection{0, 0, rows - 1, cols - 1} }

// Rows is the number of rows selected.
func (s Selection) Rows() int { return s.R1 - s.R0 + 1 }

// Cols is the number of columns selected.
func (s Selection) Cols() int { return s.C1 - s.C0 + 1 }

// Len is the number of cells selected.
func (s Selection) Len() int { return s.Rows() * s.Cols() }

// Contains reports whether (r, c) is selected.
func (s Selection) Contains(r, c int) bool { return r >= s.R0 && r <= s.R1 && c >= s.C0 && c <= s.C1 }

// Clip limits the selection to a rows×cols grid.
func (s Selection) Clip(rows, cols int) Selection {
	return Selection{max(0, s.R0), max(0, s.C0), min(rows-1, s.R1), min(cols-1, s.C1)}
}

// Cells lists the selected cells row by row.
func (s Selection) Cells() []Cell {
	out := make([]Cell, 0, s.Len())
	for r := s.R0; r <= s.R1; r++ {
		for c := s.C0; c <= s.C1; c++ {
			out = append(out, Cell{r, c})
		}
	}
	return out
}

func (s Selection) fits(g [][]float64) error {
	if len(g) == 0 || len(g[0]) == 0 {
		return fmt.Errorf("%w: the grid is empty", ErrSelection)
	}
	if s.R0 < 0 || s.C0 < 0 || s.R1 >= len(g) || s.C1 >= len(g[0]) {
		return fmt.Errorf("%w: %d,%d–%d,%d is outside the %d×%d grid", ErrSelection, s.R0, s.C0, s.R1, s.C1, len(g), len(g[0]))
	}
	return nil
}

// Target is the value an operation gives a cell.
type Target struct {
	Cell
	Value float64
}

// Op is an edit operation.
type Op interface {
	// Apply returns the new value of each cell it changes, from the grid's
	// current values. It doesn't change the grid.
	Apply(g [][]float64, s Selection) ([]Target, error)
	// String describes the operation for the undo history: "×1.03".
	String() string
}

// cellwise applies f to every selected cell.
type cellwise struct {
	desc string
	f    func(v float64) float64
}

func (o cellwise) String() string { return o.desc }

func (o cellwise) Apply(g [][]float64, s Selection) ([]Target, error) {
	if err := s.fits(g); err != nil {
		return nil, err
	}
	out := make([]Target, 0, s.Len())
	for _, c := range s.Cells() {
		out = append(out, Target{c, o.f(g[c.Row][c.Col])})
	}
	return out, nil
}

func num(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

// Set gives every cell the value v.
func Set(v float64) Op { return cellwise{"= " + num(v), func(float64) float64 { return v }} }

// Add adds d to every cell.
func Add(d float64) Op {
	desc := "+" + num(d)
	if d < 0 {
		desc = num(d)
	}
	return cellwise{desc, func(v float64) float64 { return v + d }}
}

// Multiply multiplies every cell by f.
func Multiply(f float64) Op { return cellwise{"×" + num(f), func(v float64) float64 { return v * f }} }

// Percent changes every cell by p percent.
func Percent(p float64) Op {
	desc := "+" + num(p) + "%"
	if p < 0 {
		desc = num(p) + "%"
	}
	return cellwise{desc, func(v float64) float64 { return v * (1 + p/100) }}
}

// Step adds n steps of size step: ] and [ (FR-UI-5).
func Step(n int, step float64) Op {
	return cellwise{fmt.Sprintf("step %+d", n), func(v float64) float64 { return v + float64(n)*step }}
}

// Direction is what Interpolate interpolates across.
type Direction int

// Interpolation directions.
const (
	Rows Direction = iota // down each column, between the first and last selected rows
	Cols                  // along each row, between the first and last selected columns
	Both                  // bilinear, from the selection's four corners
)

func (d Direction) String() string {
	switch d {
	case Rows:
		return "rows"
	case Cols:
		return "columns"
	default:
		return "rows and columns"
	}
}

type interpolate struct{ d Direction }

// Interpolate fills the selection linearly from its edges.
func Interpolate(d Direction) Op { return interpolate{d} }

func (o interpolate) String() string { return "interpolate " + o.d.String() }

func lerp(a, b float64, i, n int) float64 { return a + (b-a)*float64(i)/float64(n) }

func (o interpolate) Apply(g [][]float64, s Selection) ([]Target, error) {
	if err := s.fits(g); err != nil {
		return nil, err
	}
	if (o.d != Cols && s.Rows() < 2) || (o.d != Rows && s.Cols() < 2) {
		return nil, fmt.Errorf("%w: interpolating %s needs at least two of them selected", ErrSelection, o.d)
	}
	out := make([]Target, 0, s.Len())
	nr, nc := s.R1-s.R0, s.C1-s.C0
	for _, c := range s.Cells() {
		i, j := c.Row-s.R0, c.Col-s.C0
		var v float64
		switch o.d {
		case Rows:
			v = lerp(g[s.R0][c.Col], g[s.R1][c.Col], i, nr)
		case Cols:
			v = lerp(g[c.Row][s.C0], g[c.Row][s.C1], j, nc)
		default:
			top := lerp(g[s.R0][s.C0], g[s.R0][s.C1], j, nc)
			bottom := lerp(g[s.R1][s.C0], g[s.R1][s.C1], j, nc)
			v = lerp(top, bottom, i, nr)
		}
		out = append(out, Target{c, v})
	}
	return out, nil
}

type smooth struct{}

// Smooth replaces each selected cell with the mean of its 3×3
// neighbourhood in the whole grid, clipped at the edges.
func Smooth() Op { return smooth{} }

func (smooth) String() string { return "smooth" }

func (smooth) Apply(g [][]float64, s Selection) ([]Target, error) {
	if err := s.fits(g); err != nil {
		return nil, err
	}
	out := make([]Target, 0, s.Len())
	for _, c := range s.Cells() {
		sum, n := 0.0, 0
		for r := max(0, c.Row-1); r <= min(len(g)-1, c.Row+1); r++ {
			for k := max(0, c.Col-1); k <= min(len(g[0])-1, c.Col+1); k++ {
				sum += g[r][k]
				n++
			}
		}
		out = append(out, Target{c, sum / float64(n)})
	}
	return out, nil
}

type paste struct{ clip [][]float64 }

// Paste writes a copied block with its top-left at the selection's
// top-left; what falls outside the grid is dropped.
func Paste(clip [][]float64) Op { return paste{clip} }

func (o paste) String() string { return "paste" }

func (o paste) Apply(g [][]float64, s Selection) ([]Target, error) {
	if len(o.clip) == 0 || len(o.clip[0]) == 0 {
		return nil, fmt.Errorf("%w: nothing has been copied", ErrSelection)
	}
	if err := Single(s.R0, s.C0).fits(g); err != nil {
		return nil, err
	}
	var out []Target
	for i, row := range o.clip {
		for j, v := range row {
			r, c := s.R0+i, s.C0+j
			if r < len(g) && c < len(g[0]) {
				out = append(out, Target{Cell{r, c}, v})
			}
		}
	}
	return out, nil
}

type revert struct{ stock [][]float64 }

// Revert gives each selected cell its value in the stock grid.
func Revert(stock [][]float64) Op { return revert{stock} }

func (revert) String() string { return "revert to stock" }

func (o revert) Apply(g [][]float64, s Selection) ([]Target, error) {
	if err := s.fits(g); err != nil {
		return nil, err
	}
	if err := s.fits(o.stock); err != nil {
		return nil, fmt.Errorf("stock: %w", err)
	}
	out := make([]Target, 0, s.Len())
	for _, c := range s.Cells() {
		out = append(out, Target{c, o.stock[c.Row][c.Col]})
	}
	return out, nil
}

// Copy returns the selected block of the grid.
func Copy(g [][]float64, s Selection) [][]float64 {
	if s.fits(g) != nil {
		return nil
	}
	out := make([][]float64, 0, s.Rows())
	for r := s.R0; r <= s.R1; r++ {
		out = append(out, append([]float64(nil), g[r][s.C0:s.C1+1]...))
	}
	return out
}

// FormatTSV writes a block as tab-separated rows, for the system clipboard.
func FormatTSV(block [][]float64, format func(float64) string) string {
	var b strings.Builder
	for _, row := range block {
		for j, v := range row {
			if j > 0 {
				b.WriteByte('\t')
			}
			b.WriteString(format(v))
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// ParseTSV reads a block of numbers separated by tabs, one row per line,
// as spreadsheets copy them. A decimal comma is accepted. Every row must
// have the same number of values.
func ParseTSV(s string) ([][]float64, error) {
	var out [][]float64
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		row := make([]float64, len(fields))
		for i, f := range fields {
			v, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(f), ",", "."), 64)
			if err != nil {
				return nil, fmt.Errorf("%w: %q isn't a number", ErrSelection, f)
			}
			row[i] = v
		}
		if len(out) > 0 && len(row) != len(out[0]) {
			return nil, fmt.Errorf("%w: rows have %d and %d values", ErrSelection, len(out[0]), len(row))
		}
		out = append(out, row)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: no values", ErrSelection)
	}
	return out, nil
}

type values struct {
	desc    string
	targets []Target
}

// Values gives cells the values listed, for those inside the selection: an
// accepted proposal, say (ADR-0024). name describes it for the history.
func Values(name string, targets []Target) Op { return values{name, targets} }

func (o values) String() string { return o.desc }

func (o values) Apply(g [][]float64, s Selection) ([]Target, error) {
	if err := s.fits(g); err != nil {
		return nil, err
	}
	var out []Target
	for _, t := range o.targets {
		if err := Single(t.Row, t.Col).fits(g); err != nil {
			return nil, err
		}
		if s.Contains(t.Row, t.Col) {
			out = append(out, t)
		}
	}
	return out, nil
}
