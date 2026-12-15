package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
	"github.com/mmuhlariholdings/tun3s/internal/core/guard"
	"github.com/mmuhlariholdings/tun3s/internal/core/programme"
)

const programmeNote = `A programme is a supervised loop (ADR-0024 §3): declare the car, log it,
let tun3s check the log, review one proposed step, save and flash it
yourself, log again. A log that isn't clean (knock, timing pulled, lean,
intake heat) turns the step into fixing that first, conservatively; a log
that got worse backs off the last step. Unanswered questions about the
car halve the limits. Every proposal passes the guardrails and waits for
you to accept it.`

func newProgrammeCmd(cfg *config) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "programme",
		Aliases: []string{"programmes", "program"},
		Short:   "Run a tuning programme: one supervised step per log",
		Long:    programmeNote + "\n\n" + app.SafetyStatement,
		Example: `  tun3s programme list
  tun3s programme start wheelspin --fuel "98 RON" --hardware stock --condition "60 000 km" --use road
  tun3s programme step pulls.csv
  tun3s accept last p1
  tun3s programme status
  tun3s programme stop`,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newProgrammeListCmd(cfg), newProgrammeStartCmd(cfg), newProgrammeStepCmd(cfg), newProgrammeStatusCmd(cfg), newProgrammeStopCmd(cfg))
	return cmd
}

func newProgrammeListCmd(cfg *config) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the programmes",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			for _, p := range programme.All() {
				fmt.Fprintf(out, "%s  %s (risk %d)\n    %s\n    Log: %s\n    %s\n    Needs: %s\n\n", p.ID, p.Title, p.Risk, p.Goal, p.Logs, p.Target, strings.Join(p.Needs, ", "))
			}
			if w, err := cfg.workspace(cmd); err == nil {
				if run, err := w.ActiveRun(); err == nil {
					fmt.Fprintf(out, "Running: %s, step %d next.\n\n", run.Prog().Title, len(run.Steps)+1)
				}
			}
			fmt.Fprintln(out, app.SafetyStatement)
			return nil
		},
	}
}

func newProgrammeStartCmd(cfg *config) *cobra.Command {
	var d programme.Declaration
	cmd := &cobra.Command{
		Use:   "start PROGRAMME",
		Short: "Start a programme, with what you declare about the car",
		Long: `Start a programme by ID or title (tun3s programme list). Declare the car
with the flags: any of --fuel, --hardware, --condition and --use left out
halves the limits the programme works to. Throttle response needs --feel
sharper or softer. Only one programme runs at a time.

` + app.SafetyStatement,
		Example: `  tun3s programme start fix
  tun3s programme start throttle --feel sharper --fuel "95 RON" --hardware stock --condition good --use road`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			w, err := cfg.workspace(cmd)
			if err != nil {
				return err
			}
			run, err := w.StartProgramme(args[0], d)
			if err != nil {
				return err
			}
			p := run.Prog()
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Started %s (%s).\n%s\nDeclared: %s.\n", p.Title, run.ID, p.Goal, run.Declared.Summary())
			if miss := p.Missing(run.Declared); len(miss) > 0 {
				fmt.Fprintf(out, "Not declared: %s, so the programme uses half the limits.\n", strings.Join(miss, ", "))
			}
			fmt.Fprintf(out, "\nNext: %s Then run tun3s programme step LOG.\n\n%s\n", p.Logs, app.SafetyStatement)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&d.Fuel, "fuel", "", `fuel used, such as "98 RON" or E30`)
	f.StringVar(&d.Hardware, "hardware", "", "hardware changes: turbo, intercooler, intake, exhaust, fuel pump, or stock")
	f.StringVar(&d.Condition, "condition", "", "mileage and known faults")
	f.StringVar(&d.Use, "use", "", "road, track, towing…")
	f.StringVar(&d.Feel, "feel", "", "throttle response: sharper or softer")
	return cmd
}

