package demo

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/sahilm/fuzzy"
)

// Minimum terminal size (ADR-0016).
const minW, minH = 80, 24

const headerRows = 6

type flashLevel int

const (
	flashInfo flashLevel = iota
	flashWarn
	flashError
)

// command is a `:` command. A command with make replaces the view stack
// (ADR-0010); one with do runs an action instead.
type command struct {
	names []string
	desc  string
	make  func(s *Shell) view
	do    func(s *Shell)
}

var commands = []command{
	{names: []string{"tables", "t"}, desc: "table list", make: func(s *Shell) view { return newTablesView(s.ds, s.prefs) }},
	{names: []string{"scalars", "s"}, desc: "scalar list", make: func(s *Shell) view { return newScalarsView(s.ds, s.prefs) }},
	{names: []string{"flags", "f"}, desc: "flag list", make: func(s *Shell) view { return newFlagsView(s.ds, s.prefs) }},
	{names: []string{"all", "a"}, desc: "every parameter", make: func(s *Shell) view { return newAllView(s.ds, s.prefs) }},
	{names: []string{"diff", "d"}, desc: "changes against stock", make: func(s *Shell) view { return newDiffView(s.ds, s.prefs) }},
	{names: []string{"cat", "categories"}, desc: "categories", make: func(s *Shell) view { return newCategoriesView(s.ds, s.prefs) }},
	{names: []string{"help", "h"}, desc: "keys and commands", do: func(s *Shell) { s.openHelp() }},
	{names: []string{"quit", "q"}, desc: "leave tun3s", do: func(s *Shell) { s.Quit() }},
}

// later lists commands from KEYMAP.md that the demo doesn't have yet.
var later = []struct{ name, milestone string }{
	{"fav", "M2"}, {"defcheck", "M2"}, {"rev", "M4"}, {"ws", "M4"}, {"logs", "M5"}, {"theme", "M6"}, {"split", "M6"},
}

// tabs are the top-level views, one key each, shown in the tab bar.
var tabs = []struct {
	key        rune
	label, cmd string
}{
	{'1', "Tables", "tables"},
	{'2', "Scalars", "scalars"},
	{'3', "Flags", "flags"},
	{'4', "All", "all"},
	{'5', "Diff", "diff"},
	{'6', "Categories", "cat"},
}

// globalHints are shown after every view's own hints.
var globalHints = []hint{{"1-6", "switch view"}, {":", "palette"}, {"?", "help"}}

// Shell is the app frame: header, tab bar, prompt, main view, status and flash lines.
type Shell struct {
	ds     *Dataset
	prefs  *prefs
	stack  []view
	layout *tview.Flex
	root   tview.Primitive
	prompt *tview.Box

	promptMode rune // 0, ':' or '/'
	promptText string
	prevFilter string
	palSel     int
	promptRect [4]int

	help *textView // open help overlay, or nil

	flashMsg   string
	flashLevel flashLevel

	// Quit is called on :q or Ctrl+C.
	Quit func()
}

// NewShell builds the shell on the given dataset, starting at the tables view.
func NewShell(ds *Dataset) *Shell {
	tview.Styles.PrimitiveBackgroundColor = colBG
	tview.Styles.ContrastBackgroundColor = colHeaderBG
	tview.Styles.BorderColor = colBorder
	tview.Styles.TitleColor = colInfo
	tview.Styles.PrimaryTextColor = colText

	s := &Shell{ds: ds, prefs: &prefs{preview: true}, Quit: func() {}}
	header := tview.NewBox().SetDrawFunc(s.drawHeader)
	tabBar := tview.NewBox().SetDrawFunc(s.drawTabs)
	s.prompt = tview.NewBox().SetDrawFunc(s.drawPrompt)
	main := tview.NewBox().SetDrawFunc(s.drawMain)
	status := tview.NewBox().SetDrawFunc(s.drawStatus)
	flash := tview.NewBox().SetDrawFunc(s.drawFlash)
	s.layout = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(header, headerRows, 0, false).
		AddItem(tabBar, 1, 0, false).
		AddItem(s.prompt, 0, 0, false).
		AddItem(main, 0, 1, true).
		AddItem(status, 1, 0, false).
		AddItem(flash, 1, 0, false)
	s.root = &sizeGuard{Box: tview.NewBox(), inner: s.layout, overlay: s.drawOverlays}
	s.stack = []view{newTablesView(ds, s.prefs)}
	s.flash(flashInfo, "Demo with synthetic data. Keys 1-6 switch views, : opens the palette, ? shows help.")
	return s
}

