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

// --- categories --------------------------------------------------------------

type categoriesView struct {
	ds    *Dataset
	prefs *prefs
	cats  []string
	table *tview.Table
}

func newCategoriesView(ds *Dataset, pr *prefs) *categoriesView {
	v := &categoriesView{ds: ds, prefs: pr, cats: ds.Categories(), table: tview.NewTable()}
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
	return []hint{{"enter", "show params"}, {"j/k", "up/down"}, {"esc", "back"}}
}

func (v *categoriesView) handleKey(s *Shell, ev *tcell.EventKey) bool {
	if ev.Key() == tcell.KeyEnter {
		r, _ := v.table.GetSelection()
		if r >= 1 && r <= len(v.cats) {
			all := newAllView(v.ds, v.prefs)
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

// lines counts the rendered lines, for sizing the help overlay.
func (v *textView) lines() int { return strings.Count(v.tv.GetText(false), "\n") + 1 }

func (v *textView) name() string               { return v.title }
func (v *textView) primitive() tview.Primitive { return v.tv }
func (v *textView) selected() *Param           { return v.param }
func (v *textView) hints() []hint {
	return []hint{{"j/k", "scroll"}, {"esc", "back"}}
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

// newHelp builds the help overlay: keys for the current view first, then the rest.
func newHelp(current view) *textView {
	k := func(key, desc string) string {
		return fmt.Sprintf("  %s%-15s%s %s\n", tagAccent, tview.Escape(key), tagReset, desc)
	}
	h := func(title string) string { return "\n" + tagInfo + "[::b]" + title + "[::-]" + tagReset + "\n" }
	var b strings.Builder
	b.WriteString(tagDim + "Synthetic data, read-only. Esc or ? closes this window." + tagReset + "\n")
	if ed, ok := current.(*tableEditor); ok {
		b.WriteString(h("Table editor: " + tview.Escape(ed.p.Name)))
		b.WriteString(k("h j k l  ←↓↑→", "move the cursor"))
		b.WriteString(k("H L  Home End", "start / end of the row"))
		b.WriteString(k("gg  G", "first / last row"))
		b.WriteString(k("Tab  Shift+Tab", "display: Value → Δ → Δ% → Stock"))
		b.WriteString(k("= + - * % i S", "edits (arrive in M3)"))
		b.WriteString(tagDim + "  Underlined cells differ from stock." + tagReset + "\n")
		b.WriteString(tagDim + "  The bar above the grid is the colour scale for the current mode." + tagReset + "\n")
	} else {
		b.WriteString(h("Lists"))
		b.WriteString(k("j k  ↑ ↓  g G", "move"))
		b.WriteString(k("Enter", "open a parameter, or fold a group"))
		b.WriteString(k("Space  h  l", "fold / collapse / expand a group"))
		b.WriteString(k("o", "organise by category, type or none"))
		b.WriteString(k("p", "preview pane on / off (100+ columns)"))
		b.WriteString(k("/", "filter: text, c:cat, u:unit, k:kind, m: changed, !not"))
	}
	b.WriteString(h("Everywhere"))
	b.WriteString(k("1 … 6", "Tables, Scalars, Flags, All, Diff, Categories"))
	b.WriteString(k(":", "palette: run a command or jump to any parameter"))
	b.WriteString(k("d", "describe the selection"))
	b.WriteString(k("Esc  q", "clear the filter, or go back one level"))
	b.WriteString(k("Ctrl+c  :q", "quit"))
	tv := newTextView("help", strings.TrimRight(b.String(), "\n"), nil)
	tv.tv.SetBorderColor(colAccent).SetBackgroundColor(colHeaderBG).SetBorderPadding(0, 0, 2, 2)
	tv.tv.SetTextStyle(tcell.StyleDefault.Background(colHeaderBG).Foreground(colText))
	return tv
}
