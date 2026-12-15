package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/diff"
	"github.com/mmuhlariholdings/tun3s/internal/core/edit"
	"github.com/mmuhlariholdings/tun3s/internal/core/values"
	"github.com/mmuhlariholdings/tun3s/internal/tui/workbench"
)

// WithWorkspaces sets what workspaces need from infra (files, git, the
// registry, YAML). The loaders come from WithDefinitionLoader and
// WithBinLoader.
func WithWorkspaces(env app.Env) Option { return func(c *config) { c.env = env } }

// withWorkspaceView replaces the workbench in tests.
func withWorkspaceView(v func(*cobra.Command, *app.Workspace, *app.Session) error) Option {
	return func(c *config) { c.viewWorkspace = v }
}

func (c *config) wsEnv() app.Env {
	e := c.env
	e.Loaders = c.loaders
	if c.loadLog != nil && e.LogLoader == nil {
		e.LogLoader = app.LogLoader(c.loadLog)
	}
	return e
}

// workspace opens the workspace named by -w, or the last one used, and
// warns on stderr when its working ROM was changed outside tun3s.
func (c *config) workspace(cmd *cobra.Command) (*app.Workspace, error) {
	w, err := app.OpenWorkspace(c.wsEnv(), c.wsRef)
	if err != nil {
		return nil, err
	}
	if u, err := w.Untracked(); err == nil && u {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s matches no revision: it was changed outside tun3s (SPEC §9.4)\n", w.Path(w.Config.Working))
	}
	return w, nil
}

// importWorkspace is workspace for the import commands: with no workspace
// yet, it says to create one, since imports always copy into one.
func (c *config) importWorkspace(cmd *cobra.Command) (*app.Workspace, error) {
	w, err := c.workspace(cmd)
	if errors.Is(err, app.ErrNoWorkspace) && c.wsRef == "" {
		return nil, fmt.Errorf("%w: imports copy files into a workspace; create one first with tun3s init NAME", app.ErrNoWorkspace)
	}
	return w, err
}

func (c *config) session(cmd *cobra.Command) (*app.Workspace, *app.Session, error) {
	w, err := c.workspace(cmd)
	if err != nil {
		return nil, nil, err
	}
	s, err := w.Session()
	return w, s, err
}

// --- init ------------------------------------------------------------------------

