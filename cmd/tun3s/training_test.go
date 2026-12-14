package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/infra/config"
	"github.com/mmuhlariholdings/tun3s/internal/infra/xdf"
)

func TestTrainingCarWiring(t *testing.T) {
	reg := config.Registry{P: config.Paths{Config: t.TempDir(), State: t.TempDir()}}
	tr := trainingCar(reg)
	def, rom, log, err := tr.Car()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{def, rom, log} {
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
	}
	if d, err := xdf.Load(def); err != nil || d.Title != "tun3s training car" {
		t.Errorf("car definition: %v", err)
	}
	ms, err := tr.Missions()
	if err != nil || len(ms) < 5 {
		t.Fatalf("missions: %d %v", len(ms), err)
	}

	// The player's own missions follow the shipped ones; a broken one says where.
	dir := filepath.Join(reg.P.Config, "missions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "x.yaml"), []byte("id: x\ntitle: X\ngoal: {kind: open, param: Rev limiter}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if more, err := tr.Missions(); err != nil || len(more) != len(ms)+1 || more[len(more)-1].ID != "x" {
		t.Errorf("user missions: %d %v", len(more), err)
	}
	if err := os.WriteFile(filepath.Join(dir, "y.yaml"), []byte("id: y\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Missions(); err == nil {
		t.Error("a broken user mission should be reported")
	}
}
