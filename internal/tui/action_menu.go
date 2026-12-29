package tui

import (
	"path"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/homeend/gigagit/internal/i18n"
)

// actionRow is one runnable action in the . menu: its stable id, the key that
// runs it, and the footer-style label. Copy rows instead carry copyText (the
// value placed on the clipboard, resolved at menu-build time) and a run handler
// invoked directly rather than by replaying key.
type actionRow struct {
	id       string
	key      string
	label    string
	copyText string
	run      func(Model) (tea.Model, tea.Cmd)
}

// availableActions returns the currently-available CONTEXT actions as menu
// rows: row-scoped first, then window-scoped, registry order within each group.
// Global (whole-app) actions are excluded — they live in the footer tail and
// have their own hotkeys. Navigation (id == "") is skipped. The dynamic copy
// rows (contextCopyRows) lead the row group.
func availableActions(m Model) []actionRow {
	// The Branch versions popup's version rows carry their own menu: its keys.
	if p, ok := m.topLayer().(*versionsPopup); ok {
		return p.actionRows()
	}
	// Inside a navigable content window the panel bindings don't apply (and the
	// still-true commit-files [l] binding would, if listed, replay l and close
	// the very window the menu was opened from). Offer only that window's copy
	// actions.
	if m.inContentWindow() {
		// The stash-list side owns the selection even under an open file tree,
		// so its "." menu is always the same four rows: Copy stash ref +
		// Apply / Pop / Drop. A history/blame/diff surface on top out-ranks it
		// (a single file is in view then), and the tree side keeps the
		// file-context menu below.
		// …and not while a PREVIEW owns the right column: a preview opened from
		// a stash file tree leaves the tree unfocused, which would otherwise
		// route the menu to Apply/Pop/Drop and never reach the preview's own
		// line rows.
		onStashList := m.stashView != nil && m.focus == panelCommits &&
			!m.filesTreeFocused && m.diffLayer() == nil && m.filesPreview == nil
		switch m.topLayer().(type) {
		case *historyView, *blameView:
			onStashList = false
		}
		if onStashList {
			var rows []actionRow
			if e, ok := m.stashView.current(); ok {
				ref := e.Ref
				rows = append(rows, m.copyRow("copy-stash-ref", i18n.T("Copy stash ref"), i18n.T("Copied stash ref %s", ref), ref))
				rows = append(rows, m.stashLinkRow(ref))
			}
			return append(rows, m.stashActionRows()...)
		}
		// A commit's note row (a review, a range review, notes) is not a
		// file: its menu is its own Open + Delete and nothing else.
		if rows, ok := m.noteRowMenu(); ok {
			return rows
		}
		rows := m.contextCopyRows()
		if r, ok := m.contextLinkRow(); ok {
			rows = insertCopyLinkRow(rows, r)
		}
		if r, ok := m.contextFileLinkRow(); ok {
			rows = insertAfterID(rows, "copy-link", r)
		}
		if r, ok := m.backgroundRow(); ok {
			rows = append(rows, r)
		}
		rows = append(rows, m.fileNoteRows()...)
		rows = append(rows, m.overviewRows()...)
		// A history/blame surface on top is a single file at a rev, not the files
		// view underneath it. It owns the "Open in external editor" action
		// (surfaceExternalRow); the files-view view/open rows and — below — the
		// whole Commits action set must NOT leak onto it (they act on the hidden
		// files view: cherry-pick / revert / reset / graph pan in a blame menu).
		// The bookmark/shelf/compare rows below ARE surface-aware (focusedBookmark
		// dispatches on the top layer), so they correctly target the history/blame
		// file and stay.
		onStackFile := false
		switch m.topLayer().(type) {
		case *historyView, *blameView:
			onStackFile = true
		}
		// The front content surface, in the same precedence contextCopyRows uses:
		// history/blame layer > diff view (a Model field, so topLayer() is nil for
		// it) > files view. The files-view view/open rows and the commit-panel
		// parity block target the files view, so they may ONLY appear when the
		// files view is genuinely front — never when a diff/history/blame sits over
		// it (opening a diff or h/b from the files view leaves it live underneath).
		_, onSplit := m.topLayer().(*splitView) // a review split: its panes are the front, not the tree under it
		frontIsFilesView := !onStackFile && !onSplit && m.diffLayer() == nil
		if onStackFile {
			if r, ok := m.surfaceExternalRow(); ok {
				rows = append(rows, r)
			}
		} else if frontIsFilesView {
			if r, ok := m.saveComparisonRow(); ok {
				rows = append(rows, r)
			}
			if r, ok := m.viewFileRow(); ok {
				rows = append(rows, r)
			}
			if r, ok := m.commitsTouchingFileRow(); ok {
				rows = append(rows, r)
			}
			if r, ok := m.openExternalRow(); ok {
				rows = append(rows, r)
			}
			if r, ok := m.reviewViewCopyLinkRow(); ok {
				rows = append(rows, r)
			}
			if r, ok := m.reviewOverviewExportRow(); ok {
				rows = append(rows, r)
			}
			if r, ok := m.reviewFileCopyLinkRow(); ok {
				rows = append(rows, r)
			}
			if r, ok := m.deleteReviewRow(); ok {
				rows = append(rows, r)
			}
		}
		if r, ok := m.exportFilePatchRow(); ok {
			rows = append(rows, r)
		}
		if r, ok := m.diffCursorStyleRow(); ok {
			rows = append(rows, r)
		}
		if r, ok := m.diffEditRow(); ok {
			rows = append(rows, r)
		}
		if r, ok := m.diffHunkRow(); ok {
			rows = append(rows, r)
		}
		rows = append(rows, m.stackMenuRows()...)
		rows = append(rows, m.diffAlignRows()...)
		if r, ok := m.diffPartialRow(); ok {
			rows = append(rows, r)
		}
		if r, ok := m.mdDiffRow(); ok {
			rows = append(rows, r)
		}
		rows = append(rows, m.noteMenuRows()...)
		rows = append(rows, m.noteCopyLinkRows()...)
		rows = append(rows, m.noteLinkRows()...)
		rows = append(rows, m.noteCollapseRows()...)
		if m.openPRNumber() > 0 {
			rows = append(rows, actionRow{id: "pr-hub-diff", key: "i", label: i18n.T("Pull request details…"), run: func(m Model) (tea.Model, tea.Cmd) {
				return m.openPRHubFromDiff()
			}})
			if r, ok := m.openPRLinkRow(); ok {
				rows = append(rows, r)
			}
			n := m.openPRNumber()
			rows = append(rows,
				actionRow{id: "pr-send", label: i18n.T("Send to GitHub…"), run: func(m Model) (tea.Model, tea.Cmd) { return m.openSendPanel(n) }},
				actionRow{id: "pr-verdict", label: i18n.T("Verdict…"), run: func(m Model) (tea.Model, tea.Cmd) { return m.openVerdict(n) }})
		}
		if r, ok := m.noteListMenuRow(); ok {
			rows = append(rows, r)
		}
		if r, ok := m.noteRemoveAllRow(); ok {
			rows = append(rows, r)
		}
		if r, ok := m.shelfAddRow(); ok {
			rows = append(rows, r)
		}
		if r, ok := m.bookmarkAddRow(); ok {
			rows = append(rows, r)
		}
		if r, ok := m.compareAgainstBookmarkRow(); ok {
			rows = append(rows, r)
		}
		if r, ok := m.compareAgainstShelfRow(); ok {
			rows = append(rows, r)
		}
		if r, ok := m.compareAgainstWorkingDirRow(); ok {
			rows = append(rows, r)
		}
		if r, ok := m.copyToWorkingDirRow(); ok {
			rows = append(rows, r)
		}
		// The commit-list side of a commit files view IS the Commits panel
		// selection (m.focus stays panelCommits), so offer the full commit/graph
		// actions there for parity with the panel. These all carry run handlers,
		// so they execute even though the files view owns the keyboard. The tree
		// side and a stash file tree (no commit id) stay copy-only. Only when the
		// files view is front (frontIsFilesView) — a diff/history/blame surface on
		// top is a single file, not the commit side.
		if frontIsFilesView && m.filesView != nil && !m.filesTreeFocused && m.filesHash != "" && m.stashView == nil {
			rows = m.appendCommitContextRows(rows)
		}
		return rows
	}
	// The Files panel's Review row is not a file: its menu is the review's
	// own Open · Copy gg link · Delete, never the panel's file actions.
	if rows, ok := m.workingReviewRowMenu(); ok {
		return rows
	}
	if rows, ok := m.missingRepoMenu(); ok {
		return rows
	}
	if rows, ok := m.branchMarksMenu(); ok {
		return rows
	}
	var row, window []actionRow
	for _, b := range contextBindings() {
		if b.id == "" || !b.when(m) {
			continue
		}
		// The menu shows clean labels, never the footer's [x]-hint style (no
		// key runs a row directly — letters type into the filter). A binding
		// without a menu label is footer-only: its menu presence is covered by
		// a dedicated direct-run row (see actionMenuLabel).
		lbl, ok := actionMenuLabel(b.id)
		if !ok {
			continue
		}
		switch b.scope {
		case scopeRow:
			row = append(row, actionRow{id: b.id, key: b.key, label: lbl})
		case scopeWindow:
			window = append(window, actionRow{id: b.id, key: b.key, label: lbl})
		}
	}
	out := append(m.contextCopyRows(), row...)
	if r, ok := m.contextLinkRow(); ok {
		out = insertCopyLinkRow(out, r)
	}
	if r, ok := m.contextFileLinkRow(); ok {
		out = insertAfterID(out, "copy-link", r)
	}
	out = append(out, m.comparisonLinkRows()...)
	out = append(out, m.sessionMenuRows()...)
	out = append(out, m.detachedRowActions()...)
	if name, ok := m.markableBranch(); len(m.branchMarks) == 1 && m.focus == panelBranches && !(ok && m.branchMarked(name)) {
		out = append(out, m.unmarkBranchesRow()) // the one mark is on another row
	}
	out = append(out, m.branchSessionRows()...)
	out = append(out, m.previewSymmetricSideRows()...)
	out = append(out, window...)
	if r, ok := m.fileEditRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.stagedOpenExternalRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.stageAllRow(); ok {
		// Right after "Stage file" when that row is present (Files panel);
		// otherwise (Staged panel) it lands here, right above "Unstage all".
		out = insertAfterID(out, "stage", r)
	}
	if r, ok := m.unstageAllRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.fileIgnoreRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.fileIgnoreExtRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.workingReviewRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.shelfAddRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.browseRemoteBranchesRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.remotePruneRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.remoteCreateWorktreeRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.remoteMergeRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.remoteRebaseRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.remoteResetRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.remoteDeleteRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.remoteCheckoutAsRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.remoteSwitchAsRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.remoteRecycleRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.bookmarkAddRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.reflogBookmarkRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.reflogShelfRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.reflogResetRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.reflogCheckoutRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.compareAgainstBookmarkRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.compareAgainstShelfRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.compareAgainstWorkingDirRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.copyToWorkingDirRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.backgroundPullRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.renameBranchRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.branchMergeRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.branchRebaseRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.branchReviewRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.showBranchReviewRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.previewReviewRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.previewShowReviewRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.branchReviewCopyLinkRow(); ok {
		out = append(out, r)
	}
	out = append(out, m.branchOverviewRows()...)
	out = append(out, m.previewReviewRowMenu()...)
	if r, ok := m.deleteReviewRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.branchVersionsRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.showInWorktreesRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.recycleWorktreeRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.pushBranchRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.forcePushRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.moveWorktreeRow(); ok {
		out = append(out, r)
	}
	return m.appendCommitContextRows(out)
}