func newInitCmd(cfg *config) *cobra.Command {
	var dir, tool, vehicle string
	cmd := &cobra.Command{
		Use:   "init [NAME]",
		Short: "Create a workspace for a vehicle",
		Long: `Create a workspace: a directory with workspace.yaml, defs/, bins/, logs/
and a git repository that keeps every saved revision (ADR-0006, ADR-0011).

It goes in the default workspace directory unless --path says where. It
becomes the workspace that tun3s and the other commands use until -w picks
another. With no NAME, in a terminal, the workbench opens on the
new-workspace form: name it there and choose the definition, the stock ROM,
the ROM to tune and any logs with the file picker.

After tun3s init NAME, import the stock ROM, your current ROM and the
definition:

  tun3s import bin stock.bin --as stock
  tun3s import bin tune.bin
  tun3s import xdf car.xdf`,
		Example: "  tun3s init\n  tun3s init m140i --flash-tool mhd",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return initForm(cmd, cfg)
			}
			w, err := app.Init(cfg.wsEnv(), args[0], dir, tool)
			if err != nil {
				return err
			}
			if vehicle != "" {
				w.Config.Vehicle = vehicle
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Created workspace %s in %s (checksums: %s)\n", w.Config.Name, w.Dir, w.Checksum())
			if vehicle != "" {
				return setVehicle(w, vehicle)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "path", "", "directory for the workspace (default: under the workspace root)")
	cmd.Flags().StringVar(&tool, "flash-tool", "other", "flash tool that corrects checksums: mhd, ds1 or other")
	cmd.Flags().StringVar(&vehicle, "vehicle", "", "vehicle name shown in the workbench")
	return cmd
}

// initForm opens the workbench on the new-workspace form. Outside a
// terminal there is no form to show, so a script gets an error rather than
// a full-screen view.
func initForm(cmd *cobra.Command, cfg *config) error {
	view := cfg.viewNewWorkspace
	if view == nil && isTerminal(cmd.OutOrStdout()) && cfg.env.Files != nil {
		view = func(cmd *cobra.Command) error { return workbench.RunNewWorkspace(cmd.Context(), cfg.settings(cmd)) }
	}
	if view == nil {
		return errors.New("init needs a NAME when it isn't run in a terminal: tun3s init NAME")
	}
	return view(cmd)
}

func setVehicle(w *app.Workspace, vehicle string) error { return w.SetVehicle(vehicle) }

// --- import ----------------------------------------------------------------------

func newImportCmd(cfg *config) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "import bin|xdf|log FILE",
		Short: "Copy a ROM or definition into the workspace",
		Long: `Copy a file into the workspace and commit it. The copy is read-only and its
SHA-256 is recorded in workspace.yaml; the file you import is only read.

  import bin FILE --as stock   the stock ROM: the baseline every change is
                               compared with and reverted to
  import bin FILE              your current ROM: it becomes the working ROM
  import xdf FILE              the definition, checked against the ROM
  import log FILE              a datalog CSV, for overlays`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	var as string
	bin := &cobra.Command{
		Use:   "bin FILE [--as stock]",
		Short: "Import a ROM: the stock baseline, or your current ROM",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if as != "" && as != "stock" && as != "working" {
				return fmt.Errorf("--as %q: use stock or working", as)
			}
			w, err := cfg.importWorkspace(cmd)
			if err != nil {
				return err
			}
			rev, err := w.ImportBin(args[0], as == "stock")
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", rev.Short(), rev.Message)
			return nil
		},
	}
	bin.Flags().StringVar(&as, "as", "", "stock: import as the baseline (default: as the working ROM)")
	xdfCmd := &cobra.Command{
		Use:   "xdf FILE",
		Short: "Import the definition (TunerPro XDF)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			w, err := cfg.importWorkspace(cmd)
			if err != nil {
				return err
			}
			rev, warnings, err := w.ImportXDF(args[0])
			if err != nil {
				return err
			}
			for _, wn := range warnings {
				fmt.Fprintln(cmd.ErrOrStderr(), "warning:", wn)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", rev.Short(), rev.Message)
			return nil
		},
	}
	cmd.AddCommand(bin, xdfCmd, newImportLogCmd(cfg))
	return cmd
}

// --- set -------------------------------------------------------------------------

