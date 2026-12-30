package shelf

import (
	"os"
	"path/filepath"

	"github.com/homeend/gigagit/internal/filelock"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/storemove"
)

// Adopt merges the shelf of the repository's former path into this one. The
// contents are copied before the index names them, and an entry's id carries
// its content's hash: the same id is the same content. Returns how many
// entries came over.
func (fs *FileStore) Adopt(from string, mv storemove.Path) (int, error) {
	var old, cur index
	found, err := storemove.Read(filepath.Join(from, "shelf.toml"), &old)
	if err != nil || !found {
		return 0, err
	}
	if _, err := storemove.Read(fs.indexPath(), &cur); err != nil {
		return 0, err
	}
	src := NewFileStore(from)
	files := []string{"shelf.toml"}
	for i, e := range old.Entries {
		for _, sha := range []string{e.SHA, e.PatchSHA} {
			if sha == "" {
				continue
			}
			data, err := filelock.ReadFile(src.blobPath(sha))
			if os.IsNotExist(err) {
				continue // lost before the move: the entry says so when it is opened
			}
			if err != nil {
				return 0, err
			}
			if _, err := fs.writeBlob(data); err != nil {
				return 0, err
			}
			files = append(files, filepath.Join("blobs", sha))
		}
		if to, ok := mv(e.Origin.Worktree); ok {
			old.Entries[i].Origin.Worktree = to
		}
	}
	var n, b int
	cur.Entries, n = storemove.Union(cur.Entries, old.Entries, func(e model.ShelfEntry) string { return e.ID })
	cur.Buckets, b = storemove.Union(cur.Buckets, old.Buckets, func(b model.ShelfBucket) string { return b.Name })
	if n+b > 0 {
		if err := fs.write(cur); err != nil {
			return 0, err
		}
	}
	err = storemove.Drop(from, files...)
	_ = os.Remove(filepath.Join(from, "blobs"))
	_ = os.Remove(from)
	return n, err
}
