package cli

import (
	"errors"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
	"github.com/mmuhlariholdings/tun3s/internal/tui/logview"
	"github.com/mmuhlariholdings/tun3s/internal/tui/workbench"
)

// LogLoader reads a datalog file. cmd/tun3s supplies infra/logcsv.Load, since
// the cli layer may not import infra (ADR-0012).
type LogLoader func(path string) (*datalog.Frame, error)

// Option configures Execute.
type Option func(*config)

type config struct {
	loaders app.Loaders
	loadLog LogLoader
	loadUI  func() (app.UI, error)
	saveUI  func(app.UI) error
	// view shows a loaded log. Tests replace it so no terminal is needed.
	view        func(cmd *cobra.Command, f *datalog.Frame) error
	viewSession func(cmd *cobra.Command, s *app.Session) error
	save        app.Saver

	env           app.Env // workspaces (WithWorkspaces)
	wsRef         string  // -w
	viewWorkspace func(cmd *cobra.Command, w *app.Workspace, s *app.Session) error
	stdin         io.Reader // export's confirmation; tests set it

	readDir   func(dir string) ([]app.DirEntry, error) // the file picker (WithFiles)
	recent    func() ([]app.RecentSession, error)      // recent sessions (WithRecent)
	addRecent func(app.RecentSession) error
	// viewLauncher opens the workbench with nothing open, for tun3s with no
	// workspace yet. nil: only when stdout is a terminal.
	viewLauncher func(cmd *cobra.Command) error
	// viewNewWorkspace opens the workbench on the new-workspace form, for
	// tun3s init with no NAME. nil: only when stdout is a terminal.
	viewNewWorkspace func(cmd *cobra.Command) error
	training         Training
	ai               app.AI // AI explanations (WithAI)
}

// WithLogLoader sets how `tun3s log` reads files.
func WithLogLoader(l LogLoader) Option { return func(c *config) { c.loadLog = l } }

func withLogView(v func(*cobra.Command, *datalog.Frame) error) Option {
	return func(c *config) { c.view = v }
}

func newLogCmd(cfg *config) *cobra.Command {
	var info, findings bool
	var profile string
	cmd := &cobra.Command{
		Use:   "log FILE.csv",
		Short: "View a datalog CSV from any logging tool as charts",
		Long: `Open a datalog in the log viewer: stacked or overlaid charts of its
channels on a shared time axis, with a cursor that reads every value at one
moment.

tun3s reads CSV logs from any tool. It detects the delimiter, decimal commas,
metadata lines before the header, units, and the time column. The file is
only read, never changed.

In the viewer: h l move the cursor, + - zoom, 0 shows the whole log, j k pick
a channel, c chooses which channels to show, 1 and 2 switch between stacked
and overlaid charts, ? lists every key and q quits.

With --info, print what was imported instead of opening the viewer.

With --findings, list what the log shows, worst first: knock, timing pulled
on one cylinder, boost under or over its target, the wastegate at its
limit, a lean mixture at full throttle, intake air heating up, and
wheelspin. The checks run offline on the channels a mapping profile finds
(--profile, else the best match); a check whose channels are missing is
listed as skipped. The thresholds are starting points, not limits for your
engine, and tun3s doesn't judge whether a tune is safe.`,
		Example: "  tun3s log pulls.csv\n  tun3s log pulls.csv --findings --profile mhd",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if cfg.loadLog == nil {
				return errors.New("log import is not available in this build")
			}
			f, err := cfg.loadLog(args[0])
			if err != nil {
				return err
			}
			if info {
				printLogInfo(cmd, f)
				return nil
			}
			if findings {
				return printFindings(cmd, cfg, f, profile)
			}
			return cfg.view(cmd, f)
		},
	}
	cmd.Flags().BoolVar(&info, "info", false, "print the channels and import notes, then exit")
	cmd.Flags().BoolVar(&findings, "findings", false, "list the problems the log shows, then exit")
	cmd.Flags().StringVar(&profile, "profile", "", "mapping profile for --findings: generic, mhd, ds1 or your own")
	return cmd
}

func printLogInfo(cmd *cobra.Command, f *datalog.Frame) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "%s: %d samples, %d channels", f.Name, f.Len(), len(f.Channels))
	if f.TimeSynthetic {
		fmt.Fprintln(out, ", no time column")
	} else {
		fmt.Fprintf(out, ", %.1f s", f.Duration())
		if r := logview.New(f).Rate(); r > 0 {
			fmt.Fprintf(out, " at %.3g Hz", r)
		}
		fmt.Fprintln(out)
	}
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for _, c := range f.Channels {
		rng := "no values"
		if lo, hi, ok := c.Range(); ok {
			rng = logview.FormatValue(c, lo) + " – " + logview.FormatValue(c, hi)
		}
		fmt.Fprintf(tw, "  %s\t%s\t%s\n", c.Name, rng, c.Unit)
	}
	_ = tw.Flush()
	for _, w := range f.Warnings {
		fmt.Fprintln(out, "note:", w)
	}
}

func viewLog(cfg *config) func(*cobra.Command, *datalog.Frame) error {
	return func(cmd *cobra.Command, f *datalog.Frame) error {
		return workbench.RunLog(cmd.Context(), f, cfg.settings(cmd))
	}
}
