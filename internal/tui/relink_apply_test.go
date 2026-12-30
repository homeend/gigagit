package tui

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/agentsession"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/workspace"
)

// addTestNote stores a note on the tip of the repository at dir.
func addTestNote(t *testing.T, svc *domain.Service, dir string) {
	t.Helper()
	domain.NotesDisabled = false // process-global: these tests are serial
	t.Cleanup(func() { domain.NotesDisabled = true })
	out, err := exec.Command("git", "-C", dir, "log", "-1", "--format=%H", "--name-only").Output()
	if err != nil {
		t.Fatal(err)
	}
	f := strings.Fields(string(out))
	if _, err := svc.NoteAdd(t.Context(), model.Note{
		Address: model.FileAddress{State: model.StateCommitted, Commit: f[0], Path: f[1]},
		Side:    model.NoteSideNew, Range: [2]int{1, 1}, Summary: "keep me",
	}); err != nil {
		t.Fatalf("NoteAdd: %v", err)
	}
}

func noteTotal(t *testing.T, svc *domain.Service) int {
	t.Helper()
	ns, err := svc.NoteAddresses(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return len(ns)
}

// reconnect answers the question with its default and lands everything.
func reconnect(t *testing.T, m Model, old string) Model {
	t.Helper()
	m, cmd := m.openRelink(old)
	m = settleWorkspace(t, m, cmd)
	if p := relinkTop(t, m); p.state != relinkAsking {
		t.Fatalf("popup = %+v", p)
	}
	m, cmd = wsPress(t, m, "enter")
	if p := relinkTop(t, m); p.state != relinkRunning {
		t.Fatalf("not running: %+v", p)
	}
	m, _ = wsPress(t, m, "esc")
	relinkTop(t, m) // esc cannot leave half-moved data
	return settleWorkspace(t, m, cmd)
}

func TestRelinkSleepingMember(t *testing.T) {
	m, b, moved := relinkModel(t)
	old := b.mainPath
	home := m.liveRepo()
	m = onMissing(t, m)
	m = reconnect(t, m, old)
	if at := m.sel[panelWorktrees]; at != 3 {
		t.Fatalf("the cursor is on row %d", at)
	}
	if m.topLayer() != nil {
		t.Fatalf("a clean reconnect leaves %T", m.topLayer())
	}
	if len(m.ws.members) != 2 || m.liveRepo() != home || m.ws.members[0] != home {
		t.Fatalf("members = %d, live moved: %v", len(m.ws.members), m.liveRepo() != home)
	}
	nb := m.ws.members[1]
	if !model.SamePath(nb.mainPath, moved) || nb.away() || !nb.loaded || len(nb.branches) == 0 {
		t.Fatalf("member = %q away %v loaded %v", nb.mainPath, nb.away(), nb.loaded)
	}
	if len(missingNotices(m)) != 0 || !strings.Contains(m.statusMsg, filepath.Base(moved)) {
		t.Fatalf("notices %d, status %q", len(missingNotices(m)), m.statusMsg)
	}
	if ws := workspace.Load(m.workspacesPath()); !model.SamePath(ws[0].Repos[1], moved) {
		t.Fatalf("on disk: %+v", ws)
	}
}

// Another gg reconnected it first: this one still shows it missing, finds it
// all the same and follows.
func TestRelinkAfterAnotherGG(t *testing.T) {
	m, b, moved := relinkModel(t)
	if _, err := domain.RelinkRepository(t.Context(), domain.RelinkRequest{OldMain: b.mainPath, NewMain: moved, ReposState: m.statePath}, nil); err != nil {
		t.Fatal(err)
	}
	m = reconnect(t, onMissing(t, m), b.mainPath)
	if nb := m.ws.members[1]; m.topLayer() != nil || len(m.ws.members) != 2 || !model.SamePath(nb.mainPath, moved) || nb.away() {
		t.Fatalf("top %T, members %d, second %q", m.topLayer(), len(m.ws.members), nb.mainPath)
	}
}

// Serial: installs a process-global session manager.
func TestRelinkLiveRepoKeepsSession(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh-based; Windows refuses to rename a folder a session runs in")
	}
	restore := domain.UseSessionManager(agentsession.NewManager())
	t.Cleanup(func() { domain.Sessions().KillAll(t.Context()); restore() })
	m, b, moved := relinkModel(t)
	old := b.mainPath
	if err := os.Rename(moved, old); err != nil {
		t.Fatal(err)
	}
	m = landAway(t, m, m.awayCheckCmd())
	id := startSessionIn(t, m, old, "claude")
	s, _ := domain.Sessions().Get(id)
	pid := s.PID()
	nm, ok := m.switchRepo(b, "", true)
	if !ok {
		t.Fatalf("no switch: %q", nm.statusMsg)
	}
	nm, adopt := nm.adoptView() // gg's own place is in it too
	m = settleWorkspace(t, nm, adopt)
	if err := os.Rename(old, moved); err != nil {
		t.Fatal(err)
	}
	m = landAway(t, m, m.awayCheckCmd(b))
	if !b.gone {
		t.Fatal("not noticed")
	}
	m = reconnect(t, m, old)
	if m.ws == nil || m.topLayer() != nil {
		t.Fatalf("ws %v, top %T (%q)", m.ws != nil, m.topLayer(), m.statusMsg)
	}
	if !model.SamePath(m.liveRepo().mainPath, moved) || !model.SamePath(m.homeWorktree(), moved) {
		t.Fatalf("on screen %q, home %q", m.liveRepo().mainPath, m.homeWorktree())
	}
	if len(m.branches) == 0 || len(missingNotices(m)) != 0 {
		t.Fatalf("branches %d notices %d", len(m.branches), len(missingNotices(m)))
	}
	info := s.Info()
	if s.PID() != pid || info.State != domain.SessionRunning || !model.SamePath(info.Dir, moved) {
		t.Fatalf("session = %+v", info)
	}
	if r, ok := m.memberAt(info.Dir); !ok || r != m.liveRepo() {
		t.Fatal("the session has no home")
	}
}

