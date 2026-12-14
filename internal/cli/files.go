package cli

import (
	"os"
	"path/filepath"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/mission"
	"github.com/mmuhlariholdings/tun3s/internal/tui/workbench"
)

// WithFiles lets the workbench list folders, for its file picker (M7).
func WithFiles(readDir func(dir string) ([]app.DirEntry, error)) Option {
	return func(c *config) { c.readDir = readDir }
}

// WithRecent remembers recently opened sessions (state.yaml).
func WithRecent(get func() ([]app.RecentSession, error), add func(app.RecentSession) error) Option {
	return func(c *config) { c.recent, c.addRecent = get, add }
}

// Training is the training car and its missions (M8); main wires them from
// infra.
type Training struct {
	Car          func() (def, rom, log string, err error) // the car's files, on disk
	Missions     func() ([]mission.Mission, error)
	Progress     func() (mission.Progress, error)
	SaveProgress func(mission.Progress) error
}

// WithTraining offers the missions on the training car.
func WithTraining(t Training) Option { return func(c *config) { c.training = t } }

func (c *config) loadTraining() (*workbench.Training, error) {
	def, rom, log, err := c.training.Car()
	if err != nil {
		return nil, err
	}
	ms, err := c.training.Missions()
	if err != nil {
		return nil, err
	}
	return &workbench.Training{
		Def: def, ROM: rom, Log: log, Missions: ms,
		Progress: c.training.Progress, SaveProgress: c.training.SaveProgress,
	}, nil
}

// host is what the workbench needs to open files from disk.
func (c *config) host() *workbench.Host {
	h := &workbench.Host{
		Loaders:   c.loaders,
		ReadDir:   c.readDir,
		Recent:    c.recent,
		AddRecent: c.addRecent,
		Save:      c.save,
	}
	if c.loadLog != nil {
		h.LoadLog = c.loadLog
	}
	if c.training.Car != nil && c.training.Missions != nil {
		h.Training = c.loadTraining
	}
	if c.env.Files != nil {
		env := c.wsEnv()
		h.Env = &env
	}
	h.Dir, _ = os.Getwd()
	h.Home, _ = os.UserHomeDir()
	return h
}

// remember records a session as recent; failing to is not worth an error.
func (c *config) remember(r app.RecentSession) {
	if c.addRecent == nil {
		return
	}
	for _, p := range []*string{&r.Def, &r.ROM, &r.Stock} {
		if *p != "" {
			if abs, err := filepath.Abs(*p); err == nil {
				*p = abs
			}
		}
	}
	_ = c.addRecent(r)
}
