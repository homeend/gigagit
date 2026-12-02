package promptstate

// MdDiff is how the TUI's rendered markdown diff (M in a diff) was last
// left: machine-local UX memory, like the stacked-diff preference.
type MdDiff struct {
	Single  bool `toml:"single,omitempty"`  // one column (false = old and new side by side)
	Marks   bool `toml:"marks,omitempty"`   // side by side: the changed rows are tinted
	Partial bool `toml:"partial,omitempty"` // only the changed rows, with a few around each
}

// MdDiff returns the rendered markdown diff's remembered choices.
func (fs *FileStore) MdDiff() MdDiff { return fs.read().MdDiff }

// SetMdDiff persists them.
func (fs *FileStore) SetMdDiff(v MdDiff) error {
	r := fs.read() // read-merge: pick up any sibling writes first
	r.MdDiff = v
	return fs.write(r)
}
