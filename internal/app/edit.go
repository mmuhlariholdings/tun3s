package app

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/mmuhlariholdings/tun3s/internal/core/codec"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/edit"
	"github.com/mmuhlariholdings/tun3s/internal/core/expr"
	"github.com/mmuhlariholdings/tun3s/internal/core/image"
)

// Errors returned by edits.
var (
	ErrReadOnly = errors.New("read-only")
	ErrLocked   = errors.New("locked")
	ErrOriginal = errors.New("won't overwrite an original file")
	ErrNoSaver  = errors.New("saving is not available in this build")
)

// LimitError is an edit that would take values outside the parameter's
// limits (FR-ED-2). Nothing was changed; repeat with force to clamp.
type LimitError struct {
	Param    string
	Count    int     // cells out of range
	Value    float64 // the first offending value
	Min, Max float64
}

func (e *LimitError) Error() string {
	cells := "a value"
	if e.Count > 1 {
		cells = fmt.Sprintf("%d values", e.Count)
	}
	return fmt.Sprintf("%s: %s outside %g – %g (first %g); confirm with ! to clamp", e.Param, cells, e.Min, e.Max, e.Value)
}

// Saver writes a file atomically; infra/fsx.AtomicWrite implements it.
type Saver func(path string, data []byte) error

// EditResult says what an edit did.
type EditResult struct {
	Label     string // for the undo history: "Boost target ×1.03"
	Cells     int    // cells or elements written
	Changed   int    // bytes that changed
	Quantised int    // cells whose stored value differs from the requested one
	Clamped   int    // cells clamped to the limits (with force)
}

