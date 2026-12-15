package workbench

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/edit"
)

// backend is the open session the workbench edits. The demo and the log
// viewer have none, so they stay read-only.
type backend struct {
	s     *app.Session
	save  app.Saver
	dirty bool           // cached: Session.Dirty hashes the ROM
	ws    *app.Workspace // nil for tun3s open
}

// NewSessionShell builds a workbench that edits the session's ROM and saves
// it through save (fsx.AtomicWrite in the binary).
func NewSessionShell(s *app.Session, save app.Saver) *Shell {
	sh := NewShell(FromSession(s))
	sh.paths = sessionPaths{def: s.DefPath, rom: s.BinPath, stock: s.StockPath}
	if s.Image != nil {
		sh.be = &backend{s: s, save: save, dirty: s.Dirty()}
	}
	return sh
}

// editOps are the keys that open the value prompt.
const editOps = "=+-*%"

// prompt is the value prompt of an edit (=, +, -, *, %) or the
// interpolation direction (i).
type prompt struct {
	op  rune
	buf string
}

func opTitle(op rune) string {
	switch op {
	case '=':
		return "Set to"
	case '+':
		return "Add"
	case '-':
		return "Subtract"
	case '*':
		return "Multiply by"
	case '%':
		return "Change by %"
	default:
		return "Interpolate"
	}
}

// editTarget is the open parameter that edit keys apply to, with the
// selection: the table's, or the one value of a scalar or flag.
func (s *Shell) editTarget() (*tab, edit.Selection, bool) {
	t := s.activeTab()
	if t == nil || s.focus != focusMain || t.lv != nil || t.hx != nil || t.rv != nil || t.df != nil || t.pv != nil || t.pg != nil || t.lc != nil || t.mv != nil || t.ai != nil {
		return nil, edit.Selection{}, false
	}
	if t.ed != nil {
		return t, t.ed.selection(), true
	}
	return t, edit.Single(0, 0), true
}

// editKey handles the edit keys of an open table, scalar or flag. It
// reports whether it used the key.
func (s *Shell) editKey(ev *tcell.EventKey) bool {
	t, sel, ok := s.editTarget()
	if !ok || ev.Key() != tcell.KeyRune && ev.Key() != tcell.KeyEnter || t.cmp {
		return false
	}
	p := t.p
	if ev.Key() == tcell.KeyEnter {
		if p.Kind != KindFlag {
			return false
		}
		s.toggleFlag(p)
		return true
	}
	r := ev.Rune()
	switch {
	case r == 'y' && t.ed != nil:
		s.copySelection(t, sel)
		return true
	case !strings.ContainsRune(editOps+"[]iSpr", r):
		return false
	case p.Kind == KindFlag && r != 'r':
		if r == '=' {
			s.toggleFlag(p)
			return true
		}
		return false
	case t.ed == nil && strings.ContainsRune("iSp", r):
		return false
	}
	if !s.canEdit(t) {
		return true
	}
	switch r {
	case '=', '+', '-', '*', '%':
		s.prompt = prompt{op: r}
		s.input = inputPrompt
	case ']', '[':
		n := 1
		if r == '[' {
			n = -1
		}
		s.apply(p, sel, edit.Step(n, s.stepFor(p)), false)
	case 'i':
		switch {
		case sel.Rows() == 1 && sel.Cols() > 1:
			s.apply(p, sel, edit.Interpolate(edit.Cols), false)
		case sel.Cols() == 1 && sel.Rows() > 1:
			s.apply(p, sel, edit.Interpolate(edit.Rows), false)
		case sel.Len() == 1:
			s.toastInfo("Interpolate: select a range first (v, then move).")
		default:
			s.prompt = prompt{op: 'i'}
			s.input = inputPrompt
		}
	case 'S':
		s.apply(p, sel, edit.Smooth(), false)
	case 'p':
		if s.clip == nil {
			s.toastInfo("Nothing to paste: copy cells with y first.")
			return true
		}
		s.apply(p, sel, edit.Paste(s.clip), false)
	case 'r':
		s.revert(p, sel)
	}
	return true
}

// canEdit says why the open parameter can't be edited, if it can't.
func (s *Shell) canEdit(t *tab) bool {
	switch {
	case s.be == nil:
		s.toastWarn("This is read-only. Open a ROM with tun3s open to edit it.")
	case t.p.ReadOnly != "":
		s.toastWarn(t.p.Name + " is read-only: " + t.p.ReadOnly + ".")
	case t.ed != nil && t.ed.raw:
		s.toastWarn("Edits use engineering values: turn off Show raw values first.")
	default:
		return true
	}
	return false
}

func (s *Shell) defParam(p *Param) def.Parameter { return s.be.s.Def.Lookup(def.ID(p.ID)) }

// apply runs an edit and reports the result. A value outside the limits
// leaves the prompt open, so ! can be added to clamp.
func (s *Shell) apply(p *Param, sel edit.Selection, op edit.Op, force bool) bool {
	res, err := s.be.s.Edit(s.defParam(p), sel, op, force)
	if err != nil {
		s.toastWarn(editError(err))
		return false
	}
	s.afterEdit(res)
	return true
}

