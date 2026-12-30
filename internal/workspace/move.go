package workspace

import (
	"os"

	"github.com/homeend/gigagit/internal/model"
)

// MoveRepo points every workspace at a renamed repository's new folder, in
// the same position. A workspace that lists both paths keeps one member, at
// the first of the two positions.
func MoveRepo(path string, mv func(string) (string, bool)) error {
	if path == "" {
		return nil
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}
	if err := Check(path); err != nil {
		return err // Update would start a damaged registry afresh
	}
	_, err := Update(path, func(ws []Entry) []Entry {
		for i := range ws {
			ws[i] = ws[i].moved(mv)
		}
		return ws
	})
	return err
}

func (e Entry) moved(mv func(string) (string, bool)) Entry {
	touched := false
	seen := map[model.CheckoutKey]bool{}
	var repos []string
	for _, p := range e.Repos {
		if to, ok := mv(p); ok {
			p, touched = to, true
		}
		if k := model.KeyOf(p); !seen[k] {
			seen[k] = true
			repos = append(repos, p)
		}
	}
	if !touched {
		return e
	}
	e.Repos = repos
	if to, ok := mv(e.SettingsRepo); ok {
		e.SettingsRepo = to
	}
	return e
}
