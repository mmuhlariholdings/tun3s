// Package finding scans a datalog for the problems a tuner looks for first:
// knock, timing pulled on one cylinder, boost off its target, a wastegate
// at its limit, a lean mixture at full throttle, heat soak and wheelspin
// (ADR-0024 §1). It is plain code over semantic channels, offline and
// deterministic: AI explanations build on its findings rather than
// inventing their own evidence.
package finding

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Kind is what a finding is about.
type Kind string

// The kinds of finding, in the order they are listed at equal severity.
const (
	Knock          Kind = "knock"
	TimingPull     Kind = "timing-pull"
	Lean           Kind = "lean"
	BoostOver      Kind = "boost-over"
	BoostUnder     Kind = "boost-under"
	WastegateLimit Kind = "wastegate-limit"
	HeatSoak       Kind = "heat-soak"
	Wheelspin      Kind = "wheelspin"
)

var kindOrder = []Kind{Knock, TimingPull, Lean, BoostOver, BoostUnder, WastegateLimit, HeatSoak, Wheelspin}

// Severity says how much a finding matters.
type Severity int

// Severities, least first.
const (
	Warn Severity = iota + 1
	Severe
)

func (s Severity) String() string {
	if s == Severe {
		return "severe"
	}
	return "warning"
}

// Window is one stretch of the log where a finding showed, with the
// conditions at its worst sample. RPM and Load are NaN when the log has
// no such channel; Gear is 0.
type Window struct {
	From, To  float64 // seconds
	RPM, Load float64
	Gear      int
}

// Finding is one problem, with the windows it showed in.
type Finding struct {
	Kind     Kind
	Severity Severity
	Cylinder int // 0 when the finding isn't about one cylinder
	Title    string
	Detail   string
	Windows  []Window
	Channels []string // the semantic channels it rests on
	Peak     float64  // the worst value, in Unit
	Unit     string
}

// Skip is a check that couldn't run, and the channels it needed.
type Skip struct {
	Kind    Kind
	Missing []string
}

// Result is a scan's findings, worst first, and the checks it skipped.
type Result struct {
	Findings []Finding
	Skipped  []Skip
	Pulls    int      // full-throttle pulls found
	PullSpan []Window // each pull, with the conditions at its highest rpm
}

// Input is a log as semantic channels (datalog.Semantic): "rpm", "load",
// "knock_cyl[3]" and so on. A channel whose length differs from Time is
// treated as missing. NaN samples are ignored.
type Input struct {
	Time []float64
	Ch   map[string][]float64
}

// Thresholds are the limits the checks use. Defaults returns starting
// values; they are placeholders until checked against real logs (SPEC
// open question 1).
type Thresholds struct {
	KnockDeg, KnockSevereDeg       float64 // retard, degrees
	TimingSpreadDeg, TimingSevere  float64 // below the other cylinders' mean
	BoostUnderPct, BoostUnderSev   float64 // percent of target
	BoostOverPct, BoostOverSev     float64
	BoostUnderSecs, BoostOverSecs  float64 // minimum duration
	BoostActive                    float64 // target ≥ this fraction of the log's highest target
	WGDCMax, WGDCSecs              float64 // percent, seconds
	LeanLambda, LeanSevere         float64
	LeanSecs                       float64
	WOT                            float64 // throttle percent counted as full
	WOTLoad                        float64 // without throttle: fraction of the highest load
	PullSecs                       float64 // a pull is full throttle for at least this long
	IATHigh, IATSevere, IATRise    float64 // °C
	SpinRatio, SpinSecs, SpinSpeed float64 // rpm/speed over the gear's median ratio; min speed
	MergeSecs                      float64 // windows closer than this merge
	Stoich                         float64 // AFR of lambda 1, for logs with AFR only
}

// Defaults returns the starting thresholds.
func Defaults() Thresholds {
	return Thresholds{
		KnockDeg: 1, KnockSevereDeg: 3,
		TimingSpreadDeg: 2, TimingSevere: 5,
		BoostUnderPct: 10, BoostUnderSev: 20,
		BoostOverPct: 8, BoostOverSev: 15,
		BoostUnderSecs: 0.5, BoostOverSecs: 0.3,
		BoostActive: 0.5,
		WGDCMax:     95, WGDCSecs: 0.5,
		LeanLambda: 0.90, LeanSevere: 0.95, LeanSecs: 0.3,
		WOT: 80, WOTLoad: 0.8, PullSecs: 1,
		IATHigh: 60, IATSevere: 70, IATRise: 10,
		SpinRatio: 1.15, SpinSecs: 0.2, SpinSpeed: 5,
		MergeSecs: 0.3,
		Stoich:    14.7,
	}
}

