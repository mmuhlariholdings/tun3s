// Package values reads parameter values from an image: the raw element
// values and the engineering values after scaling. Parameters are pure
// views over (definition, image).
package values

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/mmuhlariholdings/tun3s/internal/core/codec"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
)

// Reader reads raw elements; *image.Image implements it.
type Reader interface {
	Read(addr int64, l codec.Layout) (float64, error)
}

// Scalar is a scalar's raw and engineering value.
type Scalar struct{ Raw, Value float64 }

// Flag is a flag's raw element and whether any masked bit is set.
type Flag struct {
	Raw float64
	Set bool
}

// Axis is a table axis: a label for every breakpoint, plus numbers where
// the labels are numeric (NaN otherwise) and raw values for embedded axes.
type Axis struct {
	Labels  []string
	Values  []float64
	Raw     []float64 // embedded axes only
	Numeric bool      // every label is a number
}

// Table is a table's axes and cells, indexed [row][col].
type Table struct {
	Rows, Cols int
	X, Y       Axis
	Raw        [][]float64
	Values     [][]float64
}

func wrap(c *def.Common, err error) error {
	return fmt.Errorf("%s: %w", c.Title, err)
}

// ReadScalar reads a scalar.
func ReadScalar(r Reader, s *def.Scalar) (Scalar, error) {
	raw, err := r.Read(s.Addr, s.Layout)
	if err != nil {
		return Scalar{}, wrap(&s.Common, err)
	}
	v, err := s.Scale.Forward(raw)
	if err != nil {
		return Scalar{}, wrap(&s.Common, err)
	}
	return Scalar{Raw: raw, Value: v}, nil
}

// ReadFlag reads a flag.
func ReadFlag(r Reader, f *def.Flag) (Flag, error) {
	raw, err := r.Read(f.Addr, f.Layout)
	if err != nil {
		return Flag{}, wrap(&f.Common, err)
	}
	bits := uint64(int64(raw)) // two's complement for signed layouts
	if f.Layout.SizeBits < 64 {
		bits &= 1<<f.Layout.SizeBits - 1
	}
	return Flag{Raw: raw, Set: bits&f.Mask != 0}, nil
}

// ReadTable reads a table's cells and both axes. d resolves linked axes.
func ReadTable(d *def.Definition, r Reader, t *def.Table) (*Table, error) {
	g := t.Data
	if err := g.Validate(); err != nil {
		return nil, wrap(&t.Common, err)
	}
	out := &Table{Rows: g.Rows, Cols: g.Cols}
	var err error
	if out.Raw, out.Values, err = readGrid(r, g, t.Scale); err != nil {
		return nil, wrap(&t.Common, err)
	}
	if out.X, err = readAxis(d, r, &t.X, g.Cols); err != nil {
		return nil, wrap(&t.Common, fmt.Errorf("x axis: %w", err))
	}
	if out.Y, err = readAxis(d, r, &t.Y, g.Rows); err != nil {
		return nil, wrap(&t.Common, fmt.Errorf("y axis: %w", err))
	}
	return out, nil
}

func readGrid(r Reader, g def.Grid, s def.Scaling) (raw, vals [][]float64, err error) {
	raw = make([][]float64, g.Rows)
	vals = make([][]float64, g.Rows)
	for row := range g.Rows {
		raw[row] = make([]float64, g.Cols)
		vals[row] = make([]float64, g.Cols)
		for col := range g.Cols {
			x, err := r.Read(g.CellAddr(row, col), g.Layout)
			if err != nil {
				return nil, nil, fmt.Errorf("cell (%d,%d): %w", row, col, err)
			}
			v, err := s.Forward(x)
			if err != nil {
				return nil, nil, fmt.Errorf("cell (%d,%d): %w", row, col, err)
			}
			raw[row][col], vals[row][col] = x, v
		}
	}
	return raw, vals, nil
}

func readAxis(d *def.Definition, r Reader, a *def.Axis, want int) (Axis, error) {
	if a.Count != want {
		return Axis{}, fmt.Errorf("%d breakpoints for %d cells", a.Count, want)
	}
	switch a.Source {
	case def.AxisLabels:
		if len(a.Labels) != a.Count {
			return Axis{}, fmt.Errorf("%d labels for %d breakpoints", len(a.Labels), a.Count)
		}
		return fromLabels(a.Labels), nil
	case def.AxisEmbedded:
		if err := a.Grid.Validate(); err != nil {
			return Axis{}, err
		}
		raw, vals, err := readGrid(r, a.Grid, a.Scale)
		if err != nil {
			return Axis{}, err
		}
		ax := fromValues(flatten(vals), a.Decimals)
		ax.Raw = flatten(raw)
		return ax, nil
	case def.AxisLinked:
		return readLinked(d, r, a)
	default: // AxisIndex
		vs := make([]float64, a.Count)
		for i := range vs {
			vs[i] = float64(i)
		}
		return fromValues(vs, 0), nil
	}
}

func readLinked(d *def.Definition, r Reader, a *def.Axis) (Axis, error) {
	switch p := d.Lookup(a.Link).(type) {
	case *def.Table:
		if p.Data.Cells() != a.Count {
			return Axis{}, fmt.Errorf("linked %q has %d values for %d breakpoints", p.Title, p.Data.Cells(), a.Count)
		}
		if err := p.Data.Validate(); err != nil {
			return Axis{}, wrap(&p.Common, err)
		}
		_, vals, err := readGrid(r, p.Data, p.Scale)
		if err != nil {
			return Axis{}, wrap(&p.Common, err)
		}
		return fromValues(flatten(vals), decimals(a, p.Decimals)), nil
	case *def.Scalar:
		if a.Count != 1 {
			return Axis{}, fmt.Errorf("linked scalar %q gives 1 value for %d breakpoints", p.Title, a.Count)
		}
		v, err := ReadScalar(r, p)
		if err != nil {
			return Axis{}, err
		}
		return fromValues([]float64{v.Value}, decimals(a, p.Decimals)), nil
	case nil:
		return Axis{}, fmt.Errorf("linked parameter %s is missing", a.Link)
	default:
		return Axis{}, fmt.Errorf("linked %q is a %s, which has no values", p.Base().Title, p.Kind())
	}
}

// decimals is the axis's own precision, or the linked parameter's.
func decimals(a *def.Axis, linked int) int {
	if a.Decimals >= 0 {
		return a.Decimals
	}
	return linked
}

func flatten(g [][]float64) []float64 {
	var out []float64
	for _, row := range g {
		out = append(out, row...)
	}
	return out
}

func fromValues(vs []float64, decimals int) Axis {
	a := Axis{Values: vs, Labels: make([]string, len(vs)), Numeric: true}
	for i, v := range vs {
		a.Labels[i] = Format(v, decimals)
	}
	return a
}

func fromLabels(labels []string) Axis {
	a := Axis{Labels: append([]string(nil), labels...), Values: make([]float64, len(labels)), Numeric: true}
	for i, l := range labels {
		v, err := strconv.ParseFloat(strings.TrimSpace(l), 64)
		if err != nil {
			v, a.Numeric = math.NaN(), false
		}
		a.Values[i] = v
	}
	return a
}

// Format prints a value with a fixed number of decimals, or the shortest
// exact form when decimals is negative.
func Format(v float64, decimals int) string {
	if decimals < 0 {
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	s := strconv.FormatFloat(v, 'f', decimals, 64)
	if strings.HasPrefix(s, "-") && strings.Trim(s, "-0.") == "" {
		s = s[1:] // no "-0.0"
	}
	return s
}
