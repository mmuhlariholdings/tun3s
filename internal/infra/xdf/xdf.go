// Package xdf loads TunerPro XDF definitions into the format-neutral
// definition model (ADR-0004). It resolves XDF quirks (base offset,
// defaults, type flags) so the core sees absolute addresses and explicit
// layouts. Interpretations still marked ⚠ in docs/XDF_NOTES.md are
// best guesses until checked against real files.
//
// Unknown elements and attributes never fail a load: they are kept in each
// parameter's Raw map and counted in Definition.Unknown for defcheck.
package xdf

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log/slog"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mmuhlariholdings/tun3s/internal/core/codec"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/infra/fsx"
)

// ErrFormat is returned when a file isn't a readable XDF.
var ErrFormat = errors.New("not a readable XDF file")

// MaxSize is the largest XDF tun3s reads.
const MaxSize = 64 << 20

// Type flag bits in mmedtypeflags (⚠ low confidence, see XDF_NOTES.md).
const (
	flagSigned      = 0x01
	flagLSBFirst    = 0x02
	flagColumnMajor = 0x04
	flagFloat       = 0x10000
)

// Load reads an XDF file, opened read-only.
func Load(path string) (*def.Definition, error) {
	b, err := fsx.ReadFile(path, MaxSize)
	if err != nil {
		return nil, err
	}
	return Parse(bytes.NewReader(b), filepath.Base(path))
}

// Parse reads an XDF document. name is recorded as the definition's source.
func Parse(r io.Reader, name string) (*def.Definition, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrFormat, name, err)
	}
	if looksBinary(b) {
		return nil, fmt.Errorf("%w: %s: it holds binary data, not XML: this looks like a ROM image, not a definition", ErrFormat, name)
	}
	if !utf8.Valid(b) && !declaresEncoding(b) {
		// TunerPro writes Windows-1252 without saying so (a degree sign is
		// the byte 0xB0). XML without a declaration must be UTF-8, so read
		// such a file as Windows-1252 instead of refusing it.
		if b, err = decodeSingleByte(b, &cp1252); err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrFormat, name, err)
		}
	}
	root, err := readTree(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrFormat, name, err)
	}
	if !strings.EqualFold(root.name, "XDFFORMAT") {
		return nil, fmt.Errorf("%w: %s: the root element is <%s>, not <XDFFORMAT>", ErrFormat, name, root.name)
	}
	l := &loader{d: def.New(""), defaults: defaults{size: 8}}
	l.d.Source = name
	l.unknownAttrs(root, nil, "version")
	for _, n := range root.kids {
		if strings.EqualFold(n.name, "XDFHEADER") {
			l.header(n)
		}
	}
	for _, n := range root.kids {
		switch strings.ToUpper(n.name) {
		case "XDFHEADER":
		case "XDFCONSTANT":
			l.constant(n)
		case "XDFFLAG":
			l.flag(n)
		case "XDFTABLE":
			l.table(n)
		default:
			l.unknown(root.name+"/"+n.name, nil, "")
		}
	}
	for k, n := range l.d.Unknown {
		slog.Debug("xdf: unknown item", "source", name, "item", k, "count", n)
	}
	return l.d, nil
}

// --- XML tree ----------------------------------------------------------------

type node struct {
	name  string
	attrs []xml.Attr
	kids  []*node
	text  strings.Builder
}

func readTree(r io.Reader) (*node, error) {
	dec := xml.NewDecoder(r)
	dec.Strict = false // TunerPro writes bare ampersands
	dec.CharsetReader = charsetReader
	var stack []*node
	var root *node
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{name: t.Name.Local, attrs: t.Attr}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.kids = append(p.kids, n)
			} else if root == nil {
				root = n
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text.Write(t)
			}
		}
	}
	if root == nil {
		return nil, errors.New("no elements")
	}
	if len(stack) > 0 {
		return nil, fmt.Errorf("<%s> is never closed", stack[len(stack)-1].name)
	}
	return root, nil
}

func (n *node) attr(name string) (string, bool) {
	for _, a := range n.attrs {
		if strings.EqualFold(a.Name.Local, name) {
			return strings.TrimSpace(a.Value), true
		}
	}
	return "", false
}

