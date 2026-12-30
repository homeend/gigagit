// Package domain is the frontend-facing layer of gg: commands (engine
// operations) run through Execute under a per-repo reservation, and — in
// later stages — queries (snapshot, commit feed) run here too. Frontends
// call domain; nothing above the engine acquires gates or assembles OpDeps
// by hand.
package domain

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/homeend/gigagit/internal/bookmark"
	"github.com/homeend/gigagit/internal/cache"
	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/forge"
	"github.com/homeend/gigagit/internal/git"
	"github.com/homeend/gigagit/internal/gitexec"
	"github.com/homeend/gigagit/internal/linkhist"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/notes"
	"github.com/homeend/gigagit/internal/observ"
	"github.com/homeend/gigagit/internal/prcache"
	"github.com/homeend/gigagit/internal/prefix"
	"github.com/homeend/gigagit/internal/preflight"
	"github.com/homeend/gigagit/internal/profile"
	"github.com/homeend/gigagit/internal/repogate"
	"github.com/homeend/gigagit/internal/savedcompare"
	"github.com/homeend/gigagit/internal/searchhist"
	"github.com/homeend/gigagit/internal/shelf"
	"github.com/homeend/gigagit/internal/texttmpl"
)

// Service couples one repository with its process-wide gate and a singleflight
// group that coalesces concurrent identical queries.
type Service struct {
	repo    *git.Repo
	workdir string // fallback gate key when common-dir resolution fails

	mu           sync.Mutex
	ident        RepoIdent        // EnsureRepoID's settled answer
	gate         *repogate.Gate   // resolved lazily on first Execute or query
	flight       flightGroup      // coalesces concurrent calls sharing a key
	factory      cache.Factory    // vends the diff (and future) caches
	differ       Differ           // memoized production diff engine
	highlighter  *Highlighter     // memoized: the one syntax store every surface lexes through
	shelf        shelf.Store      // lazily resolved; nil disables the shelf
	bookmark     bookmark.Store   // lazily resolved; nil disables bookmarks
	searchhist   searchhist.Store // lazily resolved; nil disables search history
	linkhist     linkhist.Store   // lazily resolved; nil disables copied-link history
	linkHistRoot string           // UseLinkHistDir's per-service override; "" = the defaults

	notes        notes.Store        // lazily resolved; nil disables notes
	notesKey     string             // the resolved store's directory key; "" when injected/overridden
	notesOff     bool               // hard "no store" (the disabled-path test)
	savedCompare savedcompare.Store // lazily resolved; nil disables saved comparisons AND merge previews
	// savedCompareRoot is the per-Service state directory override, set by
	// UsePreviewsDir. It exists alongside the injected STORE because the
	// previews migration needs the DIRECTORY (previews.toml is a sibling of
	// savedcompare.toml there), and a store value cannot be asked where it
	// lives. Tests inject per-Service so they stay parallel; the process-wide
	// PreviewStatePath global remains for the frontends' TestMain seams.
	savedCompareRoot string
	sessRegDir       string      // UseSessionRegistryDir override; "" = SessionRegistryDir()
	noteCounts       *NoteCounts // cached badge counts; nil = cold, invalidated by every mutation
	// previewCounts caches PreviewNoteCounts per (tip, base) pair. It follows
	// BOTH clocks: a new tip is a new key, and every note mutation drops the
	// whole map through invalidateNoteCounts (ruling 7) — counts read the
	// notes store, which the summary cache knows nothing about.
	previewCounts map[string]previewCountEntry
	// prReviewCache holds a PR set's drawn review remarks per tip:base:notesGen.
	prReviewCache map[string]map[string][]ResolvedNote
	// sendIdx memoises, per notes generation, which PRs have stamped items
	// and which local ids exist (settleSends' cheap no-op test).
	sendIdx    *sendIndexT
	sendIdxGen uint64
	// notesGen rises on every count invalidation. NoteCounts computes OUTSIDE
	// the lock, so it stores its result only when the generation it started
	// from is still current — a mutation landing mid-compute would otherwise
	// have its invalidation overwritten by the stale result.
	notesGen uint64

	// notesMaxAgeDays / notesMaxEntries carry [notes] into the store and the
	// sweep. Set by SetNotesPolicy before StartNotesSweep; 0 = the built-in
	// defaults (30 / 2000), <=0 after an explicit set = forever / uncapped.
	notesMaxAgeDays int
	notesMaxEntries int
	notesSweepOnce  sync.Once
	// notesSweepWG / notesSweepRuns exist for the once-semantics test; the
	// production sweep is fire-and-forget (see StartNotesSweep).
	notesSweepWG   sync.WaitGroup
	notesSweepRuns atomic.Int32

	profileGlobal profile.Store // lazily resolved; nil disables profiles
	profileRepo   profile.Store // lazily resolved; nil disables profiles

	prefixGlobal prefix.Store // lazily resolved; nil disables prefixes
	prefixRepo   prefix.Store // lazily resolved; nil disables prefixes

	textGlobal texttmpl.Store // lazily resolved; nil disables text templates
	textRepo   texttmpl.Store // lazily resolved; nil disables text templates

	// repoState is what belongs to the REPOSITORY rather than this worktree:
	// the forge verdict and its caches, the tag cache. One per repository:
	// NewSharing hands a worktree slot's Service the pointer of the Service
	// it shares with, so a forge probe or a tags read through one worktree
	// answers from every other.
	*repoState
	// forgeLocal is THIS Service's instance of the provider the shared
	// verdict names (forgeLocalName), rooted at its own workdir: the
	// worktree that probed may be removed later, and a gh rooted there would
	// fail every later call. Guarded by forgeMu.
	forgeLocal     forge.Provider
	forgeLocalName string

	// preflightMu guards the resolved verdicts. reRoot builds a FRESH Service,
	// so a cached resolution can never outlive the repo it describes. Per
	// Service, NOT in repoState: the legacy review-commands probe reads the
	// asking worktree's committed .gg.toml (review_upgrade.go), which differs
	// by branch — one worktree's verdict is not the other's.
	preflightMu   sync.Mutex
	preflightDone bool
	preflightOut  []preflight.Verdict
	// preflightMarks is the store-format marker map preflightOut was resolved
	// from. Every cached Preflight call re-reads the markers and compares:
	// another gg process sharing this repo can migrate a store underneath a
	// long-lived Service (a `gg mcp` server never re-roots), and the cache
	// must not outlive the state it describes.
	preflightMarks map[string]int
	// gitDirMu guards gitDirPath — this worktree's git dir, resolved once on
	// first use (a repo's git dir never moves during a session; reRoot builds
	// a fresh Service). "" = not yet resolved; a failed resolution retries on
	// the next call. Backs the stat-level paused-op probe in conflictState.
	gitDirMu   sync.Mutex
	gitDirPath string

	// showEOLOnly, when false (the default), hides files whose only unstaged
	// change is line endings (CRLF↔LF) from Status/Snapshot. atomic because the
	// TUI re-applies it from config inside loadCmd on every reload, which races
	// op-triggered status refreshes reading it on another goroutine.
	showEOLOnly atomic.Bool

	// syntaxOff, when false (the zero value, i.e. the default), keeps diff
	// syntax colouring ON. Named so the zero value means "on": the Service is
	// constructed before config loads, and the CLI/web frontends may never
	// call SetSyntaxHighlighting at all, so they must still get colours.
	syntaxOff atomic.Bool

	// versionsPolicy stores the engine.VersionsPolicy injected into every
	// Execute. nil (never set) resolves to the default: enabled, 90 days.
	versionsPolicy atomic.Value
}

