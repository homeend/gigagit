package tui

import (
	"context"
	"fmt"
	"math"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/textdiff"
)

// notesLoadedMsg carries the resolved notes for one open diff. tag gates a
// stale result exactly like diffMsg (the diff may have been stepped away).
type notesLoadedMsg struct {
	slotStamp // the slot it was asked from (slot_msg.go): status:<path> names no worktree
	tag       string
	notes     []domain.ResolvedNote
	err       error
}

// noteMutatedMsg reports the outcome of an add/edit/reply/remove.
// clearMarks: the note was written over the diff's marked lines, which a
// successful write unmarks (a failed one keeps them).
type noteMutatedMsg struct {
	err        error
	clearMarks bool
	// Reply & send (plan 3): send this saved draft to PR sendPR.
	sendPR  int
	sendID  string
	sendGen int // m.forgeGen when the reply was written: a repo switch drops the send
}

// diffNoteAddress is the address notes hang off for the open diff. It is the
// field the LOADER stamped (diffView.noteAddr), never something derived from
// Model focus at key time: the focus cannot tell a staged diff from an unstaged
// one, and the stored State is the pair of texts the sweep re-reads — getting
// it wrong resolves the note against the wrong side and deletes it. A view no
// loader stamped (every two-sided compare, and the shelf/bookmark-vs-working
// diffs, whose old side is not any address's old side) has no address, so notes
// are inert there.
func (m Model) diffNoteAddress() (model.FileAddress, bool) {
	v := m.diffLayer().curNoteView()
	if v == nil || v.noteAddr.Path == "" || v.reviewID != "" { // the review view writes no notes
		return model.FileAddress{}, false
	}
	return v.noteAddr, true
}

// curNoteView is the view whose note stamps (noteAddr, previewSet, notes) apply
// right now. Stacked that is the file the CURSOR is in: every file of a stack
// carries the single-file view its own ordinary loader built, so its address is
// that loader's stamp — the same rule as single-file mode, one file deeper.
func (v *diffView) curNoteView() *diffView {
	if v == nil || v.stk == nil {
		return v
	}
	if i := v.curFile(); i >= 0 && i < len(v.stk.files) {
		return v.stk.files[i].d
	}
	return nil
}

// previewNoteSet is the merge-preview scope of the diff on top, or nil. Like
// diffNoteAddress it reads the field the LOADER stamped, never Model state at
// key time.
func (m Model) previewNoteSet() *domain.PreviewNoteSet {
	v := m.diffLayer().curNoteView()
	if v == nil {
		return nil
	}
	return v.previewSet
}

// previewNoteScope is the preview a file-list gesture acts in: the OPEN diff's
// own stamp first (the rule everywhere else — the view's field, not Model state
// at key time), falling back to the files view's set when no diff is open.
// The top view's stamp wins even when it is NIL, on purpose: a commit diff
// pushed over a preview's file list is an ordinary two-sided diff with a
// perfectly addressable old side, so falling back to filesPreviewSet there
// would refuse a valid `c` — or a valid steer — on the view actually on screen.
func (m Model) previewNoteScope() *domain.PreviewNoteSet {
	if v := m.diffLayer(); v != nil {
		if nv := v.curNoteView(); nv != nil {
			return nv.previewSet
		}
		return v.previewSet
	}
	return m.filesPreviewSet
}

// previewPathGoneAtTip reports whether the compare file list marks path as
// deleted — in a preview that means the source tip no longer has the file, so
// nothing can anchor on its new side.
func (m Model) previewPathGoneAtTip(path string) bool {
	if m.filesView == nil {
		return false
	}
	for _, l := range m.filesView.visible() {
		if l.path == path {
			return l.status == "D"
		}
	}
	return false
}

