package web

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/repos"
)

func TestTouchMRURecordsServedRepo(t *testing.T) {
	t.Parallel()
	dir := newRepoDir(t, 1)
	sp := filepath.Join(t.TempDir(), "repos.toml")
	touchMRU(context.Background(), domain.Open(dir), sp)
	es := repos.Load(sp)
	if len(es) != 1 || es[0].Path != dir {
		t.Fatalf("registry = %+v, want [%s]", es, dir)
	}
}

func TestRerootRecordsNewRoot(t *testing.T) {
	t.Parallel()
	dir := newRepoDir(t, 2)
	wt := addWorktree(t, dir, "side")
	srv := New(domain.Open(dir))
	srv.reposPath = filepath.Join(t.TempDir(), "repos.toml")
	ts := serve(t, srv)

	if code := postJSON(t, ts, "/api/reroot", rerootBody(wt), "application/json", "", nil); code != http.StatusOK {
		t.Fatalf("reroot code = %d", code)
	}
	found := false
	for _, e := range repos.Load(srv.reposPath) {
		if e.Path == wt {
			found = true
		}
	}
	if !found {
		t.Fatalf("new root not recorded: %+v", repos.Load(srv.reposPath))
	}
}

type reposResp struct {
	Repos []struct {
		Path    string `json:"path"`
		Name    string `json:"name"`
		Current bool   `json:"current"`
	} `json:"repos"`
}

func TestReposEndpoint(t *testing.T) {
	t.Parallel()
	dir := newRepoDir(t, 1)
	other := newRepoDir(t, 1)
	srv := New(domain.Open(dir))
	srv.reposPath = filepath.Join(t.TempDir(), "repos.toml")
	if err := repos.Touch(srv.reposPath, other, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	ts := serve(t, srv)

	var out reposResp
	if code := getJSON(t, ts, "/api/repos", &out); code != http.StatusOK {
		t.Fatalf("code = %d", code)
	}
	if len(out.Repos) != 1 || out.Repos[0].Path != other || out.Repos[0].Name == "" {
		t.Fatalf("repos = %+v", out.Repos)
	}
}

// The picker filters on this flag, so the served repo must carry it and its
// neighbours must not — otherwise "switch repo" offers the repo already open
// and switching to it does nothing.
func TestReposMarksServedRepoCurrent(t *testing.T) {
	t.Parallel()
	dir := newRepoDir(t, 1)
	other := newRepoDir(t, 1)
	srv := New(domain.Open(dir))
	srv.reposPath = filepath.Join(t.TempDir(), "repos.toml")
	now := time.Now()
	for _, p := range []string{dir, other} {
		if err := repos.Touch(srv.reposPath, p, "", now); err != nil {
			t.Fatal(err)
		}
	}
	ts := serve(t, srv)

	var out reposResp
	if code := getJSON(t, ts, "/api/repos", &out); code != http.StatusOK {
		t.Fatalf("code = %d", code)
	}
	if len(out.Repos) != 2 {
		t.Fatalf("repos = %+v, want both", out.Repos)
	}
	seen := map[string]bool{}
	for _, r := range out.Repos {
		seen[r.Path] = r.Current
	}
	if !seen[dir] {
		t.Errorf("served repo %s not marked current: %+v", dir, out.Repos)
	}
	if seen[other] {
		t.Errorf("a different repo %s marked current: %+v", other, out.Repos)
	}
}

// Two repositories with one directory name are told apart in the switcher.
func TestReposEndpointLabelsSameNames(t *testing.T) {
	t.Parallel()
	srv := New(domain.Open(newRepoDir(t, 1)))
	srv.reposPath = filepath.Join(t.TempDir(), "repos.toml")
	root := t.TempDir()
	for i, p := range []string{"shop/api", "billing/api", "web"} {
		dir := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := repos.Touch(srv.reposPath, dir, "", time.Unix(int64(1000-i), 0)); err != nil {
			t.Fatal(err)
		}
	}
	var out reposResp
	if code := getJSON(t, serve(t, srv), "/api/repos", &out); code != http.StatusOK {
		t.Fatalf("code = %d", code)
	}
	var names []string
	for _, r := range out.Repos {
		names = append(names, r.Name)
	}
	if got := strings.Join(names, "|"); got != "api (shop)|api (billing)|web" {
		t.Fatalf("names = %q", got)
	}
}
