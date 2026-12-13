package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/codec"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/expr"
)

var u8 = codec.Layout{SizeBits: 8}

func testDef() *def.Definition {
	d := def.New("Test")
	d.Size = 0x10
	d.Categories = []def.Category{{Index: 0, Name: "Boost"}}
	d.Add(&def.Scalar{Common: def.Common{ID: "xdf:0x1", Title: "Boost limit", Unit: "hPa", Categories: []string{"Boost"}, Decimals: 0}, Addr: 0, Layout: u8, Scale: def.NewScaling("X*10")})
	d.Add(&def.Scalar{Common: def.Common{ID: "xdf:0x2", Title: "Boost limit (launch)", Decimals: -1}, Addr: 1, Layout: u8, Scale: def.NewScaling("(X-128)^2")})
	d.Add(&def.Flag{Common: def.Common{ID: "xdf:0x3", Title: "Launch control"}, Addr: 2, Layout: u8, Mask: 1})
	d.Add(&def.Table{
		Common: def.Common{ID: "xdf:0x4", Title: "Fuel map", Decimals: 1},
		X:      def.Axis{Count: 2, Source: def.AxisLabels, Labels: []string{"a", "b"}},
		Y:      def.Axis{Count: 1, Source: def.AxisIndex},
		Data:   def.Grid{Addr: 4, Rows: 1, Cols: 2, Layout: u8},
		Scale:  def.NewScaling("X"),
	})
	d.Unknown["XDFHEADER/MYSTERY"] = 2
	d.Diagnostics = append(d.Diagnostics, def.Diagnostic{Severity: def.Warning, Code: "category", Param: "xdf:0x2", Message: "category 9 isn't in the header"})
	return d
}

func loaders(d *def.Definition, bin []byte) Loaders {
	return Loaders{
		Definition: func(path string) (*def.Definition, error) {
			if path == "missing.xdf" {
				return nil, errors.New("no such file")
			}
			return d, nil
		},
		Bin: func(path string) ([]byte, error) {
			if path == "missing.bin" {
				return nil, errors.New("no such file")
			}
			return bin, nil
		},
	}
}

func open(t *testing.T) *Session {
	t.Helper()
	s, err := Open(loaders(testDef(), []byte{30, 140, 1, 0, 5, 6, 0, 0}), "test.xdf", "test.bin")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestOpen(t *testing.T) {
	s := open(t)
	if s.Image == nil || s.Image.Len() != 8 || s.DefPath != "test.xdf" || s.BinPath != "test.bin" {
		t.Fatalf("session = %+v", s)
	}
	noBin, err := Open(loaders(testDef(), nil), "test.xdf", "")
	if err != nil || noBin.Image != nil {
		t.Fatalf("without a bin: %+v, %v", noBin, err)
	}
	if _, err := Open(loaders(testDef(), nil), "", ""); !errors.Is(err, ErrNoDefinition) {
		t.Errorf("no xdf: %v", err)
	}
	if _, err := Open(loaders(testDef(), nil), "missing.xdf", ""); err == nil {
		t.Error("missing xdf opened")
	}
	if _, err := Open(loaders(testDef(), nil), "test.xdf", "missing.bin"); err == nil {
		t.Error("missing bin opened")
	}
	if _, err := Open(Loaders{}, "test.xdf", ""); !errors.Is(err, ErrNotAvailable) {
		t.Errorf("no loader: %v", err)
	}
	if _, err := Open(Loaders{Definition: loaders(testDef(), nil).Definition}, "test.xdf", "x.bin"); !errors.Is(err, ErrNotAvailable) {
		t.Errorf("no bin loader: %v", err)
	}
}

func titles(ps []def.Parameter) string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Base().Title)
	}
	return strings.Join(out, "|")
}

func TestList(t *testing.T) {
	s := open(t)
	if got := titles(s.List(ListQuery{})); got != "Boost limit|Boost limit (launch)|Launch control|Fuel map" {
		t.Errorf("all = %s", got)
	}
	k := def.KindScalar
	if got := titles(s.List(ListQuery{Kind: &k})); got != "Boost limit|Boost limit (launch)" {
		t.Errorf("scalars = %s", got)
	}
	if got := titles(s.List(ListQuery{Text: "LAUNCH"})); got != "Boost limit (launch)|Launch control" {
		t.Errorf("text = %s", got)
	}
	if got := titles(s.List(ListQuery{Text: "boost"})); got != "Boost limit|Boost limit (launch)" {
		t.Errorf("category/title = %s", got)
	}
	if got := titles(s.List(ListQuery{Text: "0x4"})); got != "Fuel map" {
		t.Errorf("id = %s", got)
	}
	if got := titles(s.List(ListQuery{Text: "hpa"})); got != "Boost limit" {
		t.Errorf("unit = %s", got)
	}
}

