package tui

import (
	"context"
	"hash/fnv"
	"os"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/homeend/gigagit/internal/diagram"
	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/markdown"
	"github.com/homeend/gigagit/internal/mddiff"
	"github.com/homeend/gigagit/internal/promptstate"
)

// Diagrams in the rendered view (spec 2026-12-03-md-diagrams-design.md): a
// Mermaid or PlantUML fence is shown as its drawing once the reader said so.
//
// Drawing never runs on the UI thread. The layout only READS what
// internal/diagram already drew (diagram.Lookup); syncDiagrams — run after
// every message — starts a background pass whenever the texts, the column
// width or the switch changed, and its message lays the view out again.

// mdArtIndent is the two columns a code row is indented by.
const mdArtIndent = 2

// mdDiagramsMsg is a background drawing pass, finished.
type mdDiagramsMsg struct {
	sig     string
	missing bool     // a PlantUML fence, and no usable PlantUML
	install []string // the command that would install it (nil: none known)
}

// mdInstallDoneMsg is the install command, returned from the terminal.
type mdInstallDoneMsg struct {
	script string
	err    error
}

// mdArtID names one drawing: rows of the same drawing compare equal, rows of
// two different drawings never do (md_diff.go mdRowsText), so a changed
// diagram shows whole — old picture, new picture.
func mdArtID(b markdown.Block) string {
	h := fnv.New64a()
	for _, l := range b.Lines {
		h.Write([]byte(l.Text))
		h.Write([]byte{'\n'})
	}
	return b.Diagram + ":" + strconv.FormatUint(h.Sum64(), 36)
}

// diagramCount is how many diagrams the file holds: the new text's, or the
// old one's when the new text has none (a deleted file, a removed diagram).
func (l *mdDiffLayer) diagramCount() int {
	if !l.kind.Diagrams() {
		return 0
	}
	docs := l.parsed()
	if n := len(diagram.Fences(docs[1])); n > 0 {
		return n
	}
	return len(diagram.Fences(docs[0]))
}

// diagramOptions is how this view asks for a drawing at column width colW.
func mdDiagramOptions(colW int) diagram.Options {
	return diagram.Options{Format: diagram.Text, Width: max(colW-mdArtIndent, 20)}
}

// drawn is doc with its diagram fences replaced by what is already drawn
// for column width colW; it notes what is still missing and why others were
// not drawn.
func (l *mdDiffLayer) drawn(doc markdown.Doc, colW int, side int) markdown.Doc {
	if !l.dgOn || !l.kind.Diagrams() {
		return doc
	}
	p := &diagram.Picked{Options: mdDiagramOptions(colW)}
	out := diagram.Replace(doc, func(f diagram.Fence) (diagram.Drawn, bool) {
		return p.Pick(f)
	})
	// Missing with no pass in flight means the pass could not draw it (cut
	// short, or the cache had no room): it stays source rather than
	// "drawing…" for ever.
	l.dgWaiting = l.dgWaiting || (p.Missed > 0 && l.dgBusy)
	l.dgNotes[side] = p.Notes
	return out
}

// mdArtCut reports whether the layout cut a drawing's row: wider than the
// room it had — the column, less what a list or a quote around it takes.
func mdArtCut(rows []mdRow) bool {
	for _, r := range rows {
		if r.art != "" && r.cut {
			return true
		}
	}
	return false
}

// mdDiagramWhy is one refusal as the reader's line.
func mdDiagramWhy(d diagram.Drawn) string {
	switch d.Reason {
	case diagram.Unsupported:
		return i18n.T("this diagram type cannot be drawn")
	case diagram.Failed:
		if d.Detail != "" {
			return i18n.T("the diagram has an error: %s", d.Detail)
		}
		return i18n.T("the diagram has an error")
	case diagram.TooLarge:
		return i18n.T("the diagram is too large")
	case diagram.TooMany:
		return i18n.T("too many diagrams in this file")
	case diagram.ToolMissing:
		return i18n.T("PlantUML is not installed")
	case diagram.ToolOld:
		return i18n.T("PlantUML %s is too old to run safely", d.Detail)
	case diagram.TimedOut:
		return i18n.T("drawing took too long")
	case diagram.SequenceOnly:
		return i18n.T("PlantUML draws only sequence diagrams as text")
	}
	return ""
}

