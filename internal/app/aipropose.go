package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
	"github.com/mmuhlariholdings/tun3s/internal/core/finding"
	"github.com/mmuhlariholdings/tun3s/internal/core/guard"
)

// ErrBadAnswer is an AI answer that isn't in the format asked.
var ErrBadAnswer = errors.New("the answer isn't in the format asked for")

// aiProposeSystem is the system prompt for proposed edits (ADR-0024 §2).
const aiProposeSystem = `You help people fix problems a datalog from their own car shows, in tun3s, a calibration editor for TunerPro definitions. You get a summary of one log (its channels, each full-throttle pull, the problems tun3s's offline checks found and the samples around them) and the parameters you may change: for each, the cells near the problems with their current values, the direction the fix may move them, and how far one step may go.

Propose one conservative step toward clearing the findings: the smallest change that addresses each, only in the parameters and cells listed, only in the direction given, within the limits given. Fewer changes are better than many. Propose nothing for a finding the tune can't fix (hardware, fuel, conditions, logging) and say so in the notes. tun3s checks every proposal against the same limits and drops any that breaks one, and the person reviews each cell before anything changes, so stay inside them.

Rows and columns are the numbers shown in the tables (from 1). Give each value in the parameter's unit. In each reason, say which finding the change answers and why this much. In the notes, say what to check or log next, and what this log can't tell. Never call a change safe: tun3s doesn't judge that, and neither can you without seeing the engine.`

// proposeSchema is the structured-output schema for proposed edits.
const proposeSchema = `{"type":"object","properties":{"proposals":{"type":"array","items":{"type":"object","properties":{"parameter":{"type":"string","description":"the parameter's title, exactly as listed"},"cells":{"type":"array","items":{"type":"object","properties":{"row":{"type":"integer"},"col":{"type":"integer"},"value":{"type":"number"}},"required":["row","col","value"],"additionalProperties":false}},"reason":{"type":"string"},"findings":{"type":"array","items":{"type":"string"}}},"required":["parameter","cells","reason","findings"],"additionalProperties":false}},"notes":{"type":"string"}},"required":["proposals","notes"],"additionalProperties":false}`

// Limits that keep a proposal request readable.
const (
	maxCandidates = 8
	maxGridSide   = 12
)

// aiCandidates are the parameters a model may propose for: every table in
// a family a finding points to whose axes map to the log, with the cells
// near every finding that touches it. Never-touched families are left out.
func (w *Workspace) aiCandidates(s *Session, l *Log, r finding.Result) []candidate {
	var out []candidate
	idx := map[def.ID]int{}
	for _, fd := range r.Findings {
		for _, c := range w.candidates(s, l, fd, nil) {
			id := c.p.Base().ID
			if i, ok := idx[id]; ok {
				o := &out[i]
				for r := range o.hits {
					for k := range o.hits[r] {
						o.hits[r][k] += c.hits[r][k]
					}
				}
				o.ctx.Allowed = near(o.hits)
				o.findIDs = appendNew(o.findIDs, c.findIDs...)
				continue
			}
			if len(out) == maxCandidates {
				continue
			}
			idx[id] = len(out)
			out = append(out, c)
		}
	}
	return out
}

// PromptProposals asks a model for one step of proposed edits from a log.
// Like Troubleshoot this log, it sends a summary, never the whole log or
// the ROM, plus, for each parameter it may change, the cells near the
// findings with their values, the direction rule and the limits.
func (w *Workspace) PromptProposals(s *Session, l *Log) (AIRequest, error) {
	if s.Image == nil {
		return AIRequest{}, ErrNoImage
	}
	r := Findings(l)
	if len(r.Findings) == 0 {
		return AIRequest{}, ErrNoFindings
	}
	cands := w.aiCandidates(s, l, r)
	if len(cands) == 0 {
		return AIRequest{}, fmt.Errorf("%w: no table in the families the findings point to has axes that map to the log", ErrNoCandidates)
	}
	var b strings.Builder
	logSummary(&b, l, r, s, w.Config.Vehicle)
	lim := w.limits()
	b.WriteString("\nParameters you may change, and only these. Values are the ROM's now; cells marked · can't be changed in this step.\n")
	for _, c := range cands {
		writeCandidate(&b, c, lim)
	}
	b.WriteString("\nPropose one conservative step that addresses the findings, within the rules and limits above, as JSON.")
	return AIRequest{Title: "Propose fixes for this log", System: aiProposeSystem, Prompt: b.String(), Schema: proposeSchema}, nil
}

