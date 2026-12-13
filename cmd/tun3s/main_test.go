package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/cli"
	"github.com/mmuhlariholdings/tun3s/internal/infra/fsx"
	"github.com/mmuhlariholdings/tun3s/internal/infra/logcsv"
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
	code := cli.Execute(context.Background(), buildInfo(), args, &out, &errOut,
		cli.WithLogLoader(logcsv.Load), cli.WithDefinitionLoader(xdf.Load), cli.WithBinLoader(fsx.ReadBin))
	return code, out.String(), errOut.String()
}

func TestFixtureCommands(t *testing.T) {
	code, out, errOut := tun3s(t, "ls", "--xdf", xdfPath)
	if code != 0 || strings.Count(out, "xdf:0x") != 17 {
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
