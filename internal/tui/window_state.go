package tui

import (
	"time"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/model"
)

// windowState is the part of the Model a WORKTREE owns: its window pile
// (full-screen views and centred popups), the files and stash views, the
// preview beside them, what an open diff still owes its reader, the steer
// leftovers waiting on this tree's loads, and the generations that say
// "is this result for the window that is open". The Model embeds it, so
// every reader keeps spelling m.filesView, m.layers, m.diffTag; the slot
// (worktreeView.windows) holds the sleeping copy and switchView swaps the
// two with ONE assignment — a window field is either here, per worktree,
// or on the Model, process-wide. There is no third place.
//
// The checklist for "does a field belong here" is closeFilesView
// (files_view.go): everything it resets is a window field. What stays on
// the Model and why: focus, lastLeftPanel, activeLeftTab and the ctrl+t
// pin (showConsole's Commits-column invariants read them across a swap); eager (it walks the SHARED commit feed);
// startAt* (fires within one Update, never outlives a swap); the modal,
// the process, the console, notices, the action menu and the typing flags
// (the operation's and the keyboard's surfaces, never parked); the slot-
// data generations loadGen/srcGen/watchGen (sleepView bumps them so a
// read for the leaving tree cannot land in the arriving one); the session
// diff preferences (diffPartial, diffLong, diffImgLayout, diffCursor,
// diffStacked); and the commit attention bands (a commit is the repo's —
// the working-file bands travel in workingAttention).
type windowState struct {
	pendingSteer    *pendingSteer   // parked navigate (steer_nav.go); drained by the load it waits on
	pendingHint     *pendingHint    // navigate whose hint (steer_nav.go) is being revealed; drained by bookmarksLoadedMsg/shelfLoadedMsg
	hintGen         int             // generation guard for pendingHint (fix F3): bumped on every stage, stamped into the hint's OWN load so an unrelated bookmark/shelf load in flight can never be mistaken for it
	entryCompareGen int             // drops stale commit-entry compare resolves (the pickGen pattern)
	gitConfigGen    int             // stale-drop guard for explorer row loads
	versionsGen     int             // stale-drop guard for the branch-versions popup's loads
	remoteHeadsGen  int             // stale-drop guard for the remote-heads popup's two reads (its own, not loadGen: a swap bumps loadGen and would strand a parked popup)
	allNotesGen     int             // stale-drop guard for the all-notes overview read (likewise)
	pendingCompare  *pendingCompare // focused file awaiting the compare-mode picker; nil = none
	stashView       *stashView      // stash list in the right column (over Commits); nil = closed
	wtFiles         *worktreeFiles  // F's working-tree mode of the files view (nil otherwise)
	filesFull       bool            // ctrl+t: the files view spans the whole body
	previewFull     bool            // ctrl+t on a focused preview: it spans the whole body
	wtPreviewGen    int             // bumped per cursor move in F's window: drops a superseded preview settle

	filesMode         filesMode              // authoritative source mode (changed/fullTree/compare/stash)
	filesView         *contentPopup          // commit files tree replacing the left column; nil = closed
	filesTitle        string                 // "Files <short-hash> <subject>", updated with the content — rendered/localized display text; NEVER parsed
	filesContext      string                 // diff-view context payload (ref/subject or compare label) mirroring filesTitle's content sans any "Files "/panel framing; the diff view's "@ <context>" header reads THIS, not filesTitle
	filesCommit       model.Commit           // the RESOLVED commit the view is showing (date/author/subject), incl. the ones fetched for a bare sha; backs the date line and filesViewCommit's fallback. Zero UnixTime = unknown: no date line is drawn and no row is spent
	filesHash         string                 // commit the view wants; gates stale async results
	filesLeft         model.Endpoint         // compare mode: older side
	filesRight        model.Endpoint         // compare mode: newer side
	compareTag        string                 // gates stale compareFilesMsg results
	comparePair       *comparePairState      // branch-pair compare extension (origin filter); nil for every other compare
	filesSets         *domain.LinkComparison // link compare: the two file sets, for per-member byte sources; nil for every endpoint compare
	linkCompareWant   string                 // tag of the link compare in flight; "" = none (a stale or cancelled load is dropped)
	filesStashTag     string                 // when the files tree is showing a stash: its ref (gates stash-file loads)
	filesShelfID      string                 // shelf mode: the shelved-commit entry id (gates shelf-file loads, keys member refs)
	filesShelfLabel   string                 // shelf mode: "shelf #<short>" display label for diff contexts
	filesShelfNotes   []domain.ResolvedNote  // shelf mode: the entry's own notes, listed above its members (a Notes section) and read by enter on their rows
	filesReturnFocus  panel                  // panel that opened the files view; esc/l restore focus here (the view itself runs on panelCommits)
	filesReturnLayers []layer                // layer stack parked by a popup that handed off to the files view (handOffToFilesView); esc/l restore it, every other teardown drops it (closeFilesView zeroes it)
	filesTreeFocused  bool                   // true = the tree side owns vertical movement (←/→/tab)
	filesReadInflight bool                   // a per-commit files-view CommitFiles read is outstanding; drop further nav reads until it lands (pure-drop pacing on large repos)
	filesPreview      *openFile              // full-tree mode: the file shown in the right column (nil = none)
	treeSlept         bool                   // full-tree mode: the worktree slept and gave the tree up (sleepFWindow); the kick re-reads it, the answer clears this
	treeKeepPath      string                 // full-tree mode: the path under the cursor when the tree was given up; the re-read lands the cursor on it

	// The open PR view's freshness (pr_revalidate.go, pr_comments.go) is the
	// WINDOW's: it parks with the PR view and another worktree's PR view has
	// its own. The comment reads: one at a time, and when the last one
	// started (the comment poll's own clock).
	prCommentsInflight bool
	prCommentsLast     time.Time
	// prRevalidateInflight: one background "is this PR's head still current?"
	// read per open (pr_revalidate.go). prRevalidateSkip names the PR whose NEXT
	// open is the reopen a revalidation caused — that one must not ask again.
	prRevalidateInflight bool
	prRevalidateSkip     int
	// prRefreshing: the open PR's forge read is in flight ("refreshing…" in
	// its title); prOfflineSince: the last read failed — the title shows how
	// old the cached copy on screen is (zero = online).
	prRefreshing   bool
	prOfflineSince time.Time
	// prUpdated: the PR whose last refresh found new comments or commits
	// (0 = none) — its title says "updated" until a refresh finds nothing.
	prUpdated int
	// prSeen: the PR whose view has had its first refresh — that read only
	// fills the view, so it never says "updated".
	prSeen int
	// prReadSeq counts PR reads as they start (prRevalidatedMsg.seq); a
	// changing send of mine arms prOwnSend (its PR) with prOwnSendSeq (the
	// last read started before it ended): the first read that started after
	// it absorbs its change instead of saying "updated". prRefreshAgain: the
	// PR whose post-send read was dropped (one read at a time), asked again
	// when the running one lands.
	prReadSeq, prOwnSend, prOwnSendSeq, prRefreshAgain int
	// prReland is where the user was when the open PR's head moved: the
	// reopen that follows lands the files cursor (and an open diff, at its
	// line) back there. Consumed by that reopen's file list.
	prReland *prReland

	diffTag    string      // request key of the wanted diff; gates stale async results
	diffNav    diffNavKind // which list the open diff was opened from (Home/End file-stepping)
	diffNotice string      // transient bottom-left diff-view notice (file arrival / no-file); cleared on the next key

	// noteLand parks the landing a }/{ FILE step owes the user: the step opens
	// the next noted file asynchronously, so the note to sit on is not known
	// until that file's notes arrive (notesLoadedMsg). nil = nothing parked.
	noteLand *noteLanding
	// hunkReload parks the re-read a staging round owes a SINGLE-file
	// working-tree diff: a stack reconciles itself on every status write, one
	// file does not (diff_stack_hunks.go). nil = nothing parked.
	hunkReload *hunkReload
	// diffLand parks the LINE a re-opened single diff owes the reader: leaving
	// a stack with S re-opens the file asynchronously, and a fresh view lands
	// on its first change block, not on the line being read. nil = nothing.
	diffLand *lineLanding
	// mdStep is a rendered view owed to the diff a file step (N / P in the
	// view) just sent for: it opens when that load lands (md_step.go).
	mdStep *mdStepWant

	// filesPreviewSet / filesPreviewCounts are the open preview's note scope
	// and its per-path badge counts; nil/empty when the files view is not
	// showing a preview. Stamped onto each diff the view opens.
	filesPreviewSet    *domain.PreviewNoteSet
	filesPreviewCounts map[string]int
	filesPreviewGroups map[string][]string // a PR's per-path note groups: the badges' colour bars
	// filesPreviewReviews are the open preview's (or pair's) AI reviews: the
	// Reviews block on top of its file list. filesPairLabel is an open saved
	// pair's label, kept so a review opened from it can re-open it.
	filesPreviewReviews []domain.ReviewHead
	filesPairLabel      string
	// filesReview is the files view's REVIEW mode (review_view.go): set
	// after the view opens on a structured review; nil otherwise.
	filesReview *reviewViewState
	// filesLandNote is the review whose row the next commit file list puts
	// the cursor on (esc from a review opened from that list); "" = none.
	filesLandNote string
	// filesLandScope is its twin for a Range review row (the scope it names).
	filesLandScope string
	// filesBack is set while a range opened from a commit's Range review row
	// shows: esc returns to that commit's files, the cursor on the row.
	filesBack *scopeBack
	// reviewsFollowGen numbers follow-live list landings: only the latest
	// one's pause reads the commit's reviews (reviewsFollowMsg).
	reviewsFollowGen int
	// reviewOpenGen numbers review opens: a read answers only the loading
	// box of its own open (reviewLoadingPopup).
	reviewOpenGen int

	previewOpen *previewOpenState // the merge preview the compare view is showing; nil = none (pointer: survives the value copy)
	previewGen  int               // files-view generation; gates stale previewOpenMsg results (closeFilesView bumps it)
	layers      *layerStack       // top-of-everything window pile: full-screen surfaces + centered popups; nil/empty = none

	// tour is an agent tour (overview id) to show once this worktree's
	// status has loaded (agent_tours_open.go); "" = none. Parked with the
	// worktree it was asked for: another worktree's status must not show it.
	tour string

	// consoleParked is what a shown console displaced in THIS worktree: the
	// full-screen views it covers (they would draw over it and take the
	// keys), the stash list and the files preview. On the slot, not on the
	// console's return point, so a console's return to another worktree
	// brings back only THAT worktree's own; closeConsole restores the copy
	// of the slot on screen then, and loadView restores a slot's copy when
	// no console shows any more (a queued return). nil = nothing displaced.
	consoleParked *consoleParked

	// cyclePark is this worktree's whole window group put aside by alt+q's
	// plain-worktree stop (worktree_walk.go); the live group is then a
	// fresh one. nil = nothing put aside.
	cyclePark *cyclePark
	// group names this window group for the slot stamp (slotStamp.group):
	// parkCycle gives the fresh group a new one, so an answer is told apart
	// by the group that asked. 0 = a group alt+q never replaced.
	group int

	// workingAttention holds the `gg session highlight` bands on this
	// worktree's WORKING files (attentionKey.commit == "") while the
	// worktree sleeps; saveView moves them out of m.attention and loadView
	// merges them back. A commit's bands stay in m.attention, repo-wide.
	workingAttention map[attentionKey][]steerMark
}

