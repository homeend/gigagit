package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/homeend/gigagit/internal/branchfilter"
	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/gitwatch"
	"github.com/homeend/gigagit/internal/repos"
)

// The web settings panel mirrors the TUI Settings popup's config-value rows.
// Two write destinations exist and routing one key to the wrong file would
// put a machine setting into a committed .gg.toml (or vice versa):
//   - per-repo (activeRepoConfigPath): show_graph, commit_sort, versions.*,
//     refresh intervals, the worktree post-create hook
//   - global (config.DefaultGlobalPath): op log, auto-refresh master switch,
//     remote-tags auto
// Settings the web frontend itself does not consume (the TUI's background
// refresh lane, its operation log) are still editable here — same machine,
// same config files — and the client captions them (TUI). The TUI display
// language is NOT here: i18n is a TUI-layer package the archtest DAG keeps
// out of web, and the web renders English regardless.

// refreshSources is the allowlisted [refresh] interval key set — the TUI's
// scheduledItems vocabulary (refreshTomlKey).
var refreshSources = []string{"status", "branches", "remotes", "worktrees", "tags", "reflog", "feed", "fetch", "remote_tags"}

type settingsPayload struct {
	ShowGraph          bool           `json:"show_graph"`   // effective: anything but explicit "off" is on
	CommitSort         string         `json:"commit_sort"`  // "date-order" | "plain"
	AutoRefresh        bool           `json:"auto_refresh"` // [refresh] enabled (TUI background lane)
	RemoteTagsAuto     bool           `json:"remote_tags_auto"`
	FetchOnStart       bool           `json:"fetch_on_start"`  // ![refresh] disable_fetch_on_start
	SessionHistory     bool           `json:"session_history"` // ![console] disable_session_history
	OpLog              bool           `json:"op_log"`
	OpLogPath          string         `json:"op_log_path,omitempty"`
	OpLogHere          bool           `json:"op_log_here"` // this server writes the log (standalone); else its TUI does
	VersionsEnabled    bool           `json:"versions_enabled"`
	VersionsMaxAgeDays int            `json:"versions_max_age_days"`
	FileWidth          int            `json:"file_width"` // [ui] file_width in effect: -1 = unlimited
	RenderedDiff       bool           `json:"rendered_diff"`
	PullFollowsCursor  bool           `json:"pull_follows_cursor"` // ![ui] disable_pull_follows_cursor
	PushFollowsCursor  bool           `json:"push_follows_cursor"` // ![ui] disable_push_follows_cursor
	Refresh            map[string]int `json:"refresh"`
	// RefreshWatch is [refresh] <src>_watch for the watch-eligible sources;
	// WatchSupported says whether this repo's filesystem can watch at all
	// (false on WSL2 9p — the interval is used instead).
	RefreshWatch       map[string]bool `json:"refresh_watch"`
	WatchSupported     bool            `json:"watch_supported"`
	Hook               string          `json:"hook"`
	RepoConfigPath     string          `json:"repo_config_path"`
	RepoConfigPrivate  bool            `json:"repo_config_private"` // machine-local file vs committed .gg.toml
	GlobalConfigPath   string          `json:"global_config_path"`
	CommitGraphKnown   bool            `json:"commit_graph_known"`
	CommitGraphPresent bool            `json:"commit_graph_present"`
	CommitGraphAuto    bool            `json:"commit_graph_auto"` // fetch.writeCommitGraph=true
	// The five branch-filter slots, with the raw clauses the edit form
	// prefills from and the provenance ("global"/"repo"/"both") the remove
	// button peels one layer of. Warnings are the blocks CompileAll could
	// not place (a bad slot number, a duplicate) — never null on the wire.
	BranchFilters        []slotWire `json:"branch_filters"`
	BranchFilterWarnings []string   `json:"branch_filter_warnings"`
	// RepoLocation is the TUI's Repo settings location popup: the committed
	// and private places, each present or absent, and the moves that apply.
	RepoLocation repoLocationWire `json:"repo_location"`
	// SectionRepos names the repository each section writes to with a workspace
	// open: [ui] the settings repository's, the rest the member on screen's.
	// Absent outside a workspace.
	SectionRepos map[string]string `json:"section_repos,omitempty"`
	// Toolbar is the [web] toolbar in effect: the commands shown as top bar
	// buttons, global config only.
	Toolbar []string `json:"toolbar"`
}

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	svc := s.service()
	ctx := readCtx(r)
	active, err := s.activeRepoConfigPath(ctx, svc)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	cfg, err := s.effectiveConfig(ctx, svc)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	sort := cfg.UI.CommitSort
	if sort == "" {
		sort = "date-order"
	}
	p := settingsPayload{
		ShowGraph:          cfg.UI.ShowGraph != "off",
		CommitSort:         sort,
		AutoRefresh:        cfg.Refresh.Enabled,
		RemoteTagsAuto:     !cfg.Refresh.DisableRemoteTagsAuto,
		FetchOnStart:       !cfg.Refresh.DisableFetchOnStart,
		SessionHistory:     !cfg.Console.DisableSessionHistory,
		RenderedDiff:       cfg.UI.RenderedDiff,
		PullFollowsCursor:  !cfg.UI.DisablePullFollowsCursor,
		PushFollowsCursor:  !cfg.UI.DisablePushFollowsCursor,
		OpLog:              cfg.Debug.LogOperations,
		OpLogPath:          webOpLogPath(),
		OpLogHere:          s.opLog != nil,
		VersionsEnabled:    !cfg.Versions.Disabled,
		VersionsMaxAgeDays: cfg.Versions.MaxAgeDays,
		FileWidth:          cfg.UI.FileWidthCols(),
		Refresh: map[string]int{
			"status": cfg.Refresh.Status, "branches": cfg.Refresh.Branches,
			"remotes": cfg.Refresh.Remotes, "worktrees": cfg.Refresh.Worktrees,
			"tags": cfg.Refresh.Tags, "reflog": cfg.Refresh.Reflog,
			"feed": cfg.Refresh.Feed, "fetch": cfg.Refresh.Fetch,
			"remote_tags": cfg.Refresh.RemoteTags,
		},
		RefreshWatch: map[string]bool{
			"worktrees": cfg.Refresh.WorktreesWatch, "branches": cfg.Refresh.BranchesWatch,
			"reflog": cfg.Refresh.ReflogWatch, "remotes": cfg.Refresh.RemotesWatch,
		},
		Hook:              cfg.Worktree.PostCreateHook,
		RepoConfigPath:    active,
		RepoConfigPrivate: filepath.Base(active) != ".gg.toml",
		GlobalConfigPath:  config.DefaultGlobalPath(),
		Toolbar:           webToolbar(),
	}
	// cfg is already the global+repo overlay, so this is the same [5] the
	// chip menu lists; slotWires re-decodes each file for the provenance.
	all, warnings := branchfilter.CompileAll(cfg.Branches.Filter)
	if warnings == nil {
		warnings = []string{}
	}
	p.SectionRepos = s.sectionRepos(ctx, svc)
	p.BranchFilters = slotWires(all, config.DefaultGlobalPath(), active)
	p.BranchFilterWarnings = warnings
	if _, _, _, loc, lerr := repoLocation(ctx, svc); lerr == nil {
		p.RepoLocation = loc
	}
	if common, cerr := svc.GitCommonDir(ctx); cerr == nil && common != "" {
		p.WatchSupported = gitwatch.Supported(common)
	}
	// Best-effort: the commit-graph row degrades to "checking…" client-side
	// when health cannot be read; the rest of the panel must still render.
	if h, herr := svc.RepoHealth(ctx); herr == nil {
		p.CommitGraphKnown = true
		p.CommitGraphPresent = h.HasCommitGraph
		p.CommitGraphAuto = h.WriteCommitGraphSet && h.WriteCommitGraphValue == "true"
	}
	writeJSON(w, p)
}

