package tui

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/homeend/gigagit/internal/i18n"
)

// N / P in the rendered view: the next / previous file of the list the view
// was opened from that CAN be rendered (mddiff.KindOf), opened rendered —
// files in between are passed over. One press, no wrap. The view closes
// first: its notes, copy and go-to-line must never act on another file's
// diff while that one loads.
//
// Where the list comes from: the diff's own source list (the Files / Staged
// panels, a commit's files), a stacked diff's files, or the files of an
// overview split's stacked pane. A file viewer, a preview and blame hold one
// file: the key says so.

// mdStepWant is the rendered view owed to a single-file diff still loading.
type mdStepWant struct {
	dv   *diffView // the view that was stepped: a diff opened anew is another one
	tag  string    // the load it waits for
	auto bool      // the view it replaces stood for its diff ([ui] rendered_diff)
}

func (l *mdDiffLayer) stepFile(m Model, dir int) (Model, tea.Cmd) {
	none := i18n.T("rendered view: no next file to render")
	if dir < 0 {
		none = i18n.T("rendered view: no previous file to render")
	}
	if l.file {
		if l.stack == nil {
			m.statusMsg = i18n.T("rendered view: this is one file")
			return m, nil
		}
		return l.stepStackPane(m, dir, none)
	}
	v := m.diffLayer()
	if v == nil {
		m.statusMsg = none
		return m, nil
	}
	if v.stk != nil {
		next := -1
		for i := v.curFile() + dir; i >= 0 && i < len(v.stk.files); i += dir {
			if f := v.stk.files[i]; !f.summary && renderedPath(f.path) {
				next = i
				break
			}
		}
		if next < 0 {
			m.statusMsg = none
			return m, nil
		}
		m = m.popLayer()
		v.goToStackFile(next, m.diffBodyRows())
		v.syncStackTitle()
		m, cmd := m.pumpStack()
		// a conflicted file is never sent for: say so now rather than wait
		if f := v.stk.files[next]; f.load == stackLoaded || f.conflict {
			return m.openStepped(false), cmd
		}
		v.stk.mdWant, v.stk.mdWantGen = next+1, v.stk.gen
		return m, cmd
	}
	k := slices.IndexFunc(m.diffFileSequence(dir), renderedPath)
	if k < 0 {
		m.statusMsg = none
		return m, nil
	}
	auto, was := l.auto, m.diffTag
	m = m.popLayer()
	tm, cmd := m.stepDiffFileBy(dir, k+1)
	m = tm.(Model)
	if m.diffTag == was { // nothing was opened (a terminal too narrow for a diff): the file read stays
		return m.openStepped(auto), cmd
	}
	m.mdStep = &mdStepWant{dv: v, tag: m.diffTag, auto: auto}
	return m, cmd
}

// openStepped opens the rendered view over the file a step landed on; a diff
// that cannot be rendered stays the source diff, with the reason.
func (m Model) openStepped(auto bool) Model {
	nm, why := m.openMdDiff()
	if why != "" {
		nm.diffNotice = why
		return nm
	}
	if l, ok := nm.topLayer().(*mdDiffLayer); ok {
		l.auto = auto
	}
	return nm
}

// drainMdStep runs when a single-file diff's load lands: the view a file
// step owes it, else what [ui] rendered_diff asks for. A step the reader
// walked away from (another diff, something opened over it) is dropped.
func (m Model) drainMdStep(dv *diffView, tag string, parked bool) Model {
	w := m.mdStep
	if w == nil || w.tag != tag || w.dv != dv {
		m.mdStep = nil
		return m.autoRenderedDiff(dv, tag, parked)
	}
	m.mdStep = nil
	if parked || mdStepBusy(m, dv) {
		return m
	}
	return m.openStepped(w.auto)
}

// drainMdWant is drainMdStep for a stacked diff: file idx just arrived.
func (m Model) drainMdWant(v *diffView, idx int) Model {
	if v.stk == nil || v.stk.mdWant != idx+1 {
		return m
	}
	fresh := v.stk.mdWantGen == v.stk.gen // a stack built anew holds other files at this index
	v.stk.mdWant = 0
	if !fresh || v.curFile() != idx || mdStepBusy(m, v) {
		return m
	}
	return m.openStepped(false)
}

// mdStepBusy: the reader is doing something on the loading diff (a search, a
// selection, a menu, a question) — the view must not take their next key.
func mdStepBusy(m Model, dv *diffView) bool {
	return m.modal != nil || m.actionMenu != nil || m.topLayer() != layer(dv) ||
		dv.search.typing || dv.search.active() || dv.cs.on || dv.lsel.on
}

// stepStackPane is the step in an overview split's stacked pane: the cursor
// goes to the file's header and M's own open runs there — a file that is
// folded or not read yet stays as it is, with the reason.
func (l *mdDiffLayer) stepStackPane(m Model, dir int, none string) (Model, tea.Cmd) {
	p := l.stack
	if m.splitLayer() != p.sv || p.sv.right != p { // the pane the view was opened from is gone
		m.statusMsg = none
		return m, nil
	}
	next := -1
	for i := p.stackFileIndex(m) + dir; i >= 0 && i < len(p.stream.files); i += dir {
		if renderedPath(p.stream.files[i].path) {
			next = i
			break
		}
	}
	if next < 0 {
		m.statusMsg = none
		return m, nil
	}
	m = m.popLayer()
	rows, _ := p.sv.geomOf(m, p)
	p.d.p.cur = p.stream.files[next].hdr
	p.d.p.ensureCursorVisible(rows)
	cmd := p.pump(m)
	return m.openRenderedStackFile(p), cmd
}

// mdHintDrop is what a key line loses, in this order, on a terminal too
// narrow for all of it: every key stays in the ? help.
var mdHintDrop = []string{"[g]", "[:]", "[c]", "[enter]", "[r]", "[d]", "[f]", "[h]", "[tab]", "[N/P]", "[n/p]"}

// fitHint drops entries of a key line (two spaces apart, each starting with
// its key) until it fits w, instead of cutting the last ones mid-word.
func fitHint(hint string, w int) string {
	parts := strings.Split(hint, "  ")
	for _, key := range mdHintDrop {
		if lipgloss.Width(strings.Join(parts, "  ")) <= w {
			break
		}
		parts = slices.DeleteFunc(parts, func(p string) bool { return strings.HasPrefix(p, key+" ") })
	}
	return strings.Join(parts, "  ")
}
