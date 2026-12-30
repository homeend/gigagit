// Package tui implements the gigagit terminal UI with Bubble Tea.
package tui

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/agentdocs"
	"github.com/homeend/gigagit/internal/branchfilter"
	"github.com/homeend/gigagit/internal/clipboard"
	"github.com/homeend/gigagit/internal/clock"
	"github.com/homeend/gigagit/internal/commitgraph"
	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/gitwatch"
	"github.com/homeend/gigagit/internal/hunkpick"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/preflight"
	"github.com/homeend/gigagit/internal/promptstate"
	"github.com/homeend/gigagit/internal/rebaseplan"
	"github.com/homeend/gigagit/internal/repogate"
	"github.com/homeend/gigagit/internal/repos"
	"github.com/homeend/gigagit/internal/steer"
	"github.com/homeend/gigagit/internal/textdiff"
	"github.com/homeend/gigagit/internal/theme"
	"github.com/homeend/gigagit/internal/workspace"
)

// Model is the root Bubble Tea model.
type Model struct {
	windowState // the viewed worktree's windows (window_state.go): swapped with the slot, every field promoted

	width, height int

	loading       bool
	ready         bool // true once the first data has arrived; gates the initial blank screen (replaces softReload's role)
	err           error
	status        model.WorkingTreeStatus
	statusCarried bool // status is the slot's, from an earlier visit (or none): no read has landed since the worktree came on screen
	// filesIdx/stagedIdx are the Files/Staged panel membership splits, derived
	// from status whenever it is written (see withStatus). They let the unsorted,
	// unfiltered file-panel displayIndices return in O(1) instead of rescanning
	// all of status.Files — which, on a 40k-file working tree, was rebuilt many
	// times per keystroke and made scrolling lag for seconds. Read-only: callers
	// must not sort/append/reorder the returned slice.
	filesIdx []int
	// filesIdxReview is filesIdx with the Review row's sentinel in front
	// (working_review_row.go); nil while the row is not shown.
	filesIdxReview []int
	// workingReviews is this worktree's working reviews, matched (the Files
	// panel's Review row and ✎ markers).
	workingReviews []domain.WorkingReview
	// workingReviewsGen tags a working-reviews read: a repo switch bumps it
	// so a read still in flight from the old repo lands nowhere.
	workingReviewsGen int
	stagedIdx         []int
	branches          []model.Branch
	commits           []model.Commit

	worktrees              []model.Worktree
	worktreeMarks          map[string]domain.WorktreeMark // path -> live claim / reserve (Worktrees ⚑ / ⊘)
	tags                   []model.Tag                    // refs/tags; shown by the Tags tab in the middle slot
	remoteTagNames         map[string]bool                // tag names known on the default remote (▲); nil until a lookup runs
	pendingRemoteTagSet    string                         // tag to add to remoteTagNames on next op success (optimistic push)
	pendingRemoteTagUnset  string                         // tag to drop from remoteTagNames on next op success (optimistic delete-remote)
	pendingPushTags        []string                       // tip tags to push after a successful branch Push (chained as PushTags op)
	pendingRepairSwitch    string                         // translated worktree path to switch to after a successful RepairWorktree (chained in opFinishedMsg)
	pendingWorktreeMoveOld string                         // old path of a just-moved worktree; MRU registry cleanup in opFinishedMsg
	pendingDriftBranch     string                         // branch to DriftAfter-check once this op finishes (armed by startOp for rebase/merge/pull/ContinueOp)
	pendingDriftPaused     bool                           // true when the armed op is resuming a merge/rebase paused for conflicts (see notify.go's driftNotice)
	pendingGotoTip         string                         // branch tip to jump to once the ctrl+g solo reload lands (drained by commitsReloadedMsg)
	startAt                model.Link                     // --at: where to land once the preconditions below have landed
	startAtAnchor          *steer.Line                    // what became of startAt's fingerprinted line (a # paste that switched checkout); nil = nothing to say
	startAtPending         bool                           // consumed exactly once, by startAtReady's last precondition
	startAtPreviewsSeen    bool                           // the srcPreviews read has landed at least once since startup
	pendingCheckout        pendingCheckout                // arms the diverged-checkout recovery modal; zero remoteRef = none
	pendingScopeClear      bool                           // armed by startOp for checkout-family ops; a Changed success drops the solo/scope (the reRoot precedent, but for a same-worktree switch)
	pendingRemoteTagAdds   []string                       // tags to optimistically add to remoteTagNames on PushTags success
	pushCheckGen           int                            // generation guard for the async pre-push remote-tag check
	remoteTagsGen          int                            // generation guard for the remote-tag lookup: the remote's tags are the repository's, so only a repository switch (reRoot) moves it — not an in-repo swap (loadGen)
	pickGen                int                            // generation guard for the async cherry-pick commit probe
	linkHistGen            int                            // drops a copied-link history load a newer host has superseded
	pickPatchTemp          string                         // patch lane's temp file; removed when its op finishes
	reflog                 []model.ReflogEntry            // HEAD reflog; shown by the Reflog tab in the bottom slot
	currentWorktree        string
	// views remembers the worktree-scoped state per worktree of this
	// repository (worktree_view.go); viewed is the slot on screen, home the
	// one gg's identity (exit dir, steering, snapshot) belongs to.
	views        map[model.CheckoutKey]*worktreeView
	homeRepoView *repoView       // the single repository's own slot (repo_view.go); seeded by the first load
	ws           *workspaceState // the open workspace; nil = none (the single-repository gg)
	// startWorkspace is a workspace to open once the first health probe
	// has landed: `--workspace <name>`, or an open asked before a re-root.
	startWorkspace *workspace.Entry
	workspaceAsked bool // the launch dialog (workspace_launch_popup.go) was shown or settled: once per process
	// workspaceAskPending: the health probe found workspaces but the screen
	// was busy; the Update tail asks as soon as it is idle.
	workspaceAskPending bool
	// markViewedBranch: this Model is a member's render copy (asMember) in a
	// workspace — the Branches gutter gets its ':' column (the branch of
	// the worktree on screen; every group carries its own head star).
	markViewedBranch bool
	// bfSlotUnsaved: an alt+N pressed before the repository's key resolved;
	// written to the prompt store when it does.
	bfSlotUnsaved   bool
	wsCfg           config.Config // the process-wide config source: the workspace's settings repository, else the repo's own
	viewed          model.CheckoutKey
	home            model.CheckoutKey
	viewKick        bool          // switchView ran; the Update tail launches viewKickCmd once
	away            *awayState    // the missing repositories' warnings (relink_notice.go)
	relinkMoved     []relinkMoved // reconnects waiting for the operation that runs to end (relink_apply.go)
	awayKick        *repoView     // a switch found its folder gone: the Update tail checks and marks it
	memberWatchKick bool          // a member went to sleep or loaded; the Update tail starts the member watchers it lacks (member_watch.go)
	learned         *repoView     // learnWorktree added an entry to this member's list; the Update tail reads its lists again
	memberFirstLive bool          // a member is on screen for the first time; the Update tail reads its whole repository
	// walkGroupSeq numbers the window groups alt+q's plain stop creates
	// (windowState.group); monotonic for the process.
	walkGroupSeq int
	replay       []tea.Msg // the viewed slot's queued results, moved here by loadView and applied by the Update tail (slot_replay.go)
	// pendingReturnView is where the panels go once the op or the surface
	// that refused a non-key swap clears: a closed console's return, a
	// shown console's own worktree, a gone slot (console.go returnView /
	// showConsole, worktree_view.go takeQueuedReturn).
	pendingReturnView model.CheckoutKey
	recycleBranch     string // branch captured when the Recycle-a-worktree picker opened
	recycleRemote     string // its remote-tracking ref ("origin/foo") when picked on the Remotes tab; "" = local

	notices                []notice                // session notice list (see notify.go)
	driftNotices           []driftNoticeSource     // post-op drift/paused-resume findings; rebuildNotices re-renders these too
	interrupted            map[int]interruptedSend // sends gg left in a pending review, by PR (interrupted_sends.go)
	noticesUnread          bool                    // blink while true; opening the ! dialog clears it
	blinkOn                bool                    // current blink phase (style alternation)
	noticeGen              int                     // stale-drop guard for repoHealthMsg across repo switches
	blinkGen               int                     // bumped on every blink-tick arm; stale ticks are dropped (single blink lane)
	noticeSessionDismissed map[string]bool         // "Not now" ids; cleared on reRoot (re-evaluated next load)
	repoHealth             model.RepoHealth        // last health snapshot (Settings Commit-graph row)
	repoHealthKnown        bool                    // false until the first repoHealthMsg lands
	featureVerdicts        []preflight.Verdict     // the repository's feature verdicts, nil until read (feature_verdicts.go)
	verdictsDue            bool                    // they are to be read (again): the Update tail does
	verdictsInflight       bool
	verdictsGen            int
	clipAvail              clipboard.Availability // cached probe result; rebuildNotices reuses it on a language switch
	pendingNoticeConfig    *engine.SetGitConfig   // chained after WriteCommitGraph succeeds
	refreshHealthAfterOp   bool                   // re-read repo health once the op (incl. its chain) finishes

	cfg         config.Config
	opLog       *opLog            // operation-log file + span-sink lifecycle; the , Settings toggle
	promptStore promptstate.Store // related-prompt suppressions; nil = no state dir
	// toolStatuses is the last tool-template status read (Settings → External
	// tools suffixes, the review popup, the tool-template notice).
	toolStatuses []domain.ToolTemplateStatus
	// declinedToolUpdates is the "Keep mine" set, read once per status read
	// (never per row per frame) and updated in place on a Keep mine.
	declinedToolUpdates map[string]bool
	toolNoted           map[string]bool // tool-config blocks already failure-noted this session (Key())
	gitCommonDir        string

	initHomeDir         string // home dir for agent detection; "" skips home-scoped agents (tests)
	statePath           string // repo-registry location; "" disables recording (tests)
	sessionLogDir       string // alt+r reads this directory; "" = the machine's own (headless runs)
	repoGrouped         bool   // repo switcher's ctrl+g grouping, persisted in promptStore
	linkRepoName        string // remote repository name for gg:// links; "" = the local (absolute-path) form
	pendingSeqBump      []string
	pendingSwitch       bool
	switchTarget        string
	pendingSwitchBranch string         // branch to SmartSwitch to after a successful op (B = create-and-switch)
	pendingSources      []sourceKey    // sources to refresh after this op; nil = all (set at the startOp call site)
	identity            model.Identity // last-read git user identity (refreshed after SetIdentity); the identityView popup loads its own fresh copy

	branchMarks       []string        // marked branches of the live repository, in marking order (branch_marks.go)
	blameRecentLast   string          // last text submitted to the blame view's d-key age dialog; seeds the next one (the on/off state lives on the blameView and dies with it)
	pendingMarksClear bool            // the running op deletes the marked branches: it consumes the marks
	pairProbe         *pairProbeReq   // in-flight branch-pair fast-forward probe; nil = none
	fileMarks         map[string]bool // multi-selected Status file paths (keyed by path)
	commitCompareSet  map[string]bool // commits toggled into the ◉ compare selection (keyed by hash)
	previewCompareSet map[string]bool // Previews rows toggled into the ◉ compare selection (keyed by row id; preview_marks.go)
	actionMenu        *actionMenu     // . action menu (list + run available actions); nil = closed

	openFiles     *openFilesReg                // the open-files list, per worktree (a pointer: survives the value copy)
	docs          *agentdocs.Store             // the store the open files' notes live in: agentdocs.Shared(), which a hosted gg web page reads too
	docsDirOf     func(worktree string) string // a worktree's session-docs directory; nil = steer.DocsDir(steerDirFor(…)) (session_docs.go); tests inject a directory of their own
	docsSub       *docsTrack                   // the TUI's one subscription to docs (agentdocs_track.go)
	docWatch      docWatchState                // the open-files poll (and, on supported filesystems, fsnotify)
	console       *consoleState                // agent console over the Commits column (or maximised); nil = closed
	histWalks     *historyWalks                // file-history walks still running; Update stops the ones whose view went away (sweepHistoryWalks)
	consoleSwitch consoleSwitch                // a repo switch's console settle, run when its snapshot lands (console_scope.go)
	sessWatch     *sessionWatch                // the TUI's subscription to the session list (console.go)
	actWatch      *activityWatch               // its subscription to session activity (session_activity.go)
	actSeq        *uint64                      // the last activity notice shown (shared across the value copy)
	tourSeq       *map[domain.SessionID]uint64 // per session, the report seq its tour was last filed for (agent_tours.go)
	tourRoots     *map[string]string           // worktree key → path of every worker worktree attached for its tours (attachTourRoot); detached with the shown roots
	tourRefused   *map[domain.SessionID]uint64 // per session, the report seq whose filing the cap refused (said once)
	web           *webHostState                // the gg web page served from this process (webhost.go)
	webOpts       webLaunchOptions             // gg --web / --web-addr for this run
	// webActive: the hosted page is the active interface and this terminal is
	// blocked (ui_switch.go). blockSel is the highlighted button, blockReason
	// the last refused activation, shown under the buttons.
	webActive bool
	// flipConsole: the session whose agent window went with the last switch
	// to the page (ui_switch.go).
	flipConsole domain.SessionID
	// actorDrop is set while a page's workspace request runs (webhost_workspace.go):
	// askBeforeDrop answers from it instead of pushing a popup.
	actorDrop *actorDropState
	// launchQuestion is the launch question held for the page while it is the
	// active side; a flip moves it to or from the popup.
	launchQuestion *workspaceLaunchPopup
	blockSel       int
	blockReason    string
	agentHost      *agentHostState                          // the agent MCP channel (agenthost.go); pointer: survives the value copy
	quitConfirmed  bool                                     // the quit-mode sessions popup confirmed "kill all and quit"; quitFilter lets the QuitMsg through
	sessionStates  map[domain.SessionID]domain.SessionState // last seen state per session, for exit notices
	subRows        *subRowLists                             // the session/task sub-rows the tabs' cursors were set against (session_cursor.go)
	subRowsAsOf    *subRowLists                             // set only on syncSubRows' copy: build the rows from these lists, not the live ones

	conflict              domain.ConflictState // source of the current conflict (merge/rebase parties), for the notice
	resumePromptShown     bool                 // one-shot: the continue/abort prompt fired for the current paused-op instance; re-arms when the state clears (maybeResumePrompt)
	resumePromptDismissed string               // the op the user answered Not now for: no prompt again until it ends (maybeResumePrompt)

	diffPartial   bool      // session default for new diffs (false = full); the f key toggles it
	diffLong      longMode  // session: long-line mode for new diffs (0 = scroll); w cycles
	diffImgLayout imgLayout // session: how an image pair is laid out in a diff; ctrl+w cycles
	diffCursor    string    // session override of [ui] diff_cursor ("" = follow config); the . menu's Cursor marker row cycles it
	// diffStacked is the S key's preference: a diff opened from a file list
	// shows EVERY file of that list in one scroll (diff_stack.go). Read from
	// promptstate at startup and written back on every flip — machine-local,
	// and independent of the web's own stacked pref (design R7).
	diffStacked bool
	// reviewStacked is the review overview split's stacked mode (S there):
	// its own promptstate key (split_prefs.go), never the diff view's.
	reviewStacked bool
	// stackSeq numbers the stacks this session has opened: each one's
	// generation, so a rebuilt stack drops the answers owed to the old one.
	stackSeq int

	noteCounts    domain.NoteCounts // badge counts (srcNotes); zero value = no badges
	notesAgentOff bool              // `a`: hide agent-written notes for this session

	previews []previewRow // saved merge previews + live summaries (srcPreviews)
	// rerootNotes asks the next full snapshot to chain a note-counts read: a
	// repo switch cleared the old repo's counts (reRoot).
	rerootNotes bool

	// Pull requests (pr_panel.go). forgeShown flips true on the first read that
	// finds a usable forge CLI and stays true for this repo session (reRoot
	// resets it): the tab never vanishes under the user, a later failure is
	// prsErr — an error row over the PREVIOUS list.
	forgeShown       bool
	forgeProvider    string // "github"; the error row's prefix
	forgeProbeKicked bool   // the one startup read has been dispatched for this repo
	prs              []model.PullRequest
	prsErr           string // first line of the last list failure; "" = fine
	prsLoaded        bool   // a list has landed at least once (distinguishes "loading" from "none")
	prsAnswered      bool   // a PR read answered this repo session (cached rows, a list, no forge, a failure): a start-at PR link waits for it
	prsInflight      bool
	prsGen           int
	// pendingPROpen is the PR whose diff opens once its FetchPRHead succeeds
	// (the pendingSwitch pattern; opFinishedMsg consumes and clears it).
	pendingPROpen *model.PullRequest
	// pendingPRLink is the PR whose link is copied once its FetchPRHead
	// succeeds: Copy link on an unfetched PR fetches it first (pr_link.go).
	pendingPRLink int
	// prLinkWait is Copy link's chain in flight (resolve → fetch → copy): the
	// status line wears ⏳ and the elapsed time until the link is copied or
	// the chain fails, so a slow forge never reads as a dead key.
	prLinkWait prLinkWait
	// mdDrawCancel stops the rendered view's background diagram pass
	// (md_diff_diagrams.go): a newer pass, a closed view or diagrams
	// switched off end the one in flight.
	mdDrawCancel context.CancelFunc
	// forgeSend is the send being run (forge_send.go): its plan renders the
	// confirm, its follow-up runs when the op ends. nil = none.
	forgeSend *forgeSendState
	// pendingPRsReload re-reads the PR list once the running ForgetPR lands
	// (the list is not a registry source, so pendingSources cannot carry it).
	pendingPRsReload bool
	// forgeGen is bumped by reRoot only: a PR forge read, send plan, group
	// list or body read started in the old repository is dropped when it
	// lands (F11). A PR-list read bumps prsGen, never this.
	forgeGen int
	// keptSendBody is the body a send's popup handed on: a failed or refused
	// send leaves it for the next Send review…/Verdict… of the same PR and
	// group (F12); a send that changed GitHub, or a repo switch, drops it.
	keptSendBody *keptSendBody
	// prPrefetch is the background PR prefetch this Model started (pr_panel.go):
	// cancelled on a repo switch, a newer list, and quit.
	prPrefetch *prPrefetchRun

	// Where the cursor lands once a mutation's reload arrives. Set by
	// handlePreviewMutatedMsg, consumed (and cleared) by the srcPreviews
	// arrival arm: the fresh rows are the first moment the new id exists.
	previewFocusID  string // record id to select after the reload ("" = leave the cursor be)
	previewFocusTab bool   // also make Previews the active/focused tab (the tab's own keys only)

	svc                 *domain.Service                                      // command layer; all git access goes through svc
	clipWrite           func(tty io.Writer, text string) (string, error)     // the clipboard writer behind copyToClipboardCmd; New sets the real one
	feed                *domain.CommitFeed                                   // single source of truth for commits
	commitsExhausted    bool                                                 // false → "Commits N+", true → "Commits N"
	commitsLoading      bool                                                 // a feed reload/page is in flight → show the loading glyph in the Commits title
	graphLayer          *commitgraph.Layer                                   // persistent lane-fold state so paging older commits appends to the graph in O(new) instead of re-laying all (nil = rebuild from scratch)
	graphLaidReal       int                                                  // count of real commits already folded into commitGraphRows via graphLayer
	graphWipLaid        int                                                  // WIP-row count folded into the current layer; a change forces a full rebuild
	graphBaseHash       string                                               // commits[0].Hash when the layer was seeded; a change (new HEAD / scope) forces a full rebuild
	graphWidth          int                                                  // current uniform fit width (display columns) of commitGraphRows
	commitsIdx          []int                                                // cached identity display-index slice for the unfiltered default-sort Commits panel (shared, read-only; valid iff len == commitsTotal); maintained by rebuildCommitGraph
	filterMemo          *commitFilterMemo                                    // memoized filtered Commits index (see filter_memo.go); nil in zero-value test Models = unmemoized
	identWCache         int                                                  // cached commitIdentWidth (O(n) lipgloss scan otherwise run per frame); maintained by rebuildCommitGraph
	identWValid         bool                                                 // identWCache reflects current commits+branches; false → commitIdentWidth falls back to a full scan
	feedScopeApplied    string                                               // signature of the scope last applied to the feed (see feedScopeSig); reload only when the desired scope differs
	commitScopeBranches []string                                             // included branches for the feed; empty = all local branches
	commitFilter        commitFilterFields                                   // path/author/grep/date narrowing of the feed
	commitGraphRows     []string                                             // cached single-line graph cells, parallel to the unified WIP+commits list; empty = none
	commitGraphLanes    []int                                                // cached node lane per unified row, parallel to the unified WIP+commits list
	segLayer            *commitgraph.SegmentLayer                            // persistent segment-fold state (the coloring analog of graphLayer); nil = rebuild from scratch
	commitSegs          []int                                                // cached development-line segment per commit (REAL commits only — no WIP prefix); colors scoped-view dots
	segBoundaryHashes   map[string]bool                                      // merge-base fork points for the active scope (async, from ScopeBoundaries); boundary marks decorations can't supply once a base branch moved past the fork
	wipRows             []wipRow                                             // 0–2 derived pseudo-rows (Working tree / Staged) shown atop the Commits feed when dirty
	commitListMode      bool                                                 // Commits feed rendered as a flat ●-gutter list, not a graph
	commitGraphCols     int                                                  // graph window width in LANES; 0 = use configured default
	commitGraphScroll   int                                                  // leftmost visible lane (0-based); resets on feed reload
	opCancel            context.CancelFunc                                   // cancels the in-flight op's context; nil when idle
	loadGen             int                                                  // bumped per superseding load; stale dataLoadedMsg are dropped
	srcGen              map[sourceKey]int                                    // per-source generation; stale dataAvailableMsg dropped
	srcInflight         map[sourceKey]bool                                   // a read of this source is outstanding (coalescing)
	srcLoading          map[sourceKey]bool                                   // a manual read is in flight → consuming panels show ⏳
	srcSince            map[sourceKey]time.Time                              // when the in-flight read of a source started (alt+U's state dump)
	loadStart           time.Time                                            // when the full load (startup, repo switch) began — the blank screen's alt+U hint
	lastStateDump       string                                               // the file alt+U wrote last ("" = none yet)
	repoConfigPath      string                                               // <repo-top>/.gg.toml; the refresh-rates editor writes here
	watchSupported      bool                                                 // gitwatch.Supported(commonDir); false on WSL2 9p → watch sources fall back to polling
	watcher             *gitwatch.Watcher                                    // file-watcher; nil when unsupported or no sources enabled
	watchGen            int                                                  // bumped per (re)build; stale watch msgs are dropped
	bgCtx               context.Context                                      // context for in-flight background (auto) reads; cancelled when a user op starts
	bgCancel            context.CancelFunc                                   // cancels bgCtx; nil when no background batch is active
	reviewCancel        context.CancelFunc                                   // cancels an in-flight review run; nil when none is active
	refreshLastRun      map[refreshItem]time.Time                            // last time each scheduled item fired (background scheduler)
	refreshDur          map[refreshItem][]time.Duration                      // rolling ring (≤10) of measured read durations per item (Phase C)
	bgQueue             []refreshItem                                        // FIFO of pending background reads; one drains per tick
	bgBusy              bool                                                 // a background read is in flight (sole lane-occupancy truth)
	bgActiveItem        refreshItem                                          // the running background item — meaningful ONLY when bgBusy
	startFetchSvc       *domain.Service                                      // the fetch on start in flight (start_fetch.go); nil = none
	startFetchCancel    context.CancelFunc                                   // cancels it (quit)
	startFetchAsked     map[*domain.Service]bool                             // services whose fetch on start is settled for the session
	startFetchRetries   map[*domain.Service]startFetchRetry                  // per service: when a fetch that gave way may be tried again
	startFetchRun       func(*domain.Service, context.Context) (bool, error) // test seam; nil = (*domain.Service).FetchOnStart
	bgFetchGen          int                                                  // bumped per fetch launch; stale bgFetchDoneMsg are dropped
	proc                process                                              // the single active long-running process; nil = none. IS the interface lock.

	running   bool
	opStart   time.Time // when the in-flight op began; the heartbeat reads it for the busy line's elapsed readout
	opIsFetch bool      // the in-flight op is engine.Fetch → record its duration into the fetch refresh row on completion
	statusMsg string
	// overviewExporting: an overview HTML export is being built
	// (startOverviewExport); its patchResolvedMsg clears it.
	overviewExporting bool
	stickyMsg         string // the sticky notice on the status line, "" when none: keypresses do not wipe it (entry_gone.go)
	stickyGen         int    // drops a stale sticky-notice expiry tick
	lastError         string // full text of the most recent status message worth reopening (a failure, or anything the one-line bar had to cut); [E] shows it wrapped (error_popup.go)
	loadedOK          bool   // a snapshot load has succeeded at least once: a later failure keeps the interface instead of blanking it
	opMsgs            chan tea.Msg
	modal             *decisionState
	recorder          *recorder // keystroke recorder (nil unless gg --record)
	quiet             bool      // headless golden-screen driver: no never-ending commands, virtual timers (headless.go)

	// Session snapshot (agent-facing; see session_snapshot.go). snapshotPath
	// "" = disabled (no repo / no state root). lastSnapshot is the last
	// serialized payload (timestamp-less) for write-on-change.
	snapshotPath      string
	snapshotCommonDir string
	snapshotWorktree  string
	lastSnapshot      []byte

	// Live steering (steer.go). steerDir is "" when steering is off (config,
	// or an unresolved repo). steerWatch is a POINTER so it survives the Model
	// value copy, like modal and popup; steerGen makes a repo switch drop the
	// old inbox's in-flight watcher messages.
	// steerClaimed records that initSteerInbox actually claimed this dir
	// (swept it and wrote the presence). It is NOT the same as steerWatch !=
	// nil, which is also false in the window between startSteerCmd's dispatch
	// and steerStartedMsg's arrival — discriminating on the watcher would
	// double-arm and re-run Discard.
	steerDir     string
	steerGen     int
	steerClaimed bool
	steerWatch   *steer.Watcher
	// childInbox is the steer inbox each session gg started was handed as
	// GG_INBOX (steer_kept.go keeps those inboxes answered). A map, so it
	// survives the Model value copy.
	childInbox map[domain.SessionID]string
	// taskTrack is what this TUI applied/reported of domain.Tasks() (task_track.go).
	taskTrack *taskTrack
	// pendingCommitMsg is a commit-message result per worktree that arrived
	// with no commit box open; the next c opens the box with it.
	pendingCommitMsg map[string]pendingMessage
	// keptSteer are the inboxes other than steerDir whose presence gg holds
	// for a running child (steer_kept.go).
	keptSteer map[string]bool
	// memdocs are the inboxes gg keeps for memory documents (steer_memdoc.go).
	memdocs *memdocInboxes
	// steerAsk is the pending "switch worktrees to show this?" question
	// (steer_switch_ask.go); a pointer, nil when none.
	steerAsk *steerSwitchAsk
	// startAtCmd, when set, is the navigate consumeStartAt replays instead of
	// startAt's link (an accepted steerAsk).
	startAtCmd *steer.Command

	// attention holds the bands `gg session highlight` painted, keyed by file
	// address. A map, so it survives the Model value copy. Marks live until
	// highlight_clear, a `status`/`all` reload command, or session end — NOT
	// the interval auto-refresh rebuilding a working-tree diff, and NOT the
	// `notes`-only reload every note mutation auto-posts, either of which
	// would wipe them without any agent action.
	attention map[attentionKey][]steerMark

	opName string // engine.OpName of the in-flight op; "" when idle
	// opRepoTag is repoTag() when the in-flight op started: its engine
	// questions name that repository, whichever member is live by then.
	opRepoTag string

	focus           panel
	lastLeftPanel   panel // ←'s return target; zero value = panelBranches
	activeLeftTab   panel // which of Branches/Remotes/Worktrees shows in the shared left tab slot; zero value = panelBranches
	activeFilesTab  panel // Files or Tags in the middle slot; zero value resolves to panelFiles via middleTab()
	activeBottomTab panel // Staged or Reflog in the bottom slot; zero value resolves to panelStaged via bottomTab()
	leftMax         panel // the pinned full-column left panel (valid only when leftMaxed)
	leftMaxed       bool  // t has maximized leftMax to fill the whole left column
	fullMax         panel // the pinned fullscreen panel (valid only when fullMaxed)
	fullMaxed       bool  // ctrl+t has maximized fullMax to fill the entire body

	remoteBranches []model.RemoteBranch // refs/remotes; shown by the Remotes tab
	shelfEntries   []model.ShelfEntry   // default bucket; shown by the Shelf tab
	sel            map[panel]int
	sortModes      map[panel]sortMode // per-panel display order (zero value = default)

	// Branch filters (alt+1…5; see branch_filter.go). The compiled slots come
	// from m.cfg; the ACTIVE slot is per panel (radio) and remembered per repo.
	branchFilters        [branchfilter.MaxSlots]branchfilter.Compiled // compiled from m.cfg; zero = all empty
	branchFilterWarnings []string                                     // CompileAll's warnings, shown in the Settings popup
	branchFilterSlot     map[panel]int                                // panelBranches / panelRemotes → active slot, 0 = none
	bfSlotsLoaded        bool                                         // loadBranchFilterSlots ran with BOTH a resolved repo key and this repo's rules
	bfCfgApplied         bool                                         // this repo's [[branches.filter]] blocks are the ones in branchFilters
	bfMemo               *branchFilterMemos                           // shared pointer, like filterMemo; invalidate() on every list/worktree write

	dispModes map[panel]dispMode // per-panel text display mode (zero value = modeCutoff); z cycles
	hscroll   map[panel]int      // per-panel horizontal scroll (modeScroll); shift+←/→
	headTimes map[string]int64   // worktree HEAD sha -> committer time (date sort)

	filterPanel  panel  // panel the filter is bound to (meaningful only when filterQuery != "" or filterTyping)
	filterQuery  string // case-insensitive substring; "" = no filter
	filterTyping bool   // true while /-input mode is capturing keys

	lastClick   clickTarget // last left-click target, for double-click detection
	lastClickAt time.Time   // when lastClick was pressed

	highlightQuery  string // Commits-panel @-highlight: case-insensitive substring; "" = no committed query
	highlightTyping bool   // true while @-input mode is capturing keys

	eager eagerSearch // /-search-into-history paging state; eager.active gates the chain

	searchHist map[string][]string // per-scope search-history rings, newest-first (loaded at startup)

	recallScope string // active recall ring; "" = none
	recallOpen  bool   // history dropdown visible
	recallIndex int    // highlight into the ring; 0 = newest (meaningful when recallOpen)
	recallDraft string // text captured when the dropdown opened (restored on esc/back-out)
}

// pendingCheckout remembers the SmartCheckout the TUI just dispatched so a
// CheckoutDivergedError at opFinishedMsg can offer "check out as different
// name…". base seeds the -2/-3 suggestion (the name whose ff just failed).
// Captured-and-cleared unconditionally at opFinishedMsg and cleared by reRoot
// (the pendingPushTags pattern). Stale-safe: only SmartCheckout (alone or
// inside a remote RecycleWorktree) produces the typed error, and every such
// dispatch overwrites this field. recycleDir != "" = the checkout was the
// first half of recycling that worktree: the rename re-dispatches the recycle.
type pendingCheckout struct {
	remoteRef  string
	base       string
	intent     engine.CheckoutIntent
	recycleDir string
}

type panel int

const (
	panelBranches panel = iota
	panelWorktrees
	panelRemotes
	panelFiles
	panelStaged
	panelCommits
	panelTags
	panelReflog
	panelPreviews
	panelPRs
	panelCount
)

