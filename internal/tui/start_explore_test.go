package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func mkdirs(t *testing.T, base string, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.MkdirAll(filepath.Join(base, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// exploreAt opens Explore folders in dir, on a terminal wide enough for paths.
func exploreAt(t *testing.T, dir string, keys ...string) (startScreen, bool) {
	t.Helper()
	u, _ := startWith(t, dir).Update(tea.WindowSizeMsg{Width: 200, Height: 40})
	return startDrive(t, u.(startScreen), append([]string{"down", "down", "enter"}, keys...)...)
}

func TestReadStartDirs(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	mkdirs(t, base, "Beta", "alpha", ".hid", "repo/.git", "linked")
	for _, f := range []string{"file.txt", "linked/.git"} {
		if err := os.WriteFile(filepath.Join(base, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{".hid", "alpha", "Beta", "linked*", "repo*"}
	if runtime.GOOS != "windows" { // links need a privilege there
		_ = os.Symlink(filepath.Join(base, "alpha"), filepath.Join(base, "zlink"))
		_ = os.Symlink(filepath.Join(base, "missing"), filepath.Join(base, "zbroken"))
		want = append(want, "zlink")
	}
	dirs, err := readStartDirs(base)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range dirs {
		n := d.name
		if d.repo {
			n += "*"
		}
		got = append(got, n)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestStartParent(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		goos, dir, want string
		ok              bool
	}{
		{"linux", "/a/b", "/a", true},
		{"linux", "/a", "/", true},
		{"linux", "/", "", false},
		{"windows", `C:\a\b`, `C:\a`, true},
		{"windows", `C:\a`, `C:\`, true},
		{"windows", `C:\`, "", true},
		{"windows", `\\srv\share\x`, `\\srv\share`, true},
		{"windows", `\\srv\share`, "", true},
		{"windows", `\\srv\share\`, "", true},
		{"windows", "", "", false},
	} {
		if got, ok := startParent(c.goos, c.dir); got != c.want || ok != c.ok {
			t.Errorf("%s %q: got %q %v, want %q %v", c.goos, c.dir, got, ok, c.want, c.ok)
		}
	}
}

func TestStartExploreWalk(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	mkdirs(t, base, "aaa", "sub/inner", "zzz")
	sub := filepath.Join(base, "sub")
	for _, back := range []string{"left", "bspace", "enter"} { // enter: on ".."
		s, quit := exploreAt(t, base, "down", "down", "enter")
		wantNoChoice(t, s, quit, startExplore)
		if out := startText(s); s.exPath != sub || !strings.Contains(out, sub) || !strings.Contains(out, "inner/") {
			t.Fatalf("not in sub:\n%s", out)
		}
		s, _ = startDrive(t, s, back)
		if out := startText(s); s.exPath != base || !strings.Contains(out, "> sub/") {
			t.Fatalf("%s: want the parent with the cursor on sub/:\n%s", back, out)
		}
	}
}

func TestStartExploreOpensRepository(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	src, _ := newRepoDir(t)
	repo := filepath.Join(base, "proj")
	if err := os.Rename(src, repo); err != nil {
		t.Fatal(err)
	}
	s, _ := exploreAt(t, base)
	if !strings.Contains(startText(s), "git repository") {
		t.Fatal(startText(s))
	}
	s, quit := startDrive(t, s, "down", "enter")
	wantChosen(t, s, quit, startTop(t, repo))
}

func TestStartExploreHidden(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	mkdirs(t, base, ".cfg", "a.b", "plain")
	s, _ := exploreAt(t, base, "end") // on plain/
	if strings.Contains(startText(s), ".cfg") {
		t.Fatal(startText(s))
	}
	s, _ = startDrive(t, s, ".")
	if out := startText(s); !strings.Contains(out, ".cfg/") || !strings.Contains(out, "> plain/") {
		t.Fatalf("want .cfg, and the cursor still on plain/:\n%s", out)
	}
	s, _ = startDrive(t, s, ".", "/", ".")
	if out := startText(s); strings.Contains(out, ".cfg") || strings.Contains(out, "plain/") || !strings.Contains(out, "a.b/") {
		t.Fatalf("while filtering . is text:\n%s", out)
	}
}

func TestStartExploreFilterClearsOnEnter(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	mkdirs(t, base, "one/inner", "two")
	s, _ := exploreAt(t, base, "/", "o", "n", "enter", "enter")
	if s.exPath != filepath.Join(base, "one") || s.list.query != "" || !strings.Contains(startText(s), "inner/") {
		t.Fatalf("path %q, query %q", s.exPath, s.list.query)
	}
}

func TestStartExploreUnreadable(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	mkdirs(t, base, "sub", "stay")
	s, _ := exploreAt(t, base, "end")
	if err := os.Remove(filepath.Join(base, "sub")); err != nil {
		t.Fatal(err)
	}
	s, quit := startDrive(t, s, "enter")
	wantNoChoice(t, s, quit, startExplore)
	out := startText(s)
	if s.exPath != base || !strings.Contains(out, "cannot open folder: ") || !strings.Contains(out, "stay/") {
		t.Fatalf("want the message and the same list:\n%s", out)
	}
}

func TestStartExploreLateListingIgnored(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	mkdirs(t, base, "sub")
	s, _ := exploreAt(t, base, "down")
	s, cmd := startPress(s, "enter")
	s, _ = startDrive(t, s, "esc")
	u, after := s.Update(cmd())
	s = u.(startScreen)
	wantNoChoice(t, s, after != nil, startMenu)
	if s.exPath != base {
		t.Fatalf("exPath = %q", s.exPath)
	}
}

func TestStartExploreOddNames(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("such names are not possible there")
	}
	base := t.TempDir()
	odd := "a\tb\nc\x1b[31md"
	mkdirs(t, base, odd)
	s, _ := exploreAt(t, base, "down")
	if v := s.View(); strings.Contains(v, "\t") || strings.Contains(v, "\x1b[31m") || !strings.Contains(v, "a    b c[31md/") {
		t.Fatalf("raw name drawn: %q", v)
	}
	s, _ = startDrive(t, s, "enter")
	if s.exPath != filepath.Join(base, odd) {
		t.Fatalf("exPath = %q", s.exPath)
	}
	checkStartFits(t, startText(s), 200, 40)
}

func TestStartExploreFitsTerminal(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	for i := range 300 {
		mkdirs(t, base, fmt.Sprintf("folder-%03d", i))
	}
	s, _ := exploreAt(t, base, "end")
	for _, sz := range []tea.WindowSizeMsg{{Width: 60, Height: 12}, {Width: 30, Height: 8}} {
		u, _ := s.Update(sz)
		out := startText(u.(startScreen))
		checkStartFits(t, out, sz.Width, sz.Height)
		if !strings.Contains(out, "> folder-299/") || !strings.Contains(out, "[esc] back") {
			t.Fatalf("%v: cursor row or footer missing:\n%s", sz, out)
		}
	}
}

// Keys typed while a folder loads are for the folder that is coming.
func TestStartExploreTypeAhead(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	mkdirs(t, base, "sub/jam/deep", "sub/other")
	s, _ := exploreAt(t, base, "down")
	s, cmd := startPress(s, "enter")
	for _, k := range []string{"/", "j", "a", "enter", "enter", "down"} {
		s, _ = startPress(s, k)
	}
	for cmd != nil {
		var u tea.Model
		u, cmd = s.Update(cmd())
		s = u.(startScreen)
	}
	if out := startText(s); s.exPath != filepath.Join(base, "sub", "jam") || !strings.Contains(out, "> deep/") {
		t.Fatalf("exPath %q:\n%s", s.exPath, out)
	}
}

func TestStartExploreEmptyGitFolder(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	mkdirs(t, base, "odd/.git", "odd/inner")
	s, quit := exploreAt(t, base, "down", "enter")
	wantNoChoice(t, s, quit, startExplore)
	if s.exPath != filepath.Join(base, "odd") {
		t.Fatalf("a .git that is no repository barred the way in:\n%s", startText(s))
	}
}

func TestProbeStartGivesUp(t *testing.T) {
	t.Parallel()
	hang := make(chan struct{})
	defer close(hang)
	got := probeStart(3, 300*time.Millisecond, func(i int) bool {
		if i == 1 {
			<-hang
		}
		return true
	})
	if !slices.Equal(got, []bool{true, false, true}) {
		t.Fatalf("got %v", got)
	}
}
