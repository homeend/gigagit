package tui

import (
	"runtime"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/agentsession"
	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/model"
)

// startTestSession starts `sh -c script` through the process-global manager
// the TUI reads. Serial tests only (UseSessionManager is global).
func startTestSession(t *testing.T, m Model, script string) *domain.AgentSession {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sh-based")
	}
	t.Setenv("GG_TEST_SERIAL", "1") // panics in a parallel test: its sessions would show up in the others
	restore := domain.UseSessionManager(agentsession.NewManager())
	t.Cleanup(func() {
		domain.Sessions().KillAll(t.Context())
		restore()
	})
	dir := m.currentWorktree
	if dir == "" {
		dir = t.TempDir()
	}
	s, err := m.svc.StartSession(t.Context(), config.ToolCommand{Category: "session", Name: "Shell", Mode: "session", Command: script}, dir, "", 80, 20, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func waitScreen(t *testing.T, s *domain.AgentSession, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, l := range s.Screen().Lines {
			if strings.Contains(l, want) {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("screen never showed %q", want)
}

func TestOpenConsoleDocksFocused(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 120, 40
	s := startTestSession(t, m, `printf 'HELLO-CONSOLE'; sleep 5`)
	m, _ = m.openConsole(s.Info().ID)
	if m.console == nil || !m.console.focused || m.console.maximized || m.focus != panelCommits {
		t.Fatalf("console = %+v focus=%v", m.console, m.focus)
	}
	waitScreen(t, s, "HELLO-CONSOLE")
	if out := m.View(); !strings.Contains(out, "HELLO-CONSOLE") {
		t.Fatal("docked console output missing from the frame")
	}
}

func TestConsoleFollowsBoxSize(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 120, 40
	s := startTestSession(t, m, `sleep 5`)
	m, _ = m.openConsole(s.Info().ID)
	w, h := m.consoleBox()
	cols, rows := consoleInner(w, h)
	if sc := s.Screen(); sc.Cols != cols || sc.Rows != rows {
		t.Fatalf("docked emulator %dx%d, want %dx%d", sc.Cols, sc.Rows, cols, rows)
	}
	mm, _ := m.Update(tea.WindowSizeMsg{Width: 160, Height: 50})
	m = mm.(Model)
	w, h = m.consoleBox()
	cols, rows = consoleInner(w, h)
	if sc := s.Screen(); sc.Cols != cols || sc.Rows != rows {
		t.Fatalf("after resize emulator %dx%d, want %dx%d", sc.Cols, sc.Rows, cols, rows)
	}
	m.console.maximized = true
	m = m.syncConsoleSize()
	w, h = m.consoleBox()
	if w != m.layout().w {
		t.Fatalf("maximised box width %d, want full %d", w, m.layout().w)
	}
}

func TestCloseConsoleRestoresCommits(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 120, 40
	s := startTestSession(t, m, `sleep 5`)
	m = m.activateTab(panelWorktrees) // the tab the console is opened from is the one shown
	m = m.rememberLeftFocus()
	m, _ = m.openConsole(s.Info().ID)
	m = m.closeConsole()
	if m.console != nil || m.focus != panelWorktrees {
		t.Fatalf("console=%v focus=%v", m.console, m.focus)
	}
	if s.Info().State != domain.SessionRunning {
		t.Fatal("closing the console must not end the session")
	}
}

func TestReRootKeepsConsole(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 120, 40
	s := startTestSession(t, m, `sleep 5`)
	m, _ = m.openConsole(s.Info().ID)
	mm, _ := m.reRoot(m.currentWorktree)
	m = mm.(Model)
	if m.console == nil || m.console.id != s.Info().ID {
		t.Fatal("a worktree/repo switch must not close the console")
	}
}

func TestStaleConsoleRepaintDropped(t *testing.T) {
	m := loadedModel(t)
	m.console = &consoleState{id: "s9", gen: 2}
	mm, cmd := m.Update(consoleChangedMsg{id: "s9", gen: 1})
	if cmd != nil {
		t.Fatal("a stale generation must not re-arm the waiter")
	}
	_ = mm
}

func sessionSpecForTest(label, dir string) agentsession.StartSpec {
	return agentsession.StartSpec{Label: label, Repo: "elsewhere", Dir: dir, Argv: []string{"sh", "-c", "sleep 5"}, Cols: 40, Rows: 10}
}

func TestConsoleFooterAndHelp(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 160, 40
	s := startTestSession(t, m, `sleep 5`)
	m, _ = m.openConsole(s.Info().ID)
	if f, ok := m.footerOverride(); !ok || !strings.Contains(f, "ctrl+]") || !strings.Contains(f, "ctrl+\\") {
		t.Fatalf("focused footer = %q", f)
	}
	mm, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlCloseBracket})
	m = mm.(Model)
	if f, ok := m.footerOverride(); !ok || !strings.Contains(f, "[enter]") {
		t.Fatalf("unfocused footer = %q", f)
	}
	found := false
	for _, l := range helpContent() {
		if strings.HasPrefix(l.text, "ctrl+]") {
			found = true
		}
	}
	if !found {
		t.Fatal("help must document ctrl+]")
	}
}

func TestFocusedConsoleStepsOutWhenItsAgentExits(t *testing.T) {
	m := newTestModel(t)
	s := startTestSession(t, m, "sleep 0.3")
	m, _ = m.openConsole(s.Info().ID)
	m.console.maximized = true
	m, _ = m.onSessionsChanged() // seen running
	select {
	case <-s.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("session did not exit")
	}
	m, _ = m.onSessionsChanged()
	if m.console == nil || m.console.focused || m.console.maximized {
		t.Fatalf("an exited agent leaves nothing to type into: console %+v", m.console)
	}
	if !strings.Contains(m.statusMsg, "exited") {
		t.Fatalf("status %q", m.statusMsg)
	}
}

// A removed session takes its console with it: the Commits column comes back
// instead of a box saying "(agent session gone)" — in every worktree, since
// the console is not per-worktree. Focus stays where the user left it.
func TestConsoleClosesWhenItsSessionIsRemoved(t *testing.T) {
	m := newTestModel(t)
	s := startTestSession(t, m, "sleep 0.3")
	m, _ = m.openConsole(s.Info().ID)
	m, _ = m.onSessionsChanged() // seen running
	select {
	case <-s.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("session did not exit")
	}
	m, _ = m.onSessionsChanged() // exited: steps out, stays docked
	m.focus = panelWorktrees
	if m.console == nil || m.console.focused {
		t.Fatalf("precondition: an exited session stays docked, unfocused: %+v", m.console)
	}
	if err := domain.Sessions().Remove(s.Info().ID); err != nil {
		t.Fatal(err)
	}
	m, _ = m.onSessionsChanged()
	if m.console != nil {
		t.Fatalf("a removed session's console must close, got %+v", m.console)
	}
	if m.focus != panelWorktrees {
		t.Fatalf("focus moved to %v; closing an unfocused console must leave it alone", m.focus)
	}
}

func TestUnfocusedConsoleDoesNotPushItsSizeOnWindowResize(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 120, 40
	s := startTestSession(t, m, `sleep 5`)
	m, _ = m.openConsole(s.Info().ID)
	m.console.focused = false
	_ = s.Resize(100, 30) // another viewer (the web) owns the size now
	mm, _ := m.Update(tea.WindowSizeMsg{Width: 160, Height: 50})
	m = mm.(Model)
	if sc := s.Screen(); sc.Cols != 100 || sc.Rows != 30 {
		t.Fatalf("an unfocused console pushed %dx%d on window resize", sc.Cols, sc.Rows)
	}
}

func TestConsolePushesItsSizeWhenItGainsFocus(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 120, 40
	s := startTestSession(t, m, `sleep 5`)
	m, _ = m.openConsole(s.Info().ID)
	m.console.focused = false
	_ = s.Resize(100, 30)
	m.focus = panelCommits
	mm, _ := m.Update(keyMsg("enter"))
	m = mm.(Model)
	w, h := m.consoleBox()
	cols, rows := consoleInner(w, h)
	if sc := s.Screen(); !m.console.focused || sc.Cols != cols || sc.Rows != rows {
		t.Fatalf("after focus: focused=%v emulator %dx%d, want %dx%d", m.console.focused, sc.Cols, sc.Rows, cols, rows)
	}
}

// A console holds its own screen subscription and drops it when it closes;
// opening another console over it drops the first one's too.
func TestConsoleCloseCancelsItsScreenSubscription(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 120, 40
	s := startTestSession(t, m, `sleep 5`)
	base := s.SubscriberCount()
	m, _ = m.openConsole(s.Info().ID)
	if m.console == nil || m.console.cancel == nil {
		t.Fatal("an open console holds a screen subscription")
	}
	if n := s.SubscriberCount(); n != base+1 {
		t.Fatalf("subscribers after open = %d, want %d", n, base+1)
	}
	m, _ = m.openConsole(s.Info().ID) // re-open over itself: one subscription, not two
	if n := s.SubscriberCount(); n != base+1 {
		t.Fatalf("subscribers after re-open = %d, want %d", n, base+1)
	}
	m = m.closeConsole()
	if n := s.SubscriberCount(); n != base {
		t.Fatalf("subscribers after close = %d, want %d", n, base)
	}
}

// The list wait subscribes to the manager the TUI reads at ARM time (tests
// swap it): a session started after arming wakes the waiter.
func TestSessionsWaitFollowsTheCurrentManager(t *testing.T) {
	m := loadedModel(t)
	first := startTestSession(t, m, `sleep 5`) // swaps in the test manager
	cmd := m.waitSessionsCmd()
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	if _, err := domain.Sessions().Start(sessionSpecForTest("second", first.Info().Dir)); err != nil {
		t.Fatal(err)
	}
	select {
	case msg := <-done:
		if _, ok := msg.(sessionsChangedMsg); !ok {
			t.Fatalf("msg = %T", msg)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the list waiter never woke for a session on the current manager")
	}
}

// ctrl+t on a left panel fullscreens it even while an agent console is docked
// in the Commits column: the console is a right-column occupant like the
// commit list, not a surface the pin must yield to. The console hides with the
// column and comes back, at its column size, when the pin drops.
func TestFullscreenLeftPanelHidesDockedConsole(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 120, 40
	s := startTestSession(t, m, `printf '\n\n\n\n\n\nHELLO-CONSOLE'; sleep 5`) // below the selected row: its tooltip lies over the console
	m, _ = m.openConsole(s.Info().ID)
	waitScreen(t, s, "HELLO-CONSOLE")
	m = press(t, m, m.stepOutKey()) // keyboard back to gg
	m = press(t, m, "tab")          // focus a left panel
	if m.focus == panelCommits {
		t.Fatalf("tab left focus on Commits")
	}
	left := m.focus

	m = press(t, m, "ctrl+t")
	if !m.fullMaxed || m.fullMax != left || !m.fullMaxActive() {
		t.Fatalf("ctrl+t with a docked console: fullMaxed=%v fullMax=%v active=%v", m.fullMaxed, m.fullMax, m.fullMaxActive())
	}
	if m.console == nil {
		t.Fatal("the pin must hide the console, not close it")
	}
	if g := m.layout(); g.boxH[panelCommits] != 0 || g.leftW != g.w {
		t.Fatalf("pinned layout: commits box %d, leftW %d of %d", g.boxH[panelCommits], g.leftW, g.w)
	}
	if out := m.View(); strings.Contains(out, "HELLO-CONSOLE") {
		t.Fatal("a fullscreen left panel still painted the console")
	}
	if !m.console.focused && m.focus != left {
		t.Fatalf("focus drifted to %v", m.focus)
	}

	m = press(t, m, "ctrl+t")
	if m.fullMaxed {
		t.Fatal("second ctrl+t must drop the pin")
	}
	if out := m.View(); !strings.Contains(out, "HELLO-CONSOLE") {
		t.Fatal("console missing after the pin dropped")
	}
	w, h := m.consoleBox()
	cols, rows := consoleInner(w, h)
	if sc := s.Screen(); sc.Cols != cols || sc.Rows != rows {
		t.Fatalf("emulator %dx%d after the round trip, want the column size %dx%d", sc.Cols, sc.Rows, cols, rows)
	}
}

// Opening a console while a panel is pinned fullscreen shows it maximised
// (the pin is a full-screen return point) and closing it brings the pin back.
func TestOpenConsoleOverPinShowsFullAndRestoresPin(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 120, 40
	s := startTestSession(t, m, `sleep 5`)
	m.focus = panelBranches
	m = press(t, m, "ctrl+t")
	if !m.fullMaxActive() {
		t.Fatal("baseline: Branches should be fullscreen")
	}
	m, _ = m.openConsole(s.Info().ID)
	if m.fullMaxed || !m.console.focused || !m.console.maximized || m.focus != panelCommits {
		t.Fatalf("after open: fullMaxed=%v console=%+v focus=%v", m.fullMaxed, m.console, m.focus)
	}
	w, h := m.consoleBox()
	cols, rows := consoleInner(w, h)
	if sc := s.Screen(); sc.Cols != cols || sc.Rows != rows {
		t.Fatalf("emulator %dx%d, want the body %dx%d", sc.Cols, sc.Rows, cols, rows)
	}
	m = m.closeConsole()
	if !m.fullMaxActive() || m.fullMax != panelBranches || m.focus != panelBranches {
		t.Fatalf("after close: pin=%v/%v focus=%v", m.fullMaxed, m.fullMax, m.focus)
	}
}

// branchUnderConsole is a model with a docked, unbound console over the
// Commits column and the Branches cursor on a branch row.
func branchUnderConsole(t *testing.T) (Model, *domain.AgentSession) {
	t.Helper()
	m := loadedModel(t)
	m.width, m.height = 120, 40
	s := startTestSession(t, m, `sleep 5`)
	m, _ = m.openConsole(s.Info().ID)
	mm, _ := m.Update(ctrlBracket()) // step out: docked, unfocused
	m = mm.(Model)
	m = m.activateTab(panelBranches)
	m.sel[panelBranches] = 0
	if _, ok := m.selectedBranch(); !ok {
		t.Fatal("fixture: the cursor must sit on a branch row")
	}
	return m, s
}

// Enter on a branch row (and its . menu twin) shows the Commits list on the
// branch's tip: a docked console covering the list is hidden, its session
// runs on. Enter on the session's own row brings it back.
func TestBranchEnterHidesDockedConsole(t *testing.T) {
	for _, how := range []string{"enter", "menu"} {
		t.Run(how, func(t *testing.T) {
			m, s := branchUnderConsole(t)
			b, _ := m.selectedBranch()
			m.sel[panelCommits] = -1 // prove the jump moves the cursor
			if how == "enter" {
				mm, _ := m.Update(keyMsg("enter"))
				m = mm.(Model)
			} else {
				m = runActionRow(t, m, "commits-goto-tip")
			}
			if m.console != nil {
				t.Fatalf("console = %+v, want hidden", m.console)
			}
			if s.Info().State != domain.SessionRunning {
				t.Fatal("the session must keep running")
			}
			c, ok := m.commitAtUnified(m.commitSelUnified())
			if m.focus != panelCommits || !ok || !commitIsHash(c, b.Hash) {
				t.Fatalf("focus=%v commit=%q, want Commits on %q", m.focus, c.Hash, b.Hash)
			}
			m = m.activateTab(panelBranches).selectSessionRow(s.Info().ID)
			mm, _ := m.Update(keyMsg("enter"))
			m = mm.(Model)
			if m.console == nil || m.console.id != s.Info().ID || !m.console.focused {
				t.Fatalf("console = %+v, want the session's, bound", m.console)
			}
		})
	}
}

// A tip outside the loaded commits is searched for in view: the console is
// hidden when the search starts, not only once it lands.
func TestBranchEnterOnUnloadedTipHidesConsole(t *testing.T) {
	m, _ := branchUnderConsole(t)
	b, _ := m.selectedBranch()
	for i := range m.branches {
		if m.branches[i].Name == b.Name {
			m.branches[i].Hash = "feedfacefeed"
		}
	}
	mm, _ := m.Update(keyMsg("enter"))
	m = mm.(Model)
	if m.console != nil {
		t.Fatalf("console = %+v, want hidden", m.console)
	}
	if m.eager.query != "feedfacefeed" {
		t.Fatalf("eager = %+v, want a search for the tip", m.eager)
	}
}

// A full-screen view the console was shown over must not come back on top of
// the Commits list the user asked for: it is put aside, for alt+q.
func TestBranchEnterPutsAsideTheViewUnderTheConsole(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 120, 40
	s := startTestSession(t, m, `sleep 5`)
	h := newHistoryView(navContext{path: "a.txt"})
	m = m.pushLayer(h)
	m, _ = m.openConsole(s.Info().ID)
	m = m.unbindToSessionRow() // alt+b: docks it, the Branches tab has the keys
	m.sel[panelBranches] = 0
	mm, _ := m.Update(keyMsg("enter"))
	m = mm.(Model)
	if m.console != nil || m.topLayer() != nil || m.focus != panelCommits {
		t.Fatalf("console=%v top=%T focus=%v, want the bare Commits list", m.console != nil, m.topLayer(), m.focus)
	}
	mm, _ = m.Update(keyMsg("alt+q"))
	m = mm.(Model)
	if m.topLayer() != layer(h) {
		t.Fatalf("top = %T, want the history view back on alt+q", m.topLayer())
	}
}

// ctrl+g on a branch row is asked to SHOW the soloed feed, which a docked
// console covers: the console steps aside (the session runs on) and the
// reload's landing focuses Commits on the tip, as it does with no console.
func TestBranchCtrlGHidesDockedConsole(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 120, 40
	s := startTestSession(t, m, `sleep 5`)
	m, _ = m.openConsole(s.Info().ID)
	mm, _ := m.Update(ctrlBracket()) // step out: docked, unfocused
	m = mm.(Model)
	m = m.activateTab(panelBranches)
	m.sel[panelBranches] = 0
	b, ok := m.selectedBranch()
	if !ok {
		t.Fatal("fixture: the cursor must sit on a branch row")
	}
	mm, _ = m.Update(keyMsg("ctrl+g"))
	m = mm.(Model)
	if m.console != nil {
		t.Fatalf("console = %+v, want hidden", m.console)
	}
	if s.Info().State != domain.SessionRunning {
		t.Fatal("the session must keep running")
	}
	if m.pendingGotoTip != b.Hash {
		t.Fatalf("pendingGotoTip = %q, want %q", m.pendingGotoTip, b.Hash)
	}
	mm, _ = m.Update(commitsReloadedMsg{gen: m.feed.Gen(), state: domain.FeedState{Commits: []model.Commit{
		{Hash: "b0aaaaaaaaaa", Subject: "base"},
		{Hash: b.Hash, Subject: "tip"},
	}}})
	m = mm.(Model)
	if m.focus != panelCommits || m.sel[panelCommits] != 1 {
		t.Fatalf("focus=%v sel=%d, want panelCommits/1 (the tip row)", m.focus, m.sel[panelCommits])
	}
}

// The step-out key pressed twice puts the console in the background: the
// first press unfocuses it, the second closes it as esc does.
func TestStepOutKeyTwiceClosesConsole(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 160, 40
	s := startTestSession(t, m, `sleep 5`)
	m, _ = m.openConsole(s.Info().ID)
	mm, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlCloseBracket})
	m = mm.(Model)
	if m.console == nil || m.console.focused {
		t.Fatalf("first press must only step out, console = %+v", m.console)
	}
	if f, ok := m.footerOverride(); !ok || !strings.Contains(f, "[esc/ctrl+]] close") {
		t.Fatalf("unfocused footer = %q", f)
	}
	mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlCloseBracket})
	m = mm.(Model)
	if m.console != nil {
		t.Fatal("second press must close the console")
	}
	if s.Info().State != domain.SessionRunning {
		t.Fatal("closing the console must not end the session")
	}
}

