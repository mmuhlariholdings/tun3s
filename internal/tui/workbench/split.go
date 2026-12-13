package workbench

import (
	"github.com/gdamore/tcell/v2"
)

// Split view (FR-UI-8, ADR-0017): the main pane shows two tabs side by
// side. The focused half shows the active tab; the other half keeps the
// tab it had. Tab moves focus from the list to the left half, then the
// right; { } and opening a parameter change the focused half.

// minSplitW is the narrowest main pane that shows both halves.
const minSplitW = 60

// toggleSplit is the palette's split action.
func (s *Shell) toggleSplit() {
	if s.split {
		s.split, s.splitOther = false, nil
		s.toastInfo("One tab at a time again.")
		return
	}
	cur := s.activeTab()
	if cur == nil || len(s.tabs) < 2 {
		s.toastInfo("Open two tabs to split the main pane: Enter opens a parameter, Esc goes back to the list.")
		return
	}
	// The other half shows the tab before this one.
	other := s.tabs[(s.active+len(s.tabs)-1)%len(s.tabs)]
	s.split, s.splitOther, s.splitRight, s.focus = true, other, false, focusMain
	s.toastInfo("Split: Tab moves between the halves, { } changes the focused one, :split again closes it.")
}

// splitOK checks the split still has two different open tabs, and ends it
// when not (a tab was closed).
func (s *Shell) splitOK() bool {
	if !s.split {
		return false
	}
	cur := s.activeTab()
	if cur == nil || s.splitOther == nil || cur == s.splitOther || s.indexOf(s.splitOther) < 0 {
		s.split, s.splitOther = false, nil
		return false
	}
	return true
}

func (s *Shell) indexOf(t *tab) int {
	for i, o := range s.tabs {
		if o == t {
			return i
		}
	}
	return -1
}

// switchHalf moves focus to the other half: its tab becomes the active one.
func (s *Shell) switchHalf() {
	i := s.indexOf(s.splitOther)
	s.splitOther = s.activeTab()
	s.active = i
	s.splitRight = !s.splitRight
}

// tabKey is Tab and Shift+Tab: list ⇄ main, through both halves when split.
func (s *Shell) tabKey(back bool) {
	if !s.splitOK() {
		if s.focus == focusNav {
			s.focus = focusMain
		} else {
			s.focusNavPane()
		}
		return
	}
	switch {
	case s.focus == focusNav:
		s.focus = focusMain
		if s.splitRight != back { // land on the left going forward, the right going back
			s.switchHalf()
		}
	case s.splitRight == back: // left going forward, right going back
		s.switchHalf()
	default:
		s.focusNavPane()
	}
}

// showingOther reports whether t is in the unfocused half, so opening it
// moves focus there rather than showing it twice. It changes nothing.
func (s *Shell) showingOther(t *tab) bool { return s.split && t != nil && t == s.splitOther }

// drawSplit draws both halves of the main pane.
func (s *Shell) drawSplit(screen tcell.Screen, r rect) {
	lw := r.w / 2
	left, right := rect{r.x, r.y, lw, r.h}, rect{r.x + lw, r.y, r.w - lw, r.h}
	cur, other := s.activeTab(), s.splitOther
	lt, rt := cur, other
	if s.splitRight {
		lt, rt = other, cur
	}
	focused := s.focus == focusMain
	s.tabRects = s.tabRects[:0]
	for _, h := range []struct {
		r rect
		t *tab
	}{{left, lt}, {right, rt}} {
		on := h.t == cur && focused
		panel(screen, h.r, on, colBG)
		st := fg(colDim)
		if on {
			st = fgbg(colTabFG, colAccent).Bold(true)
		} else if h.t == cur {
			st = fgbg(colText, colSelectLo).Bold(true)
		}
		label := s.tabLabel(h.t)
		text(screen, h.r.x+1, h.r.y, label, st)
		in := h.r.inner()
		in.y++
		in.h--
		s.drawTab(screen, in, h.t, on)
	}
	s.splitRects = [2]rect{left, right}
}

// clickSplit focuses the half under a click.
func (s *Shell) clickSplit(x, y int) {
	onRight := s.splitRects[1].contains(x, y)
	if onRight != s.splitRight {
		s.switchHalf()
	}
}
