package tui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/gittest"
	"github.com/homeend/gigagit/internal/model"
)

// autoDiff opens the working-tree diff of doc.md (committed → working) with
// [ui] rendered_diff set to on, and returns the model once the load landed
// plus the load's messages (to replay a reload).
func autoDiff(t *testing.T, committed, working string, on bool) (Model, []tea.Msg) {
	t.Helper()
	dir := gittest.BasicRepo(t, "hi\n")
	write := func(s string) {
		if err := os.WriteFile(filepath.Join(dir, "doc.md"), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(committed)
	gitRun(t, dir, "add", "doc.md")
	gitRun(t, dir, "commit", "-m", "doc")
	write(working)
	m := New(domain.Open(dir))
	m.cfg = config.Defaults()
	m.cfg.UI.RenderedDiff = on
	m.currentWorktree = dir
	m.ready, m.loading = true, false
	m.width, m.height = 120, 40
	st, err := m.svc.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	m = m.withStatus(st)
	var f model.FileStatus
	for _, s := range m.status.Files {
		if s.Path == "doc.md" {
			f = s
		}
	}
	if f.Path == "" {
		t.Fatal("doc.md is not in the status")
	}
	tm, cmd := m.openStatusDiff(f, false)
	msgs := flattenCmd(t, cmd)
	m = tm.(Model)
	for _, msg := range msgs {
		tm, next := m.Update(msg)
		m = pumpAll(t, tm.(Model), next)
	}
	return m, msgs
}

func TestRenderedDiffSettingOpensTheViewOnce(t *testing.T) {
	t.Parallel()
	m, msgs := autoDiff(t, "# Doc\n\nold words\n", "# Doc\n\nnew words\n", true)
	l, ok := m.topLayer().(*mdDiffLayer)
	if !ok || !l.auto {
		t.Fatalf("the setting left %T on top", m.topLayer())
	}
	// M shows the source diff, and a reload of it does not bring the view back.
	m, _ = l.update(m, keyMsg("M"))
	dv, ok := m.topLayer().(*diffView)
	if !ok {
		t.Fatalf("M left %T on top", m.topLayer())
	}
	for _, msg := range msgs {
		tm, _ := m.Update(msg)
		m = tm.(Model)
	}
	if _, again := m.topLayer().(*mdDiffLayer); again {
		t.Fatal("a reload of the diff opened the rendered view again")
	}
	// M by hand: an ordinary view, esc is back on the diff.
	m, _ = dv.update(m, keyMsg("M"))
	l, ok = m.topLayer().(*mdDiffLayer)
	if !ok || l.auto {
		t.Fatalf("M by hand: %T auto=%v", m.topLayer(), ok && l.auto)
	}
	m, _ = l.update(m, keyMsg("esc"))
	if _, ok := m.topLayer().(*diffView); !ok {
		t.Fatalf("esc on a view opened by hand left %T", m.topLayer())
	}
}

// The view the setting opened stands for its diff: esc leaves both.
func TestRenderedDiffSettingEscLeavesTheDiff(t *testing.T) {
	t.Parallel()
	m, _ := autoDiff(t, "# Doc\n\nold words\n", "# Doc\n\nnew words\n", true)
	l, ok := m.topLayer().(*mdDiffLayer)
	if !ok {
		t.Fatalf("%T on top", m.topLayer())
	}
	m, _ = l.update(m, keyMsg("esc"))
	if m.diffLayer() != nil || layerOf[*mdDiffLayer](m) != nil {
		t.Fatalf("esc left %T on top", m.topLayer())
	}
}

func TestRenderedDiffSettingOffAndFormattingOnly(t *testing.T) {
	t.Parallel()
	m, _ := autoDiff(t, "# Doc\n\nold words\n", "# Doc\n\nnew words\n", false)
	if _, ok := m.topLayer().(*diffView); !ok {
		t.Fatalf("setting off: %T on top", m.topLayer())
	}
	// A change the rendered text does not show stays the source diff — the
	// rendered view would hide it.
	m, _ = autoDiff(t, "# Doc\n\nsome words here\n", "# Doc\n\nsome words\nhere\n", true)
	if _, ok := m.topLayer().(*diffView); !ok {
		t.Fatalf("formatting-only change: %T on top", m.topLayer())
	}
	if m.diffNotice == "" {
		t.Error("no notice says why the source diff is shown")
	}
}
