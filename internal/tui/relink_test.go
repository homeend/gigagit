package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/workspace"
)

// relinkModel is a workspace of two on disk (home and B) whose registry
// holds it too, with B's folder renamed to moved and gg having noticed.
func relinkModel(t *testing.T) (m Model, b *repoView, moved string) {
	t.Helper()
	m = loadedModel(t)
	m.width, m.height = 160, 50
	m = withWorkspacesFile(t, m, nil)
	m, b = openTwo(t, m)
	if _, err := workspace.Update(m.workspacesPath(), func([]workspace.Entry) []workspace.Entry {
		return []workspace.Entry{{Name: "shop", Repos: []string{m.homeRepo().mainPath, b.mainPath}}}
	}); err != nil {
		t.Fatal(err)
	}
	moved = b.mainPath + "-renamed"
	if err := os.Rename(b.mainPath, moved); err != nil {
		t.Fatal(err)
	}
	u, _ := m.Update(memberLoadCmd(b)())
	m = u.(Model)
	if !b.missing {
		t.Fatal("B is not missing")
	}
	return m, b, moved
}

// onMissing puts the cursor on B's heading in the Worktrees tab.
func onMissing(t *testing.T, m Model) Model {
	t.Helper()
	m.activeLeftTab, m.focus = panelWorktrees, panelWorktrees
	m.sel[panelWorktrees] = 0
	for range m.panelLen(panelWorktrees) + 1 {
		m, _ = wsPress(t, m, "down")
	}
	if _, ok := m.missingAtCursor(); !ok {
		t.Fatalf("the cursor does not reach the missing heading (row %d of %d)", m.sel[panelWorktrees], m.panelLen(panelWorktrees))
	}
	return m
}

// landAway lands the checks and member reads cmd leads to, and nothing else
// (the warning's blink would keep a full settle busy).
func landAway(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	for _, msg := range drainTimed(cmd) {
		switch msg.(type) {
		case awayCheckedMsg, memberLoadedMsg:
			u, next := m.Update(msg)
			m = landAway(t, u.(Model), next)
		}
	}
	closeWatchersOnExit(t, m)
	return m
}

func missingNotices(m Model) []notice {
	return slices.DeleteFunc(slices.Clone(m.notices), func(n notice) bool { return !isMissingNotice(n.id) })
}

func relinkTop(t *testing.T, m Model) *relinkPopup {
	t.Helper()
	p, ok := m.topLayer().(*relinkPopup)
	if !ok {
		t.Fatalf("top = %T, status %q", m.topLayer(), m.statusMsg)
	}
	return p
}

func TestCursorRestsOnMissingHeadingOnly(t *testing.T) {
	m, _, _ := relinkModel(t)
	m = onMissing(t, m)
	at := m.sel[panelWorktrees]
	if u, _ := m.Update(struct{}{}); u.(Model).sel[panelWorktrees] != at {
		t.Fatal("the cursor does not stay on the missing heading")
	}
	for range m.panelLen(panelWorktrees) + 1 {
		m, _ = wsPress(t, m, "up")
		if m.isHeadingRow(panelWorktrees, m.sel[panelWorktrees]) {
			t.Fatal("the cursor rests on a present member's heading")
		}
	}
}

func TestMissingHeadingMenu(t *testing.T) {
	m, b, _ := relinkModel(t)
	m = onMissing(t, m)
	m, _ = wsPress(t, m, "enter")
	if !strings.Contains(m.statusMsg, "(missing)") || !strings.Contains(m.statusMsg, "press .") {
		t.Fatalf("enter says %q", m.statusMsg)
	}
	m.cfg.UI.MenuActions = []string{"copy-name"} // a trimmed menu must not hide the way out
	m, _ = wsPress(t, m, ".")
	if m.actionMenu == nil {
		t.Fatal("no menu")
	}
	var got []string
	for _, r := range m.actionMenu.rows {
		got = append(got, r.label)
	}
	if want := []string{"Find the renamed repository", "Choose its folder…", "Remove from this workspace"}; !slices.Equal(got, want) {
		t.Fatalf("menu = %q", got)
	}
	m.actionMenu.sel = 2
	m, _ = wsPress(t, m, "enter")
	if m.isMember(b) || len(m.ws.members) != 1 {
		t.Fatal("still a member")
	}
	if ws := workspace.Load(m.workspacesPath()); len(ws[0].Repos) != 1 {
		t.Fatalf("on disk: %+v", ws)
	}
	if len(missingNotices(m)) != 0 {
		t.Fatal("the warning outlived the member")
	}
}

