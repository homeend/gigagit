package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/domain"
)

// branchesRepo is a repository on main with a merged branch a and two
// unmerged ones, x and y.
func branchesRepo(t *testing.T) string {
	t.Helper()
	dir := newRepoDir(t, 1)
	gitRun(t, dir, "branch", "a")
	for _, b := range []string{"x", "y"} {
		gitRun(t, dir, "checkout", "-b", b, "main")
		gitRun(t, dir, "commit", "--allow-empty", "-m", "work on "+b)
	}
	gitRun(t, dir, "checkout", "main")
	return dir
}

func localBranches(t *testing.T, dir string) string {
	t.Helper()
	return strings.Join(strings.Fields(gitRun(t, dir, "for-each-ref", "--format=%(refname)", "refs/heads")), " ")
}

// answerOp answers the parked questions in order, checking each one's id, and
// returns the done event.
func answerOp(t *testing.T, srv *Server, ts *httptest.Server, body string, answers ...[2]string) map[string]any {
	t.Helper()
	opID := startOpBody(t, ts, body)
	run := srv.opByID(opID)
	if run == nil {
		t.Fatal("run not found")
	}
	for _, a := range answers {
		waitDecision(t, run)
		run.mu.Lock()
		req := run.pending
		run.mu.Unlock()
		if req.ID != a[0] {
			t.Fatalf("question %q, want %q", req.ID, a[0])
		}
		if code := postJSON(t, ts, "/api/op/"+opID+"/decide", `{"option":"`+a[1]+`"}`, "application/json", "", nil); code != http.StatusOK {
			t.Fatalf("decide %s = %d", a[1], code)
		}
	}
	events := readSSE(t, ts, opID, 30*time.Second)
	return events[len(events)-1]
}

func TestOpHTTPDeleteBranches(t *testing.T) {
	t.Parallel()
	const all = `{"op":"delete-branches","branches":["a","x","y"]}`
	cases := []struct {
		name    string
		answers [][2]string
		left    string
		changed bool
		summary string
	}{
		{"UnmergedForce", [][2]string{{"delete-branches", "delete"}, {"branches-unmerged", "force-delete"}},
			"refs/heads/main", true, "deleted 3 branches"},
		{"Keep", [][2]string{{"delete-branches", "delete"}, {"branches-unmerged", "keep"}},
			"refs/heads/main refs/heads/x refs/heads/y", true, "deleted 1 branch; kept x, y (not fully merged)"},
		{"Abort", [][2]string{{"delete-branches", "abort"}},
			"refs/heads/a refs/heads/main refs/heads/x refs/heads/y", false, "cancelled"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := branchesRepo(t)
			srv := New(domain.Open(dir))
			done := answerOp(t, srv, serve(t, srv), all, c.answers...)
			if done["ok"] != true || done["changed"] != c.changed || done["summary"] != c.summary {
				t.Errorf("done = %v", done)
			}
			if got := localBranches(t, dir); got != c.left {
				t.Errorf("left %q, want %q", got, c.left)
			}
		})
	}
}

// Only local branches are ever deleted: a tag or a remote branch named by the
// page is reported, and its ref stays.
func TestOpHTTPDeleteBranchesOnlyLocalBranches(t *testing.T) {
	t.Parallel()
	dir := branchesRepo(t)
	gitRun(t, dir, "tag", "v1")
	gitRun(t, dir, "update-ref", "refs/remotes/origin/main", "main")
	srv := New(domain.Open(dir))
	done := answerOp(t, srv, serve(t, srv), `{"op":"delete-branches","branches":["a","v1","origin/main"]}`,
		[2]string{"delete-branches", "delete"})
	if sum, _ := done["summary"].(string); !strings.Contains(sum, "no such branch: v1, origin/main") {
		t.Errorf("summary = %q", sum)
	}
	if got := localBranches(t, dir); strings.Contains(got, "refs/heads/a ") {
		t.Errorf("a is still there: %q", got)
	}
	gitRun(t, dir, "rev-parse", "--verify", "refs/tags/v1")
	gitRun(t, dir, "rev-parse", "--verify", "refs/remotes/origin/main")
}

func TestOpHTTPDeleteBranchesBadNames(t *testing.T) {
	t.Parallel()
	dir := branchesRepo(t)
	ts := serve(t, New(domain.Open(dir)))
	before := localBranches(t, dir)
	for _, body := range []string{
		`{"op":"delete-branches"}`,
		`{"op":"delete-branches","branches":[]}`,
		`{"op":"delete-branches","branches":[""]}`,
		`{"op":"delete-branches","branches":["a","--force"]}`,
	} {
		var out struct {
			Error string `json:"error"`
		}
		if code := postJSON(t, ts, "/api/op", body, "application/json", "", &out); code != http.StatusBadRequest {
			t.Errorf("%s: code %d, want 400", body, code)
		}
	}
	if got := localBranches(t, dir); got != before {
		t.Errorf("branches changed: %q", got)
	}
}