// repoState is the repository-scoped half of a Service (see Service.repoState):
// shared by every Service of one repository (NewSharing), private to a
// Service built alone. reRoot builds a FRESH Service with a fresh one, so a
// cached verdict can never outlive the repo it describes. The preflight
// verdicts are NOT here (see Service.preflightMu).
type repoState struct {
	// forgeMu guards forge detection and the known-PR set (forge.go). It is
	// never held across a provider call (the probe is a network round trip and
	// Preflight reads forgeProbe under it), and never while taking preflightMu
	// (Preflight holds preflightMu then takes forgeMu — the reverse deadlocks).
	forgeMu         sync.Mutex
	forgeProviders  []forge.Provider // nil = forgeFactory; tests inject (one instance for every worktree)
	forgeFactory    forgeFactory     // nil = forge.Default; builds the providers rooted at a worktree (tests record the dir)
	forgeRec        observ.Recorder  // the session's span ring, so gh calls reach the operation log; nil for a Service built by New
	forgeProbed     bool
	forgeOptimistic bool           // forgeActive came from the cached listing, not Detect (until a list proves it)
	forgeDistrust   bool           // an optimistic verdict failed this session: always Detect
	forgeProbing    chan struct{}  // non-nil while the one probe is in flight; closed when it lands
	forgeActive     forge.Provider // nil when none is usable
	forgeErr        error
	forgeSeen       map[int]bool               // PR numbers listed open this session
	forgeTerminal   map[int]model.PullRequest  // cached closed/merged/unavailable reads
	forgeComments   map[int]forgeCommentsEntry // PRCommentsRefresh's cache; the note readers never fetch
	forgeSearchLast *PRSearchResult            // PRSearch's last answer (session-only)
	// forgePRCache holds single pull requests (forge_cache.go): an open is served
	// from it and revalidated in the background; an entry nobody used for
	// prCacheIdle is evicted. forgeBase is the base repository, fixed for the
	// session. forgeNow is the cache clock (nil = clock.Now; tests move it).
	forgePRCache map[int]forgePREntry
	forgeBase    *forgeBaseRepo
	forgeNow     func() time.Time
	// onReviewRead sees every Review(id) read (nil = none): a test seam that
	// counts the store reads a listing makes.
	onReviewRead func(id string)
	// forgeGroups is, per PR, forge review id → the local group it was sent
	// from (the colour a sent group keeps).
	forgeGroups map[int]map[string]string
	// prStore is the on-disk PR cache (prcachestore.go); resolved on first
	// use, nil when no state dir resolves. prMaxAge / prPrefetch are
	// [forge] cache_hours / prefetch (SetPRCachePolicy; unset = 8h / 5).
	prStore      *prcache.Store
	prStoreReady bool
	prMaxAge     time.Duration
	prPrefetch   int
	prPolicySet  bool

	// tagsMu guards the fingerprint-validated Tags cache. The full tags read
	// sorts by creatordate, which makes git read every tag object — seconds on
	// a big pack — so tagsCached revalidates with the cheap TagsFingerprint
	// probe instead and re-reads only when the tag ref set actually changed.
	// tagsOK (not a nil check) marks "cached", so a tagless repo caches too.
	tagsMu  sync.Mutex
	tagsFP  string
	tagsVal []model.Tag
	tagsOK  bool
}

