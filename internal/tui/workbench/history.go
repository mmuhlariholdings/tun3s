package workbench

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/diff"
	"github.com/mmuhlariholdings/tun3s/internal/core/edit"
)

// Workspace features (M4): revisions (Ctrl+S), history and diffs
// (Space f r), export (Space f e) and switching workspaces (:ws).

// NewWorkspaceShell builds a workbench on a workspace's session: saving
// makes a revision, and history, export and locks are kept in the workspace.
func NewWorkspaceShell(w *app.Workspace, s *app.Session, save app.Saver) *Shell {
	sh := NewSessionShell(s, save)
	if sh.be == nil {
		return sh
	}
	sh.be.ws = w
	sh.ds.Vehicle = w.Title()
	sh.ds.Checksum = w.Checksum().String()
	sh.addWorkspaceLogs()
	sh.updateRevision()
	return sh
}

// addWorkspaceLogs lists the workspace's imported logs under Logs, so they
// open like any other log. A log that can't be read is left out.
func (s *Shell) addWorkspaceLogs() {
	w := s.workspace()
	if w == nil {
		return
	}
	for _, name := range w.Logs() {
		if s.ds.logNamed(name) != nil {
			continue
		}
		l, err := w.OpenLog(name)
		if err != nil || l.Frame == nil {
			continue
		}
		s.ds.Params = append(s.ds.Params, &Param{
			Name: name, Category: "Logs", Kind: KindLog, Log: l.Frame,
			Desc: "Imported datalog. tun3s only reads the file; it never changes it.",
		})
	}
	s.nav.refresh()
}

const needWorkspace = " needs a workspace: run tun3s init NAME and import your files."

func (s *Shell) workspace() *app.Workspace {
	if s.be == nil {
		return nil
	}
	return s.be.ws
}

// updateRevision shows the latest revision in the top bar.
func (s *Shell) updateRevision() {
	if head, err := s.be.ws.Head(); err == nil {
		s.ds.Revision = head.Short() + " " + head.Message
	}
}

// lineKey edits a one-line input. It reports Enter or Esc. While fresh,
// the text is a suggestion: typing replaces it, Backspace edits it.
func lineKey(ev *tcell.EventKey, buf *string, fresh *bool) (enter, cancel bool) {
	if ev.Key() == tcell.KeyRune && *fresh {
		*buf = ""
	}
	*fresh = false
	switch ev.Key() {
	case tcell.KeyEnter:
		return true, false
	case tcell.KeyEscape:
		return false, true
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if r := []rune(*buf); len(r) > 0 {
			*buf = string(r[:len(r)-1])
		}
	case tcell.KeyCtrlU:
		*buf = ""
	case tcell.KeyRune:
		*buf += string(ev.Rune())
	}
	return false, false
}

// --- saving a revision ---------------------------------------------------------

// saveRevision opens the message prompt, filled in with the generated
// message (FR-ED-3).
func (s *Shell) saveRevision() {
	ch, err := s.be.ws.Pending(s.be.s)
	switch {
	case err != nil:
		s.toastWarn("Not saved: " + err.Error() + ".")
		return
	case ch.Empty() && !s.be.ws.ConfigChanged():
		s.toastInfo("Nothing to save: no changes since the last revision.")
		return
	}
	s.line, s.lineFresh = app.DefaultMessage(ch), true
	s.pending = ch
	s.input = inputMessage
}

func (s *Shell) messageKey(ev *tcell.EventKey) {
	enter, cancel := lineKey(ev, &s.line, &s.lineFresh)
	switch {
	case cancel:
		s.input = inputNone
	case enter:
		if strings.TrimSpace(s.line) == "" {
			s.toastWarn("Type a message, or Esc to cancel.")
			return
		}
		s.input = inputNone
		rev, _, err := s.be.ws.SaveRevision(s.be.s, s.line)
		if err != nil {
			s.toastWarn("Not saved: " + err.Error() + ".")
			return
		}
		s.be.dirty = false
		s.quitArmed = false
		s.updateRevision()
		s.reloadRevisions()
		s.toastInfo("Saved revision " + rev.Short() + ": " + rev.Message + ".")
	}
}

