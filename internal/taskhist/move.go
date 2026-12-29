package taskhist

import (
	"os"
)

// MoveRepo files the tasks that ran in a renamed repository's worktrees under
// the new path and name. Returns how many moved.
func (fs *FileStore) MoveRepo(mv func(string) (string, bool), oldName, newName string) (int, error) {
	if _, err := os.Stat(fs.path()); os.IsNotExist(err) {
		return 0, nil
	}
	n := 0
	err := fs.locked(func() error {
		rs, err := fs.read()
		if err != nil {
			return err
		}
		for i := range rs {
			to, ok := mv(rs[i].Worktree)
			if !ok {
				continue
			}
			rs[i].Worktree = to
			if rs[i].Repo == oldName {
				rs[i].Repo = newName
			}
			n++
		}
		if n == 0 {
			return nil
		}
		return fs.write(rs)
	})
	return n, err
}
