package demo

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// prefs are display settings shared by every view in a shell.
type prefs struct {
	preview bool
}

// previewMinW is the narrowest list area that still gets a preview pane.
const previewMinW = 100

// groupMode is how a list is organised, like TunerPro's parameter tree.
type groupMode int

const (
	groupCategory groupMode = iota
	groupKind
	groupNone
)

var groupNames = map[groupMode]string{groupCategory: "category", groupKind: "type", groupNone: "none"}

type column struct {
	title string
	align int
	cell  func(p *Param) (string, tcell.Color)
}

// listRow is one display row: a group header (p == nil) or a parameter.
type listRow struct {
	group    string
	p        *Param
	count    int
	modified int
}

// listView is the generic resource list (ADR-0010) with grouping and an
// optional preview pane.
type listView struct {
	*tview.Box
	title   string
	kinds   []Kind // nil means every kind
	onlyMod bool   // diff view: modified parameters only
	cols    []column
	ds      *Dataset
	prefs   *prefs
	q       string
	group   groupMode
	folded  map[string]bool
	rows    []*Param  // filtered parameters
	items   []listRow // what the table shows
	table   *tview.Table
}

func newListView(ds *Dataset, pr *prefs, title string, kinds []Kind, cols []column) *listView {
	v := &listView{
		Box: tview.NewBox(), title: title, kinds: kinds, cols: cols, ds: ds, prefs: pr,
		folded: map[string]bool{}, table: tview.NewTable(),
	}
	v.table.SetBorder(true).SetBorderColor(colBorder).SetTitleColor(colInfo).SetTitleAlign(tview.AlignLeft)
	v.table.SetSelectable(true, false).SetFixed(1, 0)
	v.table.SetSelectedStyle(tcell.StyleDefault.Background(colSelectBG).Foreground(tcell.ColorWhite).Bold(true))
	v.table.SetBackgroundColor(colBG)
	v.refresh()
	return v
}

func (v *listView) name() string               { return v.title }
func (v *listView) primitive() tview.Primitive { return v }
func (v *listView) filter() string             { return v.q }

// setFilter applies a filter. While filtering, the cursor goes to the best match.
func (v *listView) setFilter(q string) {
	v.q = q
	v.refresh()
	if q != "" && len(v.rows) > 0 {
		for i, it := range v.items {
			if it.p == v.rows[0] {
				v.table.Select(i+1, 0)
			}
		}
	}
}

func (v *listView) hints() []hint {
	return []hint{
		{"enter", "open / fold"},
		{"d", "describe"},
		{"/", "filter"},
		{"o", "organise by"},
		{"p", "preview"},
		{"esc", "back / clear"},
	}
}

func groupLabel(m groupMode, p *Param) string {
	switch m {
	case groupKind:
		return strings.ToUpper(p.Kind.String()[:1]) + p.Kind.String()[1:] + "s"
	case groupCategory:
		return p.Category
	default:
		return ""
	}
}

// visibleCols drops the column that the grouping already shows.
func (v *listView) visibleCols() []column {
	var out []column
	for _, c := range v.cols {
		if v.group == groupCategory && c.title == "CATEGORY" || v.group == groupKind && c.title == "KIND" {
			continue
		}
		out = append(out, c)
	}
	return out
}

func (v *listView) refresh() {
	prevParam, prevGroup := v.selected(), v.selectedGroup()

	var base []*Param
	for _, p := range v.ds.Params {
		if v.onlyMod && !p.Modified() {
			continue
		}
		if v.kinds == nil {
			base = append(base, p)
			continue
		}
		for _, k := range v.kinds {
			if p.Kind == k {
				base = append(base, p)
			}
		}
	}
	v.rows = parseQuery(v.q).apply(base)

	// Build display rows. Groups keep the order in which they first appear,
	// which is the XDF order, or best match first while filtering.
	v.items = v.items[:0]
	if v.group == groupNone {
		for _, p := range v.rows {
			v.items = append(v.items, listRow{p: p})
		}
	} else {
		var order []string
		members := map[string][]*Param{}
		for _, p := range v.rows {
			g := groupLabel(v.group, p)
			if _, ok := members[g]; !ok {
				order = append(order, g)
			}
			members[g] = append(members[g], p)
		}
		for _, g := range order {
			hdr := listRow{group: g, count: len(members[g])}
			for _, p := range members[g] {
				if p.Modified() {
					hdr.modified++
				}
			}
			v.items = append(v.items, hdr)
			if v.folded[g] && v.q == "" {
				continue
			}
			for _, p := range members[g] {
				v.items = append(v.items, listRow{group: g, p: p})
			}
		}
	}

	cols := v.visibleCols()
	v.table.Clear()
	for c, col := range cols {
		v.table.SetCell(0, c, tview.NewTableCell(col.title).
			SetTextColor(colDim).SetAttributes(tcell.AttrBold).SetSelectable(false).
			SetAlign(col.align).SetExpansion(expansion(c)))
	}
	for r, it := range v.items {
		if it.p == nil {
			arrow := "▾"
			if v.folded[it.group] && v.q == "" {
				arrow = "▸"
			}
			v.table.SetCell(r+1, 0, tview.NewTableCell(fmt.Sprintf("%s %s (%d)", arrow, it.group, it.count)).
				SetTextColor(colAccent).SetAttributes(tcell.AttrBold).SetExpansion(expansion(0)))
			for c := 1; c < len(cols); c++ {
				text := ""
				if cols[c].title == "MOD" && it.modified > 0 {
					text = fmt.Sprintf("%d●", it.modified)
				}
				v.table.SetCell(r+1, c, tview.NewTableCell(text).SetTextColor(colAccent).
					SetAlign(cols[c].align).SetExpansion(expansion(c)))
			}
			continue
		}
		for c, col := range cols {
			text, color := col.cell(it.p)
			if c == 0 && v.group != groupNone {
				text = "  " + text
			}
			v.table.SetCell(r+1, c, tview.NewTableCell(text).SetTextColor(color).
				SetAlign(col.align).SetExpansion(expansion(c)))
		}
	}
	v.restoreSelection(prevParam, prevGroup)

	scope := "all"
	if v.q != "" {
		scope = "/" + v.q
	}
	org := ""
	if v.group != groupNone {
		org = fmt.Sprintf("%s · by %s", tagDim, groupNames[v.group])
	}
	v.table.SetTitle(fmt.Sprintf(" %s%s(%s%s%s)[%s%d%s]%s ",
		tagInfo, v.title, tagAccent, tview.Escape(scope), tagInfo, tagText, len(v.rows), tagInfo, org))
}

