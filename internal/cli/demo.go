package cli

import (
	"github.com/mmuhlariholdings/tun3s/internal/tui/workbench"
	"github.com/spf13/cobra"
)

func newDemoCmd(cfg *config) *cobra.Command {
	return &cobra.Command{
		Use:   "demo",
		Short: "Try the terminal UI with built-in sample data (read-only prototype)",
		Long: `Open a prototype of the tun3s UI with synthetic sample data.

Nothing is read from or written to disk. Use it to get a feel for the
workbench: Ctrl+P finds anything, Space shows every action, / filters the
list, Enter opens, Tab moves between panes, Esc steps back, ? lists every
key and q quits. Space l opens a sample datalog in the log viewer.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return workbench.Run(cmd.Context(), cfg.settings(cmd))
		},
	}
}