// leftTabs is the display order of the shared left-slot tabs; the ctrl+←/→
// cycle walks this list. Enum value order is unrelated to display order. The
// Pull requests tab exists only once a forge CLI has proved usable for this
// repository (forgeShown): with no forge the feature is simply not there.
func (m Model) leftTabs() []panel {
	tabs := []panel{panelBranches, panelRemotes, panelWorktrees, panelPreviews}
	if m.forgeShown {
		tabs = append(tabs, panelPRs)
	}
	return tabs
}

// filesTabs is the display/cycle order of the middle-slot tabs (the Files box).
var filesTabs = []panel{panelFiles, panelTags}

// bottomTabs is the display/cycle order of the bottom-left slot tabs (the Staged
// box shares its slot with the read-only Reflog viewer).
var bottomTabs = []panel{panelStaged, panelReflog}

// New constructs the initial model for svc.
func New(svc *domain.Service) Model {
	m := Model{
		svc:                    svc,
		histWalks:              &historyWalks{},
		sessWatch:              &sessionWatch{},
		actWatch:               &activityWatch{},
		actSeq:                 seqPtr(domain.SessionNoticeSeq()), // never replay notices posted before this model
		tourSeq:                &map[domain.SessionID]uint64{},
		tourRoots:              &map[string]string{},
		tourRefused:            &map[domain.SessionID]uint64{},
		web:                    newWebHostState(),
		clipWrite:              clipboard.Copy,
		feed:                   svc.CommitFeed(),
		loading:                true,
		loadStart:              time.Now(),
		sel:                    map[panel]int{},
		views:                  map[model.CheckoutKey]*worktreeView{},
		sortModes:              map[panel]sortMode{panelBranches: sortDateDesc},
		dispModes:              map[panel]dispMode{},
		hscroll:                map[panel]int{},
		srcGen:                 map[sourceKey]int{},
		srcInflight:            map[sourceKey]bool{},
		srcLoading:             map[sourceKey]bool{},
		srcSince:               map[sourceKey]time.Time{},
		refreshLastRun:         map[refreshItem]time.Time{},
		refreshDur:             map[refreshItem][]time.Duration{},
		activeLeftTab:          panelBranches,
		opLog:                  newOpLog(),
		promptStore:            defaultPromptStore(),
		toolNoted:              map[string]bool{},
		noticeSessionDismissed: map[string]bool{},
		away:                   newAwayState(),
		attention:              map[attentionKey][]steerMark{},
		filterMemo:             &commitFilterMemo{},
		branchFilterSlot:       map[panel]int{},
		bfMemo:                 &branchFilterMemos{},
		openFiles:              &openFilesReg{},
		docs:                   agentdocs.Shared(),
		childInbox:             map[domain.SessionID]string{},
		taskTrack:              newTaskTrack(),
		pendingCommitMsg:       map[string]pendingMessage{},
		keptSteer:              map[string]bool{},
		memdocs:                newMemdocInboxes(),
	}
	m.docsSub = newDocsTrack(m.docs)
	return m.loadPrefs()
}

// loadPrefs seeds the session from the machine-global TUI preferences. They
// are read once here rather than per repo (no state dir → nil store → the
// defaults: single-file diffs, a flat repo switcher).
func (m Model) loadPrefs() Model {
	if m.promptStore != nil {
		m.diffStacked = m.promptStore.StackedDiff()
		m.reviewStacked = m.promptStore.StackedReviewFiles()
		m.repoGrouped = m.promptStore.RepoGrouped()
	}
	return m
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.bootstrapCmd(), loadSearchHistCmd(m.svc), m.heartbeatCmd(), m.repoHealthCmd(m.noticeGen), m.refreshToolStatusesCmd(), m.startSteerCmd(m.steerGen), m.waitSessionsCmd(), m.waitActivityCmd(), m.waitTasksCmd(), m.waitDocsCmd(), m.startupWebCmd(), waitAgentSpawnCmd(m.agentHost))
}

// Update runs update, then hands every open diff the [ui] file_width in
// effect (syncDiffWidths). update in turn wraps the real dispatcher with the
// one piece of bookkeeping every message shares: whenever dispatch changed
// statusMsg to a failure, keep the
// full text in lastError. The status bar is one line and truncates, so the
// untruncated message has to survive somewhere for [E] to show it. There are
// ~110 statusMsg call sites, so this is the only place that can know a
// message changed. Recursive m.Update(synthKey(…)) self-calls pass through
// here too, which is correct: a synthesized key that reports a failure
// deserves to be recorded like any other. It also consumes a pending --at
// start link the moment startAtReady() holds (see the inline rationale
// below).
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	nm, cmd := m.syncSubRows().update(msg)
	if mm, ok := nm.(Model); ok {
		mm = mm.syncSubRows()
		mm.syncDiffWidths()
		mm, paused := mm.syncPausedNotices()
		if paused != nil {
			cmd = tea.Batch(cmd, paused)
		}
		mm, missing := mm.applyAway()
		if missing != nil {
			cmd = tea.Batch(cmd, missing)
		}
		mm, draw := mm.syncDiagrams()
		if draw != nil {
			cmd = tea.Batch(cmd, draw)
		}
		return mm, cmd
	}
	return nm, cmd
}

// syncDiffWidths hands every open diff — a diff layer, the history view's
// right pane — the [ui] file_width in effect, laying it out again when that
// changed. Run after every message, so a diff opened by it, or a width just
// saved, is laid out at the cap before the frame is drawn; the many places
// that build a diffView need not know about it.
func (m Model) syncDiffWidths() {
	if m.layers == nil {
		return
	}
	fw := m.fileWidth()
	sync := func(v *diffView, body int) {
		if v == nil || v.fw == fw {
			return
		}
		if v.width <= 0 { // not laid out yet: the first layout takes it
			v.fw = fw
			return
		}
		gut := v.gutter()
		before := v.paneWFor(v.width, gut)
		v.fw = fw
		if v.paneWFor(v.width, gut) == before {
			return // the cap does not bind at this width either way: nothing moves
		}
		// Re-wrap as a resize does: the viewport anchored to its top line,
		// then clamped, the cursor kept on screen.
		topLine := 0
		if v.offset < len(v.disp) {
			topLine = v.disp[v.offset].line
		}
		v.relayout(v.width)
		v.clampHOffset()
		if topLine < len(v.lineStart) {
			v.offset = v.lineStart[topLine]
		}
		v.scroll(0, body)
		v.ensureCursorVisible(body)
	}
	for _, l := range m.layers.entries {
		switch l := l.(type) {
		case *diffView:
			sync(l, m.diffBodyRows())
		case *historyView:
			sync(l.diff, m.historyBodyRows())
		}
	}
}

// update is Update's body (the lastError / --at bookkeeping described on
// Update): every message, before syncDiffWidths.
func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if hd, ok := msg.(handoverDoneMsg); ok {
		// The terminal is ours again: mouse tracking back on (Bubble Tea's
		// restore leaves it off — see handoverDoneMsg), then the child's result.
		if hd.inner == nil {
			return m, tea.EnableMouseCellMotion
		}
		nm, cmd := m.Update(hd.inner)
		return nm, tea.Batch(tea.EnableMouseCellMotion, cmd)
	}
	if nm, cmd, taken := m.blockedMsg(msg); taken {
		return nm, cmd // the web UI is active: the two buttons, nothing else (ui_switch.go)
	}
	if nm, taken := m.routeSlotMsg(msg); taken {
		return nm, nil // addressed to a worktree not on screen: it waits on its slot, or is gone (slot_msg.go)
	}
	before := m.statusMsg
	nm, cmd := m.dispatchParkedAware(msg)
	// Invariant this relies on: every dispatch path returns a Model (true of
	// every case today). If that ever stopped holding, the ok-guard below
	// would silently skip the capture instead of failing loud — lastError
	// would quietly go stale and [E] would show an older failure, with no
	// test catching it.
	next, ok := nm.(Model)
	if !ok {
		return nm, cmd
	}
	next = next.syncSubRows() // before anything below reads a cursor (a removed row's lands on a heading, session_cursor.go)
	// --at fires the moment EVERY startAtReady precondition has landed —
	// checked centrally HERE, after every dispatch, rather than at each
	// precondition's own handler: applySteer refuses any navigate while
	// m.loading is true (steerRefusal's opsIdle gate), and the startup
	// bootstrap fan-out keeps it true until every source (branches, notes,
	// identity, …) has landed, not just the snapshot/size/previews trio. A
	// per-handler check would fire while a sibling source was still loading,
	// landing --at in an unretried "an operation is running" refusal. A
	// central post-dispatch check re-evaluates on every message, so whichever
	// one finally clears m.loading fires it.
	if next.pendingReturnView != "" {
		next = next.takeQueuedReturn() // a held return goes once the surface or the op clears (worktree_view.go)
	}
	// Before the page is told what is open: it hears of the move whole.
	for len(next.relinkMoved) > 0 && next.switchRefusalBy(true) == "" {
		var follow tea.Cmd
		first := next.relinkMoved[0]
		next.relinkMoved = next.relinkMoved[1:]
		next, follow = next.applyRelinked(first)
		cmd = tea.Batch(cmd, follow)
	}
	next.pushWebWorkspace()
	if next.viewKick && !next.webActive { // blocked: the page does its own reads, the flag waits for activation
		next.viewKick = false
		next.srcInflight[srcStatus] = true // silent: no srcLoading, no ⏳ gate
		next.srcInflight[srcNotes] = true
		next.srcInflight[srcFeed] = true
		cmd = tea.Batch(cmd, next.viewKickCmd())
	}
	if da, ok := msg.(dataAvailableMsg); ok && da.err != nil && !next.webActive {
		if r := next.liveRepo(); r != nil && !r.gone {
			cmd = tea.Batch(cmd, next.awayCheckCmd(r)) // did the read fail because the repository went?
		}
	}
	if r := next.awayKick; r != nil {
		next.awayKick = nil
		cmd = tea.Batch(cmd, next.awayCheckCmd(r))
	}
	if next.memberWatchKick {
		next.memberWatchKick = false
		cmd = tea.Batch(cmd, next.unreadMemberLoads(), next.memberWatchStarts()) // sleeping members get their own watchers (member_watch.go)
	}
	if next.verdictsDue && !next.webActive { // blocked: as viewKick
		var read tea.Cmd
		next, read = next.readDueVerdicts()
		cmd = tea.Batch(cmd, read)
	}
	if r := next.learned; r != nil && !next.webActive { // blocked: as viewKick
		next.learned = nil
		switch {
		case r != next.liveRepo():
			if r.svc != nil && !r.missing {
				cmd = tea.Batch(cmd, memberLoadCmd(r))
			}
		case !next.memberFirstLive: // else the full read below
			var lists tea.Cmd
			next, lists = next.reloadSourcesCmd([]sourceKey{srcBranches, srcWorktrees}, reloadOpts{})
			cmd = tea.Batch(cmd, lists)
		}
	}
	if next.memberFirstLive && !next.webActive { // blocked: as viewKick
		// A member on screen for the first time: everything the single
		// repository reads at start — every source, the health probe (the
		// branch-filter key, the notices) and its [[branches.filter]] rules.
		// Silent (not manual): the panels fill as the reads land and no
		// action gate closes — the slot's loading marker says what is
		// still missing; a blocking reload would refuse the next alt+w.
		next.memberFirstLive = false
		if r := next.liveRepo(); r != nil {
			r.loaded, r.everLive = true, true // its lists fill as the reads land; asleep again, it is watched like every loaded member
		}
		var full, forge tea.Cmd
		next, full = next.reloadAllCmd(reloadOpts{startup: true, hardFeed: true})
		next.noticeGen++
		if next.ws == nil || next.bfCfgApplied {
			next = next.applyBranchFilterConfig()
		} else {
			// Its config was never read (visited before its load landed, or
			// revived): compiling none here would drop the remembered slot.
			cmd = tea.Batch(cmd, memberLoadCmd(next.liveRepo()))
		}
		next, forge = next.kickForgeProbe() // the member's own forge (its slot's flag: once per member)
		cmd = tea.Batch(cmd, full, next.repoHealthCmd(next.noticeGen), forge)
	}
	// A grouped tab's cursor never rests on a member heading: a fresh list,
	// a restored selection or a clamp that landed on one steps down (or up
	// at the end). The active tab only: the check builds the grouped list.
	if next.ws != nil {
		if p := next.activeLeftTab; p == panelBranches || p == panelWorktrees {
			next = next.cursorIntoHeadingGroup(p)
		}
	}
	if next.startWorkspace != nil && next.ws == nil {
		// A workspace asked for across a re-root whose probe beat the load:
		// opens once the new home slot is seeded and its identity known.
		var startCmd tea.Cmd
		next, startCmd = next.startWorkspaceIfAsked()
		cmd = tea.Batch(cmd, startCmd)
	}
	if next.workspaceAskPending && next.opsIdle() && next.topLayer() == nil && next.modal == nil && next.proc == nil {
		var askCmd tea.Cmd
		next, askCmd = next.maybeAskWorkspace() // the launch question, held while the startup fan-out loaded
		cmd = tea.Batch(cmd, askCmd)
	}
	if len(next.replay) > 0 {
		var replayCmd tea.Cmd
		next, replayCmd = next.replayQueued() // what landed for this worktree while it slept (slot_replay.go)
		cmd = tea.Batch(cmd, replayCmd)
	}
	if next.startAtReady() {
		var atCmd tea.Cmd
		next, atCmd = next.consumeStartAt()
		cmd = tea.Batch(cmd, atCmd)
	}
	if next.statusMsg != before && statusNeedsFull(next.statusMsg, next.width) {
		next.lastError = next.statusMsg
	}
	if next.windowState.cyclePark != nil && next.windowsOpen() {
		next = next.dropCyclePark() // a window opened at alt+q's plain stop: the parked ones are lost (worktree_walk.go)
	}
	next.sweepHistoryWalks()
	return next, cmd
}

