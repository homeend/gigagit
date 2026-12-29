package searchhist

import (
	"os"
	"slices"
	"testing"
)

func TestAdoptPutsOldPhrasesBehind(t *testing.T) {
	t.Parallel()
	from, st := t.TempDir(), NewFileStore(t.TempDir())
	old := NewFileStore(from)
	for _, p := range []string{"x", "both", "y"} {
		if err := old.Record("commits", p, 20); err != nil {
			t.Fatal(err)
		}
	}
	if err := old.Record("files", "z", 20); err != nil {
		t.Fatal(err)
	}
	if err := st.Record("commits", "both", 20); err != nil {
		t.Fatal(err)
	}
	if n, err := st.Adopt(from, nil); n != 3 || err != nil {
		t.Fatalf("Adopt = %d, %v", n, err)
	}
	all := st.All()
	if !slices.Equal(all["commits"], []string{"both", "y", "x"}) || !slices.Equal(all["files"], []string{"z"}) {
		t.Fatalf("rings = %v", all)
	}
	if _, err := os.Stat(from); !os.IsNotExist(err) {
		t.Fatalf("the old store is still there: %v", err)
	}
}
