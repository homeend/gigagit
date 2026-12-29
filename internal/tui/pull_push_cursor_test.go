package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/model"
)

// withOrigin gives repo a bare origin to push to and returns its path.
func withOrigin(t *testing.T, repo string) string {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "origin.git")
	gitIn(t, repo, "init", "-q", "--bare", bare)
	gitIn(t, repo, "remote", "add", "origin", bare)
	return bare
}

// pushKey presses P and runs what it starts up to the push's end, a refusal
// or a dialog.
func pushKey(t *testing.T, m Model) Model {
	t.Helper()
	um, cmd := m.Update(keyMsg("P"))
	m = drainUntil(t, um.(Model), cmd, func(m Model) bool {
		return m.modal != nil || !m.running && (strings.Contains(m.statusMsg, "pushed") || strings.Contains(m.statusMsg, "detached") || strings.Contains(m.statusMsg, "error"))
	})
	return m
}

func onRowOf(t *testing.T, m Model, p panel, member int) Model {
	t.Helper()
	m = m.activateTab(p)
	m.focus = p
	row, _ := rowOfMember(m, p, member)
	if row < 0 {
		t.Fatalf("no row of member %d on panel %v", member, p)
	}
	m.sel[p] = row
	return m
}

// User report 2026-12-29: the cursor on gigagit's main, erbrus on screen: P
// pushed erbrus. P goes to the cursor's repository first, as p does, and
// pushes there — also on a member's first visit, whose status is not read.
func TestPushFollowsTheCursorsRepository(t *testing.T) {
	for _, p := range []panel{panelBranches, panelWorktrees} {
		m := loadedModel(t)
		m.width, m.height = 160, 50
		m, b := openTwo(t, m)
		a := m.liveRepo()
		originA, originB := withOrigin(t, a.mainPath), withOrigin(t, b.mainPath)
		m = pushKey(t, onRowOf(t, m, p, 1))
		if m.liveRepo() != b {
			t.Fatalf("panel %v: P stayed in %s (%q)", p, m.repoTag(), m.statusMsg)
		}
		if got := gitOut(t, originB, "for-each-ref", "--format=%(refname:short)"); got == "" {
			t.Errorf("panel %v: nothing was pushed to the cursor's repository: %q", p, m.statusMsg)
		}
		if got := gitOut(t, originA, "for-each-ref", "--format=%(refname:short)"); got != "" {
			t.Errorf("panel %v: the repository left was pushed too: %s", p, got)
		}
		if !strings.HasPrefix(m.statusMsg, "["+m.repoTag()+"] ") {
			t.Errorf("panel %v: status %q", p, m.statusMsg)
		}
	}
}

// The two switches: off, the key acts in the repository on screen whatever
// row the cursor is on, and each key has its own.
func TestPullPushStayOnScreenWhenSetSo(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 160, 50
	m, b := openTwo(t, m)
	a := m.liveRepo()
	originA, originB := withOrigin(t, a.mainPath), withOrigin(t, b.mainPath)
	m = onRowOf(t, m, panelBranches, 1)
	m.cfg.UI.DisablePushFollowsCursor = true
	if m.memberSwitchKey("P") || !m.memberSwitchKey("p") {
		t.Fatal("the push switch must govern P alone")
	}
	m = pushKey(t, m)
	if m.liveRepo() != a || gitOut(t, originA, "for-each-ref") == "" || gitOut(t, originB, "for-each-ref") != "" {
		t.Fatalf("P left the screen's repository: %q", m.statusMsg)
	}
	m.loading = false // the push's refresh, not this test's subject
	m.cfg.UI.DisablePullFollowsCursor = true
	um, _ := m.Update(keyMsg("p"))
	m = um.(Model)
	if m.liveRepo() != a || m.modal == nil || m.modal.repo != m.repoTag() {
		t.Fatalf("p left the screen's repository: %+v %q", m.modal, m.statusMsg)
	}
	if op := m.pullForFocus(); op.Branch != "" {
		t.Fatalf("p on another repository's row pulls %q, want the checked-out branch", op.Branch)
	}
}

// A branch switched while the repository was off screen: the push reads the
// branch, never the one remembered from the last visit.
func TestPushAfterSwitchReadsTheBranch(t *testing.T) {
	// Whichever way B came back: P's own switch, or one before it (alt+w,
	// enter, a console) whose status read has not landed.
	for _, before := range []bool{false, true} {
		pushAfterSwitch(t, before)
	}
}

func pushAfterSwitch(t *testing.T, switchedBefore bool) {
	t.Helper()
	m := loadedModel(t)
	m.width, m.height = 160, 50
	m, b := openTwo(t, m)
	a := m.liveRepo()
	origin := withOrigin(t, b.mainPath)
	// A visit to B that read its status, then back to A.
	m, ok := m.switchRepo(b, "", true)
	if !ok {
		t.Fatal("no switch to B")
	}
	m.status.Branch, m.loading = "main", false
	if m, ok = m.switchRepo(a, "", true); !ok {
		t.Fatal("no switch back to A")
	}
	m.loading = false
	gitIn(t, b.mainPath, "checkout", "-q", "-b", "elsewhere")
	remembered := ""
	for _, v := range b.views {
		remembered = v.status.Branch
	}
	if remembered != "main" {
		t.Fatalf("the fixture must remember main, has %q", remembered)
	}
	if switchedBefore {
		if m, ok = m.switchRepo(b, "", true); !ok {
			t.Fatal("no switch to B")
		}
		m.loading = false
	}
	m = pushKey(t, onRowOf(t, m, panelBranches, 1))
	if got := gitOut(t, origin, "for-each-ref", "--format=%(refname:short)"); got != "elsewhere" {
		t.Fatalf("pushed %q, want elsewhere (switched before: %v, %q)", got, switchedBefore, m.statusMsg)
	}
}

