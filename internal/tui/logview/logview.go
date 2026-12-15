// Package logview is the datalog viewer: stacked or overlaid line charts of a
// log's channels on a shared time axis, with a cursor that reads every value at
// one moment, zoom and pan, and a channel picker. It draws with braille dots
// (ADR-0009) straight onto a tcell screen, so any host pane can embed it.
package logview

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/sahilm/fuzzy"

	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
	"github.com/mmuhlariholdings/tun3s/internal/tui/braille"
)

// Colours, set by the workbench theme with SetColors. The defaults are the
// dark theme's.
var (
	colText     = tcell.NewRGBColor(0xd9, 0xdd, 0xe3)
	colDim      = tcell.NewRGBColor(0x7d, 0x86, 0x93)
	colQuiet    = tcell.NewRGBColor(0x3a, 0x42, 0x4e)
	colAccent   = tcell.NewRGBColor(0xf2, 0xa9, 0x3b)
	colInfo     = tcell.NewRGBColor(0x9d, 0xbc, 0xf0)
	colBorder   = tcell.NewRGBColor(0x4a, 0x7f, 0xb5)
	colSelectLo = tcell.NewRGBColor(0x23, 0x2b, 0x36)
	colSelectBG = tcell.NewRGBColor(0x2d, 0x4a, 0x6e)
	colPopupBG  = tcell.NewRGBColor(0x1b, 0x21, 0x29)
	colTabFG    = tcell.NewRGBColor(0x11, 0x11, 0x11)
	colBG       = tcell.NewRGBColor(0x0d, 0x11, 0x17)
)

// Palette gives each shown channel its own colour, in order. SetColors
// replaces it.
var Palette = []tcell.Color{
	tcell.NewRGBColor(0xf2, 0xa9, 0x3b), // amber
	tcell.NewRGBColor(0x6c, 0xb6, 0xff), // blue
	tcell.NewRGBColor(0x7f, 0xcf, 0x8f), // green
	tcell.NewRGBColor(0xe5, 0x8a, 0xc9), // pink
	tcell.NewRGBColor(0x56, 0xd4, 0xdd), // cyan
	tcell.NewRGBColor(0xf0, 0x77, 0x6a), // red
	tcell.NewRGBColor(0xb3, 0x92, 0xf0), // violet
	tcell.NewRGBColor(0xe3, 0xd2, 0x6f), // yellow
}

// Colors are the viewer's colours, so it follows the workbench theme.
type Colors struct {
	BG, Text, Dim, Quiet, Accent, Info, Border, SelectLo, SelectBG, PopupBG, TabFG tcell.Color
	Channels                                                                       []tcell.Color
}

// SetColors switches the viewer's colours.
func SetColors(c Colors) {
	colBG, colText, colDim, colQuiet, colAccent, colInfo = c.BG, c.Text, c.Dim, c.Quiet, c.Accent, c.Info
	colBorder, colSelectLo, colSelectBG, colPopupBG, colTabFG = c.Border, c.SelectLo, c.SelectBG, c.PopupBG, c.TabFG
	if len(c.Channels) > 0 {
		Palette = c.Channels
	}
}

// Mode is how the charts are laid out.
type Mode int

// Layout modes.
const (
	Stacked Mode = iota // one strip per channel, as in most log viewers
	Overlay             // all channels in one chart, each on its own scale
)

// ModeNames label the modes in the toolbar.
var ModeNames = []string{"Stacked", "Overlay"}

const gutter = 8 // columns left of the plot for y-axis labels

type box struct{ x, y, w, h int }

func (b box) contains(x, y int) bool { return x >= b.x && x < b.x+b.w && y >= b.y && y < b.y+b.h }

type strip struct {
	plot box // plot cells, without the title row
	idx  int // index into Sel
}

// View is the state of one open log.
type View struct {
	F      *datalog.Frame
	Sel    []int   // shown channels, as indices into F.Channels, top to bottom
	Focus  int     // index into Sel
	Cursor float64 // time under the cursor
	T0, T1 float64 // visible window
	Mode   Mode
	Auto   bool   // y scales follow the visible window instead of the whole log
	Marks  []Mark // stretches to highlight on the overview, e.g. findings

	Picking bool // the channel picker is open
	pickQ   string
	pickSel int
	pickOff int
	pickBox box // the whole popup
	pickRow box // the list rows

	pendingG bool
	dec      map[*datalog.Channel]int
	start    float64 // first and last sample time
	end      float64
	step     float64 // median time between samples
	stripOff int

	// geometry from the last draw, for the mouse
	plotX, plotW int
	strips       []strip
	overview     box
	modeBoxes    [2]box
}

// Mark is a stretch of the log highlighted on the overview bar.
type Mark struct {
	From, To float64
	Color    tcell.Color
}

