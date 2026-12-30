package notes

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/model"
)

// mv moves /old to /new.
func mv(p string) (string, bool) {
	if p == "/old" || strings.HasPrefix(p, "/old/") {
		return "/new" + strings.TrimPrefix(p, "/old"), true
	}
	return "", false
}

func put(t *testing.T, fs *FileStore, ns ...model.Note) {
	t.Helper()
	for _, n := range ns {
		if err := fs.Put(n); err != nil {
			t.Fatal(err)
		}
	}
}

func oldLive(id, worktree string) model.Note {
	return model.Note{ID: id, Address: model.FileAddress{Worktree: worktree, Path: "a.go", State: model.StateUnstaged}, Summary: id}
}

func TestAdoptMovesNotes(t *testing.T) {
	t.Parallel()
	from, st := filepath.Join(t.TempDir(), "from"), NewFileStore(t.TempDir())
	old := NewFileStore(from)
	commit := model.Note{ID: "c1", Address: model.FileAddress{Commit: "abc", Path: "a.go", State: model.StateCommitted}, Summary: "c1", Link: "gg:///old/a.go"}
	put(t, old, commit, oldLive("w1", "/old/wt"), oldLive("w2", "/elsewhere"),
		model.Note{ID: "r1", ParentID: "w1", Address: oldLive("", "/old/wt").Address, Summary: "reply"})
	if err := old.Resolve(model.ThreadResolution{Root: "w1", By: "me"}); err != nil {
		t.Fatal(err)
	}
	st.SetPolicy(Policy{MaxEntries: 1}) // a move never drops a note to fit the cap
	if n, err := st.Adopt(from, mv); n != 4 || err != nil {
		t.Fatalf("Adopt = %d, %v", n, err)
	}
	wt, err := st.Load(WorktreePart("/new/wt"))
	if err != nil || len(wt) != 2 || wt[0].ID != "w1" || wt[0].Address.Worktree != "/new/wt" || wt[1].Address.Worktree != "/new/wt" {
		t.Fatalf("moved worktree's notes = %+v, %v", wt, err)
	}
	if rs, _ := st.LoadResolved(WorktreePart("/new/wt")); len(rs) != 1 || rs[0].By != "me" {
		t.Fatalf("resolutions = %+v", rs)
	}
	if ns, _ := st.Load(WorktreePart("/elsewhere")); len(ns) != 1 {
		t.Fatalf("a worktree elsewhere = %+v", ns)
	}
	if ns, _ := st.Load(PartCommits); len(ns) != 1 || ns[0].Link != "gg:///new/a.go" {
		t.Fatalf("commit notes = %+v", ns)
	}
	if _, err := os.Stat(from); !os.IsNotExist(err) {
		t.Fatalf("the old store is still there: %v", err)
	}
	if n, err := st.Adopt(from, mv); n != 0 || err != nil {
		t.Fatalf("second Adopt = %d, %v", n, err)
	}
}

func TestAdoptNewWins(t *testing.T) {
	t.Parallel()
	from, st := t.TempDir(), NewFileStore(t.TempDir())
	n := oldLive("w1", "/old")
	n.Summary = "old"
	put(t, NewFileStore(from), n)
	n = oldLive("w1", "/new")
	n.Summary = "new"
	put(t, st, n)
	if n, err := st.Adopt(from, mv); n != 0 || err != nil {
		t.Fatalf("Adopt = %d, %v", n, err)
	}
	if ns, _ := st.LoadAll(); len(ns) != 1 || ns[0].Summary != "new" {
		t.Fatalf("notes = %+v", ns)
	}
}

func TestAdoptNewerFormatIsLeftAlone(t *testing.T) {
	t.Parallel()
	from, st := t.TempDir(), NewFileStore(t.TempDir())
	put(t, NewFileStore(from), oldLive("w1", "/old"))
	const newer = "format = 99\n"
	p := filepath.Join(from, "commits.toml")
	if err := os.WriteFile(p, []byte(newer), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Adopt(from, mv); !errors.Is(err, ErrNewerFormat) {
		t.Fatalf("Adopt = %v", err)
	}
	if b, _ := os.ReadFile(p); string(b) != newer {
		t.Fatalf("the newer part was touched: %q", b)
	}
	if ns, _ := st.Load(WorktreePart("/new")); len(ns) != 1 { // the parts this gg can read still move
		t.Fatalf("notes = %+v", ns)
	}
}

// A store last used by a gg from before the split holds one notes.toml.
func TestAdoptConvertsLegacy(t *testing.T) {
	t.Parallel()
	from, st := t.TempDir(), NewFileStore(t.TempDir())
	src := NewFileStore(from)
	put(t, src, oldLive("w1", "/old"))
	if err := os.Rename(WorktreePart("/old").file(from), filepath.Join(from, LegacyFile)); err != nil {
		t.Fatal(err)
	}
	if n, err := st.Adopt(from, mv); n != 1 || err != nil {
		t.Fatalf("Adopt = %d, %v", n, err)
	}
	if ns, _ := st.Load(WorktreePart("/new")); len(ns) != 1 {
		t.Fatalf("notes = %+v", ns)
	}
}