// loadNotesCmd resolves this diff's notes off the UI thread. The rows are the
// SHARED cached rows: they are read, wrapped in a domain.Diff value and never
// mutated.
func (m Model) loadNotesCmd() tea.Cmd {
	v := m.diffLayer()
	if v == nil || m.svc == nil {
		return nil
	}
	// Stacked, there is no ONE address: every file has its own, so every
	// LOADED file re-resolves its own notes. That carries each refresh site
	// (the srcNotes arrival, a mutation, a PR re-poll) into the stack unchanged.
	if v.stk != nil {
		var cmds []tea.Cmd
		for i := range v.stk.files {
			if f := &v.stk.files[i]; f.load == stackLoaded || f.load == stackStale {
				if c := m.stackNotesCmd(v.stk.gen, i, f.d); c != nil {
					cmds = append(cmds, c)
				}
			}
		}
		if len(cmds) == 0 {
			return nil
		}
		return tea.Batch(cmds...)
	}
	// The address comes off the SAME view whose rows are resolved — a blame or
	// history layer pushed over the diff cannot redirect the read any more.
	addr := v.noteAddr
	if addr.Path == "" {
		return nil
	}
	svc, tag, rows := m.svc, m.diffTag, v.full
	slot := m.stamp()
	// A preview gathers its notes along the branch and resolves them against
	// the tip's content; every other view reads the address's own notes.
	set, rid, all := v.previewSet, v.reviewID, v.rangeNotes
	return func() tea.Msg {
		d := domain.Diff{Result: textdiff.Result{Rows: rows}}
		if rid != "" {
			ns, err := svc.ReviewNotesFor(context.Background(), rid, addr.Path, d)
			return notesLoadedMsg{slotStamp: slot, tag: tag, notes: ns, err: err}
		}
		if set != nil {
			ns, err := svc.PreviewNotesFor(context.Background(), *set, addr.Path, d)
			return notesLoadedMsg{slotStamp: slot, tag: tag, notes: ns, err: err}
		}
		ns, err := svc.NotesFor(context.Background(), addr, d)
		if !all { // a range review's notes show in the review, not here
			ns = domain.PlainNotes(ns)
		}
		return notesLoadedMsg{slotStamp: slot, tag: tag, notes: ns, err: err}
	}
}

// noteAnchorAtCursor is where `c` puts a new note: the cursor side's anchor
// (new side by default), or the other side's line when the cursor side is a
// gap (§4.1's cursorRow contract, sided by §4.7). The noteAnchor is one side a
// new note can hang off: the side, its line number and the fingerprint of that
// line's text.
type noteAnchor struct {
	side  model.NoteSide
	first int // a range note's first line; 0 = the one line `line`
	line  int
	hash  string
}

// noteAnchorsAtCursor lists the anchors the cursor row offers — both when the
// row exists in both versions (a Same or Changed row), one on an Add or Del
// row. The CURSOR SIDE comes first (spec §4.7), so the popup's default pick,
// noteAnchorAtCursor and everything built on it (L, the . menu's Copy link)
// follow the side the user is reading; the picker still lists both. Nothing
// when the view has no cursor row.
func (m Model) noteAnchorsAtCursor() []noteAnchor {
	v := m.diffLayer()
	if v == nil {
		return nil
	}
	r, ok := v.cursorRow()
	if !ok {
		return nil
	}
	newSide := func() (noteAnchor, bool) {
		if r.RightNo <= 0 {
			return noteAnchor{}, false
		}
		return noteAnchor{side: model.NoteSideNew, line: r.RightNo, hash: model.NoteContextHash([]string{r.Right})}, true
	}
	// A preview's old side is the MERGE BASE, which no stored address names,
	// so it offers no anchor at all — the same rule `gg review A..B` follows
	// (reviewImportTarget: ranges anchor to the tip, new side only). That holds
	// whichever side the cursor is on.
	oldSide := func() (noteAnchor, bool) {
		if r.LeftNo <= 0 || m.previewNoteSet() != nil {
			return noteAnchor{}, false
		}
		return noteAnchor{side: model.NoteSideOld, line: r.LeftNo, hash: model.NoteContextHash([]string{r.Left})}, true
	}
	first, second := newSide, oldSide
	if v.onOld {
		first, second = oldSide, newSide
	}
	var out []noteAnchor
	if a, ok := first(); ok {
		out = append(out, a)
	}
	if a, ok := second(); ok {
		out = append(out, a)
	}
	return out
}

// noteAnchorAtCursor is the default anchor — the cursor side's anchor (new
// side by default) when the row has one — for callers that do not offer a
// choice.
func (m Model) noteAnchorAtCursor() (model.NoteSide, int, string, bool) {
	as := m.noteAnchorsAtCursor()
	if len(as) == 0 {
		return "", 0, "", false
	}
	return as[0].side, as[0].line, as[0].hash, true
}