// Reveal puts the cursor at from and, unless the stretch from–to already
// fills a fair part of the visible window, zooms to it with some room on
// either side.
func (v *View) Reveal(from, to float64) {
	span := math.Max(to-from, v.step)
	pad := math.Max(span, 2)
	if from < v.T0 || to > v.T1 || v.T1-v.T0 > 8*(span+2*pad) {
		v.T0, v.T1 = from-pad, to+pad
		v.clampWindow()
	}
	v.setCursor(from)
}

// New opens a log, showing the channels a tuner usually looks at first.
func New(f *datalog.Frame) *View {
	v := &View{F: f, Sel: f.Suggest(4), plotW: 60, dec: map[*datalog.Channel]int{}}
	if n := len(f.Time); n > 0 {
		v.start, v.end = f.Time[0], f.Time[n-1]
	}
	if v.end <= v.start {
		v.end = v.start + 1
	}
	v.step = medianStep(f.Time)
	v.T0, v.T1, v.Cursor = v.start, v.end, v.start
	return v
}

func medianStep(tm []float64) float64 {
	var d []float64
	for i := 1; i < len(tm); i++ {
		if s := tm[i] - tm[i-1]; s > 0 {
			d = append(d, s)
		}
	}
	if len(d) == 0 {
		return 1
	}
	sort.Float64s(d)
	return d[len(d)/2]
}

// Focused returns the focused channel, or nil if none is shown.
func (v *View) Focused() *datalog.Channel {
	if v.Focus < 0 || v.Focus >= len(v.Sel) {
		return nil
	}
	return v.F.Channels[v.Sel[v.Focus]]
}

// Color is the colour of the channel shown at position i.
func Color(i int) tcell.Color { return Palette[i%len(Palette)] }

func (v *View) colorOf(ci int) tcell.Color {
	for i, s := range v.Sel {
		if s == ci {
			return Color(i)
		}
	}
	return colDim
}

// --- time and value helpers -----------------------------------------------------

func (v *View) secPerCol() float64 { return (v.T1 - v.T0) / float64(max(1, v.plotW)) }

func (v *View) timeAt(x int) float64 {
	t := v.T0 + (float64(x-v.plotX)+0.5)*v.secPerCol()
	return math.Max(v.start, math.Min(v.end, t))
}

func (v *View) colAt(t float64) int {
	return v.plotX + int((t-v.T0)/v.secPerCol())
}

// FormatTime formats a time the way the axis and readouts show it.
func (v *View) FormatTime(t float64, dec int) string {
	if v.F.TimeSynthetic {
		return fmt.Sprintf("#%d", int(math.Round(t)))
	}
	if v.end-v.start >= 60 {
		m := int(t / 60)
		s := t - float64(m*60)
		w := 2
		if dec > 0 {
			w += dec + 1
		}
		return fmt.Sprintf("%d:%0*.*f", m, w, dec, s)
	}
	return fmt.Sprintf("%.*fs", dec, t)
}

// CursorTime formats the cursor time with enough precision for the zoom level.
func (v *View) CursorTime() string {
	dec := 1
	if v.secPerCol() < 0.05 {
		dec = 2
	}
	return v.FormatTime(v.Cursor, dec)
}

// Decimals is how many decimals to show for a channel: enough for its range,
// and no more than the log itself recorded.
func Decimals(c *datalog.Channel) int {
	lo, hi, _ := c.Range()
	span := math.Max(math.Abs(hi-lo), math.Max(math.Abs(lo), math.Abs(hi))/10)
	dec := 3
	switch {
	case span >= 100:
		dec = 0
	case span >= 10:
		dec = 1
	case span >= 1:
		dec = 2
	}
	// Look at up to 500 samples to see how many decimals the log has.
	logged := 0
	stride := max(1, len(c.Values)/500)
	for i := 0; i < len(c.Values) && logged < dec; i += stride {
		v := c.Values[i]
		if math.IsNaN(v) {
			continue
		}
		for logged < dec {
			p := math.Pow(10, float64(logged))
			if math.Abs(v*p-math.Round(v*p)) < 1e-6*math.Max(1, math.Abs(v*p)) {
				break
			}
			logged++
		}
	}
	return min(dec, logged)
}

// FormatValue formats a value with the channel's precision.
func FormatValue(c *datalog.Channel, val float64) string {
	return fmt.Sprintf("%.*f", Decimals(c), val)
}

// Format is FormatValue with the precision worked out once per channel.
func (v *View) Format(c *datalog.Channel, val float64) string {
	d, ok := v.dec[c]
	if !ok {
		d = Decimals(c)
		v.dec[c] = d
	}
	return fmt.Sprintf("%.*f", d, val)
}

func withUnit(s, unit string) string {
	if unit == "" {
		return s
	}
	return s + " " + unit
}