func (s *Shell) drawMessage(screen tcell.Screen, area rect) {
	lines := []string{s.pending.Summary()}
	for _, c := range s.pending.Changes {
		lines = append(lines, "  "+c.Title+": "+app.DescribeChange(s.be.s.Def, c))
	}
	r := s.dialog(screen, area, "Save a revision", len(lines)+4)
	x := text(screen, r.x+2, r.y+1, "› ", fgbg(colAccent, colPopupBG))
	end := text(screen, x, r.y+1, s.line, fgbg(colText, colPopupBG))
	screen.SetContent(end, r.y+1, '▏', nil, fgbg(colAccent, colPopupBG))
	for i, l := range lines {
		if r.y+3+i >= r.y+r.h-1 {
			break
		}
		putStr(screen, r.x+2, r.y+3+i, r.w-4, l, fgbg(colDim, colPopupBG), tview.AlignLeft)
	}
}

// dialog draws a centred popup and returns its rectangle.
func (s *Shell) dialog(screen tcell.Screen, area rect, title string, h int) rect {
	w := min(76, area.w-4)
	h = min(h, area.h-2)
	r := rect{area.x + (area.w-w)/2, area.y + (area.h-h)/2, w, h}
	panel(screen, r, true, colPopupBG)
	panelTitle(screen, r.x+1, r.y, title, fgbg(colText, colPopupBG).Bold(true))
	return r
}

// --- revision history ---------------------------------------------------------

// revView lists the workspace's revisions, newest first. v marks one; Enter
// diffs the marked revision with the selected one, or the selected one
// with the revision before it.
type revView struct {
	revs   []app.Revision
	sel    int
	mark   int // index into revs, or -1
	off    int
	listAt rect
}

func (s *Shell) openRevisions() {
	if s.workspace() == nil {
		s.toastWarn("Revision history" + needWorkspace)
		return
	}
	s.focus = focusMain
	for i, t := range s.tabs {
		if t.rv != nil {
			s.active = i
			s.reloadRevisions()
			return
		}
	}
	t := &tab{p: &Param{Name: "Revisions", Category: "Workspace", Kind: kindHistory}, rv: &revView{mark: -1}}
	s.tabs = append(s.tabs, t)
	s.active = len(s.tabs) - 1
	s.reloadRevisions()
}

// reloadRevisions re-reads the open history tab, if there is one.
func (s *Shell) reloadRevisions() {
	for _, t := range s.tabs {
		if t.rv == nil {
			continue
		}
		revs, err := s.be.ws.Revisions()
		if err != nil {
			s.toastWarn("Can't read the history: " + err.Error() + ".")
			return
		}
		if len(revs) != len(t.rv.revs) {
			t.rv.sel, t.rv.mark = 0, -1
		}
		t.rv.revs = revs
	}
}

func (s *Shell) revKey(v *revView, ev *tcell.EventKey) bool {
	n := len(v.revs)
	switch {
	case ev.Key() == tcell.KeyDown, ev.Key() == tcell.KeyRune && ev.Rune() == 'j':
		v.sel = min(n-1, v.sel+1)
	case ev.Key() == tcell.KeyUp, ev.Key() == tcell.KeyRune && ev.Rune() == 'k':
		v.sel = max(0, v.sel-1)
	case ev.Key() == tcell.KeyHome, ev.Key() == tcell.KeyRune && ev.Rune() == 'g':
		v.sel = 0
	case ev.Key() == tcell.KeyEnd, ev.Key() == tcell.KeyRune && ev.Rune() == 'G':
		v.sel = n - 1
	case ev.Key() == tcell.KeyRune && ev.Rune() == 'v':
		if v.mark == v.sel {
			v.mark = -1
			s.toastInfo("Mark cleared.")
		} else {
			v.mark = v.sel
			s.toastInfo("Marked " + v.revs[v.sel].Short() + ". Move to another revision and press Enter to compare.")
		}
	case ev.Key() == tcell.KeyRune && ev.Rune() == 's':
		s.compare(app.RevStock, v.revs[v.sel].ID, "stock", v.revs[v.sel].Short())
	case ev.Key() == tcell.KeyEnter:
		if n == 0 {
			return true
		}
		cur := v.revs[v.sel]
		if v.mark >= 0 && v.mark != v.sel {
			older, newer := v.revs[max(v.mark, v.sel)], v.revs[min(v.mark, v.sel)]
			s.compare(older.ID, newer.ID, older.Short(), newer.Short())
			return true
		}
		if v.sel+1 < n {
			s.compare(v.revs[v.sel+1].ID, cur.ID, v.revs[v.sel+1].Short(), cur.Short())
		} else {
			s.toastInfo(cur.Short() + " is the first revision: there is nothing before it.")
		}
	default:
		return false
	}
	return true
}

