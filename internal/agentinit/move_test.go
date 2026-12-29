package agentinit

import (
	"path/filepath"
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

func TestMoveCustomTargets(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "agent-targets.toml")
	if err := MoveCustomTargets(file, mv); err != nil {
		t.Fatalf("no file: %v", err)
	}
	if err := SaveCustomTargets(file, []CustomTarget{{"/old/AGENTS.md", "block"}, {"/new/AGENTS.md", "skill"}, {"/x/A.md", "block"}}); err != nil {
		t.Fatal(err)
	}
	if err := MoveCustomTargets(file, mv); err != nil {
		t.Fatal(err)
	}
	ts, err := LoadCustomTargets(file)
	if err != nil || len(ts) != 2 || ts[0] != (CustomTarget{"/new/AGENTS.md", "skill"}) || ts[1].Path != "/x/A.md" {
		t.Fatalf("targets = %+v, %v", ts, err)
	}
}
