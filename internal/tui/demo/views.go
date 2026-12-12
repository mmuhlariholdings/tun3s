package demo

import (
	"fmt"
	"math"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// hint is a key and what it does, shown in the header (k9s style).
type hint struct{ key, desc string }

// view is one entry in the navigation stack (ARCHITECTURE §8).
type view interface {
	name() string // breadcrumb label
	primitive() tview.Primitive
	hints() []hint
	// handleKey handles view-specific keys and reports whether it used the key.
	handleKey(s *Shell, ev *tcell.EventKey) bool
	// selected returns the parameter under the cursor, if any.
	selected() *Param
}

// filterable views accept a `/` filter.
type filterable interface {
	setFilter(q string)
	filter() string
}

// --- resource list ---------------------------------------------------------

type column struct {
	title string
	align int
	cell  func(p *Param) (string, tcell.Color)
}

type listView struct {
	title   string
	kinds   []Kind // nil means every kind
	onlyMod bool   // diff view: modified parameters only
	cols    []column
	ds      *Dataset
	q       string
	rows    []*Param
	table   *tview.Table
}

func newListView(ds *Dataset, title string, kinds []Kind, cols []column) *listView {
	v := &listView{title: title, kinds: kinds, cols: cols, ds: ds, table: tview.NewTable()}
	v.table.SetBorder(true).SetBorderColor(colBorder).SetTitleColor(colInfo)
	v.table.SetSelectable(true, false).SetFixed(1, 0)
	v.table.SetSelectedStyle(tcell.StyleDefault.Background(colSelectBG).Foreground(tcell.ColorWhite).Bold(true))
	v.table.SetBackgroundColor(colBG)
	v.refresh()
	return v
}

func (v *listView) name() string               { return v.title }
func (v *listView) primitive() tview.Primitive { return v.table }
func (v *listView) filter() string             { return v.q }

func (v *listView) setFilter(q string) {
	v.q = q
	v.refresh()
}

func (v *listView) hints() []hint {
	return []hint{
		{"enter", "open"},
		{"d", "describe"},
		{"/", "filter"},
		{":", "command"},
		{"j/k", "up/down"},
		{"esc", "back/clear"},
		{"?", "help"},
		{":q", "quit"},
	}
}

func (v *listView) refresh() {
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

	sel, _ := v.table.GetSelection()
	v.table.Clear()
	for c, col := range v.cols {
		v.table.SetCell(0, c, tview.NewTableCell(col.title).
			SetTextColor(colText).SetAttributes(tcell.AttrBold).SetSelectable(false).
			SetAlign(col.align).SetExpansion(expansion(c)))
	}
	for r, p := range v.rows {
		for c, col := range v.cols {
			text, color := col.cell(p)
			v.table.SetCell(r+1, c, tview.NewTableCell(text).SetTextColor(color).
				SetAlign(col.align).SetExpansion(expansion(c)))
		}
	}
	switch {
	case len(v.rows) == 0:
		v.table.Select(0, 0)
	case sel < 1:
		v.table.Select(1, 0)
	case sel > len(v.rows):
		v.table.Select(len(v.rows), 0)
	default:
		v.table.Select(sel, 0)
	}
	scope := "all"
	if v.q != "" {
		scope = "/" + v.q
	}
	v.table.SetTitle(fmt.Sprintf(" %s%s(%s%s%s)[%s%d%s] ",
		tagInfo, v.title, tagAccent, tview.Escape(scope), tagInfo, tagText, len(v.rows), tagInfo))
}

// expansion makes the first (name) column take the spare width.
func expansion(c int) int {
	if c == 0 {
		return 3
	}
	return 1
}

func (v *listView) selected() *Param {
	r, _ := v.table.GetSelection()
	if r < 1 || r > len(v.rows) {
		return nil
	}
	return v.rows[r-1]
}

func (v *listView) handleKey(s *Shell, ev *tcell.EventKey) bool {
	if ev.Key() == tcell.KeyEnter {
		p := v.selected()
		if p == nil {
			return true
		}
		if p.Kind == KindTable {
			ed := newTableEditor(p)
			if v.onlyMod {
				ed.mode = modeDelta
			}
			s.push(ed)
		} else {
			s.push(newDescribe(p))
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

// Column helpers.
func colName() column {
	return column{"NAME", tview.AlignLeft, func(p *Param) (string, tcell.Color) { return p.Name, colText }}
}

func colCategory() column {
	return column{"CATEGORY", tview.AlignLeft, func(p *Param) (string, tcell.Color) { return p.Category, colDim }}
}

func colUnit() column {
	return column{"UNIT", tview.AlignLeft, func(p *Param) (string, tcell.Color) { return p.Unit, colDim }}
}

func colMod() column {
	return column{"MOD", tview.AlignCenter, func(p *Param) (string, tcell.Color) {
		if p.Modified() {
			return "●", colAccent
		}
		return "", colDim
	}}
}

func newTablesView(ds *Dataset) *listView {
	return newListView(ds, "tables", []Kind{KindTable}, []column{
		colName(), colCategory(),
		{"DIMS", tview.AlignRight, func(p *Param) (string, tcell.Color) { return p.Dims(), colText }},
		colUnit(), colMod(),
	})
}

func newScalarsView(ds *Dataset) *listView {
	return newListView(ds, "scalars", []Kind{KindScalar}, []column{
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

func newFlagsView(ds *Dataset) *listView {
	return newListView(ds, "flags", []Kind{KindFlag}, []column{
		colName(), colCategory(),
		{"STATE", tview.AlignLeft, func(p *Param) (string, tcell.Color) {
			if p.CurOn {
				return "● on", colOK
			}
			return "○ off", colDim
		}},
		{"STOCK", tview.AlignLeft, func(p *Param) (string, tcell.Color) { return onOff(p.StockOn), colDim }},
		{"MASK", tview.AlignRight, func(p *Param) (string, tcell.Color) { return fmt.Sprintf("0x%02X", p.Mask), colDim }},
		colMod(),
	})
}

func newAllView(ds *Dataset) *listView {
	return newListView(ds, "all", nil, []column{
		colName(),
		{"KIND", tview.AlignLeft, func(p *Param) (string, tcell.Color) { return p.Kind.String(), colInfo }},
		colCategory(), colUnit(), colMod(),
	})
}

func newDiffView(ds *Dataset) *listView {
	cols := []column{
		colName(),
		{"KIND", tview.AlignLeft, func(p *Param) (string, tcell.Color) { return p.Kind.String(), colInfo }},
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
	v := newListView(ds, "diff", nil, cols)
	v.onlyMod = true
	v.refresh()
	return v
}

// --- categories --------------------------------------------------------------

type categoriesView struct {
	ds    *Dataset
	cats  []string
	table *tview.Table
}

func newCategoriesView(ds *Dataset) *categoriesView {
	v := &categoriesView{ds: ds, cats: ds.Categories(), table: tview.NewTable()}
	v.table.SetBorder(true).SetBorderColor(colBorder).SetTitleColor(colInfo)
	v.table.SetSelectable(true, false).SetFixed(1, 0)
	v.table.SetSelectedStyle(tcell.StyleDefault.Background(colSelectBG).Foreground(tcell.ColorWhite).Bold(true))
	v.table.SetBackgroundColor(colBG)
	for c, h := range []string{"CATEGORY", "TABLES", "SCALARS", "FLAGS", "MODIFIED"} {
		align := tview.AlignRight
		if c == 0 {
			align = tview.AlignLeft
		}
		v.table.SetCell(0, c, tview.NewTableCell(h).SetTextColor(colText).SetAttributes(tcell.AttrBold).
			SetSelectable(false).SetAlign(align).SetExpansion(expansion(c)))
	}
	for r, cat := range v.cats {
		var n [3]int
		mod := 0
		for _, p := range ds.Params {
			if p.Category == cat {
				n[p.Kind]++
				if p.Modified() {
					mod++
				}
			}
		}
		v.table.SetCell(r+1, 0, tview.NewTableCell(cat).SetTextColor(colText).SetExpansion(3))
		for k := range n {
			v.table.SetCell(r+1, k+1, tview.NewTableCell(fmt.Sprint(n[k])).SetTextColor(colDim).SetAlign(tview.AlignRight).SetExpansion(1))
		}
		mc := colDim
		if mod > 0 {
			mc = colAccent
		}
		v.table.SetCell(r+1, 4, tview.NewTableCell(fmt.Sprint(mod)).SetTextColor(mc).SetAlign(tview.AlignRight).SetExpansion(1))
	}
	v.table.Select(1, 0)
	v.table.SetTitle(fmt.Sprintf(" %scategories[%s%d%s] ", tagInfo, tagText, len(v.cats), tagInfo))
	return v
}

func (v *categoriesView) name() string               { return "categories" }
func (v *categoriesView) primitive() tview.Primitive { return v.table }
func (v *categoriesView) selected() *Param           { return nil }

func (v *categoriesView) hints() []hint {
	return []hint{{"enter", "show params"}, {":", "command"}, {"j/k", "up/down"}, {"esc", "back"}, {"?", "help"}}
}

func (v *categoriesView) handleKey(s *Shell, ev *tcell.EventKey) bool {
	if ev.Key() == tcell.KeyEnter {
		r, _ := v.table.GetSelection()
		if r >= 1 && r <= len(v.cats) {
			all := newAllView(v.ds)
			all.setFilter("c:" + strings.ToLower(v.cats[r-1]))
			s.push(all)
		}
		return true
	}
	if ev.Key() == tcell.KeyUp || ev.Key() == tcell.KeyDown || (ev.Key() == tcell.KeyRune && strings.ContainsRune("jkgG", ev.Rune())) {
		v.table.InputHandler()(ev, func(tview.Primitive) {})
		return true
	}
	return false
}

// --- text views (describe, help) -------------------------------------------

type textView struct {
	title string
	tv    *tview.TextView
	param *Param
}

func newTextView(title, content string, p *Param) *textView {
	tv := tview.NewTextView().SetDynamicColors(true).SetWrap(true).SetText(content)
	tv.SetBorder(true).SetBorderColor(colBorder).SetTitleColor(colInfo).SetTitle(" " + tview.Escape(title) + " ")
	tv.SetBackgroundColor(colBG).SetBorderPadding(0, 0, 1, 1)
	return &textView{title: title, tv: tv, param: p}
}

func (v *textView) name() string               { return v.title }
func (v *textView) primitive() tview.Primitive { return v.tv }
func (v *textView) selected() *Param           { return v.param }
func (v *textView) hints() []hint {
	return []hint{{"j/k", "scroll"}, {"esc", "back"}, {":", "command"}, {"?", "help"}}
}

func (v *textView) handleKey(_ *Shell, ev *tcell.EventKey) bool {
	if ev.Key() == tcell.KeyUp || ev.Key() == tcell.KeyDown || (ev.Key() == tcell.KeyRune && strings.ContainsRune("jkgG", ev.Rune())) {
		v.tv.InputHandler()(ev, func(tview.Primitive) {})
		return true
	}
	return false
}

func newDescribe(p *Param) *textView {
	var b strings.Builder
	row := func(k, val string) { fmt.Fprintf(&b, "%s%-12s%s %s\n", tagDim, k+":", tagReset, val) }
	row("Name", tagText+tview.Escape(p.Name))
	row("Kind", tagInfo+p.Kind.String())
	row("Category", p.Category)
	row("Address", fmt.Sprintf("0x%06X", p.Addr))
	row("Layout", p.Layout)
	row("Equation", p.Equation)
	if p.Unit != "" {
		row("Unit", p.Unit)
	}
	switch p.Kind {
	case KindTable:
		row("Size", fmt.Sprintf("%d rows × %d cols", p.Rows(), p.Cols()))
		if p.Y.Name != "" {
			row("Y axis", axisText(p.Y))
		}
		row("X axis", axisText(p.X))
		row("Range", p.Format(p.Min)+" … "+p.Format(p.Max))
		row("Changed", fmt.Sprintf("%d of %d cells (max Δ %s)", p.ChangedCells(), p.Rows()*p.Cols(), p.Format(p.MaxDelta())))
	case KindScalar:
		row("Value", tagAccent+p.Format(p.CurVal)+tagReset+" "+p.Unit)
		row("Stock", p.Format(p.StockVal)+" "+p.Unit)
		row("Range", p.Format(p.Min)+" … "+p.Format(p.Max))
	case KindFlag:
		row("Mask", fmt.Sprintf("0x%02X", p.Mask))
		row("State", onOff(p.CurOn)+" (stock "+onOff(p.StockOn)+")")
	}
	b.WriteString("\n" + tagDim + "Description" + tagReset + "\n" + tview.Escape(p.Desc) + "\n")
	b.WriteString("\n" + tagDim + "Synthetic demo data: addresses and equations are illustrative." + tagReset)
	return newTextView("describe: "+p.Name, b.String(), p)
}

func axisText(a Axis) string {
	parts := make([]string, len(a.Values))
	for i, v := range a.Values {
		parts[i] = trimFloat(v)
	}
	s := strings.Join(parts, " ")
	if a.Unit != "" {
		s += " " + a.Unit
	}
	return a.Name + ": " + s
}

func trimFloat(v float64) string {
	if v == math.Trunc(v) {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%g", v)
}

func newHelp() *textView {
	k := func(key, desc string) string {
		return fmt.Sprintf("  %s%-14s%s %s\n", tagAccent, tview.Escape(key), tagReset, desc)
	}
	h := func(title string) string { return "\n" + tagInfo + title + tagReset + "\n" }
	var b strings.Builder
	b.WriteString(tagDim + "tun3s demo: a prototype of the navigation model with synthetic data. Read-only." + tagReset + "\n")
	b.WriteString(h("Commands (type : then Enter)"))
	b.WriteString(k(":tables  :t", "table list"))
	b.WriteString(k(":scalars :s", "scalar list"))
	b.WriteString(k(":flags   :f", "flag list"))
	b.WriteString(k(":all     :a", "every parameter"))
	b.WriteString(k(":cat", "categories; Enter filters by category"))
	b.WriteString(k(":diff    :d", "changes against stock"))
	b.WriteString(k(":help", "this screen"))
	b.WriteString(k(":q", "quit"))
	b.WriteString(h("Everywhere"))
	b.WriteString(k("/", "filter: text, c:cat, u:unit, k:kind, m: modified, !not"))
	b.WriteString(k("Enter", "open the selection"))
	b.WriteString(k("d", "describe the selection"))
	b.WriteString(k("Esc  q", "clear the filter, or go back"))
	b.WriteString(k("j k ↑ ↓ g G", "move"))
	b.WriteString(k("Ctrl+c", "quit"))
	b.WriteString(h("Table editor"))
	b.WriteString(k("h j k l ←↓↑→", "move the cursor"))
	b.WriteString(k("H L Home End", "row start / end"))
	b.WriteString(k("g g  G", "first / last row"))
	b.WriteString(k("Tab Shift+Tab", "cycle value → Δ → Δ% → stock"))
	b.WriteString(k("= + - * % i S", "edits (arrive in M3; read-only here)"))
	return newTextView("help", b.String(), nil)
}
