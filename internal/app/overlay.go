package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/overlay"
)

// Datalogs in a workspace and their overlay on tables (M5, ARCHITECTURE §7).

// Overlay errors.
var (
	ErrNoLog       = errors.New("no log")
	ErrNoChannel   = errors.New("no such channel in the log")
	ErrAxisNumbers = errors.New("the axis has labels, not numbers")
	ErrNotTable    = errors.New("overlays need a table")
	ErrNoProfile   = errors.New("no such log profile")
)

// LogLoader reads a datalog file; cmd/tun3s supplies infra/logcsv.Load.
type LogLoader func(path string) (*datalog.Frame, error)

// AxisRefs names the log channels a table's axes follow (FR-LOG-3): a
// semantic channel such as "rpm", or a column name.
type AxisRefs struct {
	X string `yaml:"x,omitempty"`
	Y string `yaml:"y,omitempty"`
}

// Log is a datalog with its mapping to semantic channels.
type Log struct {
	Name    string // file name under logs/
	Frame   *datalog.Frame
	Profile datalog.Profile
	Mapping datalog.Mapping
}

// Channel resolves a semantic channel or a column name; nil if neither.
func (l *Log) Channel(ref string) *datalog.Channel { return l.Mapping.Channel(l.Frame, ref) }

// Mapped lists the semantic channels found, as "semantic → column", sorted.
func (l *Log) Mapped() []string {
	var out []string
	for sem, i := range l.Mapping {
		out = append(out, sem+" → "+l.Frame.Channels[i].Name)
	}
	sort.Strings(out)
	return out
}

// Missing lists the profile's semantic channels the log lacks.
func (l *Log) Missing() []string { return l.Mapping.Missing(l.Profile) }

// Refs lists what a channel picker offers: the mapped semantic channels,
// then every column that isn't mapped.
func (l *Log) Refs() []string {
	var sems []string
	used := map[int]bool{}
	for sem, i := range l.Mapping {
		sems = append(sems, sem)
		used[i] = true
	}
	sort.Strings(sems)
	for i, c := range l.Frame.Channels {
		if _, _, ok := c.Range(); ok && !used[i] {
			sems = append(sems, c.Name)
		}
	}
	return sems
}

func (w *Workspace) profiles() ([]datalog.Profile, error) {
	if w.env.Profiles == nil {
		return nil, nil
	}
	return w.env.Profiles()
}

// profileFor picks the mapping profile for a log: name if given, else the
// workspace's, else the one that maps the most columns, preferring the one
// named after the flash tool on a tie.
func (w *Workspace) profileFor(f *datalog.Frame, name string) (datalog.Profile, error) {
	ps, err := w.profiles()
	if err != nil {
		return datalog.Profile{}, err
	}
	for _, want := range []string{name, w.Config.LogProfile} {
		if want == "" {
			continue
		}
		for _, p := range ps {
			if p.Name == want {
				return p, nil
			}
		}
		if want == name {
			return datalog.Profile{}, fmt.Errorf("%w: %s", ErrNoProfile, name)
		}
	}
	// Best keeps the first of equals, so put the flash tool's first.
	slices.SortStableFunc(ps, func(a, b datalog.Profile) int {
		switch {
		case a.Name == w.Config.FlashTool && b.Name != w.Config.FlashTool:
			return -1
		case b.Name == w.Config.FlashTool && a.Name != w.Config.FlashTool:
			return 1
		}
		return 0
	})
	return datalog.Best(ps, f), nil
}

