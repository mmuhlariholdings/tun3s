package programme

import (
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
	"github.com/mmuhlariholdings/tun3s/internal/core/finding"
	"github.com/mmuhlariholdings/tun3s/internal/core/guard"
)

func TestCatalogue(t *testing.T) {
	all := All()
	if len(all) != 3 || all[0].ID != Fix || all[1].ID != Wheelspin || all[2].ID != Throttle {
		t.Fatalf("programmes: %+v", all)
	}
	for i, p := range all {
		if p.Title == "" || p.Goal == "" || p.Logs == "" || p.Target == "" || p.Risk != i+1 {
			t.Errorf("%s is missing words: %+v", p.ID, p)
		}
	}
	if p, ok := Lookup("WHEELSPIN"); !ok || p.ID != Wheelspin {
		t.Error("lookup by id")
	}
	if p, ok := Lookup("throttle response"); !ok || p.ID != Throttle {
		t.Error("lookup by title")
	}
	if _, ok := Lookup("more power"); ok {
		t.Error("more power isn't built yet")
	}
	if !Wheelspin.Touches(explain.Boost) || Wheelspin.Touches(explain.Ignition) || !Fix.Touches(explain.Ignition) || Throttle.Touches(explain.Torque) {
		t.Error("Touches")
	}
}

func TestDeclaration(t *testing.T) {
	p, _ := Lookup("throttle")
	if err := p.Validate(Declaration{}); err == nil || !strings.Contains(err.Error(), "sharper or softer") {
		t.Errorf("throttle needs a feel: %v", err)
	}
	if err := p.Validate(Declaration{Feel: "louder"}); err == nil {
		t.Error("an unknown feel")
	}
	d := Declaration{Feel: "Sharper"}
	if err := p.Validate(d); err != nil {
		t.Error(err)
	}
	if m := p.Missing(d); len(m) != 4 || p.Scale(d) != 0.5 {
		t.Errorf("missing %v, scale %v", m, p.Scale(d))
	}
	full := Declaration{Fuel: "98 RON", Hardware: "stock", Condition: "healthy, 40,000 km", Use: "road", Feel: "softer"}
	if len(p.Missing(full)) != 0 || p.Scale(full) != 1 {
		t.Errorf("full: %v", p.Missing(full))
	}
	if !strings.Contains(full.Summary(), "98 RON") || !strings.Contains(full.Summary(), "softer") {
		t.Errorf("summary: %q", full.Summary())
	}
	if (Declaration{}).Summary() != "nothing declared" {
		t.Error("empty summary")
	}
}

func TestDirection(t *testing.T) {
	sharper, softer := Declaration{Feel: "sharper"}, Declaration{Feel: "softer"}
	for _, c := range []struct {
		p    Programme
		f    explain.Family
		d    Declaration
		want guard.Direction
		ok   bool
	}{
		{Wheelspin.Programme(), explain.Torque, Declaration{}, guard.Down, true},
		{Wheelspin.Programme(), explain.Boost, Declaration{}, guard.Down, true},
		{Throttle.Programme(), explain.Pedal, sharper, guard.Up, true},
		{Throttle.Programme(), explain.Pedal, softer, guard.Down, true},
		{Throttle.Programme(), explain.Boost, sharper, guard.Any, false},
		{Fix.Programme(), explain.Ignition, Declaration{}, guard.Any, false}, // the finding's rule decides
	} {
		dir, why, ok := c.p.Direction(c.f, c.d)
		if dir != c.want || ok != c.ok || (ok && why == "") {
			t.Errorf("%s %s: %v %q %v", c.p.ID, c.f, dir, why, ok)
		}
	}
}

func info(chans ...string) LogInfo {
	m := map[string]bool{}
	for _, c := range chans {
		m[c] = true
	}
	return LogInfo{Channels: m, Samples: 200}
}

