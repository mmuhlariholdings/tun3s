package workbench

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
)

// Settings configure the workbench: the config.yaml settings, and how to
// keep a theme chosen with Space v m.
type Settings struct {
	UI     app.UI
	SaveUI func(app.UI) error // nil: the choice lasts for the session
	Host   *Host              // opens files from disk; nil turns that off
	AI     app.AI             // AI explanations (ADR-0018); empty: not available
	// Profiles maps log columns for findings outside a workspace; nil
	// leaves such logs without findings.
	Profiles func() ([]datalog.Profile, error)
}

// CheckSettings lists problems in the settings. The workbench ignores the
// entries named, so tun3s prints these and starts anyway.
func CheckSettings(ui app.UI) []string {
	var out []string
	if _, ok := themes[ui.Theme]; ui.Theme != "" && !ok {
		out = append(out, fmt.Sprintf("theme %q: use %s", ui.Theme, strings.Join(themeNames, " or ")))
	}
	if _, ok := heatmaps[ui.Heatmap]; ui.Heatmap != "" && !ok {
		out = append(out, fmt.Sprintf("heatmap %q: use %s", ui.Heatmap, strings.Join(heatNames, ", ")))
	}
	for _, unit := range sortedUnits(ui.Steps) {
		if v := ui.Steps[unit]; !(v > 0) || math.IsInf(v, 0) {
			out = append(out, fmt.Sprintf("steps: %s: %v is not a positive number", unit, v))
		}
	}
	_, problems := buildKeymap(ui.Keymap)
	return append(out, problems...)
}

func sortedUnits(m map[string]float64) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Configure applies the settings: theme, heatmap, steps and keymap.
func (s *Shell) Configure(st Settings) {
	s.st = st
	applyTheme(st.UI.Theme, st.UI.Heatmap)
	s.keys, _ = buildKeymap(st.UI.Keymap)
	s.keysBack = map[string]string{}
	for pressed, def := range s.keys {
		ctx, k, _ := strings.Cut(pressed, "|")
		s.keysBack[ctx+"|"+def] = k
	}
	if s.ds.Launcher {
		s.buildLauncher()
	}
}

// stepFor is the step of ] and [ for p: from config.yaml's steps by unit,
// else one display unit.
func (s *Shell) stepFor(p *Param) float64 {
	for unit, v := range s.st.UI.Steps {
		if v > 0 && !math.IsInf(v, 0) && unit != "" && strings.EqualFold(unit, p.Unit) {
			return v
		}
	}
	return math.Pow(10, -float64(max(0, p.Decimals)))
}

// checkColours switches the heatmap to mono on a terminal with fewer than
// 256 colours (ADR-0009). It runs on the first draw.
func (s *Shell) checkColours(screen tcell.Screen) {
	if s.coloursChecked {
		return
	}
	s.coloursChecked = true
	if n := screen.Colors(); n > 0 && n < 256 && !monoHeat() {
		applyTheme(themeName, "mono")
		s.toastInfo(fmt.Sprintf("This terminal shows %d colours, so the heatmap is in mono.", n))
	}
}

// --- theme picker (Space v m) ------------------------------------------------

type themeChoice struct{ theme, heat string }

func themeChoices() []themeChoice {
	var out []themeChoice
	for _, t := range themeNames {
		for _, h := range heatNames {
			out = append(out, themeChoice{t, h})
		}
	}
	return out
}

// openThemes lists every theme and heatmap; moving previews, Enter keeps.
func (s *Shell) openThemes() {
	s.themeWas = themeChoice{themeName, heatName}
	s.themeSel = 0
	for i, c := range themeChoices() {
		if c == s.themeWas {
			s.themeSel = i
		}
	}
	s.input = inputTheme
}

func (s *Shell) themeKey(ev *tcell.EventKey) {
	cs := themeChoices()
	switch {
	case ev.Key() == tcell.KeyEscape:
		applyTheme(s.themeWas.theme, s.themeWas.heat)
		s.input = inputNone
		return
	case ev.Key() == tcell.KeyEnter:
		s.input = inputNone
		c := cs[s.themeSel]
		s.st.UI.Theme, s.st.UI.Heatmap = c.theme, c.heat
		if s.st.SaveUI == nil {
			s.toastInfo("Theme " + c.theme + ", heatmap " + c.heat + " for this session.")
			return
		}
		if err := s.st.SaveUI(s.st.UI); err != nil {
			s.toastWarn("Theme changed, but not saved: " + err.Error() + ".")
			return
		}
		s.toastInfo("Theme " + c.theme + ", heatmap " + c.heat + ": saved in config.yaml.")
		return
	case ev.Key() == tcell.KeyUp || ev.Key() == tcell.KeyRune && ev.Rune() == 'k':
		s.themeSel = (s.themeSel + len(cs) - 1) % len(cs)
	case ev.Key() == tcell.KeyDown || ev.Key() == tcell.KeyRune && ev.Rune() == 'j':
		s.themeSel = (s.themeSel + 1) % len(cs)
	default:
		return
	}
	applyTheme(cs[s.themeSel].theme, cs[s.themeSel].heat)
}

var heatNotes = map[string]string{"thermal": "blue to red", "viridis": "colour-blind-safe", "mono": "no colour: dim, plain, bold"}

func (s *Shell) drawThemes(screen tcell.Screen, area rect) {
	cs := themeChoices()
	r := s.dialog(screen, area, "Theme", len(cs)+4)
	for i, c := range cs {
		y := r.y + 1 + i
		st := fgbg(colText, colPopupBG)
		mark := "  "
		if i == s.themeSel {
			st, mark = fgbg(colTabFG, colAccent).Bold(true), "› "
		}
		label := fmt.Sprintf("%s%-6s · %-8s %s", mark, c.theme, c.heat, heatNotes[c.heat])
		putStr(screen, r.x+2, y, r.w-20, label, st, tview.AlignLeft)
		// A sample of this row's heatmap.
		for k := range 12 {
			ch, cst := swatchCell(c.heat, float64(k)/11, colPopupBG)
			screen.SetContent(r.x+r.w-15+k, y, ch, nil, cst)
		}
	}
	if t := s.activeTab(); t == nil || t.ed == nil {
		putStr(screen, r.x+2, r.y+r.h-3, r.w-4, "Heatmaps colour tables: open one to see the palette change.", fgbg(colInfo, colPopupBG), tview.AlignLeft)
	}
	putStr(screen, r.x+2, r.y+r.h-2, r.w-4, "↑↓ preview · Enter keep · Esc cancel", fgbg(colDim, colPopupBG), tview.AlignLeft)
}
