package cli

import (
	"github.com/mmuhlariholdings/tun3s/internal/tui/demo"
	"github.com/spf13/cobra"
)

func newDemoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "demo",
		Short: "Try the terminal UI with built-in sample data (read-only prototype)",
		Long: `Open a prototype of the tun3s UI with synthetic sample data.

Nothing is read from or written to disk. Use it to get a feel for the
navigation: :tables, :scalars, :flags, :all, :cat, :diff, / to filter,
Enter to open, Tab to switch display modes, Esc to go back, ? for help,
and :q to quit.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return demo.Run(cmd.Context())
		},
	}
}
