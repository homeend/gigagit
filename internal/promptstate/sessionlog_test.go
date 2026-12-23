package promptstate

import (
	"path/filepath"
	"testing"
)

func TestSessionLogByRepoRoundTrips(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "p.toml")
	fs := NewFileStore(dir)
	if fs.SessionLogByRepo() {
		t.Fatal("by day is the default")
	}
	for _, on := range []bool{true, false} {
		if err := fs.SetSessionLogByRepo(on); err != nil {
			t.Fatal(err)
		}
		if NewFileStore(dir).SessionLogByRepo() != on {
			t.Errorf("%v was not kept", on)
		}
	}
}
