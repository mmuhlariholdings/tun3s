package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/overlay"
	"github.com/mmuhlariholdings/tun3s/internal/infra/config"
	"github.com/mmuhlariholdings/tun3s/internal/infra/logcsv"
)

// logWorkspace is the fixture workspace with the synthetic log imported.
func logWorkspace(t *testing.T) (*app.Workspace, *app.Session, *app.Log) {
	t.Helper()
	w, _ := newWorkspaceWith(t, func(e *app.Env) {
		e.LogLoader = logcsv.Load
		e.Profiles = config.Registry{P: config.Paths{Config: t.TempDir()}}.Profiles
	})
	_, l, err := w.ImportLog(filepath.Join(fixtures, "synthetic-log.csv"), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := w.Session()
	if err != nil {
		t.Fatal(err)
	}
	return w, s, l
}

func TestImportLog(t *testing.T) {
	w, _, l := logWorkspace(t)
	// generic and mhd both map all four columns; the workspace's flash tool
	// (mhd) breaks the tie.
	if l.Profile.Name != "mhd" || w.Config.LogProfile != "mhd" {
		t.Fatalf("profile: %s / %s", l.Profile.Name, w.Config.LogProfile)
	}
	mapped := strings.Join(l.Mapped(), "; ")
	for _, want := range []string{"rpm → Engine speed", "load → Load", "boost_actual → Boost", "gear → Gear"} {
		if !strings.Contains(mapped, want) {
			t.Errorf("mapping lacks %q: %s", want, mapped)
		}
	}
	if !slices.Contains(l.Missing(), "boost_target") {
		t.Errorf("missing: %v", l.Missing())
	}
	if refs := l.Refs(); refs[0] != "boost_actual" || slices.Contains(refs, "Engine speed") {
		t.Errorf("refs: %v", refs)
	}
	if got := w.Logs(); len(got) != 1 || got[0] != "synthetic-log.csv" {
		t.Errorf("logs: %v", got)
	}
	head, _ := w.Head()
	if head.Message != "import: synthetic-log.csv (log)" {
		t.Errorf("commit: %q", head.Message)
	}
	if fi, err := os.Stat(w.Path("logs/synthetic-log.csv")); err != nil || fi.Mode().Perm()&0o222 != 0 {
		t.Errorf("the imported log should be read-only: %v", err)
	}
	// Importing the same file again is refused; a named profile must exist.
	if _, _, err := w.ImportLog(filepath.Join(fixtures, "synthetic-log.csv"), "", nil); !errors.Is(err, app.ErrExists) {
		t.Errorf("re-import: %v", err)
	}
	if _, err := w.OpenLog(""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.ImportLog(filepath.Join(fixtures, "synthetic-log.csv"), "nope", nil); !errors.Is(err, app.ErrNoProfile) {
		t.Errorf("unknown profile: %v", err)
	}
	if _, _, err := w.ImportLog(filepath.Join(fixtures, "synthetic-log.csv"), "", map[string]string{"boost_target": "Nope"}); !errors.Is(err, app.ErrNoChannel) {
		t.Errorf("override with no column: %v", err)
	}

	// Reopening uses the same profile; an override maps a column.
	l2, err := w.OpenLog("")
	if err != nil || l2.Profile.Name != "mhd" || l2.Channel("rpm") == nil {
		t.Fatalf("open: %v %+v", err, l2)
	}
	w.Config.Channels = map[string]string{"boost_target": "Boost"}
	if l3, _ := w.OpenLog("logs/synthetic-log.csv"); l3.Channel("boost_target") == nil {
		t.Error("override ignored")
	}
	if _, err := w.OpenLog("other.csv"); !errors.Is(err, app.ErrNoLog) {
		t.Errorf("unknown log: %v", err)
	}
}

func TestOverlay(t *testing.T) {
	w, s, l := logWorkspace(t)
	tb := s.Def.Lookup("xdf:0x3002").(*def.Table)
	refs, set := w.AxisRefs(tb)
	if set || refs != (app.AxisRefs{X: "load", Y: "rpm"}) {
		t.Fatalf("guessed refs: %+v %v", refs, set)
	}
	if err := w.SetAxisRefs(tb.ID, refs); err != nil {
		t.Fatal(err)
	}
	if _, set := w.AxisRefs(tb); !set || !w.ConfigChanged() {
		t.Error("the axis map should be stored in workspace.yaml")
	}

	res, err := app.Overlay(s, tb, l, app.OverlaySpec{Axes: refs, Value: "boost_actual", Assign: w.Assign()})
	if err != nil {
		t.Fatal(err)
	}
	// Hand-calculated in core/overlay's TestSyntheticLogNearest.
	if c := res.Cells[0][0]; c.Hits != 7 {
		t.Errorf("cell (0,0) hits %v", c.Hits)
	}
	if m, _ := res.Cells[7][7].Mean(); m != 2140 {
		t.Errorf("cell (7,7) mean %v", m)
	}
	if res.Used != 100 || res.Clamped != 12 || res.X != "Load" || res.Y != "Engine speed" || res.Value != "Boost" || res.Target != "" {
		t.Errorf("result: %+v", res)
	}

	// Filters read the mapped channels.
	res, err = app.Overlay(s, tb, l, app.OverlaySpec{Axes: refs, Filter: overlay.Filter{Gear: 4}})
	if err != nil || res.Used != 0 || res.Filtered != 100 {
		t.Errorf("gear 4: %v %+v", err, res)
	}
	var miss *overlay.MissingError
	if _, err := app.Overlay(s, tb, l, app.OverlaySpec{Axes: refs, Filter: overlay.Filter{MinThrottle: 10}}); !errors.As(err, &miss) {
		t.Errorf("throttle filter without a throttle channel: %v", err)
	}

	// Bilinear is stored in the workspace.
	if err := w.SetAssign(overlay.Bilinear); err != nil || w.Assign() != overlay.Bilinear {
		t.Errorf("assign: %v", err)
	}

	for name, c := range map[string]struct {
		p    def.Parameter
		spec app.OverlaySpec
		want error
	}{
		"scalar":      {s.Def.Lookup("xdf:0x1001"), app.OverlaySpec{Axes: refs}, app.ErrNotTable},
		"no x":        {tb, app.OverlaySpec{Axes: app.AxisRefs{Y: "rpm"}}, app.ErrNoChannel},
		"unknown":     {tb, app.OverlaySpec{Axes: app.AxisRefs{X: "afr", Y: "rpm"}}, app.ErrNoChannel},
		"bad value":   {tb, app.OverlaySpec{Axes: refs, Value: "Nope"}, app.ErrNoChannel},
		"bad target":  {tb, app.OverlaySpec{Axes: refs, Target: "Nope"}, app.ErrNoChannel},
		"label axis":  {s.Def.Lookup("xdf:0x3001"), app.OverlaySpec{Axes: app.AxisRefs{X: "gear"}}, nil},
		"column name": {tb, app.OverlaySpec{Axes: app.AxisRefs{X: "Load", Y: "Engine speed"}}, nil},
	} {
		_, err := app.Overlay(s, c.p, l, c.spec)
		if c.want == nil && err != nil || c.want != nil && !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if _, err := app.Overlay(s, tb, nil, app.OverlaySpec{Axes: refs}); !errors.Is(err, app.ErrNoLog) {
		t.Errorf("no log: %v", err)
	}
}

func TestGuessChannel(t *testing.T) {
	for unit, want := range map[string]string{
		"rpm": "rpm", "1/min": "rpm", "%": "load", "hPa": "boost_actual", "psi": "boost_actual",
		"°C": "iat", "km/h": "speed", "λ": "lambda", "ms": "",
	} {
		if got := app.GuessChannel(unit); got != want {
			t.Errorf("GuessChannel(%q) = %q, want %q", unit, got, want)
		}
	}
}

func TestNoLogs(t *testing.T) {
	w, _ := newWorkspace(t)
	if _, err := w.OpenLog(""); !errors.Is(err, app.ErrNoLog) {
		t.Errorf("no logs: %v", err)
	}
	if _, _, err := w.ImportLog("x.csv", "", nil); !errors.Is(err, app.ErrNotAvailable) {
		t.Errorf("no loader: %v", err)
	}
}

func TestFindings(t *testing.T) {
	w, _, _ := logWorkspace(t)
	_, l, err := w.ImportLog(filepath.Join(fixtures, "synthetic-findings-log.csv"), "generic", nil)
	if err != nil {
		t.Fatal(err)
	}
	r := app.Findings(l)
	got := map[string]bool{}
	for _, f := range r.Findings {
		got[string(f.Kind)] = true
		if f.Kind == "knock" && f.Cylinder != 3 {
			t.Errorf("knock on cylinder %d", f.Cylinder)
		}
	}
	for _, k := range []string{"knock", "timing-pull", "lean", "boost-over", "boost-under", "wastegate-limit", "heat-soak", "wheelspin"} {
		if !got[k] {
			t.Errorf("no %s finding in %+v", k, r.Findings)
		}
	}
	if len(r.Findings) != 8 || len(r.Skipped) != 0 || r.Pulls != 2 {
		t.Errorf("%d findings, skipped %+v, %d pulls", len(r.Findings), r.Skipped, r.Pulls)
	}
	if r := app.Findings(nil); len(r.Findings) != 0 {
		t.Error("nil log")
	}
}
