package logview

import (
	"math"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
	"github.com/mmuhlariholdings/tun3s/internal/tui/braille"
)

// testFrame is a synthetic 10 s log at 10 Hz.
func testFrame() *datalog.Frame {
	n := 101
	f := &datalog.Frame{Name: "t.csv", Time: make([]float64, n)}
	add := func(name, unit string, fn func(t float64) float64) {
		c := &datalog.Channel{Name: name, Unit: unit, Values: make([]float64, n)}
		for i := range n {
			c.Values[i] = fn(float64(i) / 10)
		}
		f.Channels = append(f.Channels, c)
	}
	for i := range n {
		f.Time[i] = float64(i) / 10
	}
	add("Engine speed", "rpm", func(t float64) float64 { return math.Round(1000 + 500*t) })
	add("Boost actual", "hPa", func(t float64) float64 { return math.Round(1013 + 100*math.Sin(t)) })
	add("Gear", "", func(t float64) float64 { return math.Floor(t / 3) })
	add("Empty", "", func(float64) float64 { return math.NaN() })
	return f
}

func key(k tcell.Key) *tcell.EventKey { return tcell.NewEventKey(k, 0, tcell.ModNone) }
func ch(r rune) *tcell.EventKey       { return tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone) }

func press(v *View, keys string) {
	for _, r := range keys {
		v.HandleKey(ch(r))
	}
}

func screen(t *testing.T, w, h int) tcell.SimulationScreen {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Fini)
	s.SetSize(w, h)
	return s
}