// dispatch implements tea.Model's Update logic (see the Update wrapper above
// for the lastError capture this leaves to its caller).
func (m Model) dispatch(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m = m.syncConsoleSizeIfFocused() // a focused console owns the size; an unfocused one follows the viewer typing
		// A resize can flip fullMaxActive false→true without any surface
		// closing (leftColumnPanels empties below 40 columns and refills on
		// widen), so this is a pin-resume point like reRoot/closeStashView.
		m = m.reconcileFullscreenFocus()
		if msg.Width > 0 && msg.Width < splitMinWidth {
			m = m.narrowSplits() // two panes no longer fit: the overview goes full-screen
		}
		if m.filesView != nil && msg.Width > 0 && msg.Width < 40 {
			// The narrow layout has no left column; without this the view
			// would keep capturing keys while invisible.
			m = m.closeFilesView()
			m.statusMsg = i18n.T("files view closed: terminal too narrow")
		}
		if dv := m.diffLayer(); dv != nil && msg.Width > 0 {
			if msg.Width < 60 {
				if ml := layerOf[*mdDiffLayer](m); ml != nil && !ml.file { // the rendered view goes with its diff
					m = m.removeLayer(ml)
				}
				m = m.removeLayer(dv)
				m.diffTag = ""
				m.statusMsg = i18n.T("diff closed: terminal too narrow")
			} else {
				// Re-wrap at the new width, keeping the viewport anchored to
				// the logical line currently at the top.
				v := m.diffLayer()
				topLine := 0
				if v.offset < len(v.disp) {
					topLine = v.disp[v.offset].line
				}
				w, _ := m.overlayDims()
				v.relayout(w)
				v.clampHOffset()
				if topLine < len(v.lineStart) {
					v.offset = v.lineStart[topLine]
				}
				v.scroll(0, m.diffBodyRows())
				if v.stk != nil {
					// The taller (or shorter) viewport changes what is "near":
					// top the stack's queue up for it.
					return m.pumpStack()
				}
			}
		}
	case consoleChangedMsg:
		if m.console == nil || msg.id != m.console.id || msg.gen != m.console.gen {
			return m, nil // a closed or replaced console's waiter dies here
		}
		if _, ok := m.consoleSession(); !ok {
			return m, nil
		}
		var clipCmd tea.Cmd
		m, clipCmd = m.consumeConsoleClip()
		return m, tea.Batch(clipCmd, waitSessionCmd(m.console, msg.id, msg.gen))
	case sessionsChangedMsg:
		return m.onSessionsChanged()
	case sessionLogMsg:
		return m.onSessionLog(msg)
	case sessionLogTickMsg:
		return m.onSessionLogTick(msg)
	case sessionActivityMsg:
		return m.onSessionActivity()
	case webStartedMsg:
		return m.onWebStarted(msg)
	case webRerootMsg:
		return m.onWebReroot(msg)
	case webSwitchRequestMsg:
		return m.onWebSwitchRequest(msg)
	case webSessionRequestMsg:
		return m.onWebSessionRequest(msg)
	case webQuitRequestMsg:
		return m.onWebQuitRequest(msg)
	case webConfigChangedMsg:
		return m.onWebConfigChanged(msg)
	case webWorkspaceRequestMsg:
		return m.onWebWorkspaceRequest(msg)
	case webActivateRequestMsg:
		return m.onWebActivateRequest(msg)
	case webSessionStartedMsg:
		return m.onWebSessionStarted(msg)
	case agentSpawnRequestMsg:
		return m.onAgentSpawnRequest(msg)
	case agentSpawnedMsg:
		return m.onAgentSpawned(msg)
	case tasksChangedMsg:
		return m.onTasksChanged()
	case agentDocsChangedMsg:
		return m.onAgentDocsChanged()
	case taskLaunchReadyMsg:
		return m.applyTaskLaunchReady(msg)
	case taskSubmittedMsg:
		return m.applyTaskSubmitted(msg)
	case quitHeldMsg:
		return m.openSessionsPopup(true)
	case agentEnsureMsg:
		return m.applyAgentEnsure(msg)
	case agentStartedMsg:
		return m.applyAgentStarted(msg)
	case stackStatMsg:
		// The stack's +/− counts, in one numstat (diff_stack.go).
		return m.applyStackStats(msg), nil
	case stackFileMsg:
		// One file of the open stack arrived (diff_stack.go). Stale
		// generations are dropped inside applyStackFile, which hands back the
		// command resolving that file's own review notes.
		m, ncmd := m.applyStackFile(msg)
		// A parked steer lands HERE for a stack: its files arrive as
		// stackFileMsg, never as the diffMsg the single-file view waits on.
		var scmd, jcmd tea.Cmd
		if dv := m.diffLayer(); dv != nil {
			m, scmd = m.drainPendingDiff(dv)
		}
		m, jcmd = m.drainStackJump(msg.idx) // a go-to-line parked on this file
		nm, pcmd := m.pumpStack()
		return nm, tea.Batch(ncmd, scmd, jcmd, pcmd)
	case stackNotesMsg:
		// One stacked file's review notes arrived. Every file of a stack
		// resolves its own, against the address its own loader stamped.
		dv := m.diffLayer()
		if dv == nil || dv.stk == nil || msg.gen != dv.stk.gen || msg.err != nil {
			return m, nil // closed, rebuilt meanwhile, or best-effort failure
		}
		body := m.diffBodyRows()
		hold := dv.anchorAt(dv.curLine)
		wasVisible := dv.cursorVisible(body)
		dv.forgePR = m.prOfView(dv) // marks and group bars draw in a PR's diff only
		dv.setNotesFor(msg.idx, msg.notes)
		dv.rebuild()
		dv.curLine = dv.lineAt(hold)
		dv.scroll(0, body)
		// A }/{ step into this file parked its landing: the note it must sit
		// on only exists now. It supersedes the re-anchor above.
		var landed bool
		if m, landed = m.drainStackLanding(msg.idx, body); landed {
			return m, nil
		}
		if wasVisible {
			dv.revealCursorNotes(body)
		}
		return m, nil
	case diffMsg:
		dv := m.diffLayer()
		if dv == nil || msg.tag != m.diffTag {
			return m, nil // closed, or a stale result
		}
		compare := dv.compare // the opener's identity, not the loader's content (shared loaders don't know)
		// A query started while this file was still loading lives on dv, not
		// msg.view (the loader built that with no Model to search from): save
		// it across the overwrite and re-find so it survives the load arrival,
		// mirroring blameMsg/fileContentMsg above.
		search, searchOrig := dv.search, dv.searchOrig
		// The SIDE is the user's choice, not the loader's: a reload of the same
		// file must not throw them back to the right pane. The SELECTION is the
		// opposite — the line stream is brand new, so the indexes it holds mean
		// nothing any more.
		onOld := dv.onOld
		// A note stamp that landed on the LIVE view while this load was in
		// flight (a commit pair's scope arrives by its own message) is newer
		// than the identity the loader snapshotted at dispatch: keep it.
		lateAddr, lateSet, lateReview := dv.noteAddr, dv.previewSet, dv.reviewID
		autoTag := dv.mdAutoTag // the file [ui] rendered_diff already opened rendered
		dv.cancelTok()          // the view being replaced needs its colours no more
		*dv = *msg.view
		if dv.noteAddr.Path == "" && lateAddr.Path != "" {
			dv.noteAddr, dv.previewSet = lateAddr, lateSet
		}
		if dv.reviewID == "" {
			dv.reviewID = lateReview
		}
		dv.loading = false
		dv.compare = dv.compare || compare
		dv.search, dv.searchOrig = search, searchOrig
		dv.onOld = onOld
		dv.mdAutoTag = autoTag
		dv.lsel.clear()
		if dv.search.active() {
			dv.refindAfterRebuild()
			if dv.search.cur >= 0 {
				dv.goToHit(dv.search.cur, m.diffBodyRows())
			}
		}
		// The loader built this view with no Model to ask, so re-apply the
		// session's agent-layer choice, then resolve this address's notes off
		// the UI thread (tag-gated on arrival, like the diff itself).
		dv.hideAgent = m.notesAgentOff
		// A parked navigate lands HERE, not at open time: *dv = *msg.view above
		// has just overwritten curLine and offset with the loader's values.
		var scmd tea.Cmd
		parked := (m.pendingSteer != nil && m.pendingSteer.tag == msg.tag) ||
			(m.diffLand != nil && m.diffLand.tag == msg.tag) || (m.noteLand != nil && m.noteLand.tag == msg.tag)
		m, scmd = m.drainPendingDiff(dv)
		// Leaving a stack (S) parked the line the reader was on: the view it
		// named exists only now.
		m = m.drainLineLanding(dv, msg.tag)
		m = m.drainMdStep(dv, msg.tag, parked)
		return m, tea.Batch(m.loadNotesCmd(), scmd, m.diffTokCmd(dv, msg.tag, nil))
	case notesLoadedMsg:
		dv := m.diffLayer()
		if dv == nil || msg.tag != m.diffTag {
			return m, nil // closed, or stepped to another file
		}
		if msg.err != nil {
			return m, nil // notes are best-effort; the sweep logs real failures
		}
		body := m.diffBodyRows()
		cr, hadRow := dv.cursorRow()
		wasVisible := dv.cursorVisible(body) // a free-scrolled view keeps its place
		dv.forgePR = m.prOfView(dv)          // marks and group bars draw in a PR's diff only
		dv.setNotes(msg.notes)
		dv.relayout(dv.width)
		dv.reanchorAfterRebuild(cr, hadRow, wasVisible, body)
		// A }/{ file step parked its landing here, not at open time: the notes
		// it must land on only exist now. It supersedes the re-anchor above —
		// the cursor it restored is the loader's, not one the user placed.
		if m.noteLand != nil && m.noteLand.tag == msg.tag {
			land := *m.noteLand
			m.noteLand = nil
			var landed bool
			if land.id != "" {
				m, landed = m.gotoNote(land.id)
			} else {
				m, landed = m.landOnNote(land.dir)
			}
			if landed {
				return m, nil
			}
		}
		if wasVisible {
			dv.revealCursorNotes(body)
		}
		return m, nil
	case noteMutatedMsg:
		if msg.err != nil {
			m.statusMsg = i18n.T("note: %s", msg.err.Error())
			if msg.clearMarks { // written from the full-screen diff, which draws no status line
				m.diffNotice = "▸ " + m.statusMsg
			}
			return m, nil
		}
		if v := m.diffLayer(); v != nil && msg.clearMarks {
			v.lsel.clear()
		}
		// One reload, not two: the srcNotes arrival handler re-resolves the open
		// diff's notes itself, and reloadSourcesCmd always dispatches (no
		// in-flight dedupe), so adding loadNotesCmd() here would only buy a
		// second NotesFor pass per mutation.
		var counts tea.Cmd
		m, counts = m.reloadSourcesCmd([]sourceKey{srcNotes}, reloadOpts{})
		if msg.sendPR != 0 && msg.sendID != "" && msg.sendGen == m.forgeGen { // Reply & send: the draft is saved, now send it
			var send tea.Cmd
			m, send = m.forgeSendCmd(domain.PRSendRequest{PR: msg.sendPR, Notes: []string{msg.sendID}})
			return m, tea.Batch(counts, send)
		}
		return m, counts
	case notesClearedMsg:
		// The clear is always run from the diff view, which owns the whole
		// screen and draws no status line — statusMsg alone would never be
		// seen. diffNotice is that surface's own transient notice (the
		// bottom-left box the file-step cues use), so the outcome is posted to
		// both: the box for the user looking at the diff, statusMsg for the
		// panels underneath and the session snapshot.
		if msg.err != nil {
			m.statusMsg = i18n.T("note: %s", msg.err.Error())
			m.diffNotice = "▸ " + m.statusMsg
			return m, nil
		}
		// The count is the only thing a whole-address clear leaves to say:
		// nothing of the file's notes remains to look at. The refresh is
		// exactly noteMutatedMsg's — one srcNotes reload, which re-resolves the
		// open diff and repaints the ◆N badges.
		m.statusMsg = i18n.T("Removed %d notes", msg.n)
		m.diffNotice = "▸ " + m.statusMsg
		var cleared tea.Cmd
		m, cleared = m.reloadSourcesCmd([]sourceKey{srcNotes}, reloadOpts{})
		return m, cleared
	case repoHealthMsg:
		return m.applyRepoHealth(msg)
	case featureVerdictsMsg:
		return m.applyFeatureVerdicts(msg)
	case lockRecheckMsg:
		return m.applyLockRecheck(msg), nil
	case toolStatusesMsg:
		return m.onToolStatuses(msg)
	case toolConfigEditedMsg:
		if msg.err != nil {
			m.statusMsg = i18n.T("edit: %s", msg.err.Error())
		}
		return m.reloadToolConfig(), m.refreshToolStatusesCmd()
	case driftCheckMsg:
		if msg.gen != m.noticeGen {
			return m, nil // stale: a repo switch superseded this branch's drift check
		}
		if msg.err != nil {
			// Best-effort, like every other health-derived notice — but the
			// PAUSED half of the notice needs no store read to be valid: the
			// op paused for conflicts and a human resolved them, which is
			// worth saying whether or not DriftAfter could reach the version
			// store. Dropping the whole message here swallowed that. An empty
			// report makes driftNotice take its "nothing was recorded to
			// compare it against" branch, which is exactly true.
			if !msg.paused {
				return m, nil
			}
			return m.applyDriftReport(msg.branch, domain.DriftReport{}, true)
		}
		return m.applyDriftReport(msg.branch, msg.report, msg.paused)
	case awayCheckedMsg:
		return m.onAwayChecked(msg)
	case relinkFoundMsg:
		return m.onRelinkFound(msg)
	case relinkCheckedMsg:
		return m.onRelinkChecked(msg)
	case relinkDoneMsg:
		return m.onRelinkDone(msg)
	case relinkAcceptFailedMsg:
		m.statusMsg = i18n.T("could not record the repository's new path: %s", msg.err.Error())
		return m, nil
	case memberLoadedMsg:
		return m.applyMemberLoad(msg)
	case wsPathResolvedMsg:
		if p := layerOf[*workspacePopup](m); p != nil {
			return m.addResolved(p, msg)
		}
		return m, nil
	case wsProbeMsg:
		if p := layerOf[*workspacePopup](m); p != nil {
			p.applyProbe(msg)
		}
		return m, nil
	case memberWatchReadyMsg:
		return m.onMemberWatchReady(msg)
	case memberWatchEventMsg:
		return m.onMemberWatchEvent(msg)
	case memberWatchClosedMsg:
		return m, nil
	case memberPollTickMsg:
		return m.onMemberPollTick(msg)
	case snapshotTargetMsg:
		if msg.svc != m.homeSvc() {
			return m, nil // stale: a later repo switch (or adopt) superseded this resolve; a console's view never does
		}
		m.snapshotCommonDir = msg.commonDir
		m.snapshotWorktree = msg.worktree
		m.snapshotPath = config.SessionSnapshotPath(msg.commonDir)
		m.lastSnapshot = nil
		// The steer inbox is keyed by WORKTREE under the same session dir, so it
		// re-homes on exactly the same beat.
		m.steerDir = steerDirFor(msg.commonDir, msg.worktree)
		m = m.initSteerInbox()
		m = m.attachShownRoots() // the docs directories live under the same session dir
		return m, m.startSteerCmd(m.steerGen)
	case gitConfigRowsMsg:
		if msg.gen != m.gitConfigGen {
			return m, nil // stale: reopened or repo-switched since dispatch
		}
		// Report the write result even if the popup was already closed (esc)
		// before this async re-read landed — hoisted above the popup-nil
		// check below, which only governs the row/loading display.
		if msg.summary != "" {
			m.statusMsg = msg.summary
		}
		var healthCmd tea.Cmd
		if msg.health != nil {
			// The write cmd chained a post-write health re-read; apply it
			// through the same path a background repoHealthMsg would take,
			// gen-guarded against the CURRENT notice generation.
			m, healthCmd = m.applyRepoHealth(repoHealthMsg{gen: m.noticeGen, health: *msg.health})
		}
		if p := layerOf[*gitConfigPopup](m); p != nil {
			wasLoading := p.loading
			p.loading = false
			if msg.err != nil {
				m.statusMsg = i18n.T("git config explorer: %s", friendlyOpError(msg.err))
				if wasLoading {
					// The initial load failed: nothing to show — close.
					return m.popLayer(), healthCmd
				}
				// A failed write / post-write re-read: keep the popup open
				// on the stale rows instead of yanking it away.
				return m, healthCmd
			}
			p.rows = msg.rows
			if n := len(p.visible()); p.sel >= n && n > 0 {
				p.sel = n - 1
			}
		}
		return m, healthCmd
	case versionsLoadedMsg:
		if msg.gen != m.versionsGen {
			return m, nil // stale: reopened, mode-switched, or repo-switched since dispatch
		}
		if p := layerOf[*versionsPopup](m); p != nil {
			p.loading = false
			if msg.err != nil {
				p.err = renderLoadError(msg.err)
				p.rows = nil
			} else {
				p.err = ""
				p.rows = msg.rows
				if n := len(p.rows); p.sel >= n {
					if n > 0 {
						p.sel = n - 1
					} else {
						p.sel = 0
					}
				}
			}
		}
		return m, nil
	case versionBranchesLoadedMsg:
		if msg.gen != m.versionsGen {
			return m, nil // stale: reopened or repo-switched since dispatch
		}
		if p := layerOf[*versionsPopup](m); p != nil {
			p.loading = false
			if msg.err != nil {
				p.err = renderLoadError(msg.err)
				p.branchRows = nil
			} else {
				p.err = ""
				p.branchRows = msg.rows
				if n := len(p.branchRows); p.sel >= n {
					if n > 0 {
						p.sel = n - 1
					} else {
						p.sel = 0
					}
				}
			}
		}
		return m, nil
	case noticeBlinkMsg:
		if msg.gen != m.blinkGen || !m.noticesUnread {
			return m, nil // stale lane or read: stop re-arming
		}
		m.blinkOn = !m.blinkOn
		return m, m.noticeBlinkCmd(msg.gen)
	case workingReviewsMsg:
		if msg.err == nil && msg.gen == m.workingReviewsGen {
			m = m.withWorkingReviews(msg.reviews)
		}
		return m, nil

	case reviewViewMsg:
		return m.handleReviewViewMsg(msg)
	case commitOverviewMsg:
		return m.onCommitOverview(msg)
	case reviewsFollowMsg:
		return m.onReviewsFollow(msg)
	case commitReviewsMsg:
		return m.onCommitReviews(msg)
	case commitFilesMsg:
		m.filesReadInflight = false // the outstanding per-commit read has landed; nav may issue again
		if m.filesView == nil || msg.hash != m.filesHash {
			return m, nil // view closed, or a stale result from fast movement
		}
		if msg.err != nil {
			m.statusMsg = i18n.T("files: %s", msg.err.Error())
			if len(m.filesView.lines) == 1 && isLoadingPlaceholder(m.filesView.lines[0].text) {
				m.filesView.lines = []contentLine{{text: i18n.T("(load failed)")}}
			}
			// Only the pending waiting on THIS list is answered; one parked on
			// a diff (or on another commit) is not this failure's business.
			if ps := m.pendingSteer; ps != nil && ps.stage == steerStageFiles && ps.hash == msg.hash {
				return m.failPending("the commit's file list failed to load: " + msg.err.Error())
			}
			return m, nil
		}
		// Only lines and cursor are replaced; the search query intentionally
		// survives the commit change (track one file through history).
		if st := m.filesReview; st != nil && st.tip == msg.hash {
			m.filesView.lines = reviewTreeLines(st, commitFileLines(msg.files))
			m.filesView.sel = reviewSummaryRow(m.filesView.lines)
			m.filesContext = shortHash(msg.hash) + " " + msg.subject
			m.filesCommit = msg.commit
			return m.drainPendingFiles()
		}
		m.filesReview = nil // the commit list moved on: a plain commit view now
		m.filesView.lines = layCommitOverviews(m.commitOverviewHeads(msg.hash),
			withReviewLines(domain.ReviewsShownOn(msg.reviews, m.viewBranches()), withScopeLines(m.shownScopes(msg.hash),
				withNotedLines(notedElsewhere(m.noteCounts.PlainByCommitPath, msg.hash, msg.files), commitFileLines(msg.files)))))
		m.filesView.sel = 0
		var after tea.Cmd
		if msg.noReviews { // a follow-live list: its reviews come once the cursor rests
			m, after = m.reviewsFollowCmd(msg.hash)
		}
		after = tea.Batch(after, m.prefetchFilesCmd()) // the next steps: cache hits
		if id := m.filesLandNote; id != "" {
			m.filesLandNote = ""
			for i, l := range m.filesView.visible() {
				if l.noteID == id {
					m.filesView.sel = i
				}
			}
		}
		if sc := m.filesLandScope; sc != "" {
			m.filesLandScope = ""
			for i, l := range m.filesView.visible() {
				if l.noteScope == sc {
					m.filesView.sel = i
				}
			}
		}
		m.filesTitle = i18n.T("Files %s %s", shortHash(msg.hash), msg.subject)
		m.filesContext = shortHash(msg.hash) + " " + msg.subject
		m.filesCommit = msg.commit // authoritative: also the follow-live j/k repaint
		m, pending := m.drainPendingFiles()
		return m, tea.Batch(pending, after)
	case shelfFilesMsg:
		if m.filesView == nil || !m.inShelfFiles() || msg.id != m.filesShelfID {
			return m, nil // view closed, or a stale result for another entry
		}
		if msg.err != nil {
			m.statusMsg = i18n.T("shelf files: %s", msg.err.Error())
			if len(m.filesView.lines) == 1 && isLoadingPlaceholder(m.filesView.lines[0].text) {
				m.filesView.lines = []contentLine{{text: i18n.T("(load failed)")}}
			}
			return m, nil
		}
		m.filesShelfNotes = msg.notes
		m.filesView.lines = withShelfNoteLines(msg.notes, commitFileLines(msg.files))
		m.filesView.sel = 0
		return m, nil
	case treeFilesMsg:
		m.filesReadInflight = false
		if m.filesView == nil || !m.inFullTree() || msg.hash != m.filesHash {
			return m, nil // view closed, switched back to changed files, or stale
		}
		if msg.err != nil { // a failed re-read of a given-up tree stays treeSlept: the next return asks again
			m.statusMsg = i18n.T("files: %s", msg.err.Error())
			if len(m.filesView.lines) == 1 && isLoadingPlaceholder(m.filesView.lines[0].text) {
				m.filesView.lines = []contentLine{{text: i18n.T("(load failed)")}}
			}
			return m, nil
		}
		keep := m.treeKeepPath
		m.treeSlept, m.treeKeepPath = false, "" // the tree a sleep gave up is back
		m.filesView.lines = msg.lines           // pre-built off-thread
		m.filesView.sel = 0
		if keep != "" { // back from sleep: the path the cursor was on, if the tree still has it
			for i, l := range m.filesView.visible() {
				if l.path == keep {
					m.filesView.sel = i
					break
				}
			}
		}
		m.filesTitle = i18n.T("Files %s (all files) %s", shortHash(msg.hash), msg.subject)
		m.filesContext = i18n.T("%s (all files) %s", shortHash(msg.hash), msg.subject)
		m.filesCommit = msg.commit
		return m, nil
	case anchorStatMsg:
		return m.anchorStatted(msg)
	case contentLandedMsg:
		tm, fill := m.Update(msg.load)
		m = tm.(Model)
		if msg.load.err != nil {
			return m, tea.Batch(fill, m.answerSteer(msg.cmd, steerFail(msg.cmd, "reading "+msg.path+": "+msg.load.err.Error())))
		}
		m, reply := m.navigateLanded(msg.cmd, landedDetail(msg.lead, msg.line, msg.load.lines, msg.evicted))
		return m, tea.Batch(fill, reply)
	case wtPreviewMsg:
		return m.wtPreviewSettled(msg)
	case openFilesStatMsg:
		return m.applyDocStats(msg)
	case docWatchReadyMsg:
		return m.docWatchReady(msg)
	case docWatchEventMsg:
		return m.docWatchEvent(msg)
	case docWatchClosedMsg:
		return m, nil // the watcher was closed: its listen loop ends here
	case stackPaneMsg:
		return m.stackPaneLanded(msg)
	case reviewNotesMsg:
		return m.reviewNotesLanded(msg), nil
	case reviewDiffMsg:
		return m.diffLanded(msg)
	case docDiffTokMsg:
		if d := m.openFiles.findTag(msg.tag); d != nil && msg.seq == d.diffSeq && msg.err == nil {
			d.diffTokCancel = nil
			d.applyDiffTokens(msg.out)
		}
		return m, nil
	case splitStackNotesMsg:
		return m.stackNotesLanded(msg), nil
	case fileContentMsg:
		if d, rows, inner, ok := m.liveDoc(msg.tag); ok {
			if d.ov != nil {
				w := m.overviewWidth(inner)
				if m.splitShowing(d) != nil { // a split pane is its own reading column
					w = inner
				}
				d.layOut(rows, w)
				return m, nil
			}
			m.alignDocNotes(d, msg)
			if n := d.fill(msg, rows, inner); n != "" {
				m.statusMsg = n
			}
			m = m.stepContent(d)
			if d.from != nil && d.from.ov != nil && m.splitShowing(d) != nil {
				// An overview's anchor steered to a file: one the commit does
				// not have, or a working file deleted, is named and its anchors
				// marked gone (openAnchor's rule); one that is there clears a
				// mark an earlier check left (the file appeared). A reload
				// (the disk or the notes changed) names it only when the mark
				// flips: a store change reloads a deleted file every time.
				gone := msg.disk.missing || readGone(msg.err, d.src.kind == srcWorktree)
				if changed := m.markFileAnchors(d.from, d.path, gone); gone && (!msg.reload || changed) {
					m.statusMsg = i18n.T("no file %s", d.path)
				}
			}
			return m, tea.Batch(m.reviewNotesCmd(d), m.diffOnLoad(d), m.docTokCmd(d, msg.later))
		}
		return m, nil // no frame shows that document any more: a stale load
	case docTokMsg:
		if d, _, _, ok := m.liveDoc(msg.tag); ok {
			d.applyTokens(msg)
		}
		return m, nil
	case commitMessageMsg:
		cp := layerOf[*contentPopup](m)
		// Tag-gate by short hash: only fill the popup this load was started for.
		if cp == nil || cp.title != commitMessageTitle(msg.short) {
			return m, nil // layer closed, or a stale load from a different commit
		}
		cp.lines = msg.lines
		cp.sel = 0
		return m, nil
	case gotoCommitResolvedMsg:
		p := layerOf[*gotoCommitPopup](m)
		// Tag-gate by the submitted text: only act if this popup is still on top
		// and its input is unchanged (a since-edited field discards a stale resolve).
		if p == nil || p != m.topLayer() || strings.TrimSpace(p.input.Value()) != msg.rev {
			if p != nil {
				p.resolving = false // the dropped resolve is no longer in flight
			}
			return m, nil
		}
		return m.resolvedGotoCommit(p, msg)
	case gotoLinkResolvedMsg:
		p := layerOf[*gotoCommitPopup](m)
		// Same tag-gate as gotoCommitResolvedMsg (the submitted text) PLUS the
		// service: msg.same was judged against the repo the session was in at
		// dispatch, and a repo switch since (reRoot replaces m.svc) would let
		// a resolve for the OLD repo land a navigate in the new one.
		if p == nil || p != m.topLayer() || strings.TrimSpace(p.input.Value()) != msg.text || msg.svc != m.svc {
			if p != nil {
				p.resolving = false
			}
			return m, nil
		}
		return m.resolvedGotoLink(p, msg)
	case repoResolvedMsg:
		p := layerOf[*repoPathPopup](m)
		// Tag-gate by the submitted text: only act if this popup is still on top
		// and its input is unchanged (a since-edited field discards a stale result).
		if p == nil || p != m.topLayer() || strings.TrimSpace(p.input.Value()) != msg.path {
			return m, nil
		}
		return m.resolvedRepoPath(p, msg)
	case compareFilesMsg:
		if m.filesView == nil || !m.inCompareMode() || msg.tag != m.compareTag {
			return m, nil // stale or closed
		}
		if msg.err != nil {
			m.statusMsg = i18n.T("compare: %s", msg.err.Error())
			// A failed compare must be retryable: clear the tag so re-opening the
			// SAME pair isn't swallowed by the openCompareFiles same-tag guard.
			m.compareTag = ""
			if len(m.filesView.lines) == 1 && isLoadingPlaceholder(m.filesView.lines[0].text) {
				m.filesView.lines = []contentLine{{text: i18n.T("(load failed)")}}
			}
			if po := m.previewOpen; po != nil && m.pendingPreviewFor(po.source, po.target) {
				return m.failPending("the preview's file list failed to load: " + msg.err.Error())
			}
			if ps := m.pendingSteer; ps != nil && ps.stage == steerStageCompare && ps.tag == msg.tag {
				return m.failPending("the compare's file list failed to load: " + msg.err.Error())
			}
			return m, nil
		}
		if m.comparePair != nil {
			m.comparePair.files = msg.files
			m.filesView.lines = commitFileLines(filterCompareFiles(msg.files, m.comparePair.pathSet()))
		} else {
			m.filesView.lines = commitFileLines(msg.files)
		}
		m.filesView.sel = 0
		if st := m.filesReview; st != nil {
			m.filesView.lines = reviewTreeLines(st, m.filesView.lines)
			m.filesView.sel = reviewSummaryRow(m.filesView.lines)
		}
		if ovs := m.previewOverviews(); m.filesReview == nil && m.filesPreviewSet != nil && (len(m.filesPreviewReviews) > 0 || len(ovs) > 0) {
			m.filesView.lines = layPreviewBlocks(m.filesPreviewReviews, ovs, m.filesView.lines)
			m = m.landPreviewCursor(contentLine{})
		}
		// A re-armed merge preview keeps the file the cursor was on when its
		// tips moved (the path survives in the fresh list unless the commit
		// dropped it); one-shot, so a later manual reload starts at the top.
		if po := m.previewOpen; po != nil && po.keepPath != "" {
			for i, l := range m.filesView.lines {
				if l.path == po.keepPath {
					m.filesView.sel = i
					break
				}
			}
			po.keepPath = ""
		}
		if m.pendingSteer == nil {
			if tm, cmd, ok := m.relandPR(); ok {
				return tm, cmd
			} else if mm, isModel := tm.(Model); isModel {
				m = mm // the reland was consumed even when no diff reopened
			}
		}
		// A parked pair navigate waits on exactly this list; a parked preview
		// navigate waits on the same message but a DIFFERENT stage — each
		// drain checks its own stage and is a no-op for the other's pending.
		if ps := m.pendingSteer; ps != nil && ps.stage == steerStageCompare {
			return m.drainPendingCompare()
		}
		return m.drainPendingPreview()
	case linkCompareLoadedMsg:
		return m.loadedLinkCompare(msg)
	case compareSavedMsg:
		return m.savedCompare(msg)
	case symmetricSavedMsg:
		return m.symmetricSaved(msg)
	case baseSuggestedMsg:
		if p, ok := m.topLayer().(*linkComparePopup); ok {
			p.suggested(msg)
		}
		return m, nil
	case linkDescribedMsg:
		if p, ok := m.topLayer().(*linkComparePopup); ok {
			p.described(msg)
		}
		return m, nil
	case previewOpenMsg:
		return m.handlePreviewOpenMsg(msg)
	case prSearchMsg:
		return m.handlePRSearchMsg(msg)
	case previewMutatedMsg:
		return m.handlePreviewMutatedMsg(msg)
	case scopeOpenMsg:
		return m.handleScopeOpenMsg(msg)
	case pairOpenMsg:
		return m.handlePairOpenMsg(msg)
	case pairNotesMsg:
		return m.handlePairNotesMsg(msg)
	case pairOpsMsg:
		// Only the LATEST probe may open the popup: a re-pair while an older
		// probe was in flight replaced pairProbe, so the older msg no longer
		// matches and is dropped (no double popup, no wrong selected).
		if m.pairProbe == nil || m.pairProbe.marked != msg.marked || m.pairProbe.selected != msg.selected {
			return m, nil
		}
		m.pairProbe = nil
		// The world may have moved while the probe ran: an op started, a
		// layer opened, the mark died or was re-marked — in all of those the
		// popup would land somewhere the synchronous version never could.
		if m.running || m.topLayer() != nil {
			return m, nil
		}
		if !m.branchMarked(msg.marked) || !m.branchMarked(msg.selected) {
			return m, nil
		}
		ops := branchPairOps()
		if msg.ff.OK {
			// After merge + rebase (the other tip-movers), before the editors.
			ops = append(ops[:2], append([]pairOp{ffPairOp(msg.ff.Behind, msg.ff.Ahead)}, ops[2:]...)...)
		}
		w, _ := m.overlayDims()
		m = m.pushLayer(newPairOpPopup(w, msg.marked, msg.selected, ops))
		return m, nil
	case compareOriginsMsg:
		if m.filesView == nil || !m.inCompareMode() || m.comparePair == nil || msg.tag != m.compareTag {
			return m, nil // stale or closed
		}
		m.comparePair.origins = msg.origins
		m.comparePair.originsErr = msg.err
		m.comparePair.originsLoaded = msg.err == nil
		return m, nil
	case commitsPagedMsg:
		if m.feed != nil && msg.gen == m.feed.Gen() {
			st := m.feed.Snapshot()
			m.commits = st.Commits
			m.commitsExhausted = st.Exhausted
			m.commitsLoading = false // this page's load (the latest) finished
			// The graph rebuild is now incremental (O(new commits)), so it runs
			// inline without blocking the loop — no held-key backlog builds up.
			m = m.rebuildCommitGraph()
			if m.eager.active {
				return m.eagerAdvance()
			}
		}
		return m, nil
	case scopeBoundariesMsg:
		if msg.sig != m.feedScopeSig() || len(m.commitScopeBranches) == 0 {
			return m, nil // the scope changed while the merge-base query ran
		}
		m.segBoundaryHashes = msg.hashes
		m.segLayer = nil // re-walk with the fork points in the predicate
		m = m.rebuildSegments(0)
		return m, nil

	case commitsReloadedMsg:
		if m.feed == nil || msg.gen != m.feed.Gen() {
			return m, nil // superseded by a newer reload (gen-stamped at load time)
		}
		m.commits = msg.state.Commits
		m.commitsExhausted = msg.state.Exhausted
		m.commitsLoading = false // the latest scope reload finished
		m = m.graphLayerReset().rebuildCommitGraph()
		if m.sel[panelCommits] >= len(m.commits) {
			m.sel[panelCommits] = 0
		}
		if m.eager.active {
			// Abort the in-flight scan but keep the query: a repeat ctrl+f after
			// e.g. a background feed refresh should still dig deeper for it.
			m.eager = eagerSearch{query: m.eager.query}
		}
		// The scoped walk just landed: query its merge-base fork points now (the
		// territory boundaries decorations can't supply once a base branch moved
		// past the fork). After the reload rather than alongside it, so a
		// superseded reload never fires a query for a scope that lost.
		bcmd := m.loadScopeBoundariesCmd()
		if tip := m.pendingGotoTip; tip != "" {
			m.pendingGotoTip = ""
			nm, cmd := m.gotoCommitByHash(tip)
			return nm, tea.Batch(cmd, bcmd)
		}
		return m, bcmd
	case historyChunkMsg:
		return m.onHistoryChunk(msg)
	case historyDiffMsg:
		if h := msg.hist; h != nil && h.diffTag == msg.tag && m.historyLive(h) { // wherever the history waits — but not a pane no window holds
			h.diff = msg.view
			return m, m.diffTokCmd(msg.view, msg.tag, h)
		}
		return m, nil
	case diffTokMsg:
		// Colours of a view loaded plain: only for the view still showing
		// those bytes (tag + sums); a failed or cancelled lex leaves it plain.
		if msg.err != nil {
			return m, nil
		}
		if h := msg.hist; h != nil {
			if h.diffTag == msg.tag {
				h.diff.applyTokens(msg.out, m.historyBodyRows())
			}
			return m, nil
		}
		if dv := m.diffLayer(); dv != nil && msg.tag == m.diffTag {
			dv.applyTokens(msg.out, m.diffBodyRows())
		}
		return m, nil
	case blameMsg:
		if b := layerOf[*blameView](m); b != nil && b.tag == msg.tag {
			b.loading = false
			b.err = msg.err
			b.lines = msg.lines
			b.tok = msg.tok
			b.blocks = groupBlame(msg.lines)
			b.san = nil // the search's display-text cache belongs to the old lines
			b.sel = 0
			b.lsel.clear() // …and so does everything the selection's indexes meant
			b.cs.leave()
			b.charEnded()
			// A search started while blame was still loading computed its hits
			// against the empty/placeholder lines; once the real content lands
			// those hits are stale. Re-run it over the loaded lines and re-snap
			// the cursor onto the current hit (mirrors fileContentMsg above).
			if b.search.active() {
				b.search.refindFrom(b.searchLines(), b.searchPos())
				if b.search.cur >= 0 {
					b.goToHit(m, b.search.cur)
				}
			}
			return m, m.blameTokCmd(b, msg.later)
		}
		return m, nil
	case blameTokMsg:
		// Late colours: only for the blame still showing those very lines.
		if b := layerOf[*blameView](m); b != nil && b.tag == msg.tag && msg.err == nil && msg.sum != "" && msg.sum == b.tokSum {
			b.tok = msg.tok
			b.tokCancel, b.tokSum = nil, ""
			b.san = nil // its display cache carries the colour masks
		}
		return m, nil
	case entryGoneMsg:
		return m.entryGone(msg)
	case stickyExpiredMsg:
		return m.expireSticky(msg), nil
	case entryCompareMsg:
		if msg.gen != m.entryCompareGen {
			return m, nil
		}
		if msg.err != nil {
			// A bookmark is a pointer: its commit gone is not a compare
			// failure but "this entry is dead", said the sticky way.
			if text, ok := entryGoneText(msg.err); ok {
				return m.stickyNotice(text)
			}
			m.statusMsg = i18n.T("compare: %s", msg.err.Error())
			return m, nil
		}
		// The files view is not a layer; the switcher must not draw over it —
		// but it comes back when the compare closes (handOffToFilesView).
		return m.handOffToFilesView(func(m Model) (Model, tea.Cmd) {
			return m.openCompareFiles(msg.left, msg.right)
		})
	case shelfNotesMsg:
		return m.openShelfNotes(msg), nil
	case commitNotesMsg:
		return m.openCommitNotes(msg), nil
	case shelfLoadedMsg:
		// A disabled shelf (no state dir) reports its reason but is not fatal.
		if msg.err != nil {
			m.statusMsg = i18n.T("shelf: %s", msg.err.Error())
			if !msg.hintBucket {
				// A hint's own bucket-scoped load (fix F1) must never blank
				// the general cache: msg.entries there was never the
				// default bucket's list to begin with.
				m.shelfEntries = nil
				m.pendingCompare = nil
			}
			// Only the hint's OWN load may fail it — see the bookmark twin.
			if ph := m.pendingHint; ph != nil && msg.gen == ph.tag {
				m.pendingHint = nil
				if ph.mustAnswer {
					return m, m.answerSteer(ph.cmd, steerFail(ph.cmd, "loading the shelf: "+msg.err.Error()))
				}
			}
			return m, nil
		}
		if !msg.hintBucket && !msg.sharedDone {
			m.shelfEntries = msg.entries
		}
		if msg.open {
			// The hint reveal (Task 6, steer_nav.go's navigateLanded /
			// steerNavigateHintOnly) takes priority over the ordinary open:
			// it is staged by a navigate that just landed (or IS landing),
			// never by a plain `G` keypress alongside a pendingCompare.
			// gen must match tag (fix F3): a `G` press already in flight
			// when the hint landed answers with gen 0, which never matches
			// a real pendingHint.tag (m.hintGen is pre-incremented so it is
			// never 0), so that unrelated load takes the ordinary branch
			// below instead of being mistaken for this reveal's own.
			if ph := m.pendingHint; ph != nil && ph.cmd.HintKind == "shelf" && msg.gen == ph.tag {
				m.pendingHint = nil
				m.pendingCompare = nil // fix F3: a stale compare intent must not hijack the next plain `G`
				idx := shelfIndexByID(msg.entries, ph.cmd.HintID)
				if idx < 0 {
					// Absent (spec §3.3 rule 3: the hint degrades, it never
					// fails) — do not push the popup at all. mustAnswer gets
					// its OWN wording (fix F2): for the hint-only shape
					// nothing landed at all, so "it still landed" would
					// contradict the steerFail the agent receives on this
					// same command.
					if ph.mustAnswer {
						m.statusMsg = i18n.T("that link's shelf entry could not be found")
						return m, m.answerSteer(ph.cmd, steerFail(ph.cmd, "shelf "+ph.cmd.HintID+" is gone"))
					}
					m.statusMsg = i18n.T("that link's shelf entry is gone; it still landed")
					return m, nil
				}
				p := newShelfPopup(msg.entries)
				p.sel = idx
				var reply tea.Cmd
				if ph.mustAnswer {
					reply = m.answerSteer(ph.cmd, steerOK(ph.cmd, "revealed shelf "+ph.cmd.HintID))
				}
				if existing := m.shelfSwitcher(); existing != nil {
					*existing = *p
				} else {
					m = m.pushLayer(p)
				}
				return m, reply
			}
			if msg.hintBucket {
				// Defensive (should not happen: this load's gen is minted
				// fresh right before firing it): a bucket-scoped list is
				// never the right thing to show as an ordinary switcher
				// open, so never fall through to that branch below.
				return m, nil
			}
			p := newShelfPopup(msg.entries)
			if pc := m.pendingCompare; pc != nil && pc.target == compareShelf {
				if pc.entry != nil {
					p.compareEntry = pc.entry
				} else {
					p.compareRef = &pc.ref
				}
				p.compareLabel, p.compareLink = pc.label, pc.link
				m.pendingCompare = nil
			}
			if existing := m.shelfSwitcher(); existing != nil {
				*existing = *p // reopen after a remove: refresh the live switcher in place
			} else {
				m = m.pushLayer(p)
			}
		}
		return m, nil
	case shelfAddedMsg:
		if msg.err != nil {
			m.statusMsg = i18n.T("shelf add: %s", msg.err.Error())
		} else {
			m.statusMsg = i18n.T("shelved %s → %s", msg.entry.Origin.Path, msg.entry.ID)
			if msg.unmark != "" {
				delete(m.fileMarks, msg.unmark) // the shelved mark is consumed (user ruling)
			}
		}
		return m, nil
	case shelfSetAddedMsg:
		if msg.err != nil {
			m.statusMsg = i18n.T("shelf add: %s", msg.err.Error())
		} else {
			m.statusMsg = i18n.T("shelved %d files as one set → %s", len(msg.paths), msg.entry.ID)
			// The shelved marks are consumed, like stashed ones (user ruling);
			// a mark on a file that was not part of the set stays.
			for _, p := range msg.paths {
				delete(m.fileMarks, p)
			}
		}
		return m, nil
	case tempExportResolvedMsg:
		if msg.err != nil {
			m.statusMsg = i18n.T("temp export: %s", msg.err.Error())
			return m, nil
		}
		p := &tempExportPopup{files: msg.files}
		p.dest = newTextField(msg.dir)
		return m.pushLayer(p), nil
	case patchResolvedMsg:
		if msg.title != "" { // an overview export's answer
			m.overviewExporting = false
			m.statusMsg = ""
		}
		if msg.err != nil {
			if msg.title != "" {
				m.statusMsg = i18n.T("export: %s", msg.err.Error())
			} else {
				m.statusMsg = i18n.T("export patch: %s", msg.err.Error())
			}
			return m, nil
		}
		p := &exportPatchPopup{data: msg.data, title: msg.title}
		p.dest = newTextField(msg.defaultPath)
		return m.pushLayer(p), nil
	case applyPatchDirMsg:
		p := &applyPatchPopup{}
		prefill := ""
		if msg.err == nil && msg.dir != "" {
			prefill = msg.dir + string(os.PathSeparator)
		}
		p.path = newTextField(prefill)
		return m.pushLayer(p), nil
	case bookmarkAddedMsg:
		if msg.err != nil {
			m.statusMsg = i18n.T("bookmark: %s", msg.err.Error())
		} else {
			m.statusMsg = i18n.T("bookmarked %s → %s", msg.bm.Path, msg.bm.ID)
		}
		return m, nil
	case versionHintLoadedMsg:
		return m.versionHintLoaded(msg)
	case bookmarksLoadedMsg:
		if msg.err != nil {
			m.statusMsg = i18n.T("bookmarks: %s", msg.err.Error())
			m.pendingCompare = nil // don't let stale compare state hijack the next plain `g`
			// Only the hint's OWN load may fail it: a stray load erroring is
			// not this hint's failure, and consuming the pending here would
			// abandon a reveal whose own load is still in flight and may
			// well succeed. Same gen==tag rule as the success path below.
			if ph := m.pendingHint; ph != nil && msg.gen == ph.tag {
				m.pendingHint = nil
				if ph.mustAnswer {
					return m, m.answerSteer(ph.cmd, steerFail(ph.cmd, "loading bookmarks: "+msg.err.Error()))
				}
			}
			return m, nil
		}
		// The hint reveal (Task 6) takes priority over the ordinary open: it
		// is staged by a navigate that just landed (or IS landing), never by
		// a plain `g` keypress alongside a pendingCompare. gen must match
		// tag (fix F3) — see the shelf twin's comment for why.
		if ph := m.pendingHint; ph != nil && ph.cmd.HintKind == "bookmark" && msg.gen == ph.tag {
			m.pendingHint = nil
			m.pendingCompare = nil // fix F3: a stale compare intent must not hijack the next plain `g`
			idx := bookmarkIndexByID(msg.items, ph.cmd.HintID)
			if idx < 0 {
				// Absent (spec §3.3 rule 3: the hint degrades, it never
				// fails) — do not push the popup at all. mustAnswer gets its
				// OWN wording (fix F2) — see the shelf twin's comment.
				if ph.mustAnswer {
					m.statusMsg = i18n.T("that link's bookmark could not be found")
					return m, m.answerSteer(ph.cmd, steerFail(ph.cmd, "bookmark "+ph.cmd.HintID+" is gone"))
				}
				m.statusMsg = i18n.T("that link's bookmark is gone; it still landed")
				return m, nil
			}
			p := newBookmarkPopup(msg.items)
			p.sel = idx
			var reply tea.Cmd
			if ph.mustAnswer {
				reply = m.answerSteer(ph.cmd, steerOK(ph.cmd, "revealed bookmark "+ph.cmd.HintID))
			}
			if existing := m.bookmarkSwitcher(); existing != nil {
				*existing = *p
				return m, reply
			}
			return m.pushLayer(p), reply
		}
		if msg.gen != 0 {
			// A hint's OWN load (gen is nonzero only for those) that no
			// longer matches a pendingHint: the hint was already consumed by
			// a NEWER load, or the pending was dropped. Falling through would
			// take the ordinary-open branch below and `*existing = *p` would
			// reset sel to 0 — silently un-revealing a row the user was just
			// shown. The shelf arm gets this from its own msg.hintBucket
			// backstop; this is that backstop's bookmark twin (the scoped
			// re-review found it missing on exactly this arm — near-duplicate
			// handlers, a guard in one and not the other).
			return m, nil
		}
		p := newBookmarkPopup(msg.items)
		if pc := m.pendingCompare; pc != nil && pc.target == compareBookmark {
			if pc.entry != nil {
				p.compareEntry = pc.entry
			} else {
				p.compareRef = &pc.ref
			}
			p.compareLabel, p.compareLink = pc.label, pc.link
			m.pendingCompare = nil
		}
		if existing := m.bookmarkSwitcher(); existing != nil {
			*existing = *p // reopen after a remove: refresh the live switcher in place
			return m, nil
		}
		return m.pushLayer(p), nil
	case prefixesLoadedMsg:
		if msg.err != nil {
			m.statusMsg = i18n.T("prefixes: %s", msg.err.Error())
			return m, nil
		}
		return m.pushLayer(newPrefixPicker(msg)), nil
	case searchHistLoadedMsg:
		if msg.rings != nil {
			m.searchHist = msg.rings
		}
		return m, nil
	case lsFilesMsg:
		if m.inWorktreeFiles() && m.wtFiles.loading && msg.gen == m.wtFiles.gen {
			return m.wtLoaded(msg)
		}
		return m, nil // the window closed before the list arrived
	case allNotesMsg:
		return m.onAllNotes(msg)
	case allNotesScopeMsg:
		return m.onAllNotesScope(msg)
	case storedDeletedMsg:
		return m.onStoredDeleted(msg)
	case rowNotesClearedMsg:
		return m.onRowNotesCleared(msg)
	case reviewHintMsg:
		return m.onReviewHint(msg)
	case overviewHintMsg:
		return m.onOverviewHint(msg)
	case threadResolvedMsg:
		return m.onThreadResolved(msg)
	case noteMarkedMsg:
		return m.onNoteMarked(msg)
	case reviewMetaCountsMsg:
		return m.onReviewMetaCounts(msg)
	case remoteHeadNamesMsg:
		p := layerOf[*remoteHeadsPopup](m)
		if p == nil || msg.gen != m.remoteHeadsGen {
			return m, nil // closed, or reopened, before the read returned
		}
		if msg.err != nil {
			m.statusMsg = i18n.T("browse remote branches: %s", msg.err.Error())
			m = m.popLayer()
			return m, nil
		}
		if len(msg.names) == 0 {
			m.statusMsg = i18n.T("browse remote branches: no remotes configured")
			m = m.popLayer()
			return m, nil
		}
		if len(msg.names) == 1 {
			p.remote = msg.names[0]
			return m, m.loadRemoteHeadsCmd(p.remote)
		}
		p.remotes = msg.names
		p.loading = false
		p.refilter()
		return m, nil
	case remoteHeadsMsg:
		p := layerOf[*remoteHeadsPopup](m)
		if p == nil || msg.gen != m.remoteHeadsGen || msg.remote != p.remote {
			return m, nil
		}
		if msg.err != nil {
			m.statusMsg = i18n.T("browse remote branches: %s", msg.err.Error())
			m = m.popLayer()
			return m, nil
		}
		p.heads = msg.heads
		p.loading = false
		p.refilter()
		return m, nil
	case repoFSMsg:
		if p := layerOf[*repoPopup](m); p != nil {
			// The common dirs can regroup the list: keep the cursor's row.
			p.keepSel(func() { p.foreign, p.common = msg.foreign, msg.common })
		}
		return m, nil // popup closed before the probe returned: drop it
	case filePathLsMsg:
		p := layerOf[*filePathPopup](m)
		if p == nil {
			return m, nil // user closed before the load returned
		}
		p.loading = false
		if msg.err != nil {
			p.loadErr = msg.err
			return m, nil
		}
		p.all = msg.paths
		p.set = make(map[string]struct{}, len(msg.paths))
		for _, s := range msg.paths {
			p.set[s] = struct{}{}
		}
		if p.suggesting { // enter landed before the load; fill the list now
			rel := repoRelPath(m.currentWorktree, p.input.Value())
			if _, ok := p.set[rel]; ok {
				// The typed path is now known exact — open it directly rather
				// than making the user press enter again from the list.
				return p.open(m, rel)
			}
			p.rerank(rel)
		}
		return m, nil
	case configReadyMsg:
		m.cfg = m.workspaceCfg(msg.cfg)
		m = m.applyPoliciesToSlots() // the loader applied them to the live service; the sleeping slots too
		m = m.applyBranchFilterConfig()
		// Both directions: off drops the presence, on claims an inbox that
		// snapshotTargetMsg resolved before this config arrived.
		var steerCmd tea.Cmd
		m, steerCmd = m.reconcileSteer()
		m = m.applyForgeConfig()
		var tasksCmd tea.Cmd
		m, tasksCmd = m.applyTasksConfig()
		steerCmd = tea.Batch(steerCmd, tasksCmd)
		if m.ws == nil {
			m.repoConfigPath = msg.repoTOML // inside a workspace the target is the settings repository's (applyWorkspaceConfig)
		}
		// Apply the persisted Commits render mode ([ui] show_graph): "off" starts
		// in the flat list, exactly like the . menu's "Show as list".
		m.commitListMode = !m.showGraphConfigured()
		// Apply [ui] language ([ui] show_graph precedent: both config-arrival
		// paths, so a repo switch re-applies a repo override).
		m = m.applyLanguage()
		var themeCmd tea.Cmd
		m, themeCmd = m.applyTheme()
		// Seed the header's repo path now, on the startup path (which fans out via
		// the per-source registry and never sets currentWorktree the way the legacy
		// loadCmd's Snapshot did). Without this the top-right path stays blank until
		// the first repo switch (R). msg.top is exactly Snapshot.CurrentWorktree.
		if msg.top != "" {
			m.currentWorktree = msg.top
			publishedWT.Store(msg.top)
			publishedView.Store(msg.top)
			m = m.seedHome(msg.top) // the slots' home (worktree_view.go) — this path never sees dataLoadedMsg
		}
		m.linkRepoName = msg.repoName
		// Seed refreshLastRun so the first heartbeat tick is one interval out
		// rather than firing every enabled source immediately (enable-time burst).
		now := time.Now()
		for _, it := range scheduledItems {
			m.refreshLastRun[it] = now
		}
		var cmd tea.Cmd
		// startup=true → these reads do not feed measurements; hardFeed because
		// nothing is loaded yet (a reconcile would degrade to the same walk).
		m, cmd = m.reloadAllCmd(reloadOpts{manual: true, startup: true, hardFeed: true})
		m.watchGen++
		var forgeCmd tea.Cmd
		m, forgeCmd = m.kickForgeProbe()
		return m, tea.Batch(themeCmd, cmd, m.startWatchCmd(m.watchGen), steerCmd, forgeCmd)
	case dataLoadedMsg:
		if msg.gen != m.loadGen {
			return m, nil // superseded by a newer load
		}
		m.loading = false
		m.ready = true
		m.commitsLoading = false // the full load (which includes the feed) is done
		// A failed load replaces the whole screen with a bare error line (see
		// View), which is the right answer at startup — there is no interface
		// yet — but a trap once one is up: a repo switch into an unreadable
		// repo would leave no panels, no status bar and no key to press. Once
		// a load has succeeded, report the failure like any other and keep the
		// interface, so [E] can show git's full text.
		if msg.err != nil && m.loadedOK {
			m.statusMsg = i18n.T("error: %s", msg.err.Error())
			return m, nil
		}
		m.err = msg.err
		if msg.err == nil {
			m.loadedOK = true
			m = m.withStatus(msg.status)
			m.conflict = msg.conflict
			m.branches = msg.branches
			m = m.pruneBranchMarks()
			m.bfMemo.invalidate() // branch-filter verdicts key on the list; a fresh list re-evaluates
			m.identWValid = false // tracked upstreams feed the ident width; rescan below
			// Float remote branches that have a local counterpart to the top of
			// the Remotes tab. Sort the slice itself (not just the rows) so the
			// positional consumers — remoteRows, remoteBranchList, selectedRemote
			// — all stay consistent.
			m.remoteBranches = sortRemoteBranchesLocalFirst(msg.remoteBranches, msg.branches)
			m.bfMemo.invalidate()
			m.commits = msg.commits
			m.commitsExhausted = msg.commitsExhausted
			m = m.graphLayerReset().rebuildCommitGraph()
			if msg.commitErr != nil {
				m.statusMsg = i18n.T("commits: %s", msg.commitErr.Error())
			}
			m.worktrees = msg.worktrees
			m = m.refreshHomeRepoMain() // the repository slot's identity: the list's main entry
			m.bfMemo.invalidate()       // worktree checkouts are exemptions and never move the branch slice
			m.tags = msg.tags
			m.reflog = msg.reflog
			m.currentWorktree = msg.currentWorktree
			m.worktreeMarks = msg.worktreeMarks
			m = m.seedHome(msg.currentWorktree).saveView()
			publishedWT.Store(m.homeWorktree()) // gg's OWN worktree, whichever slot this load was for
			var pruneCmd tea.Cmd
			m, pruneCmd = m.pruneViews()
			// The worktree's open files may have missed store changes while
			// another worktree was current (a dismiss in the browser).
			var docsCmd tea.Cmd
			m, docsCmd = m.syncAgentDocs()
			m.linkRepoName = msg.repoName
			m.cfg = m.workspaceCfg(msg.cfg)
			m = m.applyBranchFilterConfig()
			// Both directions (see reconcileSteer): this is the repo-switch path,
			// where snapshotTargetMsg resolved the new inbox before this config
			// landed — an unclaimed dir must be claimed here or the new repo's
			// leftovers replay and the session runs watcher-less.
			var steerCmd tea.Cmd
			m, steerCmd = m.reconcileSteer()
			m = m.applyForgeConfig()
			var tasksCmd tea.Cmd
			m, tasksCmd = m.applyTasksConfig()
			var consoleCmd tea.Cmd
			m, consoleCmd = m.settleConsoleAfterSwitch() // m.worktrees now lists THIS repo's worktrees
			steerCmd = tea.Batch(steerCmd, tasksCmd, consoleCmd, pruneCmd)
			// Rebind the per-repo Settings write target on the legacy load path —
			// configReadyMsg only covers app startup. Without this, every Settings
			// write after a repo switch ("Show graph", "Commit sort", refresh
			// rates, the hook editor) landed in the PREVIOUS repo's .gg.toml.
			if m.ws == nil {
				m.repoConfigPath = msg.repoTOML // inside a workspace the target is the settings repository's (applyWorkspaceConfig)
			}
			// Apply the persisted Commits render mode ([ui] show_graph) on the
			// legacy load path too (reRoot / repo switch).
			m.commitListMode = !m.showGraphConfigured()
			m = m.applyLanguage()
			var themeCmd tea.Cmd
			m, themeCmd = m.applyTheme()
			m.gitCommonDir = msg.gitCommonDir
			m.headTimes = msg.headTimes
			// reRoot/repo switch: drop the scan AND the retained ctrl+f query —
			// it belongs to the previous repo's history.
			m.eager = eagerSearch{}
			// Clamp selections so a row removed since the last load (e.g. a
			// deleted worktree) can't leave an index pointing past the end.
			for p := panel(0); p < panelCount; p++ {
				if n := m.panelLen(p); m.sel[p] >= n {
					if n > 0 {
						m.sel[p] = n - 1
					} else {
						m.sel[p] = 0
					}
				}
			}
			// A full snapshot just landed, so the model now describes THIS repo:
			// chain the previews read from here, NOT from reRoot. Dispatched
			// from reRoot it would win the race against the snapshot (a
			// state-dir read plus a couple of rev-parse calls beat a full
			// Snapshot), and a dataAvailableMsg arrival unconditionally sets
			// m.ready = true and recomputes m.loading — that would drop
			// reRoot's blank-screen gate and reopen the !m.loading action
			// guards while the OLD repo's branches/status were still in the
			// model. Chaining here gives every loadCmd user (reRoot, repo
			// switch, post-op reload) the same deterministic ordering. The
			// startup double-read (bootstrap's all-source fan-out plus this
			// chain) is cheap — the domain caches summaries by tip hash — and
			// the gen bump drops whichever read is older.
			// chainPreviewsRead, not a plain reloadSourcesCmd: this read supersedes
			// any previews read still in flight, and superseding a MANUAL one with
			// a silent read strands srcLoading[previews] forever (see its doc). At
			// startup that race is the norm — bootstrap's manual all-source fan-out
			// runs against this very snapshot.
			legacyLoading := m.loading // this arm owns the legacy flag; a silent chain must not flip it
			var previewsCmd tea.Cmd
			m, previewsCmd = m.chainPreviewsRead()
			if m.rerootNotes {
				// The first snapshot after a repo switch: read the new repo's
				// note counts here, for the same ordering reason as previews.
				// Only after a switch — startup's fan-out already reads them,
				// and an op that changes notes reloads srcNotes itself.
				m.rerootNotes = false
				var notesCmd tea.Cmd
				m, notesCmd = m.reloadSourcesCmd([]sourceKey{srcNotes}, reloadOpts{manual: m.srcLoading[srcNotes]})
				previewsCmd = tea.Batch(previewsCmd, notesCmd)
			}
			m.loading = legacyLoading // an inherited manual flag is cleared by that read's own arrival
			// An active process advances from the freshly-reloaded state (e.g.
			// the conflict process re-derives its file list after a resolve).
			if m.proc != nil {
				nm, procCmd := m.proc.refreshed(m)
				return nm, tea.Batch(themeCmd, procCmd, previewsCmd, steerCmd)
			}
			m = m.maybeResumePrompt()
			// The initial feed walk (loadCmd) ran in parallel with the snapshot,
			// so it had no upstreams. Now that tracked branches are known, reload
			// once to walk their remote tips in (so a behind/diverged remote tip
			// shows). Guard on non-empty so repos with no tracked upstreams keep
			// the single fast initial walk; guard on scope-sig so subsequent
			// dataLoadedMsg deliveries (after push/pull/resolve/etc.) that carry
			// the same upstream set don't fire a redundant re-walk of the feed.
			if len(m.feedUpstreams()) > 0 && m.feedScopeApplied != m.feedScopeSig() {
				var reload tea.Cmd
				m, reload = m.startFeedReload()
				var forgeCmd tea.Cmd
				m, forgeCmd = m.kickForgeProbe()
				return m, tea.Batch(themeCmd, reload, previewsCmd, steerCmd, forgeCmd, docsCmd)
			}
			// Conflicts are surfaced as a non-blocking notice ("press [x] to
			// resolve"); entering the resolution process is the user's choice (x),
			// so a lingering conflict never traps the interface.
			var forgeCmd tea.Cmd
			m, forgeCmd = m.kickForgeProbe()
			return m, tea.Batch(themeCmd, previewsCmd, steerCmd, forgeCmd, docsCmd)
		}
	case dataAvailableMsg:
		// Free the background lane the moment its active read's message arrives —
		// BEFORE the stale-gen check below, because a manual r bumps srcGen and
		// would otherwise make this (now-stale) bg message early-return without
		// clearing bgBusy, deadlocking the lane until restart. Gated on bgBusy
		// (the sole occupancy truth) + a non-fetch, non-manual match.
		if m.bgBusy && !m.bgActiveItem.isFetch && !m.bgActiveItem.isRemoteTags && !m.bgActiveItem.isPRs && !msg.manual && m.bgActiveItem.source == msg.source {
			m.bgBusy = false
		}
		if msg.gen != m.srcGen[msg.source] {
			return m, nil // superseded by a newer read of this source
		}
		m.ready = true // first source to land flips the blank-screen gate
		m.srcInflight[msg.source] = false
		if msg.manual {
			m.srcLoading[msg.source] = false
		}
		// m.loading is the legacy "a blocking refresh is in flight" flag still read
		// by ~10 action guards (avail.go and the !m.running && !m.loading sites in
		// model.go). Keep it alive as a derived value = any manual source still
		// loading, so those guards keep working unchanged. (Phase B: auto reads set
		// no srcLoading, so they correctly never block actions.)
		m.loading = m.anySourceLoading()
		if msg.source == srcPreviews {
			// Independent of success or failure: a --at preview link's
			// startAtReady precondition is "the read has landed", not "it
			// succeeded" — a failed read still lets steerNavigatePreview fall
			// back to a show-once open against an empty m.previews, rather than
			// waiting forever for a read that keeps failing.
			m.startAtPreviewsSeen = true
		}
		if msg.err != nil {
			var gone bool
			var goneCmd tea.Cmd
			if m, goneCmd, gone = m.abandonGoneView(); gone { // kept either way: a refused drop queues the return home
				return m, tea.Batch(goneCmd, m.readSourceCmd(context.Background(), srcWorktrees, reloadOpts{manual: true}))
			}
			if msg.source == srcStatus && m.viewLoading() {
				// The slot's first (silent) read failed and its directory is
				// still there: say so and stop the "⏳ loading…" — the next
				// swap in or an r reads again.
				m = m.markViewLoaded()
				m.statusMsg = sourceErr(msg.source, msg.err)
			}
			// Best-effort sources must not blank the UI on a transient error;
			// surface it on the status line only for manual reads. Silent
			// (auto) reads that fail (e.g. context.Canceled from op preemption)
			// must not overwrite whatever the user last saw.
			if msg.manual {
				m.statusMsg = sourceErr(msg.source, msg.err)
			}
			// A failed badge-count read must not skip the open diff's own
			// note re-resolve: a mutation just succeeded (its handler routes
			// only through this source), so the rows still need refreshing.
			if msg.source == srcNotes {
				if cmd := m.loadNotesCmd(); cmd != nil {
					return m, cmd
				}
			}
			// A steering navigate parked on THIS reload would otherwise wait out
			// its five-second TTL — long after the CLI gave up at two. Answer now.
			if ps := m.pendingSteer; msg.source == srcStatus && ps != nil && ps.stage == steerStageStatusRetry {
				return m.failPending("status could not be re-read: " + msg.err.Error())
			}
			return m, nil
		}
		// Record the measured read cost as informational stats (shown in the
		// Refresh rates editor). Success only — a failed/partial read is not a
		// representative duration. Gate on !msg.startup: the app-start fan-out
		// reads all sources in parallel (contended) so its durations are
		// unrepresentative; manual r and single-lane background reads both feed
		// the rolling ring.
		if !msg.startup {
			m = m.recordDuration(refreshItem{source: msg.source}, msg.dur)
		}
		// previewsChain rides along with whatever the arm below returns: a
		// branches/remotes read that landed new tips chains a previews read
		// (see chainPreviewsRead). nil for every other source.
		var previewsChain tea.Cmd
		switch msg.source {
		case srcStatus:
			keyFiles := m.panelSelKey(panelFiles)
			keyStaged := m.panelSelKey(panelStaged)
			p := msg.value.(statusPayload)
			m = m.withStatus(p.status).markViewLoaded()
			m.conflict = p.conflict
			m = m.restorePanelSel(panelFiles, keyFiles)
			m = m.restorePanelSel(panelStaged, keyStaged)
			// An edit changes which files a working review still matches.
			previewsChain = tea.Batch(previewsChain, m.loadWorkingReviewsCmd())
			// A reported lock may be gone by now: the notice retracts with it.
			previewsChain = tea.Batch(previewsChain, m.lockRecheckCmd())
			// A tour asked across an in-repo view switch (agent_tours_open):
			// the slot's status landed, its overviews are synced — show it.
			// (A repo switch's tour is the armed settle's, not this.)
			if m.tour != "" && !m.consoleSwitch.armed {
				tour := m.tour
				m.tour = ""
				var show tea.Cmd
				m, show = m.syncOverviews().showTour(tour)
				previewsChain = tea.Batch(previewsChain, show)
			}
			// Rebuild the commit graph so WIP pseudo-rows (◇ Working tree/Staged)
			// stay in sync with the new status, even on the proc path (e.g. after
			// a stash pop that triggers a status-only refresh mid-conflict process).
			m = m.rebuildCommitGraph()
			if n := m.commitsTotal(); n > 0 && m.sel[panelCommits] >= n {
				m.sel[panelCommits] = n - 1
			}
			if m.proc != nil {
				return m.proc.refreshed(m) // process re-derives from fresh status
			}
			m = m.maybeResumePrompt()
			// The one status reload a steering navigate asked for has landed:
			// retry the path lookup against the fresh list.
			if m.pendingSteer != nil && m.pendingSteer.stage == steerStageStatusRetry {
				var scmd tea.Cmd
				m, scmd = m.drainPendingStatus()
				return m, tea.Batch(previewsChain, scmd)
			}
		case srcBranches:
			key, anchor := m.panelSelKey(panelBranches), m.rowAnchor(panelBranches)
			m.branches = msg.value.([]model.Branch)
			m = m.pruneBranchMarks()
			m.bfMemo.invalidate()
			// The read may have run through a worktree that has since left the
			// screen (a swap during a background read): the list is the
			// repository's, the `*` is the VIEWED worktree's — when the
			// worktree list can say which branch that is (on the startup
			// fan-out it may land later: the read's own `%(HEAD)` stands).
			// A read that ran through the viewed worktree stands too: its
			// `%(HEAD)` is newer than the worktree list after a switch, whose
			// reload may land later (the list then moves the mark itself).
			readHere := msg.wt != "" && model.SamePath(msg.wt, m.currentWorktree)
			if branch, listed := m.listedBranch(m.currentWorktree); listed && !readHere {
				m = m.markHead(branch)
			}
			m.identWValid = false // tracked upstreams feed the ident width; rescan in rebuild
			m = m.restoreBranchSel(key, anchor)
			m = m.syncHeadTracking()
			m.remoteBranches = sortRemoteBranchesLocalFirst(m.remoteBranches, m.branches)
			m.bfMemo.invalidate()
			m = m.rebuildCommitGraph()
			// New tips: refresh the saved pairs (and any open preview) with
			// them. Skipped on the startup fan-out, which reads every source
			// (previews included) already.
			if !msg.startup {
				m, previewsChain = m.chainPreviewsRead()
			}
			// Upstream re-walk latch. maybeFeedUpstreamRewalk is false while a
			// srcFeed read is still in flight, so the initial LoadInitial and the
			// scoped re-walk never write the feed concurrently — when branches
			// lands first, the re-walk is deferred to srcFeed's arrival instead.
			if m.maybeFeedUpstreamRewalk() {
				var reload tea.Cmd
				m, reload = m.startFeedReload()
				return m, tea.Batch(reload, previewsChain)
			}
			// Branch tips moved while a scope is active: the merge-base fork
			// points may have moved with them — re-query so territory colors
			// track the live tips (the rewalk path above already batches this).
			if cmd := m.loadScopeBoundariesCmd(); cmd != nil {
				return m, tea.Batch(cmd, previewsChain)
			}
		case srcRemotes:
			key := m.panelSelKey(panelRemotes)
			m.remoteBranches = sortRemoteBranchesLocalFirst(msg.value.([]model.RemoteBranch), m.branches)
			m.bfMemo.invalidate()
			m = m.restorePanelSel(panelRemotes, key)
			// New remote tips: a saved pair may name one (or an open preview
			// may diff against it), so refresh the previews with them.
			if !msg.startup {
				m, previewsChain = m.chainPreviewsRead()
			}
			// feedUpstreams() is gated on m.remoteBranches (a configured upstream is
			// dropped until it exists as a remote-tracking branch). If remotes is the
			// LAST of {branches, remotes, feed} to land during the startup fan-out,
			// the earlier srcBranches/srcFeed latch checks saw an empty upstream set;
			// fire the re-walk now so a diverged/ahead origin/main tip is walked in
			// (otherwise it stays hidden until a manual r).
			if m.maybeFeedUpstreamRewalk() {
				var reload tea.Cmd
				m, reload = m.startFeedReload()
				return m, tea.Batch(reload, previewsChain)
			}
		case srcTags:
			key := m.panelSelKey(panelTags)
			m.tags = msg.value.([]model.Tag)
			m = m.restorePanelSel(panelTags, key)
			// Auto remote-tag refresh: a tag-window update enqueues a silent background
			// ls-remote so ▲ markers track local changes (create/delete/push) without a
			// manual refresh. Routed through the single lane (deduped); independent of
			// the [refresh] master switch. Skipped when disabled or there are no tags.
			if m.autoRemoteTagsEnabled() && len(m.tags) > 0 {
				m.bgQueue = enqueueDue(m.bgQueue, m.bgActiveItem, m.bgBusy, []refreshItem{remoteTagsItem})
			}
		case srcReflog:
			key := m.panelSelKey(panelReflog)
			m.reflog = msg.value.([]model.ReflogEntry)
			m = m.restorePanelSel(panelReflog, key)
		case srcWorktrees:
			keyWT := m.panelSelKey(panelWorktrees)
			keyBr := m.panelSelKey(panelBranches)
			anchorBr := m.rowAnchor(panelBranches)
			p := msg.value.(worktreesPayload)
			m.worktrees = p.worktrees
			if r := m.liveRepo(); r != nil && r.mainKnown {
				m.worktrees = submoduleMainAsCheckout(m.worktrees, r.mainPath) // a submodule's git dir is no worktree
			}
			m = m.refreshHomeRepoMain() // the repository slot's identity: the list's main entry
			var pruneCmd tea.Cmd
			m, pruneCmd = m.pruneViews()
			previewsChain = tea.Batch(previewsChain, pruneCmd) // what a pruned slot still owed (a parked navigate's reply)
			m.worktreeMarks = m.mergedWorktreeMarks(p.marks)
			m.bfMemo.invalidate() // worktree checkouts are exemptions (see the dataLoadedMsg site)
			m.headTimes = m.mergedHeadTimes(p.headTimes)
			// The list says which branch the viewed worktree holds: the `*`
			// follows it, or a branch list marked from the older list stays
			// wrong until the next reload.
			if branch, listed := m.listedBranch(m.currentWorktree); listed && !m.headMarkedOn(branch) {
				m = m.markHead(branch).rebuildCommitGraph()
			}
			m = m.restorePanelSel(panelWorktrees, keyWT)
			m = m.restoreBranchSel(keyBr, anchorBr)
		case srcFeed:
			key := m.panelSelKey(panelCommits)
			p := msg.value.(feedPayload)
			m.commits = p.commits
			m.commitsExhausted = p.exhausted
			m.commitsLoading = false
			m = m.graphLayerReset().rebuildCommitGraph()
			m = m.restorePanelSel(panelCommits, key)
			if m.eager.active {
				// Same contract as the scope-reload path: the refresh bumped the
				// feed generation, so the page this scan was waiting on dropped.
				// Abort but keep the query, so a repeat ctrl+f digs deeper from
				// the (now reconciled) list instead of the scan hanging.
				m.eager = eagerSearch{query: m.eager.query}
			}
			// The initial feed read just landed; fire the upstream re-walk now if
			// branches already arrived and set the latch. This is the other half
			// of the startup ordering: exactly one path fires the re-walk, always
			// after the initial LoadInitial completes — no feed write race.
			if m.maybeFeedUpstreamRewalk() {
				var reload tea.Cmd
				m, reload = m.startFeedReload()
				return m, reload
			}
		case srcIdentity:
			m.identity = msg.value.(model.Identity)
		case srcNotes:
			was := m.subRowAnchor(panelBranches) // a branch's review and overview rows come and go with the counts
			m.noteCounts = msg.value.(domain.NoteCounts)
			if len(was.keys) > 0 {
				m = m.restoreRowAnchor(panelBranches, was)
			}
			m = m.dropGoneOverviews(m.noteCounts)          // a deleted open overview closes (spec §9)
			m = m.setPreviewReviews(m.filesPreviewReviews) // a PR view's Overviews block follows the counts
			m = m.setCommitOverviews()                     // …and so does a commit's
			// The Files panel's Review row: re-match this worktree's working
			// reviews (none → the row and the ✎ go).
			if len(m.noteCounts.WorkingReviews) == 0 {
				m = m.withWorkingReviews(nil)
			} else {
				previewsChain = tea.Batch(previewsChain, m.loadWorkingReviewsCmd())
			}
			// Preview badges count the SAME store, so a note write moves them
			// too. Armed only while a preview is actually on screen — otherwise
			// every note write in every repo would spend a git resolve per
			// saved pair — and always through chainPreviewsRead, never a plain
			// reloadSourcesCmd (a silent read superseding a manual one would
			// strand srcLoading[srcPreviews]). It is armed HERE, inside the
			// arm, because the loadNotesCmd return below is taken in exactly
			// the case that matters: a preview diff is open.
			// !startup for the same reason the branches arm has it: the app-start
			// fan-out reads previews already.
			if !msg.startup && (m.previewOpen != nil || m.activeLeftTab == panelPreviews) {
				m, previewsChain = m.chainPreviewsRead()
			}
			// A commit pair's scope has no previewOpen and no tips to follow:
			// its badges refresh on their own (nil unless one is on screen).
			if rc := m.pairNotesRefreshCmd(); rc != nil {
				previewsChain = tea.Batch(previewsChain, rc)
			}
			// The badge counts just changed, so an open diff's own notes may
			// have too (a sweep, an agent write, a manual r). Re-resolve them;
			// the command is nil unless a note-addressable diff is open, and
			// its result is tag-gated.
			if cmd := m.loadNotesCmd(); cmd != nil {
				return m, tea.Batch(cmd, previewsChain)
			}
		case srcPreviews:
			key := m.panelSelKey(panelPreviews)
			m.previews = msg.value.(previewsPayload).rows
			m = m.restorePanelSel(panelPreviews, key)
			// A mutation asked for a row that only exists now the fresh rows
			// have landed (an add's brand-new id). restorePanelSel scans by
			// rowKeyAt, which for this panel IS the record id.
			if m.previewFocusID != "" {
				m = m.restorePanelSel(panelPreviews, m.previewFocusID)
				if m.previewFocusTab {
					// The tab's own keys keep the user where they were working;
					// the pair dialog (which can fire from any tab) does not
					// yank them across the interface.
					// activateTab, not three assignments: a maximized left
					// column has to be re-pinned onto the newly shown tab.
					m = m.activateTab(panelPreviews)
				}
			}
			m.previewFocusID, m.previewFocusTab = "", false
			// An open preview follows its pair: moved tips re-open it, a
			// vanished (or no-longer-previewable) pair closes it with a notice.
			return m.afterPreviewsRefresh()
		}
		return m, previewsChain
	case tea.KeyMsg:
		// Normalize a lone space rune to KeySpace. On Windows, Bubble Tea's input
		// driver delivers a space keypress as KeyRunes{' '} (see key_windows.go),
		// whereas Unix normalizes it to KeySpace. Every downstream space handler
		// (staging, picker toggles, settings, text fields) keys off tea.KeySpace,
		// so without this the space key is a silent no-op on Windows. Doing it once
		// here makes both platforms behave identically.
		if msg.Type == tea.KeyRunes && len(msg.Runes) == 1 && msg.Runes[0] == ' ' {
			msg.Type = tea.KeySpace
			msg.Runes = nil
		}
		// Record the (normalized) keypress before it is handled, when gg --record
		// is active. note() is nil-safe, so this is a no-op in the common case.
		m.recorder.note(msg)
		// The status line holds a transient message (an op result, an error, a
		// refusal hint). Clear it as the user moves on to the next interaction,
		// so a stale error doesn't linger across navigation and reloads; the
		// handlers below re-set it when they have something fresh to say. Gated
		// on idle so an in-flight op's "working…" notice survives stray keys.
		if !m.running && (m.stickyMsg == "" || m.statusMsg != m.stickyMsg) {
			m.statusMsg = ""
		}
		// alt+U — the emergency unlock (emergency_unlock.go). While anything
		// holds the interface it outranks every surface, a decision modal and
		// a focused agent console included: nothing else can be trusted to
		// still answer then.
		if msg.String() == emergencyUnlockKey && m.locked() {
			return m.emergencyUnlock()
		}
		if m.modal != nil {
			switch msg.String() {
			case "up", "k":
				if m.modal.sel > 0 {
					m.modal.sel--
				}
			case "down", "j":
				if m.modal.sel < len(m.modal.req.Options)-1 {
					m.modal.sel++
				}
			case "pgup", "pgdown":
				m.scrollModal(msg.String() == "pgdown")
			case "enter":
				return m.resolveModal(m.modal.req.Options[m.modal.sel])
			case "y", "Y":
				if m.modal.confirm {
					return m.resolveModal("Yes")
				}
			case "n", "N":
				if m.modal.confirm {
					return m.resolveModal(abortOption(m.modal.req.Options)) // "No"
				}
			case "esc":
				return m.resolveModal(abortOption(m.modal.req.Options))
			}
			return m, nil
		}
		// The agent console: a BOUND console owns every key except gg's own
		// (the step-out key, the sessions popup, the alt keys), ahead of
		// ctrl+o / ctrl+p / the layer stack —
		// agents use those chords themselves. An unfocused console only
		// claims enter / ctrl+t / esc (and swallows Commits-scoped keys)
		// while its column has focus.
		if nm, cmd, handled := m.updateConsoleKey(msg); handled {
			return nm, cmd
		}
		// ctrl+o — the shell escape hatch. Handled ABOVE the process/layer
		// routing (unlike ctrl+p) so it works from ANY surface, including
		// the conflict process and its message screens — the motivating
		// case is a cherry-pick whose continue failed needing --skip. The
		// opsIdle gate lives in openSubshell. A control chord never
		// collides with typed text (the ctrl+t argument).
		if msg.String() == "ctrl+o" {
			return m.openSubshell()
		}
		// alt+U with nothing held only writes the state dump — below the
		// focused console, which keeps the chord for its agent then.
		if msg.String() == emergencyUnlockKey {
			return m.emergencyUnlock()
		}
		// A process owns the interface entirely: while one is active all input is
		// its own and every other window/command below is unreachable. Sits just
		// below the modal (a process's own job may still raise a decision).
		if m.proc != nil {
			return m.proc.update(m, msg)
		}
		// The action menu is a modal-like overlay: once open it owns the
		// keyboard above every content window. Checked before the surface stack
		// and the diff view so those windows can open it (with . opt-in) and the
		// menu then receives the keys instead of the underlying window.
		if m.actionMenu != nil {
			return m.updateActionMenuKey(msg)
		}
		// ctrl+p opens the command palette over the base panels and any read-only
		// browse window (files tree, stash list, diff/history/blame/review) — see
		// paletteReachable. Placed above the layer/files-view routing below so
		// those windows don't swallow it; input popups, interactive editors, the
		// decision modal, a process, and the action menu (all handled above or
		// excluded by paletteReachable) still block it.
		if msg.String() == "ctrl+p" && m.paletteReachable() {
			return m.openCommandPalette()
		}
		// alt+a / alt+t walk the running agents / terminals in Worktrees
		// order, binding the one shown, round and round (no return stop).
		// From the base panels or a full-screen view (parked while the
		// sessions show maximised); a focused console handled the key above.
		if k := msg.String(); (k == "alt+a" || k == "alt+t" || k == "alt+A" || k == "alt+T") && m.cycleReachable() {
			return m.cycleSessionsIn(k == "alt+t" || k == "alt+T", k == "alt+A" || k == "alt+T") // shift = the viewed worktree only
		}
		// alt+w cycles the worktrees themselves: the next one of the list
		// is shown (the fast switch), around again past the last.
		if msg.String() == "alt+w" && !m.altCycleBlocked() {
			return m.cycleWorktrees()
		}
		// alt+q / alt+Q walk the viewed worktree's own screens in its
		// Branches rows' order: the plain worktree, your windows, its
		// sessions as their sub-rows list them.
		if k := msg.String(); k == "alt+q" || k == "alt+Q" {
			return m.walkWorktree(k == "alt+Q")
		}
		// alt+s / alt+S carry alt+q's walk on from worktree to worktree:
		// every one with a running session (alt+S: the live member's only).
		if k := msg.String(); k == "alt+s" || k == "alt+S" {
			return m.walkSessions(k == "alt+S")
		}
		// alt+x opens the text templates window (base panels only, like
		// alt+a/alt+t; a focused console kept the key for its program above).
		if msg.String() == "alt+x" && m.topLayer() == nil && !m.filterTyping {
			return m.openTextTemplates()
		}
		// The layer stack (full-screen surfaces + centered popups) is global: its
		// top owns the keyboard above the diff view (mirrors the action menu and
		// render()). History/blame/rebase editors and the bookmark/shelf switchers,
		// their child popups, and the help / `?` cheat-sheet viewer all live here,
		// so esc on the cheat-sheet returns to the switcher beneath. ctrl+c is not
		// special-cased: every layer (surfaces and popups) quits on it in its own
		// update.
		if l := m.topLayer(); l != nil {
			// ctrl+t maximizes the top popup to a near-fullscreen box (the same
			// key maximizes a panel), handled centrally so every maximizable
			// popup behaves the same. ctrl+t never collides with typed text, so
			// even text-entry popups maximize; full-screen surfaces don't
			// implement the interface and fall through to their own update.
			if mx, ok := l.(maximizableLayer); ok && msg.String() == "ctrl+t" {
				mx.toggleMaximize()
				return m, nil
			}
			return l.update(m, msg)
		}
		// Filter-input mode captures every key (the panel label shows the query).
		// Hoisted above the files-view and stash routing so a commit filter opened
		// from the files view's list side keeps receiving keystrokes; the tree's
		// own filter rides contentPopup.typing (not m.filterTyping), so the two
		// never collide.
		if m.filterTyping {
			// The row under the cursor BEFORE this key edits the query: a query
			// edit re-seats the cursor on the nearest match at or after it
			// (snapFilterSel) instead of resetting to the top — mid-list search
			// stays mid-list, the @-snap rule.
			anchor := m.filterAnchor(m.filterPanel)
			if nm, nq, handled, commit := m.recallUpdate(scopePanel, msg, m.filterQuery); handled {
				m = nm
				m.filterQuery = nq
				m = m.snapFilterSel(m.filterPanel, anchor)
				if commit {
					m.filterTyping = false
					m, recCmd := m.recordSearch(scopePanel, m.filterQuery)
					if m.filesView != nil && m.filterPanel == panelCommits {
						mm, cmd := m.syncFilesViewToSelectedCommit()
						return mm, tea.Batch(recCmd, cmd)
					}
					return m, recCmd
				}
				return m, nil
			} else {
				m = nm // recall may have closed on a fall-through key
			}
			switch msg.Type {
			case tea.KeyCtrlC:
				return m, tea.Quit
			case tea.KeyEsc:
				m.filterTyping = false
				m.filterQuery = ""
				m = m.snapFilterSel(m.filterPanel, anchor) // keep the cursor on the same row in the full list
			case tea.KeyCtrlF:
				if m.filterPanel == panelCommits {
					var recCmd tea.Cmd
					m, recCmd = m.recordSearch(scopePanel, m.filterQuery)
					var cmd tea.Cmd
					m, cmd = m.startEagerSearchDeeper(m.filterQuery)
					return m, tea.Batch(recCmd, cmd)
				}
				return m, nil
			case tea.KeyEnter:
				m.filterTyping = false // commit: filter stays active
				m, recCmd := m.recordSearch(scopePanel, m.filterQuery)
				// With the files view open over a commit filter, point the tree at
				// the now-selected commit so "search commits → see its files" needs
				// no extra keypress.
				if m.filesView != nil && m.filterPanel == panelCommits {
					mm, cmd := m.syncFilesViewToSelectedCommit()
					return mm, tea.Batch(recCmd, cmd)
				}
				return m, recCmd
			// Arrows/pages navigate the filtered rows live (an incremental
			// picker, like the repo switcher); they stay in /-input mode and do
			// NOT reset the cursor. Vim j/k are query text here, not motions.
			case tea.KeyUp:
				if m.sel[m.filterPanel] > 0 {
					m.sel[m.filterPanel]--
				}
			case tea.KeyDown:
				if m.sel[m.filterPanel] < m.panelLen(m.filterPanel)-1 {
					m.sel[m.filterPanel]++
				}
			case tea.KeyPgUp:
				if m.sel[m.filterPanel] -= m.pageStep(); m.sel[m.filterPanel] < 0 {
					m.sel[m.filterPanel] = 0
				}
			case tea.KeyPgDown:
				m.sel[m.filterPanel] += m.pageStep()
				if n := m.panelLen(m.filterPanel); m.sel[m.filterPanel] > n-1 {
					m.sel[m.filterPanel] = n - 1
				}
			case tea.KeyBackspace, tea.KeyCtrlH, tea.KeyDelete: // some terminals send 0x08 for Backspace
				if r := []rune(m.filterQuery); len(r) > 0 {
					m.filterQuery = string(r[:len(r)-1])
				}
				m = m.snapFilterSel(m.filterPanel, anchor)
			case tea.KeySpace:
				m.filterQuery += " "
				m = m.snapFilterSel(m.filterPanel, anchor)
			case tea.KeyRunes:
				// alt+<rune> is a chord (alt+1…5 are the branch-filter slots),
				// never text: swallow it so it neither types a digit into the
				// query nor falls through to the panel dispatch below.
				if msg.Alt {
					break
				}
				m.filterQuery += string(msg.Runes)
				m = m.snapFilterSel(m.filterPanel, anchor)
			}
			return m, nil
		}
		// @-highlight typing captures every key (the panel label shows the query).
		// Mirrors the filter loop, but: ctrl+↑/↓ jump matches, and a query edit
		// snaps the cursor to the nearest match instead of resetting it to row 0.
		if m.highlightTyping {
			if nm, nq, handled, commit := m.recallUpdate(scopePanel, msg, m.highlightQuery); handled {
				m = nm
				m.highlightQuery = nq
				m = m.snapToHighlightMatch()
				if commit {
					m.highlightTyping = false
					m, recCmd := m.recordSearch(scopePanel, m.highlightQuery)
					return m, recCmd
				}
				return m, nil
			} else {
				m = nm
			}
			switch msg.Type {
			case tea.KeyCtrlC:
				return m, tea.Quit
			case tea.KeyEsc:
				m.highlightTyping = false
				m.highlightQuery = ""
			case tea.KeyCtrlF:
				m.highlightTyping = false
				var recCmd tea.Cmd
				m, recCmd = m.recordSearch(scopePanel, m.highlightQuery)
				var cmd tea.Cmd
				m, cmd = m.startEagerSearchDeeper(m.highlightQuery)
				return m, tea.Batch(recCmd, cmd)
			case tea.KeyEnter:
				m.highlightTyping = false // commit: highlight stays active
				var recCmd tea.Cmd
				m, recCmd = m.recordSearch(scopePanel, m.highlightQuery)
				return m, recCmd
			case tea.KeyUp:
				if m.sel[panelCommits] > 0 {
					m.sel[panelCommits]--
				}
			case tea.KeyDown:
				if m.sel[panelCommits] < m.panelLen(panelCommits)-1 {
					m.sel[panelCommits]++
				}
			case tea.KeyCtrlUp:
				if i, ok := m.scanHighlightMatch(m.sel[panelCommits], -1, false); ok {
					m.sel[panelCommits] = i
				}
			case tea.KeyCtrlDown:
				if i, ok := m.scanHighlightMatch(m.sel[panelCommits], +1, false); ok {
					m.sel[panelCommits] = i
				}
			case tea.KeyBackspace, tea.KeyCtrlH, tea.KeyDelete:
				if r := []rune(m.highlightQuery); len(r) > 0 {
					m.highlightQuery = string(r[:len(r)-1])
				}
				m = m.snapToHighlightMatch()
			case tea.KeySpace:
				m.highlightQuery += " "
				m = m.snapToHighlightMatch()
			case tea.KeyRunes:
				m.highlightQuery += string(msg.Runes)
				m = m.snapToHighlightMatch()
			}
			return m, nil
		}
		if m.filesView != nil {
			return m.updateFilesViewKey(msg)
		}
		// The stash list owns the keyboard only while it is the focused (right)
		// column. When focus has moved to a left panel (← ), keys fall through to
		// the normal dispatch so the left panels stay navigable with the stash
		// list visible-but-dimmed on the right.
		if m.stashView != nil && m.focus == panelCommits {
			return m.updateStashViewKey(msg)
		}
		if msg.Type == tea.KeySpace {
			if m.focus == panelCommits {
				return m.handleCommitSpaceKey()
			}
			if m.focus == panelPreviews {
				return m.handlePreviewSpaceKey()
			}
			if m.focus != panelBranches { // Branches: below, past the member switch and the detached row
				return m.handleStageKey()
			}
		}
		// Several marked branches are what d and . act on, whichever row of
		// the tab the cursor is on (branch_marks.go).
		if key := msg.String(); (key == "d" || key == ".") && m.topLayer() == nil && !m.filterTyping && m.branchMarksActive() {
			if key == "d" {
				return m.deleteMarkedBranches()
			}
			return m.openActionMenu(), nil
		}
		// A grouped tab (a workspace): an action key on another member's row
		// shows that member first, then acts there (workspace_tabs.go).
		if m.groupedPanel(m.focus) && m.topLayer() == nil && !m.filterTyping &&
			(m.memberSwitchKey(msg.String()) || m.focus == panelBranches && branchMarkKey(msg.String())) {
			if _, missing := m.missingAtCursor(); missing && msg.String() == "enter" {
				return m.clickHeading(m.focus, m.sel[m.focus])
			}
			nm, stop := m.switchForCursorRow(msg.String())
			if stop {
				return nm, nil
			}
			m = nm
		}
		// A detached worktree's Branches row is no branch: its own keys,
		// and a word for the branch keys it cannot serve (detached_row.go).
		if nm, cmd, ok := m.detachedRowKey(msg.String()); ok {
			return nm, cmd
		}
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "r":
			// r also repaints, even when the reload is refused: the terminal
			// size is read again (a resize gg missed left it drawing wider than
			// the screen) and every row is drawn, not only the changed ones.
			repaint := tea.Batch(tea.WindowSize(), tea.ClearScreen)
			// Block the reload while a load is in flight (anySourceInflight) OR
			// while a repo switch is in progress (m.loading, set by reRoot).
			// Without the loading guard, r races loadCmd during a repo switch.
			if m.running || m.loading || m.anySourceInflight() {
				return m, repaint
			}
			var cmd tea.Cmd
			// manual r → measured (startup=false), and the one reload that
			// starts the commit list clean: the user's escape hatch when a
			// reconciled deep tail has gone stale (someone rewrote history).
			m, cmd = m.reloadAllCmd(reloadOpts{manual: true, hardFeed: true})
			// r also re-reads the pull requests — outside the source
			// registry, so a slow gh never holds the panels' spinners.
			if m.forgeShown {
				var prCmd tea.Cmd
				m, prCmd = m.readPRsCmd(context.Background(), false, true)
				cmd = tea.Batch(cmd, prCmd)
			}
			return m, tea.Batch(cmd, repaint)
		case "p":
			if !m.running && !m.loading {
				op := m.pullForFocus()
				return m.confirmOp(op, m.pullPrompt(op))
			}
		case "f":
			if m.canFetchRemotes() {
				return m.startOp(engine.Fetch{})
			}
			if m.canFindCurrent() { // Branches / Worktrees: jump to "where I am"
				return m.findCurrentRow(), nil
			}
		case "P":
			if m.running || m.loading || m.svc == nil {
				return m, nil
			}
			if m.statusCarried || m.status.Branch == "" || m.status.Branch == "(detached)" {
				// A worktree come on screen whose status is not read yet, or is
				// the one from its last visit; or a detached HEAD.
				return m.readPushBranch()
			}
			return m.startPush()
		case "c":
			if m.focus == panelRemotes && m.canCheckoutRemote() {
				rb, _ := m.selectedRemote()
				if cur, attached := m.remoteCurrentBranch(); attached && rb.Branch == cur {
					m.modal = m.checkoutCurrentBranchModal(rb, engine.CheckoutStay)
					return m, nil
				}
				// Arm the diverged-recovery hook. Stale-safe if the confirm is
				// declined: only SmartCheckout yields the typed error, every
				// checkout dispatch overwrites this, and opFinishedMsg/reRoot clear it.
				m.pendingCheckout = pendingCheckout{remoteRef: rb.Name, base: rb.Branch, intent: engine.CheckoutStay}
				return m.confirmOp(engine.SmartCheckout{RemoteRef: rb.Name, Local: rb.Branch, Intent: engine.CheckoutStay}, i18n.T("Check out %s?", rb.Branch))
			}
			if m.canCommit() {
				m = m.openCommitBox()
			}
		case "C":
			if m.canAmend() {
				return m, m.amendPrefillCmd()
			}
		case "x":
			// A session sub-row (Worktrees or Branches tab) owns x: remove an
			// exited session in place (the . menu's Remove session / the
			// ctrl+\ popup's x), refuse a running one. It never falls
			// through to [x] resolve — the row is a session, not a conflict.
			if info, ok := m.selectedSession(); ok {
				return m.removeSessionRow(info), nil
			}
			if m.canEnterConflict() {
				return startConflictProcess(m) // enter / resume from the notice
			}
		case "X":
			// A session sub-row owns X too: kill a running session and drop
			// its row once it has exited (the . menu's Kill and remove
			// session); on an exited row it is x.
			if info, ok := m.selectedSession(); ok {
				return m.killRemoveSessionRow(info), nil
			}
		case "H":
			if m.canStageHunks() {
				bi, _ := m.backingIndex(panelFiles)
				return m, m.loadStageHunksCmd(m.status.Files[bi].Path)
			}
			if m.canUnstageHunks() {
				bi, _ := m.backingIndex(panelStaged)
				return m, m.loadUnstageHunksCmd(m.status.Files[bi].Path)
			}
			if m.focus == panelStaged && m.opsIdle() {
				if bi, ok := m.backingIndex(panelStaged); ok && m.status.Files[bi].Staged == 'A' {
					m.statusMsg = i18n.T("new file — space unstages it whole")
					return m, nil
				}
			}
		case "s":
			if m.focus == panelRemotes && m.canCheckoutRemote() {
				rb, _ := m.selectedRemote()
				if cur, attached := m.remoteCurrentBranch(); attached && rb.Branch == cur {
					m.modal = m.checkoutCurrentBranchModal(rb, engine.CheckoutSwitch)
					return m, nil
				}
				m.pendingCheckout = pendingCheckout{remoteRef: rb.Name, base: rb.Branch, intent: engine.CheckoutSwitch}
				return m.confirmOp(engine.SmartCheckout{RemoteRef: rb.Name, Local: rb.Branch, Intent: engine.CheckoutSwitch}, i18n.T("Switch to %s?", rb.Branch))
			}
			if m.focus == panelFiles && m.opsIdle() {
				if mm, ok := m.openStashPopup(); ok {
					return mm, nil
				}
				m.statusMsg = i18n.T("nothing to stash")
				return m, nil
			}
			// Previews: save the reversed pair (target → source) as its own
			// row — the record id is direction-sensitive, so the two coexist.
			if m.focus == panelPreviews {
				if m.canEditPreview() {
					return m, m.previewSwapCmd()
				}
				return m, nil
			}
			if m.canSwitchBranch() {
				b, _ := m.selectedBranch()
				if wt, ok := m.worktreeForBranch(b.Name); ok {
					wtPath := wt.Path
					m.modal = &decisionState{
						repo: m.repoTag(),
						req: engine.DecisionRequest{
							ID:      "switch-to-worktree",
							Prompt:  i18n.T("%s is checked out in another worktree:\n%s", b.Name, wtPath),
							Options: []string{"go to worktree", "cancel"},
						},
						onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
							if opt == "go to worktree" {
								// offerRepair: this route targets a worktree of
								// the CURRENT repo, same as the Worktrees-panel
								// enter — a foreign-notation link gets the
								// repair offer, not just the refusal.
								return m.guardedReRoot(wtPath, true, true)
							}
							return m, nil
						},
					}
					return m, nil
				}
				if c := m.status.Counts(); c.Staged+c.Unstaged+c.Conflicted > 0 {
					branch := b.Name
					m.modal = &decisionState{
						repo: m.repoTag(),
						req: engine.DecisionRequest{
							ID:      "switch-dirty",
							Prompt:  i18n.T("You have uncommitted changes. Switch to %s?", branch),
							Options: []string{"worktree", "carry changes", "cancel"},
						},
						onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
							switch opt {
							case "worktree":
								// Re-guard against the captured branch: openWorktreePopup
								// re-reads the Branches-panel selection at resolve time, and
								// a background refresh between the prompt and the answer
								// could have shifted the index onto a different branch.
								if b, ok := m.selectedBranch(); !ok || b.Name != branch {
									return m, nil
								}
								if mm, ok := m.openWorktreePopup(true); ok {
									return mm, nil
								}
								return m, nil
							case "carry changes":
								return m.startOp(engine.SmartSwitch{Branch: branch})
							}
							return m, nil
						},
					}
					return m, nil
				}
				return m.confirmOp(engine.SmartSwitch{Branch: b.Name}, i18n.T("Switch to %s?", b.Name))
			}
		case "A": // Pull requests tab: ask the forge for PRs of any state
			if m.canSearchPRs() {
				return m.openPRSearch()
			}
			return m.startSessionKey(false) // Branches / Worktrees: Start agent in the row's worktree
		case "T": // Branches / Worktrees: Open terminal in the row's worktree
			return m.startSessionKey(true)
		case "S":
			if m.stashView != nil { // toggle closed (focus is on a left panel here)
				return m.closeStashView(), nil
			}
			if m.opsIdle() {
				return m.openStashView()
			}
		case "u":
			if !m.running && !m.loading {
				return m.startOp(engine.UndoLastCommit{})
			}
		case "g": // open the bookmark quick-switcher (global; see openBookmarkSwitcher)
			return m.openBookmarkSwitcher()
		case "G": // open the shelf quick-switcher (global; see openShelfSwitcher)
			return m.openShelfSwitcher()
		case "!": // open the notification center (global; inert while a text field captures — this switch is only reached in navigation mode)
			return m.openNoticeCenter()
		case "E": // show the last failure in full (global; see openErrorPopup)
			return m.openErrorPopup()
		case "F": // the working-tree files window (global; see openWorktreeFiles)
			return m.openWorktreeFiles()
		case "ctrl+w": // cycle the focused panel's text display mode
			m.dispModes[m.focus] = m.dispModes[m.focus].next()
			m.hscroll[m.focus] = 0
			return m, nil
		case "t": // toggle maximize of the focused left-column panel
			if m.canMaximizeLeft() {
				switch {
				case m.fullMaxed:
					// Drop one level: fullscreen → column-maximize. Never a
					// hidden double-toggle of the pin underneath.
					m.fullMaxed = false
					m.leftMaxed = true
					m.leftMax = m.focus
				case m.leftMaxed && m.leftMax == m.focus:
					m.leftMaxed = false
				default:
					m.leftMaxed = true
					m.leftMax = m.focus
				}
			}
			return m, nil
		case "ctrl+t": // toggle fullscreen of the focused panel (left panel or Commits)
			if m.canFullMaximize() {
				if m.fullMaxed && m.fullMax == m.focus {
					m.fullMaxed = false // back to whatever t-state sits underneath
				} else {
					m.fullMaxed = true
					m.fullMax = m.focus
				}
			}
			return m, nil
		case "shift+left":
			if m.focus == panelCommits && m.graphActive() {
				m.commitGraphScroll = m.clampScroll(m.commitGraphScroll - m.graphPanStep())
				return m, nil
			}
			if m.dispModes[m.focus] == modeScroll && m.hscroll[m.focus] > 0 {
				if m.hscroll[m.focus] -= m.hscrollStep(); m.hscroll[m.focus] < 0 {
					m.hscroll[m.focus] = 0
				}
			}
			return m, nil
		case "shift+right":
			if m.focus == panelCommits && m.graphActive() {
				m.commitGraphScroll = m.clampScroll(m.commitGraphScroll + m.graphPanStep())
				return m, nil
			}
			if m.dispModes[m.focus] == modeScroll {
				m.hscroll[m.focus] += m.hscrollStep()
			}
			return m, nil
		case "w": // worktree for the selected branch (e/p rename into a NEW branch)
			if m.canOpenWorktreePopup() {
				if mm, ok := m.openWorktreePopup(false); ok {
					return mm, nil
				}
			}
		case "W": // the same popup with create & switch as enter's default
			if m.canOpenWorktreePopup() {
				if mm, ok := m.openWorktreePopup(true); ok {
					return mm, nil
				}
			}
		case "b":
			if m.focus == panelBranches && m.canOpenBranchPopup() {
				if mm, ok := m.openBranchPopup(false); ok {
					return mm, nil
				}
			}
			if m.canBlameFile() {
				bi, _ := m.backingIndex(m.focus)
				f := m.status.Files[bi]
				ctx := navContext{path: f.Path, rev: ""}
				bv := newBlameView(ctx)
				m = m.pushLayer(bv)
				return m, m.loadBlameCmd(ctx, bv.tag)
			}
		case "B":
			if m.focus == panelBranches && m.canOpenBranchPopup() {
				if mm, ok := m.openBranchPopup(true); ok {
					return mm, nil
				}
			}
		case "a":
			// Previews: a new (source, target) pair. r is the global reload
			// key, so the tab follows the Worktrees convention — e renames.
			if m.canAddPreview() {
				return m.openPreviewAddPopup(), nil
			}
		case "e":
			if m.focus == panelWorktrees && m.canMoveWorktree() {
				wt, _ := m.selectedWorktree()
				return m.openMoveWorktreePopup(wt, true), nil
			}
			if m.canEditPreview() {
				mm, _ := m.openPreviewRenamePopup()
				return mm, nil
			}
		case "y":
			if m.canOpenPR() {
				return m.copyPRURL()
			}
		case "L":
			if m.canOpenPR() {
				return m.copySelectedPRLink()
			}
		case "d":
			switch m.focus {
			case panelPRs:
				if m.canForgetPR() {
					return m.forgetPR()
				}
				if _, ok := m.selectedPR(); ok && m.opsIdle() {
					m.statusMsg = i18n.T("only a closed or merged pull request can be forgotten")
				}
				return m, nil
			case panelPreviews:
				if m.canEditPreview() {
					return m.confirmPreviewRemove(), nil
				}
			case panelWorktrees:
				if m.canDeleteWorktree() {
					wt, _ := m.selectedWorktree()
					if info, busy := runningSessionIn(wt.Path); busy {
						m.statusMsg = i18n.T("%s is running in this worktree — kill it first (ctrl+\\)", info.Title())
						return m, nil
					}
					return m.startOp(engine.RemoveWorktree{Path: wt.Path, Branch: wt.Branch})
				}
			case panelBranches:
				if m.canDeleteBranch() {
					b, _ := m.selectedBranch()
					return m.startOp(engine.DeleteBranch{Name: b.Name})
				}
			case panelFiles:
				if !m.canDiscard() {
					return m, nil
				}
				restore, remove, n := m.discardTargets()
				if n == 0 {
					m.statusMsg = i18n.T("nothing to discard (resolve conflicts first)")
					return m, nil
				}
				m.modal = &decisionState{
					repo: m.repoTag(),
					req: engine.DecisionRequest{
						ID:      "discard",
						Prompt:  discardPrompt(restore, remove, n),
						Options: []string{"Discard", "Cancel"},
					},
					sel: 1, // default highlight = Cancel
					onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
						if opt == "Discard" {
							m.fileMarks = nil
							return m.startOp(engine.Discard{Restore: restore, Remove: remove})
						}
						return m, nil
					},
				}
				return m, nil
			}
		case "D":
			if m.focus != panelFiles || !m.opsIdle() {
				return m, nil
			}
			if !m.canDiscardAll() {
				// canDiscardAll false here means one of two refusable states;
				// explain which so the no-op isn't silent.
				if len(m.status.Conflicts()) > 0 {
					m.statusMsg = i18n.T("resolve conflicts before discarding all")
				} else {
					m.statusMsg = i18n.T("nothing to discard")
				}
				return m, nil
			}
			m.modal = &decisionState{
				repo: m.repoTag(),
				req: engine.DecisionRequest{
					ID:      "discard-all",
					Prompt:  i18n.T("Discard ALL unstaged changes? This cannot be undone."),
					Options: []string{"Discard", "Cancel"},
				},
				sel: 1, // default highlight = Cancel
				onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
					if opt == "Discard" {
						m.fileMarks = nil
						return m.startOp(engine.Discard{All: true})
					}
					return m, nil
				},
			}
			return m, nil
		case "enter":
			// A session sub-row (Worktrees or Branches tab): enter opens its
			// console, never the parent row's own enter action.
			if info, ok := m.selectedSession(); ok {
				return m.openConsole(info.ID)
			}
			// Branches: enter = the .-menu "Go to tip in commits" row (shared
			// code path, so the key and the menu can never drift apart).
			if m.focus == panelBranches {
				// An overview row under a branch opens the overview.
				if h, ok := m.selectedBranchOverview(); ok {
					return m.openCommitOverview(h.ID)
				}
				// A review row under a branch opens the review.
				if h, ok := m.selectedBranchReview(); ok {
					return m.openReview(h.ID, h.Summary)
				}
				if r, ok := m.commitGotoTipRow(); ok {
					return r.run(m)
				}
				return m, nil
			}
			if m.focus == panelTags {
				return m.tagJumpToCommit()
			}
			if m.focus == panelWorktrees {
				if info, ok := m.selectedTask(); ok {
					return m.openSessionsPopupOn(tabTasks, info.ID)
				}
			}
			if m.focus == panelWorktrees && m.canEnterWorktree() {
				wt, _ := m.selectedWorktree()
				return m.guardedReRoot(wt.Path, true, true)
			}
			// Previews: enter opens the saved pair in the compare files view
			// (target…source, the GitHub-PR diff). A pair that cannot be
			// previewed right now says why instead of opening an empty view.
			// Pull requests: enter fetches the PR head into gg's private ref,
			// then opens base…head on the same surface a merge preview uses.
			if m.focus == panelPRs {
				if p, ok := m.selectedPR(); ok && m.canOpenPR() {
					return m.openPRCmd(p)
				}
				return m, nil
			}
			if m.focus == panelPreviews {
				// A review sub-row opens the review, never its preview.
				if h, ok := m.selectedPreviewReview(); ok {
					return m.openReview(h.ID, h.Summary)
				}
				if r, ok := m.selectedPreview(); ok && m.opsIdle() {
					if c, ok := r.compare(); ok {
						return m.openCompareWithLoading(c.Left, c.Right, r.label())
					}
					rec, isMerge := r.merge()
					if !isMerge {
						return m.openPairRow(r)
					}
					if r.sum.State != domain.PreviewOK {
						m.statusMsg = previewStateNotice(rec.Source, rec.Target, r.sum.State)
						return m, nil
					}
					return m, m.openPreviewCmd(rec.ID, rec.Source, rec.Target, "")
				}
				return m, nil
			}
			// On the Commits panel, enter "drills in": it opens the files view AND
			// lands focus on the tree (l opens the same view on the commit-list
			// side instead). A WIP pseudo-row opens its node-vs-parent compare.
			if m.focus == panelCommits && m.canShowCommitFiles() {
				if m.width > 0 && m.width < 40 {
					m.statusMsg = i18n.T("terminal too narrow for the files view")
					return m, nil
				}
				if r, ok := m.wipRowAt(m.commitSelUnified()); ok {
					left, right, epOK := m.wipEndpoints(r)
					if !epOK {
						m.statusMsg = i18n.T("no commit selected to compare against")
						return m, nil
					}
					mm, cmd := m.openCompareFiles(left, right)
					return mm.focusTree(), cmd
				}
				bi, ok := m.backingIndex(panelCommits)
				if !ok {
					return m, nil
				}
				mm, cmd := m.openChangedFiles(m.commits[bi])
				return mm.focusTree(), cmd
			}
			// Files panel, conflicted row: hand the file straight to the region
			// picker (the same pipeline the x process's enter runs, minus the
			// process — apply/esc land back here).
			if m.onReviewRow() {
				r, _ := m.currentWorkingReview()
				return m.openReview(r.ID, r.Summary)
			}
			if m.focus == panelFiles && m.opsIdle() {
				if bi, ok := m.backingIndex(panelFiles); ok && m.status.Files[bi].Kind == model.KindUnmerged {
					f := m.status.Files[bi]
					if reason := conflictPickable(f); reason != "" {
						m.statusMsg = reason
						return m, nil
					}
					return m, m.loadConflictFileCmd(f.Path)
				}
			}
			if m.canShowFileDiff() {
				bi, _ := m.backingIndex(m.focus)
				f := m.status.Files[bi]
				return m.openStatusDiff(f, m.focus == panelStaged)
			}
			if m.canShowReflogFiles() {
				return m.openReflogFiles()
			}
		case "ctrl+s":
			// Branches: go straight to the worktree the branch is checked out
			// in — s's "go to worktree" answer without the question.
			if m.focus == panelBranches && m.opsIdle() {
				if b, ok := m.selectedBranch(); ok {
					if wt, inWT := m.worktreeForBranch(b.Name); inWT {
						return m.guardedReRoot(wt.Path, true, true)
					}
					m.statusMsg = i18n.T("%s is not checked out in another worktree", b.Name)
					return m, nil
				}
			}
		case "ctrl+g":
			// Solo the selected branch AND land on its tip: run the .-menu
			// "Solo this branch" row (its toggle semantics included), remembering
			// the tip so the commitsReloadedMsg handler can finish the jump once
			// the scope reload lands.
			if m.focus == panelBranches {
				if b, ok := m.selectedBranch(); ok {
					if r, rowOK := m.commitSoloRow(); rowOK { // gates opsIdle
						m.pendingGotoTip = b.Hash
						return r.run(m)
					}
				}
			}
			// Commits panel: the same gesture anchored at the selected commit
			// (the row's run remembers the commit for the post-reload landing).
			if m.focus == panelCommits {
				if r, rowOK := m.commitSoloCommitRow(); rowOK { // gates opsIdle + a real commit
					return r.run(m)
				}
			}
		case "h":
			if m.canShowFileDiff() {
				bi, _ := m.backingIndex(m.focus)
				f := m.status.Files[bi]
				ctx := navContext{path: f.Path, rev: ""}
				h := newHistoryView(ctx)
				m = m.pushLayer(h)
				return m, m.loadHistoryListCmd(h)
			}
		case "tab":
			m = m.rememberLeftFocus()
			m.focus = nextInOrder(m.focusOrder(), m.focus, +1)
		case "shift+tab":
			m = m.rememberLeftFocus()
			m.focus = nextInOrder(m.focusOrder(), m.focus, -1)
		case "ctrl+left", "ctrl+right":
			// Cycle whichever tab slot currently owns focus: the top refs slot
			// (Branches · Remotes · Worktrees) or the middle files slot
			// (Files · Tags). Wraps; focuses the now-active tab.
			dir := 1
			if msg.String() == "ctrl+left" {
				dir = -1
			}
			switch {
			case m.focus == panelFiles || m.focus == panelTags:
				return m.activateTab(nextInOrder(filesTabs, m.middleTab(), dir)), nil
			case m.focus == panelStaged || m.focus == panelReflog:
				return m.activateTab(nextInOrder(bottomTabs, m.bottomTab(), dir)), nil
			default:
				return m.activateTab(nextInOrder(m.leftTabs(), m.activeLeftTab, dir)), nil
			}
		case "right":
			if m.focus != panelCommits && !m.fullMaxActive() {
				m = m.rememberLeftFocus()
				m.focus = panelCommits
			}
		case "left":
			// No-op when already in the left column, when the narrow layout has
			// no left column to focus, and when Commits is fullscreen (the left
			// column is hidden).
			if m.focus == panelCommits && (m.width <= 0 || m.width >= 40) && !m.fullMaxActive() {
				m.focus = m.leftReturnTarget()
			}
		case "ctrl+l":
			// Load the next batch regardless of cursor position (the auto-page path
			// only fires near the end). Commits panel only; the feed guards exhausted/
			// in-flight via CanLoadMore.
			if m.focus == panelCommits && !m.commitsLoading && m.feed != nil && m.feed.CanLoadMore() {
				m.commitsLoading = true
				return m, m.loadMoreCmd()
			}
		case "home":
			m.sel[m.focus] = 0
		case "end":
			if n := m.panelLen(m.focus); n > 0 {
				m.sel[m.focus] = n - 1
			}
			// On Commits, landing at the true end triggers the existing auto-page
			// path (NeedsMore is satisfied), so End also loads a new batch; press
			// again to walk deeper. maybeLoadMoreCommits no-ops under a commit filter.
			if m.focus == panelCommits {
				if mm, cmd := m.maybeLoadMoreCommits(); cmd != nil {
					return mm, cmd
				}
			}
		case "pgdown":
			if n := m.panelLen(m.focus); n > 0 {
				m.sel[m.focus] += m.pageStep()
				if m.sel[m.focus] > n-1 {
					m.sel[m.focus] = n - 1
				}
			}
			if m.focus == panelCommits {
				if mm, cmd := m.maybeLoadMoreCommits(); cmd != nil {
					return mm, cmd
				}
			}
		case "pgup":
			if m.sel[m.focus] > 0 {
				m.sel[m.focus] -= m.pageStep()
				if m.sel[m.focus] < 0 {
					m.sel[m.focus] = 0
				}
			}
		case "o":
			if !m.running && !m.loading {
				m.sortModes[m.focus] = (m.sortModes[m.focus] + 1) % sortModeCount
				if n := m.panelLen(m.focus); m.sel[m.focus] >= n && n > 0 {
					m.sel[m.focus] = n - 1
				}
			}
		case "alt+1", "alt+2", "alt+3", "alt+4", "alt+5":
			// Branch-filter slots on the Branches/Remotes panels (see
			// branch_filter.go). Same idle gate as o.
			if !m.running && !m.loading {
				n, _ := strconv.Atoi(msg.String()[4:])
				m = m.toggleBranchFilter(n)
			}
			return m, nil
		case ">":
			if m.focus == panelCommits && m.graphActive() {
				m.commitGraphCols = m.clampCols(m.graphCols() + m.graphStep())
				m.commitGraphScroll = m.clampScroll(m.commitGraphScroll)
				return m, nil
			}
		case "<":
			if m.focus == panelCommits && m.graphActive() {
				m.commitGraphCols = m.clampCols(m.graphCols() - m.graphStep())
				m.commitGraphScroll = m.clampScroll(m.commitGraphScroll)
				return m, nil
			}
		case "=":
			if m.focus == panelCommits && m.graphActive() {
				m = m.snapGraphToSelected()
				return m, nil
			}
		case "/":
			if !m.running && !m.loading {
				m.highlightTyping = false // mutually exclusive with @-highlight
				m.highlightQuery = ""
				m.filterPanel = m.focus
				m.filterQuery = ""
				m.filterTyping = true
				// The cursor stays put: an empty query shows the full list, and
				// each typed rune snaps to the nearest match at/after it.
				m = m.recallReset()
			}
		case "@":
			if !m.running && !m.loading && m.focus == panelCommits {
				m.filterTyping = false // mutually exclusive with the / filter
				if m.filterPanel == panelCommits && m.filterQuery != "" {
					// Dropping the filter expands the list: keep the cursor on
					// the same commit rather than on a raw display position.
					anchor := m.filterAnchor(panelCommits)
					m.filterQuery = ""
					m = m.snapFilterSel(panelCommits, anchor)
				}
				m.highlightQuery = ""
				m.highlightTyping = true
				m = m.recallReset()
			}
		case "\\":
			if !m.running && !m.loading && m.focus == panelCommits {
				m = m.pushLayer(newCommitFilterPopup(m.commitFilter))
				return m, nil
			}
		case "ctrl+r":
			// Clear the FOCUSED window's filtering only — its `/` filter, and on
			// the Commits panel the `@` highlight and the `\` commit filter.
			// Filtering on other windows is left untouched.
			if m.opsIdle() {
				var reload bool
				m, reload = m.clearFilteringForFocus()
				if reload {
					return m.startFeedReload()
				}
				return m, nil
			}
		case "ctrl+up":
			if m.highlightActive() && m.focus == panelCommits {
				if i, ok := m.scanHighlightMatch(m.sel[panelCommits], -1, false); ok {
					m.sel[panelCommits] = i
				}
				return m, nil
			}
		case "ctrl+down":
			if m.highlightActive() && m.focus == panelCommits {
				if i, ok := m.scanHighlightMatch(m.sel[panelCommits], +1, false); ok {
					m.sel[panelCommits] = i
				}
				return m, nil
			}
		case "R":
			if !m.running && !m.loading {
				if mm, cmd, ok := m.openRepoPopup(); ok {
					return mm, cmd
				}
				return m, nil
			}
		case ",":
			if !m.running && !m.loading {
				return m.openSettings()
			}
		case ".":
			// Reaches here only from the base layout (every popup/modal/view
			// returns earlier); the menu lists whatever is currently available.
			return m.openActionMenu(), nil
		case "?":
			_, hidden := fitFooter(m, m.layout().w)
			m = m.pushLayer(newContentPopup(i18n.T("Help — keys"), helpWithHidden(hidden)))
		case "#":
			if m.opsIdle() {
				return m.openGotoCommitPopup()
			}
		case "ctrl+f":
			// Eager search: page unloaded history for the active Commits search,
			// whichever is engaged (the / filter or the @ highlight; mutually
			// exclusive). Every press restarts the cycle past the already-loaded
			// commits — a hit on screen doesn't stop ctrl+f from digging deeper.
			// Both the / filter and the @ highlight STAY engaged (the query
			// remains visible in the bar; only the goto-tip fallback clears a
			// filter). With neither engaged, the query retained from the last
			// eager search is reused (e.g. after esc cleared the filter).
			if m.focus == panelCommits {
				if m.filterPanel == panelCommits && m.filterQuery != "" {
					return m.startEagerSearchDeeper(m.filterQuery)
				}
				if m.highlightQuery != "" {
					return m.startEagerSearchDeeper(m.highlightQuery)
				}
				if m.eager.query != "" {
					return m.startEagerSearchDeeper(m.eager.query)
				}
			}
		case "l":
			if m.focus == panelCommits && m.canShowCommitFiles() {
				if m.width > 0 && m.width < 40 {
					m.statusMsg = i18n.T("terminal too narrow for the files view")
					return m, nil
				}
				// A pseudo-row opens its node-vs-parent compare instead of a commit's
				// files (it is not a real commit).
				if u := m.commitSelUnified(); m.isWipRow(u) {
					if r, ok := m.wipRowAt(u); ok {
						left, right, epOK := m.wipEndpoints(r)
						if !epOK {
							m.statusMsg = i18n.T("no commit selected to compare against")
							return m, nil
						}
						return m.openCompareFiles(left, right)
					}
				}
				bi, ok := m.backingIndex(panelCommits)
				if !ok {
					return m, nil
				}
				c := m.commits[bi]
				return m.openChangedFiles(c) // opens on the commit-list side
			}
			if m.canShowReflogFiles() {
				return m.openReflogFiles()
			}
		case "i":
			if c, ok := m.commitForMessageView(); ok {
				return m.openCommitMessagePopup(c)
			}
			if p, ok := m.selectedPR(); ok && m.canOpenPR() {
				return m.openPRHub(p)
			}
		case "I":
			if c, ok := m.commitForMessageView(); ok {
				return m.openCommitMessageEditor(c)
			}
		case "shift+down", "shift+up":
			// Grow the ◉ compare selection as a contiguous run: add the current
			// row and the landed row to the set, then move the cursor. On
			// Branches the same over the ◆ marks.
			if m.focus == panelBranches {
				return m.growBranchMarks(msg.String() == "shift+down"), nil
			}
			if m.focus != panelCommits || !m.opsIdle() {
				break
			}
			if m.commitCompareSet == nil {
				m.commitCompareSet = map[string]bool{}
			}
			if bi, ok := m.backingIndex(panelCommits); ok {
				m.commitCompareSet[m.commits[bi].Hash] = true
			}
			if msg.String() == "shift+down" {
				if m.sel[panelCommits] < m.panelLen(panelCommits)-1 {
					m.sel[panelCommits]++
				}
			} else if m.sel[panelCommits] > 0 {
				m.sel[panelCommits]--
			}
			if bi, ok := m.backingIndex(panelCommits); ok {
				m.commitCompareSet[m.commits[bi].Hash] = true
			}
			return m, nil
		case " ":
			return m.handleBranchSpaceKey() // every other panel's space went to handleStageKey above
		case "m":
			if m.canMark() {
				return m.handleMarkKey()
			}
		case "esc":
			// The focused panel's selection peels first: on Commits, one esc drops
			// ALL ◉ compare marks (space/m re-mark cheaply; unmarking one at a time
			// is what space is for).
			if m.focus == panelCommits && len(m.commitCompareSet) > 0 {
				m.commitCompareSet = nil
				return m, nil
			}
			if m.focus == panelPreviews && len(m.previewCompareSet) > 0 {
				m.previewCompareSet = nil
				if m.linkCompareWant != "" { // a compare of those marks is loading: drop it on arrival
					m.linkCompareWant = ""
					m.statusMsg = ""
				}
				return m, nil
			}
			// Same on the file panels: one esc drops ALL m-marked files.
			if m.isFilesPanel(m.focus) && len(m.fileMarks) > 0 {
				m.fileMarks = nil
				return m, nil
			}
			if m.focus == panelBranches && len(m.branchMarks) > 0 {
				m.branchMarks = nil
				return m, nil
			}
			// A committed @-highlight clears first (it never reorders/filters, so it
			// is the lighter state to drop).
			if m.highlightQuery != "" {
				m.highlightQuery = ""
				return m, nil
			}
			// filterPanel is intentionally left set — filterActive() gates on a
			// non-empty query, so the residue is inert.
			if m.filterQuery != "" {
				anchor := m.filterAnchor(m.filterPanel)
				m.filterQuery = ""
				m = m.snapFilterSel(m.filterPanel, anchor) // same row, full list
				return m, nil
			}
			// Lowest priority: with nothing lighter to drop, esc exits a T
			// fullscreen (back to the t-state underneath — never-trap rule).
			// Gated on fullMaxActive (not the raw flag): while a surface (files
			// view/stash list/file preview) suspends the pin, it isn't driving
			// the layout, so esc has nothing visible to undo — clearing it here
			// would silently drop a pin the user never saw leave.
			if m.fullMaxActive() {
				m.fullMaxed = false
				return m, nil
			}
		case "up", "k":
			if from := m.sel[m.focus]; from > 0 {
				m.sel[m.focus]--
				m = m.skipHeading(m.focus, -1, from)
			}
		case "down", "j":
			if from := m.sel[m.focus]; from < m.panelLen(m.focus)-1 {
				m.sel[m.focus]++
				m = m.skipHeading(m.focus, +1, from)
			}
			if m.focus == panelCommits {
				if mm, cmd := m.maybeLoadMoreCommits(); cmd != nil {
					return mm, cmd
				}
			}
		}
	case tea.MouseMsg:
		return m.handleMouse(msg)
	case opEventMsg:
		switch e := msg.event.(type) {
		case engine.Progress:
			m.statusMsg = m.opStatus(renderProgress(e))
		case engine.Done:
			m.statusMsg = m.opStatus(renderSummary(e.Result))
		}
		return m, m.waitForOp(m.opMsgs)
	case opDecisionMsg:
		req := msg.req
		if fs := m.forgeSend; fs != nil && req.ID == engine.DecisionSendForge {
			// The TUI's own words for the plan it holds (plan 3, T4).
			w, h := m.overlayDims() // renderModal's width cap; options, footer and frame take ~12 rows
			req.Prompt, req.PromptMsg = sendConfirmTextFit(fs.plan, m.opRepoTag, w-8, h-12), engine.Msg{}
		}
		m.modal = &decisionState{req: req, reply: msg.reply, repo: m.opRepoTag}
		return m, m.waitForOp(m.opMsgs)
	case prPrefetchedMsg:
		return m, nil // nothing to draw: the next open is a cache hit
	case prsCachedMsg:
		return m.handlePRsCached(msg)
	case prsLoadedMsg:
		return m.handlePRsLoaded(msg)

	case prFetchReadyMsg:
		return m.handlePRFetchReady(msg)

	case forgeSendReadyMsg:
		return m.handleForgeSendReady(msg)

	case sendPanelMsg:
		return m.handleSendPanel(msg)
	case sendPanelBodyMsg:
		return m.handleSendPanelBody(msg)

	case interruptedMsg:
		return m.handleInterrupted(msg)

	case prHubMsg:
		return m.handlePRHubMsg(msg)

	case prCommentsMsg:
		return m.handlePRCommentsMsg(msg)

	case prUnlistedMsg:
		return m.handlePRUnlisted(msg)
	case prLinkMsg:
		return m.handlePRLinkMsg(msg)
	case prRevalidatedMsg:
		return m.handlePRRevalidatedMsg(msg)

	case prCountsMsg:
		if msg.gen == m.previewGen && m.filesPreviewSet != nil && msg.counts != nil {
			m.filesPreviewCounts = msg.counts
			m.filesPreviewGroups = msg.groups
		}
		return m, nil

	case startFetchDoneMsg:
		return m.startFetchDone(msg, time.Now())

	case bgFetchDoneMsg:
		// Drop stale completions: if a newer fetch was launched (e.g. a user op
		// preempted the old one and a new cycle started), the old message must not
		// clear the live lane.
		if msg.gen != m.bgFetchGen {
			return m, nil
		}
		// Free the lane if fetch was the active background item (fetch completes
		// via this message, not dataAvailableMsg).
		if m.bgBusy && m.bgActiveItem.isFetch {
			m.bgBusy = false
		}
		if msg.err != nil {
			return m, nil // silent: the domain failure seam already logged it
		}
		if msg.svc != nil {
			return m.memberFetchDone(msg)
		}
		m = m.recordDuration(fetchItem, msg.dur)
		// A successful fetch updates remote-tracking refs, so refresh what they
		// feed (Remotes, the branches' ahead/behind, the feed's remote tips)
		// regardless of their configured intervals — enqueued through the single
		// lane (deduped), drained on the next tick.
		m.bgQueue = enqueueDue(m.bgQueue, m.bgActiveItem, m.bgBusy, remoteMoveItems())
		return m, nil

	case remoteTagsMsg:
		// Free the single background lane when this completes a background poll
		// (mirrors bgFetchDoneMsg; remote-tags completes via this message, not
		// dataAvailableMsg, so the lane must be released here — both success and
		// error paths must free it or the lane sticks forever).
		if !msg.manual && m.bgBusy && m.bgActiveItem.isRemoteTags {
			m.bgBusy = false
		}
		// Drop stale results from a previous repo: reRoot bumps remoteTagsGen,
		// so any in-flight remoteTagsCmd that was launched before the switch
		// must not overwrite the new repo's (empty) remoteTagNames with
		// old-repo names. An in-repo swap keeps it: the remote's tags are the
		// repository's.
		if msg.gen != m.remoteTagsGen {
			return m, nil
		}
		if msg.err != nil {
			if msg.manual {
				m.statusMsg = i18n.T("remote tags: %s", msg.err.Error())
			}
			return m, nil // background: silent (queryQuiet did not record it)
		}
		if !msg.manual {
			m = m.recordDuration(remoteTagsItem, msg.dur)
		}
		m.remoteTagNames = msg.names
		return m, nil

	case heartbeatMsg:
		// A single perpetual tick (started in Init): re-render so the busy line's
		// elapsed time advances while an op runs. View only shows it when running,
		// so an idle tick just repaints identical content (bubbletea diffs frames).
		// Also drives the background auto-refresh scheduler, the session snapshot,
		// and live steering — the presence touch (liveness IS the mtime) plus an
		// unconditional inbox poll. The poll is the safety net for a watcher that
		// failed to start; it is NOT gated on gitwatch.Supported, which probes the
		// REPO's filesystem while the inbox lives in the state dir.
		if m.quiet {
			// Headless (headless.go): the scheduler, polls, snapshot and
			// steering all run on wall-clock time; a golden screen pins
			// rendering, not background refresh. The tick only re-parks.
			return m, m.heartbeatCmd()
		}
		var cmd, sfCmd tea.Cmd
		m, cmd = m.refreshTick(time.Now())
		m, sfCmd = m.startFetchTick(time.Now())
		cmd = tea.Batch(cmd, sfCmd)
		if !m.webActive { // a blocked terminal reads nothing (ui_switch.go)
			var prcCmd, docCmd tea.Cmd
			m, prcCmd = m.prCommentsTick(time.Now())
			m, docCmd = m.openFilesTick(time.Now())
			cmd = tea.Batch(cmd, prcCmd, docCmd)
		}
		var awayCmd tea.Cmd
		m, awayCmd = m.awayTick(time.Now())
		cmd = tea.Batch(cmd, awayCmd)
		m = m.maybeWriteSnapshot()
		m.touchSteerPresence()
		m = m.tendKeptInboxes()
		cmd = tea.Batch(cmd, m.resolveMemdocInboxes())
		// A parked hint reveal expires here, not inside drainSteer: the #
		// prompt's pasted link and the --at landing stage one too, and with
		// steering off drainSteer returns before it would look.
		var hexp, pexp tea.Cmd
		m, hexp = m.expirePendingHint(time.Now())
		m, pexp = m.expireParkedSteer(time.Now()) // the navigates waiting in the SLEEPING worktrees
		var scmd tea.Cmd
		m, scmd = m.drainSteer()
		return m, tea.Batch(cmd, hexp, pexp, scmd, m.heartbeatCmd())

	case steerStartedMsg:
		if msg.gen != m.steerGen || !m.steerActive() {
			msg.w.Close() // superseded by a repo switch, or steering went away
			return m, nil
		}
		if m.steerWatch != nil {
			m.steerWatch.Close() // never leak a watcher an earlier arm left behind
		}
		m.steerWatch = msg.w
		return m, steerListenCmd(msg.w, msg.gen)

	case steerWakeMsg:
		if msg.gen != m.steerGen {
			return m, nil
		}
		var cmd tea.Cmd
		m, cmd = m.drainSteer()
		return m, tea.Batch(cmd, steerListenCmd(m.steerWatch, msg.gen))
	case watchReadyMsg:
		if msg.gen != m.watchGen {
			if msg.watcher != nil {
				_ = msg.watcher.Close() // superseded build; discard
			}
			return m, nil
		}
		m.watchSupported = msg.supported
		m.watcher = msg.watcher
		if m.watcher == nil {
			return m, nil
		}
		return m, watchListenCmd(m.watcher, m.watchGen)
	case watchEventMsg:
		if msg.gen != m.watchGen || m.watcher == nil {
			return m, nil // stale watcher
		}
		// Only enqueue if the source is still watch-active (toggle could have
		// flipped). Then re-arm the listener. A blocked terminal reads nothing:
		// activation reloads every source.
		if msg.paused {
			if !m.webActive {
				m.bgQueue = enqueueDue(m.bgQueue, m.bgActiveItem, false, []refreshItem{{source: srcWorktrees}})
			}
		} else if !m.webActive && watchActive(m.cfg.Refresh, m.watchSupported, refreshItem{source: msg.source}) {
			// busy=false bypasses the active-skip: a watch trigger for the source
			// currently being read must still queue a fresh follow-up read (the
			// active read may have started before this change committed). Watch-active
			// sources have no polling backstop, so a skipped enqueue would be lost.
			// In-queue dedup (inQueue check in enqueueDue) still prevents duplicates.
			// watchAffectedSources expands the primary source to its consequences (a
			// branch change also dirties the commit feed, etc.) so dependent panels —
			// not just the directly-watched one — refresh too.
			for _, s := range watchAffectedSources(msg.source) {
				m.bgQueue = enqueueDue(m.bgQueue, m.bgActiveItem, false, []refreshItem{{source: s}})
			}
		}
		return m, watchListenCmd(m.watcher, m.watchGen)
	case watchClosedMsg:
		// Channel closed (Close called). Nothing to re-arm; a rebuild issues a
		// fresh listener with a new gen.
		return m, nil
	case pushBranchMsg:
		return m.handlePushBranch(msg)
	case pushTagCheckMsg:
		if msg.gen != m.pushCheckGen {
			return m, nil // superseded (another P / op / repo switch)
		}
		if why := m.pushInterrupted(msg.svc); why != "" {
			m.statusMsg = why
			return m, nil
		}
		if msg.branch == "" {
			msg.branch = m.status.Branch
		}
		m.statusMsg = ""
		if msg.err == nil && msg.remoteSet != nil {
			m.remoteTagNames = msg.remoteSet // free cache refresh
		}
		var unpushed []string
		if msg.err == nil && msg.remoteSet != nil {
			for _, t := range msg.tipTags {
				if !msg.remoteSet[t.Name] {
					unpushed = append(unpushed, t.Name)
				}
			}
		}
		if len(unpushed) == 0 {
			return m.startOp(pushBranchOp(msg.branch)) // nothing to offer (or timed out) → just push
		}
		prompt := i18n.T("Push %s: branch tip has tags %s not on the remote. Push too?", msg.branch, strings.Join(unpushed, ", "))
		if len(unpushed) == 1 {
			prompt = i18n.T("Push %s: branch tip has tag %s not on the remote. Push too?", msg.branch, unpushed[0])
		}
		m.modal = &decisionState{
			repo: m.repoTag(),
			req: engine.DecisionRequest{
				ID:      "push-with-tags",
				Prompt:  prompt,
				Options: []string{"Push branch + tags", "Push branch only", "Cancel"},
			},
			onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
				switch opt {
				case "Push branch + tags":
					m.pendingPushTags = unpushed
					return m.startOp(pushBranchOp(msg.branch))
				case "Push branch only":
					return m.startOp(pushBranchOp(msg.branch))
				default:
					return m, nil
				}
			},
		}
		return m, nil
	case pickProbeMsg:
		return m.handlePickProbe(msg)
	case shellDoneMsg:
		return m.handleShellDone(msg)
	case mdDiagramsMsg:
		return m.handleMdDiagrams(msg)
	case mdInstallDoneMsg:
		return m.handleMdInstallDone(msg)
	case opFinishedMsg:
		if m.opCancel != nil {
			m.opCancel() // op already returned; this only frees the ctx
			m.opCancel = nil
		}
		m.running = false
		m.opName = ""
		m.opMsgs = nil
		if m.pendingMarksClear && msg.res.Changed {
			m.branchMarks = nil // the delete consumed them; a cancelled one keeps them
		}
		m.pendingMarksClear = false
		// A console closed while this op ran queued the view's return home
		// (pendingReturnView). The Update tail takes it once nothing further
		// runs in the op's worktree: a chained op (a dirty switch's shelve,
		// then the switch) sets running again, a prompt that dispatches one
		// is a surface — either keeps the queue, or the chain would run in
		// HOME. A process continuation drops it below.
		m = m.cleanupPickPatchTemp()
		// A foreground fetch is a single (uncontended) `git fetch`, so its duration
		// is a representative measurement for the background-fetch row — record it
		// (success only). It does NOT enable the background fetch task on its own;
		// that stays opt-in via [refresh] fetch (0 = off, the default).
		if m.opIsFetch {
			m.opIsFetch = false
			if msg.err == nil {
				m = m.recordDuration(fetchItem, clock.Since(m.opStart))
			}
		}
		switchTo := ""
		chainSwitch := ""
		repairSwitch := ""
		var pushTags []string
		var noticeCfg *engine.SetGitConfig
		pendingCo := m.pendingCheckout // captured; cleared below whatever happened
		prOpen := m.pendingPROpen      // captured; cleared below whatever happened
		m.pendingPROpen = nil
		prLink := m.pendingPRLink // captured; cleared below whatever happened
		m.pendingPRLink = 0
		prsReload := m.pendingPRsReload
		m.pendingPRsReload = false
		fs := m.forgeSend // a send's follow-up (forge_send.go); cleared whatever happened
		m.forgeSend = nil
		var sendCmd tea.Cmd // built now: the stash / process paths below return early
		if fs != nil {
			m, sendCmd = m.forgeSendFinished(fs, msg.res, msg.err)
		}
		if msg.err != nil {
			m.statusMsg = m.opStatus(friendlyOpError(msg.err))
			if len(msg.res.DeletedBranches) > 0 { // cut off midway: what it did still happened
				m.statusMsg += " — " + renderSummary(msg.res)
			}
			// The repo gate refused the op outright: a headless AI task holds
			// the repository for its run. friendlyOpError already names it on
			// the status line; a dispatched op additionally gets the notice —
			// the line alone reads like a failed op, not a "later".
			var busy *repogate.BusyError
			if errors.As(msg.err, &busy) {
				m.modal = m.busyModal(busy)
			}
			// A lock failure is recoverable in-app; arm the notice before the
			// generic health re-read below picks it up. Safe to reach the
			// refreshHealthAfterOp path from here: every early return between
			// this point and it is on the success branch.
			m = m.maybeStaleLockNotice(msg.err)
			var div engine.CheckoutDivergedError
			// Field-match the typed error against the armed pending checkout so a
			// mismatched-arm dispatch site is structurally unable to show a wrong prompt.
			if pendingCo.remoteRef != "" && errors.As(msg.err, &div) &&
				div.RemoteRef == pendingCo.remoteRef && div.Local == pendingCo.base {
				m.modal = m.checkoutDivergedModal(pendingCo) // its answer dispatches an op here: the queued return waits (a surface)
			}
			m.pendingRemoteTagSet = ""
			m.pendingRemoteTagUnset = ""
			m.pendingRemoteTagAdds = nil
		} else {
			if msg.res.Summary != "" {
				m.statusMsg = m.opStatus(renderSummary(msg.res))
			}
			for _, name := range m.pendingSeqBump {
				_, _ = config.BumpSeq(m.gitCommonDir, name)
			}
			if m.pendingSwitch && msg.res.Path != "" {
				switchTo = msg.res.Path
			}
			chainSwitch = m.pendingSwitchBranch
			if msg.res.Changed {
				if m.pendingScopeClear && (len(m.commitScopeBranches) > 0 || m.commitFilter.filtered()) {
					// The checkout moved HEAD: drop the solo/scope + filter
					// (the reRoot precedent) and re-point the feed BEFORE the
					// source fan-out below, so its srcFeed LoadInitial walks
					// the cleared scope instead of the stale solo.
					m.commitScopeBranches = nil
					m.commitFilter = commitFilterFields{}
					m.feed.SetScope(m.feedScope())
					m.feedScopeApplied = m.feedScopeSig()
				}
				pushTags = m.pendingPushTags
				noticeCfg = m.pendingNoticeConfig
				repairSwitch = m.pendingRepairSwitch
				if m.pendingWorktreeMoveOld != "" {
					// The moved-from path must not linger in the repo switcher's MRU;
					// the destination registers itself on next open (load.go Touches
					// the current worktree), incl. immediately via the chained reRoot.
					_ = repos.Remove(repos.DefaultStatePath(), m.pendingWorktreeMoveOld)
				}
			}
			m = m.applyPendingRemoteTag()
		}
		m.pendingSeqBump = nil
		m.pendingSwitch = false
		m.pendingSwitchBranch = ""            // cleared before the chained op starts, so it cannot re-fire
		m.pendingPushTags = nil               // unconditional; covers both error and success paths
		m.pendingNoticeConfig = nil           // unconditional; covers both error and success paths
		m.pendingRepairSwitch = ""            // unconditional; covers both error and success paths
		m.pendingWorktreeMoveOld = ""         // unconditional; covers both error and success paths
		m.pendingCheckout = pendingCheckout{} // unconditional; only a fresh checkout dispatch re-arms it
		m.pendingScopeClear = false           // unconditional; only a fresh checkout-family dispatch re-arms it
		srcs := m.pendingSources              // nil = all (safe default for any unmapped op)
		m.pendingSources = nil
		driftBranch, driftPaused := m.pendingDriftBranch, m.pendingDriftPaused
		m.pendingDriftBranch = "" // unconditional; only a fresh rebase/merge/pull/ContinueOp dispatch re-arms it
		m.pendingDriftPaused = false
		var driftCmd tea.Cmd
		if msg.err == nil && msg.res.Changed && driftBranch != "" {
			// Detection runs AFTER Execute has released the gate (this handler
			// fires once svc.Execute has already returned), never inside it —
			// the spec's own lock-ordering rule. Changed==false skips an
			// aborted pull/rebase/merge (nothing landed, so no "after" side).
			driftCmd = m.driftCheckCmd(driftBranch, driftPaused, m.noticeGen)
		}
		if switchTo != "" {
			return m.guardedReRoot(switchTo, false, false)
		}
		if repairSwitch != "" {
			// The repair just made this path reachable; the guard re-verifies
			// (offerRepair=false — a repair that somehow didn't take refuses
			// instead of crashing).
			return m.guardedReRoot(repairSwitch, false, false)
		}
		if chainSwitch != "" {
			return m.startOp(engine.SmartSwitch{Branch: chainSwitch})
		}
		if len(pushTags) > 0 {
			m.pendingRemoteTagAdds = pushTags // optimistic: add to remoteTagNames when PushTags succeeds
			return m.startOp(engine.PushTags{Remote: "origin", Names: pushTags})
		}
		if noticeCfg != nil {
			// Chain: the commit-graph write succeeded — now enable auto-refresh.
			return m.startOp(*noticeCfg)
		}
		var healthCmd tea.Cmd
		if m.refreshHealthAfterOp {
			// The commit-graph/config op (incl. its chain) is done — re-read
			// health so the notices and the Settings Commit-graph label reflect
			// the new state instead of inviting a second heavy write.
			m.refreshHealthAfterOp = false
			healthCmd = m.repoHealthCmd(m.noticeGen)
		}
		if m.stashView != nil {
			// A stash op (apply/pop/drop) changed the stash list as well as the
			// working tree — refresh status and the stash list.
			m.stashView.loading = true
			// The list reload is built BEFORE the queued return: it belongs to
			// the worktree the op ran in (stamped for its slot), and after the
			// swap m.stashView is the arriving worktree's — usually none.
			listCmd := m.loadStashListCmd(m.stashView.tag)
			m = m.takeQueuedReturnAfterOp(srcs) // before the refresh marks sources loading; a chain or a prompt holds it (switchRefusal)
			var cmd tea.Cmd
			m, cmd = m.reloadSourcesCmd([]sourceKey{srcStatus}, reloadOpts{manual: true})
			return m, tea.Batch(healthCmd, cmd, listCmd, driftCmd, sendCmd)
		}
		// A job an active process started just returned: let the process advance
		// its state machine (it typically triggers a reload itself). This is the
		// path a ContinueOp dispatched from the conflict process (conflict_
		// process.go's "c") takes — m.proc is still set — so driftCmd rides
		// along here too, or a resume completed through the picker would never
		// check.
		if m.proc != nil {
			m.pendingReturnView = "" // the process goes on in this worktree: the panels stay with it
			pm, pcmd := m.proc.finished(m, msg.res, msg.err)
			return pm, tea.Batch(healthCmd, pcmd, driftCmd, sendCmd)
		}
		// Route op completion through the per-source registry: refresh only the
		// sources the op dirtied (nil pendingSources = all sources, safe default).
		// The PR fetch's follow-up is built BEFORE the queued return, as the
		// stash arm's list reload is: the PR's diff opens in the worktree the
		// fetch ran in (stamped for its slot, applied on return), and its
		// landing clock is that worktree's parked steer.
		var prCmd tea.Cmd
		if prOpen != nil && msg.err == nil {
			prCmd = m.openPRPreviewCmd(*prOpen) // the head is local now: open its diff
			m.restartPRLandingClock(prOpen.Number)
			// Computing the pair's diff is the slow half on a big repository:
			// say so, or the fetch's "done" reads as the end of the story.
			m.statusMsg = i18n.T("opening PR #%d…", prOpen.Number)
		} else if prOpen != nil {
			m, prCmd = m.failPRLanding(prOpen.Number, firstLine(msg.err.Error()))
		}
		if prLink != 0 && msg.err == nil {
			prCmd = tea.Batch(prCmd, m.prLinkCmd(prLink)) // the ref exists now: copy the link
			m.statusMsg = i18n.T("copying the link to PR #%d…", prLink)
		} else if prLink != 0 {
			m.prLinkWait = prLinkWait{} // the fetch failed: its error is on the status line
		}
		var cmd tea.Cmd
		m = m.takeQueuedReturnAfterOp(srcs) // before the refresh marks sources loading; a chain or a prompt holds it (switchRefusal)
		// No hardFeed: an op that adds commits (commit, merge, cherry-pick) should
		// prepend them, not collapse the list back to page 0.
		m, cmd = m.reloadSourcesCmd(sourcesOrAll(srcs), reloadOpts{manual: true})
		if prsReload && msg.err == nil {
			// Batched, never assigned: a search result's fetch arms BOTH the
			// open above and this re-read.
			var listCmd tea.Cmd
			m, listCmd = m.readPRsCmd(context.Background(), false, false)
			prCmd = tea.Batch(prCmd, listCmd)
		}
		prCmd = tea.Batch(prCmd, sendCmd)
		return m, tea.Batch(healthCmd, cmd, driftCmd, prCmd)

	case textTemplatesDataMsg:
		if v := layerOf[*textTemplatesView](m); v != nil {
			v.onData(msg)
		}
		if msg.err != nil {
			m.statusMsg = i18n.T("text templates: %s", msg.err.Error())
		} else if msg.status != "" {
			m.statusMsg = msg.status
		}
		return m, nil

	case textTemplateDraftMsg:
		if msg.err != nil {
			if v := layerOf[*textTemplatesView](m); v != nil {
				v.handingOff = false
			}
			m.statusMsg = i18n.T("text template not saved: %s", msg.err.Error())
			return m, nil
		}
		return m, editTextTemplateCmd(msg)

	case textTemplateEditedMsg:
		data, rerr := os.ReadFile(msg.path)
		removeTempFile(msg.path)
		if v := layerOf[*textTemplatesView](m); v != nil {
			v.handingOff = false
			return v.onEdited(m, msg, data, rerr)
		}
		return m, nil

	case textTemplateSaveFailedMsg:
		if v := layerOf[*textTemplatesView](m); v != nil {
			v.onSaveFailed(msg)
		} else {
			m.statusMsg = i18n.T("text template not saved: %s", msg.err.Error())
		}
		return m, nil

	case textTemplateCopiedMsg:
		v := layerOf[*textTemplatesView](m)
		if v != nil {
			v.copying = false
		}
		if msg.err != nil {
			m.statusMsg = i18n.T("copy failed: %s", msg.err.Error())
			return m, nil
		}
		if v != nil && m.topLayer() == layer(v) {
			m = m.popLayer()
		}
		m.statusMsg = msg.ok
		if msg.seqErr != nil {
			m.statusMsg = i18n.T("copied, but its <seq> counters did not advance: %s", msg.seqErr.Error())
		}
		return m, nil

	case textTemplateRenderedMsg:
		if v := layerOf[*textTemplatesView](m); v != nil {
			v.onRendered(msg)
		}
		return m, nil

	case prefixDataMsg:
		if v := layerOf[*prefixSettingsView](m); v != nil {
			v.loading = false
			if msg.err != nil {
				m.statusMsg = i18n.T("prefixes: %s", msg.err.Error())
			} else {
				v.items = msg.items
				if v.sel >= len(v.items) {
					v.sel = len(v.items) - 1
				}
				if v.sel < 0 {
					v.sel = 0
				}
			}
		}
		return m, nil

	case identityDataMsg:
		if v := layerOf[*identityView](m); v != nil {
			v.loading = false
			if msg.err != nil {
				m.statusMsg = msg.err.Error()
			} else {
				v.id = msg.id
				v.profiles = msg.profiles
				if v.sel >= len(v.profiles) {
					v.sel = 0
				}
			}
		}
		return m, nil

	case stashFilesMsg:
		if m.stashView == nil || m.filesView == nil || msg.tag != m.filesStashTag {
			return m, nil
		}
		if msg.err != nil {
			m.statusMsg = i18n.T("error: %s", msg.err.Error())
			return m, nil
		}
		m.filesHash = msg.sha
		m.filesView.lines = msg.lines
		if m.filesView.sel >= len(msg.lines) {
			m.filesView.sel = 0
		}
		return m, nil

	case stashListMsg:
		if m.stashView == nil || msg.tag != m.stashView.tag {
			return m, nil
		}
		m.stashView.loading = false
		if msg.err != nil {
			m.stashView.err = msg.err
			return m, nil
		}
		m.stashView.entries = msg.entries
		m.stashView.clampSel() // against the `/`-filtered list, not the raw entries
		return m, nil

	case statusRefreshedMsg:
		if msg.staging {
			// The round that set the busy flag is over. An editor exit's
			// re-read (reloadStatusCmd) owns no op: an op started before it
			// landed keeps its flag, or the swap refusal would lift mid-op.
			m.running = false
			m.opName = ""
		}
		if msg.svc != nil && msg.svc != m.svc {
			return m, nil // read through another slot's service (an editor exit's reload, then a swap): not this worktree's
		}
		if msg.err != nil {
			m.statusMsg = friendlyOpError(msg.err)
			return m, nil
		}
		m = m.withStatus(msg.status)
		if msg.summary != "" {
			m.statusMsg = msg.summary
		}
		for _, p := range []panel{panelFiles, panelStaged} {
			if n := m.panelLen(p); n > 0 && m.sel[p] >= n {
				m.sel[p] = n - 1
			}
		}
		// The status change adds/removes WIP pseudo-rows; rebuild the graph so its
		// plane stays the same length as the unified Commits list, and clamp the
		// Commits selection if the list shrank (tree went clean).
		m = m.rebuildCommitGraph()
		if n := m.commitsTotal(); n > 0 && m.sel[panelCommits] >= n {
			m.sel[panelCommits] = n - 1
		}
		// A staging round the diff view started owes that view a re-read
		// (diff_stack_hunks.go); a stack has already reconciled itself above.
		return m.takeHunkReload()

	case stageIgnoredMsg:
		m.running = false
		m.opName = ""
		op := msg.op
		m.modal = &decisionState{
			repo: m.repoTag(),
			req: engine.DecisionRequest{
				ID:      engine.IgnoredPathsDecisionID,
				Prompt:  i18n.T("%s is excluded by a .gitignore rule. Stage anyway?", strings.Join(msg.ignored, ", ")),
				Options: []string{"force-add", "abort"},
			},
			onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
				if opt != "force-add" {
					return m, nil
				}
				m.running = true
				m.statusMsg = i18n.T("working…")
				return m, m.stageForceCmd(op)
			},
		}
		return m, nil

	case editorFinishedMsg:
		if msg.err != nil {
			m.statusMsg = i18n.T("edit: %s", msg.err.Error())
			return m, m.reloadStatusCmd("")
		}
		return m, m.reloadStatusCmd(editedSummary(msg.path))

	case toolReadyMsg:
		if cp, ok := m.proc.(*conflictProcess); ok {
			return cp.toolReady(m, msg)
		}
		// Process gone (shouldn't happen): still clean up, same as the
		// sibling toolFinishedMsg branch below (msg.pending.cleanup now
		// includes the context file).
		if msg.pending != nil {
			for _, f := range msg.pending.cleanup {
				os.Remove(f)
			}
		}
		return m, nil

	case toolFinishedMsg:
		if cp, ok := m.proc.(*conflictProcess); ok {
			return cp.toolFinished(m, msg)
		}
		// Process gone (shouldn't happen): still clean up and resync.
		if msg.script != "" {
			os.Remove(msg.script)
		}
		if msg.pending != nil {
			for _, f := range msg.pending.cleanup {
				os.Remove(f)
			}
		}
		removeOverviewFile(msg.pending)
		return m, m.loadCmd()

	case editorViewMsg:
		if msg.err != nil {
			m.statusMsg = i18n.T("view: %s", msg.err.Error())
			return m, nil
		}
		return m, viewExternalCmd(msg.path, msg.name, msg.line)

	case editorViewFinishedMsg:
		removeTempFile(msg.path)
		if msg.err != nil {
			m.statusMsg = i18n.T("view: %s", msg.err.Error())
			return m, nil
		}
		m.statusMsg = viewedSummary(msg.name)
		return m, nil

	case amendPrefillMsg:
		if msg.svc != nil && msg.svc != m.svc {
			return m, nil // HEAD of a worktree no longer on screen
		}
		if msg.err != nil {
			m.statusMsg = i18n.T("amend: %s", msg.err.Error())
			return m, nil
		}
		title, desc := splitMessage(msg.msg)
		m = m.pushLayer(&commitPopup{title: newTextField(title), desc: newTextField(desc), amend: true})
		return m, nil

	case genSpinMsg:
		return m.tickGenSpinner(msg)

	case reviewTargetReadyMsg:
		if msg.svc != m.svc { // a repo switch during merge-base resolution
			return m, nil
		}
		if msg.err != nil {
			m.statusMsg = i18n.T("review: %s", msg.err.Error())
			return m, nil
		}
		return m.startReview(msg.target)
	case inProgressMsg:
		if cp, ok := m.proc.(*conflictProcess); ok {
			cp.inProgress = msg.op
			// Fully resolved and no merge/rebase still in progress → done.
			if len(cp.files) == 0 && msg.op == "" {
				m.proc = nil
				// The probe is fresher truth than the last status read: without
				// this, an op continued/aborted OUTSIDE gg leaves a stale
				// ⏸-paused notice (and a stale x gate) until the next refresh.
				m.conflict = domain.ConflictState{}
				m.resumePromptShown = false // re-arm: a fresh pause must prompt again
				m.resumePromptDismissed = ""
			}
		}
		return m, nil

	case irebaseLoadedMsg:
		if msg.svc != nil && msg.svc != m.svc {
			return m, nil // the panels swapped while the range loaded: the rebase would run through the other worktree's service
		}
		if msg.err != nil {
			m.statusMsg = i18n.T("interactive rebase: %s", msg.err.Error())
			return m, nil
		}
		if len(msg.commits) == 0 {
			m.statusMsg = i18n.T("interactive rebase: no commits in range")
			return m, nil
		}
		ggBin, err := os.Executable()
		if err != nil {
			m.statusMsg = i18n.T("interactive rebase: %s", err.Error())
			return m, nil
		}
		m = m.pushLayer(newIrebaseEditor(msg.branch, msg.onto, msg.commits, ggBin))
		return m, nil

	case rebaseRangeLoadedMsg:
		if msg.svc != nil && msg.svc != m.svc {
			return m, nil // the panels swapped while the range loaded: the rebase would run through the other worktree's service
		}
		if msg.err != nil {
			m.statusMsg = i18n.T("rebase: %s", msg.err.Error())
			return m, nil
		}
		plan, perr := rebaseplan.BuildSingleEdit(msg.commits, msg.target, msg.edit)
		if perr != nil {
			m.statusMsg = i18n.T("rebase: %s", perr.Error())
			return m, nil
		}
		ggBin, err := os.Executable()
		if err != nil {
			m.statusMsg = i18n.T("rebase: %s", err.Error())
			return m, nil
		}
		return m.startOp(engine.InteractiveRebase{Branch: msg.branch, Onto: msg.onto, Plan: plan, GGBin: ggBin})

	case squashRangeLoadedMsg:
		if msg.svc != nil && msg.svc != m.svc {
			return m, nil // the panels swapped while the range loaded: the rebase would run through the other worktree's service
		}
		if msg.err != nil {
			m.statusMsg = i18n.T("squash: %s", msg.err.Error())
			return m, nil
		}
		plan, perr := rebaseplan.BuildSquash(msg.commits, msg.targets)
		if errors.Is(perr, rebaseplan.ErrNotAdjacent) {
			// Non-adjacent: offer to reorder the commits adjacent, then squash.
			branch, onto := msg.branch, msg.onto
			commits, targets := msg.commits, msg.targets
			m.modal = &decisionState{
				repo: m.repoTag(),
				req: engine.DecisionRequest{
					ID:      "squash-reorder",
					Prompt:  i18n.T("Selected commits aren't adjacent. Reorder them adjacent, then squash?"),
					Options: []string{"Reorder & squash", "Cancel"},
				},
				onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
					if opt != "Reorder & squash" {
						return m, nil
					}
					rp, err := rebaseplan.BuildSquashReorder(commits, targets)
					if err != nil {
						m.statusMsg = i18n.T("squash: %s", err.Error())
						return m, nil
					}
					ggBin, err := os.Executable()
					if err != nil {
						m.statusMsg = i18n.T("squash: %s", err.Error())
						return m, nil
					}
					m.commitCompareSet = nil
					return m.startOp(engine.InteractiveRebase{Branch: branch, Onto: onto, Plan: rp, GGBin: ggBin})
				},
			}
			return m, nil
		}
		if perr != nil {
			// Membership / too-few failures refuse with a note. When the failure is
			// that some marked commits aren't on the current branch, unmark those
			// off-branch rows so the user can retry from a valid selection.
			note := perr.Error()
			if n := m.unmarkOffBranchTargets(msg.commits, msg.targets); n > 0 {
				if n == 1 {
					m.statusMsg = i18n.T("squash: %s; unmarked %d off-branch commit", note, n)
				} else {
					m.statusMsg = i18n.T("squash: %s; unmarked %d off-branch commits", note, n)
				}
				return m, nil
			}
			m.statusMsg = i18n.T("squash: %s", note)
			return m, nil
		}
		ggBin, err := os.Executable()
		if err != nil {
			m.statusMsg = i18n.T("squash: %s", err.Error())
			return m, nil
		}
		m.commitCompareSet = nil // the squash consumes the selection
		return m.startOp(engine.InteractiveRebase{Branch: msg.branch, Onto: msg.onto, Plan: plan, GGBin: ggBin})

	case dropRangeLoadedMsg:
		if msg.svc != nil && msg.svc != m.svc {
			return m, nil // the panels swapped while the range loaded: the rebase would run through the other worktree's service
		}
		if msg.err != nil {
			m.statusMsg = i18n.T("drop: %s", msg.err.Error())
			return m, nil
		}
		plan, perr := rebaseplan.BuildDrop(msg.commits, msg.targets)
		if perr != nil {
			m.statusMsg = i18n.T("drop: %s", perr.Error())
			return m, nil
		}
		ggBin, err := os.Executable()
		if err != nil {
			m.statusMsg = i18n.T("drop: %s", err.Error())
			return m, nil
		}
		m.commitCompareSet = nil // the drop consumes the selection
		return m.startOp(engine.InteractiveRebase{Branch: msg.branch, Onto: msg.onto, Plan: plan, GGBin: ggBin})

	case conflictFileLoadedMsg:
		if msg.svc != nil && msg.svc != m.svc {
			return m, nil // loaded for a worktree no longer on screen
		}
		// In the conflict process, a load failure must return it to Listing (the
		// load is not an op, so no opFinishedMsg would otherwise un-stick Working).
		cp, inProc := m.proc.(*conflictProcess)
		fail := func(reason string) (tea.Model, tea.Cmd) {
			m.statusMsg = reason
			if inProc {
				cp.st = confListing
			}
			return m, nil
		}
		if msg.err != nil {
			return fail(i18n.T("conflict: %s", msg.err.Error()))
		}
		doc, reason := parseConflictDoc(msg.content, msg.markerSize)
		if doc == nil {
			return fail(reason)
		}
		if inProc {
			p := newProcessConflictPicker(msg.path, doc)
			cp.picker = p
			cp.pickPath = msg.path
			cp.st = confPicking
			return m, p.lexCmd(m.svc.Highlighter())
		}
		p := newConflictPicker(msg.path, doc)
		m = m.pushLayer(p)
		return m, p.lexCmd(m.svc.Highlighter())

	case pickerLexedMsg:
		// The lex ran off the UI thread, so its picker may already be gone
		// (esc, an applied resolve, a different file loaded). Apply only while
		// that very picker is still live — the runs describe its document and
		// no other — but "live" means ANYWHERE on the layer stack, not just on
		// top: a help or notice popup opened while the lex ran covers the
		// picker without closing it, and dropping the runs there would leave
		// it plain forever (nothing recomputes them). The conflict process
		// owns its picker off-stack, so it is checked separately. The repaint
		// is layout-stable: a mask never changes a line's text or width, so no
		// scroll offset or cursor position needs adjusting.
		live := m.hasLayer(msg.picker)
		if !live {
			if cp, ok := m.proc.(*conflictProcess); ok && cp.picker == msg.picker {
				live = true
			}
		}
		if !live {
			// Parked with its worktree (a swap during the lex) or displaced
			// under a console: the picker waits in a slot's group and comes
			// back as it is, so the runs go through its pointer now.
			live = m.windowState.holds(msg.picker)
			for _, v := range m.views {
				live = live || v.windows.holds(msg.picker)
			}
		}
		if !live {
			return m, nil
		}
		msg.picker.setSyntax(msg.cur, msg.inc)
		return m, nil

	case stageHunksLoadedMsg:
		if msg.svc != nil && msg.svc != m.svc {
			return m, nil // the panels swapped while the hunks loaded: the picker would stage THIS tree's file of that name
		}
		if msg.err != nil {
			m.statusMsg = i18n.T("stage hunks: %s", msg.err.Error())
			return m, nil
		}
		if textdiff.IsBinary(msg.index) || textdiff.IsBinary(msg.work) {
			m.statusMsg = i18n.T("stage hunks: binary file")
			return m, nil
		}
		doc := hunkpick.FromDiff(msg.index, msg.work)
		doc.StartUntouched() // nothing picked: every hunk stays unstaged
		if len(doc.Blocks()) == 0 {
			m.statusMsg = i18n.T("stage hunks: nothing to stage")
			return m, nil
		}
		p := newStagePicker(msg.path, doc)
		m = m.pushLayer(p)
		return m, p.lexCmd(m.svc.Highlighter())

	case unstageHunksLoadedMsg:
		if msg.svc != nil && msg.svc != m.svc {
			return m, nil
		}
		if msg.err != nil {
			m.statusMsg = i18n.T("unstage hunks: %s", msg.err.Error())
			return m, nil
		}
		if textdiff.IsBinary(msg.index) || textdiff.IsBinary(msg.head) {
			m.statusMsg = i18n.T("unstage hunks: binary file")
			return m, nil
		}
		doc := hunkpick.FromDiff(msg.index, msg.head)
		doc.StartUntouched() // nothing picked: every hunk stays staged
		if len(doc.Blocks()) == 0 {
			m.statusMsg = i18n.T("unstage hunks: nothing to unstage")
			return m, nil
		}
		p := newUnstagePicker(msg.path, doc)
		m = m.pushLayer(p)
		return m, p.lexCmd(m.svc.Highlighter())

	case startAtMsg:
		// applySteer, not steerNavigate: the startup landing must obey the SAME
		// refusals a steered one does — maybeResumePrompt can raise a decision
		// modal in this very tick, and only applySteer runs steerRefusal and
		// steerEnumRefusal. A refusal reaches the status bar through the
		// ID == "" arm of answerSteer.
		return m.applySteer(msg.cmd)
	case memdocInboxMsg:
		return m.onMemdocInbox(msg), nil

	case startAtFailMsg:
		m.statusMsg = i18n.T("error: %s", msg.reason)
		return m, nil
	case linkHistLoadedMsg:
		return m.loadedLinkHist(msg)
	case stashLinkMsg:
		return m.resolvedStashLink(msg)
	case fileLinkCheckedMsg:
		switch {
		case msg.err != nil:
			m.statusMsg = i18n.T("error: %s", msg.err.Error())
		case !msg.present:
			m.statusMsg = i18n.T("%s is not in the working tree", msg.path)
		case msg.changed:
			m.statusMsg = i18n.T("%s on disk differs from this version; no link copied", msg.path)
		default:
			return m, m.copyToClipboardCmd(i18n.T("Copied link: %s", msg.text), msg.text)
		}
		return m, nil
	case clipboardCopiedMsg:
		if msg.err != nil {
			m.statusMsg = i18n.T("copy failed: %s", msg.err.Error())
		} else {
			m.statusMsg = msg.ok
		}
		// The full-screen diff draws no status bar: its own notice box says
		// it. Cut in the MIDDLE — a copied link ends in the line it names.
		if v := m.diffLayer(); v != nil && m.topLayer() == layer(v) {
			w, _ := m.overlayDims()
			m.diffNotice = elideMiddle("▸ "+m.statusMsg, max(w-6, 1))
		}
		m.notifyCopied(m.statusMsg)
		return m, nil
	case contentSavedMsg:
		if msg.err != nil {
			m.statusMsg = i18n.T("error: %s", msg.err.Error())
		} else {
			m.notifySaved(msg.path)
			// A long temp path can itself outrun the one-line bar; statusNeedsFull
			// keeps it recoverable via [E].
			m.statusMsg = i18n.T("saved to %s", msg.path)
		}
		return m, nil
	}
	return m, nil
}

