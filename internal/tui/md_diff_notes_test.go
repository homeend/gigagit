package tui

import (
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/textdiff"
)

// mdNotesDoc: line 1 heading, 3-4 one paragraph, 6-9 a fence (code on 7, 8),
// 11 the changed paragraph, then filler and a last line.
func mdNotesDoc(changed string) string {
	return "# Title\n\nfirst line of it\nsecond line of it\n\n```go\nx := 1\ny := 2\n```\n\n" + changed + "\n\n" + paras(30) + "The end.\n"
}

func mdNote(id string, side model.NoteSide, line int, summary string) domain.ResolvedNote {
	return domain.ResolvedNote{
		Note:   model.Note{ID: id, Side: side, Range: [2]int{line, line}, Summary: summary, Author: "ann", Source: model.NoteSourceUser},
		Status: model.NoteActive, Range: [2]int{line, line},
	}
}

func mdHeader(m Model, l *mdDiffLayer) string { return mdScreen(m, l)[0] }

func mdCursorText(l *mdDiffLayer) string {
	if l.row < 0 || l.row >= len(l.disp) {
		return ""
	}
	d := l.disp[l.row]
	if l.cursorSide(d) == 0 && d.kind == mdLinePair {
		return strings.TrimSpace(d.a.text)
	}
	return strings.TrimSpace(d.b.text)
}

func TestMdDiffCursorWalksSourceRows(t *testing.T) {
	t.Parallel()
	m, l := mdLayerFor(t, mdNotesDoc("Old words."), mdNotesDoc("New words."), 120, 20)
	if h := mdHeader(m, l); mdCursorText(l) != "Title" || !strings.Contains(h, "line 1 ") {
		t.Fatalf("opens on %q, header %q", mdCursorText(l), h)
	}
	m = mdKey(m, l, "down") // over the separator row
	if h := mdHeader(m, l); mdCursorText(l) != "first line of it second line of it" || !strings.Contains(h, "lines 3–4") {
		t.Fatalf("down: %q, header %q", mdCursorText(l), h)
	}
	m = mdKey(m, l, "down", "down")
	if h := mdHeader(m, l); mdCursorText(l) != "y := 2" || !strings.Contains(h, "line 8 ") {
		t.Fatalf("a code row is its own line: %q, header %q", mdCursorText(l), h)
	}
	m = mdKey(m, l, "end")
	if mdCursorText(l) != "The end." || l.row < l.offset || l.row >= l.offset+18 {
		t.Fatalf("end: %q row %d offset %d", mdCursorText(l), l.row, l.offset)
	}
	m = mdKey(m, l, "home")
	if mdCursorText(l) != "Title" || l.offset != 0 {
		t.Fatalf("home: %q offset %d", mdCursorText(l), l.offset)
	}
	// The old column of a changed row.
	m = mdKey(m, l, "n", "alt+left")
	if h := mdHeader(m, l); mdCursorText(l) != "Old words." || !strings.Contains(h, "old: line 11") {
		t.Fatalf("alt+left: %q, header %q", mdCursorText(l), h)
	}
	m = mdKey(m, l, "alt+right")
	if mdCursorText(l) != "New words." {
		t.Fatalf("alt+right: %q", mdCursorText(l))
	}
	_ = m
}

func TestMdDiffWheelTakesTheCursorAlong(t *testing.T) {
	t.Parallel()
	m, l := mdLayerFor(t, mdNotesDoc("Old words."), mdNotesDoc("New words."), 120, 20)
	l.scroll(m, 30)
	if l.row < l.offset || l.row >= l.offset+18 {
		t.Fatalf("the cursor (row %d) is off the screen at offset %d", l.row, l.offset)
	}
}

func TestMdDiffGoToLine(t *testing.T) {
	t.Parallel()
	m, l := mdLayerFor(t, mdNotesDoc("Old words."), mdNotesDoc("New words."), 120, 20)
	m = mdKey(m, l, ":")
	if h := mdHeader(m, l); !strings.Contains(h, ":█") {
		t.Fatalf("no prompt in the header: %q", h)
	}
	m = mdKey(m, l, "7", "enter")
	if mdCursorText(l) != "x := 1" {
		t.Fatalf(":7 landed %q", mdCursorText(l))
	}
	m = mdKey(m, l, ":", "4", "enter") // inside the paragraph
	if mdCursorText(l) != "first line of it second line of it" {
		t.Fatalf(":4 landed %q", mdCursorText(l))
	}
	m = mdKey(m, l, ":", "5", "enter") // a blank line: the next row
	if !strings.Contains(mdHeader(m, l), "line 7 ") {
		t.Fatalf(":5 header %q", mdHeader(m, l))
	}
	m = mdKey(m, l, ":", "9", "9", "9", "enter")
	if h := mdHeader(m, l); mdCursorText(l) != "The end." || !strings.Contains(h, "past the end") {
		t.Fatalf(":999 landed %q, header %q", mdCursorText(l), h)
	}
	// esc cancels; a search being typed keeps its colon.
	before := l.row
	m = mdKey(m, l, ":", "3", "esc")
	if l.row != before || l.jump.typing {
		t.Fatalf("esc did not cancel the prompt")
	}
	m = mdKey(m, l, "/", ":")
	if l.jump.typing || l.search.query != ":" {
		t.Fatalf("a typed search lost its colon: query %q", l.search.query)
	}
	_ = m
}

