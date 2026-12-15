package workbench

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/edit"
)

// Proposed edits in the workbench (ADR-0024 §2, SPEC M11). Proposals come
// from tun3s's rules or an AI, pass the guardrails in app, and wait in the
// Proposals tab for review. Their cells carry a badge in the AI colour on
// the table: ✧ while proposed, ✦ once accepted and still holding the
// accepted value. Nothing here calls a proposal safe.

const (
	glyphProposed = '✧'
	glyphAccepted = '✦'
)

// cellMark is a table cell named by a proposal.
type cellMark struct {
	open   bool    // proposed, not yet reviewed; else accepted
	value  float64 // the proposed or accepted value
	set    string
	prop   string
	source string
}

// proposals returns the workspace's proposal sets, oldest first, loading
// them once; nil outside a workspace.
func (s *Shell) proposals() []*app.ProposalSet {
	if s.be == nil || s.be.ws == nil {
		return nil
	}
	if !s.propsLoaded {
		s.props, _ = s.be.ws.ProposalSets()
		s.propsLoaded = true
	}
	return s.props
}

func (s *Shell) reloadProposals() { s.propsLoaded = false }

// cellMarks maps p's cells to the proposals naming them: open proposals'
// cells, and accepted cells that still hold the accepted value. Newer sets
// win.
func (s *Shell) cellMarks(p *Param) map[edit.Cell]cellMark {
	if p == nil || p.ID == "" {
		return nil
	}
	var out map[edit.Cell]cellMark
	put := func(c edit.Cell, m cellMark) {
		if out == nil {
			out = map[edit.Cell]cellMark{}
		}
		out[c] = m
	}
	for _, set := range s.proposals() {
		for _, pr := range set.Proposals {
			if string(pr.ParamID) != p.ID {
				continue
			}
			base := cellMark{set: set.ID, prop: pr.ID, source: set.SourceText()}
			for _, a := range pr.Accepted {
				if a.Row < len(p.Cur) && a.Col < len(p.Cur[a.Row]) && same(p.Cur[a.Row][a.Col], a.Value) {
					m := base
					m.value = a.Value
					put(edit.Cell{Row: a.Row, Col: a.Col}, m)
				}
			}
			if pr.Status != app.StatusOpen {
				continue
			}
			for _, c := range pr.Cells {
				m := base
				m.open, m.value = true, c.New
				put(edit.Cell{Row: c.Row, Col: c.Col}, m)
			}
		}
	}
	return out
}

func same(a, b float64) bool { return math.Abs(a-b) <= 1e-6*math.Max(1, math.Abs(b)) }

// drawMark puts a cell's badge in its left padding.
func drawMark(screen tcell.Screen, x, y int, m cellMark) {
	g := glyphAccepted
	if m.open {
		g = glyphProposed
	}
	screen.SetContent(x, y, g, nil, fgbg(colTabFG, colAI).Bold(true))
}

// inspectMark describes the cursor cell's proposal, if any.
func inspectMark(pn *pen, e *tableEditor) {
	m, ok := e.marks[edit.Cell{Row: e.row, Col: e.col}]
	if !ok {
		return
	}
	pn.gap()
	if m.open {
		pn.heading(string(glyphProposed) + " Proposed")
		pn.kv("To", propNum(m.value)+unitSuffix(e.p), fg(colAI).Bold(true))
	} else {
		pn.heading(string(glyphAccepted) + " Accepted proposal")
	}
	pn.kv("From", m.source, fg(colAI))
	pn.kv("Set", m.set+" "+m.prop, fg(colDim))
}

// --- making proposals ---------------------------------------------------------

// proposeLog is the log to propose from: the open log tab's, or else the
// workspace's latest. Nil with a toast.
func (s *Shell) proposeLog() *app.Log {
	if s.be == nil || s.be.ws == nil {
		s.toastWarn("Proposals" + needWorkspace)
		return nil
	}
	if t := s.activeTab(); t != nil && t.fd != nil && t.fd.l != nil {
		return t.fd.l
	}
	l, err := s.be.ws.OpenLog("")
	if err != nil {
		if errors.Is(err, app.ErrNoLog) {
			s.toastInfo("No log in this workspace: Space f l adds one.")
		} else {
			s.toastWarn("Can't open the log: " + err.Error() + ".")
		}
		return nil
	}
	return l
}

// proposeRules is AI → Propose fixes (tun3s's rules): offline.
func (s *Shell) proposeRules() {
	l := s.proposeLog()
	if l == nil {
		return
	}
	set, err := s.be.ws.ProposeRules(s.be.s, l)
	if err != nil {
		s.toastWarn("No proposals: " + lowerFirst(err.Error()) + ".")
		return
	}
	s.reloadProposals()
	s.openProposals(set.ID)
}

