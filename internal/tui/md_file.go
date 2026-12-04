package tui

// The rendered view of ONE file (M in a view that shows a file without a
// diff: the file viewer, a focused preview, an overview split's file side,
// blame). The same layer as a diff's rendered view (md_diff.go) holding one
// text: one column, nothing marked, no changes to step — and no diff below,
// so no review notes. Opened over a file document (not blame) it READS that
// document each time it lays out: the text when the file was read again, and
// the document's own notes (an agent's, a review's remarks), drawn under
// their block with the viewer's keys.
// Specs: docs/superpowers/specs/2026-12-03-md-rendered-files-design.md,
// 2026-12-03-md-rendered-leftovers-design.md.

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/agentdocs"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/markdown"
	"github.com/homeend/gigagit/internal/mddiff"
	"github.com/homeend/gigagit/internal/promptstate"
)

// mdFileHint is the one-file view's key line.
func mdFileHint() string {
	return i18n.T("[g] charts  [/] find  [v] copy  [:] line  [esc] back")
}

// mdFileNoteHint is the key line while the file carries notes: the note keys
// first, the way back still on screen.
func mdFileNoteHint() string {
	return i18n.T("[}/{] notes  [d] delete  [r] reference  [enter] full note  [esc] back  [/] find  [v] copy  [:] line  [g] charts")
}

// mdFileNote is one of the document's notes placed on a rendered row: row
// number no of the layout.
type mdFileNote struct {
	no int
	n  agentdocs.Note
}

// openRenderedText pushes the rendered view of one text, or returns why it
// cannot (a translated notice). line > 0 puts the cursor on that source line.
// doc is the file document the text was read from (nil: none — blame): the
// view follows it (refreshFile) and draws its notes.
func (m Model) openRenderedText(path, context, text string, line int, doc *openFile) (Model, string) {
	kind := mddiff.KindOf(path)
	switch {
	case kind == "":
		return m, i18n.T("rendered view: markdown, HTML and diagram files only")
	case len(text) > markdown.MaxInput:
		return m, i18n.T("rendered view: the file is too large")
	}
	l := &mdDiffLayer{title: path, context: context, new: text, side: 1, kind: kind, file: true, doc: doc}
	if len(l.parsed()[1].Blocks) == 0 {
		return m, i18n.T("rendered view: this file shows no text")
	}
	if doc != nil && len(doc.p.lines) > 0 {
		l.docAt, l.docLen = &doc.p.lines[0], len(doc.p.lines)
	}
	if m.promptStore != nil {
		l.pref = m.promptStore.MdDiff()
	}
	// a diagram file is drawn at once: opening it rendered asks for the drawing
	l.dgOn = l.pref.Diagrams == promptstate.DiagramsOn || l.kind.Diagram()
	m = m.pushLayer(l)
	if line > 0 {
		w, h := m.overlayDims()
		body := max(h-2, 1)
		l.layout(m, w, body)
		m = l.jumpTo(m, line, w, body)
	}
	if l.pref.Diagrams == "" && !l.kind.Diagram() {
		if n := l.diagramCount(); n > 0 {
			m = m.askDiagrams(n)
		}
	}
	return m, ""
}

// renderedDoc is the focused file document the rendered view can be opened
// over: the file viewer's, an overview split's file side, a focused preview.
func (m Model) renderedDoc() (*openFile, bool) {
	var d *openFile
	if _, sd, _, _, ok := m.splitFocus(); ok {
		d = sd
	} else if fv, ok := m.topLayer().(*fileViewer); ok {
		d = fv.openFile
	} else if _, isSplit := m.topLayer().(*splitView); !isSplit && m.filesPreview != nil && !m.filesTreeFocused {
		d = m.filesPreview
	}
	// A file's own text only: an overview is rendered already, a prose
	// review too, and D's diff has the diff's rendered view.
	if !renderable(d) {
		return nil, false
	}
	return d, true
}

// renderedLead puts [M] in front of a file view's key line when the file it
// shows can be read rendered.
func renderedLead(path, hint string) string {
	if !renderedPath(path) {
		return hint
	}
	return i18n.T("[M] rendered") + "  " + hint
}

// renderedTail is renderedLead with [M] last: for a key line whose way back
// must stay on screen when it is cut.
func renderedTail(path, hint string) string {
	if !renderedPath(path) {
		return hint
	}
	return hint + "  " + i18n.T("[M] rendered")
}

// previewRenderedLead is renderedLead for the focused preview's footer.
func (m Model) previewRenderedLead(hint string) string {
	if !renderable(m.filesPreview) {
		return hint
	}
	return renderedLead(m.filesPreview.path, hint)
}

// renderable reports whether d is a file's own text of a rendered kind.
func renderable(d *openFile) bool {
	return d != nil && d.isFile() && !d.markdown && d.diff == nil && renderedPath(d.path)
}