func (s *Shell) drawRevisions(screen tcell.Screen, r rect, v *revView) {
	if len(v.revs) == 0 {
		putStr(screen, r.x, r.y, r.w, "No revisions yet.", fg(colDim), tview.AlignLeft)
		return
	}
	head := fmt.Sprintf("%d revisions, newest first", len(v.revs))
	if v.mark >= 0 && v.mark < len(v.revs) {
		head += " · ◆ " + v.revs[v.mark].Short() + " marked: Enter compares it with the selected one"
	}
	putStr(screen, r.x, r.y, r.w, head, fg(colDim), tview.AlignLeft)
	list := rect{r.x, r.y + 2, r.w, r.h - 2}
	v.listAt = list
	v.sel = clamp(v.sel, 0, len(v.revs)-1)
	if v.sel < v.off {
		v.off = v.sel
	}
	if v.sel >= v.off+list.h {
		v.off = v.sel - list.h + 1
	}
	for i := 0; i < list.h && v.off+i < len(v.revs); i++ {
		idx := v.off + i
		rv := v.revs[idx]
		y := list.y + i
		bg := colBG
		if idx == v.sel {
			bg = colSelectBG
		}
		putStr(screen, list.x, y, list.w, "", fgbg(colText, bg), tview.AlignLeft)
		marker := "  "
		if idx == v.mark {
			marker = "◆ "
		}
		x := text(screen, list.x, y, marker, fgbg(colAccent, bg))
		x = text(screen, x, y, rv.Short(), fgbg(colInfo, bg)) + 2
		switch {
		case strings.Contains(rv.Body, "AI-proposed:"):
			x = text(screen, x, y, string(glyphAccepted)+" AI", fgbg(colAI, bg).Bold(true)) + 2
		case strings.Contains(rv.Body, "Proposed-by-rules:"):
			x = text(screen, x, y, string(glyphAccepted)+" rules", fgbg(colAI, bg).Bold(true)) + 2
		}
		x = text(screen, x, y, rv.Time.Local().Format("2006-01-02 15:04"), fgbg(colDim, bg)) + 2
		msg := rv.Message
		if len(rv.Tags) > 0 {
			msg += "  [" + strings.Join(rv.Tags, ", ") + "]"
		}
		st := fgbg(colText, bg)
		if idx == v.sel {
			st = st.Bold(true)
		}
		putStr(screen, x, y, list.x+list.w-x, msg, st, tview.AlignLeft)
	}
}

// --- diff view --------------------------------------------------------------

// diffView lists what changed between two ROMs. Enter on a table opens its
// cell diff.
type diffView struct {
	a, b       string // revisions, as given to Workspace.Image
	labelA     string
	labelB     string
	res        diff.Result
	romA, romB []byte
	sel, off   int
	marks      map[def.ID]map[edit.Cell]app.AIMark // B's cells from proposals
}

