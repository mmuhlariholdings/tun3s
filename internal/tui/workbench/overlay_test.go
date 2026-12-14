package workbench

import (
	"fmt"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/infra/config"
	"github.com/mmuhlariholdings/tun3s/internal/infra/logcsv"
)

// newOverlayHarness is a workspace with the synthetic log imported.
func newOverlayHarness(t *testing.T, w, h int, withLog bool) (*harness, *app.Workspace) {
	t.Helper()
	env := wsEnv(t)
	env.LogLoader = logcsv.Load
	env.Profiles = config.Registry{P: config.Paths{Config: t.TempDir()}}.Profiles
	if !withLog {
		return newWorkspaceHarnessIn(t, env, w, h)
	}
	// Import before the shell opens, as `tun3s import log` would.
	hs, ws := newWorkspaceHarnessIn(t, env, w, h)
	if _, _, err := ws.ImportLog(filepath.Join(wsFixtures, "synthetic-log.csv"), "", nil); err != nil {
		t.Fatal(err)
	}
	return hs, ws
}

func TestOverlayNeedsWorkspaceAndLog(t *testing.T) {
	hs := newFixtureHarness(t, 120, 40, true)
	hs.press("/embedded<Enter>o")
	hs.wantToast("needs a workspace")

	hs, _ = newOverlayHarness(t, 120, 40, false)
	hs.press("/embedded<Enter>o")
	hs.wantToast("No log in this workspace")
	hs.press("O")
	hs.wantToast("No log in this workspace")
	hs.press("<Esc>/<C-u>u8 raw<Enter>O")
	hs.wantToast("open one first")
}

func TestOverlayCycleAndSettings(t *testing.T) {
	hs, ws := newOverlayHarness(t, 120, 40, true)
	hs.press("/<C-u>embedded<Enter>")
	e := hs.s.activeTab().ed

	// No axis map yet: o opens the settings with the guessed channels.
	hs.press("o")
	if hs.s.input != inputOverlay {
		t.Fatalf("o on an unmapped table: input %v, toast %q", hs.s.input, hs.s.toast)
	}
	hs.wantScreen("Overlay · Embedded axes 8x8", "Profile mhd (unverified", "‹ load ›", "‹ rpm ›", "OVERLAY")
	hs.press("<Enter>")
	if e.ov != ovHits || e.ovRes == nil {
		t.Fatalf("after apply: mode %d", e.ov)
	}
	hs.wantToast("hits from synthetic-log.csv")
	if refs, set := ws.AxisRefs(hs.s.defTable(hs.s.activeTab().p)); !set || refs != (app.AxisRefs{X: "load", Y: "rpm"}) {
		t.Errorf("axis map: %+v %v", refs, set)
	}
	// Cell (0,0): 7 hits, as hand-calculated in core/overlay.
	if got := e.cellText(0, 0); got != "7" {
		t.Errorf("hits at (0,0): %q", got)
	}
	if got := e.cellText(0, 7); got != "·" {
		t.Errorf("empty cell: %q", got)
	}
	hs.wantScreen("◆ hits", "◆ 7 hits", "Overlay · hits", "Hits", "Clamped")

	hs.press("o")
	if e.ov != ovDwell || e.cellText(0, 0) != "0.7" {
		t.Errorf("dwell: %d %q", e.ov, e.cellText(0, 0))
	}
	// Value and deviation need channels: o goes back to off.
	hs.press("o")
	if e.ov != ovOff {
		t.Errorf("o past dwell with no value channel: %d", e.ov)
	}
	hs.wantToast("need a channel")

	// O: pick the value channel (Boost is boost_actual under mhd? the
	// candidates decide; walk the list until it reads boost_actual).
	hs.press("O")
	f := hs.s.ov.form
	f.field = fValue
	for i := 0; f.vals[fValue] != "boost_actual" && i < 30; i++ {
		hs.press("<Right>")
	}
	if f.vals[fValue] != "boost_actual" {
		t.Fatalf("no boost_actual among %v", f.choices(fValue))
	}
	hs.press("<Enter>")
	if e.ov != ovHits {
		t.Fatalf("apply from off turns hits on: %d", e.ov)
	}
	hs.press("oo")
	if e.ov != ovValue || e.cellText(7, 7) != "2140" {
		t.Errorf("value (7,7): %d %q", e.ov, e.cellText(7, 7))
	}
	hs.wantScreen("◆ value", "mean 1036", "Boost", "1036 ± ")
	hs.press("o")
	if e.ov != ovOff {
		t.Errorf("deviation needs a target: %d", e.ov)
	}

	// Filters: gear 4 leaves nothing; Esc cancels the dialog.
	hs.press("o")
	hs.press("O")
	hs.s.ov.form.field = fGear
	hs.press("<Right><Right><Right><Right><Esc>")
	if hs.s.ov.filter.Gear != 0 || hs.s.input != inputNone {
		t.Errorf("Esc kept the change: %+v", hs.s.ov.filter)
	}
	hs.press("O")
	hs.s.ov.form.field = fGear
	hs.press("<Right><Right><Right><Right><Enter>")
	if hs.s.ov.filter.Gear != 4 || e.ovRes.Used != 0 || e.ovRes.Filtered != 100 || e.cellText(0, 0) != "·" {
		t.Errorf("gear 4: %+v used %d", hs.s.ov.filter, e.ovRes.Used)
	}
	// Typed fields; a bad To is refused.
	hs.press("O")
	hs.s.ov.form.field = fGear
	hs.press("<Left><Left><Left><Left>") // back to any
	hs.s.ov.form.field = fFrom
	hs.press("5")
	hs.s.ov.form.field = fTo
	hs.press("2<Enter>")
	hs.wantToast("To must be after From")
	hs.press("<BS>8<Enter>")
	if hs.s.ov.filter.From != 5 || hs.s.ov.filter.To != 8 || e.ovRes.Used != 31 {
		t.Errorf("time range: %+v used %d", hs.s.ov.filter, e.ovRes.Used)
	}

	// The axis map is committed with the next revision.
	hs.press("<Space>w")
	if hs.s.input != inputMessage {
		t.Errorf("the axis map should count as a change to save: %q", hs.s.toast)
	}
}

