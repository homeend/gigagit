package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/homeend/gigagit/internal/clock"
	"github.com/homeend/gigagit/internal/domain"
)

// The agent sessions window (the TUI's alt+r): every session ever started in
// gg, grouped and searched here so both frontends show the same rows. A
// request names a session by its key; no path or command comes from the page.

type sessionLogRowWire struct {
	Key      string `json:"key"`
	Label    string `json:"label"` // the agent and the user's name for it
	Title    string `json:"title"`
	Yolo     bool   `json:"yolo"`
	Time     string `json:"time"`
	Run      string `json:"run"`               // "", "here", "elsewhere"
	Live     string `json:"live,omitempty"`    // the running session's id
	Refusal  string `json:"refusal,omitempty"` // why it cannot be resumed
	Worktree string `json:"worktree"`
	OneMode  bool   `json:"one_mode,omitempty"` // no yolo mode to switch to
}

type sessionLogLineWire struct {
	Depth int                `json:"depth"`
	Kind  string             `json:"kind"` // day, repo, branch, session
	Text  string             `json:"text,omitempty"`
	Path  string             `json:"path,omitempty"`
	Gone  bool               `json:"gone,omitempty"` // the worktree is no longer there
	Row   *sessionLogRowWire `json:"row,omitempty"`
}

type sessionLogWire struct {
	View  string               `json:"view"` // day, repo
	Total int                  `json:"total"`
	Best  int                  `json:"best"` // the line the cursor starts on; -1 = none
	Lines []sessionLogLineWire `json:"lines"`
}

func (s *Server) registerSessionLog(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/session-log", s.handleSessionLog)
	mux.HandleFunc("POST /api/session-log-view", writeGuard(s.handleSessionLogView))
	mux.HandleFunc("POST /api/session-forget", writeGuard(s.handleSessionForget))
	mux.HandleFunc("POST /api/session-resume", writeGuard(s.handleSessionResume))
}

// openRepoPaths are the open workspace's members, else the one repository.
func (s *Server) openRepoPaths(r *http.Request) (paths []string, workspace bool) {
	if info := s.workspaceInfo(); info != nil {
		for _, m := range info.Members {
			paths = append(paths, m.Path)
		}
		return paths, true
	}
	if p, err := s.service().RepoMainPath(r.Context()); err == nil {
		return []string{p}, false
	}
	return []string{s.service().Root()}, false
}

func (s *Server) handleSessionLog(w http.ResponseWriter, r *http.Request) {
	rows, err := domain.SessionLog(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	p := r.URL.Query()
	q := domain.SessionLogQuery{Text: p.Get("q"), Now: clock.Now()}
	view := p.Get("view")
	if view != "day" && view != "repo" {
		view = "day"
		if st := s.promptStore(); st != nil && st.SessionLogByRepo() {
			view = "repo"
		}
	}
	if view == "repo" {
		q.View = domain.SessionLogByRepo
	}
	open, workspace := s.openRepoPaths(r)
	if workspace {
		q.First = open
	}
	if p.Get("scope") == "open" {
		q.Only = open
	}
	lines, best := domain.SessionLogTree(rows, q)
	out := sessionLogWire{View: view, Total: len(rows), Best: best, Lines: make([]sessionLogLineWire, 0, len(lines))}
	for _, l := range lines {
		out.Lines = append(out.Lines, sessionLogLine(l))
	}
	writeJSON(w, out)
}

func sessionLogLine(l domain.SessionLogLine) sessionLogLineWire {
	out := sessionLogLineWire{Depth: l.Depth, Text: l.Text, Path: l.Path}
	switch l.Kind {
	case domain.LineDay:
		out.Kind, out.Text = "day", sessionLogDay(l.Day)
	case domain.LineRepo:
		out.Kind = "repo"
	case domain.LineBranch:
		out.Kind = "branch"
		_, err := os.Stat(l.Path)
		out.Gone = os.IsNotExist(err)
		if out.Text == "" {
			out.Text = "(detached HEAD)"
		}
	default:
		r := l.Row
		out.Kind = "session"
		out.Row = &sessionLogRowWire{Key: r.Key, Label: domain.SessionTitle(r.Label, r.Name), Title: r.Title, Yolo: r.Yolo,
			Time: r.LastUsed.In(clock.Now().Location()).Format("15:04"), Worktree: r.Worktree, Refusal: noResumeText(*r), OneMode: !domain.SwitchesYolo(r.Agent)}
		switch r.Run {
		case domain.SessionHere:
			out.Row.Run, out.Row.Live = "here", string(r.Live)
		case domain.SessionElsewhere:
			out.Row.Run = "elsewhere"
		}
	}
	return out
}

// sessionLogDay is the TUI's logDayText.
func sessionLogDay(day time.Time) string {
	y, m, d := clock.Now().In(day.Location()).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, day.Location())
	switch {
	case day.Equal(today):
		return "Today"
	case day.Equal(today.AddDate(0, 0, -1)):
		return "Yesterday"
	}
	return day.Format(time.DateOnly)
}

// noResumeText is the TUI's noResumeText.
func noResumeText(r domain.SessionLogRow) string {
	switch r.NoResume {
	case "":
		return ""
	case domain.NoResumeAmbiguous:
		return "cannot be resumed: two Codex sessions started here at the same moment"
	}
	return "cannot be resumed: gg does not know this agent's session id"
}

