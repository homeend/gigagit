package repoid

import (
	"path/filepath"
	"strings"

	"github.com/homeend/gigagit/internal/model"
)

// Move is one repository's change of folder. The common dirs are named apart
// because they need not lie in the checkout (a submodule's does not).
type Move struct {
	OldMain, NewMain     string
	OldCommon, NewCommon string
}

// Path is where p went: p itself moved, or a folder above it did. false = p
// has nothing to do with this move. It compares whole path segments, so a
// neighbour whose name only starts alike is left alone, and answers in the
// slash style p was written in.
func (m Move) Path(p string) (string, bool) {
	if _, inside := under(m.NewMain, m.OldMain, m.OldMain); inside {
		if _, there := under(p, m.NewMain, m.NewMain); there {
			return "", false // moved INTO its old folder: p is there already
		}
	}
	if to, ok := under(p, m.OldCommon, m.NewCommon); ok {
		return to, true
	}
	return under(p, m.OldMain, m.NewMain)
}

func under(p, from, to string) (string, bool) {
	if p == "" || from == "" || to == "" {
		return "", false
	}
	ps := strings.Split(filepath.ToSlash(filepath.Clean(p)), "/")
	n := len(strings.Split(filepath.ToSlash(filepath.Clean(from)), "/"))
	if len(ps) < n || !model.SamePath(strings.Join(ps[:n], "/"), from) {
		return "", false
	}
	out := filepath.Join(append([]string{to}, ps[n:]...)...)
	if strings.Contains(p, "/") && !strings.Contains(p, `\`) {
		out = filepath.ToSlash(out)
	}
	return out, true
}