func (s *Shell) revert(p *Param, sel edit.Selection) {
	res, err := s.be.s.Revert(s.defParam(p), sel)
	if err != nil {
		s.toastWarn(editError(err))
		return
	}
	s.afterEdit(res)
}

func (s *Shell) toggleFlag(p *Param) {
	if !s.canEdit(&tab{p: p}) {
		return
	}
	f, ok := s.defParam(p).(*def.Flag)
	if !ok {
		return
	}
	res, err := s.be.s.SetFlag(f, !p.CurOn)
	if err != nil {
		s.toastWarn(editError(err))
		return
	}
	s.afterEdit(res)
}

func editError(err error) string {
	var lim *app.LimitError
	if errors.As(err, &lim) {
		return lim.Error() + "."
	}
	msg := err.Error()
	return strings.ToUpper(msg[:1]) + msg[1:] + "."
}

// afterEdit reports an edit and refreshes what it changed.
func (s *Shell) afterEdit(res app.EditResult) {
	s.refresh()
	s.toastInfo(res.Summary() + ".")
}

// refresh re-reads the parameters whose bytes changed, in place, so tabs
// and the list keep pointing at them.
func (s *Shell) refresh() {
	now := s.be.s.Image.Bytes()
	var changed []int64
	for i := range now {
		if i < len(s.ds.ROMBytes) && now[i] != s.ds.ROMBytes[i] {
			changed = append(changed, int64(i))
		}
	}
	copy(s.ds.ROMBytes, now) // the hex views share this slice
	touches := func(r [2]int64) bool {
		i := sort.Search(len(changed), func(i int) bool { return changed[i] >= r[0] })
		return i < len(changed) && changed[i] < r[1]
	}
	reread := func(p *Param) {
		locked := p.Locked
		*p = *fromParam(s.be.s, s.defParam(p))
		p.Locked = locked
	}
	done := map[string]bool{}
	for _, p := range s.ds.Params {
		if p.ID == "" {
			continue
		}
		for _, r := range p.Ranges {
			if touches(r) {
				reread(p)
				done[p.ID] = true
				break
			}
		}
	}
	// A table whose axis is another parameter shows that parameter's values.
	for _, p := range s.ds.Params {
		if t, ok := s.defParam(p).(*def.Table); ok && !done[p.ID] && (done[string(t.X.Link)] || done[string(t.Y.Link)]) {
			reread(p)
		}
	}
	s.be.dirty = s.be.s.Dirty()
	s.nav.refresh()
	sel := s.welcome.selected()
	s.welcome = newWelcome(s.ds)
	for i, p := range s.welcome.changes {
		if p == sel {
			s.welcome.sel = i
		}
	}
}

// undo and redo step through the edit history.
func (s *Shell) undo(redo bool) {
	if s.be == nil {
		s.toastWarn("This is read-only: there is nothing to undo.")
		return
	}
	verb, fn, can := "Undid", s.be.s.Undo, s.be.s.CanUndo()
	if redo {
		verb, fn, can = "Redid", s.be.s.Redo, s.be.s.CanRedo()
	}
	if !can {
		if redo {
			s.toastInfo("Nothing to redo.")
		} else {
			s.toastInfo("Nothing to undo.")
		}
		return
	}
	label, err := fn()
	if err != nil {
		s.toastWarn(editError(err))
		return
	}
	s.refresh()
	s.toastInfo(verb + " " + label + ".")
}

// promptKey edits the prompt. Enter applies; a value outside the limits
// keeps the prompt open so ! can be added.
func (s *Shell) promptKey(ev *tcell.EventKey) {
	t, sel, ok := s.editTarget()
	if !ok {
		s.input = inputNone
		return
	}
	pr := &s.prompt
	if pr.op == 'i' {
		s.input = inputNone
		if ev.Key() != tcell.KeyRune {
			return
		}
		dirs := map[rune]edit.Direction{'r': edit.Rows, 'c': edit.Cols, 'b': edit.Both}
		if d, ok := dirs[ev.Rune()]; ok {
			s.apply(t.p, sel, edit.Interpolate(d), false)
		}
		return
	}
	switch ev.Key() {
	case tcell.KeyEscape:
		s.input = inputNone
	case tcell.KeyEnter:
		op, force, err := parseEdit(pr.op, pr.buf)
		if err != nil {
			s.toastWarn(err.Error())
			return
		}
		if s.apply(t.p, sel, op, force) {
			s.input = inputNone
		}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if r := []rune(pr.buf); len(r) > 0 {
			pr.buf = string(r[:len(r)-1])
		}
	case tcell.KeyCtrlU:
		pr.buf = ""
	case tcell.KeyRune:
		if r := ev.Rune(); strings.ContainsRune("0123456789.,-+eE!", r) {
			pr.buf += string(r)
		}
	}
}

