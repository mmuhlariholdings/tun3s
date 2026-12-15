package workbench

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/sahilm/fuzzy"
)

// action is something the user can do. One registry feeds the menus, the
// palette and help, so a feature is discoverable everywhere at once.
type action struct {
	title     string
	letter    rune                // the key that runs it in its open menu (ADR-0022), or 0
	keys      string              // direct shortcut, shown in the menus and the palette
	milestone string              // set when the feature isn't built yet
	menu      string              // the menu it is listed under, or ""
	when      func(s *Shell) bool // listed only when it holds; nil: always
	run       func(s *Shell)
}

const findTitle = "Find a parameter or command"

var actions []action

func init() {
	actions = []action{
		// File
		{title: "Open a file", menu: "File", letter: 'o', keys: "Ctrl+O", run: func(s *Shell) { s.openFiles() }},
		{title: "New workspace: name it and choose its files", menu: "File", letter: 'n', run: func(s *Shell) { s.newWorkspace() }},
		{title: "Workspaces: switch to another", menu: "File", letter: 'w', keys: ":ws", run: func(s *Shell) { s.openWorkspaces() }},
		{title: "Save a revision, or the working ROM", menu: "File", letter: 's', keys: "Ctrl+S", run: func(s *Shell) { s.save() }},
		{title: "Revision history", menu: "File", letter: 'r', run: func(s *Shell) { s.openRevisions() }},
		{title: "Export ROM for flashing", menu: "File", letter: 'e', run: func(s *Shell) { s.export() }},
		{title: "Open a log", menu: "File", letter: 'l', run: func(s *Shell) { s.openLog() }},
		{title: "Quit", menu: "File", letter: 'q', keys: "q", run: func(s *Shell) { s.quit() }},
		// Edit
		{title: "Undo", menu: "Edit", letter: 'u', keys: "u", run: func(s *Shell) { s.undo(false) }},
		{title: "Redo", menu: "Edit", letter: 'U', keys: "U  Ctrl+R", run: func(s *Shell) { s.undo(true) }},
		{title: "Set the selected values", menu: "Edit", letter: '=', keys: "=", run: func(s *Shell) { s.sendKey('=') }},
		{title: "Add to the selected values", menu: "Edit", letter: '+', keys: "+", run: func(s *Shell) { s.sendKey('+') }},
		{title: "Subtract from the selected values", menu: "Edit", letter: '-', keys: "-", run: func(s *Shell) { s.sendKey('-') }},
		{title: "Multiply the selected values", menu: "Edit", letter: '*', keys: "*", run: func(s *Shell) { s.sendKey('*') }},
		{title: "Change the selected values by a percentage", menu: "Edit", letter: '%', keys: "%", run: func(s *Shell) { s.sendKey('%') }},
		{title: "Step up", menu: "Edit", letter: ']', keys: "]", run: func(s *Shell) { s.sendKey(']') }},
		{title: "Step down", menu: "Edit", letter: '[', keys: "[", run: func(s *Shell) { s.sendKey('[') }},
		{title: "Copy cells", menu: "Edit", letter: 'y', keys: "y", run: func(s *Shell) { s.sendKey('y') }},
		{title: "Paste cells", menu: "Edit", letter: 'p', keys: "p", run: func(s *Shell) { s.sendKey('p') }},
		{title: "Revert to stock", menu: "Edit", letter: 'r', keys: "r", run: func(s *Shell) { s.sendKey('r') }},
		{title: "Lock or unlock the parameter", menu: "Edit", letter: 'k', run: func(s *Shell) { s.toggleLock() }},
		// View
		{title: "Filter the parameter list", menu: "View", letter: '/', keys: "/", run: func(s *Shell) { s.startFilter() }},
		{title: "Show changed parameters only", menu: "View", letter: 'c', run: func(s *Shell) { s.setGroup(groupChanged) }},
		{title: "Group by category", menu: "View", letter: 'g', run: func(s *Shell) { s.setGroup(groupCategory) }},
		{title: "Group by type", menu: "View", letter: 't', run: func(s *Shell) { s.setGroup(groupKind) }},
		{title: "Start screen", menu: "View", letter: 's', run: func(s *Shell) { s.active, s.focus = -1, focusMain }},
		{title: "Next tab", menu: "View", letter: '}', keys: "}", run: func(s *Shell) { s.cycleTab(1) }},
		{title: "Previous tab", menu: "View", letter: '{', keys: "{", run: func(s *Shell) { s.cycleTab(-1) }},
		{title: "Close tab", menu: "View", letter: 'x', keys: "x", run: func(s *Shell) { s.closeTab() }},
		{title: "Toggle the parameter list", menu: "View", letter: 'n', run: func(s *Shell) { s.toggleNav() }},
		{title: "Toggle the inspector", menu: "View", letter: 'i', run: func(s *Shell) { s.showInspector = !s.showInspector }},
		{title: "Zoom the focused pane", menu: "View", letter: 'z', keys: "z", run: func(s *Shell) { s.zoom = !s.zoom }},
		{title: "Hex view", menu: "View", letter: 'h', run: func(s *Shell) { s.openHex() }},
		{title: "Show raw values", menu: "View", letter: 'w', run: func(s *Shell) { s.toggleRaw() }},
		{title: "Split the main pane: two tabs side by side", menu: "View", letter: 'p', run: func(s *Shell) { s.toggleSplit() }},
		{title: "Change theme", menu: "View", letter: 'm', run: func(s *Shell) { s.openThemes() }},
		// Table
		{title: "Select cells", menu: "Table", letter: 'v', keys: "v", run: func(s *Shell) { s.sendKey('v') }},
		{title: "Select whole rows", menu: "Table", letter: 'V', keys: "V", run: func(s *Shell) { s.sendKey('V') }},
		{title: "Interpolate the selection", menu: "Table", letter: 'i', keys: "i", run: func(s *Shell) { s.sendKey('i') }},
		{title: "Smooth the selection", menu: "Table", letter: 'S', keys: "S", run: func(s *Shell) { s.sendKey('S') }},
		{title: "Show values", menu: "Table", letter: '1', keys: "1", run: func(s *Shell) { s.sendKey('1') }},
		{title: "Show the change from stock", menu: "Table", letter: '2', keys: "2", run: func(s *Shell) { s.sendKey('2') }},
		{title: "Show the change in percent", menu: "Table", letter: '3', keys: "3", run: func(s *Shell) { s.sendKey('3') }},
		{title: "Show stock", menu: "Table", letter: '4', keys: "4", run: func(s *Shell) { s.sendKey('4') }},
		{title: "Next display mode", menu: "Table", letter: 'm', keys: "m", run: func(s *Shell) { s.sendKey('m') }},
		{title: "Plot the table", menu: "Table", letter: 'P', keys: "P", run: func(s *Shell) { s.sendKey('P') }},
		{title: "Cycle the overlay: off, hits, dwell, value, deviation", menu: "Table", letter: 'o', keys: "o", run: func(s *Shell) { s.cycleOverlay() }},
		{title: "Overlay a log on the table: settings", menu: "Table", letter: 'O', keys: "O", run: func(s *Shell) { s.openOverlaySettings() }},
		// Learn
		{title: "Help centre: tuning from the ground up", menu: "Learn", letter: 'c', run: func(s *Shell) { s.openLearn() }},
		{title: "What is this parameter?", menu: "Learn", letter: 'a', run: func(s *Shell) { s.explainTarget() }},
		{title: "Missions: guided first changes", menu: "Learn", letter: 'm', run: func(s *Shell) { s.openMissions() }},
		{title: "Check the mission", menu: "Learn", letter: 'k', run: func(s *Shell) { s.checkMission() }},
		{title: "Mission tip", menu: "Learn", letter: 't', run: func(s *Shell) { s.missionHint() }},
		{title: "Coming from another editor", menu: "Learn", letter: 'g', run: func(s *Shell) { s.openGuides() }},
		// AI (ADR-0023): while off, the first item turns it on and the
		// rest copy a prompt to paste anywhere; while on, it explains.
		{title: "Turn on AI explanations…", menu: "AI", letter: 'e', when: aiOff, run: func(s *Shell) { s.openAISetup(asKey, true) }},
		{title: "Copy a prompt: explain this change", menu: "AI", letter: 'x', when: aiOff, run: func(s *Shell) { s.explainChangeAI() }},
		{title: "Copy a prompt: explain all changes", menu: "AI", letter: 'X', when: aiOff, run: func(s *Shell) { s.explainChangesAI() }},
		{title: "Copy a prompt: what is this parameter?", menu: "AI", letter: 'w', when: aiOff, run: func(s *Shell) { s.whatIsThisAI() }},
		{title: "Copy a prompt: troubleshoot this log", menu: "AI", letter: 'l', when: aiOff, run: func(s *Shell) { s.troubleshootLogAI() }},
		{title: "Explain this change (AI)", menu: "AI", letter: 'x', when: aiOn, run: func(s *Shell) { s.explainChangeAI() }},
		{title: "Explain all changes (AI)", menu: "AI", letter: 'X', when: aiOn, run: func(s *Shell) { s.explainChangesAI() }},
		{title: "What is this parameter? (AI)", menu: "AI", letter: 'w', when: aiOn, run: func(s *Shell) { s.whatIsThisAI() }},
		{title: "Troubleshoot this log (AI)", menu: "AI", letter: 'l', when: aiOn, run: func(s *Shell) { s.troubleshootLogAI() }},
		{title: "Propose fixes from the log (tun3s's rules, offline)", menu: "AI", letter: 'f', run: func(s *Shell) { s.proposeRules() }},
		{title: "Copy a prompt: propose fixes from the log", menu: "AI", letter: 'F', when: aiOff, run: func(s *Shell) { s.proposeAI() }},
		{title: "Propose fixes from the log (AI)", menu: "AI", letter: 'F', when: aiOn, run: func(s *Shell) { s.proposeAI() }},
		{title: "Review proposals", menu: "AI", letter: 'r', run: func(s *Shell) { s.openProposals("") }},
		{title: "Tuning programmes", menu: "AI", letter: 'p', run: func(s *Shell) { s.openProgrammes() }},
		{title: "Change the AI model…", menu: "AI", letter: 'm', when: aiOn, run: func(s *Shell) { s.openAISetup(asModel, false) }},
		{title: "Replace the AI key…", menu: "AI", letter: 'k', when: aiOn, run: func(s *Shell) { s.openAISetup(asKey, false) }},
		{title: "Test the AI connection", menu: "AI", letter: 't', when: aiOn, run: func(s *Shell) { s.openAITest() }},
		{title: "Turn off AI and delete the key…", menu: "AI", letter: 'd', when: aiOn, run: func(s *Shell) { s.askAIOff() }},
		// Help
		{title: "Keys and help", menu: "Help", letter: '?', keys: "?", run: func(s *Shell) { s.openHelp() }},
		{title: findTitle, menu: "Help", letter: 'f', keys: "Ctrl+P", run: func(s *Shell) { s.openPalette() }},
	}
}

