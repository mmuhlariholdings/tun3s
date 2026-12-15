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
	cfg := &config{}
	cfg.view = viewLog(cfg)
	for _, o := range opts {
		o(cfg)
	}
	root := &cobra.Command{
		Use:           "tun3s",
		Short:         "Terminal-first editor for ECU calibration files (TunerPro XDF + .bin)",
		Long:          "tun3s: your tunes, in your terminal.\n\nWith no command, tun3s opens the workbench on the last workspace used, or\nthe one -w names. Start one with tun3s init NAME.\n\n" + safetyNote,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		// The bare command opens the workspace named by -w, or the last used.
		RunE: func(cmd *cobra.Command, _ []string) error { return openWorkspace(cmd, cfg) },
	}
	root.PersistentFlags().StringVarP(&cfg.wsRef, "workspace", "w", "", "workspace name or directory (default: the last used)")
	root.SetOut(stdout)
	root.SetErr(stderr)
	if cfg.stdin != nil {
		root.SetIn(cfg.stdin)
	}
	root.AddCommand(newVersionCmd(info))
	root.AddCommand(newDemoCmd(cfg))
	root.AddCommand(newLogCmd(cfg))
	root.AddCommand(newOpenCmd(cfg), newLsCmd(cfg), newGetCmd(cfg), newDefcheckCmd(cfg))
	root.AddCommand(newInitCmd(cfg), newImportCmd(cfg), newSetCmd(cfg), newDiffCmd(cfg), newExportCmd(cfg), newRevisionsCmd(cfg), newWsCmd(cfg), newOverlayCmd(cfg), newTableCmd(cfg), newKeysCmd(cfg))
	root.AddCommand(newExplainCmd(cfg), newAICmd(cfg))
	root.AddCommand(newProposeCmd(cfg), newProposalsCmd(cfg), newAcceptCmd(cfg), newRejectCmd(cfg))
	root.AddCommand(newProgrammeCmd(cfg), newGuardrailsCmd(cfg))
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
