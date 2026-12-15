package workbench

import (
	"fmt"
	"math"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/edit"
)

// Display modes (FR-UI-6). Raw values are a separate switch (tableEditor.raw).
const (
	modeValue = iota
	modeDelta
	modeDeltaPct
	modeStock
	modeCount
)

var modeNames = [modeCount]string{"Value", "Δ", "Δ%", "Stock"}

// tableEditor shows a table as a heatmap grid (ADR-0009). Read-only in the demo.
type tableEditor struct {
	p              *Param
	row, col       int
	rowOff, colOff int
	mode           int
	raw            bool // show the stored integers instead of engineering values
	pendingG       bool

	// The datalog overlay (overlay.go): its mode and the binned log.
	ov    int
	ovRes *app.OverlayResult

	// marks are the cells proposals name, set by the shell before each
	// draw (proposals.go).
	marks map[edit.Cell]cellMark

	plot  bool // the line plot below the grid (P; plot.go)
	width int  // of the content area, from the last draw

	// A range selection runs from the anchor to the cursor.
	selecting        bool
	anchorR, anchorC int

	// Set while drawing, for mouse hits.
	g         gridLayout
	gridX     int // x of the first visible column
	gridY     int // y of the first visible row
	modeRects [modeCount]rect
}

func newTableEditor(p *Param) *tableEditor { return &tableEditor{p: p, plot: p.Rows() == 1} }

// cur and stock are a cell's values as shown: engineering or raw.
func (e *tableEditor) cur(r, c int) float64 {
	if e.raw {
		return e.p.CurRawGrid[r][c]
	}
	return e.p.Cur[r][c]
}

func (e *tableEditor) stock(r, c int) float64 {
	if e.raw {
		return e.p.StockRawGrid[r][c]
	}
	return e.p.Stock[r][c]
}

// format formats a value as shown: with the parameter's decimals, or as the
// stored number in raw mode.
func (e *tableEditor) format(v float64) string {
	if e.raw {
		return trimFloat(v)
	}
	return e.p.Format(v)
}

// selection is the selected range, or the cell under the cursor.
func (e *tableEditor) selection() edit.Selection {
	if !e.selecting {
		return edit.Single(e.row, e.col)
	}
	return edit.Rect(e.anchorR, e.anchorC, e.row, e.col)
}

// selectFrom starts a selection at r, c, unless one is already running.
func (e *tableEditor) selectFrom(r, c int) {
	if !e.selecting {
		e.selecting, e.anchorR, e.anchorC = true, r, c
	}
}

func (e *tableEditor) handleKey(ev *tcell.EventKey) (used bool, msg string) {
	rows, cols := e.p.Rows(), e.p.Cols()
	g := e.pendingG
	e.pendingG = false
	if ev.Modifiers()&tcell.ModShift != 0 {
		switch ev.Key() {
		case tcell.KeyLeft, tcell.KeyRight, tcell.KeyUp, tcell.KeyDown:
			e.selectFrom(e.row, e.col)
		default:
		}
	}
	switch ev.Key() {
	case tcell.KeyCtrlV:
		e.selecting, e.anchorR, e.anchorC = true, 0, e.col
		e.row = rows - 1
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
	case tcell.KeyPgUp:
		e.row -= max(1, e.g.visRows-1)
	case tcell.KeyPgDn:
		e.row += max(1, e.g.visRows-1)
	case tcell.KeyRune:
		switch r := ev.Rune(); {
		case r == 'h':
			e.col--
		case r == 'l':
			e.col++
		case r == 'k':
			e.row--
		case r == 'j':
			e.row++
		case r == 'H':
			e.col = 0
		case r == 'L':
			e.col = cols - 1
		case r == 'G':
			e.row = rows - 1
		case r == 'g':
			if g {
				e.row = 0
			} else {
				e.pendingG = true
			}
		case r == 'a' && g:
			e.selecting, e.anchorR, e.anchorC = true, 0, 0
			e.row, e.col = rows-1, cols-1
		case r == 'v':
			if e.selecting {
				e.selecting = false
			} else {
				e.selectFrom(e.row, e.col)
			}
		case r == 'V':
			e.selecting, e.anchorR, e.anchorC = true, e.row, 0
			e.col = cols - 1
		case r == 'P':
			e.plot = !e.plot
		case r == 'm':
			e.mode = (e.mode + 1) % modeCount
		case r == 'M':
			e.mode = (e.mode + modeCount - 1) % modeCount
		case r >= '1' && r <= '4':
			e.mode = int(r - '1')
		default:
			return false, ""
		}
	default:
		return false, ""
	}
	e.row = clamp(e.row, 0, rows-1)
	e.col = clamp(e.col, 0, cols-1)
	return true, ""
}

