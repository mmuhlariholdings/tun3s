package fsx

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

func TestReadDir(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"b.bin", "A.xdf", ".hidden"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("xy"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []app.DirEntry{{Name: "logs", Dir: true}, {Name: "A.xdf", Size: 2}, {Name: "b.bin", Size: 2}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("entry %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if _, err := ReadDir(filepath.Join(dir, "nope")); err == nil {
		t.Fatal("missing directory: want an error")
	}
}
