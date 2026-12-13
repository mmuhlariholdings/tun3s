// Package diff compares two images of the same size through a definition:
// which parameters changed, by how much, cell by cell, and which changed
// bytes no parameter covers. tun3s diffs by meaning; git only stores the
// bins (ADR-0006).
package diff

import (
	"errors"
	"fmt"
	"math"
	"sort"

	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/image"
	"github.com/mmuhlariholdings/tun3s/internal/core/values"
)

// ErrSize is returned for images of different sizes.
var ErrSize = errors.New("images differ in size")

// Cell is a changed table cell, in engineering values.
type Cell struct {
	Row, Col int
	Old, New float64
}

// Change is a parameter that differs between the two images.
type Change struct {
	ID        def.ID
	Title     string
	Kind      def.Kind
	Cells     int     // changed cells (1 for a changed scalar or flag)
	Total     int     // cells in the parameter
	MaxDelta  float64 // largest |new − old|; 0 for flags
	Old, New  float64 // a scalar's values, or a flag's state as 0 or 1
	Axes      bool    // a table's embedded axis changed
	CellDiffs []Cell  // a table's changed cells, row by row
	Err       string  // the parameter couldn't be read from one of the images
}

// Result is the difference between two images.
type Result struct {
	Changes  []Change    // in definition order
	Bytes    int         // bytes that differ
	Unmapped []def.Range // changed byte runs that no parameter covers
}

// Empty reports whether the images are identical.
func (r Result) Empty() bool { return r.Bytes == 0 }

// Find returns the change for a parameter, or nil.
func (r Result) Find(id def.ID) *Change {
	for i := range r.Changes {
		if r.Changes[i].ID == id {
			return &r.Changes[i]
		}
	}
	return nil
}

// Summary is one line: "3 parameters, 12 bytes (2 outside any parameter)".
func (r Result) Summary() string {
	if r.Empty() {
		return "no changes"
	}
	s := fmt.Sprintf("%s, %s", plural(len(r.Changes), "parameter"), plural(r.Bytes, "byte"))
	if n := r.unmappedBytes(); n > 0 {
		s += fmt.Sprintf(" (%d outside any parameter)", n)
	}
	return s
}

func (r Result) unmappedBytes() int {
	n := 0
	for _, u := range r.Unmapped {
		n += int(u.End - u.Start)
	}
	return n
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// Images compares image a (old) with b (new). Only parameters whose bytes
// changed are decoded.
func Images(d *def.Definition, a, b []byte) (Result, error) {
	if len(a) != len(b) {
		return Result{}, fmt.Errorf("%w: %d and %d bytes", ErrSize, len(a), len(b))
	}
	var r Result
	var changed []int64
	for i := range a {
		if a[i] != b[i] {
			changed = append(changed, int64(i))
		}
	}
	r.Bytes = len(changed)
	if r.Bytes == 0 {
		return r, nil
	}
	touches := func(rg def.Range) bool {
		i := sort.Search(len(changed), func(i int) bool { return changed[i] >= rg.Start })
		return i < len(changed) && changed[i] < rg.End
	}
	ia, ib := image.New(a), image.New(b)
	covered := make([]bool, len(a))
	for _, p := range d.Params {
		hit := false
		for _, rg := range p.Ranges() {
			for i := max(rg.Start, 0); i < min(rg.End, int64(len(a))); i++ {
				covered[i] = true
			}
			hit = hit || touches(rg)
		}
		if !hit {
			continue
		}
		if c, ok := compare(d, ia, ib, p); ok {
			r.Changes = append(r.Changes, c)
		}
	}
	for _, i := range changed {
		if covered[i] {
			continue
		}
		if n := len(r.Unmapped); n > 0 && r.Unmapped[n-1].End == i {
			r.Unmapped[n-1].End++
		} else {
			r.Unmapped = append(r.Unmapped, def.Range{Start: i, End: i + 1})
		}
	}
	return r, nil
}

// compare decodes a parameter from both images. It reports false when its
// bytes changed but its value didn't, as for a flag sharing a byte with
// another.
func compare(d *def.Definition, a, b *image.Image, p def.Parameter) (Change, bool) {
	c := p.Base()
	ch := Change{ID: c.ID, Title: c.Title, Kind: p.Kind(), Total: 1}
	fail := func(err error) (Change, bool) {
		ch.Err = err.Error()
		return ch, true
	}
	switch p := p.(type) {
	case *def.Scalar:
		va, err := values.ReadScalar(a, p)
		if err != nil {
			return fail(err)
		}
		vb, err := values.ReadScalar(b, p)
		if err != nil {
			return fail(err)
		}
		if va.Raw == vb.Raw {
			return ch, false
		}
		ch.Old, ch.New, ch.Cells = va.Value, vb.Value, 1
		ch.MaxDelta = math.Abs(vb.Value - va.Value)
	case *def.Flag:
		va, err := values.ReadFlag(a, p)
		if err != nil {
			return fail(err)
		}
		vb, err := values.ReadFlag(b, p)
		if err != nil {
			return fail(err)
		}
		if bits(va.Raw)&p.Mask == bits(vb.Raw)&p.Mask {
			return ch, false
		}
		ch.Old, ch.New, ch.Cells = onOff(va.Set), onOff(vb.Set), 1
	case *def.Table:
		ta, err := values.ReadTable(d, a, p)
		if err != nil {
			return fail(err)
		}
		tb, err := values.ReadTable(d, b, p)
		if err != nil {
			return fail(err)
		}
		ch.Total = ta.Rows * ta.Cols
		for r := range ta.Rows {
			for col := range ta.Cols {
				if ta.Raw[r][col] == tb.Raw[r][col] {
					continue
				}
				o, n := ta.Values[r][col], tb.Values[r][col]
				ch.CellDiffs = append(ch.CellDiffs, Cell{Row: r, Col: col, Old: o, New: n})
				ch.MaxDelta = math.Max(ch.MaxDelta, math.Abs(n-o))
			}
		}
		ch.Cells = len(ch.CellDiffs)
		ch.Axes = !sameRaw(ta.X.Raw, tb.X.Raw) || !sameRaw(ta.Y.Raw, tb.Y.Raw)
		if ch.Cells == 0 && !ch.Axes {
			return ch, false
		}
	default:
		return ch, false
	}
	return ch, true
}

// bits is an element's raw value as unsigned bits (two's complement when
// negative).
func bits(raw float64) uint64 {
	if raw < 0 {
		return uint64(int64(raw))
	}
	return uint64(raw)
}

func onOff(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func sameRaw(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
