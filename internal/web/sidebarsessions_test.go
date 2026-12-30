package web

import (
	"strings"
	"testing"
)

func TestWorktreeSessionRowsJS(t *testing.T) {
	t.Parallel()
	out := runPureJS(t, "sidebar.js", "// --- sidebar model (pure; guarded against Go) ---", "// --- end sidebar model ---", activitySection(t)+`
const now = Date.now();
const sess = [
  { id: "s1", label: "claude", worktree: "/x/gg", state: "running", topic: "Fix the login", started: new Date(now - 125000).toISOString() },
  { id: "s2", label: "codex", worktree: "/x/other", state: "running", started: new Date(now).toISOString() },
  { id: "s3", label: "Claude · commit message — main @ abc", worktree: "/x/gg", state: "exited", exit_code: 2, started: new Date(now).toISOString(), task: "t1" },
];
console.log(JSON.stringify(worktreeSessionRows(sess, "/x/gg", now)));
`)
	want := `[{"id":"s1","glyph":"●","label":"claude","name":"","topic":"Fix the login","meta":"running 2m","task":false,"attn":false},{"id":"s3","glyph":"○","label":"Claude · commit message — main @ abc","name":"","topic":"","meta":"exited (2)","task":true,"attn":false}]`
	if out != want {
		t.Fatalf("got  %s\nwant %s", out, want)
	}
}

// A named session's sub-row keeps its [name] when the row is too narrow:
// the label gives way first, then the name is cut itself.
func TestSessionTitleFitJS(t *testing.T) {
	t.Parallel()
	out := runPureJS(t, "sidebar.js", "// --- sidebar model (pure; guarded against Go) ---", "// --- end sidebar model ---", activitySection(t)+`
const cut = (s, n) => (Array.from(s).length <= n ? s : Array.from(s).slice(0, n - 1).join("") + "…");
const r = [];
r.push(sessionTitleFit("Shell [j2viewer]", "j2viewer", 30, cut)); // room: as is
r.push(sessionTitleFit("Claude (yolo) [viewer]", "viewer", 16, cut)); // the label gives way
r.push(sessionTitleFit("Shell [j2viewer]", "j2viewer", 10, cut)); // no room for the label: the name alone
r.push(sessionTitleFit("Shell [a-very-long-name]", "a-very-long-name", 8, cut)); // the name itself is cut last
r.push(sessionTitleFit("Claude · commit message", "", 10, cut)); // unnamed: as before
console.log(r.join("|"));
`)
	want := `Shell [j2viewer]|Claude… [viewer]|[j2viewer]|[a-very…|Claude · …`
	if out != want {
		t.Fatalf("got  %s\nwant %s", out, want)
	}
}

// What a session is about takes the room that is left, and gives way first.
func TestTopicFitJS(t *testing.T) {
	t.Parallel()
	out := runPureJS(t, "sidebar.js", "// --- sidebar model (pure; guarded against Go) ---", "// --- end sidebar model ---", activitySection(t)+`
console.log([topicFit("Fix it", 6), topicFit("Fix the login", 8), topicFit("Fix the login", 3), topicFit("Fix", 3), topicFit("", -4), topicFit("a", -4)].join("|"));
`)
	if want := "Fix it|Fix the…|" + "|Fix||"; out != want {
		t.Fatalf("got  %s\nwant %s", out, want)
	}
}

var sidebarSessionWiring = []struct{ file, want, why string }{
	{"sidebar.js", `class="wsess`, "session sub-rows render under their worktree"},
	{"sidebar.js", "sessionTitleFit(r.label, r.name, room, elideNameMiddle)", "a narrow sub-row keeps the session's name"},
	{"sidebar.js", `<span class="wtopic">${esc(topic)}</span>`, "the row says what the session is about, escaped"},
	{"sessionlog.js", `l.depth === 0 && i > 0 ? " slgroup"`, "the main groups of alt+r stand apart"},
	{"sidebar.js", "openConsole(", "a click on a sub-row opens the console"},
	{"sidebar.js", "takeSessions", "the sessions event refreshes the rows"},
	{"live.js", "takeSessions(", "live.js forwards the sessions list to the sidebar"},
	{"style.css", ".wsess", "sub-rows are styled"},
}

func TestSidebarSessionsWired(t *testing.T) {
	t.Parallel()
	for _, c := range sidebarSessionWiring {
		if !strings.Contains(readStatic(t, c.file), c.want) {
			t.Errorf("%s lacks %q: %s", c.file, c.want, c.why)
		}
	}
}

// The Worktrees ◆ rows: a worktree's live HEADLESS tasks only (an interactive
// one is its session row; an ended one leaves), "◆ <kind> <target>" with the
// state and, once started, the elapsed time.
func TestWorktreeTaskRowsJS(t *testing.T) {
	t.Parallel()
	out := runPureJS(t, "sidebar.js", "// --- sidebar model (pure; guarded against Go) ---", "// --- end sidebar model ---", activitySection(t)+`
const now = Date.now();
const tasks = [
  { id: "a", kind: "review", key: "review — a1b2c3d..9f8e7d6", mode: "headless", state: "running", live: true, worktree: "/w/one", started: new Date(now - 65000).toISOString() },
  { id: "b", kind: "commit_message", key: "commit message — main @ abc", mode: "headless", state: "queued", live: true, worktree: "/w/one" },
  { id: "c", kind: "review", key: "review — x", mode: "interactive-background", state: "running", live: true, worktree: "/w/one" },
  { id: "d", kind: "review", key: "review — y", mode: "headless", state: "done", live: false, worktree: "/w/one" },
  { id: "e", kind: "review", key: "review — z", mode: "headless", state: "running", live: true, worktree: "/w/two" },
];
console.log(worktreeTaskRows(tasks, "/w/one", now).map((r) => r.id + ":" + r.text + ":" + r.meta).join("|"));
`)
	if want := "a:◆ review a1b2c3d..9f8e7d6:running 1m05s|b:◆ commit message main @ abc:queued"; out != want {
		t.Fatalf("got  %s\nwant %s", out, want)
	}
}
