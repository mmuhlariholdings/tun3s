package workbench

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/infra/config"
	"github.com/mmuhlariholdings/tun3s/internal/infra/logcsv"
)

// findingsHarness opens the synthetic log that shows every finding.
func findingsHarness(t *testing.T, w, h int) *harness {
	t.Helper()
	hs := newFixtureHarness(t, w, h, true)
	hs.s.Configure(Settings{Profiles: config.Registry{P: config.Paths{Config: t.TempDir()}}.Profiles})
	f, err := logcsv.Load(filepath.Join(fixtures, "synthetic-findings-log.csv"))
	if err != nil {
		t.Fatal(err)
	}
	hs.s.open(&Param{Name: f.Name, Category: "Logs", Kind: KindLog, Log: f})
	hs.s.focus = focusMain
	return hs
}

func TestLogFindings(t *testing.T) {
	hs := findingsHarness(t, 120, 40)
	fd := hs.s.activeTab().fd
	if fd == nil || len(fd.r.Findings) != 8 || fd.profile != "generic" {
		t.Fatalf("findings %+v", fd)
	}
	if n := len(hs.s.activeTab().lv.Marks); n != 8 {
		t.Errorf("%d marks on the overview", n)
	}
	hs.wantScreen("Findings · 8 · f next", "Lean at full throttle", "Wheelspin", "f F findings")

	// f steps through them, worst first, and moves the cursor there.
	hs.press("f")
	hs.wantToast("1 of 8 · Lean at full throttle")
	lv := hs.s.activeTab().lv
	if lv.Cursor != 23.0 || lv.T0 > 23 || lv.T1 < 23.9 {
		t.Errorf("cursor %.1f, window %.1f–%.1f", lv.Cursor, lv.T0, lv.T1)
	}
	hs.press("f")
	hs.wantToast("2 of 8 · Knock on cylinder 3")
	hs.press("FF")
	hs.wantToast("8 of 8 · Wheelspin")
	if lv.Cursor != 1.0 {
		t.Errorf("cursor %.1f", lv.Cursor)
	}
}

func TestLogFindingsWithoutProfiles(t *testing.T) {
	hs := newHarness(t, 120, 40) // the demo: no profiles configured
	hs.press("/3rd gear<Enter>")
	if hs.s.activeTab() == nil || hs.s.activeTab().fd == nil {
		t.Fatal("the demo log didn't open")
	}
	hs.wantScreen("Findings", "None: no mapping")
	hs.press("f")
	hs.wantToast("no mapping profile matched")
}

func TestLogFindingsGolden(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		name := fmt.Sprintf("log-findings-%dx%d", size[0], size[1])
		t.Run(name, func(t *testing.T) {
			resetTheme(t)
			hs := findingsHarness(t, size[0], size[1])
			checkGolden(t, name, hs.press("f").screen())
		})
	}
}