// handleStageKey toggles staging of the selected Status row: stage if the file
// has any unstaged content (untracked, or an unstaged porcelain byte), else
// unstage. Conflicted files are a no-op here (mark-resolved is F4).
func (m Model) handleStageKey() (tea.Model, tea.Cmd) {
	if !m.canStage() {
		return m, nil
	}
	paths, hadConflict := m.stageTargets()
	if len(paths) == 0 {
		if hadConflict {
			m.statusMsg = i18n.T("resolve conflicts first")
		}
		return m, nil
	}
	// Marks are a transient selection consumed by this op; clear them so they do
	// not carry over to the panel the files land in.
	m.fileMarks = nil
	// Direction is the panel: Files stages, Staged unstages.
	// opName stays "" here: the snapshot's running_op is omitted during this
	// instant synchronous stage — never stale, since op completion clears it.
	m.running = true
	m.statusMsg = i18n.T("working…")
	return m, m.stageCmd(engine.Stage{Paths: paths, Unstage: m.focus == panelStaged})
}

// stageTargets resolves what space stages/unstages: the marked file set
// restricted to the focused panel's members when any marks exist, otherwise the
// cursor row. Conflicted (unmerged) files are dropped (they must be resolved
// first); hadConflict reports whether any target was skipped for that reason, so
// an all-conflict selection can explain its no-op. Like discardTargets, this
// reads m.status.Files directly so an active text filter never narrows the set.
func (m Model) stageTargets() (paths []string, hadConflict bool) {
	if len(m.fileMarks) > 0 {
		for i, f := range m.status.Files {
			if !m.fileMarks[f.Path] || !m.memberOf(m.focus, i) {
				continue
			}
			if f.Kind == model.KindUnmerged {
				hadConflict = true
				continue
			}
			paths = append(paths, f.Path)
		}
		return paths, hadConflict
	}
	if bi, ok := m.backingIndex(m.focus); ok {
		f := m.status.Files[bi]
		if f.Kind == model.KindUnmerged {
			return nil, true
		}
		paths = []string{f.Path}
	}
	return paths, hadConflict
}

