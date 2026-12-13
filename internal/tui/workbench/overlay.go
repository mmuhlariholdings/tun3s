package workbench

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/overlay"
)

// Datalog overlay (M5, FR-LOG-3..5): o cycles a table's overlay, O opens
// its settings. The axis map is kept per table in workspace.yaml; the log,
// channels and filters are shared by every table in the session.

// Overlay modes, in the order o cycles them.
const (
	ovOff = iota
	ovHits
	ovDwell
	ovValue
	ovDeviation
	ovCount
)

var ovNames = [ovCount]string{"off", "hits", "dwell", "value", "deviation"}

// ovSettings are the overlay settings shared by every table.
type ovSettings struct {
	log           string // workspace log name; "" until one is opened
	value, target string // channels; "" for none
	filter        overlay.Filter
}

// ovState is the shell's overlay state.
type ovState struct {
	ovSettings
	l    *app.Log        // the open log, for log
	hits map[string]bool // parameter ID → the log hits it (h:), cached
	form *ovForm         // the settings dialog, while open
}

const noLogMsg = "No log in this workspace: import one with tun3s import log FILE.csv."

// defTable is the definition table behind a tab, or nil.
func (s *Shell) defTable(p *Param) *def.Table {
	if s.be == nil || p == nil || p.ID == "" {
		return nil
	}
	t, _ := s.be.s.Def.Lookup(def.ID(p.ID)).(*def.Table)
	return t
}

// overlayTab is the open table an overlay key applies to, or nil with a
// toast saying why there is none.
func (s *Shell) overlayTab() (*tab, *def.Table) {
	t := s.activeTab()
	if s.workspace() == nil {
		s.toastInfo("The datalog overlay" + needWorkspace)
		return nil, nil
	}
	if t == nil || t.ed == nil || t.cmp || s.focus != focusMain {
		s.toastInfo("Overlays go on a table: open one first.")
		return nil, nil
	}
	tb := s.defTable(t.p)
	if tb == nil {
		s.toastInfo("Overlays go on a table: open one first.")
		return nil, nil
	}
	return t, tb
}

// openOvLog opens the log the settings name, or the latest.
func (s *Shell) openOvLog() (*app.Log, error) {
	if s.ov.l != nil && s.ov.l.Name == s.ov.log {
		return s.ov.l, nil
	}
	l, err := s.workspace().OpenLog(s.ov.log)
	if err != nil {
		return nil, err
	}
	s.ov.l, s.ov.log = l, l.Name
	return l, nil
}

func (s *Shell) logError(err error) {
	if errors.Is(err, app.ErrNoLog) && len(s.workspace().Logs()) == 0 {
		s.toastInfo(noLogMsg)
		return
	}
	s.toastWarn("Can't open the log: " + err.Error() + ".")
}

// needs reports whether mode m can run with the current settings.
func (s *Shell) ovAllowed(m int) bool {
	switch m {
	case ovValue:
		return s.ov.value != ""
	case ovDeviation:
		return s.ov.value != "" && s.ov.target != ""
	}
	return true
}

// cycleOverlay is o: off → hits → dwell → value → deviation. Value and
// deviation are skipped until O names their channels. The first time a
// table without an axis map gets an overlay, the settings open (FR-LOG-3).
func (s *Shell) cycleOverlay() {
	t, tb := s.overlayTab()
	if t == nil {
		return
	}
	e := t.ed
	next := (e.ov + 1) % ovCount
	for !s.ovAllowed(next) {
		next = (next + 1) % ovCount
	}
	if next == ovOff {
		e.ov, e.ovRes = ovOff, nil
		msg := "Overlay off."
		if !s.ovAllowed(ovValue) {
			msg += " Value and deviation need a channel: O sets them."
		}
		s.toastInfo(msg)
		return
	}
	if e.ovRes == nil {
		if _, err := s.openOvLog(); err != nil {
			s.logError(err)
			return
		}
		if _, set := s.workspace().AxisRefs(tb); !set {
			s.openOverlaySettings()
			return
		}
		if !s.computeOverlay(t, tb) {
			return
		}
	}
	e.ov = next
	s.toastInfo("Overlay: " + ovNames[next] + " from " + s.ov.log + ".")
}

