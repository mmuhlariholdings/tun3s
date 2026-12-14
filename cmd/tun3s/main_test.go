package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/cli"
	"github.com/mmuhlariholdings/tun3s/internal/infra/xdf"
)

// End-to-end: the real loaders wired as in main, on the synthetic fixtures.

var (
	xdfPath = filepath.Join("..", "..", "testdata", "fixtures", "synthetic.xdf")
	binPath = filepath.Join("..", "..", "testdata", "fixtures", "synthetic.bin")
	logPath = filepath.Join("..", "..", "testdata", "fixtures", "synthetic-log.csv")
)

func tun3s(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := cli.Execute(context.Background(), buildInfo(), args, &out, &errOut, options()...)
	return code, out.String(), errOut.String()
}

func TestFixtureCommands(t *testing.T) {
	code, out, errOut := tun3s(t, "ls", "--xdf", xdfPath)
	if code != 0 || strings.Count(out, "xdf:0x") != 18 {
		t.Fatalf("ls: %d %q\n%s", code, errOut, out)
	}
	for q, want := range map[string]string{
		"u8 raw":         "200\n",
		"s8 raw":         "-100\n",
		"u16 BE scaled":  "1234.5 hPa\n",
		"u16 LE offset":  "50.00 %\n",
		"s16 LE percent": "-100.0 %\n",
		"u32 LE raw":     "3000000000\n",
		"float32 LE":     "3.25\n",
		"Non-monotonic":  "144\n",
		"Mask 0x01":      "on\n",
		"Mask 0x80":      "off\n",
		"Mask 0x0100":    "on\n",
	} {
		code, out, errOut := tun3s(t, "get", q, "--xdf", xdfPath, "--bin", binPath)
		if code != 0 || out != want {
			t.Errorf("get %q = %d %q (%s), want %q", q, code, out, errOut, want)
		}
	}
	code, out, _ = tun3s(t, "get", "Linked axis", "--xdf", xdfPath, "--bin", binPath, "--json")
	var tbl struct {
		X      struct{ Labels []string } `json:"x"`
		Values [][]float64               `json:"values"`
	}
	if err := json.Unmarshal([]byte(out), &tbl); code != 0 || err != nil || tbl.X.Labels[5] != "6000" || tbl.Values[3][5] != 35 {
		t.Errorf("linked table JSON: %d %v %+v", code, err, tbl)
	}
	code, out, errOut = tun3s(t, "defcheck", "--xdf", xdfPath, "--bin", binPath)
	if code != 0 || !strings.Contains(out, "0 errors, 0 warnings, 1 info") {
		t.Errorf("defcheck: %d %q\n%s", code, errOut, out)
	}
	// open stops before the terminal UI when the stock ROM doesn't match.
	code, _, errOut = tun3s(t, "open", "--xdf", xdfPath, "--bin", binPath, "--stock", logPath)
	if code != 1 || !strings.Contains(errOut, "differ in size") {
		t.Errorf("open with a mismatched stock: %d %q", code, errOut)
	}
	code, out, _ = tun3s(t, "log", "--info", logPath)
	if code != 0 || !strings.Contains(out, "100 samples, 4 channels") {
		t.Errorf("log --info: %d\n%s", code, out)
	}
}

// TestMain keeps every test's workspaces and registry out of the real home.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "tun3s-home-")
	if err != nil {
		panic(err)
	}
	os.Setenv("TUN3S_HOME", home) //nolint:errcheck,usetesting // process-wide, before any test
	code := m.Run()
	os.RemoveAll(home) //nolint:errcheck
	os.Exit(code)
}