func (v *listView) restoreSelection(prevParam *Param, prevGroup string) {
	for i, it := range v.items {
		if prevParam != nil && it.p == prevParam || prevParam == nil && prevGroup != "" && it.p == nil && it.group == prevGroup {
			v.table.Select(i+1, 0)
			return
		}
	}
	if prevParam != nil && prevGroup != "" { // folded away: land on its group
		for i, it := range v.items {
			if it.p == nil && it.group == prevGroup {
				v.table.Select(i+1, 0)
				return
			}
		}
	}
	for i, it := range v.items { // first parameter
		if it.p != nil {
			v.table.Select(i+1, 0)
			return
		}
	}
	v.table.Select(min(1, len(v.items)), 0)
}

// expansion makes the first (name) column take the spare width.
func expansion(c int) int {
	if c == 0 {
		return 3
	}
	return 1
}

func (v *listView) current() (listRow, bool) {
	if v.table == nil {
		return listRow{}, false
	}
	r, _ := v.table.GetSelection()
	if r < 1 || r > len(v.items) {
		return listRow{}, false
	}
	return v.items[r-1], true
}

func (v *listView) selected() *Param {
	it, _ := v.current()
	return it.p
}

func (v *listView) selectedGroup() string {
	it, _ := v.current()
	return it.group
}

// selectParam moves the cursor to p, unfolding its group.
func (v *listView) selectParam(p *Param) {
	delete(v.folded, groupLabel(v.group, p))
	v.refresh()
	for i, it := range v.items {
		if it.p == p {
			v.table.Select(i+1, 0)
		}
	}
}

func (v *listView) setFold(group string, folded bool) {
	if group == "" || v.group == groupNone {
		return
	}
	v.folded[group] = folded
	v.refresh()
	if folded {
		for i, it := range v.items {
			if it.p == nil && it.group == group {
				v.table.Select(i+1, 0)
			}
		}
	}
}

func (v *listView) cycleGroup(s *Shell) {
	next := (v.group + 1) % 3
	if next == groupKind && len(v.kinds) == 1 {
		next = groupNone
	}
	v.group = next
	v.folded = map[string]bool{}
	v.refresh()
	s.flash(flashInfo, "Organised by "+groupNames[v.group]+". Press o to change.")
}

func (v *listView) open(s *Shell, p *Param) {
	if p.Kind == KindTable {
		ed := newTableEditor(p)
		if v.onlyMod {
			ed.mode = modeDelta
		}
		s.push(ed)
		return
	}
	s.push(newDescribe(p))
}

