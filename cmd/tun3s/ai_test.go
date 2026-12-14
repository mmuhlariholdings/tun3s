package main

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// failingTransport fails the test on any connection attempt.
type failingTransport struct{ t *testing.T }

func (f failingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.t.Errorf("a connection was attempted: %s %s", r.Method, r.URL.Host)
	return nil, errors.New("no network in this test")
}

// TestNoConnectionWithoutConfig is M9's acceptance check (ADR-0018 §1):
// without an ai: section, with AI off, or without a key, nothing connects.
func TestNoConnectionWithoutConfig(t *testing.T) {
	saved := http.DefaultTransport
	http.DefaultTransport = failingTransport{t}
	defer func() { http.DefaultTransport = saved }()
	home := t.TempDir()
	t.Setenv("TUN3S_HOME", home)
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "")
	t.Setenv("ANTHROPIC_BASE_URL", "")

	for _, args := range [][]string{
		{"init", "car"},
		{"import", "bin", binPath, "--as", "stock"},
		{"import", "xdf", xdfPath},
		{"set", "u8 raw", "210"},
	} {
		if code, out, errOut := tun3s(t, args...); code != 0 {
			t.Fatalf("%v: %d %s%s", args, code, out, errOut)
		}
	}
	try := func(when string) {
		t.Helper()
		for _, args := range [][]string{{"explain", "u8 raw", "-y"}, {"explain", "-y"}, {"ai", "test"}} {
			if code, _, errOut := tun3s(t, args...); code == 0 {
				t.Errorf("%s: %v succeeded: %s", when, args, errOut)
			}
		}
	}
	try("no ai: section")

	// A key alone isn't enough: AI must be enabled too.
	t.Setenv("ANTHROPIC_API_KEY", "sk-test")
	try("a key but AI off")
	if code, out, _ := tun3s(t, "ai", "disable"); code != 0 || !strings.Contains(out, "off") {
		t.Fatalf("disable: %d %q", code, out)
	}
	try("ai: enabled: false")

	// Enabled without a key.
	t.Setenv("ANTHROPIC_API_KEY", "")
	if code, out, _ := tun3s(t, "ai", "enable"); code != 0 || !strings.Contains(out, "key              none") {
		t.Fatalf("enable: %d %q", code, out)
	}
	try("enabled but no key")
	if b, _ := os.ReadFile(filepath.Join(home, "config.yaml")); !strings.Contains(string(b), "enabled: true") || strings.Contains(string(b), "sk-") {
		t.Errorf("config.yaml:\n%s", b)
	}
	// The prompt is always available, offline.
	if code, out, _ := tun3s(t, "explain", "--prompt"); code != 0 || !strings.Contains(out, "u8 raw") {
		t.Errorf("--prompt: %d %q", code, out)
	}
}
