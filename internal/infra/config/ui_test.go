package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

func TestUI(t *testing.T) {
	r := Registry{P: Paths{Config: t.TempDir()}}
	if ui, err := r.UI(); err != nil || ui.Theme != "" || ui.Steps != nil {
		t.Fatalf("no config: %+v %v", ui, err)
	}
	if err := r.Register("car", "/tmp/car"); err != nil {
		t.Fatal(err)
	}
	if err := r.SaveUI(app.UI{Theme: "light", Heatmap: "viridis"}); err != nil {
		t.Fatal(err)
	}
	ws, _ := r.Workspaces()
	ui, err := r.UI()
	if err != nil || ui.Theme != "light" || ui.Heatmap != "viridis" || ws["car"] != "/tmp/car" {
		t.Fatalf("after SaveUI: %+v %v %v", ui, err, ws)
	}

	write := func(s string) {
		if err := os.WriteFile(filepath.Join(r.P.Config, "config.yaml"), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("steps:\n  hPa: 10\n  \"°\": 0.5\nkeymap:\n  table.overlay: w\n  palette: 1\n")
	ui, err = r.UI()
	if err != nil || ui.Steps["hPa"] != 10 || ui.Steps["°"] != 0.5 || ui.Keymap["table.overlay"] != "w" || ui.Keymap["palette"] != "1" {
		t.Fatalf("steps and keymap: %+v %v", ui, err)
	}
	for _, bad := range []string{"theme: [a]\n", "heatmap: {a: 1}\n", "steps: 3\n", "steps:\n  hPa: lots\n", "keymap: [w]\n", "theme: [\n"} {
		write(bad)
		if _, err := r.UI(); err == nil || !strings.Contains(err.Error(), "config.yaml") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}