func TestOverlayHitsFilter(t *testing.T) {
	hs, _ := newOverlayHarness(t, 120, 40, true)
	hs.press("/h:<Enter>")
	names := hs.navNames()
	has := func(n string) bool {
		for _, x := range names {
			if x == n {
				return true
			}
		}
		return false
	}
	if !has("Embedded axes 8x8") || has("u8 raw") || has("Gear labels 1x8") {
		t.Errorf("h: kept %v", names)
	}
	// Without a workspace h: keeps nothing.
	hs = newFixtureHarness(t, 120, 40, true)
	hs.press("/h:")
	if n := len(hs.s.nav.rows); n != 0 {
		t.Errorf("h: without a workspace kept %d", n)
	}
}

func TestGoldenOverlay(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		for _, v := range []struct{ name, keys string }{
			{"overlay-settings", "/embedded<Enter>o"},
			{"overlay-hits", "/embedded<Enter>o<Enter>jjl"},
		} {
			name := fmt.Sprintf("%s-%dx%d", v.name, size[0], size[1])
			t.Run(name, func(t *testing.T) {
				hs, _ := newOverlayHarness(t, size[0], size[1], true)
				// Commits are timestamped, so the revision's hash changes per run.
				got := regexp.MustCompile(`\b[0-9a-f]{7} import:`).ReplaceAllString(hs.press(v.keys).screen(), "0000000 import:")
				got = regexp.MustCompile(`(· )[0-9a-f]{7}\b`).ReplaceAllString(got, "${1}0000000") // the status line's revision hash
				golden(t, filepath.Join("..", "..", "..", "testdata", "golden", "workbench", name+".txt"), got)
			})
		}
	}
}
