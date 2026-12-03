package tui

import (
	"context"
	"fmt"
	"image"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/homeend/gigagit/internal/agentdocs"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/syntax"
	"github.com/homeend/gigagit/internal/termimg"
)

// filesViewSelectedLine returns the currently-selected content line in the
// files-view tree side, guarding all preconditions: view open, not compare
// mode, tree focused, selection in bounds, non-heading row with a path. Callers
// apply additional per-action status filters (e.g. skip deleted files for
// content-opening actions).
func (m Model) filesViewSelectedLine() (contentLine, bool) {
	if m.filesView == nil || m.inCompareMode() || !m.filesTreeFocused {
		return contentLine{}, false
	}
	vis := m.filesView.visible()
	if m.filesView.sel < 0 || m.filesView.sel >= len(vis) {
		return contentLine{}, false
	}
	l := vis[m.filesView.sel]
	if l.path == "" {
		return contentLine{}, false
	}
	return l, true
}

// viewFileRow offers "View file" in the commit files view: show the selected
// file's content AT the commit (no diff) in the right column. Available on the
// tree side of either mode — the full tree or the changed set — on a real file
// row. Compare mode is skipped (two endpoints, no single commit), and a deleted
// (D) row is skipped (the file has no content at this commit).
func (m Model) viewFileRow() (actionRow, bool) {
	l, ok := m.filesViewSelectedLine()
	if !ok || l.status == "D" {
		return actionRow{}, false
	}
	path, hash := l.path, m.lineHash(l)
	if m.inShelfFiles() {
		// Shelf mode: the frozen member bytes, not ShowFile — filesHash is empty
		// here and `git show :path` would silently preview the INDEX blob.
		ref := model.FileRef{Source: model.SourceShelf, Locator: m.filesShelfID, Path: path}
		svc, shelfID := m.svc, m.filesShelfID
		return actionRow{
			id:    "view-file",
			label: i18n.T("View file (frozen shelf content)"),
			run: func(m Model) (tea.Model, tea.Cmd) {
				return m.openPreviewSrc(fileSource{kind: srcShelf, rev: shelfID}, path, func(ctx context.Context) ([]byte, error) {
					return svc.ResolveBytes(ctx, ref)
				})
			},
		}, true
	}
	return actionRow{
		id:    "view-file",
		label: i18n.T("View file (content at this commit)"),
		run: func(m Model) (tea.Model, tea.Cmd) {
			return m.openPreview(hash, path)
		},
	}, true
}

// openExternalRow offers "Open in external editor" in the commit files view:
// resolve the selected file's content AT the commit into a read-only temp file
// and open it in $EDITOR. Same gating as viewFileRow — tree side, a real file
// row, not compare mode, and not a deleted (D) row.
func (m Model) openExternalRow() (actionRow, bool) {
	l, ok := m.filesViewSelectedLine()
	if !ok || l.status == "D" {
		return actionRow{}, false
	}
	path, hash, svc := l.path, m.lineHash(l), m.svc
	if m.inShelfFiles() {
		// Shelf mode: same INDEX-blob trap as viewFileRow — resolve the member.
		ref := model.FileRef{Source: model.SourceShelf, Locator: m.filesShelfID, Path: path}
		return actionRow{
			id:    "open-external",
			label: i18n.T("Open in external editor"),
			run: func(m Model) (tea.Model, tea.Cmd) {
				return m, m.openInEditorCmd(path, func(ctx context.Context) ([]byte, error) {
					return svc.ResolveBytes(ctx, ref)
				})
			},
		}, true
	}
	return actionRow{
		id:    "open-external",
		label: i18n.T("Open in external editor"),
		run: func(m Model) (tea.Model, tea.Cmd) {
			return m, m.openInEditorCmd(path, func(ctx context.Context) ([]byte, error) {
				return svc.ShowFile(ctx, hash, path)
			})
		},
	}, true
}

// commitsTouchingFileRow seeds the Commits feed with a path filter for the
// files-view selected file, closes the files view, and focuses Commits. Unlike
// viewFileRow/openExternalRow, deleted (D) rows are intentionally included —
// the path has history (including the deletion commit) which is exactly what
// the user wants to browse.
func (m Model) commitsTouchingFileRow() (actionRow, bool) {
	l, ok := m.filesViewSelectedLine()
	if !ok {
		return actionRow{}, false
	}
	filePath := l.path
	return actionRow{
		id:    "files-commits-touching",
		label: i18n.T("Commits touching this"),
		run: func(m Model) (tea.Model, tea.Cmd) {
			m = m.closeFilesView()
			m.commitFilter = commitFilterFields{Paths: []string{filePath}}
			m = m.focusCommitsPanel()
			return m.startFeedReload()
		},
	}, true
}