// noteTarget is the ONE note E / R / Delete note act on. It names a single
// note (a root, or a reply when the root is hidden) together with its thread's
// root and anchor, so E edits exactly the row the user can see while R still
// replies into that row's thread.
type noteTarget struct {
	note     model.Note     // the targeted note itself (root or reply)
	rootID   string         // the thread root's id (== note.ID on a root)
	line     int            // the thread's resolved anchor line (popup heading)
	first    int            // the first line the thread covers (== line for a one-line note)
	side     model.NoteSide // the thread's side
	hash     string         // the thread's context fingerprint
	replies  int            // replies a delete would take along (0 unless note is the root)
	resolved bool           // the thread is resolved (its Resolution is set)
	// Plan 3 (sending to GitHub): where the root lives, its group, whether it
	// is a GitHub thread, and the local draft replies under such a thread.
	sync   model.SyncState
	group  string
	forge  bool
	drafts []string
}

// noteTargetIn picks the targetable note inside one thread: the first note
// whose OWN row survives the agent filter — the root, else the first visible
// reply. This is exactly dropAgentRows' per-ROW rule, so every row the user
// can see is targetable and no hidden row ever is. ok=false when the whole
// thread is filtered away (it then draws no rows either).
func (v *diffView) noteTargetIn(r domain.ResolvedNote) (noteTarget, bool) {
	shown := func(n model.Note) bool {
		return !v.hideAgent || n.Source != model.NoteSourceAgent
	}
	t := noteTarget{rootID: r.Note.ID, first: r.Range[0], line: r.Range[1], side: r.Note.Side, hash: r.Note.ContextHash,
		resolved: r.Resolution != nil || model.NoteHasTag(r.Note, model.NoteTagResolved),
		sync:     r.Sync, group: r.Group, forge: r.Note.Source == model.NoteSourceForge}
	for _, rep := range r.Replies {
		if rep.Note.IsForgeReply() && rep.Sync != model.SyncForge && rep.Sync != model.SyncSending {
			t.drafts = append(t.drafts, rep.Note.ID)
		}
	}
	if shown(r.Note) {
		// Deleting a root takes its replies, hidden ones included — the count
		// the confirmation quotes is the STORED thread, not the shown rows.
		t.note, t.replies = r.Note, len(r.Replies)
		return t, true
	}
	for _, rep := range r.Replies {
		if shown(rep.Note) {
			t.note = rep.Note
			return t, true
		}
	}
	return noteTarget{}, false
}

// notesAtCursor is the set of threads E/R/Delete may act on: the ones whose
// note rows sit NEXT to the cursor row. A thread's rows render under its
// anchor line, so that is every thread anchored on the cursor line itself
// (rows directly below the cursor), or — when the cursor line carries none —
// every thread anchored on the nearest real line above it (rows directly
// above the cursor). Both sides adjacent means the cursor line's own threads
// win. Anything further away is out of reach: the keys are inert and the .
// menu offers no note rows. Order follows the file's notes (resolution
// order), so a chooser lists several threads on one line stably. Stacked, the
// reach is the cursor's FILE: a stack keeps notes per file (the single-file
// list is empty), and a line number repeats across files, so the anchor is
// resolved inside that file's own range — A's line 5 never reaches B's note.
func (m Model) notesAtCursor() []noteTarget {
	v := m.diffLayer()
	if v == nil || v.curLine < 0 || v.curLine >= len(v.lines) {
		return nil
	}
	notes := v.curNotes()
	if len(notes) == 0 {
		return nil
	}
	lo, hi := v.fileLineRange(v.curFile())
	prev := -1
	for li := v.curLine - 1; li >= 0; li-- {
		if v.lines[li].Fold == 0 {
			prev = li
			break
		}
	}
	var at, above []noteTarget
	for _, r := range notes {
		t, ok := v.noteTargetIn(r)
		if !ok {
			continue
		}
		li, _ := v.noteAnchorLineIn(lo, hi, r)
		switch {
		case li < 0:
			// the anchor is not in this view at all
		case li == v.curLine:
			at = append(at, t)
		case li == prev:
			above = append(above, t)
		}
	}
	if len(at) > 0 {
		return at
	}
	return above
}

// noteNearCursor is the single note in reach (the first of notesAtCursor),
// for callers that only need to know whether the note rows are offered.
func (m Model) noteNearCursor() (noteTarget, bool) {
	ts := m.notesAtCursor()
	if len(ts) == 0 {
		return noteTarget{}, false
	}
	return ts[0], true
}

// noteQuote is the one-line "◆ author: summary" a confirmation shows for a
// note, control characters flattened and the text cut to a modal's width.
func noteQuote(n model.Note) string {
	who := n.Author
	if who == "" {
		who = string(n.Source)
	}
	return truncate(sanitizeLine("◆ "+who+": "+n.Summary), 72)
}

