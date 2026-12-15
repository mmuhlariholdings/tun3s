package app

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
	"github.com/mmuhlariholdings/tun3s/internal/core/finding"
)

// aiLogSystem is the system prompt for log troubleshooting (ADR-0024 §1).
const aiLogSystem = `You help people read datalogs from their own car in tun3s, a calibration editor for TunerPro definitions. You get a summary of one log: the channels it has, each full-throttle pull, the problems tun3s's offline checks found with the samples around them, and the names of parameters in the car's definition that may be related. You never get the whole log or the ROM.

For each finding, explain what it most likely means, the usual causes (in the tune, the hardware, the fuel or the conditions), and what to check or log next. Name the related parameters a tuner would look at, saying how sure you are, since definitions name things differently between ECUs. Point out anything else in the summaries that looks wrong, and say what this log can't tell. The checks use generic thresholds, so a finding can be harmless on some cars; say so when it may be.

Don't propose specific new values, and don't judge whether a tune is safe: say what to check instead. Keep it short: a list per finding, in plain text or simple Markdown.`

// Limits that keep a log request readable.
const (
	maxEventWindows = 12 // finding windows with samples
	maxWindowRows   = 24 // samples per window
	maxRelated      = 30 // related parameters listed
)

// relatedFamilies are the parameter families each kind of finding points to.
var relatedFamilies = map[finding.Kind][]explain.Family{
	finding.Knock:          {explain.Ignition, explain.Knock},
	finding.TimingPull:     {explain.Ignition, explain.Knock},
	finding.Lean:           {explain.Fuel},
	finding.BoostOver:      {explain.Boost},
	finding.BoostUnder:     {explain.Boost},
	finding.WastegateLimit: {explain.Boost},
	finding.HeatSoak:       {explain.Ignition},
	finding.Wheelspin:      {explain.Torque, explain.Boost, explain.Pedal},
}

// PromptLog asks what a log shows. It sends a summary, never the whole
// log: the channels mapped, each pull's ranges, the findings with up to
// maxWindowRows samples around each, and, with a session, the names of
// parameters in the related families. No file names or paths are sent.
// s may be nil for a log opened on its own.
func PromptLog(l *Log, r finding.Result, s *Session, vehicle string) AIRequest {
	var b strings.Builder
	logSummary(&b, l, r, s, vehicle)
	if s != nil && s.Def != nil {
		writeRelated(&b, s.Def, r)
	}
	if len(r.Findings) == 0 {
		b.WriteString("\nWhat does this log show? tun3s's checks found nothing: look at the pull summaries and say whether anything looks off, and what else would be worth logging.")
	} else {
		b.WriteString("\nWhat does this log show? For each finding, explain what it most likely means, the usual causes and what to check or log next, and which related parameters a tuner would look at. Say what this log can't tell.")
	}
	return AIRequest{Title: "Troubleshoot this log", System: aiLogSystem, Prompt: b.String()}
}

// logSummary writes the vehicle, the log's channels, pulls and findings
// with the samples around them: what every log request starts with.
func logSummary(b *strings.Builder, l *Log, r finding.Result, s *Session, vehicle string) {
	if s != nil && s.Def != nil {
		header(b, s.Def, vehicle)
	} else if vehicle != "" {
		fmt.Fprintf(b, "Vehicle: %s\n\n", vehicle)
	}
	f := l.Frame
	fmt.Fprintf(b, "Datalog: %s s, %d samples", fnum(f.Duration(), 1), f.Len())
	if f.TimeSynthetic {
		b.WriteString(" (no time column: times are sample numbers)")
	}
	if l.Profile.Name != "" {
		fmt.Fprintf(b, "; columns mapped with tun3s's %s profile", l.Profile.Name)
	}
	b.WriteString("\n")
	writeChannels(b, l)
	if len(r.Skipped) > 0 {
		b.WriteString("Checks not run, for lack of channels:\n")
		for _, sk := range r.Skipped {
			fmt.Fprintf(b, "- %s: needs %s\n", sk.Kind, strings.Join(sk.Missing, ", "))
		}
	}
	writePulls(b, l, r)
	if len(r.Findings) == 0 {
		b.WriteString("\ntun3s's checks found nothing in this log.\n")
	} else {
		fmt.Fprintf(b, "\nFindings from tun3s's offline checks (%d), worst first:\n", len(r.Findings))
		for _, fd := range r.Findings {
			fmt.Fprintf(b, "- [%s] %s: %s\n  at %s\n", fd.Severity, fd.Title, fd.Detail, windowList(fd.Windows))
		}
		writeEventSamples(b, l, r)
	}
}

