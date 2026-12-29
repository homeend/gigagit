package web

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// In a workspace every line of an operation names the repository it started
// in: main is in every member, so "pushing" alone does not say what is
// pushed. The tag is taken once, at the start, and the result line keeps it
// although the operation is over by then.
func TestOpLinesNameTheRepository(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; the JS guard needs it")
	}
	src, err := os.ReadFile(filepath.Join("static", "ops.js"))
	if err != nil {
		t.Fatal(err)
	}
	script := `
const lines = [], el = { disabled: false, value: "" };
const $ = () => el, state = { op: null };
let live = "[aaa] ";
const repoTag = () => live, opLine = (t) => lines.push(t);
const nop = () => {}, fetchLocks = nop, hideModal = nop, hideDrift = nop, refreshAfterOp = nop, fetchHealth = nop, lockHint = () => "";
const fetchStatus = () => Promise.resolve(), renderCommits = nop;
let es;
class EventSource { constructor() { es = this; this.readyState = 0; } close() {} }
EventSource.CLOSED = 2;
` + funcBody(t, string(src), "function followOp(") + "\n}\n" + funcBody(t, string(src), "function handleOpEvent(") + "\n}\n" + `
const run = (...evs) => { followOp("1", "pushing", "push"); live = "[bbb] "; evs.forEach(handleOpEvent); live = "[aaa] "; };
run({ type: "progress", step: "pushing", detail: "origin main" }, { type: "done", ok: true, changed: true, summary: "pushed" });
run({ type: "done", ok: false, error: "no remote" });
followOp("2", "pushing", "push"); es.onerror(); es.readyState = 2; es.onerror();
live = "";
followOp("3", "pushing", "push"); handleOpEvent({ type: "done", ok: true, summary: "pushed" });
console.log(lines.join("\n"));
`
	file := filepath.Join(t.TempDir(), "run.mjs")
	if err := os.WriteFile(file, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, file).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	want := strings.Join([]string{
		"⟳ [aaa] pushing…", "⟳ [aaa] pushing origin main…", "[aaa] pushed",
		"⟳ [aaa] pushing…", "[aaa] error: no remote",
		"⟳ [aaa] pushing…", "⟳ [aaa] reconnecting…", "[aaa] error: lost connection to operation — repo state refreshed",
		"⟳ pushing…", "pushed",
	}, "\n")
	if got := strings.TrimSpace(string(out)); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}