// TestWorkspaceScenario is the M4 acceptance scenario (SPEC §10): init →
// import → edit → save → diff → export, and the exported ROM differs from
// the stock ROM only at the edited parameters' addresses.
func TestWorkspaceScenario(t *testing.T) {
	dir := t.TempDir()
	ws := filepath.Join(dir, "ws")
	run := func(args ...string) string {
		t.Helper()
		code, out, errOut := tun3s(t, args...)
		if code != 0 {
			t.Fatalf("tun3s %v: exit %d\n%s%s", args, code, out, errOut)
		}
		return out
	}
	// With no workspace yet, bare tun3s explains how to start.
	if _, out, _ := tun3s(t); !strings.Contains(out, "tun3s init NAME") {
		t.Fatalf("no-workspace hint missing:\n%s", out)
	}

	stock, err := os.ReadFile(binPath)
	if err != nil {
		t.Fatal(err)
	}
	tune := filepath.Join(dir, "tune.bin")
	if err := os.WriteFile(tune, stock, 0o644); err != nil {
		t.Fatal(err)
	}
	csv := filepath.Join(dir, "cells.csv")
	if err := os.WriteFile(csv, []byte("1.5;2.5\n11.5;12.5\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	run("init", "scenario", "--path", ws, "--flash-tool", "mhd")
	run("import", "bin", binPath, "--as", "stock")
	run("import", "bin", tune)
	run("import", "xdf", xdfPath)

	run("set", "u8 raw", "201")
	run("set", "Mask 0x80", "on", "-m", "edit: enable the 0x80 flag")
	run("set", "Embedded axes 8x8", "@"+csv)
	if out := run("get", "u8 raw"); out != "201\n" {
		t.Errorf("get u8 raw in the workspace = %q", out)
	}

	revs := run("revisions")
	for _, want := range []string{"edit: u8 raw", "edit: enable the 0x80 flag", "edit: Embedded axes 8x8", "import:", "init: scenario"} {
		if !strings.Contains(revs, want) {
			t.Errorf("revisions lack %q:\n%s", want, revs)
		}
	}

	var d struct {
		Changes []struct {
			Title string `json:"title"`
			Cells int    `json:"cells"`
		} `json:"changes"`
	}
	if err := json.Unmarshal([]byte(run("diff", "--json")), &d); err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, c := range d.Changes {
		got[c.Title] = c.Cells
	}
	if len(got) != 3 || got["Embedded axes 8x8"] != 4 {
		t.Errorf("diff stock..working = %+v", d.Changes)
	}

	// Export refuses a path inside the workspace.
	if code, _, errOut := tun3s(t, "export", filepath.Join(ws, "out.bin"), "--yes"); code == 0 {
		t.Errorf("export into the workspace succeeded: %s", errOut)
	}
	out := filepath.Join(dir, "flash.bin")
	plan := run("export", out, "--yes", "--flashed")
	for _, want := range []string{"3 parameters", "delegated (MHD)"} {
		if !strings.Contains(plan, want) {
			t.Errorf("export plan lacks %q:\n%s", want, plan)
		}
	}
	exported, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(exported) != len(stock) {
		t.Fatalf("exported %d bytes, stock is %d", len(exported), len(stock))
	}

	// Every byte that differs lies inside an edited parameter.
	d0, err := xdf.Load(xdfPath)
	if err != nil {
		t.Fatal(err)
	}
	edited := map[int64]bool{}
	for _, p := range d0.Params {
		switch p.Base().Title {
		case "u8 raw", "Mask 0x80", "Embedded axes 8x8":
			for _, r := range p.Ranges() {
				for a := r.Start; a < r.End; a++ {
					edited[a] = true
				}
			}
		}
	}
	changed := 0
	for i := range stock {
		if stock[i] != exported[i] {
			changed++
			if !edited[int64(i)] {
				t.Errorf("byte 0x%X changed outside the edited parameters", i)
			}
		}
	}
	if changed < 3 {
		t.Errorf("only %d bytes changed", changed)
	}
	if !strings.Contains(run("revisions"), "flashed-") {
		t.Error("export --flashed left no tag")
	}
	// The imported originals stay read-only.
	if fi, err := os.Stat(filepath.Join(ws, "bins", "stock.bin")); err != nil || fi.Mode().Perm()&0o222 != 0 {
		t.Errorf("stock.bin is writable: %v %v", fi.Mode(), err)
	}
}
