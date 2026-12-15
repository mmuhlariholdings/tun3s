package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
	"github.com/mmuhlariholdings/tun3s/internal/core/guard"

	"github.com/mmuhlariholdings/tun3s/internal/core/checksum"
	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/diff"
	"github.com/mmuhlariholdings/tun3s/internal/core/values"
)

// Workspace files, relative to the workspace directory (ADR-0011).
const (
	ConfigFile  = "workspace.yaml"
	StockFile   = "bins/stock.bin"
	WorkingFile = "bins/working.bin"
)

// Revision names that aren't commits.
const (
	RevStock   = "stock"   // the baseline
	RevWorking = "working" // bins/working.bin as it is on disk
)

// Config is workspace.yaml (SPEC §8). Paths are relative to the workspace,
// with forward slashes.
type Config struct {
	Name       string            `yaml:"name"`
	Vehicle    string            `yaml:"vehicle,omitempty"`
	FlashTool  string            `yaml:"flash_tool"`
	Checksum   string            `yaml:"checksum"`
	Definition string            `yaml:"definition,omitempty"`
	Baseline   string            `yaml:"baseline,omitempty"`
	Working    string            `yaml:"working"`
	Locked     []string          `yaml:"locked,omitempty"`  // parameter IDs (titles are accepted too)
	Imports    map[string]string `yaml:"imports,omitempty"` // imported original → SHA-256 (FR-WS-3)

	// Datalogs (M5).
	Logs          []string            `yaml:"logs,omitempty"`           // file names under logs/, in import order
	LogProfile    string              `yaml:"log_profile,omitempty"`    // mapping profile for the logs (FR-LOG-2)
	Channels      map[string]string   `yaml:"channels,omitempty"`       // semantic channel → column, over the profile
	AxisMap       map[string]AxisRefs `yaml:"axis_map,omitempty"`       // table ID → axis channels (FR-LOG-3)
	OverlayAssign string              `yaml:"overlay_assign,omitempty"` // nearest (default) or bilinear
}

// Env is what workspaces need from infra, injected by cmd/tun3s.
type Env struct {
	Loaders   Loaders
	LogLoader LogLoader                         // datalogs (infra/logcsv)
	Profiles  func() ([]datalog.Profile, error) // log mapping profiles (infra/config)
	Files     Files
	Repos     Repos
	Registry  Registry
	Codec     Codec
	Now       func() time.Time
	// GuardLimits lowers the guardrails' limits per family (config.yaml);
	// nil keeps the defaults (ADR-0024 §2).
	GuardLimits func() (map[explain.Family]guard.Limit, error)
	// ExpertBounds widens limits per family, up to the hard ceilings, with
	// the user's typed confirmation (config.yaml); nil widens nothing
	// (ADR-0024 §4).
	ExpertBounds func() (map[explain.Family]guard.Limit, error)
	// SaveExpertBound records a family's expert bounds with the phrase the
	// user typed; a zero limit removes them.
	SaveExpertBound func(f explain.Family, l guard.Limit, typed string) error
}

func (e Env) ready() error {
	if e.Files == nil || e.Repos.Init == nil || e.Repos.Open == nil || e.Registry == nil || e.Codec.Marshal == nil || e.Codec.Unmarshal == nil {
		return fmt.Errorf("workspaces: %w", ErrNotAvailable)
	}
	return nil
}

func (e Env) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// Workspace is a vehicle: its definition, stock and working ROMs, and their
// revisions in git (ADR-0006, ADR-0011).
type Workspace struct {
	Dir    string
	Config Config
	env    Env
	repo   Repo
}

var nameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Init creates a workspace named name in dir, or under the registry's root
// when dir is empty, and makes it the last used.
func Init(env Env, name, dir, flashTool string) (*Workspace, error) {
	if err := env.ready(); err != nil {
		return nil, err
	}
	if !nameRE.MatchString(name) {
		return nil, fmt.Errorf("%w: %q: use letters, digits, '.', '_' and '-'", ErrWorkspaceName, name)
	}
	known, err := env.Registry.Workspaces()
	if err != nil {
		return nil, err
	}
	if dir == "" {
		dir = filepath.Join(env.Registry.Root(), name)
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if d, ok := known[name]; ok && !samePath(d, dir) {
		return nil, fmt.Errorf("workspace %q %w at %s", name, ErrExists, d)
	}
	if env.Files.Exists(filepath.Join(dir, ConfigFile)) {
		return nil, fmt.Errorf("%s %w: it holds a workspace", dir, ErrExists)
	}
	if _, err := checksum.For("", flashTool); err != nil {
		return nil, err
	}
	for _, sub := range []string{"defs", "bins", "logs"} {
		if err := env.Files.MkdirAll(filepath.Join(dir, sub)); err != nil {
			return nil, err
		}
	}
	repo, err := env.Repos.Init(dir)
	if err != nil {
		return nil, err
	}
	if flashTool == "" {
		flashTool = "other"
	}
	w := &Workspace{
		Dir: dir, env: env, repo: repo,
		Config: Config{Name: name, FlashTool: flashTool, Checksum: "delegated", Working: WorkingFile},
	}
	if err := w.writeConfig(); err != nil {
		return nil, err
	}
	if _, err := repo.Commit("init: "+name, ConfigFile); err != nil {
		return nil, err
	}
	if err := env.Registry.Register(name, dir); err != nil {
		return nil, err
	}
	return w, env.Registry.SetLast(name)
}

// ErrWorkspaceName is returned for a workspace name tun3s can't use.
var ErrWorkspaceName = errors.New("invalid workspace name")

// OpenWorkspace opens a workspace by registered name or by directory; an
// empty ref opens the last one used. It becomes the last used.
func OpenWorkspace(env Env, ref string) (*Workspace, error) {
	if err := env.ready(); err != nil {
		return nil, err
	}
	if ref == "" {
		last, err := env.Registry.Last()
		if err != nil {
			return nil, err
		}
		if last == "" {
			return nil, fmt.Errorf("%w: run tun3s init NAME, or tun3s open --xdf FILE --bin FILE", ErrNoWorkspace)
		}
		ref = last
	}
	dir := ref
	if !env.Files.Exists(filepath.Join(dir, ConfigFile)) {
		known, err := env.Registry.Workspaces()
		if err != nil {
			return nil, err
		}
		d, ok := known[ref]
		if !ok {
			return nil, fmt.Errorf("%w %q: tun3s ws lists them", ErrNoWorkspace, ref)
		}
		dir = d
	}
	w := &Workspace{Dir: dir, env: env}
	b, err := env.Files.ReadFile(filepath.Join(dir, ConfigFile))
	if err != nil {
		return nil, err
	}
	if err := env.Codec.Unmarshal(b, &w.Config); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, ConfigFile), err)
	}
	if w.Config.Working == "" {
		w.Config.Working = WorkingFile
	}
	if w.repo, err = env.Repos.Open(dir); err != nil {
		return nil, err
	}
	if w.Config.Name != "" {
		if err := env.Registry.SetLast(w.Config.Name); err != nil {
			return nil, err
		}
	}
	return w, nil
}

// Workspaces lists the registered workspaces and the last used.
func Workspaces(env Env) (map[string]string, string, error) {
	if err := env.ready(); err != nil {
		return nil, "", err
	}
	ws, err := env.Registry.Workspaces()
	if err != nil {
		return nil, "", err
	}
	last, err := env.Registry.Last()
	return ws, last, err
}

// Path is a workspace-relative path on disk.
func (w *Workspace) Path(rel string) string { return filepath.Join(w.Dir, filepath.FromSlash(rel)) }

func (w *Workspace) writeConfig() error {
	b, err := w.env.Codec.Marshal(w.Config)
	if err != nil {
		return err
	}
	return w.env.Files.WriteFile(w.Path(ConfigFile), b)
}

// Checksum is the workspace's checksum status (FR-CHK-1).
func (w *Workspace) Checksum() checksum.Status {
	p, err := checksum.For(w.Config.Checksum, w.Config.FlashTool)
	if err != nil {
		return checksum.Status{State: checksum.StateUnknown, Detail: err.Error()}
	}
	return p.Status(nil)
}

// SetVehicle names the vehicle shown in the workbench and commits it.
func (w *Workspace) SetVehicle(v string) error {
	w.Config.Vehicle = v
	if err := w.writeConfig(); err != nil {
		return err
	}
	_, err := w.repo.Commit("edit: vehicle "+v, ConfigFile)
	return err
}

// Title is the vehicle, or the workspace name.
func (w *Workspace) Title() string {
	if w.Config.Vehicle != "" {
		return w.Config.Vehicle
	}
	return w.Config.Name
}

// --- import ------------------------------------------------------------------

