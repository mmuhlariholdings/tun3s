package image

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/codec"
)

var (
	u8    = codec.Layout{SizeBits: 8}
	u16le = codec.Layout{SizeBits: 16, LittleEndian: true}
)

func TestTx(t *testing.T) {
	img := New([]byte{1, 2, 3, 4, 5, 6})
	tx := img.Begin("set")
	if err := tx.Write(1, u16le, 0x0a0b); err != nil {
		t.Fatal(err)
	}
	// Reads go through the transaction; the image is untouched until Apply.
	if v, _ := tx.Read(1, u16le); v != 0x0a0b {
		t.Errorf("tx read = %#x", v)
	}
	if v, _ := img.Read(1, u16le); v != 0x0302 {
		t.Errorf("image changed before apply: %#x", v)
	}
	// Writing a byte back to its old value drops it from the patch.
	if err := tx.Write(5, u8, 6); err != nil {
		t.Fatal(err)
	}
	if err := tx.Write(4, u8, 9); err != nil {
		t.Fatal(err)
	}
	if err := tx.Write(9, u8, 1); !errors.Is(err, codec.ErrOutOfBounds) {
		t.Errorf("out of bounds write: %v", err)
	}
	if _, err := tx.Read(9, u8); !errors.Is(err, codec.ErrOutOfBounds) {
		t.Errorf("out of bounds read: %v", err)
	}
	ps := tx.Commit()
	want := []Patch{{Addr: 1, Old: []byte{2, 3}, New: []byte{0x0b, 0x0a}}, {Addr: 4, Old: []byte{5}, New: []byte{9}}}
	if ps.Label != "set" || len(ps.Patches) != len(want) {
		t.Fatalf("patch set = %+v", ps)
	}
	for i, p := range want {
		got := ps.Patches[i]
		if got.Addr != p.Addr || !bytes.Equal(got.Old, p.Old) || !bytes.Equal(got.New, p.New) {
			t.Errorf("patch %d = %+v, want %+v", i, got, p)
		}
	}
	if ps.Bytes() != 3 || ps.Empty() {
		t.Errorf("Bytes = %d", ps.Bytes())
	}
	if err := img.Apply(ps); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(img.Bytes(), []byte{1, 0x0b, 0x0a, 4, 9, 6}) {
		t.Errorf("after apply = %v", img.Bytes())
	}
	// Applying again conflicts: the old bytes no longer match.
	if err := img.Apply(ps); !errors.Is(err, ErrConflict) {
		t.Errorf("double apply: %v", err)
	}
	if err := img.Revert(ps); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(img.Bytes(), []byte{1, 2, 3, 4, 5, 6}) {
		t.Errorf("after revert = %v", img.Bytes())
	}
	if err := img.Revert(ps); !errors.Is(err, ErrConflict) {
		t.Errorf("double revert: %v", err)
	}
	if err := img.Apply(PatchSet{Patches: []Patch{{Addr: 5, Old: []byte{6, 0}, New: []byte{1, 1}}}}); !errors.Is(err, codec.ErrOutOfBounds) {
		t.Errorf("patch past the end: %v", err)
	}
	if !img.Begin("nothing").Commit().Empty() {
		t.Error("an empty transaction made patches")
	}
}

