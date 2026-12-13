package overlay

import (
	"fmt"
	"math"
)

// Filter picks the samples to bin (FR-LOG-5). The zero value keeps all.
type Filter struct {
	From, To    float64 // seconds; To 0 means the end of the log
	MinThrottle float64 // keep throttle ≥ this; 0 means off
	Gear        int     // keep this gear only; 0 means any
	SteadyRate  float64 // keep samples where rpm changes by at most this per second; 0 means off
}

// Empty reports whether the filter keeps every sample.
func (f Filter) Empty() bool { return f == Filter{} }

// FilterInput is the channels the filter reads; only those it uses are needed.
type FilterInput struct {
	Time, Throttle, Gear, RPM []float64
}

// MissingError says the filter needs a channel the log doesn't map.
type MissingError struct{ Channel string }

func (e *MissingError) Error() string {
	return fmt.Sprintf("the filter needs a %s channel, and the log has none mapped", e.Channel)
}

// Mask returns which samples the filter keeps. A sample with no value
// (NaN) in a channel the filter uses is dropped.
//
// Steady state: a sample is steady when the rpm rate of the step before
// it and of the step after it are both within SteadyRate.
func Mask(f Filter, in FilterInput) ([]bool, error) {
	n := len(in.Time)
	need := func(name string, s []float64, on bool) error {
		switch {
		case !on:
			return nil
		case s == nil:
			return &MissingError{Channel: name}
		case len(s) != n:
			return fmt.Errorf("%w: the %s channel has %d samples, time has %d", ErrInput, name, len(s), n)
		}
		return nil
	}
	if err := need("throttle", in.Throttle, f.MinThrottle > 0); err != nil {
		return nil, err
	}
	if err := need("gear", in.Gear, f.Gear != 0); err != nil {
		return nil, err
	}
	if err := need("rpm", in.RPM, f.SteadyRate > 0); err != nil {
		return nil, err
	}
	rate := func(i, j int) float64 {
		dt := in.Time[j] - in.Time[i]
		if dt <= 0 {
			return 0
		}
		return math.Abs(in.RPM[j]-in.RPM[i]) / dt
	}
	keep := make([]bool, n)
	for i, t := range in.Time {
		k := t >= f.From && (f.To == 0 || t <= f.To)
		if k && f.MinThrottle > 0 {
			k = in.Throttle[i] >= f.MinThrottle // false for NaN
		}
		if k && f.Gear != 0 {
			k = math.Round(in.Gear[i]) == float64(f.Gear)
		}
		if k && f.SteadyRate > 0 {
			k = !math.IsNaN(in.RPM[i]) &&
				(i == 0 || rate(i-1, i) <= f.SteadyRate) &&
				(i+1 == n || rate(i, i+1) <= f.SteadyRate)
		}
		keep[i] = k
	}
	return keep, nil
}