func TestMdDiffGoToLineOpensFolds(t *testing.T) {
	t.Parallel()
	m, l := mdLayerFor(t, mdNotesDoc("Old words."), mdNotesDoc("New words."), 120, 20)
	m = mdKey(m, l, "f")
	if !l.pref.Partial || strings.Contains(strings.Join(mdScreen(m, l), "\n"), "The end.") {
		t.Fatal("f did not fold the unchanged rows")
	}
	last := strings.Count(mdNotesDoc("New words."), "\n")
	m = mdTypeKeys(mdKey(m, l, ":"), l, itoa(last))
	m = mdKey(m, l, "enter")
	if mdCursorText(l) != "The end." || !l.pref.Partial {
		t.Fatalf("landed %q, remembered fold %v", mdCursorText(l), l.pref.Partial)
	}
	m = mdKey(m, l, "f") // folds again, in one press
	for _, d := range l.disp {
		if d.kind == mdLineFold {
			return
		}
	}
	t.Fatal("f did not close the folds a landing opened")
	_ = m
}

func TestMdDiffGoToLineOfADeletedFile(t *testing.T) {
	t.Parallel()
	m, l := mdLayerFor(t, "one\n\ntwo\n\nthree\n", "", 120, 20)
	m = mdKey(m, l, ":", "3", "enter")
	if h := mdHeader(m, l); mdCursorText(l) != "two" || !strings.Contains(h, "old: line 3") {
		t.Fatalf("landed %q, header %q", mdCursorText(l), h)
	}
}

func TestMdDiffTextsKeepLineNumbers(t *testing.T) {
	t.Parallel()
	old, new := mdDiffTexts([]textdiff.Row{
		{LeftNo: 1, RightNo: 1, Left: "a\rb\r", Right: "a\rb\r"},
		{RightNo: 2, Right: "c"},
	})
	if old != "a b" || new != "a b\nc" {
		t.Fatalf("old %q new %q", old, new)
	}
}

func TestMdDiffRereadsAReloadedDiff(t *testing.T) {
	t.Parallel()
	m, l := mdLayerFor(t, "one\n", "two\n", 100, 20)
	res := textdiff.Compare([]byte("one\n"), []byte("three\n"), textdiff.Options{})
	m.diffLayer().full = res.Rows
	if s := strings.Join(mdScreen(m, l), "\n"); !strings.Contains(s, "three") || strings.Contains(s, "two") {
		t.Fatalf("the reloaded text is not shown:\n%s", s)
	}
}

func TestMdDiffShowsNotesUnderTheirBlock(t *testing.T) {
	t.Parallel()
	m, l := mdLayerFor(t, mdNotesDoc("Old words."), mdNotesDoc("New words."), 160, 30)
	v := m.diffLayer()
	v.notes = []domain.ResolvedNote{
		mdNote("n1", model.NoteSideNew, 3, "about the paragraph"),
		mdNote("n2", model.NoteSideOld, 11, "about the old words"),
		mdNote("n3", model.NoteSideNew, 7, "about x"),
	}
	lines := mdScreen(m, l)
	at := func(text string) int {
		for i, ln := range lines {
			if strings.Contains(ln, text) {
				return i
			}
		}
		t.Fatalf("%q is not on screen:\n%s", text, strings.Join(lines, "\n"))
		return -1
	}
	if p, n, code := at("first line of it"), at("about the paragraph"), at("x := 1"); n < p || n > code {
		t.Fatalf("the paragraph's note (row %d) is not between its paragraph (%d) and the code (%d)", n, p, code)
	}
	if x, n, y := at("x := 1"), at("about x"), at("y := 2"); n < x || n > y {
		t.Fatalf("a code line's note (row %d) is not under its line (%d, next %d)", n, x, y)
	}
	// The old side's note sits in the old (left) column.
	ln := lines[at("about the old words")]
	if i := len([]rune(ln[:strings.Index(ln, "about the old words")])); i >= 80 {
		t.Fatalf("the old side's note is in the right column (col %d): %q", i, ln)
	}
	if ln := lines[at("about x")]; len([]rune(ln[:strings.Index(ln, "about x")])) < 80 {
		t.Fatalf("the new side's note is in the left column: %q", ln)
	}
	// One column shows them too; a fold that hides one is marked.
	m = mdKey(m, l, "tab")
	if s := strings.Join(mdScreen(m, l), "\n"); !strings.Contains(s, "about the paragraph") || !strings.Contains(s, "about the old words") {
		t.Fatalf("one column lost a note:\n%s", s)
	}
	m = mdKey(m, l, "f")
	if s := strings.Join(mdScreen(m, l), "\n"); strings.Contains(s, "about the paragraph") || !strings.Contains(s, "◆") {
		t.Fatalf("a folded note is not marked on its fold:\n%s", s)
	}
}

