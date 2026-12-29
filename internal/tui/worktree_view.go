package tui

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/clock"
	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/repos"
)

// worktreeView is the worktree-scoped part of the Model, remembered per
// worktree of the repository on screen so a switch between them is a copy,
// not a reload. The Model's own fields are the LIVE copy — every reader and
// renderer is untouched — and switchView copies out to the leaving slot
// and in from the arriving one. Worktrees of one repository share
// branches, commits, stashes and tags, so none of those is here; the HEAD
// reflog is each worktree's own (git keeps it under worktrees/<name>/
// logs/HEAD) and lives in the slot.
type worktreeView struct {
	key  model.CheckoutKey // the map key: the path's identity (model.KeyOf)
	path string            // the worktree path as LISTED (`git worktree list`): what reaches disk, git and the screen
	svc  *domain.Service   // rooted at path: every read and op of that tree

	status         model.WorkingTreeStatus
	conflict       domain.ConflictState
	filesIdx       []int
	filesIdxReview []int
	stagedIdx      []int
	selFiles       int
	selStaged      int
	fileMarks      map[string]bool

	workingReviews []domain.WorkingReview
	reflog         []model.ReflogEntry // this worktree's HEAD reflog (per worktree, not the repository's)

	resumePromptDismissed string // Not now for THIS tree's paused op
	resumePromptShown     bool   // the continue/abort prompt fired for THIS tree's paused op (model.go's flag, per slot: a round trip through another tree must not fire it again)

	windows windowState // this worktree's windows while it sleeps (window_state.go): the layer pile, the files/stash views, the steer leftovers, the window gens
	queued  []tea.Msg   // results addressed to this worktree that landed while it slept, oldest first (slot_replay.go); applied on return

	// branch is the branch the worktree list showed checked out here when
	// the slot last left the screen ("" = detached); branchKnown says the
	// list had it. A sleeping worktree listed on ANOTHER branch later was
	// recycled (or checked out from a terminal): its parked windows were
	// opened over a tree that is gone and are dropped (dropRecycledWindows)
	// — a slot is kept by path, and a recycle keeps the path. The branch,
	// not HEAD: a commit an agent makes there moves HEAD and must keep a
	// half-typed box.
	branch      string
	branchKnown bool

	loaded bool // its first status landed (false: the panels are empty, not clean — viewLoading says so)
}

// Generations the handlers key on (loadGen, srcGen, watchGen, docWatch.gen,
// workingReviewsGen) are NOT in the slot: they stay Model-global and only
// ever grow, so a slot can never restore an older one and let a result
// built for another slot land. Watchers are not in the slot either: a
// sleeping slot has none (switchView closes them), the live one rebuilds
// its own on the kick.

// listedWorktree is the Worktrees list's own spelling of the worktree
// path names (by checkout key: a session, a link or the user's cwd may
// spell it in another case on a folding platform), and whether it is
// listed. The listed spelling is the one that reaches disk and git.
func (m Model) listedWorktree(path string) (string, bool) {
	key := model.KeyOf(path)
	for _, w := range m.worktrees {
		if model.KeyOf(w.Path) == key {
			return filepath.Clean(w.Path), true
		}
	}
	return "", false
}

// bareRepository reports whether path is the repository's bare entry of
// the worktree list (a bare main repo with linked worktrees): listed, but
// no working tree — never a slot.
func (m Model) bareRepository(path string) bool {
	key := model.KeyOf(path)
	for _, w := range m.worktrees {
		if w.Bare && model.KeyOf(w.Path) == key {
			return true
		}
	}
	return false
}

// isRepoWorktree reports whether path is a worktree of the repository on
// screen — the only paths a slot may be made for.
func (m Model) isRepoWorktree(path string) bool {
	_, ok := m.listedWorktree(path)
	return ok
}

// viewPath is the on-disk path behind a slot key: the slot's listed
// spelling, else the list's, else "" (not a worktree of this repo).
func (m Model) viewPath(k model.CheckoutKey) string {
	if v := m.views[k]; v != nil {
		return v.path
	}
	for _, w := range m.worktrees {
		if model.KeyOf(w.Path) == k {
			return filepath.Clean(w.Path)
		}
	}
	return ""
}

// ensureView is the slot for path, made on first use with a service rooted
// there. Home is seeded by the first load (dataLoadedMsg), so a caller
// asking for home gets the live slot back.
func (m Model) ensureView(path string) *worktreeView {
	key := model.KeyOf(path)
	if v, ok := m.views[key]; ok {
		return v
	}
	listedPath, listed := m.listedWorktree(path)
	if listed {
		path = listedPath // the service roots at the spelling git lists
	} else {
		path = filepath.Clean(path)
	}
	var svc *domain.Service
	// The sharing base is this REPOSITORY's service: home's slot when it
	// is one of this repository's, else the live member's (a workspace
	// member home is not in).
	home := m.views[m.home]
	if home == nil || home.svc == nil {
		if r := m.liveRepo(); r != nil && r.svc != nil {
			home = &worktreeView{svc: r.svc}
		}
	}
	switch {
	case home != nil && home.svc != nil && listed:
		// The list's path IS the worktree top level: no rev-parse on the
		// Update thread. The repository's caches and state are one set: a
		// diff cached from home is a hit here, the forge is probed once.
		svc = domain.OpenTUISharingRooted(path, home.svc)
	case home != nil && home.svc != nil:
		svc = domain.OpenTUISharing(path, home.svc)
	default:
		svc = domain.OpenTUI(path) // home is seeded by the first load before any slot is made; total anyway
	}
	v := &worktreeView{key: key, path: path, svc: svc}
	v.windows.layers = &layerStack{}   // a fresh slot: an empty pile, as the Model starts with
	applyServicePolicies(v.svc, m.cfg) // the live service's policies (load.go), or an op here would write version refs the config forbids
	m.views[key] = v                   // views is a map (a pointer): the value receiver writes through
	return v
}

