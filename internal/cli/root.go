// Package cli implements the tun3s command line with cobra.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// BuildInfo describes the binary. It is filled in by cmd/tun3s.
type BuildInfo struct {
	Version string
	Commit  string
	Date    string
	Dirty   bool
}

// safetyNote is shown in --help (SPEC §9.6).
const safetyNote = `tun3s edits calibration files. It does not flash ECUs, correct checksums,
or check whether a tune is safe for your engine. You are responsible for
what you flash.`

// newRoot builds the command tree. Kept separate from Execute for tests.
func newRoot(info BuildInfo, stdout, stderr io.Writer, opts ...Option) *cobra.Command {
	cfg := &config{view: viewLog}
	for _, o := range opts {
		o(cfg)
	}
	root := &cobra.Command{
		Use:           "tun3s",
		Short:         "Terminal-first editor for ECU calibration files (TunerPro XDF + .bin)",
		Long:          "tun3s: your tunes, in your terminal.\n\n" + safetyNote,
		SilenceUsage:  true,
		SilenceErrors: true,
		// Until the workspace TUI lands (M2/M4), the bare command prints help.
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.AddCommand(newVersionCmd(info))
	root.AddCommand(newDemoCmd())
	root.AddCommand(newLogCmd(cfg))
	root.AddCommand(newOpenCmd(cfg), newLsCmd(cfg), newGetCmd(cfg), newDefcheckCmd(cfg))
	return root
}

// Execute runs the CLI and returns the process exit code.
func Execute(ctx context.Context, info BuildInfo, args []string, stdout, stderr io.Writer, opts ...Option) int {
	root := newRoot(info, stdout, stderr, opts...)
	root.SetArgs(args)
	if err := root.ExecuteContext(ctx); err != nil {
		if !errors.Is(err, context.Canceled) {
			fmt.Fprintln(stderr, "tun3s:", err)
		}
		return 1
	}
	return 0
}