// writeChannels lists the mapped semantic channels with their columns.
func writeChannels(b *strings.Builder, l *Log) {
	var sems []string
	for sem := range l.Mapping {
		sems = append(sems, sem)
	}
	sort.Strings(sems)
	if len(sems) == 0 {
		b.WriteString("No columns could be mapped to known channels.\n")
		return
	}
	b.WriteString("Channels: ")
	for i, sem := range sems {
		c := l.Frame.Channels[l.Mapping[sem]]
		if i > 0 {
			b.WriteString("; ")
		}
		fmt.Fprintf(b, "%s (%s%s)", sem, oneLine(c.Name), unitIn(c.Unit))
	}
	b.WriteString("\n")
}

func unitIn(u string) string {
	if u == "" {
		return ""
	}
	return ", " + u
}

// pullStats are the channels summarised per pull, with how.
var pullStats = []struct{ sem, how string }{
	{"boost_target", "max"},
	{"boost_actual", "max"},
	{"wgdc", "max"},
	{"lambda", "range"},
	{"afr", "range"},
	{"iat", "range"},
	{"timing", "range"},
	{"knock", "absmax"},
}

// writePulls summarises each full-throttle pull.
func writePulls(b *strings.Builder, l *Log, r finding.Result) {
	if len(r.PullSpan) == 0 {
		b.WriteString("\nNo full-throttle pulls found (full throttle for at least a second).\n")
		return
	}
	b.WriteString("\nFull-throttle pulls:\n")
	for n, p := range r.PullSpan {
		i, j := l.Frame.Span(p.From, p.To+1e-9)
		fmt.Fprintf(b, "- Pull %d: %s–%s s", n+1, fnum(p.From, 1), fnum(p.To, 1))
		if p.Gear > 0 {
			fmt.Fprintf(b, ", gear %d", p.Gear)
		}
		if idx, ok := l.Mapping["rpm"]; ok {
			if lo, hi, ok := l.Frame.Channels[idx].RangeIn(i, j); ok {
				fmt.Fprintf(b, ", %s–%s rpm", fnum(lo, 0), fnum(hi, 0))
			}
		}
		for _, st := range pullStats {
			if v := statText(l, st.sem, st.how, i, j); v != "" {
				fmt.Fprintf(b, ", %s %s", st.sem, v)
			}
		}
		for _, base := range []string{"knock_cyl", "timing_cyl"} {
			if v := cylinderText(l, base, i, j); v != "" {
				fmt.Fprintf(b, ", %s", v)
			}
		}
		b.WriteString("\n")
	}
}

// statText summarises one channel over samples i..j-1.
func statText(l *Log, sem, how string, i, j int) string {
	idx, mapped := l.Mapping[sem]
	if !mapped {
		return ""
	}
	c := l.Frame.Channels[idx]
	lo, hi, ok := c.RangeIn(i, j)
	if !ok {
		return ""
	}
	dec := datalogDecimals(c)
	switch how {
	case "max":
		return "max " + fnum(hi, dec) + unitSp(c.Unit)
	case "absmax":
		return "max " + fnum(math.Max(math.Abs(lo), math.Abs(hi)), dec) + unitSp(c.Unit)
	}
	if fnum(lo, dec) == fnum(hi, dec) {
		return fnum(lo, dec) + unitSp(c.Unit)
	}
	return fnum(lo, dec) + "–" + fnum(hi, dec) + unitSp(c.Unit)
}

// cylinderText gives the worst cylinder of base_cyl[n] over i..j-1: the
// largest knock, or the lowest timing.
func cylinderText(l *Log, base string, i, j int) string {
	worst, at, unit := math.NaN(), 0, ""
	for sem, idx := range l.Mapping {
		var n int
		if _, err := fmt.Sscanf(sem, base+"[%d]", &n); err != nil {
			continue
		}
		c := l.Frame.Channels[idx]
		lo, hi, ok := c.RangeIn(i, j)
		if !ok {
			continue
		}
		v := lo
		if base == "knock_cyl" {
			v = math.Max(math.Abs(lo), math.Abs(hi))
		}
		better := math.IsNaN(worst) || (base == "knock_cyl" && v > worst) || (base == "timing_cyl" && v < worst) || (v == worst && n < at)
		if better {
			worst, at, unit = v, n, c.Unit
		}
	}
	if math.IsNaN(worst) || base == "knock_cyl" && worst == 0 {
		return ""
	}
	if base == "knock_cyl" {
		return fmt.Sprintf("most knock %s%s on cylinder %d", fnum(worst, 1), unitSp(unit), at)
	}
	return fmt.Sprintf("least timing %s%s on cylinder %d", fnum(worst, 1), unitSp(unit), at)
}

