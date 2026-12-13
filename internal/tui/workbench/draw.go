package workbench

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// rect is a screen rectangle.
type rect struct{ x, y, w, h int }

func (r rect) contains(x, y int) bool {
	return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

// inner is the area inside a one-cell border, with one column of padding.
func (r rect) inner() rect { return rect{r.x + 2, r.y + 1, max(0, r.w-4), max(0, r.h-2)} }

func (r rect) empty() bool { return r.w <= 0 || r.h <= 0 }

// style helpers
func fg(c tcell.Color) tcell.Style { return tcell.StyleDefault.Foreground(c).Background(colBG) }

func fgbg(f, b tcell.Color) tcell.Style { return tcell.StyleDefault.Foreground(f).Background(b) }
func textWidth(s string) int            { return len([]rune(s)) }

// putStr writes s into a field of width w with a single style, padding to w.
// One rune per cell: the UI avoids wide characters.
func putStr(screen tcell.Screen, x, y, w int, s string, st tcell.Style, align int) {
	if w <= 0 {
		return
	}
	runes := []rune(s)
	if len(runes) > w {
		// Mark the cut, so a clipped name never passes for a whole one.
		runes = append(runes[:w-1:w-1], '…')
		if w > 1 && runes[w-2] == ' ' {
			runes[w-2] = '…'
			runes = runes[:w-1]
		}
	}
	pad := w - len(runes)
	start := x
	switch align {
	case tview.AlignRight:
		start = x + pad
	case tview.AlignCenter:
		start = x + pad/2
	}
	for i := range w {
		screen.SetContent(x+i, y, ' ', nil, st)
	}
	for i, r := range runes {
		screen.SetContent(start+i, y, r, nil, st)
	}
}

// text writes s at x,y without padding and returns the x after it.
func text(screen tcell.Screen, x, y int, s string, st tcell.Style) int {
	for _, r := range s {
		screen.SetContent(x, y, r, nil, st)
		x++
	}
	return x
}

func fill(screen tcell.Screen, r rect, st tcell.Style) {
	for y := r.y; y < r.y+r.h; y++ {
		for x := r.x; x < r.x+r.w; x++ {
			screen.SetContent(x, y, ' ', nil, st)
		}
	}
}

// panel draws a rounded box. A focused panel has an accent border.
func panel(screen tcell.Screen, r rect, focused bool, bg tcell.Color) {
	if r.w < 2 || r.h < 2 {
		return
	}
	fill(screen, r, fgbg(colText, bg))
	c := colQuiet
	if focused {
		c = colBorder
	}
	st := fgbg(c, bg)
	for x := r.x + 1; x < r.x+r.w-1; x++ {
		screen.SetContent(x, r.y, '─', nil, st)
		screen.SetContent(x, r.y+r.h-1, '─', nil, st)
	}
	for y := r.y + 1; y < r.y+r.h-1; y++ {
		screen.SetContent(r.x, y, '│', nil, st)
		screen.SetContent(r.x+r.w-1, y, '│', nil, st)
	}
	screen.SetContent(r.x, r.y, '╭', nil, st)
	screen.SetContent(r.x+r.w-1, r.y, '╮', nil, st)
	screen.SetContent(r.x, r.y+r.h-1, '╰', nil, st)
	screen.SetContent(r.x+r.w-1, r.y+r.h-1, '╯', nil, st)
}

// panelTitle writes a title into the top border, starting at x, and returns
// the x after it.
func panelTitle(screen tcell.Screen, x, y int, title string, st tcell.Style) int {
	return text(screen, x, y, " "+title+" ", st)
}

// field writes a dim label and a value, with the value starting at x+labelW.
func field(screen tcell.Screen, x, y, w, labelW int, label, value string, st tcell.Style) {
	putStr(screen, x, y, min(labelW, w), label, fg(colDim), tview.AlignLeft)
	if w > labelW {
		putStr(screen, x+labelW, y, w-labelW, value, st, tview.AlignLeft)
	}
}

// wrap breaks text into lines of at most w runes.
func wrap(s string, w int) []string {
	var lines []string
	cur := ""
	for _, word := range splitWords(s) {
		if cur != "" && textWidth(cur)+1+textWidth(word) > w {
			lines = append(lines, cur)
			cur = ""
		}
		if cur != "" {
			cur += " "
		}
		cur += word
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

func splitWords(s string) []string {
	var out []string
	word := ""
	for _, r := range s {
		if r == ' ' || r == '\n' {
			if word != "" {
				out = append(out, word)
			}
			word = ""
			continue
		}
		word += string(r)
	}
	if word != "" {
		out = append(out, word)
	}
	return out
}

func clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }
