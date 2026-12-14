package workbench

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

// resetTheme puts the default theme back after a test changes it.
func resetTheme(t *testing.T) {
	t.Helper()
	t.Cleanup(func() { applyTheme("dark", "thermal") })
}

func TestThemePicker(t *testing.T) {
	resetTheme(t)
	hs := newHarness(t, 120, 40)
	var saved []app.UI
	hs.s.Configure(Settings{SaveUI: func(ui app.UI) error { saved = append(saved, ui); return nil }})
	dark := colText

	hs.press("<Space>vm")
	hs.wantScreen("THEME", "› dark   · thermal", "light  · viridis", "colour-blind-safe")
	hs.press("j") // preview viridis
	if heatName != "viridis" || saved != nil {
		t.Fatalf("preview: %s %v", heatName, saved)
	}
	hs.press("<Esc>")
	if heatName != "thermal" || hs.s.input != inputNone {
		t.Errorf("Esc kept the preview: %s", heatName)
	}
	hs.press("<Space>vmjjjj<Enter>") // light · viridis
	if themeName != "light" || heatName != "viridis" || colText == dark {
		t.Errorf("after Enter: %s %s", themeName, heatName)
	}
	if len(saved) != 1 || saved[0].Theme != "light" || saved[0].Heatmap != "viridis" {
		t.Errorf("saved: %+v", saved)
	}
	hs.wantToast("saved in config.yaml")

	hs.s.st.SaveUI = func(app.UI) error { return errors.New("disk full") }
	hs.press("<Space>vmk<Enter>")
	hs.wantToast("not saved: disk full")
	hs.s.st.SaveUI = nil
	hs.press("<Space>vm<Up><Enter>")
	hs.wantToast("for this session")
}

func TestConfigureAndSteps(t *testing.T) {
	resetTheme(t)
	hs := newFixtureHarness(t, 120, 40, true)
	hs.s.Configure(Settings{UI: app.UI{Theme: "light", Heatmap: "mono", Steps: map[string]float64{"HPA": 10}}})
	if _, _, attr := heatStyle(0.9).Decompose(); themeName != "light" || !monoHeat() || attr&tcell.AttrBold == 0 {
		t.Fatalf("configure: %s %s", themeName, heatName)
	}
	if _, bg, _ := heatStyle(0.5).Decompose(); bg != colBG {
		t.Error("mono draws a background of its own")
	}
	hs.press("/embedded<Enter>]")
	p := hs.s.activeTab().p
	if p.Unit != "hPa" || p.Cur[0][0] != 10 {
		t.Errorf("] with steps hPa: 10 → %v %s", p.Cur[0][0], p.Unit)
	}
	hs.press("/<C-u>u8 raw<Enter>]") // no unit: one display unit
	if p := hs.s.activeTab().p; p.CurVal != 201 {
		t.Errorf("] without a step: %v", p.CurVal)
	}
	hs.wantScreen() // draws in light and mono without trouble
}

func TestCheckSettings(t *testing.T) {
	if got := CheckSettings(app.UI{}); len(got) != 0 {
		t.Errorf("defaults: %v", got)
	}
	got := strings.Join(CheckSettings(app.UI{Theme: "neon", Heatmap: "rainbow", Steps: map[string]float64{"hPa": -1, "°": 0.5}}), "\n")
	for _, want := range []string{`theme "neon"`, `heatmap "rainbow"`, "hPa: -1"} {
		if !strings.Contains(got, want) {
			t.Errorf("CheckSettings lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "°") {
		t.Errorf("a good step reported:\n%s", got)
	}
}

// lowColour is a screen with 16 colours.
type lowColour struct{ tcell.Screen }

func (lowColour) Colors() int { return 16 }

func TestLowColourFallsBackToMono(t *testing.T) {
	resetTheme(t)
	hs := newHarness(t, 120, 40)
	hs.s.draw(lowColour{hs.sim}, rect{0, 0, 120, 40})
	if !monoHeat() || !strings.Contains(hs.s.toast, "16 colours") {
		t.Errorf("16 colours: %s %q", heatName, hs.s.toast)
	}
}

// TestGoldenThemes snapshots a table in the mono heatmap and the light
// theme. The text shows the mono scale's shades; colours are covered by
// TestConfigureAndSteps.
func TestGoldenThemes(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		for _, v := range []struct{ name, theme, heat string }{{"table-mono", "dark", "mono"}, {"table-light", "light", "viridis"}} {
			name := fmt.Sprintf("%s-%dx%d", v.name, size[0], size[1])
			t.Run(name, func(t *testing.T) {
				resetTheme(t)
				hs := newFixtureHarness(t, size[0], size[1], true)
				hs.s.Configure(Settings{UI: app.UI{Theme: v.theme, Heatmap: v.heat}})
				golden(t, filepath.Join("..", "..", "..", "testdata", "golden", "workbench", name+".txt"), hs.press("/embedded<Enter>jjll").screen())
			})
		}
	}
}