// noteChoiceOptions labels the threads in reach for the chooser modal —
// "1: summary" … plus the trailing Cancel that esc maps to. The labels are the
// notes' own text, so they render as-is (untranslated by design).
func noteChoiceOptions(ts []noteTarget) []string {
	opts := make([]string, 0, len(ts)+1)
	for i, t := range ts {
		opts = append(opts, fmt.Sprintf("%d: %s", i+1, truncate(sanitizeLine(t.note.Summary), 48)))
	}
	return append(opts, "Cancel")
}

// withNoteTarget runs act on the note in reach. One thread: straight away.
// Several threads on the same line (two notes on one line is common once an
// agent has been through): a chooser modal lists them by summary and act runs
// on the pick; esc / Cancel does nothing.
func (m Model) withNoteTarget(act func(Model, noteTarget) (tea.Model, tea.Cmd)) (tea.Model, tea.Cmd) {
	return m.withNoteTargetIn(m.notesAtCursor(), act)
}

// withEditableNoteTarget is withNoteTarget for the MUTATING gestures (edit,
// reply, delete): forge review threads are read-only, so they are not offered.
// A line carrying only forge threads says so instead of silently doing nothing.
func (m Model) withEditableNoteTarget(act func(Model, noteTarget) (tea.Model, tea.Cmd)) (tea.Model, tea.Cmd) {
	all := m.notesAtCursor()
	ts := editableNoteTargets(all)
	if len(ts) == 0 && len(all) > 0 {
		m.statusMsg = i18n.T("forge comments are read-only")
		if model.IsReviewNoteID(all[0].note.ID) {
			m.statusMsg = m.reviewReadOnlyNotice()
		}
		m.diffNotice = m.statusMsg // the full-screen diff has no status bar: its own notice box says it
		return m, nil
	}
	return m.withNoteTargetIn(ts, act)
}

// editableNoteTargets drops the read-only threads (forge comments, a
// review's notes) from a target set.
func editableNoteTargets(ts []noteTarget) []noteTarget {
	out := ts[:0:0]
	for _, t := range ts {
		if t.note.Source != model.NoteSourceForge && !model.IsReadOnlyNoteID(t.note.ID) {
			out = append(out, t)
		}
	}
	return out
}

// replyableNoteTargets are the threads R may answer and x may resolve:
// every stored thread and a review's remarks; GitHub threads only inside a
// PR's diff (plan 3) — elsewhere they stay read-only.
func replyableNoteTargets(ts []noteTarget, inPR bool) []noteTarget {
	out := ts[:0:0]
	for _, t := range ts {
		if inPR || (t.note.Source != model.NoteSourceForge && !model.IsForgeNoteID(t.rootID)) {
			out = append(out, t)
		}
	}
	return out
}

// toggleThreadResolved resolves the thread in reach, or reopens it (x).
func (m Model) toggleThreadResolved() (Model, tea.Cmd) {
	return m.toggleThreadResolvedIn(m.notesAtCursor())
}

// toggleThreadResolvedIn is toggleThreadResolved over the threads a host
// names (the rendered markdown view: the ones under its own cursor).
func (m Model) toggleThreadResolvedIn(all []noteTarget) (Model, tea.Cmd) {
	ts := replyableNoteTargets(all, m.prOfDiff() > 0)
	if len(ts) == 0 {
		if len(all) > 0 {
			m.statusMsg = i18n.T("resolved on GitHub")
			m.diffNotice = m.statusMsg // the full-screen diff has no status bar
		}
		return m, nil
	}
	nm, cmd := m.withNoteTargetIn(ts, func(m Model, t noteTarget) (tea.Model, tea.Cmd) {
		if t.forge { // a GitHub thread inside a PR's diff: resolved on GitHub (spec §3.5)
			return m.forgeSendCmd(threadActionRequest(m.prOfDiff(), t))
		}
		svc, root, want, who := m.svc, t.rootID, !t.resolved, m.identity.EffectiveName
		if svc == nil {
			return m, nil
		}
		return m, func() tea.Msg {
			_, err := svc.NoteResolve(context.Background(), root, want, who)
			return threadResolvedMsg{root: root, resolved: want, err: err}
		}
	})
	return nm.(Model), cmd
}

// threadResolvedMsg is a resolve / reopen's result: on success the thread
// folds (resolved) or unfolds (reopened) and the notes reload.
type threadResolvedMsg struct {
	root     string
	resolved bool
	err      error
}

