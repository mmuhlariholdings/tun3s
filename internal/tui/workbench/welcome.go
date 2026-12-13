package workbench

import (
	"fmt"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// welcome is the start screen shown when no parameter is open: what changed
// against stock, and how to get around.
type welcome struct {
	ds       *Dataset
	changes  []*Param
	sel      int
	off      int // first change drawn: the list scrolls to keep sel in view
	page     int // rows the list had when last drawn
	rowsRect rect
	launch   []launchItem // the launcher's choices, in place of changes
}

// n is the number of rows in the list.
func (w *welcome) n() int {
	if w.launch != nil {
		return len(w.launch)
	}
	return len(w.changes)
}

func newWelcome(ds *Dataset) *welcome {
	w := &welcome{ds: ds}
	for _, p := range ds.Params {
		if p.Modified() || ds.logOnly() && p.Kind == KindLog {
			w.changes = append(w.changes, p)
		}
	}
	return w
}

func (w *welcome) selected() *Param {
	if w.sel < 0 || w.sel >= len(w.changes) {
		return nil
	}
	return w.changes[w.sel]
}

func (w *welcome) handleKey(ev *tcell.EventKey) (open *Param, used bool) {
	switch {
	case ev.Key() == tcell.KeyUp || ev.Key() == tcell.KeyRune && ev.Rune() == 'k':
		w.sel = clamp(w.sel-1, 0, w.n()-1)
	case ev.Key() == tcell.KeyDown || ev.Key() == tcell.KeyRune && ev.Rune() == 'j':
		w.sel = clamp(w.sel+1, 0, w.n()-1)
	case ev.Key() == tcell.KeyPgUp:
		w.sel = clamp(w.sel-max(1, w.page-1), 0, w.n()-1)
	case ev.Key() == tcell.KeyPgDn:
		w.sel = clamp(w.sel+max(1, w.page-1), 0, w.n()-1)
	case ev.Key() == tcell.KeyHome:
		w.sel = 0
	case ev.Key() == tcell.KeyEnd:
		w.sel = max(0, w.n()-1)
	case ev.Key() == tcell.KeyEnter || ev.Key() == tcell.KeyRune && ev.Rune() == 'l':
		if w.launch != nil && w.sel < len(w.launch) {
			w.launch[w.sel].run()
			return nil, true
		}
		return w.selected(), true
	default:
		return nil, false
	}
	return nil, true
}

func changeSummary(p *Param) string {
	switch p.Kind {
	case KindLog:
		s := fmt.Sprintf("%d channels", len(p.Log.Channels))
		if !p.Log.TimeSynthetic {
			s += fmt.Sprintf(" · %.1f s", p.Log.Duration())
		}
		return s
	case KindTable:
		return fmt.Sprintf("%d/%d cells · max %s%s", p.ChangedCells(), p.Rows()*p.Cols(), signed(p.Format(p.MaxDelta())), unitSuffix(p))
	case KindScalar:
		return p.Format(p.StockVal) + " → " + p.Format(p.CurVal) + unitSuffix(p)
	default:
		return onOff(p.StockOn) + " → " + onOff(p.CurOn)
	}
}

func (w *welcome) draw(screen tcell.Screen, r rect, focused bool) {
	if r.w < 20 || r.h < 4 {
		return
	}
	if w.launch != nil {
		w.drawLauncher(screen, r, focused)
		return
	}
	y := r.y
	title, sub := w.ds.Vehicle, fmt.Sprintf("%s compared with %s", w.ds.ROM, w.ds.Stock)
	if w.ds.Revision != "" {
		sub += " · " + w.ds.Revision
	}
	heading := fmt.Sprintf("%d changes from stock", len(w.changes))
	switch {
	case w.ds.Stock == "" && !w.ds.logOnly():
		sub = fmt.Sprintf("%s · %s from %s · read-only", w.ds.ROM, plural(len(w.ds.Params), "parameter"), w.ds.Definition)
		heading = "No stock ROM: open with --stock FILE to compare"
	case w.ds.logOnly():
		title, sub = "Log viewer", "Read-only: nothing is written to disk."
		heading = "Open logs"
	}
	putStr(screen, r.x, y, r.w, title, fg(colText).Bold(true), tview.AlignLeft)
	putStr(screen, r.x, y+1, r.w, sub, fg(colDim), tview.AlignLeft)
	y += 3

	headY := y
	y++
	// Summaries are the point of this list: the name column gives way first.
	sumW := 0
	for _, p := range w.changes {
		sumW = max(sumW, textWidth(changeSummary(p)))
	}
	nameW := clamp(r.w-5-sumW, 14, 28)
	rows := min(len(w.changes), max(0, r.y+r.h-y))
	w.page = rows
	if w.sel < w.off {
		w.off = w.sel
	} else if w.sel >= w.off+rows {
		w.off = w.sel - rows + 1
	}
	w.off = clamp(w.off, 0, max(0, len(w.changes)-rows))
	if rows < len(w.changes) {
		heading += fmt.Sprintf(" · showing %d–%d", w.off+1, w.off+rows)
	}
	putStr(screen, r.x, headY, r.w, heading, fg(colInfo).Bold(true), tview.AlignLeft)
	w.rowsRect = rect{r.x, y, r.w, rows}
	for i := w.off; i < w.off+rows; i++ {
		p := w.changes[i]
		bg := colBG
		if i == w.sel {
			bg = colSelectLo
			if focused {
				bg = colSelectBG
			}
		}
		putStr(screen, r.x, y, r.w, "", fgbg(colText, bg), tview.AlignLeft)
		x := text(screen, r.x+1, y, kindIcon(p.Kind)+" ", fgbg(colInfo, bg))
		putStr(screen, x, y, nameW-1, p.Name, fgbg(colText, bg), tview.AlignLeft)
		putStr(screen, x+nameW, y, max(0, r.x+r.w-x-nameW), changeSummary(p), fgbg(colAccent, bg), tview.AlignLeft)
		y++
	}
	if rows < len(w.changes) {
		return // the list fills the pane: no room for tips
	}
	y++
	tips := [][2]string{
		{"Enter", "open the selected change"},
		{"Ctrl+P", "find any parameter or command"},
		{"Space l", "open the sample datalog"},
		{"Space", "actions menu"},
		{"/", "filter the parameter list"},
		{"Tab", "switch between panes"},
		{"?", "every key"},
	}
	if len(w.changes) == 0 {
		tips[0] = [2]string{"Enter", "open the selected parameter"}
	}
	if !w.ds.hasLogs() {
		tips = append(tips[:2], tips[3:]...)
	}
	if y+len(tips)+1 > r.y+r.h {
		return
	}
	putStr(screen, r.x, y, r.w, "Getting around", fg(colInfo).Bold(true), tview.AlignLeft)
	y++
	for _, t := range tips {
		x := text(screen, r.x+1, y, fmt.Sprintf("%-8s", t[0]), fg(colAccent))
		putStr(screen, x, y, max(0, r.x+r.w-x), t[1], fg(colDim), tview.AlignLeft)
		y++
	}
}

func (w *welcome) click(x, y int) *Param {
	if !w.rowsRect.contains(x, y) {
		return nil
	}
	w.sel = w.off + y - w.rowsRect.y
	if w.launch != nil && w.sel < len(w.launch) {
		w.launch[w.sel].run()
		return nil
	}
	return w.selected()
}

// plural formats a count with a noun: "1 parameter", "2 parameters".
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