// diagramNote is the header's word on the diagrams: still drawing, or the
// first reason one was not drawn (and how many), or that one is cut.
func (l *mdDiffLayer) diagramNote() string {
	switch {
	case !l.dgOn:
		return ""
	case l.dgWaiting:
		return i18n.T("  (drawing diagrams…)")
	}
	notes := l.dgNotes[1] // the file as it is now; the old text's when that one is clean
	if len(notes) == 0 {
		notes = l.dgNotes[0]
	}
	switch {
	case len(notes) == 1:
		return i18n.T("  (1 diagram not drawn: %s)", mdDiagramWhy(notes[0]))
	case len(notes) > 1:
		return i18n.T("  (%d diagrams not drawn: %s)", len(notes), mdDiagramWhy(notes[0]))
	case l.dgCut:
		return i18n.T("  (diagram cut: wider than the column)")
	}
	return ""
}

// askDiagrams raises the question the view opens with when the file holds n
// diagrams and no answer is remembered. Esc is "Not now".
func (m Model) askDiagrams(n int) Model {
	prompt := i18n.T("This file has %d diagrams. Draw them?", n)
	if n == 1 {
		prompt = i18n.T("This file has a diagram. Draw it?")
	}
	m.modal = &decisionState{
		repo: "", // not repository state
		req: engine.DecisionRequest{
			ID:      "md-diagrams",
			Prompt:  prompt,
			Options: []string{"Draw", "Always draw", "Never draw", "Not now"},
		},
		onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
			l := layerOf[*mdDiffLayer](m)
			if l == nil {
				return m, nil
			}
			switch opt {
			case "Draw":
				l.dgOn = true
			case "Always draw":
				l.dgOn = true
				l.pref.Diagrams = promptstate.DiagramsOn
				l.savePref(m)
			case "Never draw":
				l.pref.Diagrams = promptstate.DiagramsOff
				l.savePref(m)
			}
			return m, nil
		},
	}
	return m
}

// savePref remembers the view's choices.
func (l *mdDiffLayer) savePref(m Model) {
	if m.promptStore != nil {
		_ = m.promptStore.SetMdDiff(l.pref)
	}
}

// toggleDiagrams is g: diagrams on/off, remembered.
func (l *mdDiffLayer) toggleDiagrams(m Model) Model {
	if !l.kind.Diagrams() {
		m.statusMsg = i18n.T("diagrams: markdown files only")
		return m
	}
	l.dgOn = !l.dgOn
	l.dgAsked = false
	if l.dgOn {
		diagram.Recheck() // a tool installed outside gg is found by switching on again
		l.dgEpoch++
	}
	if l.kind.Diagram() {
		// a diagram file: the drawing ↔ its source, for this view only — the
		// remembered choice is about diagrams INSIDE a markdown file
		return m
	}
	if l.dgOn {
		l.pref.Diagrams = promptstate.DiagramsOn
		if l.diagramCount() == 0 {
			m.statusMsg = i18n.T("diagrams on — this file has none")
		}
	} else {
		l.pref.Diagrams = promptstate.DiagramsOff
	}
	l.savePref(m)
	return m
}