// An exited agent leaves nothing to type into: its docked console offers
// [x] close, which removes the session and gives the Commits column back. On
// a running agent x is an ordinary key (the console swallows it) and the
// title and footer keep [enter] type.
func TestExitedConsoleClosesOnX(t *testing.T) {
	m := newTestModel(t)
	s := startTestSession(t, m, "sleep 0.3")
	m, _ = m.openConsole(s.Info().ID)
	m.console.focused = false
	m.focus = panelCommits
	m, _ = m.onSessionsChanged() // seen running
	if strings.Contains(m.footerLine(), "[x] close") || strings.Contains(consoleTitle(s.Info(), false, false), "[x] close") {
		t.Fatalf("a running console must not offer [x] close: %q", m.footerLine())
	}
	mm, _ := m.Update(keyMsg("x"))
	m = mm.(Model)
	if m.console == nil {
		t.Fatal("x closed a RUNNING agent's console")
	}
	if _, ok := domain.Sessions().Get(s.Info().ID); !ok {
		t.Fatal("x removed a RUNNING session")
	}

	select {
	case <-s.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("session did not exit")
	}
	m, _ = m.onSessionsChanged()
	if !strings.Contains(m.footerLine(), "[x] close") {
		t.Fatalf("footer must advertise [x] close on an exited console: %q", m.footerLine())
	}
	if title := consoleTitle(s.Info(), false, false); !strings.Contains(title, "[x] close") || strings.Contains(title, "[enter] type") {
		t.Fatalf("exited title hints: %q", title)
	}
	mm, _ = m.Update(keyMsg("x"))
	m = mm.(Model)
	if m.console != nil {
		t.Fatalf("x must close an exited console, got %+v", m.console)
	}
	if _, ok := domain.Sessions().Get(s.Info().ID); ok {
		t.Fatal("x must remove the exited session")
	}
}

