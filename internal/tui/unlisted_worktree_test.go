package tui

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/agentdocs"
	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/model"
)

// unlistedWorktree adds a linked worktree beside r's main checkout, on a new
// branch (or detached), behind the back of the member's lists.
func unlistedWorktree(t *testing.T, r *repoView, args ...string) string {
	t.Helper()
	wt := filepath.Join(t.TempDir(), "side")
	argv := append([]string{"-C", r.mainPath, "worktree", "add"}, args...)
	if out, err := exec.Command("git", append(argv, wt, "main")...).CombinedOutput(); err != nil {
		t.Fatalf("worktree add: %v\n%s", err, out)
	}
	return wt
}

// A worktree the list on screen holds: the live member's slot has an older
// copy of the list (written when it leaves the screen), and that is not the
// one to ask. The report of 2026-12-23: the first enter in alt+r added a
// "(detached)" row beside the branch's own and started nothing.
func TestResumeInListedWorktreeOfLiveMember(t *testing.T) {
	rig := newResumeRig(t)
	m := resumeModel(t, loadedModel(t))
	var ids []string
	var convs []stored
	root := m.currentWorktree
	for _, b := range []string{"one", "two", "three"} {
		wt := unlistedWorktree(t, m.homeRepo(), "-b", b)
		ids = append(ids, wt)
		convs = append(convs, stored{id: b, agent: "claude", command: rig.bin, repo: root, worktree: wt, branch: b})
	}
	m, _ = workspaceOf(t, landLoad(t, m))
	rig.store(t, convs...)
	rows := len(m.worktrees)
	for i, wt := range ids {
		if r, ok := m.memberAt(wt); !ok || r != m.liveRepo() {
			t.Errorf("%s is nobody's", wt)
		}
		m, _ = openLog(t, m)
		p := m.topLayer().(*sessionLogPopup)
		for j, l := range p.lines {
			if l.Row != nil && l.Row.Key == "claude/"+convs[i].id {
				p.sel = j
			}
		}
		var cmd tea.Cmd
		m, cmd = pressAll(t, m, "enter")
		if i == 0 {
			approving(t, m)
			m, cmd = pressAll(t, m, "enter")
		}
		m = landResume(t, m, cmd)
		if m.console == nil || len(domain.Sessions().List()) != i+1 {
			t.Fatalf("session %d: console %+v, status %q", i, m.console, m.statusMsg)
		}
		noDetachedRow(t, m)
		if len(m.worktrees) != rows {
			t.Errorf("%d worktrees, want %d", len(m.worktrees), rows)
		}
		m = m.closeConsole()
	}
}

// unlistedArms: the member's list does not hold the worktree because the
// member sleeps, was never read, or is on screen with an old list.
var unlistedArms = map[string]func(Model, *repoView) (Model, *repoView){
	"sleeping, old list": func(m Model, b *repoView) (Model, *repoView) { b.everLive = true; return m, b },
	"sleeping, never read": func(m Model, b *repoView) (Model, *repoView) {
		b.worktrees, b.branches, b.loaded = nil, nil, false
		return m, b
	},
	"on screen, old list": func(m Model, _ *repoView) (Model, *repoView) { return m, m.liveRepo() },
}

func noDetachedRow(t *testing.T, m Model) {
	t.Helper()
	for _, e := range m.branchEntries() {
		if e.detached() {
			t.Errorf("a detached row for %s", e.wt)
		}
	}
}

// settleLists lands the lists' re-read a learned worktree asks for.
func settleLists(t *testing.T, m Model) Model {
	t.Helper()
	for _, s := range []sourceKey{srcBranches, srcWorktrees} {
		if !m.srcInflight[s] {
			t.Errorf("source %v is not read again: the learned entry would stay as it is", s)
		}
		mm, _ := m.Update(m.readSourceCmd(t.Context(), s, reloadOpts{})())
		m = mm.(Model)
	}
	return m
}

