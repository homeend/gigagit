package workspace

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// mv moves /old to /new.
func mv(p string) (string, bool) {
	if p == "/old" || strings.HasPrefix(p, "/old/") {
		return "/new" + strings.TrimPrefix(p, "/old"), true
	}
	return "", false
}

func TestMoveRepoRewritesEveryWorkspace(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "workspaces.toml")
	if err := MoveRepo(p, mv); err != nil {
		t.Fatalf("no file: %v", err)
	}
	if err := Save(p, []Entry{
		{Name: "one", Repos: []string{"/a", "/old", "/b"}, SettingsRepo: "/old"},
		{Name: "both", Repos: []string{"/old", "/a", "/new"}, SettingsRepo: "/new"},
		{Name: "none", Repos: []string{"/older"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := MoveRepo(p, mv); err != nil {
		t.Fatal(err)
	}
	want := []Entry{
		{Name: "one", Repos: []string{"/a", "/new", "/b"}, SettingsRepo: "/new"},
		{Name: "both", Repos: []string{"/new", "/a"}, SettingsRepo: "/new"},
		{Name: "none", Repos: []string{"/older"}},
	}
	if got := Load(p); !reflect.DeepEqual(got, want) {
		t.Fatalf("workspaces = %+v", got)
	}
}
