package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/workspace"
)

// A repository whose folder is gone, on the page (spec
// 2026-12-29-repo-relink; the TUI's relink_notice.go and relink_popup.go):
// the warning in the notification centre, the search, and the reconnect,
// which the workspace's owner carries out.

// noticeRelinkLeft lists what a reconnect left at the old path.
const noticeRelinkLeft = "relink_left"

type relinkState struct {
	mu sync.Mutex
	// offered is what /find and /check answered per old path: /run takes
	// nothing else.
	offered map[model.CheckoutKey][]string
	left    []string // the last reconnect's leftovers, until dismissed
	// main is the served repository's main path, read while it was there.
	mainSvc *domain.Service
	main    string
}

func init() {
	RegisterRoutes(func(mux *http.ServeMux, s *Server) {
		mux.HandleFunc("POST /api/relink/find", writeGuard(s.handleRelinkFind))
		mux.HandleFunc("POST /api/relink/check", writeGuard(s.handleRelinkCheck))
		mux.HandleFunc("POST /api/relink/run", writeGuard(s.handleRelinkRun))
		mux.HandleFunc("POST /api/relink/accept", writeGuard(s.handleRelinkAccept))
	})
}

// servedMain is the served repository's main path, "" when it was never read.
func (s *Server) servedMain(ctx context.Context) string {
	svc := s.service()
	s.relink.mu.Lock()
	known, main := s.relink.mainSvc == svc, s.relink.main
	s.relink.mu.Unlock()
	if known {
		return main
	}
	main, err := svc.RepoMainPath(ctx)
	if err != nil {
		return ""
	}
	s.relink.mu.Lock()
	s.relink.mainSvc, s.relink.main = svc, main
	s.relink.mu.Unlock()
	return main
}

// awayRepos is the repositories the page holds whose folders are not there:
// the open workspace's members, else the served one.
func (s *Server) awayRepos(ctx context.Context) []domain.WorkspaceMember {
	var held []domain.WorkspaceMember
	if info := s.workspaceInfo(); info != nil {
		held = info.Members
	} else if main := s.servedMain(ctx); main != "" {
		held = []domain.WorkspaceMember{{Path: main, Label: filepath.Base(main)}}
	}
	var out []domain.WorkspaceMember
	for _, m := range held {
		if folderGone(m.Path) {
			out = append(out, m)
		}
	}
	return out
}

func folderGone(p string) bool {
	st, err := os.Stat(p)
	return errors.Is(err, fs.ErrNotExist) || err == nil && !st.IsDir()
}

// awayPoll is how often the page's server looks whether the folders are there
// (nothing reports a renamed one).
const awayPoll = 5 * time.Second

// awayLoop tells the tabs when a repository goes or returns.
func (s *Server) awayLoop(stop <-chan struct{}) {
	t := time.NewTicker(awayPoll)
	defer t.Stop()
	was := ""
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		var now strings.Builder
		for _, m := range s.awayRepos(context.Background()) {
			now.WriteString(m.Path + "\n")
		}
		if now.String() != was {
			was = now.String()
			s.fanOutWorkspace("notices", "")
			s.fanOutWorkspace("workspace", "")
		}
	}
}

func isAwayNotice(id string) bool { return strings.HasPrefix(id, domain.RepoMissingNoticePrefix) }

// awayNotices is the warnings that need no repository to read, dismissals
// applied: a missing one, and what the last reconnect left behind.
func (s *Server) awayNotices(ctx context.Context) []noticeWire {
	var out []noticeWire
	store := s.promptStore()
	away := s.awayRepos(ctx)
	live := map[string]bool{noticeRelinkLeft: true}
	for _, m := range away {
		live[domain.RepoMissingNoticeID(m.Path)] = true
	}
	s.away.keepOnly("", live)
	for _, m := range away {
		id := domain.RepoMissingNoticeID(m.Path)
		if s.away.isDismissed("", id) || store != nil && store.DismissedNotices(domain.RepoMissingKey(m.Path))[id] {
			continue
		}
		out = append(out, noticeWire{
			ID: id, Title: m.Label + " is missing", Detail: []string{m.Path + " is not there any more."},
			Actions: append([]noticeAction{
				{Label: "Find the renamed repository", Relink: "find", Old: m.Path, Keep: true},
				{Label: "Choose its folder…", Relink: "choose", Old: m.Path, Keep: true},
			}, notNowNever(id)...),
		})
	}
	s.relink.mu.Lock()
	left := s.relink.left
	s.relink.mu.Unlock()
	if len(left) > 0 && !s.away.isDismissed("", noticeRelinkLeft) {
		out = append(out, noticeWire{ID: noticeRelinkLeft, Title: "Some of the reconnected repository's data stayed where it was", Detail: left,
			Actions: []noticeAction{{Label: "OK", Session: true}}})
	}
	return out
}

