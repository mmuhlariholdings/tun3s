package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var fixtureTables = []string{"Gear labels 1x8", "Embedded axes 8x8", "Column-major 16x12", "Minor stride 10x10", "RPM breakpoints", "Linked axis 4x6"}

// TestTableCSVRoundTrip is the M6 acceptance check for FR-CLI-6: exporting
// and importing every fixture table leaves the ROM unchanged, and changing
// one cell in the CSV changes only that cell.
func TestTableCSVRoundTrip(t *testing.T) {
	opts := wsOpts(t)
	newWS(t, opts)
	dir := t.TempDir()
	for _, name := range fixtureTables {
		code, out, errOut := runWith(t, opts, "table", name)
		if code != 0 {
			t.Fatalf("export %s: %s", name, errOut)
		}
		path := filepath.Join(dir, "t.csv")
		if err := os.WriteFile(path, []byte(out), 0o600); err != nil {
			t.Fatal(err)
		}
		code, out, errOut = runWith(t, opts, "table", name, "--from-csv", path)
		if code != 0 || !strings.Contains(out, "unchanged, nothing saved") {
			t.Errorf("round trip of %s changed something: %d %q %q", name, code, out, errOut)
		}
	}
	// The export: corner, x labels, y labels, exact decimals.
	_, out, _ := runWith(t, opts, "table", "Embedded axes 8x8")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 9 || !strings.HasPrefix(lines[0], "rpm \\ %,10,20") || !strings.HasPrefix(lines[2], "1500,10,10.1,") {
		t.Fatalf("export:\n%s", out)
	}

	// Change one cell: only Embedded axes changes, by one cell.
	lines[2] = strings.Replace(lines[2], "1500,10,", "1500,12.5,", 1)
	path := filepath.Join(dir, "edit.csv")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runWith(t, opts, "table", "Embedded axes 8x8", "--from-csv", path, "-m", "one cell")
	if code != 0 || !strings.Contains(out, "one cell") {
		t.Fatalf("import: %d %q %q", code, out, errOut)
	}
	if _, out, _ := runWith(t, opts, "diff", "--cells"); strings.Count(out, "Embedded axes 8x8") != 1 || !strings.Contains(out, "12.5") {
		t.Errorf("diff after one-cell import:\n%s", out)
	}
}

func TestTableCSVRefusals(t *testing.T) {
	opts := wsOpts(t)
	newWS(t, opts)
	dir := t.TempDir()
	write := func(s string) string {
		p := filepath.Join(dir, "x.csv")
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for name, c := range map[string]struct{ args []string }{
		"scalar":        {[]string{"table", "u8 raw"}},
		"x axis":        {[]string{"table", "Embedded axes 8x8", "--from-csv", write("rpm \\ %,10,25\n1000,1,2\n")}},
		"y axis":        {[]string{"table", "Embedded axes 8x8", "--from-csv", write("rpm \\ %,10,20\n999,1,2\n")}},
		"too big":       {[]string{"table", "RPM breakpoints", "--from-csv", write("1,2,3,4,5,6,7\n")}},
		"not a number":  {[]string{"table", "Embedded axes 8x8", "--from-csv", write("rpm \\ %,10\n1000,x\n")}},
		"files":         {[]string{"table", "Embedded axes 8x8", "--from-csv", write("1\n"), "--xdf", fixXDF}},
		"missing file":  {[]string{"table", "Embedded axes 8x8", "--from-csv", filepath.Join(dir, "nope.csv")}},
		"too many axes": {[]string{"table", "RPM breakpoints", "--from-csv", write("x,1,2,3,4,5,6,7\n0,1,2,3,4,5,6,7\n")}},
	} {
		if code, _, _ := runWith(t, opts, c.args...); code == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
	// A bare block and semicolons with decimal commas still work, as in set.
	if code, out, errOut := runWith(t, opts, "table", "Embedded axes 8x8", "--from-csv", write("1;2,5\n")); code != 0 || !strings.Contains(out, "edit: Embedded axes 8x8") {
		t.Errorf("bare block: %d %q %q", code, out, errOut)
	}
	// set @FILE takes the axes layout too.
	_, csv, _ := runWith(t, opts, "table", "Linked axis 4x6")
	if code, _, errOut := runWith(t, opts, "set", "Linked axis 4x6", "@"+write(csv)); code != 0 {
		t.Errorf("set with the axes layout: %s", errOut)
	}
	// Export works on files outside a workspace.
	if code, out, _ := runWith(t, opts, "table", "Gear labels 1x8", "--xdf", fixXDF, "--bin", fixBin); code != 0 || !strings.Contains(out, "\\") {
		t.Errorf("export from files: %d %q", code, out)
	}
}
