// Package workbench is the tun3s TUI (ADR-0017): a navigator, tabs of open
// parameters and an inspector, drawn on tcell inside one tview primitive.
//
// It draws a Dataset, a view model of parameters with their current and stock
// values. FromSession builds one from an app.Session (tun3s open); Sample builds
// a synthetic one for tun3s demo, so the workbench can be tried without files.
package workbench

import (
	"fmt"
	"math"
	"sort"

	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
)

// Kind is the kind of a parameter.
type Kind int

// Parameter kinds.
const (
	KindTable Kind = iota
	KindScalar
	KindFlag
	KindLog     // a datalog, opened in the log viewer
	kindHistory // a revisions or diff tab; never in the parameter list
	kindLearn   // the help centre tab
)

func (k Kind) String() string {
	switch k {
	case KindTable:
		return "table"
	case KindScalar:
		return "scalar"
	case KindLog:
		return "log"
	case kindHistory:
		return "history"
	case kindLearn:
		return "help"
	default:
		return "flag"
	}
}

// Axis is a table axis with fixed breakpoints. Labels, when set, replace the
// numbers as the text shown for each breakpoint.
type Axis struct {
	Name   string
	Unit   string
	Values []float64
	Labels []string
}

// Len is the number of breakpoints.
func (a Axis) Len() int { return max(len(a.Values), len(a.Labels)) }

// Label is the text for breakpoint i.
func (a Axis) Label(i int) string {
	if i < len(a.Labels) {
		return a.Labels[i]
	}
	if i < len(a.Values) {
		return trimFloat(a.Values[i])
	}
	return ""
}

// Param is one sample parameter. Tables use X, Y, Stock and Cur; scalars use
// StockVal and CurVal; flags use StockOn and CurOn.
type Param struct {
	ID       string // definition ID; empty in the demo
	Name     string
	Category string
	Kind     Kind
	Unit     string
	Desc     string
	Addr     uint32
	Layout   string
	Equation string
	Decimals int
	Min, Max float64

	X, Y       Axis
	Stock, Cur [][]float64 // [row][col]

	StockVal, CurVal float64

	Mask           uint32
	StockOn, CurOn bool

	Log *datalog.Frame // for KindLog

	// Read from a real ROM (FromSession); zero in the demo.
	ReadOnly         string      // why the value can't be written, or ""
	Err              string      // why the parameter couldn't be read, or ""
	CurRaw, StockRaw float64     // raw scalar value, or a flag's raw element
	CurRawGrid       [][]float64 // raw table cells
	StockRawGrid     [][]float64
	Start, End       int64      // smallest byte range holding the parameter
	Ranges           [][2]int64 // the exact byte ranges [start, end), for the hex view
	Locked           bool       // edits are refused (FR-ED-5)

	Explain *explain.Explanation // what it probably is; see explanation()
}

// HasRaw reports whether raw values are available.
func (p *Param) HasRaw() bool {
	if p.Kind == KindTable {
		return p.CurRawGrid != nil
	}
	return p.ID != "" && p.Err == ""
}

// Rows and Cols give a table's size.
func (p *Param) Rows() int { return len(p.Cur) }

// Cols gives the number of columns of a table.
func (p *Param) Cols() int {
	if len(p.Cur) == 0 {
		return 0
	}
	return len(p.Cur[0])
}

// Dims returns "rows×cols" for tables and "-" otherwise.
func (p *Param) Dims() string {
	if p.Kind != KindTable {
		return "-"
	}
	return fmt.Sprintf("%d×%d", p.Rows(), p.Cols())
}

// ChangedCells counts cells that differ from stock (1 for a changed scalar or flag).
func (p *Param) ChangedCells() int {
	switch p.Kind {
	case KindScalar:
		if p.CurVal != p.StockVal {
			return 1
		}
	case KindFlag:
		if p.CurOn != p.StockOn {
			return 1
		}
	case KindTable:
		n := 0
		for r := range p.Cur {
			for c := range p.Cur[r] {
				if p.Cur[r][c] != p.Stock[r][c] {
					n++
				}
			}
		}
		return n
	}
	return 0
}

// Modified reports whether the parameter differs from stock.
func (p *Param) Modified() bool { return p.ChangedCells() > 0 }

// MaxDelta is the largest absolute change from stock.
func (p *Param) MaxDelta() float64 {
	switch p.Kind {
	case KindScalar:
		return math.Abs(p.CurVal - p.StockVal)
	case KindTable:
		m := 0.0
		for r := range p.Cur {
			for c := range p.Cur[r] {
				m = math.Max(m, math.Abs(p.Cur[r][c]-p.Stock[r][c]))
			}
		}
		return m
	}
	return 0
}

