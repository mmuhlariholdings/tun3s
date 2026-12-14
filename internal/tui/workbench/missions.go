package workbench

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/mission"
	"github.com/mmuhlariholdings/tun3s/internal/tui/markdown"
)

// Training is what the training mode needs from the application (SPEC
// M8): the training car's files, already on disk, the missions, and where
// progress is kept.
type Training struct {
	Def, ROM, Log string
	Missions      []mission.Mission
	Progress      func() (mission.Progress, error)
	SaveProgress  func(mission.Progress) error
}

// missionState is the training mode: it lasts while the workbench is
// rebuilt on the training car.
type missionState struct {
	tr      *Training
	prog    mission.Progress
	active  int // the mission being played, or -1
	started time.Time
	hints   int    // hints revealed
	last    string // the last check's hint
	done    bool   // the active mission is complete: show the debrief
	took    time.Duration
	best    bool
}

// missionView is the Missions tab: the list, or the active mission.
type missionView struct {
	list   bool // show the list even while a mission is active
	sel    int
	scroll int
	page   int
	lines  []markdown.Line
	key    string // what lines were rendered from
	rowsAt rect
}

// now is the clock, replaced in tests.
var now = time.Now

// training loads the training mode's data once.
func (s *Shell) training() *missionState {
	if s.ms != nil {
		return s.ms
	}
	load := s.host().Training
	if load == nil {
		return nil
	}
	tr, err := load()
	if err != nil {
		s.toastWarn("Can't load the training car: " + err.Error() + ".")
		return nil
	}
	ms := &missionState{tr: tr, active: -1}
	if tr.Progress != nil {
		if p, err := tr.Progress(); err == nil {
			ms.prog = p
		}
	}
	s.ms = ms
	return ms
}

// openMissions opens the Missions tab.
func (s *Shell) openMissions() {
	ms := s.training()
	if ms == nil {
		if s.host().Training == nil {
			s.toastInfo("Missions run on the training car, which needs the full tun3s: not the demo.")
		}
		return
	}
	s.focus = focusMain
	for i, t := range s.tabs {
		if t.mv != nil {
			s.active = i
			return
		}
	}
	s.tabs = append(s.tabs, &tab{p: &Param{Name: "Missions", Category: "Learn", Kind: kindLearn}, mv: &missionView{list: ms.active < 0}})
	s.active = len(s.tabs) - 1
}

// startMission opens the training car afresh and starts mission i.
func (s *Shell) startMission(i int) {
	ms := s.training()
	if ms == nil || i < 0 || i >= len(ms.tr.Missions) {
		return
	}
	run := func() {
		h := s.host()
		sess, err := app.Open(h.Loaders, ms.tr.Def, ms.tr.ROM)
		if err == nil {
			err = sess.OpenStock(h.Loaders, ms.tr.ROM)
		}
		if err != nil {
			s.toastWarn("Can't open the training car: " + err.Error() + ".")
			return
		}
		n := NewSessionShell(sess, h.Save)
		n.paths = sessionPaths{def: ms.tr.Def, rom: ms.tr.ROM, stock: ms.tr.ROM}
		s.replaceWith(n)
		if h.LoadLog != nil && ms.tr.Log != "" {
			if f, err := h.LoadLog(ms.tr.Log); err == nil {
				s.ds.Params = append(s.ds.Params, &Param{
					Name: f.Name, Category: "Logs", Kind: KindLog, Log: f,
					Desc: "The training car's log: two pulls, in 3rd and 4th gear.",
				})
				s.nav.refresh()
			}
		}
		ms.active, ms.started, ms.hints, ms.last, ms.done = i, now(), 0, "", false
		s.ms = ms
		s.openMissions()
		s.activeTab().mv.list = false
		s.toastInfo("Mission: " + ms.tr.Missions[i].Title + ". Space l k checks it.")
	}
	if s.onTrainingCar() {
		run() // a fresh car: the last mission's edits go
		return
	}
	s.confirmClean(run)
}

func (s *Shell) onTrainingCar() bool {
	return s.ms != nil && s.paths.def == s.ms.tr.Def && s.paths.rom == s.ms.tr.ROM
}