// ImportLog copies a datalog into logs/ (read-only) and commits it. The
// profile (or the workspace's, or a guess) maps its columns; overrides
// (semantic → column) are kept in workspace.yaml for every log.
func (w *Workspace) ImportLog(src, profile string, overrides map[string]string) (Revision, *Log, error) {
	if w.env.LogLoader == nil {
		return Revision{}, nil, fmt.Errorf("log loading: %w", ErrNotAvailable)
	}
	f, err := w.env.LogLoader(src)
	if err != nil {
		return Revision{}, nil, err
	}
	p, err := w.profileFor(f, profile)
	if err != nil {
		return Revision{}, nil, err
	}
	for sem, col := range overrides {
		if (datalog.Mapping{}).Channel(f, col) == nil {
			return Revision{}, nil, fmt.Errorf("%w: %s (for %s)", ErrNoChannel, col, sem)
		}
	}
	name := filepath.Base(src)
	dst := "logs/" + name
	if err := w.importFile(src, dst); err != nil {
		return Revision{}, nil, err
	}
	if profile != "" || w.Config.LogProfile == "" {
		w.Config.LogProfile = p.Name
	}
	for sem, col := range overrides {
		if w.Config.Channels == nil {
			w.Config.Channels = map[string]string{}
		}
		w.Config.Channels[sem] = col
	}
	if !slices.Contains(w.Config.Logs, name) {
		w.Config.Logs = append(w.Config.Logs, name)
	}
	if err := w.writeConfig(); err != nil {
		return Revision{}, nil, err
	}
	rev, err := w.repo.Commit("import: "+name+" (log)", ConfigFile, dst)
	if err != nil {
		return Revision{}, nil, err
	}
	return rev, &Log{Name: name, Frame: f, Profile: p, Mapping: p.Map(f, w.Config.Channels)}, nil
}

// Logs lists the workspace's logs, in import order.
func (w *Workspace) Logs() []string { return slices.Clone(w.Config.Logs) }

// OpenLog reads a workspace log by name; "" means the latest import.
func (w *Workspace) OpenLog(name string) (*Log, error) {
	if len(w.Config.Logs) == 0 {
		return nil, fmt.Errorf("%w: run tun3s import log FILE.csv", ErrNoLog)
	}
	if name == "" {
		name = w.Config.Logs[len(w.Config.Logs)-1]
	}
	name = strings.TrimPrefix(name, "logs/")
	if !slices.Contains(w.Config.Logs, name) {
		return nil, fmt.Errorf("%w named %s: the workspace has %s", ErrNoLog, name, strings.Join(w.Config.Logs, ", "))
	}
	if w.env.LogLoader == nil {
		return nil, fmt.Errorf("log loading: %w", ErrNotAvailable)
	}
	f, err := w.env.LogLoader(w.Path("logs/" + name))
	if err != nil {
		return nil, err
	}
	p, err := w.profileFor(f, "")
	if err != nil {
		return nil, err
	}
	return &Log{Name: name, Frame: f, Profile: p, Mapping: p.Map(f, w.Config.Channels)}, nil
}

// AxisRefs is the table's axis map, and whether it was set; unset, it is
// a guess from the axes' units.
func (w *Workspace) AxisRefs(t *def.Table) (AxisRefs, bool) {
	if r, ok := w.Config.AxisMap[string(t.ID)]; ok {
		return r, true
	}
	r := AxisRefs{X: GuessChannel(t.X.Unit)}
	if t.Data.Rows != 1 || t.Y.Source != def.AxisIndex {
		r.Y = GuessChannel(t.Y.Unit)
	}
	return r, false
}

// SetAxisRefs records a table's axis map in workspace.yaml; the next
// revision commits it.
func (w *Workspace) SetAxisRefs(id def.ID, r AxisRefs) error {
	if w.Config.AxisMap == nil {
		w.Config.AxisMap = map[string]AxisRefs{}
	}
	w.Config.AxisMap[string(id)] = r
	return w.writeConfig()
}

// CommitConfig commits workspace.yaml alone, for settings changed outside
// the workbench (an axis map from the CLI). ErrNoChanges when nothing
// changed.
func (w *Workspace) CommitConfig(message string) (Revision, error) {
	return w.repo.Commit(message, ConfigFile)
}

// SetAssign records how samples are assigned to cells.
func (w *Workspace) SetAssign(a overlay.Assign) error {
	w.Config.OverlayAssign = a.String()
	return w.writeConfig()
}

// Assign is the workspace's cell assignment (nearest unless set).
func (w *Workspace) Assign() overlay.Assign {
	if w.Config.OverlayAssign == overlay.Bilinear.String() {
		return overlay.Bilinear
	}
	return overlay.Nearest
}