func newSetCmd(cfg *config) *cobra.Command {
	var msg string
	var force bool
	cmd := &cobra.Command{
		Use:   "set PARAM VALUE|@FILE.csv",
		Short: "Change a parameter in the working ROM and save a revision",
		Long: `Change a scalar, flag or table in the workspace's working ROM, then save a
revision (FR-CLI-2).

A scalar takes a number in engineering units, a flag on or off, and a table
@FILE.csv: rows of values separated by commas, semicolons or tabs, written
from the top-left cell (a smaller block changes only those cells), or the
axes-and-values layout tun3s table prints. A value
outside the parameter's limits is refused unless --force clamps it.`,
		Example: `  tun3s set "Rev limiter" 7200
  tun3s set "Launch control" on
  tun3s set "Boost target" @boost.csv -m "more boost in 3rd"`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			w, s, err := cfg.session(cmd)
			if err != nil {
				return err
			}
			p, err := s.Find(args[0])
			if err != nil {
				return err
			}
			res, err := setValue(s, p, args[1], force)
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
	cmd.Flags().StringVarP(&msg, "message", "m", "", "first line of the revision message (default: edit: <param>)")
	cmd.Flags().BoolVar(&force, "force", false, "clamp values outside the limits instead of refusing")
	return cmd
}

func setValue(s *app.Session, p def.Parameter, arg string, force bool) (app.EditResult, error) {
	switch p := p.(type) {
	case *def.Flag:
		on, ok := map[string]bool{"on": true, "off": false, "1": true, "0": false, "true": true, "false": false}[strings.ToLower(arg)]
		if !ok {
			return app.EditResult{}, fmt.Errorf("%s is a flag: use on or off", p.Title)
		}
		return s.SetFlag(p, on)
	case *def.Table:
		if !strings.HasPrefix(arg, "@") {
			return app.EditResult{}, fmt.Errorf("%s is a table: give @FILE.csv", p.Title)
		}
		block, err := readTableFile(arg[1:], s, p)
		if err != nil {
			return app.EditResult{}, err
		}
		if len(block) > p.Data.Rows || len(block[0]) > p.Data.Cols {
			return app.EditResult{}, fmt.Errorf("%s is %d×%d, larger than %s (%d×%d)", arg[1:], len(block), len(block[0]), p.Title, p.Data.Rows, p.Data.Cols)
		}
		return s.Edit(p, edit.Rect(0, 0, len(block)-1, len(block[0])-1), edit.Paste(block), force)
	default:
		v, err := strconv.ParseFloat(strings.ReplaceAll(arg, ",", "."), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return app.EditResult{}, fmt.Errorf("%q isn't a number", arg)
		}
		return s.Edit(p, edit.Single(0, 0), edit.Set(v), force)
	}
}

// --- diff ------------------------------------------------------------------------

type diffJSON struct {
	From     string       `json:"from"`
	To       string       `json:"to"`
	Bytes    int          `json:"bytes"`
	Changes  []changeJSON `json:"changes"`
	Unmapped [][2]int64   `json:"unmapped,omitempty"`
}

type changeJSON struct {
	ID       string     `json:"id"`
	Title    string     `json:"title"`
	Kind     string     `json:"kind"`
	Cells    int        `json:"cells"`
	Total    int        `json:"total"`
	MaxDelta float64    `json:"max_delta"`
	Old      *float64   `json:"old,omitempty"`
	New      *float64   `json:"new,omitempty"`
	Axes     bool       `json:"axis_changed,omitempty"`
	CellList []cellJSON `json:"cell_changes,omitempty"`
	Error    string     `json:"error,omitempty"`
}

type cellJSON struct {
	Row int     `json:"row"`
	Col int     `json:"col"`
	Old float64 `json:"old"`
	New float64 `json:"new"`
}

func newDiffCmd(cfg *config) *cobra.Command {
	var asJSON, cells bool
	cmd := &cobra.Command{
		Use:   "diff [REV_A] [REV_B]",
		Short: "Show what changed between two revisions, by parameter",
		Long: `Compare two ROMs parameter by parameter (FR-CLI-3). A revision is "stock",
"working" (the working ROM on disk), a commit hash or its first digits, a
tag, HEAD or HEAD~N; tun3s revisions lists them.

With no revisions, diff compares stock with the working ROM; with one, that
revision with the working ROM. --cells lists every changed table cell.`,
		Example: `  tun3s diff
  tun3s diff HEAD~1
  tun3s diff flashed-2026-12-12 HEAD --json`,
		Args: cobra.MaximumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			w, s, err := cfg.session(cmd)
			if err != nil {
				return err
			}
			a, b := app.RevStock, app.RevWorking
			if len(args) > 0 {
				a = args[0]
			}
			if len(args) > 1 {
				b = args[1]
			}
			r, err := w.Diff(s.Def, a, b)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), toDiffJSON(a, b, r))
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s → %s: %s\n", a, b, r.Summary())
			printDiff(cmd.OutOrStdout(), s, r, cells)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON, with every changed cell")
	cmd.Flags().BoolVar(&cells, "cells", false, "list every changed table cell")
	return cmd
}

