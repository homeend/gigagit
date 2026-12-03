package tui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/diagram"
	"github.com/homeend/gigagit/internal/promptstate"
	"github.com/homeend/gigagit/internal/textdiff"
)

func mdFlow(nodes ...string) string {
	return "# T\n\nBefore.\n\n```mermaid\ngraph LR\n" + strings.Join(nodes, " --> ") + "\n```\n\nAfter.\n"
}

// mdAnswer resolves the question on screen with opt and runs what follows:
// the background drawing pass, then its message.
func mdAnswer(t *testing.T, m Model, opt string) Model {
	t.Helper()
	if m.modal == nil {
		t.Fatal("no question on screen")
	}
	nm, _ := m.resolveModal(opt)
	return mdDrawPass(t, nm.(Model))
}

// mdDrawPass is what Update's tail does: start the pass the view needs, run
// it, deliver its message.
func mdDrawPass(t *testing.T, m Model) Model {
	t.Helper()
	m, cmd := m.syncDiagrams()
	if cmd == nil {
		return m
	}
	msg, ok := cmd().(mdDiagramsMsg)
	if !ok {
		t.Fatal("the pass did not answer with its message")
	}
	m, _ = m.handleMdDiagrams(msg)
	if l := layerOf[*mdDiffLayer](m); l != nil {
		l.render(m, "") // lay out with what was drawn
	}
	return m
}

func mdBody(m Model, l *mdDiffLayer) string {
	return strings.Join(mdScreen(m, l)[1:], "\n")
}

func TestMdDiagramsAreAskedForBeforeAnythingIsDrawn(t *testing.T) {
	t.Parallel()
	m, l := mdLayerFor(t, mdFlow("Ask", "First"), mdFlow("Ask", "First", "Then"), 160, 40)
	if m.modal == nil || !strings.Contains(m.modal.req.Prompt, "diagram") {
		t.Fatalf("no question: %+v", m.modal)
	}
	if got := m.modal.req.Options; len(got) != 4 || got[len(got)-1] != "Not now" {
		t.Fatalf("options %v: esc takes the last one, which must be Not now", got)
	}
	if l.dgOn || strings.Contains(mdBody(m, l), "┌") {
		t.Fatal("drawn before the answer")
	}
	// esc: nothing drawn, nothing remembered, no pass started
	nm, _ := m.resolveModal(abortOption(m.modal.req.Options))
	m = nm.(Model)
	if _, cmd := m.syncDiagrams(); cmd != nil || l.dgOn || l.pref.Diagrams != "" {
		t.Fatalf("Not now drew or remembered: on=%v pref=%q", l.dgOn, l.pref.Diagrams)
	}
	if !strings.Contains(mdBody(m, l), "graph LR") {
		t.Fatal("the source is gone")
	}
}

func TestMdDiagramsNoQuestionWithoutDiagramsOrForHTML(t *testing.T) {
	t.Parallel()
	if m, _ := mdLayerFor(t, "# T\n\n```go\nx := 1\n```\n", "# T\n\n```go\nx := 2\n```\n", 120, 30); m.modal != nil {
		t.Fatal("asked about a file with no diagrams")
	}
	m, why := mdModelFor("page.html", "<p>one</p>\n", "<p>two</p><pre>graph LR</pre>\n", 120, 30).openMdDiff()
	if _, ok := m.topLayer().(*mdDiffLayer); !ok {
		t.Fatalf("no view: %s", why)
	}
	if m.modal != nil {
		t.Fatal("asked about an HTML file")
	}
}

func TestMdDiagramDrawnShowsThePictureAndNamesTheFenceLines(t *testing.T) {
	t.Parallel()
	src := mdFlow("Named", "Lines")
	m, l := mdLayerFor(t, src, src+"\nMore.\n", 160, 40)
	m = mdAnswer(t, m, "Draw")
	body := mdBody(m, l)
	if !strings.Contains(body, "┌") || !strings.Contains(body, "Named") || strings.Contains(body, "graph LR") {
		t.Fatalf("not drawn:\n%s", body)
	}
	if l.pref.Diagrams != "" {
		t.Fatalf("Draw is for this view only, remembered %q", l.pref.Diagrams)
	}
	// the cursor on a drawing's row names the whole fence (lines 5–8)
	for i, d := range l.disp {
		if d.b.art != "" {
			l.row = i
			break
		}
	}
	if at := l.cursorLabel(); !strings.Contains(at, "5") || !strings.Contains(at, "8") {
		t.Fatalf("cursor label %q, want the fence's lines 5–8", at)
	}
	if note := l.diagramNote(); note != "" {
		t.Fatalf("a clean drawing left a note: %q", note)
	}
}