// appendCommitContextRows appends the commit/tag/graph context actions (reword
// through the graph window controls) to out. Every row it appends carries a
// direct run handler — none is key-replayed — so this set is safe to offer even
// while a window owns the keyboard (e.g. the commit-list side of the files
// view), where replayed panel keys would be swallowed. Each helper self-gates on
// focus, so non-applicable rows simply drop out.
func (m Model) appendCommitContextRows(out []actionRow) []actionRow {
	if r, ok := m.commitViewMessageRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitEditMessageRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.rewordRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitBookmarkRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitShelfRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitExportPatchRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.focusedCommitReviewRow(); ok {
		out = append(out, r)
	}
	out = append(out, m.commitBranchRows()...)
	if r, ok := m.commitMoveUpRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitMoveDownRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitDropRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitCreateBranchRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitCreateWorktreeRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitCreateTagRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitCompareWorktreeRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitCompareStagedRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitCompareToggleRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitCompareClearRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitCompareSelectionRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.previewCompareMarkedRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.previewMarksClearRow(); ok {
		out = append(out, r)
	}
	out = append(out, m.commitSavePairRows()...)
	if r, ok := m.markedRangeReviewRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitSquashRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitDropSelectionRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitCherryPickRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitRevertRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitFastForwardRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitResetRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitSoloRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitSoloCommitRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitGotoTipRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitToggleRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitShowAllRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitClearFilterRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.commitViewModeRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.tagShowFilesRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.tagCheckoutRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.tagMergeRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.tagRebaseRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.tagPushRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.tagRefreshRemoteRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.tagAnnotateRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.tagSoloRow(); ok {
		out = append(out, r)
	}
	out = append(out, m.graphWindowRows()...)
	if r, ok := m.tagDeleteRow(); ok {
		out = append(out, r)
	}
	if r, ok := m.tagDeleteRemoteRow(); ok {
		out = append(out, r)
	}
	return out
}