func newProgrammeStepCmd(cfg *config) *cobra.Command {
	var useAI, prompt, yes bool
	var answer string
	cmd := &cobra.Command{
		Use:   "step [LOG]",
		Short: "Check a log and take the running programme's next step",
		Long: `Check a log against the running programme and take its next step. LOG is
one of the workspace's logs, or a file to import first; the latest log by
default. A log the programme can't use (a channel missing, too short)
says why and changes nothing.

Without --ai, tun3s's rules propose. With --ai, the configured model
proposes, after showing the exact text it will send; --prompt prints that
text for any chat app and --answer FILE reads its JSON answer back.
Back-offs, the end and the caps are tun3s's own decisions, with or
without --ai.

` + app.SafetyStatement,
		Example: "  tun3s programme step pulls.csv\n  tun3s programme step --ai",
		Args:    cobra.MaximumNArgs(1),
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
			var run *app.Run
			var set *app.ProposalSet
			if useAI || prompt || answer != "" {
				req, err := w.PromptProgramme(s, l)
				switch {
				case errors.Is(err, app.ErrNoAIStep):
					fmt.Fprintln(out, "This step is tun3s's own; no model is asked.")
				case err != nil:
					return err
				case prompt:
					fmt.Fprintln(out, req.Clipboard())
					return nil
				default:
					ans, err := askModel(cmd, cfg, req, answer, yes)
					if err != nil {
						return err
					}
					if run, set, err = w.SaveProgrammeAI(s, l, req, ans); err != nil {
						return err
					}
				}
			}
			if run == nil {
				if run, set, err = w.ProgrammeStep(s, l); err != nil {
					return err
				}
			}
			printStep(out, run, run.Steps[len(run.Steps)-1])
			if set != nil {
				fmt.Fprintln(out)
				printSet(out, s, set)
			}
			if run.Active() {
				fmt.Fprintf(out, "\nNext: review the proposals, save and flash a revision yourself, then: %s Then tun3s programme step LOG again, or tun3s programme stop.\n", run.Prog().Logs)
			} else {
				fmt.Fprintf(out, "\nThe programme has %s: %s\n", run.Status, run.Ended)
			}
			fmt.Fprintln(out, "\n"+app.SafetyStatement)
			return nil
		},
	}
	cmd.Flags().BoolVar(&useAI, "ai", false, "ask the configured model instead of tun3s's rules")
	cmd.Flags().BoolVar(&prompt, "prompt", false, "print the text for the model and send nothing")
	cmd.Flags().StringVar(&answer, "answer", "", "read a model's JSON answer from FILE (- for standard input)")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "send without asking")
	return cmd
}

// askModel gets a model's answer: pasted from a file, or sent after the
// user sees the text and agrees.
func askModel(cmd *cobra.Command, cfg *config, req app.AIRequest, answer string, yes bool) (app.AIAnswer, error) {
	if answer != "" {
		b, err := readAnswer(cmd, answer)
		if err != nil {
			return app.AIAnswer{}, err
		}
		return app.AIAnswer{Text: string(b), Model: "a chat app, pasted"}, nil
	}
	ex, aiCfg, err := cfg.ai.Explainer()
	if err != nil {
		return app.AIAnswer{}, withPromptHint(err)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "This is the text tun3s will send to %s:\n\n%s\n\n", aiCfg.Model, req.Preview())
	if !yes && !confirm(cmd, "Send it? [y/N] ") {
		return app.AIAnswer{}, errors.New("not sent")
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "Asking %s…\n", aiCfg.Model)
	return ex.Explain(cmd.Context(), req)
}

func printStep(out io.Writer, run *app.Run, st app.Step) {
	fmt.Fprintf(out, "%s, step %d (%s), from %s\n  %s\n", run.Prog().Title, st.N, st.Mode, orNone(st.Log), st.Note)
	if len(st.Regressions) > 0 {
		fmt.Fprintf(out, "  Worse than the last log: %s\n", strings.Join(st.Regressions, ", "))
	}
}

func newProgrammeStatusCmd(cfg *config) *cobra.Command {
	return &cobra.Command{
		Use:   "status [RUN]",
		Short: "Show the running programme, or a past run",
		Long:  "Show a run (an ID or \"last\"; the running one by default): what was\ndeclared, the limits it works to, and each step.\n\n" + app.SafetyStatement,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			w, err := cfg.workspace(cmd)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			var run *app.Run
			if len(args) == 1 {
				run, err = w.Run(args[0])
			} else {
				run, err = w.ActiveRun()
			}
			if errors.Is(err, app.ErrNoRun) && len(args) == 0 {
				runs, _ := w.Runs()
				fmt.Fprintf(out, "No programme is running (%d run before): tun3s programme start PROGRAMME starts one.\n\n%s\n", len(runs), app.SafetyStatement)
				return nil
			}
			if err != nil {
				return err
			}
			p := run.Prog()
			fmt.Fprintf(out, "%s (%s): %s", p.Title, run.ID, run.Status)
			if run.Ended != "" {
				fmt.Fprintf(out, ": %s", run.Ended)
			}
			fmt.Fprintf(out, "\nDeclared: %s.\n", run.Declared.Summary())
			scale := p.Scale(run.Declared)
			lim := app.Limits(cfg.env).Scale(scale)
			if scale < 1 {
				fmt.Fprintf(out, "Not declared: %s, so the limits are halved.\n", strings.Join(p.Missing(run.Declared), ", "))
			}
			fmt.Fprintln(out, "Limits:")
			for _, g := range app.GuardFamilies {
				if p.Touches(g.Family) || p.ID == programme.Fix {
					fmt.Fprintf(out, "  %-9s %s\n", g.Name, lim.Describe(g.Family, g.Unit))
				}
			}
			if len(run.Steps) == 0 {
				fmt.Fprintf(out, "\nNo steps yet. %s Then tun3s programme step LOG.\n", p.Logs)
			}
			for _, st := range run.Steps {
				fmt.Fprintln(out)
				printStep(out, run, st)
				if st.Set != "" {
					fmt.Fprintf(out, "  Proposals: %s\n", st.Set)
				}
			}
			fmt.Fprintln(out, "\n"+app.SafetyStatement)
			return nil
		},
	}
}

