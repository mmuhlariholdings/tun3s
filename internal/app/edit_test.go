package app

import (
	"errors"
	"math"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/codec"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/edit"
	"github.com/mmuhlariholdings/tun3s/internal/core/expr"
)

func value(t *testing.T, s *Session, id def.ID) float64 {
	t.Helper()
	r, err := s.Read(s.Def.Lookup(id))
	if err != nil {
		t.Fatal(err)
	}
	return r.Scalar.Value
}

func TestEditScalar(t *testing.T) {
	s := open(t) // xdf:0x1 is u8 X*10 = 300
	p := s.Def.Lookup("xdf:0x1")
	res, err := s.Edit(p, edit.Single(0, 0), edit.Set(1234), false)
	if err != nil {
		t.Fatal(err)
	}
	// 1234 isn't a multiple of 10: stored as 1230.
	if value(t, s, "xdf:0x1") != 1230 || res.Quantised != 1 || res.Changed != 1 || !s.Dirty() || !s.CanUndo() {
		t.Errorf("result = %+v, value %v", res, value(t, s, "xdf:0x1"))
	}
	if got := res.Summary(); got != "Boost limit = 1234: 1 cell (1 quantised)" {
		t.Errorf("Summary = %q", got)
	}
	// Beyond what a u8 can hold: rejected, then clamped with force.
	var lim *LimitError
	if _, err := s.Edit(p, edit.Single(0, 0), edit.Set(3000), false); !errors.As(err, &lim) || lim.Max != 2550 || lim.Count != 1 {
		t.Fatalf("over the top: %v", err)
	}
	if !strings.Contains(lim.Error(), "confirm with !") {
		t.Errorf("limit message = %q", lim.Error())
	}
	if value(t, s, "xdf:0x1") != 1230 {
		t.Error("a rejected edit changed the value")
	}
	res, err = s.Edit(p, edit.Single(0, 0), edit.Set(3000), true)
	if err != nil || res.Clamped != 1 || value(t, s, "xdf:0x1") != 2550 {
		t.Errorf("forced: %+v, %v", res, err)
	}
	// Undo twice gets back to the original; redo re-applies.
	if label, err := s.Undo(); err != nil || label != "Boost limit = 3000" {
		t.Errorf("undo = %q, %v", label, err)
	}
	s.Undo() //nolint:errcheck // checked by the value below
	if value(t, s, "xdf:0x1") != 300 || s.Dirty() {
		t.Errorf("after undo: %v, dirty %v", value(t, s, "xdf:0x1"), s.Dirty())
	}
	if _, err := s.Redo(); err != nil || value(t, s, "xdf:0x1") != 1230 || !s.CanRedo() {
		t.Errorf("redo: %v", err)
	}
	// The same value again changes nothing.
	if res, err := s.Edit(p, edit.Single(0, 0), edit.Set(1230), false); err != nil || res.Changed != 0 || !strings.Contains(res.Summary(), "no change") {
		t.Errorf("no-op edit: %+v, %v", res, err)
	}
}

