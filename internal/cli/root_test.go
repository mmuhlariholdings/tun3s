package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"runtime"
	"strings"
	"testing"
)

func run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	info := BuildInfo{Version: "v0.0.0-test", Commit: "0123456789abcdef", Date: "2026-12-12T00:00:00Z"}
	code = Execute(context.Background(), info, args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestVersion(t *testing.T) {
	code, out, _ := run(t, "version")
	if code != 0 {
		t.Fatalf("exit code %d", code)
	}
	for _, want := range []string{"tun3s v0.0.0-test", "commit 0123456789ab,", runtime.GOOS + "/" + runtime.GOARCH} {
		if !strings.Contains(out, want) {
			t.Errorf("output %q does not contain %q", out, want)
		}
	}
}

func TestVersionJSON(t *testing.T) {
	code, out, _ := run(t, "version", "--json")
	if code != 0 {
		t.Fatalf("exit code %d", code)
	}
	var v versionOutput
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("invalid JSON %q: %v", out, err)
	}
	if v.Version != "v0.0.0-test" || v.Commit != "0123456789abcdef" || v.OS != runtime.GOOS {
		t.Errorf("unexpected %+v", v)
	}
}

func TestVersionRejectsArgs(t *testing.T) {
	if code, _, errOut := run(t, "version", "extra"); code == 0 || !strings.Contains(errOut, "unknown command") && !strings.Contains(errOut, "accepts 0 arg") {
		t.Errorf("want failure for extra args, got code %d, stderr %q", code, errOut)
	}
}

func TestHelpShowsSafetyNote(t *testing.T) {
	code, out, _ := run(t, "--help")
	if code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if !strings.Contains(out, "does not flash ECUs") {
		t.Errorf("--help must state tun3s doesn't validate tunes (SPEC §9.6), got:\n%s", out)
	}
}

func TestUnknownCommand(t *testing.T) {
	if code, _, errOut := run(t, "frobnicate"); code != 1 || !strings.Contains(errOut, "unknown command") {
		t.Errorf("got code %d, stderr %q", code, errOut)
	}
}