// GuessChannel suggests a semantic channel from an axis unit.
func GuessChannel(unit string) string {
	switch u := strings.ToLower(strings.TrimSpace(unit)); {
	case u == "rpm" || u == "1/min" || strings.Contains(u, "rpm"):
		return "rpm"
	case strings.Contains(u, "pedal") || strings.Contains(u, "throttle") || strings.Contains(u, "tps"):
		return "throttle"
	case u == "gear":
		return "gear"
	case u == "%" || strings.Contains(u, "load"):
		return "load"
	case u == "hpa" || u == "kpa" || u == "mbar" || u == "bar" || u == "psi":
		return "boost_actual"
	case u == "°c" || u == "c" || u == "degc":
		return "iat"
	case u == "km/h" || u == "mph":
		return "speed"
	case u == "λ" || u == "lambda":
		return "lambda"
	}
	return ""
}

// OverlaySpec says which channels to use and which samples to keep.
type OverlaySpec struct {
	Axes   AxisRefs
	Value  string // channel to average per cell (value and deviation modes)
	Target string // channel to subtract (deviation mode)
	Filter overlay.Filter
	Assign overlay.Assign
}

// OverlayResult is a table's overlay and the columns it read.
type OverlayResult struct {
	overlay.Result
	X, Y, Value, Target string // column names, "" when unused
}

// Overlay bins the log's samples into the table's cells.
func Overlay(s *Session, p def.Parameter, l *Log, spec OverlaySpec) (*OverlayResult, error) {
	t, ok := p.(*def.Table)
	if !ok {
		return nil, fmt.Errorf("%s: %w", p.Base().Title, ErrNotTable)
	}
	if l == nil {
		return nil, ErrNoLog
	}
	rd, err := s.Read(t)
	if err != nil {
		return nil, err
	}
	tb := rd.Table
	oneD := tb.Rows == 1 && t.Y.Source == def.AxisIndex
	if !tb.X.Numeric || !oneD && !tb.Y.Numeric {
		return nil, fmt.Errorf("%s: %w", t.Title, ErrAxisNumbers)
	}
	res := &OverlayResult{}
	pick := func(what, ref string, need bool) (*datalog.Channel, error) {
		if ref == "" {
			if need {
				return nil, fmt.Errorf("%w: choose the %s channel", ErrNoChannel, what)
			}
			return nil, nil
		}
		c := l.Channel(ref)
		if c == nil {
			return nil, fmt.Errorf("%w: %s (%s)", ErrNoChannel, ref, what)
		}
		return c, nil
	}
	values := func(c *datalog.Channel) []float64 {
		if c == nil {
			return nil
		}
		return c.Values
	}
	name := func(c *datalog.Channel) string {
		if c == nil {
			return ""
		}
		return c.Name
	}
	xc, err := pick("x axis", spec.Axes.X, true)
	if err != nil {
		return nil, err
	}
	yc, err := pick("y axis", spec.Axes.Y, !oneD)
	if err != nil {
		return nil, err
	}
	vc, err := pick("value", spec.Value, false)
	if err != nil {
		return nil, err
	}
	tc, err := pick("target", spec.Target, false)
	if err != nil {
		return nil, err
	}
	var keep []bool
	if !spec.Filter.Empty() {
		fin := overlay.FilterInput{Time: l.Frame.Time}
		if c := l.Channel("throttle"); c != nil {
			fin.Throttle = c.Values
		}
		if c := l.Channel("gear"); c != nil {
			fin.Gear = c.Values
		}
		if c := l.Channel("rpm"); c != nil {
			fin.RPM = c.Values
		}
		if keep, err = overlay.Mask(spec.Filter, fin); err != nil {
			return nil, err
		}
	}
	in := overlay.Input{
		X: tb.X.Values, XS: xc.Values, Time: l.Frame.Time,
		Value: values(vc), Target: values(tc), Keep: keep, Assign: spec.Assign,
	}
	if oneD {
		in.Y = []float64{0}
	} else {
		in.Y, in.YS = tb.Y.Values, yc.Values
	}
	r, err := overlay.Bin(in)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", t.Title, err)
	}
	res.Result = r
	res.X, res.Y, res.Value, res.Target = name(xc), name(yc), name(vc), name(tc)
	return res, nil
}