func TestEditBoundsAndRefusals(t *testing.T) {
	s := open(t)
	sc := s.Def.Lookup("xdf:0x1").(*def.Scalar)
	sc.Bounds = def.Bounds{Min: 100, Max: 500, Set: true}
	var lim *LimitError
	if _, err := s.Edit(sc, edit.Single(0, 0), edit.Set(600), false); !errors.As(err, &lim) || lim.Min != 100 || lim.Max != 500 {
		t.Errorf("definition bounds: %v", err)
	}
	if _, err := s.Edit(sc, edit.Single(0, 0), edit.Set(50), true); err != nil || value(t, s, "xdf:0x1") != 100 {
		t.Errorf("clamped to min: %v, %v", err, value(t, s, "xdf:0x1"))
	}
	// Read-only (non-monotonic), locked, flags and bad selections.
	if _, err := s.Edit(s.Def.Lookup("xdf:0x2"), edit.Single(0, 0), edit.Set(1), false); !errors.Is(err, ErrReadOnly) || !errors.Is(err, expr.ErrNotInvertible) {
		t.Errorf("non-monotonic: %v", err)
	}
	if _, err := s.Edit(s.Def.Lookup("xdf:0x3"), edit.Single(0, 0), edit.Set(1), false); !errors.Is(err, ErrReadOnly) {
		t.Errorf("flag through Edit: %v", err)
	}
	if _, err := s.Edit(sc, edit.Single(1, 0), edit.Set(1), false); !errors.Is(err, edit.ErrSelection) {
		t.Errorf("bad selection: %v", err)
	}
	s.Lock(sc.ID, true)
	if !s.Locked(sc.ID) {
		t.Fatal("not locked")
	}
	if _, err := s.Edit(sc, edit.Single(0, 0), edit.Set(200), false); !errors.Is(err, ErrLocked) {
		t.Errorf("locked: %v", err)
	}
	if _, err := s.SetFlag(s.Def.Lookup("xdf:0x3").(*def.Flag), false); err != nil {
		t.Errorf("another parameter is still editable: %v", err)
	}
	s.Lock(sc.ID, false)
	if s.Locked(sc.ID) {
		t.Error("still locked")
	}
	noBin, _ := Open(loaders(testDef(), nil), "test.xdf", "")
	if _, err := noBin.Edit(noBin.Def.Lookup("xdf:0x1"), edit.Single(0, 0), edit.Set(1), false); !errors.Is(err, ErrNoImage) {
		t.Errorf("no image: %v", err)
	}
	if _, err := noBin.Undo(); err == nil {
		t.Error("undo without edits")
	}
}

func TestEditTableAndRevert(t *testing.T) {
	s := open(t) // xdf:0x4 is a 1×2 u8 table, X, at 4: [5 6]
	tb := s.Def.Lookup("xdf:0x4").(*def.Table)
	res, err := s.Edit(tb, edit.All(1, 2), edit.Multiply(2), false)
	if err != nil || res.Cells != 2 || res.Changed != 2 {
		t.Fatalf("multiply: %+v, %v", res, err)
	}
	r, _ := s.Read(tb)
	if r.Table.Values[0][0] != 10 || r.Table.Values[0][1] != 12 {
		t.Errorf("after ×2: %v", r.Table.Values)
	}
	// Without a stock ROM, revert goes back to the ROM as opened.
	if res, err := s.Revert(tb, edit.Single(0, 0)); err != nil || res.Changed != 1 || !strings.Contains(res.Label, "as opened") {
		t.Errorf("revert without stock: %+v, %v", res, err)
	}
	if r, _ := s.Read(tb); r.Table.Values[0][0] != 5 {
		t.Errorf("revert without stock should restore 5, got %v", r.Table.Values[0][0])
	}
	if base, _ := s.ReadBaseline(tb); base.Table.Values[0][1] != 6 {
		t.Errorf("the baseline should be the ROM as opened: %v", base.Table.Values)
	}
	if _, err := s.Edit(tb, edit.Single(0, 0), edit.Multiply(2), false); err != nil {
		t.Fatal(err)
	}
	stock := []byte{30, 140, 0, 0, 5, 6, 0, 0}
	if err := s.OpenStock(Loaders{Bin: func(string) ([]byte, error) { return stock, nil }}, "stock.bin"); err != nil {
		t.Fatal(err)
	}
	if res, err := s.Revert(tb, edit.Single(0, 1)); err != nil || res.Changed != 1 {
		t.Errorf("revert: %+v, %v", res, err)
	}
	r, _ = s.Read(tb)
	if r.Table.Values[0][0] != 10 || r.Table.Values[0][1] != 6 {
		t.Errorf("after revert: %v", r.Table.Values)
	}
	if _, err := s.Revert(tb, edit.Single(1, 0)); !errors.Is(err, edit.ErrSelection) {
		t.Errorf("revert outside: %v", err)
	}
	// Reverting a flag restores only its bits: the stock byte at 2 is 0.
	f := s.Def.Lookup("xdf:0x3").(*def.Flag)
	if res, err := s.Revert(f, edit.Single(0, 0)); err != nil || res.Changed != 1 {
		t.Errorf("revert flag: %+v, %v", res, err)
	}
	if r, _ := s.Read(f); r.Flag.Set {
		t.Error("flag still set after revert")
	}
}