// Root is the primitive to hand to tview.Application.SetRoot.
func (s *Shell) Root() tview.Primitive { return s.root }

func (s *Shell) top() view { return s.stack[len(s.stack)-1] }

func (s *Shell) push(v view) { s.stack = append(s.stack, v) }

func (s *Shell) flash(level flashLevel, msg string) { s.flashLevel, s.flashMsg = level, msg }

func (s *Shell) flashWarn(msg string) { s.flash(flashWarn, msg) }

// Crumbs returns the breadcrumb trail, root first.
func (s *Shell) Crumbs() []string {
	out := make([]string, len(s.stack))
	for i, v := range s.stack {
		out[i] = v.name()
	}
	return out
}

// HandleKey processes one key event. All input goes through here, which keeps
// the shell deterministic and testable without a running tview.Application.
func (s *Shell) HandleKey(ev *tcell.EventKey) {
	if s.help != nil {
		s.helpKey(ev)
		return
	}
	if s.promptMode != 0 {
		s.promptKey(ev)
		return
	}
	s.flashMsg = ""
	if ev.Key() == tcell.KeyCtrlC {
		s.Quit()
		return
	}
	if ev.Key() == tcell.KeyRune {
		r := ev.Rune()
		switch {
		case r == ':':
			s.openPrompt(':')
			return
		case r == '/':
			if f, ok := s.top().(filterable); ok {
				s.openPrompt('/')
				s.promptText = f.filter()
			} else {
				s.flashWarn("This view can't be filtered.")
			}
			return
		case r >= '1' && r <= '9' && int(r-'1') < len(tabs):
			s.run(tabs[r-'1'].cmd)
			return
		}
	}
	if s.top().handleKey(s, ev) {
		return
	}
	switch {
	case ev.Key() == tcell.KeyEscape || ev.Key() == tcell.KeyRune && ev.Rune() == 'q':
		s.back()
	case ev.Key() == tcell.KeyRune && ev.Rune() == '?':
		s.openHelp()
	case ev.Key() == tcell.KeyRune && ev.Rune() == 'd':
		if p := s.top().selected(); p != nil {
			if !strings.HasPrefix(s.top().name(), "describe") {
				s.push(newDescribe(p))
			}
		} else {
			s.flashWarn("Nothing selected to describe.")
		}
	case ev.Key() == tcell.KeyRune && ev.Rune() == 'x':
		s.flashWarn("The hex view arrives in M2.")
	}
}

// back clears the filter, else pops the view (k9s: Esc).
func (s *Shell) back() {
	if f, ok := s.top().(filterable); ok && f.filter() != "" {
		f.setFilter("")
		return
	}
	if len(s.stack) > 1 {
		s.stack = s.stack[:len(s.stack)-1]
		return
	}
	s.flash(flashInfo, "Already at the top. Type :q to quit.")
}

// --- help overlay ------------------------------------------------------------

func (s *Shell) openHelp() { s.help = newHelp(s.top()) }

func (s *Shell) helpKey(ev *tcell.EventKey) {
	switch {
	case ev.Key() == tcell.KeyEscape, ev.Key() == tcell.KeyEnter,
		ev.Key() == tcell.KeyRune && (ev.Rune() == '?' || ev.Rune() == 'q'):
		s.help = nil
	case ev.Key() == tcell.KeyCtrlC:
		s.Quit()
	default:
		s.help.handleKey(s, ev)
	}
}

// --- prompt and palette --------------------------------------------------------

func (s *Shell) openPrompt(mode rune) {
	s.promptMode = mode
	s.promptText = ""
	s.palSel = 0
	if f, ok := s.top().(filterable); ok {
		s.prevFilter = f.filter()
	}
	s.layout.ResizeItem(s.prompt, 3, 0)
}

