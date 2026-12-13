// Package markdown renders the subset of Markdown the help centre uses
// into styled, wrapped lines for a terminal: headings, paragraphs, lists,
// quotes, code blocks, tables, **strong**, `code` and links (shown as
// their text). One rune is one cell, as in the rest of the UI.
package markdown

import (
	"regexp"
	"strings"
)

// Kind is how a span is drawn.
type Kind int

const (
	Text Kind = iota
	Strong
	Code
	Heading    // # and ##
	Subheading // ### and below
	Quote
	Dim  // code blocks
	Emph // *emphasis*
)

// Span is a run of text in one style.
type Span struct {
	Text string
	Kind Kind
}

// Line is one rendered line.
type Line []Span

var (
	listRE  = regexp.MustCompile(`^(\s*)([-*]|\d+\.)\s+(.*)$`)
	linkRE  = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	ruleRE  = regexp.MustCompile(`^\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?$`)
	blankRE = regexp.MustCompile(`^\s*$`)
)

// Render lays md out in lines at most width runes wide.
func Render(md string, width int) []Line {
	width = max(width, 8)
	src := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var out []Line
	gap := func() {
		if len(out) > 0 && len(out[len(out)-1]) > 0 {
			out = append(out, Line{})
		}
	}
	for i := 0; i < len(src); {
		l := src[i]
		switch {
		case blankRE.MatchString(l):
			i++
		case strings.HasPrefix(l, "```"):
			gap()
			for i++; i < len(src) && !strings.HasPrefix(src[i], "```"); i++ {
				out = append(out, Line{{"  " + src[i], Dim}})
			}
			i++
		case strings.HasPrefix(l, "#"):
			gap()
			level := len(l) - len(strings.TrimLeft(l, "#"))
			k := Heading
			if level >= 3 {
				k = Subheading
			}
			out = append(out, wrapSpans([]Span{{strings.TrimSpace(strings.TrimLeft(l, "#")), k}}, width)...)
			i++
		case strings.HasPrefix(strings.TrimSpace(l), "|"):
			gap()
			var rows [][]string
			for ; i < len(src) && strings.HasPrefix(strings.TrimSpace(src[i]), "|"); i++ {
				if ruleRE.MatchString(strings.TrimSpace(src[i])) {
					continue
				}
				rows = append(rows, cells(src[i]))
			}
			out = append(out, table(rows, width)...)
		case strings.HasPrefix(l, ">"):
			gap()
			var para []string
			for ; i < len(src) && strings.HasPrefix(src[i], ">"); i++ {
				para = append(para, strings.TrimSpace(strings.TrimPrefix(src[i], ">")))
			}
			for _, w := range wrapSpans(inline(strings.Join(para, " ")), width-2) {
				out = append(out, append(Line{{"│ ", Quote}}, w...))
			}
		case listRE.MatchString(l):
			gap()
			for i < len(src) && listRE.MatchString(src[i]) {
				m := listRE.FindStringSubmatch(src[i])
				item := []string{m[3]}
				for i++; i < len(src) && !blankRE.MatchString(src[i]) && !listRE.MatchString(src[i]) && strings.HasPrefix(src[i], " "); i++ {
					item = append(item, strings.TrimSpace(src[i]))
				}
				bullet := "• "
				if m[2] != "-" && m[2] != "*" {
					bullet = m[2] + " "
				}
				indent := strings.Repeat(" ", len([]rune(bullet)))
				for j, w := range wrapSpans(inline(strings.Join(item, " ")), width-len(indent)) {
					lead := indent
					if j == 0 {
						lead = bullet
					}
					out = append(out, append(Line{{lead, Text}}, w...))
				}
			}
		default:
			gap()
			var para []string
			for ; i < len(src) && !blankRE.MatchString(src[i]) && !blockStart(src[i]); i++ {
				para = append(para, strings.TrimSpace(src[i]))
			}
			out = append(out, wrapSpans(inline(strings.Join(para, " ")), width)...)
		}
	}
	return out
}

func blockStart(l string) bool {
	return strings.HasPrefix(l, "#") || strings.HasPrefix(l, "```") || strings.HasPrefix(l, ">") ||
		strings.HasPrefix(strings.TrimSpace(l), "|") || listRE.MatchString(l)
}

// inline splits text into spans for **strong** and `code`, and keeps
// only the text of links.
func inline(s string) []Span {
	s = linkRE.ReplaceAllString(s, "$1")
	var out []Span
	k, cur := Text, ""
	flush := func() {
		if cur != "" {
			out = append(out, Span{cur, k})
			cur = ""
		}
	}
	for i := 0; i < len(s); i++ {
		switch {
		case k != Code && strings.HasPrefix(s[i:], "**"):
			flush()
			if k == Strong {
				k = Text
			} else {
				k = Strong
			}
			i++
		case k != Code && k != Strong && s[i] == '*' && emphasis(s, i, k == Emph):
			flush()
			if k == Emph {
				k = Text
			} else {
				k = Emph
			}
		case s[i] == '`':
			flush()
			if k == Code {
				k = Text
			} else {
				k = Code
			}
		default:
			cur += string(s[i])
		}
	}
	flush()
	return out
}

