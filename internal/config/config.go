// Package config loads gigagit's global and per-repo TOML configuration and
// manages machine-local per-repo state (the <seq> counters). The committed
// config is read-only at runtime, with one narrow exception: the global file's
// [debug] log_operations key, which the , Settings menu toggle persists via
// SetGlobalDebugLogOperations (a non-destructive line edit).
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/homeend/gigagit/internal/filelock"
	"github.com/homeend/gigagit/internal/theme"
	"github.com/pelletier/go-toml/v2"
)

// WorktreeConfig configures worktree creation. TOML keys are snake_case.
type WorktreeConfig struct {
	PathTemplate          string   `toml:"path_template"`
	DefaultBranchTemplate string   `toml:"default_branch_template"`
	BranchTemplates       []string `toml:"branch_templates"`
	// PostCreateHook is a shell script run after a worktree is created (cwd =
	// the new worktree; env GG_MAIN_WORKTREE/GG_WORKTREE_PATH/GG_BRANCH/GG_REPO).
	// Stored as a multi-line TOML literal ('''…'''). Empty = disabled.
	PostCreateHook string `toml:"post_create_hook"`
}

// UIConfig configures TUI behavior. TOML keys are snake_case.
type UIConfig struct {
	WheelStep     int      `toml:"wheel_step"`     // rows per mouse-wheel tick; <=0 = unset
	HScrollStep   int      `toml:"hscroll_step"`   // diff scroll-mode pan columns per ←/→; <=0 = unset
	ReadingWidth  int      `toml:"reading_width"`  // widest text column of a prose popup (centred); <=0 = unset
	FileWidth     int      `toml:"file_width"`     // widest text column of a single-file view (TUI + web), in characters; -1 = unlimited, 0 = unset
	FooterActions []string `toml:"footer_actions"` // action ids shown in the footer; empty = all (default)
	MenuActions   []string `toml:"menu_actions"`   // action ids shown in the . menu; empty = all (default)

	SearchHistorySize int `toml:"search_history_size"` // entries kept per search-history ring; <=0 = unset (default 20), clamped to searchhist.MaxSize

	ReflogLimit int `toml:"reflog_limit"` // max HEAD reflog entries shown in the Reflog panel; <=0 = unset (default 200)

	CommitGraphLanes    int `toml:"commit_graph_lanes"`     // default graph window width in lanes; <=0 = unset
	CommitGraphMinLanes int `toml:"commit_graph_min_lanes"` // minimum window width (narrow floor); <=0 = unset
	CommitGraphStep     int `toml:"commit_graph_step"`      // widen/narrow increment in lanes; <=0 = unset
	CommitGraphPanStep  int `toml:"commit_graph_pan_step"`  // pan increment in lanes; <=0 = derived max(1, cols/2)
	CommitGraphMaxLanes int `toml:"commit_graph_max_lanes"` // plane cap in lanes; <=0 = unset; clamped to commitgraph.MaxLanes

	CommitInitialCount   int `toml:"commit_initial_count"`    // commits walked on first paint; <=0 = unset (default 300)
	CommitBatchSize      int `toml:"commit_batch_size"`       // commits per later page (scroll / ctrl+l); <=0 = unset (default 300)
	CommitSearchMaxPages int `toml:"commit_search_max_pages"` // eager /-search page cap before re-prompting; <=0 = unset (default 50)

	// CommitSort selects commit ordering for the Commits panel + graph:
	//   "date-order" — git --date-order: a global topological sort (parent never
	//                  precedes its child ⇒ perfect graph lanes), slower on very
	//                  large repos. THE DEFAULT (used when the key is missing).
	//   "plain"      — git's lazy newest-first order; fastest on huge repos, but
	//                  the graph can draw a disconnected lane stub when date order
	//                  disagrees with topology (e.g. after a squash).
	// Empty = unset (zero-is-unset overlay rule); resolved to the default.
	// Persisted per-repo (.gg.toml) so a huge repo can opt down to "plain".
	CommitSort string `toml:"commit_sort"`

	// DiffSyntax selects syntax colouring in the diff views:
	//   "auto" — colour by file name when a lexer is known. THE DEFAULT.
	//   "off"  — plain text (only add/del backgrounds and word emphasis).
	// Empty = unset (zero-is-unset overlay rule); resolved to the default.
	DiffSyntax string `toml:"diff_syntax"`

	// DiffCursor selects how the diff view — and the View file preview —
	// mark their current line:
	//   "row"    — a background under the cursor row, on the CURSOR'S SIDE
	//              only in the diff (alt+←/→ move it). THE DEFAULT.
	//   "number" — only that side's gutter line number is highlighted; the
	//              preview has no gutter, so it falls back to the background.
	//   "off"    — no marker (the cursor still drives e / notes / selection).
	// Empty = unset (zero-is-unset overlay rule); resolved to the default.
	DiffCursor string `toml:"diff_cursor"`

	// ShowGraph selects how the Commits panel renders on startup:
	//   "on"  — the lane graph. THE DEFAULT (used when the key is missing).
	//   "off" — the flat ●-gutter list (same as the . menu's "Show as list").
	// A string (not a bool) on purpose: the zero-is-unset overlay rule would make
	// a bool's `false` indistinguishable from unset, so a repo could never turn
	// the graph back on over a global off. Empty = unset; resolved to "on".
	// Persisted per-repo (.gg.toml) by the Settings "Show graph" toggle.
	ShowGraph string `toml:"show_graph"`

	// Language selects the TUI display language: empty/"en" = English,
	// "ja"/"ko"/"zh"/"ru" built in, or a custom code matching a file in
	// $XDG_CONFIG_HOME/gg/lang/<code>.toml. CLI output is always English.
	Language string `toml:"language"`

	// Theme pins the TUI's colours so gg looks the same in every truecolor
	// terminal: "terminal" (default — inherit the terminal's own scheme,
	// nothing painted), "dark" (Windows Terminal Campbell look), "light"
	// (Everforest light soft). Empty = unset (zero-is-unset overlay rule);
	// resolved to "terminal". Values are theme.Names(); the Settings row cycles
	// them. Under a 256-colour profile hex roles snap to the nearest cube entry;
	// under 16 colours the theme is effectively off.
	Theme string `toml:"theme"`

	// AgentSteering governs the live-steering inbox both interactive frontends
	// expose to `gg session …`:
	//   "on"  — the TUI writes its presence and drains commands; `gg web`
	//           writes web.json and serves POST /api/session/steer. THE DEFAULT.
	//   "off" — neither frontend writes a presence or accepts a command, so
	//           `gg session` reports "no gg session for this worktree".
	// A string (not a bool) on purpose, for the same reason as ShowGraph: under
	// the zero-is-unset overlay rule a bool's `false` is indistinguishable from
	// unset, so a repo could never turn steering back on over a global off.
	// Empty = unset; resolved to "on".
	AgentSteering string `toml:"agent_steering"`

	// RenderedDiff opens the diff of a markdown or HTML file as its rendered
	// view at once (M shows the source diff). Single-file diffs only.
	RenderedDiff       bool `toml:"rendered_diff"`
	ShowEOLOnlyChanges bool `toml:"show_eol_only_changes"` // surface files whose only unstaged change is line endings (CRLF↔LF); false (default) hides them as noise

	// DisableSlowOpConfirm turns OFF the yes/no confirmation shown before slow
	// working-tree operations (switch, checkout, pull, merge, rebase,
	// fast-forward, reset). Inverted polarity: default false ⇒ confirmation ON;
	// only a true in a higher layer overlays (matching the zero-is-unset rule).
	DisableSlowOpConfirm bool `toml:"disable_slow_op_confirm"`

	// DisablePullFollowsCursor / DisablePushFollowsCursor keep p / P on the
	// repository on screen in a workspace. Inverted polarity: default false ⇒
	// with the cursor on another repository's row the key goes to that
	// repository first and acts there.
	DisablePullFollowsCursor bool `toml:"disable_pull_follows_cursor"`
	DisablePushFollowsCursor bool `toml:"disable_push_follows_cursor"`
}