// ImportBin copies a ROM into the workspace (FR-WS-3). The copy is
// read-only and its SHA-256 recorded. As stock it becomes the baseline;
// otherwise it becomes the working ROM. Either way it is committed.
func (w *Workspace) ImportBin(src string, asStock bool) (Revision, error) {
	b, err := w.env.Files.ReadFile(src)
	if err != nil {
		return Revision{}, err
	}
	base := filepath.Base(src)
	dst := "bins/" + base
	if asStock {
		dst = StockFile
	} else if dst == StockFile || dst == WorkingFile {
		return Revision{}, fmt.Errorf("%w: rename %s first: bins/%s is reserved", ErrExists, base, base)
	}
	for _, other := range []string{w.Config.Baseline, w.Config.Working} {
		if other == "" || other == dst || !w.env.Files.Exists(w.Path(other)) {
			continue
		}
		ob, err := w.env.Files.ReadFile(w.Path(other))
		if err != nil {
			return Revision{}, err
		}
		if len(ob) != len(b) {
			return Revision{}, fmt.Errorf("%w: %s is %d bytes, %s is %d", ErrSizeMismatch, base, len(b), other, len(ob))
		}
	}
	if err := w.importFile(src, dst); err != nil {
		return Revision{}, err
	}
	paths := []string{ConfigFile, dst}
	msg := "import: " + base
	switch {
	case asStock:
		w.Config.Baseline = dst
		msg += " as stock"
		if !w.env.Files.Exists(w.Path(w.Config.Working)) {
			if err := w.env.Files.WriteFile(w.Path(w.Config.Working), b); err != nil {
				return Revision{}, err
			}
			paths = append(paths, w.Config.Working)
		}
	default:
		if err := w.env.Files.WriteFile(w.Path(w.Config.Working), b); err != nil {
			return Revision{}, err
		}
		paths = append(paths, w.Config.Working)
		msg += " as the working ROM"
	}
	if err := w.writeConfig(); err != nil {
		return Revision{}, err
	}
	return w.repo.Commit(msg, paths...)
}

// importFile copies src to the workspace path dst once: importing the same
// bytes again is refused as ErrExists, other bytes under the same name too.
func (w *Workspace) importFile(src, dst string) error {
	if w.env.Files.Exists(w.Path(dst)) {
		return fmt.Errorf("%s %w in the workspace: originals are never replaced", dst, ErrExists)
	}
	sha, err := w.env.Files.Import(src, w.Path(dst))
	if err != nil {
		return err
	}
	if w.Config.Imports == nil {
		w.Config.Imports = map[string]string{}
	}
	w.Config.Imports[dst] = sha
	return nil
}

// ImportXDF copies a definition into the workspace and makes it the
// workspace's definition (FR-WS-4). It returns warnings: a declared size
// that doesn't match the ROM, and parameters outside it.
func (w *Workspace) ImportXDF(src string) (Revision, []string, error) {
	if w.env.Loaders.Definition == nil {
		return Revision{}, nil, fmt.Errorf("definition loading: %w", ErrNotAvailable)
	}
	d, err := w.env.Loaders.Definition(src)
	if err != nil {
		return Revision{}, nil, err
	}
	var warnings []string
	if w.env.Files.Exists(w.Path(w.Config.Working)) {
		b, err := w.env.Files.ReadFile(w.Path(w.Config.Working))
		if err != nil {
			return Revision{}, nil, err
		}
		if d.Size > 0 && d.Size != int64(len(b)) {
			warnings = append(warnings, fmt.Sprintf("%s declares %d bytes, but the ROM is %d", filepath.Base(src), d.Size, len(b)))
		}
		outside := 0
		for _, p := range d.Params {
			for _, r := range p.Ranges() {
				if r.Start < 0 || r.End > int64(len(b)) {
					outside++
					break
				}
			}
		}
		if outside > 0 {
			warnings = append(warnings, fmt.Sprintf("%d parameters lie outside the ROM", outside))
		}
	}
	dst := "defs/" + filepath.Base(src)
	if err := w.importFile(src, dst); err != nil {
		return Revision{}, nil, err
	}
	w.Config.Definition = dst
	if w.Config.Vehicle == "" && d.Title != "" {
		w.Config.Vehicle = d.Title
	}
	if err := w.writeConfig(); err != nil {
		return Revision{}, nil, err
	}
	rev, err := w.repo.Commit("import: "+filepath.Base(src), ConfigFile, dst)
	return rev, warnings, err
}