func toDiffJSON(a, b string, r diff.Result) diffJSON {
	out := diffJSON{From: a, To: b, Bytes: r.Bytes, Changes: []changeJSON{}}
	for _, c := range r.Changes {
		cj := changeJSON{ID: string(c.ID), Title: c.Title, Kind: c.Kind.String(), Cells: c.Cells, Total: c.Total, MaxDelta: c.MaxDelta, Axes: c.Axes, Error: c.Err}
		if c.Kind != def.KindTable && c.Err == "" {
			o, n := c.Old, c.New
			cj.Old, cj.New = &o, &n
		}
		for _, cell := range c.CellDiffs {
			cj.CellList = append(cj.CellList, cellJSON(cell))
		}
		out.Changes = append(out.Changes, cj)
	}
	for _, u := range r.Unmapped {
		out.Unmapped = append(out.Unmapped, [2]int64{u.Start, u.End})
	}
	return out
}

// printDiff lists the changes as a table, with cells when asked.
func printDiff(out io.Writer, s *app.Session, r diff.Result, cells bool) {
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for _, c := range r.Changes {
		fmt.Fprintf(tw, "  %s\t%s\t%s\n", c.Title, c.Kind, app.DescribeChange(s.Def, c))
		if !cells {
			continue
		}
		dec := -1
		if p := s.Def.Lookup(c.ID); p != nil {
			dec = p.Base().Decimals
		}
		for _, cell := range c.CellDiffs {
			fmt.Fprintf(tw, "    [%d,%d]\t\t%s → %s\n", cell.Row, cell.Col, values.Format(cell.Old, dec), values.Format(cell.New, dec))
		}
	}
	for _, u := range r.Unmapped {
		fmt.Fprintf(tw, "  0x%X–0x%X\tbytes\t%d outside any parameter\n", u.Start, u.End-1, u.End-u.Start)
	}
	_ = tw.Flush()
}

// --- revisions and ws ------------------------------------------------------------

type revJSON struct {
	ID      string   `json:"id"`
	Message string   `json:"message"`
	Body    string   `json:"body,omitempty"`
	Time    string   `json:"time"`
	Tags    []string `json:"tags,omitempty"`
}

func newRevisionsCmd(cfg *config) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "revisions",
		Aliases: []string{"revs", "history"},
		Short:   "List the workspace's saved revisions, newest first",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			w, err := cfg.workspace(cmd)
			if err != nil {
				return err
			}
			revs, err := w.Revisions()
			if err != nil {
				return err
			}
			if asJSON {
				out := make([]revJSON, len(revs))
				for i, r := range revs {
					out[i] = revJSON{ID: r.ID, Message: r.Message, Body: r.Body, Time: r.Time.Format("2006-01-02T15:04:05Z07:00"), Tags: r.Tags}
				}
				return writeJSON(cmd.OutOrStdout(), out)
			}
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			for _, r := range revs {
				msg := r.Message
				if len(r.Tags) > 0 {
					msg += "  [" + strings.Join(r.Tags, ", ") + "]"
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\n", r.Short(), r.Time.Local().Format("2006-01-02 15:04"), msg)
			}
			return tw.Flush()
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}

func newWsCmd(cfg *config) *cobra.Command {
	return &cobra.Command{
		Use:   "ws",
		Short: "List workspaces; * marks the one tun3s opens",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ws, last, err := app.Workspaces(cfg.wsEnv())
			if err != nil {
				return err
			}
			if len(ws) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No workspaces yet: tun3s init NAME creates one.")
				return nil
			}
			names := make([]string, 0, len(ws))
			for n := range ws {
				names = append(names, n)
			}
			sort.Strings(names)
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			for _, n := range names {
				mark := " "
				if n == last {
					mark = "*"
				}
				fmt.Fprintf(tw, "%s %s\t%s\n", mark, n, ws[n])
			}
			return tw.Flush()
		},
	}
}