// holds reports whether l waits in this group: on its pile, in the stack a
// popup parked when it handed off to the files view, or displaced by a
// console.
func (w windowState) holds(l layer) bool {
	if w.layers != nil {
		for _, e := range w.layers.entries {
			if e == l {
				return true
			}
		}
	}
	for _, e := range w.filesReturnLayers {
		if e == l {
			return true
		}
	}
	if w.consoleParked != nil {
		for _, e := range w.consoleParked.layers {
			if e == l {
				return true
			}
		}
	}
	return w.cyclePark != nil && w.cyclePark.windows.holds(l)
}

// reparkConsole moves the layers of parked that are on the pile back under
// the console's displaced copy (dispatchParkedAware put them live for one
// dispatch); the others stay live. A pointer receiver: the group is the
// live Model's or a slot's.
func (w *windowState) reparkConsole(parked []layer) {
	if w.layers == nil {
		return
	}
	was := make(map[layer]bool, len(parked))
	for _, l := range parked {
		was[l] = true
	}
	var keep, live []layer
	for _, l := range w.layers.entries {
		if was[l] {
			keep = append(keep, l)
		} else {
			live = append(live, l)
		}
	}
	if w.consoleParked == nil {
		w.consoleParked = &consoleParked{}
	}
	w.consoleParked.layers = keep
	w.layers.entries = live
}

