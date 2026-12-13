package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
)

func TestOpen(t *testing.T) {
	var got *app.Session
	view := withSessionView(func(_ *cobra.Command, s *app.Session) error { got = s; return nil })
	bins := map[string][]byte{"rom.bin": make([]byte, 8), "stock.bin": make([]byte, 8), "short.bin": make([]byte, 4)}
	opts := []Option{
		view,
		WithDefinitionLoader(func(string) (*def.Definition, error) { return paramDef(), nil }),
		WithBinLoader(func(p string) ([]byte, error) {
			if b, ok := bins[p]; ok {
				return b, nil
			}
			return nil, errors.New("open " + p + ": no such file")
		}),
	}
	if code, _, errOut := runWith(t, opts, "open", "--xdf", "fake.xdf", "--bin", "rom.bin", "--stock", "stock.bin"); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if got == nil || got.Stock == nil || got.BinPath != "rom.bin" {
		t.Fatalf("session = %+v", got)
	}
	got = nil
	if code, _, _ := runWith(t, opts, "open", "--xdf", "fake.xdf", "--bin", "rom.bin"); code != 0 || got == nil || got.Stock != nil {
		t.Errorf("without stock: %d %+v", code, got)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"open", "--bin", "rom.bin"}, "--xdf"},
		{[]string{"open", "--xdf", "fake.xdf"}, "--bin"},
		{[]string{"open", "--xdf", "fake.xdf", "--bin", "rom.bin", "--stock", "short.bin"}, "differ in size"},
		{[]string{"open", "--xdf", "fake.xdf", "--bin", "rom.bin", "--stock", "gone.bin"}, "no such file"},
	} {
		if code, _, errOut := runWith(t, opts, c.args...); code == 0 || !strings.Contains(errOut, c.want) {
			t.Errorf("%v: exit %d, stderr %q", c.args, code, errOut)
		}
	}
}
