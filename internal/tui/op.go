package tui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/clock"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/rebaseplan"
)

// opEventMsg carries one engine event (progress/done/gitline) to the UI.
type opEventMsg struct{ event engine.Event }

// rebaseRangeLoadedMsg carries the commit range for a single-commit move/drop,
// loaded off the UI thread; the handler builds the plan and runs the rebase.
type rebaseRangeLoadedMsg struct {
	svc                  *domain.Service // the service the range was read through: a switch since makes the result stale
	branch, onto, target string
	edit                 rebaseplan.Edit
	commits              []model.RangeCommit
	err                  error
}

// loadRebaseRangeCmd reads onto..branch off the UI thread for a single-commit edit.
func (m Model) loadRebaseRangeCmd(branch, onto, target string, e rebaseplan.Edit) tea.Cmd {
	svc := m.svc
	return func() tea.Msg {
		cs, err := svc.CommitRange(context.Background(), onto, branch)
		return rebaseRangeLoadedMsg{svc: svc, branch: branch, onto: onto, target: target, edit: e, commits: cs, err: err}
	}
}

// squashRangeLoadedMsg carries the onto..branch range for a squash, loaded off
// the UI thread; the handler builds the squash plan and runs the rebase.
type squashRangeLoadedMsg struct {
	svc          *domain.Service // the service the range was read through: a switch since makes the result stale
	branch, onto string
	targets      []string
	commits      []model.RangeCommit
	err          error
}

// loadSquashRangeCmd reads onto..branch off the UI thread for a squash.
func (m Model) loadSquashRangeCmd(branch, onto string, targets []string) tea.Cmd {
	svc := m.svc
	return func() tea.Msg {
		cs, err := svc.CommitRange(context.Background(), onto, branch)
		return squashRangeLoadedMsg{svc: svc, branch: branch, onto: onto, targets: targets, commits: cs, err: err}
	}
}

// dropRangeLoadedMsg carries the onto..branch range for a multi-commit drop,
// loaded off the UI thread; the handler builds the drop plan and runs the rebase.
type dropRangeLoadedMsg struct {
	svc          *domain.Service // the service the range was read through: a switch since makes the result stale
	branch, onto string
	targets      []string
	commits      []model.RangeCommit
	err          error
}

// loadDropRangeCmd reads onto..branch off the UI thread for a multi-commit drop.
func (m Model) loadDropRangeCmd(branch, onto string, targets []string) tea.Cmd {
	svc := m.svc
	return func() tea.Msg {
		cs, err := svc.CommitRange(context.Background(), onto, branch)
		return dropRangeLoadedMsg{svc: svc, branch: branch, onto: onto, targets: targets, commits: cs, err: err}
	}
}

// editorFinishedMsg signals the external editor exited (path is the edited
// repo-relative path).
type editorFinishedMsg struct {
	path string
	err  error
}

// reloadStatusCmd re-reads only the working-tree status off the UI thread,
// yielding a statusRefreshedMsg (the panels-only refresh).
func (m Model) reloadStatusCmd(summary string) tea.Cmd {
	svc := m.svc
	return func() tea.Msg {
		st, err := svc.Status(context.Background())
		return statusRefreshedMsg{svc: svc, summary: summary, status: st, err: err}
	}
}

// statusRefreshedMsg carries the result of a staging op plus a fresh Status
// read. It refreshes ONLY the Status panel (not the full snapshot) so repeated
// staging stays snappy on huge repos.
type statusRefreshedMsg struct {
	svc     *domain.Service // the slot it was read through; nil = untagged (tests)
	staging bool            // a staging round's result: the round set the busy flag and its end clears it (an editor exit's read owns no op)
	summary string
	status  model.WorkingTreeStatus
	err     error
}

