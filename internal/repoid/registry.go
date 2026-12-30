package repoid

import (
	"errors"
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"

	"github.com/homeend/gigagit/internal/filelock"
	"github.com/homeend/gigagit/internal/model"
)

// Format is the on-disk format this gg writes; a newer file is left alone.
const Format = 1

// ErrNewerFormat: a newer gg wrote the registry.
var ErrNewerFormat = errors.New("repoid: the registry was written by a newer gg")

var errCorrupt = errors.New("repoid: the registry is corrupt")

// Record is where gg last saw the repository with this ID. It stays when the
// folder is gone: that is what the registry is for.
type Record struct {
	ID     string `toml:"id"`
	Path   string `toml:"path"`   // the main checkout
	Common string `toml:"common"` // the common git dir
}

type file struct {
	Format int      `toml:"format"`
	Repos  []Record `toml:"repo"`
}

// Load reads the registry at path; a missing file is an empty one.
func Load(path string) ([]Record, error) {
	data, err := filelock.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f file
	if err := toml.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errCorrupt, path, err)
	}
	if f.Format > Format {
		return nil, ErrNewerFormat
	}
	return f.Repos, nil
}

// Put records r, replacing what was known of its ID.
func Put(path string, r Record) error {
	unlock, err := filelock.Acquire(path + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	rs, err := Load(path)
	if errors.Is(err, errCorrupt) { // a hand edit's typo must not stop recording for good
		err = filelock.Rename(path, path+".corrupt")
	}
	if err != nil {
		return err
	}
	found := false
	for i := range rs {
		if rs[i].ID == r.ID {
			rs[i], found = r, true
		}
	}
	if !found {
		rs = append(rs, r)
	}
	data, err := toml.Marshal(file{Format: Format, Repos: rs})
	if err != nil {
		return err
	}
	return writeFile(path, data)
}

// ByID is the record of id.
func ByID(rs []Record, id string) (Record, bool) {
	for _, r := range rs {
		if r.ID == id {
			return r, true
		}
	}
	return Record{}, false
}

// ByPath is the record of the main checkout at main. A path can have carried
// several repositories over time: the last one recorded there counts.
func ByPath(rs []Record, main string) (Record, bool) {
	for i := len(rs) - 1; i >= 0; i-- {
		if model.SamePath(rs[i].Path, main) {
			return rs[i], true
		}
	}
	return Record{}, false
}
