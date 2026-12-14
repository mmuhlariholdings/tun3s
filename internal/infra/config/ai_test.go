package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

func TestAIConfig(t *testing.T) {
	r := Registry{P: Paths{Config: t.TempDir()}}
	if cfg, err := r.AI(); err != nil || cfg.Enabled {
		t.Fatalf("no config: %+v %v", cfg, err)
	}
	if err := r.SaveUI(app.UI{Theme: "light"}); err != nil {
		t.Fatal(err)
	}
	if err := r.SaveAI(app.AIConfig{Enabled: true, Model: "claude-x"}); err != nil {
		t.Fatal(err)
	}
	cfg, err := r.AI()
	ui, _ := r.UI()
	if err != nil || !cfg.Enabled || cfg.Model != "claude-x" || cfg.Provider != "" || ui.Theme != "light" {
		t.Fatalf("after SaveAI: %+v %v %+v", cfg, err, ui)
	}
	for range 2 { // a second clear finds nothing to do
		if err := r.ClearAI(); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(filepath.Join(r.P.Config, "config.yaml"))
		if cfg, _ := r.AI(); cfg.Enabled || cfg.Model != "" || strings.Contains(string(b), "ai:") || !strings.Contains(string(b), "light") {
			t.Fatalf("after ClearAI: %+v\n%s", cfg, b)
		}
	}

	write := func(s string) {
		if err := os.WriteFile(filepath.Join(r.P.Config, "config.yaml"), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for text, want := range map[string]string{
		"ai: yes\n":                      "ai should hold",
		"ai:\n  enabled: maybe\n":        "true or false",
		"ai:\n  model: [a]\n":            "model should be a word",
		"ai:\n  key: sk-123\n":           "don't put the key",
		"ai:\n  provider: other\n":       "unknown provider",
		"ai:\n  enabled: true\n  model:": "",
	} {
		write(text)
		_, err := r.AI()
		if want == "" {
			if err != nil {
				t.Errorf("%q: %v", text, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
		if err != nil && strings.Contains(err.Error(), "sk-123") {
			t.Errorf("the key leaked into an error: %v", err)
		}
	}
}

func TestAIKey(t *testing.T) {
	r := Registry{P: Paths{Config: filepath.Join(t.TempDir(), "cfg")}}
	noEnv := func(string) string { return "" }
	if k, src, err := r.AIKey("claude", noEnv); err != nil || k != "" || src != "" {
		t.Fatalf("none: %q %q %v", k, src, err)
	}
	env := func(k string) string {
		if k == "ANTHROPIC_API_KEY" {
			return " sk-env "
		}
		return ""
	}
	if k, src, _ := r.AIKey("claude", env); k != "sk-env" || src != "ANTHROPIC_API_KEY" {
		t.Errorf("env: %q %q", k, src)
	}
	if err := r.SaveAIKey("claude", "sk file"); err == nil {
		t.Error("a key with a space was saved")
	}
	if err := r.SaveAIKey("claude", "sk-file\n"); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(r.KeyFile("claude"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", st.Mode().Perm())
	}
	if k, src, _ := r.AIKey("claude", noEnv); k != "sk-file" || src != r.KeyFile("claude") {
		t.Errorf("file: %q %q", k, src)
	}
	if k, _, _ := r.AIKey("claude", env); k != "sk-env" {
		t.Errorf("env should win: %q", k)
	}
	if b, _ := os.ReadFile(filepath.Join(r.P.Config, "config.yaml")); strings.Contains(string(b), "sk-") {
		t.Error("the key reached config.yaml")
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(r.KeyFile("claude"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := r.AIKey("claude", noEnv); err == nil || !strings.Contains(err.Error(), "chmod 600") || strings.Contains(err.Error(), "sk-file") {
			t.Errorf("readable key file: %v", err)
		}
	}
	if err := r.SaveAIKey("claude", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(r.KeyFile("claude")); !os.IsNotExist(err) {
		t.Errorf("key file not removed: %v", err)
	}
	if _, _, err := r.AIKey("other", noEnv); err == nil {
		t.Error("unknown provider accepted")
	}
	if err := r.SaveAIKey("other", "k"); err == nil {
		t.Error("unknown provider saved")
	}
}