func TestResumeInUnlistedWorktreeStartsAtOnce(t *testing.T) {
	for name, arm := range unlistedArms {
		t.Run(name, func(t *testing.T) {
			rig := newResumeRig(t)
			m, b := workspaceOf(t, resumeModel(t, loadedModel(t)))
			m, r := arm(m, b)
			wt := unlistedWorktree(t, r, "-b", "side")
			rig.store(t, stored{id: "c1", agent: "claude", command: rig.bin, repo: r.mainPath, worktree: wt, branch: "side"})

			m, _ = openLog(t, m)
			m, _ = pressAll(t, m, "enter")
			noDetachedRow(t, m)
			if p := approving(t, m); p.note != "" {
				t.Errorf("note %q", p.note)
			}
			m = settleLists(t, m)
			m, cmd := pressAll(t, m, "enter")
			m = landResume(t, m, cmd)
			if m.console == nil || rig.argv(t) != "--resume c1" {
				t.Fatalf("console %+v, argv %q, status %q", m.console, rig.argv(t), m.statusMsg)
			}
			if s, ok := domain.Sessions().Get(m.console.id); !ok || !domain.SameCheckout(s.Info().Dir, wt) {
				t.Errorf("it runs elsewhere: %+v", s.Info())
			}
			noDetachedRow(t, m)
			under := ""
			for _, e := range m.branchEntries() {
				if e.sess == m.console.id && e.br >= 0 {
					_, _, groups := m.groupedBranchEntries()
					under = groups[e.member][e.br].Name
				}
			}
			if under != "side" {
				t.Errorf("the session is under %q", under)
			}
		})
	}
}

// ctrl+\ on a session that runs there: the same first try.
func TestOpenSessionInUnlistedWorktree(t *testing.T) {
	for name, arm := range unlistedArms {
		t.Run(name, func(t *testing.T) {
			rig := newResumeRig(t)
			m, b := workspaceOf(t, resumeModel(t, loadedModel(t)))
			m, r := arm(m, b)
			wt := unlistedWorktree(t, r, "-b", "side")
			s, err := r.svc.StartTerminal(t.Context(), rig.bin, wt, "", 80, 24, nil)
			if err != nil {
				t.Fatal(err)
			}
			m, _ = m.openSessionAnywhere(s.Info().ID)
			if m.console == nil || m.console.id != s.Info().ID {
				t.Fatalf("no console, status %q", m.statusMsg)
			}
			noDetachedRow(t, m)
		})
	}
}

// A worktree learned from its files is what git would list: its branch, a
// detached HEAD's commit.
func TestLearnedWorktreeNamesItsHead(t *testing.T) {
	m, b := workspaceOf(t, loadedModel(t))
	wt := unlistedWorktree(t, b, "--detach")
	m = m.learnWorktree(wt)
	w := b.worktrees[len(b.worktrees)-1]
	out, err := exec.Command("git", "-C", wt, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	if !w.Detached || w.Branch != "" || w.Head != strings.TrimSpace(string(out)) {
		t.Errorf("%+v", w)
	}
	n := 0
	for _, e := range m.branchEntries() {
		if e.detached() {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d detached rows for a worktree that is detached", n)
	}
}

// Nothing known about its HEAD (reftable keeps it out of the file) is not a
// detached HEAD.
func TestUnknownHeadIsNotDetached(t *testing.T) {
	m := loadedModel(t)
	m.worktrees = append(m.worktrees, model.Worktree{Path: "/x/unread"})
	noDetachedRow(t, m)
}

// A pasted link into one: the swap loads nothing, so the landing must not
// wait for a previews read that never comes.
func TestLinkIntoUnlistedWorktreeLands(t *testing.T) {
	m, b := workspaceOf(t, resumeModel(t, loadedModel(t)))
	b.everLive = true
	wt := unlistedWorktree(t, b, "-b", "side")
	p := &gotoCommitPopup{}
	m, _ = m.pushLayer(p).switchToLink(p, gotoLinkSwitch{checkout: wt})
	if m.home != model.KeyOf(wt) || !m.startAtPending || !m.startAtPreviewsSeen {
		t.Errorf("home %q, pending %v, previews seen %v", m.home, m.startAtPending, m.startAtPreviewsSeen)
	}
}

// A worker's tour in one: a look that remembers the tour to show.
func TestTourInUnlistedWorktreeIsKept(t *testing.T) {
	rig := newResumeRig(t)
	m, b := workspaceOf(t, resumeModel(t, loadedModel(t)))
	wt := unlistedWorktree(t, b, "-b", "side")
	tc := config.ToolCommand{Category: "session", Name: "Sh", Mode: "session", Command: rig.bin}
	s, _, err := b.svc.StartAgentSession(t.Context(), tc, wt, "", 80, 24, nil, "",
		domain.SpawnRecord{Parent: "x/ov", Brief: "# Task", Worktree: wt, Spawned: true}, "")
	if err != nil {
		t.Fatal(err)
	}
	m.docs = agentdocs.New()
	t.Cleanup(m.docs.Close)
	m, _ = m.openTour(s.Info().ID, "brief")
	if m.viewed != model.KeyOf(wt) || m.tour == "" {
		t.Errorf("viewed %q, tour %q, status %q", m.viewed, m.tour, m.statusMsg)
	}
}
