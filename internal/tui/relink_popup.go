package tui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/i18n"
)

func ctxBackground() context.Context { return context.Background() }

type relinkState int

const (
	relinkSearching relinkState = iota
	relinkPicking               // several repositories carry the ID
	relinkAsking                // one: reconnect it?
	relinkNotFound
	relinkRunning
	relinkFailed
	relinkReported // done, and something stayed at the old path
)

// relinkPopup finds the repository gg knew at old and reconnects it (spec
// 2026-12-29-repo-relink). It changes nothing before the question is
// answered.
type relinkPopup struct {
	popupMax
	old       string
	state     relinkState
	sel       int
	found     []domain.RelinkCandidate // the list, when there were several
	truncated bool
	target    domain.RelinkCandidate // the question's
	saved     map[string]int         // what is saved under old
	err       string
	left      []string           // what stayed at the old path
	cancel    context.CancelFunc // stops the search or check in flight
}

// relinkFoundMsg answers the search, relinkCheckedMsg the check of one
// folder; both name their popup, so an answer to a closed one is dropped.
type relinkFoundMsg struct {
	p     *relinkPopup
	res   domain.RelinkSearch
	saved map[string]int
	err   error
}

type relinkCheckedMsg struct {
	p     *relinkPopup
	res   domain.RelinkCandidate
	saved map[string]int
	err   error
}

// relinkDoneMsg ends the reconnect (relink_apply.go).
type relinkDoneMsg struct {
	p      *relinkPopup
	report domain.RelinkReport
	err    error
	reply  chan<- webWorkspaceReply // the page asked: answered instead of shown
}

// relinkRefused says why a reconnect cannot start now.
func (m Model) relinkRefused() bool { return m.running }

