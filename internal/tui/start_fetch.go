package tui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/i18n"
)

// Fetch on start: when gg opens a repository it fetches all remotes once, so
// the behind counts are true without the user asking. Default on
// ([refresh] disable_fetch_on_start), independent of the auto-refresh master
// switch and of the fetch interval.
//
// It runs OUTSIDE the single background lane (refresh.go): a fetch of a very
// large repository takes long enough that holding the lane would stall every
// panel's automatic refresh. And it never makes an operation wait — that is
// domain.FetchUnattended's promise (any operation cancels it), so nothing
// here needs to know which operations exist. "Once per repository" is the
// domain's too (FetchOnStart); startFetchAsked only remembers which services
// have their answer, so the heartbeat does not ask again every tick.

// startFetchRetryPause is how long a fetch that did not really run (it gave
// way to an operation, or was refused behind a long task) waits before the
// next idle tick may try again.
const startFetchRetryPause = 5 * time.Second

// startFetchDoneMsg lands one fetch on start. ran: this call fetched (see
// domain.FetchOnStart).
type startFetchDoneMsg struct {
	svc *domain.Service
	ran bool
	err error
}

// fetchOnStartEnabled reports the option for one repository's config.
func fetchOnStartEnabled(r *repoView, m Model) bool {
	if r != nil && r != m.liveRepo() {
		return !r.cfg.Refresh.DisableFetchOnStart
	}
	return !m.cfg.Refresh.DisableFetchOnStart
}

// nextStartFetch is the service of the next repository still owed its fetch:
// the one on screen first, then the loaded workspace members in their order.
// nil = none. A blocked terminal leaves the repository on screen to the page.
func (m Model) nextStartFetch() *domain.Service {
	if m.svc != nil && !m.webActive && !m.startFetchAsked[m.svc] && fetchOnStartEnabled(nil, m) {
		return m.svc
	}
	if m.ws == nil {
		return nil
	}
	for _, r := range m.ws.members {
		if m.sleepingMember(r.key) == nil || m.startFetchAsked[r.svc] || !fetchOnStartEnabled(r, m) {
			continue
		}
		return r.svc
	}
	return nil
}

// startFetchTick is called from the heartbeat. One fetch at a time, and only
// while no operation runs and the first load has landed (m.cfg is the zero
// value before it — the option could not be read).
func (m Model) startFetchTick(now time.Time) (Model, tea.Cmd) {
	if m.startFetchSvc != nil || m.running || m.loading || now.Before(m.startFetchRetryAt) {
		return m, nil
	}
	svc := m.nextStartFetch()
	if svc == nil {
		return m, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.startFetchSvc, m.startFetchCancel = svc, cancel
	run := m.startFetchRun
	if run == nil {
		run = (*domain.Service).FetchOnStart
	}
	return m, func() tea.Msg {
		ran, err := run(svc, ctx)
		return startFetchDoneMsg{svc: svc, ran: ran, err: err}
	}
}

// startFetchDone lands a fetch on start. One that did not really run is
// tried again after a pause; anything else settles that service for the
// session. A fetch that brought something re-reads what remote refs feed.
func (m Model) startFetchDone(msg startFetchDoneMsg, now time.Time) (Model, tea.Cmd) {
	if msg.svc == nil || msg.svc != m.startFetchSvc {
		return m, nil
	}
	if m.startFetchCancel != nil {
		m.startFetchCancel() // release the context; the fetch has ended
	}
	m.startFetchSvc, m.startFetchCancel = nil, nil
	if msg.err != nil && domain.FetchMayRetry(msg.err) {
		m.startFetchRetryAt = now.Add(startFetchRetryPause)
		return m, nil
	}
	if m.startFetchAsked == nil {
		m.startFetchAsked = map[*domain.Service]bool{}
	}
	m.startFetchAsked[msg.svc] = true
	if !msg.ran || msg.err != nil {
		return m, nil // already fetched this session, or a silent failure (logged by the domain seam)
	}
	if r := m.memberBySvc(msg.svc); r != nil && r != m.liveRepo() {
		// A sleeping member: its watcher sees the refs move; one without a
		// watcher is re-read here (memberFetchDone's rule).
		if r.watcher == nil && r.loaded && !r.missing {
			if m.webActive {
				m.forwardMemberChange(r)
				return m, nil
			}
			return m, memberLoadCmd(r)
		}
		return m, nil
	}
	// The repository on screen (or one left meanwhile — re-reading the live
	// lists is then merely redundant): through the lane, deduped.
	m.bgQueue = enqueueDue(m.bgQueue, m.bgActiveItem, m.bgBusy, remoteMoveItems())
	return m, nil
}

// startFetchHint is the status-line marker while a fetch on start runs — the
// lane's own wording (bgRefreshHint), which wins when the lane is busy.
func (m Model) startFetchHint() string {
	if m.startFetchSvc == nil {
		return ""
	}
	name := i18n.T("fetch")
	if r := m.memberBySvc(m.startFetchSvc); r != nil && r != m.liveRepo() {
		name = i18n.T("fetch %s", r.name)
	}
	return i18n.T("⟳ %s…", name)
}
