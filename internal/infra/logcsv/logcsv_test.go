package logcsv

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
)

// All logs here are synthetic and made up for the test. The layouts imitate
// the kinds of CSV that logging tools write; none is copied from a real log.

func parse(t *testing.T, src string) *datalog.Frame {
	t.Helper()
	f, err := Parse(strings.NewReader(src), "test.csv")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := f.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	return f
}

func names(f *datalog.Frame) string {
	var out []string
	for _, c := range f.Channels {
		s := c.Name
		if c.Unit != "" {
			s += "[" + c.Unit + "]"
		}
		out = append(out, s)
	}
	return strings.Join(out, ",")
}

func wantFloats(t *testing.T, what string, got, want []float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s = %v, want %v", what, got, want)
	}
	for i := range want {
		g, w := got[i], want[i]
		if math.IsNaN(w) != math.IsNaN(g) || (!math.IsNaN(w) && math.Abs(g-w) > 1e-9) {
			t.Fatalf("%s = %v, want %v", what, got, want)
		}
	}
}

func TestSimpleComma(t *testing.T) {
	f := parse(t, "Time,RPM,Boost\n0,2000,1.5\n0.05,2100,1.7\n0.10,2200,2.0\n")
	if got := names(f); got != "RPM,Boost" {
		t.Errorf("channels = %s", got)
	}
	wantFloats(t, "time", f.Time, []float64{0, 0.05, 0.10})
	wantFloats(t, "boost", f.Channels[1].Values, []float64{1.5, 1.7, 2.0})
	if f.TimeSynthetic || f.Name != "test.csv" {
		t.Errorf("TimeSynthetic=%v Name=%q", f.TimeSynthetic, f.Name)
	}
}

func TestUnitsInHeader(t *testing.T) {
	f := parse(t, "Time (s),Engine speed [1/min],Boost (psi),Lambda\n10,2000,1,0.9\n10.5,2500,3,0.85\n")
	if got := names(f); got != "Engine speed[1/min],Boost[psi],Lambda" {
		t.Errorf("channels = %s", got)
	}
	wantFloats(t, "time starts at zero", f.Time, []float64{0, 0.5})
}

func TestUnitsRowAndPreamble(t *testing.T) {
	src := "Logger export v2\r\nVehicle: test car\r\n\r\n" +
		"Time,RPM,Boost,Throttle\r\n" +
		"s,rpm,kPa,%\r\n" +
		"0,1000,100,0\r\n0.1,1100,105,5\r\n0.2,1200,110,10\r\n"
	f := parse(t, src)
	if got := names(f); got != "RPM[rpm],Boost[kPa],Throttle[%]" {
		t.Errorf("channels = %s", got)
	}
	wantFloats(t, "rpm", f.Channels[0].Values, []float64{1000, 1100, 1200})
}

func TestSemicolonDecimalComma(t *testing.T) {
	f := parse(t, "\ufeffZeit;Drehzahl;Ladedruck\n0,0;2000;1,25\n0,1;2100;1,5\n")
	if got := names(f); got != "Drehzahl,Ladedruck" {
		t.Errorf("channels = %s", got)
	}
	wantFloats(t, "time", f.Time, []float64{0, 0.1})
	wantFloats(t, "boost", f.Channels[1].Values, []float64{1.25, 1.5})
}

func TestTabAndPipe(t *testing.T) {
	f := parse(t, "time\tA\tB\n0\t1\t2\n1\t3\t4\n")
	if names(f) != "A,B" {
		t.Errorf("tab channels = %s", names(f))
	}
	f = parse(t, "time|A|B\n0|1|2\n1|3|4\n")
	if names(f) != "A,B" {
		t.Errorf("pipe channels = %s", names(f))
	}
}