// stageCmd runs a staging op through the domain layer, then re-reads only the
// working-tree status. It runs synchronously inside the returned tea.Cmd
// with no decider (staging is fast), yielding a single statusRefreshedMsg —
// except git's ignored-paths refusal, which surfaces as a stageIgnoredMsg so
// the model can offer force-add through a frontend modal.
func (m Model) stageCmd(op engine.Operation) tea.Cmd {
	svc := m.svc
	return func() tea.Msg {
		res, err := svc.Execute(context.Background(), op, nil, nil)
		if err != nil {
			if st, isStage := op.(engine.Stage); isStage && !st.Unstage {
				if ignored, refused := engine.IgnoredPathsRefusal(err); refused {
					if len(ignored) == 0 {
						ignored = st.Paths
					}
					return stageIgnoredMsg{op: st, ignored: ignored}
				}
			}
			return statusRefreshedMsg{svc: svc, staging: true, err: err}
		}
		st, serr := svc.Status(context.Background())
		return statusRefreshedMsg{svc: svc, staging: true, summary: renderSummary(res), status: st, err: serr}
	}
}

// stageIgnoredMsg reports a stage refused because .gitignore excludes the
// paths. stageCmd runs deciderless, so the engine's stage.ignored fork
// cannot fire there; the model re-raises it as a frontend modal instead.
type stageIgnoredMsg struct {
	op      engine.Stage
	ignored []string
}

// stageForceCmd re-runs a refused stage with the stage.ignored fork
// pre-answered "force-add" (git add -f under the hood).
func (m Model) stageForceCmd(op engine.Stage) tea.Cmd {
	svc := m.svc
	return func() tea.Msg {
		res, err := svc.Execute(context.Background(), op, nil,
			engine.MapDecider{engine.IgnoredPathsDecisionID: "force-add"})
		if err != nil {
			return statusRefreshedMsg{svc: svc, staging: true, err: err}
		}
		st, serr := svc.Status(context.Background())
		return statusRefreshedMsg{svc: svc, staging: true, summary: renderSummary(res), status: st, err: serr}
	}
}

// amendPrefillMsg carries HEAD's message for the amend popup.
type amendPrefillMsg struct {
	svc *domain.Service
	msg string
	err error
}

// amendPrefillCmd fetches HEAD's message off the UI thread, to pre-fill the
// amend popup.
func (m Model) amendPrefillCmd() tea.Cmd {
	svc := m.svc
	return func() tea.Msg {
		s, err := svc.LastCommitMessage(context.Background())
		return amendPrefillMsg{svc: svc, msg: s, err: err}
	}
}

// opDecisionMsg asks the UI to resolve a fork; the op goroutine blocks on reply.
type opDecisionMsg struct {
	req   engine.DecisionRequest
	reply chan engine.DecisionResponse
}

// opFinishedMsg is sent once when the operation returns.
type opFinishedMsg struct {
	res engine.Result
	err error
}

// heartbeatMsg fires ~once a second while an op runs. Its only job is to wake
// Update so View re-renders the busy line with a fresh elapsed time; the model
// stops re-arming it once the op finishes.
type heartbeatMsg struct{}

// heartbeatCmd schedules the next heartbeat tick.
func (m Model) heartbeatCmd() tea.Cmd {
	return m.tick(time.Second, func(time.Time) tea.Msg { return heartbeatMsg{} })
}

// decisionState holds an in-flight modal decision. Engine-driven decisions
// answer over reply; frontend-only decisions (e.g. jump-to-worktree) set
// onResolve instead — the modal key handler calls it with the live,
// modal-cleared model and the chosen option, and returns its result.
type decisionState struct {
	req       engine.DecisionRequest
	reply     chan engine.DecisionResponse
	sel       int
	scroll    int               // first prompt line shown, when the prompt is taller than the screen
	confirm   bool              // yes/no confirm modal: enables y/n accelerators (frontend-only)
	repo      string            // repository tag drawn as "[repo] " before the prompt; "" = none (repoTag)
	copyTexts map[string]string // copy-file chooser: option label → resolved clipboard text (test-inspectable; nil for other modals)
	onResolve func(m Model, opt string) (tea.Model, tea.Cmd)
}

