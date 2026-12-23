package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/preflight"
)

// The feature verdicts (domain.Preflight) of the repository on screen. The
// check runs git — a worktree list among it — and holds the service's lock
// while it does, so the UI thread never asks the service: it answers from the
// verdicts that landed last. Every health read makes them due, as does a
// menu opened while one keeps a feature away, and the Update tail reads them. They belong to a repository, so they travel with its slot
// (repoView), a read a switch dropped being due again.

// featureVerdictsMsg carries one read; gen (Model.verdictsGen) drops one that
// another repository's switch superseded.
type featureVerdictsMsg struct {
	gen      int
	verdicts []preflight.Verdict
	err      error
}

func (m Model) featureVerdictsCmd() tea.Cmd {
	svc, gen := m.svc, m.verdictsGen
	return func() tea.Msg {
		vs, err := svc.Preflight(context.Background())
		return featureVerdictsMsg{gen: gen, verdicts: vs, err: err}
	}
}

// readDueVerdicts is the Update tail's: one read at a time.
func (m Model) readDueVerdicts() (Model, tea.Cmd) {
	if !m.verdictsDue || m.verdictsInflight || m.svc == nil {
		return m, nil
	}
	m.verdictsDue, m.verdictsInflight = false, true
	return m, m.featureVerdictsCmd()
}

func (m Model) applyFeatureVerdicts(msg featureVerdictsMsg) (Model, tea.Cmd) {
	if msg.gen != m.verdictsGen {
		return m, nil
	}
	m.verdictsInflight = false
	if msg.err != nil {
		return m, nil // best-effort, like health: what was known stays
	}
	m.featureVerdicts = msg.verdicts
	if m.webActive {
		return m, nil // its notices wait: activateTUI probes health again
	}
	prev := m.noticeIDs()
	return m.rebuildNotices().armBlinkForNew(prev)
}

// recheckDisabledFeatures makes the verdicts due when one keeps a feature
// away: another gg may have repaired it (`gg migrate`). A menu that opens
// answers from what is known; the next one has the fresh answer. A feature
// that went the other way is said by the query behind it.
func (m Model) recheckDisabledFeatures() Model {
	for _, v := range m.featureVerdicts {
		if v.State != preflight.Satisfied && !v.Feature.Silent {
			m.verdictsDue = true
		}
	}
	return m
}

// dropVerdictsRead abandons a read in flight: the repository it is for owes
// it again.
func (m Model) dropVerdictsRead() Model {
	m.verdictsGen++
	m.verdictsDue = m.verdictsDue || m.verdictsInflight
	m.verdictsInflight = false
	return m
}

// featureEnabled answers from the last verdicts. One not checked yet reads as
// available, as a failed check does: the query behind it asks domain itself
// and says so when it is not.
func (m Model) featureEnabled(id string) bool {
	for _, v := range m.featureVerdicts {
		if v.Feature.ID == id {
			return v.State == preflight.Satisfied
		}
	}
	return true
}
