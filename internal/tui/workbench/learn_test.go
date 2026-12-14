package workbench

import (
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/docs"
)

func TestHelpCentre(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.press("<Space>lc")
	hs.wantTab("Help centre")
	hs.wantScreen("Fundamentals", "What an ECU calibration is", "Reading a map", "Boost")
	hs.press("jjj<Enter>")
	hs.wantScreen("Boost", "Absolute and relative pressure", "4 of")
	hs.press("n")
	hs.wantScreen("Fuelling and lambda")
	hs.press("p<PgDn>")
	if hs.s.activeTab().lc.scroll == 0 {
		t.Error("PgDn should scroll the article")
	}
	hs.press("G")
	hs.wantScreen("Read Fuelling and lambda.") // the last line
	hs.press("<Esc>")
	if hs.s.activeTab().lc.open != -1 {
		t.Fatal("Esc should go back to the contents")
	}
	hs.press("<Esc>")
	if hs.s.focus != focusNav {
		t.Fatal("Esc on the contents steps back to the list")
	}
	hs.press("<Space>lc")
	if n := len(hs.s.tabs); n != 1 {
		t.Errorf("F1 again should reuse the tab: %d tabs", n)
	}

	// The Learn menu opens it too; a click opens an article.
	hs = newHarness(t, 120, 40)
	hs.press("<Space>l<Enter>")
	hs.wantTab("Help centre")
	x, y := hs.find("Limiters")
	hs.click(x, y)
	hs.wantScreen("Rev limiter")
}

// TestEveryArticleRenders draws each article at both golden sizes, from top
// to bottom, and checks nothing is lost or overflows.
func TestEveryArticleRenders(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		hs := newHarness(t, size[0], size[1])
		hs.press("<Space>lc")
		v := hs.s.activeTab().lc
		for i, a := range docs.Articles() {
			v.openArticle(i)
			hs.screen()
			if len(v.lines) == 0 {
				t.Errorf("%s renders nothing", a.ID)
			}
			for _, l := range v.lines {
				n := 0
				for _, sp := range l {
					n += textWidth(sp.Text)
				}
				if n > v.width {
					t.Errorf("%s at %dx%d: a line is %d wide, more than %d", a.ID, size[0], size[1], n, v.width)
				}
				for _, sp := range l {
					if strings.Contains(sp.Text, "**") || strings.Contains(sp.Text, "](") {
						t.Errorf("%s: markup left in %q", a.ID, sp.Text)
					}
				}
			}
			hs.press("G")
			hs.wantScreen(a.Title)
		}
	}
}

func TestComingFromGuides(t *testing.T) {
	hs := newHarness(t, 80, 24)
	hs.press("<Space>l<Down><Down><Down><Down><Down><Enter>")
	hs.wantTab("Help centre")
	hs.wantScreen("Coming from …", "Coming from TunerPro")
	hs.press("<Enter>")
	hs.wantScreen("XDF definition", "1 of 8")
	hs.press("G")
	hs.wantScreen("try the missions on the training car.")
}
