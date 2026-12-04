package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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
	return autoDiffWith(t, committed, working, on, nil)
}

// autoDiffWith is autoDiff; loading runs on the model while the diff is
// still loading (what the reader, or an operation, did meanwhile).
func autoDiffWith(t *testing.T, committed, working string, on bool, loading func(Model) Model) (Model, []tea.Msg) {
	t.Helper()
	dir := gittest.BasicRepo(t, "hi\n")
	write := func(s string) {
		if err := os.WriteFile(filepath.Join(dir, "doc.md"), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(committed)
	if err := os.WriteFile(filepath.Join(dir, "more.md"), []byte("# More\n\none\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", "doc.md", "more.md")
	gitRun(t, dir, "commit", "-m", "doc")
	write(working)
	if err := os.WriteFile(filepath.Join(dir, "more.md"), []byte("# More\n\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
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
	if loading != nil {
		m = loading(m)
	}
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

// A view reused for another file is a reader walking the source diff: the
// setting leaves it alone (the view would take the next step key, and its
// esc would close the diff under them).
func TestRenderedDiffSettingSkipsAFileStep(t *testing.T) {
	t.Parallel()
	m, _ := autoDiff(t, "# Doc\n\nold words\n", "# Doc\n\nnew words\n", true)
	l, ok := m.topLayer().(*mdDiffLayer)
	if !ok {
		t.Fatalf("%T on top", m.topLayer())
	}
	m, _ = l.update(m, keyMsg("M")) // the reader chose the source
	var next model.FileStatus
	for _, s := range m.status.Files {
		if s.Path == "more.md" {
			next = s
		}
	}
	tm, cmd := m.openStatusDiff(next, false)
	m = pumpAll(t, tm.(Model), cmd)
	dv, ok := m.topLayer().(*diffView)
	if !ok || dv.title != "more.md" {
		t.Fatalf("after the step: %T", m.topLayer())
	}
}

// What the reader does on the loading diff is theirs, and a question on
// screen is never replaced by the view's own.
func TestRenderedDiffSettingYieldsToWhatIsOnScreen(t *testing.T) {
	t.Parallel()
	withDiagram := "# Doc\n\nnew words\n\n```mermaid\ngraph LR\n  A --> B\n```\n"
	asked := &decisionState{}
	m, _ := autoDiffWith(t, "# Doc\n\nold words\n", withDiagram, true, func(m Model) Model {
		m.modal = asked
		return m
	})
	if _, ok := m.topLayer().(*mdDiffLayer); ok || m.modal != asked {
		t.Fatalf("a modal was up: top %T, modal kept %v", m.topLayer(), m.modal == asked)
	}
	m, _ = autoDiffWith(t, "# Doc\n\nold words\n", "# Doc\n\nnew words\n", true, func(m Model) Model {
		m.diffLayer().search.typing = true
		return m
	})
	if _, ok := m.topLayer().(*mdDiffLayer); ok {
		t.Fatal("the view opened under a search being typed")
	}
}

// Switching rendered diffs off writes the global file; a repository whose
// own settings turn them on keeps them on (a true in any layer wins), and
// Settings says so instead of showing "off".
func TestRenderedDiffOffWhileTheRepoTurnsItOn(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := footerModel()
	m.repoConfigPath = filepath.Join(t.TempDir(), ".gg.toml")
	// no repo setting: off is off
	m.cfg.UI.RenderedDiff = true
	m = m.toggleRenderedDiff()
	if m.cfg.UI.RenderedDiff || m.statusMsg != "rendered diffs off" {
		t.Fatalf("no repo setting: on=%v %q", m.cfg.UI.RenderedDiff, m.statusMsg)
	}
	m = m.toggleRenderedDiff()
	if !m.cfg.UI.RenderedDiff {
		t.Fatal("on again")
	}
	// the repository turns it on
	if err := os.WriteFile(m.repoConfigPath, []byte("[ui]\nrendered_diff = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m = m.toggleRenderedDiff()
	if !m.cfg.UI.RenderedDiff || !strings.Contains(m.statusMsg, "this repo's settings turn them on") {
		t.Fatalf("the repo's setting: on=%v %q", m.cfg.UI.RenderedDiff, m.statusMsg)
	}
	if g, err := config.Load(config.DefaultGlobalPath(), ""); err != nil || g.UI.RenderedDiff {
		t.Fatalf("the global file was not written off: %v %v", g.UI.RenderedDiff, err)
	}
}
