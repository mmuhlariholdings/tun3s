package workbench

import (
	"fmt"
	"math"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
	"github.com/mmuhlariholdings/tun3s/internal/tui/logview"
)

// pen writes inspector content top to bottom and stops at the bottom edge.
type pen struct {
	screen tcell.Screen
	x, y   int
	w      int
	bottom int
}

const labelW = 10

func (p *pen) full() bool { return p.y >= p.bottom }

func (p *pen) heading(s string) {
	if p.y > p.bottom-2 {
		p.y = p.bottom
		return
	}
	putStr(p.screen, p.x, p.y, p.w, s, fg(colInfo).Bold(true), tview.AlignLeft)
	p.y++
}

func (p *pen) kv(label, value string, st tcell.Style) {
	if p.full() {
		return
	}
	field(p.screen, p.x, p.y, p.w, labelW, label, value, st)
	p.y++
}

func (p *pen) line(s string, st tcell.Style) {
	if p.full() {
		return
	}
	putStr(p.screen, p.x, p.y, p.w, s, st, tview.AlignLeft)
	p.y++
}

func (p *pen) gap() { p.y++ }

func (p *pen) wrapped(s string, st tcell.Style) {
	for _, l := range wrap(s, p.w) {
		p.line(l, st)
	}
}

// drawInspector shows details for whatever has focus: the cell under the
// cursor, the open parameter, or the parameter or group selected in a list.
func (s *Shell) drawInspector(screen tcell.Screen, r rect) {
	panel(screen, r, false, colBG)
	panelTitle(screen, r.x+1, r.y, "Inspector", fg(colDim))
	in := r.inner()
	pn := &pen{screen: screen, x: in.x, y: in.y, w: in.w, bottom: in.y + in.h}

	if s.focus == focusMain {
		if t := s.activeTab(); t != nil {
			if t.lv != nil {
				inspectFindings(pn, t.fd)
				inspectLogView(pn, t.lv)
				return
			}
			if t.lc != nil {
				inspectLearn(pn, t.lc)
				return
			}
			if t.ai != nil {
				inspectAI(pn, t.ai)
				return
			}
			if t.pv != nil {
				s.inspectProposal(pn, t.pv)
				return
			}
			if t.pg != nil {
				s.inspectProgramme(pn, t.pg)
				return
			}
			if t.mv != nil {
				inspectMissions(pn, s.ms, t.mv)
				return
			}
			if t.ed != nil {
				inspectCell(pn, t.ed)
				inspectMark(pn, t.ed)
				pn.gap()
				if t.ed.ovCell(t.ed.row, t.ed.col) != nil {
					inspectOverlay(pn, t.ed, s.ov.log)
					pn.gap()
				}
			}
			inspectParam(pn, t.p, false)
			return
		}
		if p := s.welcome.selected(); p != nil {
			inspectParam(pn, p, true)
			return
		}
	}
	it, ok := s.nav.current()
	switch {
	case !ok:
		pn.line("Nothing selected.", fg(colDim))
	case it.p == nil:
		inspectGroup(pn, s.nav, it)
	default:
		inspectParam(pn, it.p, true)
	}
}

func inspectCell(pn *pen, e *tableEditor) {
	p := e.p
	cur, stock := p.Cur[e.row][e.col], p.Stock[e.row][e.col]
	unit := unitSuffix(p)
	pn.heading("Cell")
	if p.Rows() > 1 || p.Y.Name != "" {
		pn.kv(p.Y.Name, p.Y.Label(e.row)+axisUnit(p.Y), fg(colText))
	}
	pn.kv(p.X.Name, p.X.Label(e.col)+axisUnit(p.X), fg(colText))
	pn.kv("Value", p.Format(cur)+unit, fg(colText).Bold(true))
	pn.kv("Stock", p.Format(stock)+unit, fg(colText))
	if p.CurRawGrid != nil {
		pn.kv("Raw", rawText(p.CurRawGrid[e.row][e.col], p.StockRawGrid[e.row][e.col]), fg(colDim))
	}
	if ch := changeText(p, cur, stock); ch != "" {
		pn.kv("Change", ch, fg(colAccent).Bold(true))
	} else {
		pn.kv("Change", "unchanged", fg(colDim))
	}
}

func axisUnit(a Axis) string {
	if a.Unit == "" || a.Unit == a.Name {
		return ""
	}
	return " " + a.Unit
}

