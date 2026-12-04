package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/gittest"
	"github.com/homeend/gigagit/internal/textdiff"
)

// stepRepoModel is the rendered view over a.md's working-tree diff, opened
// from a Files panel that lists a.md, b.txt and c.md.
func stepRepoModel(t *testing.T) (Model, *mdDiffLayer) {
	t.Helper()
	dir := gittest.BasicRepo(t, "hi\n")
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []string{"a.md", "b.txt", "c.md"} {
		write(n, "# "+n+"\n\nold words\n")
	}
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-m", "docs")
	for _, n := range []string{"a.md", "b.txt", "c.md"} {
		write(n, "# "+n+"\n\nnew words\n")
	}
	m := New(domain.Open(dir))
	m.cfg = config.Defaults()
	m.currentWorktree = dir
	m.ready, m.loading = true, false
	m.width, m.height = 120, 40
	st, err := m.svc.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	m = m.withStatus(st)
	m.focus = panelFiles
	for s, i := range m.displayIndices(panelFiles) {
		if i != reviewRowIdx && m.status.Files[i].Path == "a.md" {
			m.sel[panelFiles] = s
			tm, cmd := m.openStatusDiff(m.status.Files[i], false)
			m = pumpAll(t, tm.(Model), cmd)
		}
	}
	m, why := m.openMdDiff()
	l, ok := m.topLayer().(*mdDiffLayer)
	if !ok {
		t.Fatalf("no rendered view of a.md: %q", why)
	}
	return m, l
}

// stepped presses key in the rendered view on top and runs what it sent for.
func stepped(t *testing.T, m Model, key string) (Model, *mdDiffLayer) {
	t.Helper()
	l := m.topLayer().(*mdDiffLayer)
	m, cmd := l.update(m, keyMsg(key))
	m = pumpAll(t, m, cmd)
	nl, _ := m.topLayer().(*mdDiffLayer)
	return m, nl
}

func TestRenderedViewStepsToTheNextRenderableFile(t *testing.T) {
	t.Parallel()
	m, _ := stepRepoModel(t)
	m, l := stepped(t, m, "N")
	if l == nil || l.title != "c.md" || m.mdStep != nil {
		t.Fatalf("N passes over b.txt and opens c.md rendered: top %T, layer %+v, owed %v", m.topLayer(), l, m.mdStep)
	}
	if dv := m.diffLayer(); dv == nil || dv.title != "c.md" {
		t.Fatalf("the diff below is %v", dv)
	}
	m, l = stepped(t, m, "N")
	if l == nil || l.title != "c.md" || !strings.Contains(m.statusMsg, "no next file") {
		t.Fatalf("past the last file: layer %v, status %q", l, m.statusMsg)
	}
	m, l = stepped(t, m, "P")
	if l == nil || l.title != "a.md" {
		t.Fatalf("P goes back to a.md: top %T", m.topLayer())
	}
	if m, l = stepped(t, m, "P"); l == nil || l.title != "a.md" || !strings.Contains(m.statusMsg, "no previous file") {
		t.Fatalf("before the first file: layer %v, status %q", l, m.statusMsg)
	}
	if head := mdScreen(m, l)[0]; !strings.Contains(head, "no previous file") {
		t.Fatalf("the header does not say so (running %v, sticky %q): %q", m.running, m.stickyMsg, head)
	}
}

// The view a step owes is dropped when the reader opened another diff
// meanwhile, and the old view is gone while the next file loads.
func TestRenderedViewStepClosesTheOldViewWhileLoading(t *testing.T) {
	t.Parallel()
	m, l := stepRepoModel(t)
	m, cmd := l.update(m, keyMsg("N"))
	if _, ok := m.topLayer().(*diffView); !ok || m.mdStep == nil || m.mdStep.tag != m.diffTag || cmd == nil {
		t.Fatalf("while c.md loads: top %T, owed %+v, tag %q", m.topLayer(), m.mdStep, m.diffTag)
	}
	m.mdStep.tag = "another diff"
	m = pumpAll(t, m, cmd)
	if _, ok := m.topLayer().(*diffView); !ok || m.mdStep != nil {
		t.Fatalf("a step for another load opened %T (owed %v)", m.topLayer(), m.mdStep)
	}
}

