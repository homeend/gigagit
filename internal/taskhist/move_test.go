package taskhist

import (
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

func TestMoveRepo(t *testing.T) {
	t.Parallel()
	st := NewFileStore(t.TempDir())
	for _, r := range []Record{{ID: "1", Repo: "old", Worktree: "/old/wt"}, {ID: "2", Repo: "old", Worktree: "/another/old"}} {
		if err := st.Add(r, "result "+r.ID, ""); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := st.MoveRepo(mv, "old", "new"); n != 1 || err != nil {
		t.Fatalf("MoveRepo = %d, %v", n, err)
	}
	rs, err := st.List()
	if err != nil || len(rs) != 2 {
		t.Fatalf("List = %v, %v", rs, err)
	}
	for _, r := range rs {
		if r.ID == "1" && (r.Repo != "new" || r.Worktree != "/new/wt") || r.ID == "2" && (r.Repo != "old" || r.Worktree != "/another/old") {
			t.Errorf("record = %+v", r)
		}
	}
	if s, err := st.Result("1"); s != "result 1" || err != nil {
		t.Fatalf("Result = %q, %v", s, err)
	}
}
