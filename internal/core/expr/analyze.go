package expr

import (
	"fmt"
	"math"
	"strconv"
)

// Domain is the range of raw values an element layout can hold.
type Domain struct {
	Min, Max float64
	Integer  bool // only whole numbers occur (all but float elements)
}

// Shape classifies an equation over a raw domain.
type Shape int

const (
	Invalid      Shape = iota // fails or isn't finite somewhere, or needs other variables
	Constant                  // same value everywhere
	Linear                    // a*X + b: inverted analytically
	Monotonic                 // strictly increasing or decreasing: inverted numerically
	NonMonotonic              // two raw values can give the same result: read-only
)

var shapeNames = [...]string{"invalid", "constant", "linear", "monotonic", "non-monotonic"}

func (s Shape) String() string {
	if s >= 0 && int(s) < len(shapeNames) {
		return shapeNames[s]
	}
	return fmt.Sprintf("Shape(%d)", int(s))
}

// Analysis is what Analyze found.
type Analysis struct {
	Shape            Shape
	Slope, Intercept float64 // for Linear: value = Slope*X + Intercept
	Reason           string  // why the parameter is read-only, if it is
}

// Writable reports whether values can be converted back to raw (ADR-0008).
func (a Analysis) Writable() bool { return a.Shape == Linear || a.Shape == Monotonic }

// exhaustiveLimit is the largest integer domain checked at every raw value.
const exhaustiveLimit = 1 << 16

// samples is how many points are checked on larger domains.
const samples = 4097

// Analyze classifies the equation over the domain: every raw value for
// domains of up to 65,536 values (8- and 16-bit), evenly spaced samples
// otherwise.
func (e *Expr) Analyze(d Domain) Analysis {
	if !e.UsesOnlyX() {
		return Analysis{Shape: Invalid, Reason: fmt.Sprintf("the equation uses another parameter (%s)", e.vars[0])}
	}
	xs := points(d)
	ys := make([]float64, len(xs))
	for i, x := range xs {
		y, err := e.Eval(x)
		if err != nil {
			return Analysis{Shape: Invalid, Reason: err.Error()}
		}
		ys[i] = y
	}
	first, last := ys[0], ys[len(ys)-1]
	lo, hi := first, first
	for _, y := range ys {
		lo, hi = math.Min(lo, y), math.Max(hi, y)
	}
	if hi-lo <= 1e-12*math.Max(1, math.Abs(hi)) {
		return Analysis{Shape: Constant, Reason: "the equation gives the same value for every raw value"}
	}

	slope := (last - first) / (xs[len(xs)-1] - xs[0])
	intercept := first - slope*xs[0]
	linear := true
	for i, x := range xs {
		want := slope*x + intercept
		if math.Abs(ys[i]-want) > 1e-9*math.Max(1, math.Max(math.Abs(want), math.Abs(ys[i]))) {
			linear = false
			break
		}
	}
	if linear {
		return Analysis{Shape: Linear, Slope: slope, Intercept: intercept}
	}

	up, down := true, true
	for i := 1; i < len(ys); i++ {
		if ys[i] <= ys[i-1] {
			up = false
		}
		if ys[i] >= ys[i-1] {
			down = false
		}
		if !up && !down {
			return Analysis{Shape: NonMonotonic, Reason: fmt.Sprintf(
				"the equation is not monotonic: raw %s and %s don't keep the same direction, so a value can't be converted back to one raw value",
				fmtRaw(xs[i-1]), fmtRaw(xs[i]))}
		}
	}
	return Analysis{Shape: Monotonic}
}

func fmtRaw(x float64) string { return strconv.FormatFloat(x, 'g', -1, 64) }

// points returns the raw values Analyze checks, in increasing order.
func points(d Domain) []float64 {
	if d.Max < d.Min {
		d.Min, d.Max = d.Max, d.Min
	}
	if d.Integer && d.Max-d.Min < exhaustiveLimit {
		xs := make([]float64, 0, int(d.Max-d.Min)+1)
		for x := d.Min; x <= d.Max; x++ {
			xs = append(xs, x)
		}
		return xs
	}
	xs := make([]float64, 0, samples)
	// Split the step so huge float ranges don't overflow (Max-Min can be +Inf).
	step := d.Max/(samples-1) - d.Min/(samples-1)
	prev := math.Inf(-1)
	for i := range samples {
		x := d.Min + float64(i)*step
		if i == samples-1 {
			x = d.Max
		}
		if d.Integer {
			x = math.Round(x)
		}
		if x > prev {
			xs = append(xs, x)
			prev = x
		}
	}
	return xs
}
