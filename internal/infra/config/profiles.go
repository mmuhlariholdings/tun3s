package config

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
)

// starters are the log mapping profiles that ship with tun3s (FR-LOG-2).
//
//go:embed profiles/*.yaml
var starters embed.FS

type profileFile struct {
	Name       string              `yaml:"name"`
	Unverified bool                `yaml:"unverified"`
	Channels   map[string][]string `yaml:"channels"`
}

func parseProfile(b []byte, file string) (datalog.Profile, error) {
	var pf profileFile
	if err := yaml.Unmarshal(b, &pf); err != nil {
		return datalog.Profile{}, fmt.Errorf("profile %s: %w", file, err)
	}
	if pf.Name == "" {
		pf.Name = strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	}
	if len(pf.Channels) == 0 {
		return datalog.Profile{}, fmt.Errorf("profile %s: no channels", file)
	}
	return datalog.Profile{Name: pf.Name, Unverified: pf.Unverified, Channels: pf.Channels}, nil
}

// Profiles lists the starter profiles, then the user's from the profiles/
// folder of the config directory (ADR-0011). A user profile with a
// starter's name replaces it. The result is sorted by name, generic first.
func (r Registry) Profiles() ([]datalog.Profile, error) {
	byName := map[string]datalog.Profile{}
	entries, err := fs.Glob(starters, "profiles/*.yaml")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		b, err := starters.ReadFile(e)
		if err != nil {
			return nil, err
		}
		p, err := parseProfile(b, e)
		if err != nil {
			return nil, err
		}
		byName[p.Name] = p
	}
	user, err := filepath.Glob(filepath.Join(r.P.Config, "profiles", "*.yaml"))
	if err != nil {
		return nil, err
	}
	for _, path := range user {
		b, err := os.ReadFile(path) //nolint:gosec // the user's own profiles folder
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, err
		}
		p, err := parseProfile(b, path)
		if err != nil {
			return nil, err
		}
		byName[p.Name] = p
	}
	out := make([]datalog.Profile, 0, len(byName))
	for _, p := range byName {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].Name == "generic") != (out[j].Name == "generic") {
			return out[i].Name == "generic"
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}
