package promptstate

import (
	"path/filepath"
	"testing"
)

func TestMoveRepo(t *testing.T) {
	t.Parallel()
	fs := NewFileStore(filepath.Join(t.TempDir(), "prompts.toml"))
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(fs.DismissNotice("/old/.git", "a"))
	must(fs.DismissNotice("/new/.git", "b"))
	must(fs.ApproveToolCommand("/old/.git", "h1"))
	must(fs.SetBranchFilterSlot("/old/.git", BranchFilterListBranches, 3))
	must(fs.MoveRepo("/old/.git", "/new/.git"))
	if d := fs.DismissedNotices("/new/.git"); !d["a"] || !d["b"] {
		t.Fatalf("dismissed = %v", d)
	}
	if !fs.ApprovedToolCommands("/new/.git")["h1"] || fs.BranchFilterSlot("/new/.git", BranchFilterListBranches) != 3 {
		t.Fatal("approvals or the filter slot stayed behind")
	}
	if len(fs.DismissedNotices("/old/.git")) != 0 || len(fs.ApprovedToolCommands("/old/.git")) != 0 {
		t.Fatal("the old key is still there")
	}
	// A slot chosen under the new path stands.
	must(fs.SetBranchFilterSlot("/old/.git", BranchFilterListBranches, 5))
	must(fs.MoveRepo("/old/.git", "/new/.git"))
	if s := fs.BranchFilterSlot("/new/.git", BranchFilterListBranches); s != 3 {
		t.Fatalf("slot = %d, want 3", s)
	}
}
