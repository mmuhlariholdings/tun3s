package workbench

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/programme"
)

// pgView is the Programmes tab (ADR-0024 §3): with no programme running,
// pick one and declare the car; with one running, follow it a step at a
// time. Every screen states that tun3s doesn't check a tune is safe.
type pgView struct {
	sel  int // a programme, then a declaration field
	decl programme.Declaration
	run  *app.Run // the running one, or nil
	last *app.Run // the latest run, for its outcome
}

// declField is one question about the car.
type declField struct {
	label, hint string
	get         func(*programme.Declaration) *string
}

var declFields = []declField{
	{"Fuel", `such as "98 RON" or E30`, func(d *programme.Declaration) *string { return &d.Fuel }},
	{"Hardware", "turbo, intercooler, intake, exhaust, fuel pump, or stock", func(d *programme.Declaration) *string { return &d.Hardware }},
	{"Condition", "mileage, known faults", func(d *programme.Declaration) *string { return &d.Condition }},
	{"Use", "road, track, towing", func(d *programme.Declaration) *string { return &d.Use }},
	{"Feel", "throttle response only: sharper or softer", func(d *programme.Declaration) *string { return &d.Feel }},
}

// openProgrammes opens the Programmes tab.
func (s *Shell) openProgrammes() {
	if s.be == nil || s.be.ws == nil {
		s.toastWarn("Programmes" + needWorkspace)
		return
	}
	s.focus = focusMain
	for i, t := range s.tabs {
		if t.pg != nil {
			s.refreshRun(t.pg)
			s.active = i
			return
		}
	}
	v := &pgView{}
	s.refreshRun(v)
	s.tabs = append(s.tabs, &tab{p: &Param{Name: "Programmes", Category: "Proposals", Kind: kindHistory}, pg: v})
	s.active = len(s.tabs) - 1
}

// refreshRun reads the running and latest runs again.
func (s *Shell) refreshRun(v *pgView) {
	v.run, v.last = nil, nil
	if run, err := s.be.ws.ActiveRun(); err == nil {
		v.run = run
	}
	if runs, err := s.be.ws.Runs(); err == nil && len(runs) > 0 {
		v.last = runs[len(runs)-1]
	}
}

// programmeView is the open Programmes tab's view, or nil.
func (s *Shell) programmeView() *pgView {
	for _, t := range s.tabs {
		if t.pg != nil {
			return t.pg
		}
	}
	return nil
}

func (s *Shell) programmeKey(v *pgView, ev *tcell.EventKey) bool {
	if v.run != nil {
		switch {
		case isRune(ev, 'n'):
			s.programmeStep(v, false)
		case isRune(ev, 'N'):
			s.programmeStep(v, true)
		case isRune(ev, 'r'):
			if st := lastSetStep(v.run); st != nil {
				s.openProposals(st.Set)
			} else {
				s.toastInfo("No proposals in this run yet: n takes a step from the log.")
			}
		case isRune(ev, 'X'):
			run, err := s.be.ws.StopProgramme("")
			if err != nil {
				s.toastWarn("Can't stop it: " + err.Error() + ".")
				return true
			}
			s.refreshRun(v)
			s.toastInfo("Stopped " + run.Prog().Title + ". Its proposals stay to review.")
		default:
			return false
		}
		return true
	}
	all := programme.All()
	n := len(all) + len(declFields)
	switch {
	case ev.Key() == tcell.KeyDown, isRune(ev, 'j'):
		v.sel = min(n-1, v.sel+1)
	case ev.Key() == tcell.KeyUp, isRune(ev, 'k'):
		v.sel = max(0, v.sel-1)
	case ev.Key() == tcell.KeyHome, isRune(ev, 'g'):
		v.sel = 0
	case ev.Key() == tcell.KeyEnter && v.sel < len(all):
		p := all[v.sel]
		run, err := s.be.ws.StartProgramme(string(p.ID), v.decl)
		if err != nil {
			s.toastWarn("Can't start it: " + lowerFirst(err.Error()) + ".")
			return true
		}
		s.refreshRun(v)
		msg := "Started " + p.Title + ". " + p.Logs + " Then n takes a step."
		if len(p.Missing(run.Declared)) > 0 {
			msg = "Started " + p.Title + " with half the limits: not everything is declared. " + p.Logs
		}
		s.toastInfo(msg)
	case ev.Key() == tcell.KeyEnter:
		f := declFields[v.sel-len(all)]
		s.line, s.lineFresh = *f.get(&v.decl), true
		s.input = inputDeclare
	default:
		return false
	}
	return true
}

