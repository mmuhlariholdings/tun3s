package cli

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/codec"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
)

var u8 = codec.Layout{SizeBits: 8}

func paramDef() *def.Definition {
	d := def.New("Fake")
	d.Source = "fake.xdf"
	d.Add(&def.Scalar{Common: def.Common{ID: "xdf:0x1", Title: "Rev limiter", Unit: "rpm", Categories: []string{"Limits"}, Decimals: 0}, Addr: 0, Layout: u8, Scale: def.NewScaling("X*50")})
	d.Add(&def.Scalar{Common: def.Common{ID: "xdf:0x2", Title: "Odd scale", Decimals: -1}, Addr: 1, Layout: u8, Scale: def.NewScaling("(X-128)^2")})
	d.Add(&def.Flag{Common: def.Common{ID: "xdf:0x3", Title: "Launch control"}, Addr: 2, Layout: u8, Mask: 0x01})
	d.Add(&def.Flag{Common: def.Common{ID: "xdf:0x5", Title: "Pops and bangs"}, Addr: 2, Layout: u8, Mask: 0x02})
	d.Add(&def.Table{
		Common: def.Common{ID: "xdf:0x4", Title: "Boost target", Unit: "hPa", Decimals: 1},
		X:      def.Axis{Count: 2, Unit: "%", Source: def.AxisLabels, Labels: []string{"50", "100"}},
		Y:      def.Axis{Count: 2, Unit: "rpm", Source: def.AxisLabels, Labels: []string{"2000", "4000"}},
		Data:   def.Grid{Addr: 4, Rows: 2, Cols: 2, Layout: u8},
		Scale:  def.NewScaling("X*10"),
	})
	d.Add(&def.Table{
		Common: def.Common{ID: "xdf:0x6", Title: "Plain table", Decimals: -1},
		X:      def.Axis{Count: 2, Source: def.AxisIndex},
		Y:      def.Axis{Count: 1, Source: def.AxisIndex},
		Data:   def.Grid{Addr: 4, Rows: 1, Cols: 2, Layout: u8},
		Scale:  def.NewScaling("X"),
	})
	return d
}

func fakeLoaders(d *def.Definition) []Option {
	return []Option{
		WithDefinitionLoader(func(path string) (*def.Definition, error) {
			if path == "missing.xdf" {
				return nil, errors.New("open missing.xdf: no such file")
			}
			return d, nil
		}),
		WithBinLoader(func(string) ([]byte, error) { return []byte{140, 140, 0x01, 0, 100, 110, 120, 130}, nil }),
	}
}

func TestLs(t *testing.T) {
	opts := fakeLoaders(paramDef())
	code, out, _ := runWith(t, opts, "ls", "--xdf", "fake.xdf")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{"ID", "xdf:0x1", "scalar", "Rev limiter", "Limits", "rpm", "table 2x2", "Boost target"} {
		if !strings.Contains(out, want) {
			t.Errorf("ls output lacks %q:\n%s", want, out)
		}
	}
	_, out, _ = runWith(t, opts, "ls", "--xdf", "fake.xdf", "--kind", "flag")
	if strings.Contains(out, "Rev limiter") || !strings.Contains(out, "Launch control") {
		t.Errorf("--kind flag:\n%s", out)
	}
	_, out, _ = runWith(t, opts, "ls", "--xdf", "fake.xdf", "--filter", "boost", "--json")
	var items []listItem
	if err := json.Unmarshal([]byte(out), &items); err != nil || len(items) != 1 || items[0].Address != "0x4" || items[0].Layout != "u8" || items[0].Size != "2x2" {
		t.Errorf("--json = %s (%v)", out, err)
	}
	if code, _, errOut := runWith(t, opts, "ls", "--xdf", "fake.xdf", "--filter", "zzz"); code != 0 || !strings.Contains(errOut, "no parameters match") {
		t.Errorf("no match: %d %q", code, errOut)
	}
	if code, _, errOut := runWith(t, opts, "ls", "--xdf", "fake.xdf", "--kind", "map"); code == 0 || !strings.Contains(errOut, "scalar, flag or table") {
		t.Errorf("bad kind: %d %q", code, errOut)
	}
	if code, _, errOut := runWith(t, opts, "ls"); code == 0 || !strings.Contains(errOut, "--xdf") {
		t.Errorf("no --xdf: %d %q", code, errOut)
	}
	if code, _, errOut := runWith(t, opts, "ls", "--xdf", "missing.xdf"); code == 0 || !strings.Contains(errOut, "no such file") {
		t.Errorf("missing file: %d %q", code, errOut)
	}
	if code, _, errOut := runWith(t, nil, "ls", "--xdf", "fake.xdf"); code == 0 || !strings.Contains(errOut, "not available") {
		t.Errorf("no loader: %d %q", code, errOut)
	}
}

