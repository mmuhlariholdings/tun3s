package cli

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/infra/logcsv"
)

type cliExplainer struct {
	got    []app.AIRequest
	tested int
}

func (f *cliExplainer) Explain(_ context.Context, r app.AIRequest) (app.AIAnswer, error) {
	f.got = append(f.got, r)
	return app.AIAnswer{Text: "It raises the limit.", Model: "fake-model"}, nil
}
func (f *cliExplainer) Test(context.Context) error { f.tested++; return nil }

// memAI keeps the AI settings in memory.
func memAI(fake *cliExplainer) (*app.AIConfig, *string, app.AI) {
	cfg, key := &app.AIConfig{}, new(string)
	return cfg, key, app.AI{
		Config:      func() (app.AIConfig, error) { return *cfg, nil },
		SaveConfig:  func(c app.AIConfig) error { *cfg = c; return nil },
		ClearConfig: func() error { *cfg = app.AIConfig{}; return nil },
		Key: func(string) (string, string, error) {
			if *key == "" {
				return "", "", nil
			}
			return *key, "the key file", nil
		},
		SaveKey: func(_, k string) error { *key = strings.TrimSpace(k); return nil },
		New: func(app.AIConfig, string) (app.Explainer, error) {
			if fake == nil {
				return nil, errors.New("no explainer in this test")
			}
			return fake, nil
		},
	}
}

func TestAICommands(t *testing.T) {
	fake := &cliExplainer{}
	cfg, key, ai := memAI(fake)
	opts := wsOpts(t, WithAI(ai))
	if code, out, _ := runWith(t, opts, "ai"); code != 0 || !strings.Contains(out, "AI explanations  off") || !strings.Contains(out, "key              none") {
		t.Errorf("status: %d %q", code, out)
	}
	if code, _, errOut := runWith(t, opts, "ai", "test"); code == 0 || !strings.Contains(errOut, "off") || fake.tested != 0 {
		t.Errorf("test while off: %d %q", code, errOut)
	}
	if code, out, _ := runWith(t, opts, "ai", "enable", "--model", "claude-x"); code != 0 || !cfg.Enabled || cfg.Model != "claude-x" || !strings.Contains(out, "Add a key") {
		t.Errorf("enable: %d %q %+v", code, out, cfg)
	}
	if code, _, errOut := runWith(t, opts, "ai", "test"); code == 0 || !strings.Contains(errOut, "no API key") {
		t.Errorf("test without a key: %d %q", code, errOut)
	}
	var out, errOut bytes.Buffer
	if code := executeIn(t, opts, strings.NewReader("sk-123\n"), &out, &errOut, "ai", "key"); code != 0 || *key != "sk-123" || strings.Contains(out.String(), "sk-123") {
		t.Errorf("key: %d %q %q", code, out.String(), errOut.String())
	}
	if code := executeIn(t, opts, strings.NewReader("\n"), &out, &errOut, "ai", "key"); code == 0 {
		t.Error("an empty key was accepted")
	}
	if code, out, _ := runWith(t, opts, "ai", "test"); code != 0 || fake.tested != 1 || !strings.Contains(out, "claude-x answers") {
		t.Errorf("test: %d %q", code, out)
	}
	if code, out, _ := runWith(t, opts, "ai"); code != 0 || !strings.Contains(out, "from the key file") || strings.Contains(out, "sk-123") {
		t.Errorf("status with a key: %q", out)
	}
	if code, _, _ := runWith(t, opts, "ai", "key", "--remove"); code != 0 || *key != "" {
		t.Errorf("remove: %d %q", code, *key)
	}
	*key = "sk-456"
	if code, out, _ := runWith(t, opts, "ai", "disable"); code != 0 || cfg.Enabled || cfg.Model != "" || *key != "" || !strings.Contains(out, "key are deleted") {
		t.Errorf("disable: %d %q %+v %q", code, out, cfg, *key)
	}
	if code, _, errOut := runWith(t, wsOpts(t), "ai", "enable"); code == 0 || !strings.Contains(errOut, "aren't available") {
		t.Errorf("no AI ports: %d %q", code, errOut)
	}
}