// writeCandidate lists one parameter: its rule, limits and the cells near
// the findings.
func writeCandidate(b *strings.Builder, c candidate, lim guard.Limits) {
	p := c.p.Base()
	fmt.Fprintf(b, "\n### %s (%s%s)\n", oneLine(p.Title), c.family, unitIn(p.Unit))
	if c.ctx.Because != "" {
		fmt.Fprintf(b, "Rule: %s (values may only go %s).\n", c.ctx.Because, map[guard.Direction]string{guard.Down: "down", guard.Up: "up"}[c.ctx.Direction])
	}
	fmt.Fprintf(b, "Limits: %s", lim.Describe(c.family, p.Unit))
	if !math.IsInf(c.ctx.Lo, 0) && !math.IsInf(c.ctx.Hi, 0) {
		fmt.Fprintf(b, "; the definition allows %s to %s", fnum(c.ctx.Lo, 3), fnum(c.ctx.Hi, 3))
	}
	b.WriteString(".\n")
	if len(c.findIDs) > 0 {
		fmt.Fprintf(b, "Findings here: %s.\n", strings.Join(c.findIDs, "; "))
	}
	r0, r1, c0, c1 := box(c)
	t, _ := c.p.(*def.Table)
	xs, ys := c.xs, c.ys
	label := func(list []string, i int) string {
		if i < len(list) {
			return list[i]
		}
		return ""
	}
	fmt.Fprintf(b, "Cells (rows are %s, columns %s):\n", axisWord(t, true), axisWord(t, false))
	b.WriteString("row\\col")
	for j := c0; j <= c1; j++ {
		fmt.Fprintf(b, "\t%d (%s)", j+1, label(xs, j))
	}
	b.WriteString("\n")
	dec := max(0, p.Decimals)
	for i := r0; i <= r1; i++ {
		fmt.Fprintf(b, "%d (%s)", i+1, label(ys, i))
		for j := c0; j <= c1; j++ {
			if !c.ctx.Allowed(i, j) {
				b.WriteString("\t·")
				continue
			}
			v := fnum(c.cur[i][j], dec+1)
			if !sameValue(c.cur[i][j], c.stock[i][j]) {
				v += " (stock " + fnum(c.stock[i][j], dec+1) + ")"
			}
			b.WriteString("\t" + v)
		}
		b.WriteString("\n")
	}
}

// box is the rows and columns around the allowed cells, at most
// maxGridSide each, centred on where the findings hit most.
func box(c candidate) (r0, r1, c0, c1 int) {
	r0, c0, r1, c1 = math.MaxInt, math.MaxInt, -1, -1
	for i := range c.cur {
		for j := range c.cur[i] {
			if c.ctx.Allowed(i, j) {
				r0, r1, c0, c1 = min(r0, i), max(r1, i), min(c0, j), max(c1, j)
			}
		}
	}
	if r1-r0+1 > maxGridSide {
		r1 = r0 + maxGridSide - 1
	}
	if c1-c0+1 > maxGridSide {
		c1 = c0 + maxGridSide - 1
	}
	return r0, r1, c0, c1
}

func axisWord(t *def.Table, rows bool) string {
	if t == nil {
		return "-"
	}
	u := t.X.Unit
	if rows {
		u = t.Y.Unit
	}
	if u == "" {
		return "unlabelled"
	}
	return u
}

// aiAnswer is the structured answer.
type aiAnswer struct {
	Proposals []struct {
		Parameter string `json:"parameter"`
		Cells     []struct {
			Row   int     `json:"row"`
			Col   int     `json:"col"`
			Value float64 `json:"value"`
		} `json:"cells"`
		Reason   string   `json:"reason"`
		Findings []string `json:"findings"`
	} `json:"proposals"`
	Notes string `json:"notes"`
}

