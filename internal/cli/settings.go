package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/tui/workbench"
)

// WithUI sets how the workbench reads its settings from config.yaml (theme,
// heatmap, steps, keymap) and keeps a theme chosen with Space v m.
func WithUI(load func() (app.UI, error), save func(app.UI) error) Option {
	return func(c *config) { c.loadUI, c.saveUI = load, save }
}

// settings loads the workbench settings. A problem is a warning on stderr:
// the workbench still opens, with the defaults for what it couldn't use.
func (c *config) settings(cmd *cobra.Command) workbench.Settings {
	st := workbench.Settings{SaveUI: c.saveUI, Host: c.host(), AI: c.ai, Profiles: c.env.Profiles}
	if c.loadUI != nil {
		ui, err := c.loadUI()
		if err != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: %v (using the default settings)\n", err)
		} else {
			st.UI = ui
		}
	}
	for _, p := range workbench.CheckSettings(st.UI) {
		fmt.Fprintln(cmd.ErrOrStderr(), "warning: config.yaml:", p)
	}
	return st
}