func TestMdDiagramChangedShowsWholeWithNoWordMarks(t *testing.T) {
	t.Parallel()
	m, l := mdLayerFor(t, mdFlow("Whole", "Old"), mdFlow("Whole", "New"), 160, 40)
	m = mdAnswer(t, m, "Draw")
	_ = m
	var artRows, changed int
	for _, d := range l.disp {
		if d.kind != mdLinePair || (d.a.art == "" && d.b.art == "") {
			continue
		}
		artRows++
		if d.rk != 0 { // textdiff.Same is the zero kind
			changed++
		}
		if len(d.ea) != 0 || len(d.eb) != 0 {
			t.Fatalf("a drawing's row carries word marks: %+v", d)
		}
	}
	if artRows == 0 || changed != artRows {
		t.Fatalf("%d of %d drawing rows changed: a changed diagram changes whole", changed, artRows)
	}
	if len(l.starts) != 1 {
		t.Fatalf("%d changes, want the one diagram", len(l.starts))
	}
}

func TestMdDiagramThatDrawsTheSameIsNoChange(t *testing.T) {
	t.Parallel()
	old := mdFlow("Same", "Picture")
	new := strings.Replace(old, "graph LR\n", "graph LR\n%% a comment draws nothing\n", 1)
	m, l := mdLayerFor(t, old, new, 160, 40)
	m = mdAnswer(t, m, "Draw")
	_ = m
	if len(l.starts) != 0 {
		t.Fatalf("%d changes for an edit that draws the same picture", len(l.starts))
	}
}

func TestMdDiagramNotDrawnKeepsItsSourceAndSaysWhy(t *testing.T) {
	t.Parallel()
	src := "# T\n\n```mermaid\nclassDiagram\nKeeps <|-- Source\n```\n"
	m, l := mdLayerFor(t, src, src+"\nMore.\n", 160, 40)
	m = mdAnswer(t, m, "Draw")
	if !strings.Contains(mdBody(m, l), "classDiagram") {
		t.Fatal("the source of an undrawn diagram is gone")
	}
	if head := mdHeader(m, l); !strings.Contains(head, "1 diagram not drawn") {
		t.Fatalf("header does not say why: %q", head)
	}
}

func TestMdDiagramKeyTogglesAndIsRemembered(t *testing.T) {
	t.Parallel()
	src := mdFlow("Toggle", "Key")
	m, l := mdLayerFor(t, src, src+"\nMore.\n", 160, 40)
	nm, _ := m.resolveModal("Not now")
	m = nm.(Model)
	m = mdDrawPass(t, mdKey(m, l, "g"))
	if !l.dgOn || l.pref.Diagrams != promptstate.DiagramsOn || !strings.Contains(mdBody(m, l), "┌") {
		t.Fatalf("g did not draw: on=%v pref=%q", l.dgOn, l.pref.Diagrams)
	}
	m = mdKey(m, l, "g")
	if l.dgOn || l.pref.Diagrams != promptstate.DiagramsOff || !strings.Contains(mdBody(m, l), "graph LR") {
		t.Fatalf("g did not switch back: on=%v pref=%q", l.dgOn, l.pref.Diagrams)
	}
	if !strings.Contains(mdDiffHint(), "[g]") {
		t.Fatal("the hint does not name g")
	}
}

