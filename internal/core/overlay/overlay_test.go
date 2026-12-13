package overlay

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// fixtureLog reads the synthetic log (tools/fixturegen) with the standard
// library only: core can't import infra/logcsv.
func fixtureLog(t *testing.T) (time, rpm, load, boost, gear []float64) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "fixtures", "synthetic-log.csv"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")[1:]
	cols := make([][]float64, 5)
	for _, l := range lines {
		for i, f := range strings.Split(l, ",") {
			v, err := strconv.ParseFloat(f, 64)
			if err != nil {
				t.Fatal(err)
			}
			cols[i] = append(cols[i], v)
		}
	}
	return cols[0], cols[1], cols[2], cols[3], cols[4]
}

var (
	loadAxis = []float64{10, 20, 30, 40, 50, 60, 70, 80}
	rpmAxis  = []float64{1000, 1500, 2000, 2500, 3000, 3500, 4000, 4500}
)

// TestSyntheticLogNearest is the M5 acceptance check. The log has
// rpm = 1000 + 40i, load = 10 + 10·⌊i/13⌋ and boost = 1000 + 12i at
// t = i/10 for i = 0…99, on the 8×8 table (x load 10…80, y rpm
// 1000…4500). By hand, with nearest-breakpoint assignment: row r takes the
// samples with round(0.08i) = r (no sample sits on a midpoint), rpm above
// 4500 clamps to the last row, and column c takes ⌊i/13⌋ = c.
func TestSyntheticLogNearest(t *testing.T) {
	tm, rpm, load, boost, _ := fixtureLog(t)
	r, err := Bin(Input{X: loadAxis, Y: rpmAxis, XS: load, YS: rpm, Time: tm, Value: boost})
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		row, col int
		hits     float64
		mean     float64
	}{
		{0, 0, 7, 1036}, // i = 0…6
		{1, 0, 6, 1114}, // i = 7…12
		{1, 1, 6, 1186}, // i = 13…18
		{2, 1, 7, 1264}, // i = 19…25
		{2, 2, 6, 1342}, // i = 26…31
		{3, 2, 7, 1420}, // i = 32…38
		{3, 3, 5, 1492}, // i = 39…43
		{4, 3, 8, 1570}, // i = 44…51
		{4, 4, 5, 1648}, // i = 52…56
		{5, 4, 8, 1726}, // i = 57…64
		{5, 5, 4, 1798}, // i = 65…68
		{6, 5, 9, 1876}, // i = 69…77
		{6, 6, 4, 1954}, // i = 78…81
		{7, 6, 9, 2032}, // i = 82…90
		{7, 7, 9, 2140}, // i = 91…99
	}
	total := 0.0
	for _, w := range want {
		c := r.Cells[w.row][w.col]
		m, ok := c.Mean()
		if c.Hits != w.hits || !ok || !near(m, w.mean) || !near(c.Dwell, w.hits*0.1) {
			t.Errorf("cell (%d,%d): hits %v mean %v dwell %v, want %v, %v, %v", w.row, w.col, c.Hits, m, c.Dwell, w.hits, w.mean, w.hits*0.1)
		}
		total += c.Hits
	}
	if total != 100 || r.Used != 100 || r.Clamped != 12 || r.Missing != 0 || r.Filtered != 0 {
		t.Errorf("totals: hits %v used %d clamped %d missing %d filtered %d", total, r.Used, r.Clamped, r.Missing, r.Filtered)
	}
	if c := r.Cells[0][7]; c.Hits != 0 {
		t.Errorf("an unvisited cell has %v hits", c.Hits)
	}
	if _, ok := r.Cells[0][7].Mean(); ok {
		t.Error("an unvisited cell has a mean")
	}
	if r.MaxHits() != 9 {
		t.Errorf("max hits %v", r.MaxHits())
	}
}

