package workbench

import (
	"strings"

	"github.com/sahilm/fuzzy"
)

// query is a parsed `/` filter (KEYMAP.md, "Filter prefixes"):
// c:<category> u:<unit> k:<kind> m: (modified only) h: (has log hits only)
// !<term> (negate), and free
// text matched fuzzily against the name.
type query struct {
	category, unit, kind string
	modified, hits       bool
	not                  []string
	text                 string
}

func parseQuery(s string) query {
	var q query
	var free []string
	for _, tok := range strings.Fields(s) {
		lower := strings.ToLower(tok)
		switch {
		case strings.HasPrefix(lower, "c:"):
			q.category = lower[2:]
		case strings.HasPrefix(lower, "u:"):
			q.unit = lower[2:]
		case strings.HasPrefix(lower, "k:"):
			q.kind = lower[2:]
		case lower == "m:":
			q.modified = true
		case lower == "h:":
			q.hits = true
		case strings.HasPrefix(lower, "!") && len(lower) > 1:
			q.not = append(q.not, lower[1:])
		default:
			free = append(free, tok)
		}
	}
	q.text = strings.Join(free, " ")
	return q
}

func (q query) keep(p *Param, hits func(*Param) bool) bool {
	if q.category != "" && !strings.HasPrefix(strings.ToLower(p.Category), q.category) {
		return false
	}
	if q.unit != "" && !strings.EqualFold(p.Unit, q.unit) {
		return false
	}
	if q.kind != "" && !strings.HasPrefix(p.Kind.String(), q.kind) {
		return false
	}
	if q.modified && !p.Modified() {
		return false
	}
	if q.hits && (hits == nil || !hits(p)) {
		return false
	}
	for _, n := range q.not {
		if strings.Contains(strings.ToLower(p.Name), n) {
			return false
		}
	}
	return true
}

type paramNames []*Param

func (p paramNames) String(i int) string { return p[i].Name }
func (p paramNames) Len() int            { return len(p) }

// apply filters params, keeping their order unless free text is given, in
// which case the best fuzzy matches come first. hits answers h:.
func (q query) apply(params []*Param, hits func(*Param) bool) []*Param {
	var kept []*Param
	for _, p := range params {
		if q.keep(p, hits) {
			kept = append(kept, p)
		}
	}
	if q.text == "" {
		return kept
	}
	matches := fuzzy.FindFrom(q.text, paramNames(kept))
	out := make([]*Param, 0, len(matches))
	for _, m := range matches {
		out = append(out, kept[m.Index])
	}
	return out
}
