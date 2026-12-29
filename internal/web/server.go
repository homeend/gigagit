// Package web is gg's browser frontend probe: an embedded HTTP server
// exposing the domain read-model as JSON plus a static single-page UI.
// Domain-only frontend — it reaches git through internal/domain, never
// internal/git (archtest-guarded). Mutating endpoints (stage) run engine
// ops through domain.Execute behind writeGuard.
package web

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/homeend/gigagit/internal/buildinfo"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/homeend/gigagit/internal/agentdocs"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/exttool"
	"github.com/homeend/gigagit/internal/web/static"
)

// Server serves the probe's JSON API and static assets for one repository.
type Server struct {
	// svc is swappable at runtime (POST /api/reroot) — handlers read it
	// once per request via service(), never cache it.
	svc atomic.Pointer[domain.Service]

	mu   sync.Mutex
	feed *domain.CommitFeed
	// scope narrows the commit list to an ordered set of refs (empty = all;
	// one entry = solo). Read at every feed build, so it survives resetFeed
	// (see solo.go).
	scope []string

	// page-size overrides applied to the feed when > 0 (test seam).
	pageInitial int
	pageBatch   int

	// op transport (oprun.go): one live operation at a time.
	opMu          sync.Mutex
	cur           *opRun
	opSeq         int
	decideTimeout time.Duration // test seam; zero = defaultDecideTimeout

	// reposPath overrides the MRU registry location (test seam); empty =
	// repos.DefaultStatePath().
	reposPath string
	// probes memoises the per-checkout disk probes behind /api/repos/details
	// (repodetails.go); probeRepo and probeDeadline are its test seams
	// (nil/zero = probeRepoDisk and defaultProbeDeadline).
	probes        repoProbes
	probeRepo     func(path string) repoVerdict
	probeDeadline time.Duration

	// Live steering (steer.go): steerDir is this worktree's inbox and
	// steerURL this server's own loopback address, written into web.json so
	// `gg session` knows where to POST. steerDir "" = steering off: no
	// presence is written and POST /api/session/steer answers 404, so the CLI
	// reports no session. All three are test seams (set directly; nothing
	// reads the environment). steerMu guards them: the 1 s presence ticker
	// reads them off-thread while a re-root rewrites them.
	steerMu       sync.Mutex
	steerDir      string
	steerURL      string
	steerWorktree string // what `gg session status` prints for this session

	// startAt (steer.go) is the ONE command `gg open --web` hands the first
	// page to boot — the web twin of the TUI's --at; nil once handed out.
	startAtMu sync.Mutex
	startAt   *steerWire

	// detectTools overrides the external-tools catalog probe (test seam);
	// nil = exttool.Detect against the real machine.
	detectTools func() []exttool.Detection
	// lookPath finds a session command's program (tests); nil = exec.LookPath.
	lookPath func(string) (string, error)

	// toolStatuses overrides the tool-template status read (test seam);
	// nil = the service's read against the real machine.
	toolStatuses func(context.Context) []domain.ToolTemplateStatus

	// packThreshold overrides bigRepoPackBytes for /api/health's "big"
	// verdict (test seam); 0 = the production const.
	packThreshold int64

	// live refresh (live.go): the watcher + ticker hub behind GET /api/events.
	// nil until startLive; replaced wholesale on re-root and refresh-settings
	// writes (subscribers are closed and reconnect).
	liveMu sync.Mutex
	live   *liveHub
	// ofs is the open-files list (openfiles.go): per worktree, shared by
	// every tab; it outlives the hub, which is replaced on re-root.
	ofs *openFiles
	// ofStop ends the open files' stat poll (openfiles_watch.go).
	ofStop     chan struct{}
	ofStopOnce sync.Once
	// sessStop ends the agent-session list watcher (sessions_http.go).
	sessStop     chan struct{}
	sessStopOnce sync.Once
	// bgMu/bgWG/bgClosed own the background PR prefetch (prs.go): Close
	// cancels it and waits, so none outlives the server.
	bgMu     sync.Mutex
	bgWG     sync.WaitGroup
	bgClosed bool
	// feeds fans each shown session's screen out to its console streams
	// (console_stream.go).
	feeds *screenFeeds

	// rt is the last remote tag listing (remotetags.go): the ▲ on the tags
	// sidebar and the gate on "delete from remote".
	rt remoteTagCache
	// prs is the pull-request list lane's memory (prs.go).
	prs prCache
	// prBudget overrides prLoadBudget (tests); zero = the default.
	prBudget time.Duration

	// ws is what the workspace owner last said (workspace.go). Guarded by mu.
	ws wsState

	// notices is the notification centre's session (notice_session.go);
	// noticeExtra adds builders to the centre (test seam; nil in production).
	notices noticeSession
	// away is the session of the notices about missing repositories: it
	// outlives a switch, as they are not the served repository's own.
	away        noticeSession
	relink      relinkState
	noticeExtra []NoticeBuilder
	// steerAsk is the parked steer switch ask (steer_ask.go).
	steerAsk steerAskSlot
	// toolCache is the last tool-template status read (notice_builders.go).
	toolCache toolStatusCache

	// opLog is a standalone server's operation log ([debug] log_operations,
	// oplog.go); nil on a hosted page, whose TUI owns the span sink.
	opLog *webOpLog

	// hosted marks a page served by a TUI from its own process: the terminal
	// owns the current repository, so the page never adopts a repo itself —
	// its re-root asks the terminal through switcher (/api/repo reports it).
	hosted bool
	// uiBlocked: the terminal is the active interface and this hosted page
	// is blocked (uiactive.go). Never set means active, so the TUI sets it
	// before Start and no request ever slips through.
	uiBlocked atomic.Bool
	// uiConsole: the session whose agent window the active side shows; it
	// crosses a flip. Guarded by mu.
	uiConsole string
	// activator asks the terminal to make a side active (Host.SetActivator).
	// nil = this page cannot flip anything. Guarded by mu.
	activator func(ctx context.Context, side string) error
	// quit is a standalone server's quit guard (quit.go; set by Serve); nil
	// in tests and on a hosted page, whose TUI owns quitting.
	quit *quitGuard
	// switcher is the terminal's switch (Host.SetSwitcher): a hosted
	// re-root hands it the resolved, preflighted path; the terminal
	// re-roots itself and moves this page along (Host.Reroot) before it
	// returns, or refuses with a reason. nil while hosted = the re-root is
	// refused. Guarded by mu.
	switcher func(ctx context.Context, path string) error
	// starter starts a session for the page (Host.SetSessionStarter): the
	// terminal's own start when a TUI hosts the page, so a web-started agent
	// gets the terminal's inbox and agent channel. nil = this server starts
	// it itself (standalone gg web). Guarded by mu.
	starter func(ctx context.Context, req domain.SessionStartRequest) (domain.SessionID, error)
	// quitter is the terminal's quit (Host.SetQuitter): a hosted page's ☰
	// quit asks the TUI to quit, which closes this page with it. nil = the
	// hosted page cannot quit. Guarded by mu.
	quitter func(ctx context.Context) error
	// configChanged tells the terminal serving this page that the page wrote
	// its config (Host.SetConfigChanged): relocated = the per-repo file moved
	// (its write target rebinds), else tool blocks were added. nil =
	// standalone. Guarded by mu.
	configChanged func(relocated bool)
	// placeStat / placeGOOS: the reachability probe's seams (tests); zero =
	// os.Stat and runtime.GOOS.
	placeStat func(string) error
	placeGOOS string
	// startTimeout bounds one starter round trip (tests); zero = 30 s.
	startTimeout time.Duration
	// editorStart replaces the editor session start (tests); nil = the
	// domain's StartEditor.
	editorStart func(svc *domain.Service, argv []string, label, dir, cwd string, cols, rows int, done func()) (string, error)
	// opener builds a Service for a path this server opens ITSELF
	// (handleReroot's target). A TUI host passes domain.OpenTUI so an ssh
	// prompt can never reach its raw-mode terminal; nil = domain.Open.
	opener func(string) *domain.Service

	// docs is the agent-docs store (agentdocs_follow.go): this server's own
	// for a standalone gg web, agentdocs.Shared() for a page a TUI hosts
	// (NewHost) — set before Start, never after. rootc caches the root its
	// notes are filed under. followMu gives the follow passes (followDocs)
	// and a steer's own listing (listDocs) one turn each; evicted, under it,
	// is what such a listing pushed out, for the next pass to tell the tabs.
	docs     *agentdocs.Store
	rootc    docsRootCache
	followMu sync.Mutex
	evicted  []ofEvicted
	// docsDirOf resolves a worktree's session-docs directory (session_docs.go);
	// nil = the real one under the state home. Tests set it.
	docsDirOf func(commonDir, top string) string

	// closing is closed once by announceShutdown: every /api/events stream
	// then sends a last "shutdown" message and ends (live.go).
	closing     chan struct{}
	closingOnce sync.Once
}

