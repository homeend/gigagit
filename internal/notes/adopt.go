package notes

import (
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/storemove"
)

// Adopt merges the store of the repository's former path into this one, part
// by part, without the entry cap: a move drops no note. A moved worktree's
// part is filed under its new path. A note both stores hold stays as it is
// here. A part that cannot be read, or that a newer gg wrote, is left where
// it is and reported; the others still move. Returns how many came over.
func (fs *FileStore) Adopt(from string, mv storemove.Path) (int, error) {
	if _, err := os.Stat(from); os.IsNotExist(err) {
		return 0, nil
	}
	src := NewFileStore(from)
	var errs []error
	if _, err := src.ConvertLegacy(); err != nil { // last used by a gg from before the split
		errs = append(errs, err)
	}
	parts, err := src.Parts()
	if err != nil {
		return 0, errors.Join(append(errs, err)...)
	}
	total := 0
	for _, p := range parts {
		n, err := fs.adoptPart(src, p, mv)
		total += n
		if err != nil {
			errs = append(errs, err)
		}
	}
	_ = os.Remove(filepath.Join(from, "worktrees"))
	_ = os.Remove(from) // both refuse a folder that still holds something
	return total, errors.Join(errs...)
}

func (fs *FileStore) adoptPart(src *FileStore, p Part, mv storemove.Path) (int, error) {
	idx, err := src.file(p).readIndex()
	if err != nil {
		return 0, err
	}
	if idx.Format > Format {
		return 0, ErrNewerFormat
	}
	dst := p
	for i := range idx.Notes {
		n := &idx.Notes[i]
		if to, ok := mv(n.Address.Worktree); ok {
			n.Address.Worktree = to
			if p.IsWorktree() {
				dst = WorktreePart(to)
			}
		}
		n.Link = model.MoveLinkText(n.Link, mv)
	}
	came := 0
	if _, err := fs.file(dst).mutateCap(func(cur []model.Note) ([]model.Note, error) {
		cur, came = storemove.Union(cur, idx.Notes, func(n model.Note) string { return n.ID })
		return cur, nil
	}, false); err != nil {
		return 0, err
	}
	if len(idx.Resolved) > 0 {
		if err := fs.file(dst).mutateResolved(func(_ []model.Note, rs []model.ThreadResolution) ([]model.ThreadResolution, error) {
			rs, _ = storemove.Union(slices.Clone(rs), idx.Resolved, func(r model.ThreadResolution) string { return r.Root })
			return rs, nil
		}); err != nil {
			return came, err
		}
	}
	return came, os.Remove(p.file(src.root))
}
