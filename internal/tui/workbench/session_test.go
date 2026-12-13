package workbench

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/codec"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/infra/fsx"
	"github.com/mmuhlariholdings/tun3s/internal/infra/xdf"
)

// The workbench tests load the synthetic fixtures through the real loaders,
// like `tun3s open` does. Test code may import infra; archtest checks only
// the packages themselves.

var fixtures = filepath.Join("..", "..", "..", "testdata", "fixtures")

// tune is the synthetic ROM with a few edits, so it differs from stock:
// u16 BE scaled 1234.5 → 1300 hPa, Mask 0x80 off → on, and two cells of the
// embedded-axes table +1.0 hPa.
func tune(t *testing.T, d *def.Definition, stock []byte) []byte {
	t.Helper()
	b := append([]byte(nil), stock...)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	sc := d.Lookup("xdf:0x1003").(*def.Scalar)
	must(codec.Write(b, sc.Addr, sc.Layout, 13000))
	fl := d.Lookup("xdf:0x2002").(*def.Flag)
	raw, err := codec.Read(b, fl.Addr, fl.Layout)
	must(err)
	must(codec.Write(b, fl.Addr, fl.Layout, float64(uint64(raw)|fl.Mask)))
	tb := d.Lookup("xdf:0x3002").(*def.Table)
	for _, rc := range [][2]int{{4, 4}, {4, 5}} {
		a := tb.Data.CellAddr(rc[0], rc[1])
		v, err := codec.Read(b, a, tb.Data.Layout)
		must(err)
		must(codec.Write(b, a, tb.Data.Layout, v+10))
	}
	return b
}