// actionMenuLabel returns the . -menu label for a footer-registry binding id.
// The footer keeps its [x]-hint labels; the menu shows these instead, since no
// key hint is true there (rows run by enter only). Ids absent here are
// footer-only — their menu presence is a dedicated direct-run row instead
// ("commit-message" → commitViewMessageRow/commitEditMessageRow,
// "graph-window" → graphWindowRows). TestActionMenuLabelCoverage keeps this
// switch and the registry in sync.
func actionMenuLabel(id string) (string, bool) {
	switch id {
	case "switch":
		return i18n.T("Switch to branch"), true
	case "detached-goto-worktree":
		return i18n.T("Go to worktree"), true
	case "branch":
		return i18n.T("New branch…"), true
	case "worktree":
		return i18n.T("New worktree…"), true
	case "delete-branch":
		return i18n.T("Delete branch…"), true
	case "mark":
		return i18n.T("Mark branch"), true
	case "unmark":
		return i18n.T("Unmark branch"), true
	case "preview-mark":
		return i18n.T("Mark preview for compare"), true
	case "preview-unmark":
		return i18n.T("Unmark preview"), true
	case "pair":
		return i18n.T("Merge, rebase, compare with the marked branch…"), true
	case "go-to-worktree":
		return i18n.T("Go to its worktree"), true
	case "switch-worktree":
		return i18n.T("Switch to worktree"), true
	case "delete-worktree":
		return i18n.T("Delete worktree…"), true
	case "rename-worktree":
		return i18n.T("Rename or move worktree…"), true
	case "preview-open":
		return i18n.T("Open merge preview"), true
	case "preview-add":
		return i18n.T("New merge preview…"), true
	case "preview-rename":
		return i18n.T("Rename preview…"), true
	case "preview-delete":
		return i18n.T("Remove preview…"), true
	case "preview-swap":
		return i18n.T("Save reversed preview"), true
	case "pr-open":
		return i18n.T("Open pull request diff"), true
	case "pr-hub":
		return i18n.T("Pull request details…"), true
	case "pr-copy":
		return i18n.T("Copy pull request URL"), true
	case "pr-link":
		return i18n.T("Copy pull request link"), true
	case "pr-search":
		return i18n.T("Search pull requests…"), true
	case "pr-forget":
		return i18n.T("Forget pull request"), true
	case "checkout-remote":
		return i18n.T("Check out remote branch"), true
	case "switch-remote":
		return i18n.T("Switch to remote branch"), true
	case "find-current":
		return i18n.T("Go to current (checked-out) row"), true
	case "fetch":
		return i18n.T("Fetch remotes"), true
	case "tag-goto":
		return i18n.T("Go to commit"), true
	case "file-diff":
		return i18n.T("Show diff"), true
	case "resolve-file":
		return i18n.T("Resolve conflicts…"), true
	case "stage":
		return i18n.T("Stage file"), true
	case "stage-hunks":
		return i18n.T("Stage hunks…"), true
	case "unstage":
		return i18n.T("Unstage file"), true
	case "unstage-hunks":
		return i18n.T("Unstage hunks…"), true
	case "stash":
		return i18n.T("Stash changes…"), true
	case "mark-file":
		return i18n.T("Mark file"), true
	case "discard":
		return i18n.T("Discard changes…"), true
	case "discard-all":
		return i18n.T("Discard all changes…"), true
	case "commit-files":
		return i18n.T("Show commit files"), true
	case "commit-filter":
		return i18n.T("Filter commits…"), true
	case "maximize":
		return i18n.T("Maximize panel"), true
	case "fullscreen":
		return i18n.T("Fullscreen panel"), true
	}
	return "", false
}

