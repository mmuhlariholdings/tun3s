package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
	"github.com/mmuhlariholdings/tun3s/internal/core/diff"
	"github.com/mmuhlariholdings/tun3s/internal/core/edit"
	"github.com/mmuhlariholdings/tun3s/internal/infra/logcsv"
)

type fakeExplainer struct{ got AIRequest }

func (f *fakeExplainer) Explain(_ context.Context, r AIRequest) (AIAnswer, error) {
	f.got = r
	return AIAnswer{Text: "ok", Model: "m"}, nil
}
func (f *fakeExplainer) Test(context.Context) error { return nil }

func TestAIExplainerReadiness(t *testing.T) {
	built := 0
	ai := func(cfg AIConfig, key string) AI {
		return AI{
			Config: func() (AIConfig, error) { return cfg, nil },
			Key:    func(string) (string, string, error) { return key, "env", nil },
			New: func(c AIConfig, k string) (Explainer, error) {
				built++
				if c.Model != DefaultAIModel || c.Provider != DefaultAIProvider || k != "sk" {
					t.Errorf("New(%+v, %q)", c, k)
				}
				return &fakeExplainer{}, nil
			},
		}
	}
	if _, _, err := ai(AIConfig{}, "sk").Explainer(); !errors.Is(err, ErrAIOff) {
		t.Errorf("disabled: %v", err)
	}
	if _, _, err := ai(AIConfig{Enabled: true}, "").Explainer(); !errors.Is(err, ErrNoAIKey) {
		t.Errorf("no key: %v", err)
	}
	if built != 0 {
		t.Fatal("an explainer was built without config and key")
	}
	if e, _, err := ai(AIConfig{Enabled: true}, "sk").Explainer(); err != nil || e == nil || built != 1 {
		t.Errorf("ready: %v, %v", e, err)
	}
	if _, _, err := (AI{}).Explainer(); !errors.Is(err, ErrNoAI) {
		t.Errorf("no ports: %v", err)
	}
	cfg, src, err := ai(AIConfig{}, "").Settings()
	if err != nil || src != "" || cfg.Model != DefaultAIModel {
		t.Errorf("settings: %+v %q %v", cfg, src, err)
	}
	if _, src, _ := ai(AIConfig{}, "sk").Settings(); src != "env" {
		t.Errorf("source = %q", src)
	}
}

// noLeaks checks a prompt holds no file paths, addresses or raw bytes.
func noLeaks(t *testing.T, s *Session, text string) {
	t.Helper()
	for _, bad := range []string{s.DefPath, s.BinPath, "0x", "test.bin", "test.xdf"} {
		if strings.Contains(text, bad) {
			t.Errorf("prompt contains %q:\n%s", bad, text)
		}
	}
}

func TestPromptChange(t *testing.T) {
	s := open(t)
	p, _ := s.Find("Boost limit")
	r, err := PromptChange(s, "Golf", p)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Vehicle: Golf", "Definition: Test", "Parameter: Boost limit", "Unit: hPa", "Category: Boost", "Stock: 300 hPa", "Now: 300 hPa", "unchanged from stock"} {
		if !strings.Contains(r.Prompt, want) {
			t.Errorf("missing %q in\n%s", want, r.Prompt)
		}
	}
	if _, err := s.Edit(p, edit.Single(0, 0), edit.Set(500), false); err != nil {
		t.Fatal(err)
	}
	r, _ = PromptChange(s, "", p)
	if !strings.Contains(r.Prompt, "Now: 500 hPa") || !strings.Contains(r.Prompt, "Explain what this change") || strings.Contains(r.Prompt, "Vehicle") {
		t.Errorf("changed:\n%s", r.Prompt)
	}
	noLeaks(t, s, r.Preview())
	if !strings.Contains(r.Preview(), r.System) || !strings.Contains(r.Preview(), r.Prompt) || !strings.Contains(r.Clipboard(), r.Prompt) {
		t.Error("preview or clipboard misses the text sent")
	}

	tab, _ := s.Find("Fuel map")
	if _, err := s.Edit(tab, edit.Single(0, 1), edit.Set(9), false); err != nil {
		t.Fatal(err)
	}
	r, _ = PromptChange(s, "", tab)
	for _, want := range []string{"table, 1 rows × 2 columns", "Stock values:\na\tb\n5.0\t6.0", "Values now:\na\tb\n5.0\t9.0", "1 of 2 cells changed", "at b: 6.0 → 9.0"} {
		if !strings.Contains(r.Prompt, want) {
			t.Errorf("table: missing %q in\n%s", want, r.Prompt)
		}
	}
	flag, _ := s.Find("Launch control")
	r, _ = PromptChange(s, "", flag)
	if !strings.Contains(r.Prompt, "Stock: on\nNow: on") {
		t.Errorf("flag:\n%s", r.Prompt)
	}
}

func TestPromptWhat(t *testing.T) {
	s := open(t)
	p, _ := s.Find("Boost limit")
	r, err := PromptWhat(s, "", p)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Parameter: Boost limit", "offline guess", "Current values:\n300 hPa", "What is this parameter?"} {
		if !strings.Contains(r.Prompt, want) {
			t.Errorf("missing %q in\n%s", want, r.Prompt)
		}
	}
	if r.Title != "What is Boost limit?" {
		t.Errorf("title = %q", r.Title)
	}
	noLeaks(t, s, r.Preview())
}

