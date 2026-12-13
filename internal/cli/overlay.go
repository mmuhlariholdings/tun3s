package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/overlay"
	"github.com/mmuhlariholdings/tun3s/internal/core/values"
)

// --- import log --------------------------------------------------------------

func newImportLogCmd(cfg *config) *cobra.Command {
	var profile string
	var maps []string
	cmd := &cobra.Command{
		Use:   "log FILE.csv",
		Short: "Copy a datalog into the workspace and map its columns",
		Long: `Copy a datalog CSV into logs/ (read-only) and commit it.

A mapping profile names the semantic channels (rpm, load, boost_actual,
boost_target, throttle, gear, ...) that overlays and filters use. tun3s
picks the profile that maps the most columns, or --profile names one:
generic, mhd, ds1, or your own in the profiles folder of the config
directory. --map CHANNEL=COLUMN maps a channel the profile misses; the
workspace keeps it for every log.`,
		Example: `  tun3s import log pull.csv
  tun3s import log pull.csv --profile mhd --map boost_target="Boost Setpoint"`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			w, err := cfg.importWorkspace(cmd)
			if err != nil {
				return err
			}
			overrides := map[string]string{}
			for _, m := range maps {
				sem, col, ok := strings.Cut(m, "=")
				if !ok || strings.TrimSpace(sem) == "" || strings.TrimSpace(col) == "" {
					return fmt.Errorf("--map %q: use CHANNEL=COLUMN", m)
				}
				overrides[strings.TrimSpace(sem)] = strings.TrimSpace(col)
			}
			rev, l, err := w.ImportLog(args[0], profile, overrides)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "%s  %s\n", rev.Short(), rev.Message)
			printMapping(out, l)
			return nil
		},
	}
	cmd.Flags().StringVar(&profile, "profile", "", "mapping profile: generic, mhd, ds1 or one of yours")
	cmd.Flags().StringArrayVar(&maps, "map", nil, "map a semantic channel to a column: CHANNEL=COLUMN (repeatable)")
	return cmd
}

func printMapping(out io.Writer, l *app.Log) {
	note := ""
	if l.Profile.Unverified {
		note = " (unverified: check the mapping against your log)"
	}
	fmt.Fprintf(out, "%d samples, %d channels, profile %s%s\n", l.Frame.Len(), len(l.Frame.Channels), l.Profile.Name, note)
	for _, m := range l.Mapped() {
		fmt.Fprintln(out, "  "+m)
	}
	if miss := l.Missing(); len(miss) > 0 {
		fmt.Fprintf(out, "not found: %s\n", strings.Join(miss, ", "))
		fmt.Fprintln(out, "map one with tun3s import log FILE --map CHANNEL=COLUMN, or in a profile of your own")
	}
}

// --- overlay -------------------------------------------------------------------

type overlayFlags struct {
	log, mode, x, y, value, target string
	filter                         overlay.Filter
	bilinear, remember, asJSON     bool
}

