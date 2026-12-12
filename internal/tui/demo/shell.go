package demo

import (
	"fmt"
	"sort"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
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

// command is a `:` command. Aliases are listed after the name.
type command struct {
	names []string
	make  func(ds *Dataset) view
}

var commands = []command{
	{[]string{"tables", "t"}, func(ds *Dataset) view { return newTablesView(ds) }},
	{[]string{"scalars", "s"}, func(ds *Dataset) view { return newScalarsView(ds) }},
	{[]string{"flags", "f"}, func(ds *Dataset) view { return newFlagsView(ds) }},
	{[]string{"all", "a"}, func(ds *Dataset) view { return newAllView(ds) }},
	{[]string{"cat", "categories"}, func(ds *Dataset) view { return newCategoriesView(ds) }},
	{[]string{"diff", "d"}, func(ds *Dataset) view { return newDiffView(ds) }},
	{[]string{"help", "h"}, func(*Dataset) view { return newHelp() }},
}

// later lists commands from KEYMAP.md that the demo doesn't have yet.
var later = map[string]string{
	"rev": "M4", "ws": "M4", "logs": "M5", "l": "M5", "fav": "M2", "defcheck": "M2", "theme": "M6", "split": "M6",
}

// Shell is the app frame: header, prompt, main view, breadcrumbs and flash line.
type Shell struct {
	ds     *Dataset
	stack  []view
	layout *tview.Flex
	root   tview.Primitive
	prompt *tview.Box
	main   *tview.Box

	promptMode rune // 0, ':' or '/'
	promptText string
	prevFilter string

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

	s := &Shell{ds: ds, Quit: func() {}}
	header := tview.NewBox().SetDrawFunc(s.drawHeader)
	s.prompt = tview.NewBox().SetDrawFunc(s.drawPrompt)
	s.main = tview.NewBox().SetDrawFunc(s.drawMain)
	crumbs := tview.NewBox().SetDrawFunc(s.drawCrumbs)
	flash := tview.NewBox().SetDrawFunc(s.drawFlash)
	s.layout = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(header, headerRows, 0, false).
		AddItem(s.prompt, 0, 0, false).
		AddItem(s.main, 0, 1, true).
		AddItem(crumbs, 1, 0, false).
		AddItem(flash, 1, 0, false)
	s.root = &sizeGuard{Box: tview.NewBox(), inner: s.layout}
	s.stack = []view{newTablesView(ds)}
	s.flash(flashInfo, "Demo with synthetic data. Try :scalars, /boost, Enter on a table, Tab, or ? for help.")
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
		switch ev.Rune() {
		case ':':
			s.openPrompt(':')
			return
		case '/':
			if f, ok := s.top().(filterable); ok {
				s.openPrompt('/')
				s.promptText = f.filter()
			} else {
				s.flashWarn("This view can't be filtered.")
			}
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
		if s.top().name() != "help" {
			s.push(newHelp())
		}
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

func (s *Shell) openPrompt(mode rune) {
	s.promptMode = mode
	s.promptText = ""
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
		s.closePrompt()
		if mode == ':' {
			s.run(text)
		}
	case tcell.KeyTab:
		if s.promptMode == ':' {
			s.promptText += s.suggestion()
		}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if s.promptText == "" {
			s.closePrompt()
			return
		}
		r := []rune(s.promptText)
		s.promptText = string(r[:len(r)-1])
		s.liveFilter()
	case tcell.KeyCtrlU:
		s.promptText = ""
		s.liveFilter()
	case tcell.KeyRune:
		s.promptText += string(ev.Rune())
		s.liveFilter()
	}
}

func (s *Shell) liveFilter() {
	if s.promptMode != '/' {
		return
	}
	if f, ok := s.top().(filterable); ok {
		f.setFilter(s.promptText)
	}
}

// suggestion completes the command being typed, k9s style.
func (s *Shell) suggestion() string {
	t := strings.ToLower(s.promptText)
	if t == "" || strings.Contains(t, " ") {
		return ""
	}
	var names []string
	for _, c := range commands {
		names = append(names, c.names[0])
	}
	names = append(names, "quit")
	sort.Strings(names)
	for _, n := range names {
		if strings.HasPrefix(n, t) && n != t {
			return n[len(t):]
		}
	}
	return ""
}

// run executes a `:` command. A command replaces the whole stack (ADR-0010).
func (s *Shell) run(text string) {
	if text == "" {
		return
	}
	fields := strings.Fields(text)
	name, arg := strings.ToLower(fields[0]), strings.Join(fields[1:], " ")
	switch name {
	case "q", "q!", "quit", "exit":
		s.Quit()
		return
	}
	for _, c := range commands {
		for _, n := range c.names {
			if n == name {
				v := c.make(s.ds)
				if f, ok := v.(filterable); ok && arg != "" {
					f.setFilter(arg)
				}
				s.stack = []view{v}
				return
			}
		}
	}
	if m, ok := later[name]; ok {
		s.flashWarn(fmt.Sprintf(":%s arrives in %s. Not in the demo yet.", name, m))
		return
	}
	s.flash(flashError, fmt.Sprintf("Unknown command :%s. Try :tables, :scalars, :flags, :all, :cat, :diff or :help.", name))
}

// --- drawing -------------------------------------------------------------------

var logo = []string{
	` _               _____     `,
	`| |_ _   _ _ __ |___ / ___ `,
	`| __| | | | '_ \  |_ \/ __|`,
	`| |_| |_| | | | |___) \__ \`,
	` \__|\__,_|_| |_|____/|___/`,
}

func (s *Shell) drawHeader(screen tcell.Screen, x, y, w, h int) (int, int, int, int) {
	mod := 0
	for _, p := range s.ds.Params {
		if p.Modified() {
			mod++
		}
	}
	info := [][2]string{
		{"Workspace", s.ds.Workspace + tagDim + "  (demo)"},
		{"Definition", fmt.Sprintf("%s %s· %d params", s.ds.Definition, tagDim, len(s.ds.Params))},
		{"Image", fmt.Sprintf("%s %s● %d modified", s.ds.Image, tagAccent, mod)},
		{"Baseline", s.ds.Baseline},
		{"Checksum", tagInfo + s.ds.Checksum},
	}
	infoW := 40
	for i, kv := range info {
		tview.Print(screen, fmt.Sprintf("%s%-12s%s%s", tagAccent, kv[0]+":", tagText, kv[1]), x+1, y+i, infoW, tview.AlignLeft, colText)
	}

	logoW := len([]rune(logo[0])) + 2
	showLogo := w >= 110
	hintsRight := x + w
	if showLogo {
		hintsRight -= logoW
		for i, l := range logo {
			tview.Print(screen, tview.Escape(l), x+w-logoW, y+i, logoW, tview.AlignLeft, colAccent)
		}
	}
	const hintW = 19
	hx := x + infoW + 2
	for i, ht := range s.top().hints() {
		col, row := i/5, i%5
		cx := hx + col*hintW
		if cx+hintW > hintsRight {
			break
		}
		tview.Print(screen, fmt.Sprintf("%s<%s>%s %s", tagInfo, tview.Escape(ht.key), tagDim, ht.desc), cx, y+row, hintW, tview.AlignLeft, colDim)
	}
	return x, y, w, h
}

func (s *Shell) drawPrompt(screen tcell.Screen, x, y, w, h int) (int, int, int, int) {
	if s.promptMode == 0 || h < 3 {
		return x, y, w, h
	}
	border := colAccent
	label := "command"
	if s.promptMode == '/' {
		border, label = colInfo, "filter"
	}
	box := tview.NewBox().SetBorder(true).SetBorderColor(border).
		SetTitle(" " + label + " ").SetTitleColor(border).SetTitleAlign(tview.AlignLeft)
	box.SetRect(x, y, w, h)
	box.Draw(screen)
	text := fmt.Sprintf("%s%c%s%s", tagAccent, s.promptMode, tagText, tview.Escape(s.promptText))
	tview.Print(screen, text, x+2, y+1, w-4, tview.AlignLeft, colText)
	n := tview.TaggedStringWidth(text)
	if sug := s.suggestion(); s.promptMode == ':' && sug != "" {
		tview.Print(screen, tview.Escape(sug), x+2+n, y+1, w-4-n, tview.AlignLeft, colDim)
	}
	screen.ShowCursor(x+2+n, y+1)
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

func (s *Shell) drawCrumbs(screen tcell.Screen, x, y, w, _ int) (int, int, int, int) {
	cx := x
	for i, c := range s.Crumbs() {
		tag := "[#111111:#7d8693]"
		if i == len(s.stack)-1 {
			tag = "[#111111:#f2a93b]"
		}
		crumb := tag + " " + tview.Escape(c) + " [-:-]"
		tview.Print(screen, crumb, cx, y, x+w-cx, tview.AlignLeft, colText)
		cx += tview.TaggedStringWidth(crumb) + 1
		if cx >= x+w {
			break
		}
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

// sizeGuard shows a notice instead of a broken layout in tiny terminals.
type sizeGuard struct {
	*tview.Box
	inner tview.Primitive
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
}