// scan holds what every check shares.
type scan struct {
	in  Input
	th  Thresholds
	n   int
	res Result
}

// Scan runs every check that the log's channels allow.
func Scan(in Input, th Thresholds) Result {
	s := &scan{in: in, th: th, n: len(in.Time)}
	if s.n == 0 {
		return Result{}
	}
	wot := s.fullThrottle()
	pulls := s.runs(wot, th.PullSecs)
	s.res.Pulls = len(pulls)
	if rpm := s.ch("rpm"); rpm != nil {
		s.res.PullSpan, _ = s.windows(pulls, func(i int) float64 { return nan0(rpm[i]) })
	} else {
		s.res.PullSpan, _ = s.windows(pulls, func(int) float64 { return 0 })
	}
	s.knock()
	s.timing()
	s.lean(wot)
	s.boost()
	s.heat(wot)
	s.spin()
	sort.SliceStable(s.res.Findings, func(i, j int) bool {
		a, b := s.res.Findings[i], s.res.Findings[j]
		if a.Severity != b.Severity {
			return a.Severity > b.Severity
		}
		if ka, kb := rank(a.Kind), rank(b.Kind); ka != kb {
			return ka < kb
		}
		return a.Cylinder < b.Cylinder
	})
	return s.res
}

func rank(k Kind) int {
	for i, o := range kindOrder {
		if o == k {
			return i
		}
	}
	return len(kindOrder)
}

// ch returns a usable channel: present, as long as Time, with a value.
func (s *scan) ch(name string) []float64 {
	v := s.in.Ch[name]
	if len(v) != s.n {
		return nil
	}
	for _, x := range v {
		if !math.IsNaN(x) {
			return v
		}
	}
	return nil
}

func (s *scan) skip(k Kind, missing ...string) {
	s.res.Skipped = append(s.res.Skipped, Skip{Kind: k, Missing: missing})
}

// cylinders lists the numbered channels base_cyl[n] the log has, by n.
func (s *scan) cylinders(base string) map[int][]float64 {
	out := map[int][]float64{}
	prefix := base + "_cyl["
	for name := range s.in.Ch {
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, "]") {
			continue
		}
		n, err := strconv.Atoi(name[len(prefix) : len(name)-1])
		if v := s.ch(name); err == nil && n > 0 && v != nil {
			out[n] = v
		}
	}
	return out
}

func sortedKeys(m map[int][]float64) []int {
	var ks []int
	for k := range m {
		ks = append(ks, k)
	}
	sort.Ints(ks)
	return ks
}

// fullThrottle marks full-throttle samples: throttle at WOT, or without a
// throttle channel, load near the log's highest. Nil when neither exists.
func (s *scan) fullThrottle() []bool {
	if thr := s.ch("throttle"); thr != nil {
		return s.mask(func(i int) bool { return thr[i] >= s.th.WOT })
	}
	if load := s.ch("load"); load != nil {
		hi := maxOf(load)
		return s.mask(func(i int) bool { return load[i] >= s.th.WOTLoad*hi })
	}
	return nil
}

func (s *scan) mask(f func(i int) bool) []bool {
	m := make([]bool, s.n)
	for i := range m {
		m[i] = f(i)
	}
	return m
}

// run is a stretch of samples i..j (inclusive).
type run struct{ i, j int }

// runs finds stretches where m holds, merges those closer than MergeSecs,
// and keeps those lasting at least minSecs.
func (s *scan) runs(m []bool, minSecs float64) []run {
	if m == nil {
		return nil
	}
	var rs []run
	for i := 0; i < s.n; i++ {
		if !m[i] {
			continue
		}
		j := i
		for j+1 < s.n && m[j+1] {
			j++
		}
		if k := len(rs) - 1; k >= 0 && s.in.Time[i]-s.in.Time[rs[k].j] <= s.th.MergeSecs {
			rs[k].j = j
		} else {
			rs = append(rs, run{i, j})
		}
		i = j
	}
	out := rs[:0]
	for _, r := range rs {
		if s.in.Time[r.j]-s.in.Time[r.i] >= minSecs-1e-9 {
			out = append(out, r)
		}
	}
	return out
}