func TestMilliseconds(t *testing.T) {
	f := parse(t, "Time (ms),RPM\n1000,1\n1050,2\n1100,3\n")
	wantFloats(t, "time", f.Time, []float64{0, 0.05, 0.1})
	// Without a unit, steps this large are taken to be milliseconds.
	f = parse(t, "timestamp,RPM\n0,1\n50,2\n100,3\n")
	wantFloats(t, "guessed ms", f.Time, []float64{0, 0.05, 0.1})
	if len(f.Warnings) == 0 {
		t.Error("guessing milliseconds should leave a warning")
	}
}

func TestClockTime(t *testing.T) {
	f := parse(t, "Time,RPM\n12:00:59.900,1\n12:01:00.000,2\n12:01:00.250,3\n")
	wantFloats(t, "time", f.Time, []float64{0, 0.1, 0.35})
}

func TestNoTimeColumn(t *testing.T) {
	f := parse(t, "RPM,Boost\n1000,1\n1100,2\n1200,3\n")
	if !f.TimeSynthetic {
		t.Error("expected synthetic time")
	}
	wantFloats(t, "time", f.Time, []float64{0, 1, 2})
	if names(f) != "RPM,Boost" {
		t.Errorf("channels = %s", names(f))
	}
}

func TestNoHeader(t *testing.T) {
	f := parse(t, "0,1000,1\n0.1,1100,2\n0.2,1200,3\n")
	if names(f) != "Column 1,Column 2,Column 3" {
		t.Errorf("channels = %s", names(f))
	}
}

func TestTextGapsAndRaggedRows(t *testing.T) {
	src := "Time,RPM,Gear,Note,Boost,Boost\n" +
		"0,1000,3,start,1,9\n" +
		"0.1,,3,,2\n" + // short row and an empty RPM
		"Time,RPM,Gear,Note,Boost,Boost\n" + // header repeated mid-file
		"0.2,1200,N/A,,3,9,extra\n"
	f := parse(t, src)
	if got := names(f); got != "RPM,Gear,Boost,Boost (2)" {
		t.Errorf("channels = %s", got)
	}
	wantFloats(t, "rpm", f.Channels[0].Values, []float64{1000, math.NaN(), 1200})
	wantFloats(t, "gear", f.Channels[1].Values, []float64{3, 3, math.NaN()})
	wantFloats(t, "boost 2", f.Channels[3].Values, []float64{9, math.NaN(), 9})
	joined := strings.Join(f.Warnings, "\n")
	for _, want := range []string{"Note", "1 row"} {
		if !strings.Contains(joined, want) {
			t.Errorf("warnings %q should mention %q", joined, want)
		}
	}
}

func TestQuotedFields(t *testing.T) {
	f := parse(t, "\"Time\",\"Boost, actual (psi)\",\"RPM\"\n\"0\",\"1.5\",\"2000\"\n\"0.1\",\"2\",\"2100\"\n")
	if got := names(f); got != "Boost, actual[psi],RPM" {
		t.Errorf("channels = %s", got)
	}
}

func TestTimeGoesBackwards(t *testing.T) {
	f := parse(t, "Time,A\n0,1\n1,2\n0.5,3\n2,4\n")
	wantFloats(t, "time", f.Time, []float64{0, 1, 1, 2})
	if len(f.Warnings) == 0 {
		t.Error("expected a warning about time going backwards")
	}
}

func TestErrors(t *testing.T) {
	for name, src := range map[string]string{
		"empty":       "",
		"blank":       "\n\n  \n",
		"header only": "Time,RPM,Boost\n",
		"all text":    "a,b\nc,d\ne,f\n",
	} {
		if _, err := Parse(strings.NewReader(src), "x.csv"); !errors.Is(err, ErrNoData) {
			t.Errorf("%s: err = %v, want ErrNoData", name, err)
		}
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pull.csv")
	if err := os.WriteFile(path, []byte("Time,RPM\n0,1\n1,2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "pull.csv" || f.Len() != 2 {
		t.Errorf("Name=%q Len=%d", f.Name, f.Len())
	}
	if _, err := Load(filepath.Join(dir, "missing.csv")); err == nil {
		t.Error("missing file should fail")
	}
}
