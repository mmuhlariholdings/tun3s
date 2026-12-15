package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/edit"
)

const proposeNote = `Proposals are never applied by themselves: each passes tun3s's guardrails
(step limits, caps against stock, direction rules, the cells the findings
cover, and never limiters, knock control, component protection or
emissions systems), then waits for you to accept or reject it. Accepting
makes an ordinary edit, saved as a revision with a trailer naming who
proposed it. The limits are general starting points, not limits for your
engine; tun3s doesn't judge whether a tune is safe.`

// resolveLog finds the log to propose from: a workspace log by name, a
// file to import first, or the latest log.
func resolveLog(w *app.Workspace, ref string) (*app.Log, error) {
	if ref != "" {
		if _, err := os.Stat(ref); err == nil {
			for _, name := range w.Logs() {
				if name == baseName(ref) {
					return w.OpenLog(name)
				}
			}
			_, l, err := w.ImportLog(ref, "", nil)
			return l, err
		}
	}
	return w.OpenLog(ref)
}

func baseName(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}

func newProposeCmd(cfg *config) *cobra.Command {
	var useAI, prompt, yes bool
	var answer string
	cmd := &cobra.Command{
		Use:   "propose [LOG]",
		Short: "Propose fixes for what a log shows, for you to review",
		Long: `Propose edits that address the problems a log shows (see tun3s log
--findings). LOG is one of the workspace's logs, or a file to import first;
the latest log by default.

Without --ai, tun3s's own rules propose, offline: take timing out where
knock was logged, and richen lambda targets where the log ran lean. With
--ai, the configured model proposes, after showing the exact text it will
send and asking (--yes sends without asking). --prompt prints that text
and sends nothing, for any chat app; --answer FILE reads the app's JSON
answer back (- for standard input), through the same guardrails.

` + proposeNote,
		Example: `  tun3s propose
  tun3s propose pulls.csv --ai
  tun3s propose --prompt > ask.txt
  tun3s propose --answer reply.json`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			w, s, err := cfg.session(cmd)
			if err != nil {
				return err
			}
			ref := ""
			if len(args) == 1 {
				ref = args[0]
			}
			l, err := resolveLog(w, ref)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if !useAI && !prompt && answer == "" {
				set, err := w.ProposeRules(s, l)
				if err != nil {
					return err
				}
				printSet(out, s, set)
				return nil
			}
			req, err := w.PromptProposals(s, l)
			if err != nil {
				return err
			}
			if prompt {
				fmt.Fprintln(out, req.Clipboard())
				return nil
			}
			var ans app.AIAnswer
			if answer != "" {
				b, err := readAnswer(cmd, answer)
				if err != nil {
					return err
				}
				ans = app.AIAnswer{Text: string(b), Model: "a chat app, pasted"}
			} else {
				ex, aiCfg, err := cfg.ai.Explainer()
				if err != nil {
					return withPromptHint(err)
				}
				fmt.Fprintf(out, "This is the text tun3s will send to %s:\n\n%s\n\n", aiCfg.Model, req.Preview())
				if !yes && !confirm(cmd, "Send it? [y/N] ") {
					return errors.New("not sent")
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "Asking %s…\n", aiCfg.Model)
				if ans, err = ex.Explain(cmd.Context(), req); err != nil {
					return err
				}
			}
			set, err := w.SaveAIProposals(s, l, req, ans)
			if err != nil {
				return err
			}
			printSet(out, s, set)
			return nil
		},
	}
	cmd.Flags().BoolVar(&useAI, "ai", false, "ask the configured model instead of tun3s's rules")
	cmd.Flags().BoolVar(&prompt, "prompt", false, "print the text for the model and send nothing")
	cmd.Flags().StringVar(&answer, "answer", "", "read a model's JSON answer from FILE (- for standard input)")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "send without asking")
	return cmd
}

func readAnswer(cmd *cobra.Command, path string) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(cmd.InOrStdin())
	}
	return os.ReadFile(path)
}

