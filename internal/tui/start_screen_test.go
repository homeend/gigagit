package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/repos"
)

func startKey(k string) tea.KeyMsg {
	switch k {
	case "enter":
		return keyType(tea.KeyEnter)
	case "esc":
		return keyType(tea.KeyEsc)
	case "ctrl+c":
		return keyType(tea.KeyCtrlC)
	case "up":
		return keyType(tea.KeyUp)
	case "down":
		return keyType(tea.KeyDown)
	case "left":
		return keyType(tea.KeyLeft)
	case "bspace":
		return keyType(tea.KeyBackspace)
	case "end":
		return keyType(tea.KeyEnd)
	}
	return keyRunes(k)
}

// startPress feeds one key and returns the command without running it.
func startPress(s startScreen, k string) (startScreen, tea.Cmd) {
	u, cmd := s.Update(startKey(k))
	return u.(startScreen), cmd
}

// startDrive feeds keys, running every command to its end; quit reports a
// tea.Quit on the way.
func startDrive(t *testing.T, s startScreen, keys ...string) (_ startScreen, quit bool) {
	t.Helper()
	for _, k := range keys {
		var cmd tea.Cmd
		s, cmd = startPress(s, k)
		for cmd != nil {
			msg := cmd()
			if _, ok := msg.(tea.QuitMsg); ok {
				return s, true
			}
			var u tea.Model
			u, cmd = s.Update(msg)
			s = u.(startScreen)
		}
	}
	return s, false
}

func startText(s startScreen) string { return ansi.Strip(s.View()) }