// compare opens a diff tab between two revisions.
func (s *Shell) compare(a, b, labelA, labelB string) {
	w := s.be.ws
	romA, err := w.Image(a)
	if err == nil {
		var romB []byte
		if romB, err = w.Image(b); err == nil {
			var res diff.Result
			if res, err = diff.Images(s.be.s.Def, romA, romB); err == nil {
				v := &diffView{a: a, b: b, labelA: labelA, labelB: labelB, res: res, romA: romA, romB: romB}
				v.marks, _ = w.Provenance(s.be.s, romB)
				s.tabs = append(s.tabs, &tab{p: &Param{Name: labelA + " → " + labelB, Category: "Diff", Kind: kindHistory}, df: v, from: s.activeTab()})
				s.active, s.focus = len(s.tabs)-1, focusMain
				return
			}
		}
	}
	if errors.Is(err, app.ErrUnknownRev) {
		s.toastInfo("Nothing to compare: that revision has no ROM yet.")
		return
	}
	s.toastWarn("Can't compare: " + err.Error() + ".")
}

func (s *Shell) diffKey(v *diffView, ev *tcell.EventKey) bool {
	n := len(v.res.Changes)
	switch {
	case ev.Key() == tcell.KeyDown, ev.Key() == tcell.KeyRune && ev.Rune() == 'j':
		v.sel = min(max(0, n-1), v.sel+1)
	case ev.Key() == tcell.KeyUp, ev.Key() == tcell.KeyRune && ev.Rune() == 'k':
		v.sel = max(0, v.sel-1)
	case ev.Key() == tcell.KeyHome, ev.Key() == tcell.KeyRune && ev.Rune() == 'g':
		v.sel = 0
	case ev.Key() == tcell.KeyEnd, ev.Key() == tcell.KeyRune && ev.Rune() == 'G':
		v.sel = max(0, n-1)
	case ev.Key() == tcell.KeyEnter:
		if n == 0 {
			return true
		}
		c := v.res.Changes[v.sel]
		if c.Kind != def.KindTable {
			s.toastInfo(c.Title + ": " + app.DescribeChange(s.be.s.Def, c) + ".")
			return true
		}
		s.openCellDiff(v, c)
	default:
		return false
	}
	return true
}

// openCellDiff shows a table's cells in revision B against revision A, in
// Δ mode: the Stock mode shows A. It is read-only.
func (s *Shell) openCellDiff(v *diffView, c diff.Change) {
	dp := s.be.s.Def.Lookup(c.ID)
	if dp == nil {
		return
	}
	ra, errA := s.be.s.ReadImage(dp, v.romA)
	rb, errB := s.be.s.ReadImage(dp, v.romB)
	if err := errors.Join(errA, errB); err != nil || ra.Table == nil || rb.Table == nil {
		s.toastWarn("Can't read " + c.Title + " in both revisions.")
		return
	}
	p := *fromParam(s.be.s, dp)
	p.Name = c.Title + " " + v.labelA + "→" + v.labelB
	p.Stock, p.Cur = ra.Table.Values, rb.Table.Values
	p.StockRawGrid, p.CurRawGrid = ra.Table.Raw, rb.Table.Raw
	p.ReadOnly = "it compares two revisions"
	ed := newTableEditor(&p)
	ed.mode = modeDelta
	if len(c.CellDiffs) > 0 {
		ed.row, ed.col = c.CellDiffs[0].Row, c.CellDiffs[0].Col
	}
	s.tabs = append(s.tabs, &tab{p: &p, ed: ed, cmp: true, from: s.activeTab()})
	s.active, s.focus = len(s.tabs)-1, focusMain
	s.toastInfo("Δ shows " + v.labelB + " minus " + v.labelA + "; Stock shows " + v.labelA + ".")
}

