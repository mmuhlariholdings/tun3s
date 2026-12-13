// Package config finds tun3s's directories (ADR-0011), keeps the registry
// of known workspaces in config.yaml and the last-used one in the state
// directory, and encodes YAML for app.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/infra/fsx"
)

// Paths are tun3s's directories.
type Paths struct {
	Config     string // config.yaml, profiles/
	State      string // state.yaml, tun3s.log
	Workspaces string // default root for new workspaces
}

// Resolve works out the directories from the environment: TUN3S_HOME
// overrides everything, then the XDG variables, then their defaults under
// home (on macOS too, ADR-0011).
func Resolve(getenv func(string) string, home string) Paths {
	if h := getenv("TUN3S_HOME"); h != "" {
		return Paths{Config: h, State: filepath.Join(h, "state"), Workspaces: filepath.Join(h, "workspaces")}
	}
	dir := func(env string, def ...string) string {
		if v := getenv(env); v != "" && filepath.IsAbs(v) {
			return filepath.Join(v, "tun3s")
		}
		return filepath.Join(append([]string{home}, append(def, "tun3s")...)...)
	}
	return Paths{
		Config:     dir("XDG_CONFIG_HOME", ".config"),
		State:      dir("XDG_STATE_HOME", ".local", "state"),
		Workspaces: filepath.Join(dir("XDG_DATA_HOME", ".local", "share"), "workspaces"),
	}
}

// Default resolves the directories for this process.
func Default() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil && os.Getenv("TUN3S_HOME") == "" {
		return Paths{}, fmt.Errorf("can't find the home directory (set TUN3S_HOME): %w", err)
	}
	return Resolve(os.Getenv, home), nil
}

// Codec encodes YAML.
var Codec = app.Codec{Marshal: yaml.Marshal, Unmarshal: yaml.Unmarshal}

// Registry implements app.Registry in config.yaml and state.yaml.
type Registry struct{ P Paths }

var _ app.Registry = Registry{}

// Root is where new workspaces go by default.
func (r Registry) Root() string { return r.P.Workspaces }

func (r Registry) configFile() string { return filepath.Join(r.P.Config, "config.yaml") }
func (r Registry) stateFile() string  { return filepath.Join(r.P.State, "state.yaml") }

// load reads a YAML file as a map, keeping keys tun3s doesn't use yet.
func load(path string) (map[string]any, error) {
	b, err := fsx.ReadFile(path, 1<<20)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	m := map[string]any{}
	if err := yaml.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

func save(path string, m map[string]any) error {
	b, err := yaml.Marshal(m)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return fsx.AtomicWrite(path, b, 0o644)
}

// Workspaces lists the registered workspaces: name → directory.
func (r Registry) Workspaces() (map[string]string, error) {
	m, err := load(r.configFile())
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	ws, _ := m["workspaces"].(map[string]any)
	for name, v := range ws {
		if dir, ok := v.(string); ok {
			out[name] = dir
		}
	}
	return out, nil
}

// Register records a workspace's directory under its name.
func (r Registry) Register(name, dir string) error {
	m, err := load(r.configFile())
	if err != nil {
		return err
	}
	ws, _ := m["workspaces"].(map[string]any)
	if ws == nil {
		ws = map[string]any{}
	}
	ws[name] = dir
	m["workspaces"] = ws
	return save(r.configFile(), m)
}

// Last is the last workspace used, or "".
func (r Registry) Last() (string, error) {
	m, err := load(r.stateFile())
	if err != nil {
		return "", err
	}
	s, _ := m["last_workspace"].(string)
	return s, nil
}

// SetLast records the last workspace used.
func (r Registry) SetLast(name string) error {
	m, err := load(r.stateFile())
	if err != nil {
		return err
	}
	m["last_workspace"] = name
	return save(r.stateFile(), m)
}

// Names returns the registered names, sorted.
func Names(ws map[string]string) []string {
	out := make([]string, 0, len(ws))
	for n := range ws {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// UI reads the workbench settings from config.yaml: theme, heatmap, steps
// and keymap. Missing keys are left empty; values of the wrong type are an
// error naming the key.
func (r Registry) UI() (app.UI, error) {
	m, err := load(r.configFile())
	if err != nil {
		return app.UI{}, err
	}
	var ui app.UI
	str := func(key string) (string, error) {
		v, ok := m[key]
		if !ok || v == nil {
			return "", nil
		}
		s, ok := v.(string)
		if !ok {
			return "", fmt.Errorf("%s: %s should be a word, not %v", r.configFile(), key, v)
		}
		return s, nil
	}
	if ui.Theme, err = str("theme"); err != nil {
		return app.UI{}, err
	}
	if ui.Heatmap, err = str("heatmap"); err != nil {
		return app.UI{}, err
	}
	if v, ok := m["steps"]; ok && v != nil {
		sm, ok := v.(map[string]any)
		if !ok {
			return app.UI{}, fmt.Errorf("%s: steps should map units to numbers", r.configFile())
		}
		ui.Steps = map[string]float64{}
		for unit, x := range sm {
			switch n := x.(type) {
			case int:
				ui.Steps[unit] = float64(n)
			case float64:
				ui.Steps[unit] = n
			default:
				return app.UI{}, fmt.Errorf("%s: steps: %s should be a number, not %v", r.configFile(), unit, x)
			}
		}
	}
	if v, ok := m["keymap"]; ok && v != nil {
		km, ok := v.(map[string]any)
		if !ok {
			return app.UI{}, fmt.Errorf("%s: keymap should map actions to keys", r.configFile())
		}
		ui.Keymap = map[string]string{}
		for action, x := range km {
			ui.Keymap[action] = fmt.Sprint(x)
		}
	}
	return ui, nil
}

// SaveUI stores the theme and heatmap chosen in the workbench, keeping every
// other key of config.yaml.
func (r Registry) SaveUI(ui app.UI) error {
	m, err := load(r.configFile())
	if err != nil {
		return err
	}
	m["theme"], m["heatmap"] = ui.Theme, ui.Heatmap
	return save(r.configFile(), m)
}