// proposeAI is AI → Propose fixes (AI), or the prompt to copy while AI is
// off. The answer is read back through the guardrails into a new set.
func (s *Shell) proposeAI() {
	l := s.proposeLog()
	if l == nil {
		return
	}
	req, err := s.be.ws.PromptProposals(s.be.s, l)
	if err != nil {
		s.toastWarn("No proposals: " + lowerFirst(err.Error()) + ".")
		return
	}
	s.openAI(req)
	if t := s.activeTab(); t != nil && t.ai != nil {
		t.ai.propose = l
	}
}

// saveAIProposals files an AI answer to a proposal request, then opens it
// for review. It reports why it couldn't.
func (s *Shell) saveAIProposals(v *aiView) error {
	if v.programme {
		run, set, err := s.be.ws.SaveProgrammeAI(s.be.s, v.propose, v.req, v.ans)
		if err != nil {
			return err
		}
		if pg := s.programmeView(); pg != nil {
			s.refreshRun(pg)
		}
		s.reloadProposals()
		s.openProposals(set.ID)
		st := run.Steps[len(run.Steps)-1]
		s.toastInfo(fmt.Sprintf("Programme step %d (%s): %s", st.N, st.Mode, st.Note))
		return nil
	}
	set, err := s.be.ws.SaveAIProposals(s.be.s, v.propose, v.req, v.ans)
	if err != nil {
		return err
	}
	s.reloadProposals()
	s.openProposals(set.ID)
	return nil
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// --- the review tab -----------------------------------------------------------

// proposalView is the Proposals tab: one set at a time, its proposals with
// their cells. s skips a cell, e changes its value, a accepts,
// r rejects.
type proposalView struct {
	set  int // index into the shell's sets
	sel  int // index into rows
	off  int
	rows []propRow

	skip  map[propKey]bool    // cells left out of the next accept
	edits map[propKey]float64 // values changed before accepting
}

// propRow is a line of the list: a proposal's heading (cell < 0) or one
// of its cells.
type propRow struct{ prop, cell int }

type propKey struct {
	prop string
	edit.Cell
}

// openProposals opens the Proposals tab on set id ("" for the newest).
func (s *Shell) openProposals(id string) {
	if s.be == nil || s.be.ws == nil {
		s.toastWarn("Proposals" + needWorkspace)
		return
	}
	sets := s.proposals()
	if len(sets) == 0 {
		s.toastInfo("No proposals yet: Space a f proposes fixes from a log.")
		return
	}
	idx := len(sets) - 1
	for i, set := range sets {
		if set.ID == id {
			idx = i
		}
	}
	v := &proposalView{set: idx}
	v.reset(sets[idx])
	s.focus = focusMain
	for i, t := range s.tabs {
		if t.pv != nil {
			t.pv = v
			s.active = i
			return
		}
	}
	s.tabs = append(s.tabs, &tab{p: &Param{Name: "Proposals", Category: "Proposals", Kind: kindHistory}, pv: v})
	s.active = len(s.tabs) - 1
}

func (v *proposalView) reset(set *app.ProposalSet) {
	v.rows = v.rows[:0]
	for i, pr := range set.Proposals {
		v.rows = append(v.rows, propRow{i, -1})
		for j := range pr.Cells {
			v.rows = append(v.rows, propRow{i, j})
		}
	}
	v.skip, v.edits = map[propKey]bool{}, map[propKey]float64{}
	v.sel = clamp(v.sel, 0, max(0, len(v.rows)-1))
}

// current is the set shown, or nil when the sets changed under the view.
func (s *Shell) currentSet(v *proposalView) *app.ProposalSet {
	sets := s.proposals()
	if v.set >= len(sets) {
		return nil
	}
	return sets[v.set]
}

func (s *Shell) proposalKey(v *proposalView, ev *tcell.EventKey) bool {
	set := s.currentSet(v)
	if set == nil {
		return false
	}
	n := len(v.rows)
	var row propRow
	var pr *app.Proposal
	if n > 0 {
		row = v.rows[clamp(v.sel, 0, n-1)]
		pr = &set.Proposals[row.prop]
	}
	switch {
	case ev.Key() == tcell.KeyDown, isRune(ev, 'j'):
		v.sel = min(max(0, n-1), v.sel+1)
	case ev.Key() == tcell.KeyUp, isRune(ev, 'k'):
		v.sel = max(0, v.sel-1)
	case ev.Key() == tcell.KeyHome, isRune(ev, 'g'):
		v.sel = 0
	case ev.Key() == tcell.KeyEnd, isRune(ev, 'G'):
		v.sel = max(0, n-1)
	case isRune(ev, '['), isRune(ev, ']'):
		d := 1
		if ev.Rune() == '[' {
			d = -1
		}
		sets := s.proposals()
		v.set = (v.set + d + len(sets)) % len(sets)
		v.sel = 0
		v.reset(sets[v.set])
	case pr == nil:
		return false
	case isRune(ev, 's'):
		s.toggleCells(v, pr, row)
	case isRune(ev, 'e'):
		if row.cell < 0 {
			s.toastInfo("Move to a cell to change its value.")
			return true
		}
		c := pr.Cells[row.cell]
		val := c.New
		if x, ok := v.edits[propKey{pr.ID, edit.Cell{Row: c.Row, Col: c.Col}}]; ok {
			val = x
		}
		s.line, s.lineFresh = strconv.FormatFloat(val, 'g', -1, 64), true
		s.input = inputProposal
	case isRune(ev, 'a'):
		s.acceptProposal(v, set, pr)
	case isRune(ev, 'r'):
		if err := s.be.ws.Reject(set, pr.ID); err != nil {
			s.toastWarn("Can't reject it: " + err.Error() + ".")
			return true
		}
		s.reloadProposals()
		s.toastInfo("Rejected " + pr.ID + ": " + pr.Param + ".")
	case ev.Key() == tcell.KeyEnter:
		s.showProposal(pr, row)
	default:
		return false
	}
	return true
}

// toggleCells leaves a cell out of the next accept, or puts it back; on a
// heading, all of the proposal's cells.
func (s *Shell) toggleCells(v *proposalView, pr *app.Proposal, row propRow) {
	if pr.Status != app.StatusOpen {
		s.toastInfo(pr.ID + " is " + pr.Status + " already.")
		return
	}
	if row.cell >= 0 {
		c := pr.Cells[row.cell]
		k := propKey{pr.ID, edit.Cell{Row: c.Row, Col: c.Col}}
		v.skip[k] = !v.skip[k]
		return
	}
	all := true
	for _, c := range pr.Cells {
		all = all && !v.skip[propKey{pr.ID, edit.Cell{Row: c.Row, Col: c.Col}}]
	}
	for _, c := range pr.Cells {
		v.skip[propKey{pr.ID, edit.Cell{Row: c.Row, Col: c.Col}}] = all
	}
}

// acceptProposal applies the proposal's cells that aren't left out, with
// any changed values, after app checks the guardrails again.
func (s *Shell) acceptProposal(v *proposalView, set *app.ProposalSet, pr *app.Proposal) {
	if pr.Status != app.StatusOpen {
		s.toastInfo(pr.ID + " is " + pr.Status + " already.")
		return
	}
	var only []edit.Cell
	edits := map[edit.Cell]float64{}
	for _, c := range pr.Cells {
		k := propKey{pr.ID, edit.Cell{Row: c.Row, Col: c.Col}}
		if v.skip[k] {
			continue
		}
		only = append(only, k.Cell)
		if x, ok := v.edits[k]; ok {
			edits[k.Cell] = x
		}
	}
	if len(only) == 0 {
		s.toastInfo("Every cell of " + pr.ID + " is skipped: s puts them back.")
		return
	}
	res, err := s.be.ws.Accept(s.be.s, set, pr.ID, only, edits)
	if err != nil {
		s.toastWarn("Not accepted: " + lowerFirst(err.Error()) + ".")
		return
	}
	s.reloadProposals()
	s.refresh()
	s.toastInfo(res.Summary() + ". Check it on the table; Ctrl+S saves a revision.")
}

// showProposal opens the proposal's table at the cell.
func (s *Shell) showProposal(pr *app.Proposal, row propRow) {
	for _, p := range s.ds.Params {
		if p.ID != string(pr.ParamID) {
			continue
		}
		from := s.activeTab()
		s.open(p)
		t := s.activeTab()
		if t == nil || t.ed == nil {
			return
		}
		if t != from && t.from == nil {
			t.from = from
		}
		c := pr.Cells[0]
		if row.cell >= 0 {
			c = pr.Cells[row.cell]
		}
		t.ed.row, t.ed.col = c.Row, c.Col
		return
	}
	s.toastWarn(pr.Param + " isn't in this definition.")
}

// proposalValueKey edits a cell's value before accepting.
func (s *Shell) proposalValueKey(ev *tcell.EventKey) {
	enter, cancel := lineKey(ev, &s.line, &s.lineFresh)
	if cancel {
		s.input = inputNone
		return
	}
	if !enter {
		return
	}
	t := s.activeTab()
	if t == nil || t.pv == nil {
		s.input = inputNone
		return
	}
	v := t.pv
	set := s.currentSet(v)
	if set == nil || v.sel >= len(v.rows) || v.rows[v.sel].cell < 0 {
		s.input = inputNone
		return
	}
	row := v.rows[v.sel]
	pr := set.Proposals[row.prop]
	f, err := strconv.ParseFloat(strings.TrimSpace(strings.ReplaceAll(s.line, ",", ".")), 64)
	if err != nil {
		s.toastWarn("Type a number, or Esc to cancel.")
		return
	}
	c := pr.Cells[row.cell]
	k := propKey{pr.ID, edit.Cell{Row: c.Row, Col: c.Col}}
	if same(f, c.New) {
		delete(v.edits, k)
	} else {
		v.edits[k] = f
	}
	v.skip[k] = false
	s.input = inputNone
	s.toastInfo("The guardrails check the new value when you accept with a.")
}

func (s *Shell) drawProposalValue(screen tcell.Screen, area rect) {
	r := s.dialog(screen, area, "Change the proposed value", 5)
	x := text(screen, r.x+2, r.y+1, "› ", fgbg(colAccent, colPopupBG))
	end := text(screen, x, r.y+1, s.line, fgbg(colText, colPopupBG))
	screen.SetContent(end, r.y+1, '▏', nil, fgbg(colAccent, colPopupBG))
	putStr(screen, r.x+2, r.y+3, r.w-4, "Enter keep · Esc cancel · checked against the guardrails on accept", fgbg(colDim, colPopupBG), tview.AlignLeft)
}

func (s *Shell) drawProposals(screen tcell.Screen, r rect, v *proposalView) {
	sets := s.proposals()
	set := s.currentSet(v)
	if set == nil {
		putStr(screen, r.x, r.y, r.w, "No proposals.", fg(colDim), tview.AlignLeft)
		return
	}
	if len(v.rows) != countRows(set) {
		v.reset(set)
	}
	pos := ""
	if len(sets) > 1 {
		pos = fmt.Sprintf("  set %d of %d  [ ]", v.set+1, len(sets))
	}
	putStr(screen, r.x, r.y, r.w-textWidth(pos), "From "+set.SourceText()+programmeOf(set)+" · "+orDash(set.Log)+" · "+set.ID, fg(colAI).Bold(true), tview.AlignLeft)
	putStr(screen, r.x+r.w-textWidth(pos), r.y, textWidth(pos), pos, fg(colDim), tview.AlignLeft)
	var foot []string
	for _, d := range set.Dropped {
		foot = append(foot, wrap("Dropped: "+d.Param+": "+d.Why, r.w)...)
	}
	if set.Notes != "" {
		foot = append(foot, wrap("Notes: "+strings.ReplaceAll(set.Notes, "\n", " "), r.w)...)
	}
	foot = append(foot, wrap(app.ProposalNote, r.w)...)
	footH := min(len(foot), max(1, r.h/3))
	list := rect{r.x, r.y + 2, r.w, r.h - 3 - footH}
	if len(v.rows) == 0 {
		putStr(screen, list.x, list.y, list.w, "Nothing passed the guardrails.", fg(colDim), tview.AlignLeft)
	}
	v.sel = clamp(v.sel, 0, max(0, len(v.rows)-1))
	if v.sel < v.off {
		v.off = v.sel
	}
	if v.sel >= v.off+list.h {
		v.off = v.sel - list.h + 1
	}
	var p *Param
	for i := 0; i < list.h && v.off+i < len(v.rows); i++ {
		idx := v.off + i
		row := v.rows[idx]
		pr := set.Proposals[row.prop]
		y := list.y + i
		bg := colBG
		if idx == v.sel {
			bg = colSelectBG
		}
		putStr(screen, list.x, y, list.w, "", fgbg(colText, bg), tview.AlignLeft)
		if row.cell < 0 {
			p = s.paramByID(pr.ParamID)
			x := text(screen, list.x, y, string(glyphProposed)+" "+pr.ID+" ", fgbg(colAI, bg).Bold(true))
			x = text(screen, x, y, pr.Param, fgbg(colText, bg).Bold(true))
			info := " " + pr.Family
			if pr.Direction != "" {
				info += ", " + pr.Direction + " only"
			}
			x = text(screen, x, y, info, fgbg(colDim, bg))
			st := fgbg(colAccent, bg)
			if pr.Status != app.StatusOpen {
				st = fgbg(colDim, bg)
			}
			x = text(screen, x+2, y, pr.Status, st)
			putStr(screen, x+2, y, list.x+list.w-x-2, pr.Reason, fgbg(colDim, bg), tview.AlignLeft)
			continue
		}
		c := pr.Cells[row.cell]
		k := propKey{pr.ID, edit.Cell{Row: c.Row, Col: c.Col}}
		box := "[x]"
		if pr.Status != app.StatusOpen {
			box = "   "
		} else if v.skip[k] {
			box = "[ ]"
		}
		x := text(screen, list.x+2, y, box+" ", fgbg(colAI, bg))
		x = text(screen, x, y, padTo(cellWhere(p, c.Row, c.Col), 22), fgbg(colText, bg))
		format := propNum
		unit := ""
		if p != nil {
			unit = unitSuffix(p)
		}
		x = text(screen, x, y, format(c.Current)+" → ", fgbg(colText, bg))
		nv, edited := v.edits[k]
		if !edited {
			nv = c.New
		}
		x = text(screen, x, y, format(nv)+unit, fgbg(colAI, bg).Bold(true))
		if edited {
			x = text(screen, x, y, " (changed)", fgbg(colAccent, bg))
		}
		if c.Stock != c.Current {
			text(screen, x+2, y, "stock "+format(c.Stock), fgbg(colDim, bg))
		}
	}
	for i := range footH {
		putStr(screen, r.x, r.y+r.h-footH+i, r.w, foot[i], fg(colDim), tview.AlignLeft)
	}
}

// programmeOf names a programme step's mode, for a set's heading.
func programmeOf(set *app.ProposalSet) string {
	if set.Run == "" {
		return ""
	}
	return ", programme (" + set.Mode + ")"
}

// propNum shows a proposed value in full: the table's decimals can hide
// a small step (0.8075 shown as 0.8).
func propNum(v float64) string { return strconv.FormatFloat(v, 'g', 6, 64) }

// inspectProposal describes the selected proposal: why, under which rule,
// and the findings it answers.
func (s *Shell) inspectProposal(pn *pen, v *proposalView) {
	set := s.currentSet(v)
	if set == nil || len(v.rows) == 0 {
		pn.wrapped(app.ProposalNote, fg(colDim))
		return
	}
	pr := set.Proposals[v.rows[clamp(v.sel, 0, len(v.rows)-1)].prop]
	pn.heading(string(glyphProposed) + " " + pr.ID + " " + pr.Param)
	pn.kv("From", set.SourceText(), fg(colAI))
	pn.kv("Status", pr.Status, fg(colText))
	if pr.Rule != "" {
		pn.kv("Rule", pr.Rule, fg(colText))
	}
	pn.gap()
	pn.wrapped(pr.Reason, fg(colText))
	if len(pr.Findings) > 0 {
		pn.gap()
		pn.heading("Answers")
		for _, f := range pr.Findings {
			pn.wrapped(f, fg(colDim))
		}
	}
	pn.gap()
	pn.wrapped(app.ProposalNote, fg(colDim))
}

func countRows(set *app.ProposalSet) int {
	n := 0
	for _, pr := range set.Proposals {
		n += 1 + len(pr.Cells)
	}
	return n
}

func orDash(s string) string {
	if s == "" {
		return "no log"
	}
	return s
}

func padTo(s string, w int) string {
	if n := textWidth(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s + " "
}

// cellWhere names a cell by row:col from 1 and its breakpoints.
func cellWhere(p *Param, r, c int) string {
	at := fmt.Sprintf("%d:%d", r+1, c+1)
	if p == nil {
		return at
	}
	if p.Rows() > 1 && r < p.Y.Len() && c < p.X.Len() {
		return at + " (" + p.Y.Label(r) + " × " + p.X.Label(c) + ")"
	}
	if c < p.X.Len() {
		return at + " (" + p.X.Label(c) + ")"
	}
	return at
}

func (s *Shell) paramByID(id def.ID) *Param {
	for _, p := range s.ds.Params {
		if p.ID == string(id) {
			return p
		}
	}
	return nil
}

func proposalHints(v *proposalView) [][2]string {
	return [][2]string{{"↑↓", "move"}, {"s", "skip cell"}, {"e", "change"}, {"a", "accept"}, {"r", "reject"}, {"Enter", "table"}, {"[ ]", "sets"}}
}
