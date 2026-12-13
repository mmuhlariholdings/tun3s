package app

import (
	"errors"
	"time"
)

// Workspace errors.
var (
	ErrNoWorkspace  = errors.New("no workspace")
	ErrNoChanges    = errors.New("nothing to save: the ROM matches the last revision")
	ErrUnknownRev   = errors.New("unknown revision")
	ErrExists       = errors.New("already exists")
	ErrNotConfirmed = errors.New("export not confirmed")
	ErrInsideWS     = errors.New("won't export into the workspace")
	ErrNoDef        = errors.New("the workspace has no definition: run tun3s import xdf FILE")
	ErrNoROM        = errors.New("the workspace has no ROM: run tun3s import bin FILE")
)

// Revision is a saved version of the working ROM: a commit in the
// workspace's git repository (ADR-0006).
type Revision struct {
	ID      string // full commit hash
	Message string // first line
	Body    string // the rest of the message
	Time    time.Time
	Tags    []string
}

// Short is the abbreviated commit hash.
func (r Revision) Short() string {
	if len(r.ID) > 7 {
		return r.ID[:7]
	}
	return r.ID
}

// Repo stores revisions. infra/gitstore implements it with go-git. Paths
// are relative to the workspace directory, with forward slashes.
type Repo interface {
	// Commit stages the paths and commits them. It returns ErrNoChanges
	// when nothing differs from the last commit.
	Commit(message string, paths ...string) (Revision, error)
	// Log lists revisions, newest first; empty before the first commit.
	Log() ([]Revision, error)
	// Resolve finds a revision by hash or hash prefix, tag, HEAD or HEAD~n.
	Resolve(rev string) (Revision, error)
	// Read returns a file as it was in a revision.
	Read(rev, path string) ([]byte, error)
	// Tag names a revision.
	Tag(rev, name string) error
}

// Repos opens and creates workspace repositories.
type Repos struct {
	Init func(dir string) (Repo, error)
	Open func(dir string) (Repo, error)
}

// Files is the file system as workspaces need it. infra/fsx implements it:
// reads are read-only and writes are atomic (NFR-5).
type Files interface {
	ReadFile(path string) ([]byte, error)
	// WriteFile writes atomically; the file stays writable.
	WriteFile(path string, data []byte) error
	// Import copies src to dst atomically and makes dst read-only
	// (SPEC §9.1). It returns the SHA-256 of the bytes copied.
	Import(src, dst string) (sha string, err error)
	MkdirAll(dir string) error
	Exists(path string) bool
}

// Registry knows where workspaces are and which was used last
// (ADR-0011). infra/config implements it.
type Registry interface {
	// Root is the directory new workspaces go in by default.
	Root() string
	Workspaces() (map[string]string, error) // name → directory
	Register(name, dir string) error
	Last() (string, error) // "" when none
	SetLast(name string) error
}

// Codec encodes workspace.yaml; infra/config implements it with yaml.v3.
type Codec struct {
	Marshal   func(v any) ([]byte, error)
	Unmarshal func(data []byte, v any) error
}
