package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProfiles(t *testing.T) {
	dir := t.TempDir()
	r := Registry{P: Paths{Config: dir}}
	ps, err := r.Profiles()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range ps {
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "generic,ds1,mhd" {
		t.Fatalf("starters: %v", names)
	}
	if ps[0].Unverified || !ps[1].Unverified || !ps[2].Unverified || len(ps[2].Channels["rpm"]) == 0 {
		t.Errorf("starter flags: %+v", ps)
	}
	// A user profile replaces a starter of the same name, and adds new ones.
	if err := os.MkdirAll(filepath.Join(dir, "profiles"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "profiles", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("mine.yaml", "channels:\n  rpm: [Revs]\n")
	write("mhd.yaml", "name: mhd\nchannels:\n  rpm: [N]\n")
	ps, err = r.Profiles()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, p := range ps {
		got[p.Name] = p.Channels["rpm"]
	}
	if len(ps) != 4 || got["mine"][0] != "Revs" || got["mhd"][0] != "N" {
		t.Errorf("user profiles: %v", got)
	}
	write("bad.yaml", "name: bad\n")
	if _, err := r.Profiles(); err == nil || !strings.Contains(err.Error(), "no channels") {
		t.Errorf("a profile with no channels: %v", err)
	}
	write("bad.yaml", "channels: [\n")
	if _, err := r.Profiles(); err == nil {
		t.Error("broken YAML accepted")
	}
}
