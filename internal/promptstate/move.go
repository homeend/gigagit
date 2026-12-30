package promptstate

import (
	"os"

	"github.com/homeend/gigagit/internal/storemove"
)

// MoveRepo carries a repository's answers to its new key after its folder was
// renamed: dismissed notices and approved commands are added to those there,
// a branch-filter slot already chosen there stands.
func (fs *FileStore) MoveRepo(oldKey, newKey string) error {
	if _, err := os.Stat(fs.path); os.IsNotExist(err) || oldKey == newKey {
		return nil
	}
	// A damaged file reads as empty: refuse here, where that would be written.
	if _, err := storemove.Read(fs.path, &records{}); err != nil {
		return err
	}
	r := fs.read()
	same := func(s string) string { return s }
	changed := false
	for _, m := range []map[string][]string{r.DismissedNotices, r.ApprovedTools} {
		if old, ok := m[oldKey]; ok {
			m[newKey], _ = storemove.Union(m[newKey], old, same)
			delete(m, oldKey)
			changed = true
		}
	}
	if old, ok := r.BranchFilter[oldKey]; ok {
		if _, chosen := r.BranchFilter[newKey]; !chosen {
			r.BranchFilter[newKey] = old
		}
		delete(r.BranchFilter, oldKey)
		changed = true
	}
	if !changed {
		return nil
	}
	return fs.write(r)
}
