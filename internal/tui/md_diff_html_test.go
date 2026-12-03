package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// htmlLayerFor opens the rendered view over the diff of an HTML file.
func htmlLayerFor(t *testing.T, old, new string, w, h int) (Model, *mdDiffLayer) {
	t.Helper()
	m, why := mdModelFor("site/page.html", old, new, w, h).openMdDiff()
	l, ok := m.topLayer().(*mdDiffLayer)
	if !ok {
		t.Fatalf("no rendered view: %q", why)
	}
	l.render(m, "")
	return m, l
}

func TestHTMLDiffOpensForHTMLFiles(t *testing.T) {
	t.Parallel()
	for _, p := range []string{"a.html", "A.HTM", "d/b.xhtml", "x.md"} {
		if !renderedPath(p) {
			t.Errorf("%s is not offered the rendered view", p)
		}
	}
	if renderedPath("a.go") || renderedPath("html") || isMarkdownPath("a.html") {
		t.Error("a file that is neither kind is offered the rendered view")
	}
	_, why := mdModelFor("a.go", "a\n", "b\n", 100, 30).openMdDiff()
	if !strings.Contains(why, "HTML") {
		t.Errorf("the refusal does not name HTML: %q", why)
	}
}

// The reason for the view: markup that reads the same is no change.
func TestHTMLDiffMarkupOnlyIsNoChange(t *testing.T) {
	t.Parallel()
	old := "<div class=\"a\"><h1>Title</h1><p>Some text here.</p></div>\n"
	re := "<section id=\"main\">\n  <h1 class=\"big\">\n    Title\n  </h1>\n  <p>\n    Some text\n    here.\n  </p>\n</section>\n"
	_, l := htmlLayerFor(t, old, re, 100, 30)
	if len(l.starts) != 0 {
		t.Fatalf("re-written markup shows %d changes", len(l.starts))
	}
	m, l := htmlLayerFor(t, old, strings.Replace(re, "here.", "there.", 1), 100, 30)
	if len(l.starts) != 1 {
		t.Fatalf("a changed word shows %d changes, want 1", len(l.starts))
	}
	for _, row := range mdScreen(m, l) {
		if strings.Contains(row, "<p>") || strings.Contains(row, "class=") {
			t.Fatalf("markup on screen: %q", row)
		}
	}
}

// A preformatted line and a table row name their OWN source line: nothing
// in HTML says they follow the block's first line one by one.
func TestHTMLDiffRowsNameTheirSourceLines(t *testing.T) {
	t.Parallel()
	src := strings.Join([]string{
		"<h1>T</h1>",             // 1
		"<pre>",                  // 2
		"first",                  // 3
		"second</pre>",           // 4
		"<table>",                // 5
		"<tr><th>name</th></tr>", // 6
		"",                       // 7
		"<tr>",                   // 8
		"  <td>cell</td>",        // 9
		"</tr>",                  // 10
		"</table>",               // 11
	}, "\n") + "\n"
	_, l := htmlLayerFor(t, "", src, 100, 30)
	want := map[string]int{"T": 1, "first": 3, "second": 4, "name": 6, "cell": 9}
	for _, r := range l.rows[1] {
		text := strings.TrimSpace(r.text)
		if line, ok := want[text]; ok {
			if r.src != line || r.srcEnd != line {
				t.Errorf("%q names lines %d–%d, want %d", text, r.src, r.srcEnd, line)
			}
			delete(want, text)
		}
	}
	if len(want) > 0 {
		t.Errorf("rows not found: %v", want)
	}
}

func TestHTMLDiffTableWithoutAHeader(t *testing.T) {
	t.Parallel()
	_, l := htmlLayerFor(t, "", "<table><tr><td>a</td><td>b</td></tr><tr><td>c</td><td>d</td></tr></table>\n", 100, 30)
	var texts []string
	for _, r := range l.rows[1] {
		texts = append(texts, r.text)
	}
	got := strings.Join(texts, "\n")
	if !strings.Contains(got, "a │ b") || !strings.Contains(got, "c │ d") || strings.Contains(got, "┼") {
		t.Fatalf("a table with no header row:\n%s", got)
	}
	_, l = htmlLayerFor(t, "", "<table><tr><th>h</th></tr><tr><td>c</td></tr></table>\n", 100, 30)
	texts = nil
	for _, r := range l.rows[1] {
		texts = append(texts, r.text)
	}
	if got := strings.Join(texts, "\n"); !strings.Contains(got, "─") {
		t.Fatalf("a header row has no rule under it:\n%s", got)
	}
}