// applyServicePolicies gives svc the config's policies — the ones the live
// service gets at load (load.go, source.go): the branch-version policy
// (whether an op writes version refs, their retention), diff colouring,
// EOL-only visibility, the notes cap and the PR cache. Every slot's
// service needs them too: an op launched while another worktree is on
// screen runs through THAT slot's service.
func applyServicePolicies(svc *domain.Service, cfg config.Config) {
	svc.SetShowEOLOnlyChanges(cfg.UI.ShowEOLOnlyChanges)
	svc.SetSyntaxHighlighting(cfg.UI.SyntaxOn())
	svc.SetVersionsPolicy(versionsPolicyFromConfig(cfg))
	svc.SetNotesPolicy(cfg.Notes.MaxAgeDays, cfg.Notes.MaxEntries)
	svc.SetPRCachePolicy(cfg.Forge.CacheMaxAge(), cfg.Forge.PrefetchCount())
}

// applyPoliciesToSlots re-applies m.cfg's policies to the live service and
// every slot's: a config reload or a Settings change reaches all of them,
// not only the worktree on screen.
func (m Model) applyPoliciesToSlots() Model {
	if m.svc != nil {
		applyServicePolicies(m.svc, m.cfg)
	}
	for _, v := range m.views {
		if v.svc != nil && v.svc != m.svc {
			applyServicePolicies(v.svc, m.cfg)
		}
	}
	return m
}

// seedHome makes path gg's own worktree and the viewed one, with the live
// service as its slot — the first load (both startup paths) and the first
// load after a repo switch, which dropped the slots.
func (m Model) seedHome(path string) Model {
	if m.views == nil {
		m.views = map[model.CheckoutKey]*worktreeView{}
	}
	if m.home != "" && m.views[m.viewed] != nil {
		return m
	}
	m.home = model.KeyOf(path)
	m.viewed = m.home
	if listed, ok := m.listedWorktree(path); ok {
		path = listed
	} else {
		path = filepath.Clean(path)
	}
	m.views[m.home] = &worktreeView{key: m.home, path: path, svc: m.svc, loaded: true} // seeded by a load that landed
	m.attachDocs(path)                                                                 // its session documents (the store's signal lists them; a no-op when Run attached already)
	return m.seedHomeRepo(path)                                                        // and the repository slot above it (repo_view.go)
}

// saveView copies the live worktree-scoped fields into the viewed slot.
func (m Model) saveView() Model {
	if m.viewed == "" {
		return m
	}
	v := m.views[m.viewed]
	if v == nil {
		return m
	}
	v.svc = m.svc
	v.status, v.conflict = m.status, m.conflict
	v.filesIdx, v.filesIdxReview, v.stagedIdx = m.filesIdx, m.filesIdxReview, m.stagedIdx
	v.selFiles, v.selStaged = m.sel[panelFiles], m.sel[panelStaged]
	v.fileMarks = m.fileMarks
	v.workingReviews = m.workingReviews
	v.reflog = m.reflog
	v.resumePromptShown = m.resumePromptShown
	v.resumePromptDismissed = m.resumePromptDismissed
	v.branch, v.branchKnown = m.listedBranch(v.path)
	return m
}

// listedBranch is the branch the worktree list shows checked out at path
// ("" when detached) and whether the list has the path at all.
func (m Model) listedBranch(path string) (string, bool) {
	key := model.KeyOf(path)
	for _, w := range m.worktrees {
		if model.KeyOf(w.Path) == key {
			return w.Branch, true
		}
	}
	return "", false
}

// dropRecycledWindows is the worktree-list arrival's check on every
// SLEEPING slot: one the list now shows on another branch than the one it
// slept with was recycled (engine.RecycleWorktree keeps the path) or
// checked out from a terminal. Its parked windows — a commit box, a hunk
// picker, a diff of the old tree — would submit into or describe the new
// one, so they go: the parked navigate is answered first, then the group
// is a fresh one (what loadView gives a new slot, the generations
// carried), the queued results and the file marks with it. The record
// moves to the new branch. A DETACHED listing ("") on either side is no
// recycle: a rebase, a bisect or a checkout --detach in that worktree
// lists it detached and lists its branch again when done — the windows
// stay, and a record taken detached adopts the branch the list shows.
func (m Model) dropRecycledWindows() (Model, tea.Cmd) {
	var cmds []tea.Cmd
	for key, v := range m.views {
		if key == m.viewed {
			continue
		}
		branch, listed := m.listedBranch(v.path)
		if !listed {
			continue
		}
		if !v.branchKnown {
			// No record (a slot never parked, or one re-baselined after its
			// own HEAD-moving op): this list is the baseline.
			v.branch, v.branchKnown = branch, true
			continue
		}
		if branch == v.branch || branch == "" {
			continue
		}
		if v.branch == "" {
			v.branch = branch
			continue
		}
		cmds = append(cmds, m.failParkedSteer(&v.windows, "the worktree was checked out onto another branch"))
		v.windows = v.windows.fresh()
		v.queued = nil
		v.fileMarks = nil
		v.branch = branch
	}
	if len(cmds) == 0 {
		return m, nil
	}
	return m, tea.Batch(cmds...)
}