// reparkConsoleViews is reparkConsole for the stash list and the files
// preview a console-parked dispatch put back live: whichever of them is
// still there goes under the console's copy again (a close during the
// handling leaves them live, and the live ones are not these).
func (w *windowState) reparkConsoleViews(stash *stashView, preview *openFile, previewOf *contentPopup) {
	if stash != nil && w.stashView == stash {
		if w.consoleParked == nil {
			w.consoleParked = &consoleParked{}
		}
		w.consoleParked.stashView = stash
		w.stashView = nil
	}
	if preview != nil && w.filesPreview == preview {
		if w.consoleParked == nil {
			w.consoleParked = &consoleParked{}
		}
		w.consoleParked.filesPreview, w.consoleParked.filesView = preview, previewOf
		w.filesPreview = nil
	}
}

// consoleParked is a console's displaced copy of a worktree's windows.
type consoleParked struct {
	layers       []layer
	stashView    *stashView
	filesView    *contentPopup // the files view a preview belongs to
	filesPreview *openFile
}

// fresh is an empty group for a worktree whose windows are dropped
// (dropRecycledWindows): what a new slot gets, with every window
// generation carried past w's — a result still in flight for a dropped
// window, stamped with w's count, must not be accepted by a window opened
// after it that reached the same count.
func (w windowState) fresh() windowState {
	n := windowState{layers: &layerStack{}}
	dst := n.gens()
	for i, g := range w.gens() {
		*dst[i] = *g + 1
	}
	return n
}