// discardTargets resolves what d should discard: the marked file set if any,
// otherwise the cursor row. Conflicted (unmerged) files are dropped. Untracked
// paths go to Remove (git clean); every other tracked path goes to Restore
// (git restore --worktree). n is the total number of targeted paths.
func (m Model) discardTargets() (restore, remove []string, n int) {
	var files []model.FileStatus
	if len(m.fileMarks) > 0 {
		for _, f := range m.status.Files {
			if m.fileMarks[f.Path] {
				files = append(files, f)
			}
		}
	} else if bi, ok := m.backingIndex(panelFiles); ok {
		files = []model.FileStatus{m.status.Files[bi]}
	}
	for _, f := range files {
		switch f.Kind {
		case model.KindUnmerged:
			continue
		case model.KindUntracked:
			remove = append(remove, f.Path)
		default:
			restore = append(restore, f.Path)
		}
	}
	return restore, remove, len(restore) + len(remove)
}

// discardPrompt is the confirmation text for a targeted (d) discard.
func discardPrompt(restore, remove []string, n int) string {
	if n == 1 {
		all := append(append([]string{}, restore...), remove...)
		return i18n.T("Discard changes to %s? This cannot be undone.", all[0])
	}
	return i18n.T("Discard changes to %d files? This cannot be undone.", n)
}