// parkView is saveView for a worktree that is LEAVING the screen: the
// `gg session highlight` bands on its working files go with it (the same
// path exists in the arriving tree and must not wear them), and its big
// file lists are given up (sleepFWindow — the slot's copy only: the live
// group is about to be replaced). A save in place — a full load
// re-seeding the viewed slot — keeps them live.
func (m Model) parkView() Model {
	m = m.saveView()
	if v := m.views[m.viewed]; v != nil {
		v.windows = m.windowState // the worktree owns its windows: one assignment, nothing filtered (only a LEAVING slot keeps a copy)
		v.windows.workingAttention = takeWorkingAttention(m.attention)
		v.windows.sleepFWindow()
		if p := v.windows.cyclePark; p != nil {
			p.windows.sleepFWindow() // alt+q's plain stop holds the real windows: their big lists go too
		}
	}
	return m
}

// takeWorkingAttention moves the `gg session highlight` bands on WORKING
// files (commit == "") out of attention and returns them: they are the
// leaving tree's (the same path exists in the arriving one); a commit's
// bands are the repository's and stay.
func takeWorkingAttention(attention map[attentionKey][]steerMark) map[attentionKey][]steerMark {
	var working map[attentionKey][]steerMark
	for k, marks := range attention {
		if k.commit != "" {
			continue
		}
		if working == nil {
			working = map[attentionKey][]steerMark{}
		}
		working[k] = marks
		delete(attention, k)
	}
	return working
}

// loadView makes slot v the live one. The open-files registry is already
// keyed per worktree (openFilesReg.byWT) and stays shared.
func (m Model) loadView(v *worktreeView) Model {
	m.viewed = v.key
	m.svc = v.svc
	m.currentWorktree = v.path
	publishedView.Store(v.path) // the session registry says what this TUI shows (another gg's guard)
	if m.feed != nil {
		m.feed.SetService(v.svc) // the shared Commits list walks from the VIEWED tree's HEAD (a detached one's commits); the kick reconciles
	}
	m.windowState = v.windows // its windows, exactly as it left them (a fresh slot: none)
	if m.layers == nil {
		m.layers = &layerStack{}
	}
	m = m.unparkCycle() // windows alt+q's plain stop put aside: a return by any other way shows them

	// A stored overview deleted while the slot slept closes now, while its
	// windows are live — before a console parks them out of closeDoc's reach.
	m = m.closeGoneDocs()
	m.attachDocs(v.path) // its session documents, listed at once (Attach reloads synchronously)
	m = m.syncOverviews()
	// The windows come first: withStatus reconciles an open working-tree
	// stack against the status it is handed, and that stack must be THIS
	// worktree's — over the leaving one's pile it popped the leaving diff.
	m.workingReviews = v.workingReviews // before the rows: withStatus derives the Review row from the reviews
	m = m.withStatus(v.status)          // recomputes the index slices and the status stack
	m.statusCarried = true              // until this visit reads its own
	m.conflict = v.conflict
	m.reflog = v.reflog // its own HEAD reflog (a fresh slot: none until the kick's read)
	m.resumePromptShown = v.resumePromptShown
	m.resumePromptDismissed = v.resumePromptDismissed
	if m.sel == nil {
		m.sel = map[panel]int{}
	}
	m.sel[panelFiles], m.sel[panelStaged] = v.selFiles, v.selStaged
	m.fileMarks = v.fileMarks
	for k, marks := range v.windows.workingAttention {
		if m.attention == nil {
			m.attention = map[attentionKey][]steerMark{}
		}
		m.attention[k] = marks
	}
	m.workingAttention = nil                 // merged back; the live copy is m.attention
	m.replay = append(m.replay, v.queued...) // what landed for it while it slept: the Update tail applies it
	v.queued = nil
	v.windows = windowState{} // the live group is the Model's now; a copy here would keep every window closed from now on alive until the next swap
	if m.console == nil {
		m = m.restoreConsoleParked() // the console that displaced them is gone (a queued return): they are live again
	} else {
		m = m.displaceUnderConsole() // a console shows: the arriving pile goes under it, as a captured one would
	}
	// Always rebuilt: the WIP rows are derived from the status inside it,
	// whether or not a head mark moved (both trees detached, tips off page).
	return m.markHead(m.worktreeBranch(v.path)).rebuildCommitGraph()
}

// worktreeBranch is the branch checked out in the listed worktree at path
// ("" when detached, or not listed).
func (m Model) worktreeBranch(path string) string {
	return m.listedWorktreeAt(path).Branch
}

// listedWorktreeAt is the listed worktree at path (the zero value when it
// is not listed).
func (m Model) listedWorktreeAt(path string) model.Worktree {
	key := model.KeyOf(path)
	for _, w := range m.worktrees {
		if model.KeyOf(w.Path) == key {
			return w
		}
	}
	return model.Worktree{}
}

// syncHeadTracking carries a fresh branch list's ahead/behind for the viewed
// worktree's branch into the header's status, so a moved upstream (a fetch)
// shows there without a working-tree status read — git status is the
// expensive read in a huge repo, the branch list is one for-each-ref. Only
// when both name the same upstream: a list read through another worktree, or
// a status that has not caught up with a switch, leaves the header alone.
func (m Model) syncHeadTracking() Model {
	if m.status.Branch == "" || m.status.Upstream == "" {
		return m
	}
	for _, b := range m.branches {
		if b.Name == m.status.Branch && b.Upstream == m.status.Upstream {
			m.status.Ahead, m.status.Behind = b.Ahead, b.Behind
			return m
		}
	}
	return m
}

