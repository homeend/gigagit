package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/i18n"
)

// Deleting a stored AI review (or, from View all notes, any stored note):
// the "." menu's "Delete review" on a Branches review sub-row and in the
// review view, and ctrl+d on a View all notes row. Each asks first (Cancel is
// the default), then removes the note off the UI thread; storedDeletedMsg
// closes a review view showing it and reloads an open All notes popup.

// storedDeletedMsg reports one stored note (a review is one) removed.
type storedDeletedMsg struct {
	id     string
	review bool // a review, not a note thread: the status line says which
	// overview: a permanent overview (confirmOverviewDelete).
	overview bool
	err      error
}

// reviewQuote is the one line a delete confirm quotes: who and which review.
func reviewQuote(agent, summary string) string {
	who := agent
	if who == "" {
		who = "agent"
	}
	return truncate(sanitizeLine("◆ "+who+" · "+summary), 72)
}

// deleteReviewRow is the "." menu's "Delete review": the review under the
// Branches cursor, or the one the review view shows. A commit's Reviews row
// has its own (noteRowMenu).
func (m Model) deleteReviewRow() (actionRow, bool) {
	var id, quote string
	switch {
	case m.filesReview != nil && m.inContentWindow() && m.diffLayer() == nil:
		switch m.topLayer().(type) {
		case *historyView, *blameView:
			return actionRow{}, false
		}
		st := m.filesReview
		id, quote = st.id, reviewQuote(st.review.Agent, st.review.Summary)
	case m.focus == panelBranches && !m.inContentWindow():
		h, ok := m.selectedBranchReview()
		if !ok {
			return actionRow{}, false
		}
		id, quote = h.ID, reviewQuote(h.Agent, h.Summary)
	case m.focus == panelPreviews && !m.inContentWindow():
		h, ok := m.selectedPreviewReview()
		if !ok {
			return actionRow{}, false
		}
		id, quote = h.ID, reviewQuote(h.Agent, h.Summary)
	default:
		return actionRow{}, false
	}
	return actionRow{
		id:    "delete-review",
		label: i18n.T("Delete review"),
		run: func(m Model) (tea.Model, tea.Cmd) {
			return m.confirmStoredDelete(id, i18n.T("Delete this review?")+"\n"+quote, true)
		},
	}, true
}

// confirmStoredDelete raises the yes/no modal; Delete removes id.
func (m Model) confirmStoredDelete(id, prompt string, review bool) (tea.Model, tea.Cmd) {
	decisionID := "note-remove" // confirmNoteDelete's id: the same question
	if review {
		decisionID = "review-remove"
	}
	m.modal = &decisionState{
		repo: "", // not repository state
		req: engine.DecisionRequest{
			ID:      decisionID,
			Prompt:  prompt,
			Options: []string{"Delete", "Cancel"},
		},
		sel: 1, // default highlight = Cancel
		onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
			if opt != "Delete" || m.svc == nil {
				return m, nil
			}
			svc := m.svc
			return m, func() tea.Msg {
				return storedDeletedMsg{id: id, review: review, err: svc.NoteRemove(context.Background(), id)}
			}
		},
	}
	return m, nil
}