// SyntaxOn reports whether diff syntax colouring is enabled: everything but
// the literal "off" value (including the default "auto" and any unrecognized
// value) is on.
func (c UIConfig) SyntaxOn() bool { return c.DiffSyntax != "off" }

// SteeringOn reports whether the live-steering inbox is enabled: everything but
// the literal "off" (including the default "on" and any unrecognized value) is
// on. Only the TUI and `gg web` consult it — with steering off they write no
// presence, and `gg session` then finds nothing live.
func (c UIConfig) SteeringOn() bool { return c.AgentSteering != "off" }

// FileWidthCols is the widest text column the single-file views (the file
// viewer, the F preview, blame — in the TUI and gg web) show, in characters:
// -1 for unlimited (any negative value), 200 when unset, else the value
// floored at 20.
func (c UIConfig) FileWidthCols() int {
	switch {
	case c.FileWidth < 0:
		return -1
	case c.FileWidth == 0:
		return 200
	}
	return max(c.FileWidth, 20)
}

// ValidFileWidth reports whether n is a [ui] file_width a settings editor may
// write: -1 (unlimited) or at least 20 characters.
func ValidFileWidth(n int) bool { return n == -1 || n >= 20 }

// CursorStyle returns the diff-view cursor marker: "row", "number" or "off".
// Anything else (including unset) is "row".
func (c UIConfig) CursorStyle() string {
	switch c.DiffCursor {
	case "number", "off":
		return c.DiffCursor
	}
	return "row"
}