// openRelink searches for the repository gg knew at oldMain.
func (m Model) openRelink(oldMain string) (Model, tea.Cmd) {
	if m.relinkRefused() {
		m.statusMsg = i18n.T("an operation is running")
		return m, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &relinkPopup{old: oldMain, cancel: cancel}
	state := m.statePath
	return m.pushLayer(p), func() tea.Msg {
		msg := relinkFoundMsg{p: p}
		if msg.res, msg.err = domain.FindMovedRepo(ctx, state, oldMain); msg.err == nil {
			msg.saved, msg.err = domain.RelinkSummary(ctx, oldMain)
		}
		return msg
	}
}

// openRelinkHere asks about the repository on screen itself: it is the one
// that was at oldMain.
func (m Model) openRelinkHere(oldMain string) (Model, tea.Cmd) {
	if m.relinkRefused() {
		m.statusMsg = i18n.T("an operation is running")
		return m, nil
	}
	r := m.liveRepo()
	if r == nil {
		return m, nil
	}
	return m.checkRelinkTarget(&relinkPopup{old: oldMain}, r.mainPath)
}

// openRelinkChoose asks for the folder by hand.
func (m Model) openRelinkChoose(oldMain string) (Model, tea.Cmd) {
	return m.chooseRelinkFolder(oldMain, "")
}

func (m Model) chooseRelinkFolder(oldMain, note string) (Model, tea.Cmd) {
	if m.relinkRefused() {
		m.statusMsg = i18n.T("an operation is running")
		return m, nil
	}
	return m.pushLayer(&repoPathPopup{
		input: newTextField(""), bare: true, note: note,
		title: i18n.T("Where is %s now?", filepath.Base(oldMain)),
		onResolved: func(m Model, path string) (Model, tea.Cmd) {
			p, ok := m.topLayer().(*relinkPopup)
			if ok {
				m = m.popLayer() // the "not found" it was opened from
			} else {
				p = &relinkPopup{old: oldMain}
			}
			return m.checkRelinkTarget(p, path)
		},
	}), nil
}

// checkRelinkTarget looks at one folder and asks about it.
func (m Model) checkRelinkTarget(p *relinkPopup, path string) (Model, tea.Cmd) {
	ctx, cancel := context.WithCancel(context.Background())
	p.state, p.sel, p.err, p.cancel, p.found = relinkSearching, 0, "", cancel, nil
	return m.pushLayer(p), func() tea.Msg {
		msg := relinkCheckedMsg{p: p}
		if msg.res, msg.err = domain.CheckRelinkTarget(ctx, p.old, path); msg.err == nil {
			msg.saved, msg.err = domain.RelinkSummary(ctx, p.old)
		}
		return msg
	}
}

func (m Model) onRelinkFound(msg relinkFoundMsg) (Model, tea.Cmd) {
	p := msg.p
	if layerOf[*relinkPopup](m) != p || p.state != relinkSearching {
		return m, nil
	}
	p.saved, p.truncated = msg.saved, msg.res.Truncated
	switch {
	case msg.err != nil:
		p.fail(msg.err)
	case msg.res.NoID:
		if m.topLayer() == p {
			m = m.popLayer()
		}
		return m.chooseRelinkFolder(p.old, i18n.T("gg never gave %s an ID, so there is nothing to search for.", filepath.Base(p.old)))
	case len(msg.res.Candidates) == 0:
		p.state = relinkNotFound
	case len(msg.res.Candidates) == 1:
		p.ask(msg.res.Candidates[0])
	default:
		p.state, p.found = relinkPicking, msg.res.Candidates
	}
	return m, nil
}

func (m Model) onRelinkChecked(msg relinkCheckedMsg) (Model, tea.Cmd) {
	p := msg.p
	if layerOf[*relinkPopup](m) != p || p.state != relinkSearching {
		return m, nil
	}
	p.saved = msg.saved
	if msg.err != nil {
		p.fail(msg.err)
	} else {
		p.ask(msg.res)
	}
	return m, nil
}

func (p *relinkPopup) ask(c domain.RelinkCandidate) { p.state, p.sel, p.target = relinkAsking, 0, c }

func (p *relinkPopup) fail(err error) {
	p.state, p.sel, p.err = relinkFailed, 0, relinkErrText(err)
}

// relinkErrText is a refusal in the user's words.
func relinkErrText(err error) string {
	switch {
	case errors.Is(err, domain.ErrRelinkOpenElsewhere):
		return i18n.T("Another running gg has this repository open and would keep writing under its old path. Close it first, then try again.")
	case errors.Is(err, domain.ErrRelinkOldPathTaken):
		return i18n.T("Another repository is at the old path now, so what is saved there may belong to either. gg does not move it.")
	case errors.Is(err, domain.ErrRelinkBusy):
		return i18n.T("An operation is running in this repository, or another gg is reconnecting one. Try again when it is done.")
	case errors.Is(err, domain.ErrRelinkNotRepo):
		return i18n.T("That folder is not a git repository.")
	}
	return err.Error()
}

type relinkDo int

const (
	relinkNo relinkDo = iota
	relinkYes
	relinkFolder
)

type relinkOption struct {
	label string
	do    relinkDo
}

// options is what the state offers. The first is the default: Reconnect only
// where gg is sure it is the same repository.
func (p *relinkPopup) options() []relinkOption {
	yes, no := relinkOption{i18n.T("Reconnect"), relinkYes}, relinkOption{i18n.T("Cancel"), relinkNo}
	switch p.state {
	case relinkAsking:
		if p.target.Certain && !p.target.ParentGone {
			return []relinkOption{yes, no}
		}
		return []relinkOption{no, yes}
	case relinkNotFound:
		return []relinkOption{{i18n.T("Choose its folder…"), relinkFolder}, no}
	case relinkFailed, relinkReported:
		return []relinkOption{{i18n.T("Close"), relinkNo}}
	case relinkPicking:
		var out []relinkOption
		for _, c := range p.found {
			out = append(out, relinkOption{c.Main, relinkYes})
		}
		return out
	}
	return nil
}

func (p *relinkPopup) update(m Model, msg tea.KeyMsg) (Model, tea.Cmd) {
	n := len(p.options())
	switch msg.Type {
	case tea.KeyCtrlC:
		if p.state == relinkRunning {
			return m, nil // half-moved data: it is over in a moment
		}
		return m, tea.Quit
	case tea.KeyEsc:
		return p.back(m)
	case tea.KeyUp:
		if p.sel > 0 {
			p.sel--
		}
	case tea.KeyDown:
		if p.sel < n-1 {
			p.sel++
		}
	case tea.KeyEnter:
		if n == 0 {
			return m, nil
		}
		return p.choose(m, p.options()[p.sel])
	}
	return m, nil
}

func (p *relinkPopup) back(m Model) (Model, tea.Cmd) {
	switch {
	case p.state == relinkRunning:
		return m, nil
	case p.state == relinkAsking && len(p.found) > 0:
		p.state, p.sel = relinkPicking, 0
		return m, nil
	}
	if p.cancel != nil {
		p.cancel()
	}
	return m.popLayer(), nil
}

func (p *relinkPopup) choose(m Model, o relinkOption) (Model, tea.Cmd) {
	switch {
	case o.do == relinkNo:
		return p.back(m)
	case o.do == relinkFolder:
		return m.openRelinkChoose(p.old)
	case p.state == relinkPicking:
		p.ask(p.found[p.sel])
		return m, nil
	}
	if m.relinkRefused() {
		m.statusMsg = i18n.T("an operation is running")
		return m, nil
	}
	p.state = relinkRunning
	req := domain.RelinkRequest{OldMain: p.old, NewMain: p.target.Main, ReposState: m.statePath}
	return m, func() tea.Msg {
		rep, err := domain.RelinkRepository(context.Background(), req, nil)
		return relinkDoneMsg{p: p, report: rep, err: err}
	}
}

// relinkSaved names what is saved for the repository, "" when nothing is.
func relinkSaved(n map[string]int) string {
	var parts []string
	add := func(kind string, one string, many func(int) string) {
		switch c := n[kind]; {
		case c == 1:
			parts = append(parts, one)
		case c > 1:
			parts = append(parts, many(c))
		}
	}
	add("notes", i18n.T("1 note"), func(c int) string { return i18n.T("%d notes", c) })
	add("bookmark", i18n.T("1 bookmark"), func(c int) string { return i18n.T("%d bookmarks", c) })
	add("shelf", i18n.T("1 shelved item"), func(c int) string { return i18n.T("%d shelved items", c) })
	add("previews", i18n.T("1 saved comparison"), func(c int) string { return i18n.T("%d saved comparisons", c) })
	add("agents", i18n.T("1 agent session"), func(c int) string { return i18n.T("%d agent sessions", c) })
	add("prefix", i18n.T("1 branch prefix"), func(c int) string { return i18n.T("%d branch prefixes", c) })
	add("profile", i18n.T("1 profile"), func(c int) string { return i18n.T("%d profiles", c) })
	add("texttemplates", i18n.T("1 text template"), func(c int) string { return i18n.T("%d text templates", c) })
	add("config", i18n.T("private config"), nil)
	return strings.Join(parts, ", ")
}

// text is the state's words above its options.
func (p *relinkPopup) text() []string {
	name := filepath.Base(p.old)
	switch p.state {
	case relinkSearching:
		return []string{i18n.T("Looking for %s…", name)}
	case relinkPicking:
		return []string{i18n.T("Several repositories carry the ID of %s: one is it, the others are copies. Which one is it?", name)}
	case relinkNotFound:
		out := []string{
			i18n.T("%s was not found.", name),
			i18n.T("gg looked in the folders beside %s and in the repositories it knows.", p.old),
		}
		if p.truncated {
			out = append(out, i18n.T("There are too many folders there: not all were looked into."))
		}
		return out
	case relinkRunning:
		return []string{i18n.T("Reconnecting %s…", name)}
	case relinkFailed:
		return []string{p.err}
	case relinkReported:
		return p.left
	}
	out := []string{i18n.T("Reconnect %s?", name), "  " + i18n.T("was  %s", p.old), "  " + i18n.T("now  %s", p.target.Main)}
	if s := relinkSaved(p.saved); s != "" {
		out = append(out, i18n.T("Saved for it: %s", s))
	} else {
		out = append(out, i18n.T("Nothing is saved for it but its place in the lists."))
	}
	if !p.target.Certain {
		out = append(out, "", i18n.T("gg cannot confirm that this is the same repository."))
	}
	if p.target.ParentGone {
		out = append(out, "", i18n.T("The folder that held the old path is gone too: its drive may only be unmounted, and this one a copy."))
	}
	return out
}

func (p *relinkPopup) hint() string {
	switch p.state {
	case relinkSearching:
		return i18n.T("[esc] stop")
	case relinkRunning:
		return i18n.T("this cannot be interrupted; it takes a moment")
	}
	return i18n.T("[↑/↓] select  [enter] choose  [esc] back")
}

func (p *relinkPopup) render(m Model, below string) string {
	w, h := m.overlayDims()
	lines, opts := p.text(), p.options()
	widest := lipgloss.Width(p.hint())
	for _, l := range lines {
		widest = max(widest, lipgloss.Width(l))
	}
	for _, o := range opts {
		widest = max(widest, lipgloss.Width(o.label)+2)
	}
	inner := popupFitWidth(w, p.maximized, popupWideInnerWidth(w), widest)
	textW := popupTextWidth(inner)
	var b strings.Builder
	for _, l := range lines {
		if strings.HasPrefix(l, "  ") && lipgloss.Width(l) > textW { // a path: its middle goes, not its end
			b.WriteString(elideNoticeRow(l, textW) + "\n")
			continue
		}
		for _, seg := range wrapWords(l, textW) {
			b.WriteString(seg + "\n")
		}
	}
	if len(opts) > 0 {
		b.WriteString("\n")
	}
	for i, o := range opts {
		label := elidePath(o.label, textW-2)
		if i == p.sel {
			b.WriteString(st().selectedRow.Render("> "+label) + "\n")
		} else {
			b.WriteString("  " + label + "\n")
		}
	}
	for _, seg := range wrapWords(p.hint(), textW) {
		b.WriteString("\n" + seg)
	}
	return overlayCenter(clipToHeight(below, h), popupBox(inner, b.String()), w, h)
}
