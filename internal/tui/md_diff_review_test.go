package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Review finding: after a scroll past the last change, p is the change just
// above — never the one before it.
func TestMdDiffPrevAfterScrollingPastTheLast(t *testing.T) {
	t.Parallel()
	old := "First old.\n\n" + paras(30) + "Second old.\n\n" + paras(30) + "Third old.\n\n" + paras(60)
	new := "First new.\n\n" + paras(30) + "Second new.\n\n" + paras(30) + "Third new.\n\n" + paras(60)
	m, l := mdLayerFor(t, old, new, 100, 20)
	m = mdKey(m, l, "end", "p")
	s := strings.Join(mdScreen(m, l), "\n")
	if !strings.Contains(s, "change 3/3") || !strings.Contains(s, "Third new.") {
		t.Fatalf("end, p:\n%s", s)
	}
	m = mdKey(m, l, "home", "end", "n")
	if s := strings.Join(mdScreen(m, l), "\n"); !strings.Contains(s, "change 3/3") {
		t.Fatalf("end, n:\n%s", s)
	}
}

// Review finding: on a very short terminal n still steps.
func TestMdDiffNextOnAShortTerminal(t *testing.T) {
	t.Parallel()
	old := "First old.\n\n" + paras(10) + "Second old.\n"
	new := "First new.\n\n" + paras(10) + "Second new.\n"
	m, l := mdLayerFor(t, old, new, 100, 4)
	m = mdKey(m, l, "n")
	if s := strings.Join(mdScreen(m, l), "\n"); !strings.Contains(s, "change 2/2") || !strings.Contains(s, "Second new.") {
		t.Fatalf("n at height 4:\n%s", s)
	}
}

// Review finding: a rendered alignment the size guard skipped says so.
func TestMdDiffSaysWhenAlignmentWasSkipped(t *testing.T) {
	t.Parallel()
	var o, n strings.Builder
	for i := 0; i < 2600; i++ {
		fmt.Fprintf(&o, "Old paragraph %d.\n\n", i)
		fmt.Fprintf(&n, "New paragraph %d.\n\n", i)
	}
	m, l := mdLayerFor(t, o.String(), n.String(), 100, 20)
	if !l.truncated {
		t.Skip("the aligner aligned it: the guard did not fire at this size")
	}
	if head := mdScreen(m, l)[0]; !strings.Contains(head, "alignment skipped") {
		t.Fatalf("header: %q", head)
	}
}

// Review finding: text that only changes how it LOOKS (bold → plain) is a
// change in the rendered view.
func TestMdDiffEmphasisChangeIsAChange(t *testing.T) {
	t.Parallel()
	_, l := mdLayerFor(t, "Some **bold** text.\n", "Some bold text.\n", 100, 20)
	if len(l.starts) != 1 {
		t.Fatalf("changes = %d, want 1", len(l.starts))
	}
}

// Review finding: a comparison is refused as what it is, not as "not markdown".
func TestMdDiffRefusesAComparisonByName(t *testing.T) {
	t.Parallel()
	m := mdModelFor("a.md ↔ b.md", "old\n", "new\n", 100, 30)
	m.diffLayer().compare = true
	_, why := m.openMdDiff()
	if why == "" || strings.Contains(why, "files only") {
		t.Fatalf("why = %q", why)
	}
}

// Review finding: the view goes with the diff under it.
func TestMdDiffClosesWithItsDiff(t *testing.T) {
	t.Parallel()
	m, _ := mdLayerFor(t, "old\n", "new\n", 100, 30)
	if got := m.closeWindows(); got.topLayer() != nil {
		t.Fatalf("closeWindows left %T", got.topLayer())
	}
	nm, _ := m.Update(tea.WindowSizeMsg{Width: 50, Height: 30})
	if top := nm.(Model).topLayer(); top != nil {
		t.Fatalf("a narrow resize left %T", top)
	}
}

// Review finding: a path that does not fit keeps its file name.
func TestMdDiffHeaderKeepsTheFileName(t *testing.T) {
	t.Parallel()
	m := mdModelFor("docs/superpowers/specs/a/very/long/directory/chain/of/names/design.md", "old\n", "new\n", 70, 20)
	m, _ = m.openMdDiff()
	l := m.topLayer().(*mdDiffLayer)
	if head := mdScreen(m, l)[0]; !strings.Contains(head, "design.md") {
		t.Fatalf("header: %q", head)
	}
}

// The texts are parsed when they change, not when the view is laid out
// again: opening, tab, m, f, a resize and the diagram count are one parse.
func TestMdDiffParsesEachTextOnce(t *testing.T) {
	t.Parallel()
	m := mdModelFor("spec.md", "# Old\n\n"+paras(30), "# New\n\n"+paras(30)+"\nMore.\n", 120, 30)
	m = tempPromptStore(t, m)
	m, why := m.openMdDiff()
	l, ok := m.topLayer().(*mdDiffLayer)
	if !ok {
		t.Fatalf("no view: %q", why)
	}
	m = mdKey(m, l, "tab", "h", "f", "f", "tab", "n", "p", "g", "g")
	m.width, m.height = 90, 24
	mdScreen(m, l)
	m.width, m.height = 140, 40
	mdScreen(m, l)
	if l.parses != 1 {
		t.Fatalf("the texts were parsed %d times, want once", l.parses)
	}
	// another text is another parse — one
	l.new += "\nAnd more.\n"
	l.gen++
	mdScreen(m, l)
	mdKey(m, l, "tab")
	if l.parses != 2 {
		t.Fatalf("after a new text: %d parses, want 2", l.parses)
	}
}

