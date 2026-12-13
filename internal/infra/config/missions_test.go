package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/mmuhlariholdings/tun3s/internal/core/mission"
	"github.com/mmuhlariholdings/tun3s/training"
)

func TestShippedMissions(t *testing.T) {
	ms, err := LoadMissions(training.Files, "missions")
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) < 5 {
		t.Fatalf("%d missions", len(ms))
	}
	seen := map[string]bool{}
	for _, m := range ms {
		if seen[m.ID] {
			t.Errorf("duplicate id %s", m.ID)
		}
		seen[m.ID] = true
		if m.Briefing == "" || m.Debrief == "" || len(m.Hints) == 0 {
			t.Errorf("%s lacks a briefing, debrief or hints", m.ID)
		}
	}
	// The articles name these missions.
	for _, title := range []string{"4th gear and up", "Pull timing where it knocks"} {
		found := false
		for _, m := range ms {
			found = found || m.Title == title
		}
		if !found {
			t.Errorf("no mission titled %q", title)
		}
	}
}

func TestLoadMissionsErrors(t *testing.T) {
	for name, body := range map[string]string{
		"typo":    "id: a\ntitle: A\ngoal: {kind: open, param: P}\nbriefng: x\n",
		"invalid": "id: a\ntitle: A\ngoal: {kind: scalar, param: P}\n",
		"yaml":    "id: [\n",
	} {
		fsys := fstest.MapFS{"m/a.yaml": {Data: []byte(body)}}
		if _, err := LoadMissions(fsys, "m"); err == nil || !strings.Contains(err.Error(), "a.yaml") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestUserMissionsAndProgress(t *testing.T) {
	r := Registry{P: Paths{Config: t.TempDir(), State: t.TempDir()}}
	if ms, err := r.UserMissions(); err != nil || ms != nil {
		t.Fatalf("no missions dir: %v %v", ms, err)
	}
	dir := filepath.Join(r.P.Config, "missions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mine.yaml"), []byte("id: mine\ntitle: Mine\ngoal: {kind: open, param: Rev limiter}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ms, err := r.UserMissions(); err != nil || len(ms) != 1 || ms[0].ID != "mine" {
		t.Fatalf("user missions: %v %v", ms, err)
	}

	p, err := r.Progress()
	if err != nil || p.Done("mine") {
		t.Fatalf("empty progress: %+v %v", p, err)
	}
	p.Complete("mine", 42*time.Second, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	if err := r.SaveProgress(p); err != nil {
		t.Fatal(err)
	}
	got, err := r.Progress()
	if err != nil || got.Missions["mine"] != (mission.Record{Completed: 1, Best: 42, Last: "2026-12-13"}) || got.Streak != 1 {
		t.Errorf("reloaded = %+v %v", got, err)
	}
	if err := os.WriteFile(r.progressFile(), []byte("missions: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Progress(); err == nil {
		t.Error("a broken progress file should be an error")
	}
}

func TestTrainingCar(t *testing.T) {
	r := Registry{P: Paths{Config: t.TempDir(), State: t.TempDir()}}
	paths, err := r.TrainingCar(training.Files, training.XDF, training.Bin)
	if err != nil || len(paths) != 2 || filepath.Base(paths[1]) != "training.bin" {
		t.Fatalf("%v %v", paths, err)
	}
	want, _ := training.Files.ReadFile(training.Bin)
	if err := os.WriteFile(paths[1], []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := r.TrainingCar(training.Files, training.Bin); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(paths[1]); string(got) != string(want) {
		t.Error("a changed copy should be restored")
	}
	if _, err := r.TrainingCar(training.Files, "car/missing"); err == nil {
		t.Error("a missing file should be an error")
	}
}
