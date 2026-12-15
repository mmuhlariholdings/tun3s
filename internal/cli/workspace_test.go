package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/values"
	infracfg "github.com/mmuhlariholdings/tun3s/internal/infra/config"
	"github.com/mmuhlariholdings/tun3s/internal/infra/fsx"
	"github.com/mmuhlariholdings/tun3s/internal/infra/gitstore"
	"github.com/mmuhlariholdings/tun3s/internal/infra/xdf"
)

var (
	fixXDF = filepath.Join("..", "..", "testdata", "fixtures", "synthetic.xdf")
	fixBin = filepath.Join("..", "..", "testdata", "fixtures", "synthetic.bin")
)

// wsOpts wires real infra into a fresh home, as main does.
func wsOpts(t *testing.T, extra ...Option) []Option {
	t.Helper()
	home := t.TempDir()
	reg := infracfg.Registry{P: infracfg.Paths{Config: home, State: filepath.Join(home, "state"), Workspaces: filepath.Join(home, "workspaces")}}
	env := app.Env{
		Files:    fsx.Files{},
		Repos:    app.Repos{Init: gitstore.Init, Open: gitstore.Open},
		Registry: reg,
		Codec:    infracfg.Codec,
		Profiles: reg.Profiles,

		GuardLimits:     reg.GuardLimits,
		ExpertBounds:    reg.ExpertBounds,
		SaveExpertBound: reg.SaveExpertBound,
	}
	return append([]Option{WithDefinitionLoader(xdf.Load), WithBinLoader(fsx.ReadBin), WithWorkspaces(env)}, extra...)
}

// newWS creates workspace "car" with the synthetic stock ROM and definition.
func newWS(t *testing.T, opts []Option) {
	t.Helper()
	for _, args := range [][]string{
		{"init", "car", "--flash-tool", "ds1", "--vehicle", "Test car"},
		{"import", "bin", fixBin, "--as", "stock"},
		{"import", "xdf", fixXDF},
	} {
		if code, out, errOut := runWith(t, opts, args...); code != 0 {
			t.Fatalf("%v: %d\n%s%s", args, code, out, errOut)
		}
	}
}

