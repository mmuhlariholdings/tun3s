package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/values"
)

// WithDefinitionLoader sets how definitions are read (infra/xdf.Load).
func WithDefinitionLoader(l app.DefinitionLoader) Option {
	return func(c *config) { c.loaders.Definition = l }
}

// WithBinLoader sets how ROM images are read (infra/fsx.ReadBin).
func WithBinLoader(l app.BinLoader) Option {
	return func(c *config) { c.loaders.Bin = l }
}

// files are the --xdf and --bin flags. Without --xdf, commands use the
// workspace (-w, or the last used).
type files struct{ xdf, bin string }

func (f *files) register(cmd *cobra.Command, binHelp string) {
	cmd.Flags().StringVar(&f.xdf, "xdf", "", "definition file (TunerPro XDF)")
	cmd.Flags().StringVar(&f.bin, "bin", "", binHelp)
}

func (f *files) open(cmd *cobra.Command, cfg *config, needBin bool) (*app.Session, error) {
	if f.xdf == "" && f.bin == "" && cfg.env.Files != nil {
		_, s, err := cfg.session(cmd)
		if errors.Is(err, app.ErrNoWorkspace) && cfg.wsRef == "" {
			return nil, errors.New("give the definition with --xdf FILE, or create a workspace with tun3s init NAME")
		}
		return s, err
	}
	if f.xdf == "" {
		return nil, errors.New("give the definition with --xdf FILE, or use a workspace (tun3s init NAME)")
	}
	if needBin && f.bin == "" {
		return nil, errors.New("give the ROM image with --bin FILE")
	}
	return app.Open(cfg.loaders, f.xdf, f.bin)
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func address(p def.Parameter) (int64, string) {
	switch p := p.(type) {
	case *def.Scalar:
		return p.Addr, p.Layout.String()
	case *def.Flag:
		return p.Addr, p.Layout.String()
	case *def.Table:
		return p.Data.Addr, p.Data.Layout.String()
	}
	return 0, ""
}

// --- ls ------------------------------------------------------------------------

type listItem struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Title      string   `json:"title"`
	Categories []string `json:"categories,omitempty"`
	Unit       string   `json:"unit,omitempty"`
	Address    string   `json:"address"`
	Layout     string   `json:"layout"`
	Size       string   `json:"size,omitempty"`
}

func newLsCmd(cfg *config) *cobra.Command {
	var f files
	var kind, filter string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "ls --xdf FILE",
		Short: "List the parameters in a definition",
		Long: `List the scalars, flags and tables in a definition, in file order.

--kind keeps one kind (scalar, flag or table). --filter keeps parameters
whose title, ID, category or unit contains the text, ignoring case.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := f.open(cmd, cfg, false)
			if err != nil {
				return err
			}
			q := app.ListQuery{Text: filter}
			if kind != "" {
				k, ok := def.ParseKind(kind)
				if !ok {
					return fmt.Errorf("--kind %q: use scalar, flag or table", kind)
				}
				q.Kind = &k
			}
			ps := s.List(q)
			items := make([]listItem, len(ps))
			for i, p := range ps {
				b := p.Base()
				addr, layout := address(p)
				items[i] = listItem{
					ID: string(b.ID), Kind: p.Kind().String(), Title: b.Title, Categories: b.Categories,
					Unit: b.Unit, Address: fmt.Sprintf("0x%X", addr), Layout: layout,
				}
				if t, ok := p.(*def.Table); ok {
					items[i].Size = fmt.Sprintf("%dx%d", t.Data.Rows, t.Data.Cols)
				}
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return writeJSON(out, items)
			}
			tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\tKIND\tTITLE\tCATEGORY\tUNIT")
			for _, it := range items {
				k := it.Kind
				if it.Size != "" {
					k += " " + it.Size
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", it.ID, k, it.Title, strings.Join(it.Categories, ", "), it.Unit)
			}
			if err := tw.Flush(); err != nil {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), "no parameters match")
			}
			return nil
		},
	}
	f.register(cmd, "ROM image (not needed to list)")
	cmd.Flags().StringVar(&kind, "kind", "", "only this kind: scalar, flag or table")
	cmd.Flags().StringVar(&filter, "filter", "", "only parameters whose title, ID, category or unit contains this")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}

// --- get -----------------------------------------------------------------------

type axisJSON struct {
	Unit   string    `json:"unit,omitempty"`
	Labels []string  `json:"labels"`
	Values []float64 `json:"values,omitempty"`
}

type getOutput struct {
	ID         string      `json:"id"`
	Kind       string      `json:"kind"`
	Title      string      `json:"title"`
	Categories []string    `json:"categories,omitempty"`
	Unit       string      `json:"unit,omitempty"`
	Address    string      `json:"address"`
	Layout     string      `json:"layout"`
	Equation   string      `json:"equation,omitempty"`
	Writable   *bool       `json:"writable,omitempty"`
	ReadOnly   string      `json:"read_only_reason,omitempty"`
	Value      *float64    `json:"value,omitempty"`
	Raw        *float64    `json:"raw,omitempty"`
	Set        *bool       `json:"set,omitempty"`
	Mask       string      `json:"mask,omitempty"`
	Rows       int         `json:"rows,omitempty"`
	Cols       int         `json:"cols,omitempty"`
	X          *axisJSON   `json:"x,omitempty"`
	Y          *axisJSON   `json:"y,omitempty"`
	Values     [][]float64 `json:"values,omitempty"`
	RawGrid    [][]float64 `json:"raw_values,omitempty"`
}

func newGetCmd(cfg *config) *cobra.Command {
	var f files
	var raw, asJSON bool
	cmd := &cobra.Command{
		Use:   "get PARAM --xdf FILE --bin FILE",
		Short: "Print a parameter's value from a ROM image",
		Long: `Print a scalar, flag or table read from a ROM image.

PARAM is an ID (xdf:0x1A2B or 0x1A2B), an exact title, or part of a title
that matches one parameter. Values are scaled with the definition's
equation; --raw prints the stored numbers instead. Tables print as a grid
with the y axis down the side and the x axis across the top. The ROM image
is only read, never changed.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := f.open(cmd, cfg, true)
			if err != nil {
				return err
			}
			p, err := s.Find(args[0])
			if err != nil {
				return err
			}
			r, err := s.Read(p)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), toGetOutput(r))
			}
			return printReading(cmd.OutOrStdout(), r, raw)
		},
	}
	f.register(cmd, "ROM image to read")
	cmd.Flags().BoolVar(&raw, "raw", false, "print stored raw values instead of scaled ones")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON with raw and scaled values")
	return cmd
}

