package tui

import (
	"io"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/agentdocs"
)

// notedMd is a markdown document in the viewer, the way an agent's note
// finds it: registered, on the working tree.
func notedMd(t *testing.T, text string) (Model, *fileViewer) {
	t.Helper()
	m := loadedNavModel(t)
	d := newOpenFile(fileSource{kind: srcWorktree}, "doc.md")
	d.fill(fileContentMsg{lines: fileContentLinesTok([]byte(text), nil)}, 10, 80)
	m.adoptDoc(d)
	m.openFiles.touch(m.currentWorktree, d, m.docShown)
	fv := &fileViewer{openFile: d}
	return m.pushLayer(fv), fv
}

const mdNotedSample = "# Title\n\nFirst paragraph\nof two lines.\n\n- one\n- two\n\nLast words.\n"

func TestRenderedFileDrawsTheDocumentsNotes(t *testing.T) {
	t.Parallel()
	m, fv := notedMd(t, mdNotedSample)
	if _, err := fv.addNote(3, 4, "watch this paragraph", "because", "agent"); err != nil {
		t.Fatal(err)
	}
	if _, err := fv.addNote(7, 7, "second item", "", "agent"); err != nil {
		t.Fatal(err)
	}
	m, l := renderedOver(t, m, fv)
	screen := mdScreen(m, l)
	at := func(sub string) int {
		for i, ln := range screen {
			if strings.Contains(ln, sub) {
				return i
			}
		}
		t.Fatalf("no %q on screen:\n%s", sub, strings.Join(screen, "\n"))
		return -1
	}
	// each box under its block, in file order, and before the next block
	if !(at("of two lines.") < at("watch this paragraph") && at("watch this paragraph") < at("one") &&
		at("two") < at("second item") && at("second item") < at("Last words.")) {
		t.Fatalf("the boxes are not under their blocks:\n%s", strings.Join(screen, "\n"))
	}
	if got := strings.TrimSpace(screen[len(screen)-1]); got != mdFileNoteHint() {
		t.Errorf("hint: %q", got)
	}
	// } { walk the notes and stay in the file
	m = mdKey(m, l, "}")
	if got := l.cursorLabel(); got != "lines 3–4" {
		t.Fatalf("} put the cursor on %q", got)
	}
	m = mdKey(m, l, "}")
	if got := l.cursorLabel(); got != "line 7" {
		t.Fatalf("second } put the cursor on %q", got)
	}
	m = mdKey(m, l, "}")
	if l.cursorLabel() != "line 7" || m.statusMsg == "" || m.topLayer() != layer(l) {
		t.Fatalf("} past the last note: %q status %q top %T", l.cursorLabel(), m.statusMsg, m.topLayer())
	}
	m = mdKey(m, l, "{")
	if got := l.cursorLabel(); got != "lines 3–4" {
		t.Fatalf("{ put the cursor on %q", got)
	}
}

func TestRenderedFileNoteKeysAreTheViewers(t *testing.T) {
	t.Parallel()
	m, fv := notedMd(t, mdNotedSample)
	copied := new(string)
	m.clipWrite = func(_ io.Writer, s string) (string, error) { *copied = s; return "fake", nil }
	np, err := fv.addNote(3, 4, "watch this paragraph", "because", "agent")
	if err != nil {
		t.Fatal(err)
	}
	n := *np
	m, l := renderedOver(t, m, fv)
	// on the heading: no note there, the keys decline
	for _, k := range []string{"d", "r", "enter"} {
		nm, cmd := l.update(m, keyMsg(k))
		if cmd != nil || nm.modal != nil || nm.topLayer() != layer(l) {
			t.Fatalf("%s acted on a row that carries no note", k)
		}
	}
	m = mdKey(m, l, "}")
	nm, cmd := l.update(m, keyMsg("r"))
	m = pumpAll(t, nm, cmd)
	if want := agentdocs.NoteReference(n); *copied != want {
		t.Fatalf("copied %q, want %q", *copied, want)
	}
	m, _ = l.update(m, keyMsg("enter"))
	cp, ok := m.topLayer().(*contentPopup)
	if !ok || !strings.Contains(cp.lines[0].text, "watch this paragraph") {
		t.Fatalf("enter opened %T", m.topLayer())
	}
	m = m.popLayer()
	m, _ = l.update(m, keyMsg("d"))
	if m.modal == nil || m.modal.req.ID != "session-note-delete" || len(fv.notes) != 1 {
		t.Fatalf("d did not ask: modal=%v notes=%d", m.modal != nil, len(fv.notes))
	}
	tm, _ := m.modal.onResolve(m, "Delete")
	m = tm.(Model)
	if m.topLayer() != layer(l) {
		t.Fatalf("the delete left %T on top", m.topLayer())
	}
	screen := strings.Join(mdScreen(m, l), "\n")
	if strings.Contains(screen, "watch this paragraph") || len(l.fnotes) != 0 {
		t.Fatalf("the deleted note is still drawn:\n%s", screen)
	}
	if !strings.Contains(screen, mdFileHint()) {
		t.Errorf("the key line kept the note keys:\n%s", screen)
	}
}

