package demo

import (
	"fmt"
	"math"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// Display modes, cycled with Tab (FR-UI-6). Raw values need the real codec (M1).
const (
	modeValue = iota
	modeDelta
	modeDeltaPct
	modeStock
	modeCount
)

var modeNames = [modeCount]string{"Value", "Δ", "Δ%", "Stock"}

// tableEditor shows a table as a heatmap grid (ADR-0009), read-only in the demo.
type tableEditor struct {
	*tview.Box
	p              *Param
	row, col       int
	rowOff, colOff int
	mode           int
	pendingG       bool
}

func newTableEditor(p *Param) *tableEditor {
	e := &tableEditor{Box: tview.NewBox(), p: p}
	e.SetBorder(true).SetBorderColor(colBorder).SetTitleColor(colInfo).SetBackgroundColor(colBG)
	e.updateTitle()
	return e
}

func (e *tableEditor) name() string               { return e.p.Name }
func (e *tableEditor) primitive() tview.Primitive { return e }
func (e *tableEditor) selected() *Param           { return e.p }

func (e *tableEditor) hints() []hint {
	return []hint{
		{"hjkl", "move"},
		{"tab", "cycle mode"},
		{"d", "describe"},
		{"gg/G", "first/last"},
		{"H/L", "row start/end"},
		{"esc", "back"},
	}
}

func (e *tableEditor) updateTitle() {
	unit := ""
	if e.p.Unit != "" && e.p.Unit != "-" {
		unit = " · " + e.p.Unit
	}
	e.SetTitle(fmt.Sprintf(" %s%s%s%s · %s · %s ", tagText, tview.Escape(e.p.Name), tagInfo, unit, e.p.Dims(), e.p.Category))
	e.SetTitleAlign(tview.AlignLeft)
}

func (e *tableEditor) handleKey(s *Shell, ev *tcell.EventKey) bool {
	rows, cols := e.p.Rows(), e.p.Cols()
	g := e.pendingG
	e.pendingG = false
	switch ev.Key() {
	case tcell.KeyLeft:
		e.col--
	case tcell.KeyRight:
		e.col++
	case tcell.KeyUp:
		e.row--
	case tcell.KeyDown:
		e.row++
	case tcell.KeyHome:
		e.col = 0
	case tcell.KeyEnd:
		e.col = cols - 1
	case tcell.KeyTab:
		e.mode = (e.mode + 1) % modeCount
		e.updateTitle()
	case tcell.KeyBacktab:
		e.mode = (e.mode + modeCount - 1) % modeCount
		e.updateTitle()
	case tcell.KeyRune:
		switch r := ev.Rune(); r {
		case 'h':
			e.col--
		case 'l':
			e.col++
		case 'k':
			e.row--
		case 'j':
			e.row++
		case 'H':
			e.col = 0
		case 'L':
			e.col = cols - 1
		case 'G':
			e.row = rows - 1
		case 'g':
			if g {
				e.row = 0
			} else {
				e.pendingG = true
			}
		case '=', '+', '-', '*', '%', '[', ']', 'i', 'S', 'y', 'p', 'r', 'v', 'V', 'u', 'U':
			s.flashWarn(fmt.Sprintf("Editing (%c) arrives in M3. The demo is read-only.", r))
		default:
			return false
		}
	default:
		return false
	}
	e.row = clamp(e.row, 0, rows-1)
	e.col = clamp(e.col, 0, cols-1)
	return true
}

func clamp(v, lo, hi int) int {
	return max(lo, min(v, hi))
}

// cellText returns the text shown for a cell in the current mode.
func (e *tableEditor) cellText(r, c int) string {
	cur, stock := e.p.Cur[r][c], e.p.Stock[r][c]
	switch e.mode {
	case modeDelta:
		if cur == stock {
			return "·"
		}
		return signed(e.p.Format(cur - stock))
	case modeDeltaPct:
		if cur == stock || stock == 0 {
			return "·"
		}
		return signed(fmt.Sprintf("%.1f", (cur-stock)/math.Abs(stock)*100)) + "%"
	case modeStock:
		return e.p.Format(stock)
	default:
		return e.p.Format(cur)
	}
}

func signed(s string) string {
	if strings.HasPrefix(s, "-") {
		return s
	}
	return "+" + s
}

// cellStyle colours a cell: thermal by value (scaled to this table's range),
// or diverging by change in the Δ modes.
func (e *tableEditor) cellStyle(r, c int, lo, hi, maxAbs float64) tcell.Style {
	cur, stock := e.p.Cur[r][c], e.p.Stock[r][c]
	var st tcell.Style
	switch e.mode {
	case modeDelta, modeDeltaPct:
		t := 0.0
		if maxAbs > 0 {
			t = (cur - stock) / maxAbs
		}
		st = deltaStyle(t)
	default:
		v := cur
		if e.mode == modeStock {
			v = stock
		}
		t := 0.5
		if hi > lo {
			t = (v - lo) / (hi - lo)
		}
		st = heatStyle(t)
		if e.mode == modeValue && cur != stock {
			st = st.Underline(true).Bold(true)
		}
	}
	return st
}

func (e *tableEditor) Draw(screen tcell.Screen) {
	e.DrawForSubclass(screen, e)
	x0, y0, w, h := e.GetInnerRect()
	e.drawModeTabs(screen)
	if w < 20 || h < 7 {
		return
	}
	g := e.layoutGrid(w, h-5)
	e.drawToolbar(screen, x0, y0, w, g)
	e.drawGrid(screen, x0, y0+1, g)
	e.drawInspector(screen, x0, y0+h-3, w)
}

// gridLayout holds the sizes and colour ranges computed for one frame.
type gridLayout struct {
	labelW, cellW      int
	visRows, visCols   int
	lo, hi, maxAbs     float64
	yCaption, xCaption string
	oneD               bool
}

func axisCaption(a Axis, arrow string) string {
	if a.Name == "" {
		return ""
	}
	c := a.Name
	if a.Unit != "" && a.Unit != a.Name {
		c += " (" + a.Unit + ")"
	}
	return c + " " + arrow
}

// layoutGrid works out column widths, the visible window and colour ranges,
// and scrolls so the cursor stays visible. gridH counts the header row.
func (e *tableEditor) layoutGrid(w, gridH int) gridLayout {
	p := e.p
	rows, cols := p.Rows(), p.Cols()
	g := gridLayout{oneD: rows == 1 && p.Y.Name == "", lo: math.Inf(1), hi: math.Inf(-1)}
	for r := range rows {
		for c := range cols {
			for _, v := range []float64{p.Cur[r][c], p.Stock[r][c]} {
				g.lo, g.hi = math.Min(g.lo, v), math.Max(g.hi, v)
			}
			g.maxAbs = math.Max(g.maxAbs, math.Abs(p.Cur[r][c]-p.Stock[r][c]))
		}
	}
	g.xCaption = axisCaption(p.X, "→")
	if !g.oneD {
		g.yCaption = axisCaption(p.Y, "↓")
	}
	g.labelW = len([]rune(g.yCaption))
	if !g.oneD {
		for _, v := range p.Y.Values {
			g.labelW = max(g.labelW, len(trimFloat(v)))
		}
	}
	g.labelW += 2
	g.cellW = 6
	for r := range rows {
		for c := range cols {
			g.cellW = max(g.cellW, len([]rune(p.Format(p.Cur[r][c])))+2, len([]rune(p.Format(p.Stock[r][c])))+2)
		}
	}
	for _, v := range p.X.Values {
		g.cellW = max(g.cellW, len(trimFloat(v))+2)
	}
	if e.mode == modeDeltaPct || e.mode == modeDelta {
		g.cellW = max(g.cellW, 8)
	}
	g.visRows = max(1, gridH-1)
	g.visCols = max(1, (w-g.labelW)/(g.cellW+1))

	if e.row < e.rowOff {
		e.rowOff = e.row
	} else if e.row >= e.rowOff+g.visRows {
		e.rowOff = e.row - g.visRows + 1
	}
	if e.col < e.colOff {
		e.colOff = e.col
	} else if e.col >= e.colOff+g.visCols {
		e.colOff = e.col - g.visCols + 1
	}
	return g
}

// drawModeTabs draws the display modes as tabs in the top border, right-aligned.
func (e *tableEditor) drawModeTabs(screen tcell.Screen) {
	x, y, w, _ := e.GetRect()
	border := tcell.StyleDefault.Foreground(colBorder).Background(colBG)
	width := 2
	for _, n := range modeNames {
		width += len([]rune(n)) + 2
	}
	cx := x + w - width - 2
	if cx < x+len([]rune(e.p.Name))+20 {
		return
	}
	screen.SetContent(cx, y, '┤', nil, border)
	cx++
	for i, n := range modeNames {
		st := tcell.StyleDefault.Foreground(colDim).Background(colBG)
		if i == e.mode {
			st = tcell.StyleDefault.Foreground(colTabFG).Background(colAccent).Bold(true)
		}
		label := " " + n + " "
		putStr(screen, cx, y, len([]rune(label)), label, st, tview.AlignLeft)
		cx += len([]rune(label))
	}
	screen.SetContent(cx, y, '├', nil, border)
}

// drawToolbar draws the x-axis caption over the columns and the colour scale.
func (e *tableEditor) drawToolbar(screen tcell.Screen, x0, y, w int, g gridLayout) {
	dim := tcell.StyleDefault.Foreground(colDim).Background(colBG)
	text := tcell.StyleDefault.Foreground(colText).Background(colBG)
	putStr(screen, x0+g.labelW, y, len([]rune(g.xCaption)), g.xCaption, dim, tview.AlignLeft)

	unit := e.p.Unit
	if unit == "-" {
		unit = ""
	}
	var loL, hiL string
	style := heatStyle
	switch e.mode {
	case modeDelta, modeDeltaPct:
		loL, hiL = "−"+e.p.Format(g.maxAbs), "+"+e.p.Format(g.maxAbs)
		style = func(t float64) tcell.Style { return deltaStyle(t*2 - 1) }
	default:
		loL, hiL = e.p.Format(g.lo), e.p.Format(g.hi)
	}
	const barW = 16
	total := len([]rune(loL)) + 1 + barW + 1 + len([]rune(hiL)) + len([]rune(unit)) + 1
	cx := x0 + w - total - 1
	if cx < x0+g.labelW+len([]rune(g.xCaption))+2 {
		return
	}
	putStr(screen, cx, y, len([]rune(loL)), loL, text, tview.AlignLeft)
	cx += len([]rune(loL)) + 1
	for i := range barW {
		st := style(float64(i) / float64(barW-1))
		screen.SetContent(cx+i, y, ' ', nil, st)
	}
	cx += barW + 1
	putStr(screen, cx, y, len([]rune(hiL)), hiL, text, tview.AlignLeft)
	cx += len([]rune(hiL)) + 1
	putStr(screen, cx, y, len([]rune(unit)), unit, dim, tview.AlignLeft)
}

func (e *tableEditor) drawGrid(screen tcell.Screen, x0, y0 int, g gridLayout) {
	p := e.p
	rows, cols := p.Rows(), p.Cols()
	dimStyle := tcell.StyleDefault.Foreground(colDim).Background(colBG)
	axisStyle := tcell.StyleDefault.Foreground(colAccent).Background(colBG).Bold(true)
	putStr(screen, x0, y0, g.labelW, g.yCaption, dimStyle, tview.AlignLeft)
	for c := e.colOff; c < min(cols, e.colOff+g.visCols); c++ {
		x := x0 + g.labelW + (c-e.colOff)*(g.cellW+1)
		st := axisStyle
		if c == e.col {
			st = st.Underline(true)
		}
		lbl := trimFloat(p.X.Values[c])
		putStr(screen, x, y0, g.cellW-1-len(lbl), "", axisStyle, tview.AlignLeft)
		putStr(screen, x+g.cellW-1-len(lbl), y0, len(lbl), lbl, st, tview.AlignLeft)
	}
	for r := e.rowOff; r < min(rows, e.rowOff+g.visRows); r++ {
		y := y0 + 1 + (r - e.rowOff)
		label := ""
		if !g.oneD {
			label = trimFloat(p.Y.Values[r])
		}
		st := axisStyle
		if r == e.row {
			st = st.Underline(true)
		}
		pad := max(0, g.labelW-2-len(label))
		putStr(screen, x0, y, pad, "", axisStyle, tview.AlignLeft)
		putStr(screen, x0+pad, y, len(label), label, st, tview.AlignLeft)
		for c := e.colOff; c < min(cols, e.colOff+g.visCols); c++ {
			x := x0 + g.labelW + (c-e.colOff)*(g.cellW+1)
			cs := e.cellStyle(r, c, g.lo, g.hi, g.maxAbs)
			if r == e.row && c == e.col {
				cs = tcell.StyleDefault.Background(tcell.ColorWhite).Foreground(tcell.ColorBlack).Bold(true)
			}
			putStr(screen, x, y, g.cellW, e.cellText(r, c)+" ", cs, tview.AlignRight)
		}
	}
	// More-content markers.
	if e.colOff+g.visCols < cols {
		_, _, w, _ := e.GetInnerRect()
		putStr(screen, x0+w-1, y0, 1, "›", axisStyle, tview.AlignLeft)
	}
	if e.rowOff+g.visRows < rows {
		putStr(screen, x0, y0+g.visRows, 1, "⌄", axisStyle, tview.AlignLeft)
	}
}

// field is one label/value pair in the inspector.
type field struct {
	label, value string
	style        tcell.Style
}

// drawInspector draws a separator and two rows of aligned label/value columns
// describing the focused cell.
func (e *tableEditor) drawInspector(screen tcell.Screen, x0, y, w int) {
	border := tcell.StyleDefault.Foreground(colBorder).Background(colBG)
	screen.SetContent(x0-1, y, '├', nil, border)
	for i := range w {
		screen.SetContent(x0+i, y, '─', nil, border)
	}
	screen.SetContent(x0+w, y, '┤', nil, border)

	p := e.p
	text := tcell.StyleDefault.Foreground(colText).Background(colBG)
	dim := tcell.StyleDefault.Foreground(colDim).Background(colBG)
	accent := tcell.StyleDefault.Foreground(colAccent).Background(colBG).Bold(true)
	info := tcell.StyleDefault.Foreground(colInfo).Background(colBG)
	unit := ""
	if p.Unit != "" && p.Unit != "-" {
		unit = " " + p.Unit
	}
	cur, stock := p.Cur[e.row][e.col], p.Stock[e.row][e.col]
	where := fmt.Sprintf("%s %s", p.X.Name, trimFloat(p.X.Values[e.col]))
	if p.Rows() > 1 || p.Y.Name != "" {
		where = fmt.Sprintf("%s %s · %s", p.Y.Name, trimFloat(p.Y.Values[e.row]), where)
	}
	delta := field{"Change", "unchanged", dim}
	if cur != stock {
		v := signed(p.Format(cur-stock)) + unit
		if stock != 0 {
			v += "  " + signed(fmt.Sprintf("%.1f", (cur-stock)/math.Abs(stock)*100)) + "%"
		}
		delta = field{"Change", v, accent}
	}
	changes := field{"Changed", "no cells", dim}
	if n := p.ChangedCells(); n > 0 {
		changes = field{"Changed", fmt.Sprintf("%d of %d cells", n, p.Rows()*p.Cols()), text}
	}
	cols := [][2]field{
		{{"Cell", where, info}, changes},
		{{"Value", p.Format(cur) + unit, text.Bold(true)}, {"Stock", p.Format(stock) + unit, text}},
		{delta, {"Limits", p.Format(p.Min) + " – " + p.Format(p.Max) + unit, text}},
	}
	cx := x0 + 1
	for _, col := range cols {
		lw, vw := 0, 0
		for _, f := range col {
			lw = max(lw, len([]rune(f.label)))
			vw = max(vw, len([]rune(f.value)))
		}
		for i, f := range col {
			if cx+lw+2 >= x0+w {
				break
			}
			putStr(screen, cx, y+1+i, lw, f.label, dim, tview.AlignLeft)
			putStr(screen, cx+lw+2, y+1+i, min(vw, x0+w-cx-lw-2), f.value, f.style, tview.AlignLeft)
		}
		cx += lw + 2 + vw + 4
	}
}

// putStr writes s into a field of width w with a single style, padding to w.
func putStr(screen tcell.Screen, x, y, w int, s string, st tcell.Style, align int) {
	runes := []rune(s)
	if len(runes) > w {
		runes = runes[:w]
	}
	pad := w - len(runes)
	start := x
	if align == tview.AlignRight {
		start = x + pad
	}
	for i := range w {
		screen.SetContent(x+i, y, ' ', nil, st)
	}
	for i, r := range runes {
		screen.SetContent(start+i, y, r, nil, st)
	}
}
