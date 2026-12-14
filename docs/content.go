// Package docs embeds the help centre's articles (learn/) and the
// "Coming from …" guides (guides/), so the binary works offline and the
// same Markdown reads well on GitHub.
package docs

import (
	"embed"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
)

//go:embed learn/*.md guides/*.md
var content embed.FS

// Article is one help-centre page.
type Article struct {
	ID      string // file name without .md, e.g. "04-boost"
	Section string // "Fundamentals" or "Coming from …"
	Title   string // the first # heading
	Summary string // the first paragraph
	Body    string // the Markdown after the title
}

var sections = []struct{ dir, name string }{
	{"learn", "Fundamentals"},
	{"guides", "Coming from …"},
}

// Articles lists every article, section by section, in file-name order.
func Articles() []Article {
	var out []Article
	for _, sec := range sections {
		names, err := fs.Glob(content, sec.dir+"/*.md")
		if err != nil {
			continue
		}
		sort.Strings(names)
		for _, n := range names {
			b, err := content.ReadFile(n)
			if err != nil {
				continue
			}
			a := parse(string(b))
			a.ID, a.Section = strings.TrimSuffix(path.Base(n), ".md"), sec.name
			out = append(out, a)
		}
	}
	return out
}

// parse splits a Markdown page into its title, first paragraph and body.
func parse(md string) Article {
	var a Article
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	i := 0
	for ; i < len(lines); i++ {
		if t, ok := strings.CutPrefix(lines[i], "# "); ok {
			a.Title = strings.TrimSpace(t)
			i++
			break
		}
	}
	a.Body = strings.TrimLeft(strings.Join(lines[i:], "\n"), "\n")
	var para []string
	for _, l := range strings.Split(a.Body, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			if len(para) > 0 {
				break
			}
			continue
		}
		if strings.HasPrefix(l, "#") {
			break
		}
		para = append(para, l)
	}
	a.Summary = plain(strings.Join(para, " "))
	return a
}

var linkRE = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)

// plain drops Markdown markup from a line of text.
func plain(s string) string {
	return strings.NewReplacer("**", "", "`", "", "*", "").Replace(linkRE.ReplaceAllString(s, "$1"))
}