// X on a running agent's unfocused console is the session row's X: confirm
// (Cancel by default), then kill the agent and remove it; the list change
// closes the console. The title and footer advertise it.
func TestUnfocusedRunningConsoleKillRemovesOnX(t *testing.T) {
	m := newTestModel(t)
	s := startTestSession(t, m, "sleep 30")
	m, _ = m.openConsole(s.Info().ID)
	m.console.focused = false
	m.focus = panelCommits
	m, _ = m.onSessionsChanged()
	if !strings.Contains(m.footerLine(), "[X] kill+remove") || !strings.Contains(consoleTitle(s.Info(), false, false), "[X] kill+remove") {
		t.Fatalf("a running unfocused console must offer [X] kill+remove: footer %q title %q", m.footerLine(), consoleTitle(s.Info(), false, false))
	}
	mm, _ := m.Update(keyMsg("X"))
	m = mm.(Model)
	if m.modal == nil || m.modal.req.ID != "session-kill-remove" || m.modal.req.Options[m.modal.sel] != "Cancel" {
		t.Fatalf("X must confirm (Cancel by default), modal = %+v", m.modal)
	}
	mm, _ = m.Update(keyMsg("esc"))
	m = mm.(Model)
	if m.modal != nil || m.console == nil || s.Info().State != domain.SessionRunning {
		t.Fatal("esc on the confirm must leave the agent running and its console docked")
	}
	mm, _ = m.Update(keyMsg("X"))
	m = mm.(Model)
	mm, _ = m.Update(keyMsg("up")) // Kill
	m = mm.(Model)
	mm, _ = m.Update(keyMsg("enter"))
	m = mm.(Model)
	select {
	case <-s.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("X did not kill the agent")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, ok := domain.Sessions().Get(s.Info().ID); !ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("X did not remove the killed session")
		}
		time.Sleep(10 * time.Millisecond)
	}
	m, _ = m.onSessionsChanged()
	if m.console != nil {
		t.Fatalf("the removed session's console is still docked: %+v", m.console)
	}
}

// The . menu's Solo this branch is ctrl+g without the jump: it too asks to
// see the soloed feed, so a docked console steps aside (the session runs on)
// and focus stays on the branch row.
func TestBranchMenuSoloHidesDockedConsole(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 120, 40
	s := startTestSession(t, m, `sleep 5`)
	m, _ = m.openConsole(s.Info().ID)
	mm, _ := m.Update(ctrlBracket()) // step out: docked, unfocused
	m = mm.(Model)
	m = m.activateTab(panelBranches)
	m.sel[panelBranches] = 0
	b, ok := m.selectedBranch()
	if !ok {
		t.Fatal("fixture: the cursor must sit on a branch row")
	}
	m = runActionRow(t, m, "commits-solo")
	if m.console != nil {
		t.Fatalf("console = %+v, want hidden", m.console)
	}
	if s.Info().State != domain.SessionRunning {
		t.Fatal("the session must keep running")
	}
	if len(m.commitScopeBranches) != 1 || m.commitScopeBranches[0] != b.Name {
		t.Fatalf("scope = %v, want [%s]", m.commitScopeBranches, b.Name)
	}
	if m.focus != panelBranches {
		t.Fatalf("focus = %v, want panelBranches", m.focus)
	}
}