func text(s tcell.SimulationScreen) string {
	cells, w, h := s.GetContents()
	var b strings.Builder
	for y := range h {
		for x := range w {
			c := cells[y*w+x]
			if len(c.Runes) == 0 || c.Runes[0] == 0 {
				b.WriteByte(' ')
			} else {
				b.WriteRune(c.Runes[0])
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func draw(t *testing.T, v *View, w, h int) string {
	t.Helper()
	s := screen(t, w, h)
	v.Draw(s, 0, 0, w, h)
	v.DrawPicker(s, 0, 0, w, h)
	s.Show()
	return text(s)
}

func TestNewSuggestsAndFits(t *testing.T) {
	v := New(testFrame())
	if len(v.Sel) == 0 || v.F.Channels[v.Sel[0]].Name != "Engine speed" {
		t.Fatalf("Sel = %v", v.Sel)
	}
	for _, i := range v.Sel {
		if v.F.Channels[i].Name == "Empty" {
			t.Error("a channel with no values should not be suggested")
		}
	}
	if v.T0 != 0 || v.T1 != 10 || v.Zoomed() {
		t.Errorf("window = %v..%v", v.T0, v.T1)
	}
	if math.Abs(v.Rate()-10) > 1e-9 {
		t.Errorf("Rate = %v", v.Rate())
	}
}

func TestCursorAndWindow(t *testing.T) {
	v := New(testFrame())
	draw(t, v, 80, 24)
	press(v, "l")
	if v.Cursor <= 0 {
		t.Fatal("l should move the cursor right")
	}
	press(v, "G")
	if v.Cursor != 10 {
		t.Errorf("G: cursor = %v", v.Cursor)
	}
	press(v, "gg")
	if v.Cursor != 0 {
		t.Errorf("gg: cursor = %v", v.Cursor)
	}
	v.HandleKey(key(tcell.KeyEnd))
	press(v, "+")
	if !v.Zoomed() || v.T1 != 10 {
		t.Errorf("zoom at the end: window %v..%v", v.T0, v.T1)
	}
	w := v.T1 - v.T0
	press(v, "h")
	press(v, "H")
	if v.T1-v.T0 != w {
		t.Error("moving the cursor must not change the zoom")
	}
	v.HandleKey(key(tcell.KeyHome)) // cursor to the start scrolls the window
	if v.T0 != 0 || v.Cursor != 0 {
		t.Errorf("Home: window %v..%v cursor %v", v.T0, v.T1, v.Cursor)
	}
	v.HandleKey(key(tcell.KeyPgDn))
	if v.T0 <= 0 {
		t.Error("PgDn should pan right")
	}
	v.HandleKey(key(tcell.KeyPgUp))
	press(v, "0")
	if v.Zoomed() {
		t.Error("0 should fit the whole log")
	}
	for range 20 {
		press(v, "+")
	}
	if v.T1-v.T0 < v.step*8-1e-9 {
		t.Errorf("zoomed in too far: %v", v.T1-v.T0)
	}
	for range 20 {
		press(v, "-")
	}
	if v.Zoomed() {
		t.Error("zooming out stops at the whole log")
	}
}

func TestFocusModesAndChannels(t *testing.T) {
	v := New(testFrame())
	n := len(v.Sel)
	press(v, "j")
	if v.Focus != 1 {
		t.Errorf("j: focus %d", v.Focus)
	}
	press(v, "k")
	press(v, "k")
	if v.Focus != n-1 {
		t.Errorf("k wraps: focus %d", v.Focus)
	}
	first := v.Sel[n-1]
	press(v, "K")
	if v.Sel[n-2] != first || v.Focus != n-2 {
		t.Errorf("K should move the channel up: %v focus %d", v.Sel, v.Focus)
	}
	press(v, "2")
	if v.Mode != Overlay {
		t.Error("2 selects overlay")
	}
	press(v, "m")
	if v.Mode != Stacked {
		t.Error("m cycles back to stacked")
	}
	if _, msg := v.HandleKey(ch('a')); !v.Auto || msg == "" {
		t.Error("a toggles auto y scale")
	}
	_, msg := v.HandleKey(ch('d'))
	if len(v.Sel) != n-1 || !strings.Contains(msg, "Hid") {
		t.Errorf("d hides the focused channel: %v %q", v.Sel, msg)
	}
	if used, _ := v.HandleKey(ch('Z')); used {
		t.Error("unknown keys go back to the host")
	}
}

func TestPicker(t *testing.T) {
	v := New(testFrame())
	v.Sel = []int{0}
	press(v, "c")
	if !v.Picking {
		t.Fatal("c opens the picker")
	}
	press(v, "gear")
	scr := draw(t, v, 100, 30)
	if !strings.Contains(scr, "Channels") || !strings.Contains(scr, "Gear") {
		t.Fatalf("picker not drawn:\n%s", scr)
	}
	v.HandleKey(ch(' '))
	if len(v.Sel) != 2 || v.F.Channels[v.Sel[1]].Name != "Gear" {
		t.Fatalf("Space should show Gear: %v", v.Sel)
	}
	v.HandleKey(key(tcell.KeyEnter))
	if len(v.Sel) != 1 {
		t.Fatal("Enter toggles it back off")
	}
	for range 4 {
		v.HandleKey(key(tcell.KeyBackspace2))
	}
	v.HandleKey(key(tcell.KeyDown))
	v.HandleKey(key(tcell.KeyUp))
	v.HandleKey(key(tcell.KeyCtrlU))
	if used, _ := v.HandleKey(ch('q')); !used || v.pickQ != "q" {
		t.Error("the picker takes every key while open")
	}
	v.HandleKey(key(tcell.KeyEscape))
	if v.Picking {
		t.Error("Esc closes the picker")
	}
	if h := v.Hints(); h[0][1] != "cursor" {
		t.Errorf("hints = %v", h)
	}
}

func TestPickerMouse(t *testing.T) {
	v := New(testFrame())
	press(v, "c")
	draw(t, v, 100, 30)
	row := v.pickRow
	before := len(v.Sel)
	v.Click(row.x+3, row.y+3) // the fourth channel
	if len(v.Sel) == before {
		t.Error("clicking a row toggles it")
	}
	v.Wheel(row.x, row.y, 1)
	v.Click(0, 29) // outside closes
	if v.Picking {
		t.Error("clicking outside closes the picker")
	}
}

func TestMouse(t *testing.T) {
	v := New(testFrame())
	draw(t, v, 100, 30)
	s := v.strips[1]
	v.Click(s.plot.x+s.plot.w/2, s.plot.y+1)
	if v.Focus != 1 || math.Abs(v.Cursor-5) > 0.2 {
		t.Errorf("click: focus %d cursor %v", v.Focus, v.Cursor)
	}
	v.Click(v.modeBoxes[1].x, v.modeBoxes[1].y)
	if v.Mode != Overlay {
		t.Error("clicking Overlay selects it")
	}
	if !v.Wheel(v.plotX+10, s.plot.y, -1) || !v.Zoomed() {
		t.Error("wheel up over the plot zooms in")
	}
	draw(t, v, 100, 30)
	ov := v.overview
	v.Click(ov.x+ov.w-1, ov.y)
	if v.T1 != 10 {
		t.Errorf("clicking the end of the overview moves the window there: %v..%v", v.T0, v.T1)
	}
	v.Wheel(v.plotX+10, s.plot.y, 1)
	if v.Wheel(0, 0, 1) {
		t.Error("wheel outside the plot is not used")
	}
	if v.Click(0, 1) {
		t.Error("a click on nothing is not used")
	}
}

func TestDraw(t *testing.T) {
	v := New(testFrame())
	scr := draw(t, v, 80, 24)
	for _, want := range []string{"Stacked", "Overlay", "● Engine speed", "1000 rpm", "whole log", "log"} {
		if !strings.Contains(scr, want) {
			t.Errorf("screen lacks %q:\n%s", want, scr)
		}
	}
	if !strings.ContainsAny(scr, "⠁⠂⠄⡀⢀⠈⠐⠠⣀⠤⠒⠉") {
		t.Errorf("no braille line drawn:\n%s", scr)
	}
	press(v, "2")
	if scr := draw(t, v, 80, 24); !strings.Contains(scr, "Boost actual") {
		t.Errorf("overlay legend missing:\n%s", scr)
	}
	press(v, "+")
	if scr := draw(t, v, 80, 24); !strings.Contains(scr, " – ") {
		t.Errorf("zoomed toolbar should show the window:\n%s", scr)
	}
	v.Sel = nil
	if scr := draw(t, v, 80, 24); !strings.Contains(scr, "No channels shown") {
		t.Error("empty selection message missing")
	}
	if scr := draw(t, v, 20, 6); !strings.Contains(scr, "Too small") {
		t.Error("tiny area message missing")
	}
	// Many channels in a short pane: strips page with the focus.
	v.Sel = []int{0, 1, 2, 0, 1, 2, 0, 1}
	v.Mode = Stacked
	v.Focus = 7
	if scr := draw(t, v, 80, 16); !strings.Contains(scr, "of 8") {
		t.Errorf("paging hint missing:\n%s", scr)
	}
}

func TestSyntheticTimeAndReadings(t *testing.T) {
	f := testFrame()
	f.TimeSynthetic = true
	v := New(f)
	if v.FormatTime(12, 1) != "#12" || v.Rate() != 0 {
		t.Errorf("synthetic time: %q rate %v", v.FormatTime(12, 1), v.Rate())
	}
	v = New(testFrame())
	v.Sel = []int{0, 3}
	r := v.Readings()
	if !r[0].OK || r[0].Value != "1000" || r[1].OK {
		t.Errorf("readings = %+v", r)
	}
	v.Focus = 0
	if lo, hi, mean, ok := v.WindowStats(); !ok || lo != "1000" || hi != "6000" || mean != "3500" {
		t.Errorf("WindowStats = %s %s %s %v", lo, hi, mean, ok)
	}
	v.Focus = 1
	if _, _, _, ok := v.WindowStats(); ok {
		t.Error("no stats for an empty channel")
	}
	v.Sel = nil
	if _, _, _, ok := v.WindowStats(); ok || v.Focused() != nil {
		t.Error("no stats with nothing shown")
	}
}

func TestFormatting(t *testing.T) {
	f := testFrame()
	if d := Decimals(f.Channels[2]); d != 0 {
		t.Errorf("integer channel decimals = %d", d)
	}
	c := &datalog.Channel{Values: []float64{0.81, 0.95, 1.6}}
	if got := FormatValue(c, 0.8123); got != "0.81" {
		t.Errorf("FormatValue = %q", got)
	}
	v := New(f)
	if v.FormatTime(5.25, 2) != "5.25s" {
		t.Errorf("short log time = %q", v.FormatTime(5.25, 2))
	}
	long := testFrame()
	for i := range long.Time {
		long.Time[i] *= 10 // 100 s
	}
	if got := New(long).FormatTime(65.5, 1); got != "1:05.5" {
		t.Errorf("long log time = %q", got)
	}
	for raw, want := range map[float64]float64{0.7: 1, 1.5: 2, 3: 5, 7: 10, 0: 1} {
		if got := niceStep(raw); got != want {
			t.Errorf("niceStep(%v) = %v, want %v", raw, got, want)
		}
	}
}

func TestPlotKeepsPeaks(t *testing.T) {
	// A one-sample spike in a long log must survive drawing at low resolution.
	n := 10000
	f := &datalog.Frame{Time: make([]float64, n), Channels: []*datalog.Channel{{Name: "Knock", Values: make([]float64, n)}}}
	for i := range n {
		f.Time[i] = float64(i) / 100
	}
	f.Channels[0].Values[5000] = 10
	v := New(f)
	v.plotX, v.plotW = 0, 20
	cv := braille.New(20, 2)
	v.plot(cv, f.Channels[0], 0, 10, Palette[0])
	top := false
	for x := range 20 {
		if cv.Cell(x, 0)&0x09 != 0 { // the top row of dots
			top = true
		}
	}
	if !top {
		t.Error("the spike should reach the top row")
	}
}

func TestSingleSample(t *testing.T) {
	f := &datalog.Frame{Time: []float64{0}, Channels: []*datalog.Channel{{Name: "A", Values: []float64{1}}}}
	v := New(f)
	if v.end <= v.start {
		t.Fatal("a one-sample log still needs a window")
	}
	draw(t, v, 60, 20)
	press(v, "l+-0")
}

func TestRevealAndMarks(t *testing.T) {
	v := New(testFrame()) // 0–10 s
	v.Reveal(4, 4.5)      // fills a fair part of the whole log: no zoom
	if v.Cursor != 4 || v.Zoomed() {
		t.Errorf("cursor %v, window %v–%v", v.Cursor, v.T0, v.T1)
	}
	press(v, "+++")
	v.Reveal(9, 9.5) // outside the zoomed window: zoom to it
	if v.Cursor != 9 || v.T0 > 9 || v.T1 < 9.5 {
		t.Errorf("cursor %v, window %v–%v", v.Cursor, v.T0, v.T1)
	}
	v.Fit()
	v.Marks = []Mark{{From: 2, To: 3, Color: Color(1)}}
	if scr := draw(t, v, 80, 24); !strings.Contains(scr, "▀") {
		t.Errorf("no mark on the overview:\n%s", scr)
	}
}
