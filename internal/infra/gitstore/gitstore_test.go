package gitstore

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

func write(t *testing.T, dir, name, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRepo(t *testing.T) {
	dir := t.TempDir()
	if _, err := Open(dir); err == nil {
		t.Fatal("Open should fail before Init")
	}
	r, err := Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	if revs, err := r.Log(); err != nil || len(revs) != 0 {
		t.Fatalf("empty log: %v %v", revs, err)
	}

	write(t, dir, "bins/working.bin", "one")
	first, err := r.Commit("import: tune.bin\n\nbody line", "bins/working.bin")
	if err != nil {
		t.Fatal(err)
	}
	if first.Message != "import: tune.bin" || first.Body != "body line" || len(first.ID) != 40 || first.Short() != first.ID[:7] {
		t.Fatalf("first: %+v", first)
	}
	if _, err := r.Commit("again", "bins/working.bin"); !errors.Is(err, app.ErrNoChanges) {
		t.Fatalf("empty commit: %v", err)
	}

	write(t, dir, "bins/working.bin", "two")
	second, err := r.Commit("edit: 1 param", "bins/working.bin")
	if err != nil {
		t.Fatal(err)
	}

	r2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	revs, err := r2.Log()
	if err != nil || len(revs) != 2 || revs[0].ID != second.ID || revs[1].ID != first.ID {
		t.Fatalf("log: %+v %v", revs, err)
	}
	for _, c := range []struct{ rev, want string }{
		{"HEAD", "two"}, {"HEAD~1", "one"}, {first.ID, "one"}, {first.ID[:7], "one"}, {second.ID[:5], "two"},
	} {
		b, err := r2.Read(c.rev, "bins/working.bin")
		if err != nil || string(b) != c.want {
			t.Errorf("Read(%s) = %q %v", c.rev, b, err)
		}
	}
	if err := r2.Tag(first.ID[:7], "flashed-2026-12-13"); err != nil {
		t.Fatal(err)
	}
	if b, err := r2.Read("flashed-2026-12-13", "bins/working.bin"); err != nil || string(b) != "one" {
		t.Errorf("Read(tag) = %q %v", b, err)
	}
	if rv, err := r2.Resolve("flashed-2026-12-13"); err != nil || rv.ID != first.ID || len(rv.Tags) != 1 {
		t.Errorf("Resolve(tag) = %+v %v", rv, err)
	}
	for _, bad := range []string{"nope", "abc", "zzzz", "HEAD~9"} {
		if _, err := r2.Resolve(bad); !errors.Is(err, app.ErrUnknownRev) {
			t.Errorf("Resolve(%q) = %v", bad, err)
		}
	}
	if _, err := r2.Read("HEAD", "missing.bin"); err == nil {
		t.Error("Read of a missing file")
	}
	if err := r2.Tag("nope", "x"); err == nil {
		t.Error("Tag of an unknown revision")
	}
	if err := r2.Tag("HEAD", "flashed-2026-12-13"); err == nil {
		t.Error("duplicate tag")
	}
	if _, err := r2.Commit("bad", "missing.bin"); err == nil {
		t.Error("Commit of a missing path")
	}
}