func newOverlayCmd(cfg *config) *cobra.Command {
	var o overlayFlags
	cmd := &cobra.Command{
		Use:   "overlay TABLE",
		Short: "Show how a datalog falls on a table's cells",
		Long: `Bin a workspace datalog into a table's cells (ARCHITECTURE §7) and print
one of four views:

  hits       samples per cell
  dwell      seconds spent in each cell
  value      mean of --value per cell
  deviation  mean of --value minus --target per cell

The axes follow the table's axis map in workspace.yaml. Unset, tun3s
guesses from the axis units (rpm, %, hPa, ...) and says so; --x and --y
choose, and --remember stores them. Channels are semantic names (rpm,
load, boost_actual) or column names.`,
		Example: `  tun3s overlay "Boost target" --value boost_actual --target boost_target
  tun3s overlay "Boost target" --x load --y rpm --remember --gear 3 --steady 300`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runOverlay(cmd, cfg, args[0], &o) },
	}
	f := cmd.Flags()
	f.StringVar(&o.log, "log", "", "workspace log (default: the latest import)")
	f.StringVar(&o.mode, "mode", "", "hits, dwell, value or deviation (default: deviation with --target, value with --value, else hits)")
	f.StringVar(&o.x, "x", "", "channel for the x axis")
	f.StringVar(&o.y, "y", "", "channel for the y axis")
	f.StringVar(&o.value, "value", "", "channel to average per cell")
	f.StringVar(&o.target, "target", "", "channel to subtract from --value")
	f.Float64Var(&o.filter.From, "from", 0, "first second of the log to use")
	f.Float64Var(&o.filter.To, "to", 0, "last second of the log to use")
	f.Float64Var(&o.filter.MinThrottle, "min-throttle", 0, "keep samples with throttle at least this")
	f.IntVar(&o.filter.Gear, "gear", 0, "keep samples in this gear")
	f.Float64Var(&o.filter.SteadyRate, "steady", 0, "keep steady samples: rpm changing at most this per second")
	f.BoolVar(&o.bilinear, "bilinear", false, "split samples between neighbouring cells (default: the workspace's, else nearest)")
	f.BoolVar(&o.remember, "remember", false, "store --x and --y as the table's axis map")
	f.BoolVar(&o.asJSON, "json", false, "print JSON")
	return cmd
}

var overlayModes = []string{"hits", "dwell", "value", "deviation"}