// syncDiagrams starts a background drawing pass when the rendered view
// shows diagrams and what it shows them for (the texts, the column width)
// is not what the last pass drew. Run after every message.
func (m Model) syncDiagrams() (Model, tea.Cmd) {
	if m.layers == nil {
		return m, nil
	}
	l := layerOf[*mdDiffLayer](m)
	if l == nil || !l.dgOn || !l.kind.Diagrams() {
		if m.mdDrawCancel != nil { // the view closed, or diagrams went off: stop its pass
			m.mdDrawCancel()
			m.mdDrawCancel = nil
		}
		return m, nil
	}
	old, new := l.old, l.new
	if _, d, ok := l.noteSource(m); ok && !d.loading && len(d.full) > 0 && (&d.full[0] != l.srcAt || len(d.full) != l.srcLen) {
		// the diff below was reloaded and the view has not read it yet
		if o, n := mdDiffTexts(d.full); len(o) <= markdown.MaxInput && len(n) <= markdown.MaxInput {
			old, new = o, n
		}
	}
	w, _ := m.overlayDims()
	colW, _ := l.geometry(m, w)
	h := fnv.New64a()
	h.Write([]byte(old))
	h.Write([]byte{0})
	h.Write([]byte(new))
	sig := strconv.Itoa(colW) + "/" + strconv.FormatUint(h.Sum64(), 36) + "/" + strconv.Itoa(l.dgEpoch)
	if sig == l.dgSig {
		return m, nil
	}
	l.dgSig, l.dgBusy = sig, true
	if m.mdDrawCancel != nil {
		m.mdDrawCancel() // one pass at a time: a resize drag must not stack them
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.mdDrawCancel = cancel
	kind, opts := l.kind, mdDiagramOptions(colW)
	return m, func() tea.Msg {
		msg := mdDiagramsMsg{sig: sig}
		for _, text := range []string{old, new} {
			fences := diagram.Fences(mddiff.Parse(kind, text))
			diagram.DrawAll(ctx, fences, opts, nil)
			for i, f := range fences {
				if i >= diagram.MaxPerDoc {
					break
				}
				if d, ok := diagram.Lookup(f.Kind, f.Src, opts); ok && (d.Reason == diagram.ToolMissing || d.Reason == diagram.ToolOld) {
					msg.missing = true
				}
			}
		}
		if msg.missing && ctx.Err() == nil {
			if argv, err := diagram.InstallCommand(ctx); err == nil {
				msg.install = argv
			}
		}
		return msg
	}
}

// handleMdDiagrams lays the view out again with what was drawn, and — once
// per view — offers to install PlantUML when that is what was missing.
func (m Model) handleMdDiagrams(msg mdDiagramsMsg) (Model, tea.Cmd) {
	l := layerOf[*mdDiffLayer](m)
	if l == nil {
		return m, nil
	}
	l.dgGen++
	if msg.sig != l.dgSig {
		return m, nil // an older pass: the one for what is on screen is still running
	}
	l.dgBusy = false
	if top, _ := m.topLayer().(*mdDiffLayer); top != l {
		return m, nil // something is open over the view: no question on top of it
	}
	if !msg.missing || len(msg.install) == 0 || l.dgAsked || l.pref.NoInstall || m.modal != nil {
		return m, nil
	}
	l.dgAsked = true
	return m.askInstallPlantUML(msg.install), nil
}

// askInstallPlantUML offers the install command. Esc is "Not now".
func (m Model) askInstallPlantUML(argv []string) Model {
	command := strings.Join(argv, " ")
	m.modal = &decisionState{
		repo: "", // not repository state
		req: engine.DecisionRequest{
			ID:      "md-diagrams-install",
			Prompt:  i18n.T("PlantUML is not installed. Install it now?") + "\n" + command,
			Options: []string{"Install", "Do not ask again", "Not now"},
		},
		onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
			switch opt {
			case "Install":
				return m.installPlantUML(command)
			case "Do not ask again":
				if l := layerOf[*mdDiffLayer](m); l != nil {
					l.pref.NoInstall = true
					l.savePref(m)
				}
			}
			return m, nil
		},
	}
	return m
}

// installPlantUML runs the install command in the terminal (the user sees
// it, and can answer a password prompt), then looks the tool up again.
func (m Model) installPlantUML(command string) (Model, tea.Cmd) {
	if !m.opsIdle() {
		m.statusMsg = i18n.T("an operation is running — install when it finishes")
		return m, nil
	}
	cmd, script, err := shellCommandExec(m.currentWorktree, command, os.Getenv)
	if err != nil {
		m.statusMsg = i18n.T("shell: %s", err.Error())
		return m, nil
	}
	return m, handover(cmd, func(err error) tea.Msg {
		return mdInstallDoneMsg{script: script, err: err}
	})
}

// handleMdInstallDone forgets what was known about the tool, so the next
// pass looks again and draws.
func (m Model) handleMdInstallDone(msg mdInstallDoneMsg) (Model, tea.Cmd) {
	if msg.script != "" {
		_ = os.Remove(msg.script)
	}
	diagram.Recheck()
	if l := layerOf[*mdDiffLayer](m); l != nil {
		l.dgEpoch++ // a new pass, whatever the last one drew
	}
	m.statusMsg = i18n.T("looking for PlantUML again…")
	return m, nil
}
