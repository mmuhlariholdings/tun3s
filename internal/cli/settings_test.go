package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

func TestSettingsWarnings(t *testing.T) {
	var errOut bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetErr(&errOut)

	cfg := &config{}
	if st := cfg.settings(cmd); st.UI.Theme != "" || errOut.Len() != 0 {
		t.Errorf("no loader: %+v %q", st, errOut.String())
	}
	saved := false
	WithUI(func() (app.UI, error) { return app.UI{Theme: "neon", Heatmap: "viridis"}, nil },
		func(app.UI) error { saved = true; return nil })(cfg)
	st := cfg.settings(cmd)
	if st.UI.Heatmap != "viridis" || st.SaveUI == nil || !strings.Contains(errOut.String(), `warning: config.yaml: theme "neon"`) {
		t.Errorf("bad theme: %+v %q", st.UI, errOut.String())
	}
	_ = st.SaveUI(app.UI{})
	if !saved {
		t.Error("SaveUI not passed on")
	}
	errOut.Reset()
	cfg.loadUI = func() (app.UI, error) { return app.UI{}, errors.New("config.yaml: broken") }
	if st := cfg.settings(cmd); st.UI.Heatmap != "" || !strings.Contains(errOut.String(), "using the default settings") {
		t.Errorf("load error: %+v %q", st.UI, errOut.String())
	}
}
