package bookmark

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/storemove"
)

// mv moves /old to /new.
func mv(p string) (string, bool) {
	if p == "/old" || strings.HasPrefix(p, "/old/") {
		return "/new" + strings.TrimPrefix(p, "/old"), true
	}
	return "", false
}

func TestAdoptMovesWorktreeAndKeepsID(t *testing.T) {
	t.Parallel()
	from, st := filepath.Join(t.TempDir(), "from"), NewFileStore(filepath.Join(t.TempDir(), "to"))
	old := NewFileStore(from)
	live, _ := old.Add(model.Bookmark{Worktree: "/old/wt", Path: "a.go", State: model.StateUnstaged, Label: "mine"})
	if _, err := old.Add(model.Bookmark{Commit: "abc", Path: "b.go", State: model.StateCommitted}); err != nil {
		t.Fatal(err)
	}
	if n, err := st.Adopt(from, mv); n != 2 || err != nil {
		t.Fatalf("Adopt = %d, %v", n, err)
	}
	got, err := st.Get(live.ID)
	if err != nil || got.Worktree != "/new/wt" || got.Label != "mine" {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	if _, err := os.Stat(from); !os.IsNotExist(err) {
		t.Fatalf("the old store is still there: %v", err)
	}
	if n, err := st.Adopt(from, mv); n != 0 || err != nil {
		t.Fatalf("second Adopt = %d, %v", n, err)
	}
	// Bookmarking the same place again is still the same bookmark.
	if _, err := st.Add(model.Bookmark{Worktree: "/new/wt", Path: "a.go", State: model.StateUnstaged}); err != nil {
		t.Fatal(err)
	}
	if bs, _ := st.List(0, 0); len(bs) != 2 {
		t.Fatalf("%d bookmarks after bookmarking the place again, want 2", len(bs))
	}
}

func TestAdoptNewWins(t *testing.T) {
	t.Parallel()
	from, st := filepath.Join(t.TempDir(), "from"), NewFileStore(t.TempDir())
	if _, err := NewFileStore(from).Add(model.Bookmark{Worktree: "/old", Path: "a.go", State: model.StateUnstaged, Label: "old"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Add(model.Bookmark{Worktree: "/new", Path: "a.go", State: model.StateUnstaged, Label: "new"}); err != nil {
		t.Fatal(err)
	}
	if n, err := st.Adopt(from, mv); n != 0 || err != nil {
		t.Fatalf("Adopt = %d, %v", n, err)
	}
	if bs, _ := st.List(0, 0); len(bs) != 1 || bs[0].Label != "new" {
		t.Fatalf("bookmarks = %+v", bs)
	}
}

func TestAdoptDamagedFilesAreKept(t *testing.T) {
	t.Parallel()
	from, to := t.TempDir(), t.TempDir()
	src, dst := filepath.Join(from, "bookmarks.toml"), filepath.Join(to, "bookmarks.toml")
	if err := os.WriteFile(src, []byte("[[["), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewFileStore(to).Adopt(from, mv); !errors.Is(err, storemove.ErrUnreadable) {
		t.Fatalf("damaged source: %v", err)
	}
	if b, _ := os.ReadFile(src); string(b) != "[[[" {
		t.Fatal("the damaged source was touched")
	}
	if err := os.WriteFile(src, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("]]]"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewFileStore(to).Adopt(from, mv); !errors.Is(err, storemove.ErrUnreadable) {
		t.Fatalf("damaged destination: %v", err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "]]]" {
		t.Fatal("the damaged destination was written over")
	}
}