func TestMissingNoticeOnceAndDismissed(t *testing.T) {
	m, b, moved := relinkModel(t)
	if ns := missingNotices(m); len(ns) != 1 || !strings.Contains(ns[0].title, b.name) || !m.noticesUnread {
		t.Fatalf("notices = %+v, unread %v", ns, m.noticesUnread)
	}
	m.noticesUnread = false
	m, _ = m.applyAway()
	if len(missingNotices(m)) != 1 || m.noticesUnread {
		t.Fatal("the same warning blinks again")
	}
	acts := missingNotices(m)[0].actions
	if len(acts) != 4 || !acts[3].never {
		t.Fatalf("actions = %+v", acts)
	}
	never, _ := m.applyNoticeAction(missingNotices(m)[0], acts[3])
	never, _ = never.applyAway()
	if len(missingNotices(never)) != 0 {
		t.Fatal("back after Never")
	}
	if len(never.promptStore.DismissedNotices(relinkKey(b))) != 1 {
		t.Fatal("Never is not on disk")
	}
	// The folder returns: read again, no warning.
	if err := os.Rename(moved, b.mainPath); err != nil {
		t.Fatal(err)
	}
	m = landAway(t, m, m.awayCheckCmd())
	if b.missing || !b.loaded || len(missingNotices(m)) != 0 {
		t.Fatalf("missing=%v loaded=%v notices=%d", b.missing, b.loaded, len(missingNotices(m)))
	}
}

func TestNotNowHoldsAcrossMembers(t *testing.T) {
	m, _, _ := relinkModel(t)
	n := missingNotices(m)[0]
	m, _ = m.applyNoticeAction(n, n.actions[2])
	m, _ = m.applyAway()
	if len(missingNotices(m)) != 0 {
		t.Fatal("back after Not now")
	}
}

// The repository on screen goes: its panels stay, the warning comes.
func TestLiveRepoGone(t *testing.T) {
	m := loadedModel(t)
	r := m.liveRepo()
	branches := len(m.branches)
	away := r.mainPath + "-renamed"
	if err := os.Rename(r.mainPath, away); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Rename(away, r.mainPath) })
	u, cmd := m.Update(dataAvailableMsg{source: srcBranches, gen: m.srcGen[srcBranches], err: os.ErrNotExist})
	m = landAway(t, u.(Model), cmd)
	if !r.gone || len(missingNotices(m)) != 1 {
		t.Fatalf("gone=%v notices=%+v", r.gone, m.notices)
	}
	if len(m.branches) != branches || branches == 0 {
		t.Fatalf("the panels lost their rows: %d of %d", len(m.branches), branches)
	}
	if err := os.Rename(away, r.mainPath); err != nil {
		t.Fatal(err)
	}
	m = landAway(t, m, m.awayCheckCmd())
	if r.gone || len(missingNotices(m)) != 0 {
		t.Fatal("still gone after the folder returned")
	}
}

// Inotify says nothing when a folder above is renamed: the switch that
// fails is what notices.
func TestSwitchIntoGoneMemberNotices(t *testing.T) {
	m := loadedModel(t)
	m, b := openTwo(t, m)
	if err := os.Rename(b.mainPath, b.mainPath+"-x"); err != nil {
		t.Fatal(err)
	}
	nm, ok := m.switchRepo(b, "", true)
	if ok {
		t.Fatal("switched into nothing")
	}
	u, cmd := nm.Update(struct{}{})
	m = landAway(t, u.(Model), cmd)
	if !b.missing || !strings.Contains(nm.statusMsg, "(missing)") {
		t.Fatalf("missing=%v status=%q", b.missing, nm.statusMsg)
	}
}