// gens are the group's window generations — the counters fresh() carries
// past and unparkCycle reconciles — as pointers into w.
func (w *windowState) gens() []*int {
	return []*int{
		&w.hintGen, &w.entryCompareGen, &w.gitConfigGen, &w.versionsGen,
		&w.remoteHeadsGen, &w.allNotesGen, &w.wtPreviewGen, &w.reviewsFollowGen,
		&w.reviewOpenGen, &w.previewGen, &w.prReadSeq,
	}
}

// sleepFWindow is the one thing a sleeping group gives up: the F window's
// on-disk list and its rendered tree (~100 bytes per path, twice, on a
// million-file tree — not worth keeping six times), and likewise a
// commit's FULL tree (filesModeFullTree: every path at the commit, as
// large). The window, its filter and the path under the cursor stay; the
// kick re-reads the list when the worktree returns (viewKickCmd) and
// wtLoaded / the treeFilesMsg arm put the cursor back.
func (w *windowState) sleepFWindow() {
	if w.filesView == nil {
		return
	}
	if w.filesMode == filesModeFullTree {
		if sel := w.filesView.sel; sel >= 0 && sel < len(w.filesView.visible()) {
			if p := w.filesView.visible()[sel].path; p != "" { // a second sleep while the re-read is in flight sits on the placeholder: the kept path stands
				w.treeKeepPath = p
			}
		}
		w.filesView.lines = []contentLine{{text: i18n.T("(loading…)")}}
		w.filesView.sel = 0
		w.treeSlept = true
		return
	}
	f := w.wtFiles
	if f == nil || w.filesMode != filesModeWorktree {
		return
	}
	if sel := w.filesView.sel; sel >= 0 && sel < len(w.filesView.visible()) {
		if p := w.filesView.visible()[sel].path; p != "" { // likewise
			f.keepPath = p
		}
	}
	f.all, f.untracked, f.letters = nil, nil, nil
	f.loading = true
	f.gen++ // a read in flight now is the old list's
	w.filesView.lines = []contentLine{{text: i18n.T("(loading…)")}}
	w.filesView.sel = 0
}