// markHead re-marks the shared lists' per-worktree head flags for the
// viewed worktree: Branch.IsHead (the Branches panel's *) and the commit
// feed's local Ref.Head (the *name identity in Commits) came from reads
// rooted at ONE worktree, and the slots share both lists. From the
// worktree list, no git: the swap stays instant. The lists are cloned
// where they change (domain hands out cached slices); the caller rebuilds
// the graph.
func (m Model) markHead(branch string) Model {
	var bs []model.Branch
	for i, b := range m.branches {
		head := branch != "" && b.Name == branch
		if b.IsHead == head {
			continue
		}
		if bs == nil {
			bs = slices.Clone(m.branches)
		}
		bs[i].IsHead = head
	}
	if bs != nil {
		m.branches = bs
		m.bfMemo.invalidate()
	}
	var cs []model.Commit
	for i, c := range m.commits {
		for j, r := range c.Refs {
			head := branch != "" && r.Name == branch
			if r.Kind != model.RefLocal || r.Head == head {
				continue
			}
			if cs == nil {
				cs = slices.Clone(m.commits)
			}
			refs := slices.Clone(cs[i].Refs)
			refs[j].Head = head
			cs[i].Refs = refs
		}
	}
	if cs != nil {
		m.commits = cs // loadView rebuilds the graph
	}
	return m
}

// headMarkedOn reports whether the shared lists already carry the head
// marks markHead(branch) would set — the worktree-list arrival's cheap
// "nothing moved" check before it rebuilds the graph.
func (m Model) headMarkedOn(branch string) bool {
	for _, b := range m.branches {
		if b.IsHead != (branch != "" && b.Name == branch) {
			return false
		}
	}
	for _, c := range m.commits {
		for _, r := range c.Refs {
			if r.Kind == model.RefLocal && r.Head != (branch != "" && r.Name == branch) {
				return false
			}
		}
	}
	return true
}

// homeWorktree is gg's own worktree: home once the slots are seeded, the
// current worktree before (a test literal, the first load).
func (m Model) homeWorktree() string {
	if v := m.homeView(); v != nil {
		return v.path
	}
	return filepath.Clean(m.currentWorktree)
}

// homeSvc is the service of gg's own worktree — what the identity-bound
// pieces (the session snapshot target, the hosted web page) are rooted at,
// whichever slot a console has put on screen. The live service before the
// slots are seeded, and right after a repo switch dropped them.
func (m Model) homeSvc() *domain.Service {
	if v := m.homeView(); v != nil && v.svc != nil {
		return v.svc
	}
	return m.svc
}

// switchView makes path's slot the live one. Same repository only: a path
// that is not one of m.worktrees, one unreachable under this environment's
// notation, or a swap asked while an operation runs is refused with a
// status message. The leaving slot sleeps (its watchers close; a read in
// flight carries the old srcStatus generation and is dropped on arrival).
// The arriving slot is on screen at once — its remembered status, or the
// loading marker until its first read — and viewKick makes the Update tail
// launch its refresh, watcher and docs sync (viewKickCmd).
func (m Model) switchView(path string) (Model, bool) {
	return m.switchViewBy(path, false)
}

// userSwitchView is the user's OWN swap (alt+w, alt+a/alt+t, enter on a
// worktree row): a parkable popup on top (parkableLayer) is parked with
// the worktree's windows instead of refusing.
func (m Model) userSwitchView(path string) (Model, bool) {
	return m.switchViewBy(path, true)
}

// switchViewBy is switchView with the caller's intent: byUser lets a
// parkable popup on top be parked; an agent's swap (a console show, a
// steer ask, a console's return, a gone slot) refuses under any popup.
func (m Model) switchViewBy(path string, byUser bool) (Model, bool) {
	key := model.KeyOf(path)
	if key == m.viewed {
		return m, true
	}
	if m.home == "" {
		// Before the first load seeds the slots (a repo switch in flight)
		// there is nothing to swap from.
		m.statusMsg = i18n.T("the repository is still loading — switch once it is shown")
		return m, false
	}
	listed, ok := m.listedWorktree(path)
	if !ok {
		if r, isMember := m.memberAt(path); isMember && r != m.liveRepo() {
			return m.switchRepo(r, path, byUser) // another member of the workspace: the member swap
		}
		m.statusMsg = i18n.T("%s is not a worktree of this repository", path)
		return m, false
	}
	path = listed // the spelling git lists is what is on disk
	if m.bareRepository(path) {
		m.statusMsg = i18n.T("%s is the bare repository — it has no working tree to show", path)
		return m, false
	}
	if verdict, _ := checkSwitchTarget(guardStat, guardGOOS, path); verdict != switchOK {
		m.statusMsg = i18n.T("cannot switch: %s is not reachable from here", path)
		return m, false
	}
	if why := m.switchRefusalBy(byUser); why != "" {
		m.statusMsg = why
		return m, false
	}
	m = m.parkView()
	m = m.sleepView()
	m = m.loadView(m.ensureView(path))
	m.viewKick = true
	return m, true
}

// switchRefusal is why the panels cannot swap right now, "" when they can:
// an operation running (the op's slot must stay on screen until it ends),
// or a surface that owns the keyboard — a decision, a popup being filled,
// a process, text being typed (steerRefusal's list). A popup opened over
// worktree A submits through m.svc: swapping under it would run its op in
// B. The swaps that are not the user's own key (a console's return, a
// gone slot) queue through pendingReturnView and drain when the surface
// clears (the Update tail).
func (m Model) switchRefusal() string {
	return m.switchRefusalBy(false)
}

// switchRefusalBy is switchRefusal with the caller's intent: for the
// user's own swap, a parkable popup on top is no refusal (it is parked);
// steerRefusal's other answers (typing, a decision, a process) stand.
func (m Model) switchRefusalBy(byUser bool) string {
	switch {
	case !m.opsIdle():
		return i18n.T("an operation is running — switch once it has finished")
	}
	why := m.steerRefusal()
	if why == "" || (byUser && why == refusalWindowOwnsKeyboard && parkableLayer(m.effectiveTop())) {
		return ""
	}
	return i18n.T("cannot switch while a window is open")
}