// windows turns runs into windows, each with the conditions at its worst
// sample by score, and returns the worst score overall.
func (s *scan) windows(rs []run, score func(i int) float64) ([]Window, float64) {
	rpm, load, gear := s.ch("rpm"), s.ch("load"), s.ch("gear")
	at := func(v []float64, i int) float64 {
		if v == nil {
			return math.NaN()
		}
		return v[i]
	}
	var ws []Window
	peak := math.Inf(-1)
	for _, r := range rs {
		worst := r.i
		for i := r.i; i <= r.j; i++ {
			if score(i) > score(worst) {
				worst = i
			}
		}
		peak = math.Max(peak, score(worst))
		w := Window{From: s.in.Time[r.i], To: s.in.Time[r.j], RPM: at(rpm, worst), Load: at(load, worst)}
		if g := at(gear, worst); !math.IsNaN(g) {
			w.Gear = int(math.Round(g))
		}
		ws = append(ws, w)
	}
	return ws, peak
}

func (s *scan) add(f Finding) { s.res.Findings = append(s.res.Findings, f) }

// --- the checks ------------------------------------------------------------------

func (s *scan) knock() {
	cyls := s.cylinders("knock")
	if len(cyls) == 0 {
		if v := s.ch("knock"); v != nil {
			cyls = map[int][]float64{0: v}
		} else {
			s.skip(Knock, "knock_cyl[n] or knock")
			return
		}
	}
	for _, c := range sortedKeys(cyls) {
		v := cyls[c]
		score := func(i int) float64 { return abs(v[i]) }
		rs := s.runs(s.mask(func(i int) bool { return score(i) >= s.th.KnockDeg }), 0)
		if len(rs) == 0 {
			continue
		}
		ws, peak := s.windows(rs, score)
		title, ch := "Knock", "knock"
		if c > 0 {
			title, ch = fmt.Sprintf("Knock on cylinder %d", c), fmt.Sprintf("knock_cyl[%d]", c)
		}
		s.add(Finding{
			Kind: Knock, Severity: sev(peak >= s.th.KnockSevereDeg), Cylinder: c, Title: title,
			Detail:  fmt.Sprintf("Up to %s° of retard, %s.", num(peak, 1), times(len(ws))),
			Windows: ws, Channels: []string{ch}, Peak: peak, Unit: "°",
		})
	}
}

func (s *scan) timing() {
	cyls := s.cylinders("timing")
	if len(cyls) < 2 {
		s.skip(TimingPull, "timing_cyl[n] for two or more cylinders")
		return
	}
	keys := sortedKeys(cyls)
	for _, c := range keys {
		pull := func(i int) float64 {
			sum, n := 0.0, 0
			for _, o := range keys {
				if x := cyls[o][i]; o != c && !math.IsNaN(x) {
					sum += x
					n++
				}
			}
			if n == 0 || math.IsNaN(cyls[c][i]) {
				return 0
			}
			return sum/float64(n) - cyls[c][i]
		}
		rs := s.runs(s.mask(func(i int) bool { return pull(i) >= s.th.TimingSpreadDeg }), 0)
		if len(rs) == 0 {
			continue
		}
		ws, peak := s.windows(rs, pull)
		s.add(Finding{
			Kind: TimingPull, Severity: sev(peak >= s.th.TimingSevere), Cylinder: c,
			Title:   fmt.Sprintf("Timing pulled on cylinder %d", c),
			Detail:  fmt.Sprintf("Up to %s° less advance than the other cylinders, %s.", num(peak, 1), times(len(ws))),
			Windows: ws, Channels: []string{fmt.Sprintf("timing_cyl[%d]", c)}, Peak: peak, Unit: "°",
		})
	}
}

// lambdaChannel is lambda, or AFR over stoich when the log has only AFR.
func (s *scan) lambdaChannel() (v []float64, afr bool) {
	if v := s.ch("lambda"); v != nil {
		return v, false
	}
	a := s.ch("afr")
	if a == nil {
		return nil, false
	}
	v = make([]float64, len(a))
	for i, x := range a {
		v[i] = x / s.th.Stoich
	}
	return v, true
}

