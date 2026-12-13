package app

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/expr"
	"github.com/mmuhlariholdings/tun3s/internal/core/image"
	"github.com/mmuhlariholdings/tun3s/internal/core/values"
)

// Errors returned by the session.
var (
	ErrNoDefinition = errors.New("no definition given")
	ErrNoImage      = errors.New("no ROM image loaded")
	ErrNotFound     = errors.New("no parameter matches")
	ErrNotAvailable = errors.New("not available in this build")
	ErrSizeMismatch = errors.New("the stock ROM and the ROM differ in size")
)

// DefinitionLoader reads a definition file; infra/xdf.Load implements it.
type DefinitionLoader func(path string) (*def.Definition, error)

// BinLoader reads a ROM image read-only; infra/fsx.ReadBin implements it.
type BinLoader func(path string) ([]byte, error)

// Loaders are the infra ports a session needs, injected by cmd/tun3s.
type Loaders struct {
	Definition DefinitionLoader
	Bin        BinLoader
}

// Session is a definition and, optionally, a ROM image to read with it.
type Session struct {
	Def     *def.Definition
	Image   *image.Image // nil when no bin was given
	Stock   *image.Image // baseline to compare against; nil when none was given
	DefPath string
	BinPath string

	StockPath string
	SavedPath string // where Save last wrote the ROM

	opened    *image.Image // the ROM as loaded: the baseline without a stock ROM
	history   image.History
	locked    map[def.ID]bool
	inverters map[def.ID]*expr.Inverter
	savedSHA  string // the ROM as loaded or last saved, for Dirty
}

// Open loads a definition and, if binPath isn't empty, a ROM image.
func Open(l Loaders, defPath, binPath string) (*Session, error) {
	if defPath == "" {
		return nil, ErrNoDefinition
	}
	if l.Definition == nil {
		return nil, fmt.Errorf("definition loading: %w", ErrNotAvailable)
	}
	d, err := l.Definition(defPath)
	if err != nil {
		return nil, err
	}
	s := &Session{Def: d, DefPath: defPath, BinPath: binPath}
	if binPath != "" {
		if l.Bin == nil {
			return nil, fmt.Errorf("ROM loading: %w", ErrNotAvailable)
		}
		b, err := l.Bin(binPath)
		if err != nil {
			return nil, err
		}
		s.Image, s.opened = image.New(b), image.New(b)
		s.savedSHA = s.Image.SHA256()
	}
	return s, nil
}

// OpenStock loads the baseline image to compare the ROM against. It must
// be the same size as the ROM.
func (s *Session) OpenStock(l Loaders, path string) error {
	if s.Image == nil {
		return ErrNoImage
	}
	if l.Bin == nil {
		return fmt.Errorf("ROM loading: %w", ErrNotAvailable)
	}
	b, err := l.Bin(path)
	if err != nil {
		return err
	}
	if len(b) != s.Image.Len() {
		return fmt.Errorf("%w: %s is %d bytes, %s is %d", ErrSizeMismatch, path, len(b), s.BinPath, s.Image.Len())
	}
	s.Stock, s.StockPath = image.New(b), path
	return nil
}

// ListQuery filters List. A nil Kind matches every kind; Text matches
// title, ID, category or unit, ignoring case.
type ListQuery struct {
	Kind *def.Kind
	Text string
}

// List returns matching parameters in definition order.
func (s *Session) List(q ListQuery) []def.Parameter {
	text := strings.ToLower(strings.TrimSpace(q.Text))
	var out []def.Parameter
	for _, p := range s.Def.Params {
		if q.Kind != nil && p.Kind() != *q.Kind {
			continue
		}
		if text != "" && !matches(p, text) {
			continue
		}
		out = append(out, p)
	}
	return out
}

func matches(p def.Parameter, text string) bool {
	b := p.Base()
	fields := append([]string{b.Title, string(b.ID), b.Unit}, b.Categories...)
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), text) {
			return true
		}
	}
	return false
}

// AmbiguousError is returned when a query matches several parameters.
type AmbiguousError struct {
	Query   string
	Matches []def.Parameter
}

func (e *AmbiguousError) Error() string {
	var names []string
	for i, p := range e.Matches {
		if i == 5 {
			names = append(names, fmt.Sprintf("and %d more", len(e.Matches)-5))
			break
		}
		names = append(names, fmt.Sprintf("%q (%s)", p.Base().Title, p.Base().ID))
	}
	return fmt.Sprintf("%q matches %d parameters: %s", e.Query, len(e.Matches), strings.Join(names, ", "))
}