func (s *Shell) drawDiff(screen tcell.Screen, r rect, v *diffView) {
	head := v.labelA + " → " + v.labelB + ": " + v.res.Summary()
	putStr(screen, r.x, r.y, r.w, head, fg(colText).Bold(true), tview.AlignLeft)
	if v.res.Empty() {
		putStr(screen, r.x, r.y+2, r.w, "The two ROMs are identical.", fg(colDim), tview.AlignLeft)
		return
	}
	list := rect{r.x, r.y + 2, r.w, r.h - 2}
	n := len(v.res.Changes)
	v.sel = clamp(v.sel, 0, max(0, n-1))
	if v.sel < v.off {
		v.off = v.sel
	}
	if v.sel >= v.off+list.h {
		v.off = v.sel - list.h + 1
	}
	nameW := 0
	for _, c := range v.res.Changes {
		nameW = max(nameW, textWidth(c.Title))
	}
	nameW = min(nameW, r.w/2)
	y := list.y
	for i := v.off; i < n && y < list.y+list.h; i++ {
		c := v.res.Changes[i]
		bg := colBG
		if i == v.sel {
			bg = colSelectBG
		}
		putStr(screen, list.x, y, list.w, "", fgbg(colText, bg), tview.AlignLeft)
		x := text(screen, list.x, y, kindIcon(fromKind(c.Kind))+" ", fgbg(colInfo, bg))
		st := fgbg(colText, bg)
		if i == v.sel {
			st = st.Bold(true)
		}
		putStr(screen, x, y, nameW, c.Title, st, tview.AlignLeft)
		x += nameW + 2
		if n := proposedIn(c, v.marks[c.ID]); n > 0 {
			x = text(screen, x, y, fmt.Sprintf("%c %d proposed", glyphAccepted, n), fgbg(colAI, bg).Bold(true)) + 2
		}
		putStr(screen, x, y, list.x+list.w-x, app.DescribeChange(s.be.s.Def, c), fgbg(colAccent, bg), tview.AlignLeft)
		y++
	}
	for _, u := range v.res.Unmapped {
		if y >= list.y+list.h {
			break
		}
		putStr(screen, list.x, y, list.w, fmt.Sprintf("  0x%X–0x%X  %d bytes outside any parameter", u.Start, u.End-1, u.End-u.Start), fg(colDim), tview.AlignLeft)
		y++
	}
}

// proposedIn counts c's changed cells that came from proposals.
func proposedIn(c diff.Change, m map[edit.Cell]app.AIMark) int {
	if len(m) == 0 {
		return 0
	}
	if len(c.CellDiffs) == 0 {
		if _, ok := m[edit.Cell{}]; ok {
			return 1
		}
		return 0
	}
	n := 0
	for _, cd := range c.CellDiffs {
		if _, ok := m[edit.Cell{Row: cd.Row, Col: cd.Col}]; ok {
			n++
		}
	}
	return n
}

func fromKind(k def.Kind) Kind {
	switch k {
	case def.KindTable:
		return KindTable
	case def.KindScalar:
		return KindScalar
	default:
		return KindFlag
	}
}

// --- export -----------------------------------------------------------------

// export asks for a path, then shows the plan (diff summary, checksum
// status, warnings) and waits for confirmation (SPEC §9.2).
func (s *Shell) export() {
	w := s.workspace()
	switch {
	case w == nil:
		s.toastWarn("Export" + needWorkspace)
		return
	case s.be.dirty:
		s.toastWarn("Save a revision first (Ctrl+S): export writes only saved revisions.")
		return
	}
	dir, err := os.Getwd()
	if err != nil {
		dir = filepath.Dir(w.Dir)
	}
	s.line, s.lineFresh = w.DefaultExportPath(dir), true
	s.plan, s.planAI = nil, nil
	s.input = inputExport
}