// DebugConfig configures diagnostic logging. TOML keys are snake_case.
type DebugConfig struct {
	// LogOperations mirrors every operation span and git invocation (redacted)
	// to the operation log file, so a hung or slow op leaves a trace. Default
	// false (off). Inverted polarity: only a true in a higher layer overlays.
	LogOperations bool `toml:"log_operations"`
}

// RefreshConfig configures background auto-refresh. All off by default.
// Enabled is the master gate; each interval is seconds (0 = that source never
// auto-refreshes). TOML keys snake_case under [refresh].
type RefreshConfig struct {
	Enabled    bool `toml:"enabled"` // master switch; default false (whole feature off)
	Status     int  `toml:"status"`  // seconds between background status reads; 0 = off
	Branches   int  `toml:"branches"`
	Remotes    int  `toml:"remotes"`
	Worktrees  int  `toml:"worktrees"`
	Tags       int  `toml:"tags"`
	Reflog     int  `toml:"reflog"`
	Feed       int  `toml:"feed"`
	Fetch      int  `toml:"fetch"`       // seconds between background `git fetch`; 0 = off
	RemoteTags int  `toml:"remote_tags"` // seconds between background remote-tag (ls-remote) lookups; 0 = off

	// PRs is the pull-request list poll in seconds. Unlike every other interval
	// it is INDEPENDENT of Enabled — the list is remote data no file watcher or
	// git read can refresh — and it defaults ON: nil = unset → 300, an explicit
	// 0 = off. A pointer because the overlay's zero-is-unset rule could not
	// otherwise express "off" over a non-zero default. Read it via PRsSeconds.
	PRs *int `toml:"prs"`

	// MinSeconds is the floor on any auto-refresh interval: no source polls more
	// often than this, even when a source reads very cheaply. 0 = unset → default 10.
	MinSeconds int `toml:"min_seconds"`

	// DisableRemoteTagsAuto turns OFF the automatic remote-tag refresh that runs
	// when the tag list changes (app load + after tag add/remove/push). Inverted
	// polarity: default false = auto-refresh ON. Independent of Enabled.
	DisableRemoteTagsAuto bool `toml:"disable_remote_tags_auto"`

	// DisableFetchOnStart turns OFF the one background `git fetch` of all
	// remotes gg runs when it opens a repository (once per repository per
	// session; it gives way to any operation). Inverted polarity: default
	// false = fetch on start ON. Independent of Enabled and of Fetch.
	DisableFetchOnStart bool `toml:"disable_fetch_on_start"`

	// Per-source file-watch toggles (Phase D). When true AND the repo's fs
	// supports inotify (not WSL2 9p drvfs), the source refreshes on .git file
	// change instead of on its interval; otherwise it falls back to the interval.
	WorktreesWatch bool `toml:"worktrees_watch"`
	BranchesWatch  bool `toml:"branches_watch"`
	ReflogWatch    bool `toml:"reflog_watch"`
	RemotesWatch   bool `toml:"remotes_watch"`
}

// VersionsConfig configures branch-version snapshots (operations history).
// TOML keys snake_case under [versions]. Disabled is inverted on purpose: the
// zero-is-unset overlay could never turn a default-on plain bool off from the
// repo layer (the DisableRemoteTagsAuto precedent). MaxAgeDays uses
// nonzero-is-set so -1 (keep forever) overlays; 0 means unset (→ default 90).
type VersionsConfig struct {
	Disabled   bool `toml:"disabled"`
	MaxAgeDays int  `toml:"max_age_days"`
}

// NotesConfig configures review-note housekeeping. TOML keys snake_case under
// [notes]. Both use nonzero-is-set so -1 (keep forever / uncapped) can overlay
// the default; 0 means unset (→ the default).
type NotesConfig struct {
	MaxAgeDays int `toml:"max_age_days"` // drop notes older than this in the startup sweep; <=0 = keep forever
	MaxEntries int `toml:"max_entries"`  // cap enforced on every write, oldest root first; <=0 = uncapped
}

// ForgeConfig configures the pull-request cache. TOML keys snake_case under
// [forge]. Pointers because an explicit 0 ("always read first" / "off") must
// overlay a non-zero default — the RefreshConfig.PRs precedent.
type ForgeConfig struct {
	CacheHours *int `toml:"cache_hours"` // nil = 8; 0 = always read from the forge first
	Prefetch   *int `toml:"prefetch"`    // nil = 5; 0 = off
}

const (
	defaultForgeCacheHours = 8
	defaultForgePrefetch   = 5
	maxForgePrefetch       = 50 // the cache keeps at most 50 PRs
)

// CacheMaxAge is how long a forge read stays fresh: unset or negative → 8h,
// an explicit 0 → 0 (never fresh).
func (f ForgeConfig) CacheMaxAge() time.Duration {
	if f.CacheHours == nil || *f.CacheHours < 0 {
		return defaultForgeCacheHours * time.Hour
	}
	return time.Duration(*f.CacheHours) * time.Hour
}

