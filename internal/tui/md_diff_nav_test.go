package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// mdTypeKeys sends each rune of s as a key.
func mdTypeKeys(m Model, l *mdDiffLayer, s string) Model {
	for _, r := range s {
		m = mdKey(m, l, string(r))
	}
	return m
}

func mdMaskText(text string, mask []emphLevel) string {
	var b strings.Builder
	for i, r := range []rune(text) {
		if i < len(mask) && mask[i] == emphWord {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func TestMdDiffSearchFindsAndSteps(t *testing.T) {
	t.Parallel()
	old := "# T\n\nThe needle is here.\n\n" + paras(40) + "A second needle far down.\n"
	new := strings.Replace(old, "number 3 stays", "number 3 changed", 1)
	m, l := mdLayerFor(t, old, new, 120, 20)
	m = mdKey(m, l, "tab", "home") // one column: each row once
	m = mdTypeKeys(m, l, "/needle")
	if !l.search.typing || len(l.search.hits) != 2 {
		t.Fatalf("typing=%v hits=%d, want typing with 2 hits", l.search.typing, len(l.search.hits))
	}
	m = mdKey(m, l, "enter")
	if l.search.typing || l.search.query != "needle" {
		t.Fatalf("enter did not keep the query: %+v", l.search)
	}
	if head := mdScreen(m, l)[0]; !strings.Contains(head, "/needle  1/2") {
		t.Fatalf("header has no search badge: %q", head)
	}
	m = mdKey(m, l, "]")
	h := l.search.hits[l.search.cur]
	if l.search.cur != 1 || h.row < l.offset || h.row >= l.offset+18 {
		t.Fatalf("] did not bring hit 2 on screen: cur=%d row=%d offset=%d", l.search.cur, h.row, l.offset)
	}
	m = mdKey(m, l, "]")
	if l.search.cur != 0 || l.offset != 0 {
		t.Fatalf("] did not wrap to the first hit: cur=%d offset=%d", l.search.cur, l.offset)
	}
	m = mdKey(m, l, "esc")
	if l.search.active() {
		t.Fatal("esc kept the query")
	}
	if _, ok := m.topLayer().(*mdDiffLayer); !ok {
		t.Fatal("the esc that dropped the query also closed the view")
	}
	m, _ = l.update(m, keyMsg("esc"))
	if _, ok := m.topLayer().(*mdDiffLayer); ok {
		t.Fatal("esc with no query did not close the view")
	}
}

func TestMdDiffSearchCancelRestoresTheScroll(t *testing.T) {
	t.Parallel()
	old := paras(60) + "The needle.\n"
	m, l := mdLayerFor(t, old, old+"\nMore.\n", 120, 20)
	m = mdKey(m, l, "down", "down")
	at := l.offset
	m = mdTypeKeys(m, l, "/needle")
	if l.offset == at {
		t.Fatal("the typed query did not scroll to its hit")
	}
	mdKey(m, l, "esc")
	if l.offset != at || l.search.active() {
		t.Fatalf("esc while typing: offset=%d (want %d) active=%v", l.offset, at, l.search.active())
	}
}

func TestMdDiffSearchBothColumns(t *testing.T) {
	t.Parallel()
	m, l := mdLayerFor(t, "# T\n\nold needle text\n", "# T\n\nnew needle text\n", 120, 20)
	m = mdTypeKeys(m, l, "/needle")
	sides := map[int]bool{}
	for _, h := range l.search.hits {
		sides[h.side] = true
	}
	if len(l.search.hits) != 2 || !sides[0] || !sides[1] {
		t.Fatalf("two columns: hits=%+v, want one on each side", l.search.hits)
	}
	// A rebuild re-finds: one column shows the old row, then the new one.
	m = mdKey(m, l, "enter", "tab")
	if len(l.search.hits) != 2 || l.search.hits[0].side != 0 || l.search.hits[1].side != 0 {
		t.Fatalf("one column after tab: hits=%+v", l.search.hits)
	}
	// Rows the fold hides are not searched.
	old := "The needle.\n\n" + paras(30) + "End.\n"
	m, l = mdLayerFor(t, old, old+"\nAdded.\n", 120, 20)
	m = mdKey(m, l, "f")
	mdTypeKeys(m, l, "/needle")
	if len(l.search.hits) != 0 {
		t.Fatalf("a folded row was searched: %+v", l.search.hits)
	}
}

func TestMdDiffSelectCopiesRenderedText(t *testing.T) {
	t.Parallel()
	para := strings.TrimSpace(strings.Repeat("word ", 40))
	doc := para + "\n\n- item one " + para + "\n"
	m, l := mdLayerFor(t, doc, doc+"\nAdded.\n", 100, 30)
	m = mdKey(m, l, "v")
	if !l.cs.on || l.csSide != 1 {
		t.Fatalf("v: on=%v side=%d, want the new column", l.cs.on, l.csSide)
	}
	rows := l.charRows()
	if len(rows) != len(l.disp) || !rows[1].wraps {
		t.Fatalf("rows=%d disp=%d wraps=%v: a wrapped paragraph's second row must continue the first", len(rows), len(l.disp), rows[1].wraps)
	}
	last := 0
	for i, r := range rows {
		if !r.wraps && i > 0 {
			break
		}
		last = i
	}
	if got := charSelText(rows, pos{0, 0}, pos{last, len(rows[last].text) - 1}); got != para {
		t.Fatalf("a wrapped paragraph copied as %q", got)
	}
	for _, r := range rows {
		if r.wraps && strings.HasPrefix(string(r.text), " ") {
			t.Fatalf("a hang indent is in the copy: %q", string(r.text))
		}
	}
	// space fixes the start, enter copies and leaves.
	m = mdKey(m, l, "space", "right", "right")
	var cmd tea.Cmd
	m, cmd = l.update(m, keyMsg("enter"))
	if cmd == nil || l.cs.on {
		t.Fatalf("enter: cmd=%v on=%v, want a copy and the mode off", cmd != nil, l.cs.on)
	}
	if _, ok := m.topLayer().(*mdDiffLayer); !ok {
		t.Fatal("the copy closed the view")
	}
}

func TestMdDiffSelectStaysInOneColumn(t *testing.T) {
	t.Parallel()
	m, l := mdLayerFor(t, "# T\n\nold text\n\nGone.\n", "# T\n\nnew text\n", 120, 20)
	m = mdKey(m, l, "v")
	rows := l.charRows()
	dead := 0
	for _, r := range rows {
		if r.dead {
			dead++
		}
	}
	if dead == 0 {
		t.Fatal("the new column has a row for text only the old side has")
	}
	m = mdKey(m, l, "tab")
	if l.pref.Single || !l.cs.on || l.csSide != 0 {
		t.Fatalf("tab while selecting: single=%v on=%v side=%d, want the old column selected", l.pref.Single, l.cs.on, l.csSide)
	}
	if foot := mdScreen(m, l)[19]; !strings.Contains(foot, "[tab]") {
		t.Fatalf("the selection hint does not name tab: %q", foot)
	}
	m = mdKey(m, l, "esc")
	if l.cs.on {
		t.Fatal("esc did not leave the selection")
	}
	if _, ok := m.topLayer().(*mdDiffLayer); !ok {
		t.Fatal("leaving the selection closed the view")
	}
}

func TestMdDiffSelectFollowsAndSurvivesNothing(t *testing.T) {
	t.Parallel()
	doc := paras(60)
	m, l := mdLayerFor(t, doc, doc+"\nAdded.\n", 120, 20)
	m = mdKey(m, l, "v", "pgdown", "pgdown")
	if r := l.cs.cur.row; r < l.offset || r >= l.offset+18 {
		t.Fatalf("the view did not follow the cursor: row=%d offset=%d", r, l.offset)
	}
	at := l.offset
	l.scroll(m, 3) // the wheel
	if l.offset != at {
		t.Fatal("the wheel scrolled while selecting")
	}
	m.width = 90 // a resize moves the rows under the selection
	mdKey(m, l)
	if l.cs.on {
		t.Fatal("the selection survived a resize")
	}
}

func TestMdDiffWordMarks(t *testing.T) {
	t.Parallel()
	m, l := mdLayerFor(t, "The quick brown fox.\n", "The quick red fox.\n", 120, 20)
	var pair mdLine
	for _, d := range l.disp {
		if d.kind == mdLinePair && d.na > 0 && d.nb > 0 {
			pair = d
		}
	}
	if got := mdMaskText(pair.a.text, pair.ea); got != "brown" {
		t.Fatalf("old side marks %q, want brown", got)
	}
	if got := mdMaskText(pair.b.text, pair.eb); got != "red" {
		t.Fatalf("new side marks %q, want red", got)
	}
	if l.wordMask(pair, 0) == nil {
		t.Fatal("two columns show the word marks from the start")
	}
	m = mdKey(m, l, "h")
	if l.wordMask(pair, 0) != nil {
		t.Fatal("h did not take the word marks away")
	}
	m = mdKey(m, l, "m")
	if l.wordMask(pair, 0) != nil {
		t.Fatal("m still toggles the marks")
	}
	mdKey(m, l, "tab")
	var del, add string
	for _, d := range l.disp {
		switch d.kind {
		case mdLineDel:
			del = mdMaskText(d.b.text, l.wordMask(d, 0))
		case mdLineAdd:
			add = mdMaskText(d.b.text, l.wordMask(d, 0))
		}
	}
	if del != "brown" || add != "red" {
		t.Fatalf("one column marks %q / %q, want brown / red", del, add)
	}
}

func TestMdDiffWordMarksALookChange(t *testing.T) {
	t.Parallel()
	_, l := mdLayerFor(t, "A **bold** word.\n", "A bold word.\n", 120, 20)
	for _, d := range l.disp {
		if d.kind == mdLinePair && d.na > 0 && d.nb > 0 {
			if got := mdMaskText(d.a.text, d.ea); got != "bold" {
				t.Fatalf("a look change marks %q, want bold", got)
			}
			return
		}
	}
	t.Fatal("no changed pair")
}

func TestMdDiffHintFits(t *testing.T) {
	t.Parallel()
	if n := lipgloss.Width(fitHint(mdDiffHint(), 100)); n > 100 { // a narrow terminal drops entries (md_step.go)
		t.Fatalf("the hint is %d wide, over 100", n)
	}
	for _, k := range []string{"[/]", "[v]"} {
		if !strings.Contains(mdDiffHint(), k) {
			t.Fatalf("the hint does not name %s", k)
		}
	}
}

// A change that shifts the wrap marks the changed word only: the words the
// wrap moved to another row are the same text.
func TestMdDiffWordMarksIgnoreAWrapShift(t *testing.T) {
	t.Parallel()
	old := "The quick brown fox jumps over the lazy dog and keeps going for a while.\n\n- item one with a tail\n  that goes on and on and on and on and on and on and on, well past the column.\n"
	new := strings.Replace(strings.Replace(old, "brown", "red", 1), "item one", "item 1", 1)
	_, l := mdLayerFor(t, old, new, 120, 20)
	var a, b string
	for _, d := range l.disp {
		a += mdMaskText(d.a.text, d.ea)
		b += mdMaskText(d.b.text, d.eb)
	}
	if a != "brownone" || b != "red1" {
		t.Fatalf("marks %q / %q, want brownone / red1", a, b)
	}
}

// A stretch too long to compare word by word (a rewrite) gets no word marks.
func TestMdDiffWordMarksSkipARewrite(t *testing.T) {
	t.Parallel()
	old := strings.Repeat("alpha beta gamma delta. ", 600) + "\n"
	new := strings.Repeat("one two three four. ", 600) + "\n"
	_, l := mdLayerFor(t, old, new, 120, 20)
	for _, d := range l.disp {
		if d.ea != nil || d.eb != nil {
			t.Fatal("a rewritten stretch carries word marks")
		}
	}
	if len(l.starts) != 1 {
		t.Fatalf("changes = %d, want 1", len(l.starts))
	}
}

// Review findings (2026-12-02).

// A row that is its layout lead alone (a blockquote's blank row) still shows
// the selection's cursor.
func TestMdDiffSelectCursorOnALeadOnlyRow(t *testing.T) {
	t.Parallel()
	doc := "> one\n>\n> two\n"
	m, l := mdLayerFor(t, doc, doc+"\nAdded.\n", 120, 20)
	row := -1
	for i, d := range l.disp {
		if t := []rune(d.b.text); d.b.lead > 0 && d.b.lead >= len(t) {
			row = i
		}
	}
	if row < 0 {
		t.Skip("no lead-only row in this layout")
	}
	mdKey(m, l, "v")
	l.cs.cur = pos{row: row}
	text, mask := l.emph(row, l.disp[row], 1)
	seen := false
	for _, e := range mask {
		seen = seen || e == emphCur || e == emphSelCur
	}
	if !seen || len(mask) != len([]rune(text)) {
		t.Fatalf("no cursor on a lead-only row: %q %v", text, mask)
	}
}

// A hard wrap (a break inside a word: CJK prose) joins with nothing, so one
// inserted rune marks itself, not the paragraph.
func TestMdDiffWordMarksAcrossAHardWrap(t *testing.T) {
	t.Parallel()
	body := strings.Repeat("字", 150)
	_, l := mdLayerFor(t, body+"\n", "新"+body+"\n", 120, 20)
	n := 0
	for _, d := range l.disp {
		n += len([]rune(mdMaskText(d.a.text, d.ea))) + len([]rune(mdMaskText(d.b.text, d.eb)))
	}
	if n > 2*151 { // one token each side at most; never more with phantom spaces
		t.Fatalf("%d runes marked", n)
	}
	for _, d := range l.disp {
		for _, e := range d.ea {
			if e == emphWord && strings.Contains(d.a.text, " ") {
				t.Fatal("a joining space reached a row")
			}
		}
	}
	a := mdJoinRows([]mdRow{{text: "ab"}, {text: "cd", cont: true, hard: true}, {text: "ef", cont: true}}, []int{1, 2, 3})
	if string(a.text) != "abcd ef" {
		t.Fatalf("joined %q, want %q", string(a.text), "abcd ef")
	}
}

// v starts where the text on screen is: the old column when the top row has
// nothing in the new one, or when the current hit is in the old one.
func TestMdDiffSelectStartsOnTheSideWithText(t *testing.T) {
	t.Parallel()
	gone := paras(40)
	m, l := mdLayerFor(t, "# T\n\n"+gone+"End.\n", "# T\n\nEnd.\n", 120, 20)
	m = mdKey(m, l, "home", "pgdown")
	at := l.offset
	mdKey(m, l, "v")
	if l.csSide != 0 || l.offset != at {
		t.Fatalf("v over a deleted stretch: side=%d offset=%d (was %d)", l.csSide, l.offset, at)
	}
	m, l = mdLayerFor(t, "# T\n\nold needle\n", "# T\n\nnew text\n", 120, 20)
	m = mdTypeKeys(m, l, "/needle")
	mdKey(m, l, "enter", "v")
	if l.csSide != 0 {
		t.Fatal("v did not start on the current hit's column")
	}
}

// The wheel and a resize while a query is typed leave no stale scroll.
func TestMdDiffSearchTypingKeepsItsOrigin(t *testing.T) {
	t.Parallel()
	doc := paras(60)
	m, l := mdLayerFor(t, doc, doc+"\nAdded.\n", 120, 20)
	m = mdKey(m, l, "home")
	m = mdTypeKeys(m, l, "/zzz")
	l.scroll(m, 5)
	if l.offset != 0 {
		t.Fatal("the wheel scrolled while a query is typed")
	}
	long := strings.Repeat(strings.Repeat("word ", 30)+"\n\n", 40)
	m, l = mdLayerFor(t, long, long+"\nAdded.\n", 120, 20)
	m = mdKey(m, l, "home", "down", "down")
	m = mdTypeKeys(m, l, "/zzz")
	m.width = 60
	m = mdKey(m, l)
	at := l.offset
	mdKey(m, l, "esc")
	if l.offset != at {
		t.Fatalf("esc after a resize jumped from %d to %d", at, l.offset)
	}
}

// A middle-click never discards a typed query or a selection.
func TestMdDiffMiddleClickKeepsTypedInput(t *testing.T) {
	t.Parallel()
	doc := paras(10)
	m, l := mdLayerFor(t, doc, doc+"\nAdded.\n", 120, 20)
	m = mdTypeKeys(m, l, "/para")
	mid := tea.MouseMsg{Button: tea.MouseButtonMiddle, Action: tea.MouseActionPress, X: 5, Y: 5}
	nm, _ := m.Update(mid)
	if !l.search.typing || l.search.query != "para" {
		t.Fatal("a middle-click dropped the typed query")
	}
	m = mdKey(nm.(Model), l, "enter", "v", "space")
	nm, _ = m.Update(mid)
	if !l.cs.on || !l.cs.fixed {
		t.Fatal("a middle-click dropped the selection")
	}
	m = mdKey(nm.(Model), l, "esc", "esc", "esc")
	nm, _ = m.Update(mid)
	if _, ok := nm.(Model).topLayer().(*mdDiffLayer); ok {
		t.Fatal("a middle-click with nothing typed did not close the view")
	}
}