// Format formats a value with the parameter's decimals.
func (p *Param) Format(v float64) string {
	return fmt.Sprintf("%.*f", p.Decimals, v)
}

// Dataset is a whole sample session. Field names follow the words tuners use
// (ROM, stock, revision); the domain model's names are in SPEC §5.
type Dataset struct {
	Vehicle    string // workspace
	Definition string // XDF
	ROM        string // working image
	Stock      string // baseline
	Revision   string
	Checksum   string
	Params     []*Param

	Demo       bool   // synthetic sample data (tun3s demo)
	Launcher   bool   // no session yet: start a workspace or open files
	ROMBytes   []byte // the ROM, for the hex view; nil in the demo
	StockBytes []byte // the stock ROM; nil without one
}

// Categories returns the sorted category names.
func (d *Dataset) Categories() []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range d.Params {
		if !seen[p.Category] {
			seen[p.Category] = true
			out = append(out, p.Category)
		}
	}
	sort.Strings(out)
	return out
}

// Find returns the parameter with the given name, or nil.
func (d *Dataset) Find(name string) *Param {
	for _, p := range d.Params {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// --- sample data ---------------------------------------------------------

var (
	rpm8   = []float64{1000, 1500, 2000, 2500, 3000, 3500, 4000, 4500}
	rpm16  = []float64{800, 1200, 1600, 2000, 2400, 2800, 3200, 3600, 4000, 4400, 4800, 5200, 5600, 6000, 6400, 6800}
	load8  = []float64{20, 40, 60, 80, 100, 120, 140, 160}
	load12 = []float64{10, 20, 30, 40, 50, 60, 80, 100, 120, 140, 160, 180}
	gears  = []float64{1, 2, 3, 4, 5, 6, 7, 8}
	pedal  = []float64{0, 5, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100}
	cltC   = []float64{-20, -10, 0, 10, 20, 40, 60, 80, 90, 100}
)

func smoothstep(a, b, x float64) float64 {
	t := math.Max(0, math.Min(1, (x-a)/(b-a)))
	return t * t * (3 - 2*t)
}

func grid(y, x []float64, f func(y, x float64) float64) [][]float64 {
	g := make([][]float64, len(y))
	for r, yv := range y {
		g[r] = make([]float64, len(x))
		for c, xv := range x {
			g[r][c] = f(yv, xv)
		}
	}
	return g
}

func copyGrid(g [][]float64) [][]float64 {
	out := make([][]float64, len(g))
	for r := range g {
		out[r] = append([]float64(nil), g[r]...)
	}
	return out
}

func roundTo(v float64, dec int) float64 {
	p := math.Pow(10, float64(dec))
	return math.Round(v*p) / p
}

// table builds a table parameter whose current values equal stock, then
// applies edit to the current copy.
func table(name, cat, unit, desc string, dec int, y, x Axis, f func(y, x float64) float64, edit func(cur [][]float64)) *Param {
	stock := grid(y.Values, x.Values, func(a, b float64) float64 { return roundTo(f(a, b), dec) })
	cur := copyGrid(stock)
	if edit != nil {
		edit(cur)
		for r := range cur {
			for c := range cur[r] {
				cur[r][c] = roundTo(cur[r][c], dec)
			}
		}
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, row := range stock {
		for _, v := range row {
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
	}
	return &Param{
		Name: name, Category: cat, Kind: KindTable, Unit: unit, Desc: desc, Decimals: dec,
		X: x, Y: y, Stock: stock, Cur: cur, Min: math.Floor(lo * 0.5), Max: math.Ceil(hi * 1.5),
		Layout: "u16 LE, row-major", Equation: "X*0.1",
	}
}

func scalar(name, cat, unit, desc string, dec int, stock, cur float64) *Param {
	return &Param{
		Name: name, Category: cat, Kind: KindScalar, Unit: unit, Desc: desc, Decimals: dec,
		StockVal: stock, CurVal: cur, Min: 0, Max: math.Max(stock, cur) * 2,
		Layout: "u16 BE", Equation: "X",
	}
}

func flagParam(name, cat, desc string, mask uint32, stock, cur bool) *Param {
	return &Param{
		Name: name, Category: cat, Kind: KindFlag, Desc: desc, Mask: mask,
		StockOn: stock, CurOn: cur, Layout: "u8", Equation: "-",
	}
}

// addCells adds pct percent to cells in rows r0..r1 and columns c0..c1 (inclusive).
func addPct(r0, r1, c0, c1 int, pct float64) func([][]float64) {
	return func(g [][]float64) {
		for r := r0; r <= r1 && r < len(g); r++ {
			for c := c0; c <= c1 && c < len(g[r]); c++ {
				g[r][c] *= 1 + pct/100
			}
		}
	}
}

func addAbs(r0, r1, c0, c1 int, d float64) func([][]float64) {
	return func(g [][]float64) {
		for r := r0; r <= r1 && r < len(g); r++ {
			for c := c0; c <= c1 && c < len(g[r]); c++ {
				g[r][c] += d
			}
		}
	}
}

// boost is the same synthetic boost surface as the website's heatmap.
func boost(rpm, load float64) float64 {
	spool := math.Max(0, math.Min(1, (rpm-600)/2600))
	taper := 1.0
	if rpm > 3800 {
		taper = 1 - (rpm-3800)/3500
	}
	return 1013 + 1350*math.Pow(load/160, 1.25)*spool*taper
}

// Sample returns the demo dataset. All values are synthetic.
func Sample() *Dataset {
	rpmAx := func(v []float64) Axis { return Axis{Name: "rpm", Unit: "rpm", Values: v} }
	loadAx := func(v []float64) Axis { return Axis{Name: "load", Unit: "%", Values: v} }
	one := Axis{Name: "", Values: []float64{0}}

	ps := []*Param{
		// Boost
		table("Boost target", "Boost", "hPa", "Requested manifold pressure by engine speed and load.", 0,
			rpmAx(rpm8), loadAx(load8), boost, addPct(3, 6, 4, 7, 3)),
		table("Boost limit by gear", "Boost", "hPa", "Upper boost limit per gear.", 0,
			one, Axis{Name: "gear", Values: gears}, func(_, g float64) float64 { return 1800 + 90*math.Min(g, 5) }, nil),
		table("Wastegate duty base", "Boost", "%", "Base wastegate duty cycle before closed-loop correction.", 1,
			rpmAx(rpm16), loadAx(load12), func(r, l float64) float64 {
				return 8 + 72*smoothstep(10, 180, l)*smoothstep(1000, 3600, r)*(1-0.25*smoothstep(4800, 6800, r))
			}, nil),
		table("Wastegate P gain", "Boost", "-", "Proportional gain of the boost controller.", 2,
			one, rpmAx(rpm8), func(_, r float64) float64 { return 0.4 + 0.5*smoothstep(1000, 4500, r) }, nil),

		// Fuel
		table("Lambda target", "Fuel", "λ", "Target lambda by engine speed and load.", 3,
			rpmAx(rpm16), loadAx(load12), func(r, l float64) float64 {
				return 1.0 - 0.18*smoothstep(90, 180, l)*smoothstep(2000, 6000, r)
			}, addAbs(10, 15, 9, 11, -0.02)),
		table("Injector dead time", "Fuel", "ms", "Injector opening delay by battery voltage.", 3,
			one, Axis{Name: "voltage", Unit: "V", Values: []float64{8, 9, 10, 11, 12, 13, 14, 15}},
			func(_, v float64) float64 { return 0.35 + 2.2*math.Exp(-(v-8)/2.4) }, nil),
		table("Fuel pressure target", "Fuel", "bar", "High-pressure fuel rail target.", 0,
			rpmAx(rpm8), loadAx(load8), func(r, l float64) float64 { return 50 + 150*smoothstep(20, 160, l)*smoothstep(1000, 4000, r) }, nil),

		// Ignition
		table("Ignition timing main", "Ignition", "°", "Main spark advance before knock correction.", 1,
			rpmAx(rpm16), loadAx(load12), func(r, l float64) float64 {
				return 38 - 30*smoothstep(10, 180, l) + 6*smoothstep(800, 3200, r) - 3*smoothstep(4400, 6800, r)
			}, addAbs(6, 11, 6, 9, 1)),
		table("Ignition timing cold", "Ignition", "°", "Spark advance offset while the engine is cold.", 1,
			one, Axis{Name: "coolant", Unit: "°C", Values: cltC}, func(_, t float64) float64 { return -6 + 6*smoothstep(-20, 80, t) }, nil),
		table("Knock retard limit", "Ignition", "°", "Maximum knock retard per cylinder event.", 1,
			one, rpmAx(rpm8), func(_, r float64) float64 { return 6 + 3*smoothstep(1000, 4500, r) }, nil),

		// Torque
		table("Torque limit (driver)", "Torque", "Nm", "Driver-demand torque limit by gear and engine speed.", 0,
			Axis{Name: "gear", Values: gears}, rpmAx(rpm8), func(g, r float64) float64 {
				return 300 + 220*smoothstep(1000, 3000, r)*math.Min(1, g/3)
			}, nil),
		table("Torque request map", "Torque", "%", "Pedal position to torque request.", 1,
			rpmAx(rpm8), Axis{Name: "pedal", Unit: "%", Values: pedal}, func(r, p float64) float64 {
				return math.Min(100, p*(0.8+0.25*smoothstep(1000, 3000, r)))
			}, nil),

		// Idle
		table("Idle speed target", "Idle", "rpm", "Idle speed by coolant temperature.", 0,
			one, Axis{Name: "coolant", Unit: "°C", Values: cltC}, func(_, t float64) float64 { return 1150 - 450*smoothstep(-20, 80, t) }, nil),

		// Limits (scalars)
		scalar("Rev limiter", "Limits", "rpm", "Fuel cut engine speed.", 0, 6800, 7000),
		scalar("Rev limiter (launch)", "Limits", "rpm", "Engine speed held during launch control.", 0, 4000, 4000),
		scalar("Speed limiter", "Limits", "km/h", "Vehicle speed limit.", 0, 250, 250),
		scalar("Boost cut threshold", "Limits", "hPa", "Manifold pressure that triggers a fuel cut.", 0, 2600, 2700),
		scalar("Max coolant temp", "Limits", "°C", "Coolant temperature for power reduction.", 0, 118, 118),
		scalar("Max intake air temp", "Limits", "°C", "Intake air temperature for power reduction.", 0, 65, 65),
		scalar("Idle speed (warm)", "Idle", "rpm", "Warm idle speed.", 0, 700, 700),
		scalar("Throttle response", "Torque", "-", "Torque request filter constant.", 2, 0.35, 0.25),
		scalar("Knock sensitivity", "Ignition", "-", "Knock detection threshold factor.", 2, 1.00, 1.00),
		scalar("Injector flow rate", "Fuel", "cc/min", "Static injector flow.", 0, 960, 960),

		// Flags
		flagParam("Launch control", "Limits", "Enable launch control.", 0x01, false, true),
		flagParam("Flat-foot shifting", "Limits", "Allow shifting at full throttle.", 0x80, false, false),
		flagParam("Rev-matching on downshift", "Torque", "Blip the throttle on downshift.", 0x0100, true, true),
		flagParam("Knock adaptation", "Ignition", "Learn knock corrections.", 0x01, true, true),
		flagParam("Cold-start idle raise", "Idle", "Raise idle speed while cold.", 0x80, true, true),
	}
	for i, p := range ps {
		p.Addr = 0x40000 + uint32(i)*0x220 //nolint:gosec // small synthetic index
		if p.Kind == KindFlag {
			p.Layout = "u8 bitmask"
		}
	}
	ps = append(ps, &Param{
		Name: "3rd gear pull", Category: "Logs", Kind: KindLog, Log: sampleLog(),
		Desc: "Synthetic datalog: idle, a drive away, a full-throttle pull in 3rd and a coast back to idle.",
	})
	return &Dataset{
		Demo:       true,
		Vehicle:    "Demo car",
		Definition: "demo.xdf",
		ROM:        "tune.bin",
		Stock:      "stock.bin",
		Revision:   "r3 · Stage 1 boost",
		Checksum:   "fixed by flash tool",
		Params:     ps,
	}
}

// hasLogs reports whether the dataset holds a datalog.
func (d *Dataset) hasLogs() bool {
	for _, p := range d.Params {
		if p.Kind == KindLog {
			return true
		}
	}
	return false
}

// logOnly reports whether the session holds logs but no ROM (tun3s log FILE).
func (d *Dataset) logOnly() bool { return d.ROM == "" && d.Definition == "" && !d.Launcher }

// LogDataset is a session with one imported log and nothing else.
func LogDataset(f *datalog.Frame) *Dataset {
	return &Dataset{Params: []*Param{{
		Name: f.Name, Category: "Logs", Kind: KindLog, Log: f,
		Desc: "Imported datalog. tun3s only reads the file; it never changes it.",
	}}}
}