// uiDecider bridges engine decisions to the UI over the msgs channel.
type uiDecider struct{ msgs chan tea.Msg }

func (d uiDecider) Decide(ctx context.Context, req engine.DecisionRequest) (engine.DecisionResponse, error) {
	reply := make(chan engine.DecisionResponse, 1)
	select {
	case d.msgs <- opDecisionMsg{req: req, reply: reply}:
	case <-ctx.Done():
		return engine.DecisionResponse{}, ctx.Err()
	}
	select {
	case resp := <-reply:
		return resp, nil
	case <-ctx.Done():
		return engine.DecisionResponse{}, ctx.Err()
	}
}

// startOp launches op through the domain layer in a goroutine, forwarding
// its events and completion onto a fresh message channel, and returns the
// command that waits for the next msg. The op context is cancelled when the
// program exits (run.go) so an op can never outlive the UI silently.
func (m Model) startOp(op engine.Operation) (Model, tea.Cmd) {
	if m.bgCancel != nil {
		m.bgCancel() // preempt in-flight background reads so the user's op gets the slot
		m.bgCancel = nil
	}
	// A user op preempts the entire background lane; still-due items re-enqueue on
	// the next post-op tick. bgActiveItem is left as-is (meaningless when !bgBusy).
	m.bgBusy = false
	m.bgQueue = nil
	m.pendingSources = opAffectedSources(op)
	// A checkout-family op moves HEAD to a different branch/commit, which
	// obsoletes the solo/multi commit scope the same way a worktree switch
	// does (reRoot). Armed here — the single dispatch path — so every site
	// (direct key, confirm modal, dirty-switch chain) is covered; consumed
	// on a Changed success in opFinishedMsg.
	switch op.(type) {
	case engine.SmartSwitch, engine.SmartCheckout, engine.Checkout, engine.CheckoutRemoteBranch:
		m.pendingScopeClear = true
	default:
		m.pendingScopeClear = false
	}
	// Arm the post-op drift check (opFinishedMsg consumes it): the branch
	// whose newest recorded version to compare, and whether this dispatch is
	// resuming a merge/rebase that had paused for conflicts (the spec's other
	// trigger, alongside drift itself — see notify.go's driftNotice).
	// driftArmFor is pure (no I/O) precisely so this arming decision is
	// testable without running the op; m.conflict still reflects the PAUSED
	// state at this instant for a ContinueOp dispatch, since the resume runs
	// before any status re-read.
	m.pendingDriftBranch, m.pendingDriftPaused = driftArmFor(op, m.status.Branch, m.conflict)
	_, m.opIsFetch = op.(engine.Fetch) // a foreground fetch records its duration into the fetch row
	msgs := make(chan tea.Msg, 32)
	events := make(chan engine.Event, 32)
	svc := m.svc
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		res, err := svc.Execute(ctx, op, events, uiDecider{msgs: msgs})
		close(events)
		msgs <- opFinishedMsg{res: res, err: err}
	}()
	go func() {
		for e := range events {
			msgs <- opEventMsg{event: e}
		}
	}()
	m.running = true
	m.opName = engine.OpName(op)
	m.opRepoTag = m.repoTag()
	m.opStart = clock.Now() // the perpetual heartbeat (Init) reads this to show elapsed time
	m.statusMsg = m.opStatus(i18n.T("working…"))
	m.opMsgs = msgs
	m.opCancel = cancel
	return m, m.waitForOp(msgs)
}

// waitForOp blocks (off the UI thread) for the next op message. In quiet
// mode it is a descriptor instead (opWaitMsg): the headless loop reads the
// channel only while the op works — a decision blocks the op goroutine
// until a key answers, so reading it then would deadlock the loop.
func (m Model) waitForOp(msgs chan tea.Msg) tea.Cmd {
	if m.quiet {
		return func() tea.Msg { return opWaitMsg{ch: msgs} }
	}
	return func() tea.Msg { return <-msgs }
}

