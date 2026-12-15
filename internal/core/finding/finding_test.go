package finding

import (
	"math"
	"strings"
	"testing"
)

// pull builds a 10 Hz log of n samples: a wide-open-throttle pull in 3rd
// gear from 2000 rpm, with boost on target, lambda 0.80, no knock and
// even timing on four cylinders. Tests then break one thing at a time.
func pull(n int) Input {
	in := Input{Ch: map[string][]float64{}}
	col := func(name string, f func(i int) float64) {
		v := make([]float64, n)
		for i := range v {
			v[i] = f(i)
		}
		in.Ch[name] = v
	}
	in.Time = make([]float64, n)
	for i := range in.Time {
		in.Time[i] = float64(i) / 10
	}
	col("rpm", func(i int) float64 { return 2000 + 40*float64(i) })
	col("load", func(i int) float64 { return min(100, 40+float64(i)) })
	col("throttle", func(int) float64 { return 100 })
	col("boost_target", func(int) float64 { return 2000 })
	col("boost_actual", func(int) float64 { return 2000 })
	col("wgdc", func(int) float64 { return 60 })
	col("lambda", func(int) float64 { return 0.80 })
	col("iat", func(int) float64 { return 35 })
	col("gear", func(int) float64 { return 3 })
	col("speed", func(i int) float64 { return (2000 + 40*float64(i)) / 50 })
	for c := 1; c <= 4; c++ {
		col(cyl("timing", c), func(int) float64 { return 12 })
		col(cyl("knock", c), func(int) float64 { return 0 })
	}
	return in
}

func cyl(base string, c int) string { return base + "_cyl[" + string(rune('0'+c)) + "]" }

// set overwrites samples i0..i1 (inclusive) of a channel.
func set(in Input, name string, i0, i1 int, v float64) {
	for i := i0; i <= i1; i++ {
		in.Ch[name][i] = v
	}
}

func only(t *testing.T, r Result, k Kind) Finding {
	t.Helper()
	if len(r.Findings) != 1 || r.Findings[0].Kind != k {
		t.Fatalf("want one %s finding, got %+v", k, r.Findings)
	}
	return r.Findings[0]
}

func TestCleanLogHasNoFindings(t *testing.T) {
	r := Scan(pull(100), Defaults())
	if len(r.Findings) != 0 {
		t.Fatalf("clean log: %+v", r.Findings)
	}
	if len(r.Skipped) != 0 {
		t.Errorf("every check should run: %+v", r.Skipped)
	}
	if r.Pulls != 1 || len(r.PullSpan) != 1 || r.PullSpan[0].From != 0 || r.PullSpan[0].To != 9.9 || r.PullSpan[0].RPM != 5960 {
		t.Errorf("pulls = %d %+v", r.Pulls, r.PullSpan)
	}
}

func TestKnock(t *testing.T) {
	in := pull(100)
	set(in, cyl("knock", 3), 50, 54, -2.5) // a correction: negative retard
	set(in, cyl("knock", 3), 70, 72, -3.5)
	f := only(t, Scan(in, Defaults()), Knock)
	if f.Cylinder != 3 || len(f.Windows) != 2 || f.Severity != Severe || f.Peak != 3.5 {
		t.Fatalf("%+v", f)
	}
	if w := f.Windows[0]; w.From != 5.0 || w.To != 5.4 || w.RPM != 4000 || w.Load != 90 {
		t.Errorf("first window %+v", w)
	}
	if !strings.Contains(f.Title, "cylinder 3") || !strings.Contains(f.Detail, "3.5°") {
		t.Errorf("%q / %q", f.Title, f.Detail)
	}
	// Below the threshold is noise.
	in = pull(100)
	set(in, cyl("knock", 1), 50, 54, 0.5)
	if r := Scan(in, Defaults()); len(r.Findings) != 0 {
		t.Errorf("0.5° counted: %+v", r.Findings)
	}
}

func TestKnockWithoutCylinders(t *testing.T) {
	in := pull(100)
	for c := 1; c <= 4; c++ {
		delete(in.Ch, cyl("knock", c))
		delete(in.Ch, cyl("timing", c))
	}
	in.Ch["knock"] = make([]float64, 100)
	set(in, "knock", 30, 35, 2)
	f := only(t, Scan(in, Defaults()), Knock)
	if f.Cylinder != 0 || f.Severity != Warn || !strings.Contains(f.Title, "Knock") {
		t.Errorf("%+v", f)
	}
}

func TestTimingPulledOnOneCylinder(t *testing.T) {
	in := pull(100)
	set(in, cyl("timing", 2), 60, 66, 8.5)
	f := only(t, Scan(in, Defaults()), TimingPull)
	if f.Cylinder != 2 || f.Peak != 3.5 || len(f.Windows) != 1 {
		t.Fatalf("%+v", f)
	}
}