func TestRelinkFindsAndAsks(t *testing.T) {
	m, b, moved := relinkModel(t)
	m, cmd := m.openRelink(b.mainPath)
	if p := relinkTop(t, m); p.state != relinkSearching {
		t.Fatalf("state = %v", p.state)
	}
	m = settleWorkspace(t, m, cmd)
	p := relinkTop(t, m)
	if p.state != relinkAsking || !model.SamePath(p.target.Main, moved) || !p.target.Certain {
		t.Fatalf("popup = %+v", p)
	}
	if o := p.options(); o[p.sel].do != relinkYes {
		t.Fatalf("a certain match offers %q first", o[p.sel].label)
	}
	if s := m.View(); !strings.Contains(s, filepath.Base(moved)) || !strings.Contains(s, "Reconnect") {
		t.Fatalf("view:\n%s", s)
	}
	m, _ = wsPress(t, m, "esc")
	if m.topLayer() != nil {
		t.Fatalf("esc leaves %T", m.topLayer())
	}
}

func TestRelinkEscStopsSearch(t *testing.T) {
	m, b, _ := relinkModel(t)
	m, cmd := m.openRelink(b.mainPath)
	m, _ = wsPress(t, m, "esc")
	m = settleWorkspace(t, m, cmd)
	if m.topLayer() != nil {
		t.Fatalf("a stopped search came back as %T", m.topLayer())
	}
}

func TestRelinkNotFoundOffersFolder(t *testing.T) {
	m, b, moved := relinkModel(t)
	far := filepath.Join(t.TempDir(), "far")
	if err := os.Rename(moved, far); err != nil {
		t.Fatal(err)
	}
	m, cmd := m.openRelink(b.mainPath)
	m = settleWorkspace(t, m, cmd)
	if p := relinkTop(t, m); p.state != relinkNotFound {
		t.Fatalf("state = %v", p.state)
	}
	m, _ = wsPress(t, m, "enter")
	if _, ok := m.topLayer().(*repoPathPopup); !ok {
		t.Fatalf("top = %T", m.topLayer())
	}
	m, _ = wsPress(t, m, "esc")
	relinkTop(t, m) // back where it was opened from
	m, _ = wsPress(t, m, "enter")
	m = wsType(t, m, far)
	m, cmd = wsPress(t, m, "enter")
	m = settleWorkspace(t, m, cmd)
	if p := relinkTop(t, m); p.state != relinkAsking || !p.target.Certain || !model.SamePath(p.target.Main, far) {
		t.Fatalf("popup = %+v", p)
	}
}

// A repository gg cannot tell to be the same one: Cancel is the default.
func TestRelinkUncertainCancelsFirst(t *testing.T) {
	m, b, _ := relinkModel(t)
	m, _ = m.openRelinkChoose(b.mainPath)
	m = wsType(t, m, secondRepo(t))
	m, cmd := wsPress(t, m, "enter")
	m = settleWorkspace(t, m, cmd)
	p := relinkTop(t, m)
	if p.state != relinkAsking || p.target.Certain || p.options()[p.sel].do != relinkNo {
		t.Fatalf("popup = %+v", p)
	}
	if !strings.Contains(m.View(), "cannot confirm") {
		t.Fatalf("no warning:\n%s", m.View())
	}
	m, cmd = wsPress(t, m, "enter")
	if m.topLayer() != nil || cmd != nil || !b.missing {
		t.Fatal("the default did something")
	}
}

func TestRelinkSeveralIsAList(t *testing.T) {
	m, b, moved := relinkModel(t)
	other := moved + "-copy"
	if err := os.CopyFS(other, os.DirFS(moved)); err != nil {
		t.Fatal(err)
	}
	m, cmd := m.openRelink(b.mainPath)
	m = settleWorkspace(t, m, cmd)
	if p := relinkTop(t, m); p.state != relinkPicking || len(p.found) != 2 {
		t.Fatalf("popup = %+v", p)
	}
	m, _ = wsPress(t, m, "down")
	m, cmd = wsPress(t, m, "enter")
	m = settleWorkspace(t, m, cmd)
	if p := relinkTop(t, m); p.state != relinkAsking || !model.SamePath(p.target.Main, other) {
		t.Fatalf("popup = %+v", p)
	}
	m, _ = wsPress(t, m, "esc")
	if p := relinkTop(t, m); p.state != relinkPicking {
		t.Fatal("esc on the question does not return to the list")
	}
}

