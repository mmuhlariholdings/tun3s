package workbench

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/mission"
	"github.com/mmuhlariholdings/tun3s/internal/infra/config"
	"github.com/mmuhlariholdings/tun3s/internal/infra/fsx"
	"github.com/mmuhlariholdings/tun3s/internal/infra/logcsv"
	"github.com/mmuhlariholdings/tun3s/internal/infra/xdf"
	"github.com/mmuhlariholdings/tun3s/training"
)

// newTrainingHarness runs the workbench with the real training car and
// missions behind its host, as the binary does. The clock moves a minute
// per call, so mission times are known.
func newTrainingHarness(t *testing.T, w, h int) (*harness, *mission.Progress) {
	t.Helper()
	clockAt := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	was := now
	now = func() time.Time { clockAt = clockAt.Add(time.Minute); return clockAt }
	t.Cleanup(func() { now = was })

	ms, err := config.LoadMissions(training.Files, "missions")
	if err != nil {
		t.Fatal(err)
	}
	car := filepath.Join("..", "..", "..", "training", "car")
	saved := &mission.Progress{}
	hs := newHarness(t, w, h)
	hs.saved = map[string][]byte{}
	hs.s.st.Host = &Host{
		Loaders: app.Loaders{Definition: xdf.Load, Bin: fsx.ReadBin},
		LoadLog: logcsv.Load,
		Save:    func(p string, b []byte) error { hs.saved[p] = b; return nil },
		Training: func() (*Training, error) {
			return &Training{
				Def: filepath.Join(car, "training.xdf"), ROM: filepath.Join(car, "training.bin"),
				Log: filepath.Join(car, "training-log.csv"), Missions: ms,
				Progress:     func() (mission.Progress, error) { return *saved, nil },
				SaveProgress: func(p mission.Progress) error { *saved = p; return nil },
			}, nil
		},
	}
	return hs, saved
}

// TestEveryMission plays each mission with keys, as the AC asks: a wrong
// attempt first, which must give a hint, then the right one.
func TestEveryMission(t *testing.T) {
	hs, saved := newTrainingHarness(t, 120, 40)
	hs.press("<Space>l<Down><Down><Enter>")
	hs.wantTab("Missions")
	hs.wantScreen("Missions", "0 of 5 done", "1  Find the speed limiter", "4th gear and up")
	hs.press("<Enter>")
	hs.wantScreen("Find the speed limiter", "Mission 1 of 5", "find a value")
	if !hs.s.onTrainingCar() || !hs.navHas("Rev limiter") || !hs.navHas("training-log.csv") {
		t.Fatal("starting a mission should open the training car with its log")
	}

	steps := []struct {
		title, wrong, hint, right string
	}{
		{"Find the speed limiter", "<C-p>rev limiter<Enter>", "the goal is Speed limiter", "<C-p>speed limiter<Enter>"},
		{"Raise the rev limiter by 200 rpm", "<C-p>rev limiter<Enter>+100<Enter>", "100 above stock", "+100<Enter>"},
		{"4th gear and up", "<C-p>boost target<Enter>ga%10<Enter>", "outside the region", "ux<C-p>boost target<Enter>jjjllvGL%10<Enter>"},
		{"Pull timing where it knocks", "<C-p>ignition advance<Enter>jjjjjllllllv-2<Enter>", "in the region are off", "ux<C-p>ignition advance<Enter>jjjjjllllllvGL-2<Enter>"},
		{"Smooth a stepped table", "<C-p>torque limit<Enter>", "hasn't changed yet", "Vi"},
	}
	for i, st := range steps {
		if hs.s.ms.active != i || hs.s.ms.tr.Missions[i].Title != st.title {
			t.Fatalf("mission %d: active %d %q", i, hs.s.ms.active, hs.s.ms.tr.Missions[hs.s.ms.active].Title)
		}
		hs.press(st.wrong + "<Space>lk")
		hs.wantToast(st.hint)
		if hs.s.ms.done {
			t.Fatalf("%s: the wrong attempt passed", st.title)
		}
		hs.press(st.right + "<Space>lk")
		if !hs.s.ms.done {
			t.Fatalf("%s: not done; toast %q", st.title, hs.s.toast)
		}
		hs.wantToast("Mission complete in")
		hs.wantTab("Missions")
		hs.wantScreen("Mission complete in")
		if i+1 < len(steps) {
			hs.press("n")
		}
	}
	for _, m := range hs.s.ms.tr.Missions {
		if !saved.Done(m.ID) {
			t.Errorf("%s not recorded as done", m.ID)
		}
	}
	hs.wantScreen("That was the last mission")
	hs.press("<Esc>")
	hs.wantScreen("5 of 5 done", "streak 1 day", "✓", "best ")
}

