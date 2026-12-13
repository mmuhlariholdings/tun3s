// Package datalog is the in-memory model of a datalog: a time column and any
// number of numeric channels, as recorded by a tuning or logging tool. It knows
// nothing about file formats; infra/logcsv builds frames from CSV files.
//
// Missing samples are NaN. Time is in seconds from the first sample.
package datalog

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

// Domain errors returned by Validate.
var (
	ErrEmpty  = errors.New("datalog: no samples or no channels")
	ErrLength = errors.New("datalog: channel length differs from time")
	ErrTime   = errors.New("datalog: time is not finite and non-decreasing")
)

// Channel is one logged quantity.
type Channel struct {
	Name   string
	Unit   string
	Values []float64 // one per sample; NaN where the log has no value
}

// Frame is a whole log.
type Frame struct {
	Name     string    // display name, usually the file name
	Time     []float64 // seconds from the first sample, non-decreasing
	Channels []*Channel
	// TimeSynthetic is set when the log had no time column, so Time holds
	// sample numbers rather than seconds.
	TimeSynthetic bool
	// Warnings describes what the importer guessed or skipped.
	Warnings []string
}

// Validate checks the frame's invariants.
func (f *Frame) Validate() error {
	if len(f.Time) == 0 || len(f.Channels) == 0 {
		return ErrEmpty
	}
	for _, c := range f.Channels {
		if len(c.Values) != len(f.Time) {
			return fmt.Errorf("%w: %s has %d samples, time has %d", ErrLength, c.Name, len(c.Values), len(f.Time))
		}
	}
	prev := math.Inf(-1)
	for i, t := range f.Time {
		if math.IsNaN(t) || math.IsInf(t, 0) || t < prev {
			return fmt.Errorf("%w: sample %d", ErrTime, i)
		}
		prev = t
	}
	return nil
}

// Len is the number of samples.
func (f *Frame) Len() int { return len(f.Time) }

// Duration is the time from the first to the last sample.
func (f *Frame) Duration() float64 {
	if len(f.Time) == 0 {
		return 0
	}
	return f.Time[len(f.Time)-1] - f.Time[0]
}

// Channel finds a channel by name, ignoring case. It returns nil if there is none.
func (f *Frame) Channel(name string) *Channel {
	for _, c := range f.Channels {
		if strings.EqualFold(c.Name, name) {
			return c
		}
	}
	return nil
}

// Index returns the sample nearest to time t, or -1 for an empty frame.
func (f *Frame) Index(t float64) int {
	n := len(f.Time)
	if n == 0 {
		return -1
	}
	i := sort.SearchFloat64s(f.Time, t)
	switch {
	case i == 0:
		return 0
	case i == n:
		return n - 1
	case t-f.Time[i-1] <= f.Time[i]-t:
		return i - 1
	default:
		return i
	}
}

// Span returns the half-open range of samples [i, j) with t0 <= time < t1.
func (f *Frame) Span(t0, t1 float64) (i, j int) {
	return sort.SearchFloat64s(f.Time, t0), sort.SearchFloat64s(f.Time, t1)
}

// Range returns the smallest and largest value. ok is false if the channel
// has no values at all.
func (c *Channel) Range() (lo, hi float64, ok bool) { return c.RangeIn(0, len(c.Values)) }

// RangeIn is Range over samples [i, j).
func (c *Channel) RangeIn(i, j int) (lo, hi float64, ok bool) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, v := range c.slice(i, j) {
		if !math.IsNaN(v) {
			lo, hi, ok = math.Min(lo, v), math.Max(hi, v), true
		}
	}
	if !ok {
		return 0, 0, false
	}
	return lo, hi, true
}

// MeanIn is the mean of the values in samples [i, j), ignoring gaps.
func (c *Channel) MeanIn(i, j int) (float64, bool) {
	sum, n := 0.0, 0
	for _, v := range c.slice(i, j) {
		if !math.IsNaN(v) {
			sum += v
			n++
		}
	}
	if n == 0 {
		return 0, false
	}
	return sum / float64(n), true
}

