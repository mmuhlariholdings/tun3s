package demo

import (
	"fmt"
	"math"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// drawPreview shows the selected parameter (or group) next to the list, so you
// can browse without drilling in (like a file manager's preview column).
func (v *listView) drawPreview(screen tcell.Screen, x, y, w, h int) {
	box := tview.NewBox().SetBorder(true).SetBorderColor(colBorder).
		SetTitle(" preview ").SetTitleColor(colDim).SetTitleAlign(tview.AlignLeft).SetBackgroundColor(colBG)
	box.SetRect(x, y, w, h)
	box.Draw(screen)
	ix, iy, iw, ih := x+2, y+1, w-4, h-2
	if iw < 10 || ih < 3 {
		return
	}
	pv := &previewPen{screen: screen, x: ix, y: iy, w: iw, bottom: iy + ih}
	it, ok := v.current()
	switch {
	case !ok:
		pv.line(tagDim + "Nothing matches the filter.")
	case it.p == nil:
		v.previewGroup(pv, it)
	default:
		previewParam(pv, it.p)
	}
}

// previewPen writes lines top to bottom and stops at the bottom edge.
type previewPen struct {
	screen  tcell.Screen
	x, y, w int
	bottom  int
}

func (pv *previewPen) full() bool { return pv.y >= pv.bottom }

func (pv *previewPen) line(text string) {
	if pv.full() {
		return
	}
	tview.Print(pv.screen, text, pv.x, pv.y, pv.w, tview.AlignLeft, colText)
	pv.y++
}

func (pv *previewPen) blank() { pv.y++ }

func (pv *previewPen) field(label, value string) {
	pv.line(fmt.Sprintf("%s%-8s%s %s", tagDim, label, tagReset, value))
}

func (pv *previewPen) wrap(text string) {
	var cur string
	for _, word := range strings.Fields(text) {
		if cur != "" && len([]rune(cur))+1+len([]rune(word)) > pv.w {
			pv.line(tagDim + tview.Escape(cur))
			cur = ""
		}
		if cur != "" {
			cur += " "
		}
		cur += word
	}
	if cur != "" {
		pv.line(tagDim + tview.Escape(cur))
	}
}

func (v *listView) previewGroup(pv *previewPen, it listRow) {
	pv.line(tagAccent + "[::b]" + tview.Escape(it.group))
	var n [3]int
	for _, p := range v.rows {
		if groupLabel(v.group, p) == it.group {
			n[p.Kind]++
		}
	}
	var parts []string
	for k, label := range []string{"table", "scalar", "flag"} {
		if n[k] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s%s", n[k], label, plural(n[k])))
		}
	}
	pv.line(tagDim + strings.Join(parts, " · "))
	pv.blank()
	if it.modified > 0 {
		pv.line(fmt.Sprintf("%s● %d changed from stock", tagAccent, it.modified))
	} else {
		pv.line(tagDim + "No changes from stock.")
	}
	pv.blank()
	pv.wrap("Enter or space folds the group; o changes how the list is organised.")
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func previewParam(pv *previewPen, p *Param) {
	unit := ""
	if p.Unit != "" && p.Unit != "-" {
		unit = " " + p.Unit
	}
	pv.line(tagText + "[::b]" + tview.Escape(p.Name))
	meta := []string{p.Kind.String(), p.Category}
	if p.Kind == KindTable {
		meta = append(meta, p.Dims())
	}
	if unit != "" {
		meta = append(meta, p.Unit)
	}
	pv.line(tagDim + tview.Escape(strings.Join(meta, " · ")))
	pv.blank()

	switch p.Kind {
	case KindTable:
		previewTable(pv, p, unit)
	case KindScalar:
		val := p.Format(p.CurVal) + unit
		if p.Modified() {
			val = tagAccent + val
		}
		pv.field("Value", val)
		pv.field("Stock", p.Format(p.StockVal)+unit)
		if p.Modified() {
			ch := signed(p.Format(p.CurVal-p.StockVal)) + unit
			if p.StockVal != 0 {
				ch += fmt.Sprintf("  %s%%", signed(fmt.Sprintf("%.1f", (p.CurVal-p.StockVal)/math.Abs(p.StockVal)*100)))
			}
			pv.field("Change", tagAccent+ch)
		} else {
			pv.field("Change", tagDim+"unchanged")
		}
		pv.blank()
		pv.line(rangeBar(p, pv.w))
	case KindFlag:
		state := tagDim + "○ off"
		if p.CurOn {
			state = tagOK + "● on"
		}
		pv.field("State", state)
		pv.field("Stock", onOff(p.StockOn))
		pv.field("Mask", fmt.Sprintf("0x%02X", p.Mask))
	}
	pv.blank()
	pv.wrap(p.Desc)
}

// rangeBar draws min ━━━●━━ max with the current value marked.
func rangeBar(p *Param, w int) string {
	lo, hi := p.Format(p.Min), p.Format(p.Max)
	barW := w - len(lo) - len(hi) - 2
	if barW < 5 || p.Max <= p.Min {
		return ""
	}
	pos := int(math.Round((p.CurVal - p.Min) / (p.Max - p.Min) * float64(barW-1)))
	pos = clamp(pos, 0, barW-1)
	bar := tagDim + strings.Repeat("━", pos) + tagAccent + "●" + tagDim + strings.Repeat("━", barW-pos-1)
	return fmt.Sprintf("%s%s %s %s%s", tagDim, lo, bar, tagDim, hi)
}

// previewTable draws a compact heatmap: numbers when they fit, else colour blocks.
func previewTable(pv *previewPen, p *Param, unit string) {
	rows, cols := p.Rows(), p.Cols()
	oneD := rows == 1 && p.Y.Name == ""
	lo, hi := math.Inf(1), math.Inf(-1)
	valW := 0
	for r := range rows {
		for c := range cols {
			lo, hi = math.Min(lo, p.Cur[r][c]), math.Max(hi, p.Cur[r][c])
			valW = max(valW, len(p.Format(p.Cur[r][c])))
		}
	}
	labelW := 0
	if !oneD {
		for _, yv := range p.Y.Values {
			labelW = max(labelW, len(trimFloat(yv)))
		}
		labelW++
	}
	// Numbers with a one-column gutter if they fit, else colour blocks.
	cellW, stride, numbers := valW+1, valW+2, true
	if labelW+cols*stride > pv.w {
		stride = valW + 1
	}
	if labelW+cols*stride > pv.w {
		cellW, numbers = min(3, (pv.w-labelW)/cols), false
		stride = cellW
	}
	if cellW < 1 {
		return
	}
	dim := tcell.StyleDefault.Foreground(colDim).Background(colBG)
	maxRows := pv.bottom - pv.y - 6 // leave room for the summary below
	shown := min(rows, max(1, maxRows))
	for r := range shown {
		if pv.full() {
			return
		}
		if !oneD {
			putStr(pv.screen, pv.x, pv.y, labelW-1, trimFloat(p.Y.Values[r]), dim, tview.AlignRight)
		}
		for c := range cols {
			t := 0.5
			if hi > lo {
				t = (p.Cur[r][c] - lo) / (hi - lo)
			}
			st := heatStyle(t)
			text := ""
			if numbers {
				text = p.Format(p.Cur[r][c]) + " "
			} else if p.Cur[r][c] != p.Stock[r][c] {
				text = "•"
			}
			if p.Cur[r][c] != p.Stock[r][c] && numbers {
				st = st.Underline(true).Bold(true)
			}
			align := tview.AlignRight
			if !numbers {
				align = tview.AlignLeft
			}
			putStr(pv.screen, pv.x+labelW+c*stride, pv.y, cellW, text, st, align)
		}
		pv.y++
	}
	if shown < rows {
		pv.line(fmt.Sprintf("%s… %d more rows", tagDim, rows-shown))
	}
	pv.blank()
	axes := axisRange(p.X, "→")
	if !oneD {
		axes = axisRange(p.Y, "↓") + "   " + axes
	}
	pv.line(tagDim + tview.Escape(axes))
	pv.field("Range", p.Format(lo)+" – "+p.Format(hi)+unit)
	if n := p.ChangedCells(); n > 0 {
		pv.field("Changed", fmt.Sprintf("%s%d of %d cells%s, max %s%s", tagAccent, n, rows*cols, tagReset, signed(p.Format(p.MaxDelta())), unit))
	} else {
		pv.field("Changed", tagDim+"none")
	}
}

func axisRange(a Axis, arrow string) string {
	if len(a.Values) == 0 {
		return ""
	}
	return fmt.Sprintf("%s %s–%s %s", a.Name, trimFloat(a.Values[0]), trimFloat(a.Values[len(a.Values)-1]), arrow)
}