// --- sessions and revisions ---------------------------------------------------

// Session opens the workspace's definition and working ROM, with stock as
// the baseline and the workspace's locks.
func (w *Workspace) Session() (*Session, error) {
	if w.Config.Definition == "" {
		return nil, ErrNoDef
	}
	if !w.env.Files.Exists(w.Path(w.Config.Working)) {
		return nil, ErrNoROM
	}
	s, err := Open(w.env.Loaders, w.Path(w.Config.Definition), w.Path(w.Config.Working))
	if err != nil {
		return nil, err
	}
	if w.Config.Baseline != "" {
		if err := s.OpenStock(w.env.Loaders, w.Path(w.Config.Baseline)); err != nil {
			return nil, err
		}
	}
	for _, l := range w.Config.Locked {
		for _, p := range s.Def.Params {
			if c := p.Base(); string(c.ID) == l || c.Title == l {
				s.Lock(c.ID, true)
			}
		}
	}
	return s, nil
}

// SetLocked locks or unlocks a parameter and records it in workspace.yaml
// (FR-ED-5); the next revision commits it.
func (w *Workspace) SetLocked(s *Session, id def.ID, locked bool) error {
	s.Lock(id, locked)
	title := ""
	if p := s.Def.Lookup(id); p != nil {
		title = p.Base().Title
	}
	w.Config.Locked = slices.DeleteFunc(w.Config.Locked, func(l string) bool { return l == string(id) || title != "" && l == title })
	if locked {
		w.Config.Locked = append(w.Config.Locked, string(id))
		slices.Sort(w.Config.Locked)
	}
	return w.writeConfig()
}

// Revisions lists the workspace's revisions, newest first.
func (w *Workspace) Revisions() ([]Revision, error) { return w.repo.Log() }

// Head is the latest revision.
func (w *Workspace) Head() (Revision, error) { return w.repo.Resolve("HEAD") }

// Image returns a ROM by revision: "stock", "working" (the file on disk),
// or a commit (hash prefix, tag, HEAD, HEAD~n). A revision from before
// the first ROM import has none.
func (w *Workspace) Image(rev string) ([]byte, error) {
	switch rev {
	case RevStock:
		if w.Config.Baseline == "" {
			return nil, fmt.Errorf("%w: no stock ROM: run tun3s import bin FILE --as stock", ErrUnknownRev)
		}
		return w.env.Files.ReadFile(w.Path(w.Config.Baseline))
	case RevWorking:
		return w.env.Files.ReadFile(w.Path(w.Config.Working))
	}
	b, err := w.repo.Read(rev, w.Config.Working)
	if err != nil && !errors.Is(err, ErrUnknownRev) {
		return nil, fmt.Errorf("%w: %s has no ROM", ErrUnknownRev, rev)
	}
	return b, err
}

// Diff compares two ROMs by revision (see Image) through the workspace's
// definition.
func (w *Workspace) Diff(d *def.Definition, a, b string) (diff.Result, error) {
	ia, err := w.Image(a)
	if err != nil {
		return diff.Result{}, err
	}
	ib, err := w.Image(b)
	if err != nil {
		return diff.Result{}, err
	}
	return diff.Images(d, ia, ib)
}

// Changes is what a revision changed from the one before it, or from stock
// for the first ROM.
func (w *Workspace) Changes(d *def.Definition, rev string) (diff.Result, error) {
	cur, err := w.Image(rev)
	if err != nil {
		return diff.Result{}, err
	}
	prev, err := w.Image(rev + "~1")
	if err != nil {
		if prev, err = w.Image(RevStock); err != nil {
			prev = cur
		}
	}
	return diff.Images(d, prev, cur)
}

// Untracked reports whether the working ROM on disk matches no revision:
// it was changed outside tun3s (SPEC §9.4).
func (w *Workspace) Untracked() (bool, error) {
	cur, err := w.Image(RevWorking)
	if err != nil {
		return false, err
	}
	revs, err := w.repo.Log()
	if err != nil {
		return false, err
	}
	for _, r := range revs {
		if b, err := w.repo.Read(r.ID, w.Config.Working); err == nil && string(b) == string(cur) {
			return false, nil
		}
	}
	return true, nil
}

// Pending is what SaveRevision would record: the session's ROM against
// the latest revision.
func (w *Workspace) Pending(s *Session) (diff.Result, error) {
	if s.Image == nil {
		return diff.Result{}, ErrNoImage
	}
	cur := s.Image.Bytes()
	prev, err := w.Image("HEAD")
	if err != nil {
		prev = cur
	}
	return diff.Images(s.Def, prev, cur)
}