func (s *Shell) closePrompt() {
	s.promptMode = 0
	s.promptText = ""
	s.layout.ResizeItem(s.prompt, 0, 0)
}

func (s *Shell) promptKey(ev *tcell.EventKey) {
	switch ev.Key() {
	case tcell.KeyEscape:
		if s.promptMode == '/' {
			if f, ok := s.top().(filterable); ok {
				f.setFilter(s.prevFilter)
			}
		}
		s.closePrompt()
	case tcell.KeyEnter:
		mode, text := s.promptMode, strings.TrimSpace(s.promptText)
		items := s.palette()
		sel := s.palSel
		s.closePrompt()
		if mode != ':' {
			return
		}
		if s.commandWithArgs(strings.ToLower(text)) || len(items) == 0 {
			s.run(text)
			return
		}
		items[clamp(sel, 0, len(items)-1)].run(s)
	case tcell.KeyUp, tcell.KeyCtrlP:
		s.palSel = max(0, s.palSel-1)
	case tcell.KeyDown, tcell.KeyCtrlN:
		s.palSel = min(len(s.palette())-1, s.palSel+1)
	case tcell.KeyTab:
		if items := s.palette(); s.promptMode == ':' && len(items) > 0 {
			s.promptText = items[clamp(s.palSel, 0, len(items)-1)].complete
			s.palSel = 0
		}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if s.promptText == "" {
			s.closePrompt()
			return
		}
		r := []rune(s.promptText)
		s.promptText = string(r[:len(r)-1])
		s.textChanged()
	case tcell.KeyCtrlU:
		s.promptText = ""
		s.textChanged()
	case tcell.KeyRune:
		s.promptText += string(ev.Rune())
		s.textChanged()
	}
}

func (s *Shell) textChanged() {
	s.palSel = 0
	if s.promptMode != '/' {
		return
	}
	if f, ok := s.top().(filterable); ok {
		f.setFilter(s.promptText)
	}
}

// palItem is one palette suggestion: a command, a later command or a parameter.
type palItem struct {
	label, alias, detail string
	complete             string
	disabled             bool
	run                  func(s *Shell)
}

const maxPalette = 8

// palette lists what the `:` prompt would run: commands first (exact name,
// then prefix), then parameters by fuzzy match, so any table is one jump away.
func (s *Shell) palette() []palItem {
	t := strings.ToLower(strings.TrimSpace(s.promptText))
	if s.commandWithArgs(t) {
		return nil
	}
	var exact, prefix []palItem
	for _, c := range commands {
		item := palItem{label: ":" + c.names[0], detail: c.desc, complete: c.names[0], run: func(s *Shell) { s.run(c.names[0]) }}
		if len(c.names) > 1 {
			item.alias = ":" + c.names[1]
		}
		match := 0
		for _, n := range c.names {
			if n == t {
				match = 2
			} else if strings.HasPrefix(n, t) && match == 0 {
				match = 1
			}
		}
		switch match {
		case 2:
			exact = append(exact, item)
		case 1:
			prefix = append(prefix, item)
		}
	}
	items := append(exact, prefix...) //nolint:gocritic // exact is not used again
	if t == "" {
		return items
	}
	for _, l := range later {
		if strings.HasPrefix(l.name, t) {
			items = append(items, palItem{
				label: ":" + l.name, detail: "arrives in " + l.milestone, complete: l.name, disabled: true,
				run: func(s *Shell) { s.run(l.name) },
			})
		}
	}
	for _, m := range fuzzy.FindFrom(t, paramNames(s.ds.Params)) {
		if len(items) >= maxPalette {
			break
		}
		p := s.ds.Params[m.Index]
		items = append(items, palItem{
			label: p.Name, detail: p.Kind.String() + " · " + p.Category, complete: p.Name,
			run: func(s *Shell) { s.openParam(p) },
		})
	}
	if len(items) > maxPalette {
		items = items[:maxPalette]
	}
	return items
}