// inspectParam describes a parameter; preview adds a small heatmap or value.
func inspectParam(pn *pen, p *Param, preview bool) {
	unit := unitSuffix(p)
	if p.Kind == KindLog {
		pn.line(p.Name, fg(colText).Bold(true))
		pn.line("log · "+p.Log.Name, fg(colDim))
		pn.gap()
		inspectFrame(pn, p.Log)
		pn.gap()
		pn.heading("Channels")
		for _, c := range p.Log.Channels {
			pn.kv(c.Name, c.Unit, fg(colDim))
		}
		pn.gap()
		pn.wrapped(p.Desc, fg(colDim))
		return
	}
	if preview {
		pn.line(p.Name, fg(colText).Bold(true))
		meta := p.Kind.String() + " · " + p.Category
		if p.Kind == KindTable {
			meta += " · " + p.Dims()
		}
		pn.line(meta, fg(colDim))
		pn.gap()
	}
	if p.Err != "" {
		pn.heading("Can't read")
		pn.wrapped(p.Err, fg(colError))
		pn.gap()
		inspectDefinition(pn, p)
		return
	}
	switch p.Kind {
	case KindTable:
		if preview {
			miniHeatmap(pn, p)
			pn.gap()
		}
		pn.heading("Table")
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, row := range p.Cur {
			for _, v := range row {
				lo, hi = math.Min(lo, v), math.Max(hi, v)
			}
		}
		pn.kv("Size", p.Dims(), fg(colText))
		pn.kv("Range", p.Format(lo)+" – "+p.Format(hi)+unit, fg(colText))
		if n := p.ChangedCells(); n > 0 {
			pn.kv("Changed", fmt.Sprintf("%d of %d cells", n, p.Rows()*p.Cols()), fg(colAccent))
			pn.kv("Max Δ", signed(p.Format(p.MaxDelta()))+unit, fg(colAccent))
		} else {
			pn.kv("Changed", "none", fg(colDim))
		}
	case KindScalar:
		if preview {
			st := fg(colText).Bold(true)
			if p.Modified() {
				st = fg(colAccent).Bold(true)
			}
			pn.kv("Value", p.Format(p.CurVal)+unit, st)
			pn.kv("Stock", p.Format(p.StockVal)+unit, fg(colText))
			if ch := changeText(p, p.CurVal, p.StockVal); ch != "" {
				pn.kv("Change", ch, fg(colAccent))
			}
			pn.gap()
		}
	case KindFlag:
		if preview {
			pn.kv("State", onOff(p.CurOn), fg(colText).Bold(true))
			pn.kv("Stock", onOff(p.StockOn), fg(colText))
			pn.gap()
		}
	}
	if p.Kind != KindTable {
		pn.heading("Limits")
		if p.Kind == KindFlag {
			pn.kv("Mask", fmt.Sprintf("0x%02X", p.Mask), fg(colText))
		} else {
			pn.kv("Range", limitsText(p), fg(colText))
		}
	} else {
		pn.kv("Limits", limitsText(p), fg(colText))
	}
	pn.gap()
	inspectDefinition(pn, p)
	if p.Desc != "" {
		pn.gap()
	}
	inspectExplain(pn, p)
}

func inspectDefinition(pn *pen, p *Param) {
	pn.heading("Definition")
	if p.ID != "" {
		pn.kv("ID", p.ID, fg(colText))
	}
	pn.kv("Address", fmt.Sprintf("0x%06X", p.Addr), fg(colText))
	pn.kv("Layout", p.Layout, fg(colText))
	pn.kv("Equation", p.Equation, fg(colText))
	if p.ReadOnly != "" {
		pn.kv("Writable", "no", fg(colAccent))
		pn.wrapped(p.ReadOnly, fg(colDim))
	}
	pn.gap()
	pn.wrapped(p.Desc, fg(colDim))
}

