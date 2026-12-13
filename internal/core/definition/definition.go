// Package definition is the format-neutral model of a calibration
// definition (ADR-0004): parameters (scalars, flags and tables), their
// absolute addresses, element layouts and scaling. Loaders such as
// infra/xdf resolve format quirks (base offsets, type flags) so the core
// only sees explicit layouts.
package definition

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mmuhlariholdings/tun3s/internal/core/codec"
	"github.com/mmuhlariholdings/tun3s/internal/core/expr"
)

// Layout is how one element is stored.
type Layout = codec.Layout

// Domain errors.
var (
	ErrGrid    = errors.New("invalid grid")
	ErrScaling = errors.New("invalid scaling")
)

// ID identifies a parameter. XDF loaders use "xdf:<uniqueid>".
type ID string

// Kind is the kind of parameter.
type Kind int

const (
	KindScalar Kind = iota
	KindFlag
	KindTable
)

func (k Kind) String() string {
	switch k {
	case KindScalar:
		return "scalar"
	case KindFlag:
		return "flag"
	case KindTable:
		return "table"
	}
	return fmt.Sprintf("Kind(%d)", int(k))
}

// ParseKind reads a kind name; "constant" is accepted for scalar.
func ParseKind(s string) (Kind, bool) {
	switch strings.ToLower(s) {
	case "scalar", "constant":
		return KindScalar, true
	case "flag":
		return KindFlag, true
	case "table":
		return KindTable, true
	}
	return 0, false
}

// Range is a half-open byte range [Start, End).
type Range struct{ Start, End int64 }

// Overlaps reports whether two ranges share a byte.
func (r Range) Overlaps(o Range) bool { return r.Start < o.End && o.Start < r.End }

// Common holds what every parameter has.
type Common struct {
	ID          ID
	Title       string
	Description string
	Categories  []string // category names, in source order
	Unit        string
	Decimals    int               // display precision; -1 when not given
	Raw         map[string]string // source attributes the model doesn't use, kept for the describe view
}

// Base returns the common fields.
func (c *Common) Base() *Common { return c }

// Parameter is a scalar, flag or table.
type Parameter interface {
	Base() *Common
	Kind() Kind
	Ranges() []Range // bytes the parameter reads from the image
}

// Bounds are optional engineering-unit limits for editing.
type Bounds struct {
	Min, Max float64
	Set      bool
}

// Scaling converts raw values to engineering values.
type Scaling struct {
	Equation string
	Expr     *expr.Expr
	Err      error // set when the equation doesn't parse
}

// NewScaling parses an equation in X; an empty equation means X. vars are
// other variable names the equation may use (links to other parameters).
func NewScaling(equation string, vars ...string) Scaling {
	equation = strings.TrimSpace(equation)
	if equation == "" {
		equation = "X"
	}
	e, err := expr.Parse(equation, vars...)
	if err != nil {
		return Scaling{Equation: equation, Err: fmt.Errorf("%w: %q: %w", ErrScaling, equation, err)}
	}
	return Scaling{Equation: equation, Expr: e}
}

// Forward converts a raw value.
func (s Scaling) Forward(raw float64) (float64, error) {
	if s.Err != nil {
		return 0, s.Err
	}
	return s.Expr.Eval(raw)
}

// Analyze classifies the scaling over the layout's raw domain.
func (s Scaling) Analyze(l Layout) expr.Analysis {
	if s.Err != nil {
		return expr.Analysis{Shape: expr.Invalid, Reason: s.Err.Error()}
	}
	lo, hi := l.Range()
	return s.Expr.Analyze(expr.Domain{Min: lo, Max: hi, Integer: l.Integer()})
}

// Inverter converts values back to raw values for the layout (ADR-0008).
func (s Scaling) Inverter(l Layout) (*expr.Inverter, error) {
	if s.Err != nil {
		return nil, fmt.Errorf("%w: %w", expr.ErrNotInvertible, s.Err)
	}
	lo, hi := l.Range()
	return s.Expr.Inverter(expr.Domain{Min: lo, Max: hi, Integer: l.Integer()})
}

// Scalar is a single value.
type Scalar struct {
	Common
	Addr   int64
	Layout Layout
	Scale  Scaling
	Bounds Bounds
}

// Kind is KindScalar.
func (*Scalar) Kind() Kind { return KindScalar }

// Ranges is the element's bytes.
func (s *Scalar) Ranges() []Range {
	return []Range{{s.Addr, s.Addr + int64(s.Layout.Bytes())}}
}

// Flag is one or more bits of an element.
type Flag struct {
	Common
	Addr   int64
	Layout Layout
	Mask   uint64
}

// Kind is KindFlag.
func (*Flag) Kind() Kind { return KindFlag }

// Ranges is the element's bytes.
func (f *Flag) Ranges() []Range {
	return []Range{{f.Addr, f.Addr + int64(f.Layout.Bytes())}}
}

// AxisSource says where an axis gets its breakpoints.
type AxisSource int

const (
	AxisIndex    AxisSource = iota // no breakpoints given: 0, 1, 2, …
	AxisLabels                     // fixed labels in the definition
	AxisEmbedded                   // values stored in the image
	AxisLinked                     // values of another parameter
)