func TestFind(t *testing.T) {
	s := open(t)
	for q, want := range map[string]string{
		"xdf:0x4":     "Fuel map",
		"0x4":         "Fuel map",
		"boost limit": "Boost limit", // exact title beats a substring match
		"fuel":        "Fuel map",
		"Launch c":    "Launch control",
	} {
		p, err := s.Find(q)
		if err != nil || p.Base().Title != want {
			t.Errorf("Find(%q) = %v, %v; want %s", q, p, err, want)
		}
	}
	if _, err := s.Find("nothing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("not found: %v", err)
	}
	_, err := s.Find("launch")
	var amb *AmbiguousError
	if !errors.As(err, &amb) || len(amb.Matches) != 2 || !strings.Contains(err.Error(), "Launch control") {
		t.Errorf("ambiguous: %v", err)
	}
	if _, err := s.Find("  "); !errors.Is(err, ErrNotFound) {
		t.Errorf("blank: %v", err)
	}
}

func TestRead(t *testing.T) {
	s := open(t)
	r, err := s.Read(s.Def.Lookup("xdf:0x1"))
	if err != nil || r.Scalar == nil || r.Scalar.Value != 300 || !r.Analysis.Writable() {
		t.Errorf("scalar = %+v, %v", r, err)
	}
	r, err = s.Read(s.Def.Lookup("xdf:0x2"))
	if err != nil || r.Analysis.Shape != expr.NonMonotonic || r.Scalar.Value != 144 {
		t.Errorf("read-only scalar = %+v, %v", r, err)
	}
	r, err = s.Read(s.Def.Lookup("xdf:0x3"))
	if err != nil || r.Flag == nil || !r.Flag.Set {
		t.Errorf("flag = %+v, %v", r, err)
	}
	r, err = s.Read(s.Def.Lookup("xdf:0x4"))
	if err != nil || r.Table == nil || r.Table.Values[0][1] != 6 || !r.Analysis.Writable() {
		t.Errorf("table = %+v, %v", r, err)
	}
	noBin, _ := Open(loaders(testDef(), nil), "test.xdf", "")
	if _, err := noBin.Read(noBin.Def.Lookup("xdf:0x1")); !errors.Is(err, ErrNoImage) {
		t.Errorf("no image: %v", err)
	}
}

func TestCheck(t *testing.T) {
	s := open(t)
	ds := s.Check()
	var codes []string
	for _, d := range ds {
		codes = append(codes, string(d.Param)+":"+d.Code)
	}
	got := strings.Join(codes, " ")
	for _, want := range []string{"xdf:0x2:category", ":size", "xdf:0x2:read-only", ":unknown"} {
		if !strings.Contains(got, want) {
			t.Errorf("Check lacks %s: %s", want, got)
		}
	}
	for _, d := range ds {
		if d.Code == "unknown" && !strings.Contains(d.Message, "XDFHEADER/MYSTERY") {
			t.Errorf("unknown message = %q", d.Message)
		}
	}
	// Without a bin, ranges are checked against the declared size.
	noBin, _ := Open(loaders(testDef(), nil), "test.xdf", "")
	for _, d := range noBin.Check() {
		if d.Code == "size" {
			t.Error("size compared without an image")
		}
	}
}

func TestStock(t *testing.T) {
	s := open(t)
	if _, err := s.ReadStock(s.Def.Lookup("xdf:0x1")); !errors.Is(err, ErrNoImage) {
		t.Errorf("no stock: %v", err)
	}
	stock := []byte{20, 140, 0, 0, 5, 6, 0, 0}
	l := Loaders{Bin: func(path string) ([]byte, error) {
		switch path {
		case "short.bin":
			return stock[:4], nil
		case "missing.bin":
			return nil, errors.New("no such file")
		}
		return stock, nil
	}}
	if err := s.OpenStock(l, "short.bin"); !errors.Is(err, ErrSizeMismatch) || s.Stock != nil {
		t.Errorf("short stock: %v", err)
	}
	if err := s.OpenStock(l, "missing.bin"); err == nil {
		t.Error("missing stock opened")
	}
	if err := s.OpenStock(Loaders{}, "stock.bin"); !errors.Is(err, ErrNotAvailable) {
		t.Errorf("no loader: %v", err)
	}
	if err := s.OpenStock(l, "stock.bin"); err != nil || s.StockPath != "stock.bin" {
		t.Fatalf("stock: %v", err)
	}
	r, err := s.ReadStock(s.Def.Lookup("xdf:0x1"))
	if err != nil || r.Scalar.Value != 200 {
		t.Errorf("stock scalar = %+v, %v", r, err)
	}
	if r, _ := s.ReadStock(s.Def.Lookup("xdf:0x3")); r.Flag.Set {
		t.Error("stock flag is set")
	}
	noBin, _ := Open(loaders(testDef(), nil), "test.xdf", "")
	if err := noBin.OpenStock(l, "stock.bin"); !errors.Is(err, ErrNoImage) {
		t.Errorf("stock without a ROM: %v", err)
	}
}
