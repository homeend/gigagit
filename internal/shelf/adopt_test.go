package shelf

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

func TestAdoptCarriesBlobsAndBuckets(t *testing.T) {
	t.Parallel()
	from, st := filepath.Join(t.TempDir(), "from"), NewFileStore(t.TempDir())
	old := NewFileStore(from)
	addr := model.FileAddress{Worktree: "/old", Path: "a.go", State: model.StateUnstaged}
	f, err := old.Put("mine", addr, []byte("content"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := old.PutCommit("", model.FileAddress{Commit: "abcdef0123"}, []byte("tar"), []byte("patch"), "wip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Put("mine", addr, []byte("other")); err != nil {
		t.Fatal(err)
	}
	if n, err := st.Adopt(from, mv); n != 2 || err != nil {
		t.Fatalf("Adopt = %d, %v", n, err)
	}
	if b, err := st.Get(f.ID); string(b) != "content" || err != nil {
		t.Fatalf("Get = %q, %v", b, err)
	}
	if b, err := st.GetPatch(c.ID); string(b) != "patch" || err != nil {
		t.Fatalf("GetPatch = %q, %v", b, err)
	}
	if e, _ := st.Find(f.ID); e.Origin.Worktree != "/new" || e.Bucket != "mine" {
		t.Fatalf("entry = %+v", e)
	}
	if bs, _ := st.Buckets(); len(bs) != 2 {
		t.Fatalf("buckets = %+v", bs)
	}
	if _, err := os.Stat(from); !os.IsNotExist(err) {
		t.Fatalf("the old store is still there: %v", err)
	}
	if n, err := st.Adopt(from, mv); n != 0 || err != nil {
		t.Fatalf("second Adopt = %d, %v", n, err)
	}
}

// A blob the old index names but the disk lost was broken before: it must
// not keep the rest from moving.
func TestAdoptSurvivesAMissingBlob(t *testing.T) {
	t.Parallel()
	from, st := filepath.Join(t.TempDir(), "from"), NewFileStore(t.TempDir())
	old := NewFileStore(from)
	gone, _ := old.Put("", model.FileAddress{Path: "gone"}, []byte("gone"))
	kept, _ := old.Put("", model.FileAddress{Path: "kept"}, []byte("kept"))
	if err := os.Remove(old.blobPath(gone.SHA)); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Adopt(from, mv); err != nil {
		t.Fatal(err)
	}
	if b, err := st.Get(kept.ID); string(b) != "kept" || err != nil {
		t.Fatalf("Get = %q, %v", b, err)
	}
}