// openPreview opens the right-column content preview for path at hash and
// focuses it so the cursor scrolls the content immediately. A files-view
// transition (paired with closePreview).
func (m Model) openPreview(hash, path string) (Model, tea.Cmd) {
	svc := m.svc
	return m.openPreviewSrc(fileSource{kind: srcCommit, rev: hash}, path, func(ctx context.Context) ([]byte, error) {
		return svc.ShowFile(ctx, hash, path)
	})
}

// openPreviewSrc is the source-agnostic preview open: a fresh document for
// path at src, whose tag gates stale results; load resolves the bytes off
// the UI thread. Backs both the commit preview (ShowFile) and the
// shelf-member preview (ResolveBytes).
func (m Model) openPreviewSrc(src fileSource, path string, load func(context.Context) ([]byte, error)) (Model, tea.Cmd) {
	m = m.dropConsole() // one right-column owner at a time; the session keeps running
	d := m.openFiles.find(m.currentWorktree, docKey(src, path))
	reused := d != nil
	if reused {
		m = m.detachDoc(d)
		d.dropWayBack() // a preview is not an overview's file
	} else {
		d = m.newOpenFile(src, path)
	}
	if m.filesPreview != d {
		m = m.releasePreview()
	}
	m.filesPreview = d
	m.filesTreeFocused = false // land in the preview to scroll
	m = m.registerDoc(d)
	if reused && src.kind != srcWorktree && docLoaded(d) {
		return m, nil // a commit's or a shelf's bytes never change: nothing to load
	}
	if reused {
		d.keepPlace()
	}
	return m, m.loadDocWith(d, load)
}

// fileContentMsg carries a previewed file's content lines, tagged so a stale load
// (the user opened another file) is dropped.
type fileContentMsg struct {
	slotStamp // the slot it was asked from (slot_msg.go)
	tag       string
	lines     []contentLine
	err       error
	// later is set when the lines came plain and their colours are owed (a
	// big file asked with TokDefer): the document asks for them after its
	// fill (docTokCmd).
	later *tokLater
	// img is set when the file is an image (PNG/JPEG/GIF): lines then hold
	// only the info line, and the document fits the cells to its box.
	img image.Image
	// disk is the file's stat taken just before the read (a working-tree
	// document's load only; zero otherwise).
	disk diskStat
	// reload marks a watch reload: the fill keeps the reader's place.
	reload bool
	// loadNo is the document's fill count when this load started, plus one
	// (0 = not a document load): a fill that finds another one landed since
	// keeps its place.
	loadNo int
}

// loadFileContentSrcCmd resolves a preview's bytes via load and splits them
// into content lines off the UI thread — lexing them there too (chroma costs
// ~1 s at domain.MaxSyntaxBytes, which must never land on the UI thread).
// path picks the lexer; hl is the Service's Highlighter (its [ui] diff_syntax
// switch, its store shared with every other view of the same bytes; nil =
// plain).
func loadFileContentSrcCmd(tag, path string, hl *domain.Highlighter, mode domain.TokMode, load func(context.Context) ([]byte, error)) tea.Cmd {
	return func() tea.Msg {
		data, err := load(context.Background())
		if err != nil {
			return fileContentMsg{tag: tag, err: err} // stamped by loadDocWith
		}
		if len(data) > domain.MaxDiffBytes {
			return fileContentMsg{tag: tag, lines: []contentLine{{text: i18n.T("(file too large to preview)")}}} // stamped by loadDocWith
		}
		// A binary file is never shown as text: its bytes would cost a
		// wrap layout per frame (an 11 KB "line" of a JPEG took 600 ms a
		// render) and carry C1 controls the terminal may act on. An image
		// is decoded and drawn as cells instead; anything else is named.
		if domain.IsBinary(data) {
			if img, kind, err := termimg.Decode(data); err == nil {
				b := img.Bounds()
				info := i18n.T("(%s image %d×%d, %s)", kind, b.Dx(), b.Dy(), fmtBytes(len(data)))
				// The working copy is bounded (a screen is at most a few
				// hundred cells wide): every re-fit samples it, not the photo.
				return fileContentMsg{tag: tag, lines: []contentLine{{text: info}}, img: termimg.Shrink(img, previewImagePx, previewImagePx)} // stamped by loadDocWith
			}
			return fileContentMsg{tag: tag, lines: []contentLine{{text: i18n.T("(binary file, %s — not shown)", fmtBytes(len(data)))}}} // stamped by loadDocWith
		}
		runs, _ := hl.Content(context.Background(), path, data, mode)
		msg := fileContentMsg{tag: tag, lines: fileContentLinesTok(data, runs.Tok)} // stamped by loadDocWith
		if runs.Pending {
			msg.later = &tokLater{path: path, data: data, sum: runs.Sum}
		}
		return msg
	}
}