// yRange is the vertical scale of a channel's plot.
func (v *View) yRange(c *datalog.Channel) (lo, hi float64, ok bool) {
	if v.Auto {
		i, j := v.F.Span(v.T0, v.T1)
		lo, hi, ok = c.RangeIn(max(0, i-1), j+1)
	} else {
		lo, hi, ok = c.Range()
	}
	if !ok {
		return 0, 0, false
	}
	if hi == lo {
		pad := math.Max(math.Abs(lo)*0.1, 1)
		return lo - pad, hi + pad, true
	}
	pad := (hi - lo) * 0.04
	return lo - pad, hi + pad, true
}

// --- navigation -----------------------------------------------------------------

func (v *View) moveCursor(dt float64) {
	v.setCursor(v.Cursor + dt)
}

func (v *View) setCursor(t float64) {
	v.Cursor = math.Max(v.start, math.Min(v.end, t))
	w := v.T1 - v.T0
	switch {
	case v.Cursor < v.T0:
		v.T0 = v.Cursor
		v.T1 = v.T0 + w
	case v.Cursor > v.T1:
		v.T1 = v.Cursor
		v.T0 = v.T1 - w
	}
}

// zoom scales the window by f around time t.
func (v *View) zoom(f, t float64) {
	w := v.T1 - v.T0
	nw := math.Max(math.Min(w*f, v.end-v.start), math.Max(v.step*8, 1e-3))
	k := (t - v.T0) / w
	v.T0 = t - k*nw
	v.T1 = v.T0 + nw
	v.clampWindow()
}

func (v *View) pan(dt float64) {
	v.T0 += dt
	v.T1 += dt
	v.clampWindow()
	v.Cursor = math.Max(v.T0, math.Min(v.T1, v.Cursor))
}

func (v *View) clampWindow() {
	w := v.T1 - v.T0
	if v.T0 < v.start {
		v.T0, v.T1 = v.start, v.start+w
	}
	if v.T1 > v.end {
		v.T0, v.T1 = v.end-w, v.end
	}
	v.T0 = math.Max(v.T0, v.start)
}

// windowEnd is just past T1, so a sample exactly at the right edge counts.
func (v *View) windowEnd() float64 { return math.Nextafter(v.T1, math.Inf(1)) }

// Fit shows the whole log.
func (v *View) Fit() { v.T0, v.T1 = v.start, v.end }

// Zoomed reports whether part of the log is hidden.
func (v *View) Zoomed() bool { return v.T0 > v.start || v.T1 < v.end }

// HandleKey handles a key. used is false if the view doesn't use the key, so
// the host can. msg, if not empty, is worth showing to the user.
func (v *View) HandleKey(ev *tcell.EventKey) (used bool, msg string) {
	if v.Picking {
		v.pickerKey(ev)
		return true, ""
	}
	g := v.pendingG
	v.pendingG = false
	col := v.secPerCol()
	switch ev.Key() {
	case tcell.KeyLeft:
		v.moveCursor(-col * cond(ev.Modifiers()&tcell.ModShift != 0, 10, 1))
	case tcell.KeyRight:
		v.moveCursor(col * cond(ev.Modifiers()&tcell.ModShift != 0, 10, 1))
	case tcell.KeyUp:
		v.focusBy(-1)
	case tcell.KeyDown:
		v.focusBy(1)
	case tcell.KeyHome:
		v.setCursor(v.start)
	case tcell.KeyEnd:
		v.setCursor(v.end)
	case tcell.KeyPgUp:
		v.pan(-(v.T1 - v.T0) * 0.9)
	case tcell.KeyPgDn:
		v.pan((v.T1 - v.T0) * 0.9)
	case tcell.KeyRune:
		return v.runeKey(ev.Rune(), g, col)
	default:
		return false, ""
	}
	return true, ""
}

func (v *View) runeKey(r rune, g bool, col float64) (bool, string) {
	switch r {
	case 'h':
		v.moveCursor(-col)
	case 'l':
		v.moveCursor(col)
	case 'H':
		v.moveCursor(-col * 10)
	case 'L':
		v.moveCursor(col * 10)
	case 'j':
		v.focusBy(1)
	case 'k':
		v.focusBy(-1)
	case 'J':
		v.reorder(1)
	case 'K':
		v.reorder(-1)
	case 'g':
		if g {
			v.setCursor(v.start)
		} else {
			v.pendingG = true
		}
	case 'G':
		v.setCursor(v.end)
	case '+', '=':
		v.zoom(0.5, v.Cursor)
	case '-', '_':
		v.zoom(2, v.Cursor)
	case '0':
		v.Fit()
	case '1', '2':
		v.Mode = Mode(r - '1')
	case 'm':
		v.Mode = (v.Mode + 1) % Mode(len(ModeNames))
	case 'a':
		v.Auto = !v.Auto
		if v.Auto {
			return true, "Y axes now fit the visible window. a switches back."
		}
		return true, "Y axes now cover the whole log."
	case 'c':
		v.openPicker()
	case 'd':
		if c := v.Focused(); c != nil {
			v.toggle(v.Sel[v.Focus])
			return true, "Hid " + c.Name + ". c brings channels back."
		}
	default:
		return false, ""
	}
	return true, ""
}