// computeOverlay bins the log into t's cells.
func (s *Shell) computeOverlay(t *tab, tb *def.Table) bool {
	w := s.workspace()
	l, err := s.openOvLog()
	if err != nil {
		s.logError(err)
		return false
	}
	refs, _ := w.AxisRefs(tb)
	res, err := app.Overlay(s.be.s, tb, l, app.OverlaySpec{
		Axes: refs, Value: s.ov.value, Target: s.ov.target, Filter: s.ov.filter, Assign: w.Assign(),
	})
	if err != nil {
		t.ed.ov, t.ed.ovRes = ovOff, nil
		s.toastWarn("No overlay: " + err.Error() + ". O changes the channels.")
		return false
	}
	t.ed.ovRes = res
	return true
}

// refreshOverlays recomputes every open overlay after the settings change.
func (s *Shell) refreshOverlays() {
	s.ov.hits = nil
	for _, t := range s.tabs {
		if t.ed == nil {
			continue
		}
		t.ed.ovRes = nil
		if t.ed.ov == ovOff {
			continue
		}
		if !s.ovAllowed(t.ed.ov) {
			t.ed.ov = ovHits
		}
		if tb := s.defTable(t.p); tb == nil || !s.computeOverlay(t, tb) {
			t.ed.ov = ovOff
		}
	}
	if s.nav.q != "" {
		s.nav.refresh()
	}
}

// hasHits reports whether the overlay log has samples on p's axes, for the
// h: filter. Tables with no axis map use the guessed channels.
func (s *Shell) hasHits(p *Param) bool {
	if p.Kind != KindTable || s.workspace() == nil {
		return false
	}
	if s.ov.hits == nil {
		s.ov.hits = map[string]bool{}
	}
	if h, ok := s.ov.hits[p.ID]; ok {
		return h
	}
	h := false
	if l, err := s.openOvLog(); err == nil {
		if tb := s.defTable(p); tb != nil {
			refs, _ := s.workspace().AxisRefs(tb)
			res, err := app.Overlay(s.be.s, tb, l, app.OverlaySpec{Axes: refs, Filter: s.ov.filter})
			h = err == nil && res.Used > 0
		}
	}
	s.ov.hits[p.ID] = h
	return h
}

// --- cells -------------------------------------------------------------------

// ovCell is the overlay statistics for a cell, or nil with no overlay.
func (e *tableEditor) ovCell(r, c int) *overlay.Cell {
	if e.ov == ovOff || e.ovRes == nil || r >= len(e.ovRes.Cells) || c >= len(e.ovRes.Cells[r]) {
		return nil
	}
	return &e.ovRes.Cells[r][c]
}

// ovText is a cell's text in the overlay mode: hits, seconds, a mean or a
// deviation, or "·" when no sample fell in it.
func (e *tableEditor) ovText(c *overlay.Cell) string {
	switch e.ov {
	case ovDwell:
		if c.Hits > 0 {
			return fmt.Sprintf("%.1f", c.Dwell)
		}
	case ovValue:
		if m, ok := c.Mean(); ok {
			return trimDecimals(m)
		}
	case ovDeviation:
		if d, ok := c.Deviation(); ok {
			return signed(trimDecimals(d))
		}
	default:
		if c.Hits > 0 {
			if c.Hits == float64(int(c.Hits)) {
				return strconv.Itoa(int(c.Hits))
			}
			return fmt.Sprintf("%.1f", c.Hits)
		}
	}
	return "·"
}

// trimDecimals shows a mean with one decimal, or none when it is whole.
func trimDecimals(v float64) string {
	s := fmt.Sprintf("%.1f", v)
	return strings.TrimSuffix(s, ".0")
}