// viewLoading reports a viewed slot whose first status read has not
// landed: its panels are empty, not clean.
func (m Model) viewLoading() bool {
	v := m.views[m.viewed]
	return v != nil && !v.loaded
}

// markViewLoaded records the live slot's first status arrival.
func (m Model) markViewLoaded() Model {
	if v := m.views[m.viewed]; v != nil {
		v.loaded = true
	}
	return m
}

// sleepView puts the live slot's machinery to rest before another slot is
// loaded: its watchers close, and every generation a result could carry
// moves on, so a full load, status read, reviews read, watcher or docs
// sync launched for the leaving slot cannot land on the arriving one. The
// slot's STATE stays (saveView stored it); switchView and both drop paths
// (abandonGoneView, pruneViews) share this.
func (m Model) sleepView() Model {
	if m.watcher != nil {
		_ = m.watcher.Close()
	}
	closeDocWatch(m.docWatch.w)
	m.watcher, m.watchSupported = nil, false
	m.watchGen++
	m.docWatch = docWatchState{gen: m.docWatch.gen + 1}
	m.loadGen++           // a full load (loadCmd) launched on the old slot cannot land here
	m.srcGen[srcStatus]++ // nor a status read
	m.srcInflight[srcStatus] = false
	m.srcLoading[srcStatus] = false
	m.srcGen[srcNotes]++ // nor the note badges (per checkout)
	m.srcInflight[srcNotes] = false
	m.srcLoading[srcNotes] = false
	m.srcGen[srcFeed]++ // nor a commit walk from the old root (the feed is re-rooted on load)
	m.srcInflight[srcFeed] = false
	m.srcLoading[srcFeed] = false
	m.srcGen[srcReflog]++ // nor the HEAD reflog (per worktree)
	m.srcInflight[srcReflog] = false
	m.srcLoading[srcReflog] = false
	m.workingReviewsGen++ // likewise a reviews read
	// The windows, the parked tour, the parked navigate and the working-file
	// bands are NOT touched: saveView put them in the slot, loadView brings
	// the arriving slot's in. Nothing crosses, nothing is filtered.
	return m
}

// viewKickCmd is the live slot's wake-up: a SILENT status read (a
// background context would be cancelled by a starting op, so it runs on
// context.Background; silent, so it never raises "⏳ reloading…" nor trips
// the action gates — the slot's remembered status stays on screen until
// the fresh one lands, and the next alt+w is never refused), its git
// watcher and its open-files sync. Launched by the Update tail after a
// switchView, which marks the read in flight on the live model first.
func (m Model) viewKickCmd() tea.Cmd {
	read := m.readSourceCmd(context.Background(), srcStatus, reloadOpts{})
	notes := m.readSourceCmd(context.Background(), srcNotes, reloadOpts{})   // the ✎ badges are the checkout's
	feed := m.readSourceCmd(context.Background(), srcFeed, reloadOpts{})     // reconcile: the walk now starts at this tree's HEAD
	reflog := m.readSourceCmd(context.Background(), srcReflog, reloadOpts{}) // the HEAD reflog is this worktree's own
	_, docs := m.syncAgentDocs()
	var files tea.Cmd
	switch {
	case m.inWorktreeFiles() && m.wtFiles.loading:
		files = m.loadLsFilesCmd() // a returned F window gave its list up while sleeping (sleepFWindow)
	case m.inFullTree() && m.treeSlept && m.filesView != nil:
		files = m.loadTreeFilesCmd(m.filesViewCommit()) // likewise a commit's full tree
	}
	return tea.Batch(read, notes, feed, reflog, m.startWatchCmd(m.watchGen), docs, files)
}

// takeQueuedReturn performs the swap a console close, a console SHOW (its
// own worktree) or a gone slot queued while the panels could not swap
// (pendingReturnView). The Update
// tail calls it once switchRefusal clears — so after an op's end only
// when the end dispatched nothing further in that worktree (a chained op
// is running again, a prompt is a surface), and after a staging round or
// a dismissed prompt too. A refusal for another reason drops the queue.
// The op's own slot refreshes on its next kick.
func (m Model) takeQueuedReturn() Model {
	p := m.pendingReturnView
	if p == "" {
		return m
	}
	if m.switchRefusal() != "" {
		return m // still held: the Update tail tries again once the surface or the op clears
	}
	m.pendingReturnView = ""
	path := m.viewPath(p)
	if path == "" || !m.isRepoWorktree(path) {
		if r, mp, ok := m.memberViewPath(p); ok {
			nm, _ := m.switchRepo(r, mp, false) // the return point is another member's worktree
			return nm
		}
		// The slot it named is gone (pruned, removed): home is the fallback.
		if m.viewed == m.home {
			return m
		}
		m.statusMsg = i18n.T("%s is gone — showing %s", shortWorktreeName(string(p)), shortWorktreeName(m.homeWorktree()))
		path = m.homeWorktree()
	}
	m, _ = m.switchView(path)
	return m
}

// memberViewPath finds slot key among the OTHER members of the workspace:
// the member and the on-disk path of that worktree (its slot's spelling,
// else its list's).
func (m Model) memberViewPath(key model.CheckoutKey) (*repoView, string, bool) {
	if m.ws == nil {
		return nil, "", false
	}
	for _, r := range m.ws.members {
		if r == m.liveRepo() || r.missing {
			continue
		}
		if v := r.views[key]; v != nil {
			return r, v.path, true
		}
		for _, w := range r.worktrees {
			if model.KeyOf(w.Path) == key {
				return r, filepath.Clean(w.Path), true
			}
		}
	}
	return nil, "", false
}