// insertAfterID returns rows with r placed immediately after the row with the
// given id, or appended when that row is absent.
func insertAfterID(rows []actionRow, id string, r actionRow) []actionRow {
	for i := range rows {
		if rows[i].id == id {
			return slices.Insert(rows, i+1, r)
		}
	}
	return append(rows, r)
}

// insertCopyLinkRow places the . menu's "Copy link" row beside the other
// copy rows, wherever they are: right after "Copy file path" (Files/Staged/
// history/blame/diff/files-view), else right after "Copy commit title"
// (Commits — keeps the id/title pair together, link last), else right after
// "Copy commit id" (Branches/Remotes/Tags/a commit's files view, none of
// which carry a commit-title row), else appended (nothing to anchor on, e.g.
// Worktrees/Reflog have no copy-link row to begin with, so this never fires
// for them).
func insertCopyLinkRow(rows []actionRow, r actionRow) []actionRow {
	for _, id := range []string{"copy-file-path", "copy-commit-title", "copy-commit-id"} {
		if rowHasID(rows, id) {
			return insertAfterID(rows, id, r)
		}
	}
	return append(rows, r)
}

func rowHasID(rows []actionRow, id string) bool {
	_, ok := rowByID(rows, id)
	return ok
}

// rowByID returns the row with the given id. It is how a KEY runs the very row
// the . menu offers (the contextLinkRow pattern): the key and the menu can then
// never copy different text, and a test can read the payload off row.copyText.
func rowByID(rows []actionRow, id string) (actionRow, bool) {
	for _, row := range rows {
		if row.id == id {
			return row, true
		}
	}
	return actionRow{}, false
}

