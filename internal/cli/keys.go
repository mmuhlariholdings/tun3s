package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/tui/workbench"
)

func newKeysCmd(cfg *config) *cobra.Command {
	return &cobra.Command{
		Use:   "keys",
		Short: "List the workbench actions you can remap, with their keys",
		Long: `List every workbench action that config.yaml's keymap: section can give
another key, with its context and its key (your overrides included).

  keymap:
    table.overlay: w
    palette: ctrl+k

A key is one character, space, or ctrl and a letter. global keys work
everywhere, list keys in the parameter list, table keys in a table. An
override sends the action's default key, so the default keeps working
unless another override takes it. Problems are printed when tun3s starts.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			st := cfg.settings(cmd)
			fmt.Fprintf(cmd.OutOrStdout(), "%-24s %-7s %s\n", "ACTION", "WHERE", "KEY")
			for _, l := range workbench.KeymapLines(st.UI.Keymap) {
				fmt.Fprintln(cmd.OutOrStdout(), l)
			}
			return nil
		},
	}
}