// docSourceText is a loaded file document's text, line N being source line N.
func docSourceText(d *openFile) (string, bool) {
	if d.p == nil || d.p.img != nil || !docLoaded(d) {
		return "", false
	}
	var b strings.Builder
	for i, ln := range d.p.lines {
		if !ln.src {
			return "", false
		}
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(ln.raw)
	}
	return b.String(), true
}

// docContext names where a document's text comes from, for the header.
func docContext(d *openFile) string {
	switch d.src.kind {
	case srcCommit:
		return shortHash(d.src.rev)
	case srcShelf:
		return i18n.T("shelf")
	case srcWorktree:
		return i18n.T("working tree")
	}
	return ""
}

// previewRenderedKey is M on a focused file document: the file rendered. It
// declines every other key, and M itself where no markdown or HTML file is
// shown (the views' own keys keep working).
func (m Model) previewRenderedKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	if msg.String() != "M" {
		return m, nil, false
	}
	d, ok := m.renderedDoc()
	if !ok {
		return m, nil, false
	}
	text, loaded := docSourceText(d)
	if !loaded {
		m.statusMsg = i18n.T("rendered view: not a text file")
		if d.p != nil && len(d.p.lines) > 0 && !d.p.lines[0].src && d.p.img == nil {
			m.statusMsg = d.p.lines[0].text // the view's own placeholder: loading, too large, …
		}
		return m, nil, true
	}
	// Where the reader is: the line cursor while it is on screen, else the
	// top line (the pager keys scroll without moving the cursor).
	_, rows, _, _ := m.activePreview()
	line := d.p.sel + 1
	if d.p.cur >= d.p.sel && d.p.cur < d.p.sel+max(rows, 1) {
		line = d.p.cur + 1
	}
	if line == 1 {
		line = 0
	}
	nm, why := m.openRenderedText(d.path, docContext(d), text, line, d)
	if why != "" {
		nm.statusMsg = why
	}
	return nm, nil, true
}

// stackFileAt is the file of a stacked pane the reader is on: the cursor's
// while the cursor is on screen, else the one at the top line (the pager keys
// scroll without moving the cursor); line is the 1-based line of that file
// there, 0 on its header. ok false before the first file.
func (p *stackPane) stackFileAt(m Model) (f streamFile, line int, ok bool) {
	at := p.stackLineAt(m)
	fi := p.stream.fileAt(at)
	if fi < 0 {
		return streamFile{}, 0, false
	}
	f = p.stream.files[fi]
	if f.shows() && at >= f.body && at < f.body+len(f.lines) {
		line = at - f.body + 1
	}
	return f, line, true
}

// stackLineAt is the stream line the reader is on (stackFileAt).
func (p *stackPane) stackLineAt(m Model) int {
	rows, _ := p.sv.geomOf(m, p)
	if p.d.p.cur >= p.d.p.sel && p.d.p.cur < p.d.p.sel+max(rows, 1) {
		return p.d.p.cur
	}
	return p.d.p.sel
}

// stackFileIndex is the index of the file the reader is on, -1 before the first.
func (p *stackPane) stackFileIndex(m Model) int { return p.stream.fileAt(p.stackLineAt(m)) }

// openRenderedStackFile is M in an overview split's STACKED file pane: the
// file the reader is on, rendered. The stream is every file one after
// another, so the view takes that file's own lines — a snapshot, like
// blame's: it follows nothing and draws no notes (the stream, not a file
// document, holds them).
func (m Model) openRenderedStackFile(p *stackPane) Model {
	f, line, ok := p.stackFileAt(m)
	switch {
	case !ok || !renderedPath(f.path):
		m.statusMsg = i18n.T("rendered view: markdown, HTML and diagram files only")
		return m
	case f.folded:
		m.statusMsg = i18n.T("rendered view: the file is folded (- unfolds it)")
		return m
	case !f.loaded:
		m.statusMsg = i18n.T("rendered view: the file is still loading")
		return m
	case !f.shows():
		m.statusMsg = i18n.T("rendered view: not a text file")
		return m
	}
	rows := make([]string, len(f.lines))
	for i, ln := range f.lines {
		if !ln.src {
			m.statusMsg = i18n.T("rendered view: not a text file")
			return m
		}
		rows[i] = ln.raw
	}
	context := ""
	if ov := p.sv.left.doc(); ov != nil && ov.ov != nil {
		if src := anchorSource(ov); src.kind == srcWorktree {
			context = i18n.T("working tree")
		} else if src.rev != "" {
			context = shortHash(src.rev)
		}
	}
	if line == 1 {
		line = 0
	}
	nm, why := m.openRenderedText(f.path, context, strings.Join(rows, "\n"), line, nil)
	if why != "" {
		nm.statusMsg = why
	} else if l, ok := nm.topLayer().(*mdDiffLayer); ok {
		l.stack = p
	}
	return nm
}