// onThreadResolved folds or unfolds the thread and reloads the notes.
func (m Model) onThreadResolved(msg threadResolvedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.statusMsg = i18n.T("note: %s", msg.err.Error())
		m.diffNotice = "▸ " + m.statusMsg
		return m, nil
	}
	if v := m.diffLayer(); v != nil {
		if v.collapsed == nil {
			v.collapsed = map[string]bool{}
		}
		v.collapsed[msg.root] = msg.resolved
		m.relayoutKeepingCursor(v)
	}
	return m.Update(noteMutatedMsg{}) // the one notes reload path
}

// noteLinkRows are one "Open link: …" row per link a thread in reach carries
// (its root or a reply): the diff cursor never sits on a note row, so the
// . menu is where a link opens. It opens through the # prompt.
func (m Model) noteLinkRows() []actionRow {
	v, ok := m.topLayer().(*diffView)
	if !ok {
		return nil
	}
	var rows []actionRow
	seen := map[string]bool{}
	for _, t := range m.notesAtCursor() {
		for _, r := range v.curNotes() {
			if r.Note.ID != t.rootID {
				continue
			}
			for _, n := range append([]domain.ResolvedNote{r}, r.Replies...) {
				link := n.Note.Link
				if link == "" || seen[link] {
					continue
				}
				seen[link] = true
				rows = append(rows, actionRow{id: "note-link", label: i18n.T("Open link: %s", truncate(link, 48)),
					run: func(m Model) (tea.Model, tea.Cmd) { return m.openNoteLink(link) }})
			}
		}
	}
	return rows
}

// noteCopyLinkRows is the . menu's "Copy note link" (R13): offered when a
// hand-written thread is in reach — notesAtCursor's reach, the anchor line
// and the first real line below the box. A review's remark keeps its own
// Copy remark link row (A3); a GitHub thread has no gg link. Several threads
// on the line: the chooser, as Edit note's.
func (m Model) noteCopyLinkRows() []actionRow {
	if _, ok := m.topLayer().(*diffView); !ok || m.svc == nil {
		return nil
	}
	ts := linkableNoteTargets(m.notesAtCursor())
	if len(ts) == 0 {
		return nil
	}
	return []actionRow{{id: "note-copy-link", label: i18n.T("Copy note link"), run: func(m Model) (tea.Model, tea.Cmd) {
		return m.withNoteTargetIn(ts, func(m Model, t noteTarget) (tea.Model, tea.Cmd) {
			return m.noteCopyLinkRowFor(t).run(m)
		})
	}}}
}

// linkableNoteTargets are the stored, hand-written threads of a target set:
// not a GitHub thread, not a review's remark (which has the remark link).
func linkableNoteTargets(ts []noteTarget) []noteTarget {
	out := ts[:0:0]
	for _, t := range ts {
		if t.forge || model.IsForgeNoteID(t.rootID) || model.IsReviewNoteID(t.rootID) {
			continue
		}
		out = append(out, t)
	}
	return out
}

// noteCopyLinkRowFor is the Copy note link row for ONE thread: the link of
// the targeted note (a root, or the visible reply when the root is hidden),
// built when run — a note deleted meanwhile has no link to answer.
func (m Model) noteCopyLinkRowFor(t noteTarget) actionRow {
	svc, id := m.svc, t.note.ID
	return m.asyncCopyLinkRow("note-copy-link", i18n.T("Copy note link"), func(ctx context.Context) (string, error) {
		return svc.NoteLinkText(ctx, id)
	})
}

// openNoteLink opens a note's link through the # prompt: the same resolve,
// errors and cross-checkout confirm as a pasted link.
func (m Model) openNoteLink(link string) (tea.Model, tea.Cmd) {
	m, histCmd := m.openGotoCommitPopup()
	p := layerOf[*gotoCommitPopup](m)
	if p == nil {
		return m, histCmd
	}
	p.input = newTextField(link)
	m, cmd := p.submit(m, link)
	return m, tea.Batch(histCmd, cmd)
}

func (m Model) withNoteTargetIn(ts []noteTarget, act func(Model, noteTarget) (tea.Model, tea.Cmd)) (tea.Model, tea.Cmd) {
	switch len(ts) {
	case 0:
		return m, nil
	case 1:
		return act(m, ts[0])
	}
	opts := noteChoiceOptions(ts)
	m.modal = &decisionState{
		repo: "", // not repository state
		req: engine.DecisionRequest{
			ID:      "note-choose",
			Prompt:  i18n.T("Which note?"),
			Options: noteChoiceOptions(ts), // dynamic by nature: the notes' own summaries
		},
		onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
			for i := range ts {
				if opt == opts[i] {
					return act(m, ts[i])
				}
			}
			return m, nil
		},
	}
	return m, nil
}