// takeQueuedReturnAfterOp is takeQueuedReturn at an op's end, BEFORE the
// op's reload: the leaving slot's branch record (saveView) comes from the
// pre-op worktree list, so after an op whose reload re-reads the LIST
// (srcs names srcWorktrees, or is nil — every source: the switch and
// checkout ops) that arrival would read the op's own checkout as a
// recycle and drop its windows. The slot's record is marked unknown
// instead and dropRecycledWindows takes its baseline from that arrival.
// An op that reads no list (a commit) keeps the record: the branch did
// not change, and an unknown record would wait for a later list — a
// recycle meanwhile would be adopted, not caught.
func (m Model) takeQueuedReturnAfterOp(srcs []sourceKey) Model {
	was := m.viewed
	m = m.takeQueuedReturn()
	if m.viewed == was || srcs != nil && !slices.Contains(srcs, srcWorktrees) {
		return m
	}
	if v := m.views[was]; v != nil {
		v.branchKnown = false
	}
	return m
}

// abandonGoneView is the error arm's check: a read through the viewed
// slot's service failed and its directory is no longer there (the
// worktree was removed under us) — the slot goes, home comes back, its
// list read will say the rest. false when the view is fine.
func (m Model) abandonGoneView() (Model, tea.Cmd, bool) {
	if m.viewed == "" || m.viewed == m.home || guardStat(m.viewPath(m.viewed)) == nil {
		return m, nil, false
	}
	if m.switchRefusal() != "" {
		// A popup over the gone tree is being filled: its submit fails
		// against the missing directory, which is honest; a swap would run
		// it in home. The return home queues for the surface clearing.
		m.pendingReturnView = m.home
		return m, nil, false
	}
	gone := m.viewPath(m.viewed)
	home := m.goneFallbackView(gone)
	if home == nil {
		return m, nil, false
	}
	delete(m.views, m.viewed)
	m.openFiles.drop(gone) // its documents cannot be reloaded from a tree that is gone
	m = m.sleepView()
	m.viewed = "" // the gone slot must not be saved back: its windows and working-file bands die with it
	takeWorkingAttention(m.attention)
	steerCmd := m.failParkedSteer(&m.windowState, "the worktree is gone") // the live group is the gone slot's: what it owes is answered, not lost
	m = m.loadView(home)
	for s := sourceKey(0); s < srcCount; s++ {
		m.srcGen[s]++ // every read launched through the gone service is moot
	}
	m.srcInflight = map[sourceKey]bool{}
	m.srcLoading = map[sourceKey]bool{}
	m.viewKick = true
	m.statusMsg = i18n.T("%s is gone — showing %s", shortWorktreeName(gone), shortWorktreeName(m.currentWorktree))
	return m, steerCmd, true
}

// goneFallbackView is the slot the panels fall back to when the viewed
// worktree is gone: home's, when it lives in the member on screen; else
// (home is in another member of the workspace) the member's main
// checkout, or its first listed non-bare worktree that is still there.
// nil when there is nowhere to go.
func (m Model) goneFallbackView(gone string) *worktreeView {
	if home := m.views[m.home]; home != nil {
		return home
	}
	r := m.liveRepo()
	if r == nil || m.ws == nil {
		return nil
	}
	if r.lastViewed != "" && model.SamePath(r.lastViewed, gone) {
		r.lastViewed = "" // the member's default must not name the dead path
	}
	for _, w := range m.worktrees {
		if w.Bare || model.SamePath(w.Path, gone) || guardStat(w.Path) != nil {
			continue
		}
		return m.ensureMemberView(r, filepath.Clean(w.Path))
	}
	return nil
}

// pruneViews drops the slots of worktrees that left the list (removed,
// recycled, pruned). The viewed one going falls back to home: its
// service would point at a tree that is not there.
func (m Model) pruneViews() (Model, tea.Cmd) {
	m, recycled := m.dropRecycledWindows()
	cmds := []tea.Cmd{recycled} // what the dropped slots still owed: a parked navigate or hint is answered, not lost
	for key, v := range m.views {
		if m.isRepoWorktree(v.path) || key == m.home {
			continue
		}
		if key == m.viewed && m.switchRefusal() != "" {
			// A surface over the gone tree owns the keyboard: the slot stays
			// (its reads fail honestly), the return home queues for the
			// surface clearing — the next list read prunes it then.
			m.pendingReturnView = m.home
			continue
		}
		delete(m.views, key)
		m.openFiles.drop(v.path) // its documents cannot be reloaded from a tree that is gone
		m.detachDocs(v.path)     // its session documents go with it
		if m.pendingReturnView == key {
			m.pendingReturnView = m.home // a return queued to the gone slot goes home instead
		}
		if key == m.viewed {
			gone := v.path
			if home := m.goneFallbackView(gone); home != nil {
				m = m.sleepView()
				m.viewed = "" // the gone slot must not be saved back: its windows and working-file bands die with it
				takeWorkingAttention(m.attention)
				cmds = append(cmds, m.failParkedSteer(&m.windowState, "the worktree is gone")) // the live group is the gone slot's
				m = m.loadView(home)
				m.viewKick = true
			}
			m.statusMsg = i18n.T("%s is gone — showing %s", shortWorktreeName(gone), shortWorktreeName(m.currentWorktree))
			continue
		}
		cmds = append(cmds, m.failParkedSteer(&v.windows, "the worktree is gone"))
	}
	return m, batchLive(cmds)
}