func TestMdDiagramAlwaysAndNeverAreRemembered(t *testing.T) {
	t.Parallel()
	src := mdFlow("Always", "Never")
	m, l := mdLayerFor(t, src, src+"\nMore.\n", 160, 40)
	mdAnswer(t, m, "Always draw")
	if !l.dgOn || l.pref.Diagrams != promptstate.DiagramsOn {
		t.Fatalf("Always draw: on=%v pref=%q", l.dgOn, l.pref.Diagrams)
	}
	m, l = mdLayerFor(t, src, src+"\nMore.\n", 160, 40)
	mdAnswer(t, m, "Never draw")
	if l.dgOn || l.pref.Diagrams != promptstate.DiagramsOff {
		t.Fatalf("Never draw: on=%v pref=%q", l.dgOn, l.pref.Diagrams)
	}
}

func TestMdDiagramWiderThanTheColumnIsCutAndSaid(t *testing.T) {
	t.Parallel()
	src := "# T\n\n```mermaid\nsequenceDiagram\nAVeryLongParticipantName->>AnotherVeryLongParticipantName: a message that is long enough to be wide\n```\n"
	m, l := mdLayerFor(t, src, src+"\nMore.\n", 60, 40)
	m = mdAnswer(t, m, "Draw")
	if head := mdHeader(m, l); !l.dgCut {
		t.Fatalf("a drawing past the column is not marked cut (header %q)", head)
	}
}

func TestMdDiagramInstallIsOfferedOncePerViewAndCanBeSilenced(t *testing.T) {
	t.Parallel()
	src := mdFlow("Install", "Offer")
	m, l := mdLayerFor(t, src, src+"\nMore.\n", 160, 40)
	nm, _ := m.resolveModal("Draw")
	m = nm.(Model)
	m, _ = m.syncDiagrams()
	m, _ = m.handleMdDiagrams(mdDiagramsMsg{sig: l.dgSig, missing: true, install: []string{"brew", "install", "plantuml"}})
	if m.modal == nil || !strings.Contains(m.modal.req.Prompt, "brew install plantuml") {
		t.Fatalf("no install offer: %+v", m.modal)
	}
	if got := m.modal.req.Options; got[len(got)-1] != "Not now" {
		t.Fatalf("options %v: esc must be Not now", got)
	}
	nm, cmd := m.resolveModal("Not now")
	m = nm.(Model)
	if cmd != nil {
		t.Fatal("Not now ran something")
	}
	m, _ = m.handleMdDiagrams(mdDiagramsMsg{sig: l.dgSig, missing: true, install: []string{"brew", "install", "plantuml"}})
	if m.modal != nil {
		t.Fatal("offered twice in one view")
	}
	l.dgAsked = false
	m, _ = m.handleMdDiagrams(mdDiagramsMsg{sig: l.dgSig, missing: true, install: []string{"brew", "install", "plantuml"}})
	nm, _ = m.resolveModal("Do not ask again")
	m = nm.(Model)
	if !l.pref.NoInstall {
		t.Fatal("Do not ask again was not remembered")
	}
	l.dgAsked = false
	if m, _ = m.handleMdDiagrams(mdDiagramsMsg{sig: l.dgSig, missing: true, install: []string{"brew", "install", "plantuml"}}); m.modal != nil {
		t.Fatal("offered after Do not ask again")
	}
	// no command known: no offer
	l.pref.NoInstall = false
	if m, _ = m.handleMdDiagrams(mdDiagramsMsg{sig: l.dgSig, missing: true}); m.modal != nil {
		t.Fatal("offered with no command to run")
	}
}

func TestMdDiagramPassRunsAgainOnlyWhenWhatItDrewForChanged(t *testing.T) {
	t.Parallel()
	src := mdFlow("Pass", "Again")
	m, l := mdLayerFor(t, src, src+"\nMore.\n", 160, 40)
	m = mdAnswer(t, m, "Draw")
	if _, cmd := m.syncDiagrams(); cmd != nil {
		t.Fatal("a second pass for the same texts and width")
	}
	m.width = 120
	if _, cmd := m.syncDiagrams(); cmd == nil {
		t.Fatal("no pass after the width changed")
	}
	l.dgEpoch++
	if _, cmd := m.syncDiagrams(); cmd == nil {
		t.Fatal("no pass after an install")
	}
	_ = diagram.Mermaid
}