func TestExplainCommand(t *testing.T) {
	fake := &cliExplainer{}
	cfg, key, ai := memAI(fake)
	opts := wsOpts(t, WithAI(ai))
	newWS(t, opts)
	if code, _, errOut := runWith(t, opts, "explain"); code == 0 || !strings.Contains(errOut, "nothing to explain") {
		t.Errorf("no changes: %d %q", code, errOut)
	}
	if code, _, errOut := runWith(t, opts, "set", "u8 raw", "210"); code != 0 {
		t.Fatal(errOut)
	}
	// AI off: the prompt still works, and nothing is sent.
	code, out, _ := runWith(t, opts, "explain", "u8 raw", "--prompt")
	if code != 0 || !strings.Contains(out, "Parameter: u8 raw") || !strings.Contains(out, "Vehicle: Test car") || strings.Contains(out, ".bin") || strings.Contains(out, ".xdf") || strings.Contains(out, string(filepath.Separator)+"bins") {
		t.Errorf("--prompt: %d %q", code, out)
	}
	if code, _, errOut := runWith(t, opts, "explain", "u8 raw"); code == 0 || !strings.Contains(errOut, "off") || !strings.Contains(errOut, "--prompt") {
		t.Errorf("off: %d %q", code, errOut)
	}
	cfg.Enabled, *key = true, "sk"
	var o, e bytes.Buffer
	if code := executeIn(t, opts, strings.NewReader("n\n"), &o, &e, "explain", "u8 raw"); code == 0 || len(fake.got) != 0 || !strings.Contains(o.String(), "── message ──") {
		t.Errorf("declined: %d %q %q", code, o.String(), e.String())
	}
	o.Reset()
	if code := executeIn(t, opts, strings.NewReader("y\n"), &o, &e, "explain", "u8 raw", "--note"); code != 0 || len(fake.got) != 1 {
		t.Fatalf("confirmed: %d %q %q", code, o.String(), e.String())
	}
	got := o.String()
	if !strings.Contains(got, fake.got[0].Prompt) || !strings.Contains(got, "AI-generated by fake-model") || !strings.Contains(got, "It raises the limit.") || !strings.Contains(got, "Saved as notes/") {
		t.Errorf("answer:\n%s", got)
	}
	code, out, _ = runWith(t, opts, "explain", "--yes")
	if code != 0 || len(fake.got) != 2 || !strings.Contains(fake.got[1].Prompt, "Changes in this ROM against stock: 1 parameter") {
		t.Errorf("all changes: %d %q", code, out)
	}
	if code, _, _ := runWith(t, opts, "explain", "--what", "u8 raw", "-y"); code != 0 || !strings.Contains(fake.got[2].Prompt, "What is this parameter?") {
		t.Errorf("what: %d", code)
	}
	for args, want := range map[string]string{
		"explain --what":                  "needs a PARAM",
		"explain u8 --from HEAD":          "leave out PARAM",
		"explain nonesuch -y":             "no parameter matches",
		"explain --from nonesuch --yes":   "unknown revision",
		"explain --from stock --to stock": "nothing to explain",
	} {
		if code, _, errOut := runWith(t, opts, strings.Fields(args)...); code == 0 || !strings.Contains(errOut, want) {
			t.Errorf("%s: %d %q, want %q", args, code, errOut, want)
		}
	}
}

func TestExplainLog(t *testing.T) {
	fake := &cliExplainer{}
	cfg, key, ai := memAI(fake)
	opts := wsOpts(t, WithAI(ai), WithLogLoader(logcsv.Load))
	findLog := filepath.Join("..", "..", "testdata", "fixtures", "synthetic-findings-log.csv")

	// No workspace: the prompt still works, with no file name in it.
	code, out, errOut := runWith(t, opts, "explain", "--log", findLog, "--prompt")
	if code != 0 || !strings.Contains(out, "Findings from tun3s's offline checks (8)") || strings.Contains(out, ".csv") || strings.Contains(out, "Vehicle:") {
		t.Fatalf("no workspace: %d %q %q", code, out, errOut)
	}
	if code, _, errOut := runWith(t, opts, "explain", "--log", findLog, "--note", "--prompt"); code == 0 || !strings.Contains(errOut, "--note saves into a workspace") {
		t.Errorf("note without workspace: %d %q", code, errOut)
	}

	newWS(t, opts)
	code, out, _ = runWith(t, opts, "explain", "--log", findLog, "--prompt", "--profile", "generic")
	if code != 0 || !strings.Contains(out, "Vehicle: Test car") || !strings.Contains(out, "Pull 2:") {
		t.Errorf("workspace: %d %q", code, out)
	}
	cfg.Enabled, *key = true, "sk"
	if code, _, errOut := runWith(t, opts, "explain", "--log", findLog, "-y"); code != 0 || len(fake.got) != 1 || !strings.Contains(fake.got[0].Prompt, "Samples around") {
		t.Errorf("sent: %d %q", code, errOut)
	}
	for args, want := range map[string]string{
		"explain u8 --log x.csv":                       "leave out PARAM",
		"explain --profile generic":                    "--profile goes with --log",
		"explain --log nonesuch.csv":                   "nonesuch",
		"explain --log " + findLog + " --profile nope": "profile",
	} {
		if code, _, errOut := runWith(t, opts, strings.Fields(args)...); code == 0 || !strings.Contains(errOut, want) {
			t.Errorf("%s: %d %q, want %q", args, code, errOut, want)
		}
	}
}