// Esc on the loading diff and a new open of that same file is a new view:
// the step is not owed to it. And a reader typing a search on the loading
// diff keeps the keys.
func TestRenderedViewStepIsOwedToItsOwnViewOnly(t *testing.T) {
	t.Parallel()
	for name, spoil := range map[string]func(*Model){
		"another view": func(m *Model) { m.mdStep.dv = &diffView{} },
		"a search":     func(m *Model) { m.diffLayer().search.typing = true },
	} {
		m, l := stepRepoModel(t)
		m, cmd := l.update(m, keyMsg("N"))
		if m.mdStep == nil || m.mdStep.dv != m.diffLayer() {
			t.Fatalf("%s: owed %+v", name, m.mdStep)
		}
		spoil(&m)
		m = pumpAll(t, m, cmd)
		if _, ok := m.topLayer().(*diffView); !ok || m.mdStep != nil {
			t.Fatalf("%s: the step opened %T (owed %v)", name, m.topLayer(), m.mdStep)
		}
	}
}

func TestRenderedViewStepOntoAConflictedStackFileSaysWhy(t *testing.T) {
	t.Parallel()
	m, v := mdStackOf(t)
	v.stk.files[2].d, v.stk.files[2].conflict = nil, true
	v.rebuildLines()
	lo, _ := v.fileLineRange(0)
	v.setCursorLine(lo+1, m.diffBodyRows())
	m, _ = m.openMdDiff()
	m, _ = m.topLayer().(*mdDiffLayer).update(m, keyMsg("N"))
	if _, ok := m.topLayer().(*diffView); !ok || v.stk.mdWant != 0 || m.diffNotice == "" || v.curFile() != 2 {
		t.Fatalf("top %T, owed %d, notice %q, cursor in file %d", m.topLayer(), v.stk.mdWant, m.diffNotice, v.curFile())
	}
}

// A stack rebuilt while the file loaded holds other files at that index.
func TestRenderedViewStepIsDroppedWhenTheStackWasRebuilt(t *testing.T) {
	t.Parallel()
	m, v := mdStackOf(t)
	late := v.stk.files[2].d
	v.stk.files[2].d, v.stk.files[2].load = nil, stackLoading
	v.stk.inflight = 1
	v.rebuildLines()
	lo, _ := v.fileLineRange(0)
	v.setCursorLine(lo+1, m.diffBodyRows())
	m, _ = m.openMdDiff()
	m, _ = m.topLayer().(*mdDiffLayer).update(m, keyMsg("N"))
	v.stk.gen++
	m, _ = m.applyStackFile(stackFileMsg{gen: v.stk.gen, idx: 2, view: late})
	if _, ok := m.topLayer().(*diffView); !ok || v.stk.mdWant != 0 {
		t.Fatalf("top %T, owed %d", m.topLayer(), v.stk.mdWant)
	}
}

func mdStackOf(t *testing.T) (Model, *diffView) {
	t.Helper()
	rows := func(old, new string) []textdiff.Row {
		return textdiff.Compare([]byte(old), []byte(new), textdiff.Options{}).Rows
	}
	v := stackViewOf(t, rows("# A\n\nalpha\n", "# A\n\nalpha two\n"), rows("x\n", "y\n"), rows("# C\n\ngamma\n", "# C\n\ngamma two\n"))
	for i, p := range []string{"a.md", "x.go", "c.md"} {
		v.stk.files[i].path = p
	}
	m := diffModel()
	m.height, m.width = 24, 120
	m = m.pushLayer(v)
	v.relayout(v.width)
	lo, _ := v.fileLineRange(0)
	v.setCursorLine(lo+1, m.diffBodyRows())
	return m, v
}

func TestRenderedViewStepsThroughAStackedDiff(t *testing.T) {
	t.Parallel()
	m, v := mdStackOf(t)
	m, why := m.openMdDiff()
	if _, ok := m.topLayer().(*mdDiffLayer); !ok {
		t.Fatalf("no rendered view: %q", why)
	}
	m, l := stepped(t, m, "N")
	if l == nil || l.title != "c.md" || v.curFile() != 2 {
		t.Fatalf("N: top %T, cursor in file %d", m.topLayer(), v.curFile())
	}
	if m, l = stepped(t, m, "N"); l == nil || l.title != "c.md" || !strings.Contains(m.statusMsg, "no next file") {
		t.Fatalf("past the last: %v, %q", l, m.statusMsg)
	}
	if m, l = stepped(t, m, "P"); l == nil || l.title != "a.md" || v.curFile() != 0 {
		t.Fatalf("P: top %T, cursor in file %d", m.topLayer(), v.curFile())
	}
}