func TestHistory(t *testing.T) {
	img := New(make([]byte, 4))
	var h History
	if h.CanUndo() || h.CanRedo() {
		t.Fatal("new history can undo or redo")
	}
	if _, err := h.Undo(img); !errors.Is(err, ErrNothing) {
		t.Errorf("undo on empty history: %v", err)
	}
	if _, err := h.Redo(img); !errors.Is(err, ErrNothing) {
		t.Errorf("redo on empty history: %v", err)
	}
	set := func(addr int64, v float64) PatchSet {
		tx := img.Begin("set")
		if err := tx.Write(addr, u8, v); err != nil {
			t.Fatal(err)
		}
		return tx.Commit()
	}
	if err := h.Do(img, set(0, 7)); err != nil {
		t.Fatal(err)
	}
	if err := h.Do(img, PatchSet{}); err != nil || h.Len() != 1 {
		t.Errorf("an empty patch set made a step: %v, %d", err, h.Len())
	}
	if err := h.Do(img, set(1, 8)); err != nil {
		t.Fatal(err)
	}
	ps, err := h.Undo(img)
	if err != nil || ps.Patches[0].Addr != 1 || img.Bytes()[1] != 0 || !h.CanRedo() {
		t.Fatalf("undo: %+v %v %v", ps, err, img.Bytes())
	}
	if _, err := h.Redo(img); err != nil || img.Bytes()[1] != 8 {
		t.Fatalf("redo: %v %v", err, img.Bytes())
	}
	h.Undo(img) //nolint:errcheck // checked above
	// A new edit clears the redo stack.
	if err := h.Do(img, set(2, 9)); err != nil || h.CanRedo() {
		t.Errorf("redo kept after a new edit: %v", err)
	}
	// A patch that no longer matches is refused and the history is unchanged.
	if err := h.Do(img, PatchSet{Patches: []Patch{{Addr: 0, Old: []byte{1}, New: []byte{2}}}}); !errors.Is(err, ErrConflict) || h.Len() != 2 {
		t.Errorf("conflicting do: %v, len %d", err, h.Len())
	}
	h.Clear()
	if h.CanUndo() || h.Len() != 0 {
		t.Error("Clear kept steps")
	}
}

// TestUndoRedoSequences is the M3 acceptance property (SPEC §10): 1,000
// random sequences of edits, undos and redos, then undoing everything,
// return the image to its original SHA-256. Every intermediate state also
// matches a model of what undo and redo should give.
func TestUndoRedoSequences(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 5))
	orig := make([]byte, 256)
	for i := range orig {
		orig[i] = byte(rng.IntN(256))
	}
	origSHA := New(orig).SHA256()
	for seq := range 1000 {
		img := New(orig)
		var h History
		states := []string{origSHA} // model: states[0..pos] are undoable, the rest redoable
		pos := 0
		for range 1 + rng.IntN(40) {
			switch op := rng.IntN(10); {
			case op < 5: // edit a few elements
				tx := img.Begin("edit")
				for range 1 + rng.IntN(6) {
					l := u8
					if rng.IntN(2) == 0 {
						l = u16le
					}
					if err := tx.Write(int64(rng.IntN(255)), l, float64(rng.IntN(256))); err != nil {
						t.Fatal(err)
					}
				}
				ps := tx.Commit()
				if err := h.Do(img, ps); err != nil {
					t.Fatal(err)
				}
				if !ps.Empty() {
					states = append(states[:pos+1], img.SHA256())
					pos++
				}
			case op < 8:
				if _, err := h.Undo(img); err == nil {
					pos--
				}
			default:
				if _, err := h.Redo(img); err == nil {
					pos++
				}
			}
			if img.SHA256() != states[pos] {
				t.Fatalf("sequence %d: state differs from the model at step %d", seq, pos)
			}
		}
		for h.CanUndo() {
			if _, err := h.Undo(img); err != nil {
				t.Fatal(err)
			}
		}
		if img.SHA256() != origSHA {
			t.Fatalf("sequence %d: undoing everything gave %s, want %s", seq, img.SHA256(), origSHA)
		}
	}
}

func TestSourceSurvivesUndoAndRedo(t *testing.T) {
	img := New([]byte{1, 2, 3})
	tx := img.Begin("accept p1")
	tx.Source = "proposal x/p1"
	if err := tx.Write(1, u8, 9); err != nil {
		t.Fatal(err)
	}
	var h History
	if err := h.Do(img, tx.Commit()); err != nil {
		t.Fatal(err)
	}
	ps, err := h.Undo(img)
	if err != nil || ps.Source != "proposal x/p1" {
		t.Errorf("undo: %+v %v", ps, err)
	}
	if ps, err = h.Redo(img); err != nil || ps.Source != "proposal x/p1" {
		t.Errorf("redo: %+v %v", ps, err)
	}
}