// openRenderedBlame is M in blame: the blamed file rendered.
func (m Model) openRenderedBlame(b *blameView) Model {
	if !renderedPath(b.ctx.path) {
		m.statusMsg = i18n.T("rendered view: markdown, HTML and diagram files only")
		return m
	}
	if b.loading || b.err != nil || len(b.lines) == 0 {
		m.statusMsg = i18n.T("rendered view: the file is still loading")
		return m
	}
	rows := make([]string, len(b.lines))
	for i, ln := range b.lines {
		rows[i] = ln.Content
	}
	context := i18n.T("working tree")
	if b.ctx.rev != "" {
		context = shortHash(b.ctx.rev)
	}
	nm, why := m.openRenderedText(b.ctx.path, context, strings.Join(rows, "\n"), b.sel+1, nil)
	if why != "" {
		nm.statusMsg = why
	}
	return nm
}

// refreshFile reads the document under a one-file view again: its text when
// the file was re-read (another lines slice — the check the diff's refresh
// makes), so the view follows a file that changes. A document with no text
// now (being read, deleted, too large) keeps the last text on screen; stale
// says so and takes the notes away — they name lines of a text not shown.
func (l *mdDiffLayer) refreshFile() {
	d := l.doc
	if d == nil {
		return
	}
	if d.p == nil || d.p.img != nil || !docLoaded(d) {
		l.stale = true
		return
	}
	if &d.p.lines[0] == l.docAt && len(d.p.lines) == l.docLen {
		return // read already (or found unreadable: stale stays)
	}
	l.docAt, l.docLen = &d.p.lines[0], len(d.p.lines)
	text, ok := docSourceText(d)
	if !ok || len(text) > markdown.MaxInput {
		l.stale = true // judged once per load, not once per frame
		return
	}
	l.stale = false
	if text != l.new {
		l.new = text
		l.gen++
	}
}

// fileNotes is the document's notes while the view shows its text.
func (l *mdDiffLayer) fileNotes() []agentdocs.Note {
	if l.doc == nil || l.stale {
		return nil
	}
	return l.doc.shownNotes()
}

// placeFileNotes lays the document's notes out as the viewer's boxes paneW
// wide and names the row each sits under: the last row of the block holding
// the line the note ENDS on (the viewer hangs the box under that line). The
// box is whole — there is no code under it to keep on screen.
func (l *mdDiffLayer) placeFileNotes(paneW int) map[[2]int][]noteLine {
	l.fnotes = l.fnotes[:0]
	notes := l.fileNotes()
	if len(notes) == 0 {
		return nil
	}
	innerW := paneW - noteBoxFrame
	if innerW < 8 {
		innerW = 0
	}
	boxes := map[[2]int][]noteLine{}
	total := l.lineCount(1)
	for _, n := range notes {
		if n.End < 1 || n.End > total {
			continue // a line the text does not have: nowhere to hang it
		}
		no := mdRowHolding(l.rows[1], n.End)
		if no == 0 {
			continue
		}
		boxes[[2]int{1, no}] = append(boxes[[2]int{1, no}], noteBoxLines(n, innerW, 0)...)
		l.fnotes = append(l.fnotes, mdFileNote{no: no, n: n})
	}
	return boxes
}

// fileNoteAtCursor is the first note whose lines the cursor's block holds
// (the viewer's rule: the note on the cursor's line); else the first one
// whose box hangs under the cursor's block — a note on a line that renders
// nothing (a blank, a fence) is drawn under the block before it, and must
// be in reach there.
func (l *mdDiffLayer) fileNoteAtCursor() (agentdocs.Note, bool) {
	_, from, to, ok := l.cursorLines()
	if !ok {
		return agentdocs.Note{}, false
	}
	for _, fn := range l.fnotes {
		if fn.n.Start <= to && fn.n.End >= from {
			return fn.n, true
		}
	}
	for _, fn := range l.fnotes {
		if r := l.rows[1][fn.no-1]; r.src <= to && r.srcEnd >= from {
			return fn.n, true
		}
	}
	return agentdocs.Note{}, false
}

// stepFileNote is } / {: the next / previous row carrying a note. It stays in
// this file — the viewer's walk on to the next open file would swap the
// document under the view.
func (l *mdDiffLayer) stepFileNote(m Model, dir, body int) Model {
	best := -1
	for _, fn := range l.fnotes {
		i := l.dispOf(1, fn.no)
		if i < 0 || (dir > 0 && i <= l.row) || (dir < 0 && i >= l.row) {
			continue
		}
		if best < 0 || (dir > 0 && i < best) || (dir < 0 && i > best) {
			best = i
		}
	}
	if best < 0 {
		m.statusMsg = i18n.T("no more notes")
		return m
	}
	l.row = best
	l.keep(body)
	l.reveal(body)
	return m
}