func (s *scan) lean(wot []bool) {
	lam, afr := s.lambdaChannel()
	switch {
	case lam == nil:
		s.skip(Lean, "lambda or afr")
		return
	case wot == nil:
		s.skip(Lean, "throttle or load")
		return
	}
	score := func(i int) float64 {
		if math.IsNaN(lam[i]) {
			return 0
		}
		return lam[i]
	}
	rs := s.runs(s.mask(func(i int) bool { return wot[i] && score(i) > s.th.LeanLambda }), s.th.LeanSecs)
	if len(rs) == 0 {
		return
	}
	ws, peak := s.windows(rs, score)
	what, ch := fmt.Sprintf("Lambda up to %s", num(peak, 2)), "lambda"
	if afr {
		what, ch = fmt.Sprintf("AFR up to %s (lambda %s, taking stoichiometric as %s)", num(peak*s.th.Stoich, 1), num(peak, 2), num(s.th.Stoich, 1)), "afr"
	}
	s.add(Finding{
		Kind: Lean, Severity: sev(peak >= s.th.LeanSevere), Title: "Lean at full throttle",
		Detail:  fmt.Sprintf("%s at full throttle, leaner than %s, %s.", what, num(s.th.LeanLambda, 2), times(len(ws))),
		Windows: ws, Channels: []string{ch}, Peak: peak, Unit: "λ",
	})
}

func (s *scan) boost() {
	act, tgt := s.ch("boost_actual"), s.ch("boost_target")
	if act == nil || tgt == nil {
		var miss []string
		if tgt == nil {
			miss = append(miss, "boost_target")
		}
		if act == nil {
			miss = append(miss, "boost_actual")
		}
		s.skip(BoostUnder, miss...)
		s.skip(BoostOver, miss...)
		s.skip(WastegateLimit, miss...)
		return
	}
	floor := s.th.BoostActive * maxOf(tgt)
	active := func(i int) bool {
		return !math.IsNaN(act[i]) && !math.IsNaN(tgt[i]) && tgt[i] > 0 && tgt[i] >= floor
	}
	errPct := func(i int) float64 {
		if !active(i) {
			return 0
		}
		return (act[i] - tgt[i]) / tgt[i] * 100
	}
	under := func(i int) float64 { return -errPct(i) }
	if rs := s.runs(s.mask(func(i int) bool { return under(i) >= s.th.BoostUnderPct }), s.th.BoostUnderSecs); len(rs) > 0 {
		ws, peak := s.windows(rs, under)
		s.add(Finding{
			Kind: BoostUnder, Severity: sev(peak >= s.th.BoostUnderSev), Title: "Boost under target",
			Detail:  fmt.Sprintf("Up to %s%% below target, %s, the longest for %s s.", num(peak, 0), times(len(ws)), num(longest(ws), 1)),
			Windows: ws, Channels: []string{"boost_actual", "boost_target"}, Peak: peak, Unit: "%",
		})
	}
	if rs := s.runs(s.mask(func(i int) bool { return errPct(i) >= s.th.BoostOverPct }), s.th.BoostOverSecs); len(rs) > 0 {
		ws, peak := s.windows(rs, errPct)
		s.add(Finding{
			Kind: BoostOver, Severity: sev(peak >= s.th.BoostOverSev), Title: "Boost over target",
			Detail:  fmt.Sprintf("Up to %s%% above target, %s.", num(peak, 0), times(len(ws))),
			Windows: ws, Channels: []string{"boost_actual", "boost_target"}, Peak: peak, Unit: "%",
		})
	}
	wg := s.ch("wgdc")
	if wg == nil {
		s.skip(WastegateLimit, "wgdc")
		return
	}
	duty := func(i int) float64 {
		if math.IsNaN(wg[i]) {
			return 0
		}
		return wg[i]
	}
	if rs := s.runs(s.mask(func(i int) bool { return duty(i) >= s.th.WGDCMax && under(i) > 0 }), s.th.WGDCSecs); len(rs) > 0 {
		ws, peak := s.windows(rs, duty)
		s.add(Finding{
			Kind: WastegateLimit, Severity: Warn, Title: "Wastegate at its limit",
			Detail:  fmt.Sprintf("Duty up to %s%% while boost was under target, %s: the turbo may have no more to give there.", num(peak, 0), times(len(ws))),
			Windows: ws, Channels: []string{"wgdc", "boost_actual", "boost_target"}, Peak: peak, Unit: "%",
		})
	}
}