func (s *Shell) exportKey(ev *tcell.EventKey) {
	if s.plan == nil {
		enter, cancel := lineKey(ev, &s.line, &s.lineFresh)
		switch {
		case cancel:
			s.input = inputNone
		case enter:
			p, err := s.be.ws.PrepareExport(s.be.s, strings.TrimSpace(s.line))
			if err != nil {
				s.toastWarn("Can't export: " + err.Error() + ".")
				return
			}
			s.plan = p
		}
		return
	}
	if ev.Key() == tcell.KeyEscape || ev.Key() == tcell.KeyRune && ev.Rune() == 'n' {
		s.input, s.plan, s.planAI = inputNone, nil, nil
		s.toastInfo("Not exported.")
		return
	}
	var tag string
	switch {
	case s.planAI != nil && isRune(ev, 'y'):
		tag = *s.planAI
	case s.planAI != nil:
		return
	case ev.Key() != tcell.KeyRune || ev.Rune() != 'y' && ev.Rune() != 'f':
		return
	default:
		if ev.Rune() == 'f' {
			tag = s.be.ws.FlashedTag()
		}
		// Cells from proposals are confirmed a second time (ADR-0024 §2).
		if s.plan.AI.Cells > 0 {
			s.planAI = &tag
			return
		}
	}
	p := s.plan
	s.input, s.plan, s.planAI = inputNone, nil, nil
	if err := s.be.ws.Export(p, tag); err != nil {
		s.toastWarn("Export failed: " + err.Error() + ".")
		return
	}
	s.reloadRevisions()
	msg := "Exported to " + p.Path + "."
	if tag != "" {
		msg += " Tagged " + tag + "."
	}
	s.toastInfo(msg)
}

func (s *Shell) drawExport(screen tcell.Screen, area rect) {
	if s.plan == nil {
		r := s.dialog(screen, area, "Export ROM for flashing", 5)
		x := text(screen, r.x+2, r.y+1, "› ", fgbg(colAccent, colPopupBG))
		line := s.line
		if over := textWidth(line) - (r.w - 7); over > 0 {
			line = "…" + string([]rune(line)[over+1:])
		}
		end := text(screen, x, r.y+1, line, fgbg(colText, colPopupBG))
		screen.SetContent(end, r.y+1, '▏', nil, fgbg(colAccent, colPopupBG))
		putStr(screen, r.x+2, r.y+3, r.w-4, "Path to write · Enter review · Esc cancel", fgbg(colDim, colPopupBG), tview.AlignLeft)
		return
	}
	p := s.plan
	rev := "no saved revision"
	if p.Revision != nil {
		rev = p.Revision.Short() + "  " + p.Revision.Message
	}
	type line struct {
		s  string
		st tcell.Style
	}
	dim, txt, warn := fgbg(colDim, colPopupBG), fgbg(colText, colPopupBG), fgbg(colAccent, colPopupBG)
	lines := []line{
		{"To         " + p.Path, txt},
		{"Revision   " + rev, txt},
		{fmt.Sprintf("Size       %d bytes, same as stock", len(p.Image)), txt},
		{"Checksums  " + p.Checksum.String() + ": flash with a tool that corrects them", fgbg(colInfo, colPopupBG)},
		{"", dim},
		{"Changes from stock: " + p.Diff.Summary(), txt.Bold(true)},
	}
	const maxChanges = 6
	for i, c := range p.Diff.Changes {
		if i == maxChanges {
			lines = append(lines, line{fmt.Sprintf("  … and %d more", len(p.Diff.Changes)-maxChanges), dim})
			break
		}
		lines = append(lines, line{"  " + c.Title + ": " + app.DescribeChange(s.be.s.Def, c), dim})
	}
	if p.AI.Cells > 0 {
		lines = append(lines, line{string(glyphAccepted) + " From proposals: " + p.AI.Summary(), fgbg(colAI, colPopupBG).Bold(true)})
	}
	for _, wn := range p.Warnings {
		lines = append(lines, line{"! " + wn, warn})
	}
	lines = append(lines, line{"", dim}, line{"tun3s doesn't check whether a tune is safe for your engine.", warn})
	r := s.dialog(screen, area, "Export "+s.be.ws.Title(), len(lines)+4)
	for i, l := range lines {
		if r.y+1+i >= r.y+r.h-2 {
			break
		}
		putStr(screen, r.x+2, r.y+1+i, r.w-4, l.s, l.st, tview.AlignLeft)
	}
	x := r.x + 2
	keys := [][2]string{{"y", "export"}, {"f", "export and tag " + s.be.ws.FlashedTag()}, {"Esc", "cancel"}}
	if s.planAI != nil {
		keys = [][2]string{{"y", plural(p.AI.Cells, "cell") + " came from proposals, not from you: export them too"}, {"Esc", "cancel"}}
	}
	for _, k := range keys {
		x = text(screen, x, r.y+r.h-2, k[0], fgbg(colAccent, colPopupBG).Bold(true))
		x = text(screen, x+1, r.y+r.h-2, k[1], txt) + 3
	}
}

