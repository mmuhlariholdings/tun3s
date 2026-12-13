package cli

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/values"
)

// Table CSV export and import (FR-CLI-6).

func newTableCmd(cfg *config) *cobra.Command {
	var f files
	var from, msg string
	var force bool
	cmd := &cobra.Command{
		Use:   "table TABLE [--csv | --from-csv FILE]",
		Short: "Export a table as CSV, or import one",
		Long: `Print a table as CSV (--csv, the default), or write one into the working
ROM and save a revision (--from-csv FILE).

The CSV has the x axis across the first row and the y axis down the first
column, so a spreadsheet shows it as it looks in the workbench. Each value
has the fewest decimals that still store the same number, so exporting and
importing a table you haven't changed leaves the ROM byte for byte the same.

--from-csv takes that layout, with the axes checked against the table's, or
a bare block of values written from the top-left cell (a smaller block
changes only those cells). Values outside the limits are refused unless
--force clamps them.`,
		Example: `  tun3s table "Boost target" > boost.csv
  tun3s table "Boost target" --from-csv boost.csv -m "more boost in 3rd"`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if from == "" {
				s, err := f.open(cmd, cfg, true)
				if err != nil {
					return err
				}
				t, tb, err := findTable(s, args[0])
				if err != nil {
					return err
				}
				return writeTableCSV(cmd.OutOrStdout(), t, tb)
			}
			if f.xdf != "" || f.bin != "" {
				return errors.New("--from-csv saves a revision, so it needs a workspace: leave out --xdf and --bin")
			}
			w, s, err := cfg.session(cmd)
			if err != nil {
				return err
			}
			t, _, err := findTable(s, args[0])
			if err != nil {
				return err
			}
			res, err := setValue(s, t, "@"+from, force)
			if err != nil {
				return err
			}
			rev, _, err := w.SaveRevision(s, msg)
			if errors.Is(err, app.ErrNoChanges) {
				fmt.Fprintln(cmd.OutOrStdout(), res.Summary()+": unchanged, nothing saved")
				return nil
			}
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s\n%s  %s\n", res.Summary(), rev.Short(), rev.Message)
			return nil
		},
	}
	f.register(cmd, "ROM image to read (export only)")
	cmd.Flags().Bool("csv", true, "print the table as CSV (the default)")
	cmd.Flags().StringVar(&from, "from-csv", "", "write the table from this CSV file and save a revision")
	cmd.Flags().StringVarP(&msg, "message", "m", "", "first line of the revision message (default: edit: <table>)")
	cmd.Flags().BoolVar(&force, "force", false, "clamp values outside the limits instead of refusing")
	return cmd
}

func findTable(s *app.Session, ref string) (*def.Table, *values.Table, error) {
	p, err := s.Find(ref)
	if err != nil {
		return nil, nil, err
	}
	t, ok := p.(*def.Table)
	if !ok {
		return nil, nil, fmt.Errorf("%s: %w", p.Base().Title, app.ErrNotTable)
	}
	r, err := s.Read(t)
	if err != nil {
		return nil, nil, err
	}
	return t, r.Table, nil
}