func TestSetFlag(t *testing.T) {
	// A signed 8-bit element with other bits set: only the mask changes.
	d := def.New("Flags")
	s8 := codec.Layout{SizeBits: 8, Signed: true}
	d.Add(&def.Flag{Common: def.Common{ID: "xdf:0x1", Title: "Top bit"}, Addr: 0, Layout: s8, Mask: 0x80})
	d.Add(&def.Flag{Common: def.Common{ID: "xdf:0x2", Title: "Low bit"}, Addr: 0, Layout: s8, Mask: 0x01})
	s, err := Open(loaders(d, []byte{0x02}), "f.xdf", "f.bin")
	if err != nil {
		t.Fatal(err)
	}
	top, low := d.Lookup("xdf:0x1").(*def.Flag), d.Lookup("xdf:0x2").(*def.Flag)
	if res, err := s.SetFlag(top, true); err != nil || res.Label != "Top bit on" {
		t.Fatalf("set top: %+v, %v", res, err)
	}
	if _, err := s.SetFlag(low, true); err != nil {
		t.Fatal(err)
	}
	if b := s.Image.Bytes()[0]; b != 0x83 {
		t.Errorf("byte = %#x, want 0x83", b)
	}
	if res, err := s.SetFlag(top, false); err != nil || res.Label != "Top bit off" || s.Image.Bytes()[0] != 0x03 {
		t.Errorf("clear top: %+v, %v, %#x", res, err, s.Image.Bytes()[0])
	}
	s.Lock(top.ID, true)
	if _, err := s.SetFlag(top, true); !errors.Is(err, ErrLocked) {
		t.Errorf("locked flag: %v", err)
	}
}

func TestSave(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "tune.bin")
	s, err := Open(loaders(testDef(), []byte{30, 140, 1, 0, 5, 6, 0, 0}), filepath.Join(dir, "car.xdf"), bin)
	if err != nil {
		t.Fatal(err)
	}
	if s.SavePath() != filepath.Join(dir, "tune.working.bin") {
		t.Errorf("SavePath = %q", s.SavePath())
	}
	var wrote string
	var data []byte
	save := func(p string, b []byte) error { wrote, data = p, b; return nil }
	for _, orig := range []string{bin, filepath.Join(dir, "car.xdf"), filepath.Join(dir, ".", "tune.bin")} {
		if err := s.Save(save, orig); !errors.Is(err, ErrOriginal) {
			t.Errorf("save over %s: %v", orig, err)
		}
	}
	if err := s.Save(nil, s.SavePath()); !errors.Is(err, ErrNoSaver) {
		t.Errorf("no saver: %v", err)
	}
	if _, err := s.Edit(s.Def.Lookup("xdf:0x1"), edit.Single(0, 0), edit.Add(10), false); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(save, s.SavePath()); err != nil || wrote != s.SavePath() || data[0] != 31 || s.Dirty() || s.SavedPath != wrote {
		t.Errorf("save: %v, %q, %v, dirty %v", err, wrote, data, s.Dirty())
	}
	if err := s.Save(func(string, []byte) error { return errors.New("disk full") }, s.SavePath()); err == nil {
		t.Error("a failed write reported success")
	}
	noBin, _ := Open(loaders(testDef(), nil), "test.xdf", "")
	if err := noBin.Save(save, "x.bin"); !errors.Is(err, ErrNoImage) {
		t.Errorf("save without image: %v", err)
	}
}

