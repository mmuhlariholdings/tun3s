package workbench

import (
	"github.com/mmuhlariholdings/tun3s/docs"
	"github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
)

// explanation is the offline explainer's answer for p (SPEC M8): computed
// from the definition when the parameter came from one (FromSession), or
// from the parameter's own name, category and units otherwise. Logs and
// help pages have none.
func (p *Param) explanation() *explain.Explanation {
	if p.Explain != nil || p.Kind > KindFlag {
		return p.Explain
	}
	c := definition.Common{Title: p.Name, Description: p.Desc, Categories: []string{p.Category}, Unit: p.Unit}
	var dp definition.Parameter
	switch p.Kind {
	case KindTable:
		dp = &definition.Table{
			Common: c,
			X:      definition.Axis{Count: p.Cols(), Unit: p.X.Unit},
			Y:      definition.Axis{Count: p.Rows(), Unit: p.Y.Unit},
			Data:   definition.Grid{Addr: int64(p.Addr), Rows: p.Rows(), Cols: p.Cols()},
		}
	default:
		dp = &definition.Scalar{Common: c, Addr: int64(p.Addr)}
	}
	e := explain.Explain(nil, dp)
	p.Explain = &e
	return p.Explain
}

// articleTitle is the title of a help-centre article, or "".
func articleTitle(id string) string {
	for _, a := range docs.Articles() {
		if a.ID == id {
			return a.Title
		}
	}
	return ""
}

// explainTarget opens the help-centre article for the selected or open
// parameter.
func (s *Shell) explainTarget() {
	p := s.target()
	if p == nil || p.explanation() == nil {
		s.toastInfo("Select a parameter to read about it.")
		return
	}
	id := p.explanation().Article
	s.openLearn()
	lc := s.tabs[s.active].lc
	for i, a := range lc.articles {
		if a.ID == id {
			lc.openArticle(i)
		}
	}
}

// inspectExplain is the inspector's "What is this?" section.
func inspectExplain(pn *pen, p *Param) {
	e := p.explanation()
	if e == nil {
		return
	}
	pn.heading("What is this?")
	if e.Custom {
		pn.line("⚠ Custom or template entry", fg(colAccent).Bold(true))
		for _, r := range e.CustomReasons {
			pn.wrapped("· "+r, fg(colDim))
		}
	}
	fam := string(e.Family)
	if fam == "" {
		fam = "unknown"
	}
	if e.Guess {
		fam += " (a guess)"
	}
	pn.kv("Family", fam, fg(colText))
	if e.Family != explain.Unknown && e.Guess && len(e.Reasons) > 0 {
		pn.wrapped("Because "+join(e.Reasons)+".", fg(colDim))
	}
	pn.wrapped(e.Summary, fg(colDim))
	if t := articleTitle(e.Article); t != "" {
		pn.wrapped("Read: "+t+" (Space l a)", fg(colInfo))
	}
	pn.gap()
}

func join(xs []string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	out := ""
	for i, x := range xs {
		switch {
		case i == 0:
			out = x
		case i == len(xs)-1:
			out += " and " + x
		default:
			out += ", " + x
		}
	}
	return out
}