// dismissAway is "Never for this repo" on a missing repository's warning.
func (s *Server) dismissAway(ctx context.Context, id string) error {
	store := s.promptStore()
	if store == nil {
		return errors.New("no state dir for dismissals")
	}
	for _, m := range s.awayRepos(ctx) {
		if domain.RepoMissingNoticeID(m.Path) == id {
			return store.DismissNotice(domain.RepoMissingKey(m.Path), id)
		}
	}
	return errors.New("unknown notice id")
}

// movedFromNotice is the TUI's: the served repository was known under
// another path.
func movedFromNotice(_ context.Context, _ *Server, _ *domain.Service, h model.RepoHealth, _ map[string]bool) []noticeWire {
	if h.MovedFrom == "" {
		return nil
	}
	n := noticeWire{ID: domain.RepoMovedFromNoticeID}
	was := "This repository used to be at " + h.MovedFrom + "."
	if h.OldPathTaken {
		n.Title = "What gg saved under this repository's old path stays there"
		n.Detail = []string{was, "Another repository is at that path now, and gg cannot tell which of the two its notes, bookmarks and shelves belong to."}
		n.Actions = []noticeAction{{Label: "OK", Accept: true}}
		return []noticeWire{n}
	}
	n.Title = "This repository was renamed or moved"
	n.Detail = []string{was, "What gg saved for it there (notes, bookmarks, shelves, private config) can be connected to it again."}
	n.Actions = []noticeAction{
		{Label: "Reconnect its saved data", Relink: "here", Old: h.MovedFrom, Keep: true},
		{Label: labelNotNow, Session: true},
		{Label: labelNever, Accept: true},
	}
	return []noticeWire{n}
}

func (s *Server) handleRelinkAccept(w http.ResponseWriter, r *http.Request) {
	if err := s.service().AcceptRepoPath(r.Context()); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

type relinkReq struct {
	Old  string `json:"old"`
	Path string `json:"path"`
	New  string `json:"new"`
}

// relinkRequest reads a request about a repository the page may reconnect:
// a missing one, or the served one's former path. ok = false: answered.
func (s *Server) relinkRequest(w http.ResponseWriter, r *http.Request) (req relinkReq, ok bool) {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("bad request body"))
		return req, false
	}
	if req.Old != "" {
		for _, m := range s.awayRepos(r.Context()) {
			if model.SamePath(m.Path, req.Old) {
				req.Old = m.Path
				return req, true
			}
		}
		if id := s.service().EnsureRepoID(r.Context()); id.MovedFrom != "" && !id.Taken && model.SamePath(id.MovedFrom, req.Old) {
			req.Old = id.MovedFrom
			return req, true
		}
	}
	writeErr(w, http.StatusBadRequest, errors.New("that repository is not missing"))
	return req, false
}

type relinkCandidateWire struct {
	Path       string `json:"path"`
	Certain    bool   `json:"certain"`
	ParentGone bool   `json:"parent_gone"`
}

func (s *Server) offer(old string, cs ...domain.RelinkCandidate) []relinkCandidateWire {
	out := make([]relinkCandidateWire, 0, len(cs))
	s.relink.mu.Lock()
	defer s.relink.mu.Unlock()
	if s.relink.offered == nil {
		s.relink.offered = map[model.CheckoutKey][]string{}
	}
	k := model.KeyOf(old)
	for _, c := range cs {
		out = append(out, relinkCandidateWire{c.Main, c.Certain, c.ParentGone})
		s.relink.offered[k] = append(s.relink.offered[k], c.Main)
	}
	return out
}