func newProgrammeStopCmd(cfg *config) *cobra.Command {
	var why string
	cmd := &cobra.Command{
		Use:   "stop",
		Short: "Stop the running programme",
		Long:  "Stop the running programme. Its proposals stay, to accept or reject as\nany others.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			w, err := cfg.workspace(cmd)
			if err != nil {
				return err
			}
			run, err := w.StopProgramme(why)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Stopped %s after %d steps: %s.\n", run.Prog().Title, len(run.Steps), run.Ended)
			return nil
		},
	}
	cmd.Flags().StringVar(&why, "why", "", "why, for the run's record")
	return cmd
}

// --- guardrails ----------------------------------------------------------------

func newGuardrailsCmd(cfg *config) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "guardrails",
		Short: "Show the limits every proposal is checked against",
		Long: `Show, per family, how far one proposed step may move a value and how far
from stock it may go in all: tun3s's defaults, lowered by the guardrails:
section of config.yaml, or widened by expert bounds you confirmed.

` + proposeNote,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			lim, def, hard := app.Limits(cfg.env), guard.Defaults(), guard.HardCeilings()
			tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "FAMILY\tLIMITS\tDEFAULT\tHARD CEILING")
			for _, g := range app.GuardFamilies {
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", g.Name, lim.Describe(g.Family, g.Unit), short(def, g), short(hard, g))
			}
			if err := tw.Flush(); err != nil {
				return err
			}
			if err := app.ExpertWarnings(cfg.env); err != nil {
				fmt.Fprintf(out, "\nExpert bounds widen nothing: %v\n", err)
			}
			fmt.Fprintln(out, "\nNever touched: limiters, knock control, component protection and emissions systems.\nProgrammes halve these limits until you declare the car.\n\n"+app.SafetyStatement)
			return nil
		},
	}
	cmd.AddCommand(newExpertCmd(cfg))
	return cmd
}

func short(l guard.Limits, g app.GuardFamily) string {
	return strings.TrimPrefix(l.Describe(g.Family, g.Unit), "at most ")
}

func newExpertCmd(cfg *config) *cobra.Command {
	var step, capv float64
	var clear bool
	cmd := &cobra.Command{
		Use:   "expert FAMILY",
		Short: "Widen a family's limits, up to the hard ceilings, with your typed confirmation",
		Long: `Widen how far proposals may move a family (ignition, fuel, boost, torque,
pedal): --step a step and --cap from stock in all, in degrees for ignition,
hPa for boost, and percent for the rest. Nothing goes past tun3s's hard
ceilings, and nothing ever touches limiters, knock control, component
protection or emissions systems. You type a sentence to confirm; it is
kept in config.yaml with the bounds, and editing the numbers without it
widens nothing. --clear goes back to the defaults.

There is no mode that turns the guardrails off.

` + app.SafetyStatement,
		Example: "  tun3s guardrails expert ignition --step 3 --cap 8\n  tun3s guardrails expert fuel --clear",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			g, ok := app.LookupGuardFamily(args[0])
			if !ok {
				return fmt.Errorf("%q: use ignition, fuel, boost, torque or pedal", args[0])
			}
			if cfg.env.SaveExpertBound == nil {
				return errors.New("expert bounds can't be saved here")
			}
			out := cmd.OutOrStdout()
			if clear {
				if err := cfg.env.SaveExpertBound(g.Family, guard.Limit{}, ""); err != nil {
					return err
				}
				fmt.Fprintf(out, "Expert bounds for %s cleared: back to the defaults.\n", g.Name)
				return nil
			}
			if step <= 0 || capv <= 0 {
				return errors.New("give --step and --cap, both above 0 (or --clear)")
			}
			l := guard.Limit{RelStep: step, RelCap: capv}
			if g.Unit != "" {
				l = guard.Limit{AbsStep: step, AbsCap: capv}
			}
			if _, notes := guard.Defaults().Expert(map[explain.Family]guard.Limit{g.Family: l}); len(notes) > 0 {
				return fmt.Errorf("%s (the hard ceiling is %s)", strings.Join(notes, "; "), short(guard.HardCeilings(), g))
			}
			phrase := guard.ExpertPhrase(g.Family, l)
			fmt.Fprintf(out, "Wider limits let proposals change more, faster. tun3s's limits are general starting points, not your engine's.\nType this to confirm:\n  %s\n> ", phrase)
			typed, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
			if err := cfg.env.SaveExpertBound(g.Family, l, typed); err != nil {
				return err
			}
			fmt.Fprintf(out, "Saved: %s now %s.\n\n%s\n", g.Name, short(app.Limits(cfg.env), g), app.SafetyStatement)
			return nil
		},
	}
	cmd.Flags().Float64Var(&step, "step", 0, "at most this much a step")
	cmd.Flags().Float64Var(&capv, "cap", 0, "at most this far from stock in all")
	cmd.Flags().BoolVar(&clear, "clear", false, "go back to the defaults")
	return cmd
}