// The focused change is the one n / p landed, across tab and a resize: a
// re-layout must not hand the focus to an earlier change that happens to be
// on screen above it.
func TestMdDiffFocusedChangeSurvivesARelayout(t *testing.T) {
	t.Parallel()
	old := paras(12)
	new := strings.Replace(strings.Replace(old, "number 6 stays", "number 6 moved", 1), "number 7 stays", "number 7 moved", 1)
	m := mdModelFor("spec.md", old, new, 140, 30)
	m = tempPromptStore(t, m)
	m, _ = m.openMdDiff()
	l := m.topLayer().(*mdDiffLayer)
	mdScreen(m, l)
	if len(l.starts) != 2 {
		t.Fatalf("changes: %d, want 2", len(l.starts))
	}
	m = mdKey(m, l, "n", "n")
	if l.cur != 1 {
		t.Fatalf("n n focused change %d, want the second", l.cur+1)
	}
	m = mdKey(m, l, "tab")
	if l.cur != 1 {
		t.Fatalf("tab moved the focus to change %d", l.cur+1)
	}
	m.width = 100
	mdScreen(m, l)
	if l.cur != 1 {
		t.Fatalf("a resize moved the focus to change %d", l.cur+1)
	}
}

// A kept focus must not strand n: deep inside a long change whose start is
// above the screen, a re-layout leaves the focus to the scroll rule.
func TestMdDiffNextChangeWorksAfterARelayoutInsideALongChange(t *testing.T) {
	t.Parallel()
	var a, b strings.Builder
	a.WriteString("# T\n\n```\n")
	b.WriteString("# T\n\n```\n")
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&a, "old line %d\n", i)
		fmt.Fprintf(&b, "new line %d\n", i)
	}
	a.WriteString("```\n\n" + paras(6) + "\nLast old.\n")
	b.WriteString("```\n\n" + paras(6) + "\nLast new.\n")
	m := mdModelFor("spec.md", a.String(), b.String(), 140, 30)
	m = tempPromptStore(t, m)
	m, _ = m.openMdDiff()
	l := m.topLayer().(*mdDiffLayer)
	mdScreen(m, l)
	if len(l.starts) != 2 {
		t.Fatalf("changes: %d, want 2", len(l.starts))
	}
	for i := 0; i < 45; i++ {
		m = mdKey(m, l, "down")
	}
	m.width = 120
	mdScreen(m, l)
	m = mdKey(m, l, "n")
	if l.cur != 1 || l.row < l.starts[1] {
		t.Fatalf("n after a resize: change %d, row %d (the second starts at %d)", l.cur+1, l.row, l.starts[1])
	}
}

// A heading whose level alone changed is a change, and says so: the view
// draws every level alike, so both rows name their level. The tag is not
// part of the text — a search does not find it, a copy does not take it.
func TestHeadingLevelChangeIsShownAndNamed(t *testing.T) {
	t.Parallel()
	old := "# Top\n\n## Section title\n\nBody text.\n\n## Other\n\nmore\n"
	new := "# Top\n\n### Section title\n\nBody text.\n\n## Other one\n\nmore\n"
	m, l := mdLayerFor(t, old, new, 140, 30)
	if len(l.starts) != 2 {
		t.Fatalf("changes: %d, want the level change and the reworded heading", len(l.starts))
	}
	var tagged []string
	for _, side := range l.rows {
		for _, r := range side {
			if r.tag != "" {
				tagged = append(tagged, r.text+" "+r.tag)
			}
		}
	}
	if want := []string{"Section title (level 2)", "Section title (level 3)"}; !slices.Equal(tagged, want) {
		t.Fatalf("tags %q, want %q (a reworded heading carries none)", tagged, want)
	}
	for _, single := range []bool{false, true} {
		l.pref.Single = single
		body := mdBody(m, l)
		if !strings.Contains(body, "Section title  (level 2)") || !strings.Contains(body, "Section title  (level 3)") {
			t.Fatalf("single=%v: the levels are not on screen:\n%s", single, body)
		}
		if strings.Contains(body, "Other  (level") || strings.Contains(body, "Top  (level") {
			t.Fatalf("single=%v: a tag where the level did not change:\n%s", single, body)
		}
	}
	for _, sl := range l.searchLines() {
		if strings.Contains(sl.text, "(level") {
			t.Fatalf("the tag is searchable: %q", sl.text)
		}
	}
	// no room in the column: the heading gives up its end, the tag stays
	long := strings.Repeat("word ", 30)
	m2, l2 := mdLayerFor(t, "## "+long+"\n", "### "+long+"\n", 60, 30)
	body := mdBody(m2, l2)
	if !strings.Contains(body, "(level 2)") || !strings.Contains(body, "(level 3)") || !strings.Contains(body, "…") {
		t.Fatalf("a full row lost its tag:\n%s", body)
	}
	for _, line := range strings.Split(body, "\n") {
		if w := lipgloss.Width(line); w > 60 {
			t.Fatalf("a tagged row is %d wide:\n%s", w, line)
		}
	}
	// the same level: no change at all, as before
	if _, l3 := mdLayerFor(t, "## A\n\ntext\n", "## A\n\ntext\n", 100, 30); len(l3.starts) != 0 {
		t.Fatalf("an unchanged heading is a change: %d", len(l3.starts))
	}
}