func (s *Server) handleRelinkFind(w http.ResponseWriter, r *http.Request) {
	req, ok := s.relinkRequest(w, r)
	if !ok {
		return
	}
	res, err := domain.FindMovedRepo(r.Context(), s.reposStatePath(), req.Old)
	if err != nil {
		writeErr(w, http.StatusConflict, relinkWords(err))
		return
	}
	saved, err := domain.RelinkSummary(r.Context(), req.Old)
	if err != nil {
		writeErr(w, http.StatusConflict, relinkWords(err))
		return
	}
	writeJSON(w, map[string]any{"no_id": res.NoID, "truncated": res.Truncated, "candidates": s.offer(req.Old, res.Candidates...), "saved": relinkSaved(saved)})
}

// handleRelinkCheck looks at one folder; no path = the served repository.
func (s *Server) handleRelinkCheck(w http.ResponseWriter, r *http.Request) {
	req, ok := s.relinkRequest(w, r)
	if !ok {
		return
	}
	path := strings.TrimSpace(req.Path)
	if path == "" {
		path = s.servedMain(r.Context())
	}
	if home, err := os.UserHomeDir(); err == nil && (path == "~" || strings.HasPrefix(path, "~/")) {
		path = filepath.Join(home, strings.TrimPrefix(path, "~"))
	}
	if !filepath.IsAbs(path) {
		writeErr(w, http.StatusConflict, errors.New("give the folder's full path"))
		return
	}
	c, err := domain.CheckRelinkTarget(r.Context(), req.Old, path)
	if err != nil {
		writeErr(w, http.StatusConflict, relinkWords(err))
		return
	}
	saved, err := domain.RelinkSummary(r.Context(), req.Old)
	if err != nil {
		writeErr(w, http.StatusConflict, relinkWords(err))
		return
	}
	o := s.offer(req.Old, c)[0]
	writeJSON(w, map[string]any{"path": o.Path, "certain": o.Certain, "parent_gone": o.ParentGone, "saved": relinkSaved(saved)})
}

func (s *Server) handleRelinkRun(w http.ResponseWriter, r *http.Request) {
	req, ok := s.relinkRequest(w, r)
	if !ok {
		return
	}
	target := ""
	s.relink.mu.Lock()
	for _, p := range s.relink.offered[model.KeyOf(req.Old)] {
		if req.New != "" && model.SamePath(p, req.New) {
			target = p
		}
	}
	s.relink.mu.Unlock()
	if target == "" {
		writeErr(w, http.StatusBadRequest, errors.New("that folder was not checked"))
		return
	}
	if s.opInFlight() {
		writeErr(w, http.StatusConflict, errOpBusy)
		return
	}
	s.mu.Lock()
	actor := s.ws.actor
	s.mu.Unlock()
	if actor == nil {
		writeErr(w, http.StatusConflict, errors.New("reconnecting is not available here"))
		return
	}
	// A switched page reloads and drops this request: the change goes on.
	reply, err := actor(context.WithoutCancel(r.Context()), domain.WorkspaceRequest{Kind: "relink", Args: []string{req.Old, target}})
	if err != nil {
		writeErr(w, http.StatusConflict, relinkWords(err))
		return
	}
	s.relink.mu.Lock()
	delete(s.relink.offered, model.KeyOf(req.Old))
	s.relink.left = relinkLeftLines(reply.Left)
	s.relink.mu.Unlock()
	s.away.undismiss("", noticeRelinkLeft)
	s.fanOutWorkspace("notices", "")
	writeJSON(w, map[string]any{"status": reply.Status})
}

