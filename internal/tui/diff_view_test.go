package tui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/gitexec"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/textdiff"
)

// diffViewWith builds a full-mode view over the given rows and block starts.
func diffViewWith(rows []textdiff.Row, blocks []int) *diffView {
	v := &diffView{full: rows, fullBlocks: blocks}
	v.rebuild()
	return v
}

// gitOut runs a git command in dir and returns its trimmed stdout.
func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// filesViewModel builds an open files view with a focused tree and payload rows.
func filesViewModel() Model {
	m := footerModel()
	m.focus = panelCommits
	m.filesView = &contentPopup{lines: []contentLine{
		{text: "dir/", heading: true},
		{text: "  M  f.go", path: "dir/f.go", status: "M"},
	}, sel: 1}
	m.filesHash = "abc1234def"
	m.filesTitle = "Files abc1234 subject line"
	m.filesContext = "abc1234 subject line"
	m.filesTreeFocused = true
	return m
}

// gitIn runs a git command in dir with standard test env vars.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// diffModel is a fixture focused on the Status panel: one modified, one
// untracked, one conflicted file.
func diffModel() Model {
	m := footerModel()
	m.focus = panelFiles
	m.status.Files = []model.FileStatus{
		{Path: "mod.txt", Staged: '.', Unstaged: 'M'},
		{Path: "new.txt", Staged: '.', Unstaged: '?', Kind: model.KindUntracked},
		{Path: "conflict.txt", Staged: 'U', Unstaged: 'U', Kind: model.KindUnmerged},
	}
	return m
}

func TestEnterOnStatusOpensLoadingDiff(t *testing.T) {
	t.Parallel()
	m := diffModel()
	u, cmd := m.Update(keyMsg("enter"))
	mm := u.(Model)
	if mm.diffLayer() == nil || !mm.diffLayer().loading {
		t.Fatal("enter on a status row must open a loading diff view")
	}
	if cmd == nil {
		t.Fatal("enter must return the loader cmd")
	}
	if mm.diffTag != "status:mod.txt" {
		t.Fatalf("diffTag = %q", mm.diffTag)
	}
}

func TestEnterOnStagedRowOpensStagedDiff(t *testing.T) {
	t.Parallel()
	m := footerModel()
	m.status.Files = []model.FileStatus{{Path: "s.txt", Staged: 'M', Unstaged: '.'}}
	m.focus = panelStaged
	u, cmd := m.Update(keyMsg("enter"))
	mm := u.(Model)
	if mm.diffLayer() == nil || !mm.diffLayer().loading {
		t.Fatal("enter on a staged row must open a loading diff view")
	}
	if cmd == nil {
		t.Fatal("enter must return the loader cmd")
	}
	if mm.diffTag != "staged:s.txt" {
		t.Fatalf("diffTag = %q, want staged:s.txt", mm.diffTag)
	}
	if mm.diffLayer().context != "HEAD → index (staged)" {
		t.Fatalf("context = %q, want HEAD → index (staged)", mm.diffLayer().context)
	}
}

func TestEnterOnConflictedRowOpensPickerNotDiff(t *testing.T) {
	t.Parallel()
	m := diffModel()
	m.sel[panelFiles] = 2 // conflict.txt
	u, cmd := m.Update(keyMsg("enter"))
	mm := u.(Model)
	if mm.diffLayer() != nil {
		t.Fatal("enter on a conflicted row must not open the diff view")
	}
	if cmd == nil {
		t.Fatal("enter on a conflicted row must start the conflict-file load for the region picker")
	}
}

func TestEnterOnStatusRefusedWhenNarrow(t *testing.T) {
	t.Parallel()
	m := diffModel()
	m.width = 59
	u, cmd := m.Update(keyMsg("enter"))
	mm := u.(Model)
	if mm.diffLayer() != nil || cmd != nil {
		t.Fatal("enter below 60 cols must not open the diff view")
	}
}

func TestCanShowFileDiffZeroWidthAllowed(t *testing.T) {
	t.Parallel()
	m := diffModel()
	m.width = 0 // before the first WindowSizeMsg
	if !m.canShowFileDiff() {
		t.Fatal("width 0 (unknown) must not refuse the diff view")
	}
}

func TestEnterOnStatusNoOpWhileRunning(t *testing.T) {
	t.Parallel()
	m := diffModel()
	m.running = true
	u, cmd := m.Update(keyMsg("enter"))
	mm := u.(Model)
	if mm.diffLayer() != nil || cmd != nil {
		t.Fatal("enter must be a no-op while an op runs")
	}
}

func TestStatusLoaderModifiedFile(t *testing.T) {
	t.Parallel()
	dir, repo := newRepoDir(t)
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "f.txt")
	gitIn(t, dir, "commit", "-m", "base")
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("one\nTWO\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := diffModel()
	m.svc = domain.New(repo)
	m.currentWorktree = dir
	msg := m.loadStatusDiffCmd(model.FileStatus{Path: "f.txt", Staged: '.', Unstaged: 'M'}, false)().(diffMsg)
	if msg.view.err != nil {
		t.Fatal(msg.view.err)
	}
	if len(msg.view.blocks) != 1 {
		t.Fatalf("blocks = %v, want one change", msg.view.blocks)
	}
	if msg.tag != "status:f.txt" {
		t.Fatalf("tag = %q", msg.tag)
	}
}

