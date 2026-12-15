package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

// WithAI sets how AI explanations are configured and reached (ADR-0018).
func WithAI(a app.AI) Option { return func(c *config) { c.ai = a } }

const aiNote = `AI explanations are off until you turn them on with tun3s ai enable and a
key is available (ANTHROPIC_API_KEY, or tun3s ai key). tun3s connects only
when you ask, shows the exact text it will send first, and sends parameter
names, descriptions, units, axes and values: never the ROM, file paths or
your revision history. Answers are AI-generated and can be wrong; tun3s
doesn't judge whether a tune is safe.`

// --- explain ---------------------------------------------------------------------

func newExplainCmd(cfg *config) *cobra.Command {
	var what, prompt, yes, note bool
	var from, to, logFile, profile string
	cmd := &cobra.Command{
		Use:   "explain [PARAM]",
		Short: "Ask an AI model what a change, or a whole set of changes, means",
		Long: `Explain PARAM's change from stock with an AI model, or with no PARAM what
all the changes add up to (stock against the working ROM, or --from and
--to revisions). --what asks what PARAM is instead. tun3s prints the exact
text it will send and asks before sending; --yes sends without asking.
--note keeps the answer in the workspace's notes/, committed.

--log FILE asks what a datalog shows: tun3s runs its offline checks (see
tun3s log --findings) and sends the full-throttle pulls, the findings, the
samples around each one and, in a workspace, the related parameters. It
works outside a workspace too.

--prompt prints the text and sends nothing, for pasting into any chat app;
it works with AI off.

` + aiNote,
		Example: `  tun3s explain "Boost limit"
  tun3s explain --what "Custom map 3"
  tun3s explain --from flashed-2026-12-12 --to HEAD
  tun3s explain --log pulls.csv
  tun3s explain --prompt > stage1.txt`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if logFile != "" {
				if len(args) > 0 || what || from != "" || to != "" {
					return errors.New("--log explains a datalog: leave out PARAM, --what, --from and --to")
				}
			} else if profile != "" {
				return errors.New("--profile goes with --log")
			}
			w, s, err := cfg.session(cmd)
			if err != nil {
				if logFile == "" || cfg.wsRef != "" || !errors.Is(err, app.ErrNoWorkspace) {
					return err
				}
				w, s = nil, nil // a log needs no workspace
			}
			if note && w == nil {
				return errors.New("--note saves into a workspace: open one with -w, or leave out --note")
			}
			var req app.AIRequest
			switch {
			case logFile != "":
				if req, err = cfg.logRequest(w, s, logFile, profile); err != nil {
					return err
				}
			case len(args) == 1:
				if from != "" || to != "" {
					return errors.New("--from and --to compare revisions: leave out PARAM")
				}
				p, err := s.Find(args[0])
				if err != nil {
					return err
				}
				if what {
					req, err = app.PromptWhat(s, w.Config.Vehicle, p)
				} else {
					req, err = app.PromptChange(s, w.Config.Vehicle, p)
				}
				if err != nil {
					return err
				}
			case what:
				return errors.New("--what needs a PARAM")
			default:
				a, b := app.RevStock, app.RevWorking
				if from != "" {
					a = from
				}
				if to != "" {
					b = to
				}
				ch, err := w.Diff(s.Def, a, b)
				if err != nil {
					return err
				}
				if ch.Empty() {
					return fmt.Errorf("nothing to explain: %s and %s are the same", a, b)
				}
				label := "this ROM against stock"
				if from != "" || to != "" {
					label = a + " → " + b
				}
				req = app.PromptChanges(s, w.Config.Vehicle, label, ch)
			}
			out := cmd.OutOrStdout()
			if prompt {
				fmt.Fprintln(out, req.Clipboard())
				return nil
			}
			ex, aiCfg, err := cfg.ai.Explainer()
			if err != nil {
				return withPromptHint(err)
			}
			fmt.Fprintf(out, "This is the text tun3s will send to %s:\n\n%s\n\n", aiCfg.Model, req.Preview())
			if !yes {
				if !confirm(cmd, "Send it? [y/N] ") {
					return errors.New("not sent")
				}
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "Asking %s…\n", aiCfg.Model)
			ans, err := ex.Explain(cmd.Context(), req)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "\n%s\n\n%s\n", ans.Label(), ans.Text)
			if note {
				rel, err := w.SaveNote(req.Title, ans)
				if err != nil {
					return err
				}
				fmt.Fprintf(out, "\nSaved as %s.\n", rel)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&what, "what", false, "ask what PARAM is")
	cmd.Flags().StringVar(&from, "from", "", "explain the changes from this revision (default: stock)")
	cmd.Flags().StringVar(&to, "to", "", "explain the changes up to this revision (default: working)")
	cmd.Flags().StringVar(&logFile, "log", "", "explain what this datalog shows")
	cmd.Flags().StringVar(&profile, "profile", "", "mapping profile for --log: generic, mhd, ds1 or your own")
	cmd.Flags().BoolVar(&prompt, "prompt", false, "print the text and send nothing")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "send without asking")
	cmd.Flags().BoolVar(&note, "note", false, "save the answer as a workspace note")
	return cmd
}