// inContentWindow reports whether a navigable content window owns the keyboard
// (file tree, stash list, diff, history, blame), so the . menu should offer
// only that window's copy actions. Transient stack editors (interactive-rebase
// editor, hunk picker) are NOT content windows.
func (m Model) inContentWindow() bool {
	switch m.topLayer().(type) {
	case *historyView, *blameView, *fileViewer, *splitView: // a split stands with or without a files view under it
		return true
	}
	if m.diffLayer() != nil || m.filesView != nil {
		return true
	}
	if m.stashView != nil && m.focus == panelCommits {
		return true
	}
	return false
}

// contextCopyRows returns the clipboard copy actions for whatever is in view,
// with the copied text captured now (the selection is frozen while the menu is
// open). A navigable content window takes precedence over the panel selection,
// mirroring the dispatch/render chain. Empty when nothing is copyable.
func (m Model) contextCopyRows() []actionRow {
	// Precedence mirrors the dispatch/render chain: the stack surface out-ranks
	// the diff view (open a diff, then h/b, and both are live with the stack
	// surface on top), which out-ranks the file tree.
	switch s := m.topLayer().(type) {
	case *fileViewer:
		return m.docCopyRows(s.openFile)
	case *splitView:
		// The focused pane is a viewer in half the screen: the same rows.
		if _, d, _, _, ok := m.splitFocus(); ok {
			return m.docCopyRows(d)
		}
		return nil
	case *historyView:
		if s.sel >= 0 && s.sel < len(s.commits) {
			fc := s.commits[s.sel]
			return m.fileCopyRows(fc.Path, fc.Hash)
		}
		return m.fileCopyRows(s.ctx.path, s.ctx.rev)
	case *blameView:
		// The LINE rows lead; the file's path/name/commit rows stay behind them
		// (and keep copy-file-path as insertCopyLinkRow's anchor).
		return append(m.blameCopyLineRows(s), m.fileCopyRows(s.ctx.path, s.ctx.rev)...)
	}
	if v := m.diffLayer(); v != nil {
		// The LINE rows lead (spec §4.7): what the user is looking at is a
		// line, and the file's path/name/commit rows stay right behind them —
		// which also keeps copy-file-path as insertCopyLinkRow's anchor.
		return append(m.diffCopyLineRows(), m.fileCopyRows(v.title, v.rev)...) // title = path; rev = commit ("" = working tree)
	}
	if p := m.filesPreview; p != nil && !m.filesTreeFocused {
		// A FOCUSED preview owns the right column, so the . menu is about the
		// line under its cursor. The tree's own path/name/commit rows stay
		// reachable underneath (and keep copy-file-path as the anchor
		// insertCopyLinkRow looks for).
		return append(m.previewCopyLineRows(), m.fileCopyRows(p.path, m.filesHash)...)
	}
	if v := m.filesView; v != nil {
		var rows []actionRow
		if m.filesTreeFocused {
			if vis := v.visible(); v.sel >= 0 && v.sel < len(vis) && vis[v.sel].path != "" {
				rows = append(rows, m.fileCopyPathName(vis[v.sel].path)...)
			}
		}
		if m.filesHash != "" { // a commit's files (a stash file tree has no commit id)
			rows = append(rows, m.copyRow("copy-commit-id", i18n.T("Copy commit id"), i18n.T("Copied commit id %s", shortHash(m.filesHash)), m.filesHash))
		}
		return rows
	}
	switch {
	case m.focus == panelReflog:
		if bi, ok := m.backingIndex(panelReflog); ok {
			e := m.reflog[bi]
			return []actionRow{
				m.copyRow("copy-reflog-sha", i18n.T("Copy SHA"), i18n.T("Copied SHA %s", shortHash(e.Hash)), e.Hash),
			}
		}
	case m.focus == panelCommits:
		if bi, ok := m.backingIndex(panelCommits); ok {
			c := m.commits[bi]
			return []actionRow{
				m.copyRow("copy-commit-id", i18n.T("Copy commit id"), i18n.T("Copied commit id %s", shortHash(c.Hash)), c.Hash),
				m.copyRow("copy-commit-title", i18n.T("Copy commit title"), i18n.T("Copied commit title"), c.Subject),
			}
		}
	case m.isFilesPanel(m.focus):
		if bi, ok := m.backingIndex(m.focus); ok {
			return m.fileCopyPathName(m.status.Files[bi].Path)
		}
	case m.focus == panelBranches:
		if bi, ok := m.backingIndex(panelBranches); ok {
			b := m.branches[bi]
			rows := []actionRow{
				m.copyRow("copy-branch-name", i18n.T("Copy branch name"), i18n.T("Copied branch name %s", b.Name), b.Name),
				m.copyRow("copy-commit-id", i18n.T("Copy commit id"), i18n.T("Copied commit id %s", shortHash(b.Hash)), b.Hash),
				m.copyShaRow(b.Name, b.Hash),
			}
			if wt, ok := m.worktreeAbsPathForBranch(b.Name); ok {
				rows = append(rows, m.copyRow("copy-worktree-abspath", i18n.T("Copy worktree absolute path"), i18n.T("Copied absolute path: %s", wt), wt))
			}
			return rows
		}
	case m.focus == panelRemotes:
		if bi, ok := m.backingIndex(panelRemotes); ok {
			rb := m.remoteBranches[bi]
			return []actionRow{
				m.copyRow("copy-branch-name", i18n.T("Copy branch name"), i18n.T("Copied branch name %s", rb.Name), rb.Name),
				m.copyRow("copy-commit-id", i18n.T("Copy commit id"), i18n.T("Copied commit id %s", shortHash(rb.Hash)), rb.Hash),
				m.copyShaRow(rb.Name, rb.Hash),
			}
		}
	case m.focus == panelTags:
		if bi, ok := m.backingIndex(panelTags); ok && bi >= 0 && bi < len(m.tags) {
			tg := m.tags[bi]
			return []actionRow{
				m.copyRow("copy-tag-name", i18n.T("Copy tag name"), i18n.T("Copied tag name %s", tg.Name), tg.Name),
				m.copyRow("copy-commit-id", i18n.T("Copy commit id"), i18n.T("Copied commit id %s", shortHash(tg.Target)), tg.Target),
				m.copyShaRow(tg.Target, tg.Target),
			}
		}
	case m.focus == panelWorktrees:
		if bi, ok := m.backingIndex(panelWorktrees); ok {
			w := m.worktrees[bi]
			return []actionRow{
				m.copyRow("copy-worktree-abspath", i18n.T("Copy absolute path"), i18n.T("Copied absolute path: %s", w.Path), w.Path),
			}
		}
	}
	return nil
}

