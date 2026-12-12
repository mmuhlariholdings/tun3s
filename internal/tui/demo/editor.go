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

var modeNames = [modeCount]string{"value", "Δ", "Δ%", "stock"}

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
		{"=+*%", "edit (M3)"},
		{"?", "help"},
	}
}

func (e *tableEditor) updateTitle() {
	unit := ""
	if e.p.Unit != "" && e.p.Unit != "-" {
		unit = " · " + e.p.Unit
	}
	e.SetTitle(fmt.Sprintf(" %s%s%s · %s · %s%s ", tagText, tview.Escape(e.p.Name), tagInfo+unit, e.p.Dims(), tagAccent, tview.Escape("["+modeNames[e.mode]+"]")))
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
	if w < 10 || h < 4 {
		return
	}
	p := e.p
	rows, cols := p.Rows(), p.Cols()
	oneD := rows == 1 && p.Y.Name == ""

	// Value range for colouring (both grids, so value and stock share a scale).
	lo, hi, maxAbs := math.Inf(1), math.Inf(-1), 0.0
	for r := range rows {
		for c := range cols {
			for _, v := range []float64{p.Cur[r][c], p.Stock[r][c]} {
				lo, hi = math.Min(lo, v), math.Max(hi, v)
			}
			maxAbs = math.Max(maxAbs, math.Abs(p.Cur[r][c]-p.Stock[r][c]))
		}
	}

	// Column widths.
	corner := p.Y.Name + "\\" + p.X.Name
	if oneD {
		corner = p.X.Name
	}
	labelW := len([]rune(corner))
	for _, v := range p.Y.Values {
		labelW = max(labelW, len(trimFloat(v)))
	}
	labelW += 2
	cellW := 6
	for r := range rows {
		for c := range cols {
			cellW = max(cellW, len([]rune(p.Format(p.Cur[r][c])))+2, len([]rune(p.Format(p.Stock[r][c])))+2)
		}
	}
	for _, v := range p.X.Values {
		cellW = max(cellW, len(trimFloat(v))+2)
	}
	if e.mode == modeDeltaPct || e.mode == modeDelta {
		cellW = max(cellW, 8)
	}

	gridH := h - 3 // header row inside, plus two status lines
	visRows := max(1, gridH-1)
	visCols := max(1, (w-labelW)/(cellW+1))

	// Keep the cursor visible.
	if e.row < e.rowOff {
		e.rowOff = e.row
	} else if e.row >= e.rowOff+visRows {
		e.rowOff = e.row - visRows + 1
	}
	if e.col < e.colOff {
		e.colOff = e.col
	} else if e.col >= e.colOff+visCols {
		e.colOff = e.col - visCols + 1
	}

	dimStyle := tcell.StyleDefault.Foreground(colDim).Background(colBG)
	axisStyle := tcell.StyleDefault.Foreground(colAccent).Background(colBG).Bold(true)
	putStr(screen, x0, y0, labelW, corner, dimStyle, tview.AlignLeft)
	for c := e.colOff; c < min(cols, e.colOff+visCols); c++ {
		x := x0 + labelW + (c-e.colOff)*(cellW+1)
		st := axisStyle
		if c == e.col {
			st = st.Underline(true)
		}
		lbl := trimFloat(p.X.Values[c])
		putStr(screen, x, y0, cellW-1-len(lbl), "", axisStyle, tview.AlignLeft)
		putStr(screen, x+cellW-1-len(lbl), y0, len(lbl), lbl, st, tview.AlignLeft)
	}
	for r := e.rowOff; r < min(rows, e.rowOff+visRows); r++ {
		y := y0 + 1 + (r - e.rowOff)
		label := ""
		if !oneD {
			label = trimFloat(p.Y.Values[r])
		}
		st := axisStyle
		if r == e.row {
			st = st.Underline(true)
		}
		pad := max(0, labelW-1-len(label))
		putStr(screen, x0, y, pad, "", axisStyle, tview.AlignLeft)
		putStr(screen, x0+pad, y, len(label), label, st, tview.AlignLeft)
		for c := e.colOff; c < min(cols, e.colOff+visCols); c++ {
			x := x0 + labelW + (c-e.colOff)*(cellW+1)
			cs := e.cellStyle(r, c, lo, hi, maxAbs)
			if r == e.row && c == e.col {
				cs = tcell.StyleDefault.Background(tcell.ColorWhite).Foreground(tcell.ColorBlack).Bold(true)
			}
			putStr(screen, x, y, cellW, e.cellText(r, c)+" ", cs, tview.AlignRight)
		}
	}

	// More-content markers.
	if e.colOff+visCols < cols {
		putStr(screen, x0+w-1, y0, 1, "›", axisStyle, tview.AlignLeft)
	}
	if e.rowOff+visRows < rows {
		putStr(screen, x0, y0+visRows, labelW-1, "⌄", axisStyle, tview.AlignRight)
	}

	// Status: the focused cell.
	cur, stock := p.Cur[e.row][e.col], p.Stock[e.row][e.col]
	where := fmt.Sprintf("%s %s", p.X.Name, trimFloat(p.X.Values[e.col]))
	if !oneD {
		where = fmt.Sprintf("%s %s · %s", p.Y.Name, trimFloat(p.Y.Values[e.row]), where)
	}
	delta := tagDim + "unchanged" + tagReset
	if cur != stock {
		pct := ""
		if stock != 0 {
			pct = fmt.Sprintf(" (%s%%)", signed(fmt.Sprintf("%.1f", (cur-stock)/math.Abs(stock)*100)))
		}
		delta = tagAccent + "Δ " + signed(p.Format(cur-stock)) + pct + tagReset
	}
	unit := p.Unit
	if unit == "-" {
		unit = ""
	}
	status := fmt.Sprintf("%s%s%s  │  value %s%s %s%s  stock %s  %s", tagInfo, where, tagReset, tagText, p.Format(cur), unit, tagReset, p.Format(stock), delta)
	tview.Print(screen, status, x0, y0+h-2, w, tview.AlignLeft, colDim)

	var modes []string
	for i, n := range modeNames {
		if i == e.mode {
			modes = append(modes, tagAccent+tview.Escape("["+n+"]")+tagReset)
		} else {
			modes = append(modes, tagDim+n+tagReset)
		}
	}
	legend := fmt.Sprintf("%smode%s %s  %s(tab)  cell %d/%d · %d/%d  underline = changed%s",
		tagDim, tagReset, strings.Join(modes, " "), tagDim, e.row+1, rows, e.col+1, cols, tagReset)
	tview.Print(screen, legend, x0, y0+h-1, w, tview.AlignLeft, colDim)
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