func New(svc *domain.Service) *Server {
	s := &Server{closing: make(chan struct{}), sessStop: make(chan struct{}), feeds: newScreenFeeds(), docs: agentdocs.New()}
	s.ofs = newOpenFiles(func() int64 { return s.docs.NextFileSeq() })
	s.svc.Store(svc)
	go s.watchSessions(s.sessStop)
	go s.watchSessionStates(s.sessStop)
	go s.watchTasks(s.sessStop)
	return s
}

// SetSwitcher installs the terminal's switch (see Server.switcher).
func (s *Server) SetSwitcher(fn func(ctx context.Context, path string) error) {
	s.mu.Lock()
	s.switcher = fn
	s.mu.Unlock()
}

// SetQuitter installs the terminal's quit (see quitter).
func (s *Server) SetQuitter(fn func(ctx context.Context) error) {
	s.mu.Lock()
	s.quitter = fn
	s.mu.Unlock()
}

// SetConfigChanged installs the terminal's config follow (see configChanged).
func (s *Server) SetConfigChanged(fn func(relocated bool)) {
	s.mu.Lock()
	s.configChanged = fn
	s.mu.Unlock()
}

// notifyConfigChanged tells the hosting terminal about a config write.
func (s *Server) notifyConfigChanged(relocated bool) {
	s.mu.Lock()
	fn := s.configChanged
	s.mu.Unlock()
	if fn != nil {
		fn(relocated)
	}
}