// TestEditRoundTrip is the M3 acceptance property (SPEC §10): for random
// edits, the raw value written decodes back to the value displayed, and
// that value converts back to the same raw value.
func TestEditRoundTrip(t *testing.T) {
	type layoutCase struct {
		l  codec.Layout
		eq string
	}
	cases := []layoutCase{
		{codec.Layout{SizeBits: 8}, "X"},
		{codec.Layout{SizeBits: 8, Signed: true}, "X*0.5-10"},
		{codec.Layout{SizeBits: 16}, "X*0.1"},
		{codec.Layout{SizeBits: 16, LittleEndian: true}, "(X-32768)/327.68"},
		{codec.Layout{SizeBits: 16, Signed: true, LittleEndian: true}, "X/2.55"},
		{codec.Layout{SizeBits: 16}, "sqrt(X)"},
		{codec.Layout{SizeBits: 32, LittleEndian: true}, "X*0.001"},
		{codec.Layout{SizeBits: 32, Float: true, LittleEndian: true}, "X*2"},
	}
	rng := rand.New(rand.NewPCG(7, 11))
	ops := func(lo, hi float64) edit.Op {
		v := lo + rng.Float64()*(hi-lo)
		switch rng.IntN(7) {
		case 0:
			return edit.Set(v)
		case 1:
			return edit.Add((rng.Float64() - 0.5) * (hi - lo) / 10)
		case 2:
			return edit.Multiply(0.8 + rng.Float64()*0.4)
		case 3:
			return edit.Percent(rng.Float64()*20 - 10)
		case 4:
			return edit.Interpolate(edit.Both)
		case 5:
			return edit.Smooth()
		default:
			return edit.Step(rng.IntN(5)-2, (hi-lo)/100)
		}
	}
	for _, c := range cases {
		d := def.New("Round trip")
		tb := &def.Table{
			Common: def.Common{ID: "xdf:0x1", Title: "T"},
			X:      def.Axis{Count: 4, Source: def.AxisIndex}, Y: def.Axis{Count: 4, Source: def.AxisIndex},
			Data:  def.Grid{Addr: 0, Rows: 4, Cols: 4, Layout: c.l},
			Scale: def.NewScaling(c.eq),
		}
		d.Add(tb)
		size := 16 * c.l.Bytes()
		s, err := Open(loaders(d, make([]byte, size)), "t.xdf", "t.bin")
		if err != nil {
			t.Fatal(err)
		}
		inv, err := tb.Scale.Inverter(c.l)
		if err != nil {
			t.Fatal(err)
		}
		lo, hi := inv.Range()
		if c.l.Float {
			lo, hi = -1000, 1000 // keep floats to sane values
		}
		for range 200 {
			sel := edit.Rect(rng.IntN(4), rng.IntN(4), rng.IntN(4), rng.IntN(4))
			if _, err := s.Edit(tb, sel, ops(lo, hi), true); err != nil && !errors.Is(err, edit.ErrSelection) {
				t.Fatalf("%v %s: %v", c.l, c.eq, err)
			}
			r, err := s.Read(tb)
			if err != nil {
				t.Fatal(err)
			}
			for row := range 4 {
				for col := range 4 {
					raw, shown := r.Table.Raw[row][col], r.Table.Values[row][col]
					back, err := tb.Scale.Forward(raw)
					if err != nil || back != shown {
						t.Fatalf("%v %s: raw %v decodes to %v, shown %v", c.l, c.eq, raw, back, shown)
					}
					again, _, err := inv.Invert(shown)
					if err != nil || (again != raw && !(c.l.Float && math.Abs(again-raw) <= 1e-6*math.Abs(raw))) {
						t.Fatalf("%v %s: shown %v inverts to raw %v, stored %v (%v)", c.l, c.eq, shown, again, raw, err)
					}
				}
			}
		}
	}
}
