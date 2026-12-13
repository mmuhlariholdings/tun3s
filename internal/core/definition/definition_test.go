package definition

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/expr"
)

var (
	u8    = Layout{SizeBits: 8}
	u16le = Layout{SizeBits: 16, LittleEndian: true}
	s16le = Layout{SizeBits: 16, Signed: true, LittleEndian: true}
)

func TestGridRowMajor(t *testing.T) {
	g := Grid{Addr: 0x100, Rows: 3, Cols: 4, Layout: u16le}
	cases := [][3]int64{{0, 0, 0x100}, {0, 1, 0x102}, {0, 3, 0x106}, {1, 0, 0x108}, {2, 3, 0x116}}
	for _, c := range cases {
		if got := g.CellAddr(int(c[0]), int(c[1])); got != c[2] {
			t.Errorf("CellAddr(%d,%d) = 0x%X, want 0x%X", c[0], c[1], got, c[2])
		}
	}
	if r := g.Range(); r.Start != 0x100 || r.End != 0x118 {
		t.Errorf("Range = %+v", r)
	}
	if g.Cells() != 12 {
		t.Errorf("Cells = %d", g.Cells())
	}
}

func TestGridColumnMajor(t *testing.T) {
	g := Grid{Addr: 0, Rows: 3, Cols: 4, Layout: u8, ColumnMajor: true}
	// Columns are contiguous: (0,0) (1,0) (2,0) (0,1) …
	cases := [][3]int64{{0, 0, 0}, {1, 0, 1}, {2, 0, 2}, {0, 1, 3}, {2, 3, 11}}
	for _, c := range cases {
		if got := g.CellAddr(int(c[0]), int(c[1])); got != c[2] {
			t.Errorf("CellAddr(%d,%d) = %d, want %d", c[0], c[1], got, c[2])
		}
	}
}

func TestGridStrides(t *testing.T) {
	// s16 with a 16-bit minor stride: elements 4 bytes apart.
	g := Grid{Addr: 0x10, Rows: 2, Cols: 3, Layout: s16le, MinorStrideBits: 16}
	if g.CellAddr(0, 1) != 0x14 || g.CellAddr(1, 0) != 0x1C || g.CellAddr(1, 2) != 0x24 {
		t.Errorf("minor stride addresses: %X %X %X", g.CellAddr(0, 1), g.CellAddr(1, 0), g.CellAddr(1, 2))
	}
	if r := g.Range(); r.Start != 0x10 || r.End != 0x26 {
		t.Errorf("Range = %+v", r)
	}
	// An 8-bit major stride: one padding byte after each row.
	m := Grid{Addr: 0, Rows: 2, Cols: 2, Layout: u8, MajorStrideBits: 8}
	if m.CellAddr(1, 0) != 3 || m.CellAddr(1, 1) != 4 {
		t.Errorf("major stride addresses: %d %d", m.CellAddr(1, 0), m.CellAddr(1, 1))
	}
	// A negative minor stride runs backwards.
	n := Grid{Addr: 10, Rows: 1, Cols: 3, Layout: u8, MinorStrideBits: -16}
	if n.CellAddr(0, 1) != 9 || n.CellAddr(0, 2) != 8 {
		t.Errorf("negative stride: %d %d", n.CellAddr(0, 1), n.CellAddr(0, 2))
	}
	if r := n.Range(); r.Start != 8 || r.End != 11 {
		t.Errorf("negative stride Range = %+v", r)
	}
}

func TestGridValidate(t *testing.T) {
	ok := Grid{Rows: 1, Cols: 1, Layout: u8}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := []Grid{
		{Rows: 0, Cols: 1, Layout: u8},
		{Rows: 1, Cols: -1, Layout: u8},
		{Rows: 1, Cols: 1, Layout: Layout{SizeBits: 12}},
		{Rows: 1, Cols: 2, Layout: u8, MinorStrideBits: 4},
		{Rows: 2, Cols: 1, Layout: u8, MajorStrideBits: 3},
		{Rows: 1, Cols: 2, Layout: u8, MinorStrideBits: -8},
		{Rows: 5000, Cols: 5000, Layout: u8},
	}
	for _, g := range bad {
		if err := g.Validate(); !errors.Is(err, ErrGrid) {
			t.Errorf("Validate(%+v) = %v, want ErrGrid", g, err)
		}
	}
}