// tokLater is a text shown before its colours: the bytes to colour (with
// TokOnly) under path's grammar, and the sum they belong to.
type tokLater struct {
	path string
	data []byte
	sum  string
}

// docTokMsg carries a document's late colours: tag + sum say which shown
// bytes they belong to (a document refilled meanwhile drops them).
type docTokMsg struct {
	tag, sum string
	lines    []contentLine // the text's lines with their masks, built off the UI thread
	err      error
}

// docTokCmd asks for document d's owed colours (later; nil = none owed),
// cancelling whatever colouring d still waited for: a refill, a close.
func (m Model) docTokCmd(d *openFile, later *tokLater) tea.Cmd {
	d.cancelTok()
	if later == nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.tokCancel, d.tokSum = cancel, later.sum
	hl, tag := m.svc.Highlighter(), d.tag
	return func() tea.Msg {
		runs, err := hl.Content(ctx, later.path, later.data, domain.TokOnly)
		if err != nil {
			return docTokMsg{tag: tag, sum: later.sum, err: err}
		}
		return docTokMsg{tag: tag, sum: later.sum, lines: fileContentLinesTok(later.data, runs.Tok)}
	}
}

// applyTokens lays late colours onto the document's lines: only when they
// are of the very bytes shown, line for line (the text never changes —
// colouring is a mask over it).
func (d *openFile) applyTokens(msg docTokMsg) {
	if msg.err != nil || msg.sum == "" || msg.sum != d.tokSum {
		return
	}
	d.tokCancel, d.tokSum = nil, ""
	lines := msg.lines
	if len(lines) != len(d.p.lines) {
		return
	}
	for i := range lines {
		if d.p.lines[i].src && d.p.lines[i].raw == lines[i].raw {
			d.p.lines[i].cls = lines[i].cls
		}
	}
}

// cancelTok stops the colouring the document still waits for (nil-safe).
func (d *openFile) cancelTok() {
	if d != nil && d.tokCancel != nil {
		d.tokCancel()
	}
	if d != nil {
		d.tokCancel, d.tokSum = nil, ""
	}
}

// releasePreview stops the colouring of the files view's preview as it leaves
// the screen for good (replaced, the view closing) — unless it lives on as an
// open file (ctrl+] backgrounded it), whose colours are still wanted.
func (m Model) releasePreview() Model {
	if d := m.filesPreview; d != nil && !d.backgrounded {
		d.closeTok()
	}
	return m
}

// closeTok stops everything a closing document still colours: its text's
// colours and its diff's.
func (d *openFile) closeTok() {
	d.cancelTok()
	d.cancelDiffTok()
}

// loadMarkdownSrcCmd reads a markdown document via load and lays it out as
// rendered rows (the PR body renderer) off the UI thread.
func loadMarkdownSrcCmd(tag string, load func(context.Context) ([]byte, error)) tea.Cmd {
	return func() tea.Msg {
		data, err := load(context.Background())
		if err != nil {
			return fileContentMsg{tag: tag, err: err} // stamped by loadDocWith
		}
		return fileContentMsg{tag: tag, lines: prMarkdownLines(string(data), "")} // stamped by loadDocWith
	}
}

// previewImagePx bounds the working copy of a previewed image (each side):
// wider than any terminal's cell count, small enough that a fit is cheap.
const previewImagePx = 1024

// fmtBytes is a byte count for a placeholder: "597.0 KB", "1.2 MB", "312 B".
func fmtBytes(n int) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// fileContentLines splits raw file bytes into one contentLine per line, expanding
// tabs so width math and alignment behave.
func fileContentLines(data []byte) []contentLine {
	return fileContentLinesTok(data, nil)
}

