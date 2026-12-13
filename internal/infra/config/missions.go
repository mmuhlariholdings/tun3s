package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"

	"github.com/mmuhlariholdings/tun3s/internal/core/mission"
	"github.com/mmuhlariholdings/tun3s/internal/infra/fsx"
)

// LoadMissions reads every *.yaml in dir of fsys, in file-name order, and
// checks that each mission can be played. Unknown keys are errors, so a
// typo in a community mission is caught rather than ignored.
func LoadMissions(fsys fs.FS, dir string) ([]mission.Mission, error) {
	names, err := fs.Glob(fsys, path.Join(dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var out []mission.Mission
	for _, n := range names {
		b, err := fs.ReadFile(fsys, n)
		if err != nil {
			return nil, err
		}
		var m mission.Mission
		dec := yaml.NewDecoder(bytes.NewReader(b))
		dec.KnownFields(true)
		if err := dec.Decode(&m); err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		if err := m.Validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		out = append(out, m)
	}
	return out, nil
}

// UserMissions reads the player's own missions from missions/ in the config
// directory; none is not an error.
func (r Registry) UserMissions() ([]mission.Mission, error) {
	dir := filepath.Join(r.P.Config, "missions")
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return LoadMissions(os.DirFS(dir), ".")
}

func (r Registry) progressFile() string { return filepath.Join(r.P.Config, "progress.yaml") }

// Progress reads the missions done, best times and streak.
func (r Registry) Progress() (mission.Progress, error) {
	var p mission.Progress
	b, err := fsx.ReadFile(r.progressFile(), 1<<20)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err := yaml.Unmarshal(b, &p); err != nil {
		return p, fmt.Errorf("%s: %w", r.progressFile(), err)
	}
	return p, nil
}

// SaveProgress writes the progress to progress.yaml in the config directory.
func (r Registry) SaveProgress(p mission.Progress) error {
	b, err := yaml.Marshal(p)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(r.P.Config, 0o755); err != nil {
		return err
	}
	return fsx.AtomicWrite(r.progressFile(), b, 0o644)
}

// TrainingCar copies the named files of the embedded training car into
// training/ in the state directory, where the usual loaders can open them,
// and returns their paths in the same order. A file is rewritten only when
// it differs, so the copy always matches this build of tun3s.
func (r Registry) TrainingCar(fsys fs.FS, names ...string) ([]string, error) {
	dir := filepath.Join(r.P.State, "training")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var out []string
	for _, n := range names {
		b, err := fs.ReadFile(fsys, n)
		if err != nil {
			return nil, err
		}
		p := filepath.Join(dir, path.Base(n))
		if old, err := fsx.ReadFile(p, int64(len(b))+1); err != nil || !bytes.Equal(old, b) {
			if err := fsx.AtomicWrite(p, b, 0o644); err != nil {
				return nil, err
			}
		}
		out = append(out, p)
	}
	return out, nil
}
