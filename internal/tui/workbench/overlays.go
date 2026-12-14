package workbench

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/sahilm/fuzzy"
)

// action is something the user can do. One registry feeds the Space menu, the
// palette and help, so a feature is discoverable everywhere at once.
type action struct {
	title     string
	leader    rune   // key in the Space menu, or 0
	keys      string // direct shortcut, shown in the palette
	milestone string // set when the feature isn't built yet
	menu      string // the menu bar menu it is listed under, or ""
	run       func(s *Shell)
}

var actions []action

func init() {
	actions = []action{
		{title: "Find a parameter or command", menu: "Help", leader: 'f', keys: "Ctrl+P", run: func(s *Shell) { s.openPalette() }},
		{title: "Open a file", menu: "File", leader: 'o', keys: "Ctrl+O", run: func(s *Shell) { s.openFiles() }},
		{title: "Filter the parameter list", menu: "View", leader: '/', keys: "/", run: func(s *Shell) { s.startFilter() }},
		{title: "Show changed parameters only", menu: "View", leader: 'c', run: func(s *Shell) { s.setGroup(groupChanged) }},
		{title: "Group by category", menu: "View", leader: 'g', run: func(s *Shell) { s.setGroup(groupCategory) }},
		{title: "Group by type", menu: "View", leader: 'k', run: func(s *Shell) { s.setGroup(groupKind) }},
		{title: "Start screen", menu: "View", leader: 's', run: func(s *Shell) { s.active, s.focus = -1, focusMain }},
		{title: "Close tab", menu: "View", leader: 'x', keys: "x", run: func(s *Shell) { s.closeTab() }},
		{title: "Next tab", menu: "View", keys: "}", run: func(s *Shell) { s.cycleTab(1) }},
		{title: "Previous tab", menu: "View", keys: "{", run: func(s *Shell) { s.cycleTab(-1) }},
		{title: "Toggle the parameter list", menu: "View", leader: 'n', run: func(s *Shell) { s.toggleNav() }},
		{title: "Toggle the inspector", menu: "View", leader: 'i', run: func(s *Shell) { s.showInspector = !s.showInspector }},
		{title: "Zoom the focused pane", menu: "View", leader: 'z', keys: "z", run: func(s *Shell) { s.zoom = !s.zoom }},
		{title: "Hex view", menu: "View", leader: 'h', run: func(s *Shell) { s.openHex() }},
		{title: "Show raw values", menu: "View", run: func(s *Shell) { s.toggleRaw() }},
		{title: "Split the main pane: two tabs side by side", menu: "View", run: func(s *Shell) { s.toggleSplit() }},
		{title: "Save a revision, or the working ROM", menu: "File", leader: 'w', run: func(s *Shell) { s.save() }},
		{title: "Undo", menu: "Edit", keys: "u", run: func(s *Shell) { s.undo(false) }},
		{title: "Redo", menu: "Edit", keys: "U  Ctrl+R", run: func(s *Shell) { s.undo(true) }},
		{title: "Lock or unlock the parameter", menu: "Edit", run: func(s *Shell) { s.toggleLock() }},
		{title: "Revision history", menu: "File", leader: 'r', run: func(s *Shell) { s.openRevisions() }},
		{title: "Export ROM for flashing", menu: "File", leader: 'e', run: func(s *Shell) { s.export() }},
		{title: "Workspaces: switch to another", menu: "File", keys: ":ws", run: func(s *Shell) { s.openWorkspaces() }},
		{title: "New workspace: name it and choose its files", menu: "File", run: func(s *Shell) { s.newWorkspace() }},
		{title: "Open a log", menu: "Log", leader: 'l', run: func(s *Shell) { s.openLog() }},
		{title: "Overlay a log on the table: settings", menu: "Log", keys: "O", run: func(s *Shell) { s.openOverlaySettings() }},
		{title: "Cycle the overlay: off, hits, dwell, value, deviation", menu: "Log", keys: "o", run: func(s *Shell) { s.cycleOverlay() }},
		{title: "Set the selected values", menu: "Edit", keys: "=", run: func(s *Shell) { s.sendKey('=') }},
		{title: "Add to the selected values", menu: "Edit", keys: "+", run: func(s *Shell) { s.sendKey('+') }},
		{title: "Subtract from the selected values", menu: "Edit", keys: "-", run: func(s *Shell) { s.sendKey('-') }},
		{title: "Multiply the selected values", menu: "Edit", keys: "*", run: func(s *Shell) { s.sendKey('*') }},
		{title: "Change the selected values by a percentage", menu: "Edit", keys: "%", run: func(s *Shell) { s.sendKey('%') }},
		{title: "Step up", menu: "Edit", keys: "]", run: func(s *Shell) { s.sendKey(']') }},
		{title: "Step down", menu: "Edit", keys: "[", run: func(s *Shell) { s.sendKey('[') }},
		{title: "Copy cells", menu: "Edit", keys: "y", run: func(s *Shell) { s.sendKey('y') }},
		{title: "Paste cells", menu: "Edit", keys: "p", run: func(s *Shell) { s.sendKey('p') }},
		{title: "Revert to stock", menu: "Edit", keys: "r", run: func(s *Shell) { s.sendKey('r') }},
		{title: "Select cells", menu: "Table", keys: "v", run: func(s *Shell) { s.sendKey('v') }},
		{title: "Select whole rows", menu: "Table", keys: "V", run: func(s *Shell) { s.sendKey('V') }},
		{title: "Interpolate the selection", menu: "Table", keys: "i", run: func(s *Shell) { s.sendKey('i') }},
		{title: "Smooth the selection", menu: "Table", keys: "S", run: func(s *Shell) { s.sendKey('S') }},
		{title: "Show values", menu: "Table", keys: "1", run: func(s *Shell) { s.sendKey('1') }},
		{title: "Show the change from stock", menu: "Table", keys: "2", run: func(s *Shell) { s.sendKey('2') }},
		{title: "Next display mode", menu: "Table", keys: "m", run: func(s *Shell) { s.sendKey('m') }},
		{title: "Plot the table", menu: "Table", keys: "P", run: func(s *Shell) { s.sendKey('P') }},
		{title: "Help centre: tuning from the ground up", menu: "Learn", keys: "F1", run: func(s *Shell) { s.openLearn() }},
		{title: "What is this parameter?", menu: "Learn", leader: 'a', run: func(s *Shell) { s.explainTarget() }},
		{title: "Missions: guided first changes", menu: "Learn", run: func(s *Shell) { s.openMissions() }},
		{title: "Check the mission", menu: "Learn", leader: 'm', run: func(s *Shell) { s.checkMission() }},
		{title: "Show a mission hint", menu: "Learn", leader: 'M', run: func(s *Shell) { s.missionHint() }},
		{title: "Coming from another editor", menu: "Learn", run: func(s *Shell) { s.openGuides() }},
		{title: "Change theme", menu: "View", leader: 't', run: func(s *Shell) { s.openThemes() }},
		{title: "Keys and help", menu: "Help", leader: '?', keys: "?", run: func(s *Shell) { s.openHelp() }},
		{title: "Quit", menu: "File", leader: 'q', keys: "q", run: func(s *Shell) { s.quit() }},
	}
}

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
			if actions[i].leader != 'f' {
				items = append(items, palItem{act: &actions[i]})
			}
		}
		return items
	}
	for _, m := range fuzzy.FindFrom(q, actionTitles(actions)) {
		if actions[m.Index].leader != 'f' && m.Score > 0 {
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

// --- Space menu -------------------------------------------------------------

func (s *Shell) leaderKey(ev *tcell.EventKey) {
	s.input = inputNone
	if ev.Key() != tcell.KeyRune {
		return
	}
	for _, a := range actions {
		if a.leader == ev.Rune() {
			s.runAction(a)
			return
		}
	}
	s.toastWarn(fmt.Sprintf("Nothing on Space %c.", ev.Rune()))
}

func (s *Shell) drawLeader(screen tcell.Screen, area rect) {
	var rows []action
	for _, a := range actions {
		if a.leader != 0 {
			rows = append(rows, a)
		}
	}
	// One column of 40 when it fits the body's height, else two side by
	// side, so a short terminal shows every key.
	cols, colW := 1, 40
	if len(rows)+3 > area.h {
		cols, colW = 2, min(36, (area.w-6)/2)
	}
	perCol := (len(rows) + cols - 1) / cols
	w, h := cols*colW, perCol+2
	// Float it inside the body, clear of the pane borders.
	r := rect{area.x + area.w - w - 2, area.y + area.h - h - 1, w, h}
	if r.y < area.y {
		r.y = area.y
	}
	panel(screen, r, true, colPopupBG)
	panelTitle(screen, r.x+1, r.y, "Space", fgbg(colText, colPopupBG).Bold(true))
	for i, a := range rows {
		cx, y := r.x+(i/perCol)*colW, r.y+1+i%perCol
		if y >= r.y+r.h-1 {
			continue
		}
		x := text(screen, cx+2, y, string(a.leader), fgbg(colAccent, colPopupBG).Bold(true))
		st := fgbg(colText, colPopupBG)
		if a.milestone != "" {
			st = fgbg(colDim, colPopupBG)
			putStr(screen, cx+colW-5, y, 3, a.milestone, fgbg(colQuiet, colPopupBG), tview.AlignRight)
		}
		putStr(screen, x+2, y, colW-8, a.title, st, tview.AlignLeft)
	}
}

// --- help -------------------------------------------------------------------

var helpSections = []struct {
	title string
	keys  [][2]string
}{
	{"Anywhere", [][2]string{
		{"Ctrl+P  :", "find a parameter or command"},
		{"Space", "actions menu"},
		{"F10  Alt+letter", "menu bar: File, Edit, View …"},
		{"Ctrl+O", "open a file"},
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
		{"o", "group by category, type or changed"},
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
		{"Space w", "save a revision (workspace) or the working ROM"},
	}},
	{"Workspace", [][2]string{
		{"Space r", "revision history: Enter changes, m mark, s vs stock"},
		{"Space e", "export a ROM for flashing"},
		{":ws", "switch workspace"},
	}},
	{"Mouse", [][2]string{
		{"click", "focus a pane, pick a row, cell, tab or mode"},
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