// writeTableCSV writes the corner, the x labels, then each row with its y label.
func writeTableCSV(w io.Writer, p *def.Table, t *values.Table) error {
	cw := csv.NewWriter(w)
	head := append([]string{orDash(p.Y.Unit) + " \\ " + orDash(p.X.Unit)}, t.X.Labels...)
	if err := cw.Write(head); err != nil {
		return err
	}
	exact := exactFormatter(p)
	for r, row := range t.Values {
		rec := []string{t.Y.Labels[r]}
		for c, v := range row {
			rec = append(rec, exact(v, t.Raw[r][c]))
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// exactFormatter formats a value with the fewest decimals (up to 10) that
// convert back to the same stored number, so a CSV round trip is exact.
func exactFormatter(p *def.Table) func(v, raw float64) string {
	inv, err := p.Scale.Inverter(p.Data.Layout)
	return func(v, raw float64) string {
		if err == nil {
			for d := 0; d <= 10; d++ {
				s := strconv.FormatFloat(v, 'f', d, 64)
				x, _ := strconv.ParseFloat(s, 64)
				if r, _, err := inv.Invert(x); err == nil && r == raw {
					return s
				}
			}
		}
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
}

// readTableCSV reads a block of values for t: either a bare block, or the
// layout writeTableCSV writes, whose axes must match t's. Commas,
// semicolons or tabs separate values; with semicolons or tabs a comma is a
// decimal comma.
func readTableCSV(s string, t *values.Table) ([][]float64, error) {
	sep := ','
	switch {
	case strings.Contains(s, "\t"):
		sep = '\t'
	case strings.Contains(s, ";"):
		sep = ';'
	}
	cr := csv.NewReader(strings.NewReader(s))
	cr.Comma, cr.FieldsPerRecord, cr.TrimLeadingSpace = sep, -1, true
	recs, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	num := func(f string) (float64, bool) {
		f = strings.TrimSpace(f)
		if sep != ',' {
			f = strings.ReplaceAll(f, ",", ".")
		}
		v, err := strconv.ParseFloat(f, 64)
		return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
	}
	var lines [][]string
	for _, r := range recs {
		if len(r) == 1 && strings.TrimSpace(r[0]) == "" {
			continue
		}
		lines = append(lines, r)
	}
	if len(lines) == 0 {
		return nil, errors.New("no values")
	}
	first := 0
	axes := false
	if _, ok := num(lines[0][0]); !ok {
		axes, first = true, 1
		if err := matchAxis("x", lines[0][1:], t.X.Labels, num); err != nil {
			return nil, err
		}
		var ys []string
		for _, l := range lines[1:] {
			ys = append(ys, l[0])
		}
		if err := matchAxis("y", ys, t.Y.Labels, num); err != nil {
			return nil, err
		}
	}
	var out [][]float64
	for i, l := range lines[first:] {
		if axes {
			l = l[1:]
		}
		var row []float64
		for _, f := range l {
			v, ok := num(f)
			if !ok {
				return nil, fmt.Errorf("line %d: %q isn't a number", first+i+1, f)
			}
			row = append(row, v)
		}
		if len(out) > 0 && len(row) != len(out[0]) {
			return nil, fmt.Errorf("line %d has %d values, the first has %d", first+i+1, len(row), len(out[0]))
		}
		out = append(out, row)
	}
	if len(out) == 0 || len(out[0]) == 0 {
		return nil, errors.New("no values")
	}
	return out, nil
}

// matchAxis checks the axis labels in a CSV against the table's: the same
// text, or the same number.
func matchAxis(name string, got, want []string, num func(string) (float64, bool)) error {
	if len(got) > len(want) {
		return fmt.Errorf("the %s axis has %d breakpoints, the table %d", name, len(got), len(want))
	}
	for i, g := range got {
		g = strings.TrimSpace(g)
		if g == want[i] {
			continue
		}
		a, okA := num(g)
		b, okB := num(want[i])
		if okA && okB && math.Abs(a-b) <= 1e-9*math.Max(1, math.Abs(b)) {
			continue
		}
		return fmt.Errorf("the %s axis doesn't match the table: breakpoint %d is %q, the table has %q", name, i+1, g, want[i])
	}
	return nil
}

// readTableFile reads a CSV file for setValue.
func readTableFile(path string, s *app.Session, p *def.Table) ([][]float64, error) {
	b, err := os.ReadFile(path) //nolint:gosec // a file the user names, opened read-only
	if err != nil {
		return nil, err
	}
	r, err := s.Read(p)
	if err != nil {
		return nil, err
	}
	block, err := readTableCSV(string(b), r.Table)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return block, nil
}