// cellText returns the text shown for a cell in the current mode.
func (e *tableEditor) cellText(r, c int) string {
	if oc := e.ovCell(r, c); oc != nil {
		return e.ovText(oc)
	}
	cur, stock := e.cur(r, c), e.stock(r, c)
	switch e.mode {
	case modeDelta:
		if cur == stock {
			return "·"
		}
		return signed(e.format(cur - stock))
	case modeDeltaPct:
		if cur == stock || stock == 0 {
			return "·"
		}
		return signed(fmt.Sprintf("%.1f", (cur-stock)/math.Abs(stock)*100)) + "%"
	case modeStock:
		return e.format(stock)
	default:
		return e.format(cur)
	}
}

func signed(s string) string {
	if strings.HasPrefix(s, "-") {
		return s
	}
	return "+" + s
}

func trimFloat(v float64) string {
	if v == math.Trunc(v) {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%g", v)
}

// cellStyle colours a cell: on the heatmap by value, or diverging by change in the Δ
// modes. Changed cells are also underlined, so colour is never the only cue.
func (e *tableEditor) cellStyle(r, c int, g gridLayout) tcell.Style {
	cur, stock := e.cur(r, c), e.stock(r, c)
	var st tcell.Style
	switch e.mode {
	case modeDelta, modeDeltaPct:
		t := 0.0
		if g.maxAbs > 0 {
			t = (cur - stock) / g.maxAbs
		}
		st = deltaStyle(t)
	default:
		v := cur
		if e.mode == modeStock {
			v = stock
		}
		t := 0.5
		if g.hi > g.lo {
			t = (v - g.lo) / (g.hi - g.lo)
		}
		st = heatStyle(t)
		if e.mode == modeValue && cur != stock && e.ov == ovOff {
			st = st.Underline(true).Bold(true)
		}
	}
	// With an overlay the underline marks cells with samples instead
	// (ADR-0009), bold where they are dense.
	if oc := e.ovCell(r, c); oc != nil && oc.Hits > 0 {
		st = st.Underline(true)
		if oc.Hits*2 >= e.ovRes.MaxHits() {
			st = st.Bold(true)
		}
	}
	return st
}

// colGap is the space between cells. Cells carry their own padding, so the
// heatmap reads as one surface.
const colGap = 0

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

// layout works out column widths, the visible window and colour ranges, and
// scrolls so the cursor stays visible.
func (e *tableEditor) layout(w, gridH int) gridLayout {
	p := e.p
	rows, cols := p.Rows(), p.Cols()
	g := gridLayout{oneD: rows == 1 && p.Y.Name == "", lo: math.Inf(1), hi: math.Inf(-1)}
	for r := range rows {
		for c := range cols {
			for _, v := range []float64{e.cur(r, c), e.stock(r, c)} {
				g.lo, g.hi = math.Min(g.lo, v), math.Max(g.hi, v)
			}
			g.maxAbs = math.Max(g.maxAbs, math.Abs(e.cur(r, c)-e.stock(r, c)))
		}
	}
	g.xCaption = axisCaption(p.X, "→")
	if !g.oneD {
		g.yCaption = axisCaption(p.Y, "↓")
	}
	g.labelW = textWidth(g.yCaption)
	if !g.oneD {
		for i := range p.Y.Len() {
			g.labelW = max(g.labelW, textWidth(p.Y.Label(i)))
		}
	}
	g.labelW += 2
	g.cellW = 5
	for r := range rows {
		for c := range cols {
			g.cellW = max(g.cellW, textWidth(e.format(e.cur(r, c)))+2, textWidth(e.format(e.stock(r, c)))+2)
		}
	}
	for i := range p.X.Len() {
		g.cellW = max(g.cellW, textWidth(p.X.Label(i))+2)
	}
	if e.mode == modeDeltaPct || e.mode == modeDelta {
		g.cellW = max(g.cellW, 8)
	}
	if e.ov != ovOff {
		for r := range rows {
			for c := range cols {
				if oc := e.ovCell(r, c); oc != nil {
					g.cellW = max(g.cellW, textWidth(e.ovText(oc))+2)
				}
			}
		}
	}
	g.visRows = max(1, gridH)
	g.visCols = max(1, (w-g.labelW)/(g.cellW+colGap))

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

// draw renders the editor into the content area r.
func (e *tableEditor) draw(screen tcell.Screen, r rect) {
	if r.w < 20 || r.h < 6 {
		return
	}
	e.width = r.w
	ph := e.plotHeight(r.h - 4)
	gridH := r.h - 4
	if ph > 0 {
		gridH -= ph + 1
	}
	g := e.layout(r.w, gridH)
	e.g = g
	e.drawToolbar(screen, r, g)
	putStr(screen, r.x+g.labelW, r.y+2, textWidth(g.xCaption), g.xCaption, fg(colDim), tview.AlignLeft)
	e.drawGrid(screen, r.x, r.y+3, r.w, g)
	if ph > 0 {
		e.drawPlot(screen, r.x, e.gridY+min(e.p.Rows(), g.visRows)+1, ph, g)
	}
}

// drawToolbar draws the display-mode switcher and the colour scale.
func (e *tableEditor) drawToolbar(screen tcell.Screen, r rect, g gridLayout) {
	x := r.x
	for i, n := range modeNames {
		label := " " + n + " "
		st := fgbg(colDim, colHeaderBG)
		if i == e.mode {
			st = fgbg(colTabFG, colAccent).Bold(true)
		}
		e.modeRects[i] = rect{x, r.y, textWidth(label), 1}
		x = text(screen, x, r.y, label, st)
	}

	unit := e.p.Unit
	if unit == "-" {
		unit = ""
	}
	if e.raw {
		x = text(screen, x+1, r.y, " raw ", fgbg(colTabFG, colInfo).Bold(true))
		unit = ""
	}
	if e.p.Locked {
		x = text(screen, x+1, r.y, " locked ", fgbg(colTabFG, colAccent).Bold(true))
	}
	if e.ov != ovOff && e.ovRes != nil {
		x = text(screen, x+1, r.y, " ◆ "+ovNames[e.ov]+" ", fgbg(colTabFG, colOK).Bold(true))
	}
	var loL, hiL string
	style := heatStyle
	switch e.mode {
	case modeDelta, modeDeltaPct:
		loL, hiL = "−"+e.format(g.maxAbs), "+"+e.format(g.maxAbs)
		style = func(t float64) tcell.Style { return deltaStyle(t*2 - 1) }
	default:
		loL, hiL = e.format(g.lo), e.format(g.hi)
	}
	const barW = 16
	total := textWidth(loL) + 1 + barW + 1 + textWidth(hiL) + 1 + textWidth(unit)
	cx := r.x + r.w - total
	if cx < x+2 {
		return
	}
	cx = text(screen, cx, r.y, loL+" ", fg(colText))
	for i := range barW {
		ch, st := scaleCell(float64(i)/float64(barW-1), style)
		screen.SetContent(cx+i, r.y, ch, nil, st)
	}
	cx = text(screen, cx+barW, r.y, " "+hiL+" ", fg(colText))
	text(screen, cx, r.y, unit, fg(colDim))
}

func (e *tableEditor) drawGrid(screen tcell.Screen, x0, y0, w int, g gridLayout) {
	p := e.p
	rows, cols := p.Rows(), p.Cols()
	axisSt := fg(colAccent).Bold(true)
	sel := e.selection()
	putStr(screen, x0, y0, g.labelW, g.yCaption, fg(colDim), tview.AlignLeft)
	e.gridX, e.gridY = x0+g.labelW, y0+1
	for c := e.colOff; c < min(cols, e.colOff+g.visCols); c++ {
		x := e.gridX + (c-e.colOff)*(g.cellW+colGap)
		st := axisSt
		if c == e.col {
			st = st.Underline(true)
		}
		lbl := p.X.Label(c)
		text(screen, x+g.cellW-1-textWidth(lbl), y0, lbl, st)
	}
	for r := e.rowOff; r < min(rows, e.rowOff+g.visRows); r++ {
		y := e.gridY + r - e.rowOff
		if !g.oneD {
			lbl := p.Y.Label(r)
			st := axisSt
			if r == e.row {
				st = st.Underline(true)
			}
			text(screen, x0+g.labelW-2-textWidth(lbl), y, lbl, st)
		}
		for c := e.colOff; c < min(cols, e.colOff+g.visCols); c++ {
			x := e.gridX + (c-e.colOff)*(g.cellW+colGap)
			cs := e.cellStyle(r, c, g)
			if e.selecting && sel.Contains(r, c) {
				cs = cs.Background(colSelectBG).Foreground(colText)
			}
			if r == e.row && c == e.col {
				cs = fgbg(colCursorFG, colCursorBG).Bold(true)
			}
			putStr(screen, x, y, g.cellW, e.cellText(r, c)+" ", cs, tview.AlignRight)
			if m, ok := e.marks[edit.Cell{Row: r, Col: c}]; ok {
				drawMark(screen, x, y, m)
			}
		}
	}
	if e.colOff+g.visCols < cols {
		text(screen, x0+w-1, y0, "›", axisSt)
	}
	if e.colOff > 0 {
		text(screen, e.gridX-1, y0, "‹", axisSt)
	}
	if e.rowOff+g.visRows < rows {
		text(screen, x0, e.gridY+g.visRows-1, "⌄", axisSt)
	}
}

// click handles a mouse click on the toolbar or the grid.
func (e *tableEditor) click(x, y int) {
	for i, r := range e.modeRects {
		if r.contains(x, y) {
			e.mode = i
			return
		}
	}
	if y < e.gridY || x < e.gridX || e.g.cellW == 0 {
		return
	}
	c := e.colOff + (x-e.gridX)/(e.g.cellW+colGap)
	r := e.rowOff + y - e.gridY
	if r < e.p.Rows() && c < e.p.Cols() && r < e.rowOff+e.g.visRows && c < e.colOff+e.g.visCols {
		e.row, e.col = r, c
	}
}

// where describes the focused cell by its axis breakpoints.
func (e *tableEditor) where() string {
	p := e.p
	s := fmt.Sprintf("%s %s", p.X.Name, p.X.Label(e.col))
	if p.Rows() > 1 || p.Y.Name != "" {
		s = fmt.Sprintf("%s %s · %s", p.Y.Name, p.Y.Label(e.row), s)
	}
	return s
}

func unitSuffix(p *Param) string {
	if p.Unit == "" || p.Unit == "-" {
		return ""
	}
	return " " + p.Unit
}

// changeText formats cur against stock: "+51 hPa  +3.0%", or "" if unchanged.
func changeText(p *Param, cur, stock float64) string {
	if cur == stock {
		return ""
	}
	s := signed(p.Format(cur-stock)) + unitSuffix(p)
	if stock != 0 {
		s += "  " + signed(fmt.Sprintf("%.1f", (cur-stock)/math.Abs(stock)*100)) + "%"
	}
	return s
}

// drawCard renders a scalar or flag as a card in the content area.
func drawCard(screen tcell.Screen, r rect, p *Param) {
	if r.w < 20 || r.h < 6 {
		return
	}
	y := r.y
	unit := unitSuffix(p)
	switch p.Kind {
	case KindScalar:
		putStr(screen, r.x, y, r.w, "Value", fg(colDim), tview.AlignLeft)
		st := fg(colText).Bold(true)
		if p.Modified() {
			st = fg(colAccent).Bold(true)
		}
		text(screen, r.x, y+1, p.Format(p.CurVal)+unit, st)
		field(screen, r.x, y+3, r.w, 9, "Stock", p.Format(p.StockVal)+unit, fg(colText))
		if ch := changeText(p, p.CurVal, p.StockVal); ch != "" {
			field(screen, r.x, y+4, r.w, 9, "Change", ch, fg(colAccent))
		} else {
			field(screen, r.x, y+4, r.w, 9, "Change", "unchanged", fg(colDim))
		}
		if p.HasRaw() {
			field(screen, r.x, y+5, r.w, 9, "Raw", rawText(p.CurRaw, p.StockRaw), fg(colDim))
			y++
		}
		drawRangeBar(screen, r.x, y+6, min(r.w, 60), p)
		y += 8
	case KindFlag:
		putStr(screen, r.x, y, r.w, "State", fg(colDim), tview.AlignLeft)
		on, off := fgbg(colDim, colHeaderBG), fgbg(colDim, colHeaderBG)
		if p.CurOn {
			on = fgbg(colTabFG, colOK).Bold(true)
		} else {
			off = fgbg(colTabFG, colDim).Bold(true)
		}
		x := text(screen, r.x, y+1, "  On  ", on)
		text(screen, x, y+1, "  Off  ", off)
		field(screen, r.x, y+3, r.w, 9, "Stock", onOff(p.StockOn), fg(colText))
		if p.CurOn != p.StockOn {
			field(screen, r.x, y+4, r.w, 9, "Change", onOff(p.StockOn)+" → "+onOff(p.CurOn), fg(colAccent))
		} else {
			field(screen, r.x, y+4, r.w, 9, "Change", "unchanged", fg(colDim))
		}
		if p.HasRaw() {
			field(screen, r.x, y+5, r.w, 9, "Raw", rawText(p.CurRaw, p.StockRaw)+fmt.Sprintf("  (mask 0x%X)", p.Mask), fg(colDim))
			y++
		}
		y += 6
	}
	for _, l := range wrap(p.Desc, min(r.w, 60)) {
		if y >= r.y+r.h {
			return
		}
		putStr(screen, r.x, y, r.w, l, fg(colDim), tview.AlignLeft)
		y++
	}
	if p.ReadOnly != "" {
		y++
		for _, l := range wrap("Read-only: "+p.ReadOnly+".", min(r.w, 60)) {
			if y >= r.y+r.h {
				return
			}
			putStr(screen, r.x, y, r.w, l, fg(colAccent), tview.AlignLeft)
			y++
		}
		return
	}
	if p.Locked && y+1 < r.y+r.h {
		putStr(screen, r.x, y+1, r.w, "Locked: edits are refused until you unlock it (Ctrl+P, lock).", fg(colAccent), tview.AlignLeft)
	}
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// drawRangeBar draws min ━━━●━━ max with the value marked, and stock as ┊.
func drawRangeBar(screen tcell.Screen, x, y, w int, p *Param) {
	lo, hi := p.Format(p.Min), p.Format(p.Max)
	barW := w - textWidth(lo) - textWidth(hi) - 2
	if barW < 5 || p.Max <= p.Min {
		return
	}
	pos := func(v float64) int {
		return clamp(int(math.Round((v-p.Min)/(p.Max-p.Min)*float64(barW-1))), 0, barW-1)
	}
	cx := text(screen, x, y, lo+" ", fg(colDim))
	for i := range barW {
		screen.SetContent(cx+i, y, '━', nil, fg(colQuiet))
	}
	screen.SetContent(cx+pos(p.StockVal), y, '┊', nil, fg(colDim))
	screen.SetContent(cx+pos(p.CurVal), y, '●', nil, fg(colAccent))
	text(screen, cx+barW+1, y, hi, fg(colDim))
}

// rawText is a raw value, with stock's when it differs: "13000 (stock 12345)".
func rawText(cur, stock float64) string {
	if cur == stock {
		return trimFloat(cur)
	}
	return trimFloat(cur) + " (stock " + trimFloat(stock) + ")"
}
