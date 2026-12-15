package workbench

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/diff"
	"github.com/mmuhlariholdings/tun3s/internal/tui/logview"
)

// Minimum terminal size (ADR-0016).
const minW, minH = 80, 24

// Responsive breakpoints (ADR-0017).
const (
	wideW      = 140 // roomier side panes
	inspectorW = 110 // the inspector needs at least this many columns
	splitW     = 100 // below this, an open editor takes the full width
)

type focus int

const (
	focusNav focus = iota
	focusMain
)

// inputMode is set while something captures the keyboard.
type inputMode int

const (
	inputNone inputMode = iota
	inputFilter
	inputPalette
	inputHelp
	inputPrompt     // the value prompt of an edit
	inputMessage    // a revision's message (Ctrl+S in a workspace)
	inputExport     // the export path, then its confirmation
	inputWorkspaces // the workspace list (:ws)
	inputOverlay    // the overlay settings (O)
	inputTheme      // the theme picker (View menu)
	inputFiles      // the file picker (Ctrl+O)
	inputConfirm    // unsaved changes: save, discard or cancel
	inputNewWS      // the new-workspace form
	inputMenu       // the menu bar has focus (Space)
	inputAI         // the AI form, or the question before turning AI off
	inputProposal   // a proposed cell's value, before accepting
	inputDeclare    // an answer about the car, for a programme
)

// tab is an open parameter. Tables keep their own cursor and display mode.
type tab struct {
	p  *Param
	ed *tableEditor
	lv *logview.View // for logs
	fd *logFindings  // the log's findings (findings.go)
	hx *hexView      // the parameter's bytes (Space v h)
	rv *revView      // the revision history (Space f r)
	lc *learnView    // the help centre (Space l c)
	mv *missionView  // the missions (training mode)
	df *diffView     // what changed between two revisions
	ai *aiView       // an AI explanation (Space a x, X, w)
	pv *proposalView // proposals to review (Space a r)
	pg *pgView       // tuning programmes (Space a p)
	// cmp marks a table comparing two revisions: read-only.
	cmp bool
	// from is the tab this one was opened from (Enter in a revisions or
	// diff tab); Esc goes back to it while it is open. Nil for tabs opened
	// from the list, the palette or the Space menu.
	from *tab
}

// opener is the open tab that t was opened from, or -1.
func (s *Shell) opener(t *tab) int {
	if t == nil || t.from == nil {
		return -1
	}
	for i, o := range s.tabs {
		if o == t.from {
			return i
		}
	}
	return -1
}

// Shell is the whole workbench: top bar, navigator, editor tabs, inspector,
// status line and key bar, plus overlays.
type Shell struct {
	ds      *Dataset
	nav     *navigator
	welcome *welcome
	tabs    []*tab
	active  int // index into tabs, or -1 for the start screen
	focus   focus
	input   inputMode

	showNav, showInspector, zoom bool

	palQuery string
	palSel   int
	palRect  rect
	helpOff  int

	toast      string
	toastColor tcell.Color

	// Geometry from the last draw, for mouse hits.
	navRect, mainRect, inspRect rect
	tabRects                    []rect

	be        *backend // nil when read-only
	prompt    prompt
	clip      [][]float64  // the last copied cells
	screen    tcell.Screen // from the last draw, for the system clipboard
	quitArmed bool         // q was pressed once with unsaved changes

	// Workspace dialogs (history.go).
	line      string          // the revision message or export path being typed
	lineFresh bool            // line is still the suggestion: typing replaces it
	pending   diff.Result     // what the revision being saved records
	plan      *app.ExportPlan // the export waiting for confirmation
	planAI    *string         // the tag chosen, once y or f was pressed with proposed cells: asks again
	wsNames   []string        // the workspace list
	wsSel     int

	ov ovState // the datalog overlay (overlay.go)

	// Settings (settings.go).
	st             Settings
	keys           map[string]string // keymap overrides: pressed key → default key
	keysBack       map[string]string // context|default key → the override that sends it
	themeWas       themeChoice       // the theme before Space v m, for Esc
	themeSel       int
	coloursChecked bool

	// Split view (split.go).
	split      bool
	splitOther *tab // the tab in the unfocused half
	splitRight bool // the active tab is in the right half
	splitRects [2]rect

	// Files (files.go).
	pk          *picker
	pickDir     string        // the picker's last folder
	paths       sessionPaths  // the files this session was opened from
	confirmNext func()        // what runs once unsaved changes are dealt with
	nw          *newWS        // the new-workspace form, while open
	mb          *menuState    // the open menu
	ms          *missionState // the training mode, once started (missions.go)

	// Proposals (proposals.go), loaded once and again after changes.
	props       []*app.ProposalSet
	propsLoaded bool
	menuHits    []rect   // menu titles on the top bar, for clicks
	ais         *aiSetup // the AI form, while open (aisetup.go)

	// post runs f on the UI goroutine and redraws; nil in tests, where
	// AI answers arrive before sendAI returns.
	post   func(f func())
	copied string // the text last put on the clipboard

	root tview.Primitive

	// Quit is called on q or Ctrl+C.
	Quit func()
}

// NewShell builds the workbench on the given dataset.
func NewShell(ds *Dataset) *Shell {
	s := &Shell{
		ds: ds, nav: newNavigator(ds), welcome: newWelcome(ds), active: -1,
		showNav: true, showInspector: true, Quit: func() {},
	}
	s.root = &frame{Box: tview.NewBox(), s: s}
	s.nav.hits = s.hasHits
	return s
}

// Root is the primitive to hand to tview.Application.SetRoot.
func (s *Shell) Root() tview.Primitive { return s.root }

func (s *Shell) activeTab() *tab {
	if s.active < 0 || s.active >= len(s.tabs) {
		return nil
	}
	return s.tabs[s.active]
}