// rememberLeftFocus records the focused panel as ←'s return target when it
// is one of the left-column panels. Called before any focus reassignment.
func (m Model) rememberLeftFocus() Model {
	if m.focus != panelCommits {
		m.lastLeftPanel = m.focus
	}
	return m
}

// applyLanguage activates [ui] language, failing soft to English with a
// status notice — a bad code or malformed bundle must never break startup
// (the ValidateToolCommand inert-at-load convention).
func (m Model) applyLanguage() Model {
	if err := i18n.SetLanguage(m.cfg.UI.Language, config.LangDir()); err != nil {
		_ = i18n.SetLanguage("", "")
		m.statusMsg = i18n.T("language %s unavailable — using English (%s)", strconv.Quote(m.cfg.UI.Language), err.Error())
	}
	return m
}

// applyTheme activates [ui] theme from m.cfg, with the matching
// [themes.<name>] table overlaid on top. Unknown names fall back to terminal
// and say so in the status bar; the config value is left as written so the
// user can see and fix it. Invalid override values are skipped and named the
// same way — a typo repaints nothing rather than stopping the TUI — and the
// unknown-name complaint keeps priority when both apply.
//
// Returns tea.ClearScreen only when the RESOLVED theme differs from the one
// already active: a config re-arrival that changes nothing must not flash the
// screen, but a repo switch that changes colours under the same theme name
// (repo A carries [themes.dark], repo B doesn't) must repaint.
func (m Model) applyTheme() (Model, tea.Cmd) {
	prev := activeTheme()
	th, ok := theme.Lookup(m.cfg.UI.Theme)
	if !ok {
		m.statusMsg = i18n.T("theme %q unknown — using terminal (terminal, dark, light)", m.cfg.UI.Theme)
	}
	th, bad := theme.Overlay(th, m.cfg.Themes[th.Name])
	if len(bad) > 0 {
		msg := i18n.T("theme %s: ignored invalid %s", th.Name, strings.Join(bad, ", "))
		if ok {
			m.statusMsg = msg
		} else {
			m.statusMsg += "; " + msg
		}
	}
	setTheme(th)
	if th != prev {
		return m, tea.ClearScreen
	}
	return m, nil
}

