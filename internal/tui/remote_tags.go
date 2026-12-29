package tui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/model"
)

// remoteTagsMsg carries the result of a remote-tag lookup. manual=true means a
// user-initiated refresh (errors go to the status line); false means a silent
// background poll (errors discarded — see queryQuiet's no-record contract).
// dur is the wall-clock time of the lookup, used by the background lane for
// rolling duration stats (informational only, never affects scheduling).
// gen is the loadGen value captured at launch; the handler drops the message
// if it no longer matches m.loadGen (repo was switched while the read was
// in flight), mirroring the bgFetchDoneMsg pattern.
type remoteTagsMsg struct {
	names  map[string]bool
	err    error
	dur    time.Duration
	manual bool
	gen    int
}

// remoteTagsCmd runs the (network) remote-tag lookup off the UI thread. Shared by
// the manual .-menu action and the background scheduler lane.
func (m Model) remoteTagsCmd(ctx context.Context, manual bool) tea.Cmd {
	svc := m.svc
	gen := m.remoteTagsGen // snapshot at launch; handler drops stale results on a repository switch (an in-repo swap keeps them)
	return func() tea.Msg {
		start := time.Now()
		names, err := svc.RemoteTags(ctx)
		return remoteTagsMsg{names: names, err: err, dur: time.Since(start), manual: manual, gen: gen}
	}
}

// autoRemoteTagsEnabled reports whether a tag-window change should auto-trigger
// a background remote-tag lookup (default on; inverted config flag).
func (m Model) autoRemoteTagsEnabled() bool {
	return !m.cfg.Refresh.DisableRemoteTagsAuto
}

// applyPendingRemoteTag folds a pending optimistic add/remove into the set on op
// success, then clears the pending fields. Lazy-inits the map for an add.
func (m Model) applyPendingRemoteTag() Model {
	if m.pendingRemoteTagSet != "" {
		if m.remoteTagNames == nil {
			m.remoteTagNames = map[string]bool{}
		}
		m.remoteTagNames[m.pendingRemoteTagSet] = true
		m.pendingRemoteTagSet = ""
	}
	if m.pendingRemoteTagUnset != "" {
		delete(m.remoteTagNames, m.pendingRemoteTagUnset)
		m.pendingRemoteTagUnset = ""
	}
	// Drain the multi-tag add slice (set by the PushTags chain after a branch push).
	for _, n := range m.pendingRemoteTagAdds {
		if m.remoteTagNames == nil {
			m.remoteTagNames = map[string]bool{}
		}
		m.remoteTagNames[n] = true
	}
	m.pendingRemoteTagAdds = nil
	return m
}

// tagsAtCommit returns the local tags whose target commit is hash.
// Both model.Tag.Target and model.Branch.Hash are objectname:short from the
// same repo, so == comparison is correct.
func tagsAtCommit(tags []model.Tag, hash string) []model.Tag {
	if hash == "" {
		return nil
	}
	var out []model.Tag
	for _, t := range tags {
		if t.Target == hash {
			out = append(out, t)
		}
	}
	return out
}

// currentBranchTipHash returns the short commit hash at the current branch tip.
func (m Model) currentBranchTipHash() string {
	h, _ := m.branchTipHash(m.status.Branch)
	return h
}

// pushBranchOp is P's push: the checked-out branch by name, upstream set.
func pushBranchOp(branch string) engine.Operation {
	return engine.Push{Remote: "origin", Branch: branch, SetUpstream: true}
}

// pushTagCheckMsg carries the result of a 5s-budgeted pre-push remote-tag check.
// remoteSet is nil on timeout or error — the handler treats nil as "skip the tag
// check and push directly" so P never hangs.
type pushTagCheckMsg struct {
	gen       int
	svc       *domain.Service // the worktree P was pressed in; nil = untagged (tests)
	branch    string          // the branch being pushed; "" = the status's
	tipTags   []model.Tag
	remoteSet map[string]bool // nil on timeout/error → skip the tag check
	err       error
}