// PrefetchCount is how many PRs a list refresh may warm: unset → 5,
// 0 or negative → off, capped at 50.
func (f ForgeConfig) PrefetchCount() int {
	if f.Prefetch == nil {
		return defaultForgePrefetch
	}
	return max(0, min(*f.Prefetch, maxForgePrefetch))
}

// overlayForge copies each set (non-nil) field of src onto dst, by value.
func overlayForge(dst *ForgeConfig, src ForgeConfig) {
	if src.CacheHours != nil {
		v := *src.CacheHours
		dst.CacheHours = &v
	}
	if src.Prefetch != nil {
		v := *src.Prefetch
		dst.Prefetch = &v
	}
}

// Config is the merged gigagit configuration.
type Config struct {
	Worktree WorktreeConfig `toml:"worktree"`
	UI       UIConfig       `toml:"ui"`
	Debug    DebugConfig    `toml:"debug"`
	Refresh  RefreshConfig  `toml:"refresh"`
	Versions VersionsConfig `toml:"versions"`
	Notes    NotesConfig    `toml:"notes"`
	Forge    ForgeConfig    `toml:"forge"`
	Tools    ToolsConfig    `toml:"tools"`
	Branches BranchesConfig `toml:"branches"`
	Console  ConsoleConfig  `toml:"console"`
	Tasks    TasksConfig    `toml:"tasks"`
	Agents   AgentsConfig   `toml:"agents"`
	Web      WebConfig      `toml:"web"`

	// Themes holds per-theme colour overrides, one [themes.<name>] table per
	// built-in theme name (terminal/dark/light). Unknown names are kept and
	// simply never match. Nil by default; the TUI overlays Themes[<active
	// theme>] onto the built-in palette and reports invalid values in the
	// status bar rather than failing to start.
	Themes map[string]theme.Override `toml:"themes"`
}

// Defaults returns the built-in configuration used when no files set a field.
func Defaults() Config {
	return Config{
		Worktree: WorktreeConfig{
			PathTemplate:          "../<repo>.worktrees/<branch>",
			DefaultBranchTemplate: "<parent-branch>-<date:yyyy-MM-dd_HH-mm>",
		},
		UI: UIConfig{WheelStep: 3, HScrollStep: 8, ReadingWidth: 120, FileWidth: 200, CommitGraphLanes: 8, CommitGraphMinLanes: 2, CommitGraphStep: 4,
			CommitInitialCount: 300, CommitBatchSize: 300, CommitSearchMaxPages: 50, CommitSort: "date-order", DiffSyntax: "auto", DiffCursor: "row", ShowGraph: "on", Theme: "terminal", AgentSteering: "on"},
		Versions: VersionsConfig{MaxAgeDays: 90},
		Notes:    NotesConfig{MaxAgeDays: 30, MaxEntries: 2000},
		Console:  ConsoleConfig{StepOutKey: "ctrl+]", SessionsKey: "ctrl+\\", HistoryKey: "alt+r"},
		Tasks:    TasksConfig{MaxParallel: 3},
		Agents:   AgentsConfig{StaleAfter: "14d"},
	}
}

// Load builds the effective Config: built-in defaults, overlaid by any field the
// global file sets, then overlaid by any field the repo file sets (repo wins).
// A missing file is skipped (not an error); a present-but-malformed file errors.
func Load(globalPath, repoPath string) (Config, error) {
	cfg := Defaults()

	for i, path := range []string{globalPath, repoPath} {
		layer, ok, err := decodeFile(path)
		if err != nil {
			return Config{}, err
		}
		if ok {
			overlayWorktree(&cfg.Worktree, layer.Worktree)
			overlayUI(&cfg.UI, layer.UI)
			overlayDebug(&cfg.Debug, layer.Debug)
			overlayRefresh(&cfg.Refresh, layer.Refresh)
			overlayVersions(&cfg.Versions, layer.Versions)
			overlayNotes(&cfg.Notes, layer.Notes)
			overlayForge(&cfg.Forge, layer.Forge)
			overlayTools(&cfg.Tools, layer.Tools)
			overlayBranchFilters(&cfg.Branches, layer.Branches)
			overlayThemes(&cfg.Themes, layer.Themes)
			overlayConsole(&cfg.Console, layer.Console)
			overlayTasks(&cfg.Tasks, layer.Tasks)
			spawn, maxSpawned := cfg.Agents.Spawn, cfg.Agents.MaxSpawned
			overlayAgents(&cfg.Agents, layer.Agents)
			if i == 0 {
				// reserved is repo-only: paths belong to one repo, and a
				// global entry could never be unreserved from it.
				cfg.Agents.Reserved = nil
			} else {
				// spawn and max_spawned are global-only: a cloned repo's
				// .gg.toml must never let agents start agents.
				cfg.Agents.Spawn, cfg.Agents.MaxSpawned = spawn, maxSpawned
			}
			overlayWeb(&cfg.Web, layer.Web)
			if i == 0 {
				// toolbar is global-only: a cloned repo's .gg.toml must not
				// put commands one click from the user.
				cfg.Web.Toolbar = layer.Web.Toolbar
			}
		}
	}
	return cfg, nil
}

