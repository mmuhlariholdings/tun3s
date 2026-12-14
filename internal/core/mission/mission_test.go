package mission

import (
	"strings"
	"testing"
	"time"
)

// fake is a State with one scalar and one 3×4 table.
type fake struct {
	open   string
	scalar [2]float64 // cur, stock
	table  Table
}

func (f *fake) Open() string { return f.open }

func (f *fake) Scalar(name string) (float64, float64, bool) {
	if name != "Rev limiter" {
		return 0, 0, false
	}
	return f.scalar[0], f.scalar[1], true
}

func (f *fake) Table(name string) (Table, bool) {
	if name != "Boost target" {
		return Table{}, false
	}
	return f.table, true
}

func newFake() *fake {
	stock := [][]float64{
		{1000, 1100, 1200, 1300},
		{1000, 1100, 1200, 1300},
		{1000, 1100, 1200, 1300},
	}
	return &fake{
		scalar: [2]float64{6500, 6500},
		table: Table{
			X: []float64{2000, 3000, 4000, 5000}, Y: []float64{3, 4, 5},
			Cur: clone(stock), Stock: stock,
		},
	}
}

func clone(g [][]float64) [][]float64 {
	out := make([][]float64, len(g))
	for i := range g {
		out[i] = append([]float64(nil), g[i]...)
	}
	return out
}

func f(v float64) *float64 { return &v }

func wantHint(t *testing.T, r Result, part string) {
	t.Helper()
	if r.Done || !strings.Contains(r.Hint, part) {
		t.Errorf("result = %+v, want a hint containing %q", r, part)
	}
}

func TestOpen(t *testing.T) {
	s := newFake()
	g := Goal{Kind: Open, Param: "Speed limiter"}
	wantHint(t, Check(g, s), "Speed limiter")
	s.open = "Rev limiter"
	wantHint(t, Check(g, s), "Rev limiter is open")
	s.open = "Speed limiter"
	if r := Check(g, s); !r.Done {
		t.Errorf("open: %+v", r)
	}
}

func TestScalarChange(t *testing.T) {
	s := newFake()
	g := Goal{Kind: Scalar, Param: "Rev limiter", Change: f(200), Tolerance: 0.5}
	wantHint(t, Check(g, s), "hasn't changed")
	s.scalar[0] = 6600
	wantHint(t, Check(g, s), "100 above stock")
	s.scalar[0] = 6300
	wantHint(t, Check(g, s), "200 below stock")
	s.scalar[0] = 6700
	if r := Check(g, s); !r.Done {
		t.Errorf("scalar: %+v", r)
	}
	if r := Check(Goal{Kind: Scalar, Param: "Nope", Change: f(1)}, s); r.Done || !strings.Contains(r.Hint, "no parameter") {
		t.Errorf("missing: %+v", r)
	}
	if r := Check(Goal{Kind: Scalar, Param: "Rev limiter", Value: f(6700)}, s); !r.Done {
		t.Errorf("value: %+v", r)
	}
}

func TestTablePercentInRegion(t *testing.T) {
	s := newFake()
	g := Goal{
		Kind: TableChange, Param: "Boost target", Percent: f(10), Tolerance: 1,
		Region: Region{XMin: f(3000), YMin: f(4)},
	}
	wantHint(t, Check(g, s), "hasn't changed")

	// Everything +10 %: the cells outside the region changed too.
	for r := range s.table.Cur {
		for c := range s.table.Cur[r] {
			s.table.Cur[r][c] = s.table.Stock[r][c] * 1.1
		}
	}
	wantHint(t, Check(g, s), "outside")

	// Only the region, but +5 %.
	s.table.Cur = clone(s.table.Stock)
	for r := 1; r < 3; r++ {
		for c := 1; c < 4; c++ {
			s.table.Cur[r][c] = s.table.Stock[r][c] * 1.05
		}
	}
	wantHint(t, Check(g, s), "+5.0 %")

	// Right.
	for r := 1; r < 3; r++ {
		for c := 1; c < 4; c++ {
			s.table.Cur[r][c] = s.table.Stock[r][c] * 1.1
		}
	}
	if r := Check(g, s); !r.Done {
		t.Errorf("percent: %+v", r)
	}
}