// shown says whether the action is offered now.
func (a *action) shown(s *Shell) bool { return a.when == nil || a.when(s) }

func (s *Shell) runAction(a action) {
	if a.milestone != "" {
		s.toastWarn(fmt.Sprintf("%s arrives in %s.", a.title, a.milestone))
		return
	}
	a.run(s)
}

// --- palette ------------------------------------------------------------------

// palItem is one palette result: an action or a parameter.
type palItem struct {
	act *action
	p   *Param
}

const maxPalette = 10

func (s *Shell) openPalette() {
	s.input = inputPalette
	s.palQuery, s.palSel = "", 0
}

type actionTitles []action

func (a actionTitles) String(i int) string { return a[i].title }
func (a actionTitles) Len() int            { return len(a) }

// paletteItems lists matching actions first, then parameters, best match first.
func (s *Shell) paletteItems() []palItem {
	q := strings.TrimSpace(s.palQuery)
	var items []palItem
	if q == "" {
		for i := range actions {
			if actions[i].title != findTitle && actions[i].shown(s) {
				items = append(items, palItem{act: &actions[i]})
			}
		}
		return items
	}
	for _, m := range fuzzy.FindFrom(q, actionTitles(actions)) {
		if actions[m.Index].title != findTitle && m.Score > 0 && actions[m.Index].shown(s) {
			items = append(items, palItem{act: &actions[m.Index]})
		}
	}
	items = items[:min(len(items), 3)] // keep room for parameters
	for _, m := range fuzzy.FindFrom(q, paramNames(s.ds.Params)) {
		items = append(items, palItem{p: s.ds.Params[m.Index]})
	}
	return items[:min(len(items), maxPalette)]
}

