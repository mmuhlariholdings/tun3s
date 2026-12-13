package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestResolve(t *testing.T) {
	p := Resolve(env(nil), "/home/u")
	if p.Config != "/home/u/.config/tun3s" || p.State != "/home/u/.local/state/tun3s" || p.Workspaces != "/home/u/.local/share/tun3s/workspaces" {
		t.Errorf("defaults: %+v", p)
	}
	p = Resolve(env(map[string]string{"XDG_CONFIG_HOME": "/c", "XDG_STATE_HOME": "/s", "XDG_DATA_HOME": "/d"}), "/home/u")
	if p.Config != "/c/tun3s" || p.State != "/s/tun3s" || p.Workspaces != "/d/tun3s/workspaces" {
		t.Errorf("xdg: %+v", p)
	}
	p = Resolve(env(map[string]string{"XDG_CONFIG_HOME": "relative"}), "/home/u")
	if p.Config != "/home/u/.config/tun3s" {
		t.Errorf("a relative XDG path is ignored: %+v", p)
	}
	p = Resolve(env(map[string]string{"TUN3S_HOME": "/t", "XDG_CONFIG_HOME": "/c"}), "/home/u")
	if p.Config != "/t" || p.State != "/t/state" || p.Workspaces != "/t/workspaces" {
		t.Errorf("TUN3S_HOME: %+v", p)
	}
	t.Setenv("TUN3S_HOME", "/t2")
	if p, err := Default(); err != nil || p.Config != "/t2" {
		t.Errorf("Default: %+v %v", p, err)
	}
}

func TestRegistry(t *testing.T) {
	dir := t.TempDir()
	r := Registry{P: Paths{Config: filepath.Join(dir, "c"), State: filepath.Join(dir, "s"), Workspaces: filepath.Join(dir, "w")}}
	if r.Root() != filepath.Join(dir, "w") {
		t.Error("Root")
	}
	if ws, err := r.Workspaces(); err != nil || len(ws) != 0 {
		t.Fatalf("empty: %v %v", ws, err)
	}
	if last, err := r.Last(); err != nil || last != "" {
		t.Fatalf("no last: %q %v", last, err)
	}
	// Keys tun3s doesn't use yet survive.
	if err := os.MkdirAll(r.P.Config, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.configFile(), []byte("theme: dark\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.Register("m140i", "/cars/m140i"); err != nil {
		t.Fatal(err)
	}
	if err := r.Register("golf", "/cars/golf"); err != nil {
		t.Fatal(err)
	}
	ws, err := r.Workspaces()
	if err != nil || ws["m140i"] != "/cars/m140i" || ws["golf"] != "/cars/golf" {
		t.Fatalf("registered: %v %v", ws, err)
	}
	if n := Names(ws); len(n) != 2 || n[0] != "golf" {
		t.Errorf("Names = %v", n)
	}
	if b, _ := os.ReadFile(r.configFile()); !strings.Contains(string(b), "theme: dark") {
		t.Errorf("config.yaml lost a key:\n%s", b)
	}
	if err := r.SetLast("golf"); err != nil {
		t.Fatal(err)
	}
	if last, err := r.Last(); err != nil || last != "golf" {
		t.Errorf("Last = %q %v", last, err)
	}
	if err := os.WriteFile(r.configFile(), []byte(": not yaml ["), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Workspaces(); err == nil {
		t.Error("bad YAML should fail")
	}
	if err := r.Register("x", "/x"); err == nil {
		t.Error("Register over bad YAML should fail")
	}
	var v struct{ A int }
	if b, err := Codec.Marshal(struct{ A int }{3}); err != nil || Codec.Unmarshal(b, &v) != nil || v.A != 3 {
		t.Error("Codec round trip")
	}
}