// relink is the standalone owner's reconnect: move what is saved, then follow
// the repository to its new path.
func (o *workspaceOwner) relink(ctx context.Context, oldMain, newMain string) (domain.WorkspaceReply, error) {
	s := o.s
	served := s.servedMain(ctx)
	root := s.service().Root()
	rep, err := domain.RelinkRepository(ctx, domain.RelinkRequest{OldMain: oldMain, NewMain: newMain, ReposState: s.reposStatePath()}, nil)
	if err != nil {
		return domain.WorkspaceReply{}, err
	}
	oldName, name := filepath.Base(rep.Move.OldMain), filepath.Base(rep.Move.NewMain)
	domain.Sessions().MoveDirs(rep.Move.Path, oldName, name)
	if oldName == name {
		name = rep.Move.NewMain
	}
	reply := domain.WorkspaceReply{Status: fmt.Sprintf("%s is now %s", oldName, name), Left: rep.Left}

	shown := model.SamePath(served, oldMain) || model.SamePath(served, newMain)
	if p, ok := rep.Move.Path(root); ok {
		root = p
	}
	if statErr(root) != nil {
		root = newMain
	}
	o.mu.Lock()
	open := o.name
	for _, m := range o.members {
		if model.SamePath(m.path, newMain) { // it holds a service from before
			stopWatch(m)
			m.svc, m.dir = nil, nil
		}
	}
	if model.SamePath(o.openedIn, oldMain) {
		o.openedIn = newMain
	}
	o.mu.Unlock()
	if open != "" {
		if e, ok := workspace.Find(workspace.NormalizeEntries(workspace.Load(s.workspacesPath())), open); ok {
			live, liveRoot := served, root
			if shown {
				live = newMain // identity first: the page must hear a member switch, not a leave
			}
			o.install(e, live, liveRoot)
		}
	}
	if shown {
		if err := o.adopt(ctx, root); err != nil {
			// The data has moved all the same: said, never a failure.
			reply.Status += ", but the page could not switch to it: " + err.Error()
		}
	}
	return reply, nil
}

// relinkWords is a refusal in the TUI's words.
func relinkWords(err error) error {
	switch {
	case errors.Is(err, domain.ErrRelinkOldPathTaken):
		return errors.New("Another repository is at the old path now, so what is saved there may belong to either. gg does not move it.")
	case errors.Is(err, domain.ErrRelinkBusy):
		return errors.New("An operation is running in this repository, or another gg is reconnecting one. Try again when it is done.")
	case errors.Is(err, domain.ErrRelinkNotRepo):
		return errors.New("That folder is not a git repository.")
	}
	return err
}

// relinkSaved names what is saved for the repository, "" when nothing is.
func relinkSaved(n map[string]int) string {
	var parts []string
	for _, k := range []struct{ kind, one, many string }{
		{"notes", "1 note", "notes"}, {"bookmark", "1 bookmark", "bookmarks"}, {"shelf", "1 shelved item", "shelved items"},
		{"previews", "1 saved comparison", "saved comparisons"}, {"agents", "1 agent session", "agent sessions"},
		{"prefix", "1 branch prefix", "branch prefixes"}, {"profile", "1 profile", "profiles"},
		{"texttemplates", "1 text template", "text templates"}, {"config", "private config", ""},
	} {
		switch c := n[k.kind]; {
		case c == 1 || c > 1 && k.many == "":
			parts = append(parts, k.one)
		case c > 1:
			parts = append(parts, fmt.Sprintf("%d %s", c, k.many))
		}
	}
	return strings.Join(parts, ", ")
}

// relinkLeftLines says what stayed at the old path, and why (the TUI's words).
func relinkLeftLines(left []domain.RelinkLeft) []string {
	var out []string
	for _, l := range left {
		switch l.Reason {
		case domain.RelinkConfigKept:
			out = append(out, "The new path already has a private config. The old one was left at "+l.Path+".")
		case domain.RelinkConfigShared:
			out = append(out, "Another repository uses the same private config, so it was copied. The old one stays at "+l.Path+".")
		case domain.RelinkNewerGG:
			out = append(out, l.Path+" was written by a newer gg and was left as it is.")
		case domain.RelinkDocsShared:
			out = append(out, "Another repository may own the session documents in "+l.Path+", so they were left there.")
		case domain.RelinkDocsInUse:
			out = append(out, "Another running gg shows the session documents in "+l.Path+", so they were left there. Reconnect the repository in that gg too and they follow.")
		case domain.RelinkSubmodules:
			out = append(out, "If you opened its submodules as repositories of their own, what gg saved for those stays under the old path.")
		case domain.RelinkWorktreeRepair:
			out = append(out, "git could not repair the link of the worktree "+l.Path+": "+l.Detail)
		default:
			out = append(out, l.Path+" could not be carried over: "+l.Detail)
		}
	}
	return out
}