func (s *scan) heat(wot []bool) {
	iat := s.ch("iat")
	if iat == nil {
		s.skip(HeatSoak, "iat")
		return
	}
	hi := maxOf(iat)
	pulls := s.runs(wot, s.th.PullSecs)
	rise, first, last := 0.0, 0.0, 0.0
	if len(pulls) >= 2 {
		first = meanOf(iat[pulls[0].i : pulls[0].j+1])
		last = meanOf(iat[pulls[len(pulls)-1].i : pulls[len(pulls)-1].j+1])
		rise = last - first
	}
	if hi < s.th.IATHigh && rise < s.th.IATRise {
		return
	}
	var parts []string
	if rise >= s.th.IATRise {
		parts = append(parts, fmt.Sprintf("Intake air rose from %s °C on average in the first pull to %s °C in the last (%d pulls)", num(first, 1), num(last, 1), len(pulls)))
	}
	parts = append(parts, fmt.Sprintf("it peaked at %s °C", num(hi, 1)))
	detail := strings.Join(parts, "; ") + ". Hot intake air means less power and more knock."
	detail = strings.ToUpper(detail[:1]) + detail[1:]
	score := func(i int) float64 { return iat[i] }
	var ws []Window
	if len(pulls) > 0 {
		ws, _ = s.windows(pulls[len(pulls)-1:], score)
	} else {
		ws, _ = s.windows([]run{{0, s.n - 1}}, score)
	}
	s.add(Finding{
		Kind: HeatSoak, Severity: sev(hi >= s.th.IATSevere), Title: "Intake temperature rising",
		Detail: detail, Windows: ws, Channels: []string{"iat"}, Peak: hi, Unit: "°C",
	})
}

func (s *scan) spin() {
	rpm, speed, gear := s.ch("rpm"), s.ch("speed"), s.ch("gear")
	var miss []string
	for name, v := range map[string][]float64{"rpm": rpm, "speed": speed, "gear": gear} {
		if v == nil {
			miss = append(miss, name)
		}
	}
	if len(miss) > 0 {
		sort.Strings(miss)
		s.skip(Wheelspin, miss...)
		return
	}
	ok := func(i int) bool {
		return !math.IsNaN(rpm[i]) && !math.IsNaN(gear[i]) && !math.IsNaN(speed[i]) && speed[i] > s.th.SpinSpeed && gear[i] >= 1
	}
	ratios := map[int][]float64{}
	for i := range s.n {
		if ok(i) {
			g := int(math.Round(gear[i]))
			ratios[g] = append(ratios[g], rpm[i]/speed[i])
		}
	}
	median := map[int]float64{}
	for g, r := range ratios {
		sort.Float64s(r)
		median[g] = r[len(r)/2]
	}
	excess := func(i int) float64 {
		if !ok(i) {
			return 0
		}
		m := median[int(math.Round(gear[i]))]
		if m <= 0 {
			return 0
		}
		return rpm[i]/speed[i]/m - 1
	}
	rs := s.runs(s.mask(func(i int) bool { return excess(i) >= s.th.SpinRatio-1 }), s.th.SpinSecs)
	if len(rs) == 0 {
		return
	}
	ws, peak := s.windows(rs, excess)
	s.add(Finding{
		Kind: Wheelspin, Severity: Warn, Title: "Wheelspin",
		Detail:  fmt.Sprintf("Engine speed ran up to %s%% ahead of road speed for its gear, %s.", num(peak*100, 0), times(len(ws))),
		Windows: ws, Channels: []string{"rpm", "speed", "gear"}, Peak: peak * 100, Unit: "%",
	})
}

// --- helpers -----------------------------------------------------------------------

func sev(severe bool) Severity {
	if severe {
		return Severe
	}
	return Warn
}

func nan0(x float64) float64 {
	if math.IsNaN(x) {
		return 0
	}
	return x
}

func abs(x float64) float64 {
	if math.IsNaN(x) {
		return 0
	}
	return math.Abs(x)
}

func maxOf(v []float64) float64 {
	hi := math.Inf(-1)
	for _, x := range v {
		if !math.IsNaN(x) {
			hi = math.Max(hi, x)
		}
	}
	return hi
}

func meanOf(v []float64) float64 {
	sum, n := 0.0, 0
	for _, x := range v {
		if !math.IsNaN(x) {
			sum += x
			n++
		}
	}
	if n == 0 {
		return math.NaN()
	}
	return sum / float64(n)
}

func longest(ws []Window) float64 {
	l := 0.0
	for _, w := range ws {
		l = math.Max(l, w.To-w.From)
	}
	return l
}

func times(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}

// num formats x with at most dec decimals, dropping trailing zeros.
func num(x float64, dec int) string {
	s := strconv.FormatFloat(x, 'f', dec, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}