// A pass that could not draw a fence (cut short, no room) must not leave the
// header on "drawing…" for ever: with no pass in flight the fence is source.
func TestMdDiagramMissingWithNoPassInFlightIsNotWaiting(t *testing.T) {
	t.Parallel()
	src := mdFlow("Never", "DrawnByAnyPass")
	m, l := mdLayerFor(t, src, src+"\nMore.\n", 160, 40)
	nm, _ := m.resolveModal("Draw")
	m = nm.(Model)
	m, cmd := m.syncDiagrams()
	if cmd == nil || !l.dgBusy {
		t.Fatal("no pass started")
	}
	l.render(m, "")
	if !l.dgWaiting {
		t.Fatal("a pass in flight is not shown as drawing")
	}
	// the pass answers without having drawn anything
	m, _ = m.handleMdDiagrams(mdDiagramsMsg{sig: l.dgSig})
	l.render(m, "")
	if l.dgBusy || l.dgWaiting || strings.Contains(mdHeader(m, l), "drawing") {
		t.Fatalf("still waiting with no pass in flight: busy=%v waiting=%v", l.dgBusy, l.dgWaiting)
	}
}

func TestMdDiagramInstallOfferNeverOpensOverAnotherLayer(t *testing.T) {
	t.Parallel()
	src := mdFlow("Over", "Another")
	m, l := mdLayerFor(t, src, src+"\nMore.\n", 160, 40)
	nm, _ := m.resolveModal("Draw")
	m = nm.(Model)
	m, _ = m.syncDiagrams()
	res := textdiff.Compare([]byte("a\n"), []byte("b\n"), textdiff.Options{})
	m = m.pushLayer(diffViewWith(res.Rows, res.Blocks)) // something opened over the view
	m, _ = m.handleMdDiagrams(mdDiagramsMsg{sig: l.dgSig, missing: true, install: []string{"brew", "install", "plantuml"}})
	if m.modal != nil {
		t.Fatal("the install question opened over another layer")
	}
}

func TestMdDiagramPassIsCancelledWhenTheViewCloses(t *testing.T) {
	t.Parallel()
	src := mdFlow("Cancel", "OnClose")
	m, _ := mdLayerFor(t, src, src+"\nMore.\n", 160, 40)
	nm, _ := m.resolveModal("Draw")
	m = nm.(Model)
	m, _ = m.syncDiagrams()
	if m.mdDrawCancel == nil {
		t.Fatal("the pass has no cancel")
	}
	m = m.popLayer()
	if m, _ = m.syncDiagrams(); m.mdDrawCancel != nil {
		t.Fatal("the pass outlives its view")
	}
}

// A drawing inside a list or a quote has less room than the column: cut
// there, it is said — and its rows are still one drawing (compared whole).
func TestMdNestedDiagramCutIsSaid(t *testing.T) {
	t.Parallel()
	flow := "```mermaid\nsequenceDiagram\nAlice->>Bob: a message of some length\n```\n"
	nested := ""
	for _, ln := range strings.Split(strings.TrimSuffix(flow, "\n"), "\n") {
		nested += "> > > > > " + ln + "\n"
	}
	cutAt := func(src string, w int) (bool, *mdDiffLayer) {
		m, l := mdLayerFor(t, "# T\n\n"+src, "# T\n\n"+src+"\nMore.\n", w, 40)
		m = mdAnswer(t, m, "Draw")
		mdHeader(m, l)
		return l.dgCut, l
	}
	// the narrowest window that shows the drawing whole at the top level
	w := 200
	for ; w > 30; w-- {
		if cut, _ := cutAt(flow, w-1); cut {
			break
		}
	}
	if cut, _ := cutAt(flow, w); cut {
		t.Fatalf("width %d cuts the top-level drawing", w)
	}
	cut, l := cutAt(nested, w)
	art := 0
	for _, r := range l.rows[1] {
		if r.art != "" {
			art++
		}
	}
	if art == 0 {
		t.Fatalf("the nested drawing's rows lost their name (rows %d)", len(l.rows[1]))
	}
	if !cut {
		t.Fatalf("a nested drawing cut at width %d is not said (header %q)", w, l.diagramNote())
	}
}

