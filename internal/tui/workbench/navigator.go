package workbench

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// groupMode is how the navigator organises parameters, like TunerPro's
// parameter tree.
type groupMode int

const (
	groupCategory groupMode = iota
	groupKind
	groupChanged
	groupCount
)

var groupNames = [groupCount]string{"Category", "Type", "Changed"}

// kindIcon marks a parameter's kind in lists.
func kindIcon(k Kind) string {
	switch k {
	case KindTable:
		return "▦"
	case KindScalar:
		return "#"
	case KindLog:
		return "∿"
	case kindHistory:
		return "◷"
	case kindLearn:
		return "?"
	default:
		return "⚑"
	}
}

// navItem is one row of the tree: a group header (p == nil) or a parameter.
type navItem struct {
	group    string
	p        *Param
	count    int
	modified int
}

// navigator is the left pane: a filterable, foldable tree of every parameter.
type navigator struct {
	ds     *Dataset
	q      string
	hits   func(*Param) bool // for h:; nil keeps nothing
	group  groupMode
	folded map[string]bool
	rows   []*Param // parameters that pass the filter
	items  []navItem
	sel    int
	off    int

	// Set while drawing, for mouse hits.
	listRect rect
	segRects [groupCount]rect
}

func newNavigator(ds *Dataset) *navigator {
	n := &navigator{ds: ds, folded: map[string]bool{}}
	n.refresh()
	n.selectFirstParam()
	return n
}

func (n *navigator) groupOf(p *Param) string {
	switch n.group {
	case groupKind:
		k := p.Kind.String()
		return strings.ToUpper(k[:1]) + k[1:] + "s"
	default:
		return p.Category
	}
}

// refresh rebuilds the rows, keeping the selection on the same parameter or group.
func (n *navigator) refresh() {
	prev, _ := n.current()
	base := n.ds.Params
	if n.group == groupChanged {
		base = nil
		for _, p := range n.ds.Params {
			if p.Modified() {
				base = append(base, p)
			}
		}
	}
	n.rows = parseQuery(n.q).apply(base, n.hits)

	var order []string
	members := map[string][]*Param{}
	for _, p := range n.rows {
		g := n.groupOf(p)
		if _, ok := members[g]; !ok {
			order = append(order, g)
		}
		members[g] = append(members[g], p)
	}
	n.items = n.items[:0]
	for _, g := range order {
		hdr := navItem{group: g, count: len(members[g])}
		for _, p := range members[g] {
			if p.Modified() {
				hdr.modified++
			}
		}
		n.items = append(n.items, hdr)
		if n.folded[g] && n.q == "" {
			continue
		}
		for _, p := range members[g] {
			n.items = append(n.items, navItem{group: g, p: p})
		}
	}
	n.sel = 0
	for i, it := range n.items {
		if prev.p != nil && it.p == prev.p || prev.p == nil && it.p == nil && it.group == prev.group {
			n.sel = i
			return
		}
	}
	if prev.p != nil { // folded away: land on its group
		for i, it := range n.items {
			if it.p == nil && it.group == prev.group {
				n.sel = i
				return
			}
		}
	}
}

func (n *navigator) current() (navItem, bool) {
	if n.sel < 0 || n.sel >= len(n.items) {
		return navItem{}, false
	}
	return n.items[n.sel], true
}

func (n *navigator) selected() *Param {
	it, _ := n.current()
	return it.p
}

func (n *navigator) selectFirstParam() {
	for i, it := range n.items {
		if it.p != nil {
			n.sel = i
			return
		}
	}
}

func (n *navigator) selectParam(p *Param) {
	delete(n.folded, n.groupOf(p))
	n.refresh()
	for i, it := range n.items {
		if it.p == p {
			n.sel = i
		}
	}
}

// setFilter applies a filter; the cursor goes to the best match.
func (n *navigator) setFilter(q string) {
	n.q = q
	n.refresh()
	if q != "" && len(n.rows) > 0 {
		for i, it := range n.items {
			if it.p == n.rows[0] {
				n.sel = i
			}
		}
	}
}

func (n *navigator) setGroup(g groupMode) {
	n.group = g
	n.folded = map[string]bool{}
	n.refresh()
	if n.selected() == nil {
		n.selectFirstParam()
	}
}

func (n *navigator) setFold(group string, folded bool) {
	n.folded[group] = folded
	n.refresh()
	for i, it := range n.items {
		if it.p == nil && it.group == group {
			n.sel = i
		}
	}
}

func (n *navigator) move(d int) { n.sel = clamp(n.sel+d, 0, len(n.items)-1) }

// handleKey handles navigator keys. It returns the parameter to open, if any.
func (n *navigator) handleKey(ev *tcell.EventKey) (open *Param, used bool) {
	it, ok := n.current()
	switch ev.Key() {
	case tcell.KeyUp:
		n.move(-1)
	case tcell.KeyDown:
		n.move(1)
	case tcell.KeyPgUp:
		n.move(-max(1, n.listRect.h-1))
	case tcell.KeyPgDn:
		n.move(max(1, n.listRect.h-1))
	case tcell.KeyHome:
		n.sel = 0
	case tcell.KeyEnd:
		n.sel = len(n.items) - 1
	case tcell.KeyEnter, tcell.KeyRight:
		return n.activate(it, ok, ev.Key() == tcell.KeyEnter)
	case tcell.KeyLeft:
		n.collapse(it, ok)
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'j':
			n.move(1)
		case 'k':
			n.move(-1)
		case 'g':
			n.sel = 0
		case 'G':
			n.sel = len(n.items) - 1
		case 'l':
			return n.activate(it, ok, false)
		case 'h':
			n.collapse(it, ok)
		case 'o':
			n.setGroup((n.group + 1) % groupCount)
		default:
			return nil, false
		}
	default:
		return nil, false
	}
	return nil, true
}

