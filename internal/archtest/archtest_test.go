package archtest

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"
)

const m = Module + "/internal/"

func TestRulesCatchViolations(t *testing.T) {
	pkgs := []Package{
		{ImportPath: m + "core/codec", Imports: []string{"encoding/binary", m + "core/expr", "github.com/rivo/tview"}},
		{ImportPath: m + "core/expr", Imports: []string{m + "app"}},
		{ImportPath: m + "app", Imports: []string{m + "core/codec", m + "infra/xdf"}},
		{ImportPath: m + "infra/xdf", Imports: []string{m + "core/definition", m + "tui/shell"}},
		{ImportPath: m + "tui/shell", Imports: []string{m + "app", m + "infra/fsx"}},
		{ImportPath: m + "cli", Imports: []string{m + "tui/shell", m + "infra/config"}},
		{ImportPath: Module + "/cmd/tun3s", Imports: []string{m + "infra/xdf", m + "cli"}},
	}
	got := Violations(pkgs)
	want := []string{
		"core/codec imports github.com/rivo/tview",
		"core/expr imports " + m + "app",
		"app imports " + m + "infra/xdf",
		"infra/xdf imports " + m + "tui/shell",
		"tui/shell imports " + m + "infra/fsx",
		"cli imports " + m + "infra/config",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d violations, want %d:\n%s", len(got), len(want), strings.Join(got, "\n"))
	}
	for i := range want {
		if !strings.Contains(got[i], want[i]) {
			t.Errorf("violation %d = %q, want it to mention %q", i, got[i], want[i])
		}
	}
}

// TestNetworkOnlyInAI is ADR-0018: only infra/ai may reach the network.
func TestNetworkOnlyInAI(t *testing.T) {
	pkgs := []Package{
		{ImportPath: m + "infra/ai", Imports: []string{"net/http", "github.com/anthropics/anthropic-sdk-go/v2", m + "app"}},
		{ImportPath: m + "infra/ai/fake", Imports: []string{"net/http"}},
		{ImportPath: m + "infra/config", Imports: []string{"net/http"}},
		{ImportPath: m + "app", Imports: []string{"net"}},
		{ImportPath: Module + "/cmd/tun3s", Imports: []string{"github.com/anthropics/anthropic-sdk-go/v2/option", m + "infra/ai"}},
		{ImportPath: m + "core/values", Imports: []string{"net/url"}},
	}
	got := Violations(pkgs)
	want := []string{
		"infra/config imports net/http",
		"app imports net:",
		"cmd/tun3s imports github.com/anthropics/anthropic-sdk-go/v2/option",
		"core/values imports net/url",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d violations, want %d:\n%s", len(got), len(want), strings.Join(got, "\n"))
	}
	for i := range want {
		if !strings.Contains(got[i], want[i]) {
			t.Errorf("violation %d = %q, want it to mention %q", i, got[i], want[i])
		}
	}
}

func TestRulesAllowValidImports(t *testing.T) {
	pkgs := []Package{
		{ImportPath: m + "core/codec", Imports: []string{"encoding/binary", "math", m + "core/expr"}},
		{ImportPath: m + "app", Imports: []string{m + "core/codec", "log/slog"}},
		{ImportPath: m + "infra/xdf", Imports: []string{m + "core/definition", m + "app", "encoding/xml"}},
		{ImportPath: m + "tui/shell", Imports: []string{m + "app", m + "core/definition", "github.com/rivo/tview"}},
		{ImportPath: m + "cli", Imports: []string{m + "app", m + "tui/workbench", "github.com/spf13/cobra"}},
	}
	if got := Violations(pkgs); len(got) != 0 {
		t.Errorf("unexpected violations:\n%s", strings.Join(got, "\n"))
	}
}

// TestRepository checks the real import graph of the module.
func TestRepository(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", Module+"/...")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	var pkgs []Package
	for {
		var p Package
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("decode go list output: %v", err)
		}
		pkgs = append(pkgs, p)
	}
	if len(pkgs) == 0 {
		t.Fatal("go list returned no packages")
	}
	if v := Violations(pkgs); len(v) > 0 {
		t.Errorf("layer rule violations (ADR-0012):\n%s", strings.Join(v, "\n"))
	}
}