func TestBoost(t *testing.T) {
	in := pull(100)
	set(in, "boost_actual", 40, 59, 1700) // 15 % under for 2 s
	set(in, "wgdc", 40, 59, 98)
	r := Scan(in, Defaults())
	if len(r.Findings) != 2 || r.Findings[0].Kind != BoostUnder || r.Findings[1].Kind != WastegateLimit {
		t.Fatalf("%+v", r.Findings)
	}
	if f := r.Findings[0]; f.Peak != 15 || f.Unit != "%" || f.Windows[0].From != 4 || f.Windows[0].To != 5.9 {
		t.Errorf("under %+v", f)
	}

	in = pull(100)
	set(in, "boost_actual", 20, 24, 2400) // 20 % over
	f := only(t, Scan(in, Defaults()), BoostOver)
	if f.Severity != Severe || f.Peak != 20 {
		t.Errorf("over %+v", f)
	}

	// A blip shorter than the minimum is ignored; so is spool-up, where
	// the target itself is low.
	in = pull(100)
	set(in, "boost_actual", 20, 21, 1500)
	set(in, "boost_target", 0, 9, 600)
	set(in, "boost_actual", 0, 9, 300)
	if r := Scan(in, Defaults()); len(r.Findings) != 0 {
		t.Errorf("blip or spool counted: %+v", r.Findings)
	}
}

func TestLean(t *testing.T) {
	in := pull(100)
	set(in, "lambda", 80, 89, 0.97)
	f := only(t, Scan(in, Defaults()), Lean)
	if f.Severity != Severe || f.Peak != 0.97 {
		t.Errorf("%+v", f)
	}
	// Lean at part throttle is cruise, not a finding.
	in = pull(100)
	set(in, "throttle", 80, 89, 20)
	set(in, "lambda", 80, 89, 1.0)
	if r := Scan(in, Defaults()); len(r.Findings) != 0 {
		t.Errorf("cruise counted: %+v", r.Findings)
	}
	// AFR stands in for lambda, as petrol.
	in = pull(100)
	in.Ch["afr"] = in.Ch["lambda"]
	delete(in.Ch, "lambda")
	for i := range in.Ch["afr"] {
		in.Ch["afr"][i] = 11.8
	}
	set(in, "afr", 80, 89, 13.5)
	f = only(t, Scan(in, Defaults()), Lean)
	if math.Abs(f.Peak-13.5/14.7) > 1e-9 || !strings.Contains(f.Detail, "AFR") {
		t.Errorf("afr %+v", f)
	}
}

func TestHeatSoak(t *testing.T) {
	// Two pulls with a lift between; intake temperature climbs.
	in := pull(200)
	set(in, "throttle", 90, 109, 10)
	for i := range in.Ch["iat"] {
		in.Ch["iat"][i] = 35 + 0.15*float64(i)
	}
	r := Scan(in, Defaults())
	f := only(t, r, HeatSoak)
	if r.Pulls != 2 || f.Severity != Warn || !strings.Contains(f.Detail, "pull") {
		t.Errorf("pulls %d, %+v", r.Pulls, f)
	}
}

func TestWheelspin(t *testing.T) {
	in := pull(100)
	// rpm flares while speed doesn't follow.
	for i := 30; i <= 34; i++ {
		in.Ch["rpm"][i] += 900
	}
	f := only(t, Scan(in, Defaults()), Wheelspin)
	if f.Windows[0].From != 3.0 || f.Windows[0].Gear != 3 {
		t.Errorf("%+v", f)
	}
}

func TestSkippedChecksNameTheChannels(t *testing.T) {
	in := Input{Time: []float64{0, 0.1}, Ch: map[string][]float64{"rpm": {2000, 2100}}}
	r := Scan(in, Defaults())
	want := map[Kind]string{Knock: "knock", BoostUnder: "boost_target", Lean: "lambda", HeatSoak: "iat", Wheelspin: "speed"}
	got := map[Kind]string{}
	for _, s := range r.Skipped {
		got[s.Kind] = strings.Join(s.Missing, " ")
	}
	for k, ch := range want {
		if !strings.Contains(got[k], ch) {
			t.Errorf("%s skipped for %q, want it to name %q", k, got[k], ch)
		}
	}
}

func TestNaNAndShortChannels(t *testing.T) {
	in := pull(100)
	set(in, "lambda", 80, 89, math.NaN())
	in.Ch["iat"] = []float64{1, 2} // wrong length: unusable, skipped
	r := Scan(in, Defaults())
	if len(r.Findings) != 0 {
		t.Errorf("%+v", r.Findings)
	}
	skippedHeat := false
	for _, s := range r.Skipped {
		skippedHeat = skippedHeat || s.Kind == HeatSoak
	}
	if !skippedHeat {
		t.Error("a short channel should skip its check")
	}
	if r := Scan(Input{}, Defaults()); len(r.Findings) != 0 {
		t.Error("empty input")
	}
}

func TestOrderAndSummary(t *testing.T) {
	in := pull(100)
	set(in, "lambda", 80, 89, 0.93)       // warn
	set(in, cyl("knock", 1), 50, 54, -4)  // severe
	set(in, "boost_actual", 20, 24, 2400) // severe
	r := Scan(in, Defaults())
	if len(r.Findings) != 3 || r.Findings[0].Severity != Severe || r.Findings[2].Severity != Warn {
		t.Fatalf("order: %+v", r.Findings)
	}
	if r.Findings[0].Kind != Knock {
		t.Errorf("knock first among severe, got %s", r.Findings[0].Kind)
	}
	if s := r.Findings[0].Severity.String(); s != "severe" {
		t.Errorf("severity %q", s)
	}
}