// logRequest builds the troubleshooting prompt for a datalog; w and s may be
// nil outside a workspace.
func (c *config) logRequest(w *app.Workspace, s *app.Session, path, profile string) (app.AIRequest, error) {
	if c.loadLog == nil {
		return app.AIRequest{}, errors.New("no log loader configured")
	}
	f, err := c.loadLog(path)
	if err != nil {
		return app.AIRequest{}, err
	}
	l, err := c.mapLog(f, w, profile)
	if err != nil {
		return app.AIRequest{}, err
	}
	vehicle := ""
	if w != nil {
		vehicle = w.Config.Vehicle
	}
	return app.PromptLog(l, app.Findings(l), s, vehicle), nil
}

func withPromptHint(err error) error {
	if errors.Is(err, app.ErrAIOff) || errors.Is(err, app.ErrNoAIKey) || errors.Is(err, app.ErrNoAI) {
		return fmt.Errorf("%w\n(tun3s explain --prompt prints the text to paste into any chat app)", err)
	}
	return err
}

func confirm(cmd *cobra.Command, question string) bool {
	fmt.Fprint(cmd.OutOrStdout(), question)
	line, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	a := strings.ToLower(strings.TrimSpace(line))
	return a == "y" || a == "yes"
}

// --- ai ----------------------------------------------------------------------------

func newAICmd(cfg *config) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ai",
		Short: "Show or change the AI explanation settings",
		Long:  "With no subcommand, show whether AI explanations are on, the model, and\nwhere the key comes from.\n\n" + aiNote,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, src, err := cfg.ai.Settings()
			if err != nil {
				return err
			}
			printAI(cmd.OutOrStdout(), c, src)
			return nil
		},
	}
	var model string
	enable := &cobra.Command{
		Use:   "enable",
		Short: "Turn AI explanations on, optionally with another model",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cfg.updateAI(cmd, func(c *app.AIConfig) {
				c.Enabled = true
				if model != "" {
					c.Model = model
				}
			})
		},
	}
	enable.Flags().StringVar(&model, "model", "", "the model to use, e.g. "+app.DefaultAIModel)
	disable := &cobra.Command{
		Use:   "disable",
		Short: "Turn AI explanations off and delete the saved key",
		Long: `Turn AI explanations off and forget them: the ai: section of config.yaml
and the saved key file are deleted. Notes already saved in a workspace
stay. A key in ANTHROPIC_API_KEY is your shell's: unset it yourself.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			env, err := cfg.ai.Disable()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintln(out, "AI explanations are off; the settings and the saved key are deleted.")
			if env != "" {
				fmt.Fprintf(out, "%s is still set in your environment: unset it to remove that key too.\n", env)
			}
			return nil
		},
	}
	var remove bool
	key := &cobra.Command{
		Use:   "key",
		Short: "Save the API key in a file only you can read",
		Long: `Read an API key from standard input and keep it in the config directory
in a file only you can read (mode 0600), never in config.yaml or a
workspace. ANTHROPIC_API_KEY, when set, takes precedence. --remove deletes
the file. In a terminal the key shows as you paste it; to avoid that, pipe
it in, or use Space a e in the workbench, which masks it.`,
		Example: "  tun3s ai key < ~/claude.key\n  tun3s ai key --remove",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if cfg.ai.SaveKey == nil || cfg.ai.Config == nil {
				return app.ErrNoAI
			}
			c, _, err := cfg.ai.Settings()
			if err != nil {
				return err
			}
			if remove {
				if err := cfg.ai.SaveKey(c.Provider, ""); err != nil {
					return err
				}
				fmt.Fprintln(cmd.OutOrStdout(), "Key file removed.")
				return nil
			}
			if isTerminal(cmd.OutOrStdout()) {
				fmt.Fprint(cmd.OutOrStdout(), "Paste the key and press Enter: ")
			}
			line, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
			if err != nil && !errors.Is(err, io.EOF) {
				return err
			}
			if strings.TrimSpace(line) == "" {
				return errors.New("no key given")
			}
			if err := cfg.ai.SaveKey(c.Provider, line); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Key saved. Check it with tun3s ai test.")
			return nil
		},
	}
	key.Flags().BoolVar(&remove, "remove", false, "delete the key file")
	test := &cobra.Command{
		Use:   "test",
		Short: "Check the key and the model, sending no tune data",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ex, c, err := cfg.ai.Explainer()
			if err != nil {
				return err
			}
			if err := ex.Test(cmd.Context()); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Connected: %s answers with this key.\n", c.Model)
			return nil
		},
	}
	cmd.AddCommand(enable, disable, key, test)
	return cmd
}

func (c *config) updateAI(cmd *cobra.Command, change func(*app.AIConfig)) error {
	if c.ai.Config == nil || c.ai.SaveConfig == nil {
		return app.ErrNoAI
	}
	cur, err := c.ai.Config()
	if err != nil {
		return err
	}
	change(&cur)
	if err := c.ai.SaveConfig(cur); err != nil {
		return err
	}
	s, src, err := c.ai.Settings()
	if err != nil {
		return err
	}
	printAI(cmd.OutOrStdout(), s, src)
	return nil
}

func printAI(out io.Writer, c app.AIConfig, keySource string) {
	state := "off"
	if c.Enabled {
		state = "on"
	}
	key := "none: set ANTHROPIC_API_KEY or run tun3s ai key"
	if keySource != "" {
		key = "from " + keySource
	}
	fmt.Fprintf(out, "AI explanations  %s\nprovider         %s\nmodel            %s\nkey              %s\n", state, c.Provider, c.Model, key)
	switch {
	case !c.Enabled:
		fmt.Fprintln(out, "\nTurn them on with tun3s ai enable.")
	case keySource == "":
		fmt.Fprintln(out, "\nAdd a key to use them.")
	}
}