func (s *Shell) paletteKey(ev *tcell.EventKey) {
	items := s.paletteItems()
	switch ev.Key() {
	case tcell.KeyEscape:
		s.input = inputNone
	case tcell.KeyEnter:
		s.input = inputNone
		if len(items) == 0 {
			s.toastWarn("Nothing matches " + s.palQuery + ".")
			return
		}
		it := items[clamp(s.palSel, 0, len(items)-1)]
		if it.p != nil {
			s.open(it.p)
		} else {
			s.runAction(*it.act)
		}
	case tcell.KeyUp, tcell.KeyCtrlP, tcell.KeyBacktab:
		s.palSel = max(0, s.palSel-1)
	case tcell.KeyDown, tcell.KeyCtrlN, tcell.KeyTab:
		s.palSel = min(len(items)-1, s.palSel+1)
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if r := []rune(s.palQuery); len(r) > 0 {
			s.palQuery = string(r[:len(r)-1])
		}
		s.palSel = 0
	case tcell.KeyCtrlU:
		s.palQuery, s.palSel = "", 0
	case tcell.KeyRune:
		s.palQuery += string(ev.Rune())
		s.palSel = 0
	}
}

func (s *Shell) drawPalette(screen tcell.Screen, area rect) {
	items := s.paletteItems()
	w := min(76, area.w-6)
	h := len(items) + 4
	if len(items) == 0 {
		h = 5
	}
	r := rect{area.x + (area.w-w)/2, area.y + 1, w, h}
	panel(screen, r, true, colPopupBG)
	panelTitle(screen, r.x+1, r.y, "Find anything", fgbg(colText, colPopupBG).Bold(true))
	in := rect{r.x + 2, r.y + 1, r.w - 4, r.h - 2}
	x := text(screen, in.x, in.y, "› ", fgbg(colAccent, colPopupBG))
	if s.palQuery == "" {
		text(screen, x+1, in.y, "Type a parameter name or a command", fgbg(colQuiet, colPopupBG))
		screen.SetContent(x, in.y, '▏', nil, fgbg(colAccent, colPopupBG))
	} else {
		end := text(screen, x, in.y, s.palQuery, fgbg(colText, colPopupBG))
		screen.SetContent(end, in.y, '▏', nil, fgbg(colAccent, colPopupBG))
	}
	for i := r.x + 1; i < r.x+r.w-1; i++ {
		screen.SetContent(i, in.y+1, '─', nil, fgbg(colQuiet, colPopupBG))
	}
	if len(items) == 0 {
		putStr(screen, in.x, in.y+2, in.w, "No matches", fgbg(colDim, colPopupBG), tview.AlignLeft)
		return
	}
	s.palRect = rect{r.x + 1, in.y + 2, r.w - 2, len(items)}
	sel := clamp(s.palSel, 0, len(items)-1)
	for i, it := range items {
		y := in.y + 2 + i
		bg := colPopupBG
		if i == sel {
			bg = colSelectBG
		}
		putStr(screen, r.x+1, y, r.w-2, "", fgbg(colText, bg), tview.AlignLeft)
		var icon, title, right string
		titleSt, rightSt := fgbg(colText, bg), fgbg(colDim, bg)
		if it.p != nil {
			icon, title, right = kindIcon(it.p.Kind), it.p.Name, it.p.Kind.String()+" · "+it.p.Category
			if it.p.Kind == KindLog {
				right = fmt.Sprintf("log · %d channels", len(it.p.Log.Channels))
			}
		} else {
			icon, title, right = "›", it.act.title, s.showKeys(it.act.keys)
			if it.act.milestone != "" {
				titleSt, right = fgbg(colDim, bg), it.act.milestone
			}
		}
		if i == sel {
			titleSt = titleSt.Bold(true)
		}
		cx := text(screen, in.x, y, icon+" ", fgbg(colInfo, bg))
		putStr(screen, cx, y, in.w-2-textWidth(right)-2, title, titleSt, tview.AlignLeft)
		text(screen, in.x+in.w-textWidth(right), y, right, rightSt)
	}
}

