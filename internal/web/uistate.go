package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"

	"github.com/homeend/gigagit/internal/promptstate"
)

// The browser cannot remember its own layout: `gg web` binds a RANDOM loopback
// port, so every session is a different origin and localStorage starts empty.
// The layout therefore lives in gg's machine-local state file, read and written
// through these two endpoints.

// uiSections are the sidebar lists whose folded state is remembered. Wire
// values are resolved against this allowlist, like every other web input.
var uiSections = []string{"branches", "remotes", "worktrees", "tags", "stashes", "reflog", "bookmarks", "shelf", "previews", "prs"}

// uiSortLists are the lists whose display order is remembered — the ones the
// client offers a sort control for. Wire keys are resolved against this
// allowlist, and their values against allowedSortMode.
var uiSortLists = []string{"branches", "remotes", "worktrees", "tags", "files"}

// uiMaxPaneWidth bounds a stored pane width. The client clamps against the
// live window anyway; this only keeps a nonsense value out of the state file.
const uiMaxPaneWidth = 4000

type uiStateWire struct {
	// Saved reports whether a layout was ever stored. False means a first
	// run, and the client applies its own defaults (some sections folded)
	// instead of the zero values below.
	Saved         bool     `json:"saved"`
	Sections      []string `json:"sections"`
	SidebarHidden bool     `json:"sidebar_hidden"`
	FilesHidden   bool     `json:"files_hidden"`
	// SymCompare is the symmetric (two aligned lists) view of a link
	// comparison: on or off, the user's choice (symcompare.js).
	SymCompare bool `json:"sym_compare"`
	// StackedDiff is the stacked (all files, one scroll) diff view: on or off
	// (stackview.js).
	StackedDiff bool `json:"stacked_diff"`
	// StackedReviewFiles is the overview split's stacked file column (S):
	// on or off (viewer.js).
	StackedReviewFiles bool   `json:"stacked_review_files"`
	SidebarWidth       int    `json:"sidebar_width"`
	FilesWidth         int    `json:"files_width"`
	Graph              string `json:"graph"`
	// DiffView is the diff pane's view mode: "changed" (changed lines only,
	// the TUI's f) or "full" (the default).
	DiffView string `json:"diff_view"`
	// CommitTall is the commit message box's size: false = three lines (the
	// everyday size), true = the tall box the ⤢ control opens.
	CommitTall bool `json:"commit_tall"`
	// RepoGrouped is the switch-repo table's ctrl+g grouping by project.
	RepoGrouped bool `json:"repo_grouped"`
	// TextMode is the long-line display mode shared by the diff pane, the
	// history overlay and blame: "wrap" (the default), "scroll" or "cutoff".
	TextMode string `json:"text_mode"`
	// MdSingle / MdPlain / MdPartial are the rendered markdown diff's layout
	// (one column), tint-off and changed-rows-only choices (mddiff.js).
	MdSingle  bool `json:"md_single"`
	MdPlain   bool `json:"md_plain"`
	MdPartial bool `json:"md_partial"`
	// MdDiagrams is the answer to "draw this file's diagrams?" in that view:
	// "" (ask), "on" or "off".
	MdDiagrams string `json:"md_diagrams"`
	// Sorts is the per-list display order (list name -> sort mode). Always
	// emitted (never null) so the client can index it without a guard.
	Sorts map[string]string `json:"sorts"`
}

// webUIStore is the machine-local state file the layout shares with the
// prompt/notice records. nil when there is no state dir (no home) — the UI
// then simply never remembers, exactly as it behaves today.
func (s *Server) webUIStore() *promptstate.FileStore {
	path := s.reposStatePath()
	if path == "" {
		return nil
	}
	return promptstate.NewFileStore(filepath.Join(filepath.Dir(path), "prompts.toml"))
}

