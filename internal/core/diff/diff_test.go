package diff

import (
	"errors"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/codec"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
)

var u8 = codec.Layout{SizeBits: 8}

// testDef is 16 bytes: a scalar at 0, two flags sharing byte 1, a 2×2 table
// at 4 with an embedded X axis at 8, and nothing mapped at 10–15.
func testDef() *def.Definition {
	d := def.New("Test")
	d.Add(&def.Scalar{Common: def.Common{ID: "s", Title: "Boost limit"}, Addr: 0, Layout: u8, Scale: def.NewScaling("X*10")})
	d.Add(&def.Flag{Common: def.Common{ID: "f1", Title: "Launch"}, Addr: 1, Layout: u8, Mask: 0x01})
	d.Add(&def.Flag{Common: def.Common{ID: "f2", Title: "Pops"}, Addr: 1, Layout: u8, Mask: 0x80})
	d.Add(&def.Table{
		Common: def.Common{ID: "t", Title: "Fuel map"},
		X:      def.Axis{Count: 2, Source: def.AxisEmbedded, Grid: def.Grid{Addr: 8, Rows: 1, Cols: 2, Layout: u8}, Scale: def.NewScaling("X*100")},
		Y:      def.Axis{Count: 2, Source: def.AxisLabels, Labels: []string{"a", "b"}},
		Data:   def.Grid{Addr: 4, Rows: 2, Cols: 2, Layout: u8},
		Scale:  def.NewScaling("X/2"),
	})
	return d
}

func base() []byte { return []byte{10, 0x01, 0, 0, 2, 4, 6, 8, 10, 20, 0, 0, 0, 0, 0, 0} }

func TestNoChanges(t *testing.T) {
	r, err := Images(testDef(), base(), base())
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Changes) != 0 || r.Bytes != 0 || len(r.Unmapped) != 0 || !r.Empty() {
		t.Fatalf("identical images: %+v", r)
	}
}

func TestSizeMismatch(t *testing.T) {
	if _, err := Images(testDef(), base(), base()[:8]); !errors.Is(err, ErrSize) {
		t.Fatalf("size mismatch: %v", err)
	}
}

func TestChanges(t *testing.T) {
	b := base()
	b[0] = 12          // scalar 100 → 120
	b[1] = 0x01 | 0x80 // f2 on; f1 unchanged
	b[5] = 9           // table (0,1): 2 → 4.5
	b[7] = 2           // table (1,1): 4 → 1
	b[12] = 0xff       // unmapped
	b[13] = 0xff
	b[15] = 1
	r, err := Images(testDef(), base(), b)
	if err != nil {
		t.Fatal(err)
	}
	if r.Bytes != 7 {
		t.Errorf("Bytes = %d", r.Bytes)
	}
	if len(r.Changes) != 3 {
		t.Fatalf("changes: %+v", r.Changes)
	}
	s := r.Changes[0]
	if s.ID != "s" || s.Kind != def.KindScalar || s.Old != 100 || s.New != 120 || s.MaxDelta != 20 || s.Cells != 1 || s.Total != 1 {
		t.Errorf("scalar: %+v", s)
	}
	f := r.Changes[1]
	if f.ID != "f2" || f.Kind != def.KindFlag || f.Old != 0 || f.New != 1 || f.Cells != 1 {
		t.Errorf("flag: %+v", f)
	}
	tb := r.Changes[2]
	if tb.ID != "t" || tb.Cells != 2 || tb.Total != 4 || tb.MaxDelta != 3 || tb.Axes {
		t.Errorf("table: %+v", tb)
	}
	want := []Cell{{Row: 0, Col: 1, Old: 2, New: 4.5}, {Row: 1, Col: 1, Old: 4, New: 1}}
	if len(tb.CellDiffs) != 2 || tb.CellDiffs[0] != want[0] || tb.CellDiffs[1] != want[1] {
		t.Errorf("cells: %+v", tb.CellDiffs)
	}
	if len(r.Unmapped) != 2 || r.Unmapped[0] != (def.Range{Start: 12, End: 14}) || r.Unmapped[1] != (def.Range{Start: 15, End: 16}) {
		t.Errorf("unmapped: %+v", r.Unmapped)
	}
	if r.Find("t") != &r.Changes[2] || r.Find("nope") != nil {
		t.Error("Find")
	}
	if r.Empty() {
		t.Error("not empty")
	}
}

func TestAxisOnlyChange(t *testing.T) {
	b := base()
	b[9] = 30
	r, err := Images(testDef(), base(), b)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Changes) != 1 || !r.Changes[0].Axes || r.Changes[0].Cells != 0 {
		t.Fatalf("axis change: %+v", r.Changes)
	}
}

func TestUnreadable(t *testing.T) {
	d := testDef()
	d.Add(&def.Scalar{Common: def.Common{ID: "bad", Title: "Past the end"}, Addr: 15, Layout: codec.Layout{SizeBits: 16}, Scale: def.NewScaling("X")})
	b := base()
	b[15] = 1
	r, err := Images(d, base(), b)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Changes) != 1 || r.Changes[0].ID != "bad" || r.Changes[0].Err == "" {
		t.Fatalf("unreadable: %+v", r.Changes)
	}
	if len(r.Unmapped) != 0 {
		t.Errorf("byte 15 is mapped: %+v", r.Unmapped)
	}
}

func TestSummary(t *testing.T) {
	b := base()
	b[0] = 12
	b[5] = 9
	r, _ := Images(testDef(), base(), b)
	if got := r.Summary(); got != "2 parameters, 2 bytes" {
		t.Errorf("Summary = %q", got)
	}
	b[12] = 1
	r, _ = Images(testDef(), base(), b)
	if got := r.Summary(); got != "2 parameters, 3 bytes (1 outside any parameter)" {
		t.Errorf("Summary = %q", got)
	}
	r, _ = Images(testDef(), base(), base())
	if got := r.Summary(); got != "no changes" {
		t.Errorf("Summary = %q", got)
	}
	one := testDef()
	b = base()
	b[0] = 12
	r, _ = Images(one, base(), b)
	if got := r.Summary(); got != "1 parameter, 1 byte" {
		t.Errorf("Summary = %q", got)
	}
}