// maxToolbar is how many custom buttons the top bar takes.
const maxToolbar = 10

// webToolbar reads [web] toolbar from the global config alone: every page load
// asks, so it is one small file read, and a config that does not parse just
// means no buttons here (the page's other reads report that).
func webToolbar() []string {
	cfg, err := config.Load(config.DefaultGlobalPath(), "")
	if err != nil {
		return []string{}
	}
	return normalToolbar(cfg.Web.Toolbar)
}

// normalToolbar is what a hand-edited list means: the first of a duplicate,
// the first maxToolbar. Never nil on the wire.
func normalToolbar(labels []string) []string {
	out := make([]string, 0, len(labels))
	for _, l := range labels {
		if len(out) < maxToolbar && !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return out
}

// validToolbar refuses what the page never sends: too many, a blank name, or a
// control character (which the config's quoted strings cannot hold).
func validToolbar(labels []string) error {
	if len(labels) > maxToolbar {
		return fmt.Errorf("at most %d top bar buttons", maxToolbar)
	}
	for _, l := range labels {
		if strings.TrimSpace(l) == "" || strings.ContainsFunc(l, unicode.IsControl) {
			return errors.New("invalid top bar command name")
		}
	}
	return nil
}

// webOpLogPath mirrors the TUI's defaultOpLogPath: beside the repo registry
// in the gg state dir. Display-only here — the web has no oplog sink; the
// toggle arms the NEXT TUI session.
func webOpLogPath() string {
	sp := repos.DefaultStatePath()
	if sp == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(sp), "operations.log")
}