// emphasis reports whether the * at i opens (or, closing, ends) emphasis:
// an opening * is followed by a non-space and has a closing * later, so
// "2 * 3" stays as it is.
func emphasis(s string, i int, closing bool) bool {
	if closing {
		return i > 0 && s[i-1] != ' '
	}
	return i+1 < len(s) && s[i+1] != ' ' && strings.Contains(s[i+1:], "*")
}

// wrapSpans breaks spans into lines of at most width runes, at spaces;
// a word longer than a line is cut.
func wrapSpans(spans []Span, width int) []Line {
	type word struct {
		parts []Span
		n     int
	}
	var words []word
	cur := word{}
	push := func() {
		if cur.n > 0 {
			words = append(words, cur)
		}
		cur = word{}
	}
	for _, sp := range spans {
		for j, piece := range strings.Split(sp.Text, " ") {
			if j > 0 {
				push()
			}
			if piece != "" {
				cur.parts = append(cur.parts, Span{piece, sp.Kind})
				cur.n += len([]rune(piece))
			}
		}
	}
	push()
	var out []Line
	var line Line
	n := 0
	emit := func() {
		out = append(out, merge(line))
		line, n = nil, 0
	}
	for _, w := range words {
		for w.n > width { // cut a word too long for any line
			if n > 0 {
				emit()
			}
			head, rest, hn := cut(w.parts, width)
			out = append(out, merge(head))
			w = word{rest, w.n - hn}
		}
		if n > 0 && n+1+w.n > width {
			emit()
		}
		if n > 0 {
			line = append(line, Span{" ", line[len(line)-1].Kind})
			n++
		}
		line = append(line, w.parts...)
		n += w.n
	}
	if n > 0 {
		emit()
	}
	return out
}

func cut(parts []Span, width int) (head, rest []Span, n int) {
	for _, p := range parts {
		r := []rune(p.Text)
		switch {
		case n >= width:
			rest = append(rest, p)
		case n+len(r) <= width:
			head = append(head, p)
			n += len(r)
		default:
			k := width - n
			head = append(head, Span{string(r[:k]), p.Kind})
			rest = append(rest, Span{string(r[k:]), p.Kind})
			n = width
		}
	}
	return head, rest, n
}

// merge joins neighbouring spans of one kind.
func merge(l Line) Line {
	var out Line
	for _, s := range l {
		if len(out) > 0 && out[len(out)-1].Kind == s.Kind {
			out[len(out)-1].Text += s.Text
			continue
		}
		out = append(out, s)
	}
	return out
}

func cells(row string) []string {
	row = strings.TrimSpace(row)
	row = strings.TrimSuffix(strings.TrimPrefix(row, "|"), "|")
	parts := strings.Split(row, "|")
	for i, p := range parts {
		parts[i] = strings.TrimSpace(linkRE.ReplaceAllString(p, "$1"))
	}
	return parts
}

// table lays rows out in columns two spaces apart; the last column wraps
// when the table is wider than the line. The first row is strong.
func table(rows [][]string, width int) []Line {
	cols := 0
	for _, r := range rows {
		cols = max(cols, len(r))
	}
	if cols == 0 {
		return nil
	}
	ws := make([]int, cols)
	for _, r := range rows {
		for j, c := range r {
			ws[j] = max(ws[j], len([]rune(plain(c))))
		}
	}
	lead := 0
	for j := 0; j < cols-1; j++ {
		lead += ws[j] + 2
	}
	lastW := max(8, width-lead)
	var out []Line
	for i, r := range rows {
		k := Text
		if i == 0 {
			k = Strong
		}
		prefix := ""
		for j := 0; j < cols-1; j++ {
			c := ""
			if j < len(r) {
				c = plain(r[j])
			}
			prefix += c + strings.Repeat(" ", ws[j]-len([]rune(c))+2)
		}
		last := ""
		if cols-1 < len(r) {
			last = plain(r[cols-1])
		}
		for j, w := range wrapSpans([]Span{{last, k}}, lastW) {
			p := prefix
			if j > 0 {
				p = strings.Repeat(" ", len([]rune(prefix)))
			}
			out = append(out, merge(append(Line{{p, k}}, w...)))
		}
		if len(wrapSpans([]Span{{last, k}}, lastW)) == 0 {
			out = append(out, Line{{strings.TrimRight(prefix, " "), k}})
		}
	}
	return out
}

// plain drops inline markers from a table cell.
func plain(s string) string {
	return strings.NewReplacer("**", "", "`", "", "*", "").Replace(s)
}
