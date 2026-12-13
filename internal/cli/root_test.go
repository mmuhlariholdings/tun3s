package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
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

func runWith(t *testing.T, opts []Option, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = Execute(context.Background(), BuildInfo{Version: "test"}, args, &out, &errOut, opts...)
	return code, out.String(), errOut.String()
}

func TestLogCommand(t *testing.T) {
	frame := &datalog.Frame{
		Name: "pull.csv", Time: []float64{0, 0.5},
		Channels: []*datalog.Channel{{Name: "RPM", Unit: "rpm", Values: []float64{2000, 3000}}},
		Warnings: []string{"a guess was made"},
	}
	var gotPath string
	load := WithLogLoader(func(p string) (*datalog.Frame, error) {
		gotPath = p
		if p == "bad.csv" {
			return nil, errors.New("no numeric data found")
		}
		return frame, nil
	})
	var viewed *datalog.Frame
	view := withLogView(func(_ *cobra.Command, f *datalog.Frame) error { viewed = f; return nil })

	if code, _, _ := runWith(t, []Option{load, view}, "log", "pull.csv"); code != 0 || viewed != frame || gotPath != "pull.csv" {
		t.Fatalf("log: code=%d viewed=%v path=%q", code, viewed, gotPath)
	}
	code, out, _ := runWith(t, []Option{load, view}, "log", "--info", "pull.csv")
	if code != 0 {
		t.Fatalf("--info exit code %d", code)
	}
	for _, want := range []string{"pull.csv: 2 samples, 1 channels, 0.5 s", "RPM (rpm)  2000 – 3000", "note: a guess was made"} {
		if !strings.Contains(out, want) {
			t.Errorf("--info output %q lacks %q", out, want)
		}
	}
	if code, _, errOut := runWith(t, []Option{load, view}, "log", "bad.csv"); code != 1 || !strings.Contains(errOut, "no numeric data") {
		t.Errorf("bad file: code=%d stderr=%q", code, errOut)
	}
	if code, _, errOut := runWith(t, nil, "log", "x.csv"); code != 1 || !strings.Contains(errOut, "not available") {
		t.Errorf("no loader: code=%d stderr=%q", code, errOut)
	}
	if code, _, _ := runWith(t, []Option{load, view}, "log"); code != 1 {
		t.Error("log without a file should fail")
	}
}