func cond(b bool, yes, no float64) float64 {
	if b {
		return yes
	}
	return no
}

func (v *View) focusBy(d int) {
	if len(v.Sel) > 0 {
		v.Focus = (v.Focus + d + len(v.Sel)) % len(v.Sel)
	}
}

func (v *View) reorder(d int) {
	j := v.Focus + d
	if v.Focus < 0 || j < 0 || j >= len(v.Sel) {
		return
	}
	v.Sel[v.Focus], v.Sel[j] = v.Sel[j], v.Sel[v.Focus]
	v.Focus = j
}

// toggle shows or hides channel ci.
func (v *View) toggle(ci int) {
	for i, s := range v.Sel {
		if s == ci {
			v.Sel = append(v.Sel[:i], v.Sel[i+1:]...)
			v.Focus = max(0, min(v.Focus, len(v.Sel)-1))
			return
		}
	}
	v.Sel = append(v.Sel, ci)
	v.Focus = len(v.Sel) - 1
}

func (v *View) shown(ci int) bool {
	for _, s := range v.Sel {
		if s == ci {
			return true
		}
	}
	return false
}

// Click handles a mouse click. It reports whether the click hit the view.
func (v *View) Click(x, y int) bool {
	if v.Picking {
		return v.pickerClick(x, y)
	}
	for m, b := range v.modeBoxes {
		if b.contains(x, y) {
			v.Mode = Mode(m)
			return true
		}
	}
	if v.overview.contains(x, y) && v.overview.w > 0 {
		t := v.start + (float64(x-v.overview.x)+0.5)/float64(v.overview.w)*(v.end-v.start)
		w := v.T1 - v.T0
		v.T0, v.T1 = t-w/2, t+w/2
		v.clampWindow()
		v.Cursor = math.Max(v.T0, math.Min(v.T1, t))
		return true
	}
	for _, s := range v.strips {
		if s.plot.contains(x, y) || (x >= s.plot.x && x < s.plot.x+s.plot.w && y == s.plot.y-1) {
			v.Cursor = v.timeAt(x)
			v.Focus = s.idx
			return true
		}
	}
	return false
}

// Wheel zooms around the pointer: d < 0 zooms in, d > 0 out.
func (v *View) Wheel(x, y, d int) bool {
	if v.Picking {
		v.pickSel = max(0, min(v.pickSel+d, len(v.pickItems())-1))
		return true
	}
	if x < v.plotX || x >= v.plotX+v.plotW {
		return false
	}
	f := 0.8
	if d > 0 {
		f = 1.25
	}
	v.zoom(f, v.timeAt(x))
	return true
}

// Hints are the keys worth showing in the host's key bar.
func (v *View) Hints() [][2]string {
	if v.Picking {
		return [][2]string{{"type", "to search"}, {"↑↓", "move"}, {"Space", "show/hide"}, {"Esc", "done"}}
	}
	return [][2]string{{"h l", "cursor"}, {"+ -", "zoom"}, {"0", "fit"}, {"j k", "channel"}, {"c", "channels"}, {"1-2", "view"}}
}

// Reading is one channel's value at the cursor.
type Reading struct {
	Name, Unit, Value string
	Color             tcell.Color
	Focused, OK       bool
}

// Readings lists the shown channels with their values at the cursor.
func (v *View) Readings() []Reading {
	out := make([]Reading, 0, len(v.Sel))
	for i, ci := range v.Sel {
		c := v.F.Channels[ci]
		r := Reading{Name: c.Name, Unit: c.Unit, Color: Color(i), Focused: i == v.Focus}
		if val, ok := c.ValueAt(v.F, v.Cursor); ok {
			r.Value, r.OK = v.Format(c, val), true
		}
		out = append(out, r)
	}
	return out
}

// WindowStats summarises the focused channel over the visible window.
func (v *View) WindowStats() (lo, hi, mean string, ok bool) {
	c := v.Focused()
	if c == nil {
		return "", "", "", false
	}
	i, j := v.F.Span(v.T0, v.windowEnd())
	l, h, ok1 := c.RangeIn(i, j)
	m, ok2 := c.MeanIn(i, j)
	if !ok1 || !ok2 {
		return "", "", "", false
	}
	return v.Format(c, l), v.Format(c, h), v.Format(c, m), true
}