// focusOrder is the top-to-bottom sequence of focusable panels: the active
// Branches/Worktrees tab (the inactive one is not focusable), then Files (and
// Staged when it fits), then Commits. tab/shift+tab walk this.
// middleTab is the active middle-slot panel, defaulting to Files when unset.
func (m Model) middleTab() panel {
	if m.activeFilesTab == panelFiles || m.activeFilesTab == panelTags {
		return m.activeFilesTab
	}
	return panelFiles
}

// activateTab switches the left-column slot that owns tab p to p and focuses it,
// re-pinning a maximized column to the now-active tab. It is the single
// activation path shared by ctrl+←/→ cycling and mouse clicks on the tab bar, so
// both keep identical bookkeeping (the top slot also updates lastLeftPanel, the
// ←-return target). A non-tab panel is left unchanged.
func (m Model) activateTab(p panel) Model {
	if p == panelPRs && !m.forgeShown {
		return m // no usable forge: there is no such tab (a steer/click cannot conjure it)
	}
	switch p {
	case panelBranches, panelRemotes, panelWorktrees, panelPreviews, panelPRs:
		m.activeLeftTab = p
		m.focus = p
		m.lastLeftPanel = p
	case panelFiles, panelTags:
		m.activeFilesTab = p
		m.focus = p
	case panelStaged, panelReflog:
		m.activeBottomTab = p
		m.focus = p
	default:
		return m
	}
	if m.leftMaxed { // re-pin the newly shown tab so it stays full-height
		m.leftMax = m.focus
	}
	if m.fullMaxed { // keep fullscreen on the newly shown tab (incl. from Commits)
		m.fullMax = m.focus
	}
	return m
}

