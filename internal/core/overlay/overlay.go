// Package overlay bins datalog samples into the cells of a table
// (ARCHITECTURE §7): how many samples fell in each cell, how long the
// engine stayed there, and the mean of a chosen channel or its deviation
// from a target channel. It works on plain slices; resolving channels and
// reading the table's axes happen in app.
package overlay

import (
	"errors"
	"fmt"
	"math"
)

// ErrInput reports inputs that can't be binned: missing or non-monotonic
// axes, or sample slices of different lengths.
var ErrInput = errors.New("overlay")

// Assign is how a sample is assigned to cells.
type Assign int

const (
	// Nearest assigns each sample to the nearest breakpoint on each axis.
	// A sample exactly halfway between two breakpoints goes to the later
	// one (further along the axis's own order).
	Nearest Assign = iota
	// Bilinear splits each sample between the four surrounding cells with
	// bilinear weights, so hits become fractional.
	Bilinear
)

func (a Assign) String() string {
	if a == Bilinear {
		return "bilinear"
	}
	return "nearest"
}

// Input is one table's axes and the log samples to bin.
type Input struct {
	X, Y   []float64 // breakpoints, strictly monotonic; Y has one for a 1D table
	XS, YS []float64 // the axis channels, one value per sample; YS is unused for 1D
	Time   []float64 // seconds, non-decreasing
	Value  []float64 // optional: the channel to average per cell
	Target []float64 // optional: with Value, deviation is Value − Target
	Keep   []bool    // optional: false drops the sample (see Mask)
	Assign Assign
}

// Cell accumulates the samples assigned to one table cell. Under bilinear
// assignment every sum is weighted.
type Cell struct {
	Hits  float64 // samples
	Dwell float64 // seconds

	n, sum, sumSq float64 // samples with a value, and their sums
	dn, dsum      float64 // samples with a value and a target
}

// Mean is the mean of the value channel; false when no sample had one.
func (c Cell) Mean() (float64, bool) {
	if c.n == 0 {
		return 0, false
	}
	return c.sum / c.n, true
}

// StdDev is the population standard deviation of the value channel.
func (c Cell) StdDev() (float64, bool) {
	m, ok := c.Mean()
	if !ok {
		return 0, false
	}
	return math.Sqrt(max(0, c.sumSq/c.n-m*m)), true
}

// Deviation is the mean of value − target.
func (c Cell) Deviation() (float64, bool) {
	if c.dn == 0 {
		return 0, false
	}
	return c.dsum / c.dn, true
}

// Result holds every cell, [row][col], with counts of what was left out.
type Result struct {
	Cells    [][]Cell
	Used     int // samples binned
	Filtered int // samples dropped by Keep
	Missing  int // samples with no axis value (NaN)
	Clamped  int // binned samples outside an axis's range, put in the edge cell
}

// MaxHits is the largest hit count of any cell.
func (r Result) MaxHits() float64 { return r.max(func(c Cell) float64 { return c.Hits }) }

// MaxDwell is the longest dwell of any cell.
func (r Result) MaxDwell() float64 { return r.max(func(c Cell) float64 { return c.Dwell }) }

func (r Result) max(f func(Cell) float64) float64 {
	m := 0.0
	for _, row := range r.Cells {
		for _, c := range row {
			m = max(m, f(c))
		}
	}
	return m
}

func checkAxis(name string, b []float64) error {
	if len(b) == 0 {
		return fmt.Errorf("%w: the %s axis has no breakpoints", ErrInput, name)
	}
	for i, v := range b {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("%w: the %s axis has a breakpoint that isn't a number", ErrInput, name)
		}
		if i >= 2 && (b[i]-b[i-1])*(b[1]-b[0]) <= 0 || i == 1 && v == b[0] {
			return fmt.Errorf("%w: the %s axis isn't strictly increasing or decreasing", ErrInput, name)
		}
	}
	return nil
}

func checkLen(name string, n int, s []float64) error {
	if s != nil && len(s) != n {
		return fmt.Errorf("%w: %s has %d samples, time has %d", ErrInput, name, len(s), n)
	}
	return nil
}