func newRepoState() *repoState { return &repoState{} }

// forgeFactory builds the forge providers for a worktree (forge.Default).
type forgeFactory func(workdir string, rec observ.Recorder) []forge.Provider

// SetShowEOLOnlyChanges controls whether a file whose ONLY unstaged change is
// line endings (CRLF↔LF) is surfaced as modified. The default (false) drops
// such files from Status/Snapshot as noise; the TUI sets it from [ui]
// show_eol_only_changes, the CLI keeps it true (raw `git status`).
func (s *Service) SetShowEOLOnlyChanges(show bool) *Service {
	s.showEOLOnly.Store(show)
	return s
}

// SetSyntaxHighlighting turns diff syntax colouring on/off for every later
// Differ call ([ui] diff_syntax). Default on; the differ reads it per call so
// a settings change needs no rebuild. Cache entries are keyed by the flag.
func (s *Service) SetSyntaxHighlighting(on bool) *Service {
	s.syntaxOff.Store(!on)
	return s
}

// syntaxOn reports the current diff-syntax-highlighting setting; the zero
// value of syntaxOff means highlighting is ON.
func (s *Service) syntaxOn() bool { return !s.syntaxOff.Load() }

// SyntaxHighlighting reports the current [ui] diff_syntax setting for the
// frontends that lex content themselves (blame): they gate on the same
// switch as the Differ so one setting governs every coloured surface.
func (s *Service) SyntaxHighlighting() bool { return s.syntaxOn() }

