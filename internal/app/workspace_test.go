package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/checksum"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/diff"
	"github.com/mmuhlariholdings/tun3s/internal/core/edit"
	"github.com/mmuhlariholdings/tun3s/internal/infra/config"
	"github.com/mmuhlariholdings/tun3s/internal/infra/fsx"
	"github.com/mmuhlariholdings/tun3s/internal/infra/gitstore"
	"github.com/mmuhlariholdings/tun3s/internal/infra/xdf"
)

// The workspace tests run on the real adapters in temporary directories;
// test code may import infra (archtest checks only the packages).

var fixtures = filepath.Join("..", "..", "testdata", "fixtures")

func env(t *testing.T) (app.Env, string) {
	t.Helper()
	home := t.TempDir()
	return app.Env{
		Loaders:  app.Loaders{Definition: xdf.Load, Bin: fsx.ReadBin},
		Files:    fsx.Files{},
		Repos:    app.Repos{Init: gitstore.Init, Open: gitstore.Open},
		Registry: config.Registry{P: config.Resolve(func(string) string { return "" }, home)},
		Codec:    config.Codec,
		Now:      func() time.Time { return time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC) },
	}, home
}

// tuned writes a copy of the fixture ROM with one byte changed.
func tuned(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixtures, "synthetic.bin"))
	if err != nil {
		t.Fatal(err)
	}
	b[0x400]++ // embedded-axes table, cell (0,0)
	p := filepath.Join(dir, "tune.bin")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func newWorkspace(t *testing.T) (*app.Workspace, app.Env) {
	t.Helper()
	return newWorkspaceWith(t, func(*app.Env) {})
}