// --- help -------------------------------------------------------------------

var helpSections = []struct {
	title string
	keys  [][2]string
}{
	{"Anywhere", [][2]string{
		{"Space", "the menus: then f e v t l a h, then the item's letter"},
		{"Ctrl+P  :", "find a parameter or command"},
		{"Ctrl+O  Ctrl+S", "open a file / save"},
		{"/", "filter the parameter list"},
		{"Tab  Shift+Tab", "next / previous pane"},
		{"{  }", "previous / next open tab"},
		{"x", "close the tab"},
		{"z", "zoom the focused pane"},
		{"Esc", "back: opening tab, list, clear filter"},
		{"q  Ctrl+C", "quit"},
	}},
	{"Parameter list", [][2]string{
		{"j k  ↑ ↓", "move"},
		{"g  G", "top / bottom"},
		{"Enter  l  →", "open, or unfold a group"},
		{"h  ←", "fold the group"},
		{"c", "group by category, type or changed"},
	}},
	{"Table", [][2]string{
		{"h j k l  ←↓↑→", "move the cursor"},
		{"H L  Home End", "start / end of the row"},
		{"gg  G", "first / last row"},
		{"1 2 3 4  m", "show Value, Δ, Δ%, Stock (m cycles)"},
		{"v  Shift+arrows", "select a range"},
		{"V  Ctrl+V  ga", "select the row / column / all"},
		{"o", "overlay: off, hits, dwell, value, deviation"},
		{"O", "overlay settings: log, channels, filters"},
	}},
	{"Editing", [][2]string{
		{"= + - * %", "set, add, subtract, multiply, change by %"},
		{"!", "in the prompt: clamp to the limits"},
		{"] [", "step up / down one display unit"},
		{"i  S", "interpolate / smooth the selection"},
		{"y  p", "copy / paste cells"},
		{"r", "revert to stock"},
		{"Enter", "toggle a flag"},
		{"u  U  Ctrl+R", "undo / redo"},
	}},
	{"Workspace", [][2]string{
		{"Ctrl+S", "save a revision (or the working ROM)"},
		{"Space f r", "revision history: Enter changes, v mark, s vs stock"},
		{"Space f e", "export a ROM for flashing"},
		{":ws", "switch workspace"},
	}},
	{"Mouse", [][2]string{
		{"click", "open a menu, focus a pane, pick a row, cell, tab or mode"},
		{"wheel", "scroll the list or the table"},
	}},
}