// openFixtures opens the synthetic XDF with the tuned ROM, and the
// untouched bin as stock when withStock is set.
func openFixtures(t *testing.T, withStock bool) *app.Session {
	t.Helper()
	xdfPath, binPath := filepath.Join(fixtures, "synthetic.xdf"), filepath.Join(fixtures, "synthetic.bin")
	d, err := xdf.Load(xdfPath)
	if err != nil {
		t.Fatal(err)
	}
	stock, err := fsx.ReadBin(binPath)
	if err != nil {
		t.Fatal(err)
	}
	tuned := tune(t, d, stock)
	l := app.Loaders{
		Definition: func(string) (*def.Definition, error) { return d, nil },
		Bin: func(p string) ([]byte, error) {
			if p == "stock.bin" {
				return stock, nil
			}
			return tuned, nil
		},
	}
	s, err := app.Open(l, xdfPath, "tune.bin")
	if err != nil {
		t.Fatal(err)
	}
	if withStock {
		if err := s.OpenStock(l, "stock.bin"); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func byID(ds *Dataset, id string) *Param {
	for _, p := range ds.Params {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func TestFromSession(t *testing.T) {
	ds := FromSession(openFixtures(t, true))
	if ds.Vehicle != "tun3s synthetic fixture" || ds.ROM != "tune.bin" || ds.Stock != "stock.bin" || ds.Definition != "synthetic.xdf" {
		t.Errorf("dataset = %+v", ds)
	}
	if len(ds.Params) != 17 || len(ds.ROMBytes) != 0x1000 || len(ds.StockBytes) != 0x1000 {
		t.Fatalf("%d params, %d/%d bytes", len(ds.Params), len(ds.ROMBytes), len(ds.StockBytes))
	}
	sc := byID(ds, "xdf:0x1003")
	if sc.Kind != KindScalar || sc.CurVal != 1300 || sc.StockVal != 1234.5 || sc.CurRaw != 13000 || sc.Format(sc.CurVal) != "1300.0" ||
		sc.Category != "Scalars" || sc.Layout != "u16 BE" || sc.Equation != "X*0.1" || sc.Max != 6553.5 || !sc.HasRaw() {
		t.Errorf("scalar = %+v", sc)
	}
	if u8 := byID(ds, "xdf:0x1001"); u8.Format(u8.CurVal) != "200" || u8.Modified() {
		t.Errorf("u8 = %+v", u8)
	}
	if ro := byID(ds, "xdf:0x1008"); !strings.Contains(ro.ReadOnly, "monotonic") || ro.CurVal != 144 {
		t.Errorf("read-only = %+v", ro)
	}
	if fl := byID(ds, "xdf:0x2002"); fl.Kind != KindFlag || !fl.CurOn || fl.StockOn || fl.Mask != 0x80 || fl.ReadOnly != "" {
		t.Errorf("flag = %+v", fl)
	}
	tb := byID(ds, "xdf:0x3002")
	if tb.Rows() != 8 || tb.Cols() != 8 || tb.ChangedCells() != 2 || tb.X.Label(0) != "10" || tb.Y.Label(7) != "4500" ||
		tb.X.Name != "%" || tb.Y.Name != "rpm" || tb.Layout != "u16 LE, row-major" || tb.CurRawGrid == nil {
		t.Errorf("table = %+v", tb)
	}
	if lbl := byID(ds, "xdf:0x3001"); lbl.Y.Name != "" || lbl.X.Label(7) != "8" || lbl.X.Name != "x" {
		t.Errorf("label table: Y %+v X %+v", lbl.Y, lbl.X)
	}
	if cm := byID(ds, "xdf:0x3003"); cm.Layout != "u16 BE, column-major" || cm.X.Name != "x" {
		t.Errorf("column-major = %+v", cm)
	}
	if ln := byID(ds, "xdf:0x3006"); ln.X.Label(5) != "6000" {
		t.Errorf("linked = %+v", ln.X)
	}
	if p := byID(ds, "xdf:0x1001"); p.Start == 0 || p.End != p.Start+1 {
		t.Errorf("range = %d..%d", p.Start, p.End)
	}
}

func TestFromSessionNoStock(t *testing.T) {
	ds := FromSession(openFixtures(t, false))
	if ds.Stock != "" || ds.StockBytes != nil {
		t.Errorf("stock = %q", ds.Stock)
	}
	for _, p := range ds.Params {
		if p.Modified() {
			t.Errorf("%s is modified without a stock ROM", p.Name)
		}
	}
}

func TestFromSessionUnreadable(t *testing.T) {
	d := def.New("Broken")
	d.Add(&def.Scalar{Common: def.Common{ID: "xdf:0x1", Title: "Past the end", Decimals: -1}, Addr: 0x100, Layout: codec.Layout{SizeBits: 8}, Scale: def.NewScaling("X")})
	l := app.Loaders{
		Definition: func(string) (*def.Definition, error) { return d, nil },
		Bin:        func(string) ([]byte, error) { return make([]byte, 16), nil },
	}
	s, err := app.Open(l, "broken.xdf", "rom.bin")
	if err != nil {
		t.Fatal(err)
	}
	ds := FromSession(s)
	p := ds.Params[0]
	if p.Err == "" || p.Category != uncategorized || p.HasRaw() || ds.Vehicle != "Broken" {
		t.Fatalf("param = %+v", p)
	}
	hs := newHarness(t, 120, 40)
	hs.s = NewShell(ds)
	hs.s.Quit = func() {}
	hs.press("<Enter>")
	if len(hs.s.tabs) != 0 || !strings.Contains(hs.s.toast, "Can't read") {
		t.Errorf("tabs %d, toast %q", len(hs.s.tabs), hs.s.toast)
	}
	hs.wantScreen("Can't read", "outside the image", "1 parameter from")
}

func TestAutoDecimals(t *testing.T) {
	for _, c := range []struct {
		dec  int
		vs   []float64
		want int
	}{
		{2, []float64{1}, 2}, {-1, []float64{1, 2}, 0}, {-1, []float64{1.5}, 1}, {-1, []float64{0.25}, 2}, {-1, []float64{1.0 / 3}, 3},
	} {
		if got := autoDecimals(c.dec, c.vs); got != c.want {
			t.Errorf("autoDecimals(%d, %v) = %d, want %d", c.dec, c.vs, got, c.want)
		}
	}
}

// newFixtureHarness runs the workbench on the fixtures, like `tun3s open`.
func newFixtureHarness(t *testing.T, w, h int, withStock bool) *harness {
	t.Helper()
	hs := newHarness(t, w, h)
	hs.s = NewShell(FromSession(openFixtures(t, withStock)))
	hs.s.Quit = func() { hs.quits++ }
	return hs
}

// TestGoldenSession snapshots the workbench on real (synthetic) files.
func TestGoldenSession(t *testing.T) {
	views := []struct {
		name, keys string
		stock      bool
	}{
		{"welcome", "", true},
		{"welcome-nostock", "", false},
		{"table", "/embedded<Enter>jjjjllll", true},
		{"table-labels", "/gear labels<Enter>", true},
		{"table-linked", "/linked<Enter>", true},
		{"scalar", "/u16 be<Enter>", true},
		{"read-only", "/non-mono<Enter>", true},
		{"flag", "/mask 0x80<Enter>", true},
		{"changed", "oo", true},
	}
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		for _, v := range views {
			name := fmt.Sprintf("%s-%dx%d", v.name, size[0], size[1])
			t.Run(name, func(t *testing.T) {
				got := newFixtureHarness(t, size[0], size[1], v.stock).press(v.keys).screen()
				golden(t, filepath.Join("..", "..", "..", "testdata", "golden", "workbench", name+".txt"), got)
			})
		}
	}
}

func golden(t *testing.T, path, got string) {
	t.Helper()
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing golden file (run make golden-update): %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("snapshot %s differs (run make golden-update if intended)\n--- got\n%s--- want\n%s", filepath.Base(path), got, want)
	}
}
