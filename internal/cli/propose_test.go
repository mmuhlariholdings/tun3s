package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/infra/logcsv"
)

var trainingDir = filepath.Join("..", "..", "training", "car")

// trainingWS creates workspace "car" from the synthetic training car, with
// its log.
func trainingWS(t *testing.T, opts []Option) {
	t.Helper()
	for _, args := range [][]string{
		{"init", "car", "--flash-tool", "ds1"},
		{"import", "bin", filepath.Join(trainingDir, "training.bin"), "--as", "stock"},
		{"import", "xdf", filepath.Join(trainingDir, "training.xdf")},
		{"import", "log", filepath.Join(trainingDir, "training-log.csv")},
	} {
		if code, out, errOut := runWith(t, opts, args...); code != 0 {
			t.Fatalf("%v: %d\n%s%s", args, code, out, errOut)
		}
	}
}

func TestProposeAcceptRejectExport(t *testing.T) {
	fake := &cliExplainer{}
	cfg, key, ai := memAI(fake)
	opts := wsOpts(t, WithAI(ai), WithLogLoader(logcsv.Load))
	trainingWS(t, opts)

	if code, out, _ := runWith(t, opts, "proposals"); code != 0 || !strings.Contains(out, "No proposals yet") {
		t.Errorf("no proposals: %d %q", code, out)
	}
	code, out, errOut := runWith(t, opts, "propose")
	if code != 0 {
		t.Fatalf("propose: %d %s", code, errOut)
	}
	for _, want := range []string{"from tun3s's rules", "p1  Lambda target", "p2  Ignition advance", "lower only", "→", "tun3s accept"} {
		if !strings.Contains(out, want) {
			t.Errorf("propose output lacks %q:\n%s", want, out)
		}
	}
	if code, out, _ := runWith(t, opts, "proposals"); code != 0 || !strings.Contains(out, "tun3s's rules") || !strings.Contains(out, "training-log.csv") {
		t.Errorf("list: %d %q", code, out)
	}
	if code, _, errOut := runWith(t, opts, "accept", "last", "p9"); code == 0 || errOut == "" {
		t.Errorf("unknown proposal accepted: %d", code)
	}
	if code, _, errOut := runWith(t, opts, "accept", "last", "p2", "--cells", "0:0"); code == 0 || !strings.Contains(errOut, "ROW:COL") {
		t.Errorf("bad cell: %d %q", code, errOut)
	}
	if code, _, errOut := runWith(t, opts, "accept", "last", "p2", "--value", "8:9=99"); code == 0 {
		t.Errorf("value past the guardrails accepted: %q", errOut)
	}
	code, out, errOut = runWith(t, opts, "accept", "last", "p2")
	if code != 0 || !strings.Contains(out, "saved as") {
		t.Fatalf("accept: %d %q %q", code, out, errOut)
	}
	if code, _, errOut := runWith(t, opts, "reject", "last", "p1"); code != 0 {
		t.Errorf("reject: %d %q", code, errOut)
	}
	if code, out, _ := runWith(t, opts, "proposals", "last"); !strings.Contains(out, "accepted") || !strings.Contains(out, "rejected") || code != 0 {
		t.Errorf("statuses: %q", out)
	}
	if _, out, _ := runWith(t, opts, "revisions"); !strings.Contains(out, "accept proposal p2") {
		t.Errorf("revisions:\n%s", out)
	}

	// Export asks twice; --yes needs --proposed-confirmed.
	dst := filepath.Join(t.TempDir(), "out.bin")
	if code, _, errOut := runWith(t, opts, "export", dst, "--yes"); code == 0 || !strings.Contains(errOut, "--proposed-confirmed") {
		t.Errorf("export --yes: %d %q", code, errOut)
	}
	var o, e bytes.Buffer
	if code := executeIn(t, opts, strings.NewReader("y\nn\n"), &o, &e, "export", dst); code == 0 || !strings.Contains(o.String(), "came from proposals") || !strings.Contains(o.String(), "Proposed, then accepted") || fileExists(dst) {
		t.Errorf("export declined: %d %q", code, o.String())
	}
	if code, _, errOut := runWith(t, opts, "export", dst, "--yes", "--proposed-confirmed"); code != 0 {
		t.Errorf("export confirmed: %d %q", code, errOut)
	}

	// The prompt and a pasted answer, with AI off.
	if code, out, _ := runWith(t, opts, "propose", "--prompt"); code != 0 || !strings.Contains(out, "Answer with JSON only") {
		t.Errorf("--prompt: %d %q", code, out)
	}
	ans := filepath.Join(t.TempDir(), "reply.json")
	if err := os.WriteFile(ans, []byte(`{"proposals":[{"parameter":"Ignition advance","cells":[{"row":7,"col":8,"value":2}],"reason":"lots","findings":[]}],"notes":"check again"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runWith(t, opts, "propose", "--answer", ans)
	if code != 0 || !strings.Contains(out, "Dropped by the guardrails") || !strings.Contains(out, "check again") {
		t.Errorf("--answer: %d %q %q", code, out, errOut)
	}
	if code, _, errOut := runWith(t, opts, "propose", "--ai", "-y"); code == 0 || len(fake.got) != 0 {
		t.Errorf("--ai while off: %d %q", code, errOut)
	}
	cfg.Enabled, *key = true, "sk"
	if code, _, errOut := runWith(t, opts, "propose", "--ai", "-y"); code == 0 || len(fake.got) != 1 || fake.got[0].Schema == "" || !strings.Contains(errOut, "answer") {
		t.Errorf("--ai with a prose answer: %d %q %d", code, errOut, len(fake.got))
	}
}