// FileUILanguage reads one config file's [ui] language value ("" when the
// file is missing, unreadable, or the key is unset). The TUI language
// picker uses it to warn that a repo-level key overrides the global choice
// the picker writes.
func FileUILanguage(path string) string {
	if path == "" {
		return ""
	}
	c, ok, err := decodeFile(path)
	if err != nil || !ok {
		return ""
	}
	return c.UI.Language
}

// decodeFile reads and decodes one config file. ok is false (no error) when the
// file does not exist.
func decodeFile(path string) (Config, bool, error) {
	data, err := filelock.ReadFile(path)
	if os.IsNotExist(err) {
		return Config{}, false, nil
	}
	if err != nil {
		return Config{}, false, err
	}
	var c Config
	if err := toml.Unmarshal(data, &c); err != nil {
		return Config{}, false, fmt.Errorf("config: parsing %s: %w", path, err)
	}
	return c, true, nil
}

// overlayThemes layers each [themes.<name>] table of src onto dst per field
// (theme.Merge: a set field in the higher layer wins, the rest survive), so a
// repo file can retune one role without restating the whole table. Names src
// introduces are added; names it omits are untouched.
func overlayThemes(dst *map[string]theme.Override, src map[string]theme.Override) {
	if len(src) == 0 {
		return
	}
	if *dst == nil {
		*dst = make(map[string]theme.Override, len(src))
	}
	for name, o := range src {
		(*dst)[name] = theme.Merge((*dst)[name], o)
	}
}

// overlayWorktree copies each non-empty field of src onto dst (field-level
// overlay: an unset field in src leaves dst untouched). A field left empty in
// src is treated as unset, so a higher layer cannot deliberately reset a lower
// layer's field to empty; this is intentional.
func overlayWorktree(dst *WorktreeConfig, src WorktreeConfig) {
	if src.PathTemplate != "" {
		dst.PathTemplate = src.PathTemplate
	}
	if src.DefaultBranchTemplate != "" {
		dst.DefaultBranchTemplate = src.DefaultBranchTemplate
	}
	if len(src.BranchTemplates) > 0 {
		dst.BranchTemplates = src.BranchTemplates
	}
	if src.PostCreateHook != "" {
		dst.PostCreateHook = src.PostCreateHook
	}
}

// overlayUI copies each set field of src onto dst. WheelStep <= 0 is unset
// (same rule as the string fields: a higher layer cannot reset a lower
// layer's value to the zero value).
func overlayUI(dst *UIConfig, src UIConfig) {
	if src.WheelStep > 0 {
		dst.WheelStep = src.WheelStep
	}
	if src.HScrollStep > 0 {
		dst.HScrollStep = src.HScrollStep
	}
	if src.ReadingWidth > 0 {
		dst.ReadingWidth = src.ReadingWidth
	}
	if src.FileWidth != 0 { // -1 = unlimited overlays too
		dst.FileWidth = src.FileWidth
	}
	if len(src.FooterActions) > 0 {
		dst.FooterActions = src.FooterActions
	}
	if len(src.MenuActions) > 0 {
		dst.MenuActions = src.MenuActions
	}
	if src.SearchHistorySize > 0 {
		dst.SearchHistorySize = src.SearchHistorySize
	}
	if src.ReflogLimit > 0 {
		dst.ReflogLimit = src.ReflogLimit
	}
	if src.CommitGraphLanes > 0 {
		dst.CommitGraphLanes = src.CommitGraphLanes
	}
	if src.CommitGraphMinLanes > 0 {
		dst.CommitGraphMinLanes = src.CommitGraphMinLanes
	}
	if src.CommitGraphStep > 0 {
		dst.CommitGraphStep = src.CommitGraphStep
	}
	if src.CommitGraphPanStep > 0 {
		dst.CommitGraphPanStep = src.CommitGraphPanStep
	}
	if src.CommitGraphMaxLanes > 0 {
		dst.CommitGraphMaxLanes = src.CommitGraphMaxLanes
	}
	if src.CommitInitialCount > 0 {
		dst.CommitInitialCount = src.CommitInitialCount
	}
	if src.CommitBatchSize > 0 {
		dst.CommitBatchSize = src.CommitBatchSize
	}
	if src.CommitSearchMaxPages > 0 {
		dst.CommitSearchMaxPages = src.CommitSearchMaxPages
	}
	if src.CommitSort != "" {
		dst.CommitSort = src.CommitSort
	}
	if src.DiffSyntax != "" {
		dst.DiffSyntax = src.DiffSyntax
	}
	if src.DiffCursor != "" {
		dst.DiffCursor = src.DiffCursor
	}
	if src.ShowGraph != "" {
		dst.ShowGraph = src.ShowGraph
	}
	if src.Language != "" {
		dst.Language = src.Language
	}
	if src.Theme != "" {
		dst.Theme = src.Theme
	}
	if src.AgentSteering != "" {
		dst.AgentSteering = src.AgentSteering
	}
	// Inverted polarity: the default (false) is the active feature (hide), so
	// only a true in a higher layer overlays — matching the zero-is-unset rule.
	if src.ShowEOLOnlyChanges {
		dst.ShowEOLOnlyChanges = true
	}
	if src.RenderedDiff {
		dst.RenderedDiff = true
	}
	if src.DisableSlowOpConfirm {
		dst.DisableSlowOpConfirm = true
	}
	if src.DisablePullFollowsCursor {
		dst.DisablePullFollowsCursor = true
	}
	if src.DisablePushFollowsCursor {
		dst.DisablePushFollowsCursor = true
	}
}