// activate opens a parameter, or unfolds a group (Enter toggles it).
func (n *navigator) activate(it navItem, ok, toggle bool) (*Param, bool) {
	switch {
	case !ok:
	case it.p != nil:
		return it.p, true
	case toggle:
		n.setFold(it.group, !n.folded[it.group])
	default:
		n.setFold(it.group, false)
	}
	return nil, true
}

func (n *navigator) collapse(it navItem, ok bool) {
	if ok && n.q == "" {
		n.setFold(it.group, true)
	}
}

// draw renders the pane. filtering shows a live cursor in the filter field.
func (n *navigator) draw(screen tcell.Screen, r rect, focused, filtering bool) {
	panel(screen, r, focused, colBG)
	titleSt := fg(colDim)
	if focused {
		titleSt = fg(colText).Bold(true)
	}
	title := "Parameters"
	if n.ds.logOnly() {
		title = "Logs"
	}
	panelTitle(screen, r.x+1, r.y, title, titleSt)
	count := fmt.Sprintf(" %d ", len(n.rows))
	text(screen, r.x+r.w-1-textWidth(count), r.y, count, fg(colDim))

	c := rect{r.x + 1, r.y + 1, r.w - 2, r.h - 2}
	if c.h < 3 || c.w < 10 {
		return
	}
	// Filter field.
	fieldSt := fgbg(colDim, colHeaderBG)
	putStr(screen, c.x, c.y, c.w, "", fieldSt, tview.AlignLeft)
	x := text(screen, c.x+1, c.y, "/ ", fgbg(colAccent, colHeaderBG))
	switch {
	case n.q != "" || filtering:
		end := text(screen, x, c.y, n.q, fgbg(colText, colHeaderBG))
		if filtering {
			screen.SetContent(end, c.y, '▏', nil, fgbg(colAccent, colHeaderBG))
		}
	default:
		text(screen, x, c.y, "filter", fieldSt)
	}

	// Grouping segments. Drop the gaps when the pane is narrow.
	sx, gap, total := c.x+1, 1, 0
	for g := range groupCount {
		total += textWidth(groupNames[g]) + 2
	}
	if total+int(groupCount) > c.w {
		sx, gap = c.x, 0
	}
	for g := range groupCount {
		label := " " + groupNames[g] + " "
		st := fg(colDim)
		if g == n.group {
			st = fgbg(colAccent, colSelectLo).Bold(true)
		}
		n.segRects[g] = rect{sx, c.y + 1, textWidth(label), 1}
		sx = text(screen, sx, c.y+1, label, st) + gap
	}

	// Tree.
	n.listRect = rect{c.x, c.y + 2, c.w, c.h - 2}
	lr := n.listRect
	if n.sel < n.off {
		n.off = n.sel
	} else if n.sel >= n.off+lr.h {
		n.off = n.sel - lr.h + 1
	}
	n.off = clamp(n.off, 0, max(0, len(n.items)-lr.h))
	if len(n.items) == 0 {
		putStr(screen, lr.x+1, lr.y, lr.w-1, "No matches", fg(colDim), tview.AlignLeft)
		return
	}
	for i := n.off; i < min(len(n.items), n.off+lr.h); i++ {
		n.drawItem(screen, lr.x, lr.y+i-n.off, lr.w, n.items[i], i == n.sel, focused)
	}
}

func (n *navigator) drawItem(screen tcell.Screen, x, y, w int, it navItem, sel, focused bool) {
	bg := colBG
	if sel {
		bg = colSelectLo
		if focused {
			bg = colSelectBG
		}
	}
	putStr(screen, x, y, w, "", fgbg(colText, bg), tview.AlignLeft)
	if it.p == nil {
		arrow := "▾ "
		if n.folded[it.group] && n.q == "" {
			arrow = "▸ "
		}
		cx := text(screen, x+1, y, arrow, fgbg(colDim, bg))
		text(screen, cx, y, it.group, fgbg(colAccent, bg).Bold(true))
		// The count; when the group holds changes, the number changed comes
		// first in amber: "1/4".
		total := fmt.Sprint(it.count)
		if it.modified > 0 {
			total = "/" + total
		}
		rx := x + w - 1 - textWidth(total)
		text(screen, rx, y, total, fgbg(colDim, bg))
		if it.modified > 0 {
			m := fmt.Sprint(it.modified)
			text(screen, rx-textWidth(m), y, m, fgbg(colAccent, bg).Bold(true))
		}
		return
	}
	cx := text(screen, x+3, y, kindIcon(it.p.Kind)+" ", fgbg(colInfo, bg))
	nameSt := fgbg(colText, bg)
	if sel && focused {
		nameSt = nameSt.Bold(true)
	}
	putStr(screen, cx, y, max(0, x+w-3-cx), it.p.Name, nameSt, tview.AlignLeft)
	if it.p.Modified() {
		screen.SetContent(x+w-2, y, '●', nil, fgbg(colAccent, bg))
	}
}

// click handles a mouse click inside the pane and returns a parameter to open.
func (n *navigator) click(x, y int) *Param {
	for g := range groupCount {
		if n.segRects[g].contains(x, y) {
			n.setGroup(g)
			return nil
		}
	}
	if !n.listRect.contains(x, y) {
		return nil
	}
	i := n.off + y - n.listRect.y
	if i < 0 || i >= len(n.items) {
		return nil
	}
	n.sel = i
	p, _ := n.activate(n.items[i], true, true)
	return p
}
