package values

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/codec"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/image"
)

var (
	u8    = codec.Layout{SizeBits: 8}
	s8    = codec.Layout{SizeBits: 8, Signed: true}
	u16le = codec.Layout{SizeBits: 16, LittleEndian: true}
	u16be = codec.Layout{SizeBits: 16}
)

type builder struct{ b []byte }

func (w *builder) put(addr int64, l codec.Layout, raw float64) {
	if err := codec.Write(w.b, addr, l, raw); err != nil {
		panic(err)
	}
}

func fixture() (*def.Definition, *image.Image) {
	w := &builder{b: make([]byte, 0x100)}
	d := def.New("test")

	w.put(0x00, u16le, 1234)
	d.Add(&def.Scalar{Common: def.Common{ID: "s", Title: "Scaled", Decimals: 1}, Addr: 0, Layout: u16le, Scale: def.NewScaling("X*0.1")})
	w.put(0x02, s8, -5)
	d.Add(&def.Scalar{Common: def.Common{ID: "neg", Title: "Negative"}, Addr: 2, Layout: s8, Scale: def.NewScaling("X")})
	d.Add(&def.Scalar{Common: def.Common{ID: "bad", Title: "Bad equation"}, Addr: 2, Layout: s8, Scale: def.NewScaling("foo(X)")})

	w.put(0x04, u8, 0x81)
	d.Add(&def.Flag{Common: def.Common{ID: "f1", Title: "Bit 0"}, Addr: 4, Layout: u8, Mask: 0x01})
	d.Add(&def.Flag{Common: def.Common{ID: "f2", Title: "Bit 1"}, Addr: 4, Layout: u8, Mask: 0x02})
	w.put(0x05, s8, -1)
	d.Add(&def.Flag{Common: def.Common{ID: "f3", Title: "Signed high bit"}, Addr: 5, Layout: s8, Mask: 0x80})

	// 2×3 table: data u16 BE row-major, x axis embedded (u8, X*10), y labels.
	for r := range 2 {
		for c := range 3 {
			w.put(0x10+int64(r*3+c)*2, u16be, float64(r*100+c))
		}
	}
	for c := range 3 {
		w.put(0x20+int64(c), u8, float64(c+1))
	}
	d.Add(&def.Table{
		Common: def.Common{ID: "t", Title: "Table", Decimals: 0},
		X:      def.Axis{Count: 3, Source: def.AxisEmbedded, Grid: def.Grid{Addr: 0x20, Rows: 1, Cols: 3, Layout: u8}, Scale: def.NewScaling("X*10"), Decimals: 0},
		Y:      def.Axis{Count: 2, Source: def.AxisLabels, Labels: []string{"low", "2.5"}},
		Data:   def.Grid{Addr: 0x10, Rows: 2, Cols: 3, Layout: u16be},
		Scale:  def.NewScaling("X/2"),
	})
	// A 1×3 breakpoint table and a table whose x axis links to it.
	for c := range 3 {
		w.put(0x30+int64(c), u8, float64(10*(c+1)))
	}
	d.Add(&def.Table{
		Common: def.Common{ID: "bp", Title: "Breakpoints", Decimals: 1},
		X:      def.Axis{Count: 3, Source: def.AxisIndex},
		Y:      def.Axis{Count: 1, Source: def.AxisIndex},
		Data:   def.Grid{Addr: 0x30, Rows: 1, Cols: 3, Layout: u8},
		Scale:  def.NewScaling("X/4"),
	})
	d.Add(&def.Table{
		Common: def.Common{ID: "lt", Title: "Linked"},
		X:      def.Axis{Count: 3, Source: def.AxisLinked, Link: "bp", Decimals: -1},
		Y:      def.Axis{Count: 1, Source: def.AxisLinked, Link: "s", Decimals: -1},
		Data:   def.Grid{Addr: 0x40, Rows: 1, Cols: 3, Layout: u8},
		Scale:  def.NewScaling("X"),
	})
	d.Add(&def.Table{
		Common: def.Common{ID: "broken", Title: "Broken"},
		X:      def.Axis{Count: 3, Source: def.AxisLinked, Link: "missing"},
		Y:      def.Axis{Count: 1, Source: def.AxisIndex},
		Data:   def.Grid{Addr: 0x40, Rows: 1, Cols: 3, Layout: u8},
		Scale:  def.NewScaling("X"),
	})
	return d, image.New(w.b)
}

func TestReadScalar(t *testing.T) {
	d, img := fixture()
	v, err := ReadScalar(img, d.Lookup("s").(*def.Scalar))
	if err != nil || v.Raw != 1234 || math.Abs(v.Value-123.4) > 1e-9 {
		t.Errorf("s = %+v, %v", v, err)
	}
	v, err = ReadScalar(img, d.Lookup("neg").(*def.Scalar))
	if err != nil || v.Raw != -5 || v.Value != -5 {
		t.Errorf("neg = %+v, %v", v, err)
	}
	if _, err := ReadScalar(img, d.Lookup("bad").(*def.Scalar)); !errors.Is(err, def.ErrScaling) || !strings.Contains(err.Error(), "Bad equation") {
		t.Errorf("bad = %v", err)
	}
	far := &def.Scalar{Common: def.Common{Title: "Far"}, Addr: 0x1000, Layout: u8, Scale: def.NewScaling("X")}
	if _, err := ReadScalar(img, far); !errors.Is(err, codec.ErrOutOfBounds) {
		t.Errorf("far = %v", err)
	}
}