func (a AxisSource) String() string {
	switch a {
	case AxisIndex:
		return "index"
	case AxisLabels:
		return "labels"
	case AxisEmbedded:
		return "embedded"
	case AxisLinked:
		return "linked"
	}
	return fmt.Sprintf("AxisSource(%d)", int(a))
}

// Axis is a table's row or column breakpoints.
type Axis struct {
	Count    int
	Unit     string
	Decimals int // -1 when not given
	Source   AxisSource
	Labels   []string // AxisLabels
	Grid     Grid     // AxisEmbedded: a 1×Count grid
	Scale    Scaling  // AxisEmbedded
	Link     ID       // AxisLinked
}

// Table is a 1D or 2D grid of values with axes. X runs along columns and
// Y along rows.
type Table struct {
	Common
	X, Y   Axis
	Data   Grid
	Scale  Scaling
	Bounds Bounds
}

// Kind is KindTable.
func (*Table) Kind() Kind { return KindTable }

// Ranges is the data grid plus any embedded axes.
func (t *Table) Ranges() []Range {
	rs := []Range{t.Data.Range()}
	for _, a := range []*Axis{&t.X, &t.Y} {
		if a.Source == AxisEmbedded {
			rs = append(rs, a.Grid.Range())
		}
	}
	return rs
}

// maxCells bounds grid size so a corrupt definition can't allocate gigabytes.
const maxCells = 1 << 20

// Grid is a block of elements in the image.
type Grid struct {
	Addr            int64
	Rows, Cols      int
	Layout          Layout
	MajorStrideBits int  // extra bits after each row (column, if column-major)
	MinorStrideBits int  // extra bits after each element
	ColumnMajor     bool // columns are contiguous
}

// Cells is Rows × Cols.
func (g Grid) Cells() int { return g.Rows * g.Cols }

func (g Grid) minorCount() int {
	if g.ColumnMajor {
		return g.Rows
	}
	return g.Cols
}

func (g Grid) elemBits() int { return g.Layout.SizeBits + g.MinorStrideBits }

func (g Grid) lineBits() int { return g.minorCount()*g.elemBits() + g.MajorStrideBits }

// Validate reports whether every cell has a whole-byte address.
func (g Grid) Validate() error {
	if err := g.Layout.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrGrid, err)
	}
	switch {
	case g.Rows < 1 || g.Cols < 1:
		return fmt.Errorf("%w: %d×%d", ErrGrid, g.Rows, g.Cols)
	case g.Cells() > maxCells:
		return fmt.Errorf("%w: %d×%d is more than %d cells", ErrGrid, g.Rows, g.Cols, maxCells)
	case g.elemBits() == 0 || g.elemBits()%8 != 0:
		return fmt.Errorf("%w: a %d-bit element with a %d-bit minor stride isn't byte-aligned", ErrGrid, g.Layout.SizeBits, g.MinorStrideBits)
	case g.lineBits()%8 != 0:
		return fmt.Errorf("%w: a %d-bit major stride isn't byte-aligned", ErrGrid, g.MajorStrideBits)
	}
	return nil
}

// CellAddr is the address of cell (row, col). Validate the grid first.
func (g Grid) CellAddr(row, col int) int64 {
	major, minor := row, col
	if g.ColumnMajor {
		major, minor = col, row
	}
	bits := int64(major)*int64(g.lineBits()) + int64(minor)*int64(g.elemBits())
	return g.Addr + bits/8
}

// Range is the smallest byte range holding every cell.
func (g Grid) Range() Range {
	if g.Rows < 1 || g.Cols < 1 {
		return Range{g.Addr, g.Addr}
	}
	lo, hi := g.CellAddr(0, 0), g.CellAddr(0, 0)
	for _, a := range []int64{g.CellAddr(0, g.Cols-1), g.CellAddr(g.Rows-1, 0), g.CellAddr(g.Rows-1, g.Cols-1)} {
		lo, hi = min(lo, a), max(hi, a)
	}
	return Range{lo, hi + int64(g.Layout.Bytes())}
}

// Category is a group from the definition.
type Category struct {
	Index int
	Name  string
}

// Definition is a parsed definition.
type Definition struct {
	Title       string
	Description string
	Source      string // file it was loaded from
	Size        int64  // declared image size in bytes; 0 if unknown
	Categories  []Category
	Params      []Parameter
	Diagnostics []Diagnostic   // found while loading
	Unknown     map[string]int // unknown elements and attributes, with counts
	byID        map[ID]Parameter
}

// New returns an empty definition.
func New(title string) *Definition {
	return &Definition{Title: title, Unknown: map[string]int{}, byID: map[ID]Parameter{}}
}

// Add appends a parameter. With duplicate IDs, Lookup returns the first.
func (d *Definition) Add(p Parameter) {
	d.Params = append(d.Params, p)
	if d.byID == nil {
		d.byID = map[ID]Parameter{}
	}
	if _, dup := d.byID[p.Base().ID]; !dup {
		d.byID[p.Base().ID] = p
	}
}

// Lookup finds a parameter by ID, or returns nil.
func (d *Definition) Lookup(id ID) Parameter { return d.byID[id] }

// Count is the number of parameters of a kind.
func (d *Definition) Count(k Kind) int {
	n := 0
	for _, p := range d.Params {
		if p.Kind() == k {
			n++
		}
	}
	return n
}
