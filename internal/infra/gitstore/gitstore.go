// Package gitstore keeps a workspace's revisions in a git repository with
// go-git, so no system git is needed (ADR-0006). It only commits, reads
// and tags: it never checks files out, so it never writes over the
// workspace's files, and it never talks to a remote (ADR-0003).
package gitstore

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

// Repo is a workspace repository.
type Repo struct {
	r   *git.Repository
	now func() time.Time
}

var _ app.Repo = (*Repo)(nil)

// Init creates a repository in dir.
func Init(dir string) (app.Repo, error) {
	r, err := git.PlainInit(dir, false)
	if err != nil {
		return nil, fmt.Errorf("git init %s: %w", dir, err)
	}
	return &Repo{r: r, now: time.Now}, nil
}

// Open opens the repository in dir.
func Open(dir string) (app.Repo, error) {
	r, err := git.PlainOpen(dir)
	if err != nil {
		return nil, fmt.Errorf("git open %s: %w", dir, err)
	}
	return &Repo{r: r, now: time.Now}, nil
}

// author is the user's git identity from their global git config, or a
// local placeholder; nothing leaves the machine.
func author(now time.Time) *object.Signature {
	sig := &object.Signature{Name: "tun3s", Email: "tun3s@localhost", When: now}
	if c, err := config.LoadConfig(config.GlobalScope); err == nil {
		if c.User.Name != "" {
			sig.Name = c.User.Name
		}
		if c.User.Email != "" {
			sig.Email = c.User.Email
		}
	}
	return sig
}

// Commit stages the paths and commits them.
func (g *Repo) Commit(message string, paths ...string) (app.Revision, error) {
	wt, err := g.r.Worktree()
	if err != nil {
		return app.Revision{}, err
	}
	for _, p := range paths {
		if _, err := wt.Add(p); err != nil {
			return app.Revision{}, fmt.Errorf("git add %s: %w", p, err)
		}
	}
	h, err := wt.Commit(message, &git.CommitOptions{Author: author(g.now())})
	if errors.Is(err, git.ErrEmptyCommit) {
		return app.Revision{}, app.ErrNoChanges
	}
	if err != nil {
		return app.Revision{}, fmt.Errorf("git commit: %w", err)
	}
	return g.revision(h)
}

func (g *Repo) tags() (map[plumbing.Hash][]string, error) {
	out := map[plumbing.Hash][]string{}
	it, err := g.r.Tags()
	if err != nil {
		return nil, err
	}
	err = it.ForEach(func(ref *plumbing.Reference) error {
		h := ref.Hash()
		if t, err := g.r.TagObject(h); err == nil { // annotated
			h = t.Target
		}
		out[h] = append(out[h], ref.Name().Short())
		return nil
	})
	for _, v := range out {
		sort.Strings(v)
	}
	return out, err
}

func toRevision(c *object.Commit, tags map[plumbing.Hash][]string) app.Revision {
	msg := strings.TrimRight(c.Message, "\n")
	first, body, _ := strings.Cut(msg, "\n")
	return app.Revision{
		ID:      c.Hash.String(),
		Message: first,
		Body:    strings.TrimLeft(body, "\n"),
		Time:    c.Author.When,
		Tags:    tags[c.Hash],
	}
}

func (g *Repo) revision(h plumbing.Hash) (app.Revision, error) {
	c, err := g.r.CommitObject(h)
	if err != nil {
		return app.Revision{}, err
	}
	tags, err := g.tags()
	if err != nil {
		return app.Revision{}, err
	}
	return toRevision(c, tags), nil
}

// Log lists revisions, newest first.
func (g *Repo) Log() ([]app.Revision, error) {
	head, err := g.r.Head()
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return nil, nil // no commits yet
	}
	if err != nil {
		return nil, err
	}
	tags, err := g.tags()
	if err != nil {
		return nil, err
	}
	it, err := g.r.Log(&git.LogOptions{From: head.Hash()})
	if err != nil {
		return nil, err
	}
	var out []app.Revision
	err = it.ForEach(func(c *object.Commit) error {
		out = append(out, toRevision(c, tags))
		return nil
	})
	return out, err
}

// Resolve finds a revision by hash prefix, tag, HEAD or HEAD~n.
func (g *Repo) Resolve(rev string) (app.Revision, error) {
	h, err := g.r.ResolveRevision(plumbing.Revision(rev))
	if err != nil {
		h, err = g.byPrefix(rev)
	}
	if err != nil {
		return app.Revision{}, fmt.Errorf("%w %q", app.ErrUnknownRev, rev)
	}
	return g.revision(*h)
}

// byPrefix finds a commit by an abbreviated hash of at least 4 digits.
func (g *Repo) byPrefix(prefix string) (*plumbing.Hash, error) {
	if len(prefix) < 4 || strings.Trim(strings.ToLower(prefix), "0123456789abcdef") != "" {
		return nil, plumbing.ErrObjectNotFound
	}
	revs, err := g.Log()
	if err != nil {
		return nil, err
	}
	var found *plumbing.Hash
	for _, r := range revs {
		if strings.HasPrefix(r.ID, strings.ToLower(prefix)) {
			if found != nil {
				return nil, fmt.Errorf("%q is ambiguous", prefix)
			}
			h := plumbing.NewHash(r.ID)
			found = &h
		}
	}
	if found == nil {
		return nil, plumbing.ErrObjectNotFound
	}
	return found, nil
}

// Read returns a file as it was in a revision.
func (g *Repo) Read(rev, path string) ([]byte, error) {
	r, err := g.Resolve(rev)
	if err != nil {
		return nil, err
	}
	c, err := g.r.CommitObject(plumbing.NewHash(r.ID))
	if err != nil {
		return nil, err
	}
	f, err := c.File(path)
	if err != nil {
		return nil, fmt.Errorf("%s in %s: %w", path, r.Short(), err)
	}
	rd, err := f.Reader()
	if err != nil {
		return nil, err
	}
	defer rd.Close()
	return io.ReadAll(rd)
}

// Tag names a revision with a lightweight tag.
func (g *Repo) Tag(rev, name string) error {
	r, err := g.Resolve(rev)
	if err != nil {
		return err
	}
	if _, err := g.r.CreateTag(name, plumbing.NewHash(r.ID), nil); err != nil {
		return fmt.Errorf("tag %s: %w", name, err)
	}
	return nil
}