func newProposalsCmd(cfg *config) *cobra.Command {
	return &cobra.Command{
		Use:   "proposals [SET]",
		Short: "List proposal sets, or show one",
		Long: `List the workspace's proposal sets, or show one (an ID, a unique prefix, or
"last"): each proposal's cells with their current, proposed and stock
values, its status, and what the guardrails dropped and why.`,
		Example: "  tun3s proposals\n  tun3s proposals last",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			w, s, err := cfg.session(cmd)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if len(args) == 1 {
				set, err := w.ProposalSet(args[0])
				if err != nil {
					return err
				}
				printSet(out, s, set)
				return nil
			}
			sets, err := w.ProposalSets()
			if err != nil {
				return err
			}
			if len(sets) == 0 {
				fmt.Fprintln(out, "No proposals yet: tun3s propose makes some from a log.")
				return nil
			}
			tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "SET\tFROM\tLOG\tPROPOSALS\tOPEN")
			for _, set := range sets {
				fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%d\n", set.ID, set.SourceText(), set.Log, len(set.Proposals), set.Open())
			}
			return tw.Flush()
		},
	}
}

// printSet shows a set: its findings, each proposal with its cells, what
// was dropped, the model's notes, and the note on what proposals are.
func printSet(out io.Writer, s *app.Session, set *app.ProposalSet) {
	fmt.Fprintf(out, "Proposals %s, from %s, for %s\n", set.ID, set.SourceText(), orNone(set.Log))
	if len(set.Findings) > 0 {
		fmt.Fprintln(out, "\nFindings:")
		for _, f := range set.Findings {
			fmt.Fprintln(out, "  "+f)
		}
	}
	if len(set.Proposals) == 0 {
		fmt.Fprintln(out, "\nNothing passed the guardrails.")
	}
	for _, p := range set.Proposals {
		dir := ""
		if p.Direction != "" {
			dir = ", " + p.Direction + " only"
		}
		fmt.Fprintf(out, "\n%s  %s (%s%s)  %s\n", p.ID, p.Param, p.Family, dir, p.Status)
		if p.Reason != "" {
			fmt.Fprintf(out, "    %s\n", p.Reason)
		}
		xs, ys := axisLabels(s, p)
		unit := ""
		if p.Unit != "" {
			unit = " " + p.Unit
		}
		for _, c := range p.Cells {
			at := fmt.Sprintf("%d:%d", c.Row+1, c.Col+1)
			if c.Row < len(ys) && c.Col < len(xs) {
				at += fmt.Sprintf(" (%s × %s)", ys[c.Row], xs[c.Col])
			} else if c.Col < len(xs) {
				at += " (" + xs[c.Col] + ")"
			}
			line := fmt.Sprintf("    %-22s %s → %s%s", at, trimNum(c.Current), trimNum(c.New), unit)
			if c.Stock != c.Current {
				line += "  (stock " + trimNum(c.Stock) + ")"
			}
			fmt.Fprintln(out, line)
		}
	}
	if len(set.Dropped) > 0 {
		fmt.Fprintln(out, "\nDropped by the guardrails:")
		for _, d := range set.Dropped {
			fmt.Fprintf(out, "  %s: %s\n", d.Param, d.Why)
		}
	}
	if set.Notes != "" {
		fmt.Fprintf(out, "\nNotes from %s:\n  %s\n", set.SourceText(), strings.ReplaceAll(set.Notes, "\n", "\n  "))
	}
	if set.Open() > 0 {
		fmt.Fprintf(out, "\nReview with tun3s accept %s p1 (--cells and --value accept part or a changed value) or tun3s reject %s p1.\n", set.ID, set.ID)
	}
	fmt.Fprintln(out, "\n"+app.ProposalNote)
}

func axisLabels(s *app.Session, p app.Proposal) (xs, ys []string) {
	q := s.Def.Lookup(p.ParamID)
	if q == nil {
		return nil, nil
	}
	rd, err := s.Read(q)
	if err != nil || rd.Table == nil {
		return nil, nil
	}
	return rd.Table.X.Labels, rd.Table.Y.Labels
}

