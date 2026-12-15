package workbench

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/diff"
	"github.com/mmuhlariholdings/tun3s/internal/tui/markdown"
)

// AI explanations in the workbench (ADR-0018, SPEC M9). Every request opens
// the AI tab on a preview of the exact text first; Enter sends it, y copies
// it for any chat app. With AI off, copying is all there is.

type aiState int

const (
	aiPreview aiState = iota
	aiAsking
	aiAnswer
	aiFailed
)

// aiView is the AI tab: one request, its preview, then its answer.
type aiView struct {
	req   app.AIRequest
	state aiState
	ans   app.AIAnswer
	err   string
	note  string // the workspace note the answer was saved as

	model  string // the configured model
	offWhy string // why the request can't be sent; "" when it can

	lines  []markdown.Line
	width  int
	scroll int
	page   int

	// propose is the log of a proposal request: its answer is filed as
	// proposals and opened for review (proposals.go).
	propose *app.Log
	// programme files the answer as the running programme's step.
	programme bool

	cancel context.CancelFunc
	gen    int // the request in flight; older answers are dropped
}

// openAI opens the AI tab on a request, replacing any earlier one.
func (s *Shell) openAI(req app.AIRequest) {
	v := &aiView{req: req}
	cfg, src, err := s.st.AI.Settings()
	v.model = cfg.Model
	switch {
	case errors.Is(err, app.ErrNoAI):
		v.offWhy = "AI explanations aren't available here."
	case err != nil:
		v.offWhy = err.Error()
	case !cfg.Enabled:
		v.offWhy = "AI explanations are off. Space a e turns them on."
	case src == "":
		v.offWhy = "There is no API key. Space a k adds one."
	}
	s.focus = focusMain
	for i, t := range s.tabs {
		if t.ai != nil {
			t.ai.stop()
			t.ai = v
			t.p.Name = aiTabName(req)
			s.active = i
			return
		}
	}
	s.tabs = append(s.tabs, &tab{p: &Param{Name: aiTabName(req), Category: "Learn", Kind: kindLearn}, ai: v})
	s.active = len(s.tabs) - 1
}

func aiTabName(req app.AIRequest) string {
	name := "AI: " + req.Title
	if r := []rune(name); len(r) > 32 {
		name = string(r[:31]) + "…"
	}
	return name
}

func (v *aiView) stop() {
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
}

// aiSession is the session prompts are built from, or nil with a toast.
func (s *Shell) aiSession() *app.Session {
	if s.be == nil || s.be.s == nil {
		s.toastWarn("AI explanations need a definition and a ROM: Ctrl+O opens them.")
		return nil
	}
	return s.be.s
}

func (s *Shell) aiVehicle() string {
	if s.be != nil && s.be.ws != nil {
		return s.be.ws.Config.Vehicle
	}
	return ""
}

// aiParam is the definition parameter of the selected or open parameter.
func (s *Shell) aiParam(sess *app.Session) def.Parameter {
	p := s.target()
	if p == nil || p.ID == "" || p.Kind > KindFlag {
		s.toastInfo("Select a parameter first.")
		return nil
	}
	dp := sess.Def.Lookup(def.ID(p.ID))
	if dp == nil {
		s.toastInfo("Select a parameter first.")
	}
	return dp
}

// explainChangeAI is AI → Explain this change.
func (s *Shell) explainChangeAI() {
	sess := s.aiSession()
	if sess == nil {
		return
	}
	p := s.aiParam(sess)
	if p == nil {
		return
	}
	req, err := app.PromptChange(sess, s.aiVehicle(), p)
	if err != nil {
		s.toastWarn("Can't read it: " + err.Error())
		return
	}
	s.openAI(req)
}

// whatIsThisAI is AI → What is this parameter?
func (s *Shell) whatIsThisAI() {
	sess := s.aiSession()
	if sess == nil {
		return
	}
	if p := s.aiParam(sess); p != nil {
		req, err := app.PromptWhat(sess, s.aiVehicle(), p)
		if err != nil {
			s.toastWarn("Can't read it: " + err.Error())
			return
		}
		s.openAI(req)
	}
}

