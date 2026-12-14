package docs

import (
	"strings"
	"testing"
)

func TestArticles(t *testing.T) {
	as := Articles()
	if len(as) < 10 {
		t.Fatalf("%d articles", len(as))
	}
	for _, a := range as {
		if a.Title == "" || a.Summary == "" || a.Body == "" || a.Section == "" {
			t.Errorf("%s: incomplete %+v", a.ID, a)
		}
		if strings.HasPrefix(a.Body, "# ") {
			t.Errorf("%s: body keeps the title", a.ID)
		}
	}
	if as[0].ID != "01-what-is-a-calibration" || as[0].Section != "Fundamentals" {
		t.Errorf("first = %s in %s", as[0].ID, as[0].Section)
	}
	guides := 0
	for _, a := range as {
		if a.Section == "Coming from …" {
			guides++
			if !strings.HasPrefix(a.Title, "Coming from ") || !strings.Contains(a.Body, "## Bringing your files across") {
				t.Errorf("guide %s lacks its title or file section", a.ID)
			}
		}
	}
	if guides != 8 {
		t.Errorf("%d guides, want 8", guides)
	}
}

func TestParse(t *testing.T) {
	a := parse("# Title\r\n\r\nFirst **line**\nsecond [line](x).\n\n## Next\nmore")
	if a.Title != "Title" || a.Summary != "First line second line." || !strings.HasPrefix(a.Body, "First **line**") {
		t.Errorf("%+v", a)
	}
}