func TestScaling(t *testing.T) {
	s := NewScaling("X*0.1")
	if v, err := s.Forward(1234); err != nil || v != 123.4 {
		t.Errorf("Forward = %v, %v", v, err)
	}
	if NewScaling("").Equation != "X" || NewScaling("   ").Equation != "X" {
		t.Error("empty equation should default to X")
	}
	bad := NewScaling("foo(X)")
	if bad.Err == nil {
		t.Fatal("bad equation parsed")
	}
	if _, err := bad.Forward(1); !errors.Is(err, ErrScaling) {
		t.Errorf("Forward on a bad equation: %v", err)
	}
	ro := NewScaling("(X-128)^2")
	a := ro.Analyze(u8)
	if a.Shape != expr.NonMonotonic || a.Writable() {
		t.Errorf("(X-128)^2 analysis = %+v", a)
	}
	if bad.Analyze(u8).Shape != expr.Invalid {
		t.Error("bad equation should analyse as invalid")
	}
	if NewScaling("X/2.55").Analyze(s16le).Shape != expr.Linear {
		t.Error("X/2.55 should be linear")
	}
	inv, err := s.Inverter(u8)
	if err != nil {
		t.Fatal(err)
	}
	if raw, stored, err := inv.Invert(12.34); err != nil || raw != 123 || math.Abs(stored-12.3) > 1e-12 {
		t.Errorf("Invert = %v, %v, %v", raw, stored, err)
	}
	if _, err := bad.Inverter(u8); !errors.Is(err, expr.ErrNotInvertible) {
		t.Errorf("bad equation inverter: %v", err)
	}
	if _, err := ro.Inverter(u8); !errors.Is(err, expr.ErrNotInvertible) {
		t.Errorf("non-monotonic inverter: %v", err)
	}
}

func TestKindAndSeverity(t *testing.T) {
	if KindScalar.String() != "scalar" || KindFlag.String() != "flag" || KindTable.String() != "table" || Kind(9).String() == "" {
		t.Error("Kind.String")
	}
	if Info.String() != "info" || Warning.String() != "warning" || Error.String() != "error" || Severity(9).String() == "" {
		t.Error("Severity.String")
	}
	for _, s := range []string{"scalar", "flag", "table", "Table", "constant"} {
		if _, ok := ParseKind(s); !ok {
			t.Errorf("ParseKind(%q) failed", s)
		}
	}
	if _, ok := ParseKind("map"); ok {
		t.Error("ParseKind(map) succeeded")
	}
}

func sample() *Definition {
	d := New("Sample")
	d.Add(&Scalar{Common: Common{ID: "s1", Title: "Rev limit", Unit: "rpm"}, Addr: 0x10, Layout: u16le, Scale: NewScaling("X")})
	d.Add(&Flag{Common: Common{ID: "f1", Title: "Launch control"}, Addr: 0x20, Layout: u8, Mask: 0x01})
	d.Add(&Table{
		Common: Common{ID: "t1", Title: "Boost target", Unit: "hPa"},
		X:      Axis{Count: 2, Source: AxisLabels, Labels: []string{"1", "2"}},
		Y:      Axis{Count: 2, Source: AxisEmbedded, Grid: Grid{Addr: 0x40, Rows: 1, Cols: 2, Layout: u8}, Scale: NewScaling("X")},
		Data:   Grid{Addr: 0x30, Rows: 2, Cols: 2, Layout: u16le},
		Scale:  NewScaling("X*0.1"),
	})
	return d
}

func TestLookupAndRanges(t *testing.T) {
	d := sample()
	if p := d.Lookup("t1"); p == nil || p.Base().Title != "Boost target" || p.Kind() != KindTable {
		t.Fatalf("Lookup(t1) = %v", p)
	}
	if d.Lookup("nope") != nil {
		t.Error("Lookup(nope) found something")
	}
	tbl := d.Lookup("t1").(*Table)
	rs := tbl.Ranges()
	if len(rs) != 2 || rs[0] != (Range{0x30, 0x38}) || rs[1] != (Range{0x40, 0x42}) {
		t.Errorf("table ranges = %+v", rs)
	}
	if rs := d.Lookup("s1").Ranges(); len(rs) != 1 || rs[0] != (Range{0x10, 0x12}) {
		t.Errorf("scalar ranges = %+v", rs)
	}
	if rs := d.Lookup("f1").Ranges(); rs[0] != (Range{0x20, 0x21}) {
		t.Errorf("flag ranges = %+v", rs)
	}
	if !(Range{0, 4}).Overlaps(Range{3, 5}) || (Range{0, 4}).Overlaps(Range{4, 5}) {
		t.Error("Overlaps")
	}
	if d.Count(KindTable) != 1 || d.Count(KindScalar) != 1 {
		t.Error("Count")
	}
}

func codes(ds []Diagnostic) string {
	var b []string
	for _, d := range ds {
		b = append(b, string(d.Param)+":"+d.Code)
	}
	return strings.Join(b, " ")
}

func TestCheckClean(t *testing.T) {
	if ds := Check(sample(), 0x100); len(ds) != 0 {
		t.Errorf("clean definition has diagnostics: %v", ds)
	}
}