// overlayDebug copies each set field of src onto dst. Inverted polarity: the
// default (false) is "off", so only a true in a higher layer overlays —
// matching the zero-is-unset rule used elsewhere.
func overlayDebug(dst *DebugConfig, src DebugConfig) {
	if src.LogOperations {
		dst.LogOperations = true
	}
}

// defaultPRsSeconds is the pull-request poll when no layer sets [refresh] prs.
const defaultPRsSeconds = 300

// PRsSeconds is the effective pull-request poll interval: unset → 300, an
// explicit 0 (or a negative value) → off.
func (r RefreshConfig) PRsSeconds() int {
	if r.PRs == nil {
		return defaultPRsSeconds
	}
	if *r.PRs < 0 {
		return 0
	}
	return *r.PRs
}

// overlayRefresh copies each set field of src onto dst. Intervals use the
// zero-is-unset rule (0 = unset). Enabled uses inverted polarity: default false
// is "off", so only a true in a higher layer overlays (a higher layer cannot
// reset a lower layer's true back to false — matching LogOperations).
func overlayRefresh(dst *RefreshConfig, src RefreshConfig) {
	if src.Enabled {
		dst.Enabled = true
	}
	if src.Status > 0 {
		dst.Status = src.Status
	}
	if src.Branches > 0 {
		dst.Branches = src.Branches
	}
	if src.Remotes > 0 {
		dst.Remotes = src.Remotes
	}
	if src.Worktrees > 0 {
		dst.Worktrees = src.Worktrees
	}
	if src.Tags > 0 {
		dst.Tags = src.Tags
	}
	if src.Reflog > 0 {
		dst.Reflog = src.Reflog
	}
	if src.Feed > 0 {
		dst.Feed = src.Feed
	}
	if src.Fetch > 0 {
		dst.Fetch = src.Fetch
	}
	if src.RemoteTags > 0 {
		dst.RemoteTags = src.RemoteTags
	}
	if src.PRs != nil {
		v := *src.PRs // copy: a layer's value must not alias the merged config
		dst.PRs = &v
	}
	if src.MinSeconds > 0 {
		dst.MinSeconds = src.MinSeconds
	}
	if src.DisableRemoteTagsAuto {
		dst.DisableRemoteTagsAuto = true
	}
	if src.DisableFetchOnStart {
		dst.DisableFetchOnStart = true
	}
	if src.WorktreesWatch {
		dst.WorktreesWatch = true
	}
	if src.BranchesWatch {
		dst.BranchesWatch = true
	}
	if src.ReflogWatch {
		dst.ReflogWatch = true
	}
	if src.RemotesWatch {
		dst.RemotesWatch = true
	}
}

// overlayVersions copies each set field of src onto dst. Disabled: true wins.
// MaxAgeDays: any nonzero value (including -1 = forever) overlays.
func overlayVersions(dst *VersionsConfig, src VersionsConfig) {
	if src.Disabled {
		dst.Disabled = true
	}
	if src.MaxAgeDays != 0 {
		dst.MaxAgeDays = src.MaxAgeDays
	}
}

// overlayNotes copies each set field of src onto dst. Any nonzero value
// (including -1 = forever/uncapped) overlays; 0 is "unset".
func overlayNotes(dst *NotesConfig, src NotesConfig) {
	if src.MaxAgeDays != 0 {
		dst.MaxAgeDays = src.MaxAgeDays
	}
	if src.MaxEntries != 0 {
		dst.MaxEntries = src.MaxEntries
	}
}

