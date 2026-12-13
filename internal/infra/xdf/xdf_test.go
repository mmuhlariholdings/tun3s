package xdf

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/codec"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
)

const sample = `<?xml version="1.0" encoding="UTF-8"?>
<!-- synthetic, written for this test -->
<XDFFORMAT version="1.70">
  <XDFHEADER>
    <flags>0x1</flags>
    <fileversion>1.0</fileversion>
    <deftitle>Test definition</deftitle>
    <description>Hand-written &amp; synthetic</description>
    <author>tun3s</author>
    <BASEOFFSET offset="0x10" subtract="0" />
    <DEFAULTS datasizeinbits="16" sigdigits="2" outputtype="1" signed="0" lsbfirst="1" float="0" />
    <REGION type="0xFFFFFFFF" startaddress="0x0" size="0x400" regionflags="0x0" name="Binary" desc="whole file" />
    <CATEGORY index="0x0" name="Boost" />
    <CATEGORY index="0x1" name="Fuel" />
    <MYSTERY>?</MYSTERY>
  </XDFHEADER>

  <XDFCONSTANT uniqueid="0x1A2B" flags="0x0" odd="1">
    <title>Boost limit</title>
    <description>Overboost cut</description>
    <CATEGORYMEM index="0" category="1" />
    <EMBEDDEDDATA mmedaddress="0x20" mmedelementsizebits="16" mmedtypeflags="0x02" />
    <units>hPa</units>
    <decimalpl>1</decimalpl>
    <rangelow>0</rangelow>
    <rangehigh>3000</rangehigh>
    <datatype>0</datatype>
    <MATH equation="X*0.1"><VAR id="X" /></MATH>
    <whatever>kept</whatever>
  </XDFCONSTANT>

  <XDFCONSTANT uniqueid="0x2">
    <title>Defaults only</title>
    <EMBEDDEDDATA mmedaddress="0x24" />
  </XDFCONSTANT>

  <XDFCONSTANT uniqueid="0x3">
    <title>Signed big-endian float</title>
    <CATEGORYMEM index="0" category="2" />
    <CATEGORYMEM index="1" category="9" />
    <EMBEDDEDDATA mmedaddress="0x30" mmedelementsizebits="32" mmedtypeflags="0x10001" />
  </XDFCONSTANT>

  <XDFCONSTANT>
    <title>No ID</title>
    <EMBEDDEDDATA mmedaddress="0x40" mmedelementsizebits="8" mmedtypeflags="0x01" />
    <MATH equation="X + Y"><VAR id="X" /><VAR id="Y" type="link" linkid="0x2" /></MATH>
  </XDFCONSTANT>

  <XDFFLAG uniqueid="0x10">
    <title>Launch control</title>
    <EMBEDDEDDATA mmedaddress="0x50" mmedelementsizebits="8" />
    <mask>0x80</mask>
  </XDFFLAG>

  <XDFTABLE uniqueid="0x100" flags="0x30">
    <title>Boost target</title>
    <CATEGORYMEM index="0" category="1" />
    <XDFAXIS id="x" uniqueid="0x0">
      <EMBEDDEDDATA mmedaddress="0x60" mmedelementsizebits="8" mmedtypeflags="0x00" />
      <indexcount>4</indexcount>
      <units>%</units>
      <decimalpl>0</decimalpl>
      <embedinfo type="1" />
      <MATH equation="X/2"><VAR id="X" /></MATH>
    </XDFAXIS>
    <XDFAXIS id="y" uniqueid="0x0">
      <indexcount>3</indexcount>
      <units>rpm</units>
      <LABEL index="0" value="1000" />
      <LABEL index="2" value="3000" />
      <LABEL index="1" value="2000" />
    </XDFAXIS>
    <XDFAXIS id="z">
      <EMBEDDEDDATA mmedaddress="0x70" mmedelementsizebits="16" mmedrowcount="3" mmedcolcount="4"
                    mmedtypeflags="0x06" mmedmajorstridebits="0" mmedminorstridebits="16" />
      <units>hPa</units>
      <decimalpl>0</decimalpl>
      <min>0</min>
      <max>3000</max>
      <MATH equation="X"><VAR id="X" /></MATH>
    </XDFAXIS>
  </XDFTABLE>

  <XDFTABLE uniqueid="0x200">
    <title>Linked</title>
    <XDFAXIS id="x">
      <indexcount>4</indexcount>
      <embedinfo type="3" linkobjid="0x100" />
    </XDFAXIS>
    <XDFAXIS id="y"><indexcount>1</indexcount></XDFAXIS>
    <XDFAXIS id="z">
      <EMBEDDEDDATA mmedaddress="0x100" mmedelementsizebits="8" />
    </XDFAXIS>
  </XDFTABLE>
</XDFFORMAT>
`