func TestRelinkNoIDAsksForTheFolder(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 160, 50
	home := m.homeRepo()
	gone := filepath.Join(t.TempDir(), "never-seen")
	nm, cmd := m.openWorkspace(workspace.Entry{Name: "w", Repos: []string{home.mainPath, gone}})
	m = settleWorkspace(t, nm, cmd)
	m, cmd = m.openRelink(gone)
	m = settleWorkspace(t, m, cmd)
	if _, ok := m.topLayer().(*repoPathPopup); !ok || !strings.Contains(m.View(), "never gave") {
		t.Fatalf("top = %T\n%s", m.topLayer(), m.View())
	}
	m, _ = wsPress(t, m, "esc")
	if m.topLayer() != nil {
		t.Fatalf("esc leaves %T", m.topLayer())
	}
}

func TestRelinkRefusedWhileRunning(t *testing.T) {
	m, b, _ := relinkModel(t)
	m.running = true
	m, cmd := m.openRelink(b.mainPath)
	if m.topLayer() != nil || cmd != nil || !strings.Contains(m.statusMsg, "running") {
		t.Fatalf("top=%T status=%q", m.topLayer(), m.statusMsg)
	}
}

func TestMovedFromNotices(t *testing.T) {
	m := loadedModel(t)
	h := m.repoHealth
	h.MovedFrom = "/was/here"
	has := func(m Model) *notice {
		for i := range m.notices {
			if m.notices[i].id == noticeMovedFrom {
				return &m.notices[i]
			}
		}
		return nil
	}
	land := func(h model.RepoHealth) Model {
		nm, _ := m.applyRepoHealth(repoHealthMsg{gen: m.noticeGen, health: h})
		return nm
	}
	moved := land(h)
	n := has(moved)
	if n == nil || len(n.actions) != 3 || !strings.Contains(strings.Join(n.detail, "\n"), "/was/here") {
		t.Fatalf("notice = %+v", n)
	}
	after, _ := moved.applyNoticeAction(*n, n.actions[2])
	if has(after.rebuildNotices()) != nil {
		t.Fatal("back after Never")
	}
	h.OldPathTaken = true
	m = loadedModel(t)
	if n := has(land(h)); n == nil || len(n.actions) != 1 {
		t.Fatalf("old path taken: %+v", n)
	}
}

// Nothing tells gg of a rename (a watch on the folder dies silently, and a
// 9p mount has none): it looks for itself every few seconds.
func TestIdleGgNoticesRenamedMember(t *testing.T) {
	m := loadedModel(t)
	m, b := openTwo(t, m)
	if err := os.Rename(b.mainPath, b.mainPath+"-x"); err != nil {
		t.Fatal(err)
	}
	m.activeLeftTab, m.focus = panelBranches, panelBranches
	m.sel[panelBranches] = m.panelLen(panelBranches) - 1 // on B's branch
	now := time.Now()
	m, cmd := m.awayTick(now)
	if again, c := m.awayTick(now.Add(awayPoll)); c != nil {
		t.Fatalf("a second look while the first is out (%v)", again.away.looking)
	}
	m = landAway(t, m, cmd)
	if !b.missing || len(missingNotices(m)) != 1 {
		t.Fatalf("missing %v, notices %d", b.missing, len(missingNotices(m)))
	}
	if r, ok := m.missingAtCursor(); !ok || r != b {
		t.Fatalf("the cursor is lost: row %d of %d", m.sel[panelBranches], m.panelLen(panelBranches))
	}
	if _, c := m.awayTick(now.Add(time.Second)); c != nil {
		t.Fatal("looks again within a second")
	}
	if _, c := m.awayTick(now.Add(awayPoll)); c == nil {
		t.Fatal("never looks again")
	}
}