// open shows a parameter in a tab, reusing its tab if it is already open.
func (s *Shell) open(p *Param) {
	s.focus = focusMain
	s.nav.selectParam(p)
	for i, t := range s.tabs {
		if t.p == p && t.hx == nil {
			if s.showingOther(t) {
				s.switchHalf()
				return
			}
			s.active = i
			return
		}
	}
	if p.Err != "" {
		s.toastInfo("Can't read " + p.Name + ": " + p.Err)
		return
	}
	t := &tab{p: p}
	switch p.Kind {
	case KindTable:
		t.ed = newTableEditor(p)
	case KindLog:
		t.lv = logview.New(p.Log)
		t.fd = s.findLog(p.Log)
		t.lv.Marks = t.fd.marks()
	default:
	}
	s.tabs = append(s.tabs, t)
	s.active = len(s.tabs) - 1
}

// target is the parameter an action applies to: the open tab's, or the one
// selected in the list or on the start screen.
func (s *Shell) target() *Param {
	if t := s.activeTab(); t != nil && s.focus == focusMain {
		return t.p
	}
	if s.focus == focusMain {
		if p := s.welcome.selected(); p != nil {
			return p
		}
	}
	return s.nav.selected()
}

// openHex opens a hex tab for the target parameter.
func (s *Shell) openHex() {
	p := s.target()
	switch {
	case s.ds.ROMBytes == nil:
		s.toastInfo("The hex view needs a ROM: open one with tun3s open.")
		return
	case p == nil || p.Kind == KindLog:
		s.toastInfo("Select a parameter for the hex view.")
		return
	case p.End <= p.Start:
		s.toastInfo(p.Name + " has no bytes in the ROM.")
		return
	}
	s.focus = focusMain
	for i, t := range s.tabs {
		if t.p == p && t.hx != nil {
			s.active = i
			return
		}
	}
	s.tabs = append(s.tabs, &tab{p: p, hx: newHexView(p, s.ds.ROMBytes, s.ds.StockBytes)})
	s.active = len(s.tabs) - 1
}

// toggleRaw switches the open table between engineering and raw values.
func (s *Shell) toggleRaw() {
	t := s.activeTab()
	if t == nil || t.ed == nil || !t.p.HasRaw() {
		s.toastInfo("Raw values: open a table from a ROM first. Scalars and flags show theirs on the card.")
		return
	}
	t.ed.raw = !t.ed.raw
	if t.ed.raw {
		s.toastInfo("Showing raw values.")
	} else {
		s.toastInfo("Showing engineering values.")
	}
}

func (s *Shell) closeTab() {
	if s.activeTab() == nil {
		s.toastInfo("No tab is open.")
		return
	}
	if t := s.activeTab(); t.ai != nil {
		t.ai.stop()
	}
	s.tabs = append(s.tabs[:s.active], s.tabs[s.active+1:]...)
	s.active = min(s.active, len(s.tabs)-1)
}

func (s *Shell) cycleTab(d int) {
	if len(s.tabs) == 0 {
		s.toastInfo("No tabs are open. Enter opens a parameter.")
		return
	}
	s.active = (max(s.active, 0) + d + len(s.tabs)) % len(s.tabs)
	if s.showingOther(s.tabs[s.active]) {
		s.active = (s.active + d + len(s.tabs)) % len(s.tabs)
	}
	s.focus = focusMain
}

func (s *Shell) focusNavPane() {
	s.focus = focusNav
	s.showNav = true
}

func (s *Shell) toggleNav() {
	s.showNav = !s.showNav
	if !s.showNav && s.focus == focusNav {
		s.focus = focusMain
	}
}

func (s *Shell) setGroup(g groupMode) {
	s.nav.setGroup(g)
	s.focusNavPane()
	s.toastInfo("Grouped by " + groupNames[g] + ". Press c in the list to change.")
}

func (s *Shell) startFilter() {
	s.focusNavPane()
	s.input = inputFilter
}

func (s *Shell) openHelp() {
	s.input = inputHelp
	s.helpOff = 0
}

// HandleKey processes one key event. All input goes through here, which keeps
// the workbench deterministic and testable without a running application.
func (s *Shell) HandleKey(ev *tcell.EventKey) {
	if s.input != inputNone || s.picker() != nil {
		ev = s.remapDialog(ev)
	}
	switch s.input {
	case inputHelp:
		s.helpKey(ev)
		return
	case inputPalette:
		s.paletteKey(ev)
		return
	case inputFilter:
		s.filterKey(ev)
		return
	case inputPrompt:
		s.toast = ""
		s.promptKey(ev)
		return
	case inputMessage:
		s.toast = ""
		s.messageKey(ev)
		return
	case inputExport:
		s.toast = ""
		s.exportKey(ev)
		return
	case inputProposal:
		s.toast = ""
		s.proposalValueKey(ev)
		return
	case inputDeclare:
		s.toast = ""
		s.declareKey(ev)
		return
	case inputWorkspaces:
		s.workspacesKey(ev)
		return
	case inputOverlay:
		s.toast = ""
		s.overlayKey(ev)
		return
	case inputTheme:
		s.themeKey(ev)
		return
	case inputFiles:
		s.toast = ""
		s.filesKey(ev)
		return
	case inputConfirm:
		s.confirmKey(ev)
		return
	case inputNewWS:
		s.toast = ""
		s.newWSKey(ev)
		return
	case inputAI:
		s.toast = ""
		s.aiSetupKey(ev)
		return
	case inputMenu:
		s.toast = ""
		s.menuKey(ev)
		return
	case inputNone:
	}
	if lv := s.picker(); lv != nil {
		lv.HandleKey(ev)
		return
	}
	if ev = s.remap(ev); ev == nil {
		return // the override ran an action with no default key
	}
	s.dispatch(ev)
}