func datalogDecimals(c *datalog.Channel) int {
	lo, hi, ok := c.Range()
	if !ok {
		return 1
	}
	switch span := hi - lo; {
	case span >= 100 || math.Abs(hi) >= 1000:
		return 0
	case span >= 2:
		return 1
	}
	return 2
}

func unitSp(u string) string {
	if u == "" {
		return ""
	}
	return " " + u
}

func windowList(ws []finding.Window) string {
	var parts []string
	for i, w := range ws {
		if i == 6 {
			parts = append(parts, fmt.Sprintf("and %d more", len(ws)-6))
			break
		}
		s := fnum(w.From, 1) + "–" + fnum(w.To, 1) + " s"
		var at []string
		if !math.IsNaN(w.RPM) {
			at = append(at, fnum(w.RPM, 0)+" rpm")
		}
		if !math.IsNaN(w.Load) {
			at = append(at, "load "+fnum(w.Load, 0))
		}
		if w.Gear > 0 {
			at = append(at, fmt.Sprintf("gear %d", w.Gear))
		}
		if len(at) > 0 {
			s += " (" + strings.Join(at, ", ") + ")"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, ", ")
}

// writeEventSamples sends the samples around each finding's first windows:
// a second either side, thinned to maxWindowRows rows.
func writeEventSamples(b *strings.Builder, l *Log, r finding.Result) {
	sent := 0
	for _, fd := range r.Findings {
		for k, w := range fd.Windows {
			if k == 2 || sent == maxEventWindows {
				break
			}
			cols := eventColumns(l, fd)
			if len(cols) == 0 {
				continue
			}
			i, j := l.Frame.Span(w.From-1, w.To+1)
			if j <= i {
				continue
			}
			step := (j - i + maxWindowRows - 1) / maxWindowRows
			fmt.Fprintf(b, "\nSamples around \"%s\" (%s–%s s, every %d%s):\n", fd.Title, fnum(w.From, 1), fnum(w.To, 1), step, map[bool]string{true: " sample", false: " samples"}[step == 1])
			b.WriteString("time")
			for _, c := range cols {
				fmt.Fprintf(b, "\t%s", c.sem)
			}
			b.WriteString("\n")
			for x := i; x < j; x += step {
				b.WriteString(fnum(l.Frame.Time[x], 2))
				for _, c := range cols {
					v := c.ch.Values[x]
					if math.IsNaN(v) {
						b.WriteString("\t")
						continue
					}
					fmt.Fprintf(b, "\t%s", fnum(v, c.dec))
				}
				b.WriteString("\n")
			}
			sent++
		}
	}
}

type eventColumn struct {
	sem string
	ch  *datalog.Channel
	dec int
}

// eventColumns are the channels sent around a finding: the conditions,
// then the finding's own channels.
func eventColumns(l *Log, fd finding.Finding) []eventColumn {
	want := []string{"rpm", "load", "throttle", "gear"}
	want = append(want, fd.Channels...)
	switch fd.Kind {
	case finding.Knock, finding.TimingPull:
		want = append(want, "iat")
	case finding.Lean:
		want = append(want, "boost_actual")
	case finding.Wheelspin:
		want = append(want, "boost_actual")
	}
	seen := map[string]bool{}
	var out []eventColumn
	for _, sem := range want {
		idx, ok := l.Mapping[sem]
		if !ok || seen[sem] {
			continue
		}
		seen[sem] = true
		c := l.Frame.Channels[idx]
		out = append(out, eventColumn{sem: sem, ch: c, dec: datalogDecimals(c)})
	}
	return out
}

// writeRelated lists definition parameters in the families the findings
// point to, by family.
func writeRelated(b *strings.Builder, d *def.Definition, r finding.Result) {
	var fams []explain.Family
	seen := map[explain.Family]bool{}
	for _, fd := range r.Findings {
		for _, f := range relatedFamilies[fd.Kind] {
			if !seen[f] {
				seen[f] = true
				fams = append(fams, f)
			}
		}
	}
	if len(fams) == 0 {
		return
	}
	byFam := map[explain.Family][]string{}
	n := 0
	for _, p := range d.Params {
		if n == maxRelated {
			break
		}
		if f := explain.Explain(d, p).Family; seen[f] {
			byFam[f] = append(byFam[f], oneLine(p.Base().Title))
			n++
		}
	}
	if n == 0 {
		return
	}
	b.WriteString("\nParameters in the definition that may be related, by tun3s's offline guess of what they control:\n")
	for _, f := range fams {
		if names := byFam[f]; len(names) > 0 {
			fmt.Fprintf(b, "- %s: %s\n", f, strings.Join(names, "; "))
		}
	}
}

// fnum formats x with at most dec decimals, dropping trailing zeros.
func fnum(x float64, dec int) string {
	s := fmt.Sprintf("%.*f", dec, x)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		s = "0"
	}
	return s
}