// fileNoteKey is the viewer's note keys on the cursor's block: } { step, d
// deletes (the viewer's confirm), r copies the reference, enter shows the
// whole note. d / r / enter decline where no note is.
func (l *mdDiffLayer) fileNoteKey(m Model, msg tea.KeyMsg, body int) (Model, tea.Cmd, bool) {
	if len(l.fnotes) == 0 {
		return m, nil, false
	}
	switch msg.String() {
	case "}":
		return l.stepFileNote(m, 1, body), nil, true
	case "{":
		return l.stepFileNote(m, -1, body), nil, true
	}
	n, ok := l.fileNoteAtCursor()
	if !ok {
		return m, nil, false
	}
	switch msg.String() {
	case "enter":
		return m.openFileNote(l.doc.boxNote(n)), nil, true
	case "d", "r":
		if l.doc.readOnlyNote(&n) {
			m.statusMsg = l.doc.readOnlyText()
			return m, nil, true
		}
		if msg.String() == "r" {
			return m, m.copyToClipboardCmd(i18n.T("Copied note reference %s", n.ID), agentdocs.NoteReference(n)), true
		}
		tm, cmd := m.confirmFileNoteDelete(l.doc, n)
		return tm.(Model), cmd, true
	}
	return m, nil, false
}

// updateFile is the one-file view's keys: the diff view's, less what needs
// two versions (tab, m, f, n / p, the column keys) and the diff's notes; the
// document's own notes take the viewer's keys (fileNoteKey).
func (l *mdDiffLayer) updateFile(m Model, msg tea.KeyMsg, body int) (Model, tea.Cmd) {
	if nm, cmd, done := l.fileNoteKey(m, msg, body); done {
		return nm, cmd
	}
	switch msg.String() {
	case "N":
		return l.stepFile(m, 1)
	case "P":
		return l.stepFile(m, -1)
	case "esc", "M":
		return m.popLayer(), nil
	case "?":
		return m.pushLayer(newContentPopup(i18n.T("Help — keys"), helpFor(i18n.T("Rendered file (M)"), mdFileHint()))), nil
	case "g":
		return l.toggleDiagrams(m), nil
	case "up", "k":
		l.move(-1, body)
	case "down", "j":
		l.move(1, body)
	case "pgup":
		l.move(-body, body)
	case "pgdown", " ":
		l.move(body, body)
	case "home":
		l.move(-len(l.disp), body)
	case "end":
		l.move(len(l.disp), body)
	}
	return m, nil
}

// autoRenderedDiff opens the rendered view over a diff whose load just
// landed, when [ui] rendered_diff asks for it: once per file opened (a
// reload of the same diff must not bring back a view the reader left), one
// file's diff only, and never over a landing something parked for the diff
// (a navigate, a note step). A diff that cannot be rendered stays as it is.
//
// Only a diff opened FRESH: a view reused for another file (a file step, a
// navigate, leaving a stack — mdAutoReused) is a reader already in the
// source diff, walking it; the view would take their next key, and its esc
// would throw them out of the walk. And never under something the reader is
// doing on the loading diff (a search, a selection, the . menu) or over a
// modal — an operation's question must not be replaced by the diagram one.
func (m Model) autoRenderedDiff(dv *diffView, tag string, parked bool) Model {
	if !m.cfg.UI.RenderedDiff || dv.mdAutoTag != "" {
		return m
	}
	dv.mdAutoTag = tag
	busy := dv.search.active() || dv.search.typing || dv.cs.on || dv.lsel.on || m.actionMenu != nil || m.modal != nil
	if parked || busy || dv.stk != nil || dv.compare || m.topLayer() != layer(dv) || !renderedPath(dv.title) || mddiff.KindOf(dv.title).Diagram() {
		// (a diagram file's diff stays source: the setting is about files that are TEXT)
		return m
	}
	nm, why := m.openMdDiffAs(true)
	if why == i18n.T("no changes in the rendered text") {
		nm.diffNotice = why
	}
	return nm
}

// mdAutoReused marks a diff view reused for another file: [ui] rendered_diff
// leaves it alone (autoRenderedDiff).
const mdAutoReused = "-"

// leave closes the view. A view the setting opened by itself ([ui]
// rendered_diff) stands for its diff: esc leaves both, M shows the source.
func (l *mdDiffLayer) leave(m Model, esc bool) (Model, tea.Cmd) {
	m = m.popLayer()
	if dv, ok := m.topLayer().(*diffView); ok && esc && l.auto {
		return dv.update(m, synthKey("esc"))
	}
	return m, nil
}