// --- export ----------------------------------------------------------------------

func newExportCmd(cfg *config) *cobra.Command {
	var yes, flashed, aiConfirmed bool
	var tag string
	cmd := &cobra.Command{
		Use:   "export PATH",
		Short: "Write the working ROM to a file for flashing, after a review",
		Long: `Write the working ROM to PATH for your flash tool (FR-CLI-4). First it shows
what changed against stock and the checksum status, and asks you to confirm
(SPEC §9.2); --yes confirms without asking. It refuses a ROM whose size
differs from stock (§9.3) and paths inside the workspace, and warns when
the ROM matches no saved revision (§9.4). --flashed tags the revision
flashed-YYYY-MM-DD, --tag NAME with a name of your own.

When some changes came from accepted proposals (tun3s propose), it counts
them and asks a second time; with --yes, add --proposed-confirmed.

` + safetyNote,
		Example: "  tun3s export ~/flash/m140i-stage1.bin --flashed",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			w, s, err := cfg.session(cmd)
			if err != nil {
				return err
			}
			plan, err := w.PrepareExport(s, args[0])
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			printPlan(out, s, w, plan)
			in := bufio.NewReader(cmd.InOrStdin())
			if !yes {
				fmt.Fprint(out, "\nExport? [y/N] ")
				line, _ := in.ReadString('\n')
				if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
					return app.ErrNotConfirmed
				}
			}
			if plan.AI.Cells > 0 {
				switch {
				case yes && !aiConfirmed:
					return errors.New("some changes came from proposals: add --proposed-confirmed to export them with --yes")
				case !yes:
					fmt.Fprintf(out, "%s came from proposals, not from you. Export them too? [y/N] ", plural(plan.AI.Cells, "1 cell", fmt.Sprintf("%d cells", plan.AI.Cells)))
					line, _ := in.ReadString('\n')
					if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
						return app.ErrNotConfirmed
					}
				}
			}
			if flashed && tag == "" {
				tag = w.FlashedTag()
			}
			if err := w.Export(plan, tag); err != nil {
				return err
			}
			fmt.Fprintf(out, "Exported to %s", plan.Path)
			if tag != "" {
				fmt.Fprintf(out, ", tagged %s", tag)
			}
			fmt.Fprintln(out, ".")
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "confirm without asking")
	cmd.Flags().BoolVar(&aiConfirmed, "proposed-confirmed", false, "with --yes, also confirm changes that came from proposals")
	cmd.Flags().BoolVar(&flashed, "flashed", false, "tag the revision flashed-YYYY-MM-DD")
	cmd.Flags().StringVar(&tag, "tag", "", "tag the revision with NAME")
	return cmd
}

func printPlan(out io.Writer, s *app.Session, w *app.Workspace, p *app.ExportPlan) {
	rev := "no saved revision"
	if p.Revision != nil {
		rev = p.Revision.Short() + "  " + p.Revision.Message
	}
	fmt.Fprintf(out, "Export %s\n  to        %s\n  revision  %s\n  size      %d bytes, same as stock\n  checksums %s: flash with a tool that corrects them\n",
		w.Title(), p.Path, rev, len(p.Image), p.Checksum)
	fmt.Fprintf(out, "\nChanges from stock: %s\n", p.Diff.Summary())
	printDiff(out, s, p.Diff, false)
	if p.AI.Cells > 0 {
		fmt.Fprintf(out, "\nProposed, then accepted: %s (proposals %s)\n", p.AI.Summary(), strings.Join(p.AI.Sets, ", "))
	}
	for _, wn := range p.Warnings {
		fmt.Fprintln(out, "warning:", wn)
	}
	fmt.Fprintln(out, "\ntun3s doesn't check whether a tune is safe for your engine.")
}