func TestMissionHintsAndRestart(t *testing.T) {
	hs, _ := newTrainingHarness(t, 120, 40)
	hs.press("<Space>l<Down><Down><Enter>j<Enter>")
	hs.wantScreen("Raise the rev limiter", "Stuck? Press t here for a tip")
	// From the parameter's own tab, a failing check points at Space l t,
	// and Space l t shows the next tip there.
	hs.press("<C-p>rev limiter<Enter>")
	hs.press("<Space>lk")
	hs.wantToast("Stuck? Space l t shows a tip.")
	hs.press("<Space>lt")
	hs.wantToast("Tip 1 of")
	hs.press("{")
	for hs.s.activeTab().mv == nil {
		hs.press("{")
	}
	hs.wantScreen("Tips")
	hs.press("t")
	hs.wantScreen("Tips", "rev")
	hs.press("ttt")
	hs.wantToast("every tip")
	hs.press("c")
	hs.wantToast("hasn't changed yet")
	hs.wantScreen("Last check")

	// Edits, then restart: the car comes back as stock.
	hs.press("<C-p>rev limiter<Enter>+50<Enter>")
	if p := (&missionReader{s: hs.s}); p.Open() != "Rev limiter" {
		t.Fatalf("open = %q", p.Open())
	}
	hs.press("{")
	for hs.s.activeTab().mv == nil {
		hs.press("{")
	}
	hs.press("R")
	if cur, stock, _ := (&missionReader{s: hs.s}).Scalar("Rev limiter"); cur != stock {
		t.Errorf("restart should reset the car: %v vs %v", cur, stock)
	}
	hs.press("<Esc>")
	hs.wantScreen("0 of 5 done")
	if hs.s.activeTab().mv.back(hs.s.ms) {
		t.Error("the list has nowhere to go back to")
	}
	hs.press("<Esc>")
	hs.wantFocus(focusNav)

	// Space m without a mission, and Missions in the demo.
	hs = newHarness(t, 80, 24)
	hs.press("<Space>lk")
	hs.wantToast("No mission is running")
}

func TestGoldenMissions(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		for _, v := range []struct{ name, keys string }{
			{"missions", "<Space>l<Down><Down><Enter>"},
			{"mission", "<Space>l<Down><Down><Enter>jj<Enter>h"},
		} {
			name := fmt.Sprintf("%s-%dx%d", v.name, size[0], size[1])
			t.Run(name, func(t *testing.T) {
				hs, _ := newTrainingHarness(t, size[0], size[1])
				golden(t, filepath.Join("..", "..", "..", "testdata", "golden", "workbench", name+".txt"), hs.press(v.keys).screen())
			})
		}
	}
}

func TestAxisValues(t *testing.T) {
	got := axisValues(Axis{Labels: []string{"1", "x", " 3 "}}, 3)
	if fmt.Sprint(got) != "[1 1 3]" {
		t.Errorf("axisValues = %v", got)
	}
	if clock(83*time.Second) != "1:23" {
		t.Error("clock")
	}
}