// ConfigChanged reports whether workspace.yaml (locks, vehicle) changed
// since the latest revision, so a revision would record something.
func (w *Workspace) ConfigChanged() bool {
	saved, err := w.repo.Read("HEAD", ConfigFile)
	if err != nil {
		return true
	}
	cur, err := w.env.Files.ReadFile(w.Path(ConfigFile))
	return err != nil || string(cur) != string(saved)
}

// Open opens another workspace with the same environment (FR-WS-4).
func (w *Workspace) Open(ref string) (*Workspace, error) { return OpenWorkspace(w.env, ref) }

// Others lists every registered workspace by name, and the last used.
func (w *Workspace) Others() (map[string]string, string, error) { return Workspaces(w.env) }

// SaveRevision writes the session's ROM to the working file and commits it
// with workspace.yaml (FR-ED-3). The message's first line is message, or
// "edit: N params"; the body lists what changed since the last revision.
func (w *Workspace) SaveRevision(s *Session, message string) (Revision, diff.Result, error) {
	if s.Image == nil {
		return Revision{}, diff.Result{}, ErrNoImage
	}
	cur := s.Image.Bytes()
	ch, err := w.Pending(s)
	if err != nil {
		return Revision{}, diff.Result{}, err
	}
	if message = strings.TrimSpace(message); message == "" {
		message = DefaultMessage(ch)
	}
	if body := MessageBody(ch); body != "" {
		message += "\n\n" + body
	}
	if marks, err := w.Provenance(s, nil); err == nil {
		if t := CountAI(ch, marks).Trailer(); t != "" {
			message += "\n\n" + t
		}
	}
	if err := w.env.Files.WriteFile(w.Path(w.Config.Working), cur); err != nil {
		return Revision{}, ch, err
	}
	rev, err := w.repo.Commit(message, ConfigFile, w.Config.Working)
	if err != nil {
		return Revision{}, ch, err
	}
	s.markSaved(w.Path(w.Config.Working))
	return rev, ch, nil
}

// DescribeChange says what changed in one parameter, in its unit:
// "200 → 210", "on → off", "4 of 64 cells, max Δ 2.5 hPa, axis changed".
func DescribeChange(d *def.Definition, c diff.Change) string {
	dec, unit := -1, ""
	if p := d.Lookup(c.ID); p != nil {
		dec = p.Base().Decimals
		if u := p.Base().Unit; u != "" && u != "-" {
			unit = " " + u
		}
	}
	f := func(v float64) string { return values.Format(v, dec) }
	switch {
	case c.Err != "":
		return "can't read: " + c.Err
	case c.Kind == def.KindFlag:
		return onOffText(c.Old) + " → " + onOffText(c.New)
	case c.Kind == def.KindScalar:
		return f(c.Old) + " → " + f(c.New) + unit
	}
	what := fmt.Sprintf("%d of %d cells, max Δ %s%s", c.Cells, c.Total, f(c.MaxDelta), unit)
	if c.Axes {
		what += ", axis changed"
	}
	return what
}

// DefaultMessage is "edit: 3 params", or "edit: settings" when only
// workspace.yaml changed.
func DefaultMessage(ch diff.Result) string {
	switch n := len(ch.Changes); {
	case ch.Empty():
		return "edit: settings"
	case n == 1:
		return "edit: " + ch.Changes[0].Title
	case n == 0:
		return fmt.Sprintf("edit: %d bytes", ch.Bytes)
	default:
		return fmt.Sprintf("edit: %d params", n)
	}
}

// MessageBody lists the changed parameters with their max Δ (ADR-0006).
func MessageBody(ch diff.Result) string {
	var b strings.Builder
	for _, c := range ch.Changes {
		fmt.Fprintf(&b, "- %s", c.Title)
		switch {
		case c.Err != "":
			fmt.Fprintf(&b, ": %s", c.Err)
		case c.Kind == def.KindFlag:
			fmt.Fprintf(&b, ": %s → %s", onOffText(c.Old), onOffText(c.New))
		case c.Kind == def.KindScalar:
			fmt.Fprintf(&b, ": %s → %s", trim(c.Old), trim(c.New))
		default:
			fmt.Fprintf(&b, ": %d of %d cells, max Δ %s", c.Cells, c.Total, trim(c.MaxDelta))
			if c.Axes {
				b.WriteString(", axis changed")
			}
		}
		b.WriteByte('\n')
	}
	if len(ch.Unmapped) > 0 {
		fmt.Fprintf(&b, "- %d changed byte ranges outside any parameter\n", len(ch.Unmapped))
	}
	return strings.TrimRight(b.String(), "\n")
}