// fileContentLinesTok is fileContentLines with an optional class mask: tok is
// syntax.Lex's output over the SAME bytes (index = source line−1), and each
// line's mask is built by the very normalization that produces its text, so
// the two can never drift. tok nil is the plain path, byte-identical to what
// fileContentLines produced before the mask existed
// (TestFileContentLinesPlainPathUnchanged pins it).
func fileContentLinesTok(data []byte, tok [][]syntax.Tok) []contentLine {
	// Normalize FIRST, then trim: trimming "\n" off "b\r\n" leaves a "\r"
	// that normalizes to a phantom blank last line.
	s := strings.TrimRight(normalizeLineBreaks(string(data)), "\n")
	if s == "" {
		return []contentLine{{text: i18n.T("(empty file)")}}
	}
	// Line-break normalization BEFORE the C0 sweep: CRLF collapses to one
	// break, a lone \r becomes one (web-pasted commit bodies separate their
	// paragraphs with bare \r\r — dropping the \r would glue the words
	// together). sanitizeForDisplay then expands tabs and strips whatever
	// controls remain, so a \r can never reach the terminal, where it jumps
	// to column 0 and overwrites the popup's own border (invisible to width
	// math — the error_popup.go story).
	// The RAW line (post-normalize, PRE-sanitize) is what Copy puts on the
	// clipboard and what the class mask is derived from — token offsets are
	// rune indices into it, and only it knows which runes the sweep expanded
	// (a tab) or dropped (a control). Split it once and zip.
	raw := strings.Split(s, "\n")
	parts := strings.Split(sanitizeForDisplay(s), "\n")
	out := make([]contentLine, len(parts))
	for i, ln := range parts {
		out[i] = contentLine{text: ln, src: true}
		if i < len(raw) {
			out[i].raw = raw[i]
		}
	}
	if tok == nil {
		return out
	}
	for i := range out {
		if i >= len(raw) {
			break
		}
		out[i].cls = displayCls(raw[i], tokAt(tok, i+1))
	}
	return out
}

// displayCls is sanitizeForDisplay's per-rune map expressed as a class mask:
// one entry per rune it KEEPS, four for a tab (its fixed 4-space expansion),
// none for a dropped control. The result therefore has exactly one class per
// display rune of sanitizeForDisplay(raw).
func displayCls(raw string, toks []syntax.Tok) []syntax.Class {
	runes := []rune(raw)
	classes := classMask(len(runes), toks)
	out := make([]syntax.Class, 0, len(runes))
	for i, r := range runes {
		switch {
		case r == '\t':
			out = append(out, classes[i], classes[i], classes[i], classes[i])
		case dropForDisplay(r):
			// dropped by sanitizeForDisplay: no display rune, no class
		default:
			out = append(out, classes[i])
		}
	}
	return out
}

