package cli

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/tui/workbench"
)

// WithSaver sets how the workbench saves the working ROM (fsx.AtomicWrite).
// Without one, saving reports that it isn't available.
func WithSaver(save app.Saver) Option { return func(c *config) { c.save = save } }

// withSessionView replaces the workbench in tests, so no terminal is needed.
func withSessionView(v func(*cobra.Command, *app.Session) error) Option {
	return func(c *config) { c.viewSession = v }
}

func viewSession(cfg *config) func(*cobra.Command, *app.Session) error {
	return func(cmd *cobra.Command, s *app.Session) error {
		return workbench.RunSession(cmd.Context(), s, cfg.save, cfg.settings(cmd))
	}
}

func viewWorkspace(cfg *config) func(*cobra.Command, *app.Workspace, *app.Session) error {
	return func(cmd *cobra.Command, w *app.Workspace, s *app.Session) error {
		return workbench.RunWorkspace(cmd.Context(), w, s, cfg.save, cfg.settings(cmd))
	}
}

// openWorkspace opens the workbench on a workspace: -w, or the last used.
// With no workspace yet it explains how to start.
func openWorkspace(cmd *cobra.Command, cfg *config) error {
	if cfg.env.Files == nil {
		return cmd.Help()
	}
	w, s, err := cfg.session(cmd)
	if errors.Is(err, app.ErrNoWorkspace) && cfg.wsRef == "" {
		view := cfg.viewLauncher
		if view == nil && isTerminal(cmd.OutOrStdout()) {
			view = func(cmd *cobra.Command) error { return workbench.RunLauncher(cmd.Context(), cfg.settings(cmd)) }
		}
		if view != nil {
			return view(cmd)
		}
		fmt.Fprintln(cmd.OutOrStdout(), `No workspace yet. Create one and import your files:

  tun3s init NAME
  tun3s import bin stock.bin --as stock
  tun3s import bin tune.bin
  tun3s import xdf car.xdf

or open files directly with tun3s open --xdf FILE --bin FILE, or try tun3s demo.
tun3s --help lists every command.`)
		return nil
	}
	if err != nil {
		return err
	}
	cfg.remember(app.RecentSession{Workspace: w.Config.Name})
	view := cfg.viewWorkspace
	if view == nil {
		view = viewWorkspace(cfg)
	}
	return view(cmd, w, s)
}

func newOpenCmd(cfg *config) *cobra.Command {
	var f files
	var stock string
	cmd := &cobra.Command{
		Use:   "open --xdf FILE --bin FILE [--stock FILE]",
		Short: "Open a definition and ROM in the workbench to edit",
		Long: `Open a TunerPro XDF and a ROM image in the workbench: a parameter list,
tabs of open tables, scalars and flags, and an inspector.

With --stock, tun3s compares the ROM with a stock ROM of the same size: changed
parameters are marked, the start screen lists every change, and tables can show
the difference (keys 1-4).

Edits change the ROM in memory: = + - * % set or change the selected values,
u undoes and U redoes. Space w saves to a working copy next to the ROM
(tune.bin → tune.working.bin); the files you open are never written.
Revisions and workspaces arrive in M4.

In the workbench: Ctrl+P finds anything, Space shows every action, / filters
the list, Enter opens, Tab moves between panes, v selects cells, Space h shows
a parameter's bytes, Esc steps back, ? lists every key and q quits.`,
		Example: `  tun3s open --xdf car.xdf --bin tune.bin --stock stock.bin`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := f.open(cmd, cfg, true)
			if err != nil {
				return err
			}
			if stock != "" {
				if err := s.OpenStock(cfg.loaders, stock); err != nil {
					return err
				}
			}
			cfg.remember(app.RecentSession{Def: s.DefPath, ROM: s.BinPath, Stock: s.StockPath})
			view := cfg.viewSession
			if view == nil {
				view = viewSession(cfg)
			}
			return view(cmd, s)
		},
	}
	f.register(cmd, "ROM image to open")
	cmd.Flags().StringVar(&stock, "stock", "", "stock ROM to compare with (same size as --bin)")
	return cmd
}

// isTerminal reports whether w is a terminal: the launcher is a full-screen
// view, so piped output gets the text instead.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
