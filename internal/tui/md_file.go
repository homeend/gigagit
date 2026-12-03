package tui

// The rendered view of ONE file (M in a view that shows a file without a
// diff: the file viewer, a focused preview, an overview split's file side,
// blame). The same layer as a diff's rendered view (md_diff.go) holding one
// text: one column, nothing marked, no changes to step — and no diff below,
// so no review notes. A snapshot of the text the view under it showed.
// Spec: docs/superpowers/specs/2026-12-03-md-rendered-files-design.md.

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/markdown"
	"github.com/homeend/gigagit/internal/mddiff"
	"github.com/homeend/gigagit/internal/promptstate"
)

// mdFileHint is the one-file view's key line.
func mdFileHint() string {
	return i18n.T("[g] charts  [/] find  [v] copy  [:] line  [esc] back")
}

// openRenderedText pushes the rendered view of one text, or returns why it
// cannot (a translated notice). line > 0 puts the cursor on that source line.
func (m Model) openRenderedText(path, context, text string, line int) (Model, string) {
	kind := mddiff.KindOf(path)
	switch {
	case kind == "":
		return m, i18n.T("rendered view: markdown and HTML files only")
	case len(text) > markdown.MaxInput:
		return m, i18n.T("rendered view: the file is too large")
	case len(mddiff.Parse(kind, text).Blocks) == 0:
		return m, i18n.T("rendered view: this file shows no text")
	}
	l := &mdDiffLayer{title: path, context: context, new: text, side: 1, kind: kind, file: true}
	if m.promptStore != nil {
		l.pref = m.promptStore.MdDiff()
	}
	l.dgOn = l.pref.Diagrams == promptstate.DiagramsOn
	m = m.pushLayer(l)
	if line > 0 {
		w, h := m.overlayDims()
		body := max(h-2, 1)
		l.layout(m, w, body)
		m = l.jumpTo(m, line, w, body)
	}
	if l.pref.Diagrams == "" {
		if n := mdDiagramCount(kind, "", text); n > 0 {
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
	nm, why := m.openRenderedText(d.path, docContext(d), text, line)
	if why != "" {
		nm.statusMsg = why
	}
	return nm, nil, true
}

// openRenderedBlame is M in blame: the blamed file rendered.
func (m Model) openRenderedBlame(b *blameView) Model {
	if !renderedPath(b.ctx.path) {
		m.statusMsg = i18n.T("rendered view: markdown and HTML files only")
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
	nm, why := m.openRenderedText(b.ctx.path, context, strings.Join(rows, "\n"), b.sel+1)
	if why != "" {
		nm.statusMsg = why
	}
	return nm
}

// updateFile is the one-file view's keys: the diff view's, less what needs
// two versions (tab, m, f, n / p, the column keys) and the notes.
func (l *mdDiffLayer) updateFile(m Model, msg tea.KeyMsg, body int) (Model, tea.Cmd) {
	switch msg.String() {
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
	if parked || busy || dv.stk != nil || dv.compare || m.topLayer() != layer(dv) || !renderedPath(dv.title) {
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