func (n *node) child(name string) *node {
	for _, k := range n.kids {
		if strings.EqualFold(k.name, name) {
			return k
		}
	}
	return nil
}

func (n *node) children(name string) []*node {
	var out []*node
	for _, k := range n.kids {
		if strings.EqualFold(k.name, name) {
			out = append(out, k)
		}
	}
	return out
}

func (n *node) value() string { return strings.TrimSpace(n.text.String()) }

func (n *node) childText(name string) (string, bool) {
	if c := n.child(name); c != nil {
		return c.value(), true
	}
	return "", false
}

// charsetReader decodes the single-byte encodings TunerPro files declare.
func charsetReader(label string, r io.Reader) (io.Reader, error) {
	switch strings.ToLower(label) {
	case "iso-8859-1", "latin1", "latin-1", "iso8859-1":
		return singleByte(r, nil)
	case "windows-1252", "cp1252":
		return singleByte(r, &cp1252)
	case "us-ascii", "ascii":
		return r, nil
	}
	return nil, fmt.Errorf("unsupported encoding %q", label)
}

// cp1252 maps bytes 0x80–0x9F; zero entries fall back to Latin-1.
var cp1252 = [32]rune{
	'€', 0, '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', 0, 'Ž', 0,
	0, '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', 0, 'ž', 'Ÿ',
}

// looksBinary reports whether b is not XML text at all: it has a NUL byte
// near the start, or doesn't open with a tag.
func looksBinary(b []byte) bool {
	head := b[:min(len(b), 8192)]
	if bytes.IndexByte(head, 0) >= 0 {
		return true
	}
	t := bytes.TrimLeft(head, "\ufeff \t\r\n")
	return len(t) > 0 && t[0] != '<'
}

// declaresEncoding reports whether the document opens with an XML
// declaration that names an encoding.
func declaresEncoding(b []byte) bool {
	b = bytes.TrimLeft(b, "\ufeff \t\r\n")
	if !bytes.HasPrefix(b, []byte("<?xml")) {
		return false
	}
	end := bytes.Index(b, []byte("?>"))
	return end > 0 && bytes.Contains(b[:end], []byte("encoding"))
}