// lastSetStep is the run's latest step with proposals, or nil.
func lastSetStep(run *app.Run) *app.Step {
	for i := len(run.Steps) - 1; i >= 0; i-- {
		if run.Steps[i].Set != "" {
			return &run.Steps[i]
		}
	}
	return nil
}

// declareKey edits one answer about the car.
func (s *Shell) declareKey(ev *tcell.EventKey) {
	enter, cancel := lineKey(ev, &s.line, &s.lineFresh)
	if cancel {
		s.input = inputNone
		return
	}
	if !enter {
		return
	}
	s.input = inputNone
	v := s.programmeView()
	if v == nil {
		return
	}
	i := v.sel - len(programme.All())
	if i < 0 || i >= len(declFields) {
		return
	}
	*declFields[i].get(&v.decl) = strings.TrimSpace(s.line)
}

func (s *Shell) drawDeclare(screen tcell.Screen, area rect) {
	v := s.programmeView()
	title, hint := "Declare the car", ""
	if v != nil {
		if i := v.sel - len(programme.All()); i >= 0 && i < len(declFields) {
			title, hint = declFields[i].label, declFields[i].hint
		}
	}
	r := s.dialog(screen, area, title, 5)
	x := text(screen, r.x+2, r.y+1, "› ", fgbg(colAccent, colPopupBG))
	end := text(screen, x, r.y+1, s.line, fgbg(colText, colPopupBG))
	screen.SetContent(end, r.y+1, '▏', nil, fgbg(colAccent, colPopupBG))
	putStr(screen, r.x+2, r.y+3, r.w-4, hint+" · Enter keep · Esc cancel", fgbg(colDim, colPopupBG), tview.AlignLeft)
}

// programmeStep takes the running programme's next step from the log: by
// tun3s's rules, or the model's (ai). Steps tun3s decides itself (a log it
// can't use, a back-off, the end) never ask a model.
func (s *Shell) programmeStep(v *pgView, ai bool) {
	l := s.proposeLog()
	if l == nil {
		return
	}
	if ai {
		req, err := s.be.ws.PromptProgramme(s.be.s, l)
		switch {
		case errors.Is(err, app.ErrNoAIStep):
			// tun3s's own step: take it below.
		case err != nil:
			s.toastWarn("No step: " + lowerFirst(err.Error()) + ".")
			return
		default:
			s.openAI(req)
			if t := s.activeTab(); t != nil && t.ai != nil {
				t.ai.propose, t.ai.programme = l, true
			}
			return
		}
	}
	run, set, err := s.be.ws.ProgrammeStep(s.be.s, l)
	if err != nil {
		s.toastWarn("No step: " + lowerFirst(err.Error()) + ".")
		return
	}
	s.reloadProposals()
	s.refreshRun(v)
	st := run.Steps[len(run.Steps)-1]
	msg := fmt.Sprintf("Step %d (%s): %s", st.N, st.Mode, st.Note)
	if set != nil && len(set.Proposals) > 0 {
		msg += fmt.Sprintf(" r reviews %d proposals.", len(set.Proposals))
	}
	s.toastInfo(msg)
}