// SetVersionsPolicy overrides the branch-version snapshot policy injected
// into operations (from [versions] config). Unset = enabled, 90 days.
func (s *Service) SetVersionsPolicy(p engine.VersionsPolicy) *Service {
	s.versionsPolicy.Store(p)
	return s
}

// VersionsPolicy is the active branch-version snapshot policy (what the
// next operation on this service honours).
func (s *Service) VersionsPolicy() engine.VersionsPolicy { return s.currentVersionsPolicy() }

// currentVersionsPolicy resolves the active branch-version snapshot policy:
// whatever was last set via SetVersionsPolicy, or the default (enabled, 90
// days) when never set.
func (s *Service) currentVersionsPolicy() engine.VersionsPolicy {
	if v := s.versionsPolicy.Load(); v != nil {
		return v.(engine.VersionsPolicy)
	}
	return engine.VersionsPolicy{Enabled: true, MaxAgeDays: 90}
}

// Open builds a Service rooted at workdir with the standard runner — the
// one place frontends construct the repo stack. It runs exactly one git
// command (rev-parse --show-toplevel, see openWith). The scriptable CLI uses
// this: a real terminal can service an ssh/credential prompt.
func Open(workdir string) *Service {
	return openWith(workdir, false, observ.NewRing(200), nil)
}

// OpenTUI is Open for the interactive TUI: its runner forces ssh BatchMode so an
// ssh host-key/passphrase prompt fails fast instead of hanging the raw-mode UI
// (mirroring the always-on GIT_TERMINAL_PROMPT=0 for HTTPS). Used by the repo
// switcher's reRoot; cmd/gg wires the initial session via OpenTUIWithRing.
func OpenTUI(workdir string) *Service {
	return openWith(workdir, true, observ.NewRing(200), nil)
}

// OpenTUISharing is OpenTUI for a worktree slot of the repository FROM
// serves: its caches and repository state are from's (NewSharing). Its
// gh calls record into from's ring — the session's operation log — not
// into a ring of its own nobody reads.
func OpenTUISharing(workdir string, from *Service) *Service {
	return openWith(workdir, true, observ.NewRing(200), from)
}

// OpenTUISharingRooted is OpenTUISharing for a worktree whose TOP LEVEL
// the caller already knows (an entry of `git worktree list`): it trusts
// root and skips resolveRoot's rev-parse — a slot is made on the TUI's
// Update thread, where a git round trip is a stall.
func OpenTUISharingRooted(root string, from *Service) *Service {
	return openAt(root, true, true, observ.NewRing(200), from)
}

// OpenTUIMemberRooted is OpenTUISharingRooted for ANOTHER repository — a
// workspace member — whose main checkout the caller already knows: it
// shares only what is process-wide (gh calls record into from's ring, the
// session's operation log; the git limiter is one per process anyway) and
// builds its own caches and repository state. A member's forge verdict,
// its pull-request caches (keyed by number), its base repository, its PR
// store and its tag cache are its own: sharing them with home would serve
// home's PR #7 as the member's.
func OpenTUIMemberRooted(root string, from *Service) *Service {
	s := openAt(root, true, true, observ.NewRing(200), nil)
	if from != nil {
		s.forgeRec = from.forgeRec
		s.forgeFactory = from.forgeFactory // the test seam travels; the providers it builds are rooted here
	}
	return s
}