// batchLive is tea.Batch over the non-nil entries, nil when there are none.
func batchLive(cmds []tea.Cmd) tea.Cmd {
	var live []tea.Cmd
	for _, c := range cmds {
		if c != nil {
			live = append(live, c)
		}
	}
	if len(live) == 0 {
		return nil
	}
	return tea.Batch(live...)
}

// adoptView moves gg's identity to the viewed slot — the user's own switch,
// as opposed to a console looking at another worktree. What reRoot does
// for the identity, without the teardown: the exit directory, the session
// registry's worktree, the session snapshot (disabled now, re-resolved off
// thread), the steering inbox (closed for the old worktree, re-homed by
// snapshotTargetMsg → initSteerInbox), the hosted web page. A shown console's return point moves too: a close stays where
// the user asked to be.
func (m Model) adoptView() (Model, tea.Cmd) {
	if m.viewed == "" || m.viewed == m.home {
		return m, nil
	}
	m.home = m.viewed
	home := m.homeWorktree()
	m.switchTarget = home
	m.pendingReturnView = "" // a return queued to the OLD home is moot: the user asked to be here
	publishedWT.Store(home)
	removeSnapshotFile(m.snapshotPath)
	m.snapshotPath, m.snapshotCommonDir, m.snapshotWorktree, m.lastSnapshot = "", "", "", nil
	m = m.closeSteerInbox()
	m.steerGen++
	if m.console != nil && m.console.ret != nil {
		m.console.ret.view = m.home
	}
	m.statusMsg = i18n.T("switched to %s", shortWorktreeName(home))
	return m, tea.Batch(snapshotTargetCmd(m.svc), m.webRerootCmd(), touchRepoMRUCmd(home, m.linkRepoName))
}

// touchRepoMRUCmd records the adopted worktree in the repo switcher's MRU
// off-thread (a reload's loader does this at boot; an in-repo adopt has no
// loader).
func touchRepoMRUCmd(path, remote string) tea.Cmd {
	return func() tea.Msg {
		if sp := repos.DefaultStatePath(); sp != "" {
			_ = repos.Touch(sp, path, remote, clock.Now())
		}
		return nil
	}
}

// cycleWorktrees is alt+w (user ruling 2026-10-14). With an input surface
// on screen — a popup, a decision, text being typed, an editor holding an
// operation's input (altCycleBlocked) — the key never reaches here. Then:
// when the Branches tab is on screen with the keyboard and its cursor on
// the viewed worktree's branch, the panels show the NEXT worktree of the
// Branches tab's order (its sort), past the last one the first — the
// same fast switch alt+a makes for a console's worktree — and the cursor
// moves to that worktree's branch. A look, never an adoption: gg's own
// worktree stays home. Otherwise the press is a FIRST HIT: every window
// closes (a shown console hides — the session keeps running — the diff,
// history, blame, viewer and split views, the files view, the stash list:
// closeWindows) and the Branches tab shows the viewed worktree, cursor on
// its branch, without moving on; the next press moves.
func (m Model) cycleWorktrees() (Model, tea.Cmd) {
	ring := m.worktreeRing() // every member's worktrees, group by group (a workspace), else this repository's
	n := len(ring)
	viewed := m.viewPath(m.viewed)
	at := m.ringIndex(viewed)
	if at < 0 {
		at = n // viewed but unlisted: every stop is a candidate
	}
	if m.altCycleBlocked() {
		return m, nil // an input surface on screen: ignored
	}
	if !m.opsIdle() {
		m.statusMsg = i18n.T("an operation is running — switch once it has finished") // nothing moves, nothing closes
		return m, nil
	}
	if !m.worktreeShownInBranches(viewed) {
		hidden := m.console != nil
		if hidden {
			if m.console.ret != nil {
				m.console.ret.view = m.viewed // hiding is not leaving: a later return point is this worktree
				m.console.ret.focus = panelBranches
			}
			m = m.closeConsole()
		}
		m = m.closeWindows()
		if m.topLayer() != nil {
			return m, nil // a popup was waiting under the windows: it is on screen now, and it keeps the keyboard
		}
		m = m.activateTab(panelBranches).selectWorktreeBranch(viewed)
		switch {
		case hidden && n < 2:
			m.statusMsg = i18n.T("console hidden — this repository has one worktree, alt+w cycles them once there are more")
		case hidden:
			m.statusMsg = i18n.T("console hidden — alt+w again for the next worktree")
		case n < 2:
			m.statusMsg = i18n.T("this repository has one worktree — alt+w cycles them once there are more")
		default:
			m.statusMsg = i18n.T("%s — alt+w again for the next worktree", shortWorktreeName(viewed))
		}
		return m, nil
	}
	m = m.activateTab(panelBranches)
	if n < 2 {
		m.statusMsg = i18n.T("this repository has one worktree — alt+w cycles them once there are more")
		return m, nil
	}
	next, tries := 0, n // viewed but unlisted: every stop is a candidate
	if at < n {
		next, tries = (at+1)%n, n-1
	}
	// A worktree that cannot be reached from here (another environment's
	// notation, a directory gone) is skipped, named, and the ring moves on
	// — refusing it would leave the ring stuck behind it.
	var skipped []string
	for range tries {
		if verdict, _ := checkSwitchTarget(guardStat, guardGOOS, ring[next].path); verdict == switchOK {
			break
		}
		skipped = append(skipped, shortWorktreeName(ring[next].path))
		next = (next + 1) % n
	}
	if len(skipped) == tries {
		m.statusMsg = i18n.T("no other worktree is reachable from here")
		return m, nil
	}
	path := ring[next].path
	nm, ok := m.userSwitchView(path) // another member's stop is the member swap (switchViewBy → switchRepo), still a look
	if !ok {
		return nm, nil
	}
	nm.pendingReturnView = ""
	nm = nm.closeWindows() // the arriving worktree's parked windows: the Branches tab is what alt+w shows
	if nm.topLayer() == nil {
		nm = nm.activateTab(panelBranches)
	}
	nm = nm.selectWorktreeBranch(path)
	if len(skipped) > 0 {
		nm.statusMsg = i18n.T("%s — %d of %d worktrees (skipped %s: not reachable from here)", shortWorktreeName(path), next+1, n, strings.Join(skipped, ", "))
	} else {
		nm.statusMsg = i18n.T("%s — %d of %d worktrees", shortWorktreeName(path), next+1, n)
	}
	return nm, nil
}