// P before the first status landed used to do nothing and say nothing.
func TestPushBeforeTheStatusLanded(t *testing.T) {
	m := loadedModel(t)
	origin := withOrigin(t, m.currentWorktree)
	m.status = model.WorkingTreeStatus{}
	m = pushKey(t, m)
	if gitOut(t, origin, "for-each-ref") == "" {
		t.Fatalf("nothing pushed: %q", m.statusMsg)
	}
	m = loadedModel(t)
	m.status = model.WorkingTreeStatus{Branch: "(detached)"} // as a landed status says it
	gitIn(t, m.currentWorktree, "checkout", "-q", "--detach")
	if m = pushKey(t, m); m.running || !strings.Contains(m.statusMsg, "detached HEAD") {
		t.Fatalf("detached: running=%v %q", m.running, m.statusMsg)
	}
}

// The tag offer survives the branch read: a tagged tip asks first.
func TestPushAfterSwitchOffersTipTags(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 160, 50
	m, b := openTwo(t, m)
	withOrigin(t, b.mainPath)
	gitIn(t, b.mainPath, "tag", "v1")
	m = pushKey(t, onRowOf(t, m, panelBranches, 1))
	if m.modal == nil || m.modal.req.ID != "push-with-tags" || m.modal.repo != m.repoTag() || !strings.Contains(m.modal.req.Prompt, "v1") {
		t.Fatalf("no tag question: %+v %q", m.modal, m.statusMsg)
	}
}

// The panels swapped while the branch was read: nothing is pushed.
func TestPushBranchReadIsDroppedAfterASwap(t *testing.T) {
	m, b := openTwo(t, loadedModel(t))
	um, _ := m.Update(pushBranchMsg{gen: m.pushCheckGen, svc: b.svc, branch: "main"})
	if got := um.(Model); got.running || !strings.Contains(got.statusMsg, "push cancelled") {
		t.Fatalf("running=%v %q", got.running, got.statusMsg)
	}
}

// The Settings rows write the global file, reach every member, and say when a
// repository's own settings win.
func TestFollowsCursorSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m, b := openTwo(t, loadedModel(t))
	m.repoConfigPath = filepath.Join(t.TempDir(), ".gg.toml")
	stored := func() config.UIConfig {
		c, err := config.Load(config.DefaultGlobalPath(), "")
		if err != nil {
			t.Fatal(err)
		}
		return c.UI
	}
	row := func(m Model) string { return settingsMenuLabel(m, slices.Index(settingsMenu, settingsMenuPushCursor)) }
	if got := row(m); got != "Push (P) in a workspace: the repository under the cursor" {
		t.Fatalf("row = %q", got)
	}
	m = m.toggleFollowsCursor(pushFollowsCursor)
	if got := row(m); got != "Push (P) in a workspace: the repository on screen" || !stored().DisablePushFollowsCursor || stored().DisablePullFollowsCursor {
		t.Fatalf("row = %q stored = %+v", got, stored())
	}
	nm, ok := m.switchRepo(b, "", true)
	if !ok || !nm.cfg.UI.DisablePushFollowsCursor {
		t.Fatal("the other member still follows the cursor")
	}
	m = m.toggleFollowsCursor(pushFollowsCursor)
	if m.cfg.UI.DisablePushFollowsCursor || stored().DisablePushFollowsCursor {
		t.Fatal("not back on")
	}
	m = m.toggleFollowsCursor(pullFollowsCursor)
	if err := os.WriteFile(m.repoConfigPath, []byte("[ui]\ndisable_pull_follows_cursor = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if m = m.toggleFollowsCursor(pullFollowsCursor); !m.cfg.UI.DisablePullFollowsCursor || stored().DisablePullFollowsCursor || !strings.Contains(m.statusMsg, "this repo's settings") {
		t.Fatalf("the repo's setting: %q", m.statusMsg)
	}
}

// A group with no rows leaves the cursor on its heading: P still pushes that
// repository, the live one's heading included; other keys stay swallowed.
func TestPushOnAHeading(t *testing.T) {
	for member := range 2 {
		m := loadedModel(t)
		m.width, m.height = 160, 50
		m, b := openTwo(t, m)
		want := []*repoView{m.liveRepo(), b}[member]
		origin := withOrigin(t, want.mainPath)
		m = onRowOf(t, m, panelBranches, member)
		_, m.sel[panelBranches] = rowOfMember(m, panelBranches, member)
		if _, stop := m.switchForCursorRow("d"); !stop {
			t.Fatal("d acts on a heading")
		}
		nm, stop := m.switchForCursorRow("P")
		if stop || nm.liveRepo() != want {
			t.Fatalf("member %d: stop=%v live=%s", member, stop, nm.repoTag())
		}
		m = pushKey(t, nm)
		if gitOut(t, origin, "for-each-ref") == "" {
			t.Fatalf("member %d: nothing pushed: %q", member, m.statusMsg)
		}
	}
}
