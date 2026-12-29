package agenthist

import (
	"os"
)

// MoveRepo files the sessions of a renamed repository under its new path and
// name. tied reports an agent whose conversations open in their own folder
// only: theirs stays, so the row still says that folder is gone. Returns how
// many conversations moved.
func (s *FileStore) MoveRepo(mv func(string) (string, bool), newName string, tied func(agent string) bool) (int, error) {
	if _, err := os.Stat(s.path()); os.IsNotExist(err) {
		return 0, nil
	}
	n := 0
	err := s.update(func(d *doc) (bool, error) {
		changed := false
		move := func(p *Place, agent string) bool {
			to, ok := mv(p.RepoPath)
			if !ok {
				return false
			}
			p.RepoPath, p.RepoName = to, newName
			if wt, ok := mv(p.Worktree); ok && !tied(agent) {
				p.Worktree = wt
			}
			changed = true
			return true
		}
		for i := range d.Launches {
			move(&d.Launches[i].Place, d.Launches[i].Agent)
		}
		for i := range d.Conversations {
			if move(&d.Conversations[i].Place, d.Conversations[i].Agent) {
				n++
			}
		}
		return changed, nil
	})
	return n, err
}
