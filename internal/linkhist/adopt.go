package linkhist

import (
	"path/filepath"

	"github.com/homeend/gigagit/internal/filelock"
	"github.com/homeend/gigagit/internal/storemove"
)

// Adopt puts the links copied under the repository's former path behind this
// store's own, up to Max, each text passed through link. Returns how many came over.
func (fs *FileStore) Adopt(from string, link func(string) string) (int, error) {
	src := NewFileStore(from)
	var old index
	found, err := storemove.Read(src.path(), &old)
	if err != nil || !found {
		return 0, err
	}
	for i := range old.Links {
		old.Links[i].Link = link(old.Links[i].Link)
	}
	fs.mu.Lock()
	defer fs.mu.Unlock()
	unlock, err := filelock.Acquire(fs.lockPath())
	if err != nil {
		return 0, err
	}
	defer unlock()
	cur, err := fs.read()
	if err != nil {
		return 0, err
	}
	all, _ := storemove.Union(cur, old.Links, func(e Entry) string { return e.Link })
	all = all[:min(len(all), Max)]
	n := max(len(all)-len(cur), 0)
	if n > 0 {
		if err := fs.write(all); err != nil {
			return 0, err
		}
	}
	return n, storemove.Drop(from, filepath.Base(src.path()))
}
