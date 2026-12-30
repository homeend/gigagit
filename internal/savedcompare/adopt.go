package savedcompare

import (
	"os"
	"path/filepath"

	"github.com/homeend/gigagit/internal/filelock"
	"github.com/homeend/gigagit/internal/storemove"
)

// Adopt merges the store of the repository's former path into this one,
// rewriting links that name the repository by its checkout path. An entry is
// here already when its id or its pair is. Returns how many came over.
func (fs *FileStore) Adopt(from string, mv storemove.Path) (int, error) {
	if err := adoptLegacy(from, fs.root); err != nil {
		return 0, err
	}
	src := NewFileStore(from)
	var old index
	found, err := storemove.Read(src.path(), &old)
	if err != nil || !found {
		_ = os.Remove(from)
		return 0, err
	}
	n := 0
	err = fs.mutate(func(es []Entry) ([]Entry, error) {
		have := map[string]bool{}
		pair := func(e Entry) string { return e.Left.String() + "\x00" + rightText(e) }
		for _, e := range es {
			have[e.ID], have[pair(e)] = true, true
		}
		for _, e := range old.Entries {
			e.Left = e.Left.Moved(mv)
			if e.Right != nil {
				r := e.Right.Moved(mv)
				e.Right = &r
			}
			if !have[e.ID] && !have[pair(e)] {
				es = append(es, e)
				n++
			}
		}
		return es, nil
	})
	if err != nil {
		return 0, err
	}
	return n, storemove.Drop(from, filepath.Base(src.path()))
}

// adoptLegacy moves an unconverted previews.toml along; the migration
// converts it where it lands. With one there already, the old one is folded
// in once that is converted: an error keeps it until then.
func adoptLegacy(from, to string) error {
	data, err := filelock.ReadFile(filepath.Join(from, LegacyFile))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(to, LegacyFile), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		os.Remove(f.Name())
		return werr
	}
	return os.Remove(filepath.Join(from, LegacyFile))
}
