package fsx

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestFiles(t *testing.T) {
	dir := t.TempDir()
	var f Files
	src := filepath.Join(dir, "tune.bin")
	if err := os.WriteFile(src, []byte{1, 2, 3}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.MkdirAll(filepath.Join(dir, "ws", "bins")); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "ws", "bins", "tune.bin")
	sha, err := f.Import(src, dst)
	sum := sha256.Sum256([]byte{1, 2, 3})
	if err != nil || sha != hex.EncodeToString(sum[:]) {
		t.Fatalf("Import = %s, %v", sha, err)
	}
	st, err := os.Stat(dst)
	if err != nil || st.Mode().Perm() != 0o444 {
		t.Fatalf("imported file should be read-only: %v %v", st.Mode(), err)
	}
	if b, err := f.ReadFile(dst); err != nil || len(b) != 3 {
		t.Fatalf("ReadFile = %v %v", b, err)
	}
	if !f.Exists(dst) || f.Exists(filepath.Join(dir, "nope")) {
		t.Error("Exists")
	}
	w := filepath.Join(dir, "ws", "bins", "working.bin")
	if err := f.WriteFile(w, []byte{9}); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(w); st.Mode().Perm() != 0o644 {
		t.Errorf("working file mode %v", st.Mode())
	}
	if _, err := f.Import(filepath.Join(dir, "missing"), dst); err == nil {
		t.Error("Import of a missing file")
	}
	if _, err := f.Import(src, filepath.Join(dir, "no", "such", "dir", "x")); err == nil {
		t.Error("Import into a missing directory")
	}
}