// nextNoteLine is the next (dir>0) / previous (dir<0) logical line that carries
// a note — including a FOLD entry that hides one, which the caller expands.
func (v *diffView) nextNoteLine(dir int) (int, bool) {
	return v.noteLineFrom(dir, v.curLine)
}

// edgeNoteLine is this file's FIRST (dir>0) / LAST (dir<0) annotated line,
// wherever the cursor happens to sit. It is where a }/{ file step lands: the
// step's promise is "the next file that carries notes", so arriving anywhere
// but on one of that file's notes — the loader parks the cursor on the first
// change block — is the gesture stopping one step short.
func (v *diffView) edgeNoteLine(dir int) (int, bool) {
	if dir > 0 {
		return v.noteLineFrom(dir, -1)
	}
	return v.noteLineFrom(dir, math.MaxInt)
}

// noteLineFrom is the nearest annotated logical line strictly beyond `from` in
// direction dir — including a FOLD entry that hides one, which the caller
// expands.
func (v *diffView) noteLineFrom(dir, from int) (int, bool) {
	byLine, foldMark := v.noteRowIndex()
	best, found := -1, false
	consider := func(li int) {
		if dir > 0 && li <= from {
			return
		}
		if dir < 0 && li >= from {
			return
		}
		if !found || (dir > 0 && li < best) || (dir < 0 && li > best) {
			best, found = li, true
		}
	}
	for li := range byLine {
		consider(li)
	}
	for li := range foldMark {
		consider(li)
	}
	return best, found
}

// jumpNote moves the cursor to the next/previous annotated line, expanding the
// view when the target hides under a fold (what f does), and reports whether
// it moved.
func (m Model) jumpNote(dir int) (Model, bool) {
	v := m.diffLayer()
	if v == nil {
		return m, false
	}
	// A fresh diff opens with the cursor on its first change block, so a note
	// ABOVE that block (below it, for {) lies behind the cursor and a strict
	// "beyond the cursor" search walks straight past it to the file step. While
	// no note of this file has been visited, fall back to the file's edge note.
	// Once one has, the walk ends where it ends — it never wraps. A cursor the
	// user parked ON a note by hand has visited it just the same.
	return m.cursorToNoteLine(v, func() (int, bool) {
		if li, ok := v.nextNoteLine(dir); ok || v.noteVisited || v.cursorOnNote() {
			return li, ok
		}
		return v.edgeNoteLine(dir)
	})
}

// cursorOnNote reports whether the cursor's logical line carries a note (or a
// fold hiding one).
func (v *diffView) cursorOnNote() bool {
	byLine, foldMark := v.noteRowIndex()
	_, on := byLine[v.curLine]
	return on || foldMark[v.curLine]
}

// landOnNote puts the cursor on this file's first (dir>0) / last (dir<0) note
// — the landing a }/{ file step parks until the new file's notes arrive.
func (m Model) landOnNote(dir int) (Model, bool) {
	v := m.diffLayer()
	if v == nil {
		return m, false
	}
	return m.cursorToNoteLine(v, func() (int, bool) { return v.edgeNoteLine(dir) })
}

// cursorToNoteLine moves the cursor to the line `find` names, expanding the view when
// that line is a fold hiding the note (what f does), and reports whether it
// moved. Shared by the in-file walk and the file step's landing.
//
// It reveals the NOTE, not just its anchor. A note's box renders AFTER the
// line it hangs off, and setCursorLine scrolls the minimum that puts the
// ANCHOR on screen — which parks it on the bottom row with every row of the
// box below the fold. The user then jumps and sees no note at all, which reads
// as a jump to nowhere. revealCursorNotes is the existing scroll that takes
// the anchor's whole block (content row + its note rows) into view; a jump TO
// a note is exactly what it is for.
func (m Model) cursorToNoteLine(v *diffView, find func() (int, bool)) (Model, bool) {
	body := m.diffBodyRows()
	li, ok := find()
	if !ok {
		return m, false
	}
	m, li, ok = m.expandFoldFor(v, li, find)
	if !ok {
		return m, false
	}
	v.setCursorLine(li, body)
	v.revealCursorNotes(body)
	v.noteVisited = true
	return m, true
}