// explainChangesAI is AI → Explain all changes: the open diff tab's
// changes, or else the ROM against stock.
func (s *Shell) explainChangesAI() {
	sess := s.aiSession()
	if sess == nil {
		return
	}
	var ch diff.Result
	what := "this ROM against stock"
	if t := s.activeTab(); t != nil && t.df != nil {
		ch, what = t.df.res, t.df.labelA+" → "+t.df.labelB
	} else {
		var err error
		if ch, err = diff.Images(sess.Def, sess.Baseline().Bytes(), sess.Image.Bytes()); err != nil {
			s.toastWarn("Can't compare: " + err.Error())
			return
		}
	}
	if ch.Empty() {
		s.toastInfo("Nothing has changed from stock yet.")
		return
	}
	s.openAI(app.PromptChanges(sess, s.aiVehicle(), what, ch))
}

// sendAI sends the tab's request. The answer arrives through s.post when
// the workbench runs in a terminal; tests have no post and wait for it.
func (s *Shell) sendAI(v *aiView) {
	if v.offWhy != "" {
		s.toastWarn(v.offWhy)
		return
	}
	ex, cfg, err := s.st.AI.Explainer()
	if err != nil {
		v.state, v.err = aiFailed, err.Error()
		v.lines = nil
		return
	}
	v.stop()
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel, v.state, v.model, v.err, v.note = cancel, aiAsking, cfg.Model, "", ""
	v.gen++
	gen, req := v.gen, v.req
	v.lines = nil
	done := func(ans app.AIAnswer, err error) {
		if v.gen != gen || v.state != aiAsking {
			return // cancelled or replaced
		}
		v.cancel = nil
		cancel()
		switch {
		case err != nil:
			v.state, v.err = aiFailed, err.Error()
		case v.propose != nil:
			v.state, v.ans = aiAnswer, ans
			if err := s.saveAIProposals(v); err != nil {
				v.state, v.err = aiFailed, err.Error()
			}
		default:
			v.state, v.ans = aiAnswer, ans
		}
		v.lines, v.scroll = nil, 0
	}
	if s.post == nil {
		done(ex.Explain(ctx, req))
		return
	}
	post := s.post
	go func() {
		ans, err := ex.Explain(ctx, req)
		post(func() { done(ans, err) })
	}()
}

func (s *Shell) aiKey(v *aiView, ev *tcell.EventKey) bool {
	r := rune(0)
	if ev.Key() == tcell.KeyRune {
		r = ev.Rune()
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
	case ev.Key() == tcell.KeyHome || r == 'g':
		v.scroll = 0
	case ev.Key() == tcell.KeyEnd || r == 'G':
		v.scroll = len(v.lines)
	case ev.Key() == tcell.KeyEnter && (v.state == aiPreview || v.state == aiFailed):
		s.sendAI(v)
	case r == 'y':
		s.copyText(v.copyText())
		if v.state == aiAnswer {
			s.toastInfo("Copied the answer.")
		} else {
			s.toastInfo("Copied the prompt: paste it into any chat app.")
		}
	case r == 'p' && v.state != aiPreview && v.state != aiAsking:
		v.state, v.lines, v.scroll = aiPreview, nil, 0
	case r == 's' && v.state == aiAnswer:
		s.saveAINote(v)
	default:
		return false
	}
	v.scroll = clamp(v.scroll, 0, max(0, len(v.lines)))
	return true
}

// escapeAI cancels a request in flight. It reports whether it did.
func (v *aiView) escape() bool {
	if v.state != aiAsking {
		return false
	}
	v.stop()
	v.state, v.lines = aiPreview, nil
	return true
}

func (v *aiView) copyText() string {
	if v.state == aiAnswer {
		return v.ans.Label() + "\n\n" + v.ans.Text
	}
	return v.req.Clipboard()
}

func (s *Shell) saveAINote(v *aiView) {
	if s.be == nil || s.be.ws == nil {
		s.toastInfo("Notes are kept in workspaces: y copies the answer instead.")
		return
	}
	rel, err := s.be.ws.SaveNote(v.req.Title, v.ans)
	if err != nil {
		s.toastWarn("Can't save the note: " + err.Error())
		return
	}
	v.note = rel
	s.toastInfo("Saved as " + rel + " in the workspace.")
}

// copyText puts text on the system clipboard through the terminal.
func (s *Shell) copyText(text string) {
	if s.screen != nil {
		s.screen.SetClipboard([]byte(text))
	}
	s.copied = text
}