// configHome returns the base config directory: $XDG_CONFIG_HOME, else
// ~/.config (empty home ⇒ ".config" relative). Shared by DefaultGlobalPath and
// PrivateRepoPath so the two paths always live under the same root.
func configHome() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = ""
		}
		base = filepath.Join(home, ".config")
	}
	return base
}

// DefaultGlobalPath returns the global config path, honoring $XDG_CONFIG_HOME
// and falling back to ~/.config/gg/config.toml.
func DefaultGlobalPath() string {
	return filepath.Join(configHome(), "gg", "config.toml")
}

// LangDir is the machine-local custom-language bundle directory. A file
// <code>.toml here overlays the embedded bundle of the same code per-key,
// or adds a brand-new language.
func LangDir() string {
	return filepath.Join(configHome(), "gg", "lang")
}

// EncodeRepoKey turns an absolute repo path into a filesystem-safe, readable
// directory name by replacing every path separator and drive colon (/, \, :)
// with '-'. So /mnt/t/others/gigagit -> -mnt-t-others-gigagit and C:\src\repo
// -> C--src-repo. Empty in yields empty out (the caller must guard).
func EncodeRepoKey(repoPath string) string {
	if repoPath == "" {
		return ""
	}
	cleaned := filepath.Clean(repoPath)
	return strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':':
			return '-'
		}
		return r
	}, cleaned)
}

// PrivateRepoPath returns the machine-local per-repo config path for a repo
// whose MAIN worktree is at mainWorktreePath:
// $XDG_CONFIG_HOME/gg/projects/<encoded>/config.toml. Returns "" if
// mainWorktreePath is "" (no anchor ⇒ no private path). Anchored on the main
// worktree so every linked worktree of a repo shares one private config.
func PrivateRepoPath(mainWorktreePath string) string {
	if mainWorktreePath == "" {
		return ""
	}
	return filepath.Join(configHome(), "gg", "projects", EncodeRepoKey(mainWorktreePath), "config.toml")
}