// A page that is built by its scripts shows no text: say so, never a blank
// view.
func TestHTMLDiffRefusesAPageWithNoText(t *testing.T) {
	t.Parallel()
	m, why := mdModelFor("index.html", "<div id=\"app\"></div>\n", "<div id=\"root\"></div><script src=\"a.js\"></script>\n", 100, 30).openMdDiff()
	if _, ok := m.topLayer().(*mdDiffLayer); ok || !strings.Contains(why, "no text") {
		t.Fatalf("an empty page opened the view (why=%q)", why)
	}
}

func TestHTMLDiffMenuRowNamesTheKind(t *testing.T) {
	t.Parallel()
	row, ok := mdModelFor("a.html", "<p>a</p>\n", "<p>b</p>\n", 100, 30).mdDiffRow()
	if !ok || row.label != "Rendered HTML" {
		t.Fatalf("row = %q, %v", row.label, ok)
	}
	row, ok = mdModelFor("a.md", "a\n", "b\n", 100, 30).mdDiffRow()
	if !ok || row.label != "Rendered markdown" {
		t.Fatalf("row = %q, %v", row.label, ok)
	}
}

// A link inside the site has no destination worth showing; an http one does.
func TestHTMLDiffLinks(t *testing.T) {
	t.Parallel()
	_, l := htmlLayerFor(t, "", "<p><a href=\"/docs\">local</a> and <a href=\"https://x.example/\">far</a> <img src=\"i.png\" alt=\"chart\"></p>\n", 100, 30)
	var parts []string
	for _, r := range l.rows[1] { // the column wraps
		parts = append(parts, strings.TrimSpace(r.text))
	}
	got := strings.Join(parts, " ")
	if got != "local and far (https://x.example/) [image: chart]" {
		t.Fatalf("row = %q", got)
	}
}

// A minified page is one line: the header names the place inside it, and a
// re-layout keeps the cursor on its row instead of the line's first one.
func TestRenderedMinifiedHTMLKeepsItsPlace(t *testing.T) {
	t.Parallel()
	src := `<html><body><h1>Title</h1><p>First paragraph.</p><p>Second paragraph.</p><p>Third paragraph.</p></body></html>`
	m := mdModelFor("page.html", "", "", 100, 30)
	m, why := m.openRenderedText("page.html", "", src, 0, nil)
	l, ok := m.topLayer().(*mdDiffLayer)
	if !ok {
		t.Fatalf("no view: %q", why)
	}
	mdScreen(m, l)
	if got, want := l.cursorLabel(), fmt.Sprintf("line 1:%d", strings.Index(src, "Title")+1); got != want {
		t.Fatalf("cursor label %q, want %q", got, want)
	}
	m = mdKey(m, l, "down", "down")
	want := fmt.Sprintf("line 1:%d", strings.Index(src, "Second")+1)
	if got := l.cursorLabel(); got != want {
		t.Fatalf("after two steps: %q, want %q", got, want)
	}
	m.width = 60 // another column width: the rows are laid out anew
	mdScreen(m, l)
	if got := l.cursorLabel(); got != want {
		t.Fatalf("a resize moved the cursor to %q, want %q", got, want)
	}
	if !strings.Contains(l.disp[l.row].b.text, "Second paragraph.") {
		t.Fatalf("cursor row %q", l.disp[l.row].b.text)
	}
	// an ordinary page: the line names the place, no column
	m2 := mdModelFor("page.html", "", "", 100, 30)
	m2, _ = m2.openRenderedText("page.html", "", "<h1>Title</h1>\n<p>First.</p>\n", 0, nil)
	l2 := m2.topLayer().(*mdDiffLayer)
	mdScreen(m2, l2)
	if got := l2.cursorLabel(); got != "line 1" {
		t.Fatalf("an ordinary page's label %q", got)
	}
}