// layout renders the tab's text for width w.
func (v *aiView) layout(w int) {
	if w <= 0 {
		w = 96
	}
	if v.lines != nil && v.width == w {
		return
	}
	v.width = w
	var out []markdown.Line
	plain := func(text string, k markdown.Kind) {
		for _, para := range strings.Split(text, "\n") {
			if para == "" {
				out = append(out, markdown.Line{})
				continue
			}
			for _, l := range wrap(strings.ReplaceAll(para, "\t", "  "), w) {
				out = append(out, markdown.Line{{Text: l, Kind: k}})
			}
		}
	}
	switch v.state {
	case aiAnswer:
		plain(v.ans.Label(), markdown.Dim)
		out = append(out, markdown.Line{})
		out = append(out, markdown.Render(v.ans.Text, w)...)
	case aiFailed:
		plain("The request failed: "+v.err, markdown.Strong)
		out = append(out, markdown.Line{})
		plain("Enter tries again; p shows what was sent.", markdown.Dim)
	default:
		plain(v.req.Preview(), markdown.Text)
	}
	v.lines = out
	if v.page <= 0 {
		v.page = 20
	}
}

func (s *Shell) drawAI(screen tcell.Screen, r rect, v *aiView) {
	if r.w < 20 || r.h < 4 {
		return
	}
	w := min(r.w, 96)
	putStr(screen, r.x, r.y, r.w, v.req.Title, fg(colText).Bold(true), tview.AlignLeft)
	var status string
	col := colDim
	switch v.state {
	case aiPreview:
		if v.offWhy != "" {
			status, col = v.offWhy+" y copies this text for any chat app.", colAccent
		} else {
			status = fmt.Sprintf("This exact text goes to %s. Enter sends it, y copies it.", v.model)
		}
	case aiAsking:
		status, col = fmt.Sprintf("Asking %s… Esc cancels.", v.model), colInfo
	case aiAnswer:
		status = "s saves it as a workspace note · y copies it · p shows what was sent"
		if v.note != "" {
			status = "Saved as " + v.note + " · y copies it · p shows what was sent"
		}
	case aiFailed:
		status, col = "Not answered.", colError
	}
	top := r.y + 3
	h := max(0, r.y+r.h-top)
	if v.state == aiAsking {
		putStr(screen, r.x, r.y+1, r.w, status, fg(col), tview.AlignLeft)
		return
	}
	v.layout(w)
	v.page = h
	v.scroll = clamp(v.scroll, 0, max(0, len(v.lines)-h))
	more := ""
	if len(v.lines) > h {
		more = fmt.Sprintf(" %d%% ", (v.scroll+h)*100/len(v.lines))
		putStr(screen, r.x+r.w-textWidth(more), r.y+1, textWidth(more), more, fg(colDim), tview.AlignRight)
	}
	for i, l := range wrap(status, r.w-textWidth(more)) {
		if i > 0 { // a long status takes the blank row too
			top++
			h--
		}
		if i < 2 {
			putStr(screen, r.x, r.y+1+i, r.w-textWidth(more), l, fg(col), tview.AlignLeft)
		}
	}
	for i := 0; i < h && v.scroll+i < len(v.lines); i++ {
		x := r.x
		for _, sp := range v.lines[v.scroll+i] {
			x = text(screen, x, top+i, sp.Text, spanStyle(sp.Kind))
		}
	}
}

func (s *Shell) aiHints(v *aiView) [][2]string {
	switch v.state {
	case aiPreview:
		if v.offWhy != "" {
			return [][2]string{{"y", "copy prompt"}, {"j k", "scroll"}, {"x", "close"}}
		}
		return [][2]string{{"Enter", "send"}, {"y", "copy prompt"}, {"j k", "scroll"}, {"x", "close"}}
	case aiAsking:
		return [][2]string{{"Esc", "cancel"}, {"x", "close"}}
	case aiAnswer:
		return [][2]string{{"j k", "scroll"}, {"s", "save note"}, {"y", "copy"}, {"p", "prompt"}, {"x", "close"}}
	}
	return [][2]string{{"Enter", "retry"}, {"p", "prompt"}, {"x", "close"}}
}

func inspectAI(pn *pen, v *aiView) {
	pn.heading("AI explanation")
	pn.wrapped("Only the text shown is sent: parameter names, descriptions, units, axes and values. Never the ROM, file paths or revision history.", fg(colDim))
	pn.gap()
	pn.wrapped("Answers are AI-generated and can be wrong. tun3s doesn't judge whether a tune is safe.", fg(colDim))
}