// expandFoldFor reveals a note hidden under the fold at logical line li:
// expand to the full file (what the f toggle does), then re-find the anchor
// with find in the REBUILT stream. curLine is a partial-mode index and would be
// stale after the rebuild — always smaller than the same row's full-mode index
// — so a search against it would reject the very note we expanded for.
// Re-anchor first. A li that is not a fold is returned unchanged, unexpanded.
func (m Model) expandFoldFor(v *diffView, li int, find func() (int, bool)) (Model, int, bool) {
	if li >= len(v.lines) || v.lines[li].Fold == 0 {
		return m, li, true
	}
	m = m.expandAllFolds(v)
	li, ok := find()
	return m, li, ok
}

// expandAllFolds is f to the full file, the cursor kept on its row.
func (m Model) expandAllFolds(v *diffView) Model {
	cr, hadRow := v.cursorRow()
	v.partial = false
	v.rebuild()
	v.lsel.clear() // the folded runs opened: a stack's held ends mean other lines now
	m.diffPartial = false
	if hadRow {
		v.reanchorCursor(cr.LeftNo, cr.RightNo)
	}
	return m
}

// peekNotedFile / stepNotedFile are the }/{ file step: the next file in the
// open diff's source list that CARRIES notes (NoteCounts, no store read).
// They mirror stepDiffFile's structure and reuse its per-nav steppers.
func (m Model) peekNotedFile(dir int) bool {
	_, ok := m.nextNotedFile(dir)
	return ok
}

func (m Model) stepNotedFile(dir int) (tea.Model, tea.Cmd) {
	steps, ok := m.nextNotedFile(dir)
	if !ok {
		return m, nil
	}
	nm, cmd := m, tea.Cmd(nil)
	for i := 0; i < steps; i++ {
		var tm tea.Model
		tm, cmd = nm.stepDiffFile(dir)
		nm = tm.(Model)
	}
	// Park the landing: the file just opened loads asynchronously, and its
	// notes land later still (notesLoadedMsg), so the line to sit on cannot be
	// chosen here. Tagged with the diff the step opened, exactly like every
	// other parked navigation — notes for a file the user has already stepped
	// away from must never move the cursor.
	nm.noteLand = &noteLanding{dir: dir, tag: nm.diffTag}
	return nm, cmd
}

// noteLanding is the cursor placement a }/{ file step owes the user once the
// file it opened has told us where its notes are.
type noteLanding struct {
	dir int    // >0 = land on the file's first note, <0 = on its last
	id  string // set: land on THIS thread (the all-notes popup's enter); dir is ignored
	tag string // the diffTag the step opened; a mismatch drops the landing
}

// nextNotedFile counts how many plain file steps in direction dir land on a
// file that carries notes (0, false = none). Stepping N times reuses the
// existing per-nav steppers unchanged, so tree/status/staged all work.
func (m Model) nextNotedFile(dir int) (int, bool) {
	paths := m.diffFileSequence(dir) // paths after the current one, in step order
	for i, p := range paths {
		if m.notedFilePath(p) {
			return i + 1, true
		}
	}
	return 0, false
}

// notedFilePath reports whether a path carries notes at the open diff's
// provenance: by path for a working-tree diff, by "<sha>:<path>" for a commit.
func (m Model) notedFilePath(path string) bool {
	if n, ok := m.reviewRemarkCount(path); ok {
		return n > 0
	}
	if m.previewNoteScope() != nil {
		// A preview gathers notes from every commit on the branch, so the
		// tip-keyed ByCommitPath map would miss most of them.
		if m.filesPreviewCounts[path] == 0 {
			return false
		}
		// A file DELETED at the tip still counts for the panel badge (spec
		// §1.2, the "retired file" rule), but its new-side notes can never
		// render — the file has no new side. Stepping onto it would land the
		// user on a diff that shows no note at all, so `}`/`{` pass it by.
		return !m.previewPathGoneAtTip(path)
	}
	if v := m.diffLayer(); v != nil && v.rev != "" {
		return m.noteCounts.PlainByCommitPath[v.rev+":"+path] > 0
	}
	return m.noteCounts.ByPath[path] > 0
}