func TestReadFlag(t *testing.T) {
	d, img := fixture()
	for id, want := range map[def.ID]bool{"f1": true, "f2": false, "f3": true} {
		f, err := ReadFlag(img, d.Lookup(id).(*def.Flag))
		if err != nil || f.Set != want {
			t.Errorf("%s = %+v, %v", id, f, err)
		}
	}
	far := &def.Flag{Common: def.Common{Title: "Far"}, Addr: 0x1000, Layout: u8, Mask: 1}
	if _, err := ReadFlag(img, far); err == nil {
		t.Error("far flag read")
	}
}

func TestReadTable(t *testing.T) {
	d, img := fixture()
	tv, err := ReadTable(d, img, d.Lookup("t").(*def.Table))
	if err != nil {
		t.Fatal(err)
	}
	if tv.Rows != 2 || tv.Cols != 3 {
		t.Fatalf("size %d×%d", tv.Rows, tv.Cols)
	}
	if tv.Raw[1][2] != 102 || tv.Values[1][2] != 51 || tv.Values[0][1] != 0.5 {
		t.Errorf("cells raw %v values %v", tv.Raw, tv.Values)
	}
	if strings.Join(tv.X.Labels, ",") != "10,20,30" || !tv.X.Numeric || tv.X.Values[2] != 30 || tv.X.Raw[2] != 3 {
		t.Errorf("x axis = %+v", tv.X)
	}
	if tv.Y.Labels[0] != "low" || tv.Y.Numeric || !math.IsNaN(tv.Y.Values[0]) || tv.Y.Values[1] != 2.5 {
		t.Errorf("y axis = %+v", tv.Y)
	}
}

func TestLinkedAxes(t *testing.T) {
	d, img := fixture()
	tv, err := ReadTable(d, img, d.Lookup("lt").(*def.Table))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(tv.X.Labels, ",") != "2.5,5.0,7.5" || tv.X.Values[1] != 5 {
		t.Errorf("linked x = %+v", tv.X)
	}
	if tv.Y.Labels[0] != "123.4" {
		t.Errorf("linked y = %+v", tv.Y)
	}
	// The axis's own precision wins over the linked parameter's.
	own := *d.Lookup("lt").(*def.Table)
	own.X.Decimals = 0
	if tv, _ := ReadTable(d, img, &own); strings.Join(tv.X.Labels, ",") != "2,5,8" {
		t.Errorf("own decimals: %v", tv.X.Labels)
	}
	bp, _ := ReadTable(d, img, d.Lookup("bp").(*def.Table))
	if strings.Join(bp.X.Labels, ",") != "0,1,2" || !bp.X.Numeric {
		t.Errorf("index axis = %+v", bp.X)
	}
	if _, err := ReadTable(d, img, d.Lookup("broken").(*def.Table)); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("broken link: %v", err)
	}
}

func TestReadTableErrors(t *testing.T) {
	d, img := fixture()
	cases := []*def.Table{
		{Common: def.Common{Title: "bad grid"}, Data: def.Grid{Rows: 0, Cols: 1, Layout: u8}, X: def.Axis{Count: 1}, Y: def.Axis{Count: 0}},
		{Common: def.Common{Title: "far"}, Data: def.Grid{Addr: 0x1000, Rows: 1, Cols: 1, Layout: u8}, X: def.Axis{Count: 1}, Y: def.Axis{Count: 1}, Scale: def.NewScaling("X")},
		{Common: def.Common{Title: "bad eq"}, Data: def.Grid{Rows: 1, Cols: 1, Layout: u8}, X: def.Axis{Count: 1}, Y: def.Axis{Count: 1}, Scale: def.NewScaling("nope(X)")},
		{Common: def.Common{Title: "axis count"}, Data: def.Grid{Rows: 1, Cols: 2, Layout: u8}, X: def.Axis{Count: 3}, Y: def.Axis{Count: 1}, Scale: def.NewScaling("X")},
		{Common: def.Common{Title: "bad axis grid"}, Data: def.Grid{Rows: 1, Cols: 1, Layout: u8}, X: def.Axis{Count: 1, Source: def.AxisEmbedded, Grid: def.Grid{Rows: 1, Cols: 1, Layout: codec.Layout{SizeBits: 3}}}, Y: def.Axis{Count: 1}, Scale: def.NewScaling("X")},
		{Common: def.Common{Title: "flag link"}, Data: def.Grid{Rows: 1, Cols: 1, Layout: u8}, X: def.Axis{Count: 1, Source: def.AxisLinked, Link: "f1"}, Y: def.Axis{Count: 1}, Scale: def.NewScaling("X")},
		{Common: def.Common{Title: "short link"}, Data: def.Grid{Rows: 1, Cols: 2, Layout: u8}, X: def.Axis{Count: 2, Source: def.AxisLinked, Link: "s"}, Y: def.Axis{Count: 1}, Scale: def.NewScaling("X")},
		{Common: def.Common{Title: "label count"}, Data: def.Grid{Rows: 1, Cols: 2, Layout: u8}, X: def.Axis{Count: 2, Source: def.AxisLabels, Labels: []string{"a"}}, Y: def.Axis{Count: 1}, Scale: def.NewScaling("X")},
	}
	for _, tbl := range cases {
		if _, err := ReadTable(d, img, tbl); err == nil {
			t.Errorf("%s: no error", tbl.Title)
		} else if !strings.Contains(err.Error(), tbl.Title) {
			t.Errorf("%s: error %q doesn't name the table", tbl.Title, err)
		}
	}
}

func TestFormat(t *testing.T) {
	cases := []struct {
		v    float64
		dec  int
		want string
	}{{1.25, 1, "1.2"}, {3, 0, "3"}, {1.0 / 3, -1, "0.3333333333333333"}, {2.5, -1, "2.5"}, {-0, 2, "0.00"}}
	for _, c := range cases {
		if got := Format(c.v, c.dec); got != c.want {
			t.Errorf("Format(%v, %d) = %q, want %q", c.v, c.dec, got, c.want)
		}
	}
}