// Find resolves a query to one parameter: an ID (with or without the
// "xdf:" prefix), then an exact title, then a title containing the query.
func (s *Session) Find(query string) (def.Parameter, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, fmt.Errorf("%w %q", ErrNotFound, query)
	}
	for _, id := range []def.ID{def.ID(q), def.ID("xdf:" + strings.ToLower(q))} {
		if p := s.Def.Lookup(id); p != nil {
			return p, nil
		}
	}
	lq := strings.ToLower(q)
	var exact, partial []def.Parameter
	for _, p := range s.Def.Params {
		t := strings.ToLower(p.Base().Title)
		switch {
		case t == lq:
			exact = append(exact, p)
		case strings.Contains(t, lq):
			partial = append(partial, p)
		}
	}
	for _, set := range [][]def.Parameter{exact, partial} {
		switch len(set) {
		case 0:
			continue
		case 1:
			return set[0], nil
		default:
			return nil, &AmbiguousError{Query: q, Matches: set}
		}
	}
	return nil, fmt.Errorf("%w %q", ErrNotFound, query)
}

// Reading is a parameter's current value. Exactly one of Scalar, Flag and
// Table is set. Analysis says whether scalars and tables can be written.
type Reading struct {
	Param    def.Parameter
	Scalar   *values.Scalar
	Flag     *values.Flag
	Table    *values.Table
	Analysis expr.Analysis
}

// Read reads a parameter from the ROM.
func (s *Session) Read(p def.Parameter) (*Reading, error) { return s.read(s.Image, p) }

// ReadStock reads a parameter from the stock ROM.
func (s *Session) ReadStock(p def.Parameter) (*Reading, error) {
	if s.Stock == nil {
		return nil, fmt.Errorf("stock: %w", ErrNoImage)
	}
	return s.read(s.Stock, p)
}

// Baseline is what edits are compared with and reverted to: the stock ROM,
// or else the ROM as it was opened. It is nil without a ROM.
func (s *Session) Baseline() *image.Image {
	if s.Stock != nil {
		return s.Stock
	}
	return s.opened
}

// ReadImage reads a parameter from another ROM of the same size, such as
// a saved revision.
func (s *Session) ReadImage(p def.Parameter, rom []byte) (*Reading, error) {
	return s.read(image.New(rom), p)
}

// ReadBaseline reads a parameter from the baseline.
func (s *Session) ReadBaseline(p def.Parameter) (*Reading, error) {
	return s.read(s.Baseline(), p)
}

func (s *Session) read(img *image.Image, p def.Parameter) (*Reading, error) {
	if img == nil {
		return nil, ErrNoImage
	}
	r := &Reading{Param: p}
	switch p := p.(type) {
	case *def.Scalar:
		v, err := values.ReadScalar(img, p)
		if err != nil {
			return nil, err
		}
		r.Scalar, r.Analysis = &v, p.Scale.Analyze(p.Layout)
	case *def.Flag:
		v, err := values.ReadFlag(img, p)
		if err != nil {
			return nil, err
		}
		r.Flag = &v
	case *def.Table:
		v, err := values.ReadTable(s.Def, img, p)
		if err != nil {
			return nil, err
		}
		r.Table, r.Analysis = v, p.Scale.Analyze(p.Data.Layout)
	}
	return r, nil
}

// Check returns the loader's diagnostics, the definition checks (against
// the image size when there is one) and a summary of unknown items.
func (s *Session) Check() []def.Diagnostic {
	out := append([]def.Diagnostic(nil), s.Def.Diagnostics...)
	var size int64
	if s.Image != nil {
		size = int64(s.Image.Len())
	}
	out = append(out, def.Check(s.Def, size)...)
	if len(s.Def.Unknown) > 0 {
		keys := make([]string, 0, len(s.Def.Unknown))
		for k := range s.Def.Unknown {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = fmt.Sprintf("%s ×%d", k, s.Def.Unknown[k])
		}
		out = append(out, def.Diagnostic{
			Severity: def.Info, Code: "unknown",
			Message: "kept but not used: " + strings.Join(parts, ", "),
		})
	}
	return out
}