// commandWithArgs reports whether t is a known command followed by arguments,
// such as "all ignition". Anything else with spaces is a parameter search.
func (s *Shell) commandWithArgs(t string) bool {
	name, _, found := strings.Cut(t, " ")
	if !found {
		return false
	}
	for _, c := range commands {
		for _, n := range c.names {
			if n == name {
				return true
			}
		}
	}
	return false
}

// openParam jumps straight to a parameter: its list becomes the root with the
// parameter selected, then the parameter opens on top.
func (s *Shell) openParam(p *Param) {
	var v *listView
	switch p.Kind {
	case KindTable:
		v = newTablesView(s.ds, s.prefs)
	case KindScalar:
		v = newScalarsView(s.ds, s.prefs)
	default:
		v = newFlagsView(s.ds, s.prefs)
	}
	v.selectParam(p)
	s.stack = []view{v}
	v.open(s, p)
}

// run executes a `:` command. A view command replaces the whole stack (ADR-0010).
func (s *Shell) run(text string) {
	if text == "" {
		return
	}
	fields := strings.Fields(text)
	name, arg := strings.ToLower(fields[0]), strings.Join(fields[1:], " ")
	if name == "q!" || name == "exit" {
		name = "quit"
	}
	for _, c := range commands {
		for _, n := range c.names {
			if n != name {
				continue
			}
			if c.do != nil {
				c.do(s)
				return
			}
			v := c.make(s)
			if f, ok := v.(filterable); ok && arg != "" {
				f.setFilter(arg)
			}
			s.stack = []view{v}
			return
		}
	}
	for _, l := range later {
		if l.name == name {
			s.flashWarn(fmt.Sprintf(":%s arrives in %s. Not in the demo yet.", name, l.milestone))
			return
		}
	}
	s.flash(flashError, fmt.Sprintf("Unknown command :%s. Press : to see what's available.", name))
}

// --- drawing -------------------------------------------------------------------