// OpenTUIWithRing is OpenTUI with a caller-supplied span ring: cmd/gg keeps the
// ring (and, via Repo, the repo) so its panic-dump defer can include the
// session's git spans. This keeps the runner stack built in exactly one place —
// any change to the wrapping here reaches both the initial session and reRoot.
func OpenTUIWithRing(workdir string, ring *observ.Ring) *Service {
	return openWith(workdir, true, ring, nil)
}

// openWith builds the runner stack over the resolved worktree root; with a
// FROM the Service shares from's caches and repository state (NewSharing),
// else both are private.
func openWith(workdir string, sshBatch bool, ring *observ.Ring, from *Service) *Service {
	workdir, resolved := resolveRoot(workdir, sshBatch, ring)
	return openAt(workdir, resolved, sshBatch, ring, from)
}

// openAt is openWith after root resolution: resolved says workdir is a
// worktree top level (the repo then skips its own rev-parse for
// working-tree reads).
func openAt(workdir string, resolved, sshBatch bool, ring *observ.Ring, from *Service) *Service {
	er := gitexec.NewExecRunner("git", workdir, ring)
	if sshBatch {
		er = er.WithSSHBatchMode()
	}
	repo := &git.Repo{Runner: gitexec.NewLimitRunner(er)}
	if resolved {
		repo.Root = workdir // known: working-tree reads skip the rev-parse
	}
	s := New(repo)
	s.workdir = workdir
	if from != nil {
		s.factory, s.repoState = from.factory, from.repoState // the shared state keeps ITS recorder: from's ring
		return s
	}
	if ring != nil {
		s.forgeRec = ring // guarded: a nil *Ring in the interface would not be a nil Recorder
	}
	return s
}