func startWith(t *testing.T, dir string, repoDirs ...string) startScreen {
	t.Helper()
	state := filepath.Join(t.TempDir(), "repos.toml")
	at := time.Now().Add(-time.Hour)
	for i, r := range repoDirs { // the last one is the newest
		if err := repos.Touch(state, r, "", at.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	return newStartScreen(StartOptions{Dir: dir, StatePath: state})
}

func startTop(t *testing.T, dir string) string {
	t.Helper()
	return filepath.Clean(gitOut(t, dir, "rev-parse", "--show-toplevel"))
}

func wantChosen(t *testing.T, s startScreen, quit bool, want string) {
	t.Helper()
	if !quit || s.chosen != want {
		t.Fatalf("chosen = %q (quit %v), want %q\n%s", s.chosen, quit, want, startText(s))
	}
}

func wantNoChoice(t *testing.T, s startScreen, quit bool, page startPage) {
	t.Helper()
	if quit || s.chosen != "" || s.page != page {
		t.Fatalf("quit %v, chosen %q, page %v; want page %v and no choice\n%s", quit, s.chosen, s.page, page, startText(s))
	}
}

func TestStartMenuRows(t *testing.T) {
	t.Parallel()
	repo, _ := newRepoDir(t)
	out := startText(startWith(t, t.TempDir(), repo))
	at := -1
	for _, row := range []string{"Open a repository", "Open recent", "Open a path", "Explore folders", "Quit"} {
		i := strings.Index(out, row)
		if i <= at {
			t.Fatalf("%q missing or out of order:\n%s", row, out)
		}
		at = i
	}
	if strings.Contains(out, "not a git repository") || strings.Contains(out, filepath.Base(repo)) {
		t.Fatalf("the menu must show neither the reason nor a repository:\n%s", out)
	}
}

func TestStartMenuQuits(t *testing.T) {
	t.Parallel()
	for _, keys := range [][]string{{"q"}, {"esc"}, {"ctrl+c"}, {"down", "down", "down", "enter"}} {
		s, quit := startDrive(t, startWith(t, t.TempDir()), keys...)
		if !quit || s.chosen != "" {
			t.Errorf("%v: quit %v, chosen %q", keys, quit, s.chosen)
		}
	}
}

func TestStartRecentListsNewestFirst(t *testing.T) {
	t.Parallel()
	older, _ := newRepoDir(t)
	newer, _ := newRepoDir(t)
	gone := filepath.Join(t.TempDir(), "gone-repo")
	if err := os.Mkdir(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	s := startWith(t, t.TempDir(), older, newer, gone)
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	u, _ := s.Update(tea.WindowSizeMsg{Width: 200, Height: 30})
	s, quit := startDrive(t, u.(startScreen), "enter")
	wantNoChoice(t, s, quit, startRecent)
	out := startText(s)
	if n, o := strings.Index(out, newer), strings.Index(out, older); n < 0 || o < n {
		t.Fatalf("want newest first:\n%s", out)
	}
	if strings.Contains(out, "gone-repo") {
		t.Fatalf("a removed folder is listed:\n%s", out)
	}
	s, quit = startDrive(t, s, "enter")
	wantChosen(t, s, quit, startTop(t, newer))
}

func TestStartRecentEmpty(t *testing.T) {
	t.Parallel()
	s, quit := startDrive(t, startWith(t, t.TempDir()), "enter", "enter")
	wantNoChoice(t, s, quit, startRecent)
	if !strings.Contains(startText(s), "No known repositories yet") {
		t.Fatal(startText(s))
	}
	s, quit = startDrive(t, s, "esc")
	wantNoChoice(t, s, quit, startMenu)
	if s.menuSel != 0 {
		t.Fatalf("cursor on %d, want Open recent", s.menuSel)
	}
}

func TestStartRecentFilter(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	mk := func(name string) string {
		src, _ := newRepoDir(t)
		dst := filepath.Join(base, name)
		if err := os.Rename(src, dst); err != nil {
			t.Fatal(err)
		}
		return dst
	}
	jk, other := mk("jk-one"), mk("other")
	s := startWith(t, t.TempDir(), jk, other)
	s, quit := startDrive(t, s, "enter", "/", "j", "k", "enter") // enter locks
	wantNoChoice(t, s, quit, startRecent)
	if out := startText(s); !strings.Contains(out, "jk-one") || strings.Contains(out, "other") {
		t.Fatalf("filter jk:\n%s", out)
	}
	opened, quit := startDrive(t, s, "enter")
	wantChosen(t, opened, quit, startTop(t, jk))

	s, quit = startDrive(t, s, "esc") // clears
	wantNoChoice(t, s, quit, startRecent)
	if !strings.Contains(startText(s), "other") {
		t.Fatalf("esc must clear the filter:\n%s", startText(s))
	}
	s, quit = startDrive(t, s, "esc")
	wantNoChoice(t, s, quit, startMenu)
}

func TestStartRecentNoLongerRepository(t *testing.T) {
	t.Parallel()
	repo, _ := newRepoDir(t)
	s := startWith(t, t.TempDir(), repo)
	if err := os.RemoveAll(filepath.Join(repo, ".git")); err != nil {
		t.Fatal(err)
	}
	u, _ := s.Update(tea.WindowSizeMsg{Width: 200, Height: 30})
	s, quit := startDrive(t, u.(startScreen), "enter", "enter")
	wantNoChoice(t, s, quit, startRecent)
	out := startText(s)
	if !strings.Contains(out, "not a git repository: "+repo) || strings.Count(out, repo) != 2 {
		t.Fatalf("want the error and the row:\n%s", out)
	}
}

func TestStartPathOpens(t *testing.T) {
	t.Parallel()
	src, _ := newRepoDir(t)
	base := t.TempDir()
	repo := filepath.Join(base, "my repo")
	if err := os.Rename(src, repo); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(repo, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, typed := range []string{repo, sub, "my repo", filepath.Join("my repo", "sub")} {
		s, quit := startDrive(t, startWith(t, base), "down", "enter", typed, "enter")
		wantChosen(t, s, quit, startTop(t, repo))
	}
}

func TestStartPathError(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	if err := os.Mkdir(filepath.Join(base, "plain"), 0o755); err != nil {
		t.Fatal(err)
	}
	for typed, want := range map[string]string{
		"nope":  "no such folder: nope",
		"plain": "not a git repository: plain",
	} {
		s, quit := startDrive(t, startWith(t, base), "down", "enter", typed, "enter")
		wantNoChoice(t, s, quit, startPath)
		if out := startText(s); !strings.Contains(out, want) || s.input.Value() != typed {
			t.Fatalf("want %q and the text kept:\n%s", want, out)
		}
		s, _ = startDrive(t, s, "x")
		if strings.Contains(startText(s), want) {
			t.Fatal("typing must clear the error")
		}
	}
}

func TestStartLateResolveIgnored(t *testing.T) {
	t.Parallel()
	repo, _ := newRepoDir(t)
	s, _ := startDrive(t, startWith(t, t.TempDir(), repo), "enter")
	s, cmd := startPress(s, "enter")
	s, _ = startDrive(t, s, "esc")
	u, after := s.Update(cmd())
	s = u.(startScreen)
	wantNoChoice(t, s, after != nil, startMenu)
}

func TestStartNarrowWide(t *testing.T) {
	t.Parallel()
	repo, _ := newRepoDir(t)
	for _, keys := range [][]string{nil, {"enter"}, {"down", "enter", strings.Repeat("long/", 30)}, {"down", "down", "enter"}} {
		s, _ := startDrive(t, startWith(t, t.TempDir(), repo), keys...)
		for _, sz := range []tea.WindowSizeMsg{{Width: 30, Height: 8}, {Width: 60, Height: 12}, {Width: 120, Height: 40}} {
			u, _ := s.Update(sz)
			checkStartFits(t, startText(u.(startScreen)), sz.Width, sz.Height)
		}
	}
}

// startBox is where the window's frame stands on the screen.
func startBox(t *testing.T, out string) (left, top, right, bottom int) {
	t.Helper()
	top = -1
	for y, l := range strings.Split(out, "\n") {
		if i := strings.Index(l, "╔"); i >= 0 {
			left, top, right = i, y, lipgloss.Width(strings.TrimRight(l, " "))-1
		}
		if strings.Contains(l, "╝") {
			bottom = y
		}
	}
	if top < 0 || bottom <= top {
		t.Fatalf("no window frame:\n%s", out)
	}
	return left, top, right, bottom
}

func TestStartWindowCentredAndStill(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	mkdirs(t, base, "aaa/x", "bbb", "ccc")
	const w, h = 100, 40
	at := func(keys ...string) [4]int {
		u, _ := startWith(t, base).Update(tea.WindowSizeMsg{Width: w, Height: h})
		s, _ := startDrive(t, u.(startScreen), keys...)
		out := startText(s)
		l, tp, r, b := startBox(t, out)
		if d := l - (w - 1 - r); d < -1 || d > 1 {
			t.Errorf("%v: not centred across: %d left, %d right\n%s", keys, l, w-1-r, out)
		}
		if d := tp - (h - 1 - b); d < -1 || d > 1 {
			t.Errorf("%v: not centred down: %d above, %d below\n%s", keys, tp, h-1-b, out)
		}
		return [4]int{l, tp, r, b}
	}
	at()
	list := at("down", "down", "enter")
	for _, keys := range [][]string{
		{"enter"}, // the empty recent list
		{"down", "down", "enter", "down", "enter"},
		{"down", "down", "enter", "/", "z"},
	} {
		if got := at(keys...); got != list {
			t.Errorf("%v: the window moved: %v, was %v", keys, got, list)
		}
	}
	if ok, bad := at("down", "enter"), at("down", "enter", "nope", "enter"); ok != bad {
		t.Errorf("an error moved the path window: %v, was %v", bad, ok)
	}
}

// A CJK character takes two columns: the path field must neither spill nor be
// cut through its colour codes.
func TestStartPathWideCharacters(t *testing.T) {
	t.Parallel()
	for _, typed := range []string{"~/ドキュメント/x", strings.Repeat("資料/", 40) + "終"} {
		s, _ := startDrive(t, startWith(t, t.TempDir()), "down", "enter", typed)
		u, _ := s.Update(tea.WindowSizeMsg{Width: 41, Height: 20})
		out := startText(u.(startScreen))
		checkStartFits(t, out, 41, 20)
		if strings.Contains(out, "…") || !strings.Contains(out, typed[len(typed)-1:]) {
			t.Fatalf("the field is cut:\n%s", out)
		}
	}
}

func TestStartPathHome(t *testing.T) {
	repo, _ := newRepoDir(t)
	t.Setenv("HOME", filepath.Dir(repo))
	t.Setenv("USERPROFILE", filepath.Dir(repo))
	s, quit := startDrive(t, startWith(t, t.TempDir()), "down", "enter", "~/"+filepath.Base(repo), "enter")
	wantChosen(t, s, quit, startTop(t, repo))
}

// The registry is read by a command: a folder on a dead mount must not hold
// the keys, ctrl+c among them.
func TestStartRecentLoadsOffThread(t *testing.T) {
	t.Parallel()
	repo, _ := newRepoDir(t)
	s, cmd := startPress(startWith(t, t.TempDir(), repo), "enter")
	if cmd == nil || len(s.recent) != 0 || strings.Contains(startText(s), "No known") {
		t.Fatalf("want a pending read:\n%s", startText(s))
	}
	s, _ = startDrive(t, s, "esc")
	u, _ := s.Update(cmd())
	if s = u.(startScreen); s.page != startMenu || len(s.recent) != 0 {
		t.Fatal("a late list must change nothing")
	}
}

func TestApplyStartConfig(t *testing.T) {
	prev := activeTheme()
	defer func() { setTheme(prev); _ = i18n.SetLanguage("", "") }()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := config.DefaultGlobalPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[ui]\ntheme = \"light\"\nlanguage = \"ru\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	applyStartConfig()
	if out := startText(startWith(t, dir)); activeTheme().Name != "light" || !strings.Contains(out, "Обзор папок") {
		t.Fatalf("theme %q:\n%s", activeTheme().Name, out)
	}
}

func checkStartFits(t *testing.T, out string, w, h int) {
	t.Helper()
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) > h {
		t.Fatalf("%d lines in a %d-line terminal:\n%s", len(lines), h, out)
	}
	for _, l := range lines {
		if lipgloss.Width(l) > w {
			t.Fatalf("line wider than %d: %q", w, l)
		}
	}
}
