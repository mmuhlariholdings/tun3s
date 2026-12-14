package xdf

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/codec"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
	"github.com/mmuhlariholdings/tun3s/internal/core/explain"
	"github.com/mmuhlariholdings/tun3s/internal/core/image"
	"github.com/mmuhlariholdings/tun3s/internal/core/values"
)

// These tests are the M1 acceptance criteria (SPEC §10): the synthetic
// fixtures parse with zero errors, every parameter reads its expected value,
// and the round trip is byte-exact (NFR-4).

var fixtures = filepath.Join("..", "..", "..", "testdata", "fixtures")

type expected struct {
	Size   int `json:"size"`
	Params []struct {
		ID       string      `json:"id"`
		Title    string      `json:"title"`
		Kind     string      `json:"kind"`
		Raw      *float64    `json:"raw"`
		Value    *float64    `json:"value"`
		Set      *bool       `json:"set"`
		Writable *bool       `json:"writable"`
		Rows     int         `json:"rows"`
		Cols     int         `json:"cols"`
		X        []string    `json:"x"`
		Y        []string    `json:"y"`
		RawGrid  [][]float64 `json:"rawGrid"`
		Values   [][]float64 `json:"values"`
	} `json:"params"`
}

func loadFixture(t *testing.T) (*def.Definition, []byte, expected) {
	t.Helper()
	d, err := Load(filepath.Join(fixtures, "synthetic.xdf"))
	if err != nil {
		t.Fatal(err)
	}
	bin, err := os.ReadFile(filepath.Join(fixtures, "synthetic.bin"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(fixtures, "synthetic.expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var want expected
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	return d, bin, want
}

func near(a, b float64) bool { return math.Abs(a-b) <= 1e-9*math.Max(1, math.Abs(b)) }

func TestFixtureParsesCleanly(t *testing.T) {
	d, bin, want := loadFixture(t)
	if len(d.Diagnostics) != 0 {
		t.Errorf("loader diagnostics: %v", d.Diagnostics)
	}
	if len(d.Unknown) != 0 {
		t.Errorf("unknown items: %v", d.Unknown)
	}
	for _, x := range def.Check(d, int64(len(bin))) {
		if x.Severity != def.Info {
			t.Errorf("check: %v", x)
		}
	}
	if len(d.Params) != len(want.Params) {
		t.Errorf("%d params, want %d", len(d.Params), len(want.Params))
	}
	if d.Size != int64(want.Size) || len(bin) != want.Size {
		t.Errorf("size: declared %d, bin %d, want %d", d.Size, len(bin), want.Size)
	}
}

func TestFixtureValues(t *testing.T) {
	d, bin, want := loadFixture(t)
	img := image.New(bin)
	for _, w := range want.Params {
		p := d.Lookup(def.ID(w.ID))
		if p == nil {
			t.Errorf("%s (%s) missing", w.ID, w.Title)
			continue
		}
		if p.Base().Title != w.Title || p.Kind().String() != w.Kind {
			t.Errorf("%s: %s %q, want %s %q", w.ID, p.Kind(), p.Base().Title, w.Kind, w.Title)
		}
		switch p := p.(type) {
		case *def.Scalar:
			v, err := values.ReadScalar(img, p)
			if err != nil {
				t.Errorf("%s: %v", w.Title, err)
				continue
			}
			if v.Raw != *w.Raw || !near(v.Value, *w.Value) {
				t.Errorf("%s = raw %v value %v, want raw %v value %v", w.Title, v.Raw, v.Value, *w.Raw, *w.Value)
			}
			if got := p.Scale.Analyze(p.Layout).Writable(); got != *w.Writable {
				t.Errorf("%s writable = %v, want %v", w.Title, got, *w.Writable)
			}
		case *def.Flag:
			f, err := values.ReadFlag(img, p)
			if err != nil || f.Set != *w.Set || f.Raw != *w.Raw {
				t.Errorf("%s = %+v (%v), want set %v raw %v", w.Title, f, err, *w.Set, *w.Raw)
			}
		case *def.Table:
			tv, err := values.ReadTable(d, img, p)
			if err != nil {
				t.Errorf("%s: %v", w.Title, err)
				continue
			}
			if tv.Rows != w.Rows || tv.Cols != w.Cols {
				t.Errorf("%s is %d×%d, want %d×%d", w.Title, tv.Rows, tv.Cols, w.Rows, w.Cols)
				continue
			}
			if strings.Join(tv.X.Labels, ",") != strings.Join(w.X, ",") || strings.Join(tv.Y.Labels, ",") != strings.Join(w.Y, ",") {
				t.Errorf("%s axes x=%v y=%v, want x=%v y=%v", w.Title, tv.X.Labels, tv.Y.Labels, w.X, w.Y)
			}
			for r := range w.Rows {
				for c := range w.Cols {
					if tv.Raw[r][c] != w.RawGrid[r][c] || !near(tv.Values[r][c], w.Values[r][c]) {
						t.Errorf("%s (%d,%d) = raw %v value %v, want %v %v", w.Title, r, c, tv.Raw[r][c], tv.Values[r][c], w.RawGrid[r][c], w.Values[r][c])
					}
				}
			}
		}
	}
}

// Loading changes nothing, and decoding then re-encoding every element of
// every parameter leaves the image byte-identical (NFR-4).
func TestFixtureRoundTrip(t *testing.T) {
	d, bin, _ := loadFixture(t)
	img := image.New(bin)
	sum := sha256.Sum256(bin)
	if img.SHA256() != hex.EncodeToString(sum[:]) {
		t.Fatal("image SHA-256 differs from the file")
	}
	out := img.Bytes()
	reencode := func(addr int64, l codec.Layout) {
		raw, err := codec.Read(out, addr, l)
		if err != nil {
			t.Fatalf("read 0x%X: %v", addr, err)
		}
		if err := codec.Write(out, addr, l, raw); err != nil {
			t.Fatalf("write 0x%X: %v", addr, err)
		}
	}
	grid := func(g def.Grid) {
		for r := range g.Rows {
			for c := range g.Cols {
				reencode(g.CellAddr(r, c), g.Layout)
			}
		}
	}
	for _, p := range d.Params {
		switch p := p.(type) {
		case *def.Scalar:
			reencode(p.Addr, p.Layout)
		case *def.Flag:
			reencode(p.Addr, p.Layout)
		case *def.Table:
			grid(p.Data)
			for _, a := range []def.Axis{p.X, p.Y} {
				if a.Source == def.AxisEmbedded {
					grid(a.Grid)
				}
			}
		}
	}
	if !bytes.Equal(out, bin) {
		t.Error("re-encoding changed the image")
	}
	if image.New(out).SHA256() != img.SHA256() {
		t.Error("SHA-256 changed")
	}
}

// Opt-in real-file smoke test (ADR-0013): TUN3S_REAL_FIXTURES=/path holding
// *.xdf files. Never run in CI; the files are never committed.
func TestRealFixtures(t *testing.T) {
	dir := os.Getenv("TUN3S_REAL_FIXTURES")
	if dir == "" {
		t.Skip("set TUN3S_REAL_FIXTURES to a folder of real XDFs to run this")
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "*.xdf"))
	if len(paths) == 0 {
		t.Skipf("no .xdf files in %s", dir)
	}
	for _, p := range paths {
		d, err := Load(p)
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		ds := def.Check(d, 0)
		t.Logf("%s: %d scalars, %d flags, %d tables; %d errors, %d warnings; %d unknown items",
			filepath.Base(p), d.Count(def.KindScalar), d.Count(def.KindFlag), d.Count(def.KindTable),
			def.CountSeverity(ds, def.Error), def.CountSeverity(ds, def.Warning), len(d.Unknown))
	}
}

// TestExplainFixtures runs the offline explainer on the synthetic
// definition (SPEC M8): the custom-template entry is flagged, the normal
// parameters are not, and unit clues decide where names say nothing.
func TestExplainFixtures(t *testing.T) {
	d, _, _ := loadFixture(t)
	got := map[string]explain.Explanation{}
	for _, p := range d.Params {
		got[p.Base().Title] = explain.Explain(d, p)
	}
	if e := got["Custom map 1"]; !e.Custom || len(e.CustomReasons) < 2 {
		t.Errorf("Custom map 1 not flagged on name and address: %+v", e)
	}
	for title, e := range got {
		if title != "Custom map 1" && e.Custom {
			t.Errorf("%s flagged as custom: %v", title, e.CustomReasons)
		}
		if !e.Guess {
			t.Errorf("%s: not a guess, but the fixture has no descriptions", title)
		}
	}
	if e := got["u16 BE scaled"]; e.Family != explain.Boost {
		t.Errorf("u16 BE scaled (hPa) = %q, want boost from its unit", e.Family)
	}
	if e := got["u8 raw"]; e.Family != explain.Unknown || e.Article == "" {
		t.Errorf("u8 raw = %+v, want unknown with an article to read", e)
	}
}