func TestRenderedViewStepWaitsForAStackFileStillLoading(t *testing.T) {
	t.Parallel()
	m, v := mdStackOf(t)
	late := v.stk.files[2].d
	v.stk.files[2].d, v.stk.files[2].load = nil, stackLoading
	v.stk.inflight = 1
	v.rebuildLines()
	lo, _ := v.fileLineRange(0)
	v.setCursorLine(lo+1, m.diffBodyRows())
	m, _ = m.openMdDiff()
	l := m.topLayer().(*mdDiffLayer)
	m, _ = l.update(m, keyMsg("N"))
	if _, ok := m.topLayer().(*diffView); !ok || v.stk.mdWant != 3 || v.curFile() != 2 {
		t.Fatalf("while c.md loads: top %T, owed %d, cursor in file %d", m.topLayer(), v.stk.mdWant, v.curFile())
	}
	m, _ = m.applyStackFile(stackFileMsg{gen: v.stk.gen, idx: 2, view: late})
	if l, ok := m.topLayer().(*mdDiffLayer); !ok || l.title != "c.md" || v.stk.mdWant != 0 {
		t.Fatalf("after the load: top %T, owed %d", m.topLayer(), v.stk.mdWant)
	}
}

func TestRenderedViewStepsThroughAStackedSplit(t *testing.T) {
	t.Parallel()
	m, _, sp := stackedSplitModel(t)
	sp.stream.files[0].path, sp.stream.files[2].path = "a.md", "c.md"
	sp.d.p.cur = sp.stream.files[0].hdr
	m = m.openRenderedStackFile(sp)
	l, ok := m.topLayer().(*mdDiffLayer)
	if !ok || l.title != "a.md" || l.stack != sp {
		t.Fatalf("M on a.md: top %T, status %q", m.topLayer(), m.statusMsg)
	}
	if s := strings.Join(mdScreen(m, l), "\n"); !strings.Contains(s, "[N/P]") {
		t.Fatalf("the key line does not name N/P:\n%s", s)
	}
	m, l = stepped(t, m, "N")
	if l == nil || l.title != "c.md" || sp.stream.fileAt(sp.d.p.cur) != 2 {
		t.Fatalf("N: top %T, status %q", m.topLayer(), m.statusMsg)
	}
	if m, l = stepped(t, m, "N"); l == nil || l.title != "c.md" || !strings.Contains(m.statusMsg, "no next file") {
		t.Fatalf("past the last: %v, %q", l, m.statusMsg)
	}
	if m, l = stepped(t, m, "P"); l == nil || l.title != "a.md" {
		t.Fatalf("P: top %T, status %q", m.topLayer(), m.statusMsg)
	}
}

func TestRenderedFileHasNoFileToStepTo(t *testing.T) {
	t.Parallel()
	m, why := footerModel().openRenderedText("doc.md", "", "# Doc\n\ntext\n", 0, nil)
	l, ok := m.topLayer().(*mdDiffLayer)
	if !ok {
		t.Fatalf("no view: %q", why)
	}
	m, _ = l.update(m, keyMsg("N"))
	if m.topLayer() != layer(l) || !strings.Contains(m.statusMsg, "one file") {
		t.Fatalf("N in a file's own view: top %T, status %q", m.topLayer(), m.statusMsg)
	}
}

func TestMdHintDropsEntriesOnANarrowTerminal(t *testing.T) {
	t.Parallel()
	full := mdDiffHint()
	if got := fitHint(full, lipgloss.Width(full)); got != full {
		t.Fatalf("a line that fits is kept whole: %q", got)
	}
	for _, w := range []int{100, 80} {
		got := fitHint(full, w)
		if lipgloss.Width(got) > w {
			t.Fatalf("at %d the line is %d wide: %q", w, lipgloss.Width(got), got)
		}
		for _, k := range []string{"[/]", "[v]", "[esc]"} {
			if !strings.Contains(got, k) {
				t.Fatalf("at %d the line lost %s: %q", w, k, got)
			}
		}
	}
	if got := fitHint(full, 100); !strings.Contains(got, "[N/P]") || !strings.Contains(got, "[h]") || strings.Contains(got, "[g]") {
		t.Fatalf("at 100 the diagram key goes first: %q", got)
	}
}