// focusCommitsPanel routes deliberate "jump to the Commits panel" actions
// (solo a tag, go to a branch tip, commits touching a file). Plain focus
// assignment would strand focus on a hidden panel while a ctrl+t fullscreen pin
// is active elsewhere, so the pin follows the jump — same re-pin rule as
// activateTab (Commits is a valid fullscreen target). The transfer is
// skipped while a surface (files view/stash list/file preview) suspends the
// pin: that surface's own close path restores its own remembered focus, and
// rewriting the pin now would go live later under a mismatched restore.
// A docked agent console makes the whole call a no-op (see below).
func (m Model) focusCommitsPanel() Model {
	// Every caller means "land the user in the Commits feed". While the stash
	// list covers that column, focusing panelCommits would hand focus (and key
	// routing) to the stash list instead and leave the landed-on row invisible
	// — so close it first; its close path restores lastLeftPanel and any
	// suspended pin, and the assignments below then take over.
	if m.stashView != nil {
		m = m.closeStashView()
	}
	// A docked agent console covers that column too, but it is a peer of the
	// feed, not a view of it: focusing panelCommits would hand the keyboard to
	// the agent window, which only a session row's enter may do. A caller the
	// user asked for the feed (a Branches row's enter, a solo) hides the
	// console before it gets here; for any other (an agent's navigate) focus stays
	// put; the caller has already moved the cursor, so the feed shows the
	// landed-on row once the console closes.
	if m.console != nil {
		return m
	}
	m.focus = panelCommits
	if m.fullMaxed && !m.fullscreenYielded() {
		m.fullMax = panelCommits
	}
	return m
}

// bottomTab is the active bottom-left slot panel, defaulting to Staged when unset.
func (m Model) bottomTab() panel {
	if m.activeBottomTab == panelStaged || m.activeBottomTab == panelReflog {
		return m.activeBottomTab
	}
	return panelStaged
}

// leftColumnPanels returns the left-column panels that exist for the current
// terminal size, independent of any maximize. Staged is present only when the
// normal split is tall enough to show it (the bodyH>=12 branch in layout). It is
// the single source of truth for left-panel reachability and render membership,
// so maximize (which zeroes the non-pinned panels' boxH) can never drop a panel
// out of the tab cycle or leave a degenerate box on screen.
func (m Model) leftColumnPanels() []panel {
	if m.width > 0 && m.width < 40 {
		return nil // narrow: single Commits column, no left column
	}
	ps := []panel{m.activeLeftTab, m.middleTab()}
	bodyH := m.height - 3
	if bodyH < 6 {
		bodyH = 6
	}
	if bodyH >= 12 {
		ps = append(ps, m.bottomTab())
	}
	return ps
}

// canMaximizeLeft reports whether t can pin the focused panel: focus is a small
// left-column panel and no full-screen surface owns the left area. The files
// view replaces the small left panels entirely, so t is inert there; the stash
// view only takes the right column, so Staged stays maximizable.
func (m Model) canMaximizeLeft() bool {
	if m.filesView != nil {
		return false
	}
	return slices.Contains(m.leftColumnPanels(), m.focus)
}

// fullscreenYielded reports whether a surface that needs its own column is
// up (files view, stash list, file preview). While one is, the T pin is
// suspended — layout ignores it and focusCommitsPanel must not transfer it,
// because the surface's close path restores its own remembered focus. A
// docked agent console is NOT such a surface: it occupies the Commits column
// like the commit list and simply hides with it while a left panel is
// fullscreen (the layout deletes the Commits box, so nothing can focus or
// resize it), then comes back when the pin drops. openConsole clears an
// active pin so a freshly shown console is never born hidden.
func (m Model) fullscreenYielded() bool {
	return m.filesView != nil || m.stashView != nil || m.filesPreview != nil
}

// canFullMaximize reports whether ctrl+t can pin the focused panel fullscreen:
// focus is a small left-column panel or Commits, and no surface that needs
// its own column is up (files view owns the left column; stash list and file
// preview own the right one).
func (m Model) canFullMaximize() bool {
	if m.fullscreenYielded() {
		return false
	}
	return m.focus == panelCommits || slices.Contains(m.leftColumnPanels(), m.focus)
}

// fullMaxActive reports whether the T pin is currently driving the layout.
// Same surface-yield rule as canFullMaximize (the pin is suspended, not
// cleared, while such a surface is up) plus the stale-pin guard: a pin that
// fell out of the visible set falls back to the normal split rather than
// blanking the screen. On a narrow (<40) terminal leftColumnPanels() is
// empty, so a left-panel pin deactivates itself there too.
func (m Model) fullMaxActive() bool {
	if !m.fullMaxed || m.fullscreenYielded() {
		return false
	}
	return m.fullMax == panelCommits || slices.Contains(m.leftColumnPanels(), m.fullMax)
}

// reconcileFullscreenFocus re-asserts the fullscreen invariant (focus ==
// fullMax) after a suspending surface goes away. Surfaces restore focus
// from their own memory (filesReturnFocus, lastLeftPanel), which is right
// for the normal split but can point at a panel the resuming pin hides —
// e.g. T on Files → S → focus drifts to a different left panel → esc closes
// the stash list ⇒ without this, fullscreen Files would land focus on a
// hidden panel. Call this at every point that clears the LAST suspending
// surface (i.e. where fullMaxActive() can flip from false to true).
func (m Model) reconcileFullscreenFocus() Model {
	if m.fullMaxActive() {
		m.focus = m.fullMax
	}
	return m
}

func (m Model) focusOrder() []panel {
	// While a panel is fullscreen it is the only target — everything else is
	// hidden. fullMaxActive (not the raw flag) so a stale/yielded pin falls
	// back to the normal order instead of trapping focus on a hidden panel.
	if m.fullMaxActive() {
		return []panel{m.fullMax}
	}
	// While a left panel is maximized, focus collapses to that panel and Commits
	// — the other left panels are hidden, so they must not be tab targets.
	if m.leftMaxed {
		return []panel{m.leftMax, panelCommits}
	}
	order := []panel{m.activeLeftTab, m.middleTab()}
	if slices.Contains(m.leftColumnPanels(), m.bottomTab()) { // dropped on a short terminal
		order = append(order, m.bottomTab())
	}
	return append(order, panelCommits)
}

// nextInOrder returns the panel dir steps from cur within order (wrapping). If
// cur is not in order (e.g. focus left on a now-hidden tab), it returns the
// first entry.
func nextInOrder(order []panel, cur panel, dir int) panel {
	for i, p := range order {
		if p == cur {
			n := len(order)
			return order[((i+dir)%n+n)%n]
		}
	}
	return order[0]
}

// leftReturnTarget is where ← lands: the remembered left panel, except a stale
// pointer at a now-inactive top-slot tab is redirected to the active tab (the
// one actually visible).
func (m Model) leftReturnTarget() panel {
	if m.fullMaxActive() && m.fullMax != panelCommits { // fullscreen: only left target
		return m.fullMax
	}
	if m.leftMaxed { // maximized: the pinned panel is the only left target
		return m.leftMax
	}
	p := m.lastLeftPanel
	if (p == panelBranches || p == panelWorktrees || p == panelRemotes || p == panelPreviews || p == panelPRs) && p != m.activeLeftTab {
		p = m.activeLeftTab
	}
	if m.layout().boxH[p] <= 0 { // hidden (inactive tab, or Staged on a short terminal)
		return panelFiles
	}
	return p
}

// isFilesPanel reports whether p is one of the two working-tree file panels.
func (m Model) isFilesPanel(p panel) bool { return p == panelFiles || p == panelStaged }

// panelLen returns the number of rows in a panel, for selection clamping.
func (m Model) panelLen(p panel) int {
	idx := m.displayIndices(p)
	return len(idx)
}

// commitScopeLabel describes the Commits feed mode for the panel header. Its
// only consumers are the two view.go render sites, both feeding the already-
// translated "Commits (%s)" title (no cache key, comparison, or other
// non-display path reads it) — safe to translate here at the definition
// site. commitFilterChips' compact "path="/"msg="-style chip syntax is left
// untranslated (no bundle already translates similar chip syntax).
func (m Model) commitScopeLabel() string {
	var base string
	switch len(m.commitScopeBranches) {
	case 0:
		base = i18n.T("all")
	case 1:
		base = i18n.T("solo: %s", scopeEntryDisplay(m.commitScopeBranches[0]))
	default:
		base = i18n.T("%d branches", len(m.commitScopeBranches))
	}
	chips := m.commitFilterChips()
	if chips == "" {
		return base
	}
	return base + " · " + chips
}

// commitFilterChips renders the active filter as compact chips, or "" if none.
func (m Model) commitFilterChips() string {
	f := m.commitFilter
	var parts []string
	if len(f.Paths) > 0 {
		parts = append(parts, "path="+f.Paths[0])
	}
	if f.Grep != "" {
		parts = append(parts, "msg="+f.Grep)
	}
	if f.Author != "" {
		parts = append(parts, "@"+f.Author)
	}
	if f.Since != "" {
		parts = append(parts, "since="+f.Since)
	}
	if f.Until != "" {
		parts = append(parts, "until="+f.Until)
	}
	return strings.Join(parts, " ")
}

// graphLayerReset discards the incremental lane fold so the next
// rebuildCommitGraph re-lays from scratch. Call it before rebuilding whenever
// m.commits was REPLACED (a scope reload, a feed re-read, the full load)
// rather than appended: the append fast path keys on (first hash, length, WIP
// count) and cannot tell a same-tip, same-length replacement — e.g. soloing
// the checked-out branch whose own tip is already the newest commit of the
// all-branches walk — from a plain no-op, so it would keep painting the
// previous walk's lanes beside the new rows.
func (m Model) graphLayerReset() Model {
	m.graphLayer = nil
	m.segLayer = nil          // segments ride the same replacement invariant as the lane fold
	m.filterMemo.invalidate() // same undetectable same-length-replacement hole as the graph layer
	return m
}

// rebuildCommitGraph refreshes the cached single-line graph cells for m.commits.
// Paging in older commits is a strict newest→oldest append that leaves the WIP
// prefix and every existing row's lanes unchanged, so this continues the cached
// lane fold (graphLayer) and appends only the new rows — O(new commits), not
// O(total). A detectable non-append change (new HEAD, WIP-count change, or a
// shorter list) fails the invariant and triggers a full re-lay from scratch; a
// same-tip, same-length replacement is NOT detectable here, so callers that
// replace m.commits must graphLayerReset() first (see its doc).
func (m Model) rebuildCommitGraph() Model {
	// Derive the WIP pseudo-rows from the current status first, so the graph plane
	// and every unified length (commitsTotal) stay in lock-step with them.
	m.wipRows = deriveWipRows(m.status)
	wipCount := len(m.wipRows)
	baseHash := ""
	if len(m.commits) > 0 {
		baseHash = m.commits[0].Hash
	}

	// Incremental append fast path.
	if m.graphLayer != nil && m.graphLaidReal > 0 &&
		m.graphWipLaid == wipCount && baseHash == m.graphBaseHash &&
		len(m.commits) >= m.graphLaidReal {
		m = m.rebuildSegments(m.graphLaidReal)
		if !m.identWValid { // a branches change invalidated the ident-width cache
			m.identWCache = m.scanCommitIdentWidth(m.commits)
			m.identWValid = true
		}
		if len(m.commits) == m.graphLaidReal {
			return m.syncCommitsIdx() // nothing new to fold in
		}
		newCommits := m.commits[m.graphLaidReal:]
		// Extend the cached ident width over just the appended page.
		if m.identWCache < commitIdentW {
			if w := m.scanCommitIdentWidth(newCommits); w > m.identWCache {
				m.identWCache = w
			}
		}
		cs := make([]commitgraph.Commit, len(newCommits))
		for i, c := range newCommits {
			cs[i] = commitgraph.Commit{Hash: c.Hash, Parents: c.Parents}
		}
		rows := m.graphLayer.Append(cs)
		if w := m.graphLayer.Width(); w > m.graphWidth {
			// A page widened the plane (rare — lane counts stabilize quickly). Re-fit
			// the existing rows to the new width so all rows stay uniform.
			for i := range m.commitGraphRows {
				m.commitGraphRows[i] = fitGraphCells(m.commitGraphRows[i], w)
			}
			m.graphWidth = w
		}
		for _, r := range rows {
			m.commitGraphRows = append(m.commitGraphRows, fitGraphCells(r.Cells, m.graphWidth))
			m.commitGraphLanes = append(m.commitGraphLanes, r.Lane)
		}
		m.graphLaidReal = len(m.commits)
		m.commitGraphScroll = m.clampScroll(m.commitGraphScroll)
		return m.syncCommitsIdx()
	}

	// Full rebuild: seed a fresh layer with the WIP prefix, then all commits.
	// Synthetic WIP nodes chain Working tree → Staged → HEAD; each parents to the
	// next wip row, the last to HEAD (m.commits[0]); an empty feed leaves the last
	// wip node parentless (a root). The hash is git-invalid (NUL) so a leak fails
	// loudly.
	layer := &commitgraph.Layer{}
	cs := make([]commitgraph.Commit, 0, m.commitsTotal())
	for i, r := range m.wipRows {
		parent := baseHash
		if i+1 < len(m.wipRows) {
			parent = wipSyntheticHash(m.wipRows[i+1])
		}
		var parents []string
		if parent != "" {
			parents = []string{parent}
		}
		cs = append(cs, commitgraph.Commit{Hash: wipSyntheticHash(r), Parents: parents})
	}
	for _, c := range m.commits {
		cs = append(cs, commitgraph.Commit{Hash: c.Hash, Parents: c.Parents})
	}
	rows := layer.Append(cs)
	width := layer.Width()
	m.commitGraphRows = make([]string, len(rows))
	m.commitGraphLanes = make([]int, len(rows))
	for i, r := range rows {
		cells := fitGraphCells(r.Cells, width)
		if i < wipCount { // hollow ◇ node for a pseudo-row, not a real ● commit
			cells = strings.Replace(cells, "●", wipNodeGlyph, 1)
		}
		m.commitGraphRows[i] = cells
		m.commitGraphLanes[i] = r.Lane
	}
	m.graphLayer = layer
	m.segLayer = nil // full re-lay → re-walk segments from scratch too
	m = m.rebuildSegments(0)
	m.graphLaidReal = len(m.commits)
	m.graphWipLaid = wipCount
	m.graphBaseHash = baseHash
	m.graphWidth = width
	m.identWCache = m.scanCommitIdentWidth(m.commits)
	m.identWValid = true
	m.commitGraphScroll = m.clampScroll(m.commitGraphScroll)
	return m.syncCommitsIdx()
}

// syncCommitsIdx keeps the cached identity display-index slice for the Commits
// panel aligned with commitsTotal. Appending identity values into shared backing
// is safe: earlier holders' lengths are unaffected and the values are identical.
func (m Model) syncCommitsIdx() Model {
	total := m.commitsTotal()
	for len(m.commitsIdx) < total {
		m.commitsIdx = append(m.commitsIdx, len(m.commitsIdx))
	}
	if len(m.commitsIdx) > total {
		m.commitsIdx = m.commitsIdx[:total]
	}
	return m
}

// fitGraphCells pads s with spaces to w display columns (runes), or truncates it
// to w. Mirrors the width-fit the commitgraph engine applies uniformly.
func fitGraphCells(s string, w int) string {
	r := []rune(s)
	if len(r) > w {
		return string(r[:w])
	}
	if len(r) == w {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + (w - len(r)))
	b.WriteString(s)
	for i := len(r); i < w; i++ {
		b.WriteByte(' ')
	}
	return b.String()
}

// maybeLoadMoreCommits returns the model plus a cmd to page in more commits when
// the Commits selection nears the end and no commits filter is active; a nil cmd
// (and the model unchanged) otherwise. The feed owns the "is there more / am I
// already loading" decision. When a page is dispatched it sets commitsLoading so
// the Commits title shows the in-flight indicator until commitsPagedMsg arrives.
func (m Model) maybeLoadMoreCommits() (Model, tea.Cmd) {
	if !m.commitPageEligible() {
		return m, nil
	}
	m.commitsLoading = true
	return m, m.loadMoreCmd()
}

// commitPageEligible reports whether a commit page load would currently do work:
// no load already in flight, a feed exists, no commit filter is active/typing,
// and the selection is near the loaded end. commitsLoading is set synchronously
// at dispatch — unlike the feed's async inFlight — so this gate also closes the
// race where two nav keys processed back-to-back both dispatch before the load
// goroutine has started; it clears on the load's completion message
// (commitsPagedMsg / commitsReloadedMsg / the full load), so it cannot stick.
func (m Model) commitPageEligible() bool {
	if m.commitsLoading || m.feed == nil {
		return false
	}
	if m.filterTyping && m.filterPanel == panelCommits {
		return false
	}
	if m.filterActive(panelCommits) {
		return false
	}
	return m.feed.NeedsMore(m.sel[panelCommits])
}

// reRoot points the model at the repository rooted at path and triggers a full
// reload. switchTarget records where a shell should follow on exit (written to
// --cwd-file by cmd/gg). A fresh span ring is used for the new root; the cmd/gg
// panic dump still references the original repo (acceptable for a debug aid).
func (m Model) reRoot(path string) (tea.Model, tea.Cmd) {
	m = m.stopPRPrefetch()             // the old repo's background fetches end here
	removeSnapshotFile(m.snapshotPath) // the old repo's session ends here
	// A parked landing is answered while its inbox is still open: its sender
	// would otherwise wait out its whole wait for a view that never opens.
	m, dropped := m.failPending("the repository changed before the link landed")
	m = m.closeSteerInbox() // …and so does its steering inbox
	m.interrupted = nil     // …and the sends it left half done
	m.steerGen++            // drop the old watcher's in-flight msgs
	// The old repo's PR freshness goes too: a PR #7 there is another PR here.
	m.prSeen, m.prUpdated, m.prOwnSend, m.prRefreshAgain = 0, 0, 0, 0
	m.prOfflineSince, m.prRefreshing = time.Time{}, false
	m.forgeGen++         // a read or send planned there must not land here
	m.keptSendBody = nil // nor its typed body prefill a box here
	// …and its read slot: that read answers into the old generation.
	m.prRevalidateInflight, m.prCommentsInflight = false, false
	m.prReland, m.prRevalidateSkip = nil, 0
	if m.watcher != nil {
		_ = m.watcher.Close()
		m.watcher = nil
	}
	m.watchGen++
	m.watchSupported = false
	closeDocWatch(m.docWatch.w)                         // the old tree's files are not the new one's
	m.docWatch = docWatchState{gen: m.docWatch.gen + 1} // drops a stat round or a build in flight
	m.svc = domain.OpenTUI(path)
	m = m.dropCyclePark() // windows alt+q put aside were the old repository's
	for key, v := range m.views {
		if key != m.viewed { // the viewed one's is the live group, failPending answered it above
			dropped = tea.Batch(dropped, m.failParkedSteer(&v.windows, "the repository changed before the link landed"))
		}
	}
	for _, v := range m.sleepingSlots() { // the other members' slots go with the workspace
		dropped = tea.Batch(dropped, m.failParkedSteer(&v.windows, "the repository changed before the link landed"))
	}
	m.detachShownRoots()                            // …nor its session documents
	m.views = map[model.CheckoutKey]*worktreeView{} // another repository: its worktrees are not these
	m = m.closeMembers()                            // …and a workspace it was a member of is left behind
	m.homeRepoView = nil                            // the new root's slot is seeded by its first load
	m.viewed, m.home, m.pendingReturnView = "", "", ""
	m.workingReviewsGen++ // the old repo's working reviews (Review row, ✎) go
	m = m.withWorkingReviews(nil)
	// Disable the snapshot synchronously (no git subprocess here — reRoot runs
	// on the Update goroutine); snapshotTargetCmd below re-resolves and
	// re-enables it once its two reads land off-thread.
	m.snapshotPath, m.snapshotCommonDir, m.snapshotWorktree, m.lastSnapshot = "", "", "", nil
	m.feed = m.svc.CommitFeed()
	m.switchTarget = path
	m.loading = true
	m.loadStart = time.Now()
	m.ready = false // repo switch blanks until the new repo's first data lands
	// Drop selections from the old repo so the highlight doesn't land on a
	// surprising row in the newly-loaded panels.
	m.sel = map[panel]int{}
	m.branchMarks = nil                   // a mark from the old repo must not re-attach by name in the new one
	m.fileMarks = nil                     // likewise drop Status file-marks from the old repo
	m.previewCompareSet = nil             // same: preview row ids belong to the old repo's store
	m.commitCompareSet = nil              // ◉ marks are repo-scoped: stale keys from the old repo would eat the two space slots and skew Unmark-all counts
	m.commitScopeBranches = nil           // the fresh feed walks all branches; a kept solo/multi scope would leave the ◉ branch marker and "solo:" title pointing at a scope the feed no longer has
	m.commitFilter = commitFilterFields{} // same staleness: the filter is part of the feed scope the new feed doesn't carry
	m.feedScopeApplied = ""               // back to the startup state so the upstream rewalk re-fires for the new repo
	m.filterMemo = &commitFilterMemo{}    // fresh pointer: an in-flight copy from the old repo must not repopulate the new repo's memo
	m.bfMemo = &branchFilterMemos{}       // same, for the branch-filter verdicts
	m.branchFilterSlot = map[panel]int{}  // the active slot is per repo; the new repo's is read back by loadBranchFilterSlots
	m.bfSlotsLoaded = false               // …which re-arms once BOTH the new repo's health probe and its config have landed
	m.bfCfgApplied = false                // branchFilters still holds the OLD repo's rules until dataLoadedMsg recompiles them
	m.stashView = nil                     // the new repo has its own stashes
	m = m.closeFilesView()                // the new repo has a different commit list
	m = m.reconcileFullscreenFocus()      // a resuming pin must not inherit focus from a surface that just closed
	if dv := m.diffLayer(); dv != nil {   // the new repo invalidates any open diff
		m = m.removeLayer(dv)
	}
	if b := layerOf[*sendPanelBody](m); b != nil { // …and the send panel: its candidates are the old repo's
		m = m.removeLayer(b)
	}
	if p := layerOf[*sendPanel](m); p != nil {
		m = m.removeLayer(p)
	}
	m = m.forgetConsoleReturn() // what a console covers is the old repo's too
	m.diffTag = ""
	m.remoteTagNames = nil // tag names from a different repo must not bleed into the new one
	m.pushCheckGen++       // drop any in-flight pre-push tag check from the old repo
	m.remoteTagsGen++      // and any in-flight remote-tag lookup
	m.pickGen++            // drop any in-flight cherry-pick probe from the old repo
	m.entryCompareGen++    // drop any in-flight commit-entry compare resolve from the old repo
	m = m.cleanupPickPatchTemp()
	m.pendingPushTags = nil
	m.pendingRepairSwitch = ""                   // a repo switch must not fire a stale repair chain
	m.pendingWorktreeMoveOld = ""                // a repo switch must not fire a stale move cleanup
	m.pendingGotoTip = ""                        // a repo switch must not fire a stale tip jump
	m.pendingSteer = nil                         // the repo it referred to is gone; its inbox went with it
	m.pendingPROpen = nil                        // a PR fetch's finish must not open the old repo's PR here
	m.pendingPRLink = 0                          // nor copy the old repo's PR link
	m.prLinkWait = prLinkWait{}                  // whose wait marker goes with it
	m.consoleSwitch.armed = true                 // the console keeps only a session the new repo owns
	m.consoleSwitch.gen++                        // a new switch (openTour tells it from one in flight)
	m.consoleSwitch.open = ""                    // a console asked for across an earlier switch is moot
	m.consoleSwitch.start = nil                  // …so is a session to resume there
	m.tour = ""                                  // …and so is a tour
	m.pendingHint = nil                          // ditto: its navigate referred to the old repo
	m.attention = map[attentionKey][]steerMark{} // the marks referred to the old repo's files
	m.pendingCheckout = pendingCheckout{}        // a diverged checkout from the old repo must not prompt in the new one
	m.pendingRemoteTagAdds = nil
	// genGen is intentionally NOT bumped here (unlike pushCheckGen/noticeGen/
	// gitConfigGen above): a commit popup can't be open across a repo switch
	// today — while generating it swallows every key but esc, and reRoot's
	// call sites (repo switcher, worktree switch, etc.) are all
	// keyboard-gated, so no popup survives to receive a stale result. The one
	// non-keyboard site, a switch asked from the hosted web page
	// (onWebSwitchRequest), is refused by steerRefusal while any popup layer
	// — the commit popup included — is open. If a
	// future refactor makes reRoot reachable while a commitPopup layer is
	// open, this assumption must be revisited (genGen would need bumping too,
	// mirroring genCancel's cancel-and-clear above).
	m.resumePromptShown = false // the new repo's paused state (if any) prompts fresh
	m.resumePromptDismissed = ""
	m.notices = nil
	m.driftNotices = nil // the old repo's drift findings are not this repo's business
	m.steerAsk = nil     // a switch answers (or moots) the question
	m.pendingDriftBranch = ""
	m.pendingDriftPaused = false
	m.noticesUnread = false
	m.noticeGen++    // drop any in-flight health read from the old repo
	m.gitConfigGen++ // drop any in-flight git-config explorer read from the old repo
	m.versionsGen++  // drop any in-flight branch-versions popup read from the old repo
	m.noticeSessionDismissed = map[string]bool{}
	m.repoHealthKnown = false
	m = m.dropVerdictsRead()
	m.featureVerdicts, m.verdictsDue = nil, false // the new repo's health asks for its own
	m.toolStatuses = nil                          // re-read for the new repo's config (batched below)
	m.pendingNoticeConfig = nil
	m.refreshHealthAfterOp = false
	m.previews = nil // the old repo's saved previews must not linger in the new one
	// Nor its note counts: the ✎ / ◆ markers, a commit's Reviews rows and the
	// file badges are keyed by sha and path, and two repos can share both.
	// The new repo's are read once its snapshot lands (rerootNotes).
	m.noteCounts = domain.NoteCounts{}
	m.rerootNotes = true
	// The forge belongs to the repository: the new Service probes afresh, and
	// until it answers there is no Pull requests tab to stand on.
	m.forgeShown, m.forgeProvider, m.forgeProbeKicked = false, "", false
	m.prs, m.prsErr, m.prsLoaded, m.prsInflight, m.prsAnswered = nil, "", false, false, false
	m.prsGen++ // drop the old repo's in-flight list read
	if m.activeLeftTab == panelPRs {
		if m.focus == panelPRs {
			m.focus = panelBranches
		}
		m.activeLeftTab = panelBranches
	}
	// Drop every read still in flight for the OLD repo. Without the bump a
	// read chained off repo B's snapshot lands after a switch to repo C and
	// writes B's rows into C's model — and its arrival sets ready = true and
	// recomputes loading, dropping the blank-screen gate set above. Bumping
	// each generation makes the arrival handler's gen check discard them; the
	// in-flight/loading maps start empty so nothing waits on a read that can
	// no longer land.
	if m.srcGen == nil { // defensive: a Model built as a test literal has no maps
		m.srcGen = map[sourceKey]int{}
	}
	for s := sourceKey(0); s < srcCount; s++ {
		m.srcGen[s]++
	}
	m.srcInflight = map[sourceKey]bool{}
	m.srcLoading = map[sourceKey]bool{}
	m.loadGen++
	// No previews read is dispatched here on purpose: loadCmd's Snapshot does
	// not carry previews, so the tab rides on its own source read — but one
	// started HERE would land before the snapshot and its arrival would clear
	// the blank-screen gate set above. The dataLoadedMsg success arm chains it
	// instead, so it can only run once this repo's snapshot is in the model.
	// The hosted web page follows the switch (nil when no page is served).
	return m, tea.Batch(dropped, m.loadCmd(), m.startWatchCmd(m.watchGen), m.repoHealthCmd(m.noticeGen), m.refreshToolStatusesCmd(), snapshotTargetCmd(m.svc), m.webRerootCmd())
}

// View implements tea.Model.
func (m Model) View() string {
	s := st()
	bg, fg := s.frame()
	w, h := m.overlayDims()
	if m.webActive { // before a modal: no key reaches one here, it waits for activation
		block := m.renderBlock()
		if p := m.quitPopupUp(); p != nil {
			block = p.render(m, block)
		}
		return paintFrame(block, w, h, bg, fg)
	}
	if m.modal != nil {
		return paintFrame(m.render(), w, h, bg, fg)
	}
	if m.loading && !m.ready {
		// startup + repo-switch keep the blank screen; a load that hangs
		// offers alt+U (the interface's only way out then).
		line := "gigagit (loading…)"
		if !m.loadStart.IsZero() && time.Since(m.loadStart) >= unlockHintAfterReload {
			line += " · " + i18n.T("[alt+U] unlock")
		}
		return paintFrame(line+"\n", w, h, bg, fg)
	}
	if m.err != nil {
		return paintFrame(i18n.T("error: %s", m.err.Error())+"\n", w, h, bg, fg)
	}
	return paintFrame(m.render(), w, h, bg, fg)
}

var _ tea.Model = Model{}

// abortOption returns "abort" if offered, else "keep" or "cancel", else the last option
// (safe default).
func abortOption(opts []string) string {
	for _, safe := range []string{"abort", "keep", "cancel"} {
		if slices.Contains(opts, safe) {
			return safe
		}
	}
	if len(opts) > 0 {
		return opts[len(opts)-1]
	}
	return ""
}

// confirmSlowOps reports whether slow working-tree ops should pop a yes/no
// confirmation first. On by default; the inverted [ui] disable_slow_op_confirm
// turns it off. m.cfg is the zero Config only before the first load, where the
// zero value (false) also yields confirm-on — the desired default.
func (m Model) confirmSlowOps() bool { return !m.cfg.UI.DisableSlowOpConfirm }

// confirmOp guards a slow working-tree operation behind a yes/no modal whose
// default (highlighted, and so enter) selection is No. y/Y confirm, n/N/esc
// cancel. When confirmation is disabled it launches the op directly.
func (m Model) confirmOp(op engine.Operation, prompt string) (tea.Model, tea.Cmd) {
	if !m.confirmSlowOps() {
		return m.startOp(op)
	}
	return m.mustConfirmOp(op, prompt)
}

// mustConfirmOp is confirmOp WITHOUT the [ui] disable_slow_op_confirm bypass: the
// yes/no modal is always shown. Use for one-key destructive actions that must
// never fire unprompted even for users who have disabled slow-op confirms — e.g.
// the Remotes-menu hard reset to a remote tip, whose engine.Reset Mode:"hard"
// preset also suppresses the engine's own reset modals, leaving this the only
// gate.
func (m Model) mustConfirmOp(op engine.Operation, prompt string) (tea.Model, tea.Cmd) {
	m.modal = &decisionState{
		req: engine.DecisionRequest{
			ID:      "confirm-slow-op",
			Prompt:  prompt,
			Options: []string{"Yes", "No"},
		},
		repo:    m.repoTag(),
		sel:     1, // default highlight = No
		confirm: true,
		onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
			if opt == "Yes" {
				return m.startOp(op)
			}
			return m, nil
		},
	}
	return m, nil
}

// resolveModal answers the active modal with opt, clearing it. Frontend-only
// decisions go through onResolve; engine-driven ones reply over the channel.
func (m Model) resolveModal(opt string) (tea.Model, tea.Cmd) {
	if r := m.modal.onResolve; r != nil {
		m.modal = nil
		return r(m, opt)
	}
	m.modal.reply <- engine.DecisionResponse{Option: opt}
	m.modal = nil
	return m, nil
}

// wheelStep is the configured rows-per-mouse-wheel-tick ([ui] wheel_step),
// defaulting to 3 before the first config load (m.cfg is zero until
// dataLoadedMsg arrives).
func (m Model) wheelStep() int {
	if s := m.cfg.UI.WheelStep; s > 0 {
		return s
	}
	return 3
}

// hscrollStep is the diff scroll-mode horizontal pan distance (columns per
// ←/→), from [ui] hscroll_step; 8 until config loads.
func (m Model) hscrollStep() int {
	if s := m.cfg.UI.HScrollStep; s > 0 {
		return s
	}
	return 8
}