// dispatch handles a key in the workbench, after the keymap.
func (s *Shell) dispatch(ev *tcell.EventKey) {
	s.toast = ""
	if (ev.Key() != tcell.KeyRune || ev.Rune() != 'q') && ev.Key() != tcell.KeyCtrlC {
		s.quitArmed = false
	}
	switch ev.Key() {
	case tcell.KeyCtrlC:
		s.quit()
		return
	case tcell.KeyCtrlR:
		s.undo(true)
		return
	case tcell.KeyCtrlP:
		s.openPalette()
		return
	case tcell.KeyCtrlO:
		s.openFiles()
		return
	case tcell.KeyCtrlS:
		s.save()
		return
	case tcell.KeyTab, tcell.KeyBacktab:
		s.tabKey(ev.Key() == tcell.KeyBacktab)
		return
	case tcell.KeyEscape:
		s.escape()
		return
	case tcell.KeyRune:
		switch ev.Rune() {
		case ':':
			s.openPalette()
			return
		case ' ':
			s.openBar()
			return
		case '/':
			s.startFilter()
			return
		case '?':
			s.openHelp()
			return
		case 'q':
			s.quit()
			return
		case 'u', 'U':
			s.undo(ev.Rune() == 'U')
			return
		case '{':
			s.cycleTab(-1)
			return
		case '}':
			s.cycleTab(1)
			return
		case 'x':
			s.closeTab()
			return
		case 'z':
			s.zoom = !s.zoom
			return
		}
	}
	if s.focus == focusNav {
		if p, used := s.nav.handleKey(ev); used {
			if p != nil {
				s.open(p)
			}
			return
		}
	} else if t := s.activeTab(); t != nil {
		if ev.Key() == tcell.KeyRune && ev.Rune() == 'o' && t.ed != nil {
			s.cycleOverlay()
			return
		}
		if ev.Key() == tcell.KeyRune && ev.Rune() == 'O' && t.lv == nil {
			s.openOverlaySettings()
			return
		}
		if s.editKey(ev) {
			return
		}
		var used bool
		var msg string
		switch {
		case t.rv != nil:
			used = s.revKey(t.rv, ev)
		case t.lc != nil:
			used = s.learnKey(t.lc, ev)
		case t.ai != nil:
			used = s.aiKey(t.ai, ev)
		case t.mv != nil:
			used = s.missionKey(t.mv, ev)
		case t.df != nil:
			used = s.diffKey(t.df, ev)
		case t.pv != nil:
			used = s.proposalKey(t.pv, ev)
		case t.pg != nil:
			used = s.programmeKey(t.pg, ev)
		case t.ed != nil:
			used, msg = t.ed.handleKey(ev)
		case t.lv != nil && !t.lv.Picking && (isRune(ev, 'f') || isRune(ev, 'F')):
			used, msg = true, t.fd.jump(t.lv, ev.Rune() == 'f')
		case t.lv != nil:
			used, msg = t.lv.HandleKey(ev)
		case t.hx != nil:
			used = t.hx.handleKey(ev)
		}
		if used && msg != "" {
			if t.lv != nil {
				s.toastInfo(msg)
			} else {
				s.toastWarn(msg)
			}
		}
	} else if p, used := s.welcome.handleKey(ev); used {
		if p != nil {
			s.open(p)
		}
	}
}

// escape steps back: editor → the tab it was opened from → list → clear
// filter.
func (s *Shell) escape() {
	t := s.activeTab()
	switch {
	case s.focus == focusMain && t != nil && t.ed != nil && t.ed.selecting:
		t.ed.selecting = false
	case s.zoom:
		s.zoom = false
	case s.focus == focusMain && t != nil && t.lc != nil && t.lc.back():
	case s.focus == focusMain && t != nil && t.ai != nil && t.ai.escape():
	case s.focus == focusMain && t != nil && t.mv != nil && t.mv.back(s.ms):
	case s.focus == focusMain && s.opener(t) >= 0:
		s.active = s.opener(t)
	case s.focus == focusMain:
		s.focusNavPane()
	case s.nav.q != "":
		s.nav.setFilter("")
	default:
		s.toastInfo("Press q to quit.")
	}
}

// filterKey edits the navigator filter. Arrows move the selection while you
// type, and Enter opens it, as in fzf.
func (s *Shell) filterKey(ev *tcell.EventKey) {
	n := s.nav
	switch ev.Key() {
	case tcell.KeyEscape:
		n.setFilter("")
		s.input = inputNone
	case tcell.KeyEnter:
		s.input = inputNone
		if p := n.selected(); p != nil {
			s.open(p)
		}
	case tcell.KeyUp, tcell.KeyCtrlP:
		n.move(-1)
	case tcell.KeyDown, tcell.KeyCtrlN:
		n.move(1)
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		r := []rune(n.q)
		if len(r) == 0 {
			s.input = inputNone
			return
		}
		n.setFilter(string(r[:len(r)-1]))
	case tcell.KeyCtrlU:
		n.setFilter("")
	case tcell.KeyRune:
		n.setFilter(n.q + string(ev.Rune()))
	}
}

