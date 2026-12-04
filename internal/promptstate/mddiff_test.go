package promptstate

import (
	"path/filepath"
	"testing"
)

func TestMdDiffRoundTripsBesideOtherPrefs(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "prompts.toml")
	fs := NewFileStore(path)
	if got := fs.MdDiff(); got != (MdDiff{}) {
		t.Fatalf("fresh store = %+v, want zero", got)
	}
	want := MdDiff{Single: true, Plain: true}
	if err := fs.SetMdDiff(want); err != nil {
		t.Fatal(err)
	}
	if err := NewFileStore(path).SetStackedDiff(true); err != nil {
		t.Fatal(err)
	}
	again := NewFileStore(path)
	if got := again.MdDiff(); got != want {
		t.Fatalf("MdDiff = %+v, want %+v", got, want)
	}
	if !again.StackedDiff() {
		t.Fatal("a sibling pref was lost")
	}
}