// ovSummary is the focused cell's overlay figure for the status line.
func (e *tableEditor) ovSummary() string {
	c := e.ovCell(e.row, e.col)
	if c == nil {
		return ""
	}
	switch e.ov {
	case ovDwell:
		return fmt.Sprintf("%.1f s here", c.Dwell)
	case ovValue:
		if m, ok := c.Mean(); ok {
			return "mean " + trimDecimals(m)
		}
	case ovDeviation:
		if d, ok := c.Deviation(); ok {
			return "deviation " + signed(trimDecimals(d))
		}
	default:
		return e.ovText(c) + " hits"
	}
	return "no samples"
}

// inspectOverlay adds the focused cell's overlay statistics.
func inspectOverlay(pn *pen, e *tableEditor, log string) {
	c := e.ovCell(e.row, e.col)
	if c == nil {
		return
	}
	res := e.ovRes
	pn.heading("Overlay · " + ovNames[e.ov])
	pn.kv("Log", log, fg(colText))
	pn.kv("Hits", trimFloat(c.Hits), fg(colText).Bold(true))
	pn.kv("Dwell", fmt.Sprintf("%.1f s", c.Dwell), fg(colText))
	if m, ok := c.Mean(); ok {
		sd, _ := c.StdDev()
		pn.kv(res.Value, trimDecimals(m)+" ± "+trimDecimals(sd), fg(colText))
	}
	if d, ok := c.Deviation(); ok {
		pn.kv("Deviation", signed(trimDecimals(d)), fg(colAccent))
	}
	pn.kv("Used", strconv.Itoa(res.Used), fg(colDim))
	pn.kv("Clamped", strconv.Itoa(res.Clamped)+" outside the axes", fg(colDim))
	if res.Filtered > 0 {
		pn.kv("Filtered", strconv.Itoa(res.Filtered), fg(colDim))
	}
}

// --- settings dialog (O) -------------------------------------------------------

// Fields of the overlay settings, top to bottom.
const (
	fLog = iota
	fX
	fY
	fValue
	fTarget
	fFrom
	fTo
	fGear
	fThrottle
	fSteady
	fAssign
	fCount
)

var fLabels = [fCount]string{"Log", "X axis", "Y axis", "Value", "Target", "From (s)", "To (s)", "Gear", "Min throttle", "Steady (rpm/s)", "Cells"}

// numeric fields are typed; the others pick from a list with ← →.
var fSteps = map[int]float64{fFrom: 1, fTo: 1, fThrottle: 5, fSteady: 50}

var fBlank = map[int]string{fFrom: "start", fTo: "end", fThrottle: "off", fSteady: "off"}

type ovForm struct {
	t     *tab
	tb    *def.Table
	logs  []string
	l     *app.Log
	oneD  bool
	vals  [fCount]string
	field int
}