// pushTagCheckCmd runs a fresh, 5s-bounded remote-tag lookup off the UI thread.
// gen must equal m.pushCheckGen at launch so the handler can drop stale results.
func (m Model) pushTagCheckCmd(gen int, branch string, tipTags []model.Tag) tea.Cmd {
	svc := m.svc
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		set, err := svc.RemoteTagsFresh(ctx)
		return pushTagCheckMsg{gen: gen, svc: svc, branch: branch, tipTags: tipTags, remoteSet: set, err: err}
	}
}

// startPush begins a current-branch push. If the branch tip has local tags, it
// first runs a 5s-budgeted remote-tag check to offer pushing unpushed tip tags;
// otherwise it pushes the branch directly (no network call).
func (m Model) startPush() (tea.Model, tea.Cmd) {
	return m.startPushOf(m.status.Branch, tagsAtCommit(m.tags, m.currentBranchTipHash()))
}

func (m Model) startPushOf(branch string, tipTags []model.Tag) (tea.Model, tea.Cmd) {
	if len(tipTags) == 0 {
		return m.startOp(pushBranchOp(branch))
	}
	m.pushCheckGen++
	m.statusMsg = tagged(m.repoTag(), i18n.T("checking remote tags…"))
	return m, m.pushTagCheckCmd(m.pushCheckGen, branch, tipTags)
}

// pushBranchMsg is what readPushBranch read: the branch checked out in svc's
// worktree ("" = a detached HEAD) and the tags on its tip.
type pushBranchMsg struct {
	gen     int
	svc     *domain.Service
	branch  string
	tipTags []model.Tag
	err     error
}

// readPushBranch is P on a worktree whose status is not in hand (it just came
// on screen): git is asked which branch is checked out, so the push neither
// goes to a branch remembered from an earlier visit nor is dropped in silence.
func (m Model) readPushBranch() (tea.Model, tea.Cmd) {
	m.pushCheckGen++
	gen, svc := m.pushCheckGen, m.svc
	m.statusMsg = tagged(m.repoTag(), i18n.T("reading the current branch…"))
	return m, func() tea.Msg {
		ctx := context.Background()
		msg := pushBranchMsg{gen: gen, svc: svc}
		if msg.branch, msg.err = svc.CurrentBranch(ctx); msg.err != nil || msg.branch == "" {
			return msg
		}
		// The tags are an offer, never a gate: a failed read offers none.
		tags, terr := svc.Tags(ctx)
		branches, berr := svc.Branches(ctx)
		if terr != nil || berr != nil {
			return msg
		}
		for _, b := range branches {
			if b.Name == msg.branch {
				msg.tipTags = tagsAtCommit(tags, b.Hash)
			}
		}
		return msg
	}
}

func (m Model) handlePushBranch(msg pushBranchMsg) (tea.Model, tea.Cmd) {
	if msg.gen != m.pushCheckGen {
		return m, nil // superseded (another P / repo switch)
	}
	if why := m.pushInterrupted(msg.svc); why != "" {
		m.statusMsg = why
		return m, nil
	}
	switch {
	case msg.err != nil:
		m.statusMsg = tagged(m.repoTag(), friendlyOpError(msg.err))
		return m, nil
	case msg.branch == "":
		m.statusMsg = tagged(m.repoTag(), i18n.T("nothing to push: the worktree is on a detached HEAD"))
		return m, nil
	}
	return m.startPushOf(msg.branch, msg.tipTags)
}

// pushInterrupted says why a push whose pre-push read was under way must not
// start now ("" = go on).
func (m Model) pushInterrupted(svc *domain.Service) string {
	switch {
	case svc != nil && svc != m.svc:
		// The panels swapped during the read (alt+w, a console): the push
		// would go through the worktree on screen NOW, with ITS branch. The
		// worktree P was pressed in is the only honest target.
		return i18n.T("push cancelled (the worktree on screen changed) — press P again there")
	case m.running: // never start a push under an operation
		return i18n.T("push cancelled (an operation is running) — press P again")
	case m.modal != nil: // never clobber a dialog, nor push under it
		return i18n.T("push cancelled (another dialog opened) — press P again")
	}
	return ""
}