// A file that IS one diagram (.mmd) is drawn at once — no question, whatever
// the remembered choice — and g shows its source for this view only.
func TestDiagramFileOpensDrawn(t *testing.T) {
	t.Parallel()
	src := "graph LR\nOnlyNode --> Other\n"
	for _, pref := range []string{"", promptstate.DiagramsOff} {
		m := mdModelFor("flow.mmd", "", "", 120, 30)
		m.promptStore = promptstate.NewFileStore(filepath.Join(t.TempDir(), "prompts.toml"))
		if err := m.promptStore.SetMdDiff(promptstate.MdDiff{Diagrams: pref}); err != nil {
			t.Fatal(err)
		}
		m, why := m.openRenderedText("docs/flow.mmd", "", src, 0, nil)
		l, ok := m.topLayer().(*mdDiffLayer)
		if !ok {
			t.Fatalf("pref %q: no view: %q", pref, why)
		}
		if m.modal != nil || !l.dgOn {
			t.Fatalf("pref %q: asked (%v) or not on (%v)", pref, m.modal != nil, l.dgOn)
		}
		m = mdDrawPass(t, m)
		if body := mdBody(m, l); !strings.Contains(body, "┌") || !strings.Contains(body, "OnlyNode") || strings.Contains(body, "graph LR") {
			t.Fatalf("pref %q: not drawn:\n%s", pref, body)
		}
		m = mdKey(m, l, "g")
		if body := mdBody(m, l); !strings.Contains(body, "graph LR") || strings.Contains(body, "┌") {
			t.Fatalf("pref %q: g did not show the source:\n%s", pref, body)
		}
		if got := m.promptStore.MdDiff().Diagrams; got != pref {
			t.Fatalf("g on a diagram file rewrote the remembered choice: %q → %q", pref, got)
		}
		m = mdDrawPass(t, mdKey(m, l, "g"))
		if body := mdBody(m, l); !strings.Contains(body, "┌") {
			t.Fatalf("pref %q: g did not draw again:\n%s", pref, body)
		}
	}
}

// The diff of a diagram file: old drawing and new drawing, whole.
func TestDiagramFileDiff(t *testing.T) {
	t.Parallel()
	m, why := mdModelFor("flow.mmd", "graph LR\nA --> OldNode\n", "graph LR\nA --> NewNode\n", 160, 40).openMdDiff()
	l, ok := m.topLayer().(*mdDiffLayer)
	if !ok {
		t.Fatalf("no view: %q", why)
	}
	if m.modal != nil {
		t.Fatal("a diagram file's diff asked whether to draw")
	}
	l.render(m, "")
	m = mdDrawPass(t, m)
	body := mdBody(m, l)
	if !strings.Contains(body, "OldNode") || !strings.Contains(body, "NewNode") || !strings.Contains(body, "┌") || len(l.starts) != 1 {
		t.Fatalf("changes %d:\n%s", len(l.starts), body)
	}
	// an empty diagram file shows nothing to render
	if m2, why := mdModelFor("flow.mmd", "", "", 100, 30).openRenderedText("flow.mmd", "", "\n\n", 0, nil); why == "" {
		t.Fatalf("an empty diagram file opened: %T", m2.topLayer())
	}
}

// [ui] rendered_diff is about files that are text: a diagram file's diff
// stays the source diff (M still draws it).
func TestRenderedDiffSettingLeavesDiagramFilesAsSource(t *testing.T) {
	t.Parallel()
	for title, want := range map[string]bool{"doc.md": true, "flow.mmd": false, "seq.puml": false} {
		m := mdModelFor(title, "graph LR\nA --> B\n", "graph LR\nA --> C\n", 120, 30)
		m.cfg.UI.RenderedDiff = true
		dv := m.topLayer().(*diffView)
		m = m.autoRenderedDiff(dv, "tag", false)
		if _, got := m.topLayer().(*mdDiffLayer); got != want {
			t.Errorf("%s: opened rendered = %v, want %v", title, got, want)
		}
	}
}

// The . menu names what M shows for a diagram file.
func TestDiagramFileMenuRow(t *testing.T) {
	t.Parallel()
	m := mdModelFor("flow.mmd", "graph LR\nA --> B\n", "graph LR\nA --> C\n", 120, 30)
	if row, ok := m.mdDiffRow(); !ok || row.label != "Rendered diagram" {
		t.Fatalf("row %q (%v)", row.label, ok)
	}
}