// Rate is the typical sample rate, in Hz, or 0 for a log without time.
func (v *View) Rate() float64 {
	if v.F.TimeSynthetic || v.step <= 0 {
		return 0
	}
	return 1 / v.step
}

// --- channel picker -----------------------------------------------------------------

type pickItem struct{ ci int }

func (v *View) openPicker() {
	v.Picking, v.pickQ, v.pickSel = true, "", 0
}

type channelNames []*datalog.Channel

func (c channelNames) String(i int) string { return c[i].Name + " " + c[i].Unit }
func (c channelNames) Len() int            { return len(c) }

func (v *View) pickItems() []pickItem {
	var out []pickItem
	if v.pickQ == "" {
		for i := range v.F.Channels {
			out = append(out, pickItem{i})
		}
		return out
	}
	for _, m := range fuzzy.FindFrom(v.pickQ, channelNames(v.F.Channels)) {
		out = append(out, pickItem{m.Index})
	}
	return out
}

func (v *View) pickerKey(ev *tcell.EventKey) {
	items := v.pickItems()
	switch ev.Key() {
	case tcell.KeyEscape:
		v.Picking = false
	case tcell.KeyEnter:
		if len(items) > 0 {
			v.toggle(items[v.pickSel].ci)
		}
	case tcell.KeyUp, tcell.KeyCtrlP:
		v.pickSel = max(0, v.pickSel-1)
	case tcell.KeyDown, tcell.KeyCtrlN, tcell.KeyTab:
		v.pickSel = min(len(items)-1, v.pickSel+1)
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if r := []rune(v.pickQ); len(r) > 0 {
			v.pickQ, v.pickSel = string(r[:len(r)-1]), 0
		}
	case tcell.KeyCtrlU:
		v.pickQ, v.pickSel = "", 0
	case tcell.KeyRune:
		if ev.Rune() == ' ' {
			if len(items) > 0 {
				v.toggle(items[v.pickSel].ci)
			}
			return
		}
		v.pickQ += string(ev.Rune())
		v.pickSel = 0
	}
	v.pickSel = max(0, min(v.pickSel, len(v.pickItems())-1))
}

func (v *View) pickerClick(x, y int) bool {
	if !v.pickBox.contains(x, y) {
		v.Picking = false
		return true
	}
	items := v.pickItems()
	if i := v.pickOff + y - v.pickRow.y; v.pickRow.contains(x, y) && i < len(items) {
		v.pickSel = i
		v.toggle(items[i].ci)
	}
	return true
}

// --- drawing --------------------------------------------------------------------

func st(f, b tcell.Color) tcell.Style { return tcell.StyleDefault.Foreground(f).Background(b) }

func put(screen tcell.Screen, x, y, w int, s string, style tcell.Style) int {
	r := []rune(s)
	if len(r) > w {
		if w <= 0 {
			return x
		}
		r = append(r[:w-1:w-1], '…')
	}
	for _, c := range r {
		screen.SetContent(x, y, c, nil, style)
		x++
	}
	return x
}

func putRight(screen tcell.Screen, x, y, w int, s string, style tcell.Style) {
	n := len([]rune(s))
	if n > w {
		put(screen, x, y, w, s, style)
		return
	}
	put(screen, x+w-n, y, n, s, style)
}

func fillBox(screen tcell.Screen, b box, style tcell.Style) {
	for y := b.y; y < b.y+b.h; y++ {
		for x := b.x; x < b.x+b.w; x++ {
			screen.SetContent(x, y, ' ', nil, style)
		}
	}
}

// Draw renders the view into the given area.
func (v *View) Draw(screen tcell.Screen, x, y, w, h int) {
	area := box{x, y, w, h}
	fillBox(screen, area, st(colText, colBG))
	v.strips = v.strips[:0]
	v.overview = box{}
	if w < 24 || h < 8 {
		put(screen, x, y, w, "Too small for charts", st(colDim, colBG))
		return
	}
	v.plotX, v.plotW = x+gutter, w-gutter
	v.drawToolbar(screen, area)
	if len(v.Sel) == 0 {
		put(screen, x, y+3, w, "No channels shown. Press c to choose some.", st(colDim, colBG))
		v.drawAxis(screen, area)
		return
	}
	switch v.Mode {
	case Overlay:
		v.drawOverlay(screen, area)
	default:
		v.drawStacked(screen, area)
	}
	v.drawCursor(screen, area)
	v.drawAxis(screen, area)
}

