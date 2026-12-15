package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/infra/logcsv"
)

var fixLog = filepath.Join("..", "..", "testdata", "fixtures", "synthetic-log.csv")

func TestImportLogAndOverlay(t *testing.T) {
	opts := wsOpts(t, WithLogLoader(logcsv.Load))
	newWS(t, opts)

	if code, _, errOut := runWith(t, opts, "overlay", "Embedded axes 8x8"); code == 0 || !strings.Contains(errOut, "import log") {
		t.Errorf("overlay without a log: %d %q", code, errOut)
	}
	if code, _, errOut := runWith(t, opts, "import", "log", fixLog, "--map", "nonsense"); code == 0 || !strings.Contains(errOut, "CHANNEL=COLUMN") {
		t.Errorf("bad --map: %d %q", code, errOut)
	}
	code, out, errOut := runWith(t, opts, "import", "log", fixLog, "--profile", "ds1")
	if code != 0 {
		t.Fatalf("import log: %d %s", code, errOut)
	}
	for _, want := range []string{"import: synthetic-log.csv (log)", "100 samples", "profile ds1 (unverified", "rpm → Engine speed", "not found:"} {
		if !strings.Contains(out, want) {
			t.Errorf("import log output lacks %q:\n%s", want, out)
		}
	}

	// Hits, with the guessed axis map noted on stderr.
	code, out, errOut = runWith(t, opts, "overlay", "Embedded axes 8x8")
	if code != 0 {
		t.Fatalf("overlay: %d %s", code, errOut)
	}
	if !strings.Contains(errOut, "guessed x = load, y = rpm") {
		t.Errorf("no guess note: %q", errOut)
	}
	for _, want := range []string{"samples per cell (nearest)", "x = Load, y = Engine speed", "100 samples used, 12 outside the axes", "·"} {
		if !strings.Contains(out, want) {
			t.Errorf("overlay output lacks %q:\n%s", want, out)
		}
	}

	// JSON, value mode implied by --value; --remember stores the axis map.
	code, out, errOut = runWith(t, opts, "overlay", "Embedded axes 8x8", "--x", "load", "--y", "rpm", "--value", "Boost", "--remember", "--json")
	if code != 0 {
		t.Fatalf("overlay --json: %d %s", code, errOut)
	}
	var got overlayJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Mode != "value" || got.Cells[0][0].Hits != 7 || got.Cells[7][7].Mean == nil || *got.Cells[7][7].Mean != 2140 || got.Used != 100 {
		t.Errorf("json: %+v", got)
	}
	if _, out, _ := runWith(t, opts, "revisions"); !strings.Contains(out, "axis map for Embedded axes 8x8") {
		t.Errorf("--remember made no revision:\n%s", out)
	}
	if _, _, errOut := runWith(t, opts, "overlay", "Embedded axes 8x8"); strings.Contains(errOut, "guessed") {
		t.Errorf("the stored axis map was not used: %q", errOut)
	}

	// Refusals.
	for name, args := range map[string][]string{
		"bad mode":      {"overlay", "Embedded axes 8x8", "--mode", "nope"},
		"value needs":   {"overlay", "Embedded axes 8x8", "--mode", "value"},
		"not a table":   {"overlay", "u8 raw"},
		"gear filtered": {"overlay", "Embedded axes 8x8", "--min-throttle", "20"},
		"unknown log":   {"overlay", "Embedded axes 8x8", "--log", "nope.csv"},
	} {
		if code, _, _ := runWith(t, opts, args...); code == 0 {
			t.Errorf("%s: succeeded", name)
		}
	}
	if code, out, _ := runWith(t, opts, "overlay", "Embedded axes 8x8", "--gear", "3", "--mode", "dwell", "--bilinear"); code != 0 || !strings.Contains(out, "seconds per cell (bilinear)") {
		t.Errorf("dwell: %d\n%s", code, out)
	}
}

func TestLogFindings(t *testing.T) {
	opts := wsOpts(t, WithLogLoader(logcsv.Load))
	findLog := filepath.Join("..", "..", "testdata", "fixtures", "synthetic-findings-log.csv")
	code, out, errOut := runWith(t, opts, "log", findLog, "--findings")
	if code != 0 {
		t.Fatalf("%d %s", code, errOut)
	}
	for _, want := range []string{"2 full-throttle pulls", "generic profile", "Knock on cylinder 3", "Boost under target", "Wheelspin", "Lean at full throttle", "doesn't judge whether a tune is safe"} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Not checked") {
		t.Errorf("every check should run:\n%s", out)
	}
	// The plain overlay log has few channels: most checks are skipped.
	code, out, _ = runWith(t, opts, "log", fixLog, "--findings")
	if code != 0 || !strings.Contains(out, "No findings") || !strings.Contains(out, "Not checked:") || !strings.Contains(out, "knock: needs") {
		t.Errorf("sparse log: %d\n%s", code, out)
	}
	if code, _, errOut := runWith(t, opts, "log", findLog, "--findings", "--profile", "nope"); code == 0 || !strings.Contains(errOut, "nope") {
		t.Errorf("unknown profile: %d %q", code, errOut)
	}
}
