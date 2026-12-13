package expr

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

// Errors returned by Inverter.
var (
	ErrNotInvertible = errors.New("the equation can't be converted back to raw values")
	ErrOutOfRange    = errors.New("the value is outside what the element can store")
)

// bisectSteps bounds the bisection on large domains; 2^-200 of any float64
// range is below its resolution.
const bisectSteps = 200

// Inverter converts engineering values back to raw values over a domain
// (ADR-0008): analytically for linear equations, by lookup for monotonic
// equations on domains of up to 65,536 integers, and by bisection otherwise.
type Inverter struct {
	e          *Expr
	d          Domain
	a          Analysis
	increasing bool
	table      []float64 // forward value of every raw value, for small integer domains
	lo, hi     float64   // the reachable range of values
	tolLo      float64   // how far outside [lo, hi] a value may be and still round in
	tolHi      float64
}

// Inverter returns an inverter for the equation over the domain, or
// ErrNotInvertible (with the reason) if it isn't linear or monotonic there.
func (e *Expr) Inverter(d Domain) (*Inverter, error) {
	if d.Max < d.Min {
		d.Min, d.Max = d.Max, d.Min
	}
	a := e.Analyze(d)
	if !a.Writable() {
		return nil, fmt.Errorf("%w: %s", ErrNotInvertible, a.Reason)
	}
	v := &Inverter{e: e, d: d, a: a}
	first, err := e.Eval(d.Min)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotInvertible, err)
	}
	last, err := e.Eval(d.Max)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotInvertible, err)
	}
	v.increasing = last > first
	v.lo, v.hi = math.Min(first, last), math.Max(first, last)

	if a.Shape == Monotonic && d.Integer && d.Max-d.Min < exhaustiveLimit {
		v.table = make([]float64, int(d.Max-d.Min)+1)
		for i := range v.table {
			if v.table[i], err = e.Eval(d.Min + float64(i)); err != nil {
				return nil, fmt.Errorf("%w: %w", ErrNotInvertible, err)
			}
		}
	}

	// Values up to half a step beyond either end round to that end.
	if d.Integer {
		lo, hi := d.Min, d.Max
		if !v.increasing {
			lo, hi = hi, lo
		}
		v.tolLo = v.halfStep(lo, lo+math.Copysign(1, hi-lo))
		v.tolHi = v.halfStep(hi, hi-math.Copysign(1, hi-lo))
	} else {
		v.tolLo = 1e-9 * math.Max(1, math.Abs(v.lo))
		v.tolHi = 1e-9 * math.Max(1, math.Abs(v.hi))
	}
	return v, nil
}

func (v *Inverter) halfStep(end, next float64) float64 {
	a, errA := v.e.Eval(end)
	b, errB := v.e.Eval(next)
	if errA != nil || errB != nil {
		return 0
	}
	return math.Abs(a-b) / 2
}

// Range is the lowest and highest value the domain can store.
func (v *Inverter) Range() (lo, hi float64) { return v.lo, v.hi }

// Invert returns the raw value whose engineering value is nearest y, and
// that stored value. The difference between y and stored is the
// quantisation the UI reports. A y beyond what the domain can hold is
// ErrOutOfRange.
func (v *Inverter) Invert(y float64) (raw, stored float64, err error) {
	if math.IsNaN(y) || math.IsInf(y, 0) || y < v.lo-v.tolLo || y > v.hi+v.tolHi {
		return 0, 0, fmt.Errorf("%w: %v (it can store %v to %v)", ErrOutOfRange, y, v.lo, v.hi)
	}
	switch {
	case v.a.Shape == Linear:
		raw = (y - v.a.Intercept) / v.a.Slope
	case v.table != nil:
		raw = v.lookup(y)
	default:
		raw = v.bisect(y)
	}
	raw = math.Max(v.d.Min, math.Min(v.d.Max, raw))
	if v.d.Integer {
		raw = v.nearest(y, raw)
	}
	stored, err = v.e.Eval(raw)
	if err != nil {
		return 0, 0, err
	}
	return raw, stored, nil
}

// nearest picks, among the integers next to raw, the one whose value is
// closest to y. It absorbs rounding in the slope and intercept.
func (v *Inverter) nearest(y, raw float64) float64 {
	best, bestDiff := math.Round(raw), math.Inf(1)
	for _, r := range []float64{math.Floor(raw) - 1, math.Floor(raw), math.Ceil(raw), math.Ceil(raw) + 1} {
		if r < v.d.Min || r > v.d.Max {
			continue
		}
		f, err := v.e.Eval(r)
		if err != nil {
			continue
		}
		if d := math.Abs(f - y); d < bestDiff {
			best, bestDiff = r, d
		}
	}
	return best
}

// lookup binary-searches the table of forward values.
func (v *Inverter) lookup(y float64) float64 {
	n := len(v.table)
	i := sort.Search(n, func(i int) bool {
		if v.increasing {
			return v.table[i] >= y
		}
		return v.table[i] <= y
	})
	return v.d.Min + float64(min(i, n-1))
}

// bisect finds the raw value where the equation crosses y.
func (v *Inverter) bisect(y float64) float64 {
	lo, hi := v.d.Min, v.d.Max
	for range bisectSteps {
		mid := lo + (hi-lo)/2
		if mid == lo || mid == hi {
			break
		}
		f, err := v.e.Eval(mid)
		if err != nil {
			break
		}
		if (f < y) == v.increasing {
			lo = mid
		} else {
			hi = mid
		}
	}
	if !v.d.Integer {
		fl, _ := v.e.Eval(lo)
		fh, _ := v.e.Eval(hi)
		if math.Abs(fh-y) < math.Abs(fl-y) {
			return hi
		}
	}
	return lo
}
