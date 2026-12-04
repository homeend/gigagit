package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/homeend/gigagit/internal/textdiff"
)

// mdModelFor opens the diff of title (old → new) in a w×h frame.
func mdModelFor(title, old, new string, w, h int) Model {
	res := textdiff.Compare([]byte(old), []byte(new), textdiff.Options{})
	v := diffViewWith(res.Rows, res.Blocks)
	v.title = title
	m := footerModel()
	m.width, m.height = w, h
	return m.pushLayer(v)
}

// mdLayerFor opens the rendered view over that diff.
func mdLayerFor(t *testing.T, old, new string, w, h int) (Model, *mdDiffLayer) {
	t.Helper()
	m, why := mdModelFor("spec.md", old, new, w, h).openMdDiff()
	l, ok := m.topLayer().(*mdDiffLayer)
	if !ok {
		t.Fatalf("no rendered view: %q", why)
	}
	l.render(m, "") // lay out
	return m, l
}

func mdKey(m Model, l *mdDiffLayer, keys ...string) Model {
	for _, k := range keys {
		m, _ = l.update(m, keyMsg(k))
	}
	l.render(m, "")
	return m
}

func mdScreen(m Model, l *mdDiffLayer) []string {
	return strings.Split(ansi.Strip(l.render(m, "")), "\n")
}

func paras(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "Paragraph number %d stays.\n\n", i)
	}
	return b.String()
}

func TestMdDiffOpensOnlyForMarkdown(t *testing.T) {
	t.Parallel()
	m, why := mdModelFor("a.go", "a\n", "b\n", 100, 30).openMdDiff()
	if _, ok := m.topLayer().(*mdDiffLayer); ok || why == "" {
		t.Fatalf("a.go opened the rendered view (why=%q)", why)
	}
	for _, p := range []string{"x.md", "X.MD", "d/y.markdown", "z.mdown"} {
		if !isMarkdownPath(p) {
			t.Errorf("%s is markdown", p)
		}
	}
}

func TestMdDiffRewrapIsNoChange(t *testing.T) {
	t.Parallel()
	old := "# T\n\nOne two three four five six seven eight nine ten.\n"
	new := "# T\n\nOne two three\nfour five six\nseven eight nine ten.\n"
	_, l := mdLayerFor(t, old, new, 120, 30)
	if len(l.starts) != 0 {
		t.Fatalf("a re-wrapped paragraph shows %d changes", len(l.starts))
	}
}

func TestMdDiffChangeCount(t *testing.T) {
	t.Parallel()
	old := "# T\n\n- one\n- two\n\nMiddle stays.\n\nEnd.\n"
	new := "# T\n\n- one\n- two changed\n\nMiddle stays.\n\nA new paragraph.\n\nEnd.\n"
	_, l := mdLayerFor(t, old, new, 120, 30)
	if len(l.starts) != 2 {
		t.Fatalf("changes = %d, want 2", len(l.starts))
	}
}

func TestMdDiffRowsFitFrame(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("word ", 60)
	table := "| " + strings.Repeat("column ", 25) + "| b |\n|---|---|\n| 1 | 2 |\n"
	old := "# T\n\n" + long + "\n\n" + table
	new := "# T\n\n" + long + "more\n\n" + table + "\nAdded.\n"
	for _, w := range []int{40, 100, 200, 300} {
		for _, single := range []bool{false, true} {
			m, l := mdLayerFor(t, old, new, w, 20)
			if single {
				m = mdKey(m, l, "tab")
			}
			lines := mdScreen(m, l)
			if len(lines) != 20 {
				t.Fatalf("w=%d single=%v: %d lines, want 20", w, single, len(lines))
			}
			for i, ln := range lines {
				if got := lipgloss.Width(ln); got != w {
					t.Fatalf("w=%d single=%v line %d is %d wide: %q", w, single, i, got, ln)
				}
			}
			if l.colW > 120 {
				t.Fatalf("w=%d single=%v: column %d over the reading width", w, single, l.colW)
			}
			for _, d := range l.disp {
				for _, r := range []mdRow{d.a, d.b} {
					if n := lipgloss.Width(r.text); n > l.colW {
						t.Fatalf("w=%d single=%v: a row is %d wide in a %d column: %q", w, single, n, l.colW, r.text)
					}
				}
			}
		}
	}
}

func TestMdDiffAddedAndDeletedFile(t *testing.T) {
	t.Parallel()
	doc := "# T\n\nText.\n"
	for _, c := range [][2]string{{"", doc}, {doc, ""}} {
		m, l := mdLayerFor(t, c[0], c[1], 100, 20)
		if len(l.starts) != 1 {
			t.Fatalf("%q→%q: changes = %d, want 1", c[0], c[1], len(l.starts))
		}
		mdKey(m, l, "tab", "f", "n", "p", "end", "home")
	}
}

func TestMdDiffCRLF(t *testing.T) {
	t.Parallel()
	m, l := mdLayerFor(t, "# T\r\n\r\nold text\r\n", "# T\r\n\r\nnew text\r\n", 100, 20)
	if s := l.render(m, ""); strings.Contains(s, "\r") {
		t.Fatal("a carriage return reached the screen")
	}
	if len(l.starts) != 1 {
		t.Fatalf("changes = %d, want 1", len(l.starts))
	}
}

func TestMdDiffFold(t *testing.T) {
	t.Parallel()
	old := paras(40) + "Last line old.\n"
	new := paras(40) + "Last line new.\n"
	m, l := mdLayerFor(t, old, new, 100, 20)
	full := len(l.disp)
	m = mdKey(m, l, "f")
	if len(l.disp) >= full {
		t.Fatalf("fold kept %d of %d rows", len(l.disp), full)
	}
	if s := strings.Join(mdScreen(m, l), "\n"); !strings.Contains(s, "unchanged lines") || !strings.Contains(s, "Last line new.") {
		t.Fatalf("folded screen:\n%s", s)
	}
	mdKey(m, l, "f")
	if len(l.disp) != full {
		t.Fatalf("unfold: %d rows, want %d", len(l.disp), full)
	}
}