func TestPromptChanges(t *testing.T) {
	s := open(t)
	p, _ := s.Find("Boost limit")
	tab, _ := s.Find("Fuel map")
	_, _ = s.Edit(p, edit.Single(0, 0), edit.Set(500), false)
	_, _ = s.Edit(tab, edit.All(1, 2), edit.Set(9), false)
	ch, err := diff.Images(s.Def, s.Baseline().Bytes(), s.Image.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	r := PromptChanges(s, "Golf", "this ROM against stock", ch)
	for _, want := range []string{"Changes in this ROM against stock: 2 parameters", "- Boost limit [Boost]: 300 → 500 hPa", "- Fuel map: 2 of 2 cells", "    at b: 6.0 → 9.0", "what kind of tune"} {
		if !strings.Contains(r.Prompt, want) {
			t.Errorf("missing %q in\n%s", want, r.Prompt)
		}
	}
	noLeaks(t, s, r.Preview())
	if a := (AIAnswer{Model: "m"}); !strings.Contains(a.Label(), "AI-generated by m") {
		t.Error(a.Label())
	}
}

func TestAIDisable(t *testing.T) {
	cfg := AIConfig{Enabled: true, Model: "claude-x"}
	keys := map[string]string{"claude": "sk-file"}
	env := ""
	a := AI{
		Config:      func() (AIConfig, error) { return cfg, nil },
		ClearConfig: func() error { cfg = AIConfig{}; return nil },
		Key: func(p string) (string, string, error) {
			if env != "" {
				return env, "ANTHROPIC_API_KEY", nil
			}
			if keys[p] != "" {
				return keys[p], "/cfg/claude.key", nil
			}
			return "", "", nil
		},
		SaveKey: func(p, k string) error { keys[p] = k; return nil },
	}
	left, err := a.Disable()
	if err != nil || left != "" || cfg.Enabled || cfg.Model != "" || keys["claude"] != "" {
		t.Fatalf("Disable: %q %v; cfg %+v keys %v", left, err, cfg, keys)
	}
	env = "sk-env"
	if left, err := a.Disable(); err != nil || left != "ANTHROPIC_API_KEY" {
		t.Errorf("with the env key: %q %v", left, err)
	}
	a.SaveKey = func(string, string) error { return errors.New("read-only") }
	if _, err := a.Disable(); err == nil || !strings.Contains(err.Error(), "can't delete the key") {
		t.Errorf("SaveKey failing: %v", err)
	}
	if _, err := (AI{}).Disable(); !errors.Is(err, ErrNoAI) {
		t.Errorf("no ports: %v", err)
	}
}

func findingsLog(t *testing.T) *Log {
	t.Helper()
	f, err := logcsv.Load(filepath.Join("..", "..", "testdata", "fixtures", "synthetic-findings-log.csv"))
	if err != nil {
		t.Fatal(err)
	}
	p := datalog.Profile{Name: "generic", Channels: map[string][]string{
		"rpm": {"RPM"}, "load": {"Load"}, "throttle": {"Throttle"}, "boost_actual": {"Boost"},
		"boost_target": {"Boost target"}, "wgdc": {"WGDC"}, "lambda": {"Lambda"}, "iat": {"IAT"},
		"gear": {"Gear"}, "speed": {"Speed"}, "timing_cyl[n]": {"Timing cyl {n}"}, "knock_cyl[n]": {"Knock cyl {n}"},
	}}
	l, err := MapLog(f, []datalog.Profile{p}, "")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestPromptLog(t *testing.T) {
	l := findingsLog(t)
	r := Findings(l)
	s := open(t)
	req := PromptLog(l, r, s, "Golf R")
	p := req.Prompt
	for _, want := range []string{
		"Vehicle: Golf R", "Definition: Test", "Datalog: 25.9 s, 260 samples", "generic profile",
		"rpm (RPM)", "lambda 0.8,", "wgdc max 60 %, lambda 0.8–0.95", "Pull 1: 0–11.9 s, gear 3, 2000–6760 rpm", "boost_target max 2000 hPa",
		"most knock 2.5 ° on cylinder 3", "least timing 9.5 ° on cylinder 3",
		"[severe] Lean at full throttle", "at 23–23.9 s (5600 rpm, load 100, gear 4)",
		"Samples around \"Knock on cylinder 3\"", "time\trpm\tload\tthrottle\tgear\tknock_cyl[3]\tiat",
		"- Fuelling: Fuel map\n- Boost: Boost limit\n", "What does this log show?",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q:\n%s", want, p)
		}
	}
	if req.Title != "Troubleshoot this log" || req.System != aiLogSystem {
		t.Errorf("title %q", req.Title)
	}
	if strings.Contains(p, "synthetic-findings-log") || strings.Contains(p, ".csv") || strings.Contains(p, "testdata") {
		t.Errorf("the prompt names the file:\n%s", p)
	}
	// Bounded: no window sends more than maxWindowRows samples.
	for _, block := range strings.Split(p, "Samples around")[1:] {
		rows := 0
		for _, line := range strings.Split(block, "\n")[2:] {
			if line == "" {
				break
			}
			rows++
		}
		if rows == 0 || rows > maxWindowRows {
			t.Errorf("%d rows in a window", rows)
		}
	}

	// A log on its own, with nothing found and nothing mapped.
	l.Mapping = datalog.Mapping{}
	req = PromptLog(l, Findings(l), nil, "")
	for _, want := range []string{"No columns could be mapped", "Checks not run", "No full-throttle pulls", "found nothing"} {
		if !strings.Contains(req.Prompt, want) {
			t.Errorf("lacks %q:\n%s", want, req.Prompt)
		}
	}
	if strings.Contains(req.Prompt, "Vehicle:") || strings.Contains(req.Prompt, "Definition:") {
		t.Errorf("no session, no vehicle:\n%s", req.Prompt)
	}
}
