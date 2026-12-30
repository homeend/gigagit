package domain

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"slices"

	"github.com/homeend/gigagit/internal/repoid"
	"github.com/homeend/gigagit/internal/workspace"
)

// RelinkCandidate is a repository that may be the one gg misses.
type RelinkCandidate struct {
	Main, Common string
	Certain      bool // it carries the ID recorded for the old path
	ParentGone   bool // so is the old path's parent: its drive may only be unmounted
}

// RelinkSearch is what FindMovedRepo found.
type RelinkSearch struct {
	NoID       bool // the old path was never recorded: there is nothing to look for
	Candidates []RelinkCandidate
	Truncated  bool // the parent folder holds more than relinkFolderMax
}

// relinkFolderMax bounds the folders looked into beside the old path.
const relinkFolderMax = 2000

// FindMovedRepo looks for the repository gg knew at oldMain: in the folders
// beside it and in the repositories gg knows (reposState as in
// RelinkRequest). It reads one or two small files per folder, runs no git and
// changes nothing.
func FindMovedRepo(ctx context.Context, reposState, oldMain string) (RelinkSearch, error) {
	id := recordedID(oldMain)
	if id == "" {
		return RelinkSearch{NoID: true}, nil
	}
	var out RelinkSearch
	parent := filepath.Dir(oldMain)
	parentGone := !pathExists(parent)
	var look []string
	if dir, err := os.Open(parent); err == nil {
		es, _ := dir.ReadDir(relinkFolderMax + 1)
		dir.Close()
		out.Truncated = len(es) > relinkFolderMax
		for _, e := range es[:min(len(es), relinkFolderMax)] {
			if e.IsDir() || e.Type()&os.ModeSymlink != 0 {
				look = append(look, filepath.Join(parent, e.Name()))
			}
		}
	}
	look = append(look, knownRepos(reposState)...)
	var seen []string
	for _, p := range look {
		if err := ctx.Err(); err != nil {
			return RelinkSearch{}, err
		}
		common, linked := workspace.CommonDirOf(p)
		if common == "" || linked { // a linked worktree carries its repository's ID
			continue
		}
		if got, _ := repoid.Read(common); got != id {
			continue
		}
		if slices.ContainsFunc(seen, func(s string) bool { return sameFolder(s, common) }) {
			continue
		}
		seen = append(seen, common)
		out.Candidates = append(out.Candidates, RelinkCandidate{Main: p, Common: common, Certain: true, ParentGone: parentGone})
	}
	slices.SortFunc(out.Candidates, func(a, b RelinkCandidate) int { return cmp.Compare(a.Main, b.Main) })
	return out, nil
}

// CheckRelinkTarget is the repository at the folder chosen for oldMain by
// hand: its main checkout, and whether gg can tell it is the same one.
func CheckRelinkTarget(ctx context.Context, oldMain, chosen string) (RelinkCandidate, error) {
	main, common, ok := Open(chosen).repoPlace(ctx)
	if !ok {
		if err := ctx.Err(); err != nil {
			return RelinkCandidate{}, err
		}
		return RelinkCandidate{}, ErrRelinkNotRepo
	}
	id, want := "", recordedID(oldMain)
	if want != "" {
		id, _ = repoid.Read(common)
	}
	return RelinkCandidate{Main: main, Common: common, Certain: want != "" && id == want, ParentGone: !pathExists(filepath.Dir(oldMain))}, nil
}

// recordedID is the ID gg recorded for the repository at main, "" = none.
func recordedID(main string) string {
	rs, err := repoid.Load(RepoIDsPath())
	if err != nil {
		return ""
	}
	r, ok := repoid.ByPath(rs, main)
	if !ok { // another gg has reconnected it already
		r, _ = repoid.ByFormer(rs, main)
	}
	return r.ID
}