func TestRelinkOutsideWorkspace(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 160, 50
	m = withWorkspacesFile(t, m, nil)
	r := m.liveRepo()
	m.svc.EnsureRepoID(t.Context())
	addTestNote(t, m.svc, r.mainPath)
	old, moved := r.mainPath, r.mainPath+"-renamed"
	if err := os.Rename(old, moved); err != nil {
		t.Fatal(err)
	}
	m = landAway(t, m, m.awayCheckCmd(r))
	m = reconnect(t, m, old)
	if !model.SamePath(m.switchTarget, moved) || m.liveRepo() == nil || !model.SamePath(m.liveRepo().mainPath, moved) {
		t.Fatalf("at %q", m.switchTarget)
	}
	if n := noteTotal(t, m.svc); n != 1 || len(missingNotices(m)) != 0 {
		t.Fatalf("notes = %d, notices %+v", n, m.notices)
	}
}

// The user added the renamed folder by hand first: the workspace holds both.
func TestRelinkMergedMembers(t *testing.T) {
	m, b, moved := relinkModel(t)
	old := b.mainPath
	ws, err := workspace.Edit(m.workspacesPath(), "shop", func(e *workspace.Entry) { e.Add(moved) })
	if err != nil {
		t.Fatal(err)
	}
	nm, cmd := m.reopenWorkspace(ws[0])
	m = settleWorkspace(t, nm, cmd)
	if len(m.ws.members) != 3 {
		t.Fatalf("members = %d", len(m.ws.members))
	}
	m = reconnect(t, m, old)
	if len(m.ws.members) != 2 || !model.SamePath(m.ws.members[1].mainPath, moved) || !m.ws.members[1].loaded {
		t.Fatalf("members = %d", len(m.ws.members))
	}
}

// Reconnected from the warning on the repository itself: its notes are
// there without a restart.
func TestRelinkMovedFromReadd(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 160, 50
	m = withWorkspacesFile(t, m, nil)
	r := m.liveRepo()
	m.svc.EnsureRepoID(t.Context())
	addTestNote(t, m.svc, r.mainPath)
	old, moved := r.mainPath, r.mainPath+"-renamed"
	if err := os.Rename(old, moved); err != nil {
		t.Fatal(err)
	}
	tm, cmd := m.reRoot(moved)
	m = settleWorkspace(t, tm.(Model), cmd)
	if m.repoHealth.MovedFrom == "" || noteTotal(t, m.svc) != 0 {
		t.Fatalf("moved from %q, notes %d", m.repoHealth.MovedFrom, noteTotal(t, m.svc))
	}
	m, cmd = m.openRelinkHere(m.repoHealth.MovedFrom)
	m = settleWorkspace(t, m, cmd)
	m, cmd = wsPress(t, m, "enter")
	m = settleWorkspace(t, m, cmd)
	if n := noteTotal(t, m.svc); n != 1 || m.repoHealth.MovedFrom != "" {
		t.Fatalf("notes %d, moved from %q, status %q", n, m.repoHealth.MovedFrom, m.statusMsg)
	}
	for _, n := range m.notices {
		if n.id == noticeMovedFrom {
			t.Fatal("the warning stays")
		}
	}
}

// What stayed behind is listed; nothing is hidden behind "done".
func TestRelinkListsWhatStayed(t *testing.T) {
	m, b, moved := relinkModel(t)
	if err := os.WriteFile(filepath.Join(moved, ".gitmodules"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	m = reconnect(t, m, b.mainPath)
	p := relinkTop(t, m)
	if p.state != relinkReported || !strings.Contains(m.View(), "submodules") {
		t.Fatalf("popup = %+v\n%s", p, m.View())
	}
	m, _ = wsPress(t, m, "enter")
	if m.topLayer() != nil {
		t.Fatalf("top = %T", m.topLayer())
	}
}