func (s *Shell) helpLines() []string {
	var lines []string
	for i, sec := range helpSections {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, tagInfo+"[::b]"+sec.title+"[::-]")
		for _, k := range sec.keys {
			lines = append(lines, fmt.Sprintf("  %s%-16s%s%s", tagAccent, tview.Escape(s.showKeys(k[0])), tagText, k[1]))
		}
	}
	lines = append(lines, "", tagDim+"Changed cells are underlined, so colour is never the only cue.")
	return lines
}

func (s *Shell) helpKey(ev *tcell.EventKey) {
	switch {
	case ev.Key() == tcell.KeyEscape, ev.Key() == tcell.KeyEnter,
		ev.Key() == tcell.KeyRune && (ev.Rune() == '?' || ev.Rune() == 'q'):
		s.input = inputNone
	case ev.Key() == tcell.KeyDown, ev.Key() == tcell.KeyRune && ev.Rune() == 'j':
		s.helpOff++
	case ev.Key() == tcell.KeyUp, ev.Key() == tcell.KeyRune && ev.Rune() == 'k':
		s.helpOff = max(0, s.helpOff-1)
	case ev.Key() == tcell.KeyCtrlC:
		s.input = inputNone
		s.quit()
	}
}

func (s *Shell) drawHelp(screen tcell.Screen, area rect) {
	lines := s.helpLines()
	w := min(72, area.w-4)
	h := min(area.h-2, len(lines)+2)
	r := rect{area.x + (area.w-w)/2, area.y + (area.h-h)/2, w, h}
	panel(screen, r, true, colPopupBG)
	panelTitle(screen, r.x+1, r.y, "Keys", fgbg(colText, colPopupBG).Bold(true))
	hint := " Esc closes "
	text(screen, r.x+r.w-1-textWidth(hint), r.y, hint, fgbg(colDim, colPopupBG))
	s.helpOff = clamp(s.helpOff, 0, max(0, len(lines)-(h-2)))
	for i := 0; i < h-2 && s.helpOff+i < len(lines); i++ {
		tview.Print(screen, "[:#1b2129]"+lines[s.helpOff+i], r.x+3, r.y+1+i, w-5, tview.AlignLeft, colText)
	}
}

