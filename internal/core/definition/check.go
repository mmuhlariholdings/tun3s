package definition

import (
	"fmt"
	"math/bits"
	"sort"

	"github.com/mmuhlariholdings/tun3s/internal/core/expr"
)

// Severity of a diagnostic.
type Severity int

const (
	Info Severity = iota
	Warning
	Error
)

func (s Severity) String() string {
	switch s {
	case Info:
		return "info"
	case Warning:
		return "warning"
	case Error:
		return "error"
	}
	return fmt.Sprintf("Severity(%d)", int(s))
}

// Diagnostic is a problem found in a definition. Code is a stable
// kebab-case name such as "overlap" or "out-of-range".
type Diagnostic struct {
	Severity Severity
	Code     string
	Param    ID // empty for problems with the whole definition
	Message  string
}

func (d Diagnostic) String() string {
	if d.Param == "" {
		return fmt.Sprintf("%s %s: %s", d.Severity, d.Code, d.Message)
	}
	return fmt.Sprintf("%s %s %s: %s", d.Severity, d.Param, d.Code, d.Message)
}

// CountSeverity counts diagnostics of one severity.
func CountSeverity(ds []Diagnostic, s Severity) int {
	n := 0
	for _, d := range ds {
		if d.Severity == s {
			n++
		}
	}
	return n
}

type checker struct {
	d        *Definition
	limit    int64 // image size for range checks; 0 to skip them
	out      []Diagnostic
	analyses map[string]expr.Analysis
}

func (c *checker) add(sev Severity, code string, p Parameter, format string, args ...any) {
	var id ID
	if p != nil {
		id = p.Base().ID
	}
	c.out = append(c.out, Diagnostic{Severity: sev, Code: code, Param: id, Message: fmt.Sprintf(format, args...)})
}

// Check looks for problems that make parameters unreadable or suspicious:
// duplicate IDs, bad equations and layouts, addresses outside the image,
// overlapping parameters, broken axis links and read-only scalings.
// imageSize is the bin's length, or 0 to use the declared size.
func Check(d *Definition, imageSize int64) []Diagnostic {
	c := &checker{d: d, limit: imageSize, analyses: map[string]expr.Analysis{}}
	if c.limit == 0 {
		c.limit = d.Size
	}
	if d.Size > 0 && imageSize > 0 && d.Size != imageSize {
		c.add(Warning, "size", nil, "the definition declares 0x%X bytes but the image is 0x%X bytes", d.Size, imageSize)
	}
	seen := map[ID]bool{}
	for _, p := range d.Params {
		b := p.Base()
		if seen[b.ID] {
			c.add(Error, "duplicate-id", p, "%q reuses the ID of an earlier parameter", b.Title)
		}
		seen[b.ID] = true
		switch p := p.(type) {
		case *Scalar:
			c.layout(p, p.Layout)
			c.scaling(p, p.Scale, p.Layout, true)
		case *Flag:
			c.layout(p, p.Layout)
			if p.Layout.Validate() == nil && (p.Mask == 0 || bits.Len64(p.Mask) > p.Layout.SizeBits) {
				c.add(Error, "mask", p, "mask 0x%X doesn't fit a %d-bit element", p.Mask, p.Layout.SizeBits)
			}
		case *Table:
			c.table(p)
		}
		c.bounds(p)
	}
	c.overlaps()
	return c.out
}

func (c *checker) layout(p Parameter, l Layout) {
	if err := l.Validate(); err != nil {
		c.add(Error, "layout", p, "%v", err)
	}
}

func (c *checker) grid(p Parameter, what string, g Grid) bool {
	if err := g.Validate(); err != nil {
		c.add(Error, "layout", p, "%s: %v", what, err)
		return false
	}
	return true
}

func (c *checker) scaling(p Parameter, s Scaling, l Layout, data bool) {
	if s.Err != nil {
		c.add(Error, "equation", p, "%v", s.Err)
		return
	}
	if !data || l.Validate() != nil {
		return
	}
	key := s.Equation + "|" + l.String()
	a, ok := c.analyses[key]
	if !ok {
		a = s.Analyze(l)
		c.analyses[key] = a
	}
	switch a.Shape {
	case expr.Invalid:
		c.add(Warning, "equation", p, "read-only: %s", a.Reason)
	case expr.Constant, expr.NonMonotonic:
		c.add(Info, "read-only", p, "%s", a.Reason)
	}
}

func (c *checker) table(t *Table) {
	c.grid(t, "data", t.Data)
	c.scaling(t, t.Scale, t.Data.Layout, true)
	for _, ax := range []struct {
		name string
		a    *Axis
		want int
	}{{"x axis", &t.X, t.Data.Cols}, {"y axis", &t.Y, t.Data.Rows}} {
		a := ax.a
		if a.Count != ax.want {
			c.add(Error, "axis-count", t, "the %s has %d breakpoints but the data has %d", ax.name, a.Count, ax.want)
		}
		switch a.Source {
		case AxisLabels:
			if len(a.Labels) != a.Count {
				c.add(Error, "axis-count", t, "the %s has %d labels for %d breakpoints", ax.name, len(a.Labels), a.Count)
			}
		case AxisEmbedded:
			c.grid(t, ax.name, a.Grid)
			c.scaling(t, a.Scale, a.Grid.Layout, false)
		case AxisLinked:
			c.link(t, ax.name, a)
		}
	}
}

func (c *checker) link(t *Table, name string, a *Axis) {
	target := c.d.Lookup(a.Link)
	switch target := target.(type) {
	case nil:
		c.add(Error, "link", t, "the %s links to %s, which isn't in the definition", name, a.Link)
	case *Table:
		if target.Data.Cells() != a.Count {
			c.add(Error, "link", t, "the %s links to %q, which has %d values for %d breakpoints", name, target.Title, target.Data.Cells(), a.Count)
		}
	case *Scalar:
		if a.Count != 1 {
			c.add(Error, "link", t, "the %s links to the scalar %q but has %d breakpoints", name, target.Title, a.Count)
		}
	default:
		c.add(Error, "link", t, "the %s links to %q, a %s, which has no values", name, target.Base().Title, target.Kind())
	}
}

func (c *checker) bounds(p Parameter) {
	if c.limit <= 0 {
		return
	}
	for _, r := range p.Ranges() {
		if r.Start < 0 || r.End > c.limit {
			c.add(Error, "out-of-range", p, "bytes 0x%X–0x%X are outside the 0x%X-byte image", r.Start, r.End-1, c.limit)
			return
		}
	}
}

// overlaps warns once for each parameter whose bytes overlap an earlier one.
func (c *checker) overlaps() {
	type span struct {
		r Range
		p Parameter
	}
	var spans []span
	for _, p := range c.d.Params {
		for _, r := range p.Ranges() {
			if r.End > r.Start {
				spans = append(spans, span{r, p})
			}
		}
	}
	sort.SliceStable(spans, func(i, j int) bool { return spans[i].r.Start < spans[j].r.Start })
	warned := map[Parameter]bool{}
	var open span
	for i, s := range spans {
		if i > 0 && s.r.Start < open.r.End && s.p != open.p && !warned[s.p] {
			warned[s.p] = true
			c.add(Warning, "overlap", s.p, "bytes 0x%X–0x%X overlap %q", s.r.Start, s.r.End-1, open.p.Base().Title)
		}
		if i == 0 || s.r.End > open.r.End {
			open = s
		}
	}
}