// docCopyRows are a viewer's copy rows for document d: the line rows lead,
// as in the files view's preview; a file's own rows follow (a working-tree
// file: no commit). An overview or a stack is no file: its lines only.
func (m Model) docCopyRows(d *openFile) []actionRow {
	if d == nil {
		return nil
	}
	if !d.isFile() {
		return m.previewCopyLineRows()
	}
	rev := ""
	if d.src.kind == srcCommit {
		rev = d.src.rev
	}
	return append(m.previewCopyLineRows(), m.fileCopyRows(d.path, rev)...)
}

// fileCopyRows returns the path + name copy rows for a file, plus a commit-id
// row when rev is a real commit (rev == "" means the working tree).
func (m Model) fileCopyRows(filePath, rev string) []actionRow {
	rows := m.fileCopyPathName(filePath)
	if rev != "" {
		rows = append(rows, m.copyRow("copy-commit-id", i18n.T("Copy commit id"), i18n.T("Copied commit id %s", shortHash(rev)), rev))
	}
	return rows
}

// fileCopyPathName returns the repo-relative path, absolute path, and basename
// copy rows for a file. The absolute path is anchored on the current worktree.
func (m Model) fileCopyPathName(p string) []actionRow {
	abs := m.absFilePath("", p)
	return []actionRow{
		m.copyRow("copy-file-path", i18n.T("Copy file path"), i18n.T("Copied path: %s", p), p),
		m.copyRow("copy-file-abspath", i18n.T("Copy absolute file path"), i18n.T("Copied absolute path: %s", abs), abs),
		m.copyRow("copy-file-name", i18n.T("Copy file name"), i18n.T("Copied file name: %s", path.Base(p)), path.Base(p)),
	}
}