func (v *View) drawToolbar(screen tcell.Screen, a box) {
	x := a.x
	for m, name := range ModeNames {
		label := " " + name + " "
		style := st(colDim, colSelectLo)
		if Mode(m) == v.Mode {
			style = st(colTabFG, colAccent).Bold(true)
		}
		v.modeBoxes[m] = box{x, a.y, len([]rune(label)), 1}
		x = put(screen, x, a.y, len([]rune(label)), label, style)
	}
	dec := 0
	if v.T1-v.T0 < 10 {
		dec = 1
	}
	win := v.FormatTime(v.T0, dec) + " – " + v.FormatTime(v.T1, dec)
	if !v.Zoomed() {
		win = "whole log · " + v.FormatTime(v.end-v.start, dec)
	}
	if v.Auto {
		win = "auto y · " + win
	}
	putRight(screen, x+2, a.y, a.x+a.w-x-2, win, st(colDim, colBG))
}

func (v *View) drawStacked(screen tcell.Screen, a box) {
	top := a.y + 2
	avail := a.h - 4 // toolbar + gap above, axis + overview below
	n := min(len(v.Sel), max(1, avail/3))
	// Keep the focused strip on screen.
	v.stripOff = max(0, min(v.stripOff, len(v.Sel)-n))
	if v.Focus < v.stripOff {
		v.stripOff = v.Focus
	}
	if v.Focus >= v.stripOff+n {
		v.stripOff = v.Focus - n + 1
	}
	if n < len(v.Sel) {
		more := fmt.Sprintf(" %d–%d of %d (j k) ", v.stripOff+1, v.stripOff+n, len(v.Sel))
		put(screen, a.x+20, a.y, len(more), more, st(colInfo, colBG))
	}
	h := avail / n
	for k := range n {
		i := v.stripOff + k
		sh := h
		if k == n-1 {
			sh = avail - h*(n-1)
		}
		v.drawStrip(screen, box{a.x, top + k*h, a.w, sh}, i)
	}
}

func (v *View) drawStrip(screen tcell.Screen, b box, i int) {
	c := v.F.Channels[v.Sel[i]]
	col := Color(i)
	focused := i == v.Focus
	bg := colBG
	if focused {
		bg = colSelectLo
	}
	fillBox(screen, box{b.x, b.y, b.w, 1}, st(colText, bg))
	x := put(screen, b.x, b.y, 2, "● ", st(col, bg))
	name := st(colText, bg)
	if focused {
		name = name.Bold(true)
	}
	x = put(screen, x, b.y, b.w/2, c.Name, name)
	if val, ok := c.ValueAt(v.F, v.Cursor); ok {
		put(screen, x+2, b.y, b.x+b.w-x-2, withUnit(v.Format(c, val), c.Unit), st(col, bg).Bold(true))
	} else {
		put(screen, x+2, b.y, b.x+b.w-x-2, "no value", st(colDim, bg))
	}
	plot := box{v.plotX, b.y + 1, v.plotW, b.h - 1}
	v.strips = append(v.strips, strip{plot: plot, idx: i})
	lo, hi, ok := v.yRange(c)
	if !ok || plot.h < 1 {
		return
	}
	v.gutterLabels(screen, b.x, plot, c, lo, hi, colDim)
	cv := braille.New(plot.w, plot.h)
	v.plot(cv, c, lo, hi, col)
	cv.Draw(screen, plot.x, plot.y, colBG)
}

func (v *View) gutterLabels(screen tcell.Screen, x int, plot box, c *datalog.Channel, lo, hi float64, col tcell.Color) {
	putRight(screen, x, plot.y, gutter-1, v.Format(c, hi), st(col, colBG))
	if plot.h > 1 {
		putRight(screen, x, plot.y+plot.h-1, gutter-1, v.Format(c, lo), st(col, colBG))
	}
}

func (v *View) drawOverlay(screen tcell.Screen, a box) {
	// Legend: every channel with its value at the cursor.
	x := a.x
	for _, r := range v.Readings() {
		label := r.Name
		if r.OK {
			label += " " + withUnit(r.Value, r.Unit)
		}
		w := len([]rune(label)) + 4
		if x+w > a.x+a.w {
			put(screen, x, a.y+2, a.x+a.w-x, "…", st(colDim, colBG))
			break
		}
		bg := colBG
		if r.Focused {
			bg = colSelectLo
		}
		put(screen, x, a.y+2, 2, "● ", st(r.Color, bg))
		x = put(screen, x+2, a.y+2, w, label, st(colText, bg).Bold(r.Focused)) + 2
	}
	plot := box{v.plotX, a.y + 3, v.plotW, a.h - 5}
	if plot.h < 1 {
		return
	}
	v.strips = append(v.strips, strip{plot: plot, idx: v.Focus})
	cv := braille.New(plot.w, plot.h)
	// Draw the focused channel last, so it sits on top.
	order := make([]int, 0, len(v.Sel))
	for i := range v.Sel {
		if i != v.Focus {
			order = append(order, i)
		}
	}
	order = append(order, v.Focus)
	for _, i := range order {
		c := v.F.Channels[v.Sel[i]]
		if lo, hi, ok := v.yRange(c); ok {
			v.plot(cv, c, lo, hi, Color(i))
		}
	}
	cv.Draw(screen, plot.x, plot.y, colBG)
	if c := v.Focused(); c != nil {
		if lo, hi, ok := v.yRange(c); ok {
			v.gutterLabels(screen, a.x, plot, c, lo, hi, Color(v.Focus))
		}
	}
}