// resolveRoot re-roots a workdir that is a SUBDIRECTORY of a worktree onto
// that worktree's top level. Every gg surface speaks worktree-root-relative
// paths (git status --porcelain reports them that way regardless of cwd), so
// a git command run with the subdirectory as its cwd resolves the path gg
// just printed against the wrong base — "src/xxx.txt" staged from src/
// became "src/src/xxx.txt" and failed. Running every invocation at the top
// level makes the paths gg prints the paths gg accepts, and likewise fixes
// the cwd-scoped verbs (ls-files, grep, blame) and the external-tool Dir.
//
// It costs one rev-parse. Anything that is not a worktree subdirectory — a
// plain directory, a bare repo, a deleted cwd — keeps the given workdir, so
// the existing friendly startup errors fire unchanged.
func resolveRoot(workdir string, sshBatch bool, rec observ.Recorder) (string, bool) {
	er := gitexec.NewExecRunner("git", workdir, rec)
	if sshBatch {
		er = er.WithSSHBatchMode()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	top, err := (&git.Repo{Runner: er}).TopLevel(ctx)
	if err != nil || top == "" {
		return workdir, false
	}
	return filepath.FromSlash(top), true
}

// New wraps an existing repo (tests, callers with their own runner wiring).
func New(repo *git.Repo) *Service {
	return &Service{repo: repo, factory: cache.NewFactory(0, 0), repoState: newRepoState()}
}

// NewSharing is New over FROM's caches and repository state: a Service for
// another worktree of the same repository, so a commit diff, a blame, a
// commit's file list, a pair's file set or a preview summary cached
// through one worktree is a hit from the other, and the repository has
// one cache budget however many of its worktrees are open. Every cache
// the factory vends is keyed by content (a full hash, a hash pair, a hash
// + path); a working-tree diff or blame is never cached (Key "" / rev ""),
// so nothing that depends on WHICH worktree asked can enter a shared
// cache. The repoState is shared too (one forge probe, one tag cache per
// repository — neither depends on the asking worktree; the provider each
// Service CALLS is rooted at its own worktree, see forgeLocal). The
// preflight verdicts, the differ and the singleflight stay per Service:
// a preflight probe reads the asking worktree's committed config, the
// differ carries the Service's own options, the flight coalesces
// per-worktree reads (status).
func NewSharing(repo *git.Repo, from *Service) *Service {
	return &Service{repo: repo, factory: from.factory, repoState: from.repoState}
}

// Root is the directory every git invocation of this Service runs in: the
// worktree top level for a Service built by Open/OpenTUI (see resolveRoot),
// the given workdir when that could not be resolved, and "" for a Service
// built by New. Frontends use it to turn a user's cwd-relative pathspec into
// the worktree-root-relative form gg speaks everywhere else; a "" Root means
// "unknown", and the caller must pass the pathspec through untouched.
func (s *Service) Root() string { return s.workdir }

// Repo exposes the underlying repo to the composition root (cmd/gg's
// panic-dump defer) and tests. Not for frontends: reads go through domain
// queries, commands through Execute.
func (s *Service) Repo() *git.Repo { return s.repo }

// Differ returns this Service's diff engine: enhanced (intraline) and cached,
// over the Service's "diff" cache. Built once, lazily, under the Service lock.
func (s *Service) Differ() Differ {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.differ == nil {
		s.differ = NewDiffer(DifferOptions{Enhanced: true, Cached: true, Syntax: s.syntaxOn, Highlighter: s.highlighterLocked()}, s.factory.Cache("diff"))
	}
	return s.differ
}

// Highlighter returns this Service's syntax colouring door, shared with its
// Differ: one content-keyed store (cache "syntax-runs") for every surface
// that shows a file, behind the Service's [ui] diff_syntax switch. A nil
// Service (a bare test Model) answers nil: every Highlighter method treats
// that as highlighting off.
func (s *Service) Highlighter() *Highlighter {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.highlighterLocked()
}

func (s *Service) highlighterLocked() *Highlighter {
	if s.highlighter == nil {
		s.highlighter = NewHighlighter(s.syntaxOn, s.factory.Cache("syntax-runs"))
	}
	return s.highlighter
}

// gateFor resolves (once) the gate for this repo, keyed by the git common
// dir so all linked worktrees share one gate. A repo whose common dir
// cannot be resolved falls back to the workdir (or a per-Service key) —
// sound for everything except cross-worktree races in a broken repo, where
// the verb error surfaces anyway.
func (s *Service) gateFor(ctx context.Context) *repogate.Gate {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gate != nil {
		return s.gate
	}
	key := ""
	if cd, err := s.repo.GitCommonDir(ctx); err == nil {
		key = strings.TrimSpace(cd)
	}
	if key == "" {
		key = s.workdir
	}
	if key == "" {
		key = fmt.Sprintf("repo-%p", s.repo)
	}
	s.gate = repogate.For(key)
	return s.gate
}

// lockModer is implemented by operations that need less than the exclusive
// default (e.g. a background pull that only moves refs).
type lockModer interface{ LockMode() repogate.Mode }

// Execute runs one command under its gate reservation: acquire (honoring
// ctx while queued), run the op with fully assembled OpDeps, release, and
// emit the "op <Name>" span. Execute is synchronous; frontends keep their
// own goroutine and event-pumping structure around it.
//
// Anything that needs more than a read first cancels an unattended fetch of
// this repository (FetchUnattended): a fetch nobody asked for never makes an
// operation wait.
func (s *Service) Execute(ctx context.Context, op engine.Operation,
	events chan<- engine.Event, dec engine.Decider) (engine.Result, error) {
	return s.execute(ctx, op, events, dec, false)
}

// execute is Execute; unattended is the unattended fetch itself: it must not
// cancel its own registration, and it never QUEUES for the repository — a
// queued writer stalls every later read behind it, so it is granted at once
// or refused (errRepoBusy).
func (s *Service) execute(ctx context.Context, op engine.Operation,
	events chan<- engine.Event, dec engine.Decider, unattended bool) (engine.Result, error) {
	mode := repogate.TreeWrite
	if lm, ok := op.(lockModer); ok {
		mode = lm.LockMode()
	}
	label := "op " + engine.OpName(op)
	// The branch-version WRITER is gated on preflight as well as config: a
	// user who chose Skip on a repairable versions store (or an older build
	// opening a store a newer gg wrote) must not have the next operation
	// write a version ref and stamp a marker over it. Computed locally — the
	// STORED policy stays config-only, so a transient preflight probe failure
	// never becomes a sticky "versions off".
	//
	// Resolved BEFORE the reservation is acquired, and it must stay that way:
	// Preflight shells out (a marker for-each-ref on every call, plus the
	// version/data probes when it re-resolves), and no git subprocess may
	// extend an exclusive hold on the repo gate. The && also short-circuits,
	// so a config-disabled policy probes nothing at all. Nothing inside
	// op.Run calls Preflight, so the gate never sees a probe.
	//
	// An index-only op (staging) never moves a ref, so it never records a
	// version: it skips the probe outright — on a slow filesystem that probe
	// is a git process per staging action.
	versions := s.currentVersionsPolicy()
	if _, indexOnly := op.(interface{ IndexOnly() }); indexOnly {
		versions.Enabled = false
	}
	versions.Enabled = versions.Enabled && s.FeatureEnabled(ctx, FeatureVersions)
	versions.Format = VersionsFormat

	// A CaptureTask runs an external AI agent for minutes. Its hold is
	// long-lived: nobody queues behind it — an op that needs more than its
	// Read allows is refused at once with a *repogate.BusyError naming it,
	// which frontends turn into "X is running" (the TUI: a notice modal).
	gate := s.gateFor(ctx)
	var res *repogate.Reservation
	if unattended {
		got, ok := gate.TryAcquire(mode, label)
		if !ok {
			return engine.Result{}, errRepoBusy
		}
		res = got
	} else {
		if mode != repogate.Read {
			yieldUnattendedFetch(gate)
		}
		acquire := gate.Acquire
		if _, long := op.(engine.CaptureTask); long {
			acquire = gate.AcquireLong
		}
		got, err := acquire(ctx, mode, label)
		if err != nil {
			return engine.Result{}, err
		}
		res = got
	}
	// A failed Escalate releases without re-acquiring, so the reservation
	// may already be gone by the time the op returns.
	defer func() {
		if !res.Released() {
			res.Release()
		}
	}()

	opStart := time.Now()
	// Emit a start marker BEFORE running, so the operation log captures an op that
	// hangs or runs slowly — the completion span below is only written once Run
	// returns, which never happens for a stuck op (the case this log exists for).
	// A started line with no matching completion is exactly the trace wanted.
	observ.EmitSpan(observ.Span{Name: label + " started", Start: opStart})
	out, opErr := op.Run(ctx, engine.OpDeps{
		Repo:   s.repo,
		RepoAt: func(dir string) engine.GitOps { return s.repo.InDir(dir) },
		// The op holds this Service's reservation: shelveStagedIn reads through
		// the InDir repo directly, never through a (gated) domain query.
		ShelveStaged: s.shelveStagedIn,
		// Ungated reads: the op holds the reservation (see ShelveStaged).
		Guards:   s.GuardReport,
		Events:   events,
		Decider:  dec,
		Escalate: res.Escalate,
		Versions: versions,
	})
	span := observ.Span{Name: label, Start: opStart, Duration: time.Since(opStart)}
	if opErr != nil {
		span.ExitCode = 1
		span.Err = opErr.Error()
	}
	observ.EmitSpan(span)
	observ.NoteFailure(label, opErr)
	if out.Changed && (opErr == nil || len(out.DeletedBranches) > 0) {
		// Outside the reservation: resolving the note store and its writes
		// take their own Read reservation, which would wait forever behind
		// this op's exclusive one.
		if !res.Released() {
			res.Release()
		}
		s.reviewsFollowBranchOp(context.WithoutCancel(ctx), op, out)
	}
	return out, opErr
}