// A block starting on the line an earlier block ends on keeps its place
// across a re-layout: the place of a row is where its block STARTS.
func TestRenderedBlockAfterAMultiLineBlockKeepsItsPlace(t *testing.T) {
	t.Parallel()
	src := "<p>the first paragraph, long enough to push the next one far right</p><p>a long paragraph\nthat ends here</p><p>last one</p>"
	m := mdModelFor("page.html", "", "", 100, 30)
	m, why := m.openRenderedText("page.html", "", src, 0, nil)
	l, ok := m.topLayer().(*mdDiffLayer)
	if !ok {
		t.Fatalf("no view: %q", why)
	}
	mdScreen(m, l)
	m = mdKey(m, l, "down", "down")
	want := fmt.Sprintf("line 2:%d", strings.Index(src, "last")-strings.Index(src, "\n"))
	if got := l.cursorLabel(); got != want {
		t.Fatalf("cursor label %q, want %q", got, want)
	}
	m.width = 60
	mdScreen(m, l)
	if got := l.disp[l.row].b.text; !strings.Contains(got, "last one") {
		t.Fatalf("a resize moved the cursor to %q", got)
	}
	m = mdKey(m, l, "up") // the two-line paragraph: named by its lines
	m.width = 90
	mdScreen(m, l)
	if got := l.disp[l.row].b.text; !strings.Contains(got, "a long paragraph") {
		t.Fatalf("a resize moved the cursor to %q", got)
	}
}

// : takes line:column — the block holding that byte of the line.
func TestRenderedGoToLineColumn(t *testing.T) {
	t.Parallel()
	src := `<html><body><h1>Title</h1><p>First paragraph.</p><p>Second paragraph.</p><p>Third paragraph.</p></body></html>`
	m := mdModelFor("page.html", "", "", 100, 30)
	m, _ = m.openRenderedText("page.html", "", src, 0, nil)
	l := m.topLayer().(*mdDiffLayer)
	mdScreen(m, l)
	at := func(typed string) string {
		t.Helper()
		keys := []string{":"}
		for _, r := range typed {
			keys = append(keys, string(r))
		}
		m = mdKey(m, l, append(keys, "enter")...)
		if l.jump.typing {
			t.Fatalf("%q: the prompt is still open", typed)
		}
		return l.disp[l.row].b.text
	}
	second := strings.Index(src, "Second") + 1
	for typed, want := range map[string]string{
		fmt.Sprintf("1:%d", second):   "Second paragraph.", // a block's own column
		fmt.Sprintf("1:%d", second+9): "Second paragraph.", // a byte inside it
		fmt.Sprintf("1:%d", second-2): "First paragraph.",  // the markup before it: the block before
		"1:1":                         "Title",             // before the first block
		"1:9999999":                   "Third paragraph.",
		"1":                           "Title",
		"1::5":                        "Title", // one colon only: the second is not taken, this is 1:5
	} {
		if got := at(typed); !strings.Contains(got, want) {
			t.Errorf(":%s landed %q, want %q", typed, got, want)
		}
	}
	// a file whose blocks have a line each: the column changes nothing
	m2 := mdModelFor("page.html", "", "", 100, 30)
	m2, _ = m2.openRenderedText("page.html", "", "<h1>Title</h1>\n<p>First.</p>\n<p>Second.</p>\n", 0, nil)
	l2 := m2.topLayer().(*mdDiffLayer)
	mdScreen(m2, l2)
	m2 = mdKey(m2, l2, ":", "3", ":", "7", "enter")
	if got := l2.disp[l2.row].b.text; !strings.Contains(got, "Second.") {
		t.Fatalf(":3:7 landed %q", got)
	}
}

// Only the rendered view's prompt takes a column: every other host's stays
// digits only.
func TestLineJumpColumnIsOptIn(t *testing.T) {
	t.Parallel()
	var j lineJump
	j.open()
	for _, r := range "12:5" {
		j.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if j.digits != "125" {
		t.Fatalf("a plain prompt took %q", j.digits)
	}
	j = lineJump{cols: true}
	j.open()
	for _, r := range ":12:5:6" { // no leading colon, one colon
		j.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if j.digits != "12:56" {
		t.Fatalf("the column prompt took %q", j.digits)
	}
	if ev, n := j.key(tea.KeyMsg{Type: tea.KeyEnter}); ev != jumpGo || n != 12 || j.col != 56 {
		t.Fatalf("enter: %v %d col %d", ev, n, j.col)
	}
}