func toGetOutput(r *app.Reading) getOutput {
	b := r.Param.Base()
	addr, layout := address(r.Param)
	o := getOutput{
		ID: string(b.ID), Kind: r.Param.Kind().String(), Title: b.Title, Categories: b.Categories,
		Unit: b.Unit, Address: fmt.Sprintf("0x%X", addr), Layout: layout,
	}
	writable := func(eq string) {
		w := r.Analysis.Writable()
		o.Equation, o.Writable = eq, &w
		if !w {
			o.ReadOnly = r.Analysis.Reason
		}
	}
	switch p := r.Param.(type) {
	case *def.Scalar:
		writable(p.Scale.Equation)
		o.Value, o.Raw = &r.Scalar.Value, &r.Scalar.Raw
	case *def.Flag:
		o.Set, o.Raw, o.Mask = &r.Flag.Set, &r.Flag.Raw, fmt.Sprintf("0x%X", p.Mask)
	case *def.Table:
		writable(p.Scale.Equation)
		t := r.Table
		o.Rows, o.Cols, o.Values, o.RawGrid = t.Rows, t.Cols, t.Values, t.Raw
		o.X = &axisJSON{Unit: p.X.Unit, Labels: t.X.Labels}
		o.Y = &axisJSON{Unit: p.Y.Unit, Labels: t.Y.Labels}
		if t.X.Numeric {
			o.X.Values = t.X.Values
		}
		if t.Y.Numeric {
			o.Y.Values = t.Y.Values
		}
	}
	return o
}

func withUnit(s, unit string) string {
	if unit == "" {
		return s
	}
	return s + " " + unit
}

func printReading(w io.Writer, r *app.Reading, raw bool) error {
	b := r.Param.Base()
	switch p := r.Param.(type) {
	case *def.Scalar:
		if raw {
			_, err := fmt.Fprintln(w, values.Format(r.Scalar.Raw, -1))
			return err
		}
		_, err := fmt.Fprintln(w, withUnit(values.Format(r.Scalar.Value, b.Decimals), b.Unit))
		return err
	case *def.Flag:
		if raw {
			_, err := fmt.Fprintln(w, values.Format(r.Flag.Raw, -1))
			return err
		}
		state := "off"
		if r.Flag.Set {
			state = "on"
		}
		_, err := fmt.Fprintln(w, state)
		return err
	case *def.Table:
		return printTable(w, p, r.Table, raw)
	}
	return nil
}