// HandleMouse processes a click or wheel event at screen position x, y.
func (s *Shell) HandleMouse(action tview.MouseAction, x, y int) {
	wheel := 0
	switch action {
	case tview.MouseScrollUp:
		wheel = -3
	case tview.MouseScrollDown:
		wheel = 3
	case tview.MouseLeftClick:
	default:
		return
	}
	if s.input == inputMenu {
		if wheel == 0 {
			s.menuClick(x, y)
		}
		return
	}
	if s.input == inputNone && wheel == 0 {
		if i := s.menuTitleAt(x, y); i >= 0 {
			s.openMenu(i)
			return
		}
	}
	switch s.input {
	case inputPalette:
		items := s.paletteItems()
		switch {
		case wheel != 0:
			s.palSel = clamp(s.palSel+wheel/3, 0, len(items)-1)
		case s.palRect.contains(x, y) && y-s.palRect.y < len(items):
			s.palSel = y - s.palRect.y
			s.paletteKey(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))
		default:
			s.input = inputNone
		}
		return
	case inputHelp:
		if wheel != 0 {
			s.helpOff = max(0, s.helpOff+wheel)
		} else {
			s.input = inputNone
		}
		return
	case inputFilter, inputPrompt, inputWorkspaces:
		s.input = inputNone
	case inputMessage, inputExport, inputOverlay, inputTheme:
		return // finish or cancel these with the keyboard
	case inputNone:
	}
	if lv := s.picker(); lv != nil {
		if wheel != 0 {
			lv.Wheel(x, y, wheel/3)
		} else {
			lv.Click(x, y)
		}
		return
	}
	s.toast = ""
	if wheel != 0 {
		switch {
		case s.navRect.contains(x, y):
			s.nav.move(wheel)
		case s.mainRect.contains(x, y):
			switch t := s.activeTab(); {
			case t == nil:
				s.welcome.sel = clamp(s.welcome.sel+wheel/3, 0, s.welcome.n()-1)
			case t.ed != nil:
				t.ed.row = clamp(t.ed.row+wheel, 0, t.p.Rows()-1)
			case t.hx != nil:
				t.hx.off += wheel
				t.hx.clampOff()
			case t.lv != nil:
				t.lv.Wheel(x, y, wheel/3)
			case t.lc != nil && t.lc.open >= 0:
				t.lc.scroll = max(0, t.lc.scroll+wheel)
			case t.lc != nil:
				t.lc.sel = clamp(t.lc.sel+wheel/3, 0, len(t.lc.articles)-1)
			case t.mv != nil:
				t.mv.scroll = max(0, t.mv.scroll+wheel)
			case t.ai != nil:
				t.ai.scroll = max(0, t.ai.scroll+wheel)
			}
		}
		return
	}
	for i, r := range s.tabRects {
		if r.contains(x, y) {
			s.active, s.focus = i, focusMain
			return
		}
	}
	switch {
	case s.navRect.contains(x, y):
		s.focus = focusNav
		if p := s.nav.click(x, y); p != nil {
			s.open(p)
		}
	case s.mainRect.contains(x, y):
		s.focus = focusMain
		if s.splitOK() && s.mainRect.w >= minSplitW {
			s.clickSplit(x, y)
		}
		if t := s.activeTab(); t != nil {
			if t.ed != nil {
				t.ed.click(x, y)
			}
			if t.lv != nil {
				t.lv.Click(x, y)
			}
			if t.lc != nil {
				t.lc.click(x, y)
			}
			if t.mv != nil {
				t.mv.click(s.ms, x, y, s.startMission)
			}
		} else if p := s.welcome.click(x, y); p != nil {
			s.open(p)
		}
	}
}

// --- drawing -------------------------------------------------------------------

// frame is the root primitive; it draws the whole workbench.
type frame struct {
	*tview.Box
	s *Shell
}

func (f *frame) Draw(screen tcell.Screen) {
	x, y, w, h := f.GetRect()
	f.s.draw(screen, rect{x, y, w, h})
}