// --- toasts -----------------------------------------------------------------

func (s *Shell) toastInfo(msg string) { s.toast, s.toastColor = msg, colInfo }
func (s *Shell) toastWarn(msg string) { s.toast, s.toastColor = msg, colAccent }

func (s *Shell) drawToast(screen tcell.Screen, area rect) {
	if s.toast == "" {
		return
	}
	lines := wrap(s.toast, min(50, area.w-8))
	w := 4
	for _, l := range lines {
		w = max(w, textWidth(l)+4)
	}
	r := rect{area.x + area.w - w - 1, area.y + area.h - len(lines) - 2, w, len(lines) + 2}
	panel(screen, r, false, colPopupBG)
	for x := r.x; x < r.x+r.w; x++ { // colour the frame by level
		screen.SetContent(x, r.y, '─', nil, fgbg(s.toastColor, colPopupBG))
		screen.SetContent(x, r.y+r.h-1, '─', nil, fgbg(s.toastColor, colPopupBG))
	}
	for y := r.y; y < r.y+r.h; y++ {
		screen.SetContent(r.x, y, '│', nil, fgbg(s.toastColor, colPopupBG))
		screen.SetContent(r.x+r.w-1, y, '│', nil, fgbg(s.toastColor, colPopupBG))
	}
	screen.SetContent(r.x, r.y, '╭', nil, fgbg(s.toastColor, colPopupBG))
	screen.SetContent(r.x+r.w-1, r.y, '╮', nil, fgbg(s.toastColor, colPopupBG))
	screen.SetContent(r.x, r.y+r.h-1, '╰', nil, fgbg(s.toastColor, colPopupBG))
	screen.SetContent(r.x+r.w-1, r.y+r.h-1, '╯', nil, fgbg(s.toastColor, colPopupBG))
	for i, l := range lines {
		putStr(screen, r.x+2, r.y+1+i, r.w-4, l, fgbg(colText, colPopupBG), tview.AlignLeft)
	}
}
