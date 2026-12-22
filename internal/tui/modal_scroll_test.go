package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/homeend/gigagit/internal/engine"
)

// esc must never take the destructive option, whichever order the options
// come in.
func TestEscKeepsWhenKeepIsFirst(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		opts []string
		want string
	}{
		{[]string{"keep", "force-delete"}, "keep"},
		{[]string{"force-delete", "keep"}, "keep"},
		{[]string{"keep", "abort"}, "abort"},
		{[]string{"cancel", "proceed"}, "cancel"},
		{[]string{"cancel", "overwrite"}, "cancel"},
		{[]string{"soft", "mixed", "hard", "cancel"}, "cancel"},
	} {
		if got := abortOption(tc.opts); got != tc.want {
			t.Errorf("abortOption(%v) = %q, want %q", tc.opts, got, tc.want)
		}
	}
}

func longModal(names int) Model {
	m := New(nil)
	m.width, m.height = 80, 24
	list := make([]string, names)
	for i := range list {
		list[i] = fmt.Sprintf("branch-%02d", i+1)
	}
	m.modal = &decisionState{req: engine.DecisionRequest{
		ID: engine.DeleteBranchesDecisionID, Prompt: "Delete them?\n\n" + strings.Join(list, "\n"), Options: []string{"abort", "delete"},
	}}
	return m
}

func TestLongModalPromptScrolls(t *testing.T) {
	t.Parallel()
	m := longModal(60)
	check := func(when string, in, out string) {
		t.Helper()
		box := strings.TrimSuffix(ansi.Strip(m.renderModal()), "\n")
		if h := lipgloss.Height(box); h > 24 {
			t.Fatalf("%s: %d rows on a 24-row screen", when, h)
		}
		for _, want := range []string{"abort", "delete", "[esc] abort", "[pgup/pgdn] scroll", in} {
			if !strings.Contains(box, want) {
				t.Fatalf("%s: no %q in\n%s", when, want, box)
			}
		}
		if strings.Contains(box, out) {
			t.Fatalf("%s: %q shown in\n%s", when, out, box)
		}
	}
	press := func(key string, n int) {
		for range n {
			updated, _ := m.Update(keyMsg(key))
			m = updated.(Model)
		}
	}
	check("at first", "branch-01", "branch-60")
	seen := ""
	for range 20 {
		seen += ansi.Strip(m.renderModal())
		press("pgdown", 1)
	}
	for i := 1; i <= 60; i++ {
		if !strings.Contains(seen, fmt.Sprintf("branch-%02d", i)) {
			t.Errorf("branch-%02d is never shown while paging down", i)
		}
	}
	check("at the end", "branch-60", "branch-01")
	press("pgup", 1) // one press moves at once: no overshoot was stored
	check("one page up", "branch-40", "branch-60")
	press("pgup", 20)
	check("back on top", "branch-01", "branch-60")
}

func TestShortModalUnchanged(t *testing.T) {
	t.Parallel()
	if out := ansi.Strip(longModal(2).renderModal()); strings.Contains(out, "scroll") {
		t.Fatalf("a short question offers to scroll:\n%s", out)
	}
}

func TestDeleteBranchesSources(t *testing.T) {
	t.Parallel()
	got, want := opAffectedSources(engine.DeleteBranches{}), opAffectedSources(engine.DeleteBranch{})
	if got == nil || !slices.Equal(got, want) {
		t.Fatalf("sources %v, want %v", got, want)
	}
}
