package promptstate

// WebUI is the browser frontend's remembered layout. It lives here, in the
// machine-local state file, rather than in the browser: `gg web` binds a
// RANDOM loopback port, so every session is a different origin and anything
// kept in localStorage is unreachable the next time gg starts.
//
// It is deliberately global (not per repo): which sections you keep folded and
// how wide you drag the sidebar is a habit, not a property of a repository.
type WebUI struct {
	// Sections are the sidebar sections folded shut (by list name).
	Sections []string `toml:"sections"`
	// SidebarHidden is the whole-sidebar toggle (the b key).
	SidebarHidden bool `toml:"sidebar_hidden"`
	// FilesHidden is the file-list minimize control (the » button on the
	// list's back bar): the list folds to a strip so the diff gets the room.
	FilesHidden bool `toml:"files_hidden,omitempty"`
	// SymCompare is gg web's symmetric view of a link comparison (two aligned
	// file lists around one diff): the user's on/off choice.
	SymCompare bool `toml:"sym_compare,omitempty"`
	// StackedDiff is gg web's stacked diff view: every file of the open change
	// set in one scroll (header + diff per file) instead of one file at a time.
	StackedDiff bool `toml:"stacked_diff,omitempty"`
	// StackedReviewFiles is gg web's overview split with the stacked file
	// column (S): every file in one scroll instead of one at a time. The
	// TUI keeps its own (tui_stacked_review_files).
	StackedReviewFiles bool `toml:"stacked_review_files,omitempty"`
	// CommitTall is gg web's commit message box size: the ⤢ control swaps the
	// everyday three lines for a tall box, and the choice is remembered here
	// (a random port makes browser storage useless).
	CommitTall bool `toml:"commit_tall,omitempty"`
	// RepoGrouped is gg web's switch-repo table grouped by project (ctrl+g),
	// independent of the TUI switcher's own tui_repo_grouped.
	RepoGrouped bool `toml:"repo_grouped,omitempty"`
	// SidebarWidth / FilesWidth are the dragged pane widths in CSS pixels;
	// 0 means "never dragged, use the default".
	SidebarWidth int `toml:"sidebar_width"`
	FilesWidth   int `toml:"files_width"`
	// Graph is the commit-graph render mode ("svg" or "off").
	Graph string `toml:"graph"`
	// Sorts is each list's display order (list name -> sort mode), the web
	// twin of the TUI's per-panel `o` cycle. Lists left in their default
	// order are absent rather than stored as "default".
	Sorts map[string]string `toml:"sorts,omitempty"`
	// DiffView is the diff pane's view mode — the TUI's f toggle: "changed"
	// shows changed lines only (folded context), "" / "full" the whole file.
	DiffView string `toml:"diff_view,omitempty"`
	// TextMode is how the diff pane, the history overlay and blame show lines
	// wider than their pane — the TUI's ctrl+w: "wrap" (the default), "scroll"
	// (horizontal scrollbar) or "cutoff" (one line, trailing …).
	TextMode string `toml:"text_mode,omitempty"`
	// MdSingle / MdPlain / MdPartial are the rendered markdown diff's choices
	// in gg web (M in a diff): one column instead of two, NO tint on changed
	// rows (it is on by default), changed rows only. The TUI keeps its own (md_diff).
	MdSingle  bool `toml:"md_single,omitempty"`
	MdPlain   bool `toml:"md_no_marks,omitempty"`
	MdPartial bool `toml:"md_partial,omitempty"`
	// MdDiagrams is gg web's answer to "draw this file's diagrams?" in that
	// view: "" asks each time, DiagramsOn draws, DiagramsOff shows the source.
	MdDiagrams string `toml:"md_diagrams,omitempty"`
}

// WebUIState returns the stored layout and whether anything was ever stored.
// The flag matters: a saved EMPTY section list ("I unfolded them all") must
// not be mistaken for a first run, which starts some sections folded.
func (fs *FileStore) WebUIState() (WebUI, bool) {
	r := fs.read()
	if r.WebUI == nil {
		return WebUI{}, false
	}
	w := *r.WebUI
	if w.Sections == nil {
		w.Sections = []string{}
	}
	return w, true
}

// SetWebUIState replaces the stored layout (read-merge, then atomic rewrite,
// like every other record here).
func (fs *FileStore) SetWebUIState(w WebUI) error {
	if w.Sections == nil {
		w.Sections = []string{}
	}
	r := fs.read()
	r.WebUI = &w
	return fs.write(r)
}
