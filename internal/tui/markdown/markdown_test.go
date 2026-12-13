package markdown

import (
	"strings"
	"testing"
)

func text(l Line) string {
	var b strings.Builder
	for _, s := range l {
		b.WriteString(s.Text)
	}
	return b.String()
}

func texts(ls []Line) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = text(l)
	}
	return out
}

func TestRenderBlocks(t *testing.T) {
	md := "## Axes\n\nA **bold** word and `code`\nwrapped onto one paragraph.\n\n- first item that is long enough to wrap\n- second\n\n1. one\n2. two\n\n> a note\n\n```\nraw  line\n```\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\nSee [the docs](https://example.com)."
	got := texts(Render(md, 30))
	want := []string{
		"Axes",
		"",
		"A bold word and code wrapped",
		"onto one paragraph.",
		"",
		"• first item that is long",
		"  enough to wrap",
		"• second",
		"",
		"1. one",
		"2. two",
		"",
		"│ a note",
		"",
		"  raw  line",
		"",
		"a  b",
		"1  2",
		"",
		"See the docs.",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	ls := Render(md, 30)
	if ls[0][0].Kind != Heading {
		t.Errorf("heading kind %v", ls[0][0].Kind)
	}
	var kinds []Kind
	for _, s := range ls[2] {
		kinds = append(kinds, s.Kind)
	}
	if !strings.Contains(spanKinds(ls[2]), "Strong") || !strings.Contains(spanKinds(ls[2]), "Code") {
		t.Errorf("inline kinds: %v", kinds)
	}
}

func spanKinds(l Line) string {
	var b strings.Builder
	for _, s := range l {
		b.WriteString([]string{"Text", "Strong", "Code", "Heading", "Subheading", "Quote", "Dim"}[s.Kind] + " ")
	}
	return b.String()
}

func TestEmphasis(t *testing.T) {
	l := Render("Read *Boost* next, and 2 * 3 is six.", 80)[0]
	if text(l) != "Read Boost next, and 2 * 3 is six." || l[1].Kind != Emph {
		t.Errorf("%q %v", text(l), l)
	}
}

func TestTableColumnsAlign(t *testing.T) {
	got := texts(Render("| Unit | Meaning |\n|---|---|\n| rpm | Engine speed |\n| hPa | Pressure |", 80))
	want := "Unit  Meaning\nrpm   Engine speed\nhPa   Pressure"
	if strings.Join(got, "\n") != want {
		t.Errorf("got\n%s", strings.Join(got, "\n"))
	}
}

func TestNarrowAndLongWords(t *testing.T) {
	for _, l := range Render("supercalifragilisticexpialidocious word", 10) {
		if n := len([]rune(text(l))); n > 10 {
			t.Errorf("line %q is %d wide", text(l), n)
		}
	}
	if got := Render("", 10); len(got) != 0 {
		t.Errorf("empty: %v", got)
	}
}