// checkMission checks the active mission against the workbench (Space l k).
// missionHint reveals the running mission's next hint and shows it, so it
// can be read from the parameter's own tab: Space l t, or t on the mission.
func (s *Shell) missionHint() {
	ms := s.ms
	if ms == nil || ms.active < 0 || !s.onTrainingCar() {
		s.toastInfo("No mission is running: Learn menu, Missions, to start one.")
		return
	}
	m := ms.tr.Missions[ms.active]
	switch {
	case ms.done:
		s.toastInfo("This mission is done: Space l k shows the debrief.")
	case len(m.Hints) == 0:
		s.toastInfo("This mission has no tips.")
	case ms.hints < len(m.Hints):
		ms.hints++
		s.toastInfo(fmt.Sprintf("Tip %d of %d: %s", ms.hints, len(m.Hints), plainHint(m.Hints[ms.hints-1])))
	default:
		s.toastInfo(fmt.Sprintf("That's every tip. The last: %s", plainHint(m.Hints[len(m.Hints)-1])))
	}
}

// plainHint drops a hint's Markdown emphasis and code marks for a toast.
func plainHint(h string) string { return strings.NewReplacer("`", "", "**", "", "*", "").Replace(h) }

func (s *Shell) checkMission() {
	ms := s.ms
	if ms == nil || ms.active < 0 || !s.onTrainingCar() {
		s.toastInfo("No mission is running: Learn menu, Missions, to start one.")
		return
	}
	if ms.done {
		s.openMissions()
		return
	}
	m := ms.tr.Missions[ms.active]
	r := mission.Check(m.Goal, &missionReader{s: s})
	if !r.Done {
		ms.last = r.Hint
		msg := "Not yet: " + r.Hint
		if ms.hints < len(m.Hints) {
			msg += " Stuck? Space l t shows a tip."
		}
		s.toastWarn(msg)
		return
	}
	ms.done, ms.took = true, now().Sub(ms.started)
	ms.best = ms.prog.Complete(m.ID, ms.took, now())
	if ms.tr.SaveProgress != nil {
		if err := ms.tr.SaveProgress(ms.prog); err != nil {
			s.toastWarn("Mission complete, but progress wasn't saved: " + err.Error() + ".")
		}
	}
	s.openMissions()
	s.activeTab().mv.list = false
	msg := "Mission complete in " + clock(ms.took) + "."
	if ms.best && ms.prog.Missions[m.ID].Completed > 1 {
		msg += " A new best time!"
	}
	s.toastInfo(msg)
}

