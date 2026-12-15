package cli

import (
	"fmt"
	"math"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
	"github.com/mmuhlariholdings/tun3s/internal/core/finding"
)

// mapLog maps f's columns with the named profile, else the best match; in a
// workspace with no --profile, the workspace's own profile and channel
// overrides win.
func (c *config) mapLog(f *datalog.Frame, w *app.Workspace, profile string) (*app.Log, error) {
	if w != nil && profile == "" {
		return w.MapFrame(f)
	}
	var ps []datalog.Profile
	if c.env.Profiles != nil {
		var err error
		if ps, err = c.env.Profiles(); err != nil {
			return nil, err
		}
	}
	return app.MapLog(f, ps, profile)
}

func printFindings(cmd *cobra.Command, cfg *config, f *datalog.Frame, profile string) error {
	l, err := cfg.mapLog(f, nil, profile)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	r := app.Findings(l)
	fmt.Fprintf(out, "%s: %.1f s, %s, mapped with the %s profile\n\n", f.Name, f.Duration(), pullCount(r.Pulls), orNone(l.Profile.Name))
	writeFindings(out, r)
	return nil
}

func pullCount(n int) string {
	if n == 1 {
		return "1 full-throttle pull"
	}
	return fmt.Sprintf("%d full-throttle pulls", n)
}

func orNone(s string) string {
	if s == "" {
		return "no"
	}
	return s
}

// writeFindings prints findings worst first, then the skipped checks.
func writeFindings(out interface{ Write([]byte) (int, error) }, r finding.Result) {
	if len(r.Findings) == 0 {
		fmt.Fprintln(out, "No findings in the checks that ran.")
	}
	for _, f := range r.Findings {
		fmt.Fprintf(out, "%-8s %s\n", strings.ToUpper(f.Severity.String()), f.Title)
		fmt.Fprintf(out, "         %s\n", f.Detail)
		var at []string
		for _, w := range f.Windows {
			at = append(at, windowText(w))
		}
		fmt.Fprintf(out, "         at %s\n", strings.Join(at, ", "))
	}
	if len(r.Skipped) > 0 {
		fmt.Fprintln(out, "\nNot checked:")
		for _, s := range r.Skipped {
			fmt.Fprintf(out, "  %s: needs %s\n", s.Kind, strings.Join(s.Missing, ", "))
		}
	}
	fmt.Fprintln(out, "\nThese checks use starting thresholds, not your engine's limits. tun3s doesn't judge whether a tune is safe.")
}

func windowText(w finding.Window) string {
	s := fmt.Sprintf("%.1f–%.1f s", w.From, w.To)
	if w.To-w.From < 0.05 {
		s = fmt.Sprintf("%.1f s", w.From)
	}
	var at []string
	if !math.IsNaN(w.RPM) {
		at = append(at, fmt.Sprintf("%.0f rpm", w.RPM))
	}
	if !math.IsNaN(w.Load) {
		at = append(at, fmt.Sprintf("load %.0f", w.Load))
	}
	if w.Gear > 0 {
		at = append(at, fmt.Sprintf("gear %d", w.Gear))
	}
	if len(at) > 0 {
		s += " (" + strings.Join(at, ", ") + ")"
	}
	return s
}