func (s *Shell) draw(screen tcell.Screen, r rect) {
	s.screen = screen
	s.checkColours(screen)
	fill(screen, r, fg(colText))
	if r.w < minW || r.h < minH {
		msg := fmt.Sprintf("tun3s needs at least %d×%d (this terminal is %d×%d)", minW, minH, r.w, r.h)
		putStr(screen, r.x, r.y+r.h/2, r.w, msg, fg(colAccent), tview.AlignCenter)
		return
	}
	s.drawTopBar(screen, rect{r.x, r.y, r.w, 1})
	body := rect{r.x, r.y + 1, r.w, r.h - 3}
	s.layoutPanes(body)
	if !s.navRect.empty() {
		s.nav.draw(screen, s.navRect, s.focus == focusNav, s.input == inputFilter)
	}
	if !s.mainRect.empty() {
		s.drawMain(screen, s.mainRect)
	}
	if !s.inspRect.empty() {
		s.drawInspector(screen, s.inspRect)
	}
	s.drawStatus(screen, rect{r.x, r.y + r.h - 2, r.w, 1})
	s.drawKeyBar(screen, rect{r.x, r.y + r.h - 1, r.w, 1})

	s.drawToast(screen, body)
	switch s.input {
	case inputPalette:
		s.drawPalette(screen, body)
	case inputHelp:
		s.drawHelp(screen, body)
	case inputPrompt:
		s.drawPrompt(screen, s.mainRect)
	case inputMessage:
		s.drawMessage(screen, body)
	case inputExport:
		s.drawExport(screen, body)
	case inputProposal:
		s.drawProposalValue(screen, body)
	case inputDeclare:
		s.drawDeclare(screen, body)
	case inputWorkspaces:
		s.drawWorkspaces(screen, body)
	case inputOverlay:
		s.drawOverlaySettings(screen, body)
	case inputTheme:
		s.drawThemes(screen, body)
	case inputFiles:
		s.drawPicker(screen, body)
	case inputConfirm:
		s.drawConfirm(screen, body)
	case inputNewWS:
		s.drawNewWS(screen, body)
	case inputAI:
		s.drawAISetup(screen, body)
	case inputMenu:
		s.drawMenu(screen, body)
	case inputNone, inputFilter:
		if lv := s.picker(); lv != nil {
			lv.DrawPicker(screen, body.x, body.y, body.w, body.h)
		}
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// layoutPanes splits the body into navigator, editor and inspector. Narrow
// terminals give an open editor the whole width; zoom shows only the focused pane.
func (s *Shell) layoutPanes(body rect) {
	navW, inspW := 28, 0
	if body.w >= inspectorW {
		navW, inspW = 30, 32
	}
	if body.w >= wideW {
		navW, inspW = 34, 38
	}
	editorOnly := body.w < splitW && s.focus == focusMain && s.activeTab() != nil
	showNav := s.showNav && !editorOnly
	showInsp := s.showInspector && inspW > 0
	// A split needs room for two tabs: the inspector gives way, then the list.
	if s.split && !s.zoom {
		if showInsp && body.w-navW*b2i(showNav)-inspW < minSplitW {
			showInsp = false
		}
		if showNav && body.w-navW < minSplitW && s.focus == focusMain {
			showNav = false
		}
	}
	if s.zoom {
		showNav, showInsp = s.focus == focusNav, false
	}
	if !showNav {
		navW = 0
	}
	if !showInsp {
		inspW = 0
	}
	if s.zoom && s.focus == focusNav {
		navW = body.w
	}
	s.navRect = rect{body.x, body.y, navW, body.h}
	s.inspRect = rect{body.x + body.w - inspW, body.y, inspW, body.h}
	s.mainRect = rect{body.x + navW, body.y, body.w - navW - inspW, body.h}
}

func (s *Shell) drawTopBar(screen tcell.Screen, r rect) {
	bar := fgbg(colDim, colBarBG)
	putStr(screen, r.x, r.y, r.w, "", bar, tview.AlignLeft)
	x := text(screen, r.x, r.y, " tun3s ", fgbg(colTabFG, colAccent).Bold(true))
	x = s.drawMenuTitles(screen, x, r.y) // never collapsed (ADR-0021)
	title, st := s.topTitle()
	if w := textWidth(title); title != "" && x+2+w <= r.x+r.w {
		text(screen, r.x+r.w-w, r.y, title, st)
	}
}

// topTitle is what the top bar shows on its right: the vehicle, the log's
// name in the log viewer, or that nothing is open. The file state is on the
// status line (ADR-0021).
func (s *Shell) topTitle() (string, tcell.Style) {
	switch {
	case s.ds.Launcher:
		return "no workspace open ", fgbg(colDim, colBarBG)
	case s.ds.logOnly():
		for _, p := range s.ds.Params {
			if p.Kind == KindLog {
				return p.Log.Name + " ", fgbg(colText, colBarBG).Bold(true)
			}
		}
		return "", tcell.StyleDefault
	}
	return s.ds.Vehicle + " ", fgbg(colText, colBarBG).Bold(true)
}

type topPart struct {
	s  string
	st tcell.Style
}

// File state parts, by index, in the order they are drawn.
const (
	fileROM = iota
	fileChanged
	fileStock
	fileRev
	fileChecksum
	fileSaved
)

// fileState is the status line's right side (ADR-0021): the ROM and its
// change count, the stock ROM, the revision, the checksum and whether it is
// saved. To fit avail columns the stock ROM gives way first, then the
// revision's message, the revision's hash, the checksum, and last the word
// "changed". The ROM, its count and the saved state always stay.
func (s *Shell) fileState(avail int) []topPart {
	bar := fgbg(colDim, colBarBG)
	saved, savedSt := " · read-only ", bar
	switch {
	case s.ds.Launcher:
		return nil
	case s.ds.Demo:
		saved = " · read-only demo "
	case s.be != nil && s.be.dirty:
		saved, savedSt = " · ● unsaved ", fgbg(colAccent, colBarBG)
	case s.be != nil:
		saved = " · saved "
	}
	if s.ds.logOnly() {
		info := ""
		for _, p := range s.ds.Params {
			if p.Kind == KindLog {
				f := p.Log
				info = fmt.Sprintf("%d channels · %d samples", len(f.Channels), f.Len())
				if !f.TimeSynthetic {
					info += fmt.Sprintf(" · %.1f s", f.Duration())
				}
				break
			}
		}
		parts := []topPart{{info, bar}, {saved, savedSt}}
		if partsWidth(parts) > avail {
			parts[0].s = ""
			parts[1].s = strings.TrimPrefix(saved, " · ")
		}
		return parts
	}
	mod := len(s.welcome.changes)
	parts := make([]topPart, fileSaved+1)
	parts[fileROM] = topPart{s.ds.ROM, fgbg(colText, colBarBG)}
	parts[fileChanged] = topPart{fmt.Sprintf(" ● %d changed", mod), fgbg(colAccent, colBarBG)}
	parts[fileStock] = topPart{" · vs " + s.ds.Stock, bar}
	parts[fileRev] = topPart{" · " + s.ds.Revision, bar}
	parts[fileChecksum] = topPart{" · checksum: " + s.ds.Checksum, fgbg(colInfo, colBarBG)}
	parts[fileSaved] = topPart{saved, savedSt}
	switch {
	case s.ds.ROM == "":
		parts[fileROM].s, parts[fileChanged].s, parts[fileStock].s = "no ROM: Ctrl+O opens one", "", ""
	case s.ds.Stock == "":
		parts[fileStock].s = " · no stock ROM"
	}
	if s.ds.Revision == "" {
		parts[fileRev].s = ""
	}
	if s.ds.Checksum == "" {
		parts[fileChecksum].s = ""
	}
	for step := 0; partsWidth(parts) > avail && step < 5; step++ {
		switch step {
		case 0:
			parts[fileStock].s = ""
		case 1:
			if hash, _, ok := strings.Cut(strings.TrimSpace(strings.TrimPrefix(parts[fileRev].s, " · ")), " "); ok {
				parts[fileRev].s = " · " + hash
			}
		case 2:
			parts[fileRev].s = ""
		case 3:
			parts[fileChecksum].s = ""
		case 4:
			if parts[fileChanged].s != "" {
				parts[fileChanged].s = fmt.Sprintf(" ● %d", mod)
			}
		}
	}
	return parts
}

func partsWidth(parts []topPart) int {
	w := 0
	for _, p := range parts {
		w += textWidth(p.s)
	}
	return w
}

func (s *Shell) drawMain(screen tcell.Screen, r rect) {
	focused := s.focus == focusMain
	if s.splitOK() && r.w >= minSplitW {
		s.drawSplit(screen, r)
		return
	}
	panel(screen, r, focused, colBG)
	if len(s.tabs) == 0 {
		st := fg(colDim)
		if focused {
			st = fg(colText).Bold(true)
		}
		panelTitle(screen, r.x+1, r.y, "Start", st)
	}
	// Tab strip. Scroll it so the active tab is always visible.
	labels := make([]string, len(s.tabs))
	for i, t := range s.tabs {
		labels[i] = s.tabLabel(t)
	}
	avail := r.w - 6
	first := 0
	for first < s.active {
		used := 0
		for i := first; i <= s.active; i++ {
			used += textWidth(labels[i]) + 1
		}
		if used <= avail-2 {
			break
		}
		first++
	}
	x := r.x + 1
	if first > 0 {
		x = text(screen, x, r.y, "‹ ", fg(colDim))
	}
	s.tabRects = s.tabRects[:0]
	for range first {
		s.tabRects = append(s.tabRects, rect{}) // hidden tabs take no clicks
	}
	for i := first; i < len(s.tabs); i++ {
		label := labels[i]
		if x+textWidth(label) > r.x+avail {
			text(screen, x, r.y, " … ", fg(colDim))
			break
		}
		st := fg(colDim)
		if i == s.active {
			st = fgbg(colText, colSelectLo).Bold(true)
			if focused {
				st = fgbg(colTabFG, colAccent).Bold(true)
			}
		}
		s.tabRects = append(s.tabRects, rect{x, r.y, textWidth(label), 1})
		x = text(screen, x, r.y, label, st) + 1
	}
	in := r.inner()
	in.y++ // breathing room under the tabs
	in.h--
	s.drawTab(screen, in, s.activeTab(), focused)
}

// tabLabel is a tab's title in the strip.
func (s *Shell) tabLabel(t *tab) string {
	label := " " + kindIcon(t.p.Kind) + " " + t.p.Name + " "
	if t.hx != nil {
		label = " ⌗ " + t.p.Name + " hex "
	}
	if t.p.Modified() && !t.cmp {
		label += "● "
	}
	return label
}

// drawTab draws a tab's content, or the start screen for nil.
func (s *Shell) drawTab(screen tcell.Screen, in rect, t *tab, focused bool) {
	switch {
	case t == nil:
		s.welcome.draw(screen, in, focused)
	case t.rv != nil:
		s.drawRevisions(screen, in, t.rv)
	case t.lc != nil:
		s.drawLearn(screen, in, t.lc)
	case t.ai != nil:
		s.drawAI(screen, in, t.ai)
	case t.mv != nil:
		s.drawMissions(screen, in, t.mv)
	case t.df != nil:
		s.drawDiff(screen, in, t.df)
	case t.pv != nil:
		s.drawProposals(screen, in, t.pv)
	case t.pg != nil:
		s.drawProgrammes(screen, in, t.pg)
	case t.ed != nil:
		if !t.cmp {
			t.ed.marks = s.cellMarks(t.p)
		}
		t.ed.draw(screen, in)
	case t.lv != nil:
		t.lv.Draw(screen, in.x, in.y, in.w, in.h)
	case t.hx != nil:
		t.hx.draw(screen, in)
	default:
		drawCard(screen, in, t.p)
	}
}

// statusMode names what the keyboard is doing right now.
func (s *Shell) statusMode() string {
	switch s.input {
	case inputFilter:
		return "FILTER"
	case inputPalette:
		return "FIND"
	case inputHelp:
		return "HELP"
	case inputPrompt:
		return "EDIT"
	case inputMessage:
		return "SAVE"
	case inputExport:
		return "EXPORT"
	case inputProposal, inputDeclare:
		return "EDIT"
	case inputWorkspaces:
		return "WORKSPACES"
	case inputOverlay:
		return "OVERLAY"
	case inputTheme:
		return "THEME"
	case inputMenu:
		return "MENU"
	case inputNone:
	}
	if s.focus == focusNav {
		return "LIST"
	}
	if t := s.activeTab(); t != nil {
		if t.lv != nil && t.lv.Picking {
			return "CHANNELS"
		}
		switch {
		case t.hx != nil:
			return "HEX"
		case t.rv != nil:
			return "HISTORY"
		case t.lc != nil:
			return "LEARN"
		case t.ai != nil:
			return "AI"
		case t.mv != nil:
			return "MISSION"
		case t.df != nil:
			return "DIFF"
		case t.pv != nil:
			return "PROPOSALS"
		case t.pg != nil:
			return "PROGRAMME"
		case t.cmp:
			return "COMPARE"
		}
		return map[Kind]string{KindTable: "TABLE", KindScalar: "SCALAR", KindFlag: "FLAG", KindLog: "LOG"}[t.p.Kind]
	}
	return "START"
}

func (s *Shell) drawStatus(screen tcell.Screen, r rect) {
	bar := fgbg(colDim, colBarBG)
	putStr(screen, r.x, r.y, r.w, "", bar, tview.AlignLeft)
	x := text(screen, r.x, r.y, " "+s.statusMode()+" ", fgbg(colTabFG, colInfo).Bold(true))
	x++
	// The location is gathered first, then the file state fitted beside it
	// (ADR-0021): the location wins, down to the file state's shortest form.
	var left []topPart
	put := func(str string, st tcell.Style) { left = append(left, topPart{str, st}) }
	sep := func() { put(" › ", bar) }
	if t := s.activeTab(); s.focus == focusMain && t != nil {
		put(t.p.Category, bar)
		sep()
		put(t.p.Name, fgbg(colText, colBarBG))
		if t.ed != nil {
			e := t.ed
			cur, stock := t.p.Cur[e.row][e.col], t.p.Stock[e.row][e.col]
			sep()
			if sel := e.selection(); e.selecting {
				put(fmt.Sprintf("%d×%d selected · ", sel.Rows(), sel.Cols()), fgbg(colInfo, colBarBG).Bold(true))
			}
			put(e.where(), fgbg(colInfo, colBarBG))
			if ov := e.ovSummary(); ov != "" {
				put("   ◆ "+ov, fgbg(colOK, colBarBG).Bold(true))
			}
			put("   "+t.p.Format(cur)+unitSuffix(t.p), fgbg(colText, colBarBG).Bold(true))
			if ch := changeText(t.p, cur, stock); ch != "" {
				put("   Δ "+ch, fgbg(colAccent, colBarBG))
			}
		}
		if lv := t.lv; lv != nil {
			sep()
			put(lv.CursorTime(), fgbg(colInfo, colBarBG))
			if c := lv.Focused(); c != nil {
				if v, ok := c.ValueAt(lv.F, lv.Cursor); ok {
					put("   "+c.Name+" ", bar)
					put(lv.Format(c, v)+unitText(c.Unit), fgbg(colText, colBarBG).Bold(true))
				}
			}
		}
	} else if it, ok := s.nav.current(); ok && s.focus == focusNav {
		put(it.group, bar)
		if it.p != nil {
			sep()
			put(it.p.Name, fgbg(colText, colBarBG))
		}
		if s.nav.q != "" {
			put(fmt.Sprintf("   %d match", len(s.nav.rows)), bar)
			if len(s.nav.rows) != 1 {
				put("es", bar)
			}
		}
	}
	// Too tight even for the shortest file state: the location's category
	// goes before its readout is cut.
	if x+partsWidth(left)+2+partsWidth(s.fileState(0)) > r.x+r.w && len(left) > 2 && left[1].s == " › " {
		left = left[2:]
	}
	right := s.fileState(r.x + r.w - x - partsWidth(left) - 2)
	rx := r.x + r.w - partsWidth(right)
	for _, p := range right {
		rx = text(screen, rx, r.y, p.s, p.st)
	}
	limit := r.x + r.w - partsWidth(right) - 1
	for _, p := range left {
		if x >= limit {
			break
		}
		w := min(textWidth(p.s), limit-x)
		putStr(screen, x, r.y, w, p.s, p.st, tview.AlignLeft)
		x += w
	}
}

// keyHints are the most useful keys right now, most important first.
func (s *Shell) keyHints() [][2]string {
	common := [][2]string{{"Space", "menu"}, {"^P", "find"}, {"?", "keys"}, {"q", "quit"}}
	switch s.input {
	case inputFilter:
		return [][2]string{{"type", "to filter"}, {"↑↓", "move"}, {"Enter", "open"}, {"Esc", "clear"}, {"c: u: k: m: h:", "prefixes"}}
	case inputPalette:
		return [][2]string{{"type", "to search"}, {"↑↓", "choose"}, {"Enter", "go"}, {"Esc", "close"}}
	case inputHelp:
		return [][2]string{{"j k", "scroll"}, {"Esc", "close"}}
	case inputPrompt:
		if s.prompt.op == 'i' {
			return [][2]string{{"r", "rows"}, {"c", "columns"}, {"b", "both"}, {"Esc", "cancel"}}
		}
		return [][2]string{{"type", "a number"}, {"Enter", "apply"}, {"!", "clamp to the limits"}, {"Esc", "cancel"}}
	case inputMessage:
		return [][2]string{{"type", "the message"}, {"Enter", "save the revision"}, {"Ctrl+U", "clear"}, {"Esc", "cancel"}}
	case inputExport:
		if s.plan != nil {
			return [][2]string{{"y", "export"}, {"f", "export and tag"}, {"Esc", "cancel"}}
		}
		return [][2]string{{"type", "a path"}, {"Enter", "review"}, {"Ctrl+U", "clear"}, {"Esc", "cancel"}}
	case inputWorkspaces:
		return [][2]string{{"↑↓", "choose"}, {"Enter", "switch"}, {"Esc", "cancel"}}
	case inputOverlay:
		return [][2]string{{"↑↓", "field"}, {"←→", "choose"}, {"Enter", "apply"}, {"Esc", "cancel"}}
	case inputTheme:
		return [][2]string{{"↑↓", "preview"}, {"Enter", "keep"}, {"Esc", "cancel"}}
	case inputFiles:
		if s.pk != nil && s.pk.choosing != "" {
			return [][2]string{{"↑↓", "choose"}, {"Enter", "open"}, {"letter", "role"}, {"Esc", "back"}}
		}
		return [][2]string{{"type", "to filter"}, {"↑↓", "move"}, {"Enter", "open"}, {"BS", "up a folder"}, {"Tab", "all files"}, {"Esc", "close"}}
	case inputConfirm:
		return [][2]string{{"w", "save first"}, {"d", "discard"}, {"Esc", "cancel"}}
	case inputNewWS:
		return [][2]string{{"↑↓", "field"}, {"Enter", "choose"}, {"BS", "clear"}, {"Esc", "cancel"}}
	case inputAI:
		if s.ais != nil && s.ais.off {
			return [][2]string{{"y", "turn off and delete the key"}, {"Esc", "keep"}}
		}
		return [][2]string{{"↑↓", "field"}, {"Enter", "choose"}, {"type", "model, key"}, {"Esc", "cancel"}}
	case inputMenu:
		if s.mb != nil && !s.mb.open {
			return [][2]string{{"f e v t l a h", "open a menu"}, {"←→", "choose"}, {"Enter", "open"}, {"Esc", "close"}}
		}
		return [][2]string{{"letter", "run"}, {"↑↓", "choose"}, {"←→", "menus"}, {"Enter", "run"}, {"Esc", "back"}}
	case inputNone:
	}
	if s.focus == focusNav {
		return append([][2]string{{"↑↓", "move"}, {"Enter", "open"}, {"h l", "fold"}, {"/", "filter"}, {"c", "group"}, {"Tab", "editor"}}, common...)
	}
	if t := s.activeTab(); t != nil {
		if t.lv != nil {
			if t.lv.Picking {
				return t.lv.Hints()
			}
			hints := t.lv.Hints()
			if t.fd != nil && len(t.fd.r.Findings) > 0 {
				hints = append(hints[:2:2], append([][2]string{{"f F", "findings"}}, hints[2:]...)...)
			}
			return append(hints, [][2]string{{"z", "zoom"}, {"Esc", "list"}, {"Space", "menu"}, {"?", "keys"}}...)
		}
		hints := [][2]string{{"Esc", "list"}, {"{ }", "tabs"}, {"x", "close"}}
		switch {
		case t.rv != nil:
			hints = [][2]string{{"↑↓", "move"}, {"Enter", "changes"}, {"v", "mark"}, {"s", "vs stock"}, {"x", "close"}}
		case t.lc != nil && t.lc.open >= 0:
			hints = [][2]string{{"j k", "scroll"}, {"PgDn", "page"}, {"n p", "next / previous"}, {"Esc", "contents"}, {"x", "close"}}
		case t.lc != nil:
			hints = [][2]string{{"↑↓", "choose"}, {"Enter", "read"}, {"Esc", "list"}, {"x", "close"}}
		case t.mv != nil:
			hints = s.missionHints(t.mv)
		case t.ai != nil:
			hints = s.aiHints(t.ai)
		case t.df != nil:
			hints = [][2]string{{"↑↓", "move"}, {"Enter", "cells"}, {"Esc", "back"}, {"x", "close"}}
		case t.pv != nil:
			hints = proposalHints(t.pv)
		case t.pg != nil:
			hints = programmeHints(t.pg)
		case t.cmp:
			hints = [][2]string{{"hjkl", "move"}, {"1-4", "mode"}, {"Esc", "back"}, {"x", "close"}}
		case t.ed != nil && s.be != nil:
			hints = [][2]string{{"hjkl", "move"}, {"v", "select"}, {"= + - * %", "edit"}, {"u", "undo"}, {"1-4", "mode"}, {"Esc", "list"}, {"o O", "overlay"}}
		case t.ed != nil:
			hints = append([][2]string{{"hjkl", "move"}, {"1-4", "mode"}}, hints...)
		case s.be != nil && t.p.Kind == KindScalar:
			hints = [][2]string{{"= + - * %", "edit"}, {"] [", "step"}, {"r", "revert"}, {"u", "undo"}, {"Esc", "list"}}
		case s.be != nil && t.p.Kind == KindFlag:
			hints = [][2]string{{"Enter", "toggle"}, {"r", "revert"}, {"u", "undo"}, {"Esc", "list"}}
		case t.hx != nil:
			hints = append([][2]string{{"j k", "scroll"}}, hints...)
		}
		return append(append(hints, [][2]string{{"z", "zoom"}}...), common...)
	}
	if s.ds.Launcher {
		return [][2]string{{"↑↓", "choose"}, {"Enter", "open"}, {"^O", "open a file"}, {"Space", "menu"}, {"?", "keys"}, {"q", "quit"}}
	}
	return append([][2]string{{"↑↓", "move"}, {"Enter", "open"}, {"Tab", "list"}}, common...)
}

func (s *Shell) drawKeyBar(screen tcell.Screen, r rect) {
	putStr(screen, r.x, r.y, r.w, "", fg(colDim), tview.AlignLeft)
	x := r.x + 1
	for _, h := range s.keyHints() {
		h[0] = s.showKeys(h[0])
		w := textWidth(h[0]) + 1 + textWidth(h[1]) + 3
		if x+w > r.x+r.w {
			break
		}
		x = text(screen, x, r.y, h[0], fg(colAccent).Bold(true))
		x = text(screen, x+1, r.y, h[1], fg(colDim)) + 3
	}
}

// picker returns the open log tab's channel picker, if it is showing.
func (s *Shell) picker() *logview.View {
	if t := s.activeTab(); t != nil && t.lv != nil && t.lv.Picking && s.focus == focusMain {
		return t.lv
	}
	return nil
}

func unitText(u string) string {
	if u == "" {
		return ""
	}
	return " " + u
}

// openLog opens the session's log, or lists the logs if there are several.
func (s *Shell) openLog() {
	var logs []*Param
	for _, p := range s.ds.Params {
		if p.Kind == KindLog {
			logs = append(logs, p)
		}
	}
	switch len(logs) {
	case 0:
		if s.host().ReadDir == nil {
			s.toastInfo("No log is loaded. Run tun3s log FILE.csv to open one.")
			return
		}
		s.openPicker("Open a log", s.openLogFile)
	case 1:
		s.open(logs[0])
	default:
		s.nav.setFilter("k:log")
		s.focusNavPane()
	}
}
