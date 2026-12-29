package searchhist

import (
	"path/filepath"

	"github.com/homeend/gigagit/internal/storemove"
)

// Adopt puts the phrases searched under the repository's former path behind
// this store's own. The next Record cuts a ring to its configured size.
// Returns how many came over.
func (fs *FileStore) Adopt(from string, _ storemove.Path) (int, error) {
	var old, cur rings
	found, err := storemove.Read(filepath.Join(from, "search.toml"), &old)
	if err != nil || !found {
		return 0, err
	}
	if _, err := storemove.Read(fs.path(), &cur); err != nil {
		return 0, err
	}
	if cur.Rings == nil {
		cur.Rings = map[string][]string{}
	}
	total := 0
	for scope, ring := range old.Rings {
		all, n := storemove.Union(cur.Rings[scope], ring, func(p string) string { return p })
		cur.Rings[scope] = all[:min(len(all), MaxSize)]
		total += n
	}
	if total > 0 {
		if err := fs.write(cur); err != nil {
			return 0, err
		}
	}
	return total, storemove.Drop(from, "search.toml")
}