func TestGet(t *testing.T) {
	opts := fakeLoaders(paramDef())
	get := func(args ...string) (int, string, string) {
		return runWith(t, opts, append([]string{"get", "--xdf", "fake.xdf", "--bin", "fake.bin"}, args...)...)
	}
	cases := map[string]string{
		"rev":               "7000 rpm\n",
		"xdf:0x2":           "144\n",
		"Launch control":    "on\n",
		"Pops":              "off\n",
		"0x1 --raw":         "140\n",
		"Launch c --raw":    "1\n",
		"Plain table":       "Plain table (1×2)\n  y \\ x    0    1\n      0  100  110\n",
		"Boost target":      "Boost target (2×2, hPa)\n  rpm \\ %      50     100\n     2000  1000.0  1100.0\n     4000  1200.0  1300.0\n",
		"boost --raw":       "Boost target (2×2, raw)\n  rpm \\ %   50  100\n     2000  100  110\n     4000  120  130\n",
		"Plain table --raw": "Plain table (1×2, raw)\n  y \\ x    0    1\n      0  100  110\n",
	}
	for args, want := range cases {
		parts := strings.Split(args, " --")
		a := []string{parts[0]}
		for _, f := range parts[1:] {
			a = append(a, "--"+f)
		}
		code, out, errOut := get(a...)
		if code != 0 || out != want {
			t.Errorf("get %s = %d %q (stderr %q), want %q", args, code, out, errOut, want)
		}
	}
	if code, _, errOut := get("nothing"); code == 0 || !strings.Contains(errOut, "no parameter matches") {
		t.Errorf("not found: %d %q", code, errOut)
	}
	if code, _, errOut := runWith(t, opts, "get", "rev", "--xdf", "fake.xdf"); code == 0 || !strings.Contains(errOut, "--bin") {
		t.Errorf("no --bin: %d %q", code, errOut)
	}
}

func TestGetJSON(t *testing.T) {
	opts := fakeLoaders(paramDef())
	get := func(q string) getOutput {
		t.Helper()
		code, out, errOut := runWith(t, opts, "get", q, "--xdf", "fake.xdf", "--bin", "fake.bin", "--json")
		if code != 0 {
			t.Fatalf("get %s: %d %s", q, code, errOut)
		}
		var o getOutput
		if err := json.Unmarshal([]byte(out), &o); err != nil {
			t.Fatalf("get %s: %v\n%s", q, err, out)
		}
		return o
	}
	s := get("rev")
	if *s.Value != 7000 || *s.Raw != 140 || !*s.Writable || s.Equation != "X*50" || s.Layout != "u8" || s.Address != "0x0" {
		t.Errorf("scalar JSON = %+v", s)
	}
	ro := get("odd")
	if *ro.Writable || !strings.Contains(ro.ReadOnly, "monotonic") {
		t.Errorf("read-only JSON = %+v", ro)
	}
	f := get("launch c")
	if !*f.Set || f.Mask != "0x1" {
		t.Errorf("flag JSON = %+v", f)
	}
	tb := get("boost")
	if tb.Rows != 2 || tb.Values[1][1] != 1300 || tb.RawGrid[0][1] != 110 || tb.X.Unit != "%" || tb.X.Values[1] != 100 || tb.Y.Labels[1] != "4000" {
		t.Errorf("table JSON = %+v", tb)
	}
}

func TestDefcheck(t *testing.T) {
	opts := fakeLoaders(paramDef())
	code, out, _ := runWith(t, opts, "defcheck", "--xdf", "fake.xdf")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	for _, want := range []string{"fake.xdf (Fake): 2 scalars, 2 flags, 2 tables", "read-only", `xdf:0x2 "Odd scale"`, "overlap", "0 errors, 2 warnings, 1 info"} {
		if !strings.Contains(out, want) {
			t.Errorf("defcheck lacks %q:\n%s", want, out)
		}
	}

	bad := paramDef()
	bad.Add(&def.Scalar{Common: def.Common{ID: "xdf:0x1", Title: "Copy"}, Addr: 0x100, Layout: u8, Scale: def.NewScaling("X")})
	code, out, errOut := runWith(t, fakeLoaders(bad), "defcheck", "--xdf", "fake.xdf", "--bin", "fake.bin")
	if code != 1 || !strings.Contains(errOut, "2 errors in fake.xdf") {
		t.Errorf("errors: exit %d, stderr %q\n%s", code, errOut, out)
	}
	if !strings.Contains(out, "duplicate-id") || !strings.Contains(out, "out-of-range") {
		t.Errorf("defcheck output:\n%s", out)
	}
	// Errors are listed first.
	if strings.Index(out, "error") > strings.Index(out, "info") {
		t.Errorf("errors not first:\n%s", out)
	}

	_, out, _ = runWith(t, fakeLoaders(bad), "defcheck", "--xdf", "fake.xdf", "--bin", "fake.bin", "--json")
	var o checkOutput
	if err := json.Unmarshal([]byte(out), &o); err != nil || o.Errors != 2 || o.Scalars != 3 || o.Diagnostics[0].Severity != "error" {
		t.Errorf("--json = %+v (%v)", o, err)
	}
	if code, _, _ := runWith(t, opts, "defcheck"); code == 0 {
		t.Error("defcheck without --xdf succeeded")
	}
}