// worktreeShownInBranches reports alt+w's "you are here": no window open
// (no console, no layer, no files view, no stash list), the Branches tab on
// screen with the keyboard, and its cursor on path's branch row — or on
// any row when path has none to land on (detached, filtered out).
func (m Model) worktreeShownInBranches(path string) bool {
	return m.topLayer() == nil && m.panelsShowWorktree(path)
}

// panelsShowWorktree is worktreeShownInBranches for the base panels alone,
// whatever layer is over them: what the base footer reads (a layer has its
// own footer, and the help popup must list the base's keys as they were).
func (m Model) panelsShowWorktree(path string) bool {
	if m.console != nil || m.filesView != nil || m.stashView != nil {
		return false
	}
	if m.activeLeftTab != panelBranches || m.focus != panelBranches || m.layout().boxH[panelBranches] <= 0 {
		return false
	}
	di, ok := m.worktreeBranchRow(path)
	return !ok || m.sel[panelBranches] == di
}

// closeWindows closes every window, each as its esc (or its background
// key) would, top down: the diff, history and blame views, the viewer (its
// document stays open in the background, ctrl+\ lists it) and a split
// (its documents likewise), then the files view and the stash list. It
// stops at a layer that is no window — a popup, an editor — which stays
// with everything beneath it.
func (m Model) closeWindows() Model {
	for l := m.topLayer(); l != nil; l = m.topLayer() {
		switch v := l.(type) {
		case *historyView:
			v.stop()
			m = m.popLayer()
		case *diffView, *blameView, *mdDiffLayer:
			m = m.popLayer()
		case *fileViewer:
			if v.openFile != nil {
				m = m.backgroundDoc(v.openFile)
				if m.topLayer() == l {
					m = m.popLayer()
				}
			} else {
				m = m.popLayer()
			}
		case *splitView:
			v.leaveChars()
			v.retire()
			m = m.removeLayer(v)
		default:
			return m
		}
	}
	m.diffTag = ""
	if m.filesView != nil {
		m = m.closeFilesView()
	}
	if m.stashView != nil {
		m = m.closeStashView()
	}
	return m
}

// selectSessionRow puts the Branches cursor on the sub-row of session id
// (under the branch of its worktree) and makes the Branches tab the one
// shown, without moving the keyboard: the walks (alt+a/alt+t/alt+A/alt+T)
// show where the session sits as alt+w shows where the worktree sits. A
// session whose row is not listed (a filter hides its branch, a detached
// worktree) leaves the cursor alone.
func (m Model) selectSessionRow(id domain.SessionID) Model {
	m = m.syncSubRows() // the row is looked up in the live list: the cursors must stand against it too
	m.activeLeftTab, m.lastLeftPanel = panelBranches, panelBranches
	if m.leftMaxed && slices.Contains(m.leftTabs(), m.leftMax) {
		m.leftMax = panelBranches // activateTab's re-pin: a `t`-maximised top-slot tab stays maximised as the shown one
	}
	if m.console != nil && m.console.ret != nil && m.console.ret.fullMaxed && slices.Contains(m.leftTabs(), m.console.ret.fullMax) {
		m.console.ret.fullMax = panelBranches // likewise the ctrl+t pin the console's return point carries
	}
	ents := m.branchEntries()
	for di, u := range m.displayIndices(panelBranches) {
		if u < len(ents) && ents[u].sess == id {
			if m.sel == nil {
				m.sel = map[panel]int{}
			}
			m.sel[panelBranches] = di
			break
		}
	}
	return m
}

// selectWorktreeBranch puts the Branches cursor on the branch a worktree
// has checked out — the row alt+w lands on; a detached or unlisted one
// leaves the cursor alone, as does a filter hiding the row.
func (m Model) selectWorktreeBranch(path string) Model {
	if di, ok := m.worktreeBranchRow(path); ok {
		if m.sel == nil {
			m.sel = map[panel]int{}
		}
		m.sel[panelBranches] = di
	}
	return m
}

// worktreeBranchRow is the Branches display row of path's checked-out
// branch — or the one a paused rebase there rewrites (HeldBranch), or the
// worktree's own row when it is on a detached HEAD — never a sub-row;
// false when it has none shown.
func (m Model) worktreeBranchRow(path string) (int, bool) {
	w := m.listedWorktreeAt(path)
	name := w.HeldBranch()
	if name == "" {
		if w.Path == "" || w.Bare {
			return 0, false
		}
		return m.detachedRowIndex(w.Path) // on a detached HEAD: its own row
	}
	bi := -1
	for i, b := range m.branches {
		if b.Name == name {
			bi = i
			break
		}
	}
	if bi < 0 {
		return 0, false
	}
	ents := m.branchEntries()
	for di, u := range m.displayIndices(panelBranches) {
		if u < len(ents) && ents[u].br == bi && !ents[u].sub() && !ents[u].heading && ents[u].member == m.liveMember() {
			return di, true
		}
	}
	return 0, false
}