// normalizeLineBreaks maps CRLF and bare-CR line endings to \n.
func normalizeLineBreaks(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// filePreviewRowsCap is how many content lines the preview window shows right
// now; it mirrors renderFilePreview's math (border 2 + title = 3 — the keys
// are the bottom bar's) so the pager clamp in the move handler agrees with
// what is actually rendered.
func (m Model) filePreviewRowsCap() int {
	rowsCap := m.layout().boxH[panelCommits] - 3
	if rowsCap < 1 {
		rowsCap = 1
	}
	return rowsCap
}

// previewClamp clamps a pager top-line index to [0, maxTop]. maxTop keeps the
// last screenful in view (n-rowsCap); wrapped rows have variable height, so wrap
// mode falls back to "scroll until the last line reaches the top" (n-1).
func previewClamp(top, n, rowsCap int, mode dispMode) int {
	maxTop := n - rowsCap
	if mode == modeWrap {
		maxTop = n - 1
	}
	if maxTop < 0 {
		maxTop = 0
	}
	if top > maxTop {
		top = maxTop
	}
	if top < 0 {
		top = 0
	}
	return top
}

// filePreviewInnerW mirrors renderFilePreview's innerW (border 2 + horizontal
// padding 2), so the search's horizontal pan agrees with what is rendered.
func (m Model) filePreviewInnerW() int {
	n := m.layout().rightW - 4
	if n < 1 {
		n = 1
	}
	return n
}

// previewSearchLines is every preview line's display text. contentLine.text is
// already sanitized (fileContentLines drops control runes and expands tabs), so
// a hit's rune offsets index the class mask and the window slices directly.
func previewSearchLines(p *contentPopup) []searchLine {
	out := make([]searchLine, len(p.lines))
	for i, l := range p.lines {
		out[i] = searchLine{row: i, side: 0, text: l.text}
	}
	return out
}

// searchPos is where ] and [ measure from, in the shape diffView.searchPos and
// blameView.searchPos already use: the current hit while the LINE CURSOR still
// sits on its row (so a second ] steps OFF it), else the head of a row.
//
// Which row is the preview's own wrinkle, because it is BOTH a pager and a
// cursor: ↑/↓, the wheel and the page keys scroll p.sel without moving p.cur,
// so anchoring on the cursor unconditionally would search from far off screen
// — page to line 500, press /, and the first hit would be back at the top.
// The anchor is therefore the cursor while it is inside the window
// [sel, sel+rowsCap), and the top visible line otherwise: either way, the
// search starts from what the user is looking at.
func (p *contentPopup) searchPos(rowsCap int) searchPos {
	if p.search.cur >= 0 && p.search.cur < len(p.search.hits) {
		if h := p.search.hits[p.search.cur]; h.row == p.cur {
			return searchPos{row: h.row, side: h.side, col: h.start}
		}
	}
	if rowsCap < 1 {
		rowsCap = 1
	}
	row := p.sel
	if p.cur >= p.sel && p.cur < p.sel+rowsCap {
		row = p.cur
	}
	return searchPos{row: row, side: 0, col: -1}
}

// snapHit scrolls the pager so the current hit is visible, moving as little as
// possible: a hit above the window becomes the top line, one below it becomes
// the last. The cursor lands on the hit row too, so ]/[ step from there. In
// scroll mode the columns are panned to as well.
func (p *contentPopup) snapHit(rowsCap, innerW int) {
	if p.search.cur < 0 || p.search.cur >= len(p.search.hits) {
		return
	}
	h := p.search.hits[p.search.cur]
	// The hit LANDS the cursor (spec §4.7), so ]/[ and the next search step
	// measure from where the user is actually looking.
	p.cur = h.row
	p.ensureCursorVisible(rowsCap)
	if p.mode == modeScroll && h.row < len(p.lines) {
		cs, ce := hitCols(p.lines[h.row].text, h)
		p.hscroll = panFor(p.hscroll, innerW, cs, ce)
	}
}

// renderFilePreview draws the file content as the right column (replacing the
// Commits panel) while a preview is open. Window-then-build (a file can be large);
// the border follows focus.
func (m Model) renderFilePreview(boxW, boxH int) string {
	return m.renderPreviewBox(m.filesPreview.p, i18n.T("View %s", m.filesPreview.path), boxW, boxH, !m.filesTreeFocused, false)
}

// previewRowMark is the anchor band / cursor band / selection stripe a
// preview row wears, in that order bottom to top (marked false = none). The stripe REPLACES the band on the cursor row —
// the stripe is the row (spec §4.7). An image row wears neither: its
// decorator paints every cell with its own colours, which would cancel the
// band after the first cell, and there is nothing to select on it.
func previewRowMark(p *contentPopup, row int, cursorOff bool, l contentLine, band bandKind) (lipgloss.Style, bool) {
	var rowStyle lipgloss.Style
	if l.cells != nil {
		return rowStyle, false
	}
	marked := false
	switch band { // under the cursor and the selection: both stay readable on it
	case bandCurrent:
		rowStyle, marked = st().anchorBandCur, true
	case bandOther:
		rowStyle, marked = st().anchorBand, true
	}
	if row == p.cur && !cursorOff {
		rowStyle, marked = st().diffCursorRow, true
	}
	if p.lsel.contains(row, p.cur) {
		rowStyle, marked = st().selectionStyle(rowStyle), true
	}
	return rowStyle, marked
}

// previewBoxOpts is how a preview box is drawn: focused (the lit border),
// viewer (the full-screen viewer's reading column, hint row and title-line
// status) and cursorOff (no cursor row — an unfocused split pane).
type previewBoxOpts struct {
	focused, viewer, cursorOff bool
	// single: the box shows one file alone (the full-screen viewer, the files
	// view's preview) — its text takes [ui] file_width (previewColumn).
	single bool
	// sw is the title's file | diff switch (split_diff.go); "" = none.
	sw string
}

// renderPreviewBox draws one file preview as a bordered box: title, the
// windowed lines (cursor band, selection stripe, search emphasis, syntax
// classes) and the hint line. The files view's right column and the
// full-screen fileViewer both draw through it, so they cannot drift apart.
func (m Model) renderPreviewBox(p *contentPopup, title string, boxW, boxH int, focused, viewer bool) string {
	return m.renderPreviewBoxOpts(p, title, boxW, boxH, previewBoxOpts{focused: focused, viewer: viewer, single: true})
}

// renderPreviewBoxOpts is renderPreviewBox with every drawing choice explicit.
func (m Model) renderPreviewBoxOpts(p *contentPopup, title string, boxW, boxH int, o previewBoxOpts) string {
	focused, viewer := o.focused, o.viewer
	contentH := boxH - 2 // top/bottom border
	if contentH < 1 {
		contentH = 1
	}
	innerW := boxW - 4 // border (2) + horizontal padding (2)
	if innerW < 1 {
		innerW = 1
	}
	// A prose document in the full-screen viewer (an AI review, a result)
	// lays out in the centred reading column, one file's code in the centred
	// [ui] file_width column (reading_width.go); frameW is the frame's own
	// width, which every finished line is padded back to.
	frameW := innerW
	innerW, margin := m.previewColumn(p, innerW, viewer, o.single)
	// The title line, and — in the full-screen viewer only, which has no
	// bottom bar under it — a hint line. In the files view the keys are the
	// app's bottom bar's (footerOverride).
	rowsCap := contentH - 1
	if viewer {
		rowsCap--
	}
	if rowsCap < 1 {
		rowsCap = 1
	}

	// The preview is a pager: p.sel is the TOP visible line, not a cursor, so every
	// ↑/↓ scrolls the viewport by one. The line cursor (p.cur) is a SEPARATE index
	// that alt+↑/↓ walks — it never anchors the window; movePreviewCursor scrolls
	// p.sel itself when the cursor would leave it. Top-anchor the window
	// (anchor 0) so renderWindow can't re-center the slice and re-introduce the
	// dead zone.
	p.fitImage(innerW, rowsCap) // an image document: its cells for this box
	if d := m.previewDoc(p); d != nil && d.ov != nil && (d.ov.w != innerW || d.ov.mode != p.mode) && docLoaded(d) {
		d.layOut(rowsCap, innerW) // the frame's width or view changed: gg wraps an overview itself
	}
	vis := p.lines
	// An annotated file: its notes are VIRTUAL rows — never in p.lines, so
	// every line index (cursor, selection, search hit) stays a file line —
	// and its lines give up noteGutterW columns for the range mark.
	var notes []agentdocs.Note
	var bands []anchorBand // an overview's anchors in the file it opened
	gut, boxH, curB := 0, 0, -1
	boxNote := func(n agentdocs.Note) agentdocs.Note { return n }
	var dd *docDiff // the review diff's rows (split_diff.go): notes, bands and the gutter on rows
	cursorOff := m.cursorStyle() == "off" || o.cursorOff
	if d := m.previewDoc(p); d != nil && d.diff != nil && d.diff.p == p {
		if d.diff.notice == "" {
			dd = d.diff
		} else {
			cursorOff = true // a notice is no row to stand on
		}
	}
	if d := m.previewDoc(p); d != nil && d.gutterW() > 0 {
		boxNote = d.boxNote // a stack's notes name their file's lines
		boxH = noteBoxMaxRows(rowsCap)
		notes, gut = d.shownNotes(), d.gutterW()
		bands = d.bands()
		curB = d.curBand(bands)
		if dd != nil {
			notes, bands = d.rowNotes(), d.rowBands()
			curB = d.rowCurBand(bands)
		}
		d.noteW, d.noteH = max(innerW-gut, 4), noteBoxMaxRows(rowsCap)
	}
	// A load or a re-layout replaced the lines the mode indexed: paint no
	// selection, but leave the mode to the next key (previewCharKey ends it,
	// swallows that key and says why) — a render cannot say anything.
	csOn := p.cs.on && !p.previewCharStale()
	start := p.clampTop(p.sel, rowsCap)
	wr := make([]winRow, 0, rowsCap)
	for row := start; row < len(vis) && len(wr) < rowsCap; row++ {
		l := vis[row]
		r := winRow{text: l.text, cls: l.cls}
		if l.cells != nil {
			r.decorate = imageRowDecorator(l.cells)
		}
		// The preview rows carry no prefix, so winRow.style IS the body style —
		// no winRow.body needed here, and reverse video correctly drops the
		// class mask on a stripe that inverts (per-token foregrounds would
		// become per-token backgrounds).
		//
		// [ui] diff_cursor governs the preview cursor too; "number" falls back
		// to the band, because there is no gutter to carry a number.
		kind := bandKindAt(bands, curB, row+1)
		if dd != nil {
			dr := dd.rows[row]
			if rowStyle, marked := diffRowStyle(p, row, cursorOff, l, dr, kind); marked {
				r.style = rowStyle
			}
			if dr.words != nil {
				r.emph = append([]emphLevel(nil), dr.words...)
			}
		} else if rowStyle, marked := previewRowMark(p, row, cursorOff, l, kind); marked {
			r.style = rowStyle
		}
		if p.search.active() {
			if hs := p.search.hitsOn(row, 0); len(hs) > 0 {
				r.emph = overlayHits(r.emph, 0, len([]rune(l.text)), hs)
			}
		}
		if csOn && l.cells == nil { // the copy mode's stripe and cursor
			if r.text = charRoom(p.cs, row, r.text); r.text != l.text {
				r.cls = nil // the empty row's blank cursor cell has no class
			}
			r.emph = p.previewCharEmph(r.emph, row, r.text)
		}
		noted := false // the range mark: this line is under a note
		for _, n := range notes {
			if n.Start <= row+1 && row+1 <= n.End {
				noted = true
				break
			}
		}
		r.prefix = gutterMark(kind, noted)
		if dd != nil { // the range mark's two columns, then the row's number and sign
			r.prefix = padRight(r.prefix, noteGutterW) + diffNum(dd.rows[row], dd.numW)
		}
		wr = append(wr, r)
		for _, n := range notes {
			if n.End == row+1 {
				for _, nl := range noteBoxLines(boxNote(n), innerW-gut-noteBoxFrame, boxH) {
					wr = append(wr, fileNoteRow(nl, innerW, gut))
				}
			}
		}
	}

	// Right-aligned on the title line: the search badge, and — with no hint
	// line to carry it — where the window is in the file.
	right := p.jump.badge()
	if right == "" {
		right = p.search.badge()
	}
	if !viewer && len(vis) > rowsCap {
		right = strings.TrimSpace(right + "  " + fmt.Sprintf("%d/%d", start+1, len(vis)))
	}
	if viewer && m.statusMsg != "" && !m.running && m.statusMsg != m.stickyMsg {
		// The full-screen viewer covers the status bar: a message for the user
		// (a missing anchor, a copy, a dismissed note) sits on the title line
		// until the next key clears it.
		right = strings.TrimSpace(m.statusMsg + "  " + right)
	}
	if o.sw != "" { // the file | diff switch ends the title line
		right = strings.TrimSpace(right + "  " + o.sw)
	}
	lines := make([]string, 0, contentH)
	lines = append(lines, titleWithRight(title, right, innerW, true))
	if len(vis) == 0 {
		lines = append(lines, padRight(truncate(i18n.T("  (empty)"), innerW), innerW))
	} else {
		p.panW = innerW - gut
		win := renderWindow(wr, winOpts{w: innerW, h: rowsCap, mode: p.mode, anchor: 0, hscroll: p.hscroll, charWrap: !p.prose, prefixW: gut})
		lines = append(lines, win...)
	}
	if !viewer {
		for len(lines) < contentH {
			lines = append(lines, padRight("", innerW))
		}
		centreBlock(lines, margin, frameW)
		if codeCol := !p.prose && innerW < frameW; codeCol { // the title keeps the frame, as below
			lines[0] = titleWithRight(title, right, frameW, true)
		}
		style := st().bluredPanel
		if focused {
			style = st().focusedPanel
		}
		return style.Render(strings.Join(lines, "\n"))
	}
	for len(lines) < contentH-1 {
		lines = append(lines, padRight("", innerW))
	}
	// The EXITS lead, then the new keys: the hint is truncated to innerW, at a
	// 100-column terminal (innerW 63) only the first ~57 columns survive, and a
	// file opened from an overview puts [bksp] back, the anchors and D before
	// all of it — the scroll/view keys the arrow keys already teach go last.
	pan := true // the base hints end in [←/→] pan when it fits (panHint)
	hint := i18n.T("%d/%d  [esc] close  [alt+↑↓] cursor  [spc] mark  [/] find  [:] line  [↑/↓] scroll  [ctrl+w] view", start+1, len(vis))
	if viewer { // the full-screen viewer can also step aside, keeping the file open
		hint = i18n.T("%d/%d  [esc] close  [ctrl+]] background  [alt+↑↓] cursor  [spc] mark  [/] find  [:] line  [↑/↓] scroll  [ctrl+w] view", start+1, len(vis))
	}
	if d, ok := m.focusedDoc(); ok && d.shownP() == p && d.backgrounded { // esc steps aside, X closes
		hint = i18n.T("%d/%d  [esc] background  [X] close  [alt+↑↓] cursor  [spc] mark  [/] find  [:] line  [↑/↓] scroll  [ctrl+w] view", start+1, len(vis))
	}
	if d := m.previewDoc(p); d != nil && d.ov != nil {
		hint = i18n.T("%d/%d  [tab] next  [enter] open  [r] reference  [esc] background  [X] close  [/] find  [↑/↓] scroll  [ctrl+w] view", start+1, len(vis))
		if d.ov != nil && d.ov.plain {
			hint = i18n.T("[y] copy  [esc] background  [X] close  [/] find  [↑/↓] scroll  [ctrl+w] view")
		}
	}
	if viewer {
		if p.extraHint != "" {
			hint = p.extraHint + "  " + hint
		}
	}
	if d := m.previewDoc(p); d != nil && len(d.shownNotes()) > 0 {
		// An annotated file's own hint: the note keys, then the two exits —
		// all inside an 80-column viewer — and the everyday keys last.
		pan = false
		hint = i18n.T("%d/%d  [}/{] notes  [d] dismiss  [r] reference  [esc] background  [X] close  [enter] full note  [alt+↑↓] cursor  [/] find  [:] line  [↑/↓] scroll", start+1, len(vis))
	}
	if p.lsel.on {
		pan = false
		hint = i18n.T("%d/%d  [space] mark end  [enter] copy  [esc] unmark  [alt+↑↓] extend", start+1, len(vis))
	}
	if p.cs.on {
		pan = false
		hint = charSelHint(p.cs, p.csRows)
	}
	if d := m.previewDoc(p); renderable(d) && !p.cs.on && !p.lsel.on {
		hint = renderedLead(d.path, hint)
	}
	if d := m.previewDoc(p); d != nil && d.from != nil && !p.cs.on { // the mode is modal: both keys wait
		lead := i18n.T("[bksp] back")
		if d.bands() != nil {
			lead += "  " + i18n.T("[n/p] anchors")
		}
		if m.canFlip(d) {
			lead += "  " + diffHint(d)
		}
		hint = lead + "  " + hint // the way back to the overview leads
	}
	fit := func(w int) string {
		if pan {
			return panHint(hint, w)
		}
		return hint
	}
	lines = append(lines, padRight(truncate(fit(innerW), innerW), innerW))
	centreBlock(lines, margin, frameW)
	// One file's code in a narrow [ui] file_width column: its title and keys
	// keep the frame's width, so a narrow column never cuts the way out.
	// (Prose keeps them in its reading column, which is never that narrow.)
	if codeCol := !p.prose && innerW < frameW; codeCol {
		lines[0] = titleWithRight(title, right, frameW, true)
		lines[len(lines)-1] = padRight(truncate(fit(frameW), frameW), frameW)
	}

	style := st().bluredPanel
	if focused {
		style = st().focusedPanel
	}
	return style.Render(strings.Join(lines, "\n"))
}

// titleWithRight is a box's title line with right right-aligned after it.
// A title naming a file (isPath) loses its middle, never the file name; any
// other title (a commit subject, a count) is cut at its end.
func titleWithRight(title, right string, innerW int, isPath bool) string {
	cut := truncate
	if isPath {
		cut = elidePath
	}
	if right == "" {
		return padRight(cut(title, innerW), innerW)
	}
	avail := innerW - lipgloss.Width(right) - 2
	if avail < 1 {
		return padRight(truncate(right, innerW), innerW)
	}
	return padRight(padRight(cut(title, avail), avail)+"  "+right, innerW)
}