func newWorkspaceWith(t *testing.T, opt func(*app.Env)) (*app.Workspace, app.Env) {
	t.Helper()
	e, _ := env(t)
	opt(&e)
	w, err := app.Init(e, "golf", "", "mhd")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.ImportBin(filepath.Join(fixtures, "synthetic.bin"), true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.ImportXDF(filepath.Join(fixtures, "synthetic.xdf")); err != nil {
		t.Fatal(err)
	}
	return w, e
}

func TestInitAndOpen(t *testing.T) {
	e, home := env(t)
	if _, err := app.OpenWorkspace(e, ""); !errors.Is(err, app.ErrNoWorkspace) {
		t.Fatalf("no workspace yet: %v", err)
	}
	if _, err := app.Init(e, "bad name", "", ""); !errors.Is(err, app.ErrWorkspaceName) {
		t.Fatalf("bad name: %v", err)
	}
	if _, err := app.Init(e, "golf", "", "crc"); err != nil {
		t.Fatalf("an unknown flash tool is shown as given: %v", err)
	}
	if _, err := app.Init(e, "golf", "", ""); !errors.Is(err, app.ErrExists) {
		t.Fatalf("init twice: %v", err)
	}
	dir := filepath.Join(home, "elsewhere")
	w, err := app.Init(e, "m140i", dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if w.Dir != dir || w.Config.FlashTool != "other" || w.Config.Checksum != "delegated" || w.Title() != "m140i" {
		t.Errorf("init: %+v", w.Config)
	}
	if w.Checksum().State != checksum.StateDelegated || w.Checksum().String() != "delegated (your flash tool)" {
		t.Errorf("checksum: %v", w.Checksum())
	}
	for _, sub := range []string{"defs", "bins", "logs", ".git", "workspace.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, sub)); err != nil {
			t.Errorf("%s: %v", sub, err)
		}
	}
	if _, err := app.Init(e, "m140i", filepath.Join(home, "third"), ""); !errors.Is(err, app.ErrExists) {
		t.Errorf("same name elsewhere: %v", err)
	}
	if _, err := app.Init(e, "other", dir, ""); !errors.Is(err, app.ErrExists) {
		t.Errorf("another workspace in the same directory: %v", err)
	}

	ws, last, err := app.Workspaces(e)
	if err != nil || len(ws) != 2 || last != "m140i" {
		t.Fatalf("Workspaces = %v %q %v", ws, last, err)
	}
	for _, ref := range []string{"", "m140i", dir} {
		o, err := app.OpenWorkspace(e, ref)
		if err != nil || o.Config.Name != "m140i" || !samePath(o.Dir, dir) {
			t.Errorf("open %q: %+v %v", ref, o, err)
		}
	}
	if _, err := app.OpenWorkspace(e, "golf"); err != nil {
		t.Fatal(err)
	}
	if _, last, _ := app.Workspaces(e); last != "golf" {
		t.Errorf("opening makes it the last used: %q", last)
	}
	if _, err := app.OpenWorkspace(e, "nope"); !errors.Is(err, app.ErrNoWorkspace) {
		t.Errorf("unknown: %v", err)
	}
	revs, err := w.Revisions()
	if err != nil || len(revs) != 1 || revs[0].Message != "init: m140i" {
		t.Errorf("revisions: %+v %v", revs, err)
	}
	if _, err := w.Session(); !errors.Is(err, app.ErrNoDef) {
		t.Errorf("session without a definition: %v", err)
	}
	if _, err := app.Init(app.Env{}, "x", "", ""); !errors.Is(err, app.ErrNotAvailable) {
		t.Errorf("no env: %v", err)
	}
}

func samePath(a, b string) bool {
	ra, _ := filepath.EvalSymlinks(a)
	rb, _ := filepath.EvalSymlinks(b)
	return ra == rb
}

func TestImport(t *testing.T) {
	w, e := newWorkspace(t)
	if w.Config.Baseline != app.StockFile || w.Config.Definition != "defs/synthetic.xdf" || w.Config.Vehicle == "" {
		t.Fatalf("config: %+v", w.Config)
	}
	if len(w.Config.Imports) != 2 || len(w.Config.Imports[app.StockFile]) != 64 {
		t.Errorf("imports: %v", w.Config.Imports)
	}
	st, err := os.Stat(w.Path(app.StockFile))
	if err != nil || st.Mode().Perm() != 0o444 {
		t.Errorf("stock must be read-only: %v %v", st.Mode(), err)
	}
	if st, _ := os.Stat(w.Path(app.WorkingFile)); st.Mode().Perm() != 0o644 {
		t.Errorf("working mode %v", st.Mode())
	}
	if _, err := w.ImportBin(filepath.Join(fixtures, "synthetic.bin"), true); !errors.Is(err, app.ErrExists) {
		t.Errorf("stock twice: %v", err)
	}
	if _, err := w.ImportBin(filepath.Join(fixtures, "synthetic.xdf"), false); !errors.Is(err, app.ErrSizeMismatch) {
		t.Errorf("size mismatch: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "working.bin"), []byte{1}, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := w.ImportBin(filepath.Join(dir, "working.bin"), false); !errors.Is(err, app.ErrExists) {
		t.Errorf("reserved name: %v", err)
	}

	rev, err := w.ImportBin(tuned(t, dir), false)
	if err != nil || !strings.Contains(rev.Message, "tune.bin as the working ROM") {
		t.Fatalf("import tune: %+v %v", rev, err)
	}
	s, err := w.Session()
	if err != nil {
		t.Fatal(err)
	}
	ch, err := w.Diff(s.Def, app.RevStock, app.RevWorking)
	if err != nil || len(ch.Changes) != 1 || ch.Changes[0].Title != "Embedded axes 8x8" {
		t.Fatalf("stock vs working: %+v %v", ch, err)
	}
	if ch, err := w.Changes(s.Def, "HEAD"); err != nil || len(ch.Changes) != 1 {
		t.Errorf("changes of the import: %+v %v", ch, err)
	}

	// A definition that doesn't fit the ROM warns.
	small := filepath.Join(dir, "small.xdf")
	b, _ := os.ReadFile(filepath.Join(fixtures, "synthetic.xdf"))
	if err := os.WriteFile(small, []byte(strings.Replace(string(b), `size="0x1000"`, `size="0x10"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, warnings, err := w.ImportXDF(small); err != nil || len(warnings) == 0 {
		t.Errorf("small xdf: %v %v", warnings, err)
	}
	if _, _, err := w.ImportXDF(filepath.Join(fixtures, "synthetic.xdf")); !errors.Is(err, app.ErrExists) {
		t.Errorf("xdf twice: %v", err)
	}
	noDefs := e
	noDefs.Loaders.Definition = nil
	o, _ := app.OpenWorkspace(noDefs, w.Dir)
	if _, _, err := o.ImportXDF(small); !errors.Is(err, app.ErrNotAvailable) {
		t.Errorf("no loader: %v", err)
	}
}

func TestSaveRevisionsAndLocks(t *testing.T) {
	w, e := newWorkspace(t)
	s, err := w.Session()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.SaveRevision(s, ""); !errors.Is(err, app.ErrNoChanges) {
		t.Fatalf("nothing to save: %v", err)
	}
	tb := s.Def.Lookup("xdf:0x3002")
	if _, err := s.Edit(tb, edit.Rect(0, 0, 1, 1), edit.Add(1), false); err != nil {
		t.Fatal(err)
	}
	if !s.Dirty() {
		t.Fatal("dirty after an edit")
	}
	rev, ch, err := w.SaveRevision(s, "")
	if err != nil {
		t.Fatal(err)
	}
	if rev.Message != "edit: Embedded axes 8x8" || !strings.Contains(rev.Body, "4 of 64 cells, max Δ 1") || len(ch.Changes) != 1 {
		t.Errorf("revision: %+v", rev)
	}
	if s.Dirty() || !samePath(s.SavedPath, w.Path(app.WorkingFile)) {
		t.Errorf("saved: dirty %v, path %s", s.Dirty(), s.SavedPath)
	}
	sc := s.Def.Lookup("xdf:0x1003")
	if _, err := s.Edit(sc, edit.Single(0, 0), edit.Set(1500), false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Edit(tb, edit.Single(7, 7), edit.Set(1), false); err != nil {
		t.Fatal(err)
	}
	rev2, _, err := w.SaveRevision(s, "  more boost  ")
	if err != nil || rev2.Message != "more boost" || !strings.Contains(rev2.Body, "→ 1500") {
		t.Fatalf("second: %+v %v", rev2, err)
	}
	revs, _ := w.Revisions()
	if len(revs) != 5 || revs[0].ID != rev2.ID { // init, stock, xdf, two edits
		t.Fatalf("log: %d", len(revs))
	}
	if ch, err := w.Diff(s.Def, rev.ID[:7], "HEAD"); err != nil || len(ch.Changes) != 2 {
		t.Errorf("diff two revisions: %+v %v", ch.Changes, err)
	}
	if ch, err := w.Changes(s.Def, revs[3].ID); err != nil || !ch.Empty() {
		t.Errorf("the stock import changed nothing against stock: %+v %v", ch, err)
	}
	if _, err := w.Diff(s.Def, "nope", "HEAD"); !errors.Is(err, app.ErrUnknownRev) {
		t.Errorf("unknown revision: %v", err)
	}
	if _, err := w.Image(revs[4].ID); !errors.Is(err, app.ErrUnknownRev) {
		t.Errorf("the init revision has no ROM: %v", err)
	}
	if u, err := w.Untracked(); err != nil || u {
		t.Errorf("tracked: %v %v", u, err)
	}

	// Locks persist in workspace.yaml.
	if err := w.SetLocked(s, "xdf:0x1003", true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Edit(sc, edit.Single(0, 0), edit.Set(1), false); !errors.Is(err, app.ErrLocked) {
		t.Errorf("locked: %v", err)
	}
	o, err := app.OpenWorkspace(e, "golf")
	if err != nil {
		t.Fatal(err)
	}
	s2, err := o.Session()
	if err != nil || !s2.Locked("xdf:0x1003") {
		t.Fatalf("lock after reopening: %v", err)
	}
	if rev, _, err := o.SaveRevision(s2, ""); err != nil || rev.Message != "edit: settings" {
		t.Errorf("a lock alone is a revision: %+v %v", rev, err)
	}
	if err := o.SetLocked(s2, "xdf:0x1003", false); err != nil || s2.Locked("xdf:0x1003") || len(o.Config.Locked) != 0 {
		t.Errorf("unlock: %v %v", o.Config.Locked, err)
	}

	// Edits outside tun3s are noticed.
	if err := os.WriteFile(w.Path(app.WorkingFile), make([]byte, 0x1000), 0o644); err != nil {
		t.Fatal(err)
	}
	if u, err := w.Untracked(); err != nil || !u {
		t.Errorf("untracked: %v %v", u, err)
	}
}

func TestMessages(t *testing.T) {
	if got := app.DefaultMessage(diff.Result{Bytes: 3}); got != "edit: 3 bytes" {
		t.Errorf("bytes only: %q", got)
	}
	two := diff.Result{Bytes: 4, Changes: []diff.Change{{Title: "a"}, {Title: "b"}}}
	if got := app.DefaultMessage(two); got != "edit: 2 params" {
		t.Errorf("params: %q", got)
	}
	r := diff.Result{Bytes: 3, Unmapped: []def.Range{{Start: 1, End: 2}}, Changes: []diff.Change{
		{Title: "Launch", Kind: def.KindFlag, Old: 0, New: 1},
		{Title: "Map", Kind: def.KindTable, Cells: 2, Total: 4, MaxDelta: 0.25, Axes: true},
		{Title: "Bad", Err: "past the end"},
	}}
	want := "- Launch: off → on\n- Map: 2 of 4 cells, max Δ 0.25, axis changed\n- Bad: past the end\n- 1 changed byte ranges outside any parameter"
	if got := app.MessageBody(r); got != want {
		t.Errorf("body:\n%s", got)
	}
}

func TestExport(t *testing.T) {
	w, _ := newWorkspace(t)
	s, err := w.Session()
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	tb := s.Def.Lookup("xdf:0x3002")
	if _, err := s.Edit(tb, edit.Single(2, 3), edit.Add(5), false); err != nil {
		t.Fatal(err)
	}
	if _, err := w.PrepareExport(s, filepath.Join(out, "x.bin")); !errors.Is(err, app.ErrUnsaved) {
		t.Fatalf("unsaved: %v", err)
	}
	if _, _, err := w.SaveRevision(s, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := w.PrepareExport(s, w.Path("bins/out.bin")); !errors.Is(err, app.ErrInsideWS) {
		t.Errorf("inside the workspace: %v", err)
	}
	if _, err := w.PrepareExport(s, ""); !errors.Is(err, app.ErrNotConfirmed) {
		t.Errorf("no path: %v", err)
	}
	path := w.DefaultExportPath(out)
	if !strings.HasPrefix(filepath.Base(path), "golf-") {
		t.Errorf("default path %s", path)
	}
	p, err := w.PrepareExport(s, path)
	if err != nil {
		t.Fatal(err)
	}
	if p.Revision == nil || len(p.Warnings) != 0 || p.Diff.Bytes == 0 || len(p.Diff.Changes) != 1 || p.Checksum.String() != "delegated (MHD)" {
		t.Fatalf("plan: rev %v, warnings %v, diff %+v, checksum %v", p.Revision, p.Warnings, p.Diff, p.Checksum)
	}
	if err := w.Export(p, w.FlashedTag()); err != nil {
		t.Fatal(err)
	}
	if w.FlashedTag() != "flashed-2026-12-13" {
		t.Errorf("tag %s", w.FlashedTag())
	}
	head, _ := w.Head()
	if len(head.Tags) != 1 || head.Tags[0] != "flashed-2026-12-13" {
		t.Errorf("tag: %+v", head)
	}
	// The export differs from stock only at the edited addresses.
	got, _ := os.ReadFile(path)
	stock, _ := os.ReadFile(w.Path(app.StockFile))
	n := 0
	for i := range got {
		if got[i] != stock[i] {
			n++
		}
	}
	if n != p.Diff.Bytes {
		t.Errorf("%d bytes differ from stock, the plan said %d", n, p.Diff.Bytes)
	}

	// Without a revision to match, export warns and won't tag.
	p.Revision = nil
	if err := w.Export(p, "x"); !errors.Is(err, app.ErrUnsaved) {
		t.Errorf("tag without a revision: %v", err)
	}
	// Exporting again over the file says it will be replaced.
	if p, err := w.PrepareExport(s, path); err != nil || len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "replaces") {
		t.Errorf("re-export warnings: %v %v", p, err)
	}
}

func TestExportWithoutStock(t *testing.T) {
	e, _ := env(t)
	w, err := app.Init(e, "golf", "", "ds1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.ImportBin(tuned(t, t.TempDir()), false); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Image(app.RevStock); !errors.Is(err, app.ErrUnknownRev) {
		t.Errorf("no stock: %v", err)
	}
	if _, _, err := w.ImportXDF(filepath.Join(fixtures, "synthetic.xdf")); err != nil {
		t.Fatal(err)
	}
	s, err := w.Session()
	if err != nil {
		t.Fatal(err)
	}
	p, err := w.PrepareExport(s, filepath.Join(t.TempDir(), "x.bin"))
	if err != nil || len(p.Warnings) != 1 || !p.Diff.Empty() {
		t.Fatalf("plan: %v %v", p.Warnings, err)
	}
}

func TestPendingReadImageAndSwitch(t *testing.T) {
	w, e := newWorkspace(t)
	s, err := w.Session()
	if err != nil {
		t.Fatal(err)
	}
	if ch, err := w.Pending(s); err != nil || !ch.Empty() || w.ConfigChanged() {
		t.Fatalf("nothing pending: %+v %v %v", ch, err, w.ConfigChanged())
	}
	if err := w.SetLocked(s, "xdf:0x1002", true); err != nil || !w.ConfigChanged() {
		t.Fatalf("a lock changes workspace.yaml: %v", err)
	}
	sc := s.Def.Lookup("xdf:0x1001")
	if _, err := s.Edit(sc, edit.Single(0, 0), edit.Set(201), false); err != nil {
		t.Fatal(err)
	}
	ch, err := w.Pending(s)
	if err != nil || app.DefaultMessage(ch) != "edit: u8 raw" {
		t.Fatalf("pending: %+v %v", ch, err)
	}
	stock, err := w.Image(app.RevStock)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := s.ReadImage(sc, stock); err != nil || r.Scalar.Value != 200 {
		t.Errorf("ReadImage(stock): %+v %v", r, err)
	}

	if _, err := app.Init(e, "other", "", ""); err != nil {
		t.Fatal(err)
	}
	names, last, err := w.Others()
	if err != nil || len(names) != 2 || last != "other" {
		t.Errorf("others: %v %q %v", names, last, err)
	}
	o, err := w.Open("golf")
	if err != nil || o.Config.Name != "golf" {
		t.Errorf("open golf: %v", err)
	}
	if _, err := w.Open("missing"); !errors.Is(err, app.ErrNoWorkspace) {
		t.Errorf("open missing: %v", err)
	}
}

func TestSaveNote(t *testing.T) {
	w, _ := newWorkspace(t)
	rel, err := w.SaveNote("Explain Boost limit (launch)!", app.AIAnswer{Text: "It limits boost.\n", Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rel, "notes/") || !strings.HasSuffix(rel, "-explain-boost-limit-launch.md") {
		t.Errorf("path = %s", rel)
	}
	b, err := os.ReadFile(w.Path(rel))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b); !strings.HasPrefix(got, "# Explain Boost limit (launch)!\n\n_AI-generated by m.") || !strings.HasSuffix(got, "It limits boost.\n") {
		t.Errorf("note:\n%s", got)
	}
	revs, _ := w.Revisions()
	if len(revs) == 0 || revs[0].Message != "note: Explain Boost limit (launch)!" {
		t.Errorf("not committed: %+v", revs)
	}
	if rel2, _ := w.SaveNote("???", app.AIAnswer{Text: "x", Model: "m"}); !strings.HasSuffix(rel2, "-note.md") {
		t.Errorf("empty slug: %s", rel2)
	}
}