// miniHeatmap draws a table as colour blocks, two cells wide per column.
func miniHeatmap(pn *pen, p *Param) {
	cols := p.Cols()
	cw := 2
	if cols*cw > pn.w {
		cw = 1
	}
	if cols*cw > pn.w {
		return
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, row := range p.Cur {
		for _, v := range row {
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
	}
	rows := min(p.Rows(), max(1, (pn.bottom-pn.y)/3))
	for r := range rows {
		if pn.full() {
			return
		}
		for c := range cols {
			t := 0.5
			if hi > lo {
				t = (p.Cur[r][c] - lo) / (hi - lo)
			}
			mark := ""
			if p.Cur[r][c] != p.Stock[r][c] {
				mark = "•"
			}
			putStr(pn.screen, pn.x+c*cw, pn.y, cw, mark, heatStyle(t), tview.AlignLeft)
		}
		pn.y++
	}
	if rows < p.Rows() {
		pn.line(fmt.Sprintf("… %d more rows", p.Rows()-rows), fg(colDim))
	}
}

func inspectGroup(pn *pen, n *navigator, it navItem) {
	pn.line(it.group, fg(colAccent).Bold(true))
	var k [4]int
	for _, p := range n.rows {
		if n.groupOf(p) == it.group {
			k[p.Kind]++
		}
	}
	pn.gap()
	for i, label := range []string{"Tables", "Scalars", "Flags", "Logs"} {
		if k[i] > 0 {
			pn.kv(label, fmt.Sprint(k[i]), fg(colText))
		}
	}
	if it.modified > 0 {
		pn.kv("Changed", fmt.Sprint(it.modified), fg(colAccent))
	}
	pn.gap()
	pn.wrapped("Enter folds or unfolds the group. o changes how parameters are grouped.", fg(colDim))
}

// inspectLogView is the log viewer's readout: every shown channel at the
// cursor, the focused channel over the visible window, and the log itself.
func inspectLogView(pn *pen, v *logview.View) {
	pn.heading("Cursor  " + v.CursorTime())
	for _, r := range v.Readings() {
		if pn.full() {
			return
		}
		bg := colBG
		if r.Focused {
			bg = colSelectLo
		}
		putStr(pn.screen, pn.x, pn.y, pn.w, "", fgbg(colText, bg), tview.AlignLeft)
		x := text(pn.screen, pn.x, pn.y, "● ", fgbg(r.Color, bg))
		val := "–"
		if r.OK {
			val = r.Value + unitText(r.Unit)
		}
		vw := textWidth(val)
		putStr(pn.screen, x, pn.y, max(0, pn.w-2-vw-1), r.Name, fgbg(colText, bg), tview.AlignLeft)
		putStr(pn.screen, pn.x+pn.w-vw, pn.y, vw, val, fgbg(r.Color, bg).Bold(true), tview.AlignRight)
		pn.y++
	}
	if len(v.Sel) == 0 {
		pn.line("No channels shown. c chooses.", fg(colDim))
	}
	pn.gap()
	if c := v.Focused(); c != nil {
		if lo, hi, mean, ok := v.WindowStats(); ok {
			pn.heading("Window · " + c.Name)
			pn.kv("Min", lo+unitText(c.Unit), fg(colText))
			pn.kv("Max", hi+unitText(c.Unit), fg(colText))
			pn.kv("Mean", mean+unitText(c.Unit), fg(colText))
			pn.kv("Span", v.FormatTime(v.T1-v.T0, 1), fg(colText))
			pn.gap()
		}
	}
	inspectFrame(pn, v.F)
}

func inspectFrame(pn *pen, f *datalog.Frame) {
	pn.heading("Log")
	pn.kv("File", f.Name, fg(colText))
	pn.kv("Samples", fmt.Sprint(f.Len()), fg(colText))
	if !f.TimeSynthetic {
		pn.kv("Length", fmt.Sprintf("%.1f s", f.Duration()), fg(colText))
		if f.Len() > 1 && f.Duration() > 0 {
			pn.kv("Rate", fmt.Sprintf("%.0f Hz", float64(f.Len()-1)/f.Duration()), fg(colText))
		}
	}
	pn.kv("Channels", fmt.Sprint(len(f.Channels)), fg(colText))
	if len(f.Warnings) > 0 {
		pn.gap()
		pn.heading("Import notes")
		for _, w := range f.Warnings {
			pn.wrapped("· "+w, fg(colDim))
		}
	}
}

// limitsText is "lo – hi unit", or "none" when the parameter has no limits.
func limitsText(p *Param) string {
	if p.Max <= p.Min {
		return "none"
	}
	return p.Format(p.Min) + " – " + p.Format(p.Max) + unitSuffix(p)
}
