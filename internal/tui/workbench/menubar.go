package workbench

import (
	"fmt"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// The menu bar (ADR-0019) is a third view of the action registry: each
// action with a menu name is listed under it, with its letter on the left
// and its direct key on the right. Space opens it (ADR-0022): a menu's
// letter opens that menu, and an item's letter runs it.

type menuDef struct {
	name   string
	letter rune // opens it once Space has opened the bar
}

var menus = []menuDef{
	{"File", 'f'}, {"Edit", 'e'}, {"View", 'v'}, {"Table", 't'}, {"Learn", 'l'}, {"AI", 'a'}, {"Help", 'h'},
}

// menuState is the menu bar while it has focus: the highlighted menu,
// whether its dropdown is open, and the selected item.
type menuState struct {
	menu, sel int
	open      bool
	items     []*action
	drop      rect // the dropdown's item rows, for clicks
}

// menuItems lists the actions under menu i that are offered now, in
// registry order.
func (s *Shell) menuItems(i int) []*action {
	var out []*action
	for j := range actions {
		if actions[j].menu == menus[i].name && actions[j].shown(s) {
			out = append(out, &actions[j])
		}
	}
	return out
}

// openBar gives the menu bar focus with no menu open yet: the titles show
// their letters.
func (s *Shell) openBar() {
	s.mb = &menuState{}
	s.input = inputMenu
}

// openMenu opens menu i's dropdown.
func (s *Shell) openMenu(i int) {
	i = (i + len(menus)) % len(menus)
	s.mb = &menuState{menu: i, open: true, items: s.menuItems(i)}
	s.input = inputMenu
}

func (s *Shell) closeMenu() {
	s.mb, s.input = nil, inputNone
}

// menuByLetter is the menu a letter opens, or -1.
func menuByLetter(ev *tcell.EventKey) int {
	if ev.Key() != tcell.KeyRune {
		return -1
	}
	for i, m := range menus {
		if m.letter == ev.Rune() {
			return i
		}
	}
	return -1
}

func (s *Shell) menuKey(ev *tcell.EventKey) {
	mb := s.mb
	if !mb.open {
		s.barKey(ev)
		return
	}
	n := len(mb.items)
	switch {
	case ev.Key() == tcell.KeyEscape:
		mb.open, mb.items = false, nil // back to the titles
	case ev.Key() == tcell.KeyUp, ev.Key() == tcell.KeyCtrlP:
		mb.sel = (mb.sel + n - 1) % max(1, n)
	case ev.Key() == tcell.KeyDown, ev.Key() == tcell.KeyCtrlN:
		mb.sel = (mb.sel + 1) % max(1, n)
	case ev.Key() == tcell.KeyHome:
		mb.sel = 0
	case ev.Key() == tcell.KeyEnd:
		mb.sel = max(0, n-1)
	case ev.Key() == tcell.KeyLeft, ev.Key() == tcell.KeyBacktab:
		s.openMenu(mb.menu - 1)
	case ev.Key() == tcell.KeyRight, ev.Key() == tcell.KeyTab:
		s.openMenu(mb.menu + 1)
	case ev.Key() == tcell.KeyEnter:
		s.runMenuItem(mb.sel)
	case isRune(ev, ' '):
		s.closeMenu()
	case ev.Key() == tcell.KeyRune:
		for i, a := range mb.items {
			if a.letter == ev.Rune() {
				s.runMenuItem(i)
				return
			}
		}
		s.toastInfo(fmt.Sprintf("Nothing on %c in %s.", ev.Rune(), menus[mb.menu].name))
	}
}

// barKey handles a key while the bar has focus and no menu is open.
func (s *Shell) barKey(ev *tcell.EventKey) {
	mb := s.mb
	if i := menuByLetter(ev); i >= 0 {
		s.openMenu(i)
		return
	}
	switch {
	case ev.Key() == tcell.KeyEscape, isRune(ev, ' '):
		s.closeMenu()
	case ev.Key() == tcell.KeyLeft, ev.Key() == tcell.KeyBacktab:
		mb.menu = (mb.menu + len(menus) - 1) % len(menus)
	case ev.Key() == tcell.KeyRight, ev.Key() == tcell.KeyTab:
		mb.menu = (mb.menu + 1) % len(menus)
	case ev.Key() == tcell.KeyEnter, ev.Key() == tcell.KeyDown:
		s.openMenu(mb.menu)
	case ev.Key() == tcell.KeyRune:
		s.toastInfo(fmt.Sprintf("No menu on %c: the menus are f e v t l a h.", ev.Rune()))
	}
}

func isRune(ev *tcell.EventKey, r rune) bool {
	return ev.Key() == tcell.KeyRune && ev.Rune() == r && ev.Modifiers()&tcell.ModAlt == 0
}

func (s *Shell) runMenuItem(i int) {
	if i < 0 || i >= len(s.mb.items) {
		return
	}
	a := s.mb.items[i]
	s.closeMenu()
	s.runAction(*a)
}

// menuClick handles a click while the bar is open: a title switches menus,
// an item runs, anywhere else closes.
func (s *Shell) menuClick(x, y int) {
	if i := s.menuTitleAt(x, y); i >= 0 {
		if i == s.mb.menu && s.mb.open {
			s.closeMenu()
		} else {
			s.openMenu(i)
		}
		return
	}
	if s.mb.open && s.mb.drop.contains(x, y) {
		s.runMenuItem(y - s.mb.drop.y)
		return
	}
	s.closeMenu()
}

// menuTitleAt is the menu whose title is at x, y on the top bar, or -1.
func (s *Shell) menuTitleAt(x, y int) int {
	for i, r := range s.menuHits {
		if r.contains(x, y) {
			return i
		}
	}
	return -1
}

// drawMenuTitles draws every menu title at x on the top bar. It returns
// where the bar's title may start.
func (s *Shell) drawMenuTitles(screen tcell.Screen, x, y int) int {
	bar := fgbg(colText, colBarBG)
	s.menuHits = s.menuHits[:0]
	for i, m := range menus {
		st, hot := bar, fgbg(colAccent, colBarBG).Underline(true)
		switch {
		case s.mb != nil && s.mb.menu == i:
			st, hot = fgbg(colTabFG, colInfo).Bold(true), fgbg(colTabFG, colInfo).Bold(true).Underline(true)
		case s.mb != nil:
			hot = hot.Bold(true) // the bar has focus: its letters stand out
		}
		start := x
		x = text(screen, x, y, " ", st)
		for _, r := range m.name {
			if unicode.ToLower(r) == m.letter {
				x = text(screen, x, y, string(r), hot)
				hot = st // underline the first match only
			} else {
				x = text(screen, x, y, string(r), st)
			}
		}
		x = text(screen, x, y, " ", st)
		s.menuHits = append(s.menuHits, rect{start, y, x - start, 1})
	}
	return x
}

// menuKeyText is the key an item shows on the right: its direct key, or
// the milestone it arrives in.
func menuKeyText(a *action) string {
	if a.milestone != "" {
		return a.milestone
	}
	return a.keys
}

// drawMenu draws the open menu's dropdown under its title.
func (s *Shell) drawMenu(screen tcell.Screen, area rect) {
	mb := s.mb
	if !mb.open {
		return // only the titles, with their letters
	}
	x := area.x
	if mb.menu < len(s.menuHits) {
		x = s.menuHits[mb.menu].x - 1
	}
	titleW, keyW := 0, 0
	for _, a := range mb.items {
		titleW = max(titleW, textWidth(a.title))
		keyW = max(keyW, textWidth(s.showKeys(menuKeyText(a))))
	}
	w := min(titleW+keyW+10, area.w) // letter, gap, title, gap, key
	h := min(len(mb.items)+2, area.h)
	x = clamp(x, area.x, area.x+area.w-w)
	r := rect{x, area.y, w, h}
	panel(screen, r, true, colPopupBG)
	panelTitle(screen, r.x+1, r.y, menus[mb.menu].name, fgbg(colText, colPopupBG).Bold(true))
	mb.drop = rect{r.x + 1, r.y + 1, r.w - 2, h - 2}
	for i, a := range mb.items {
		y := r.y + 1 + i
		if y >= r.y+r.h-1 {
			break
		}
		bg := colPopupBG
		if i == mb.sel {
			bg = colSelectBG
		}
		col, keyCol := colText, colAccent
		if a.milestone != "" {
			col, keyCol = colDim, colDim
		}
		putStr(screen, r.x+1, y, r.w-2, "", fgbg(col, bg), tview.AlignLeft)
		if a.letter != 0 {
			text(screen, r.x+2, y, string(a.letter), fgbg(colAccent, bg).Bold(true))
		}
		putStr(screen, r.x+5, y, r.w-keyW-8, a.title, fgbg(col, bg), tview.AlignLeft)
		putStr(screen, r.x+r.w-keyW-2, y, keyW, s.showKeys(menuKeyText(a)), fgbg(keyCol, bg), tview.AlignRight)
	}
}

// sendKey runs an edit key on the open tab, as if it were pressed: the
// Edit and Table menus use it, so each key's behaviour stays in one place.
func (s *Shell) sendKey(r rune) {
	t := s.activeTab()
	if t == nil || t.p.Kind == KindLog {
		s.toastInfo(fmt.Sprintf("Open a parameter first: this is the %c key in a table, scalar or flag.", r))
		return
	}
	s.focus = focusMain
	s.dispatch(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
}
