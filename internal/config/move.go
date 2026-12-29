package config

import (
	"os"
	"path/filepath"

	"github.com/homeend/gigagit/internal/filelock"
)

// MovePrivateConfig carries a repository's machine-private config to its new
// main checkout. left names the old file when it stayed: the new path has a
// config of its own, which stands, or (shared) another repository uses the
// same folder name — then the new path gets a copy. moved reports that the
// new path has the old one's content now.
func MovePrivateConfig(oldMain, newMain string, shared bool) (moved bool, left string, err error) {
	from, to := PrivateRepoPath(oldMain), PrivateRepoPath(newMain)
	if from == "" || to == "" || from == to {
		return false, "", nil
	}
	data, err := filelock.ReadFile(from)
	if os.IsNotExist(err) {
		return false, "", nil
	}
	if err != nil {
		return false, from, err
	}
	if _, err := os.Stat(to); err == nil {
		return false, from, nil
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return false, from, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(to), "config-*.tmp")
	if err != nil {
		return false, from, err
	}
	_, werr := tmp.Write(data)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = filelock.Rename(tmp.Name(), to)
	}
	if werr != nil {
		os.Remove(tmp.Name())
		return false, from, werr
	}
	if shared {
		return true, from, nil
	}
	if err := os.Remove(from); err != nil {
		return true, from, err
	}
	_ = os.Remove(filepath.Dir(from)) // refuses a folder that holds something else
	return true, "", nil
}