// SetSessionStarter installs the terminal's start (see starter).
func (s *Server) SetSessionStarter(fn func(ctx context.Context, req domain.SessionStartRequest) (domain.SessionID, error)) {
	s.mu.Lock()
	s.starter = fn
	s.mu.Unlock()
}

func (s *Server) sessionStarter() func(ctx context.Context, req domain.SessionStartRequest) (domain.SessionID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.starter
}

func (s *Server) terminalSwitcher() func(ctx context.Context, path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.switcher
}

// service returns the current domain service. Read it once at the top of a
// handler and use the local for the whole request.
func (s *Server) service() *domain.Service { return s.svc.Load() }

// open builds a Service for a path this server chose itself (see opener).
func (s *Server) open(path string) *domain.Service {
	if s.opener != nil {
		return s.opener(path)
	}
	return domain.Open(path)
}

// Handler returns the full route mux.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static.FS)))
	mux.HandleFunc("GET /api/repo", s.handleRepo)
	// The page's liveness probe (static/serverdown.js). It must never touch
	// the repository: reads serialise under the per-repo gate, so a probe
	// queued behind a long operation would read as a dead server.
	mux.HandleFunc("GET /api/ui-active", s.handleUIActiveGet)
	mux.HandleFunc("POST /api/ui-active", writeGuard(s.handleUIActivePost))
	mux.HandleFunc("POST /api/ui-console", writeGuard(s.handleUIConsolePost))
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("GET /api/branches", s.handleBranches)
	mux.HandleFunc("GET /api/worktrees", s.handleWorktrees)
	mux.HandleFunc("GET /api/workspace", s.handleWorkspaceGet)
	mux.HandleFunc("GET /api/workspace/member", s.handleWorkspaceMember)
	mux.HandleFunc("POST /api/workspace", writeGuard(s.handleWorkspacePost))
	mux.HandleFunc("GET /api/tags", s.handleTags)
	mux.HandleFunc("GET /api/stashes", s.handleStashes)
	mux.HandleFunc("GET /api/reflog", s.handleReflog)
	mux.HandleFunc("GET /api/remotes", s.handleRemotes)
	// Branch filters: the five slots, and the active one per list (the same
	// per-repo record alt+1…5 writes in the TUI) — see branchfilter.go.
	mux.HandleFunc("GET /api/branch-filters", s.handleBranchFilters)
	mux.HandleFunc("PUT /api/branch-filter", writeGuard(s.handleBranchFilterSet))
	mux.HandleFunc("GET /api/settings", s.handleSettingsGet)
	mux.HandleFunc("POST /api/settings", writeGuard(s.handleSettingsSet))
	// The browser's own layout: kept server-side because gg web's port (and so
	// the origin behind localStorage) changes every run — see uistate.go.
	mux.HandleFunc("GET /api/uistate", s.handleUIStateGet)
	mux.HandleFunc("PUT /api/uistate", writeGuard(s.handleUIStateSet))
	mux.HandleFunc("GET /api/identity", s.handleIdentity)
	mux.HandleFunc("POST /api/profiles", writeGuard(s.handleProfileAdd))
	mux.HandleFunc("POST /api/profiles/remove", writeGuard(s.handleProfileRemove))
	mux.HandleFunc("GET /api/exttools", s.handleExtTools)
	mux.HandleFunc("POST /api/exttools/update", writeGuard(s.handleExtToolsUpdate))
	mux.HandleFunc("POST /api/exttools/keep", writeGuard(s.handleExtToolsKeep))
	mux.HandleFunc("POST /api/exttools/add", writeGuard(s.handleExtToolsAdd))
	mux.HandleFunc("POST /api/settings/repo-location", writeGuard(s.handleRepoLocation))
	mux.HandleFunc("GET /api/session-errors", s.handleSessionErrors)
	mux.HandleFunc("GET /api/version", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, buildinfo.Current()) })
	mux.HandleFunc("GET /api/prefixes", s.handlePrefixes)
	mux.HandleFunc("POST /api/prefixes", writeGuard(s.handlePrefixAdd))
	mux.HandleFunc("POST /api/prefixes/remove", writeGuard(s.handlePrefixRemove))
	mux.HandleFunc("POST /api/prefixes/resolve", writeGuard(s.handlePrefixResolve))
	mux.HandleFunc("GET /api/text-templates", s.handleTextTemplates)
	mux.HandleFunc("POST /api/text-templates", writeGuard(s.handleTextTemplateAdd))
	mux.HandleFunc("POST /api/text-templates/update", writeGuard(s.handleTextTemplateUpdate))
	mux.HandleFunc("POST /api/text-templates/remove", writeGuard(s.handleTextTemplateRemove))
	mux.HandleFunc("POST /api/text-templates/render", writeGuard(s.handleTextTemplateRender))
	mux.HandleFunc("POST /api/text-templates/take", writeGuard(s.handleTextTemplateTake))
	mux.HandleFunc("GET /api/commits", s.handleCommits)
	mux.HandleFunc("GET /api/commit-message", s.handleCommitMessage)
	mux.HandleFunc("GET /api/bookmarks", s.handleBookmarks)
	mux.HandleFunc("GET /api/bookmarks/check", s.handleBookmarkCheck)
	mux.HandleFunc("POST /api/bookmarks", writeGuard(s.handleBookmarkAdd))
	mux.HandleFunc("DELETE /api/bookmarks", writeGuard(s.handleBookmarkRemove))
	mux.HandleFunc("GET /api/linkhist", s.handleLinkHist)
	mux.HandleFunc("GET /api/worktree-present", s.handleWorktreePresent)
	mux.HandleFunc("POST /api/linkhist", writeGuard(s.handleLinkHistAdd))
	mux.HandleFunc("GET /api/shelf", s.handleShelf)
	mux.HandleFunc("POST /api/shelf", writeGuard(s.handleShelfAdd))
	mux.HandleFunc("DELETE /api/shelf", writeGuard(s.handleShelfRemove))
	mux.HandleFunc("GET /api/shelf/files", s.handleShelfFiles)
	mux.HandleFunc("GET /api/shelf/notes", s.handleShelfNotes)
	mux.HandleFunc("POST /api/solo", writeGuard(s.handleSolo))
	mux.HandleFunc("GET /api/commit/{sha}", s.handleCommitFiles)
	mux.HandleFunc("GET /api/compare", s.handleCompare)
	mux.HandleFunc("GET /api/ff-pair", s.handleFFPair)
	mux.HandleFunc("GET /api/versions", s.handleVersions)
	mux.HandleFunc("GET /api/version-find", s.handleVersionFind)
	mux.HandleFunc("GET /api/version-branches", s.handleVersionBranches)
	mux.HandleFunc("GET /api/rebase-range", s.handleRebaseRange)
	mux.HandleFunc("GET /api/resolve", s.handleResolve)
	mux.HandleFunc("GET /api/filelog", s.handleFileLog)
	mux.HandleFunc("GET /api/blame", s.handleBlame)
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("POST /api/notice-dismiss", writeGuard(s.handleNoticeDismiss))
	mux.HandleFunc("GET /api/diff", s.handleDiff)
	mux.HandleFunc("POST /api/mddiff", writeGuard(s.handleMdDiff))
	mux.HandleFunc("POST /api/stage", writeGuard(s.handleStage))
	mux.HandleFunc("GET /api/hunks", s.handleHunks)
	mux.HandleFunc("POST /api/stage-hunks", writeGuard(s.handleStageHunks))
	mux.HandleFunc("GET /api/conflict-hunks", s.handleConflictHunks)
	mux.HandleFunc("POST /api/resolve-hunks", writeGuard(s.handleResolveHunks))
	mux.HandleFunc("POST /api/op", writeGuard(s.handleOpStart))
	mux.HandleFunc("GET /api/op/{id}/events", s.handleOpEvents)
	mux.HandleFunc("POST /api/op/{id}/decide", writeGuard(s.handleOpDecide))
	mux.HandleFunc("POST /api/reroot", writeGuard(s.handleReroot))
	mux.HandleFunc("POST /api/ui-config", writeGuard(s.handleUIConfig))
	mux.HandleFunc("GET /api/repos", s.handleRepos)
	mux.HandleFunc("GET /api/repos/details", s.handleRepoDetails)
	// Endpoints a feature declared in its own file (routereg.go). Added last,
	// so the built-in table above is the one that wins a naming clash — and
	// net/http panics on a duplicate pattern, which is the right time to hear
	// about it.
	s.applyRegisteredRoutes(mux)
	return hostGuard(s.uiGate(resolveMemo(mux)))
}

