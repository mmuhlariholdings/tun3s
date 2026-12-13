package cli

import (
	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/tui/workbench"
)

// withSessionView replaces the workbench in tests, so no terminal is needed.
func withSessionView(v func(*cobra.Command, *app.Session) error) Option {
	return func(c *config) { c.viewSession = v }
}

func viewSession(cmd *cobra.Command, s *app.Session) error {
	return workbench.RunSession(cmd.Context(), s)
}

func newOpenCmd(cfg *config) *cobra.Command {
	var f files
	var stock string
	cmd := &cobra.Command{
		Use:   "open --xdf FILE --bin FILE [--stock FILE]",
		Short: "Open a definition and ROM in the workbench (read-only)",
		Long: `Open a TunerPro XDF and a ROM image in the workbench: a parameter list,
tabs of open tables, scalars and flags, and an inspector.

With --stock, tun3s compares the ROM with a stock ROM of the same size: changed
parameters are marked, the start screen lists every change, and tables can show
the difference (keys 1-4). Every file is opened read-only; editing arrives in M3
and workspaces in M4.

In the workbench: Ctrl+P finds anything, Space shows every action, / filters
the list, Enter opens, Tab moves between panes, Space h shows a parameter's
bytes, Esc steps back, ? lists every key and q quits.`,
		Example: `  tun3s open --xdf car.xdf --bin tune.bin --stock stock.bin`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := f.open(cfg, true)
			if err != nil {
				return err
			}
			if stock != "" {
				if err := s.OpenStock(cfg.loaders, stock); err != nil {
					return err
				}
			}
			view := cfg.viewSession
			if view == nil {
				view = viewSession
			}
			return view(cmd, s)
		},
	}
	f.register(cmd, "ROM image to open")
	cmd.Flags().StringVar(&stock, "stock", "", "stock ROM to compare with (same size as --bin)")
	return cmd
}
