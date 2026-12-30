package domain

import (
	"context"
	"os"
	"strings"

	"github.com/homeend/gigagit/internal/repoid"
	"github.com/homeend/gigagit/internal/workspace"
)

// RepoIDsPath is the registry of where each repository was last seen; "" when
// no state dir is resolvable.
func RepoIDsPath() string { return stateBaseDir("repo-ids.toml") }

// RepoIdent is what gg knows about this repository's own ID (spec
// 2026-12-29-repo-relink). The zero value: nothing to say.
type RepoIdent struct {
	ID        string
	MovedFrom string // the main checkout gg knew it by, which is not it any more
	Taken     bool   // …because another repository sits there now
}

// EnsureRepoID gives the repository its ID and records where it is, so a
// later rename can be recognised. A repository recorded somewhere else is
// told apart by what is there now: itself (this one is a copy: a new ID),
// nothing (it was moved: reported until the user answers, the old record
// kept), another repository (moved, and the name reused). Best effort: a
// read-only git dir or no state dir is an empty answer, never an error.
func (s *Service) EnsureRepoID(ctx context.Context) RepoIdent {
	s.mu.Lock()
	known := s.ident
	s.mu.Unlock()
	if known.ID != "" {
		return known
	}
	main, common, ok := s.repoPlace(ctx)
	if !ok {
		return RepoIdent{}
	}
	got := ensureRepoID(RepoIDsPath(), main, common)
	if got.ID != "" && got.MovedFrom == "" { // settled: later calls cost nothing
		s.mu.Lock()
		s.ident = got
		s.mu.Unlock()
	}
	return got
}

// AcceptRepoPath records the repository where it is now: what was saved under
// its former path stays there, and is not offered again.
func (s *Service) AcceptRepoPath(ctx context.Context) error {
	main, common, ok := s.repoPlace(ctx)
	if !ok {
		return nil
	}
	id, err := repoid.Ensure(common)
	if err != nil {
		return err
	}
	return repoid.Put(RepoIDsPath(), repoid.Record{ID: id, Path: main, Common: common})
}

// repoPlace is the repository's main checkout and common git dir.
func (s *Service) repoPlace(ctx context.Context) (main, common string, ok bool) {
	common, err := s.GitCommonDir(ctx)
	if err != nil {
		return "", "", false
	}
	main, err = s.RepoMainPath(ctx)
	common = strings.TrimSpace(common)
	return main, common, err == nil && main != "" && common != ""
}

func ensureRepoID(registry, main, common string) RepoIdent {
	if registry == "" {
		return RepoIdent{}
	}
	id, err := repoid.Ensure(common)
	if err != nil {
		return RepoIdent{}
	}
	rs, err := repoid.Load(registry)
	here := repoid.Record{ID: id, Path: main, Common: common}
	was, ok := repoid.ByID(rs, id)
	switch {
	case err == nil && ok && was.Path == here.Path && was.Common == here.Common:
		return RepoIdent{ID: id}
	case err == nil && ok && !sameFolder(was.Path, main):
		switch at, there := repoIDAt(was.Path); {
		case there && at == id:
			if id, err = repoid.Renew(common); err != nil {
				return RepoIdent{}
			}
			here.ID = id
		default:
			return RepoIdent{ID: id, MovedFrom: was.Path, Taken: there}
		}
	}
	if repoid.Put(registry, here) != nil {
		return RepoIdent{}
	}
	return RepoIdent{ID: here.ID}
}

// repoIDAt is the ID of the repository at path ("" when it has none); there
// is false when no repository is there. No git call.
func repoIDAt(path string) (id string, there bool) {
	common, _ := workspace.CommonDirOf(path)
	if common == "" {
		return "", false
	}
	id, _ = repoid.Read(common)
	return id, true
}

// sameFolder reports two spellings of one folder: a symlink, or a name that
// differs only in case where the filesystem folds it.
func sameFolder(a, b string) bool {
	fa, err := os.Stat(a)
	if err != nil {
		return false
	}
	fb, err := os.Stat(b)
	return err == nil && os.SameFile(fa, fb)
}