func (s *Shell) drawProgrammes(screen tcell.Screen, r rect, v *pgView) {
	foot := wrap(app.SafetyStatement, r.w)
	body := rect{r.x, r.y, r.w, r.h - len(foot) - 1}
	y := body.y
	line := func(str string, st tcell.Style) {
		for _, l := range wrap(str, body.w) {
			if y < body.y+body.h {
				putStr(screen, body.x, y, body.w, l, st, tview.AlignLeft)
				y++
			}
		}
	}
	if run := v.run; run != nil {
		p := run.Prog()
		line(fmt.Sprintf("%s · running · step %d next", p.Title, len(run.Steps)+1), fg(colAI).Bold(true))
		line(p.Goal, fg(colDim))
		if miss := p.Missing(run.Declared); len(miss) < 4 || run.Declared.Feel != "" {
			line("Declared: "+run.Declared.Summary()+".", fg(colText))
		}
		if miss := p.Missing(run.Declared); len(miss) > 0 {
			line("Not declared: "+strings.Join(miss, ", ")+", so the limits are halved.", fg(colAccent))
		}
		line("Log next: "+p.Logs, fg(colText))
		line(p.Target, fg(colDim))
		y++
		if len(run.Steps) == 0 {
			line("No steps yet: log the car, then n takes a step from the log.", fg(colDim))
		}
		for _, st := range run.Steps {
			if y >= body.y+body.h {
				break
			}
			x := text(screen, body.x, y, fmt.Sprintf("%2d  ", st.N), fg(colDim))
			x = text(screen, x, y, padTo(st.Mode, 10), modeStyle(st.Mode))
			x = text(screen, x, y, padTo(orDash(st.Log), 18), fg(colText))
			putStr(screen, x, y, body.x+body.w-x, st.Note, fg(colDim), tview.AlignLeft)
			y++
		}
	} else {
		line("Tuning programmes: pick one, declare the car, Enter starts it.", fg(colAI).Bold(true))
		y++
		all := programme.All()
		for i, p := range all {
			bg := colBG
			if i == v.sel {
				bg = colSelectBG
			}
			putStr(screen, body.x, y, body.w, "", fgbg(colText, bg), tview.AlignLeft)
			x := text(screen, body.x+1, y, padTo(p.Title, 20), fgbg(colText, bg).Bold(true))
			x = text(screen, x, y, fmt.Sprintf("risk %d  ", p.Risk), fgbg(colDim, bg))
			putStr(screen, x, y, body.x+body.w-x, p.Goal, fgbg(colDim, bg), tview.AlignLeft)
			y++
		}
		y++
		line("The car (unanswered questions halve the limits):", fg(colText))
		for i, f := range declFields {
			bg := colBG
			if len(all)+i == v.sel {
				bg = colSelectBG
			}
			val, st := *f.get(&v.decl), fgbg(colText, bg)
			if val == "" {
				val, st = "— "+f.hint, fgbg(colDim, bg)
			}
			putStr(screen, body.x, y, body.w, "", fgbg(colText, bg), tview.AlignLeft)
			x := text(screen, body.x+1, y, padTo(f.label, 11), fgbg(colText, bg))
			putStr(screen, x, y, body.x+body.w-x, val, st, tview.AlignLeft)
			y++
		}
		if v.last != nil && !v.last.Active() {
			y++
			line(fmt.Sprintf("Last run: %s, %s after %d steps: %s", v.last.Prog().Title, v.last.Status, len(v.last.Steps), v.last.Ended), fg(colDim))
		}
	}
	for i, l := range foot {
		putStr(screen, r.x, r.y+r.h-len(foot)+i, r.w, l, fg(colAccent), tview.AlignLeft)
	}
}

func modeStyle(mode string) tcell.Style {
	switch mode {
	case app.ModeRefused, app.ModeBackOff:
		return fg(colAccent)
	case app.ModeDone:
		return fg(colAI).Bold(true)
	}
	return fg(colAI)
}

// inspectProgramme describes the programme chosen, or the limits the
// running one works to.
func (s *Shell) inspectProgramme(pn *pen, v *pgView) {
	var p programme.Programme
	decl := v.decl
	if v.run != nil {
		p, decl = v.run.Prog(), v.run.Declared
	} else if all := programme.All(); v.sel < len(all) {
		p = all[v.sel]
	} else {
		f := declFields[v.sel-len(all)]
		pn.heading(f.label)
		pn.wrapped(f.hint, fg(colDim))
		pn.gap()
		pn.wrapped("Enter changes it. Missing answers mean the conservative caps: half the limits.", fg(colDim))
		pn.gap()
		pn.wrapped(app.SafetyStatement, fg(colAccent))
		return
	}
	pn.heading(p.Title)
	pn.kv("Risk", fmt.Sprint(p.Risk), fg(colText))
	pn.kv("Needs", strings.Join(p.Needs, ", "), fg(colText))
	pn.gap()
	pn.wrapped(p.Goal, fg(colText))
	pn.gap()
	pn.wrapped(p.Target, fg(colDim))
	pn.gap()
	pn.heading("Limits")
	lim := s.be.ws.Limits().Scale(p.Scale(decl))
	for _, g := range app.GuardFamilies {
		if p.Touches(g.Family) || p.ID == programme.Fix {
			pn.kv(g.Name, strings.TrimPrefix(lim.Describe(g.Family, g.Unit), "at most "), fg(colText))
		}
	}
	pn.gap()
	pn.wrapped(app.SafetyStatement, fg(colAccent))
}

func programmeHints(v *pgView) [][2]string {
	if v.run != nil {
		return [][2]string{{"n", "step from log"}, {"N", "step with AI"}, {"r", "review"}, {"X", "stop"}, {"x", "close"}}
	}
	return [][2]string{{"↑↓", "move"}, {"Enter", "start / answer"}, {"x", "close"}}
}
