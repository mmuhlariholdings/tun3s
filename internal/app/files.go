package app

import (
	"fmt"
	"path/filepath"
	"slices"
)

// DirEntry is one entry of a directory listing, for the file picker.
type DirEntry struct {
	Name string
	Dir  bool
	Size int64
}

// SwitchDefinition reads the ROM with another definition. The image, its
// unsaved edits, their undo history, the stock ROM and locks are kept: edits
// are bytes, so they don't depend on the definition. On error nothing changes.
func (s *Session) SwitchDefinition(l Loaders, path string) error {
	if l.Definition == nil {
		return fmt.Errorf("definition loading: %w", ErrNotAvailable)
	}
	d, err := l.Definition(path)
	if err != nil {
		return err
	}
	s.Def, s.DefPath = d, path
	s.inverters = nil // keyed by parameter, built from the old definition's scaling
	return nil
}

// RecentSession is a set of files, or a workspace, opened recently. The
// start screen and the file picker list them.
type RecentSession struct {
	Workspace string `yaml:"workspace,omitempty"`
	Def       string `yaml:"def,omitempty"`
	ROM       string `yaml:"rom,omitempty"`
	Stock     string `yaml:"stock,omitempty"`
}

// MaxRecent is how many recent sessions are kept.
const MaxRecent = 10

// Label names the session in a list: the workspace, or the files.
func (r RecentSession) Label() string {
	if r.Workspace != "" {
		return r.Workspace
	}
	s := filepath.Base(r.ROM)
	if r.ROM == "" {
		s = "no ROM"
	}
	if r.Stock != "" {
		s += " vs " + filepath.Base(r.Stock)
	}
	return s + " · " + filepath.Base(r.Def)
}

// AddRecent puts r first, drops an earlier copy of it and keeps MaxRecent.
func AddRecent(list []RecentSession, r RecentSession) []RecentSession {
	out := []RecentSession{r}
	for _, o := range list {
		if o != r {
			out = append(out, o)
		}
	}
	return slices.Clip(out[:min(len(out), MaxRecent)])
}