// --- workspaces -------------------------------------------------------------

// openWorkspaces lists the registered workspaces (:ws, FR-WS-4).
func (s *Shell) openWorkspaces() {
	w := s.workspace()
	if w == nil {
		s.toastWarn("Workspaces: this ROM was opened directly. Run tun3s init NAME to make one.")
		return
	}
	ws, _, err := w.Others()
	if err != nil {
		s.toastWarn("Can't list workspaces: " + err.Error() + ".")
		return
	}
	s.wsNames = s.wsNames[:0]
	for n := range ws {
		s.wsNames = append(s.wsNames, n)
	}
	sort.Strings(s.wsNames)
	s.wsSel = 0
	for i, n := range s.wsNames {
		if n == w.Config.Name {
			s.wsSel = i
		}
	}
	s.input = inputWorkspaces
}

func (s *Shell) workspacesKey(ev *tcell.EventKey) {
	switch {
	case ev.Key() == tcell.KeyEscape:
		s.input = inputNone
	case ev.Key() == tcell.KeyDown, ev.Key() == tcell.KeyRune && ev.Rune() == 'j':
		s.wsSel = min(len(s.wsNames)-1, s.wsSel+1)
	case ev.Key() == tcell.KeyUp, ev.Key() == tcell.KeyRune && ev.Rune() == 'k':
		s.wsSel = max(0, s.wsSel-1)
	case ev.Key() == tcell.KeyEnter:
		s.input = inputNone
		if len(s.wsNames) > 0 {
			s.switchWorkspace(s.wsNames[s.wsSel])
		}
	}
}

// switchWorkspace replaces the workbench with another workspace's.
func (s *Shell) switchWorkspace(name string) {
	w := s.be.ws
	switch {
	case name == w.Config.Name:
		s.toastInfo("Already in " + name + ".")
		return
	case s.be.dirty:
		s.toastWarn("Save a revision first (Ctrl+S), or undo your edits, before switching.")
		return
	}
	nw, err := w.Open(name)
	if err != nil {
		s.toastWarn("Can't open " + name + ": " + err.Error() + ".")
		return
	}
	ns, err := nw.Session()
	if err != nil {
		s.toastWarn("Can't open " + name + ": " + err.Error() + ".")
		return
	}
	n := NewWorkspaceShell(nw, ns, s.be.save)
	n.Quit, n.root, n.screen = s.Quit, s.root, s.screen
	n.st, n.keys, n.coloursChecked = s.st, s.keys, s.coloursChecked
	*s = *n
	s.nav.hits = s.hasHits // bound to s, not the discarded n
	s.toastInfo("Switched to " + name + ".")
}

func (s *Shell) drawWorkspaces(screen tcell.Screen, area rect) {
	r := s.dialog(screen, area, "Workspaces", len(s.wsNames)+4)
	for i, n := range s.wsNames {
		y := r.y + 1 + i
		if y >= r.y+r.h-2 {
			break
		}
		bg := colPopupBG
		if i == s.wsSel {
			bg = colSelectBG
		}
		label := "  " + n
		if n == s.be.ws.Config.Name {
			label = "● " + n
		}
		putStr(screen, r.x+1, y, r.w-2, " "+label, fgbg(colText, bg), tview.AlignLeft)
	}
	putStr(screen, r.x+2, r.y+r.h-2, r.w-4, "Enter switch · Esc cancel", fgbg(colDim, colPopupBG), tview.AlignLeft)
}
