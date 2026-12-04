package promptstate

// MdDiff is how the TUI's rendered markdown diff (M in a diff) was last
// left: machine-local UX memory, like the stacked-diff preference.
type MdDiff struct {
	Single bool `toml:"single,omitempty"` // one column (false = old and new side by side)
	// Plain switches the tint on changed rows off in two columns. Stored
	// inverted, because the tint is on unless the user took it away (the old
	// `marks` key, written when it was off by default, is no longer read).
	Plain   bool `toml:"no_marks,omitempty"`
	Partial bool `toml:"partial,omitempty"` // only the changed rows, with a few around each
	// Diagrams is the answer to "draw this file's diagrams?": "" asks each
	// time, DiagramsOn draws, DiagramsOff shows the source.
	Diagrams string `toml:"diagrams,omitempty"`
	// NoInstall stops the offer to install a missing diagram tool.
	NoInstall bool `toml:"no_install,omitempty"`
}

// The remembered answers of MdDiff.Diagrams.
const (
	DiagramsOn  = "on"
	DiagramsOff = "off"
)

// MdDiff returns the rendered markdown diff's remembered choices.
func (fs *FileStore) MdDiff() MdDiff { return fs.read().MdDiff }

// SetMdDiff persists them.
func (fs *FileStore) SetMdDiff(v MdDiff) error {
	r := fs.read() // read-merge: pick up any sibling writes first
	r.MdDiff = v
	return fs.write(r)
}
