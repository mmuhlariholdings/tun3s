package workbench

import (
	"fmt"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// The menu bar (ADR-0019) is a third view of the action registry: each
// action with a menu name is listed under it, with its key on the right.

type menuDef struct {
	name string
	alt  rune // Alt+alt opens it
}

var menus = []menuDef{
	{"File", 'f'}, {"Edit", 'e'}, {"View", 'v'}, {"Table", 't'}, {"Log", 'o'}, {"Learn", 'l'}, {"Help", 'h'},
}

// menuState is the open menu and its selected item.
type menuState struct {
	menu, sel int
	items     []*action
	drop      rect // the dropdown's item rows, for clicks
}

// menuItems lists the actions under menu i, in registry order.
func menuItems(i int) []*action {
	var out []*action
	for j := range actions {
		if actions[j].menu == menus[i].name {
			out = append(out, &actions[j])
		}
	}
	return out
}

// openMenu opens menu i, or closes the bar when it is already open there.
func (s *Shell) openMenu(i int) {
	i = (i + len(menus)) % len(menus)
	s.mb = &menuState{menu: i, items: menuItems(i)}
	s.input = inputMenu
}

func (s *Shell) closeMenu() {
	s.mb, s.input = nil, inputNone
}

// menuKeyGlobal opens the bar from anywhere no dialog is open: F10, or
// Alt and a menu's letter. It reports whether it used the key.
func (s *Shell) menuKeyGlobal(ev *tcell.EventKey) bool {
	if ev.Key() == tcell.KeyF10 {
		s.openMenu(0)
		return true
	}
	if i := altMenu(ev); i >= 0 {
		s.openMenu(i)
		return true
	}
	return false
}

// altMenu is the menu Alt+letter opens, or -1.
func altMenu(ev *tcell.EventKey) int {
	if ev.Key() != tcell.KeyRune || ev.Modifiers()&tcell.ModAlt == 0 {
		return -1
	}
	r := unicode.ToLower(ev.Rune())
	for i, m := range menus {
		if m.alt == r {
			return i
		}
	}
	return -1
}

func (s *Shell) menuKey(ev *tcell.EventKey) {
	mb := s.mb
	if i := altMenu(ev); i >= 0 {
		if i == mb.menu {
			s.closeMenu()
		} else {
			s.openMenu(i)
		}
		return
	}
	n := len(mb.items)
	switch {
	case ev.Key() == tcell.KeyEscape, ev.Key() == tcell.KeyF10:
		s.closeMenu()
	case ev.Key() == tcell.KeyUp, ev.Key() == tcell.KeyCtrlP, isRune(ev, 'k'):
		mb.sel = (mb.sel + n - 1) % max(1, n)
	case ev.Key() == tcell.KeyDown, ev.Key() == tcell.KeyCtrlN, isRune(ev, 'j'):
		mb.sel = (mb.sel + 1) % max(1, n)
	case ev.Key() == tcell.KeyHome:
		mb.sel = 0
	case ev.Key() == tcell.KeyEnd:
		mb.sel = max(0, n-1)
	case ev.Key() == tcell.KeyLeft, ev.Key() == tcell.KeyBacktab, isRune(ev, 'h'):
		s.openMenu(mb.menu - 1)
	case ev.Key() == tcell.KeyRight, ev.Key() == tcell.KeyTab, isRune(ev, 'l'):
		s.openMenu(mb.menu + 1)
	case ev.Key() == tcell.KeyEnter, isRune(ev, ' '):
		s.runMenuItem(mb.sel)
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
		if i == s.mb.menu {
			s.closeMenu()
		} else {
			s.openMenu(i)
		}
		return
	}
	if s.mb.drop.contains(x, y) {
		s.runMenuItem(y - s.mb.drop.y)
		return
	}
	s.closeMenu()
}

// menuTitleAt is the menu whose title is at x, y on the top bar, or -1. The
// collapsed bar's ≡ Menu opens File.
func (s *Shell) menuTitleAt(x, y int) int {
	for i, r := range s.menuHits {
		if r.contains(x, y) {
			if len(s.menuHits) == 1 {
				if s.mb != nil {
					return s.mb.menu
				}
				return 0
			}
			return i
		}
	}
	return -1
}

// menuTitlesWidth is the room the full titles take on the top bar.
func menuTitlesWidth() int {
	w := 1
	for _, m := range menus {
		w += textWidth(m.name) + 2
	}
	return w
}

// drawMenuTitles draws the titles at x on the top bar: all of them when
// full, else ≡ Menu. It returns where the state may start.
func (s *Shell) drawMenuTitles(screen tcell.Screen, x, y int, full bool) int {
	bar := fgbg(colText, colBarBG)
	s.menuHits = s.menuHits[:0]
	if !full {
		label := " ≡ Menu "
		st := bar
		if s.mb != nil {
			st = fgbg(colTabFG, colInfo).Bold(true)
		}
		s.menuHits = append(s.menuHits, rect{x, y, textWidth(label), 1})
		return text(screen, x, y, label, st)
	}
	for i, m := range menus {
		st, hot := bar, fgbg(colAccent, colBarBG).Underline(true)
		if s.mb != nil && s.mb.menu == i {
			st, hot = fgbg(colTabFG, colInfo).Bold(true), fgbg(colTabFG, colInfo).Bold(true).Underline(true)
		}
		start := x
		x = text(screen, x, y, " ", st)
		for _, r := range m.name {
			if unicode.ToLower(r) == m.alt {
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

// menuKeyText is the key an item shows: its shortcut, Space and its leader
// key, or the milestone it arrives in.
func menuKeyText(a *action) string {
	switch {
	case a.milestone != "":
		return a.milestone
	case a.keys != "":
		return a.keys
	case a.leader != 0:
		return "Space " + string(a.leader)
	}
	return ""
}

// drawMenu draws the open menu's dropdown under its title.
func (s *Shell) drawMenu(screen tcell.Screen, area rect) {
	mb := s.mb
	x := area.x
	if mb.menu < len(s.menuHits) {
		x = s.menuHits[mb.menu].x - 1
	} else if len(s.menuHits) == 1 {
		x = s.menuHits[0].x - 1
	}
	titleW, keyW := 0, 0
	for _, a := range mb.items {
		titleW = max(titleW, textWidth(a.title))
		keyW = max(keyW, textWidth(s.showKeys(menuKeyText(a))))
	}
	w := min(titleW+keyW+7, area.w)
	h := min(len(mb.items)+2, area.h)
	x = clamp(x, area.x, area.x+area.w-w)
	r := rect{x, area.y, w, h}
	panel(screen, r, true, colPopupBG)
	title := menus[mb.menu].name
	if len(s.menuHits) == 1 {
		title = "◂ " + title + " ▸"
	}
	panelTitle(screen, r.x+1, r.y, title, fgbg(colText, colPopupBG).Bold(true))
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
		putStr(screen, r.x+2, y, r.w-keyW-5, a.title, fgbg(col, bg), tview.AlignLeft)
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
