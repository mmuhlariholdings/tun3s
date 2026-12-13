package demo

import (
	"fmt"
	"math"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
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
			if t.ed != nil {
				inspectCell(pn, t.ed)
				pn.gap()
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
		pn.kv(p.Y.Name, trimFloat(p.Y.Values[e.row])+axisUnit(p.Y), fg(colText))
	}
	pn.kv(p.X.Name, trimFloat(p.X.Values[e.col])+axisUnit(p.X), fg(colText))
	pn.kv("Value", p.Format(cur)+unit, fg(colText).Bold(true))
	pn.kv("Stock", p.Format(stock)+unit, fg(colText))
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
	if preview {
		pn.line(p.Name, fg(colText).Bold(true))
		meta := p.Kind.String() + " · " + p.Category
		if p.Kind == KindTable {
			meta += " · " + p.Dims()
		}
		pn.line(meta, fg(colDim))
		pn.gap()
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
			pn.kv("Range", p.Format(p.Min)+" – "+p.Format(p.Max)+unit, fg(colText))
		}
	} else {
		pn.kv("Limits", p.Format(p.Min)+" – "+p.Format(p.Max)+unit, fg(colText))
	}
	pn.gap()
	pn.heading("Definition")
	pn.kv("Address", fmt.Sprintf("0x%06X", p.Addr), fg(colText))
	pn.kv("Layout", p.Layout, fg(colText))
	pn.kv("Equation", p.Equation, fg(colText))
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
	var k [3]int
	for _, p := range n.rows {
		if n.groupOf(p) == it.group {
			k[p.Kind]++
		}
	}
	pn.gap()
	for i, label := range []string{"Tables", "Scalars", "Flags"} {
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