func clock(d time.Duration) string {
	sec := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

// missionReader is the workbench as the mission checker sees it.
type missionReader struct{ s *Shell }

func (m *missionReader) param(title string, k Kind) *Param {
	for _, p := range m.s.ds.Params {
		if p.Name == title && p.Kind == k {
			return p
		}
	}
	return nil
}

// Open is the parameter in the active tab, else the last parameter opened.
func (m *missionReader) Open() string {
	isParam := func(t *tab) bool {
		return t != nil && t.p.Kind <= KindFlag && t.mv == nil && t.lc == nil && t.ai == nil
	}
	if t := m.s.activeTab(); isParam(t) {
		return t.p.Name
	}
	for i := len(m.s.tabs) - 1; i >= 0; i-- {
		if isParam(m.s.tabs[i]) {
			return m.s.tabs[i].p.Name
		}
	}
	return ""
}

func (m *missionReader) Scalar(title string) (float64, float64, bool) {
	p := m.param(title, KindScalar)
	if p == nil {
		return 0, 0, false
	}
	return p.CurVal, p.StockVal, true
}

func (m *missionReader) Table(title string) (mission.Table, bool) {
	p := m.param(title, KindTable)
	if p == nil {
		return mission.Table{}, false
	}
	return mission.Table{
		X: axisValues(p.X, p.Cols()), Y: axisValues(p.Y, p.Rows()),
		XUnit: p.X.Unit, YUnit: p.Y.Unit, Cur: p.Cur, Stock: p.Stock,
	}, true
}

// axisValues are an axis's breakpoints: its values, else its labels read
// as numbers, else the index.
func axisValues(a Axis, n int) []float64 {
	if len(a.Values) >= n {
		return a.Values[:n]
	}
	out := make([]float64, n)
	for i := range out {
		out[i] = float64(i)
		if v, err := strconv.ParseFloat(strings.TrimSpace(a.Label(i)), 64); err == nil {
			out[i] = v
		}
	}
	return out
}

// missionKey handles keys in the Missions tab.
func (s *Shell) missionKey(v *missionView, ev *tcell.EventKey) bool {
	ms := s.ms
	if ms == nil {
		return false
	}
	r := rune(0)
	if ev.Key() == tcell.KeyRune {
		r = ev.Rune()
	}
	if v.list || ms.active < 0 {
		n := len(ms.tr.Missions)
		switch {
		case ev.Key() == tcell.KeyDown || r == 'j':
			v.sel = min(n-1, v.sel+1)
		case ev.Key() == tcell.KeyUp || r == 'k':
			v.sel = max(0, v.sel-1)
		case ev.Key() == tcell.KeyHome || r == 'g':
			v.sel = 0
		case ev.Key() == tcell.KeyEnd || r == 'G':
			v.sel = n - 1
		case ev.Key() == tcell.KeyEnter || ev.Key() == tcell.KeyRight || r == 'l':
			s.startMission(v.sel)
		default:
			return false
		}
		return true
	}
	page := max(1, v.page-1)
	switch {
	case ev.Key() == tcell.KeyDown || r == 'j':
		v.scroll++
	case ev.Key() == tcell.KeyUp || r == 'k':
		v.scroll--
	case ev.Key() == tcell.KeyPgDn || ev.Key() == tcell.KeyCtrlD:
		v.scroll += page
	case ev.Key() == tcell.KeyPgUp || ev.Key() == tcell.KeyCtrlU:
		v.scroll -= page
	case r == 'c':
		s.checkMission()
	case r == 't' && !ms.done:
		s.missionHint()
		v.scroll = len(v.lines) // the new hint is at the end
	case r == 'n' && ms.done && ms.active+1 < len(ms.tr.Missions):
		v.sel = ms.active + 1
		s.startMission(ms.active + 1)
	case r == 'R':
		s.startMission(ms.active)
	default:
		return false
	}
	v.scroll = max(0, v.scroll)
	return true
}

// back leaves the active mission's page for the list; it reports whether
// it did.
func (v *missionView) back(ms *missionState) bool {
	if v.list || ms == nil || ms.active < 0 {
		return false
	}
	v.list, v.sel = true, ms.active
	return true
}

func (v *missionView) click(ms *missionState, x, y int, start func(int)) {
	if ms == nil || (!v.list && ms.active >= 0) || !v.rowsAt.contains(x, y) {
		return
	}
	if i := y - v.rowsAt.y; i < len(ms.tr.Missions) {
		v.sel = i
		start(i)
	}
}

func (s *Shell) drawMissions(screen tcell.Screen, r rect, v *missionView) {
	ms := s.ms
	if ms == nil || r.w < 20 || r.h < 4 {
		return
	}
	if !v.list && ms.active >= 0 {
		s.drawMission(screen, r, v, ms)
		return
	}
	n := len(ms.tr.Missions)
	done := 0
	for _, m := range ms.tr.Missions {
		if ms.prog.Done(m.ID) {
			done++
		}
	}
	putStr(screen, r.x, r.y, r.w, "Missions", fg(colText).Bold(true), tview.AlignLeft)
	sub := fmt.Sprintf("%d of %d done", done, n)
	if ms.prog.Streak > 0 {
		sub += " · streak " + plural(ms.prog.Streak, "day")
	}
	sub += " · on the training car, so nothing real is at risk"
	putStr(screen, r.x, r.y+1, r.w, sub, fg(colDim), tview.AlignLeft)
	y := r.y + 3
	v.rowsAt = rect{r.x, y, r.w, max(0, r.y+r.h-y)}
	for i, m := range ms.tr.Missions {
		if y >= r.y+r.h {
			break
		}
		bg := colBG
		if i == v.sel {
			bg = colSelectBG
		}
		putStr(screen, r.x, y, r.w, "", fgbg(colText, bg), tview.AlignLeft)
		mark, st := "·", fgbg(colDim, bg)
		if ms.prog.Done(m.ID) {
			mark, st = "✓", fgbg(colAccent, bg)
		}
		text(screen, r.x+1, y, mark, st)
		putStr(screen, r.x+3, y, r.w-14, fmt.Sprintf("%d  %s", i+1, m.Title), fgbg(colText, bg), tview.AlignLeft)
		if rec, ok := ms.prog.Missions[m.ID]; ok && rec.Completed > 0 {
			best := "best " + clock(time.Duration(rec.Best)*time.Second)
			putStr(screen, r.x+r.w-11, y, 10, best, fgbg(colDim, bg), tview.AlignRight)
		}
		y++
	}
}

// missionDoc is the active mission's page as Markdown.
func missionDoc(ms *missionState) string {
	m := ms.tr.Missions[ms.active]
	var b strings.Builder
	if ms.done {
		fmt.Fprintf(&b, "## Mission complete in %s\n\n", clock(ms.took))
		b.WriteString(m.Debrief)
		b.WriteString("\n\n")
		if ms.active+1 < len(ms.tr.Missions) {
			fmt.Fprintf(&b, "Press `n` for the next mission, *%s*, or `Esc` for the list.\n", ms.tr.Missions[ms.active+1].Title)
		} else {
			b.WriteString("That was the last mission. `Esc` shows the list.\n")
		}
		return b.String()
	}
	b.WriteString(m.Briefing)
	if ms.hints < len(m.Hints) {
		b.WriteString("\n\nStuck? Press `t` here for a tip, or `Space l t` from any tab.")
	}
	if ms.hints > 0 {
		b.WriteString("\n\n## Tips\n\n")
		for _, h := range m.Hints[:ms.hints] {
			b.WriteString("- " + h + "\n")
		}
	}
	if ms.last != "" {
		b.WriteString("\n\n## Last check\n\n> " + ms.last + "\n")
	}
	return b.String()
}

func (s *Shell) drawMission(screen tcell.Screen, r rect, v *missionView, ms *missionState) {
	m := ms.tr.Missions[ms.active]
	w := min(r.w, 96)
	doc := missionDoc(ms)
	if key := fmt.Sprint(w, doc); key != v.key {
		v.lines, v.key = markdown.Render(doc, w), key
	}
	putStr(screen, r.x, r.y, r.w, m.Title, fg(colText).Bold(true), tview.AlignLeft)
	status := fmt.Sprintf("Mission %d of %d", ms.active+1, len(ms.tr.Missions))
	switch {
	case ms.done:
		status += " · complete"
	case len(m.Hints) > 0:
		status += fmt.Sprintf(" · %d of %d tips", ms.hints, len(m.Hints))
	}
	putStr(screen, r.x, r.y+1, r.w, status, fg(colDim), tview.AlignLeft)
	top := r.y + 3
	h := max(0, r.y+r.h-top)
	v.page = h
	v.scroll = clamp(v.scroll, 0, max(0, len(v.lines)-h))
	for i := 0; i < h && v.scroll+i < len(v.lines); i++ {
		x := r.x
		for _, sp := range v.lines[v.scroll+i] {
			x = text(screen, x, top+i, sp.Text, spanStyle(sp.Kind))
		}
	}
}

func (s *Shell) missionHints(v *missionView) [][2]string {
	ms := s.ms
	switch {
	case ms == nil || v.list || ms.active < 0:
		return [][2]string{{"↑↓", "choose"}, {"Enter", "start"}, {"Esc", "list"}, {"x", "close"}}
	case ms.done:
		return [][2]string{{"n", "next mission"}, {"R", "play again"}, {"Esc", "missions"}, {"x", "close"}}
	}
	return [][2]string{{"{ }", "tabs"}, {"c", "check"}, {"t", "tip"}, {"R", "restart"}, {"Esc", "missions"}, {"Space l k", "check from anywhere"}}
}

func inspectMissions(pn *pen, ms *missionState, v *missionView) {
	pn.heading("Training car")
	pn.wrapped("A synthetic car that ships with tun3s. Each mission starts it afresh from stock; edits never touch your own files.", fg(colDim))
	pn.gap()
	if ms == nil {
		return
	}
	if ms.active >= 0 && !v.list {
		m := ms.tr.Missions[ms.active]
		pn.kv("Goal", m.Goal.Param, fg(colText))
		if !ms.done {
			pn.kv("Time", clock(now().Sub(ms.started)), fg(colText))
		}
		if rec, ok := ms.prog.Missions[m.ID]; ok && rec.Completed > 0 {
			pn.kv("Best", clock(time.Duration(rec.Best)*time.Second), fg(colText))
		}
		pn.gap()
		pn.wrapped("Work in the parameter's own tab: { } switch tabs. Space l k checks the mission from anywhere.", fg(colDim))
		return
	}
	pn.kv("Done", fmt.Sprintf("%d", len(ms.prog.Missions)), fg(colText))
	pn.kv("Streak", plural(ms.prog.Streak, "day"), fg(colText))
	pn.gap()
	pn.wrapped("Missions are YAML: put your own in missions/ in the config directory.", fg(colDim))
}