// copyRow builds a menu-only copy action: its run handler fires the clipboard
// command carrying the pre-resolved success message and text.
func (m Model) copyRow(id, label, okMsg, text string) actionRow {
	return actionRow{
		id:       id,
		label:    label,
		copyText: text,
		run: func(m Model) (tea.Model, tea.Cmd) {
			return m, m.copyToClipboardCmd(okMsg, text)
		},
	}
}

// clearingCopyRow wraps a line-RANGE copy row so that running it also clears
// the host's selection — lineSel.clear's contract lists "a copy" among the
// clearing events, and enter (which runs this very row) clears too, so the
// menu and the key must not disagree. The host is resolved from the Model at
// RUN time, never captured at menu-BUILD time: the menu is built once when it
// opens and the row can run against a Model whose layers have moved on.
func clearingCopyRow(row actionRow, sel func(Model) *lineSel) actionRow {
	inner := row.run
	row.run = func(m Model) (tea.Model, tea.Cmd) {
		if s := sel(m); s != nil {
			s.clear()
		}
		return inner(m)
	}
	return row
}

// synthKey reproduces the keypress that runs an action's key, for replay
// through Update. enter/space are the only non-rune keys any action id carries;
// everything else (single runes incl. / , ? .) is a KeyRunes.
func synthKey(name string) tea.KeyMsg {
	switch name {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "space":
		return tea.KeyMsg{Type: tea.KeySpace}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(name)}
	}
}

// actionMenu is the . overlay: a window-primitive list of runnable actions.
// The menu is always in type-to-filter mode: printable keys extend query,
// arrows move, enter runs — no row is ever run by a letter key.
type actionMenu struct {
	rows    []actionRow
	sel     int
	query   string
	mode    dispMode
	hscroll int
}

func (a *actionMenu) visible() []actionRow {
	if a.query == "" {
		return a.rows
	}
	q := strings.ToLower(a.query)
	var out []actionRow
	for _, r := range a.rows {
		if strings.Contains(strings.ToLower(r.label), q) {
			out = append(out, r)
		}
	}
	return out
}

// move advances the selection by d, wrapping around the ends: up from the first
// row goes to the last, down from the last goes to the first.
func (a *actionMenu) move(d int) {
	n := len(a.visible())
	if n == 0 {
		a.sel = 0
		return
	}
	a.sel = ((a.sel+d)%n + n) % n // wrap, handling negative d
}

// openActionMenu builds the menu from the available actions, narrowed by the
// menu_actions allowlist when set.
func (m Model) openActionMenu() Model {
	m = m.recheckDisabledFeatures()
	rows := availableActions(m)
	if ids := m.cfg.UI.MenuActions; len(ids) > 0 && !(len(rows) > 0 && rows[0].id == relinkFindID) { // a trimmed menu never hides the way back
		byID := make(map[string]actionRow, len(rows))
		for _, r := range rows {
			byID[r.id] = r
		}
		ordered := make([]actionRow, 0, len(ids))
		for _, id := range ids {
			if r, ok := byID[id]; ok {
				ordered = append(ordered, r)
			}
		}
		rows = ordered
	}
	m.actionMenu = &actionMenu{rows: rows}
	return m
}

// runVisibleRow closes the menu and either invokes the row's direct handler
// (copy actions) or replays its key through Update (every other action, which
// reaches the base-layout handler now that the menu is nil).
func (m Model) runVisibleRow(sel int) (tea.Model, tea.Cmd) {
	vis := m.actionMenu.visible()
	if sel < 0 || sel >= len(vis) {
		m.actionMenu = nil
		return m, nil
	}
	r := vis[sel]
	m.actionMenu = nil
	if r.run != nil {
		return r.run(m)
	}
	return m.Update(synthKey(r.key))
}