func TestTableDeltaAndMissedCells(t *testing.T) {
	s := newFake()
	g := Goal{
		Kind: TableChange, Param: "Boost target", Delta: f(-20), Tolerance: 0.5,
		Region: Region{XMin: f(4000), XMax: f(5000), YMax: f(4)},
	}
	s.table.Cur[0][2] -= 20 // one of four cells
	wantHint(t, Check(g, s), "3 cells")
	s.table.Cur[0][3] -= 20
	s.table.Cur[1][2] -= 20
	s.table.Cur[1][3] -= 20
	if r := Check(g, s); !r.Done {
		t.Errorf("delta: %+v", r)
	}
}

func TestSmooth(t *testing.T) {
	s := newFake()
	s.table.Stock = [][]float64{{280, 300, 300, 400, 400, 420}}
	s.table.Cur = clone(s.table.Stock)
	s.table.X, s.table.Y = []float64{1, 2, 3, 4, 5, 6}, []float64{0}
	g := Goal{Kind: Smooth, Param: "Boost target", MaxStep: 40, KeepEnds: true}
	wantHint(t, Check(g, s), "hasn't changed")
	s.table.Cur[0][3] = 380
	wantHint(t, Check(g, s), "80")
	s.table.Cur = [][]float64{{300, 308, 336, 364, 392, 420}}
	wantHint(t, Check(g, s), "ends")
	s.table.Cur = [][]float64{{280, 308, 336, 364, 392, 420}}
	if r := Check(g, s); !r.Done {
		t.Errorf("smooth: %+v", r)
	}
}

func TestBadGoals(t *testing.T) {
	s := newFake()
	for _, g := range []Goal{
		{Kind: "fly"},
		{Kind: TableChange, Param: "Nope", Delta: f(1)},
		{Kind: TableChange, Param: "Boost target"},
		{Kind: Scalar, Param: "Rev limiter"},
	} {
		if r := Check(g, s); r.Done || r.Hint == "" {
			t.Errorf("%+v: %+v", g, r)
		}
	}
	if err := (Mission{ID: "x", Title: "X", Goal: Goal{Kind: Open, Param: "P"}}).Validate(); err != nil {
		t.Error(err)
	}
	for _, m := range []Mission{
		{Title: "X", Goal: Goal{Kind: Open, Param: "P"}},
		{ID: "x", Title: "X", Goal: Goal{Kind: "fly", Param: "P"}},
		{ID: "x", Title: "X", Goal: Goal{Kind: Open}},
		{ID: "x", Title: "X", Goal: Goal{Kind: Scalar, Param: "P"}},
		{ID: "x", Title: "X", Goal: Goal{Kind: Smooth, Param: "P"}},
	} {
		if m.Validate() == nil {
			t.Errorf("%+v should not validate", m)
		}
	}
}

func TestProgress(t *testing.T) {
	var p Progress
	day := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	if p.Done("rev") {
		t.Fatal("nothing done yet")
	}
	if !p.Complete("rev", 90*time.Second, day) {
		t.Error("the first time is a best time")
	}
	if p.Complete("rev", 120*time.Second, day.Add(time.Hour)) {
		t.Error("slower is not a best time")
	}
	if !p.Complete("rev", 60*time.Second, day.Add(2*time.Hour)) {
		t.Error("faster is a best time")
	}
	if r := p.Missions["rev"]; r.Best != 60 || r.Completed != 3 || !p.Done("rev") {
		t.Errorf("record = %+v", r)
	}
	if p.Streak != 1 {
		t.Errorf("streak = %d on one day", p.Streak)
	}
	p.Complete("boost", time.Minute, day.AddDate(0, 0, 1))
	if p.Streak != 2 {
		t.Errorf("streak = %d after the next day", p.Streak)
	}
	p.Complete("boost", time.Minute, day.AddDate(0, 0, 5))
	if p.Streak != 1 {
		t.Errorf("streak = %d after a gap", p.Streak)
	}
}