// handleSessionLogView remembers the grouping, for the terminal's window too.
func (s *Server) handleSessionLogView(w http.ResponseWriter, r *http.Request) {
	var q struct {
		View string `json:"view"`
	}
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil || (q.View != "day" && q.View != "repo") {
		writeErr(w, http.StatusBadRequest, errors.New("view is day or repo"))
		return
	}
	if st := s.promptStore(); st != nil {
		if err := st.SetSessionLogByRepo(q.View == "repo"); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}
	writeJSON(w, map[string]any{"view": q.View})
}

// loggedSession finds the session a request names; false = answered.
func loggedSession(w http.ResponseWriter, r *http.Request, key string) (domain.SessionLogRow, bool) {
	rows, err := domain.SessionLog(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return domain.SessionLogRow{}, false
	}
	for _, row := range rows {
		if row.Key == key {
			return row, true
		}
	}
	writeErr(w, http.StatusNotFound, errors.New("that session is no longer in the list"))
	return domain.SessionLogRow{}, false
}

var errSessionRuns = errors.New("it is running: end it first")

func (s *Server) handleSessionForget(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Key string `json:"key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	row, ok := loggedSession(w, r, q.Key)
	if !ok {
		return
	}
	if row.Run != domain.SessionNotRunning {
		writeErr(w, http.StatusConflict, errSessionRuns)
		return
	}
	if err := domain.ForgetSession(row.Key); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

type sessionResumeReq struct {
	Key          string `json:"key"`
	Yolo         bool   `json:"yolo"`          // the mode to resume in
	MainCheckout bool   `json:"main_checkout"` // the user agreed: its worktree is gone
	Approve      bool   `json:"approve"`
	Cols         int    `json:"cols"`
	Rows         int    `json:"rows"`
}

// refuseResume answers 409 with a reason the page acts on.
func refuseResume(w http.ResponseWriter, reason, msg string, more map[string]any) {
	out := map[string]any{"error": msg, "reason": reason}
	for k, v := range more {
		out[k] = v
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusConflict)
	_ = json.NewEncoder(w).Encode(out)
}

// handleSessionResume opens a listed session: the running one as it is, an
// ended one resumed in its worktree. Reasons for a 409: running, elsewhere,
// no_resume, repo_gone, worktree_only, worktree_gone (ask, then repeat with
// main_checkout), switch (show `worktree` first, then repeat).
func (s *Server) handleSessionResume(w http.ResponseWriter, r *http.Request) {
	var q sessionResumeReq
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	row, ok := loggedSession(w, r, q.Key)
	if !ok {
		return
	}
	switch {
	case row.Run == domain.SessionHere && q.Yolo != row.Yolo:
		refuseResume(w, "running", errSessionRuns.Error(), nil)
		return
	case row.Run == domain.SessionHere:
		s.writeStarted(w, row.Live, "", "")
		return
	case row.Run == domain.SessionElsewhere:
		refuseResume(w, "elsewhere", "it runs in another gg — two agents must not write one conversation", nil)
		return
	case row.NoResume != "":
		refuseResume(w, "no_resume", noResumeText(row), nil)
		return
	case q.Yolo != row.Yolo && !domain.SwitchesYolo(row.Agent):
		refuseResume(w, "no_resume", row.Label+" never asks before it acts: it has no other mode", nil)
		return
	}
	dir, branch := row.Worktree, row.Branch
	cwd, err := s.sessionPlace(dir)
	if err != nil {
		if _, rerr := s.sessionPlace(row.RepoPath); rerr != nil {
			refuseResume(w, "repo_gone", "cannot resume: "+row.RepoPath+" is not reachable from here", nil)
			return
		}
		if !domain.ResumesElsewhere(row.Agent) {
			refuseResume(w, "worktree_only", "cannot resume: its worktree is gone, and "+row.Label+" resumes only there", nil)
			return
		}
		if !q.MainCheckout {
			refuseResume(w, "worktree_gone", "The worktree "+dir+" is gone. Resume this session in the main checkout "+row.RepoPath+"?", nil)
			return
		}
		dir, branch = row.RepoPath, ""
		cwd, _ = s.sessionPlace(dir)
	}
	svc := s.service()
	wts, err := svc.Worktrees(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	here, note := "", ""
	for _, wt := range wts {
		if wt.Bare || !domain.SameCheckout(wt.Path, dir) {
			continue
		}
		here = wt.Path
		if now := wt.HeldBranch(); branch != "" && now != branch {
			if now == "" {
				now = "(detached HEAD)"
			}
			note = "the worktree is on " + now + " now — this session ran on " + branch
		}
	}
	if here == "" {
		refuseResume(w, "switch", "that session belongs to another repository", map[string]any{"worktree": dir})
		return
	}
	cfg, err := s.effectiveConfig(r.Context(), svc)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	plan, err := domain.PlanResume(cfg, "web", row, q.Yolo)
	if err != nil {
		refuseResume(w, "no_resume", "cannot resume: "+err.Error(), nil)
		return
	}
	// Approved and shown without the session's id: once per mode and repository.
	if !s.toolApproved(w, r, svc, plan.Tool.Name, plan.Approve, plan.Approve, q.Approve) {
		return
	}
	req := domain.SessionStartRequest{Worktree: here, Command: plan.Tool, Resume: &plan}
	req.Cols, req.Rows = startSize(q.Cols, q.Rows)
	id, err := s.startSession(r.Context(), svc, cfg, req, cwd)
	switch {
	case errors.Is(err, domain.ErrSessionRunning):
		refuseResume(w, "running", "it runs already", nil)
		return
	case err != nil:
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.writeStarted(w, id, domain.SessionRulesWarning(req.Command), note)
}