// decodeSingleByte is singleByte on a byte slice, returning UTF-8.
func decodeSingleByte(b []byte, high *[32]rune) ([]byte, error) {
	r, err := singleByte(bytes.NewReader(b), high)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

func singleByte(r io.Reader, high *[32]rune) (io.Reader, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	var sb strings.Builder
	sb.Grow(len(b))
	for _, c := range b {
		ru := rune(c)
		if high != nil && c >= 0x80 && c <= 0x9F && high[c-0x80] != 0 {
			ru = high[c-0x80]
		}
		sb.WriteRune(ru)
	}
	return strings.NewReader(sb.String()), nil
}

// --- loader ----------------------------------------------------------------------

type defaults struct {
	size                  int
	signed, lsbFirst, flt bool
	baseOffset            int64
	subtract              bool
	categoryNames         map[int]string
}

type loader struct {
	d        *def.Definition
	defaults defaults
}

func (l *loader) diag(sev def.Severity, code string, id def.ID, format string, args ...any) {
	l.d.Diagnostics = append(l.d.Diagnostics, def.Diagnostic{Severity: sev, Code: code, Param: id, Message: fmt.Sprintf(format, args...)})
}

// unknown counts an unknown item and keeps its value on the parameter.
func (l *loader) unknown(key string, raw map[string]string, value string) {
	l.d.Unknown[key]++
	if raw != nil {
		name := key[strings.LastIndexAny(key, "/@")+1:]
		raw[name] = value
	}
}

func (l *loader) unknownAttrs(n *node, raw map[string]string, known ...string) {
	for _, a := range n.attrs {
		ok := false
		for _, k := range known {
			if strings.EqualFold(a.Name.Local, k) {
				ok = true
				break
			}
		}
		if !ok {
			l.unknown(n.name+"@"+a.Name.Local, raw, a.Value)
		}
	}
}

func parseInt(s string) (int64, error) {
	s = strings.TrimSpace(s)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var v uint64
	var err error
	if h, ok := strings.CutPrefix(strings.ToLower(s), "0x"); ok {
		v, err = strconv.ParseUint(h, 16, 64)
	} else {
		v, err = strconv.ParseUint(s, 10, 64)
	}
	if err != nil {
		return 0, err
	}
	if neg {
		return -int64(v), nil
	}
	return int64(v), nil
}

// num reads an integer attribute or child text, reporting bad numbers.
func (l *loader) num(id def.ID, what, s string) (int64, bool) {
	v, err := parseInt(s)
	if err != nil {
		l.diag(def.Warning, "number", id, "%s %q is not a number", what, s)
		return 0, false
	}
	return v, true
}

func (l *loader) float(id def.ID, what, s string) (float64, bool) {
	if v, err := parseInt(s); err == nil {
		return float64(v), true
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		l.diag(def.Warning, "number", id, "%s %q is not a number", what, s)
		return 0, false
	}
	return v, true
}

func truthy(s string) bool {
	v, err := parseInt(s)
	return err == nil && v != 0 || strings.EqualFold(s, "true")
}

func (l *loader) header(h *node) {
	l.unknownAttrs(h, nil)
	l.defaults.categoryNames = map[int]string{}
	for _, n := range h.kids {
		switch strings.ToUpper(n.name) {
		case "DEFTITLE":
			l.d.Title = n.value()
		case "DESCRIPTION":
			l.d.Description = n.value()
		case "FLAGS", "FILEVERSION", "AUTHOR":
		case "BASEOFFSET":
			l.unknownAttrs(n, nil, "offset", "subtract")
			if s, ok := n.attr("offset"); ok {
				l.defaults.baseOffset, _ = l.num("", "base offset", s)
			}
			if s, ok := n.attr("subtract"); ok {
				l.defaults.subtract = truthy(s)
			}
		case "DEFAULTS":
			l.unknownAttrs(n, nil, "datasizeinbits", "sigdigits", "outputtype", "signed", "lsbfirst", "float")
			if s, ok := n.attr("datasizeinbits"); ok {
				if v, ok := l.num("", "default element size", s); ok {
					l.defaults.size = int(v)
				}
			}
			if s, ok := n.attr("signed"); ok {
				l.defaults.signed = truthy(s)
			}
			if s, ok := n.attr("lsbfirst"); ok {
				l.defaults.lsbFirst = truthy(s)
			}
			if s, ok := n.attr("float"); ok {
				l.defaults.flt = truthy(s)
			}
		case "REGION":
			l.unknownAttrs(n, nil, "type", "startaddress", "size", "regionflags", "name", "desc")
			if s, ok := n.attr("size"); ok {
				l.d.Size, _ = l.num("", "region size", s)
			}
		case "CATEGORY":
			l.unknownAttrs(n, nil, "index", "name")
			idx, _ := n.attr("index")
			name, _ := n.attr("name")
			if v, ok := l.num("", "category index", idx); ok {
				l.defaults.categoryNames[int(v)] = name
				l.d.Categories = append(l.d.Categories, def.Category{Index: int(v), Name: name})
			}
		default:
			l.unknown("XDFHEADER/"+n.name, nil, "")
		}
	}
}

func (l *loader) address(raw int64) int64 {
	if l.defaults.subtract {
		return raw - l.defaults.baseOffset
	}
	return raw + l.defaults.baseOffset
}

// embedded is an EMBEDDEDDATA element resolved against the defaults.
type embedded struct {
	addr             int64
	hasAddr          bool
	layout           codec.Layout
	rows, cols       int
	major, minor     int
	columnMajor      bool
	hasRows, hasCols bool
}

func (l *loader) embedded(id def.ID, n *node, raw map[string]string) embedded {
	e := embedded{layout: codec.Layout{
		SizeBits:     l.defaults.size,
		Signed:       l.defaults.signed,
		LittleEndian: l.defaults.lsbFirst,
		Float:        l.defaults.flt,
	}}
	if n == nil {
		return e
	}
	l.unknownAttrs(n, raw, "mmedaddress", "mmedelementsizebits", "mmedtypeflags", "mmedrowcount", "mmedcolcount", "mmedmajorstridebits", "mmedminorstridebits")
	if s, ok := n.attr("mmedaddress"); ok {
		if v, ok := l.num(id, "address", s); ok {
			e.addr, e.hasAddr = l.address(v), true
		}
	}
	if s, ok := n.attr("mmedelementsizebits"); ok {
		if v, ok := l.num(id, "element size", s); ok {
			e.layout.SizeBits = int(v)
		}
	}
	if s, ok := n.attr("mmedtypeflags"); ok {
		if v, ok := l.num(id, "type flags", s); ok {
			e.layout.Signed = v&flagSigned != 0
			e.layout.LittleEndian = v&flagLSBFirst != 0
			e.layout.Float = v&flagFloat != 0
			e.columnMajor = v&flagColumnMajor != 0
		}
	}
	intAttr := func(name, what string) (int, bool) {
		s, ok := n.attr(name)
		if !ok {
			return 0, false
		}
		v, ok := l.num(id, what, s)
		return int(v), ok
	}
	e.rows, e.hasRows = intAttr("mmedrowcount", "row count")
	e.cols, e.hasCols = intAttr("mmedcolcount", "column count")
	e.major, _ = intAttr("mmedmajorstridebits", "major stride")
	e.minor, _ = intAttr("mmedminorstridebits", "minor stride")
	return e
}

// common reads the fields every parameter has and returns the remaining
// child elements, so each kind can handle its own.
func (l *loader) common(n *node, addrHint string) (def.Common, []*node) {
	c := def.Common{Decimals: -1, Raw: map[string]string{}}
	title, _ := n.childText("title")
	c.Title = title
	c.ID = l.id(n, title, addrHint)
	if s, ok := n.attr("flags"); ok {
		c.Raw["flags"] = s // preserved, meaning unknown (⚠)
	}
	l.unknownAttrs(n, c.Raw, "uniqueid", "flags")
	var rest []*node
	for _, k := range n.kids {
		switch strings.ToUpper(k.name) {
		case "TITLE":
		case "DESCRIPTION":
			c.Description = k.value()
		case "UNITS":
			c.Unit = k.value()
		case "DECIMALPL":
			if v, ok := l.num(c.ID, "decimal places", k.value()); ok {
				c.Decimals = int(v)
			}
		case "CATEGORYMEM":
			l.category(&c, k)
		default:
			rest = append(rest, k)
		}
	}
	return c, rest
}

// category resolves CATEGORYMEM category="N" to header CATEGORY index N-1
// (1-based ⚠, see XDF_NOTES.md).
func (l *loader) category(c *def.Common, k *node) {
	l.unknownAttrs(k, c.Raw, "index", "category")
	s, _ := k.attr("category")
	v, ok := l.num(c.ID, "category", s)
	if !ok {
		return
	}
	name, found := l.defaults.categoryNames[int(v)-1]
	if !found {
		l.diag(def.Warning, "category", c.ID, "category %d isn't in the header", v)
		return
	}
	c.Categories = append(c.Categories, name)
}

// id is xdf:<uniqueid>, or a stable hash of the title and address.
func (l *loader) id(n *node, title, addrHint string) def.ID {
	if s, ok := n.attr("uniqueid"); ok {
		if v, err := parseInt(s); err == nil && v != 0 {
			return def.ID(fmt.Sprintf("xdf:0x%x", v))
		}
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(title + "\x00" + addrHint))
	return def.ID(fmt.Sprintf("xdf:h%08x", h.Sum32()))
}

func addrHint(n *node) string {
	if e := n.child("EMBEDDEDDATA"); e != nil {
		s, _ := e.attr("mmedaddress")
		return s
	}
	if z := zAxis(n); z != nil {
		if e := z.child("EMBEDDEDDATA"); e != nil {
			s, _ := e.attr("mmedaddress")
			return s
		}
	}
	return ""
}

func (l *loader) scaling(id def.ID, m *node, raw map[string]string) def.Scaling {
	if m == nil {
		return def.NewScaling("X")
	}
	l.unknownAttrs(m, raw, "equation")
	eq, _ := m.attr("equation")
	var vars []string
	for _, v := range m.children("VAR") {
		if name, ok := v.attr("id"); ok && !strings.EqualFold(name, "X") {
			vars = append(vars, name)
		}
	}
	return def.NewScaling(eq, vars...)
}

// ignored are child elements the model doesn't use but that are known
// TunerPro output; they are kept in Raw without counting as unknown.
var ignored = map[string]bool{"DATATYPE": true, "UNITTYPE": true, "OUTPUTTYPE": true, "DALINK": true}

func (l *loader) rest(kind string, raw map[string]string, n *node) {
	if ignored[strings.ToUpper(n.name)] {
		raw[n.name] = n.value()
		return
	}
	l.unknown(kind+"/"+n.name, raw, n.value())
}

func (l *loader) constant(n *node) {
	c, rest := l.common(n, addrHint(n))
	s := &def.Scalar{Common: c, Scale: def.NewScaling("X")}
	var e embedded
	var bounds struct{ lo, hi bool }
	for _, k := range rest {
		switch strings.ToUpper(k.name) {
		case "EMBEDDEDDATA":
		case "MATH":
			s.Scale = l.scaling(c.ID, k, c.Raw)
		case "RANGELOW":
			s.Bounds.Min, bounds.lo = l.float(c.ID, "rangelow", k.value())
		case "RANGEHIGH":
			s.Bounds.Max, bounds.hi = l.float(c.ID, "rangehigh", k.value())
		default:
			l.rest(n.name, c.Raw, k)
		}
	}
	s.Bounds.Set = bounds.lo && bounds.hi
	e = l.embedded(c.ID, n.child("EMBEDDEDDATA"), c.Raw)
	if !e.hasAddr {
		l.diag(def.Error, "address", c.ID, "%q has no address", c.Title)
	}
	s.Addr, s.Layout = e.addr, e.layout
	l.d.Add(s)
}

func (l *loader) flag(n *node) {
	c, rest := l.common(n, addrHint(n))
	f := &def.Flag{Common: c}
	for _, k := range rest {
		switch strings.ToUpper(k.name) {
		case "EMBEDDEDDATA":
		case "MASK":
			if v, ok := l.num(c.ID, "mask", k.value()); ok {
				f.Mask = uint64(v)
			}
		default:
			l.rest(n.name, c.Raw, k)
		}
	}
	e := l.embedded(c.ID, n.child("EMBEDDEDDATA"), c.Raw)
	if !e.hasAddr {
		l.diag(def.Error, "address", c.ID, "%q has no address", c.Title)
	}
	f.Addr, f.Layout = e.addr, e.layout
	l.d.Add(f)
}

func zAxis(n *node) *node {
	for _, a := range n.children("XDFAXIS") {
		if id, _ := a.attr("id"); strings.EqualFold(id, "z") {
			return a
		}
	}
	return nil
}

// axisInfo is an XDFAXIS read before the table's counts are known.
type axisInfo struct {
	count    int
	hasCount bool
	unit     string
	decimals int
	labels   []string
	emb      embedded
	hasEmb   bool
	link     def.ID
	scale    def.Scaling
	min, max float64
	bounds   bool
}

func (l *loader) axis(id def.ID, a *node, raw map[string]string) axisInfo {
	info := axisInfo{decimals: -1, scale: def.NewScaling("X")}
	l.unknownAttrs(a, raw, "id", "uniqueid")
	type label struct {
		idx   int
		value string
	}
	var labels []label
	var lo, hi bool
	for _, k := range a.kids {
		switch strings.ToUpper(k.name) {
		case "EMBEDDEDDATA":
			info.emb = l.embedded(id, k, raw)
			info.hasEmb = info.emb.hasAddr
		case "INDEXCOUNT":
			if v, ok := l.num(id, "index count", k.value()); ok {
				info.count, info.hasCount = int(v), true
			}
		case "UNITS":
			info.unit = k.value()
		case "DECIMALPL":
			if v, ok := l.num(id, "decimal places", k.value()); ok {
				info.decimals = int(v)
			}
		case "MATH":
			info.scale = l.scaling(id, k, raw)
		case "LABEL":
			l.unknownAttrs(k, raw, "index", "value")
			idx, _ := k.attr("index")
			v, _ := k.attr("value")
			i, _ := parseInt(idx)
			labels = append(labels, label{int(i), v})
		case "EMBEDINFO":
			l.unknownAttrs(k, raw, "type", "linkobjid")
			if s, ok := k.attr("linkobjid"); ok {
				if v, err := parseInt(s); err == nil && v != 0 {
					info.link = def.ID(fmt.Sprintf("xdf:0x%x", v))
				}
			}
		case "MIN":
			info.min, lo = l.float(id, "min", k.value())
		case "MAX":
			info.max, hi = l.float(id, "max", k.value())
		default:
			l.rest("XDFAXIS", raw, k)
		}
	}
	info.bounds = lo && hi
	sort.SliceStable(labels, func(i, j int) bool { return labels[i].idx < labels[j].idx })
	for _, lb := range labels {
		info.labels = append(info.labels, lb.value)
	}
	return info
}

func (l *loader) table(n *node) {
	c, rest := l.common(n, addrHint(n))
	t := &def.Table{Common: c, Scale: def.NewScaling("X")}
	var x, y, z axisInfo
	var haveZ bool
	for _, k := range rest {
		if !strings.EqualFold(k.name, "XDFAXIS") {
			l.rest(n.name, c.Raw, k)
			continue
		}
		which, _ := k.attr("id")
		info := l.axis(c.ID, k, c.Raw)
		switch strings.ToLower(which) {
		case "x":
			x = info
		case "y":
			y = info
		case "z":
			z, haveZ = info, true
		default:
			l.unknown("XDFAXIS@id="+which, c.Raw, "")
		}
	}
	if !haveZ || !z.hasEmb {
		l.diag(def.Error, "address", c.ID, "%q has no data address", c.Title)
	}
	rows, cols := countOf(y), countOf(x)
	if z.emb.hasRows {
		rows = z.emb.rows
	}
	if z.emb.hasCols {
		cols = z.emb.cols
	}
	// Some generated XDFs store an axis's N breakpoints as a table whose
	// axes say one row of N, with only mmedrowcount="N" on the data. Read
	// it as its axes say (⚠ unverified against TunerPro; XDF_NOTES).
	if z.emb.hasRows && !z.emb.hasCols && y.hasCount && countOf(y) == 1 && rows > 1 && rows == countOf(x) {
		rows, cols = 1, countOf(x)
	}
	t.Data = def.Grid{
		Addr: z.emb.addr, Rows: rows, Cols: cols, Layout: z.emb.layout,
		MajorStrideBits: z.emb.major, MinorStrideBits: z.emb.minor, ColumnMajor: z.emb.columnMajor,
	}
	t.Scale = z.scale
	if z.unit != "" {
		t.Unit = z.unit
	}
	if z.decimals >= 0 {
		t.Decimals = z.decimals
	}
	t.Bounds = def.Bounds{Min: z.min, Max: z.max, Set: z.bounds}
	t.X = toAxis(x, cols)
	t.Y = toAxis(y, rows)
	l.d.Add(t)
}

func countOf(a axisInfo) int {
	switch {
	case a.hasCount:
		return a.count
	case len(a.labels) > 0:
		return len(a.labels)
	}
	return 1
}

// toAxis picks the axis source: a link wins, then embedded data, then
// labels, then plain indexes (⚠ precedence, see XDF_NOTES.md).
func toAxis(a axisInfo, count int) def.Axis {
	if a.hasCount {
		count = a.count
	}
	ax := def.Axis{Count: count, Unit: a.unit, Decimals: a.decimals}
	switch {
	case a.link != "":
		ax.Source, ax.Link = def.AxisLinked, a.link
	case a.hasEmb:
		ax.Source, ax.Scale = def.AxisEmbedded, a.scale
		ax.Grid = def.Grid{
			Addr: a.emb.addr, Rows: 1, Cols: count, Layout: a.emb.layout,
			MinorStrideBits: a.emb.minor,
		}
	case len(a.labels) > 0:
		ax.Source, ax.Labels = def.AxisLabels, a.labels
	default:
		ax.Source = def.AxisIndex
	}
	return ax
}
