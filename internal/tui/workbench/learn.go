package workbench

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/docs"
	"github.com/mmuhlariholdings/tun3s/internal/tui/markdown"
)

// learnView is the help centre (Space l c): an index of articles, and the open
// article, rendered from the Markdown embedded in the binary.
type learnView struct {
	articles []docs.Article
	sel      int // the selected index row
	off      int // the index's first row drawn
	open     int // the article being read, or -1 for the index
	scroll   int
	page     int // rows shown when last drawn

	// The open article, rendered for a width.
	lines []markdown.Line
	width int

	rowsAt rect // index rows, for clicks
}

// openLearn opens the help centre tab, or switches to it.
func (s *Shell) openLearn() {
	s.focus = focusMain
	for i, t := range s.tabs {
		if t.lc != nil {
			s.active = i
			return
		}
	}
	t := &tab{p: &Param{Name: "Help centre", Category: "Learn", Kind: kindLearn}, lc: &learnView{articles: docs.Articles(), open: -1}}
	s.tabs = append(s.tabs, t)
	s.active = len(s.tabs) - 1
}

// learnRows are the index's rows: a section heading before each section's
// first article. Headings have article -1.
type learnRow struct {
	heading string
	article int
}

func (v *learnView) rows() []learnRow {
	var out []learnRow
	sec := ""
	for i, a := range v.articles {
		if a.Section != sec {
			sec = a.Section
			out = append(out, learnRow{heading: sec, article: -1})
		}
		out = append(out, learnRow{article: i})
	}
	return out
}

func (v *learnView) openArticle(i int) {
	if i < 0 || i >= len(v.articles) {
		return
	}
	v.open, v.scroll, v.lines, v.width = i, 0, nil, 0
	v.sel = i
}

// back leaves an article for the index. It reports whether it did.
func (v *learnView) back() bool {
	if v.open < 0 {
		return false
	}
	v.open = -1
	return true
}

func (s *Shell) learnKey(v *learnView, ev *tcell.EventKey) bool {
	r := rune(0)
	if ev.Key() == tcell.KeyRune {
		r = ev.Rune()
	}
	page := max(1, v.page-1)
	if v.open >= 0 {
		v.layout(v.width)
		maxScroll := max(0, len(v.lines)-v.page)
		switch {
		case ev.Key() == tcell.KeyDown || r == 'j':
			v.scroll++
		case ev.Key() == tcell.KeyUp || r == 'k':
			v.scroll--
		case ev.Key() == tcell.KeyPgDn || ev.Key() == tcell.KeyCtrlD:
			v.scroll += page
		case ev.Key() == tcell.KeyPgUp || ev.Key() == tcell.KeyCtrlU:
			v.scroll -= page
		case ev.Key() == tcell.KeyHome || r == 'g':
			v.scroll = 0
		case ev.Key() == tcell.KeyEnd || r == 'G':
			v.scroll = len(v.lines) // drawing clamps it to the last page
		case r == 'n' || r == ']':
			v.openArticle(v.open + 1)
		case r == 'p' || r == '[':
			v.openArticle(v.open - 1)
		case ev.Key() == tcell.KeyLeft || r == 'h':
			v.back()
		default:
			return false
		}
		v.scroll = clamp(v.scroll, 0, max(maxScroll, len(v.lines)))
		return true
	}
	n := len(v.articles)
	switch {
	case ev.Key() == tcell.KeyDown || r == 'j':
		v.sel = min(n-1, v.sel+1)
	case ev.Key() == tcell.KeyUp || r == 'k':
		v.sel = max(0, v.sel-1)
	case ev.Key() == tcell.KeyPgDn || ev.Key() == tcell.KeyCtrlD:
		v.sel = min(n-1, v.sel+page)
	case ev.Key() == tcell.KeyPgUp || ev.Key() == tcell.KeyCtrlU:
		v.sel = max(0, v.sel-page)
	case ev.Key() == tcell.KeyHome || r == 'g':
		v.sel = 0
	case ev.Key() == tcell.KeyEnd || r == 'G':
		v.sel = n - 1
	case ev.Key() == tcell.KeyEnter || ev.Key() == tcell.KeyRight || r == 'l':
		v.openArticle(v.sel)
	default:
		return false
	}
	return true
}

// learnClick opens the article clicked in the index.
func (v *learnView) click(x, y int) {
	if v.open >= 0 || !v.rowsAt.contains(x, y) {
		return
	}
	rows := v.rows()
	if i := v.off + y - v.rowsAt.y; i < len(rows) && rows[i].article >= 0 {
		v.openArticle(rows[i].article)
	}
}

