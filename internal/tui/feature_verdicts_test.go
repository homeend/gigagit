package tui

import (
	"context"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/git"
	"github.com/homeend/gigagit/internal/gitexec"
	"github.com/homeend/gigagit/internal/model"
)

// heldRunner is a git that does not answer until open is closed.
type heldRunner struct {
	gitexec.Runner
	open chan struct{}
}

func (h heldRunner) Run(ctx context.Context, name string, argv []string) (gitexec.Result, error) {
	<-h.open
	return h.Runner.Run(ctx, name, argv)
}

// atOnce fails when f waits: f is the UI thread's work, and git hangs.
func atOnce(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s waits for git on the UI thread", what)
	}
}

func hasNotice(m Model, id string) bool {
	for _, n := range m.notices {
		if n.id == id {
			return true
		}
	}
	return false
}

func healthOf(m Model) repoHealthMsg {
	return repoHealthMsg{gen: m.noticeGen, health: model.RepoHealth{GitCommonDir: "/k"}, clipAvail: x11NoToolAvail()}
}

// A git that hangs must not hold the screen: not when a repository's health
// lands, not on a notice rebuild, not where a menu asks for a feature — also
// while the verdicts are being read behind them (the read holds a lock).
func TestFeatureChecksNeverHoldTheScreen(t *testing.T) {
	t.Parallel()
	m, _ := noticeTestModel(t)
	open := make(chan struct{})
	m.svc = domain.New(&git.Repo{Runner: heldRunner{versionsGateRunner(domain.VersionsFormat + 1), open}})

	var cmd tea.Cmd
	atOnce(t, "a health read's landing", func() {
		nm, c := m.Update(healthOf(m))
		m, cmd = nm.(Model), c
	})
	if !hasNotice(m, noticeClipboard) {
		t.Error("the other notices must not wait for the verdicts")
	}
	if !m.verdictsInflight || cmd == nil {
		t.Fatal("the verdicts are not read")
	}
	landed := make(chan tea.Msg, 1)
	read := m.featureVerdictsCmd() // built here: the model below changes while it runs
	go func() { landed <- read() }()
	time.Sleep(50 * time.Millisecond) // the read holds the service's lock now
	atOnce(t, "a notice rebuild", func() { m = m.rebuildNotices() })
	atOnce(t, "a feature question", func() {
		if !m.versionsFeatureEnabled() {
			t.Error("a feature nobody has checked yet must read as available")
		}
	})

	close(open)
	nm, _ := m.Update(<-landed)
	m = nm.(Model)
	if !hasNotice(m, noticeFeatureDisabledPrefix+domain.FeatureVersions) || !m.noticesUnread || m.verdictsInflight {
		t.Errorf("notices %+v, unread %v, in flight %v", m.noticeIDs(), m.noticesUnread, m.verdictsInflight)
	}
	if m.versionsFeatureEnabled() {
		t.Error("the feature is still offered")
	}
}

// The verdicts are a repository's: another member's never answer, and a read
// the switch dropped is made again when its member is back.
func TestFeatureVerdictsBelongToTheMember(t *testing.T) {
	m, b := workspaceOf(t, loadedModel(t))
	a := m.homeRepo()
	b.everLive = true
	m.svc = versionsGateService(domain.VersionsFormat + 1)
	nm, _ := m.Update(healthOf(m))
	m = nm.(Model)
	late := m.featureVerdictsCmd()()

	m, ok := m.switchRepo(b, "", true)
	if !ok {
		t.Fatal(m.statusMsg)
	}
	nm, _ = m.Update(late)
	if m = nm.(Model); !m.versionsFeatureEnabled() || hasNotice(m, noticeFeatureDisabledPrefix+domain.FeatureVersions) {
		t.Fatal("A's verdicts answered for B")
	}
	if m, ok = m.switchRepo(a, "", true); !ok {
		t.Fatal(m.statusMsg)
	}
	nm, _ = m.Update(nil)
	if m = nm.(Model); !m.verdictsInflight {
		t.Fatal("the dropped read is not made again")
	}
	m.svc = versionsGateService(domain.VersionsFormat + 1)
	nm, _ = m.Update(m.featureVerdictsCmd()())
	if m = nm.(Model); m.versionsFeatureEnabled() {
		t.Fatal("A's own verdicts did not land")
	}
	if m, ok = m.switchRepo(b, "", true); !ok || !m.versionsFeatureEnabled() {
		t.Fatal("A's verdicts went along to B")
	}
	if m, ok = m.switchRepo(a, "", true); !ok || m.versionsFeatureEnabled() {
		t.Fatal("A's verdicts were not kept")
	}
}

// A repository switch forgets the old one's.
func TestReRootDropsFeatureVerdicts(t *testing.T) {
	m := loadedModel(t)
	m.svc = versionsGateService(domain.VersionsFormat + 1)
	msg := m.featureVerdictsCmd()()
	nm, _ := m.Update(msg)
	if m = nm.(Model); m.versionsFeatureEnabled() {
		t.Fatal("fixture: the verdicts did not land")
	}
	dir, _ := newRepoDir(t)
	tm, _ := m.reRoot(dir)
	if m = tm.(Model); !m.versionsFeatureEnabled() {
		t.Fatal("the old repository's verdicts survived")
	}
	nm, _ = m.Update(msg)
	if m = nm.(Model); !m.versionsFeatureEnabled() {
		t.Fatal("a read of the old repository landed")
	}
}

// Another gg repaired the store: opening a menu or the notices asks again,
// and the feature and its notice follow.
func TestRepairedFeatureComesBack(t *testing.T) {
	t.Parallel()
	for _, key := range []string{".", "ctrl+p", "!"} {
		m, _ := noticeTestModel(t)
		nm, _ := m.Update(healthOf(m))
		m = gated(nm.(Model), domain.VersionsFormat+1)
		if m.verdictsInflight || !hasNotice(m, noticeFeatureDisabledPrefix+domain.FeatureVersions) {
			t.Fatalf("fixture: in flight %v, notices %v", m.verdictsInflight, m.noticeIDs())
		}
		m.svc = versionsGateService(0)
		nm, _ = m.Update(keyMsg(key))
		if m = nm.(Model); !m.verdictsInflight {
			t.Errorf("%s: not asked again", key)
			continue
		}
		nm, _ = m.Update(m.featureVerdictsCmd()())
		if m = nm.(Model); !m.versionsFeatureEnabled() || hasNotice(m, noticeFeatureDisabledPrefix+domain.FeatureVersions) {
			t.Errorf("%s: still unavailable", key)
		}
	}
}
