package promptstate

// How the agent sessions window (alt+r) groups: by day, or by repository.
// Machine-global UX memory, like RepoGrouped.

// SessionLogByRepo reports whether the window opens grouped by repository.
func (fs *FileStore) SessionLogByRepo() bool { return fs.read().SessionLogByRepo }

// SetSessionLogByRepo persists it.
func (fs *FileStore) SetSessionLogByRepo(on bool) error {
	r := fs.read() // read-merge: pick up any sibling writes first
	r.SessionLogByRepo = on
	return fs.write(r)
}
