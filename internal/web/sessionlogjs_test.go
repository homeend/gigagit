package web

import (
	"strings"
	"testing"
)

func TestSessionLogModelJS(t *testing.T) {
	t.Parallel()
	out := runPureJS(t, "sessionlog.js", "// --- session log model (pure; guarded against Go) ---", "// --- end session log model ---", `
const row = (key) => ({ row: { key } }), h = {};
const L = [h, h, row("a"), row("b"), h, row("c")];
const r = [moveSel(L, 2, 1), moveSel(L, 3, 1), moveSel(L, 5, 1), moveSel(L, 2, -1), moveSel(L, 2, 12), moveSel(L, 5, -12), moveSel([], -1, 1)];
r.push(landSel(L, 2, "c", true), landSel(L, 2, "c", false), landSel(L, 2, "gone", true), landSel(L, 2, "", true));
r.push(logTitle("day", false, false), logTitle("repo", true, true), logTitle("day", true, false));
const s = (d, q) => JSON.stringify(resumeStep(d, q || {}));
r.push(s({ needs_approval: true }), s({ reason: "worktree_gone" }), s({ reason: "worktree_gone", error: "x" }, { main_checkout: true }));
r.push(s({ reason: "switch", worktree: "/w" }), s({ reason: "switch", worktree: "/w", error: "y" }, { switched: true }), s({ error: "z" }));
console.log(r.join("|"));
`)
	want := `3|5|5|2|5|2|-1|5|2|2|2|` +
		`Agent sessions ─ by day · all repositories|Agent sessions ─ by repository · this workspace|Agent sessions ─ by day · this repository|` +
		`{"ask":"approve"}|{"ask":"main"}|{"say":"x"}|{"go":"/w"}|{"say":"y"}|{"say":"z"}`
	if out != want {
		t.Fatalf("got  %s\nwant %s", out, want)
	}
}

// The window is reached from everywhere the TUI's is, and both of its
// questions that take something away open on cancel.
func TestSessionLogWired(t *testing.T) {
	t.Parallel()
	for _, c := range [][3]string{
		{"keys.js", "sessionLogKey(e)", "alt+r on the page"},
		{"console.js", "if (sessionLogKey(e)) return true;", "alt+r from a console"},
		{"palette.js", `label: "agent sessions…", detail: "alt+r"`, "the palette"},
		{"palette.js", `label: "agent sessions…", act:`, "the ☰ menu"},
		{"app.js", "const pendingResume = takePendingResume(); // first", "the pending resume is taken before anything can fail: a later reload starts nothing"},
		{"sessionlog.js", "e.detail === 2", "a double click resumes: a click repaints the rows, so dblclick never fires on one"},
		{"sessionlog.js", `["cancel", "remove"]`, "forget opens on cancel"},
		{"sessionlog.js", `["cancel", "resume in main checkout"]`, "a removed worktree opens on cancel"},
	} {
		if !strings.Contains(readStatic(t, c[0]), c[1]) {
			t.Errorf("%s lacks %q: %s", c[0], c[1], c[2])
		}
	}
}