func TestCheckFindsProblems(t *testing.T) {
	d := sample()
	d.Size = 0x200
	d.Add(&Scalar{Common: Common{ID: "s1", Title: "Duplicate"}, Addr: 0x50, Layout: u8, Scale: NewScaling("X")})
	d.Add(&Scalar{Common: Common{ID: "bad-eq", Title: "Bad"}, Addr: 0x60, Layout: u8, Scale: NewScaling("foo(X)")})
	d.Add(&Scalar{Common: Common{ID: "ro", Title: "Read-only"}, Addr: 0x61, Layout: u8, Scale: NewScaling("(X-128)^2")})
	d.Add(&Scalar{Common: Common{ID: "far", Title: "Far away"}, Addr: 0x1000, Layout: u8, Scale: NewScaling("X")})
	d.Add(&Scalar{Common: Common{ID: "lap", Title: "Overlaps rev limit"}, Addr: 0x11, Layout: u8, Scale: NewScaling("X")})
	d.Add(&Scalar{Common: Common{ID: "lay", Title: "Bad layout"}, Addr: 0x70, Layout: Layout{SizeBits: 24}, Scale: NewScaling("X")})
	d.Add(&Flag{Common: Common{ID: "mask", Title: "Zero mask"}, Addr: 0x71, Layout: u8})
	d.Add(&Flag{Common: Common{ID: "mask2", Title: "Wide mask"}, Addr: 0x72, Layout: u8, Mask: 0x100})
	d.Add(&Table{
		Common: Common{ID: "tbl", Title: "Broken table"},
		X:      Axis{Count: 3, Source: AxisLinked, Link: "missing"},
		Y:      Axis{Count: 1, Source: AxisLabels, Labels: []string{"a", "b"}},
		Data:   Grid{Addr: 0x80, Rows: 1, Cols: 2, Layout: u8, MinorStrideBits: 4},
		Scale:  NewScaling("X"),
	})
	d.Add(&Table{
		Common: Common{ID: "ax", Title: "Bad embedded axis"},
		X:      Axis{Count: 2, Source: AxisEmbedded, Grid: Grid{Addr: 0x90, Rows: 1, Cols: 2, Layout: u8}, Scale: NewScaling("Y")},
		Y:      Axis{Count: 1, Source: AxisIndex},
		Data:   Grid{Addr: 0x94, Rows: 1, Cols: 2, Layout: u8},
		Scale:  NewScaling("X"),
	})
	d.Add(&Table{
		Common: Common{ID: "lnk", Title: "Linked to a scalar"},
		X:      Axis{Count: 2, Source: AxisLinked, Link: "s1"},
		Y:      Axis{Count: 1, Source: AxisIndex},
		Data:   Grid{Addr: 0xA0, Rows: 1, Cols: 2, Layout: u8},
		Scale:  NewScaling("X"),
	})
	ds := Check(d, 0x100)
	got := codes(ds)
	for _, want := range []string{
		"s1:duplicate-id", "bad-eq:equation", "ro:read-only", "far:out-of-range",
		"lap:overlap", "lay:layout", "mask:mask", "mask2:mask",
		"tbl:link", "tbl:axis-count", "tbl:layout", "ax:equation", "lnk:link", ":size",
	} {
		if !strings.Contains(" "+got+" ", " "+want+" ") {
			t.Errorf("Check lacks %s; got %s", want, got)
		}
	}
	for _, x := range ds {
		if x.Message == "" {
			t.Errorf("%s has no message", x.Code)
		}
		if (x.Code == "read-only" || x.Code == "size") && x.Severity == Error {
			t.Errorf("%s should not be an error", x.Code)
		}
	}
	if CountSeverity(ds, Error) == 0 || CountSeverity(ds, Info) == 0 {
		t.Error("CountSeverity")
	}
	if s := ds[0].String(); !strings.Contains(s, ds[0].Code) {
		t.Errorf("Diagnostic.String = %q", s)
	}
}

func TestCheckWithoutImageUsesDeclaredSize(t *testing.T) {
	d := New("x")
	d.Size = 0x10
	d.Add(&Scalar{Common: Common{ID: "a", Title: "A"}, Addr: 0x20, Layout: u8, Scale: NewScaling("X")})
	if !strings.Contains(codes(Check(d, 0)), "a:out-of-range") {
		t.Error("declared size not used for range checks")
	}
	d.Size = 0
	if strings.Contains(codes(Check(d, 0)), "out-of-range") {
		t.Error("range check without any size")
	}
}

func TestOverlapReportedOncePerParam(t *testing.T) {
	d := New("x")
	for i := range 5 {
		d.Add(&Scalar{Common: Common{ID: ID(rune('a' + i)), Title: "S"}, Addr: 0, Layout: u8, Scale: NewScaling("X")})
	}
	n := 0
	for _, x := range Check(d, 0x10) {
		if x.Code == "overlap" {
			n++
		}
	}
	if n != 4 {
		t.Errorf("overlap diagnostics = %d, want 4", n)
	}
}
