package workbench

import (
	"context"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

// aiSetup is the Configure AI form (Space l s): on or off, the model, and a
// key, which is masked as it is typed and saved to a file only the user
// can read, never to config.yaml.
type aiSetup struct {
	cfg    app.AIConfig
	keySrc string // where the current key comes from; "" for none
	key    string // a new key being typed; "" keeps the current one
	field  int
	msg    string
	bad    bool // msg is an error
	gen    int  // the connection test in flight
}

const (
	asEnabled = iota
	asModel
	asKey
	asSave
	asTest
	asFields
)

func (s *Shell) openAISetup() {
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
	s.ais = &aiSetup{cfg: cfg, keySrc: src}
	s.input = inputAI
}

func (s *Shell) aiSetupKey(ev *tcell.EventKey) {
	f := s.ais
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
		case asEnabled:
			f.cfg.Enabled = !f.cfg.Enabled
		case asModel, asKey:
			f.field++
		case asSave:
			if s.saveAISetup() {
				s.ais, s.input = nil, inputNone
				s.toastInfo("AI settings saved.")
			}
		case asTest:
			if s.saveAISetup() {
				s.testAI()
			}
		}
	case tcell.KeyRune:
		r := ev.Rune()
		switch f.field {
		case asEnabled:
			if r == ' ' {
				f.cfg.Enabled = !f.cfg.Enabled
			}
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
	r := s.dialog(screen, area, "AI explanations", 16)
	in := rect{r.x + 2, r.y + 1, r.w - 4, r.h - 2}
	y := in.y
	for _, l := range wrap("Off until you turn them on. tun3s connects only when you ask, shows the exact text first, and never sends the ROM, file paths or revisions.", in.w) {
		putStr(screen, in.x, y, in.w, l, fgbg(colDim, colPopupBG), tview.AlignLeft)
		y++
	}
	y++
	on := "off · Enter turns them on"
	if f.cfg.Enabled {
		on = "on · Enter turns them off"
	}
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
	rows := [][2]string{{"Explanations", on}, {"Model", model}, {"Key", key}}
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
	x := in.x
	for i, b := range []string{" Save ", " Test connection "} {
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