func TestMdDiffNoteKeysActOnTheCursorBlock(t *testing.T) {
	t.Parallel()
	doc := mdNotesDoc("New words.")
	m, l := mdLayerFor(t, mdNotesDoc("Old words."), doc, 160, 30)
	v := m.diffLayer()
	v.noteAddr = model.FileAddress{Path: "spec.md", State: model.StateUnstaged}
	v.notes = []domain.ResolvedNote{mdNote("n1", model.NoteSideNew, 4, "about the paragraph")}
	m = mdKey(m, l)
	if len(l.targets(m)) != 0 {
		t.Fatal("the title row reaches the paragraph's note")
	}
	m = mdKey(m, l, "}")
	if ts := l.targets(m); mdCursorText(l) != "first line of it second line of it" || len(ts) != 1 || ts[0].rootID != "n1" {
		t.Fatalf("} landed %q with targets %+v", mdCursorText(l), ts)
	}
	m = mdKey(m, l, "}")
	if !strings.Contains(mdHeader(m, l), "no more notes") {
		t.Fatalf("no notice at the last note: %q", mdHeader(m, l))
	}
	m = mdKey(m, l, "o")
	if !v.collapsed["n1"] {
		t.Fatal("o did not fold the thread")
	}
	if n := len(l.disp); n == 0 || l.key == "" {
		t.Fatal("no layout")
	}
	// E opens the diff's form on that note; esc returns here.
	nm, _ := l.update(m, keyMsg("E"))
	p, ok := nm.topLayer().(*notePopup)
	if !ok || p.mode != noteEdit || p.targetID != "n1" {
		t.Fatalf("E opened %T %+v", nm.topLayer(), p)
	}
	// c on the paragraph: one line, the block's last, on the new side.
	nm, _ = l.update(m, keyMsg("c"))
	p, ok = nm.topLayer().(*notePopup)
	if !ok || p.mode != noteAdd || p.side != model.NoteSideNew || p.line != 4 || p.first != 4 && p.first != 0 || p.addr.Path != "spec.md" {
		t.Fatalf("c opened %T %+v", nm.topLayer(), p)
	}
	// c on the old column of the changed row.
	m = mdKey(m, l, "n", "alt+left")
	nm, _ = l.update(m, keyMsg("c"))
	if p, ok = nm.topLayer().(*notePopup); !ok || p.side != model.NoteSideOld || p.line != 11 || len(p.anchors) != 2 {
		t.Fatalf("c on the old column opened %T %+v", nm.topLayer(), p)
	}
}

func TestMdDiffNoteRefusals(t *testing.T) {
	t.Parallel()
	m, l := mdLayerFor(t, mdNotesDoc("Old words."), mdNotesDoc("New words."), 160, 30)
	nm, _ := l.update(m, keyMsg("c")) // a diff no loader stamped
	if _, ok := nm.topLayer().(*notePopup); ok || nm.statusMsg == "" {
		t.Fatalf("c on a diff with no note address: top %T, status %q", nm.topLayer(), nm.statusMsg)
	}
	// A preview's old side takes no note.
	v := m.diffLayer()
	v.noteAddr = model.FileAddress{Path: "spec.md", State: model.StateCommitted, Commit: "abc"}
	v.previewSet = &domain.PreviewNoteSet{}
	m = mdKey(m, l, "n", "alt+left")
	nm, _ = l.update(m, keyMsg("c"))
	p, ok := nm.topLayer().(*notePopup)
	if !ok || p.side != model.NoteSideNew || len(p.anchors) != 1 {
		t.Fatalf("a preview offered its old side: %T %+v", nm.topLayer(), p)
	}
}

func TestMdDiffHintNamesTheNewKeys(t *testing.T) {
	t.Parallel()
	for _, k := range []string{"[c]", "[:]"} {
		if !strings.Contains(mdDiffHint(), k) {
			t.Fatalf("the hint does not name %s", k)
		}
	}
}