func onOffText(v float64) string {
	if v != 0 {
		return "on"
	}
	return "off"
}

func trim(v float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.4f", v), "0"), ".")
}

// --- export ------------------------------------------------------------------

// ExportPlan is everything export shows before it writes (SPEC §9.2).
type ExportPlan struct {
	Path     string
	Image    []byte
	Diff     diff.Result // against the baseline
	Checksum checksum.Status
	Revision *Revision // the revision the ROM matches, if it is the latest
	Warnings []string
	// AI counts the changed cells that hold values accepted from proposals
	// (ADR-0024 §2): export asks to confirm them separately.
	AI AICount
}

// ErrUnsaved is returned when exporting a session with unsaved edits.
var ErrUnsaved = errors.New("the ROM has unsaved edits: save a revision first")

// PrepareExport checks an export of the session's ROM to path: it must be
// saved, the same size as the baseline (SPEC §9.3), and go outside the
// workspace. The plan carries the diff against stock and the checksum
// status, for the user to confirm.
func (w *Workspace) PrepareExport(s *Session, path string) (*ExportPlan, error) {
	if s.Image == nil {
		return nil, ErrNoImage
	}
	if s.Dirty() {
		return nil, ErrUnsaved
	}
	if path == "" {
		return nil, fmt.Errorf("%w: give a path to export to", ErrNotConfirmed)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if inside(w.Dir, abs) {
		return nil, fmt.Errorf("%w: %s is inside %s", ErrInsideWS, path, w.Dir)
	}
	img := s.Image.Bytes()
	p := &ExportPlan{Path: abs, Image: img, Checksum: w.Checksum()}
	base := s.Baseline().Bytes()
	if len(base) != len(img) {
		return nil, fmt.Errorf("%w: the baseline is %d bytes, the ROM %d: refusing to export", ErrSizeMismatch, len(base), len(img))
	}
	if p.Diff, err = diff.Images(s.Def, base, img); err != nil {
		return nil, err
	}
	if w.Config.Baseline == "" {
		p.Warnings = append(p.Warnings, "no stock ROM: the diff is against the ROM as opened")
	}
	if head, err := w.Head(); err == nil {
		if b, err := w.Image(head.ID); err == nil && string(b) == string(img) {
			p.Revision = &head
		}
	}
	if p.Revision == nil {
		p.Warnings = append(p.Warnings, "the ROM matches no saved revision: it was changed outside tun3s")
	}
	if len(p.Diff.Unmapped) > 0 {
		p.Warnings = append(p.Warnings, fmt.Sprintf("%d changed byte ranges lie outside every parameter", len(p.Diff.Unmapped)))
	}
	if w.env.Files.Exists(abs) {
		p.Warnings = append(p.Warnings, abs+" exists: exporting replaces it")
	}
	if marks, err := w.Provenance(s, img); err == nil {
		p.AI = CountAI(p.Diff, marks)
	}
	return p, nil
}

// Export writes a prepared plan through save (fsx.AtomicWrite). With a tag
// it also names the exported revision, e.g. flashed-2026-12-13.
func (w *Workspace) Export(p *ExportPlan, tag string) error {
	if err := w.env.Files.WriteFile(p.Path, p.Image); err != nil {
		return err
	}
	if tag == "" {
		return nil
	}
	if p.Revision == nil {
		return fmt.Errorf("exported, but not tagged: %w", ErrUnsaved)
	}
	return w.repo.Tag(p.Revision.ID, tag)
}

// FlashedTag is the default tag for an export: flashed-YYYY-MM-DD.
func (w *Workspace) FlashedTag() string { return "flashed-" + w.env.now().Format("2006-01-02") }

// DefaultExportPath is <name>-<revision>.bin in dir.
func (w *Workspace) DefaultExportPath(dir string) string {
	name := w.Config.Name
	if head, err := w.Head(); err == nil {
		name += "-" + head.Short()
	}
	return filepath.Join(dir, name+".bin")
}

// inside reports whether path is dir or under it.
func inside(dir, p string) bool {
	d, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(d, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