func (m Model) updateActionMenuKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	a := m.actionMenu
	if msg.Type == tea.KeyCtrlC {
		return m, tea.Quit
	}
	// Arrows/pages move the selection live while typing (no cursor reset),
	// like the commit filter; every printable key stays query text.
	if filterMotion(msg, a.move, popupFilterPage) {
		return m, nil
	}
	switch msg.String() {
	case "ctrl+w":
		a.mode = a.mode.next()
		a.hscroll = 0
		return m, nil
	case "shift+left":
		if a.mode == modeScroll && a.hscroll > 0 {
			if a.hscroll -= m.hscrollStep(); a.hscroll < 0 {
				a.hscroll = 0
			}
		}
		return m, nil
	case "shift+right":
		if a.mode == modeScroll {
			a.hscroll += m.hscrollStep()
		}
		return m, nil
	}
	switch msg.Type {
	case tea.KeyEsc:
		// First esc clears an active filter; esc with no filter closes.
		if a.query != "" {
			a.query = ""
			a.sel = 0
			return m, nil
		}
		m.actionMenu = nil
		return m, nil
	case tea.KeyEnter:
		return m.runVisibleRow(a.sel)
	case tea.KeyBackspace, tea.KeyCtrlH, tea.KeyDelete:
		if r := []rune(a.query); len(r) > 0 {
			a.query = string(r[:len(r)-1])
		}
		a.sel = 0
		return m, nil
	case tea.KeySpace:
		// Labels contain spaces; space extends the filter like any rune.
		a.query += " "
		a.sel = 0
		return m, nil
	case tea.KeyRunes:
		a.query += string(msg.Runes)
		a.sel = 0
		return m, nil
	}
	return m, nil
}

// renderActionMenu draws the overlay (composited by render via overlayCenter).
// actionMenuBodyTop is the number of overlay lines above the first menu row:
// the double border (1), the padding line (1), the "Actions" header (1) and
// the blank under it (1) — see renderActionMenu, whose layout this mirrors.
const actionMenuBodyTop = 4

// actionMenuRowAt maps a terminal row to the index (into visible()) of the
// menu row drawn there, using the same centred placement and window slice
// renderActionMenu uses. Wrap mode is not positional (a row may span several
// lines and the layout owns that mapping), so it reports no hit and the
// click only counts as a plain click.
func (m Model) actionMenuRowAt(y int) (int, bool) {
	a := m.actionMenu
	if a == nil || a.mode == modeWrap {
		return 0, false
	}
	vis := a.visible()
	if len(vis) == 0 {
		return 0, false
	}
	_, h := m.overlayDims()
	top := (h - len(strings.Split(m.renderActionMenu(), "\n"))) / 2
	bodyH := len(vis)
	if bodyH > 14 { // renderActionMenu's window height cap
		bodyH = 14
	}
	k := y - (top + actionMenuBodyTop)
	if k < 0 || k >= bodyH {
		return 0, false
	}
	lo, _ := windowRowBounds(len(vis), bodyH, a.sel, a.mode)
	if i := lo + k; i < len(vis) {
		return i, true
	}
	return 0, false
}

// actionMenuInnerWidth sizes the menu box to its content: the widest row (plus
// the "> " prefix and the modal padding), never narrower than the standard
// popup width and never wider than the full popup width. A row longer than
// the screen still falls back to ctrl+w wrap/scroll.
func (m Model) actionMenuInnerWidth() int {
	w, _ := m.overlayDims()
	inner := popupInnerWidth(w)
	full := popupFullInnerWidth(w)
	pad := inner - popupTextWidth(inner)
	for _, r := range m.actionMenu.rows {
		if need := lipgloss.Width(r.label) + 2 + pad; need > inner {
			inner = need
		}
	}
	return min(inner, full)
}

func (m Model) renderActionMenu() string {
	a := m.actionMenu
	inner := m.actionMenuInnerWidth()
	textW := popupTextWidth(inner)
	vis := a.visible()
	var bodyLines []string
	if len(vis) == 0 {
		bodyLines = []string{padRight("  "+i18n.T("(no match)"), textW)}
	} else {
		wr := make([]winRow, len(vis))
		s := st()
		for i, r := range vis {
			prefix := "  "
			var st lipgloss.Style
			if i == a.sel {
				prefix, st = "> ", s.selectedRow
			}
			wr[i] = winRow{text: prefix + r.label, style: st}
		}
		// Wrap mode: hang-indent continuations at the row text (intrinsic to wrap mode).
		o := winOpts{w: textW, mode: a.mode, anchor: a.sel, hscroll: a.hscroll}
		o.h = wrapContentLines(wr, o, 14)
		bodyLines = renderWindow(wr, o)
	}
	header := i18n.T("Actions")
	if a.query != "" {
		header += "  " + a.query + "█"
	}
	parts := []string{header, ""}
	parts = append(parts, bodyLines...)
	// Wrap the hint so [esc] close survives on a narrow popup (mirrors
	// bookmarkPopup) — a single-line footer would truncate it off.
	hint := []string{i18n.T("type to filter"), i18n.T("[enter] run"), i18n.T("[ctrl+w] view"), i18n.T("[esc] close")}
	parts = append(parts, "")
	parts = append(parts, wrapParts(hint, textW, "  ")...)
	return popupBox(inner, strings.Join(parts, "\n"))
}
