package cli

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
)

// TestOpenRemembers records an opened session, with absolute paths, and
// hands the workbench a host that can list folders and open files.
func TestOpenRemembers(t *testing.T) {
	var rec []app.RecentSession
	var host bool
	opts := []Option{
		withSessionView(func(_ *cobra.Command, _ *app.Session) error { return nil }),
		WithDefinitionLoader(func(string) (*def.Definition, error) { return paramDef(), nil }),
		WithBinLoader(func(p string) ([]byte, error) {
			if p == "rom.bin" {
				return make([]byte, 8), nil
			}
			return nil, errors.New("no such file")
		}),
		WithFiles(func(string) ([]app.DirEntry, error) { host = true; return nil, nil }),
		WithRecent(func() ([]app.RecentSession, error) { return rec, nil }, func(r app.RecentSession) error {
			rec = app.AddRecent(rec, r)
			return nil
		}),
	}
	if code, _, errOut := runWith(t, opts, "open", "--xdf", "car.xdf", "--bin", "rom.bin"); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if len(rec) != 1 || !filepath.IsAbs(rec[0].Def) || filepath.Base(rec[0].ROM) != "rom.bin" || rec[0].Stock != "" {
		t.Fatalf("recent = %+v", rec)
	}
	cfg := &config{}
	for _, o := range opts {
		o(cfg)
	}
	h := cfg.host()
	if h.ReadDir == nil || h.Recent == nil || h.Loaders.Definition == nil || h.Dir == "" {
		t.Fatalf("host = %+v", h)
	}
	if _, err := h.ReadDir("."); err != nil || !host {
		t.Fatal("the host should list folders through WithFiles")
	}
}