func load(t *testing.T, src string) *def.Definition {
	t.Helper()
	d, err := Parse(strings.NewReader(src), "test.xdf")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestHeader(t *testing.T) {
	d := load(t, sample)
	if d.Title != "Test definition" || d.Description != "Hand-written & synthetic" || d.Source != "test.xdf" {
		t.Errorf("header = %q %q %q", d.Title, d.Description, d.Source)
	}
	if d.Size != 0x400 {
		t.Errorf("Size = 0x%X", d.Size)
	}
	if len(d.Categories) != 2 || d.Categories[1].Name != "Fuel" {
		t.Errorf("Categories = %+v", d.Categories)
	}
	if len(d.Params) != 7 {
		t.Fatalf("%d params", len(d.Params))
	}
	if d.Unknown["XDFHEADER/MYSTERY"] != 1 || d.Unknown["XDFCONSTANT@odd"] != 1 || d.Unknown["XDFCONSTANT/whatever"] != 1 {
		t.Errorf("Unknown = %v", d.Unknown)
	}
}

func TestConstant(t *testing.T) {
	d := load(t, sample)
	s, ok := d.Lookup("xdf:0x1a2b").(*def.Scalar)
	if !ok {
		t.Fatalf("0x1a2b = %T", d.Lookup("xdf:0x1a2b"))
	}
	if s.Title != "Boost limit" || s.Description != "Overboost cut" || s.Unit != "hPa" || s.Decimals != 1 {
		t.Errorf("common = %+v", s.Common)
	}
	if s.Addr != 0x30 { // 0x20 + base offset 0x10
		t.Errorf("Addr = 0x%X", s.Addr)
	}
	if s.Layout != (codec.Layout{SizeBits: 16, LittleEndian: true}) {
		t.Errorf("Layout = %+v", s.Layout)
	}
	if s.Scale.Equation != "X*0.1" || s.Scale.Err != nil {
		t.Errorf("Scale = %+v", s.Scale)
	}
	if !s.Bounds.Set || s.Bounds.Min != 0 || s.Bounds.Max != 3000 {
		t.Errorf("Bounds = %+v", s.Bounds)
	}
	if strings.Join(s.Categories, ",") != "Boost" {
		t.Errorf("Categories = %v", s.Categories)
	}
	if s.Raw["odd"] != "1" || s.Raw["whatever"] != "kept" || s.Raw["flags"] != "0x0" {
		t.Errorf("Raw = %v", s.Raw)
	}
}

func TestDefaultsAndTypeFlags(t *testing.T) {
	d := load(t, sample)
	s := d.Lookup("xdf:0x2").(*def.Scalar)
	if s.Layout != (codec.Layout{SizeBits: 16, LittleEndian: true}) || s.Decimals != -1 || s.Scale.Equation != "X" {
		t.Errorf("defaults: %+v decimals %d eq %q", s.Layout, s.Decimals, s.Scale.Equation)
	}
	f := d.Lookup("xdf:0x3").(*def.Scalar)
	if f.Layout != (codec.Layout{SizeBits: 32, Float: true, Signed: true}) {
		t.Errorf("float layout = %+v", f.Layout)
	}
	if strings.Join(f.Categories, ",") != "Fuel" {
		t.Errorf("Categories = %v", f.Categories)
	}
	if !hasDiag(d, "category", "xdf:0x3") {
		t.Errorf("unresolved category not reported: %v", d.Diagnostics)
	}
}

func TestHashedIDAndVariables(t *testing.T) {
	d := load(t, sample)
	var s *def.Scalar
	for _, p := range d.Params {
		if p.Base().Title == "No ID" {
			s = p.(*def.Scalar)
		}
	}
	if s == nil || !strings.HasPrefix(string(s.ID), "xdf:h") {
		t.Fatalf("no-ID param: %+v", s)
	}
	if s.Layout != (codec.Layout{SizeBits: 8, Signed: true}) {
		t.Errorf("Layout = %+v", s.Layout)
	}
	if s.Scale.Err != nil || s.Scale.Expr.UsesOnlyX() {
		t.Errorf("X + Y with a VAR should parse and use Y: %+v", s.Scale)
	}
	again := load(t, sample)
	for _, p := range again.Params {
		if p.Base().Title == "No ID" && p.Base().ID != s.ID {
			t.Error("hashed IDs aren't stable")
		}
	}
}

func TestFlag(t *testing.T) {
	d := load(t, sample)
	f, ok := d.Lookup("xdf:0x10").(*def.Flag)
	if !ok || f.Mask != 0x80 || f.Addr != 0x60 || f.Layout.SizeBits != 8 {
		t.Errorf("flag = %+v", f)
	}
}

func TestTable(t *testing.T) {
	d := load(t, sample)
	tb, ok := d.Lookup("xdf:0x100").(*def.Table)
	if !ok {
		t.Fatal("no table")
	}
	g := tb.Data
	want := def.Grid{Addr: 0x80, Rows: 3, Cols: 4, Layout: codec.Layout{SizeBits: 16, LittleEndian: true}, MinorStrideBits: 16, ColumnMajor: true}
	if g != want {
		t.Errorf("Data = %+v\nwant  %+v", g, want)
	}
	if tb.Unit != "hPa" || tb.Decimals != 0 || !tb.Bounds.Set || tb.Bounds.Max != 3000 {
		t.Errorf("z = unit %q dec %d bounds %+v", tb.Unit, tb.Decimals, tb.Bounds)
	}
	x := tb.X
	if x.Source != def.AxisEmbedded || x.Count != 4 || x.Unit != "%" || x.Scale.Equation != "X/2" || x.Decimals != 0 {
		t.Errorf("x = %+v", x)
	}
	if x.Grid != (def.Grid{Addr: 0x70, Rows: 1, Cols: 4, Layout: codec.Layout{SizeBits: 8}}) {
		t.Errorf("x grid = %+v", x.Grid)
	}
	y := tb.Y
	if y.Source != def.AxisLabels || strings.Join(y.Labels, ",") != "1000,2000,3000" || y.Unit != "rpm" {
		t.Errorf("y = %+v", y)
	}
	if tb.Raw["flags"] != "0x30" {
		t.Errorf("Raw = %v", tb.Raw)
	}

	l := d.Lookup("xdf:0x200").(*def.Table)
	if l.X.Source != def.AxisLinked || l.X.Link != "xdf:0x100" {
		t.Errorf("linked x = %+v", l.X)
	}
	if l.Y.Source != def.AxisIndex || l.Y.Count != 1 {
		t.Errorf("index y = %+v", l.Y)
	}
	if l.Data.Rows != 1 || l.Data.Cols != 4 || l.Data.Layout.SizeBits != 8 {
		t.Errorf("counts from axes: %+v", l.Data)
	}
}

func TestCheckOnSample(t *testing.T) {
	d := load(t, sample)
	ds := def.Check(d, 0x400)
	// The linked table points at a 12-cell table with 4 breakpoints.
	if !hasCode(ds, "link", "xdf:0x200") {
		t.Errorf("link problem not found: %v", ds)
	}
}

func hasDiag(d *def.Definition, code string, id def.ID) bool { return hasCode(d.Diagnostics, code, id) }

func hasCode(ds []def.Diagnostic, code string, id def.ID) bool {
	for _, x := range ds {
		if x.Code == code && x.Param == id {
			return true
		}
	}
	return false
}

func TestSubtractOffsetAndBadNumbers(t *testing.T) {
	src := `<XDFFORMAT><XDFHEADER><BASEOFFSET offset="0x100" subtract="1"/></XDFHEADER>
<XDFCONSTANT uniqueid="0x1"><title>A</title><EMBEDDEDDATA mmedaddress="0x180" mmedelementsizebits="8"/></XDFCONSTANT>
<XDFCONSTANT uniqueid="0x2"><title>B</title><EMBEDDEDDATA mmedaddress="zz" mmedelementsizebits="8"/><decimalpl>x</decimalpl></XDFCONSTANT>
<XDFCONSTANT uniqueid="0x3"><title>C</title></XDFCONSTANT>
</XDFFORMAT>`
	d := load(t, src)
	if a := d.Lookup("xdf:0x1").(*def.Scalar); a.Addr != 0x80 {
		t.Errorf("subtract offset: 0x%X", a.Addr)
	}
	if !hasDiag(d, "number", "xdf:0x2") {
		t.Errorf("bad number not reported: %v", d.Diagnostics)
	}
	if !hasDiag(d, "address", "xdf:0x3") {
		t.Errorf("missing address not reported: %v", d.Diagnostics)
	}
	if d.Title != "" || d.Size != 0 {
		t.Errorf("empty header: %q %d", d.Title, d.Size)
	}
	// Default element size without DEFAULTS is 8 bits.
	if d.Lookup("xdf:0x1").(*def.Scalar).Layout.SizeBits != 8 {
		t.Error("element size")
	}
}

func TestLatin1(t *testing.T) {
	src := "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><XDFFORMAT><XDFHEADER><deftitle>Z\xfcndung</deftitle></XDFHEADER></XDFFORMAT>"
	if d := load(t, src); d.Title != "Zündung" {
		t.Errorf("latin1 title = %q", d.Title)
	}
	cp := "<?xml version=\"1.0\" encoding=\"windows-1252\"?><XDFFORMAT><XDFHEADER><deftitle>\x93q\x94 \x80</deftitle></XDFHEADER></XDFFORMAT>"
	if d := load(t, cp); d.Title != "“q” €" {
		t.Errorf("cp1252 title = %q", d.Title)
	}
}

// TunerPro writes Windows-1252 without an XML declaration, so a degree sign
// arrives as the single byte 0xB0, which isn't UTF-8.
func TestUndeclaredWindows1252(t *testing.T) {
	src := "<XDFFORMAT version=\"1.60\"><XDFHEADER><deftitle>Temp \xb0C \x96 \x80</deftitle></XDFHEADER>" +
		"<XDFCONSTANT uniqueid=\"0x1\"><title>Coolant</title><units>\xb0C</units>" +
		"<EMBEDDEDDATA mmedaddress=\"0x0\" mmedelementsizebits=\"8\" /></XDFCONSTANT></XDFFORMAT>"
	d := load(t, src)
	if d.Title != "Temp °C – €" {
		t.Errorf("title = %q", d.Title)
	}
	if u := d.Lookup("xdf:0x1").(*def.Scalar).Unit; u != "°C" {
		t.Errorf("unit = %q", u)
	}
	// Valid UTF-8 without a declaration is read as UTF-8, not re-decoded.
	if d := load(t, "<XDFFORMAT><XDFHEADER><deftitle>Temp °C</deftitle></XDFHEADER></XDFFORMAT>"); d.Title != "Temp °C" {
		t.Errorf("utf-8 title = %q", d.Title)
	}
	// A file that says it is UTF-8 and isn't stays an error.
	bad := "<?xml version=\"1.0\" encoding=\"UTF-8\"?><XDFFORMAT><XDFHEADER><deftitle>\xb0</deftitle></XDFHEADER></XDFFORMAT>"
	if _, err := Parse(strings.NewReader(bad), "bad.xdf"); !errors.Is(err, ErrFormat) {
		t.Errorf("declared UTF-8 with a 0xB0 byte: %v", err)
	}
}

// Some generated XDFs store an axis's breakpoints as a table whose axes say
// one row of N, with only mmedrowcount="N" on the data. Read it as its axes
// say, so the table that links to it gets N breakpoints.
func TestRowCountOnlyVector(t *testing.T) {
	src := `<XDFFORMAT><XDFHEADER><DEFAULTS datasizeinbits="8"/></XDFHEADER>
<XDFTABLE uniqueid="0x10"><title>Speed x rpm</title>
  <XDFAXIS id="x"><indexcount>6</indexcount></XDFAXIS>
  <XDFAXIS id="y"><indexcount>1</indexcount></XDFAXIS>
  <XDFAXIS id="z"><EMBEDDEDDATA mmedaddress="0x0" mmedelementsizebits="8" mmedrowcount="6"/></XDFAXIS>
</XDFTABLE>
<XDFTABLE uniqueid="0x11"><title>Speed</title>
  <XDFAXIS id="x"><indexcount>6</indexcount><embedinfo type="3" linkobjid="0x10"/></XDFAXIS>
  <XDFAXIS id="y"><indexcount>1</indexcount></XDFAXIS>
  <XDFAXIS id="z"><EMBEDDEDDATA mmedaddress="0x10" mmedelementsizebits="8" mmedrowcount="1" mmedcolcount="6"/></XDFAXIS>
</XDFTABLE>
<XDFTABLE uniqueid="0x12"><title>Real column</title>
  <XDFAXIS id="x"><indexcount>1</indexcount></XDFAXIS>
  <XDFAXIS id="y"><indexcount>4</indexcount></XDFAXIS>
  <XDFAXIS id="z"><EMBEDDEDDATA mmedaddress="0x20" mmedelementsizebits="8" mmedrowcount="4"/></XDFAXIS>
</XDFTABLE></XDFFORMAT>`
	d := load(t, src)
	if g := d.Lookup("xdf:0x10").(*def.Table).Data; g.Rows != 1 || g.Cols != 6 {
		t.Errorf("vector read as %d×%d, want 1×6", g.Rows, g.Cols)
	}
	if g := d.Lookup("xdf:0x12").(*def.Table).Data; g.Rows != 4 || g.Cols != 1 {
		t.Errorf("a real 4-row table read as %d×%d", g.Rows, g.Cols)
	}
	for _, x := range def.Check(d, 0x100) {
		if x.Severity == def.Error {
			t.Errorf("unexpected error: %s %s %s", x.Code, x.Param, x.Message)
		}
	}
}

// A ROM image passed where an XDF belongs says what it looks like, rather
// than reporting an XML error about a NUL character.
func TestBinaryIsNotXML(t *testing.T) {
	for name, src := range map[string]string{
		"nul":      "\x00\x01\x02\x03<XDFFORMAT>",
		"nul late": "\xff\xfe\x10\x20" + strings.Repeat("\x00", 8),
		"no tag":   "\x80\x81\x82 not xml at all",
	} {
		_, err := Parse(strings.NewReader(src), "tune.bin")
		if !errors.Is(err, ErrFormat) || !strings.Contains(err.Error(), "looks like a ROM image") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLooseXML(t *testing.T) {
	// TunerPro files sometimes carry bare ampersands.
	src := `<XDFFORMAT><XDFHEADER><deftitle>A & B</deftitle></XDFHEADER></XDFFORMAT>`
	if d := load(t, src); d.Title != "A & B" {
		t.Errorf("title = %q", d.Title)
	}
}

func TestErrors(t *testing.T) {
	for name, src := range map[string]string{
		"empty":     "",
		"not xdf":   "<html><body/></html>",
		"broken":    "<XDFFORMAT><XDFHEADER>",
		"bad chars": `<?xml version="1.0" encoding="EBCDIC"?><XDFFORMAT/>`,
	} {
		if _, err := Parse(strings.NewReader(src), name); !errors.Is(err, ErrFormat) {
			t.Errorf("%s: %v, want ErrFormat", name, err)
		}
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.xdf")
	if err := os.WriteFile(p, []byte(sample), 0o444); err != nil {
		t.Fatal(err)
	}
	d, err := Load(p)
	if err != nil || len(d.Params) != 7 || d.Source != "a.xdf" {
		t.Fatalf("Load = %v, %v", d, err)
	}
	if _, err := Load(filepath.Join(dir, "missing.xdf")); err == nil {
		t.Error("missing file loaded")
	}
}
