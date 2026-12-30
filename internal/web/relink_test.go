package web

import (
	"context"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/workspace"
)

// relinkFixture is a standalone server on a with shop = [a, b] open and b's
// folder renamed to moved.
func relinkFixture(t *testing.T) (srv *Server, o *workspaceOwner, ts *httptest.Server, a, b, moved string) {
	t.Helper()
	srv, o, a, b = ownerFixture(t)
	if err := o.start(t.Context(), "shop"); err != nil {
		t.Fatal(err)
	}
	domain.Open(b).EnsureRepoID(t.Context())
	moved = b + "-renamed"
	if err := os.Rename(b, moved); err != nil {
		t.Fatal(err)
	}
	o.recheckMembers()
	ts = httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return srv, o, ts, a, b, moved
}

func relinkPost(t *testing.T, ts *httptest.Server, verb string, body map[string]string) (int, map[string]any) {
	t.Helper()
	var parts []string
	for k, v := range body {
		parts = append(parts, `"`+k+`":"`+strings.ReplaceAll(v, `\`, `\\`)+`"`)
	}
	return postJSONAny(t, ts, "/api/relink/"+verb, "{"+strings.Join(parts, ",")+"}")
}

func noticeIDsOf(t *testing.T, ts *httptest.Server) (ids []string, resp noticesResp) {
	t.Helper()
	r, err := http.Get(ts.URL + "/api/notifications")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	var buf strings.Builder
	if _, err := io.Copy(&buf, r.Body); err != nil {
		t.Fatal(err)
	}
	decodeBody(t, []byte(buf.String()), &resp)
	for _, n := range resp.Notices {
		ids = append(ids, n.ID)
	}
	return ids, resp
}

func hasNotice(ids []string, prefix string) bool {
	return slices.ContainsFunc(ids, func(id string) bool { return strings.HasPrefix(id, prefix) })
}

func TestRelinkRefusesPathsNobodyOffered(t *testing.T) {
	_, _, ts, a, b, moved := relinkFixture(t)
	for _, tc := range []struct {
		verb string
		body map[string]string
	}{
		{"find", map[string]string{"old": a}},      // there
		{"find", map[string]string{"old": "/etc"}}, // no member
		{"find", map[string]string{"old": ""}},     //
		{"check", map[string]string{"old": a, "path": moved}},
		{"run", map[string]string{"old": b, "new": moved}}, // never offered
	} {
		if code, _ := relinkPost(t, ts, tc.verb, tc.body); code != http.StatusBadRequest {
			t.Errorf("%s %v = %d, want 400", tc.verb, tc.body, code)
		}
	}
	if _, err := os.Stat(b); err == nil {
		var in []string
		_ = filepath.WalkDir(b, func(p string, _ fs.DirEntry, _ error) error { in = append(in, p); return nil })
		t.Fatalf("something was created at the old path: %q", in)
	}
}

func TestRelinkFindThenRunSleepingMember(t *testing.T) {
	srv, o, ts, a, b, moved := relinkFixture(t)
	ids, resp := noticeIDsOf(t, ts)
	if !hasNotice(ids, domain.RepoMissingNoticePrefix) || !resp.Unread {
		t.Fatalf("notices %v unread %v", ids, resp.Unread)
	}
	code, found := relinkPost(t, ts, "find", map[string]string{"old": b})
	cands, _ := found["candidates"].([]any)
	if code != 200 || len(cands) != 1 {
		t.Fatalf("find = %d %v", code, found)
	}
	c := cands[0].(map[string]any)
	if !model.SamePath(c["path"].(string), moved) || c["certain"] != true {
		t.Fatalf("candidate %v", c)
	}
	code, done := relinkPost(t, ts, "run", map[string]string{"old": b, "new": c["path"].(string)})
	if code != 200 || !strings.Contains(done["status"].(string), "is now") {
		t.Fatalf("run = %d %v", code, done)
	}
	info := srv.workspaceInfo()
	if len(info.Members) != 2 || info.Live != 0 || !model.SamePath(info.Members[0].Path, a) || !model.SamePath(info.Members[1].Path, moved) || info.Members[1].Missing {
		t.Fatalf("open = %+v", info)
	}
	if ws := workspace.Load(srv.workspacesPath()); !model.SamePath(ws[0].Repos[1], moved) {
		t.Fatalf("on disk %+v", ws)
	}
	if ids, _ := noticeIDsOf(t, ts); hasNotice(ids, domain.RepoMissingNoticePrefix) {
		t.Fatalf("the warning stays: %v", ids)
	}
	_ = o
}

// The repository the page shows goes: every read of it fails, the warning
// must not.
func TestRelinkServedRepository(t *testing.T) {
	isolateGlobal(t)
	a := newRepoDir(t, 1)
	srv := New(domain.Open(a))
	srv.reposPath = t.TempDir() + "/repos.toml"
	t.Cleanup(srv.Close)
	o := newWorkspaceOwner(srv)
	t.Cleanup(func() { o.close(); o.opening.Wait() })
	if err := o.start(t.Context(), ""); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	if ids, _ := noticeIDsOf(t, ts); hasNotice(ids, domain.RepoMissingNoticePrefix) {
		t.Fatal("warned about a repository that is there")
	}
	moved := a + "-renamed"
	if err := os.Rename(a, moved); err != nil {
		t.Fatal(err)
	}
	ids, resp := noticeIDsOf(t, ts)
	if !hasNotice(ids, domain.RepoMissingNoticePrefix) {
		t.Fatalf("notices %v", ids)
	}
	old := resp.Notices[0].Actions[0].Old
	code, chk := relinkPost(t, ts, "check", map[string]string{"old": old, "path": moved})
	if code != 200 {
		t.Fatalf("check = %d %v", code, chk)
	}
	if code, done := relinkPost(t, ts, "run", map[string]string{"old": old, "new": moved}); code != 200 {
		t.Fatalf("run = %d %v", code, done)
	}
	if got := srv.service().Root(); !model.SamePath(got, moved) {
		t.Fatalf("serving %q", got)
	}
}

func TestMissingNoticeDismissals(t *testing.T) {
	srv, _, ts, _, _, _ := relinkFixture(t)
	ids, _ := noticeIDsOf(t, ts)
	if code, _ := postJSONAny(t, ts, "/api/notifications/session", `{"id":"`+ids[0]+`"}`); code != 200 {
		t.Fatal(code)
	}
	srv.notices.reset() // a switch to another member
	if again, _ := noticeIDsOf(t, ts); hasNotice(again, domain.RepoMissingNoticePrefix) {
		t.Fatal("back after Not now")
	}
	srv.away.reset()
	if code, _ := postJSONAny(t, ts, "/api/notifications/dismiss", `{"id":"`+ids[0]+`"}`); code != 200 {
		t.Fatal(code)
	}
	srv.away.reset()
	if again, _ := noticeIDsOf(t, ts); hasNotice(again, domain.RepoMissingNoticePrefix) {
		t.Fatal("back after Never")
	}
}

func TestMovedFromNoticeAndAccept(t *testing.T) {
	isolateGlobal(t)
	a := newRepoDir(t, 1)
	domain.Open(a).EnsureRepoID(t.Context())
	moved := a + "-renamed"
	if err := os.Rename(a, moved); err != nil {
		t.Fatal(err)
	}
	srv := New(domain.Open(moved))
	srv.reposPath = t.TempDir() + "/repos.toml"
	t.Cleanup(srv.Close)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	ids, _ := noticeIDsOf(t, ts)
	if !slices.Contains(ids, domain.RepoMovedFromNoticeID) {
		t.Fatalf("notices %v", ids)
	}
	if code, chk := relinkPost(t, ts, "check", map[string]string{"old": a, "path": ""}); code != 200 || chk["certain"] != true {
		t.Fatalf("check itself = %d %v", code, chk)
	}
	if code, r := relinkPost(t, ts, "accept", nil); code != 200 {
		t.Fatalf("accept = %d %v", code, r)
	}
	if ids, _ := noticeIDsOf(t, ts); slices.Contains(ids, domain.RepoMovedFromNoticeID) {
		t.Fatal("still offered")
	}
}

// Under a terminal the reconnect is the terminal's: it holds what is open.
func TestRelinkRunAsksTheTerminal(t *testing.T) {
	isolateGlobal(t)
	srv, _, b := wsServer(t)
	domain.Open(b).EnsureRepoID(t.Context())
	moved := b + "-renamed"
	if err := os.Rename(b, moved); err != nil {
		t.Fatal(err)
	}
	var got domain.WorkspaceRequest
	srv.SetWorkspaceActor(func(_ context.Context, req domain.WorkspaceRequest) (domain.WorkspaceReply, error) {
		got = req
		return domain.WorkspaceReply{Status: "b is now x", Left: []domain.RelinkLeft{{Reason: domain.RelinkSubmodules}}}, nil
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	if code, f := relinkPost(t, ts, "find", map[string]string{"old": b}); code != 200 {
		t.Fatalf("find = %d %v", code, f)
	}
	code, done := relinkPost(t, ts, "run", map[string]string{"old": b, "new": moved})
	if code != 200 || done["status"] != "b is now x" {
		t.Fatalf("run = %d %v", code, done)
	}
	if got.Kind != "relink" || len(got.Args) != 2 || !model.SamePath(got.Args[0], b) || !model.SamePath(got.Args[1], moved) {
		t.Fatalf("asked %+v", got)
	}
	if ids, _ := noticeIDsOf(t, ts); !slices.Contains(ids, noticeRelinkLeft) {
		t.Fatalf("what stayed is not told: %v", ids)
	}
}

// A member the terminal says went (or returned) is read again by the page:
// its own last read said it was there, and outranks the push.
func TestMissingFlipIsAMemberChange(t *testing.T) {
	isolateGlobal(t)
	srv, a, b := wsServer(t)
	push := func(gone bool) int {
		srv.SetWorkspace(&domain.WorkspaceInfo{Name: "shop", Members: []domain.WorkspaceMember{{Path: a}, {Path: b, Missing: gone}}})
		srv.mu.Lock()
		defer srv.mu.Unlock()
		return srv.ws.changes[model.KeyOf(b)]
	}
	there := push(false)
	gone := push(true)
	if gone == there {
		t.Fatal("going is no change")
	}
	if push(true) != gone {
		t.Fatal("the same push again is a change")
	}
	if push(false) == gone {
		t.Fatal("returning is no change")
	}
}

// The data moved but the page could not follow (an operation started): that
// is no failure, and what stayed behind is still told.
func TestRelinkMovedButNotShown(t *testing.T) {
	srv, o, _, _, b, moved := relinkFixture(t)
	if err := os.WriteFile(moved+"/.gitmodules", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	srv.svc.Store(domain.Open(moved)) // b is the one on the page
	srv.opMu.Lock()
	srv.cur = &opRun{}
	srv.opMu.Unlock()
	reply, err := o.relink(t.Context(), b, moved)
	if err != nil || len(reply.Left) != 1 || !strings.Contains(reply.Status, "is now") || !strings.Contains(reply.Status, errOpBusy.Error()) {
		t.Fatalf("reply %+v, err %v", reply, err)
	}
}
