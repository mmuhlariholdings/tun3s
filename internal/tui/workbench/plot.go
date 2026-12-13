package workbench

import (
	"math"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/tui/braille"
)

// The table plot (FR-UI-7, ADR-0009): a braille line of one row's values
// below the grid, with stock as a dim second line. One-row tables show it
// by default; P toggles it, and in a table with rows it follows the cursor.

// plotRow is the row the plot shows.
func (e *tableEditor) plotRow() int {
	if e.p.Rows() == 1 {
		return 0
	}
	return e.row
}

// plotHeight is how many lines the plot takes (its caption included) out
// of h lines below the toolbar and captions, or 0 when it is off or there
// isn't room.
func (e *tableEditor) plotHeight(h int) int {
	if !e.plot {
		return 0
	}
	rows := e.p.Rows()
	ph := min(9, h-min(rows, 3)-2) // keep a few grid rows and the header
	if rows > 1 {
		ph = min(ph, h/3+2)
	}
	if ph < 4 {
		return 0
	}
	return ph
}

// drawPlot draws the caption at y and the plot below it, aligned with the
// visible columns of the grid.
func (e *tableEditor) drawPlot(screen tcell.Screen, x0, y, h int, g gridLayout) {
	p := e.p
	row := e.plotRow()
	first, last := e.colOff, min(p.Cols(), e.colOff+g.visCols)-1
	if last < first {
		return
	}
	ch := h - 1
	lo, hi := math.Inf(1), math.Inf(-1)
	for c := first; c <= last; c++ {
		for _, v := range []float64{e.cur(row, c), e.stock(row, c)} {
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
	}
	if hi <= lo {
		lo, hi = lo-1, hi+1
	}
	w := (last - first + 1) * (g.cellW + colGap)
	// The range: in the label column left of the plot when there is room,
	// otherwise to its right (a 1D table has no label column), otherwise in
	// the caption, never cut short.
	his, los := e.format(hi), e.format(lo)
	lw := max(len([]rune(his)), len([]rune(los)))
	caption := "Plot"
	if p.Rows() > 1 {
		caption += " · " + p.Y.Name + " " + p.Y.Label(row)
	}
	switch {
	case e.gridX-x0 >= lw+1:
		putStr(screen, x0, y+1, e.gridX-x0-1, his, fg(colDim), tview.AlignRight)
		putStr(screen, x0, y+ch, e.gridX-x0-1, los, fg(colDim), tview.AlignRight)
	case e.gridX+w+1+lw <= x0+e.width:
		putStr(screen, e.gridX+w+1, y+1, lw, his, fg(colDim), tview.AlignLeft)
		putStr(screen, e.gridX+w+1, y+ch, lw, los, fg(colDim), tview.AlignLeft)
	default:
		caption += " · " + los + " – " + his
	}
	cx := text(screen, e.gridX, y, caption+"   ", fg(colDim))
	cx = text(screen, cx, y, "━ current", fg(colAccent))
	text(screen, cx+2, y, "━ stock", fg(colDim))
	cv := braille.New(w, ch)
	maxY := ch*4 - 1
	px := func(c int) int { return (c-first)*(g.cellW+colGap)*2 + g.cellW }
	py := func(v float64) int { return maxY - int(math.Round((v-lo)/(hi-lo)*float64(maxY))) }
	line := func(val func(r, c int) float64, col tcell.Color) {
		for c := first; c <= last; c++ {
			if c == first {
				cv.Set(px(c), py(val(row, c)), col)
				continue
			}
			cv.Line(px(c-1), py(val(row, c-1)), px(c), py(val(row, c)), col)
		}
	}
	line(e.stock, colDim)
	line(e.cur, colAccent)
	// The cursor's column, so the plot and the grid read together.
	if e.col >= first && e.col <= last {
		cv.VLine(px(e.col), py(e.cur(row, e.col))-1, py(e.cur(row, e.col))+1, colText)
	}
	cv.Draw(screen, e.gridX, y+1, colBG)
}
