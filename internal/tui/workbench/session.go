package workbench

import (
	"fmt"
	"math"
	"path/filepath"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/codec"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
	"github.com/mmuhlariholdings/tun3s/internal/core/expr"
	"github.com/mmuhlariholdings/tun3s/internal/core/values"
)

// uncategorized is the group for parameters with no category.
const uncategorized = "Uncategorized"

// FromSession builds a dataset from an open session: every parameter of the
// definition with its values in the ROM and in the baseline. The baseline is
// the stock ROM or, without one, the ROM as opened, so only this session's
// edits show as changed. A parameter that can't be read keeps its error in
// Param.Err.
func FromSession(s *app.Session) *Dataset {
	d := &Dataset{
		Vehicle:    s.Def.Title,
		Definition: filepath.Base(s.DefPath),
		Checksum:   "not checked",
	}
	if d.Vehicle == "" {
		d.Vehicle = d.Definition
	}
	if s.Image != nil {
		d.ROM = filepath.Base(s.BinPath)
		d.ROMBytes = s.Image.Bytes()
		d.StockBytes = s.Baseline().Bytes()
	}
	if s.Stock != nil {
		d.Stock = filepath.Base(s.StockPath)
	}
	for _, p := range s.Def.Params {
		d.Params = append(d.Params, fromParam(s, p))
	}
	return d
}

func fromParam(s *app.Session, dp def.Parameter) *Param {
	c := dp.Base()
	p := &Param{
		ID:       string(c.ID),
		Name:     c.Title,
		Category: uncategorized,
		Unit:     c.Unit,
		Desc:     c.Description,
		Decimals: c.Decimals,
	}
	if len(c.Categories) > 0 {
		p.Category = c.Categories[0]
	}
	e := explain.Explain(s.Def, dp)
	p.Explain = &e
	if rs := dp.Ranges(); len(rs) > 0 {
		p.Start, p.End = rs[0].Start, rs[0].End
		for _, r := range rs {
			p.Start, p.End = min(p.Start, r.Start), max(p.End, r.End)
			p.Ranges = append(p.Ranges, [2]int64{r.Start, r.End})
		}
	}
	switch dp := dp.(type) {
	case *def.Scalar:
		p.Kind, p.Addr, p.Layout, p.Equation = KindScalar, addr32(dp.Addr), dp.Layout.String(), dp.Scale.Equation
		p.Min, p.Max = limits(dp.Scale, dp.Layout, dp.Bounds)
	case *def.Flag:
		p.Kind, p.Addr, p.Layout, p.Equation = KindFlag, addr32(dp.Addr), dp.Layout.String()+" bitmask", "-"
		p.Mask = uint32(dp.Mask) //nolint:gosec // masks wider than 32 bits are shown truncated
	case *def.Table:
		order := "row-major"
		if dp.Data.ColumnMajor {
			order = "column-major"
		}
		p.Kind, p.Addr, p.Equation = KindTable, addr32(dp.Data.Addr), dp.Scale.Equation
		p.Layout = dp.Data.Layout.String() + ", " + order
		p.Min, p.Max = limits(dp.Scale, dp.Data.Layout, dp.Bounds)
	}

	p.Locked = s.Locked(c.ID)

	cur, err := s.Read(dp)
	if err != nil {
		p.Err = err.Error()
		return p
	}
	stock, err := s.ReadBaseline(dp)
	if err != nil {
		p.Err = "stock: " + err.Error()
		return p
	}
	if !cur.Analysis.Writable() && p.Kind != KindFlag {
		p.ReadOnly = readOnlyReason(cur.Analysis)
	}
	switch {
	case cur.Scalar != nil:
		p.CurVal, p.StockVal = cur.Scalar.Value, stock.Scalar.Value
		p.CurRaw, p.StockRaw = cur.Scalar.Raw, stock.Scalar.Raw
		p.Decimals = autoDecimals(p.Decimals, []float64{p.CurVal, p.StockVal})
	case cur.Flag != nil:
		p.CurOn, p.StockOn = cur.Flag.Set, stock.Flag.Set
		p.CurRaw, p.StockRaw = cur.Flag.Raw, stock.Flag.Raw
	case cur.Table != nil:
		t := cur.Table
		p.Cur, p.Stock = t.Values, stock.Table.Values
		p.CurRawGrid, p.StockRawGrid = t.Raw, stock.Table.Raw
		p.X = fromAxis(t.X, "x", dp.(*def.Table).X.Unit, t.Cols)
		p.Y = fromAxis(t.Y, "y", dp.(*def.Table).Y.Unit, t.Rows)
		if t.Rows == 1 && dp.(*def.Table).Y.Source == def.AxisIndex {
			p.Y.Name = "" // a 1D table
		}
		var all []float64
		for _, row := range t.Values {
			all = append(all, row...)
		}
		p.Decimals = autoDecimals(p.Decimals, all)
	}
	return p
}

func fromAxis(a values.Axis, fallback, unit string, n int) Axis {
	ax := Axis{Name: unit, Unit: unit, Labels: a.Labels}
	if ax.Name == "" {
		ax.Name = fallback
	}
	if a.Numeric {
		ax.Values = a.Values
	}
	for len(ax.Labels) < n { // defensive: the reader always gives n labels
		ax.Labels = append(ax.Labels, fmt.Sprint(len(ax.Labels)))
	}
	return ax
}

func addr32(a int64) uint32 { return uint32(max(0, min(a, math.MaxUint32))) } //nolint:gosec // clamped

// limits is the definition's bounds, or else what the layout's raw range
// converts to.
func limits(s def.Scaling, l codec.Layout, b def.Bounds) (lo, hi float64) {
	if b.Set {
		return b.Min, b.Max
	}
	if l.Float { // a float's range says nothing useful about the value
		return 0, 0
	}
	// Sample the raw range: the ends alone miss the turning point of a
	// non-monotonic equation.
	const samples = 256
	rlo, rhi := l.Range()
	lo, hi = math.Inf(1), math.Inf(-1)
	for i := range samples + 1 {
		raw := rlo + (rhi-rlo)*float64(i)/samples
		if l.Integer() {
			raw = math.Round(raw)
		}
		v, err := s.Forward(raw)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		lo, hi = min(lo, v), max(hi, v)
	}
	if lo > hi {
		return 0, 0
	}
	return lo, hi
}

func readOnlyReason(a expr.Analysis) string {
	if a.Reason != "" {
		return a.Reason
	}
	return "the equation can't be converted back to raw values"
}

// autoDecimals keeps the definition's decimals; when it has none (-1) it
// picks the fewest, up to 3, that show every value exactly.
func autoDecimals(dec int, vs []float64) int {
	if dec >= 0 {
		return dec
	}
	for d := range 3 {
		p := math.Pow(10, float64(d))
		exact := true
		for _, v := range vs {
			if math.Abs(math.Round(v*p)-v*p) > 1e-6 {
				exact = false
				break
			}
		}
		if exact {
			return d
		}
	}
	return 3
}