type settingsWriteRequest struct {
	ShowGraph          string             `json:"show_graph"`  // "on" | "off"
	CommitSort         string             `json:"commit_sort"` // "date-order" | "plain"
	AutoRefresh        *bool              `json:"auto_refresh"`
	RemoteTagsAuto     *bool              `json:"remote_tags_auto"`
	FetchOnStart       *bool              `json:"fetch_on_start"`
	RenderedDiff       *bool              `json:"rendered_diff"`
	PullFollowsCursor  *bool              `json:"pull_follows_cursor"`
	PushFollowsCursor  *bool              `json:"push_follows_cursor"`
	SessionHistory     *bool              `json:"session_history"`
	OpLog              *bool              `json:"op_log"`
	VersionsEnabled    *bool              `json:"versions_enabled"`
	VersionsMaxAgeDays *int               `json:"versions_max_age_days"` // -1 = keep forever, else > 0
	FileWidth          *int               `json:"file_width"`            // global; -1 = unlimited, else ≥ 20
	Refresh            map[string]int     `json:"refresh"`               // source → seconds (0 = off)
	RefreshWatch       map[string]*bool   `json:"refresh_watch"`         // watch-eligible source → on/off
	Hook               *string            `json:"hook"`
	BranchFilters      []branchFilterEdit `json:"branch_filters"`
	Toolbar            *[]string          `json:"toolbar"` // absent = leave alone, empty = none
}

// branchFilterEdit is one slot write (or removal). The clause fields are
// spelled out rather than embedding branchfilter.Slot: the embedded type
// carries its own "slot" json tag, and two keys of that name in one object
// is a collision the decoder resolves by dropping both.
type branchFilterEdit struct {
	Slot        int    `json:"slot"`
	Scope       string `json:"scope"` // "global" | "repo"
	Remove      bool   `json:"remove"`
	Name        string `json:"name"`
	Mode        string `json:"mode"`
	OlderThan   string `json:"older_than"`
	YoungerThan string `json:"younger_than"`
	Prefix      string `json:"prefix"`
	Suffix      string `json:"suffix"`
	Contains    string `json:"contains"`
	Regex       string `json:"regex"`
}