// opWaitMsg is the op waiter in quiet mode (headless.go holds it).
type opWaitMsg struct{ ch chan tea.Msg }

// awaitingDecision: an engine decision is open — the op is blocked on it.
// A frontend-only modal (onResolve, no reply) is not one.
func (m Model) awaitingDecision() bool {
	return m.modal != nil && m.modal.reply != nil
}

// irebaseLoadedMsg carries the range commits for the interactive-rebase editor.
type irebaseLoadedMsg struct {
	svc          *domain.Service // the service the range was read through: a switch since makes the result stale
	branch, onto string
	commits      []model.RangeCommit
	err          error
}

// loadIrebaseCmd fetches branch's commits since onto (oldest-first) off the UI
// thread; the resulting msg opens the editor.
func (m Model) loadIrebaseCmd(branch, onto string) tea.Cmd {
	svc := m.svc
	return func() tea.Msg {
		cs, err := svc.CommitRange(context.Background(), onto, branch)
		return irebaseLoadedMsg{svc: svc, branch: branch, onto: onto, commits: cs, err: err}
	}
}

// conflictFileLoadedMsg carries a conflicted file's marker text for the picker,
// with the marker size it must be parsed at (0 clamps to git's default 7).
type conflictFileLoadedMsg struct {
	svc        *domain.Service
	path       string
	content    []byte
	markerSize int
	err        error
}

// loadConflictFileCmd fetches a conflicted file's picker text off the UI
// thread — regenerated from the index stages with oversized markers, so file
// content that itself looks like conflict markers stays parseable; the
// resulting msg parses + pushes the picker.
func (m Model) loadConflictFileCmd(path string) tea.Cmd {
	svc := m.svc
	return func() tea.Msg {
		c, size, err := svc.ConflictPickerFile(context.Background(), path)
		return conflictFileLoadedMsg{svc: svc, path: path, content: c, markerSize: size, err: err}
	}
}

// stageHunksLoadedMsg carries the two sides for the staging picker.
type stageHunksLoadedMsg struct {
	svc         *domain.Service
	path        string
	index, work []byte
	err         error
}

// loadStageHunksCmd reads the index blob and the working-tree bytes off the UI
// thread; the resulting msg builds the diff and pushes the staging picker.
func (m Model) loadStageHunksCmd(path string) tea.Cmd {
	svc := m.svc
	return func() tea.Msg {
		idx, err := svc.ShowFile(context.Background(), "", path)
		if err != nil {
			return stageHunksLoadedMsg{svc: svc, path: path, err: err}
		}
		work, werr := svc.WorktreeFile(context.Background(), path)
		if werr != nil {
			return stageHunksLoadedMsg{svc: svc, path: path, err: werr}
		}
		return stageHunksLoadedMsg{svc: svc, path: path, index: idx, work: work}
	}
}

// unstageHunksLoadedMsg carries the two sides for the unstaging picker.
type unstageHunksLoadedMsg struct {
	svc         *domain.Service
	path        string
	index, head []byte
	err         error
}

// loadUnstageHunksCmd reads the index blob and the HEAD blob off the UI
// thread; the resulting msg builds the diff and pushes the unstaging picker.
func (m Model) loadUnstageHunksCmd(path string) tea.Cmd {
	svc := m.svc
	return func() tea.Msg {
		idx, err := svc.ShowFile(context.Background(), "", path)
		if err != nil {
			return unstageHunksLoadedMsg{svc: svc, path: path, err: err}
		}
		head, herr := svc.ShowFile(context.Background(), "HEAD", path)
		if herr != nil {
			return unstageHunksLoadedMsg{svc: svc, path: path, err: herr}
		}
		return unstageHunksLoadedMsg{svc: svc, path: path, index: idx, head: head}
	}
}
