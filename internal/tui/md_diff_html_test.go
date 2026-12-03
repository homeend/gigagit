package tui

import (
	"strings"
	"testing"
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
