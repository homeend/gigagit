package texttmpl

import (
	"os"
	"testing"

	"github.com/homeend/gigagit/internal/model"
)

func TestAdoptAddsWhatIsMissing(t *testing.T) {
	t.Parallel()
	from, st := t.TempDir(), NewFileStore(t.TempDir(), model.ProfileScopeRepo)
	old := NewFileStore(from, model.ProfileScopeRepo)
	for _, s := range []string{"both", "only old"} {
		if _, err := old.Add(model.TextTemplate{Title: s, Body: "old"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.Add(model.TextTemplate{Title: "both", Body: "new"}); err != nil {
		t.Fatal(err)
	}
	if n, err := st.Adopt(from, nil); n != 1 || err != nil {
		t.Fatalf("Adopt = %d, %v", n, err)
	}
	all, err := st.List()
	if err != nil || len(all) != 2 {
		t.Fatalf("List = %+v, %v", all, err)
	}
	if _, err := os.Stat(from); !os.IsNotExist(err) {
		t.Fatalf("the old store is still there: %v", err)
	}
	if n, err := st.Adopt(from, nil); n != 0 || err != nil {
		t.Fatalf("second Adopt = %d, %v", n, err)
	}
}
