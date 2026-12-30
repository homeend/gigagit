package repoid

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestEnsureIsStable(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	if id, err := Read(d); id != "" || err != nil {
		t.Fatalf("Read of a repository without one = %q, %v", id, err)
	}
	a, err := Ensure(d)
	if err != nil || len(a) != 32 {
		t.Fatalf("Ensure = %q, %v", a, err)
	}
	if b, err := Ensure(d); b != a || err != nil {
		t.Fatalf("second Ensure = %q, %v; want %q", b, err, a)
	}
	if b, err := Read(d); b != a || err != nil {
		t.Fatalf("Read = %q, %v; want %q", b, err, a)
	}
}

func TestEnsureConcurrent(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	ids := make([]string, 8)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Go(func() { ids[i], _ = Ensure(d) })
	}
	wg.Wait()
	for _, id := range ids {
		if id == "" || id != ids[0] {
			t.Fatalf("ids differ: %v", ids)
		}
	}
}

func TestReadBadFile(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	if err := os.MkdirAll(filepath.Join(d, "gg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(File(d), []byte("not an id\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if id, err := Read(d); id != "" || err != nil {
		t.Fatalf("Read = %q, %v; want none", id, err)
	}
	if id, err := Ensure(d); len(id) != 32 || err != nil {
		t.Fatalf("Ensure over a bad file = %q, %v", id, err)
	}
}

func TestRenewChangesIt(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	a, _ := Ensure(d)
	b, err := Renew(d)
	if err != nil || b == a || len(b) != 32 {
		t.Fatalf("Renew = %q, %v (was %q)", b, err, a)
	}
	if got, _ := Read(d); got != b {
		t.Fatalf("Read after Renew = %q, want %q", got, b)
	}
}

func TestRegistry(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "state", "repo-ids.toml")
	if rs, err := Load(p); len(rs) != 0 || err != nil {
		t.Fatalf("missing file = %v, %v", rs, err)
	}
	for _, r := range []Record{{ID: "1", Path: "/a/x", Common: "/a/x/.git"}, {ID: "2", Path: "/a/y", Common: "/a/y/.git"}, {ID: "1", Path: "/a/z", Common: "/a/z/.git"}} {
		if err := Put(p, r); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := Load(p)
	if err != nil || len(rs) != 2 {
		t.Fatalf("Load = %v, %v", rs, err)
	}
	if r, ok := ByID(rs, "1"); !ok || r.Path != "/a/z" {
		t.Fatalf("ByID = %v %v", r, ok)
	}
	if r, ok := ByPath(rs, "/a/y/"); !ok || r.ID != "2" {
		t.Fatalf("ByPath = %v %v", r, ok)
	}
	if _, ok := ByPath(rs, "/a/x"); ok {
		t.Fatal("the replaced path is still found")
	}
}

func TestRegistryNewerFormatRefused(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "repo-ids.toml")
	const newer = "format = 99\n"
	if err := os.WriteFile(p, []byte(newer), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); !errors.Is(err, ErrNewerFormat) {
		t.Fatalf("Load = %v", err)
	}
	if err := Put(p, Record{ID: "1", Path: "/a"}); !errors.Is(err, ErrNewerFormat) {
		t.Fatalf("Put = %v", err)
	}
	if b, _ := os.ReadFile(p); string(b) != newer {
		t.Fatalf("the newer file was rewritten: %q", b)
	}
}

func TestMovePathIsSegmentWise(t *testing.T) {
	t.Parallel()
	m := Move{OldMain: "/a/app", NewMain: "/a/new", OldCommon: "/a/app/.git", NewCommon: "/a/new/.git"}
	for in, want := range map[string]string{
		"/a/app": "/a/new", "/a/app/": "/a/new", "/a/app/.claude/worktrees/x": "/a/new/.claude/worktrees/x",
		"/a/app/.git": "/a/new/.git", "/a/app-docs": "", "/a": "", "": "",
	} {
		got, ok := m.Path(in)
		if ok != (want != "") || (ok && filepath.ToSlash(got) != want) {
			t.Errorf("%q = %q %v, want %q", in, got, ok, want)
		}
	}
}

func TestMovePathSeparateGitDir(t *testing.T) {
	t.Parallel()
	m := Move{OldMain: "/a/sub", NewMain: "/a/new", OldCommon: "/g/modules/sub", NewCommon: "/g/modules/new"}
	if got, ok := m.Path("/g/modules/sub/x"); !ok || filepath.ToSlash(got) != "/g/modules/new/x" {
		t.Fatalf("= %q %v", got, ok)
	}
}

func TestPutMovesCorruptRegistryAside(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "repo-ids.toml")
	if err := os.WriteFile(p, []byte("[[["), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Put(p, Record{ID: "1", Path: "/a"}); err != nil {
		t.Fatal(err)
	}
	if rs, err := Load(p); len(rs) != 1 || err != nil {
		t.Fatalf("Load = %v, %v", rs, err)
	}
	if b, _ := os.ReadFile(p + ".corrupt"); string(b) != "[[[" {
		t.Fatalf("the corrupt file is lost: %q", b)
	}
}

// The folder went while its ID was being made: nothing may be put where it
// was, or the missing repository would look present.
func TestEnsureNeverRecreatesTheRepository(t *testing.T) {
	root := t.TempDir()
	gone := filepath.Join(root, "repo", ".git")
	if id, err := Ensure(gone); err == nil {
		t.Fatalf("an ID (%s) for a repository that is not there", id)
	}
	if left, _ := os.ReadDir(root); len(left) != 0 {
		t.Fatalf("created %v", left)
	}
}

// The repository moved INTO its old folder: what is there already is not
// moved a second time, on the first run or on another.
func TestMovePathIntoItself(t *testing.T) {
	t.Parallel()
	m := Move{OldMain: "/w/app", NewMain: "/w/app/main", OldCommon: "/w/app/.git", NewCommon: "/w/app/main/.git"}
	for in, want := range map[string]string{
		"/w/app": "/w/app/main", "/w/app/sub": "/w/app/main/sub", "/w/app/.git": "/w/app/main/.git",
		"/w/app/main": "", "/w/app/main/sub": "", "/w/app/main/.git": "",
	} {
		if got, ok := m.Path(in); ok != (want != "") || (ok && filepath.ToSlash(got) != want) {
			t.Errorf("%q = %q %v, want %q", in, got, ok, want)
		}
	}
	back := Move{OldMain: m.NewMain, NewMain: m.OldMain, OldCommon: m.NewCommon, NewCommon: m.OldCommon}
	if got, ok := back.Path("/w/app/main/sub"); !ok || filepath.ToSlash(got) != "/w/app/sub" {
		t.Errorf("back = %q %v", got, ok)
	}
}

// A repository is known by the paths it was at before, until it is there
// again; ByPath only means where it is now.
func TestFormerPaths(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "repo-ids.toml")
	put := func(r Record) []Record {
		t.Helper()
		if err := Put(p, r); err != nil {
			t.Fatal(err)
		}
		rs, err := Load(p)
		if err != nil {
			t.Fatal(err)
		}
		return rs
	}
	put(Record{ID: "1", Path: "/a/one"})
	put(Record{ID: "1", Path: "/a/two"})
	rs := put(Record{ID: "1", Path: "/a/three", Former: []string{"/b/hand-picked"}})
	for _, was := range []string{"/a/one", "/a/two", "/b/hand-picked"} {
		if r, ok := ByFormer(rs, was); !ok || r.Path != "/a/three" {
			t.Errorf("ByFormer(%s) = %+v %v", was, r, ok)
		}
		if _, ok := ByPath(rs, was); ok {
			t.Errorf("ByPath(%s) finds a former path", was)
		}
	}
	rs = put(Record{ID: "1", Path: "/a/one"})
	if _, ok := ByFormer(rs, "/a/one"); ok {
		t.Error("where it is now counts as a former path")
	}
	for i := range 2 * maxFormer {
		rs = put(Record{ID: "1", Path: fmt.Sprintf("/m/%d", i)})
	}
	if n := len(rs[0].Former); n != maxFormer {
		t.Errorf("%d former paths kept", n)
	}
	if _, ok := ByFormer(rs, fmt.Sprintf("/m/%d", 2*maxFormer-2)); !ok {
		t.Error("the latest one was dropped")
	}
}
