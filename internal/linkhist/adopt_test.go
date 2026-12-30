package linkhist

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// mv is a link's text after /old became /new.
func mv(l string) string { return strings.Replace(l, "gg:///old/", "gg:///new/", 1) }

func TestAdoptPutsOldLinksBehindNewOnes(t *testing.T) {
	t.Parallel()
	from, st := t.TempDir(), NewFileStore(t.TempDir())
	old := NewFileStore(from)
	for i := range Max {
		if err := old.Record(Entry{Link: fmt.Sprintf("gg:///old/f%d.go", i)}); err != nil {
			t.Fatal(err)
		}
	}
	for _, l := range []string{"gg:///new/f19.go", "gg:///new/own.go"} {
		if err := st.Record(Entry{Link: l, Desc: "new"}); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := st.Adopt(from, mv); n != Max-2 || err != nil { // two fall off the end
		t.Fatalf("Adopt = %d, %v", n, err)
	}
	es, err := st.List()
	if err != nil || len(es) != Max {
		t.Fatalf("%d links, %v", len(es), err)
	}
	if es[0].Link != "gg:///new/own.go" || es[1].Link != "gg:///new/f19.go" || es[1].Desc != "new" || es[2].Link != "gg:///new/f18.go" {
		t.Fatalf("order = %+v", es[:3])
	}
	if _, err := os.Stat(from); !os.IsNotExist(err) {
		t.Fatalf("the old store is still there: %v", err)
	}
	if n, err := st.Adopt(from, mv); n != 0 || err != nil {
		t.Fatalf("second Adopt = %d, %v", n, err)
	}
}