// onStoredDeleted lands a delete: a review view showing the note closes (as
// esc would), an open All notes popup re-reads, and the note counts reload.
func (m Model) onStoredDeleted(msg storedDeletedMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.statusMsg = i18n.T("note: %s", msg.err.Error())
		return m, nil
	}
	m.statusMsg = i18n.T("deleted the note")
	if msg.review {
		m.statusMsg = i18n.T("deleted the review")
	}
	if msg.overview {
		// Closed here, not by the counts reload: one status line.
		m = m.markOverviewsGone(func(id string) bool { return id == msg.id || m.overviewMarkedGone(id) })
		m.statusMsg = i18n.T("deleted the overview")
	}
	var cmds []tea.Cmd
	if st := m.filesReview; st != nil && st.id == msg.id {
		var c tea.Cmd
		m, c = m.leaveReviewView()
		cmds = append(cmds, c)
	} else if msg.overview {
		// Deleted off an Overviews row (a commit's or a PR view's): the row goes with it.
		m = m.dropFilesRows(func(l contentLine) bool { return l.overviewID == msg.id })
	} else if msg.review {
		// Deleted off a commit's Reviews row (or elsewhere while that list is
		// open): the row goes with it.
		m = m.dropFilesRows(func(l contentLine) bool { return l.noteID == msg.id })
	}
	if p := layerOf[*allNotesPopup](m); p != nil {
		svc, gen := m.svc, m.allNotesGen // the open popup's own gen: the re-read lands on it
		slot := m.stamp()
		cmds = append(cmds, func() tea.Msg {
			ov, err := svc.NotesOverview(context.Background())
			return allNotesMsg{slotStamp: slot, ov: ov, err: err, gen: gen}
		})
	}
	var counts tea.Cmd
	m, counts = m.reloadSourcesCmd([]sourceKey{srcNotes}, reloadOpts{})
	cmds = append(cmds, counts)
	return m, tea.Batch(cmds...)
}

// leaveReviewView is the review view's esc: back to the commit's files it was
// opened from, else closed onto the panel (and popup) that opened it.
func (m Model) leaveReviewView() (Model, tea.Cmd) {
	if st := m.filesReview; st != nil && st.backPreview != nil {
		// Opened from a preview's Reviews block: re-open that preview, the
		// cursor on the review's row. One-shot — a preview that no longer
		// opens leaves the review on screen, and the next esc closes it.
		bp, id := st.backPreview, st.id
		cp := *st
		cp.backPreview = nil
		m.filesReview = &cp
		if bp.pair != nil {
			svc, gen, p := m.svc, m.previewGen, *bp.pair
			slot := m.stamp()
			return m, func() tea.Msg {
				eps, err := svc.PairOpen(context.Background(), p.A, p.B)
				return pairOpenMsg{slotStamp: slot, pair: p, eps: eps, gen: gen, err: err, landNote: id}
			}
		}
		return m, m.openPreviewReturnCmd(bp, id)
	}
	if st := m.filesReview; st != nil && st.back.Hash != "" {
		// Opened from this commit's Reviews: back to its files, the keys on
		// the tree and the cursor on the review's row once the list lands.
		id := st.id
		m, cmd := m.openChangedFiles(st.back)
		m.focus = panelCommits
		m = m.focusTree()
		m.filesLandNote = id
		return m, cmd
	}
	if b := m.filesBack; b != nil {
		// A range opened from a commit's Range review row: back to that
		// commit's files, the cursor on the row once the list lands.
		scope := b.scope
		m, cmd := m.openChangedFiles(b.commit)
		m.focus = panelCommits
		m = m.focusTree()
		m.filesLandScope = scope
		return m, cmd
	}
	ret, parked := m.filesReturnFocus, m.filesReturnLayers
	m = m.closeFilesView()
	m.focus = ret                             // return to the panel that opened the view (Tags/Reflog/Commits/…)
	return m.restoreParkedLayers(parked), nil // …and to the popup that opened it, when one did
}

// allNotesDelete is View all notes' ctrl+d: the review or thread under the
// cursor, after a confirm.
func (m Model) allNotesDelete(p *allNotesPopup) (tea.Model, tea.Cmd) {
	vis := p.visible()
	if p.sel < 0 || p.sel >= len(vis) {
		return m, nil
	}
	switch r := vis[p.sel]; r.kind {
	case anOverview:
		return m.confirmOverviewDelete(r.overview.ID, reviewQuote(r.overview.Agent, r.overview.Title))
	case anReview:
		return m.confirmStoredDelete(r.review.ID, i18n.T("Delete this review?")+"\n"+reviewQuote(r.review.Agent, r.review.Summary), true)
	case anNote:
		prompt := i18n.T("Delete this note?")
		if n := len(r.note.Replies); n > 0 {
			prompt = i18n.T("Delete this note and its %d replies?", n)
		}
		return m.confirmStoredDelete(r.note.Note.ID, prompt+"\n"+noteQuote(r.note.Note), false)
	}
	return m, nil
}
