package image

import (
	"bytes"
	"errors"
	"fmt"
	"sort"

	"github.com/mmuhlariholdings/tun3s/internal/core/codec"
)

// Errors returned by patches and history.
var (
	ErrConflict = errors.New("the image no longer matches the patch")
	ErrNothing  = errors.New("nothing to undo or redo")
)

// Patch replaces Old with New at Addr (ADR-0005). Reverting it puts Old back.
type Patch struct {
	Addr     int64
	Old, New []byte
}

// PatchSet is the bytes one user action changed: one undo step.
type PatchSet struct {
	Label   string
	Source  string // who made the change: "" for the user, or e.g. "proposal 2026-12-15-1030/p1" (ADR-0024)
	Patches []Patch
}

// Empty reports whether the set changes nothing.
func (ps PatchSet) Empty() bool { return len(ps.Patches) == 0 }

// Bytes is the number of bytes the set changes.
func (ps PatchSet) Bytes() int {
	n := 0
	for _, p := range ps.Patches {
		n += len(p.New)
	}
	return n
}

// Apply writes the set's new bytes. It checks every patch first, so the
// image is either fully patched or untouched: a patch whose old bytes don't
// match is ErrConflict.
func (i *Image) Apply(ps PatchSet) error { return i.patch(ps, false) }

// Revert puts the set's old bytes back, after the same checks.
func (i *Image) Revert(ps PatchSet) error { return i.patch(ps, true) }

func (i *Image) patch(ps PatchSet, revert bool) error {
	for _, p := range ps.Patches {
		want := p.Old
		if revert {
			want = p.New
		}
		if p.Addr < 0 || p.Addr+int64(len(want)) > int64(len(i.b)) {
			return fmt.Errorf("%w: %d bytes at 0x%X", codec.ErrOutOfBounds, len(want), p.Addr)
		}
		if !bytes.Equal(i.b[p.Addr:p.Addr+int64(len(want))], want) {
			return fmt.Errorf("%w at 0x%X", ErrConflict, p.Addr)
		}
	}
	for k := range ps.Patches {
		p := ps.Patches[k]
		if revert {
			p = ps.Patches[len(ps.Patches)-1-k]
			copy(i.b[p.Addr:], p.Old)
		} else {
			copy(i.b[p.Addr:], p.New)
		}
	}
	return nil
}

// Tx collects element writes against an image without changing it. Reads
// see the writes made so far. Commit turns them into a PatchSet.
type Tx struct {
	img    *Image
	label  string
	over   map[int64]byte
	Source string // copied to the PatchSet
}

// Begin starts a transaction labelled for the undo history.
func (i *Image) Begin(label string) *Tx { return &Tx{img: i, label: label, over: map[int64]byte{}} }

// view is the element's bytes as the transaction sees them.
func (t *Tx) view(addr int64, l codec.Layout) ([]byte, error) {
	if err := l.Validate(); err != nil {
		return nil, err
	}
	n := int64(l.Bytes())
	if addr < 0 || addr+n > int64(len(t.img.b)) {
		return nil, fmt.Errorf("%w: %d bytes at 0x%X, image is 0x%X bytes", codec.ErrOutOfBounds, n, addr, len(t.img.b))
	}
	b := bytes.Clone(t.img.b[addr : addr+n])
	for k := range b {
		if v, ok := t.over[addr+int64(k)]; ok {
			b[k] = v
		}
	}
	return b, nil
}

// Read decodes the element at addr, including writes made in the transaction.
func (t *Tx) Read(addr int64, l codec.Layout) (float64, error) {
	b, err := t.view(addr, l)
	if err != nil {
		return 0, err
	}
	return codec.Read(b, 0, l)
}

// Write encodes raw into the element at addr.
func (t *Tx) Write(addr int64, l codec.Layout, raw float64) error {
	b, err := t.view(addr, l)
	if err != nil {
		return err
	}
	if err := codec.Write(b, 0, l, raw); err != nil {
		return err
	}
	for k, v := range b {
		t.over[addr+int64(k)] = v
	}
	return nil
}

// Commit returns the changed bytes as patches, one per run of contiguous
// changed bytes, in address order. Bytes written back to their original
// value are left out.
func (t *Tx) Commit() PatchSet {
	addrs := make([]int64, 0, len(t.over))
	for a, v := range t.over {
		if t.img.b[a] != v {
			addrs = append(addrs, a)
		}
	}
	sort.Slice(addrs, func(i, j int) bool { return addrs[i] < addrs[j] })
	ps := PatchSet{Label: t.label, Source: t.Source}
	for _, a := range addrs {
		if n := len(ps.Patches); n > 0 {
			last := &ps.Patches[n-1]
			if last.Addr+int64(len(last.New)) == a {
				last.Old = append(last.Old, t.img.b[a])
				last.New = append(last.New, t.over[a])
				continue
			}
		}
		ps.Patches = append(ps.Patches, Patch{Addr: a, Old: []byte{t.img.b[a]}, New: []byte{t.over[a]}})
	}
	return ps
}

// History is the undo and redo stacks of patch sets (ADR-0005).
type History struct{ undo, redo []PatchSet }

// Do applies a set and records it, clearing redo. An empty set is ignored.
func (h *History) Do(img *Image, ps PatchSet) error {
	if ps.Empty() {
		return nil
	}
	if err := img.Apply(ps); err != nil {
		return err
	}
	h.undo, h.redo = append(h.undo, ps), nil
	return nil
}

// Undo reverts the last set and returns it.
func (h *History) Undo(img *Image) (PatchSet, error) {
	if len(h.undo) == 0 {
		return PatchSet{}, ErrNothing
	}
	ps := h.undo[len(h.undo)-1]
	if err := img.Revert(ps); err != nil {
		return PatchSet{}, err
	}
	h.undo, h.redo = h.undo[:len(h.undo)-1], append(h.redo, ps)
	return ps, nil
}

// Redo re-applies the last undone set and returns it.
func (h *History) Redo(img *Image) (PatchSet, error) {
	if len(h.redo) == 0 {
		return PatchSet{}, ErrNothing
	}
	ps := h.redo[len(h.redo)-1]
	if err := img.Apply(ps); err != nil {
		return PatchSet{}, err
	}
	h.redo, h.undo = h.redo[:len(h.redo)-1], append(h.undo, ps)
	return ps, nil
}

// CanUndo and CanRedo report whether Undo and Redo have anything to do.
func (h *History) CanUndo() bool { return len(h.undo) > 0 }

// CanRedo reports whether Redo has anything to do.
func (h *History) CanRedo() bool { return len(h.redo) > 0 }

// Len is the number of undoable steps.
func (h *History) Len() int { return len(h.undo) }

// Clear forgets every step.
func (h *History) Clear() { h.undo, h.redo = nil, nil }
