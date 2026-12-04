package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/model"
)

const mdFileSample = "# Title\n\nSome **bold** text and `code`.\n\n- one\n- two\n"

// renderedOver presses M on the file viewer and returns the rendered view.
func renderedOver(t *testing.T, m Model, fv *fileViewer) (Model, *mdDiffLayer) {
	t.Helper()
	m, _ = fv.update(m, keyMsg("M"))
	l, ok := m.topLayer().(*mdDiffLayer)
	if !ok {
		t.Fatalf("M pushed no rendered view (status %q)", m.statusMsg)
	}
	l.render(m, "")
	return m, l
}

func TestRenderedFileShowsTheTextNotTheMarkup(t *testing.T) {
	t.Parallel()
	m, fv := viewerAt(t, "doc.md", mdFileSample, 0)
	m, l := renderedOver(t, m, fv)
	if !l.file || l.old != "" || l.new != strings.TrimSuffix(mdFileSample, "\n") && l.new != mdFileSample {
		t.Fatalf("the view holds file=%v old=%q new=%q", l.file, l.old, l.new)
	}
	screen := mdScreen(m, l)
	body := strings.Join(screen[1:len(screen)-1], "\n")
	for _, bad := range []string{"**", "# Title", "`code`", "+ "} {
		if strings.Contains(body, bad) {
			t.Errorf("the body shows %q:\n%s", bad, body)
		}
	}
	for _, want := range []string{"Title", "Some bold text and code.", "one", "two"} {
		if !strings.Contains(body, want) {
			t.Errorf("the body lacks %q:\n%s", want, body)
		}
	}
	if !strings.Contains(screen[0], "rendered: doc.md") || strings.Contains(screen[0], "change") {
		t.Errorf("header: %q", screen[0])
	}
	if got := strings.TrimSpace(screen[len(screen)-1]); got != mdFileHint() {
		t.Errorf("hint: %q", got)
	}
	for _, r := range l.disp {
		if r.kind != mdLineSame {
			t.Fatalf("a file row of kind %v", r.kind)
		}
	}
	// esc is back on the viewer, M too.
	back, _ := l.update(m, keyMsg("esc"))
	if back.topLayer() != layer(fv) {
		t.Fatalf("esc left %T on top", back.topLayer())
	}
	back, l = renderedOver(t, back, fv)
	back, _ = l.update(back, keyMsg("M"))
	if back.topLayer() != layer(fv) {
		t.Fatalf("M left %T on top", back.topLayer())
	}
}

// The keys that need two versions do nothing, and nothing is remembered.
func TestRenderedFileHasNoDiffKeys(t *testing.T) {
	t.Parallel()
	m, fv := viewerAt(t, "doc.md", mdFileSample, 0)
	m = tempPromptStore(t, m)
	m, l := renderedOver(t, m, fv)
	before := strings.Join(mdScreen(m, l), "\n")
	m = mdKey(m, l, "tab", "h", "f", "n", "p", "c")
	if _, ok := m.topLayer().(*mdDiffLayer); !ok {
		t.Fatalf("a diff key left the view: %T", m.topLayer())
	}
	if after := strings.Join(mdScreen(m, l), "\n"); after != before {
		t.Errorf("a diff key changed the screen:\n%s\n---\n%s", before, after)
	}
	if p := m.promptStore.MdDiff(); p.Single || p.Plain || p.Partial {
		t.Errorf("the file view saved diff choices: %+v", p)
	}
}

// A diff further down the stack is not this view's source: its texts and
// notes stay its own (diff → : on a hidden line → viewer → M).
func TestRenderedFileIgnoresADiffBelow(t *testing.T) {
	t.Parallel()
	m := mdModelFor("spec.md", "# Old\n\nold text\n", "# New\n\nnew text\n", 100, 30)
	m, why := m.openRenderedText("spec.md", "", "# Only\n\nthe file\n", 0, nil)
	l, ok := m.topLayer().(*mdDiffLayer)
	if !ok {
		t.Fatalf("no view: %q", why)
	}
	body := strings.Join(mdScreen(m, l), "\n")
	if l.new != "# Only\n\nthe file\n" || l.old != "" || strings.Contains(body, "new text") || strings.Contains(body, "old text") {
		t.Fatalf("the diff below leaked in: old=%q new=%q\n%s", l.old, l.new, body)
	}
	if _, _, ok := l.noteSource(m); ok {
		t.Fatal("the file view reads notes from a diff below")
	}
}

func TestRenderedFileLandsOnTheReadersLine(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&b, "Paragraph %d.\n\n", i)
	}
	m, fv := viewerAt(t, "long.md", b.String(), 41) // line 41 = paragraph 21
	m, l := renderedOver(t, m, fv)
	if got := l.cursorLabel(); got != "line 41" {
		t.Fatalf("cursor on %q, want line 41", got)
	}
	if row := l.disp[l.row]; !strings.Contains(row.b.text, "Paragraph 21.") {
		t.Fatalf("cursor row %q", row.b.text)
	}
	_ = m
}

func TestRenderedFileOnlyForRenderedKinds(t *testing.T) {
	t.Parallel()
	m, fv := viewerAt(t, "a.txt", "plain\n", 0)
	m, _ = fv.update(m, keyMsg("M"))
	if _, ok := m.topLayer().(*mdDiffLayer); ok {
		t.Fatal("a text file opened the rendered view")
	}
	m, fv = viewerAt(t, "empty.html", "<script>x()</script>\n", 0)
	m, _ = fv.update(m, keyMsg("M"))
	if _, ok := m.topLayer().(*mdDiffLayer); ok || !strings.Contains(m.statusMsg, "no text") {
		t.Fatalf("a page with no text: layer=%v status=%q", ok, m.statusMsg)
	}
}

func TestRenderedBlame(t *testing.T) {
	t.Parallel()
	m := footerModel()
	m.width, m.height = 100, 30
	b := newBlameView(navContext{path: "docs/a.md", rev: "0123456789abcdef"})
	b.loading = false
	for _, s := range strings.Split(strings.TrimSuffix(mdFileSample, "\n"), "\n") {
		b.lines = append(b.lines, model.BlameLine{Content: s})
	}
	b.sel = 4 // "- one"
	m = m.pushLayer(b)
	m, _ = b.update(m, keyMsg("M"))
	l, ok := m.topLayer().(*mdDiffLayer)
	if !ok {
		t.Fatalf("M in blame pushed nothing (status %q)", m.statusMsg)
	}
	screen := strings.Join(mdScreen(m, l), "\n")
	if !strings.Contains(screen, "Some bold text") || !strings.Contains(screen, "0123456") || l.cursorLabel() != "line 5" {
		t.Fatalf("label %q\n%s", l.cursorLabel(), screen)
	}
	if back, _ := l.update(m, keyMsg("esc")); back.topLayer() != layer(b) {
		t.Fatal("esc did not return to blame")
	}
	// not a rendered kind: blame keeps the key to itself
	g := newBlameView(navContext{path: "a.go"})
	g.lines = []model.BlameLine{{Content: "package a"}}
	m2 := footerModel().pushLayer(g)
	m2, _ = g.update(m2, keyMsg("M"))
	if _, ok := m2.topLayer().(*mdDiffLayer); ok {
		t.Fatal("blame of a Go file opened the rendered view")
	}
}
