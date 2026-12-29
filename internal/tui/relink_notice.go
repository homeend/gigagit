package tui

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/workspace"
)

// A repository whose folder is gone (spec 2026-12-29-repo-relink): it is
// marked, warned about under ! and offers a menu on its heading. gg looks
// for it only when asked (relink_popup.go).

// awayState is what the warnings remember while gg runs, for every
// repository it holds (a repository's own notice state travels with it).
type awayState struct {
	known     map[string]bool // its dismissal on disk was read
	dismissed map[string]bool // "Not now" or "Never"
	announced map[string]bool // it has blinked
	looking   bool            // awayTick's look is out
	looked    time.Time       // when it last went
}

func newAwayState() *awayState {
	return &awayState{known: map[string]bool{}, dismissed: map[string]bool{}, announced: map[string]bool{}}
}

const (
	noticeMissingPrefix = "repo_missing_"
	noticeMovedFrom     = "repo_moved_from"
)

func isMissingNotice(id string) bool { return strings.HasPrefix(id, noticeMissingPrefix) }

func missingNoticeID(r *repoView) string {
	sum := sha256.Sum256([]byte(model.KeyOf(r.mainPath)))
	return noticeMissingPrefix + hex.EncodeToString(sum[:4])
}

// relinkKey is the dismissal scope of a repository that is not there: the
// spelling of its git dir that needs no git to know.
func relinkKey(r *repoView) string { return filepath.ToSlash(filepath.Join(r.mainPath, ".git")) }

// away reports a repository whose folder is not there.
func (r *repoView) away() bool { return r.missing || r.gone }

// awayRepos is the repositories gg holds whose folders are not there.
func (m Model) awayRepos() []*repoView {
	if m.ws == nil {
		if r := m.homeRepoView; r != nil && r.away() {
			return []*repoView{r}
		}
		return nil
	}
	var out []*repoView
	for _, r := range m.ws.members {
		if r.away() {
			out = append(out, r)
		}
	}
	return out
}

// awayPoll is how often gg looks whether the folders of its repositories are
// there. No event says so: a watch on a renamed folder dies silently, and a
// 9p mount has none.
const awayPoll = 5 * time.Second

// awayCheckedMsg says which of the asked repositories are there.
type awayCheckedMsg struct {
	there map[*repoView]bool
	beat  bool // awayTick's own look
}

// awayTick is the heartbeat's look at every repository gg holds, one at a
// time: a mount that hangs holds up one goroutine.
func (m Model) awayTick(now time.Time) (Model, tea.Cmd) {
	if m.away == nil || m.away.looking || now.Sub(m.away.looked) < awayPoll {
		return m, nil
	}
	held := []*repoView{m.liveRepo()}
	if m.ws != nil {
		held = m.ws.members
	}
	look := m.awayCheckCmd(held...)
	if look == nil {
		return m, nil
	}
	m.away.looking, m.away.looked = true, now
	return m, func() tea.Msg {
		msg := look().(awayCheckedMsg)
		msg.beat = true
		return msg
	}
}

// awayCheckCmd looks, off-thread, whether the missing repositories (and
// also) are there. One whose folder cannot be looked at is left as it is.
func (m Model) awayCheckCmd(also ...*repoView) tea.Cmd {
	paths := map[*repoView]string{}
	for _, r := range append(m.awayRepos(), also...) {
		if r != nil && r.mainPath != "" {
			paths[r] = r.mainPath
		}
	}
	if len(paths) == 0 {
		return nil
	}
	return func() tea.Msg {
		there := map[*repoView]bool{}
		for r, p := range paths {
			st, err := os.Stat(p)
			if err == nil || errors.Is(err, fs.ErrNotExist) {
				there[r] = err == nil && st.IsDir()
			}
		}
		return awayCheckedMsg{there: there}
	}
}

