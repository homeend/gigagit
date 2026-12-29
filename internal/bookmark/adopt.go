package bookmark

import (
	"path/filepath"

	"github.com/homeend/gigagit/internal/storemove"
)

// Adopt merges the store of the repository's former path into this one: a
// bookmark of a place this store has too stays out, the others keep their id
// and point at the moved worktree. Returns how many came over.
func (fs *FileStore) Adopt(from string, mv storemove.Path) (int, error) {
	var old, cur index
	found, err := storemove.Read(filepath.Join(from, "bookmarks.toml"), &old)
	if err != nil || !found {
		return 0, err
	}
	if _, err := storemove.Read(fs.path(), &cur); err != nil {
		return 0, err
	}
	have := map[string]bool{}
	for _, b := range cur.Bookmarks {
		have[b.ID], have[AddressID(b)] = true, true
	}
	n := 0
	for _, b := range old.Bookmarks {
		if to, ok := mv(b.Worktree); ok {
			b.Worktree = to
		}
		if !have[b.ID] && !have[AddressID(b)] {
			cur.Bookmarks = append(cur.Bookmarks, b)
			n++
		}
	}
	if n > 0 {
		if err := fs.write(cur); err != nil {
			return 0, err
		}
	}
	return n, storemove.Drop(from, "bookmarks.toml")
}