// plot draws a channel's line over the visible window into the canvas.
func (v *View) plot(cv *braille.Canvas, c *datalog.Channel, lo, hi float64, col tcell.Color) {
	pw, ph := cv.W*2, cv.H*4
	env := c.Envelope(v.F, v.T0, v.windowEnd(), pw)
	// Join samples across empty pixel columns, unless the log has a real gap.
	maxGap := int(math.Ceil(v.step * 4 / ((v.T1 - v.T0) / float64(pw))))
	last := -1
	for x := range env {
		if !env[x].OK {
			continue
		}
		if last >= 0 && x-last > 1 && x-last <= maxGap+1 {
			a, b := env[last].Last, env[x].First
			for k := last + 1; k < x; k++ {
				f := float64(k-last) / float64(x-last)
				val := a + (b-a)*f
				env[k] = datalog.Bucket{Min: val, Max: val, First: val, Last: val, OK: true}
			}
		}
		last = x
	}
	toY := func(val float64) int {
		y := (ph - 1) - int(math.Round((val-lo)/(hi-lo)*float64(ph-1)))
		return max(0, min(ph-1, y))
	}
	prev := -1
	for x, b := range env {
		if !b.OK {
			prev = -1
			continue
		}
		top, bot := toY(b.Max), toY(b.Min)
		if prev >= 0 {
			top, bot = min(top, prev), max(bot, prev)
		}
		cv.VLine(x, top, bot, col)
		prev = toY(b.Last)
	}
}

func (v *View) drawCursor(screen tcell.Screen, a box) {
	if v.Cursor < v.T0 || v.Cursor > v.T1 {
		return
	}
	cx := min(v.colAt(v.Cursor), v.plotX+v.plotW-1)
	for _, s := range v.strips {
		for y := s.plot.y; y < s.plot.y+s.plot.h; y++ {
			str, style, _ := screen.Get(cx, y)
			fgc, _, _ := style.Decompose()
			if str == "" || str == " " {
				str, fgc = "│", colBorder
			}
			screen.Put(cx, y, str, st(fgc, colSelectBG))
		}
	}
}

// drawAxis draws time labels and an overview of the whole log under the charts.
func (v *View) drawAxis(screen tcell.Screen, a box) {
	ay, oy := a.y+a.h-2, a.y+a.h-1
	span := v.T1 - v.T0
	step := niceStep(span / float64(max(1, v.plotW)) * 12)
	dec := 0
	if step < 1 && !v.F.TimeSynthetic {
		dec = 1
		if step < 0.1 {
			dec = 2
		}
	}
	// Place the cursor label first so ticks can keep clear of it.
	curL, curR, curLabel := -1, -1, ""
	if v.Cursor >= v.T0 && v.Cursor <= v.T1 {
		curLabel = " " + v.CursorTime() + " "
		n := len([]rune(curLabel))
		cx := min(v.colAt(v.Cursor), v.plotX+v.plotW-1)
		curL = max(v.plotX, min(cx-n/2, v.plotX+v.plotW-n))
		curR = curL + n
	}
	nextFree := v.plotX
	for t := math.Ceil(v.T0/step) * step; t <= v.T1+1e-9; t += step {
		x := v.colAt(t)
		label := v.FormatTime(t, dec)
		end := x + 1 + len([]rune(label))
		if x < nextFree || end > v.plotX+v.plotW {
			continue
		}
		if curLabel != "" && x < curR+1 && end > curL-1 {
			continue
		}
		screen.SetContent(x, ay, '╵', nil, st(colQuiet, colBG))
		put(screen, x+1, ay, len([]rune(label)), label, st(colDim, colBG))
		nextFree = end + 2
	}
	if curLabel != "" {
		put(screen, curL, ay, curR-curL, curLabel, st(colTabFG, colAccent).Bold(true))
	}

	// Overview: the whole log, with the visible window highlighted.
	v.overview = box{v.plotX, oy, v.plotW, 1}
	put(screen, a.x, oy, gutter-1, "log", st(colQuiet, colBG))
	total := v.end - v.start
	wx0 := v.plotX + int((v.T0-v.start)/total*float64(v.plotW))
	wx1 := v.plotX + int(math.Ceil((v.T1-v.start)/total*float64(v.plotW)))
	cx := v.plotX + int((v.Cursor-v.start)/total*float64(v.plotW-1))
	for x := v.plotX; x < v.plotX+v.plotW; x++ {
		r, style := '─', st(colQuiet, colBG)
		if x >= wx0 && x < max(wx1, wx0+1) {
			r, style = '━', st(colInfo, colBG)
		}
		for _, m := range v.Marks {
			mx0 := v.plotX + int((m.From-v.start)/total*float64(v.plotW))
			mx1 := v.plotX + int(math.Ceil((m.To-v.start)/total*float64(v.plotW)))
			if x >= mx0 && x < max(mx1, mx0+1) {
				r, style = '▀', st(m.Color, colBG)
			}
		}
		if x == cx {
			r, style = '┃', st(colAccent, colBG)
		}
		screen.SetContent(x, oy, r, nil, style)
	}
}