func printTable(w io.Writer, p *def.Table, t *values.Table, raw bool) error {
	head := fmt.Sprintf("%s (%d×%d", p.Title, t.Rows, t.Cols)
	if p.Unit != "" && !raw {
		head += ", " + p.Unit
	}
	if raw {
		head += ", raw"
	}
	fmt.Fprintln(w, head+")")
	corner := "y \\ x"
	if p.Y.Unit != "" || p.X.Unit != "" {
		corner = orDash(p.Y.Unit) + " \\ " + orDash(p.X.Unit)
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprint(tw, corner+"\t")
	for _, l := range t.X.Labels {
		fmt.Fprint(tw, l+"\t")
	}
	fmt.Fprintln(tw)
	cells := t.Values
	if raw {
		cells = t.Raw
	}
	for r, row := range cells {
		fmt.Fprint(tw, t.Y.Labels[r]+"\t")
		for _, v := range row {
			if raw {
				fmt.Fprint(tw, values.Format(v, -1)+"\t")
			} else {
				fmt.Fprint(tw, values.Format(v, p.Decimals)+"\t")
			}
		}
		fmt.Fprintln(tw)
	}
	return tw.Flush()
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// --- defcheck --------------------------------------------------------------------

type checkOutput struct {
	Source      string           `json:"source"`
	Title       string           `json:"title,omitempty"`
	Scalars     int              `json:"scalars"`
	Flags       int              `json:"flags"`
	Tables      int              `json:"tables"`
	Errors      int              `json:"errors"`
	Warnings    int              `json:"warnings"`
	Infos       int              `json:"infos"`
	Diagnostics []diagnosticJSON `json:"diagnostics"`
}

type diagnosticJSON struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Param    string `json:"param,omitempty"`
	Title    string `json:"title,omitempty"`
	Message  string `json:"message"`
}

func newDefcheckCmd(cfg *config) *cobra.Command {
	var f files
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "defcheck --xdf FILE [--bin FILE]",
		Short: "Check a definition for problems",
		Long: `Check a definition: duplicate IDs, equations that don't parse or can't
be inverted (read-only), layouts and strides that can't be read, addresses
outside the image, overlapping parameters, broken axis links, and XDF
elements tun3s doesn't know yet.

With --bin, addresses are checked against the ROM image's size; otherwise
against the size the definition declares. Exits with status 1 if there are
errors.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := f.open(cmd, cfg, false)
			if err != nil {
				return err
			}
			ds := s.Check()
			sort.SliceStable(ds, func(i, j int) bool { return ds[i].Severity > ds[j].Severity })
			o := checkOutput{
				Source: s.Def.Source, Title: s.Def.Title,
				Scalars: s.Def.Count(def.KindScalar), Flags: s.Def.Count(def.KindFlag), Tables: s.Def.Count(def.KindTable),
				Errors: def.CountSeverity(ds, def.Error), Warnings: def.CountSeverity(ds, def.Warning), Infos: def.CountSeverity(ds, def.Info),
				Diagnostics: []diagnosticJSON{},
			}
			for _, d := range ds {
				dj := diagnosticJSON{Severity: d.Severity.String(), Code: d.Code, Param: string(d.Param), Message: d.Message}
				if p := s.Def.Lookup(d.Param); p != nil {
					dj.Title = p.Base().Title
				}
				o.Diagnostics = append(o.Diagnostics, dj)
			}
			out := cmd.OutOrStdout()
			if asJSON {
				if err := writeJSON(out, o); err != nil {
					return err
				}
			} else if err := printCheck(out, o); err != nil {
				return err
			}
			if o.Errors > 0 {
				return fmt.Errorf("%d %s in %s", o.Errors, plural(o.Errors, "error", "errors"), o.Source)
			}
			return nil
		},
	}
	f.register(cmd, "ROM image to check addresses against")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func printCheck(w io.Writer, o checkOutput) error {
	name := o.Source
	if o.Title != "" {
		name += " (" + o.Title + ")"
	}
	fmt.Fprintf(w, "%s: %d %s, %d %s, %d %s\n", name,
		o.Scalars, plural(o.Scalars, "scalar", "scalars"), o.Flags, plural(o.Flags, "flag", "flags"), o.Tables, plural(o.Tables, "table", "tables"))
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, d := range o.Diagnostics {
		who := d.Param
		if d.Title != "" {
			who = fmt.Sprintf("%s %q", d.Param, d.Title)
		}
		if who == "" {
			who = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", d.Severity, d.Code, who, d.Message)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	_, err := fmt.Fprintf(w, "%d %s, %d %s, %d info\n",
		o.Errors, plural(o.Errors, "error", "errors"), o.Warnings, plural(o.Warnings, "warning", "warnings"), o.Infos)
	return err
}