func runOverlay(cmd *cobra.Command, cfg *config, ref string, o *overlayFlags) error {
	w, s, err := cfg.session(cmd)
	if err != nil {
		return err
	}
	p, err := s.Find(ref)
	if err != nil {
		return err
	}
	t, ok := p.(*def.Table)
	if !ok {
		return fmt.Errorf("%s: %w", p.Base().Title, app.ErrNotTable)
	}
	mode := o.mode
	switch {
	case mode == "" && o.target != "":
		mode = "deviation"
	case mode == "" && o.value != "":
		mode = "value"
	case mode == "":
		mode = "hits"
	}
	if !contains(overlayModes, mode) {
		return fmt.Errorf("--mode %q: use %s", mode, strings.Join(overlayModes, ", "))
	}
	if mode == "value" && o.value == "" || mode == "deviation" && (o.value == "" || o.target == "") {
		return fmt.Errorf("--mode %s needs --value%s", mode, map[bool]string{true: " and --target", false: ""}[mode == "deviation"])
	}
	l, err := w.OpenLog(o.log)
	if err != nil {
		return err
	}
	axes, set := w.AxisRefs(t)
	if o.x != "" || o.y != "" {
		if o.x != "" {
			axes.X = o.x
		}
		if o.y != "" {
			axes.Y = o.y
		}
	} else if !set {
		fmt.Fprintf(cmd.ErrOrStderr(), "%s has no axis map: guessed x = %s, y = %s from its axis units (--x and --y choose, --remember stores them)\n",
			t.Title, orDash(axes.X), orDash(axes.Y))
	}
	assign := w.Assign()
	if o.bilinear {
		assign = overlay.Bilinear
	}
	res, err := app.Overlay(s, t, l, app.OverlaySpec{Axes: axes, Value: o.value, Target: o.target, Filter: o.filter, Assign: assign})
	if err != nil {
		return err
	}
	if o.remember {
		if err := w.SetAxisRefs(t.ID, axes); err != nil {
			return err
		}
		if _, err := w.CommitConfig("edit: axis map for " + t.Title); err != nil && !errors.Is(err, app.ErrNoChanges) {
			return err
		}
	}
	rd, err := s.Read(t)
	if err != nil {
		return err
	}
	if o.asJSON {
		return writeJSON(cmd.OutOrStdout(), toOverlayJSON(t, rd.Table, l, mode, assign, res))
	}
	return printOverlay(cmd.OutOrStdout(), t, rd.Table, l, mode, assign, res)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// overlayCell formats one cell for a mode; "·" when it has nothing.
func overlayCell(c overlay.Cell, mode string, bilinear bool) string {
	switch mode {
	case "dwell":
		if c.Hits == 0 {
			return "·"
		}
		return values.Format(c.Dwell, 1)
	case "value":
		if m, ok := c.Mean(); ok {
			return values.Format(m, 1)
		}
	case "deviation":
		if d, ok := c.Deviation(); ok {
			s := values.Format(d, 1)
			if d > 0 {
				s = "+" + s
			}
			return s
		}
	default:
		if c.Hits == 0 {
			return "·"
		}
		if bilinear {
			return values.Format(c.Hits, 1)
		}
		return values.Format(c.Hits, 0)
	}
	return "·"
}

func printOverlay(out io.Writer, t *def.Table, tb *values.Table, l *app.Log, mode string, a overlay.Assign, r *app.OverlayResult) error {
	what := map[string]string{
		"hits": "samples per cell", "dwell": "seconds per cell",
		"value": "mean " + r.Value, "deviation": "mean " + r.Value + " − " + r.Target,
	}[mode]
	fmt.Fprintf(out, "%s · %s · %s (%s)\n", t.Title, l.Name, what, a)
	axes := "x = " + r.X
	if r.Y != "" {
		axes += ", y = " + r.Y
	}
	fmt.Fprintln(out, axes)
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', tabwriter.AlignRight)
	corner := orDash(t.Y.Unit) + " \\ " + orDash(t.X.Unit)
	fmt.Fprint(tw, corner+"\t")
	for _, lb := range tb.X.Labels {
		fmt.Fprint(tw, lb+"\t")
	}
	fmt.Fprintln(tw)
	for row, cells := range r.Cells {
		fmt.Fprint(tw, tb.Y.Labels[row]+"\t")
		for _, c := range cells {
			fmt.Fprint(tw, overlayCell(c, mode, a == overlay.Bilinear)+"\t")
		}
		fmt.Fprintln(tw)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(out, "%d samples used, %d outside the axes (put in the edge cells), %d filtered out, %d with no axis value\n",
		r.Used, r.Clamped, r.Filtered, r.Missing)
	return nil
}

type overlayCellJSON struct {
	Hits      float64  `json:"hits"`
	Dwell     float64  `json:"dwell"`
	Mean      *float64 `json:"mean,omitempty"`
	StdDev    *float64 `json:"stddev,omitempty"`
	Deviation *float64 `json:"deviation,omitempty"`
}

type overlayJSON struct {
	Table    string              `json:"table"`
	Log      string              `json:"log"`
	Mode     string              `json:"mode"`
	Assign   string              `json:"assign"`
	X        string              `json:"x"`
	Y        string              `json:"y,omitempty"`
	Value    string              `json:"value,omitempty"`
	Target   string              `json:"target,omitempty"`
	XAxis    []float64           `json:"x_axis"`
	YAxis    []float64           `json:"y_axis,omitempty"`
	Cells    [][]overlayCellJSON `json:"cells"`
	Used     int                 `json:"used"`
	Clamped  int                 `json:"clamped"`
	Filtered int                 `json:"filtered"`
	Missing  int                 `json:"missing"`
}

func toOverlayJSON(t *def.Table, tb *values.Table, l *app.Log, mode string, a overlay.Assign, r *app.OverlayResult) overlayJSON {
	opt := func(v float64, ok bool) *float64 {
		if !ok {
			return nil
		}
		return &v
	}
	out := overlayJSON{
		Table: t.Title, Log: l.Name, Mode: mode, Assign: a.String(),
		X: r.X, Y: r.Y, Value: r.Value, Target: r.Target, XAxis: tb.X.Values,
		Used: r.Used, Clamped: r.Clamped, Filtered: r.Filtered, Missing: r.Missing,
	}
	if r.Y != "" {
		out.YAxis = tb.Y.Values
	}
	for _, row := range r.Cells {
		var cells []overlayCellJSON
		for _, c := range row {
			cells = append(cells, overlayCellJSON{
				Hits: c.Hits, Dwell: c.Dwell,
				Mean: opt(c.Mean()), StdDev: opt(c.StdDev()), Deviation: opt(c.Deviation()),
			})
		}
		out.Cells = append(out.Cells, cells)
	}
	return out
}