// parseAnswer reads the structured answer strictly: unknown fields are an
// error. A fenced code block around it, as chat apps write, is accepted.
func parseAnswer(text string) (aiAnswer, error) {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```") {
		text = strings.TrimPrefix(text, "```json")
		text = strings.TrimPrefix(text, "```")
		text = strings.TrimSuffix(strings.TrimSpace(text), "```")
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(text)))
	dec.DisallowUnknownFields()
	var a aiAnswer
	if err := dec.Decode(&a); err != nil {
		return aiAnswer{}, fmt.Errorf("%w: %w", ErrBadAnswer, err)
	}
	if dec.More() {
		return aiAnswer{}, fmt.Errorf("%w: text after the JSON", ErrBadAnswer)
	}
	return a, nil
}

// SaveAIProposals checks a model's answer to PromptProposals and saves the
// set with the exchange. Every proposal goes through the guardrails; one
// for a parameter that wasn't offered, or that breaks any of them, is
// dropped with the reason. An answer that isn't in the format asked is an
// error, and nothing is saved.
func (w *Workspace) SaveAIProposals(s *Session, l *Log, req AIRequest, ans AIAnswer) (*ProposalSet, error) {
	a, err := parseAnswer(ans.Text)
	if err != nil {
		return nil, err
	}
	r := Findings(l)
	set := w.newSet(SourceAI, l, r)
	lim := w.limits()
	if err := w.saveAI(s, r, w.aiCandidates(s, l, r), lim, set, req, ans, a); err != nil {
		return nil, err
	}
	return set, nil
}

// saveAI checks a parsed answer against the parameters offered and the
// guardrails, and saves the set with the exchange.
func (w *Workspace) saveAI(s *Session, r finding.Result, cands []candidate, lim guard.Limits, set *ProposalSet, req AIRequest, ans AIAnswer, a aiAnswer) error {
	byTitle := map[string]candidate{}
	for _, c := range cands {
		byTitle[strings.ToLower(strings.TrimSpace(c.p.Base().Title))] = c
	}
	set.Model, set.Notes, set.Prompt, set.Answer = ans.Model, strings.TrimSpace(a.Notes), req.Prompt, ans.Text
	known := map[string]bool{}
	for _, fd := range r.Findings {
		known[fd.Title] = true
	}
	var props []built
	for _, pr := range a.Proposals {
		c, ok := byTitle[strings.ToLower(strings.TrimSpace(pr.Parameter))]
		if !ok {
			why := "it wasn't one of the parameters offered"
			if p, err := s.Find(pr.Parameter); err == nil && guard.Never(p.Base().Title, explain.Explain(s.Def, p).Family) {
				why = "proposals may never touch limiters, knock control, component protection and emissions systems"
			}
			set.Dropped = append(set.Dropped, Dropped{Param: oneLine(pr.Parameter), Why: why})
			continue
		}
		var cells []guard.Cell
		bad := ""
		for _, x := range pr.Cells {
			i, j := x.Row-1, x.Col-1
			if i < 0 || i >= len(c.cur) || j < 0 || j >= len(c.cur[i]) {
				bad = fmt.Sprintf("cell row %d, column %d is outside the table", x.Row, x.Col)
				break
			}
			cells = append(cells, guard.Cell{Row: i, Col: j, Current: c.cur[i][j], Stock: c.stock[i][j], New: x.Value})
		}
		if bad != "" {
			set.Dropped = append(set.Dropped, Dropped{Param: c.p.Base().Title, Why: bad})
			continue
		}
		cc := c
		cc.findIDs = nil
		for _, f := range pr.Findings {
			if known[f] {
				cc.findIDs = appendNew(cc.findIDs, f)
			}
		}
		if len(cc.findIDs) == 0 {
			cc.findIDs = c.findIDs
		}
		props = append(props, built{cc, cells, strings.TrimSpace(pr.Reason)})
	}
	w.check(set, props, lim)
	return w.saveSet(set, "proposals: "+set.ID+" from "+set.SourceText())
}