func TestWorkspaceCommands(t *testing.T) {
	var viewed *app.Workspace
	opts := wsOpts(t, withWorkspaceView(func(_ *cobra.Command, w *app.Workspace, s *app.Session) error {
		viewed = w
		return nil
	}))
	if code, out, _ := runWith(t, opts); code != 0 || !strings.Contains(out, "No workspace yet") {
		t.Fatalf("bare tun3s without a workspace: %d %q", code, out)
	}
	launched := false
	withLauncher := append(append([]Option{}, opts...), func(c *config) {
		c.viewLauncher = func(*cobra.Command) error { launched = true; return nil }
	})
	if code, out, _ := runWith(t, withLauncher); code != 0 || !launched || strings.Contains(out, "No workspace yet") {
		t.Errorf("bare tun3s in a terminal opens the launcher: %d %v %q", code, launched, out)
	}
	if code, _, errOut := runWith(t, opts, "ls"); code == 0 || !strings.Contains(errOut, "tun3s init NAME") {
		t.Errorf("ls without a workspace: %d %q", code, errOut)
	}
	if code, _, errOut := runWith(t, opts, "init"); code == 0 || !strings.Contains(errOut, "tun3s init NAME") {
		t.Errorf("init with no NAME outside a terminal: %d %q", code, errOut)
	}
	formed := false
	withForm := append(append([]Option{}, opts...), func(c *config) {
		c.viewNewWorkspace = func(*cobra.Command) error { formed = true; return nil }
	})
	if code, _, errOut := runWith(t, withForm, "init"); code != 0 || !formed {
		t.Errorf("init with no NAME in a terminal opens the form: %d %v %q", code, formed, errOut)
	}
	newWS(t, opts)
	if code, _, errOut := runWith(t, opts); code != 0 || viewed == nil || viewed.Config.Vehicle != "Test car" {
		t.Fatalf("bare tun3s: %d %q %+v", code, errOut, viewed)
	}
	if code, _, errOut := runWith(t, opts, "-w", "nope"); code == 0 {
		t.Errorf("-w with an unknown workspace succeeded: %s", errOut)
	}
	// Second workspace; -w and ws.
	if code, _, errOut := runWith(t, opts, "init", "other"); code != 0 {
		t.Fatal(errOut)
	}
	if _, out, _ := runWith(t, opts, "ws"); !strings.Contains(out, "* other") || !strings.Contains(out, "  car") {
		t.Errorf("ws:\n%s", out)
	}
	if code, out, _ := runWith(t, opts, "get", "u8 raw", "-w", "car"); code != 0 || out != "200\n" {
		t.Errorf("get -w car: %d %q", code, out)
	}
	if code, _, errOut := runWith(t, opts, "get", "u8 raw", "-w", "other"); code == 0 || !strings.Contains(errOut, "definition") {
		t.Errorf("get in a workspace without a definition: %d %q", code, errOut)
	}

	csv := filepath.Join(t.TempDir(), "block.csv")
	if err := os.WriteFile(csv, []byte("1,5\t2,5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		ok   bool
		want string
	}{
		{[]string{"set", "u8 raw", "210"}, true, "c"},
		{[]string{"set", "u8 raw", "abc"}, false, "isn't a number"},
		{[]string{"set", "u8 raw", "999"}, false, ""},
		{[]string{"set", "Mask 0x01", "maybe"}, false, "use on or off"},
		{[]string{"set", "Mask 0x01", "off"}, true, ""},
		{[]string{"set", "Embedded axes 8x8", "3"}, false, "@FILE.csv"},
		{[]string{"set", "Embedded axes 8x8", "@" + csv, "-m", "edit: corner"}, true, ""},
		{[]string{"set", "Embedded axes 8x8", "@missing.csv"}, false, "missing.csv"},
		{[]string{"set", "nothing like it", "1"}, false, ""},
	} {
		code, out, errOut := runWith(t, opts, append(c.args, "-w", "car")...)
		if (code == 0) != c.ok || !strings.Contains(out+errOut, c.want) {
			t.Errorf("%v: %d %q %q", c.args, code, out, errOut)
		}
	}

	_, out, _ := runWith(t, opts, "revisions", "-w", "car")
	if !strings.Contains(out, "edit: corner") || !strings.Contains(out, "edit: Mask 0x01") {
		t.Errorf("revisions:\n%s", out)
	}
	var revs []revJSON
	_, out, _ = runWith(t, opts, "revisions", "-w", "car", "--json")
	if err := json.Unmarshal([]byte(out), &revs); err != nil || len(revs) != 7 {
		t.Fatalf("revisions --json: %v %d\n%s", err, len(revs), out)
	}

	_, out, _ = runWith(t, opts, "diff", "-w", "car", "--cells")
	for _, want := range []string{"3 parameters", "u8 raw", "200 → 210", "on → off", "[0,0]"} {
		if !strings.Contains(out, want) {
			t.Errorf("diff --cells lacks %q:\n%s", want, out)
		}
	}
	// Between two revisions: only the corner edit.
	_, out, _ = runWith(t, opts, "diff", revs[1].ID[:7], revs[0].ID, "-w", "car", "--json")
	var d diffJSON
	if err := json.Unmarshal([]byte(out), &d); err != nil || len(d.Changes) != 1 || len(d.Changes[0].CellList) != 2 {
		t.Errorf("diff A B --json: %v %+v", err, d)
	}
	if code, _, _ := runWith(t, opts, "diff", "zzzz", "-w", "car"); code == 0 {
		t.Error("diff with an unknown revision succeeded")
	}

	// Export: a prompt answered no, then yes with a tag.
	dst := filepath.Join(t.TempDir(), "out.bin")
	var o, e strings.Builder
	code := executeIn(t, opts, strings.NewReader("n\n"), &o, &e, "export", dst, "-w", "car")
	if code == 0 || fileExists(dst) || !strings.Contains(o.String(), "delegated (DS1)") {
		t.Errorf("export answered no: %d %q %q", code, o.String(), e.String())
	}
	o.Reset()
	if code := executeIn(t, opts, strings.NewReader("y\n"), &o, &e, "export", dst, "-w", "car", "--tag", "track-day"); code != 0 || !fileExists(dst) {
		t.Fatalf("export answered yes: %d %q %q", code, o.String(), e.String())
	}
	if _, out, _ := runWith(t, opts, "revisions", "-w", "car"); !strings.Contains(out, "[track-day]") {
		t.Errorf("tag missing:\n%s", out)
	}
	if code, out, errOut := runWith(t, opts, "export", dst, "-y", "-w", "car"); code != 0 || !strings.Contains(out, "exporting replaces it") {
		t.Errorf("export over an existing file: %d %q %q", code, out, errOut)
	}
}

func TestImportRefusals(t *testing.T) {
	opts := wsOpts(t)
	// No workspace yet: every import says to create one, not to use open.
	for _, args := range [][]string{{"import", "bin", fixBin}, {"import", "xdf", fixXDF}, {"import", "log", "pull.csv"}} {
		code, _, errOut := runWith(t, opts, args...)
		if code == 0 || !strings.Contains(errOut, "create one first with tun3s init NAME") || strings.Contains(errOut, "tun3s open") {
			t.Errorf("%v without a workspace: %d %q", args, code, errOut)
		}
	}
	newWS(t, opts)
	short := filepath.Join(t.TempDir(), "short.bin")
	if err := os.WriteFile(short, []byte{1, 2, 3}, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runWith(t, opts, "import", "bin", short); code == 0 || !strings.Contains(errOut, "size") {
		t.Errorf("import of a short ROM: %d %q", code, errOut)
	}
	if code, _, _ := runWith(t, opts, "import", "bin", fixBin, "--as", "tune"); code == 0 {
		t.Error("--as tune accepted")
	}
	if code, _, _ := runWith(t, opts, "init", "car"); code == 0 {
		t.Error("init over an existing workspace succeeded")
	}
	if code, _, _ := runWith(t, opts, "init", "bad name!"); code == 0 {
		t.Error("init with a bad name succeeded")
	}
}

func TestParseCSV(t *testing.T) {
	for in, want := range map[string]string{
		"1,2\n3,4\n":     "[[1 2] [3 4]]",
		"1;2,5\r\n3;4\n": "[[1 2.5] [3 4]]",
		"1\t2,5\n\n":     "[[1 2.5]]",
	} {
		got, err := readTableCSV(in, &values.Table{})
		if err != nil || strings.TrimSpace(strings.ReplaceAll(sprint(got), "\n", "")) != want {
			t.Errorf("parseCSV(%q) = %v %v", in, got, err)
		}
	}
	for _, in := range []string{"", "1,x", "1,2\n3"} {
		if _, err := readTableCSV(in, &values.Table{}); err == nil {
			t.Errorf("parseCSV(%q) accepted", in)
		}
	}
}

func executeIn(t *testing.T, opts []Option, in io.Reader, out, errOut io.Writer, args ...string) int {
	t.Helper()
	opts = append(opts[:len(opts):len(opts)], func(c *config) { c.stdin = in })
	return Execute(context.Background(), BuildInfo{Version: "test"}, args, out, errOut, opts...)
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func sprint(v any) string { return fmt.Sprint(v) }