// ValueAt returns the value at the sample nearest to t. Over a gap it returns
// the last value logged before it, as a logger's display would.
func (c *Channel) ValueAt(f *Frame, t float64) (float64, bool) {
	for i := f.Index(t); i >= 0 && i < len(c.Values); i-- {
		if !math.IsNaN(c.Values[i]) {
			return c.Values[i], true
		}
	}
	return 0, false
}

func (c *Channel) slice(i, j int) []float64 {
	i, j = max(i, 0), min(j, len(c.Values))
	if i >= j {
		return nil
	}
	return c.Values[i:j]
}

// Bucket summarises the samples that fall in one slice of time.
type Bucket struct {
	Min, Max    float64
	First, Last float64 // in time order, to join neighbouring buckets
	OK          bool    // false if no sample with a value fell in the bucket
}

// Envelope splits [t0, t1) into n equal buckets and summarises the channel in
// each. A plot draws one bucket per pixel column, so a long log stays fast to
// draw and keeps its peaks.
func (c *Channel) Envelope(f *Frame, t0, t1 float64, n int) []Bucket {
	if n <= 0 || t1 <= t0 {
		return nil
	}
	out := make([]Bucket, n)
	w := (t1 - t0) / float64(n)
	i, j := f.Span(t0, t1)
	for s := i; s < j && s < len(c.Values); s++ {
		v := c.Values[s]
		if math.IsNaN(v) {
			continue
		}
		k := min(int((f.Time[s]-t0)/w), n-1)
		b := &out[k]
		if !b.OK {
			*b = Bucket{Min: v, Max: v, First: v, Last: v, OK: true}
			continue
		}
		b.Min, b.Max, b.Last = math.Min(b.Min, v), math.Max(b.Max, v), v
	}
	return out
}

// suggestions are the channels a tuner looks at first, most important first.
// Each entry lists name fragments, matched case-insensitively.
var suggestions = [][]string{
	{"rpm", "engine speed", "engine_speed", "nmot", "n_mot", "drehzahl"},
	{"boost", "manifold", "ladedruck", "map "},
	{"throttle", "pedal", "accel", "tps", "load"},
	{"lambda", "afr", "o2"},
	{"timing", "ignition", "advance", "spark"},
	{"knock"},
	{"iat", "intake air", "charge air"},
	{"wgdc", "wastegate"},
}

// setpointWords mark channels that hold a request rather than a measurement.
var setpointWords = []string{"target", "desired", "request", "setpoint", "spec", "limit"}

// match returns the first usable channel whose name contains one of frags.
// With measured set, channels named like a setpoint are skipped.
func (f *Frame) match(frags []string, taken map[int]bool, measured bool) int {
	for i, c := range f.Channels {
		if taken[i] {
			continue
		}
		if _, _, ok := c.Range(); !ok {
			continue
		}
		name := strings.ToLower(c.Name) + " "
		if measured && containsAny(name, setpointWords) {
			continue
		}
		if containsAny(name, frags) {
			return i
		}
	}
	return -1
}

func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// Suggest picks up to n channels worth showing first: engine speed, boost,
// throttle, mixture, timing and so on, by name. If names don't help, it picks
// channels whose value changes. Channels with no values are never picked.
func (f *Frame) Suggest(n int) []int {
	var out []int
	taken := map[int]bool{}
	pick := func(i int) {
		out = append(out, i)
		taken[i] = true
	}
	usable := func(i int) (changes, ok bool) {
		lo, hi, ok := f.Channels[i].Range()
		return ok && hi > lo, ok
	}
	for _, frags := range suggestions {
		if len(out) == n {
			return out
		}
		// Prefer what the engine did over what it was asked to do.
		if i := f.match(frags, taken, true); i >= 0 {
			pick(i)
		} else if i := f.match(frags, taken, false); i >= 0 {
			pick(i)
		}
	}
	for _, wantChange := range []bool{true, false} {
		for i := range f.Channels {
			if len(out) == n {
				return out
			}
			if changes, ok := usable(i); ok && !taken[i] && changes == wantChange {
				pick(i)
			}
		}
	}
	return out
}