func TestMdDiffNextPrevChange(t *testing.T) {
	t.Parallel()
	old := "First old.\n\n" + paras(30) + "Second old.\n\n" + paras(30) + "Third old.\n"
	new := "First new.\n\n" + paras(30) + "Second new.\n\n" + paras(30) + "Third new.\n"
	m, l := mdLayerFor(t, old, new, 100, 20)
	head := func() string { return mdScreen(m, l)[0] }
	if !strings.Contains(head(), "change 1/3") {
		t.Fatalf("header: %q", head())
	}
	m = mdKey(m, l, "n")
	if !strings.Contains(head(), "change 2/3") || !strings.Contains(strings.Join(mdScreen(m, l), "\n"), "Second new.") {
		t.Fatalf("after n:\n%s", strings.Join(mdScreen(m, l), "\n"))
	}
	m = mdKey(m, l, "n", "n")
	if !strings.Contains(head(), "change 3/3") || !strings.Contains(strings.Join(mdScreen(m, l), "\n"), "Third new.") {
		t.Fatalf("after n n n: %q", head())
	}
	m = mdKey(m, l, "p")
	if !strings.Contains(head(), "change 2/3") {
		t.Fatalf("after p: %q", head())
	}
	m = mdKey(m, l, "p", "p", "p")
	if !strings.Contains(head(), "change 1/3") || l.offset != 0 {
		t.Fatalf("p at the first: %q offset %d", head(), l.offset)
	}
}

func TestMdDiffOneColumnOrder(t *testing.T) {
	t.Parallel()
	m, l := mdLayerFor(t, "- one\n- two\n", "- one\n- two changed\n", 100, 20)
	m = mdKey(m, l, "tab")
	lines := mdScreen(m, l)
	for i, ln := range lines {
		if strings.HasPrefix(strings.TrimSpace(ln), "- ") && strings.Contains(ln, "two") {
			if nx := strings.TrimSpace(lines[i+1]); !strings.HasPrefix(nx, "+ ") || !strings.Contains(nx, "two changed") {
				t.Fatalf("under the old row: %q", nx)
			}
			return
		}
	}
	t.Fatalf("no old row:\n%s", strings.Join(lines, "\n"))
}

func TestMdDiffMarksOffThenOn(t *testing.T) {
	t.Parallel()
	_, l := mdLayerFor(t, "old text\n", "new text\n", 100, 20)
	row := l.disp[0]
	if row.kind != mdLinePair || row.rk == textdiff.Same {
		t.Fatalf("row = %+v", row)
	}
	if !l.marks() {
		t.Fatal("two columns mark the changes unless the user switched that off")
	}
	l.pref.Plain = true
	if l.marks() {
		t.Fatal("m did not take the marks away")
	}
	off := l.paint(0, row, 100)
	l.pref.Plain = false
	on := l.paint(0, row, 100)
	if ansi.Strip(off) != ansi.Strip(on) {
		t.Fatal("marks changed the text")
	}
	if l.pref.Single {
		t.Fatal("opens in two columns")
	}
}

func TestMdDiffResizeKeepsChange(t *testing.T) {
	t.Parallel()
	var long strings.Builder
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&long, "Paragraph %d is long enough that a narrow column has to wrap it over several rows.\n\n", i)
	}
	old := long.String() + "Middle old.\n\n" + long.String()
	new := long.String() + "Middle new.\n\n" + long.String()
	m, l := mdLayerFor(t, old, new, 200, 20)
	m = mdKey(m, l, "n")
	if s := strings.Join(mdScreen(m, l), "\n"); !strings.Contains(s, "Middle new.") {
		t.Fatalf("n did not land on the change:\n%s", s)
	}
	m.width = 60
	if s := strings.Join(mdScreen(m, l), "\n"); !strings.Contains(s, "Middle new.") {
		t.Fatalf("after the resize the change left the screen:\n%s", s)
	}
}

func TestMdDiffEscRestoresDiff(t *testing.T) {
	t.Parallel()
	for _, k := range []string{"esc", "M"} {
		m, l := mdLayerFor(t, "old\n", "new\n", 100, 20)
		m, _ = l.update(m, keyMsg(k))
		if _, ok := m.topLayer().(*diffView); !ok {
			t.Fatalf("%s: top layer is %T", k, m.topLayer())
		}
	}
}

func TestMdDiffStackPicksCursorFile(t *testing.T) {
	t.Parallel()
	a := textdiff.Compare([]byte("a\n"), []byte("b\n"), textdiff.Options{})
	b := textdiff.Compare([]byte("old text\n"), []byte("new text\n"), textdiff.Options{})
	v := stackViewOf(t, a.Rows, b.Rows)
	v.stk.files[1].path = "b.md"
	m := footerModel().pushLayer(v)
	for i, ln := range v.lines {
		if ln.file == 1 && ln.isBody() {
			v.curLine = i
			break
		}
	}
	nm, why := m.openMdDiff()
	l, ok := nm.topLayer().(*mdDiffLayer)
	if !ok || l.title != "b.md" {
		t.Fatalf("cursor in b.md: layer %T, why %q", nm.topLayer(), why)
	}
	for i, ln := range v.lines {
		if ln.file == 0 && ln.isBody() {
			v.curLine = i
			break
		}
	}
	if nm, why := m.openMdDiff(); why == "" {
		t.Fatalf("cursor in f0.go opened %T", nm.topLayer())
	}
}