func TestCheck(t *testing.T) {
	w := Wheelspin.Programme()
	c := w.Check(info("rpm", "gear"))
	if c.Usable || len(c.Missing) != 1 || c.Missing[0] != "speed" || !strings.Contains(c.Why(), "speed") {
		t.Errorf("missing speed: %+v %q", c, c.Why())
	}
	short := info("rpm", "gear", "speed")
	short.Samples = 10
	if c := w.Check(short); c.Usable || !strings.Contains(c.Why(), "too short") {
		t.Errorf("short: %+v", c)
	}
	ok := info("rpm", "gear", "speed")
	if c := w.Check(ok); !c.Usable || !c.Clean || c.Why() != "" {
		t.Errorf("clean: %+v", c)
	}
	ok.Findings = finding.Result{Findings: []finding.Finding{
		{Kind: finding.Wheelspin, Title: "Wheelspin", Peak: 12},
		{Kind: finding.HeatSoak, Severity: finding.Warn, Title: "Intake temperature rising"},
	}}
	if c := w.Check(ok); !c.Clean {
		t.Error("wheelspin and mild heat soak don't make a log dirty")
	}
	ok.Findings.Findings = append(ok.Findings.Findings, finding.Finding{Kind: finding.Knock, Title: "Knock on cylinder 2", Peak: 2})
	if c := w.Check(ok); c.Clean || len(c.Dirty) != 1 || !strings.Contains(c.Why(), "Knock on cylinder 2") {
		t.Errorf("dirty: %+v %q", c, c.Why())
	}
	// knock is met by per-cylinder channels.
	th := Throttle.Programme()
	if c := th.Check(info("rpm", "throttle")); !c.Usable {
		t.Errorf("throttle: %+v", c)
	}
	f := Fix.Programme()
	if c := f.Check(info("rpm", "knock_cyl[3]")); !c.Usable {
		t.Errorf("fix: %+v", c)
	}
}

func TestCompareAndSummarize(t *testing.T) {
	prev := Summarize(finding.Result{Findings: []finding.Finding{
		{Kind: finding.Knock, Title: "Knock on cylinder 2", Peak: 2},
		{Kind: finding.Wheelspin, Title: "Wheelspin", Peak: 20},
	}})
	if len(prev) != 2 || prev[0].Kind != finding.Knock || prev[0].Peak != 2 {
		t.Fatalf("summary: %+v", prev)
	}
	same := Compare(prev, prev)
	if len(same) != 0 {
		t.Errorf("no change: %+v", same)
	}
	cur := []Seen{
		{Kind: finding.Knock, Title: "Knock on cylinder 2", Peak: 2.1},   // within 10%
		{Kind: finding.Lean, Title: "Lean at full throttle", Peak: 0.95}, // new
		{Kind: finding.Wheelspin, Title: "Wheelspin", Peak: 40},          // not a regression kind
	}
	r := Compare(prev, cur)
	if len(r) != 1 || !r[0].New || r[0].Title != "Lean at full throttle" || !strings.Contains(r[0].String(), "new") {
		t.Errorf("regressions: %+v", r)
	}
	cur[0].Peak = 3
	r = Compare(prev, cur)
	if len(r) != 2 || r[0].New || r[0].Was != 2 || r[0].Now != 3 || !strings.Contains(r[0].String(), "2 → 3") {
		t.Errorf("worse: %+v", r)
	}
}

func TestReached(t *testing.T) {
	spin := []Seen{{Kind: finding.Wheelspin, Title: "Wheelspin", Peak: 20}}
	if ok, _ := Wheelspin.Programme().Reached(spin); ok {
		t.Error("wheelspin still shows")
	}
	if ok, why := Wheelspin.Programme().Reached(nil); !ok || why == "" {
		t.Error("no wheelspin: done")
	}
	if ok, _ := Fix.Programme().Reached(spin); ok {
		t.Error("a finding is left to fix")
	}
	if ok, why := Fix.Programme().Reached(nil); !ok || why == "" {
		t.Error("nothing to fix: done")
	}
	if ok, _ := Throttle.Programme().Reached(nil); ok {
		t.Error("throttle response has no target in a log")
	}
}