func (s *Server) handleRepo(w http.ResponseWriter, r *http.Request) {
	s.writeRepoInfo(w, r, s.service())
}

// readCtx detaches a boot-critical read from its request's lifetime.
// These reads coalesce across page loads (the domain singleflight), and a
// follower inherits the leader's error — so an F5 that aborted one load's
// slow read (a minute-long git status on a huge working tree) poisoned the
// NEXT load's identical request with "context canceled" in milliseconds:
// the every-other-refresh wireframes report. Detached, the aborted load's
// read runs to completion and the reload's request joins it, finishing with
// the remaining time. Waste is bounded — at most one in-flight read per
// singleflight key. Only load-bearing surfaces (boot + sidebar) use this;
// user-driven detail reads (a commit's files, diffs) keep request
// cancellation so an abandoned view frees its git read.
func readCtx(r *http.Request) context.Context {
	return context.WithoutCancel(r.Context())
}

// writeRepoInfo writes the repo-identity payload for svc — shared by GET
// /api/repo and the POST /api/reroot success response.
// repoDisplayName names the repository by its main checkout's directory, so
// a page served from a linked worktree says which repository it is (the
// worktree's own path is beside it).
func repoDisplayName(ctx context.Context, svc *domain.Service, top string) string {
	if name := svc.MainCheckoutName(ctx); name != "" {
		return name
	}
	return filepath.Base(top)
}

