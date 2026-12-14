package workbench

import (
	"context"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

// aiSetup is the AI form (ADR-0023): turning AI explanations on, or, while
// they are on, changing the model or the key. The key is masked as it is
// typed and saved to a file only the user can read, never to config.yaml.
// With off set it is instead the question before turning AI off, which
// deletes the settings and the saved key.
type aiSetup struct {
	cfg      app.AIConfig
	keySrc   string // where the current key comes from; "" for none
	key      string // a new key being typed; "" keeps the current one
	field    int
	enabling bool // the form turns AI on when saved
	off      bool // asking before turning AI off
	msg      string
	bad      bool // msg is an error
	gen      int  // the connection test in flight
}

const (
	asModel = iota
	asKey
	asSave
	asTest
	asFields
)

// aiOn says whether AI explanations are turned on; the AI menu shows its
// explain items only then.
func aiOn(s *Shell) bool {
	cfg, _, err := s.st.AI.Settings()
	return err == nil && cfg.Enabled
}

func aiOff(s *Shell) bool { return !aiOn(s) }

// openAISetup opens the AI form on field; enabling turns AI on when it is
// saved.
func (s *Shell) openAISetup(field int, enabling bool) {
	a := s.st.AI
	if a.Config == nil || a.SaveConfig == nil {
		s.toastWarn("AI explanations aren't available here.")
		return
	}
	cfg, src, err := a.Settings()
	if err != nil {
		s.toastWarn(err.Error())
		return
	}
	if enabling && src != "" {
		field = asSave // a key is already there: one Enter turns AI on
	}
	s.ais = &aiSetup{cfg: cfg, keySrc: src, field: field, enabling: enabling}
	s.input = inputAI
}

// openAITest opens the AI form and tests the connection.
func (s *Shell) openAITest() {
	s.openAISetup(asTest, false)
	if s.ais != nil {
		s.testAI()
	}
}

// askAIOff asks before turning AI off and deleting the key.
func (s *Shell) askAIOff() {
	if s.st.AI.Config == nil {
		s.toastWarn("AI explanations aren't available here.")
		return
	}
	cfg, src, _ := s.st.AI.Settings() // a broken ai: section is deleted too
	s.ais = &aiSetup{cfg: cfg, keySrc: src, off: true}
	s.input = inputAI
}

// turnAIOff deletes the AI settings and the saved key, and stops a request
// in flight.
func (s *Shell) turnAIOff() {
	env, err := s.st.AI.Disable()
	s.ais, s.input = nil, inputNone
	if err != nil {
		s.toastWarn("Not turned off: " + err.Error() + ".")
		return
	}
	for _, t := range s.tabs {
		if t.ai != nil && t.ai.state == aiAsking {
			t.ai.stop()
		}
	}
	if env != "" {
		s.toastWarn("AI is off and the saved key is deleted. " + env + " is still set in your shell: unset it to remove that key too.")
		return
	}
	s.toastInfo("AI is off: the settings and the saved key are deleted.")
}

func (s *Shell) aiSetupKey(ev *tcell.EventKey) {
	f := s.ais
	if f.off {
		if isRune(ev, 'y') || isRune(ev, 'd') {
			s.turnAIOff()
		} else if ev.Key() == tcell.KeyEscape || ev.Key() == tcell.KeyRune {
			s.ais, s.input = nil, inputNone
		}
		return
	}
	switch ev.Key() {
	case tcell.KeyEscape:
		f.gen++ // drop a test in flight
		s.ais, s.input = nil, inputNone
	case tcell.KeyUp, tcell.KeyBacktab, tcell.KeyCtrlP:
		f.field = (f.field + asFields - 1) % asFields
	case tcell.KeyDown, tcell.KeyTab, tcell.KeyCtrlN:
		f.field = (f.field + 1) % asFields
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		switch f.field {
		case asModel:
			if r := []rune(f.cfg.Model); len(r) > 0 {
				f.cfg.Model = string(r[:len(r)-1])
			}
		case asKey:
			if r := []rune(f.key); len(r) > 0 {
				f.key = string(r[:len(r)-1])
			}
		}
	case tcell.KeyEnter:
		switch f.field {
		case asModel, asKey:
			f.field++
		case asSave:
			if s.saveAISetup() {
				s.ais, s.input = nil, inputNone
				if f.enabling {
					s.toastInfo("AI explanations are on: Space a has them.")
				} else {
					s.toastInfo("AI settings saved.")
				}
			}
		case asTest:
			if s.saveAISetup() {
				s.testAI()
			}
		}
	case tcell.KeyRune:
		r := ev.Rune()
		switch f.field {
		case asModel:
			if r != ' ' {
				f.cfg.Model += string(r)
			}
		case asKey:
			if r != ' ' {
				f.key += string(r)
			}
		}
	}
}

// saveAISetup stores the form; a typed key goes to the key file.
func (s *Shell) saveAISetup() bool {
	f, a := s.ais, s.st.AI
	f.msg, f.bad = "", false
	if strings.TrimSpace(f.cfg.Model) == "" {
		f.cfg.Model = app.DefaultAIModel
	}
	if f.key == "" && f.keySrc == "" {
		f.msg, f.bad, f.field = "Paste a key first: AI explanations need one.", true, asKey
		return false
	}
	if f.enabling {
		f.cfg.Enabled = true
	}
	if err := a.SaveConfig(f.cfg); err != nil {
		f.msg, f.bad = "Can't save: "+err.Error(), true
		return false
	}
	if f.key != "" {
		if a.SaveKey == nil {
			f.msg, f.bad = "Keys can't be saved here: set ANTHROPIC_API_KEY.", true
			return false
		}
		if err := a.SaveKey(f.cfg.Provider, f.key); err != nil {
			f.msg, f.bad = "Can't save the key: "+err.Error(), true
			return false
		}
		f.key = ""
	}
	if _, src, err := a.Settings(); err == nil {
		f.keySrc = src
	}
	return true
}

// testAI checks the key and model without sending tune data.
func (s *Shell) testAI() {
	f := s.ais
	ex, cfg, err := s.st.AI.Explainer()
	if err != nil {
		f.msg, f.bad = err.Error(), true
		return
	}
	f.gen++
	gen := f.gen
	f.msg, f.bad = "Testing "+cfg.Model+"…", false
	done := func(err error) {
		if s.ais != f || f.gen != gen {
			return
		}
		if err != nil {
			f.msg, f.bad = err.Error(), true
			return
		}
		f.msg = "Connected: " + cfg.Model + " answers with this key."
	}
	if s.post == nil {
		done(ex.Test(context.Background()))
		return
	}
	post := s.post
	go func() {
		err := ex.Test(context.Background())
		post(func() { done(err) })
	}()
}

func (s *Shell) drawAISetup(screen tcell.Screen, area rect) {
	f := s.ais
	if f.off {
		s.drawAIOff(screen, area)
		return
	}
	title := "AI explanations"
	if f.enabling {
		title = "Turn on AI explanations"
	}
	r := s.dialog(screen, area, title, 15)
	in := rect{r.x + 2, r.y + 1, r.w - 4, r.h - 2}
	y := in.y
	for _, l := range wrap("tun3s connects only when you ask, shows the exact text first, and never sends the ROM, file paths or revisions. Turn it off from the AI menu: that deletes the key.", in.w) {
		putStr(screen, in.x, y, in.w, l, fgbg(colDim, colPopupBG), tview.AlignLeft)
		y++
	}
	y++
	model := f.cfg.Model
	key := "none · type or paste one"
	switch {
	case f.key != "":
		key = strings.Repeat("•", min(len([]rune(f.key)), 24))
	case f.keySrc != "":
		key = "from " + shortDir(f.keySrc, s.host().Home) + " · type to replace"
	}
	if f.field == asModel {
		model += "▏"
	}
	if f.field == asKey && f.key != "" {
		key += "▏"
	}
	rows := [][2]string{{"Model", model}, {"Key", key}}
	for i, row := range rows {
		bg := colPopupBG
		if i == f.field {
			bg = colSelectBG
		}
		putStr(screen, in.x, y, in.w, "", fgbg(colText, bg), tview.AlignLeft)
		putStr(screen, in.x+1, y, 13, row[0], fgbg(colInfo, bg), tview.AlignLeft)
		putStr(screen, in.x+15, y, in.w-16, row[1], fgbg(colText, bg), tview.AlignLeft)
		y++
	}
	y++
	save := " Save "
	if f.enabling {
		save = " Turn on "
	}
	x := in.x
	for i, b := range []string{save, " Test connection "} {
		bg := colPopupBG
		if f.field == asSave+i {
			bg = colSelectBG
		}
		putStr(screen, x, y, textWidth(b), b, fgbg(colAccent, bg).Bold(true), tview.AlignLeft)
		x += textWidth(b) + 2
	}
	y += 2
	col := colDim
	msg := "The key is kept in a file only you can read; ANTHROPIC_API_KEY, when set, wins."
	if f.msg != "" {
		msg, col = f.msg, colInfo
		if f.bad {
			col = colError
		}
	}
	for _, l := range wrap(msg, in.w) {
		if y >= in.y+in.h {
			break
		}
		putStr(screen, in.x, y, in.w, l, fgbg(col, colPopupBG), tview.AlignLeft)
		y++
	}
}

// drawAIOff asks before turning AI off.
func (s *Shell) drawAIOff(screen tcell.Screen, area rect) {
	f := s.ais
	r := s.dialog(screen, area, "Turn off AI explanations", 8)
	in := rect{r.x + 2, r.y + 1, r.w - 4, r.h - 2}
	key := "No key file is saved."
	if f.keySrc != "" {
		key = "The key in " + shortDir(f.keySrc, s.host().Home) + " is deleted."
	}
	if f.keySrc == "ANTHROPIC_API_KEY" {
		key = "Your key comes from ANTHROPIC_API_KEY: tun3s can't unset it, so do that in your shell."
	}
	text := "The AI settings (model " + f.cfg.Model + ") are removed from config.yaml. " + key + " Notes already saved in workspaces stay."
	y := in.y
	for _, l := range wrap(text, in.w) {
		putStr(screen, in.x, y, in.w, l, fgbg(colText, colPopupBG), tview.AlignLeft)
		y++
	}
	y++
	putStr(screen, in.x, y, in.w, "y turn off and delete · Esc keep them on", fgbg(colAccent, colPopupBG).Bold(true), tview.AlignLeft)
}
