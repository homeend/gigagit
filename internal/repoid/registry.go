package repoid

import (
	"errors"
	"fmt"
	"os"
	"slices"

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
	// Former are the paths it was at before, the latest last: another gg that
	// still shows one of them finds the repository by it.
	Former []string `toml:"former,omitempty"`
}

const maxFormer = 8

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

// Put records r, replacing what was known of its ID; the path it was at
// becomes a former one.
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
			r.Former = former(rs[i], r)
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

// ByFormer is the record of the repository that was at main before.
func ByFormer(rs []Record, main string) (Record, bool) {
	for i := len(rs) - 1; i >= 0; i-- {
		if slices.ContainsFunc(rs[i].Former, func(p string) bool { return model.SamePath(p, main) }) {
			return rs[i], true
		}
	}
	return Record{}, false
}

// former is every path the repository now recorded as r was at before.
func former(was, r Record) []string {
	var out []string
	for _, p := range slices.Concat(was.Former, []string{was.Path}, r.Former) {
		if p == "" || model.SamePath(p, r.Path) {
			continue
		}
		out = slices.DeleteFunc(out, func(o string) bool { return model.SamePath(o, p) })
		out = append(out, p)
	}
	return out[max(0, len(out)-maxFormer):]
}