func (s *Server) writeRepoInfo(w http.ResponseWriter, r *http.Request, svc *domain.Service) {
	top, err := svc.TopLevel(readCtx(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	branch, err := svc.CurrentBranch(readCtx(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	// The gg:// link identity: "" means this repo has no remote, and the page
	// falls back to the local (absolute-worktree-path) link form. A link is a
	// convenience — RepoName already treats a misconfigured remote as "no
	// usable remote" rather than a failure, so its error here is likewise
	// swallowed instead of turning the whole /api/repo read into a 500.
	linkRepo, _ := svc.RepoName(readCtx(r))
	writeJSON(w, map[string]any{
		"name":      repoDisplayName(readCtx(r), svc, top),
		"worktree":  top,
		"branch":    branch,
		"link_repo": linkRepo,
		"hosted":    s.hosted,
		"toolbar":   webToolbar(),
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

// resolveMemo gives every read request one domain.WithResolveMemo: a full
// commit id the request resolves runs git once, however many domain calls
// ask (one review open asked 18–33 times). Per request, never longer: a gc
// can delete a commit between two.
func resolveMemo(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			r = r.WithContext(domain.WithResolveMemo(r.Context()))
		}
		next.ServeHTTP(w, r)
	})
}

// hostGuard rejects requests whose Host header does not name a loopback
// address. The listener already binds loopback only, but without this a
// malicious web page could reach the server via DNS rebinding (the TCP
// connection is to 127.0.0.1 while the Host header is an attacker domain)
// and read repository contents. Reuses isLoopbackHost (serve.go).
func hostGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if !isLoopbackHost(host) {
			writeErr(w, http.StatusForbidden, errors.New("forbidden host"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// writeGuard hardens mutating endpoints against cross-site requests. A
// cross-site HTML form cannot send application/json without a CORS
// preflight (which this server never answers), and browsers always attach
// an Origin header to cross-site POSTs — so requiring the JSON content
// type plus a loopback Origin (when one is present; curl sends none)
// closes CSRF on top of hostGuard's DNS-rebinding check.
func writeGuard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mt != "application/json" {
			writeErr(w, http.StatusUnsupportedMediaType, errors.New("Content-Type must be application/json"))
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || !isLoopbackHost(u.Hostname()) {
				writeErr(w, http.StatusForbidden, errors.New("forbidden origin"))
				return
			}
		}
		next(w, r)
	}
}

// isGitArgSafe reports whether s is safe to pass to a git verb as a
// positional revision/path. Untrusted HTTP params flow into git argv, so a
// value git would parse as an option (leading dash) is rejected before any
// verb sees it.
func isGitArgSafe(s string) bool {
	return s != "" && !strings.HasPrefix(s, "-")
}
