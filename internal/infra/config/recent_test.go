package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

func TestRecent(t *testing.T) {
	dir := t.TempDir()
	r := Registry{P: Paths{Config: filepath.Join(dir, "c"), State: filepath.Join(dir, "s")}}
	got, err := r.Recent()
	if err != nil || len(got) != 0 {
		t.Fatalf("empty: %v %v", got, err)
	}
	a := app.RecentSession{Def: "/x/car.xdf", ROM: "/x/tune.bin", Stock: "/x/stock.bin"}
	b := app.RecentSession{Workspace: "m140i"}
	for _, s := range []app.RecentSession{a, b, a} {
		if err := r.AddRecent(s); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.SetLast("m140i"); err != nil { // other state keys survive
		t.Fatal(err)
	}
	got, err = r.Recent()
	if err != nil || len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("got %+v, %v", got, err)
	}
	if last, _ := r.Last(); last != "m140i" {
		t.Fatalf("last = %q", last)
	}
	if err := os.WriteFile(r.stateFile(), []byte("recent: [nonsense\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Recent(); err == nil {
		t.Fatal("broken state.yaml: want an error")
	}
}