func (e branchFilterEdit) slot() branchfilter.Slot {
	return branchfilter.Slot{Slot: e.Slot, Name: e.Name, Mode: branchfilter.Mode(e.Mode), OlderThan: e.OlderThan,
		YoungerThan: e.YoungerThan, Prefix: e.Prefix, Suffix: e.Suffix, Contains: e.Contains, Regex: e.Regex}
}

// handleSettingsSet validates every named field first, then writes — a bad
// member refuses the whole request before any file changes. Enum fields stay
// allowlisted (the uiconfig rule); the hook is the one deliberate exception
// to "free config text never crosses the wire": the script's EXECUTION is
// separately gated by the engine's approval decision that shows it before a
// worktree create runs it, so storing it is no more power than the TUI's
// hook editor grants.
func (s *Server) handleSettingsSet(w http.ResponseWriter, r *http.Request) {
	svc := s.service()
	var req settingsWriteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("bad request body"))
		return
	}
	// Validate everything up front.
	if req.ShowGraph != "" && req.ShowGraph != "on" && req.ShowGraph != "off" {
		writeErr(w, http.StatusBadRequest, errors.New("invalid show_graph"))
		return
	}
	if req.CommitSort != "" && req.CommitSort != "date-order" && req.CommitSort != "plain" {
		writeErr(w, http.StatusBadRequest, errors.New("invalid commit_sort"))
		return
	}
	if req.VersionsMaxAgeDays != nil && (*req.VersionsMaxAgeDays == 0 || *req.VersionsMaxAgeDays < -1) {
		writeErr(w, http.StatusBadRequest, errors.New("retention must be a positive day count or -1"))
		return
	}
	if req.FileWidth != nil && !config.ValidFileWidth(*req.FileWidth) {
		writeErr(w, http.StatusBadRequest, errors.New("file width must be -1 (unlimited) or at least 20"))
		return
	}
	for src, secs := range req.Refresh {
		if !validRefreshSource(src) {
			writeErr(w, http.StatusBadRequest, errors.New("unknown refresh source: "+src))
			return
		}
		if secs < 0 {
			writeErr(w, http.StatusBadRequest, errors.New("interval must be >= 0"))
			return
		}
	}
	for src, on := range req.RefreshWatch {
		if !slices.Contains(liveWatchSources, src) {
			writeErr(w, http.StatusBadRequest, errors.New("not a file-watch source: "+src))
			return
		}
		if on == nil {
			writeErr(w, http.StatusBadRequest, errors.New("refresh_watch values must be booleans"))
			return
		}
	}
	if req.Toolbar != nil {
		if err := validToolbar(*req.Toolbar); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	}
	// A batch of slot edits is all-or-nothing: every one is compiled here,
	// so a bad regex in the second block cannot leave the first one written.
	repoEdit := false
	for _, e := range req.BranchFilters {
		if e.Scope != "global" && e.Scope != "repo" {
			writeErr(w, http.StatusBadRequest, errors.New("branch filter scope must be global or repo"))
			return
		}
		if e.Scope == "repo" {
			repoEdit = true
		}
		if e.Slot < 1 || e.Slot > branchfilter.MaxSlots {
			writeErr(w, http.StatusBadRequest, errors.New("branch filter slot must be 1.."+strconv.Itoa(branchfilter.MaxSlots)))
			return
		}
		if e.Remove {
			continue
		}
		c := branchfilter.Compile(e.slot())
		if c.Err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("slot "+strconv.Itoa(e.Slot)+": "+c.Err.Error()))
			return
		}
		if c.Empty {
			writeErr(w, http.StatusBadRequest, errors.New("slot "+strconv.Itoa(e.Slot)+": set at least one clause"))
			return
		}
	}
	if req.ShowGraph == "" && req.CommitSort == "" && req.AutoRefresh == nil && req.RemoteTagsAuto == nil && req.FetchOnStart == nil && req.RenderedDiff == nil &&
		req.PullFollowsCursor == nil && req.PushFollowsCursor == nil &&
		req.SessionHistory == nil && req.OpLog == nil && req.VersionsEnabled == nil && req.VersionsMaxAgeDays == nil && req.FileWidth == nil &&
		len(req.Refresh) == 0 && len(req.RefreshWatch) == 0 && req.Hook == nil && len(req.BranchFilters) == 0 && req.Toolbar == nil {
		writeErr(w, http.StatusBadRequest, errors.New("nothing to set"))
		return
	}

	// Per-repo destination.
	uiPath := ""
	if req.ShowGraph != "" || req.CommitSort != "" {
		uiPath = s.processWideConfigPath(r.Context())
	}
	needRepo := req.ShowGraph != "" || req.CommitSort != "" || req.VersionsEnabled != nil ||
		req.VersionsMaxAgeDays != nil || len(req.Refresh) > 0 || len(req.RefreshWatch) > 0 || req.Hook != nil || repoEdit
	repoPath := ""
	if needRepo {
		p, err := s.activeRepoConfigPath(r.Context(), svc)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		repoPath = p
	}
	if uiPath == "" {
		uiPath = repoPath
	}
	fail := func(err error) {
		writeErr(w, http.StatusInternalServerError, err)
	}
	if req.ShowGraph != "" {
		if err := config.SetShowGraph(uiPath, req.ShowGraph); err != nil {
			fail(err)
			return
		}
	}
	if req.CommitSort != "" {
		if err := config.SetCommitSort(uiPath, req.CommitSort); err != nil {
			fail(err)
			return
		}
		s.resetFeed() // feedFor re-reads commit_sort at the next build
	}
	if req.VersionsEnabled != nil {
		if err := config.SetVersionsDisabled(repoPath, !*req.VersionsEnabled); err != nil {
			fail(err)
			return
		}
	}
	if req.VersionsMaxAgeDays != nil {
		if err := config.SetVersionsMaxAgeDays(repoPath, *req.VersionsMaxAgeDays); err != nil {
			fail(err)
			return
		}
	}
	if req.VersionsEnabled != nil || req.VersionsMaxAgeDays != nil {
		// Re-apply live so the NEXT op honors it (the TUI does the same);
		// without this the long-lived server keeps its boot-time policy.
		applyUIPolicies(r.Context(), svc, s.activeRepoConfigPathOr(r.Context(), svc))
	}
	for src, secs := range req.Refresh {
		if err := config.SetRefreshInterval(repoPath, src, secs); err != nil {
			fail(err)
			return
		}
	}
	for src, on := range req.RefreshWatch {
		if err := config.SetRefreshWatch(repoPath, src, *on); err != nil {
			fail(err)
			return
		}
	}
	if req.Hook != nil {
		if err := config.SetWorktreePostCreateHook(repoPath, *req.Hook); err != nil {
			fail(err)
			return
		}
	}
	// Branch filters name their own destination per edit, so this block is
	// the one write that straddles both files.
	for _, e := range req.BranchFilters {
		path := repoPath
		if e.Scope == "global" {
			path = config.DefaultGlobalPath()
		}
		var err error
		if e.Remove {
			err = config.RemoveBranchFilter(path, e.Slot)
		} else {
			err = config.SetBranchFilter(path, e.slot())
		}
		if err != nil {
			fail(err)
			return
		}
	}

	// Global destination.
	gp := config.DefaultGlobalPath()
	if req.AutoRefresh != nil {
		if err := config.SetGlobalRefreshEnabled(gp, *req.AutoRefresh); err != nil {
			fail(err)
			return
		}
	}
	if req.RemoteTagsAuto != nil {
		if err := config.SetGlobalDisableRemoteTagsAuto(gp, !*req.RemoteTagsAuto); err != nil {
			fail(err)
			return
		}
	}
	if req.FetchOnStart != nil {
		if err := config.SetGlobalDisableFetchOnStart(gp, !*req.FetchOnStart); err != nil {
			fail(err)
			return
		}
	}
	if req.SessionHistory != nil {
		if err := config.SetGlobalDisableSessionHistory(gp, !*req.SessionHistory); err != nil {
			fail(err)
			return
		}
	}
	if req.PullFollowsCursor != nil {
		if err := config.SetGlobalDisablePullFollowsCursor(gp, !*req.PullFollowsCursor); err != nil {
			fail(err)
			return
		}
	}
	if req.PushFollowsCursor != nil {
		if err := config.SetGlobalDisablePushFollowsCursor(gp, !*req.PushFollowsCursor); err != nil {
			fail(err)
			return
		}
	}
	if req.PullFollowsCursor != nil || req.PushFollowsCursor != nil {
		s.notifyConfigChanged(false) // a terminal serving this page re-reads it: its keys take the setting too
	}
	if req.RenderedDiff != nil {
		if err := config.SetGlobalUIRenderedDiff(gp, *req.RenderedDiff); err != nil {
			fail(err)
			return
		}
	}
	if req.OpLog != nil {
		if err := config.SetGlobalDebugLogOperations(gp, *req.OpLog); err != nil {
			fail(err)
			return
		}
		if s.opLog != nil { // standalone: the toggle flips the log live, as the TUI's does
			if err := s.opLog.set(*req.OpLog); err != nil {
				fail(err)
				return
			}
		}
	}
	if req.FileWidth != nil {
		if err := config.SetGlobalUIFileWidth(gp, *req.FileWidth); err != nil {
			fail(err)
			return
		}
		s.notifyConfigChanged(false) // a terminal serving this page re-reads it: its views take the width too
	}
	if req.Toolbar != nil {
		if err := config.SetWebToolbar(gp, normalToolbar(*req.Toolbar)); err != nil {
			fail(err)
			return
		}
	}
	if req.AutoRefresh != nil || len(req.Refresh) > 0 || len(req.RefreshWatch) > 0 {
		s.restartLive(r.Context()) // the hub re-reads [refresh]; tabs re-hello
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func validRefreshSource(src string) bool {
	for _, s := range refreshSources {
		if s == src {
			return true
		}
	}
	return false
}

// activeRepoConfigPathOr is activeRepoConfigPath with a "" fallback for the
// best-effort policy re-apply (a resolve failure must not fail the write
// that already happened).
func (s *Server) activeRepoConfigPathOr(ctx context.Context, svc *domain.Service) string {
	p, err := s.activeRepoConfigPath(ctx, svc)
	if err != nil {
		return ""
	}
	return p
}

// applyUIPolicies loads the effective config once and pushes the Service-side
// policies it carries: branch-version snapshots, diff syntax colouring and the
// [notes] budget (whose sweep starts here, once per Service — a re-root builds
// a fresh one). Called at serve boot, after a re-root, and after a settings
// write, so the long-lived server honors [versions]/[ui]/[notes] like the
// one-shot frontends do.
// Best-effort: a load failure keeps the current policies.
func applyUIPolicies(ctx context.Context, svc *domain.Service, activeRepoPath string) {
	cfg, err := config.Load(config.DefaultGlobalPath(), activeRepoPath)
	if err != nil {
		return
	}
	svc.SetVersionsPolicy(engine.VersionsPolicy{Enabled: !cfg.Versions.Disabled, MaxAgeDays: cfg.Versions.MaxAgeDays})
	svc.SetSyntaxHighlighting(cfg.UI.SyntaxOn())
	svc.SetNotesPolicy(cfg.Notes.MaxAgeDays, cfg.Notes.MaxEntries)
	svc.StartNotesSweep()
}