// onAwayChecked marks what went and takes back what returned. The repository
// on screen keeps what its panels show either way.
func (m Model) onAwayChecked(msg awayCheckedMsg) (Model, tea.Cmd) {
	if msg.beat && m.away != nil {
		m.away.looking = false
	}
	var cmds []tea.Cmd
	for r, there := range msg.there {
		if r != m.liveRepo() && !m.isMember(r) {
			continue
		}
		var cmd tea.Cmd
		switch {
		case !there && r == m.liveRepo():
			r.gone = true
		case !there && !r.missing:
			m, cmd = m.applyMemberLoad(memberLoadedMsg{svc: r.svc, gen: r.loadGen, missing: true})
		case there && r.missing:
			m.reviveMember(r)
			cmd = memberLoadCmd(r)
		case there && r.gone:
			r.gone = false
			if r == m.liveRepo() {
				m, cmd = m.reloadAllCmd(reloadOpts{})
			}
		}
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

// reviveMember gives a member that was missing its service back; what it
// showed is from before it went away, so it is read as on a first visit.
func (m Model) reviveMember(r *repoView) {
	r.svc = domain.OpenTUIMemberRooted(r.mainPath, m.homeSvc())
	r.feed = r.svc.CommitFeed()
	r.missing, r.gone, r.loaded, r.everLive = false, false, false, false
}

// applyAway keeps the warnings on the repositories that are missing now,
// whatever changed that, and blinks once for a new one. Run after every message (syncPausedNotices'
// rule): cheap while nothing is missing.
func (m Model) applyAway() (Model, tea.Cmd) {
	if m.away == nil {
		return m, nil
	}
	want := map[string]bool{}
	away := map[string]bool{}
	for _, r := range m.awayRepos() {
		id := missingNoticeID(r)
		away[id] = true
		if !m.away.known[id] {
			m.away.known[id] = true
			if m.promptStore != nil && m.promptStore.DismissedNotices(relinkKey(r))[id] {
				m.away.dismissed[id] = true
			}
		}
		if !m.away.dismissed[id] {
			want[id] = true
		}
	}
	for id := range m.away.known {
		if !away[id] { // back, or gone from the workspace: next time is news
			delete(m.away.known, id)
			delete(m.away.dismissed, id)
			delete(m.away.announced, id)
		}
	}
	have, stale := 0, false
	for _, n := range m.notices {
		if isMissingNotice(n.id) {
			have++
			stale = stale || !want[n.id]
		}
	}
	if have == len(want) && !stale {
		return m, nil
	}
	prev := m.noticeIDs()
	for id := range m.away.announced {
		prev[id] = true
	}
	for id := range want {
		m.away.announced[id] = true
	}
	m, blink := m.rebuildNotices().armBlinkForNew(prev)
	if len(m.notices) == 0 {
		m.noticesUnread = false
	}
	return m, blink
}

// missingRepoNotices is one warning per missing repository.
func missingRepoNotices(m Model) []notice {
	if m.away == nil {
		return nil
	}
	var out []notice
	for _, r := range m.awayRepos() {
		id, main := missingNoticeID(r), r.mainPath
		if m.away.dismissed[id] {
			continue
		}
		out = append(out, notice{
			id:      id,
			repoKey: relinkKey(r),
			title:   i18n.T("%s is missing", r.name),
			detail:  []string{i18n.T("%s is not there any more.", main)},
			actions: []noticeAction{
				// sourced: a search that is given up leaves the warning.
				{label: i18n.T("Find the renamed repository"), sourced: true, run: func(m Model) (Model, tea.Cmd) { return m.openRelink(main) }},
				{label: i18n.T("Choose its folder…"), sourced: true, run: func(m Model) (Model, tea.Cmd) { return m.openRelinkChoose(main) }},
				{label: i18n.T("Not now (ask again next load)")},
				{label: i18n.T("Never for this repo"), never: true},
			},
		})
	}
	return out
}

// movedFromNotice tells of a repository gg knew under another path: opened
// at its new one before anyone reconnected it.
func movedFromNotice(h model.RepoHealth) *notice {
	if h.MovedFrom == "" {
		return nil
	}
	was := h.MovedFrom
	n := &notice{id: noticeMovedFrom, repoKey: h.GitCommonDir}
	if h.OldPathTaken {
		n.title = i18n.T("What gg saved under this repository's old path stays there")
		n.detail = []string{
			i18n.T("This repository used to be at %s.", was),
			i18n.T("Another repository is at that path now, and gg cannot tell which of the two its notes, bookmarks and shelves belong to."),
		}
		n.actions = []noticeAction{{label: i18n.T("OK"), run: Model.acceptRepoPath}}
		return n
	}
	n.title = i18n.T("This repository was renamed or moved")
	n.detail = []string{
		i18n.T("This repository used to be at %s.", was),
		i18n.T("What gg saved for it there (notes, bookmarks, shelves, private config) can be connected to it again."),
	}
	n.actions = []noticeAction{
		{label: i18n.T("Reconnect its saved data"), sourced: true, run: func(m Model) (Model, tea.Cmd) { return m.openRelinkHere(was) }},
		{label: i18n.T("Not now (ask again next load)")},
		{label: i18n.T("Never for this repo"), run: Model.acceptRepoPath},
	}
	return n
}

// acceptRepoPath records the repository where it is: its former path's data
// stays there and is not offered again.
func (m Model) acceptRepoPath() (Model, tea.Cmd) {
	m.repoHealth.MovedFrom, m.repoHealth.OldPathTaken = "", false
	svc := m.svc
	return m.rebuildNotices(), func() tea.Msg {
		if err := svc.AcceptRepoPath(ctxBackground()); err != nil {
			return relinkAcceptFailedMsg{err}
		}
		return nil
	}
}

type relinkAcceptFailedMsg struct{ err error }

// missingAtCursor is the missing member whose heading the cursor is on.
func (m Model) missingAtCursor() (*repoView, bool) {
	member, heading, _, ok := m.cursorRowMember(m.focus)
	if !ok || !heading || !m.ws.members[member].away() {
		return nil, false
	}
	return m.ws.members[member], true
}

// missingRepoMenu is the . menu on a missing repository's heading: the way
// back, and nothing that would need the repository.
func (m Model) missingRepoMenu() ([]actionRow, bool) {
	r, ok := m.missingAtCursor()
	if !ok {
		return nil, false
	}
	main := r.mainPath
	return []actionRow{
		{id: relinkFindID, label: i18n.T("Find the renamed repository"), run: func(m Model) (tea.Model, tea.Cmd) { return m.openRelink(main) }},
		{id: "relink-choose", label: i18n.T("Choose its folder…"), run: func(m Model) (tea.Model, tea.Cmd) { return m.openRelinkChoose(main) }},
		{id: "relink-remove", label: i18n.T("Remove from this workspace"), run: func(m Model) (tea.Model, tea.Cmd) { return m.removeMissingMember(r) }},
	}, true
}

const relinkFindID = "relink-find"

// missingText is what every refused way into a missing repository says.
func missingText(r *repoView) string {
	return i18n.T("%s (missing) — press . on its heading for options", r.name)
}

func (m Model) removeMissingMember(r *repoView) (Model, tea.Cmd) {
	if !m.isMember(r) {
		return m, nil
	}
	if nm, cmd, asked := m.askBeforeDrop([]*repoView{r}, func(m Model) (Model, tea.Cmd) { return m.removeMissingMember(r) }); asked {
		return nm, cmd
	}
	ws, err := workspace.Edit(m.workspacesPath(), m.ws.name, func(e *workspace.Entry) { e.Remove(r.mainPath) })
	if err != nil {
		m.statusMsg = i18n.T("could not save workspaces: %s", err.Error())
		return m, nil
	}
	e, ok := workspace.Find(ws, m.ws.name)
	if !ok {
		return m, nil
	}
	nm, cmd := m.reopenWorkspace(e)
	nm.statusMsg = i18n.T("%s removed from %s", r.name, e.Name)
	return nm, cmd
}