// weight is a share of a sample on one axis.
type weight struct {
	i int
	w float64
}

// locate places v on axis b: the cells it goes to and whether it lies
// outside the axis's range.
func locate(b []float64, v float64, a Assign) (out []weight, clamped bool) {
	n := len(b)
	if n == 1 {
		return []weight{{0, 1}}, v != b[0]
	}
	// Measure along the axis's own direction, so descending axes work too.
	pos := func(x float64) float64 {
		if b[1] < b[0] {
			return -x
		}
		return x
	}
	p := pos(v)
	switch {
	case p <= pos(b[0]):
		return []weight{{0, 1}}, p < pos(b[0])
	case p >= pos(b[n-1]):
		return []weight{{n - 1, 1}}, p > pos(b[n-1])
	}
	i := 0
	for p >= pos(b[i+1]) {
		i++
	}
	f := (p - pos(b[i])) / (pos(b[i+1]) - pos(b[i]))
	if a == Bilinear {
		return []weight{{i, 1 - f}, {i + 1, f}}, false
	}
	if f >= 0.5 {
		return []weight{{i + 1, 1}}, false
	}
	return []weight{{i, 1}}, false
}

// Bin assigns every kept sample to cells.
func Bin(in Input) (Result, error) {
	if err := checkAxis("x", in.X); err != nil {
		return Result{}, err
	}
	if err := checkAxis("y", in.Y); err != nil {
		return Result{}, err
	}
	n := len(in.Time)
	oneD := len(in.Y) == 1
	if len(in.XS) != n {
		return Result{}, fmt.Errorf("%w: the x channel has %d samples, time has %d", ErrInput, len(in.XS), n)
	}
	if !oneD && len(in.YS) != n {
		return Result{}, fmt.Errorf("%w: the y channel has %d samples, time has %d", ErrInput, len(in.YS), n)
	}
	if err := checkLen("the value channel", n, in.Value); err != nil {
		return Result{}, err
	}
	if err := checkLen("the target channel", n, in.Target); err != nil {
		return Result{}, err
	}
	if in.Keep != nil && len(in.Keep) != n {
		return Result{}, fmt.Errorf("%w: the filter has %d samples, time has %d", ErrInput, len(in.Keep), n)
	}

	r := Result{Cells: make([][]Cell, len(in.Y))}
	for i := range r.Cells {
		r.Cells[i] = make([]Cell, len(in.X))
	}
	for i := range n {
		if in.Keep != nil && !in.Keep[i] {
			r.Filtered++
			continue
		}
		yv := in.Y[0]
		if !oneD {
			yv = in.YS[i]
		}
		xv := in.XS[i]
		if math.IsNaN(xv) || math.IsNaN(yv) {
			r.Missing++
			continue
		}
		xs, cx := locate(in.X, xv, in.Assign)
		ys, cy := locate(in.Y, yv, in.Assign)
		if cx || cy && !oneD {
			r.Clamped++
		}
		r.Used++
		dt := dwell(in.Time, i)
		val, hasVal := sample(in.Value, i)
		tgt, hasTgt := sample(in.Target, i)
		for _, y := range ys {
			for _, x := range xs {
				w := x.w * y.w
				if w == 0 {
					continue
				}
				c := &r.Cells[y.i][x.i]
				c.Hits += w
				c.Dwell += w * dt
				if hasVal {
					c.n += w
					c.sum += w * val
					c.sumSq += w * val * val
					if hasTgt {
						c.dn += w
						c.dsum += w * (val - tgt)
					}
				}
			}
		}
	}
	return r, nil
}

func sample(s []float64, i int) (float64, bool) {
	if s == nil || math.IsNaN(s[i]) {
		return 0, false
	}
	return s[i], true
}

// dwell is the time from a sample to the next one; the last sample gets
// the step before it, and a lone sample none.
func dwell(t []float64, i int) float64 {
	switch {
	case i+1 < len(t):
		return t[i+1] - t[i]
	case i > 0:
		return t[i] - t[i-1]
	default:
		return 0
	}
}