// reviewRemarkCount is how many remarks the open review view places on
// path, when the diff on top is that review's (its notes are the review's,
// never the store's — so the store's counts cannot say which files } and {
// may step to). ok = false outside a review view.
//
// A stack layer names no review: its files carry the id as their loaders
// stamp it (applyStackFile → stampReviewNotes, for every tree stack while a
// review view is open). Asking the layer left every file not yet fetched —
// folded past the threshold, or beyond the load window — "unnoted".
func (m Model) reviewRemarkCount(path string) (int, bool) {
	v, st := m.diffLayer(), m.filesReview
	if v == nil || st == nil {
		return 0, false
	}
	if v.stk != nil {
		if v.stk.src != diffNavTree {
			return 0, false
		}
	} else if v.reviewID == "" || v.reviewID != st.id {
		return 0, false
	}
	return st.counts[path], true
}

// noteMenuRows are the . menu's note rows — Edit / Reply / Delete — offered
// while a diff is on top and a note sits in reach. E and R also have keys; the
// rows make them discoverable (the diff footer has no room left for them), and
// Delete note has no key at all.
func (m Model) noteMenuRows() []actionRow {
	if _, ok := m.topLayer().(*diffView); !ok {
		return nil
	}
	all := m.notesAtCursor()
	replyable := replyableNoteTargets(all, m.prOfDiff() > 0)
	if len(replyable) == 0 {
		return nil // nothing in reach, or only read-only forge threads
	}
	open := func(id, label string, mode noteFormMode) actionRow {
		return actionRow{id: id, label: label, run: func(m Model) (tea.Model, tea.Cmd) {
			return m.openNotePopup(mode)
		}}
	}
	var rows []actionRow
	editable := len(editableNoteTargets(all)) > 0
	if editable {
		rows = append(rows, open("note-edit", i18n.T("Edit note"), noteEdit))
	}
	rows = append(rows, open("note-reply", i18n.T("Reply to note"), noteReply))
	resolve := i18n.T("Resolve thread")
	if replyable[0].resolved {
		resolve = i18n.T("Reopen thread")
	}
	rows = append(rows, actionRow{id: "note-resolve", key: "x", label: resolve, run: func(m Model) (tea.Model, tea.Cmd) {
		return m.toggleThreadResolved()
	}})
	if r, ok := m.noteMarkRow(); ok {
		rows = append(rows, r)
	}
	rows = append(rows, m.reviewRemarkRows()...)
	rows = append(rows, m.forgeNoteRows()...)
	if r, ok := m.noteDeleteRow(); ok {
		rows = append(rows, r)
	}
	return rows
}

// noteDeleteRow is the . menu's "Delete note" (there is no key for it). The
// write is destructive and unrecoverable — a root takes its replies with it —
// so it goes through the same yes/no modal the bookmark/shelf removals use;
// esc answers Cancel.
func (m Model) noteDeleteRow() (actionRow, bool) {
	if _, ok := m.topLayer().(*diffView); !ok {
		return actionRow{}, false
	}
	if len(editableNoteTargets(m.notesAtCursor())) == 0 {
		return actionRow{}, false
	}
	return actionRow{
		id:    "note-delete",
		label: i18n.T("Delete note"),
		run: func(m Model) (tea.Model, tea.Cmd) {
			return m.withEditableNoteTarget(func(m Model, t noteTarget) (tea.Model, tea.Cmd) {
				return m.confirmNoteDelete(t)
			})
		},
	}, true
}

// confirmNoteDelete raises the yes/no modal for one targeted note.
func (m Model) confirmNoteDelete(t noteTarget) (tea.Model, tea.Cmd) {
	id, replies := t.note.ID, t.replies
	prompt := i18n.T("Delete this note?")
	if replies > 0 {
		prompt = i18n.T("Delete this note and its %d replies?", replies)
	}
	// Quote the note itself under the question — "this note" alone says
	// nothing about which one is about to go.
	prompt += "\n" + noteQuote(t.note)
	m.modal = &decisionState{
		repo: "", // not repository state
		req: engine.DecisionRequest{
			ID:      "note-remove",
			Prompt:  prompt,
			Options: []string{"Delete", "Cancel"},
		},
		sel: 1, // default highlight = Cancel
		onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
			if opt == "Delete" {
				return m, m.noteRemoveCmd(id)
			}
			return m, nil
		},
	}
	return m, nil
}

// noteRemoveCmd deletes a note (a root takes its replies) off the UI thread.
func (m Model) noteRemoveCmd(id string) tea.Cmd {
	svc := m.svc
	if svc == nil {
		return nil
	}
	return func() tea.Msg {
		return noteMutatedMsg{err: svc.NoteRemove(context.Background(), id)}
	}
}