// Summary is a one-line description: "Boost target ×1.03: 38 cells (4 quantised)".
func (r EditResult) Summary() string {
	s := fmt.Sprintf("%s: %s", r.Label, plural(r.Cells, "cell"))
	var notes []string
	if r.Quantised > 0 {
		notes = append(notes, fmt.Sprintf("%d quantised", r.Quantised))
	}
	if r.Clamped > 0 {
		notes = append(notes, fmt.Sprintf("%d clamped", r.Clamped))
	}
	if r.Changed == 0 {
		notes = append(notes, "no change")
	}
	if len(notes) > 0 {
		s += " (" + strings.Join(notes, ", ") + ")"
	}
	return s
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// Lock prevents or allows edits to a parameter (FR-ED-5). Locks last for
// the session; workspaces store them in M4.
func (s *Session) Lock(id def.ID, locked bool) {
	if s.locked == nil {
		s.locked = map[def.ID]bool{}
	}
	if locked {
		s.locked[id] = true
	} else {
		delete(s.locked, id)
	}
}

// Locked reports whether a parameter is locked.
func (s *Session) Locked(id def.ID) bool { return s.locked[id] }

// Dirty reports whether the ROM has changes that haven't been saved.
func (s *Session) Dirty() bool { return s.Image != nil && s.Image.SHA256() != s.savedSHA }

// CanUndo and CanRedo report whether there is an edit to undo or redo.
func (s *Session) CanUndo() bool { return s.history.CanUndo() }

// CanRedo reports whether there is an undone edit to redo.
func (s *Session) CanRedo() bool { return s.history.CanRedo() }

// Undo reverts the last edit and returns its label.
func (s *Session) Undo() (string, error) {
	ps, err := s.history.Undo(s.Image)
	return ps.Label, err
}

// Redo re-applies the last undone edit and returns its label.
func (s *Session) Redo() (string, error) {
	ps, err := s.history.Redo(s.Image)
	return ps.Label, err
}

func (s *Session) editable(p def.Parameter) error {
	if s.Image == nil {
		return ErrNoImage
	}
	c := p.Base()
	if s.locked[c.ID] {
		return fmt.Errorf("%s is %w: unlock it first", c.Title, ErrLocked)
	}
	return nil
}

// cellAddrs is where each cell of a scalar or table is stored, with the
// layout and scaling they share.
func cells(p def.Parameter) (rows, cols int, addr func(r, c int) int64, l codec.Layout, sc def.Scaling, b def.Bounds, ok bool) {
	switch p := p.(type) {
	case *def.Scalar:
		return 1, 1, func(int, int) int64 { return p.Addr }, p.Layout, p.Scale, p.Bounds, true
	case *def.Table:
		return p.Data.Rows, p.Data.Cols, p.Data.CellAddr, p.Data.Layout, p.Scale, p.Bounds, true
	}
	return 0, 0, nil, codec.Layout{}, def.Scaling{}, def.Bounds{}, false
}

// grid reads a scalar or table as a grid of values from an image.
func grid(img *image.Image, rows, cols int, addr func(r, c int) int64, l codec.Layout, sc def.Scaling) ([][]float64, error) {
	g := make([][]float64, rows)
	for r := range g {
		g[r] = make([]float64, cols)
		for c := range g[r] {
			raw, err := img.Read(addr(r, c), l)
			if err != nil {
				return nil, err
			}
			if g[r][c], err = sc.Forward(raw); err != nil {
				return nil, err
			}
		}
	}
	return g, nil
}

// Edit applies an operation to the selected cells of a scalar (1×1) or
// table, as one undo step. Values are converted back to raw values
// (ADR-0008); a value outside the parameter's limits is a *LimitError
// unless force is set, which clamps it. Nothing changes on error.
func (s *Session) Edit(p def.Parameter, sel edit.Selection, op edit.Op, force bool) (EditResult, error) {
	return s.edit(p, sel, op, force, "")
}

// edit is Edit, with the change's source recorded on its patch set.
func (s *Session) edit(p def.Parameter, sel edit.Selection, op edit.Op, force bool, source string) (EditResult, error) {
	if err := s.editable(p); err != nil {
		return EditResult{}, err
	}
	c := p.Base()
	rows, cols, addr, l, sc, bounds, ok := cells(p)
	if !ok {
		return EditResult{}, fmt.Errorf("%s: %w: use SetFlag for flags", c.Title, ErrReadOnly)
	}
	inv, err := s.inverter(c.ID, sc, l)
	if err != nil {
		return EditResult{}, fmt.Errorf("%s is %w: %w", c.Title, ErrReadOnly, err)
	}
	cur, err := grid(s.Image, rows, cols, addr, l, sc)
	if err != nil {
		return EditResult{}, fmt.Errorf("%s: %w", c.Title, err)
	}
	targets, err := op.Apply(cur, sel)
	if err != nil {
		return EditResult{}, fmt.Errorf("%s: %w", c.Title, err)
	}

	lo, hi := limits(inv, bounds)
	res := EditResult{Label: c.Title + " " + op.String(), Cells: len(targets)}
	var lim *LimitError
	for i, t := range targets {
		if t.Value >= lo && t.Value <= hi {
			continue
		}
		if !force {
			if lim == nil {
				lim = &LimitError{Param: c.Title, Value: t.Value, Min: lo, Max: hi}
			}
			lim.Count++
			continue
		}
		targets[i].Value = math.Max(lo, math.Min(hi, t.Value))
		res.Clamped++
	}
	if lim != nil {
		return EditResult{}, lim
	}

	tx := s.Image.Begin(res.Label)
	tx.Source = source
	for _, t := range targets {
		raw, stored, err := inv.Invert(t.Value)
		if err != nil {
			return EditResult{}, fmt.Errorf("%s: %w", c.Title, err)
		}
		a := addr(t.Row, t.Col)
		if err := tx.Write(a, l, raw); err != nil {
			return EditResult{}, fmt.Errorf("%s: %w", c.Title, err)
		}
		// Report what the element really holds now, which for floats
		// includes rounding to 32 bits.
		if back, err := tx.Read(a, l); err == nil {
			if v, err := sc.Forward(back); err == nil {
				stored = v
			}
		}
		if math.Abs(stored-t.Value) > 1e-9*math.Max(1, math.Abs(t.Value)) {
			res.Quantised++
		}
	}
	return s.commit(tx, res)
}

// inverter is the parameter's inverter, built once: for a non-linear 16-bit
// equation that is 65,536 evaluations.
func (s *Session) inverter(id def.ID, sc def.Scaling, l codec.Layout) (*expr.Inverter, error) {
	if inv, ok := s.inverters[id]; ok {
		return inv, nil
	}
	inv, err := sc.Inverter(l)
	if err != nil {
		return nil, err
	}
	if s.inverters == nil {
		s.inverters = map[def.ID]*expr.Inverter{}
	}
	s.inverters[id] = inv
	return inv, nil
}

func (s *Session) commit(tx *image.Tx, res EditResult) (EditResult, error) {
	ps := tx.Commit()
	if err := s.history.Do(s.Image, ps); err != nil {
		return EditResult{}, err
	}
	res.Changed = ps.Bytes()
	return res, nil
}

// limits is the definition's min/max, or else what the element can store.
func limits(inv *expr.Inverter, b def.Bounds) (lo, hi float64) {
	lo, hi = inv.Range()
	if b.Set {
		lo, hi = math.Max(lo, b.Min), math.Min(hi, b.Max)
	}
	return lo, hi
}

// SetFlag turns a flag's masked bits on or off, leaving the element's other
// bits alone.
func (s *Session) SetFlag(f *def.Flag, on bool) (EditResult, error) {
	if err := s.editable(f); err != nil {
		return EditResult{}, err
	}
	label := f.Title + " off"
	if on {
		label = f.Title + " on"
	}
	tx := s.Image.Begin(label)
	raw, err := tx.Read(f.Addr, f.Layout)
	if err != nil {
		return EditResult{}, fmt.Errorf("%s: %w", f.Title, err)
	}
	bits := toBits(raw, f.Layout)
	if on {
		bits |= f.Mask
	} else {
		bits &^= f.Mask
	}
	if err := tx.Write(f.Addr, f.Layout, fromBits(bits, f.Layout)); err != nil {
		return EditResult{}, fmt.Errorf("%s: %w", f.Title, err)
	}
	return s.commit(tx, EditResult{Label: label, Cells: 1})
}

// Revert puts the selected cells of a scalar or table, or a flag's masked
// bits, back to their bytes in the baseline: the stock ROM, or the ROM as
// opened when there is none.
func (s *Session) Revert(p def.Parameter, sel edit.Selection) (EditResult, error) {
	if err := s.editable(p); err != nil {
		return EditResult{}, err
	}
	base := s.Baseline()
	c := p.Base()
	label := c.Title + " revert to stock"
	if s.Stock == nil {
		label = c.Title + " revert to the ROM as opened"
	}
	tx := s.Image.Begin(label)
	if f, ok := p.(*def.Flag); ok {
		stock, err := base.Read(f.Addr, f.Layout)
		if err != nil {
			return EditResult{}, fmt.Errorf("%s: %w", c.Title, err)
		}
		cur, err := tx.Read(f.Addr, f.Layout)
		if err != nil {
			return EditResult{}, fmt.Errorf("%s: %w", c.Title, err)
		}
		bits := toBits(cur, f.Layout)&^f.Mask | toBits(stock, f.Layout)&f.Mask
		if err := tx.Write(f.Addr, f.Layout, fromBits(bits, f.Layout)); err != nil {
			return EditResult{}, err
		}
		return s.commit(tx, EditResult{Label: label, Cells: 1})
	}
	rows, cols, addr, l, _, _, ok := cells(p)
	if !ok {
		return EditResult{}, fmt.Errorf("%s: %w", c.Title, ErrReadOnly)
	}
	if sel.R0 < 0 || sel.C0 < 0 || sel.R1 >= rows || sel.C1 >= cols {
		return EditResult{}, fmt.Errorf("%s: %w: outside the %d×%d grid", c.Title, edit.ErrSelection, rows, cols)
	}
	for _, cell := range sel.Cells() {
		a := addr(cell.Row, cell.Col)
		raw, err := base.Read(a, l)
		if err != nil {
			return EditResult{}, fmt.Errorf("%s: %w", c.Title, err)
		}
		if err := tx.Write(a, l, raw); err != nil {
			return EditResult{}, fmt.Errorf("%s: %w", c.Title, err)
		}
	}
	return s.commit(tx, EditResult{Label: label, Cells: sel.Len()})
}

// toBits is an element's raw value as unsigned bits (two's complement for
// signed layouts).
func toBits(raw float64, l codec.Layout) uint64 {
	b := uint64(int64(raw))
	if l.SizeBits < 64 {
		b &= 1<<l.SizeBits - 1
	}
	return b
}

// fromBits is the raw value the layout decodes from bits.
func fromBits(b uint64, l codec.Layout) float64 {
	if l.Signed && b&(1<<(l.SizeBits-1)) != 0 {
		return float64(int64(b) - 1<<l.SizeBits)
	}
	return float64(b)
}

// SavePath is where Save writes by default: the ROM's name with
// ".working" before the extension, next to it (tune.bin → tune.working.bin).
func (s *Session) SavePath() string {
	ext := filepath.Ext(s.BinPath)
	return strings.TrimSuffix(s.BinPath, ext) + ".working" + ext
}

// Save writes the ROM to path through the saver (fsx.AtomicWrite). It
// refuses the definition, the ROM it was opened from and the stock ROM, so
// originals are never overwritten.
func (s *Session) Save(save Saver, path string) error {
	if s.Image == nil {
		return ErrNoImage
	}
	if save == nil {
		return ErrNoSaver
	}
	for _, orig := range []string{s.DefPath, s.BinPath, s.StockPath} {
		if orig != "" && samePath(orig, path) {
			return fmt.Errorf("%w: %s", ErrOriginal, path)
		}
	}
	if err := save(path, s.Image.Bytes()); err != nil {
		return err
	}
	s.savedSHA, s.SavedPath = s.Image.SHA256(), path
	return nil
}

// markSaved records that the ROM was written to path as it is now.
func (s *Session) markSaved(path string) {
	if s.Image != nil {
		s.savedSHA, s.SavedPath = s.Image.SHA256(), path
	}
}

func samePath(a, b string) bool {
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return aa == bb
}