// parseEdit turns the prompt into an operation. A ! anywhere clamps values
// to the limits instead of refusing them; a decimal comma is accepted.
func parseEdit(op rune, buf string) (edit.Op, bool, error) {
	force := strings.Contains(buf, "!")
	num := strings.ReplaceAll(strings.ReplaceAll(buf, "!", ""), ",", ".")
	v, err := strconv.ParseFloat(strings.TrimSpace(num), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, false, fmt.Errorf("type a number: %q isn't one", strings.TrimSpace(buf))
	}
	switch op {
	case '+':
		return edit.Add(v), force, nil
	case '-':
		return edit.Add(-v), force, nil
	case '*':
		return edit.Multiply(v), force, nil
	case '%':
		return edit.Percent(v), force, nil
	default:
		return edit.Set(v), force, nil
	}
}

// drawPrompt draws the prompt at the bottom of the editor.
func (s *Shell) drawPrompt(screen tcell.Screen, area rect) {
	t, sel, ok := s.editTarget()
	if !ok {
		return
	}
	w := min(64, area.w-4)
	r := rect{area.x + (area.w-w)/2, area.y + area.h - 4, w, 3}
	panel(screen, r, true, colPopupBG)
	title := opTitle(s.prompt.op)
	if n := sel.Len(); n > 1 {
		title += fmt.Sprintf(" · %d cells", n)
	}
	panelTitle(screen, r.x+1, r.y, title, fgbg(colText, colPopupBG).Bold(true))
	y := r.y + 1
	if s.prompt.op == 'i' {
		x := r.x + 2
		for _, k := range [][2]string{{"r", "along rows"}, {"c", "along columns"}, {"b", "both"}, {"Esc", "cancel"}} {
			x = text(screen, x, y, k[0], fgbg(colAccent, colPopupBG).Bold(true))
			x = text(screen, x+1, y, k[1], fgbg(colText, colPopupBG)) + 3
		}
		return
	}
	x := text(screen, r.x+2, y, "› ", fgbg(colAccent, colPopupBG))
	end := text(screen, x, y, s.prompt.buf, fgbg(colText, colPopupBG))
	screen.SetContent(end, y, '▏', nil, fgbg(colAccent, colPopupBG))
	hint := "Enter apply · ! clamps · Esc"
	if p := t.p; p.Max > p.Min {
		hint = p.Format(p.Min) + " – " + p.Format(p.Max) + unitSuffix(p) + " · " + hint
	}
	if end+2+textWidth(hint) < r.x+r.w-2 {
		putStr(screen, r.x+r.w-2-textWidth(hint), y, textWidth(hint), hint, fgbg(colDim, colPopupBG), tview.AlignLeft)
	}
}

// copySelection copies the selected values, and puts them on the system
// clipboard as TSV where the terminal supports it.
func (s *Shell) copySelection(t *tab, sel edit.Selection) {
	s.clip = edit.Copy(t.p.Cur, sel)
	tsv := edit.FormatTSV(s.clip, t.p.Format)
	if s.screen != nil {
		s.screen.SetClipboard([]byte(tsv))
	}
	s.toastInfo(fmt.Sprintf("Copied %s. p pastes at the cursor.", cellCount(sel.Len())))
}

func cellCount(n int) string {
	if n == 1 {
		return "1 cell"
	}
	return fmt.Sprintf("%d cells", n)
}

// toggleLock locks or unlocks the target parameter: in workspace.yaml in a
// workspace (FR-ED-5), else for this session.
func (s *Shell) toggleLock() {
	p := s.target()
	switch {
	case s.be == nil:
		s.toastWarn("This is read-only: there is nothing to lock.")
		return
	case p == nil || p.ID == "":
		s.toastInfo("Select a parameter to lock.")
		return
	}
	p.Locked = !p.Locked
	if w := s.be.ws; w != nil {
		if err := w.SetLocked(s.be.s, def.ID(p.ID), p.Locked); err != nil {
			s.toastWarn("Locked for this session, but not saved in workspace.yaml: " + err.Error() + ".")
			return
		}
	} else {
		s.be.s.Lock(def.ID(p.ID), p.Locked)
	}
	if p.Locked {
		s.toastInfo(p.Name + " is locked: edits are refused until you unlock it.")
	} else {
		s.toastInfo(p.Name + " is unlocked.")
	}
}

// save makes a revision in a workspace; else it writes the ROM to its
// working copy (tune.bin → tune.working.bin).
func (s *Shell) save() {
	if s.be == nil {
		s.toastWarn("This is read-only: there is nothing to save.")
		return
	}
	if s.be.ws != nil {
		s.saveRevision()
		return
	}
	path := s.be.s.SavePath()
	if err := s.be.s.Save(s.be.save, path); err != nil {
		s.toastWarn("Not saved: " + err.Error() + ".")
		return
	}
	s.be.dirty = false
	s.quitArmed = false
	s.toastInfo("Saved to " + filepath.Base(path) + ".")
}

// quit quits, but asks first when there are unsaved changes.
func (s *Shell) quit() {
	if s.be != nil && s.be.dirty && !s.quitArmed {
		s.quitArmed = true
		s.toastWarn("You have unsaved changes. Ctrl+S saves them; press q again to quit without saving.")
		return
	}
	s.Quit()
}