func TestNearestBoundaries(t *testing.T) {
	axis := []float64{0, 10, 20}
	for _, c := range []struct {
		v       float64
		want    int
		clamped bool
	}{
		{0, 0, false},
		{4.9, 0, false},
		{5, 1, false}, // a midpoint goes to the later breakpoint
		{14.99, 1, false},
		{15, 2, false},
		{20, 2, false},
		{-3, 0, true},
		{25, 2, true},
	} {
		r, err := Bin(Input{X: axis, Y: []float64{0}, XS: []float64{c.v}, Time: []float64{0}})
		if err != nil {
			t.Fatal(err)
		}
		if r.Cells[0][c.want].Hits != 1 || (r.Clamped == 1) != c.clamped {
			t.Errorf("v=%v: cells %+v clamped %d, want col %d clamped %v", c.v, r.Cells[0], r.Clamped, c.want, c.clamped)
		}
	}
	// A descending axis works the same way along its own order.
	r, _ := Bin(Input{X: []float64{20, 10, 0}, Y: []float64{0}, XS: []float64{15, 4}, Time: []float64{0, 1}})
	if r.Cells[0][1].Hits != 1 || r.Cells[0][2].Hits != 1 {
		t.Errorf("descending: %+v", r.Cells[0])
	}
}

func TestBilinear(t *testing.T) {
	r, err := Bin(Input{
		X: []float64{0, 10}, Y: []float64{0, 100},
		XS: []float64{2.5}, YS: []float64{50}, Time: []float64{0, 0}[:1],
		Value: []float64{8}, Assign: Bilinear,
	})
	if err != nil {
		t.Fatal(err)
	}
	// x: 0.75 / 0.25; y: 0.5 / 0.5.
	want := [2][2]float64{{0.375, 0.125}, {0.375, 0.125}}
	sum := 0.0
	for row := range 2 {
		for col := range 2 {
			c := r.Cells[row][col]
			if !near(c.Hits, want[row][col]) {
				t.Errorf("(%d,%d) = %v, want %v", row, col, c.Hits, want[row][col])
			}
			if m, ok := c.Mean(); !ok || !near(m, 8) {
				t.Errorf("(%d,%d) mean %v", row, col, m)
			}
			sum += c.Hits
		}
	}
	if !near(sum, 1) {
		t.Errorf("weights sum to %v", sum)
	}
	// Outside the axis, bilinear clamps to the edge with full weight.
	r, _ = Bin(Input{X: []float64{0, 10}, Y: []float64{0}, XS: []float64{12}, Time: []float64{0}, Assign: Bilinear})
	if r.Cells[0][1].Hits != 1 || r.Clamped != 1 {
		t.Errorf("clamped bilinear: %+v", r)
	}
}

func TestDwellStatsDeviationAndMissing(t *testing.T) {
	nan := math.NaN()
	r, err := Bin(Input{
		X: []float64{0, 10}, Y: []float64{0},
		XS:     []float64{0, 0, 0, nan, 10},
		Time:   []float64{0, 0.5, 2, 3, 3.25},
		Value:  []float64{1, 3, nan, 5, 7},
		Target: []float64{0, 1, 0, 0, 9},
	})
	if err != nil {
		t.Fatal(err)
	}
	c := r.Cells[0][0]
	// Dwell runs to the next sample; the last sample gets the step before it.
	if c.Hits != 3 || !near(c.Dwell, 0.5+1.5+1) {
		t.Errorf("hits %v dwell %v", c.Hits, c.Dwell)
	}
	if m, ok := c.Mean(); !ok || !near(m, 2) {
		t.Errorf("mean %v (NaN values are left out)", m)
	}
	if sd, ok := c.StdDev(); !ok || !near(sd, 1) {
		t.Errorf("std dev %v", sd)
	}
	if d, ok := c.Deviation(); !ok || !near(d, 1.5) { // (1-0 + 3-1) / 2
		t.Errorf("deviation %v", d)
	}
	if last := r.Cells[0][1]; last.Hits != 1 || !near(last.Dwell, 0.25) {
		t.Errorf("last sample: %+v", last)
	}
	if d, _ := r.Cells[0][1].Deviation(); !near(d, -2) {
		t.Errorf("deviation of the last cell %v", d)
	}
	if r.Missing != 1 || r.Used != 4 {
		t.Errorf("missing %d used %d", r.Missing, r.Used)
	}
	if !near(r.MaxDwell(), 3) {
		t.Errorf("max dwell %v", r.MaxDwell())
	}
	// One sample: no step to measure.
	r, _ = Bin(Input{X: []float64{0}, Y: []float64{0}, XS: []float64{0}, Time: []float64{4}})
	if r.Cells[0][0].Dwell != 0 || r.Cells[0][0].Hits != 1 {
		t.Errorf("single sample: %+v", r.Cells[0][0])
	}
	if _, ok := r.Cells[0][0].StdDev(); ok {
		t.Error("std dev with no values")
	}
}