var logo = []string{
	` _               _____     `,
	`| |_ _   _ _ __ |___ / ___ `,
	`| __| | | | '_ \  |_ \/ __|`,
	`| |_| |_| | | | |___) \__ \`,
	` \__|\__,_|_| |_|____/|___/`,
}

const infoW = 37

func (s *Shell) drawHeader(screen tcell.Screen, x, y, w, h int) (int, int, int, int) {
	mod := 0
	for _, p := range s.ds.Params {
		if p.Modified() {
			mod++
		}
	}
	rev := strings.SplitN(s.ds.Revision, " · ", 2)
	revText := rev[0]
	if len(rev) == 2 {
		revText += tagDim + " · " + rev[1]
	}
	info := [][2]string{
		{"Vehicle", s.ds.Vehicle + tagDim + " (synthetic)"},
		{"Definition", fmt.Sprintf("%s%s · %d params", s.ds.Definition, tagDim, len(s.ds.Params))},
		{"ROM", fmt.Sprintf("%s %s● %d changed", s.ds.ROM, tagAccent, mod)},
		{"Stock", s.ds.Stock},
		{"Revision", revText},
		{"Checksum", tagInfo + s.ds.Checksum},
	}
	for i, kv := range info {
		tview.Print(screen, fmt.Sprintf("%s%-11s%s%s", tagDim, kv[0], tagText, kv[1]), x+1, y+i, infoW-1, tview.AlignLeft, colText)
	}

	right := x + w
	if w >= 110 {
		logoW := len([]rune(logo[0])) + 1
		right -= logoW
		for i, l := range logo {
			tview.Print(screen, tview.Escape(l), x+w-logoW, y+i, logoW, tview.AlignLeft, colAccent)
		}
	}
	drawHints(screen, append(s.top().hints(), globalHints...), x+infoW+1, y, right, h)
	return x, y, w, h
}

// drawHints lays hints out in columns. Within a column every key is padded to
// the same width, so the descriptions line up.
func drawHints(screen tcell.Screen, hints []hint, x, y, right, rows int) {
	const gap = 3
	for start := 0; start < len(hints); start += rows {
		col := hints[start:min(start+rows, len(hints))]
		keyW, descW := 0, 0
		for _, ht := range col {
			keyW = max(keyW, len([]rune(ht.key))+2)
			descW = max(descW, len([]rune(ht.desc)))
		}
		if x+keyW+1+descW > right {
			return
		}
		for i, ht := range col {
			key := fmt.Sprintf("%-*s", keyW, "<"+ht.key+">")
			tview.Print(screen, tagInfo+tview.Escape(key)+" "+tagDim+tview.Escape(ht.desc), x, y+i, keyW+1+descW, tview.AlignLeft, colDim)
		}
		x += keyW + 1 + descW + gap
	}
}

func (s *Shell) tabCount(cmd string) int {
	n := 0
	switch cmd {
	case "cat":
		return len(s.ds.Categories())
	case "all":
		return len(s.ds.Params)
	}
	for _, p := range s.ds.Params {
		switch {
		case cmd == "tables" && p.Kind == KindTable,
			cmd == "scalars" && p.Kind == KindScalar,
			cmd == "flags" && p.Kind == KindFlag,
			cmd == "diff" && p.Modified():
			n++
		}
	}
	return n
}

// drawTabs draws the top-level views as a tab bar; the root view's tab is lit.
func (s *Shell) drawTabs(screen tcell.Screen, x, y, w, _ int) (int, int, int, int) {
	bar := tcell.StyleDefault.Background(colHeaderBG).Foreground(colDim)
	putStr(screen, x, y, w, "", bar, tview.AlignLeft)
	rootName := s.stack[0].name()
	cx := x + 1
	for _, t := range tabs {
		active := rootName == t.cmd || t.cmd == "cat" && rootName == "categories"
		count := fmt.Sprint(s.tabCount(t.cmd))
		keySt := bar.Foreground(colAccent).Bold(true)
		labelSt := bar.Foreground(colText)
		countSt := bar
		if active {
			keySt = tcell.StyleDefault.Background(colAccent).Foreground(colTabFG).Bold(true)
			labelSt, countSt = keySt, keySt.Bold(false)
		}
		parts := []struct {
			text string
			st   tcell.Style
		}{{" " + string(t.key) + " ", keySt}, {t.label + " ", labelSt}, {count + " ", countSt}}
		width := 0
		for _, p := range parts {
			width += len([]rune(p.text))
		}
		if cx+width > x+w {
			break
		}
		for _, p := range parts {
			putStr(screen, cx, y, len([]rune(p.text)), p.text, p.st, tview.AlignLeft)
			cx += len([]rune(p.text))
		}
		cx++
	}
	return x, y, w, 1
}

func (s *Shell) drawPrompt(screen tcell.Screen, x, y, w, h int) (int, int, int, int) {
	if s.promptMode == 0 || h < 3 {
		return x, y, w, h
	}
	s.promptRect = [4]int{x, y, w, h}
	border := colAccent
	label := " palette: a command or a parameter name "
	if s.promptMode == '/' {
		border, label = colInfo, " filter: text, c:category, u:unit, k:kind, m: changed, !not "
	}
	box := tview.NewBox().SetBorder(true).SetBorderColor(border).
		SetTitle(label).SetTitleColor(border).SetTitleAlign(tview.AlignLeft)
	box.SetRect(x, y, w, h)
	box.Draw(screen)
	text := fmt.Sprintf("%s%c%s%s", tagAccent, s.promptMode, tagText, tview.Escape(s.promptText))
	tview.Print(screen, text, x+2, y+1, w-4, tview.AlignLeft, colText)
	screen.ShowCursor(x+2+tview.TaggedStringWidth(text), y+1)
	return x, y, w, h
}

func (s *Shell) drawMain(screen tcell.Screen, x, y, w, h int) (int, int, int, int) {
	if s.promptMode == 0 {
		screen.HideCursor()
	}
	p := s.top().primitive()
	p.SetRect(x, y, w, h)
	p.Draw(screen)
	return x, y, w, h
}

// drawStatus draws the breadcrumb trail on the left and a status note on the right.
func (s *Shell) drawStatus(screen tcell.Screen, x, y, w, _ int) (int, int, int, int) {
	note := "read-only demo "
	right := x + w - len([]rune(note))
	cx := x
	for i, c := range s.Crumbs() {
		tag := "[#111111:#7d8693]"
		if i == len(s.stack)-1 {
			tag = "[#111111:#f2a93b]"
		}
		crumb := tag + " " + tview.Escape(c) + " [-:-]"
		tview.Print(screen, crumb, cx, y, right-cx, tview.AlignLeft, colText)
		cx += tview.TaggedStringWidth(crumb) + 1
		if cx >= right {
			break
		}
	}
	if cx < right {
		putStr(screen, right, y, len([]rune(note)), note, tcell.StyleDefault.Foreground(colDim).Background(colBG), tview.AlignLeft)
	}
	return x, y, w, 1
}

func (s *Shell) drawFlash(screen tcell.Screen, x, y, w, _ int) (int, int, int, int) {
	if s.flashMsg == "" {
		return x, y, w, 1
	}
	color := colInfo
	switch s.flashLevel {
	case flashWarn:
		color = colAccent
	case flashError:
		color = colBad
	case flashInfo:
	}
	tview.Print(screen, tview.Escape(s.flashMsg), x+1, y, w-1, tview.AlignLeft, color)
	return x, y, w, 1
}

// drawOverlays draws the palette dropdown and the help window over the layout.
func (s *Shell) drawOverlays(screen tcell.Screen, x, y, w, h int) {
	if s.promptMode == ':' {
		s.drawPalette(screen)
	}
	if s.help != nil {
		hw, hh := min(78, w-4), min(h-4, s.help.lines()+2)
		hx, hy := x+(w-hw)/2, y+(h-hh)/2
		s.help.tv.SetRect(hx, hy, hw, hh)
		s.help.tv.Draw(screen)
	}
}

func (s *Shell) drawPalette(screen tcell.Screen) {
	items := s.palette()
	px, py, pw, ph := s.promptRect[0], s.promptRect[1], s.promptRect[2], s.promptRect[3]
	if len(items) == 0 || pw == 0 {
		return
	}
	w := min(70, pw-2)
	x, y := px+1, py+ph
	box := tview.NewBox().SetBorder(true).SetBorderColor(colAccent).SetBackgroundColor(colHeaderBG)
	box.SetRect(x, y, w, len(items)+2)
	box.Draw(screen)
	const labelW, aliasW = 26, 6
	sel := clamp(s.palSel, 0, len(items)-1)
	for i, it := range items {
		bg := colHeaderBG
		if i == sel {
			bg = colSelectBG
		}
		base := tcell.StyleDefault.Background(bg)
		labelSt := base.Foreground(colText)
		if strings.HasPrefix(it.label, ":") {
			labelSt = base.Foreground(colAccent)
		}
		if it.disabled {
			labelSt = base.Foreground(colDim)
		}
		if i == sel {
			labelSt = labelSt.Bold(true)
		}
		ry := y + 1 + i
		putStr(screen, x+1, ry, 1, "", base, tview.AlignLeft)
		putStr(screen, x+2, ry, labelW, it.label, labelSt, tview.AlignLeft)
		putStr(screen, x+2+labelW, ry, aliasW, it.alias, base.Foreground(colDim), tview.AlignLeft)
		putStr(screen, x+2+labelW+aliasW, ry, w-4-labelW-aliasW, it.detail, base.Foreground(colDim), tview.AlignLeft)
	}
}

// sizeGuard shows a notice instead of a broken layout in tiny terminals, and
// draws overlays on top of the layout.
type sizeGuard struct {
	*tview.Box
	inner   tview.Primitive
	overlay func(screen tcell.Screen, x, y, w, h int)
}

func (g *sizeGuard) Draw(screen tcell.Screen) {
	x, y, w, h := g.GetRect()
	if w < minW || h < minH {
		g.DrawForSubclass(screen, g)
		msg := fmt.Sprintf("tun3s needs at least %d×%d (this terminal is %d×%d)", minW, minH, w, h)
		tview.Print(screen, msg, x, y+h/2, w, tview.AlignCenter, colAccent)
		return
	}
	g.inner.SetRect(x, y, w, h)
	g.inner.Draw(screen)
	g.overlay(screen, x, y, w, h)
}