func (s *Shell) drawLearn(screen tcell.Screen, r rect, v *learnView) {
	if r.w < 20 || r.h < 4 {
		return
	}
	if v.open >= 0 {
		s.drawArticle(screen, r, v)
		return
	}
	y := r.y
	putStr(screen, r.x, y, r.w, "Help centre", fg(colText).Bold(true), tview.AlignLeft)
	putStr(screen, r.x, y+1, r.w, "Tuning from the ground up, then tuning in tun3s. Everything here works offline.", fg(colDim), tview.AlignLeft)
	y += 3
	rows := v.rows()
	selRow := 0
	for i, row := range rows {
		if row.article == v.sel {
			selRow = i
		}
	}
	h := max(0, r.y+r.h-y)
	v.page = h
	if selRow < v.off {
		v.off = selRow
	} else if selRow >= v.off+h {
		v.off = selRow - h + 1
	}
	if v.off > 0 && rows[v.off-1].heading != "" && selRow-v.off+1 < h { // keep a section's heading with its first article
		v.off--
	}
	v.off = clamp(v.off, 0, max(0, len(rows)-h))
	v.rowsAt = rect{r.x, y, r.w, h}
	titleW := 0
	for _, a := range v.articles {
		titleW = max(titleW, textWidth(a.Title))
	}
	titleW = min(titleW+2, r.w/2)
	for i := v.off; i < len(rows) && y < r.y+r.h; i++ {
		row := rows[i]
		if row.article < 0 {
			putStr(screen, r.x, y, r.w, row.heading, fg(colInfo).Bold(true), tview.AlignLeft)
			y++
			continue
		}
		a := v.articles[row.article]
		bg := colBG
		if row.article == v.sel {
			bg = colSelectBG
		}
		putStr(screen, r.x, y, r.w, "", fgbg(colText, bg), tview.AlignLeft)
		putStr(screen, r.x+2, y, titleW-1, a.Title, fgbg(colText, bg), tview.AlignLeft)
		putStr(screen, r.x+2+titleW, y, max(0, r.w-2-titleW), a.Summary, fgbg(colDim, bg), tview.AlignLeft)
		y++
	}
}

func (s *Shell) drawArticle(screen tcell.Screen, r rect, v *learnView) {
	a := v.articles[v.open]
	w := min(r.w, 96) // long lines are hard to read
	v.layout(w)
	putStr(screen, r.x, r.y, r.w, a.Title, fg(colText).Bold(true), tview.AlignLeft)
	n, at := 0, 0
	for i, b := range v.articles {
		if b.Section == a.Section {
			n++
			if i <= v.open {
				at++
			}
		}
	}
	pos := fmt.Sprintf("%s · %d of %d", a.Section, at, n)
	putStr(screen, r.x, r.y+1, r.w, pos, fg(colDim), tview.AlignLeft)
	top := r.y + 3
	h := max(0, r.y+r.h-top)
	v.page = h
	v.scroll = clamp(v.scroll, 0, max(0, len(v.lines)-h))
	for i := 0; i < h && v.scroll+i < len(v.lines); i++ {
		x := r.x
		for _, sp := range v.lines[v.scroll+i] {
			x = text(screen, x, top+i, sp.Text, spanStyle(sp.Kind))
		}
	}
	if len(v.lines) > h {
		more := fmt.Sprintf(" %d%% ", (v.scroll+h)*100/len(v.lines))
		putStr(screen, r.x+r.w-textWidth(more), r.y+1, textWidth(more), more, fg(colDim), tview.AlignRight)
	}
}

func spanStyle(k markdown.Kind) tcell.Style {
	switch k {
	case markdown.Strong:
		return fg(colText).Bold(true)
	case markdown.Code:
		return fg(colAccent)
	case markdown.Heading:
		return fg(colInfo).Bold(true)
	case markdown.Subheading:
		return fg(colInfo)
	case markdown.Quote, markdown.Dim:
		return fg(colDim)
	case markdown.Emph:
		return fg(colText).Italic(true)
	}
	return fg(colText)
}

func inspectLearn(pn *pen, v *learnView) {
	pn.heading("Help centre")
	if v.open < 0 {
		pn.wrapped(fmt.Sprintf("%d articles. Start at the top if you're new to tuning; each one ends by pointing to the next.", len(v.articles)), fg(colDim))
		pn.gap()
		if v.sel >= 0 && v.sel < len(v.articles) {
			pn.wrapped(v.articles[v.sel].Summary, fg(colText))
		}
		return
	}
	pn.wrapped("Articles are also in docs/learn/ in the repository, to read in a browser.", fg(colDim))
	pn.gap()
	pn.kv("Next", "n", fg(colAccent))
	pn.kv("Previous", "p", fg(colAccent))
	pn.kv("Contents", "Esc", fg(colAccent))
}

// layout renders the open article for width w, once per width. Before the
// first draw it assumes a full-width pane.
func (v *learnView) layout(w int) {
	if w <= 0 {
		w = 96
	}
	if v.lines == nil || v.width != w {
		v.lines, v.width = markdown.Render(v.articles[v.open].Body, w), w
	}
	if v.page <= 0 {
		v.page = 20
	}
}

// openGuides opens the help centre's contents at the first "Coming from …"
// guide.
func (s *Shell) openGuides() {
	s.openLearn()
	lc := s.tabs[s.active].lc
	lc.back()
	for i, a := range lc.articles {
		if strings.HasPrefix(a.Section, "Coming from") {
			lc.sel = i
			return
		}
	}
}
