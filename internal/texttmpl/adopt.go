package texttmpl

import (
	"path/filepath"

	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/storemove"
)

// Adopt adds what the repository's former path had and this store lacks, by
// id. Returns how many came over.
func (fs *FileStore) Adopt(from string, _ storemove.Path) (int, error) {
	var old, cur index
	found, err := storemove.Read(filepath.Join(from, "texttemplates.toml"), &old)
	if err != nil || !found {
		return 0, err
	}
	if _, err := storemove.Read(fs.path(), &cur); err != nil {
		return 0, err
	}
	var n int
	cur.Templates, n = storemove.Union(cur.Templates, old.Templates, func(v model.TextTemplate) string { return v.ID })
	if n > 0 {
		if err := fs.write(cur); err != nil {
			return 0, err
		}
	}
	return n, storemove.Drop(from, "texttemplates.toml")
}