// stateHome resolves the machine-local state root exactly like
// repos.DefaultStatePath: $XDG_STATE_HOME when set, else %LocalAppData% on Windows,
// else ~/.local/state. "" when no home exists.
func stateHome() string {
	// An explicitly-set $XDG_STATE_HOME wins on every platform (it is a
	// deliberate override — and the only way tests can isolate state on
	// Windows); %LocalAppData% is the ambient Windows default.
	if s := os.Getenv("XDG_STATE_HOME"); s != "" {
		return s
	}
	if runtime.GOOS == "windows" {
		if lad := os.Getenv("LocalAppData"); lad != "" {
			return lad
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "state")
}

// SessionSnapshotPath is the TUI session-snapshot file for the repo whose git
// COMMON dir is commonDir (always absolute — the GitCommonDir verb passes
// --path-format=absolute): <state>/gg/sessions/<EncodeRepoKey(commonDir)>/ui-state.json.
// Keyed by common dir so every worktree of a repo shares one session identity.
// "" (snapshot disabled) when commonDir is "" or no state root exists.
func SessionSnapshotPath(commonDir string) string {
	if commonDir == "" {
		return ""
	}
	root := stateHome()
	if root == "" {
		return ""
	}
	return filepath.Join(root, "gg", "sessions", EncodeRepoKey(commonDir), "ui-state.json")
}

// SessionSteerDir is the live-steering inbox for ONE worktree of the repo whose
// git common dir is commonDir:
// <state>/gg/sessions/<EncodeRepoKey(commonDir)>/steer/<EncodeRepoKey(worktree)>.
//
// The snapshot one level up is keyed by common dir and shared by every worktree
// of a repo; the inbox must NOT inherit that, because `gg session navigate` run
// in worktree A has to reach the session showing A. "" (steering disabled) when
// either path is empty or no state root exists.
func SessionSteerDir(commonDir, worktree string) string {
	if commonDir == "" || worktree == "" {
		return ""
	}
	root := stateHome()
	if root == "" {
		return ""
	}
	return filepath.Join(root, "gg", "sessions", EncodeRepoKey(commonDir), "steer", EncodeRepoKey(worktree))
}

// ConsoleConfig is the [console] section: the agent console's two reserved
// keys (Bubble Tea key names, e.g. "ctrl+]"). Every other key goes to the
// agent while its console is focused.
type ConsoleConfig struct {
	StepOutKey  string `toml:"step_out_key"` // step out one level (focused → unfocused, maximised → docked, unfocused → closed)
	SessionsKey string `toml:"sessions_key"` // the agent-sessions popup, from anywhere
	HistoryKey  string `toml:"history_key"`  // the history of agent sessions, from anywhere
	// DisableSessionHistory: Start agent and typed agents are not recorded.
	DisableSessionHistory bool   `toml:"disable_session_history"`
	Shell                 string `toml:"shell"` // Open terminal's shell; "" = $SHELL / pwsh → powershell → cmd
}

// overlayConsole copies the set (non-empty) [console] fields.
func overlayConsole(dst *ConsoleConfig, src ConsoleConfig) {
	if src.StepOutKey != "" {
		dst.StepOutKey = src.StepOutKey
	}
	if src.SessionsKey != "" {
		dst.SessionsKey = src.SessionsKey
	}
	if src.HistoryKey != "" {
		dst.HistoryKey = src.HistoryKey
	}
	dst.DisableSessionHistory = dst.DisableSessionHistory || src.DisableSessionHistory
	if src.Shell != "" {
		dst.Shell = src.Shell
	}
}

// MaxParallelCap is the hard ceiling on AI tasks running at once, whatever
// the config says (ruling 5: clamped in code to 1..10).
const MaxParallelCap = 10

// TasksConfig is the [tasks] section: AI tasks (commit message, review,
// conflict agents) in every mode. User-started agent sessions and
// terminals are never counted.
type TasksConfig struct {
	MaxParallel int `toml:"max_parallel"` // tasks running at once; clamped 1..MaxParallelCap
}

// Parallel is the effective cap and, when the configured value was out of
// range, the warning to show once.
func (t TasksConfig) Parallel() (int, string) {
	switch {
	case t.MaxParallel < 1:
		return 1, fmt.Sprintf("[tasks] max_parallel = %d is below 1; using 1", t.MaxParallel)
	case t.MaxParallel > MaxParallelCap:
		return MaxParallelCap, fmt.Sprintf("[tasks] max_parallel = %d is above %d; using %d", t.MaxParallel, MaxParallelCap, MaxParallelCap)
	}
	return t.MaxParallel, ""
}

// overlayTasks copies the set (non-zero) [tasks] fields.
// AgentsConfig governs which worktrees an orchestrating agent may take
// (`gg worktree list --free`, `gg worktree claim`).
type AgentsConfig struct {
	// Reserved worktrees are never handed to an agent: paths relative to the
	// main worktree, or absolute. Read from the repo file only.
	Reserved []string `toml:"reserved"`
	// StaleAfter is how long a dirty worktree must sit untouched before an
	// agent may recycle it (shelving its changes): "<n>d|w|m|y".
	StaleAfter string `toml:"stale_after"`
	// AllowMain lets agents take the main checkout.
	AllowMain bool `toml:"allow_main"`
	// Spawn names the session commands (by their `name`) an agent running
	// inside gg may start as a worker (`agent_start`). Empty = spawning off.
	// Read from the GLOBAL file only: a cloned repo must not enable it.
	Spawn []string `toml:"spawn"`
	// MaxSpawned caps live agent-spawned sessions per TUI (default 4,
	// clamped 1..16). Global file only.
	MaxSpawned int `toml:"max_spawned"`
}

// SpawnCap is MaxSpawned clamped to 1..16; unset (0) is the default 4.
func (c AgentsConfig) SpawnCap() int {
	switch {
	case c.MaxSpawned == 0:
		return 4
	case c.MaxSpawned < 1:
		return 1
	case c.MaxSpawned > 16:
		return 16
	}
	return c.MaxSpawned
}

func overlayAgents(dst *AgentsConfig, src AgentsConfig) {
	if len(src.Reserved) > 0 {
		dst.Reserved = src.Reserved
	}
	if src.StaleAfter != "" {
		dst.StaleAfter = src.StaleAfter
	}
	if src.AllowMain {
		dst.AllowMain = true
	}
	if len(src.Spawn) > 0 {
		dst.Spawn = src.Spawn
	}
	if src.MaxSpawned != 0 {
		dst.MaxSpawned = src.MaxSpawned
	}
}

func overlayTasks(dst *TasksConfig, src TasksConfig) {
	if src.MaxParallel != 0 {
		dst.MaxParallel = src.MaxParallel
	}
}

// WebConfig governs the gg web page the TUI can serve from its own process
// (standalone `gg web` ignores it: its own flags rule there). Both keys are
// meant for the GLOBAL file — the page is per human, like the theme — but
// the overlay accepts a repo file like every other section.
type WebConfig struct {
	// Serve starts serving when the TUI launches (the browser is not opened).
	// A bool is fine here: off is both the default and the zero value, so the
	// zero-is-unset overlay rule never needs to turn it back off.
	Serve bool `toml:"serve"`
	// Addr is the listen address, loopback only; "" = 127.0.0.1:0 (a random
	// port each run). `gg --web-addr` overrides it for one run.
	Addr string `toml:"addr"`
	// Toolbar names the command-palette commands gg web shows as buttons in its
	// top bar, in order, by palette label. Read from the global layer only.
	Toolbar []string `toml:"toolbar"`
}

func overlayWeb(dst *WebConfig, src WebConfig) {
	if src.Serve {
		dst.Serve = true
	}
	if src.Addr != "" {
		dst.Addr = src.Addr
	}
}