func TestBinErrors(t *testing.T) {
	for name, in := range map[string]Input{
		"no x axis":      {Y: []float64{0}, Time: []float64{0}, XS: []float64{0}},
		"no y axis":      {X: []float64{0}, Time: []float64{0}, XS: []float64{0}},
		"not monotonic":  {X: []float64{0, 5, 3}, Y: []float64{0}, Time: []float64{0}, XS: []float64{0}},
		"repeated":       {X: []float64{0, 0}, Y: []float64{0}, Time: []float64{0}, XS: []float64{0}},
		"NaN breakpoint": {X: []float64{0, math.NaN()}, Y: []float64{0}, Time: []float64{0}, XS: []float64{0}},
		"length":         {X: []float64{0}, Y: []float64{0}, Time: []float64{0, 1}, XS: []float64{0}},
		"no y samples":   {X: []float64{0}, Y: []float64{0, 1}, Time: []float64{0}, XS: []float64{0}},
		"value length":   {X: []float64{0}, Y: []float64{0}, Time: []float64{0}, XS: []float64{0}, Value: []float64{1, 2}},
		"keep length":    {X: []float64{0}, Y: []float64{0}, Time: []float64{0}, XS: []float64{0}, Keep: []bool{true, true}},
	} {
		if _, err := Bin(in); !errors.Is(err, ErrInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestMask(t *testing.T) {
	tm := []float64{0, 1, 2, 3, 4, 5}
	thr := []float64{10, 50, 60, 60, math.NaN(), 90}
	gear := []float64{3, 3, 4, 3, 3, 3}
	rpm := []float64{2000, 2000, 2000, 3000, 3000, 3000} // +1000 rpm/s between t=2 and 3
	in := FilterInput{Time: tm, Throttle: thr, Gear: gear, RPM: rpm}
	for _, c := range []struct {
		name string
		f    Filter
		want string
	}{
		{"none", Filter{}, "111111"},
		{"time", Filter{From: 1, To: 3}, "011100"},
		{"from only", Filter{From: 4}, "000011"},
		{"throttle", Filter{MinThrottle: 50}, "011101"},
		{"gear", Filter{Gear: 3}, "110111"},
		{"steady", Filter{SteadyRate: 600}, "110011"},
		{"all", Filter{From: 1, MinThrottle: 50, Gear: 3, SteadyRate: 600}, "010001"},
	} {
		m, err := Mask(c.f, in)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		got := ""
		for _, k := range m {
			got += map[bool]string{true: "1", false: "0"}[k]
		}
		if got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if !(Filter{}).Empty() || (Filter{Gear: 2}).Empty() {
		t.Error("Empty")
	}
	var miss *MissingError
	if _, err := Mask(Filter{Gear: 3}, FilterInput{Time: tm}); !errors.As(err, &miss) || miss.Channel != "gear" {
		t.Errorf("missing gear: %v", err)
	}
	if _, err := Mask(Filter{MinThrottle: 1}, FilterInput{Time: tm}); !errors.As(err, &miss) || miss.Channel != "throttle" {
		t.Errorf("missing throttle: %v", err)
	}
	if _, err := Mask(Filter{SteadyRate: 1}, FilterInput{Time: tm}); !errors.As(err, &miss) || miss.Channel != "rpm" {
		t.Errorf("missing rpm: %v", err)
	}
	if _, err := Mask(Filter{Gear: 3}, FilterInput{Time: tm, Gear: []float64{1}}); !errors.Is(err, ErrInput) {
		t.Errorf("short gear: %v", err)
	}
	// Filtered samples are counted, not binned.
	keep, _ := Mask(Filter{Gear: 4}, in)
	r, _ := Bin(Input{X: []float64{0}, Y: []float64{0}, XS: make([]float64, 6), Time: tm, Keep: keep})
	if r.Used != 1 || r.Filtered != 5 {
		t.Errorf("used %d filtered %d", r.Used, r.Filtered)
	}
}