func trimNum(v float64) string { return strconv.FormatFloat(v, 'g', 6, 64) }

// parseCells reads "8:9,8:8" (rows and columns from 1).
func parseCells(s string) ([]edit.Cell, error) {
	var out []edit.Cell
	for _, part := range strings.Split(s, ",") {
		c, err := parseCell(strings.TrimSpace(part))
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func parseCell(s string) (edit.Cell, error) {
	r, c, ok := strings.Cut(s, ":")
	ri, err1 := strconv.Atoi(strings.TrimSpace(r))
	ci, err2 := strconv.Atoi(strings.TrimSpace(c))
	if !ok || err1 != nil || err2 != nil || ri < 1 || ci < 1 {
		return edit.Cell{}, fmt.Errorf("%q: give a cell as ROW:COL, counting from 1", s)
	}
	return edit.Cell{Row: ri - 1, Col: ci - 1}, nil
}

func newAcceptCmd(cfg *config) *cobra.Command {
	var cellsArg, msg string
	var values []string
	cmd := &cobra.Command{
		Use:   "accept SET PROPOSAL",
		Short: "Accept a proposal, or some of its cells, as a revision",
		Long: `Apply a proposal (SET is an ID, a unique prefix or "last"; PROPOSAL is p1,
p2, …) and save it as a revision. --cells accepts only the cells listed;
--value ROW:COL=V changes a value before accepting (repeat it for more
cells). The guardrails are checked again against the ROM as it is now, so
a value outside them is refused. The revision's message names who
proposed the change.

` + proposeNote,
		Example: "  tun3s accept last p1\n  tun3s accept last p2 --cells 7:8,7:9 --value 7:9=16.5",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			w, s, err := cfg.session(cmd)
			if err != nil {
				return err
			}
			set, err := w.ProposalSet(args[0])
			if err != nil {
				return err
			}
			var only []edit.Cell
			if cellsArg != "" {
				if only, err = parseCells(cellsArg); err != nil {
					return err
				}
			}
			edits := map[edit.Cell]float64{}
			for _, v := range values {
				at, val, ok := strings.Cut(v, "=")
				c, err := parseCell(at)
				if err != nil {
					return err
				}
				f, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
				if !ok || err != nil {
					return fmt.Errorf("--value %q: give ROW:COL=VALUE", v)
				}
				edits[c] = f
			}
			res, err := w.Accept(s, set, args[1], only, edits)
			if err != nil {
				return err
			}
			if msg == "" {
				msg = fmt.Sprintf("accept proposal %s from %s", strings.ToLower(args[1]), set.SourceText())
			}
			rev, _, err := w.SaveRevision(s, msg)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "%s; saved as %s %s.\n", res.Summary(), rev.Short(), rev.Message)
			fmt.Fprintln(out, "tun3s doesn't judge whether a tune is safe: check the next log before going further.")
			return nil
		},
	}
	cmd.Flags().StringVar(&cellsArg, "cells", "", "accept only these cells: ROW:COL,… (from 1)")
	cmd.Flags().StringArrayVar(&values, "value", nil, "change a cell before accepting: ROW:COL=VALUE")
	cmd.Flags().StringVarP(&msg, "message", "m", "", "first line of the revision message")
	return cmd
}

func newRejectCmd(cfg *config) *cobra.Command {
	return &cobra.Command{
		Use:     "reject SET PROPOSAL",
		Short:   "Reject a proposal",
		Long:    "Mark a proposal rejected. The set keeps it, so the workspace's history shows what was proposed and what you decided.",
		Example: "  tun3s reject last p2",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			w, _, err := cfg.session(cmd)
			if err != nil {
				return err
			}
			set, err := w.ProposalSet(args[0])
			if err != nil {
				return err
			}
			if err := w.Reject(set, args[1]); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Rejected %s of %s.\n", strings.ToLower(args[1]), set.ID)
			return nil
		},
	}
}