// A file read again under the view is rendered again, and the cursor stays
// on its source line; a file with no text now keeps the last one and says so.
func TestRenderedFileFollowsTheDocument(t *testing.T) {
	t.Parallel()
	m, fv := notedMd(t, mdNotedSample)
	if _, err := fv.addNote(9, 9, "the end", "", "agent"); err != nil {
		t.Fatal(err)
	}
	m, l := renderedOver(t, m, fv)
	m = l.jumpTo(m, 9, 100, 20)
	if got := l.cursorLabel(); got != "line 9" {
		t.Fatalf("cursor on %q", got)
	}
	// the same file with two lines more above the cursor's block
	changed := "# Title\n\nA new paragraph.\n\nFirst paragraph\nof two lines.\n\n- one\n- two\n\nLast words.\n"
	fv.docs.Align(fv.root, fv.path, strings.Split(strings.TrimSuffix(changed, "\n"), "\n"))
	fv.fill(fileContentMsg{lines: fileContentLinesTok([]byte(changed), nil), reload: true}, 10, 80)
	screen := strings.Join(mdScreen(m, l), "\n")
	if !strings.Contains(screen, "A new paragraph.") {
		t.Fatalf("the view did not follow the file:\n%s", screen)
	}
	if strings.Contains(screen, "showing the last text") {
		t.Fatalf("a followed file is called stale:\n%s", screen)
	}
	if len(l.fnotes) != 1 || l.fnotes[0].n.Start != 11 || !strings.Contains(screen, "the end") {
		t.Fatalf("the note did not move with its line: %+v\n%s", l.fnotes, screen)
	}
	// the cursor: the row laid out from the line the old cursor line is now…
	// the view only knows line numbers, so it stays on line 9 ("- two")
	if got := l.cursorLabel(); got != "line 9" {
		t.Fatalf("after the reload the cursor is on %q", got)
	}
	// the file is gone: the last text stays, without its notes
	fv.fill(fileContentMsg{lines: []contentLine{{text: "(deleted)"}}, reload: true}, 10, 80)
	screen = strings.Join(mdScreen(m, l), "\n")
	if !strings.Contains(screen, "A new paragraph.") || !strings.Contains(screen, "showing the last text") {
		t.Fatalf("a file without text now:\n%s", screen)
	}
	if strings.Contains(screen, "the end") || len(l.fnotes) != 0 {
		t.Fatalf("notes drawn over a text the document no longer shows:\n%s", screen)
	}
	// and back
	fv.fill(fileContentMsg{lines: fileContentLinesTok([]byte(mdNotedSample), nil), reload: true}, 10, 80)
	screen = strings.Join(mdScreen(m, l), "\n")
	if strings.Contains(screen, "A new paragraph.") || strings.Contains(screen, "showing the last text") {
		t.Fatalf("the file came back:\n%s", screen)
	}
}

// A selection waits: the rows under it are not laid out again.
func TestRenderedFileSelectionWaitsForTheReload(t *testing.T) {
	t.Parallel()
	m, fv := notedMd(t, mdNotedSample)
	m, l := renderedOver(t, m, fv)
	m = mdKey(m, l, "v")
	if !l.cs.on {
		t.Skip("no selection mode here")
	}
	fv.fill(fileContentMsg{lines: fileContentLinesTok([]byte("# Other\n\ntext\n"), nil), reload: true}, 10, 80)
	if screen := strings.Join(mdScreen(m, l), "\n"); strings.Contains(screen, "Other") || !l.cs.on {
		t.Fatalf("a reload ended the selection:\n%s", screen)
	}
	m = mdKey(m, l, "esc")
	if screen := strings.Join(mdScreen(m, l), "\n"); !strings.Contains(screen, "Other") {
		t.Fatalf("the reload was never read:\n%s", screen)
	}
}

// Blame has no document: a snapshot, no notes.
func TestRenderedTextWithoutADocument(t *testing.T) {
	t.Parallel()
	m := mdModelFor("spec.md", "", "", 100, 30)
	m, why := m.openRenderedText("spec.md", "", "# Only\n\nthe file\n", 0, nil)
	l, ok := m.topLayer().(*mdDiffLayer)
	if !ok {
		t.Fatalf("no view: %q", why)
	}
	screen := strings.Join(mdScreen(m, l), "\n")
	if l.stale || len(l.fnotes) != 0 || !strings.Contains(screen, mdFileHint()) {
		t.Fatalf("a view without a document:\n%s", screen)
	}
}

// A note on a line that renders nothing hangs under the block before it,
// and is in reach there.
func TestRenderedFileNoteOnABlankLineIsInReach(t *testing.T) {
	t.Parallel()
	m, fv := notedMd(t, mdNotedSample)
	if _, err := fv.addNote(5, 5, "on the blank line", "", "agent"); err != nil {
		t.Fatal(err)
	}
	m, l := renderedOver(t, m, fv)
	m = mdKey(m, l, "}")
	if got := l.cursorLabel(); got != "lines 3–4" {
		t.Fatalf("} put the cursor on %q", got)
	}
	m, _ = l.update(m, keyMsg("d"))
	if m.modal == nil || m.modal.req.ID != "session-note-delete" {
		t.Fatal("d did not reach the note drawn under the cursor's block")
	}
}