func TestStatusLoaderUntrackedIsAllAdded(t *testing.T) {
	t.Parallel()
	dir, repo := newRepoDir(t)
	if err := os.WriteFile(filepath.Join(dir, "u.txt"), []byte("a\nb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := diffModel()
	m.svc = domain.New(repo)
	m.currentWorktree = dir
	msg := m.loadStatusDiffCmd(model.FileStatus{Path: "u.txt", Kind: model.KindUntracked}, false)().(diffMsg)
	if msg.view.err != nil {
		t.Fatal(msg.view.err)
	}
	for _, r := range msg.view.full {
		if r.Kind != textdiff.Add {
			t.Fatalf("untracked file must be all-Add, got %+v", r)
		}
	}
}

func TestStatusLoaderDeletedIsAllDel(t *testing.T) {
	t.Parallel()
	dir, repo := newRepoDir(t)
	if err := os.WriteFile(filepath.Join(dir, "d.txt"), []byte("a\nb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "d.txt")
	gitIn(t, dir, "commit", "-m", "base")
	if err := os.Remove(filepath.Join(dir, "d.txt")); err != nil {
		t.Fatal(err)
	}
	m := diffModel()
	m.svc = domain.New(repo)
	m.currentWorktree = dir
	msg := m.loadStatusDiffCmd(model.FileStatus{Path: "d.txt", Staged: '.', Unstaged: 'D'}, false)().(diffMsg)
	if msg.view.err != nil {
		t.Fatal(msg.view.err)
	}
	for _, r := range msg.view.full {
		if r.Kind != textdiff.Del {
			t.Fatalf("deleted file must be all-Del, got %+v", r)
		}
	}
}

// TestStatusLoaderStagedShowsIndexNotWorktree proves the Staged panel diff
// (staged=true) compares HEAD → the index blob, not HEAD → the file on disk:
// a line modified-then-staged shows, while a further unstaged edit on disk
// does not. It also pins the staged tag and header label.
func TestStatusLoaderStagedShowsIndexNotWorktree(t *testing.T) {
	t.Parallel()
	dir, repo := newRepoDir(t)
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "f.txt")
	gitIn(t, dir, "commit", "-m", "base")
	// Stage the "TWO" change, then add an unstaged "three" line on disk.
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("one\nTWO\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "f.txt")
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("one\nTWO\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := diffModel()
	m.svc = domain.New(repo)
	m.currentWorktree = dir
	msg := m.loadStatusDiffCmd(model.FileStatus{Path: "f.txt", Staged: 'M', Unstaged: 'M'}, true)().(diffMsg)
	if msg.view.err != nil {
		t.Fatal(msg.view.err)
	}
	if msg.tag != "staged:f.txt" {
		t.Fatalf("tag = %q, want staged:f.txt", msg.tag)
	}
	if msg.view.context != "HEAD → index (staged)" {
		t.Fatalf("context = %q, want HEAD → index (staged)", msg.view.context)
	}
	for _, r := range msg.view.full {
		if strings.Contains(r.Right, "three") {
			t.Fatalf("staged diff leaked the unstaged worktree line: %+v", r)
		}
	}
	// The staged change itself must be present on the new side.
	var sawTwo bool
	for _, r := range msg.view.full {
		if strings.Contains(r.Right, "TWO") {
			sawTwo = true
		}
	}
	if !sawTwo {
		t.Fatal("staged diff missing the staged TWO change")
	}
}

// TestStatusLoaderFilesShowsUnstagedNotStaged is the mirror of the staged test:
// the Files panel diff (staged=false) compares the index blob → the file on
// disk, so for a partially-staged file it shows ONLY the unstaged delta. The
// already-staged change is in the index on both sides, so it never appears as a
// change.
func TestStatusLoaderFilesShowsUnstagedNotStaged(t *testing.T) {
	t.Parallel()
	dir, repo := newRepoDir(t)
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "f.txt")
	gitIn(t, dir, "commit", "-m", "base")
	// Stage the "TWO" change, then add an unstaged "three" line on disk.
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("one\nTWO\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "f.txt")
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("one\nTWO\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := diffModel()
	m.svc = domain.New(repo)
	m.currentWorktree = dir
	msg := m.loadStatusDiffCmd(model.FileStatus{Path: "f.txt", Staged: 'M', Unstaged: 'M'}, false)().(diffMsg)
	if msg.view.err != nil {
		t.Fatal(msg.view.err)
	}
	if msg.tag != "status:f.txt" {
		t.Fatalf("tag = %q, want status:f.txt", msg.tag)
	}
	if msg.view.context != "index → working tree" {
		t.Fatalf("context = %q, want index → working tree", msg.view.context)
	}
	// The staged TWO change is in the index on both sides, so it must appear
	// only as an unchanged row — never as a Del/Add/Changed.
	for _, r := range msg.view.full {
		if r.Kind != textdiff.Same && strings.Contains(r.Left+r.Right, "TWO") {
			t.Fatalf("Files diff leaked the staged change as a change: %+v", r)
		}
	}
	// The unstaged "three" addition must be present.
	var sawThree bool
	for _, r := range msg.view.full {
		if r.Kind == textdiff.Add && strings.Contains(r.Right, "three") {
			sawThree = true
		}
	}
	if !sawThree {
		t.Fatal("Files diff missing the unstaged three addition")
	}
}

func TestDiffMsgStaleTagDropped(t *testing.T) {
	t.Parallel()
	m := diffModel()
	m = m.pushLayer(&diffView{loading: true})
	m.diffTag = "status:current.txt"
	u, _ := m.Update(diffMsg{tag: "status:old.txt", view: &diffView{}})
	mm := u.(Model)
	if !mm.diffLayer().loading {
		t.Fatal("a stale-tagged result must be dropped")
	}
	// And when the view is closed entirely:
	m2 := diffModel() // fresh model, no diff on stack
	m2.diffTag = ""
	u, _ = m2.Update(diffMsg{tag: "status:old.txt", view: &diffView{}})
	if u.(Model).diffLayer() != nil {
		t.Fatal("a result after close must be dropped")
	}
}

func TestDiffViewKeysScrollAndJump(t *testing.T) {
	t.Parallel()
	// Two changes (rows 20, 30) in a 40-row file, body 10; both top-anchorable.
	mk := func() Model { return openedDiffModel(12, sameRowsTUI(40, 20, 30), []int{20, 30}) }

	if got := mk().diffLayer().offset; got != 17 { // opens on change 1, diffLead above
		t.Fatalf("open: offset = %d, want 17", got)
	}
	if u, _ := mk().Update(keyMsg("down")); u.(Model).diffLayer().offset != 18 {
		t.Fatalf("down: offset = %d, want 18", u.(Model).diffLayer().offset)
	}
	// ctrl+down steps to the next change (row 30 → offset 27), ctrl+up back.
	u, _ := mk().Update(keyMsg("ctrl+down"))
	if v := u.(Model).diffLayer(); v.offset != 27 || v.currentBlockOrdinal() != 1 {
		t.Fatalf("ctrl+down: offset = %d ord = %d, want 27 / 1", v.offset, v.currentBlockOrdinal())
	}
	u, _ = u.(Model).Update(keyMsg("ctrl+up"))
	if v := u.(Model).diffLayer(); v.offset != 17 || v.currentBlockOrdinal() != 0 {
		t.Fatalf("ctrl+up: offset = %d ord = %d, want 17 / 0", v.offset, v.currentBlockOrdinal())
	}
	// Plain scroll keys clamp/scroll regardless of the focus index. pgup/pgdown
	// also move the line cursor (Task 2), so reset to the top with "home" —
	// a real key, keeping offset and the cursor consistent — rather than
	// poking .offset directly, which would leave the cursor stranded on the
	// still-focused change and pull the viewport right back down again.
	p := mk()
	u2, _ := p.Update(keyMsg("home"))
	if u, _ := u2.(Model).Update(keyMsg("pgup")); u.(Model).diffLayer().offset != 0 {
		t.Fatalf("pgup at top must clamp to 0, got %d", u.(Model).diffLayer().offset)
	}
	if u, _ := u2.(Model).Update(keyMsg("pgdown")); u.(Model).diffLayer().offset != 10 {
		t.Fatalf("pgdown: offset = %d, want one body page (10)", u.(Model).diffLayer().offset)
	}
}

// TestDiffPgUpFromOffscreenCursorPullsItPartlyIntoView: offset 0 with the
// cursor still on line 20 IS reachable through real keys — 17× "up" from the
// fresh open (offset 17, curLine 20) scrolls only the viewport, so the
// cursor is left stranded above it. pgup from there scrolls a page (clamped
// at 0, already at the top) and moves the cursor a page (20→10), then the
// minimal-scroll follow-up (ensureCursorVisible) nudges the viewport just
// enough to bring line 10's row into view — offset 1, not 0. This pins that
// real interaction rather than asserting a clean clamp.
func TestDiffPgUpFromOffscreenCursorPullsItPartlyIntoView(t *testing.T) {
	t.Parallel()
	m := openedDiffModel(12, sameRowsTUI(40, 20, 30), []int{20, 30})
	for i := 0; i < 17; i++ {
		u, _ := m.Update(keyMsg("up"))
		m = u.(Model)
	}
	if v := m.diffLayer(); v.offset != 0 || v.curLine != 20 {
		t.Fatalf("setup, 17×up: offset=%d curLine=%d, want 0/20", v.offset, v.curLine)
	}
	u, _ := m.Update(keyMsg("pgup"))
	v := u.(Model).diffLayer()
	if v.offset != 1 || v.curLine != 10 {
		t.Fatalf("pgup from offscreen cursor: offset=%d curLine=%d, want 1/10", v.offset, v.curLine)
	}
}

func TestDiffViewEscClosesAndQInert(t *testing.T) {
	t.Parallel()
	m := diffModel()
	m = m.pushLayer(&diffView{})
	m.diffTag = "status:x"
	u, _ := m.Update(keyMsg("esc"))
	mm := u.(Model)
	if mm.diffLayer() != nil || mm.diffTag != "" {
		t.Fatal("esc must close the diff view and clear the tag")
	}

	// q no longer quits from a view — only the base layout quits on q
	// (esc is the back key; ctrl+c remains the universal quit).
	m2 := diffModel()
	m2 = m2.pushLayer(&diffView{})
	m2.diffTag = "status:x"
	u, cmd := m2.Update(keyMsg("q"))
	if cmd != nil {
		t.Fatal("q must not quit from the diff view (inert)")
	}
	if u.(Model).diffLayer() == nil {
		t.Fatal("q must leave the diff view open")
	}
}

// esc goes back one layout: a diff opened over the files view returns to that
// files view (the surface beneath), not all the way to the base layout.
func TestDiffEscReturnsToFilesViewBeneath(t *testing.T) {
	t.Parallel()
	m := diffModel()
	m.filesView = &contentPopup{lines: []contentLine{{text: "x", path: "x"}}}
	m = m.pushLayer(&diffView{})
	m.diffTag = "commit:abc:x"
	u, _ := m.Update(keyMsg("esc"))
	mm := u.(Model)
	if mm.diffLayer() != nil {
		t.Fatal("esc must close the diff view")
	}
	if mm.filesView == nil {
		t.Fatal("esc from a diff opened over the files view must return to it, not the base layout")
	}
}

func TestDiffViewSwallowsActionKeys(t *testing.T) {
	t.Parallel()
	m := diffModel()
	m = m.pushLayer(&diffView{})
	m.diffTag = "status:x"
	// ? is deliberately NOT swallowed any more: it opens the context help
	// (TestQuestionMarkInDiffViewOpensContextHelp).
	for _, k := range []string{"p", "P", "s", "S", "u", "d", "w", "m", "l", "R", ",", "/", "tab", "enter"} {
		u, cmd := m.Update(keyMsg(k))
		mm := u.(Model)
		if cmd != nil || mm.running || layerOf[*worktreePopup](mm) != nil || layerOf[*contentPopup](mm) != nil || mm.filesView != nil || mm.filterTyping || len(mm.branchMarks) != 0 {
			t.Fatalf("key %q leaked through the diff view", k)
		}
	}
}

func TestDiffViewEscReturnsToFilesView(t *testing.T) {
	t.Parallel()
	m := diffModel()
	m.filesView = &contentPopup{lines: []contentLine{{text: "x", path: "x"}}, sel: 0}
	m.filesTreeFocused = true
	m = m.pushLayer(&diffView{})
	m.diffTag = "commit:abc:x"
	u, _ := m.Update(keyMsg("esc"))
	mm := u.(Model)
	if mm.diffLayer() != nil {
		t.Fatal("esc must close the diff")
	}
	if mm.filesView == nil || !mm.filesTreeFocused {
		t.Fatal("the files view must be intact beneath the diff")
	}
}

func TestDiffViewClosedOnNarrowResize(t *testing.T) {
	t.Parallel()
	m := diffModel()
	m = m.pushLayer(&diffView{})
	m.diffTag = "status:x"
	u, _ := m.Update(tea.WindowSizeMsg{Width: 50, Height: 24})
	mm := u.(Model)
	if mm.diffLayer() != nil || mm.diffTag != "" {
		t.Fatal("resize below 60 must close the diff view")
	}
	if mm.statusMsg == "" {
		t.Fatal("the close must explain itself in statusMsg")
	}
}

func TestReRootClearsDiffView(t *testing.T) {
	t.Parallel()
	dir, repo := newRepoDir(t)
	m := diffModel()
	m.svc = domain.New(repo)
	m = m.pushLayer(&diffView{})
	m.diffTag = "status:x"
	u, _ := m.reRoot(dir)
	mm := u.(Model)
	if mm.diffLayer() != nil || mm.diffTag != "" {
		t.Fatal("reRoot must clear the diff view and tag")
	}
}

func TestDiffViewWheelScrolls(t *testing.T) {
	t.Parallel()
	m := diffModel()
	// Need enough rows that the scroll clamp doesn't fire: body = height-2 = 38,
	// so we need at least body+wheelStep rows = 41.
	rows := make([]textdiff.Row, 80)
	m = m.pushLayer(diffViewWith(rows, nil))
	m.diffTag = "status:x"
	u, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	if got, want := u.(Model).diffLayer().offset, m.wheelStep(); got != want {
		t.Fatalf("wheel: offset = %d, want %d", got, want)
	}
}

func TestDiffViewJumpAtMaxScrollIsNoOp(t *testing.T) {
	t.Parallel()
	m := diffModel()
	m.height = 12 // body = 10
	rows := make([]textdiff.Row, 35)
	for i := range rows {
		rows[i] = textdiff.Row{Kind: textdiff.Same}
	}
	rows[20] = textdiff.Row{Kind: textdiff.Changed}
	rows[30] = textdiff.Row{Kind: textdiff.Changed}
	m = m.pushLayer(diffViewWith(rows, []int{20, 30}))
	m.diffLayer().offset = 20
	m.diffTag = "status:x"

	// 30 clamps to max (25): the jump advances to 25, and a further press
	// is a clean no-op (the remaining block is already visible).
	u, _ := m.Update(keyMsg("ctrl+down"))
	if got := u.(Model).diffLayer().offset; got != 25 {
		t.Fatalf("clamped jump: offset = %d, want 25", got)
	}
	u, _ = m.Update(keyMsg("ctrl+down"))
	if got := u.(Model).diffLayer().offset; got != 25 {
		t.Fatalf("jump at max scroll must hold position, got %d", got)
	}
}

func TestEnterInTreeOpensCommitDiff(t *testing.T) {
	t.Parallel()
	m := filesViewModel()
	u, cmd := m.Update(keyMsg("enter"))
	mm := u.(Model)
	if mm.diffLayer() == nil || !mm.diffLayer().loading || cmd == nil {
		t.Fatal("enter on a tree file row must open a loading diff")
	}
	if mm.diffTag != "commit:abc1234def:dir/f.go" {
		t.Fatalf("diffTag = %q", mm.diffTag)
	}
	if mm.filesView == nil {
		t.Fatal("the files view must stay open beneath the diff")
	}
	if !strings.Contains(mm.diffLayer().context, "abc1234") {
		t.Fatalf("context = %q, want the short hash", mm.diffLayer().context)
	}
}

// TestEnterInTreeContextComesFromFilesContext proves the diff-view context is
// read from the dedicated m.filesContext field, never parsed off the rendered
// m.filesTitle — a localized title (no English "Files " prefix) would
// otherwise leak straight into the diff header instead of being stripped.
func TestEnterInTreeContextComesFromFilesContext(t *testing.T) {
	t.Parallel()
	m := filesViewModel()
	m.filesTitle = "ファイル abc1234def subject line" // localized title: no "Files " prefix
	m.filesContext = "abc1234def subject line"
	u, cmd := m.Update(keyMsg("enter"))
	mm := u.(Model)
	if got, want := mm.diffLayer().context, "@ abc1234def subject line"; got != want {
		t.Fatalf("initial (loading) context = %q, want %q", got, want)
	}
	if cmd == nil {
		t.Fatal("expected the async diff-load cmd")
	}
	msg, ok := cmd().(diffMsg)
	if !ok {
		t.Fatalf("expected diffMsg, got %T", msg)
	}
	if got, want := msg.view.context, "@ abc1234def subject line"; got != want {
		t.Fatalf("loaded context = %q, want %q", got, want)
	}
}

func TestEnterInTreeNoOpOnHeading(t *testing.T) {
	t.Parallel()
	m := filesViewModel()
	m.filesView.sel = 0 // the heading row
	u, cmd := m.Update(keyMsg("enter"))
	if u.(Model).diffLayer() != nil || cmd != nil {
		t.Fatal("enter on a heading row must be a no-op")
	}
}

func TestEnterInTreeNoOpOnCommitsSide(t *testing.T) {
	t.Parallel()
	m := filesViewModel()
	m.filesTreeFocused = false
	u, cmd := m.Update(keyMsg("enter"))
	if u.(Model).diffLayer() != nil || cmd != nil {
		t.Fatal("enter on the commits side must not open a diff")
	}
}

func TestEnterInTreeNarrowRefusalExplains(t *testing.T) {
	t.Parallel()
	m := filesViewModel()
	m.width = 55 // files view open (>=40) but diff needs >=60
	u, cmd := m.Update(keyMsg("enter"))
	mm := u.(Model)
	if mm.diffLayer() != nil || cmd != nil {
		t.Fatal("enter at 55 cols must not open the diff")
	}
	if mm.statusMsg == "" {
		t.Fatal("the refusal must explain itself in statusMsg")
	}
}

func TestCommitLoaderModifiedAndAdded(t *testing.T) {
	t.Parallel()
	dir, repo := newRepoDir(t)
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "f.txt")
	gitIn(t, dir, "commit", "-m", "c1")
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "g.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-m", "c2")
	hash := gitOut(t, dir, "rev-parse", "HEAD")

	m := filesViewModel()
	m.svc = domain.New(repo)

	// Modified: parent vs commit.
	msg := m.loadCommitDiffCmd(hash, contentLine{path: "f.txt", status: "M"})().(diffMsg)
	if msg.view.err != nil {
		t.Fatal(msg.view.err)
	}
	if len(msg.view.blocks) != 1 || msg.view.full[0].Kind != textdiff.Changed {
		t.Fatalf("modified file rows wrong: %+v", msg.view.full)
	}

	// Added in this commit: old side empty.
	msg = m.loadCommitDiffCmd(hash, contentLine{path: "g.txt", status: "A"})().(diffMsg)
	if msg.view.err != nil {
		t.Fatal(msg.view.err)
	}
	for _, r := range msg.view.full {
		if r.Kind != textdiff.Add {
			t.Fatalf("added file must be all-Add: %+v", r)
		}
	}
}

func TestCommitLoaderRootCommit(t *testing.T) {
	t.Parallel()
	dir, repo := newRepoDir(t)
	hash := gitOut(t, dir, "rev-list", "--max-parents=0", "HEAD")
	// Every root-commit file has status "A" (CommitFiles passes --root), so
	// the loader never dereferences hash^.
	files, err := repo.CommitFiles(context.Background(), hash)
	if err != nil {
		t.Fatal(err)
	}
	m := filesViewModel()
	m.svc = domain.New(repo)
	for _, f := range files {
		if f.Status != "A" {
			t.Fatalf("root commit file %q has status %q, want A", f.Path, f.Status)
		}
		msg := m.loadCommitDiffCmd(hash, contentLine{path: f.Path, status: f.Status})().(diffMsg)
		if msg.view.err != nil {
			t.Fatalf("root-commit diff failed: %v", msg.view.err)
		}
	}
}

// sameRowsTUI builds n Same rows then marks the given indices Changed.
func sameRowsTUI(n int, changed ...int) []textdiff.Row {
	rows := make([]textdiff.Row, n)
	for i := range rows {
		rows[i] = textdiff.Row{Kind: textdiff.Same, LeftNo: i + 1, RightNo: i + 1}
	}
	for _, c := range changed {
		rows[c] = textdiff.Row{Kind: textdiff.Changed, Left: "x", Right: "y", LeftNo: c + 1, RightNo: c + 1}
	}
	return rows
}

func TestDiffNPAliasCtrlJumps(t *testing.T) {
	t.Parallel()
	m := diffModel()
	m.height = 12 // body = 10
	rows := sameRowsTUI(40, 20, 30)
	mk := func() Model {
		mm := m
		mm = mm.pushLayer(diffViewWith(rows, []int{20, 30}))
		mm.diffTag = "status:x"
		return mm
	}
	for _, pair := range [][2]string{{"n", "ctrl+down"}, {"p", "ctrl+up"}} {
		a := mk()
		a.diffLayer().offset = 15
		b := mk()
		b.diffLayer().offset = 15
		ua, _ := a.Update(keyMsg(pair[0]))
		ub, _ := b.Update(keyMsg(pair[1]))
		if ua.(Model).diffLayer().offset != ub.(Model).diffLayer().offset {
			t.Fatalf("%s (%d) != %s (%d)", pair[0], ua.(Model).diffLayer().offset,
				pair[1], ub.(Model).diffLayer().offset)
		}
	}
}

func TestDiffJumpLandsWithContextAbove(t *testing.T) {
	t.Parallel()
	// Focusing a change anchors it with up to diffLead(3) rows above — exercised
	// here by the open, which focuses the first change (row 20 → offset 17).
	m := openedDiffModel(12, sameRowsTUI(40, 20), []int{20})
	if got := m.diffLayer().offset; got != 17 { // 20 - diffLead(3)
		t.Fatalf("offset = %d, want 17 (change with 3 lines above)", got)
	}
}

func TestDiffToggleFlipsModeAndSession(t *testing.T) {
	t.Parallel()
	m := diffModel()
	m.height = 12
	m = m.pushLayer(diffViewWith(sameRowsTUI(40, 20), []int{20}))
	m.diffTag = "status:x"
	if m.diffLayer().partial {
		t.Fatal("default mode is full")
	}
	u, _ := m.Update(keyMsg("f"))
	mm := u.(Model)
	if !mm.diffLayer().partial {
		t.Fatal("f must switch the open view to partial")
	}
	if !mm.diffPartial {
		t.Fatal("f must remember partial as the session default")
	}
	if len(mm.diffLayer().lines) >= len(mm.diffLayer().full) {
		t.Fatal("partial mode must collapse unchanged runs")
	}
	u2, _ := mm.Update(keyMsg("f"))
	if u2.(Model).diffLayer().partial || u2.(Model).diffPartial {
		t.Fatal("a second f must switch back to full")
	}
}

func TestDiffTogglePreservesBlock(t *testing.T) {
	t.Parallel()
	m := diffModel()
	m.height = 12 // body = 10
	m = m.pushLayer(diffViewWith(sameRowsTUI(60, 10, 50), []int{10, 50}))
	m.diffTag = "status:x"
	u, _ := m.Update(keyMsg("n"))        // first change
	u, _ = u.(Model).Update(keyMsg("n")) // second change
	mm := u.(Model)
	ord := mm.diffLayer().currentBlockOrdinal()
	u, _ = mm.Update(keyMsg("f"))
	v := u.(Model).diffLayer()
	body := mm.diffBodyRows()
	target := v.blocks[ord] // the same change, remapped into the new line stream
	if target < v.offset || target >= v.offset+body {
		t.Fatalf("toggle lost the focused change: line %d not in view [%d,%d)",
			target, v.offset, v.offset+body)
	}
}

// openedDiffModel builds an open diff (screen height h) over rows with the
// given block starts, anchored on the first change exactly as applyDiff opens
// it (cur 0). diffBodyRows == h-2.
func openedDiffModel(h int, rows []textdiff.Row, blocks []int) Model {
	m := diffModel()
	m.height = h
	v := diffViewWith(rows, blocks)
	v.focusBlock(0, m.diffBodyRows())
	m = m.pushLayer(v)
	m.diffTag = "status:x"
	return m
}

// wrapDiffModel opens a diff over a 60-row view with two change blocks (both
// top-anchorable) so n/p move between them and hit both boundaries.
func wrapDiffModel() Model {
	return openedDiffModel(12, sameRowsTUI(60, 10, 50), []int{10, 50}) // body = 10
}

func TestDiffWrapAroundForward(t *testing.T) {
	t.Parallel()
	m := wrapDiffModel() // opens on the first change (cur 0 of 2)
	u, _ := m.Update(keyMsg("n"))
	if got := u.(Model).diffLayer().currentBlockOrdinal(); got != 1 {
		t.Fatalf("n must advance to the last change, ordinal = %d want 1", got)
	}
	if u.(Model).diffLayer().wrapArm != wrapNone {
		t.Fatal("a move that lands on a change must not prime a wrap")
	}
	last := u.(Model).diffLayer().offset
	// First boundary press: no move, primes the wrap.
	u, _ = u.(Model).Update(keyMsg("n"))
	if got := u.(Model).diffLayer().offset; got != last {
		t.Fatalf("first n at the last change moved (offset %d → %d)", last, got)
	}
	if u.(Model).diffLayer().wrapArm != wrapToStart {
		t.Fatal("first n at the last change must prime a wrap to the top")
	}
	// Second press wraps to the first change.
	u, _ = u.(Model).Update(keyMsg("n"))
	if got := u.(Model).diffLayer().currentBlockOrdinal(); got != 0 {
		t.Fatalf("second n must wrap to the first change, ordinal = %d", got)
	}
}

func TestDiffWrapAroundBackward(t *testing.T) {
	t.Parallel()
	m := wrapDiffModel() // opens on the first change
	if m.diffLayer().currentBlockOrdinal() != 0 {
		t.Fatal("setup: expected to open on the first change")
	}
	// First p at the first change primes a wrap to the bottom.
	u, _ := m.Update(keyMsg("p"))
	if u.(Model).diffLayer().wrapArm != wrapToEnd {
		t.Fatal("first p at the first change must prime a wrap to the bottom")
	}
	// Second p wraps to the last change.
	u, _ = u.(Model).Update(keyMsg("p"))
	last := len(u.(Model).diffLayer().dispBlocks) - 1
	if got := u.(Model).diffLayer().currentBlockOrdinal(); got != last {
		t.Fatalf("second p must wrap to the last change, ordinal = %d want %d", got, last)
	}
}

func TestDiffWrapDisarmedByOtherKey(t *testing.T) {
	t.Parallel()
	m := wrapDiffModel()
	u, _ := m.Update(keyMsg("n"))        // last change (of 2)
	u, _ = u.(Model).Update(keyMsg("n")) // boundary: primes wrap
	if u.(Model).diffLayer().wrapArm != wrapToStart {
		t.Fatal("setup: expected a primed wrap at the last change")
	}
	// A scroll between the two n's must cancel the prime.
	u, _ = u.(Model).Update(keyMsg("down"))
	if u.(Model).diffLayer().wrapArm != wrapNone {
		t.Fatal("scrolling must disarm the primed wrap")
	}
	// The next n re-primes instead of wrapping (cur untouched by the scroll).
	u, _ = u.(Model).Update(keyMsg("n"))
	if got := u.(Model).diffLayer().currentBlockOrdinal(); got == 0 {
		t.Fatal("n after a disarm wrapped to the first change instead of re-priming")
	}
	if u.(Model).diffLayer().wrapArm != wrapToStart {
		t.Fatal("n at the boundary after a disarm must re-prime the wrap")
	}
}

// TestDiffCounterReachesLastWhenBottomBunched is the reported bug: the last
// changes sit in the final viewport (rows 33/36/38 in a 40-row file with a
// 10-row body, maxOffset 30) so none can be top-anchored. The counter must
// still step all the way to N/N, and only then does the wrap arm.
func TestDiffCounterReachesLastWhenBottomBunched(t *testing.T) {
	t.Parallel()
	m := openedDiffModel(12, sameRowsTUI(40, 5, 33, 36, 38), []int{5, 33, 36, 38})
	n := len(m.diffLayer().dispBlocks) // 4
	u := tea.Model(m)
	for i := 1; i < n; i++ {
		u, _ = u.(Model).Update(keyMsg("n"))
		if got := u.(Model).diffLayer().currentBlockOrdinal(); got != i {
			t.Fatalf("press %d: ordinal = %d, want %d (counter must step one per n)", i, got, i)
		}
		if u.(Model).diffLayer().wrapArm != wrapNone {
			t.Fatalf("press %d landed on a change but primed a wrap", i)
		}
	}
	if got := u.(Model).diffLayer().currentBlockOrdinal(); got != n-1 {
		t.Fatalf("never reached the last change: ordinal = %d, want %d", got, n-1)
	}
	// Now on the last change: first n primes, second n wraps to the first.
	u, _ = u.(Model).Update(keyMsg("n"))
	if u.(Model).diffLayer().wrapArm != wrapToStart {
		t.Fatal("n on the bottom-bunched last change must prime a wrap")
	}
	u, _ = u.(Model).Update(keyMsg("n"))
	if got := u.(Model).diffLayer().currentBlockOrdinal(); got != 0 {
		t.Fatalf("second n must wrap to the first change, ordinal = %d", got)
	}
}

// TestDiffNavResumesFromScrollPosition guards the scroll-then-n flow: after
// free-scrolling down past the first changes, n must continue from the scrolled
// position, not jump back up to change 2 off a stale focus index.
func TestDiffNavResumesFromScrollPosition(t *testing.T) {
	t.Parallel()
	// 5 changes spread down an 80-row file, body 10.
	m := openedDiffModel(12, sameRowsTUI(80, 5, 15, 25, 35, 45), []int{5, 15, 25, 35, 45})
	u, _ := m.Update(keyMsg("pgdown"))
	u, _ = u.(Model).Update(keyMsg("pgdown"))
	scrolled := u.(Model).diffLayer().currentBlockOrdinal()
	if scrolled < 1 {
		t.Fatalf("two pgdowns should advance the focus past the first change, ordinal = %d", scrolled)
	}
	u, _ = u.(Model).Update(keyMsg("n"))
	if got := u.(Model).diffLayer().currentBlockOrdinal(); got != scrolled+1 {
		t.Fatalf("n after scrolling went to %d, want %d (one past the scrolled position)", got, scrolled+1)
	}
}

// TestDiffNavWhenDiffFitsOnScreen pins the case Option A could not handle: the
// whole diff is shorter than the viewport (8 rows, body 10), so the scroll
// offset is pinned at 0 forever. Navigation and the counter must still work off
// the focus index, not the (immovable) offset.
func TestDiffNavWhenDiffFitsOnScreen(t *testing.T) {
	t.Parallel()
	m := openedDiffModel(12, sameRowsTUI(8, 2, 4, 6), []int{2, 4, 6})
	if m.diffLayer().offset != 0 {
		t.Fatalf("setup: a diff this small can't scroll, offset = %d", m.diffLayer().offset)
	}
	u := tea.Model(m)
	for i, want := range []int{1, 2} { // step to 2/3 then 3/3
		u, _ = u.(Model).Update(keyMsg("n"))
		if got := u.(Model).diffLayer().currentBlockOrdinal(); got != want {
			t.Fatalf("n #%d: ordinal = %d, want %d", i+1, got, want)
		}
		if off := u.(Model).diffLayer().offset; off != 0 {
			t.Fatalf("n #%d moved the offset (%d) on an unscrollable diff", i+1, off)
		}
	}
	// On the last change: prime, then wrap back to the first.
	u, _ = u.(Model).Update(keyMsg("n"))
	if u.(Model).diffLayer().wrapArm != wrapToStart {
		t.Fatal("n on the last change must prime a wrap even when nothing scrolls")
	}
	u, _ = u.(Model).Update(keyMsg("n"))
	if got := u.(Model).diffLayer().currentBlockOrdinal(); got != 0 {
		t.Fatalf("wrap must return to the first change, ordinal = %d", got)
	}
}

func TestStatusLoaderOpensAtFirstDifference(t *testing.T) {
	t.Parallel()
	dir, repo := newRepoDir(t)
	var base, work strings.Builder
	for i := 0; i < 60; i++ {
		base.WriteString(itoa(i) + "\n")
		if i == 40 {
			work.WriteString("CHANGED\n")
		} else {
			work.WriteString(itoa(i) + "\n")
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte(base.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "f.txt")
	gitIn(t, dir, "commit", "-m", "base")
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte(work.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	m := diffModel()
	m.height = 12
	m.svc = domain.New(repo)
	m.currentWorktree = dir
	msg := m.loadStatusDiffCmd(model.FileStatus{Path: "f.txt", Staged: '.', Unstaged: 'M'}, false)().(diffMsg)
	if msg.view.err != nil {
		t.Fatal(msg.view.err)
	}
	if msg.view.offset == 0 {
		t.Fatal("a diff with a change far down must open scrolled to it, not at the top")
	}
	if msg.view.offset > msg.view.blocks[0] || msg.view.blocks[0] >= msg.view.offset+m.diffBodyRows() {
		t.Fatalf("first block %d not in view [%d,%d)", msg.view.blocks[0],
			msg.view.offset, msg.view.offset+m.diffBodyRows())
	}
}

func TestDiffOpenInheritsSessionMode(t *testing.T) {
	t.Parallel()
	dir, repo := newRepoDir(t)
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("a\nb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "f.txt")
	gitIn(t, dir, "commit", "-m", "base")
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("a\nB\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := diffModel()
	m.svc = domain.New(repo)
	m.currentWorktree = dir
	m.diffPartial = true
	msg := m.loadStatusDiffCmd(model.FileStatus{Path: "f.txt", Staged: '.', Unstaged: 'M'}, false)().(diffMsg)
	if !msg.view.partial {
		t.Fatal("a new diff must inherit the session's partial mode")
	}
}

func TestCommitLoaderMergeCommitUsesFirstParent(t *testing.T) {
	t.Parallel()
	dir, repo := newRepoDir(t)
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-m", "base")
	gitIn(t, dir, "checkout", "-b", "side")
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("side\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "commit", "-am", "side edit")
	gitIn(t, dir, "checkout", "main")
	if err := os.WriteFile(filepath.Join(dir, "other.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-m", "main edit")
	gitIn(t, dir, "merge", "--no-ff", "-m", "merge", "side")
	hash := gitOut(t, dir, "rev-parse", "HEAD")

	// The tree lists the merge's FIRST-PARENT diff (CommitFiles passes
	// --first-parent -m), and hash^ IS the first parent — sides must match.
	files, err := repo.CommitFiles(context.Background(), hash)
	if err != nil {
		t.Fatal(err)
	}
	var fEntry *model.CommitFile
	for i := range files {
		if files[i].Path == "f.txt" {
			fEntry = &files[i]
		}
	}
	if fEntry == nil {
		t.Fatal("merge commit's first-parent diff must list f.txt")
	}
	m := filesViewModel()
	m.svc = domain.New(repo)
	msg := m.loadCommitDiffCmd(hash, contentLine{path: "f.txt", status: fEntry.Status})().(diffMsg)
	if msg.view.err != nil {
		t.Fatal(msg.view.err)
	}
	// Old side = first parent ("base"), new side = merge result ("side").
	var sawBase, sawSide bool
	for _, r := range msg.view.full {
		if r.Left == "base" {
			sawBase = true
		}
		if r.Right == "side" {
			sawSide = true
		}
	}
	if !sawBase || !sawSide {
		t.Fatalf("merge diff sides wrong: %+v", msg.view.full)
	}
}

func TestCommitDiffSecondOpenServedFromCache(t *testing.T) {
	t.Parallel()
	dir, repo := newRepoDir(t)
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "f.txt")
	gitIn(t, dir, "commit", "-m", "base")
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("one\nTWO\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "commit", "-am", "edit")
	hash := gitOut(t, dir, "rev-parse", "HEAD")

	m := diffModel()
	m.svc = domain.New(repo) // a real Service so both opens share one cache
	line := contentLine{path: "f.txt", status: "M"}

	first := m.loadCommitDiffCmd(hash, line)().(diffMsg)
	if first.view.err != nil {
		t.Fatalf("first open: %v", first.view.err)
	}
	wantBlocks := len(first.view.blocks)

	// Break git: a bare FakeRunner has no responses configured, so any
	// ShowFile now errors. If the second open hits the cache, the broken repo
	// is never consulted and the result still arrives. Mutating the runner
	// on the in-scope repo breaks git while the svc (and its cache) remain.
	repo.Runner = gitexec.NewFakeRunner()

	second := m.loadCommitDiffCmd(hash, line)().(diffMsg)
	if second.view.err != nil {
		t.Fatalf("second open should be served from cache, got err: %v", second.view.err)
	}
	if len(second.view.blocks) != wantBlocks {
		t.Fatalf("cached result differs: blocks %d vs %d", len(second.view.blocks), wantBlocks)
	}
}

func TestRelayoutWrapOffMirrorsLines(t *testing.T) {
	t.Parallel()
	rows := sameRowsTUI(5, 2)
	v := diffViewWith(rows, []int{2})
	v.relayout(0) // width 0 ⇒ wrap-off 1:1
	if len(v.disp) != len(v.lines) {
		t.Fatalf("wrap-off disp must mirror lines: %d vs %d", len(v.disp), len(v.lines))
	}
	if len(v.dispBlocks) != 1 || v.dispBlocks[0] != v.blocks[0] {
		t.Fatalf("wrap-off dispBlocks must equal blocks: %v vs %v", v.dispBlocks, v.blocks)
	}
	for i, dr := range v.disp {
		if !dr.first || dr.line != i {
			t.Fatalf("dRow %d: first=%v line=%d", i, dr.first, dr.line)
		}
	}
}

func TestRelayoutWrapOnExpandsAndRemapsBlocks(t *testing.T) {
	t.Parallel()
	rows := []textdiff.Row{
		{Kind: textdiff.Same, Left: "a", Right: "a", LeftNo: 1, RightNo: 1},
		{Kind: textdiff.Changed, Left: "one two three four", Right: "one two three FOUR", LeftNo: 2, RightNo: 2},
	}
	v := diffViewWith(rows, []int{1})
	v.long = longWrap
	v.relayout(40)
	if len(v.dispBlocks) != 1 || v.dispBlocks[0] != v.lineStart[1] {
		t.Fatalf("dispBlocks[0]=%v want lineStart[1]=%d", v.dispBlocks, v.lineStart[1])
	}
	h := 0
	for _, dr := range v.disp {
		if dr.line == 1 {
			h++
		}
	}
	if h < 2 {
		t.Fatalf("the long changed row should wrap to ≥2 display rows, got %d", h)
	}
	firsts := 0
	for _, dr := range v.disp {
		if dr.line == 1 && dr.first {
			firsts++
		}
	}
	if firsts != 1 {
		t.Fatalf("exactly one first-row for the wrapped line, got %d", firsts)
	}
}

func TestRelayoutWrapOnGapSideHasNilSegments(t *testing.T) {
	t.Parallel()
	rows := []textdiff.Row{{Kind: textdiff.Add, Right: "added text here", RightNo: 1}}
	v := diffViewWith(rows, []int{0})
	v.long = longWrap
	v.relayout(40)
	for _, dr := range v.disp {
		if len(dr.left.disp) != 0 {
			t.Fatalf("Add row's left side must be empty (gap), got %q", string(dr.left.disp))
		}
	}
}

func TestDiffZCyclesLongMode(t *testing.T) {
	t.Parallel()
	rows := sameRowsTUI(40, 20)
	m := diffModel()
	m.width, m.height = 80, 24
	m = m.pushLayer(diffViewWith(rows, []int{20}))
	m.diffLayer().width = 80
	m.diffLayer().rebuild()
	m.diffTag = "status:x"
	// default scroll → wrap → truncate → scroll
	wantSeq := []longMode{longWrap, longTruncate, longScroll}
	cur := tea.Model(m)
	for i, want := range wantSeq {
		u, _ := cur.(Model).Update(tea.KeyMsg{Type: tea.KeyCtrlW})
		mm := u.(Model)
		if mm.diffLayer().long != want {
			t.Fatalf("press %d: long = %d, want %d", i+1, mm.diffLayer().long, want)
		}
		if mm.diffLong != want {
			t.Fatalf("press %d: session diffLong = %d, want %d", i+1, mm.diffLong, want)
		}
		cur = mm
	}
}

func TestDiffOpenInheritsSessionLongMode(t *testing.T) {
	t.Parallel()
	dir, repo := newRepoDir(t)
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("a\nb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "f.txt")
	gitIn(t, dir, "commit", "-m", "base")
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("a\nB\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := diffModel()
	m.svc = domain.New(repo)
	m.currentWorktree = dir
	m.diffLong = longWrap
	msg := m.loadStatusDiffCmd(model.FileStatus{Path: "f.txt", Staged: '.', Unstaged: 'M'}, false)().(diffMsg)
	if msg.view.long != longWrap {
		t.Fatal("a new diff must inherit the session's long mode")
	}
}

func TestDiffResizeReanchorsToTopLine(t *testing.T) {
	t.Parallel()
	// A long line wraps to MANY rows at width 60 and FEW at width 160, so the
	// re-wrap genuinely moves lineStart[10]. Without re-anchoring, offset would
	// clamp to a different line — a width where the wrap count is unchanged
	// would make this test vacuous, so it asserts the layout actually changed.
	rows := make([]textdiff.Row, 30)
	wide := strings.Repeat("word ", 30) // 150 cols
	for i := range rows {
		rows[i] = textdiff.Row{Kind: textdiff.Same, Left: wide, Right: wide, LeftNo: i + 1, RightNo: i + 1}
	}
	m := diffModel()
	m.width, m.height = 60, 24
	v := diffViewWith(rows, nil)
	v.long = longWrap
	v.width = 60
	v.rebuild()
	before := v.lineStart[10]
	v.offset = before // top is logical line 10
	dispLenBefore := len(v.disp)
	m = m.pushLayer(v)
	m.diffTag = "status:x"

	u, _ := m.Update(tea.WindowSizeMsg{Width: 160, Height: 24})
	nv := u.(Model).diffLayer()
	if nv == nil {
		t.Fatal("a width≥60 resize must not close the diff")
	}
	if len(nv.disp) == dispLenBefore {
		t.Fatalf("test is vacuous: the layout did not re-wrap (disp len %d at both widths)", dispLenBefore)
	}
	if nv.offset == before {
		t.Fatalf("re-anchor must recompute offset for the new wrap (still %d)", before)
	}
	if nv.offset != nv.lineStart[10] {
		t.Fatalf("offset %d should equal new lineStart[10]=%d", nv.offset, nv.lineStart[10])
	}
	if got := nv.disp[nv.offset].line; got != 10 {
		t.Fatalf("after resize the top line should still be 10, got %d", got)
	}
}

func TestDiffNextBlockWhenWrappedLandsOnChangeRow(t *testing.T) {
	t.Parallel()
	// Two changes among wide wrapping lines: nextBlock must bring the 2nd
	// change's first display row into view through the wrapped display stream.
	rows := make([]textdiff.Row, 20)
	wide := strings.Repeat("word ", 20)
	for i := range rows {
		rows[i] = textdiff.Row{Kind: textdiff.Same, Left: wide, Right: wide, LeftNo: i + 1, RightNo: i + 1}
	}
	rows[3] = textdiff.Row{Kind: textdiff.Changed, Left: "a", Right: "b", LeftNo: 4, RightNo: 4}
	rows[15] = textdiff.Row{Kind: textdiff.Changed, Left: "c", Right: "d", LeftNo: 16, RightNo: 16}
	v := diffViewWith(rows, []int{3, 15})
	v.long = longWrap
	v.width = 60
	v.rebuild()
	body := 10
	v.jumpTo(v.dispBlocks[0], body) // sitting on the 1st change
	v.nextBlock(body)
	target := v.lineStart[15] // the 2nd change's first display row
	if !(v.offset <= target && target < v.offset+body) {
		t.Fatalf("nextBlock should bring the 2nd change (row %d) into view [%d,%d)", target, v.offset, v.offset+body)
	}
}

func TestDiffScrollPanKeys(t *testing.T) {
	t.Parallel()
	rows := make([]textdiff.Row, 5)
	wide := strings.Repeat("word ", 40) // 200 cols, far wider than any pane
	for i := range rows {
		rows[i] = textdiff.Row{Kind: textdiff.Same, Left: wide, Right: wide, LeftNo: i + 1, RightNo: i + 1}
	}
	m := diffModel()
	m.width, m.height = 80, 24
	v := diffViewWith(rows, nil) // default long == longScroll
	v.width = 80
	v.rebuild()
	m = m.pushLayer(v)
	m.diffTag = "status:x"

	u, _ := m.Update(tea.KeyMsg{Type: tea.KeyRight})
	v1 := u.(Model).diffLayer()
	if v1.hOffset != m.hscrollStep() {
		t.Fatalf("→ should pan by %d, got hOffset %d", m.hscrollStep(), v1.hOffset)
	}
	u2, _ := u.(Model).Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("0")})
	if u2.(Model).diffLayer().hOffset != 0 {
		t.Fatal("0 must reset hOffset")
	}
	u3, _ := u2.(Model).Update(tea.KeyMsg{Type: tea.KeyLeft})
	if u3.(Model).diffLayer().hOffset != 0 {
		t.Fatal("← at column 0 must clamp to 0")
	}
}

func TestDiffPanNoOpWhenNotScroll(t *testing.T) {
	t.Parallel()
	rows := sameRowsTUI(5, 2)
	m := diffModel()
	m.width, m.height = 80, 24
	v := diffViewWith(rows, []int{2})
	v.long = longWrap
	v.width = 80
	v.rebuild()
	m = m.pushLayer(v)
	m.diffTag = "status:x"
	u, _ := m.Update(tea.KeyMsg{Type: tea.KeyRight})
	if u.(Model).diffLayer().hOffset != 0 {
		t.Fatal("→ must be a no-op outside scroll mode")
	}
}

func TestDiffResizeReclampsHOffset(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("x", 200)
	rows := make([]textdiff.Row, 3)
	for i := range rows {
		rows[i] = textdiff.Row{Kind: textdiff.Same, Left: long, Right: long, LeftNo: i + 1, RightNo: i + 1}
	}
	m := diffModel()
	m.width, m.height = 60, 24
	v := diffViewWith(rows, nil) // default scroll
	v.width = 60
	v.rebuild()
	v.hOffset = v.maxCell // overshoot, then clamp to the width-60 max
	v.clampHOffset()
	wide := v.hOffset
	m = m.pushLayer(v)
	m.diffTag = "status:x"
	// Growing width enlarges tw, shrinking the pan ceiling: hOffset must drop.
	u, _ := m.Update(tea.WindowSizeMsg{Width: 200, Height: 24})
	nv := u.(Model).diffLayer()
	if nv.hOffset >= wide {
		t.Fatalf("growing width should re-clamp hOffset down: %d (was %d)", nv.hOffset, wide)
	}
}