// openOverlaySettings is O: the log, axis channels, value and target,
// filters and cell assignment for the open table.
func (s *Shell) openOverlaySettings() {
	t, tb := s.overlayTab()
	if t == nil {
		return
	}
	w := s.workspace()
	logs := w.Logs()
	if len(logs) == 0 {
		s.toastInfo(noLogMsg)
		return
	}
	l, err := s.openOvLog()
	if err != nil {
		s.logError(err)
		return
	}
	refs, _ := w.AxisRefs(tb)
	f := &ovForm{t: t, tb: tb, logs: logs, l: l, oneD: refs.Y == "" && t.p.Rows() == 1}
	num := func(v float64) string {
		if v == 0 {
			return ""
		}
		return trimFloat(v)
	}
	gear := "any"
	if s.ov.filter.Gear > 0 {
		gear = strconv.Itoa(s.ov.filter.Gear)
	}
	f.vals = [fCount]string{
		fLog: l.Name, fX: refs.X, fY: refs.Y, fValue: orNone(s.ov.value), fTarget: orNone(s.ov.target),
		fFrom: num(s.ov.filter.From), fTo: num(s.ov.filter.To), fGear: gear,
		fThrottle: num(s.ov.filter.MinThrottle), fSteady: num(s.ov.filter.SteadyRate),
		fAssign: w.Assign().String(),
	}
	if f.vals[fX] == "" {
		f.field = fX
	}
	s.ov.form = f
	s.input = inputOverlay
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func (f *ovForm) visible(i int) bool { return i != fY || !f.oneD }

// choices lists a pick field's options; nil for a typed field.
func (f *ovForm) choices(i int) []string {
	refs := f.l.Refs()
	switch i {
	case fLog:
		return f.logs
	case fX, fY:
		return refs
	case fValue, fTarget:
		return append([]string{"none"}, refs...)
	case fGear:
		return []string{"any", "1", "2", "3", "4", "5", "6", "7", "8"}
	case fAssign:
		return []string{overlay.Nearest.String(), overlay.Bilinear.String()}
	}
	return nil
}

func (f *ovForm) move(d int) {
	for i := f.field + d; i >= 0 && i < fCount; i += d {
		if f.visible(i) {
			f.field = i
			return
		}
	}
}

// step moves a pick field through its options, or a typed field by its step.
func (f *ovForm) step(d int) {
	i := f.field
	if ch := f.choices(i); ch != nil {
		if len(ch) == 0 {
			return
		}
		k := slices.Index(ch, f.vals[i])
		f.vals[i] = ch[(k+d+len(ch))%len(ch)]
		if i == fLog {
			f.l = nil // reopened in overlayKey
		}
		return
	}
	v, _ := strconv.ParseFloat(f.vals[i], 64)
	v = max(0, v+float64(d)*fSteps[i])
	f.vals[i] = ""
	if v != 0 {
		f.vals[i] = trimFloat(v)
	}
}

func (s *Shell) overlayKey(ev *tcell.EventKey) {
	f := s.ov.form
	switch ev.Key() {
	case tcell.KeyEscape:
		s.closeOverlaySettings()
		return
	case tcell.KeyEnter:
		s.applyOverlaySettings()
		return
	case tcell.KeyUp, tcell.KeyBacktab:
		f.move(-1)
	case tcell.KeyDown, tcell.KeyTab:
		f.move(1)
	case tcell.KeyLeft:
		f.step(-1)
	case tcell.KeyRight:
		f.step(1)
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if f.choices(f.field) == nil {
			r := []rune(f.vals[f.field])
			if len(r) > 0 {
				f.vals[f.field] = string(r[:len(r)-1])
			}
		}
	case tcell.KeyRune:
		r := ev.Rune()
		switch {
		case f.choices(f.field) == nil && (r >= '0' && r <= '9' || r == '.'):
			f.vals[f.field] += string(r)
		case r == 'j':
			f.move(1)
		case r == 'k':
			f.move(-1)
		case r == 'h':
			f.step(-1)
		case r == 'l':
			f.step(1)
		}
	default:
	}
	if f.l == nil {
		l, err := s.workspace().OpenLog(f.vals[fLog])
		if err != nil {
			s.toastWarn("Can't open " + f.vals[fLog] + ": " + err.Error() + ".")
			s.closeOverlaySettings()
			return
		}
		f.l = l
	}
}

func (s *Shell) closeOverlaySettings() {
	s.ov.form = nil
	s.input = inputNone
}

// applyOverlaySettings stores the axis map and assignment in the workspace
// (committed with the next revision), keeps the rest for the session and
// shows the overlay.
func (s *Shell) applyOverlaySettings() {
	f := s.ov.form
	w := s.workspace()
	var nums [fCount]float64
	for i := range fSteps {
		if f.vals[i] == "" {
			continue
		}
		v, err := strconv.ParseFloat(f.vals[i], 64)
		if err != nil {
			s.toastWarn(fLabels[i] + ": " + f.vals[i] + " is not a number.")
			f.field = i
			return
		}
		nums[i] = v
	}
	if f.vals[fX] == "" || !f.oneD && f.vals[fY] == "" {
		s.toastWarn("Choose a channel for each axis.")
		return
	}
	if nums[fTo] != 0 && nums[fTo] <= nums[fFrom] {
		s.toastWarn("To must be after From.")
		f.field = fTo
		return
	}
	if f.vals[fTarget] != "none" && f.vals[fValue] == "none" {
		s.toastWarn("A target needs a value channel to compare it with.")
		f.field = fValue
		return
	}
	refs := app.AxisRefs{X: f.vals[fX]}
	if !f.oneD {
		refs.Y = f.vals[fY]
	}
	if old, set := w.AxisRefs(f.tb); !set || old != refs {
		if err := w.SetAxisRefs(f.tb.ID, refs); err != nil {
			s.toastWarn("Not saved: " + err.Error() + ".")
			return
		}
	}
	assign := overlay.Nearest
	if f.vals[fAssign] == overlay.Bilinear.String() {
		assign = overlay.Bilinear
	}
	if assign != w.Assign() {
		if err := w.SetAssign(assign); err != nil {
			s.toastWarn("Not saved: " + err.Error() + ".")
			return
		}
	}
	gear, _ := strconv.Atoi(f.vals[fGear]) // "any" → 0
	none := func(v string) string {
		if v == "none" {
			return ""
		}
		return v
	}
	s.ov.ovSettings = ovSettings{
		log: f.l.Name, value: none(f.vals[fValue]), target: none(f.vals[fTarget]),
		filter: overlay.Filter{From: nums[fFrom], To: nums[fTo], Gear: gear, MinThrottle: nums[fThrottle], SteadyRate: nums[fSteady]},
	}
	s.ov.l = f.l
	t := f.t
	s.closeOverlaySettings()
	if t.ed.ov == ovOff {
		t.ed.ov = ovHits
	}
	s.refreshOverlays()
	if t.ed.ov != ovOff {
		s.toastInfo("Overlay: " + ovNames[t.ed.ov] + " from " + s.ov.log + ". o cycles the modes; the axis map is saved with the next revision.")
	}
}

func (s *Shell) drawOverlaySettings(screen tcell.Screen, area rect) {
	f := s.ov.form
	rows := 0
	for i := range fCount {
		if f.visible(i) {
			rows++
		}
	}
	r := s.dialog(screen, area, "Overlay · "+f.t.p.Name, rows+5)
	bg := fgbg(colText, colPopupBG)
	note := "Profile " + f.l.Profile.Name
	if f.l.Profile.Unverified {
		note += " (unverified: check the channels)"
	}
	putStr(screen, r.x+2, r.y+1, r.w-4, note, fgbg(colDim, colPopupBG), tview.AlignLeft)
	y := r.y + 2
	const labelW = 16
	for i := range fCount {
		if !f.visible(i) {
			continue
		}
		if y >= r.y+r.h-2 {
			break
		}
		lst, vst := fgbg(colDim, colPopupBG), bg
		v := f.vals[i]
		if v == "" {
			v, vst = fBlank[i], fgbg(colQuiet, colPopupBG)
		}
		if f.choices(i) != nil {
			v = "‹ " + v + " ›"
		}
		if i == f.field {
			lst = fgbg(colAccent, colPopupBG).Bold(true)
			vst = fgbg(colTabFG, colAccent).Bold(true)
			if f.choices(i) == nil {
				v = f.vals[i] + "▏"
			}
		}
		putStr(screen, r.x+2, y, labelW, fLabels[i], lst, tview.AlignLeft)
		putStr(screen, r.x+2+labelW, y, r.w-4-labelW, " "+v+" ", vst, tview.AlignLeft)
		y++
	}
	putStr(screen, r.x+2, r.y+r.h-2, r.w-4, "↑↓ field · ←→ choose · type numbers · Enter apply · Esc cancel", fgbg(colDim, colPopupBG), tview.AlignLeft)
}