// niceStep rounds up to 1, 2 or 5 times a power of ten.
func niceStep(raw float64) float64 {
	if raw <= 0 || math.IsNaN(raw) || math.IsInf(raw, 0) {
		return 1
	}
	p := math.Pow(10, math.Floor(math.Log10(raw)))
	for _, m := range []float64{1, 2, 5, 10} {
		if raw <= m*p {
			return m * p
		}
	}
	return 10 * p
}

// DrawPicker draws the channel picker centred in the area, if it is open.
func (v *View) DrawPicker(screen tcell.Screen, x, y, w, h int) {
	if !v.Picking {
		return
	}
	items := v.pickItems()
	bw := min(64, w-4)
	rows := min(len(v.F.Channels), max(3, h-8))
	bh := rows + 4
	b := box{x + (w-bw)/2, y + 1, bw, bh}
	fillBox(screen, b, st(colText, colPopupBG))
	frame(screen, b)
	put(screen, b.x+2, b.y, 10, " Channels ", st(colText, colPopupBG).Bold(true))
	count := fmt.Sprintf(" %d shown ", len(v.Sel))
	putRight(screen, b.x+2, b.y, b.w-4, count, st(colDim, colPopupBG))
	q := put(screen, b.x+2, b.y+1, 2, "› ", st(colAccent, colPopupBG))
	if v.pickQ == "" {
		put(screen, q, b.y+1, b.w-6, "search channels", st(colDim, colPopupBG))
	} else {
		q = put(screen, q, b.y+1, b.w-6, v.pickQ, st(colText, colPopupBG))
		screen.SetContent(q, b.y+1, '▏', nil, st(colAccent, colPopupBG))
	}
	for xx := b.x + 1; xx < b.x+b.w-1; xx++ {
		screen.SetContent(xx, b.y+2, '─', nil, st(colQuiet, colPopupBG))
	}
	v.pickBox = b
	v.pickRow = box{b.x + 1, b.y + 3, b.w - 2, rows}
	off := max(0, v.pickSel-rows+1)
	v.pickOff = off
	for k := 0; k < rows && off+k < len(items); k++ {
		it := items[off+k]
		c := v.F.Channels[it.ci]
		ry := b.y + 3 + k
		bg := colPopupBG
		if off+k == v.pickSel {
			bg = colSelectBG
		}
		fillBox(screen, box{b.x + 1, ry, b.w - 2, 1}, st(colText, bg))
		mark, mst := "○", st(colDim, bg)
		if v.shown(it.ci) {
			mark, mst = "●", st(v.colorOf(it.ci), bg)
		}
		put(screen, b.x+2, ry, 1, mark, mst)
		put(screen, b.x+4, ry, b.w/2, c.Name, st(colText, bg))
		info := "no values"
		if lo, hi, ok := c.Range(); ok {
			info = strings.TrimSpace(v.Format(c, lo) + " – " + withUnit(v.Format(c, hi), c.Unit))
		}
		putRight(screen, b.x+b.w/2+4, ry, b.w/2-6, info, st(colDim, bg))
	}
	put(screen, b.x+2, b.y+bh-1, b.w-4, " Space shows or hides · Esc done ", st(colDim, colPopupBG))
}

func frame(screen tcell.Screen, b box) {
	s := st(colBorder, colPopupBG)
	for x := b.x + 1; x < b.x+b.w-1; x++ {
		screen.SetContent(x, b.y, '─', nil, s)
		screen.SetContent(x, b.y+b.h-1, '─', nil, s)
	}
	for y := b.y + 1; y < b.y+b.h-1; y++ {
		screen.SetContent(b.x, y, '│', nil, s)
		screen.SetContent(b.x+b.w-1, y, '│', nil, s)
	}
	screen.SetContent(b.x, b.y, '╭', nil, s)
	screen.SetContent(b.x+b.w-1, b.y, '╮', nil, s)
	screen.SetContent(b.x, b.y+b.h-1, '╰', nil, s)
	screen.SetContent(b.x+b.w-1, b.y+b.h-1, '╯', nil, s)
}
