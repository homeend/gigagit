package savedcompare

import (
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

func localPair(t *testing.T, abs string) Entry {
	t.Helper()
	side := func(sha string) model.Link {
		return model.Link{Repo: model.LinkRepo{Abs: abs}, Target: model.LinkTarget{State: model.StateCommitted, Commit: sha}}
	}
	r := side("bbbbbbb")
	return Entry{Left: side("aaaaaaa"), Right: &r, Label: "mine"}
}

func TestAdoptRewritesLinks(t *testing.T) {
	t.Parallel()
	from, st := t.TempDir(), NewFileStore(t.TempDir())
	e, err := NewFileStore(from).Add(localPair(t, "/old"))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := st.Adopt(from, mv); n != 1 || err != nil {
		t.Fatalf("Adopt = %d, %v", n, err)
	}
	got, err := st.Get(e.ID)
	if err != nil || got.Left.Repo.Abs != "/new" || got.Right.Repo.Abs != "/new" || got.Label != "mine" {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	if _, err := os.Stat(from); !os.IsNotExist(err) {
		t.Fatalf("the old store is still there: %v", err)
	}
	if n, err := st.Adopt(from, mv); n != 0 || err != nil {
		t.Fatalf("second Adopt = %d, %v", n, err)
	}
}

func TestAdoptSamePairNewWins(t *testing.T) {
	t.Parallel()
	from, st := t.TempDir(), NewFileStore(t.TempDir())
	if _, err := NewFileStore(from).Add(localPair(t, "/old")); err != nil {
		t.Fatal(err)
	}
	have := localPair(t, "/new")
	have.Label = "new"
	if _, err := st.Add(have); err != nil {
		t.Fatal(err)
	}
	if n, err := st.Adopt(from, mv); n != 0 || err != nil {
		t.Fatalf("Adopt = %d, %v", n, err)
	}
	if es, _ := st.List(); len(es) != 1 || es[0].Label != "new" {
		t.Fatalf("entries = %+v", es)
	}
}

// The merge previews of an older gg, never converted under the old path,
// come along and are converted like any other when the store is next opened.
func TestAdoptCarriesLegacyPreviews(t *testing.T) {
	t.Parallel()
	from, to := t.TempDir(), filepath.Join(t.TempDir(), "to")
	const legacy = "[[previews]]\nid = 'p1'\nsource = 'feat'\ntarget = 'main'\nlabel = 'x'\n"
	if err := os.WriteFile(filepath.Join(from, LegacyFile), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewFileStore(to).Adopt(from, mv); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(to, LegacyFile)); string(b) != legacy {
		t.Fatalf("legacy file = %q", b)
	}
}
