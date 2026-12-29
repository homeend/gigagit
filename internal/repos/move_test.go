package repos

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMoveRepo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := func(name string) string {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	state := filepath.Join(root, "repos.toml")
	old, to, other := filepath.Join(root, "old"), dir("new"), dir("other")
	dir("old/wt")
	dir("new/wt")
	t1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, e := range []Entry{{old, t1.Add(2 * time.Hour), "remote"}, {filepath.Join(old, "wt"), t1, ""}, {to, t1.Add(time.Hour), ""}, {other, t1, ""}} {
		if err := Touch(state, e.Path, e.Remote, e.LastOpened); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.RemoveAll(old); err != nil {
		t.Fatal(err)
	}
	mv := func(p string) (string, bool) {
		if p == old || strings.HasPrefix(p, old+string(filepath.Separator)) {
			return to + p[len(old):], true
		}
		return "", false
	}
	if err := MoveRepo(state, mv); err != nil {
		t.Fatal(err)
	}
	es := Load(state)
	if len(es) != 3 || es[0].Path != to || !es[0].LastOpened.Equal(t1.Add(2*time.Hour)) || es[0].Remote != "remote" {
		t.Fatalf("entries = %+v", es)
	}
}