func (s *Server) handleUIStateGet(w http.ResponseWriter, r *http.Request) {
	store := s.webUIStore()
	if store == nil {
		writeJSON(w, uiStateWire{Sections: []string{}, Sorts: map[string]string{}, DiffView: "full", TextMode: "wrap"})
		return
	}
	st, saved := store.WebUIState()
	writeJSON(w, uiStateWire{
		Saved:              saved,
		Sections:           st.Sections,
		SidebarHidden:      st.SidebarHidden,
		FilesHidden:        st.FilesHidden,
		SymCompare:         st.SymCompare,
		StackedDiff:        st.StackedDiff,
		StackedReviewFiles: st.StackedReviewFiles,
		CommitTall:         st.CommitTall,
		RepoGrouped:        st.RepoGrouped,
		SidebarWidth:       st.SidebarWidth,
		FilesWidth:         st.FilesWidth,
		Graph:              st.Graph,
		Sorts:              allowedSorts(st.Sorts), // re-resolved: the file is editable by hand
		DiffView:           allowedDiffView(st.DiffView),
		TextMode:           allowedTextMode(st.TextMode),
		MdSingle:           st.MdSingle,
		MdPlain:            st.MdPlain,
		MdPartial:          st.MdPartial,
		MdDiagrams:         allowedDiagrams(st.MdDiagrams),
	})
}

func (s *Server) handleUIStateSet(w http.ResponseWriter, r *http.Request) {
	var in uiStateWire
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	store := s.webUIStore()
	if store == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("no state directory: layout cannot be remembered"))
		return
	}
	if err := store.SetWebUIState(promptstate.WebUI{
		Sections:           allowedSections(in.Sections),
		SidebarHidden:      in.SidebarHidden,
		FilesHidden:        in.FilesHidden,
		SymCompare:         in.SymCompare,
		StackedDiff:        in.StackedDiff,
		StackedReviewFiles: in.StackedReviewFiles,
		CommitTall:         in.CommitTall,
		RepoGrouped:        in.RepoGrouped,
		SidebarWidth:       clampPaneWidth(in.SidebarWidth),
		FilesWidth:         clampPaneWidth(in.FilesWidth),
		Graph:              allowedGraph(in.Graph),
		Sorts:              allowedSorts(in.Sorts),
		DiffView:           allowedDiffView(in.DiffView),
		TextMode:           allowedTextMode(in.TextMode),
		MdSingle:           in.MdSingle,
		MdPlain:            in.MdPlain,
		MdPartial:          in.MdPartial,
		MdDiagrams:         allowedDiagrams(in.MdDiagrams),
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.handleUIStateGet(w, r) // answer with what was actually stored
}

// allowedSections keeps only known section names, deduped and in the canonical
// order, so a stored layout can never carry junk (or grow unboundedly).
func allowedSections(in []string) []string {
	want := make(map[string]bool, len(in))
	for _, n := range in {
		want[n] = true
	}
	out := make([]string, 0, len(uiSections))
	for _, n := range uiSections {
		if want[n] {
			out = append(out, n)
		}
	}
	return out
}

// allowedSorts keeps only known lists paired with known modes, so a stored
// layout can never carry junk (or grow unboundedly). An explicit "default" IS
// stored: some lists don't START on git's order (branches opens newest-first),
// so "I chose the default here" and "I never chose" are different states.
func allowedSorts(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for _, name := range uiSortLists {
		mode, ok := in[name]
		if !ok {
			continue
		}
		out[name] = allowedSortMode(mode)
	}
	return out
}

func allowedGraph(mode string) string {
	if mode == "off" {
		return "off"
	}
	return "svg" // the default render mode; anything unrecognized falls back to it
}

// allowedDiffView resolves the wire value against the two view modes; anything
// unrecognized is the full file, the default.
func allowedDiffView(mode string) string {
	if mode == "changed" {
		return "changed"
	}
	return "full"
}

// allowedTextMode resolves the long-line display mode; anything unknown is
// the wrapping default the web always had.
func allowedTextMode(mode string) string {
	switch mode {
	case "scroll", "cutoff":
		return mode
	}
	return "wrap"
}

func clampPaneWidth(px int) int {
	if px < 0 {
		return 0 // 0 = never dragged; the client uses its default
	}
	if px > uiMaxPaneWidth {
		return uiMaxPaneWidth
	}
	return px
}

// allowedDiagrams resolves the stored diagrams answer; anything unknown is
// "ask".
func allowedDiagrams(v string) string {
	if v == promptstate.DiagramsOn || v == promptstate.DiagramsOff {
		return v
	}
	return ""
}