func (v *listView) handleKey(s *Shell, ev *tcell.EventKey) bool {
	it, ok := v.current()
	switch {
	case ev.Key() == tcell.KeyEnter || ev.Key() == tcell.KeyRune && ev.Rune() == ' ':
		switch {
		case !ok:
		case it.p == nil:
			v.setFold(it.group, !v.folded[it.group])
		default:
			v.open(s, it.p)
		}
		return true
	case ev.Key() == tcell.KeyLeft || ev.Key() == tcell.KeyRune && ev.Rune() == 'h':
		if ok {
			v.setFold(it.group, true)
		}
		return true
	case ev.Key() == tcell.KeyRight || ev.Key() == tcell.KeyRune && ev.Rune() == 'l':
		if ok && it.p == nil {
			v.setFold(it.group, false)
		}
		return true
	case ev.Key() == tcell.KeyRune && ev.Rune() == 'o':
		v.cycleGroup(s)
		return true
	case ev.Key() == tcell.KeyRune && ev.Rune() == 'p':
		v.prefs.preview = !v.prefs.preview
		_, _, w, _ := v.GetRect()
		switch {
		case !v.prefs.preview:
			s.flash(flashInfo, "Preview off.")
		case w > 0 && w < previewMinW:
			s.flashWarn(fmt.Sprintf("Preview on, but it needs a terminal at least %d columns wide.", previewMinW))
		default:
			s.flash(flashInfo, "Preview on.")
		}
		return true
	}
	switch ev.Key() {
	case tcell.KeyUp, tcell.KeyDown, tcell.KeyPgUp, tcell.KeyPgDn, tcell.KeyHome, tcell.KeyEnd:
	case tcell.KeyRune:
		if !strings.ContainsRune("jkgG", ev.Rune()) {
			return false
		}
	default:
		return false
	}
	v.table.InputHandler()(ev, func(tview.Primitive) {})
	return true
}

// Draw lays out the list and, when there is room, the preview pane.
func (v *listView) Draw(screen tcell.Screen) {
	x, y, w, h := v.GetRect()
	if v.prefs.preview && w >= previewMinW {
		lw := w * 11 / 20
		v.table.SetRect(x, y, lw, h)
		v.table.Draw(screen)
		v.drawPreview(screen, x+lw, y, w-lw, h)
		return
	}
	v.table.SetRect(x, y, w, h)
	v.table.Draw(screen)
}

// --- column helpers and list constructors ------------------------------------

func colName() column {
	return column{"NAME", tview.AlignLeft, func(p *Param) (string, tcell.Color) { return p.Name, colText }}
}

func colCategory() column {
	return column{"CATEGORY", tview.AlignLeft, func(p *Param) (string, tcell.Color) { return p.Category, colDim }}
}

func colKind() column {
	return column{"KIND", tview.AlignLeft, func(p *Param) (string, tcell.Color) { return p.Kind.String(), colInfo }}
}

func colUnit() column {
	return column{"UNIT", tview.AlignLeft, func(p *Param) (string, tcell.Color) { return p.Unit, colDim }}
}

func colMod() column {
	return column{"MOD", tview.AlignRight, func(p *Param) (string, tcell.Color) {
		if p.Modified() {
			return "●", colAccent
		}
		return "", colDim
	}}
}

func newTablesView(ds *Dataset, pr *prefs) *listView {
	return newListView(ds, pr, "tables", []Kind{KindTable}, []column{
		colName(), colCategory(),
		{"SIZE", tview.AlignRight, func(p *Param) (string, tcell.Color) { return p.Dims(), colText }},
		colUnit(), colMod(),
	})
}

func newScalarsView(ds *Dataset, pr *prefs) *listView {
	return newListView(ds, pr, "scalars", []Kind{KindScalar}, []column{
		colName(), colCategory(),
		{"VALUE", tview.AlignRight, func(p *Param) (string, tcell.Color) {
			if p.Modified() {
				return p.Format(p.CurVal), colAccent
			}
			return p.Format(p.CurVal), colText
		}},
		{"STOCK", tview.AlignRight, func(p *Param) (string, tcell.Color) { return p.Format(p.StockVal), colDim }},
		colUnit(), colMod(),
	})
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func newFlagsView(ds *Dataset, pr *prefs) *listView {
	return newListView(ds, pr, "flags", []Kind{KindFlag}, []column{
		colName(), colCategory(),
		{"STATE", tview.AlignLeft, func(p *Param) (string, tcell.Color) {
			if p.CurOn {
				return "● on", colOK
			}
			return "○ off", colDim
		}},
		{"STOCK", tview.AlignLeft, func(p *Param) (string, tcell.Color) { return onOff(p.StockOn), colDim }},
		colMod(),
	})
}

func newAllView(ds *Dataset, pr *prefs) *listView {
	return newListView(ds, pr, "all", nil, []column{colName(), colKind(), colCategory(), colUnit(), colMod()})
}

func newDiffView(ds *Dataset, pr *prefs) *listView {
	cols := []column{
		colName(), colKind(),
		{"CHANGED", tview.AlignRight, func(p *Param) (string, tcell.Color) {
			if p.Kind == KindTable {
				return fmt.Sprintf("%d/%d", p.ChangedCells(), p.Rows()*p.Cols()), colText
			}
			return "1", colText
		}},
		{"MAX Δ", tview.AlignRight, func(p *Param) (string, tcell.Color) {
			if p.Kind == KindFlag {
				return onOff(p.StockOn) + "→" + onOff(p.CurOn), colAccent
			}
			return "+" + p.Format(p.MaxDelta()), colAccent
		}},
		colUnit(),
	}
	v := newListView(ds, pr, "diff", nil, cols)
	v.onlyMod = true
	v.group = groupNone
	v.refresh()
	return v
}
