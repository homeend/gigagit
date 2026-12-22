package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/theme"
)

func ttItems(n int) []model.TextTemplate {
	out := make([]model.TextTemplate, n)
	for i := range out {
		out[i] = model.TextTemplate{ID: fmt.Sprintf("t%02d", i), Title: fmt.Sprintf("Template %02d", i), Body: fmt.Sprintf("body %02d <user:who> <date>", i)}
	}
	return out
}

func TestTextTemplatesBrowseMoveAndClamp(t *testing.T) {
	t.Parallel()
	v := &textTemplatesView{items: ttItems(3), bodyScroll: 4}
	v.update(Model{}, keyMsg("down"))
	if v.sel != 1 || v.bodyScroll != 0 {
		t.Fatalf("down: sel %d scroll %d (moving the selection resets the body scroll)", v.sel, v.bodyScroll)
	}
	v.update(Model{}, keyMsg("down"))
	v.update(Model{}, keyMsg("down"))
	if v.sel != 2 {
		t.Fatalf("sel ran past the end: %d", v.sel)
	}
	v.update(Model{}, keyMsg("up"))
	if v.sel != 1 {
		t.Fatalf("up: %d", v.sel)
	}
}

func TestTextTemplatesBoxShowsListBodyAndVariables(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}
	v := &textTemplatesView{items: ttItems(12), sel: 1}
	box := plain(v.box(m))
	for _, want := range []string{"Text templates", "> Template 01", "body 01 <user:who> <date>", "Variables: who", "Automatic: <date>", "[enter] fill"} {
		if !strings.Contains(box, want) {
			t.Errorf("box misses %q\n%s", want, box)
		}
	}
	// 8 list rows at most: rows 00–07 are shown, 08 is not.
	if !strings.Contains(box, "Template 07") || strings.Contains(box, "Template 08") {
		t.Errorf("list is not capped at 8 rows\n%s", box)
	}
}

// The hints sit under a blank line (popup rule), and the box fits the screen.
func TestTextTemplatesBoxFitsAndHintsHaveBlankAbove(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a long line of template text ", 12)
	items := ttItems(12)
	items[0].Body = strings.Repeat(long+"\n", 60)
	for _, size := range [][2]int{{80, 24}, {100, 40}, {60, 20}} {
		m := Model{width: size[0], height: size[1]}
		for _, maxed := range []bool{false, true} {
			v := &textTemplatesView{items: items}
			v.maximized = maxed
			lines := strings.Split(strings.TrimRight(plain(v.box(m)), "\n"), "\n")
			if len(lines) > size[1] {
				t.Errorf("%v maxed=%v: box is %d lines tall", size, maxed, len(lines))
			}
			hint := -1
			for i, l := range lines {
				if lipgloss.Width(l) > size[0] {
					t.Errorf("%v: line %d is %d wide", size, i, lipgloss.Width(l))
				}
				if hint < 0 && strings.Contains(l, "[enter] fill") {
					hint = i
				}
			}
			if hint < 1 || strings.Trim(lines[hint-1], " ║│") != "" {
				t.Errorf("%v maxed=%v: no blank line above the hints\n%s", size, maxed, strings.Join(lines, "\n"))
			}
		}
	}
}

func TestTextTemplatesBodyScrolls(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}
	var b strings.Builder
	for i := 0; i < 50; i++ {
		fmt.Fprintf(&b, "line %02d\n", i)
	}
	v := &textTemplatesView{items: []model.TextTemplate{{ID: "a", Title: "A", Body: b.String()}}}
	if box := plain(v.box(m)); !strings.Contains(box, "line 00") || strings.Contains(box, "line 40") {
		t.Fatalf("top of the body:\n%s", box)
	}
	v.update(m, keyMsg("pgdown"))
	if box := plain(v.box(m)); strings.Contains(box, "line 00") {
		t.Fatalf("pgdown did not scroll:\n%s", box)
	}
	for i := 0; i < 20; i++ {
		v.update(m, keyMsg("pgdown"))
	}
	if box := plain(v.box(m)); !strings.Contains(box, "line 49") {
		t.Fatalf("the scroll must clamp at the end:\n%s", box)
	}
	v.update(m, keyMsg("pgup"))
	if box := plain(v.box(m)); strings.Contains(box, "line 49") {
		t.Fatalf("pgup from the clamped end did not move:\n%s", box)
	}
}

func TestTextTemplatesEmptyAndLoading(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}
	if box := plain((&textTemplatesView{loading: true}).box(m)); !strings.Contains(box, "(loading…)") {
		t.Errorf("loading box:\n%s", box)
	}
	if box := plain((&textTemplatesView{}).box(m)); !strings.Contains(box, "(none yet — [n] to add)") {
		t.Errorf("empty box:\n%s", box)
	}
}

func TestAltXOpensTextTemplates(t *testing.T) {
	t.Parallel()
	m := loadedModel(t)
	out, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}, Alt: true})
	if layerOf[*textTemplatesView](out.(Model)) == nil || cmd == nil {
		t.Fatal("alt+x did not open the text templates window")
	}
}

func TestTextTemplatesSwallowsKeysAndEscCloses(t *testing.T) {
	t.Parallel()
	m := loadedModel(t).pushLayer(&textTemplatesView{items: ttItems(2)})
	out, _ := m.Update(keyMsg("p")) // a global key: pull
	mm := out.(Model)
	if layerOf[*textTemplatesView](mm) == nil || mm.running {
		t.Fatal("a global key leaked through the window")
	}
	out, _ = mm.Update(keyMsg("esc"))
	if layerOf[*textTemplatesView](out.(Model)) != nil {
		t.Fatal("esc did not close the window")
	}
}

func TestTextTemplatesDataMsgSelectsRow(t *testing.T) {
	t.Parallel()
	m := Model{}.pushLayer(&textTemplatesView{loading: true})
	out, _ := m.Update(textTemplatesDataMsg{items: ttItems(5), selectID: "t03", status: "saved"})
	mm := out.(Model)
	v := layerOf[*textTemplatesView](mm)
	if v.loading || v.sel != 3 || mm.statusMsg != "saved" {
		t.Fatalf("loading %v sel %d status %q", v.loading, v.sel, mm.statusMsg)
	}
	// A shrunken list clamps the cursor.
	out, _ = mm.Update(textTemplatesDataMsg{items: ttItems(2)})
	if v := layerOf[*textTemplatesView](out.(Model)); v.sel != 1 {
		t.Fatalf("sel after shrink = %d", v.sel)
	}
}

func TestTextTemplatesEnterWithVariablesOpensFill(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}
	v := &textTemplatesView{items: []model.TextTemplate{{ID: "a", Title: "A", Body: "<user:one> if a < b <user:two>"}}}
	_, cmd := v.update(m, keyMsg("enter"))
	if v.mode != ttFill || cmd != nil || len(v.fill.labels) != 2 || v.fill.labels[1] != "two" {
		t.Fatalf("mode %v labels %v", v.mode, v.fill.labels)
	}
	box := plain(v.box(m))
	for _, want := range []string{"A — fill variables (1/2)", "> one:", "[enter/tab] next"} {
		if !strings.Contains(box, want) {
			t.Errorf("fill box misses %q\n%s", want, box)
		}
	}
	v.update(m, keyMsg("x"))
	_, cmd = v.update(m, keyMsg("enter")) // to the second field
	if cmd != nil || !strings.Contains(plain(v.box(m)), "A — fill variables (2/2)") {
		t.Fatalf("enter on the first field must move on:\n%s", plain(v.box(m)))
	}
	_, cmd = v.update(m, keyMsg("enter")) // the last field: render
	if cmd == nil || v.fill.inputs()["one"] != "x" {
		t.Fatalf("enter on the last field must render (inputs %v)", v.fill.inputs())
	}
	v.update(m, keyMsg("esc")) // gives up on the render, back in the fields
	if v.mode != ttFill || v.rendering {
		t.Fatalf("esc while rendering: mode %v rendering %v", v.mode, v.rendering)
	}
	v.update(m, keyMsg("esc"))
	if v.mode != ttBrowse {
		t.Fatalf("esc: mode %v", v.mode)
	}
}

func TestTextTemplatesEnterWithoutVariablesRenders(t *testing.T) {
	t.Parallel()
	v := &textTemplatesView{items: []model.TextTemplate{{ID: "a", Title: "A", Body: "plain"}}}
	_, cmd := v.update(Model{}, keyMsg("enter"))
	if v.mode != ttBrowse || cmd == nil {
		t.Fatalf("no variables: want a render command (mode %v, cmd nil %v)", v.mode, cmd == nil)
	}
	// Nothing selected: nothing happens.
	if _, cmd := (&textTemplatesView{}).update(Model{}, keyMsg("enter")); cmd != nil {
		t.Fatal("enter on an empty list issued a command")
	}
}

func TestTextTemplateRenderedMsgShowsText(t *testing.T) {
	t.Parallel()
	v := &textTemplatesView{items: []model.TextTemplate{{ID: "a", Title: "A", Body: "x"}}, rendering: true, renderGen: 3}
	m := Model{width: 100, height: 40}.pushLayer(v)
	out, _ := m.Update(textTemplateRenderedMsg{gen: 3, text: "Hello Ann\nsecond", seqNames: []string{"n"}})
	if v.mode != ttRendered {
		t.Fatalf("mode %v", v.mode)
	}
	box := plain(v.box(out.(Model)))
	for _, want := range []string{"A — rendered", "Hello Ann", "second", "[y] copy and close"} {
		if !strings.Contains(box, want) {
			t.Errorf("rendered box misses %q\n%s", want, box)
		}
	}
}

func TestTextTemplateRenderErrorOffersOnlyEsc(t *testing.T) {
	t.Parallel()
	v := &textTemplatesView{items: []model.TextTemplate{{ID: "a", Title: "A", Body: "x"}}, rendering: true}
	m := Model{width: 100, height: 40}.pushLayer(v)
	out, _ := m.Update(textTemplateRenderedMsg{err: errors.New("template: boom")})
	box := plain(v.box(out.(Model)))
	if !strings.Contains(box, "boom") || strings.Contains(box, "template: boom") || strings.Contains(box, "[y]") {
		t.Fatalf("error box:\n%s", box)
	}
	mm, cmd := v.update(out.(Model), keyMsg("y"))
	if cmd != nil || layerOf[*textTemplatesView](mm) == nil {
		t.Fatal("y on an error must do nothing")
	}
}

// y copies and closes the WHOLE window (user ruling) — once the copy worked;
// only then are the text's <seq:…> counters consumed.
func TestTextTemplatesYCopiesAndCloses(t *testing.T) {
	t.Parallel()
	var copied string
	m := loadedModel(t)
	m.clipWrite = func(_ io.Writer, s string) (string, error) { copied = s; return "", nil }
	v := &textTemplatesView{mode: ttRendered, rendered: "final text", seqNames: []string{"ycopy"}, items: []model.TextTemplate{{ID: "a", Title: "A"}}}
	m = m.pushLayer(v)
	out, cmd := v.update(m, keyMsg("y"))
	if cmd == nil || !v.copying {
		t.Fatal("no copy command")
	}
	// A second y while the copy runs does nothing.
	if _, again := v.update(out, keyMsg("y")); again != nil {
		t.Fatal("y repeated while copying")
	}
	res, _ := out.Update(cmd())
	mm := res.(Model)
	if copied != "final text" || layerOf[*textTemplatesView](mm) != nil || mm.statusMsg == "" {
		t.Fatalf("copied %q, window open %v, status %q", copied, layerOf[*textTemplatesView](mm) != nil, mm.statusMsg)
	}
	if next, _, _ := m.svc.RenderTextTemplate(context.Background(), "<seq:ycopy>", nil); next != "2" {
		t.Fatalf("the counter was not consumed: next = %q", next)
	}
}

// A failed copy (no clipboard) keeps the window and the text, and consumes
// no counter.
func TestTextTemplatesYCopyFailureKeepsWindow(t *testing.T) {
	t.Parallel()
	m := loadedModel(t)
	m.clipWrite = func(io.Writer, string) (string, error) { return "", errors.New("no clipboard") }
	v := &textTemplatesView{mode: ttRendered, rendered: "final text", seqNames: []string{"yfail"}, items: []model.TextTemplate{{ID: "a", Title: "A"}}}
	m = m.pushLayer(v)
	out, cmd := v.update(m, keyMsg("y"))
	res, _ := out.Update(cmd())
	mm := res.(Model)
	if layerOf[*textTemplatesView](mm) == nil || v.mode != ttRendered || v.copying || !strings.Contains(mm.statusMsg, "no clipboard") {
		t.Fatalf("window open %v mode %v copying %v status %q", layerOf[*textTemplatesView](mm) != nil, v.mode, v.copying, mm.statusMsg)
	}
	if next, _, _ := m.svc.RenderTextTemplate(context.Background(), "<seq:yfail>", nil); next != "1" {
		t.Fatalf("a failed copy consumed the counter: next = %q", next)
	}
}

func TestTextTemplatesRenderedEscReturnsToBrowse(t *testing.T) {
	t.Parallel()
	v := &textTemplatesView{mode: ttRendered, rendered: "x", items: ttItems(1)}
	m := Model{}.pushLayer(v)
	out, _ := v.update(m, keyMsg("esc"))
	if v.mode != ttBrowse || layerOf[*textTemplatesView](out) == nil {
		t.Fatalf("esc: mode %v", v.mode)
	}
}

func TestTextTemplatesRenderedScrolls(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 30}
	var b strings.Builder
	for i := 0; i < 80; i++ {
		fmt.Fprintf(&b, "row %02d\n", i)
	}
	v := &textTemplatesView{mode: ttRendered, rendered: b.String(), items: ttItems(1)}
	if box := plain(v.box(m)); !strings.Contains(box, "row 00") || len(strings.Split(box, "\n")) > 31 {
		t.Fatalf("rendered box must fit and start at the top:\n%s", box)
	}
	v.update(m, keyMsg("down"))
	if box := plain(v.box(m)); strings.Contains(box, "row 00") {
		t.Fatalf("down did not scroll:\n%s", box)
	}
}

func ttType(v *textTemplatesView, m Model, text string) {
	for _, r := range text {
		v.update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
}

func TestTextTemplatesFormAddFlow(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}
	v := &textTemplatesView{items: ttItems(1)}
	v.update(m, keyMsg("n"))
	if v.mode != ttForm || v.editID != "" || v.scope != model.ProfileScopeGlobal {
		t.Fatalf("n: mode %v editID %q scope %v", v.mode, v.editID, v.scope)
	}
	if box := plain(v.box(m)); !strings.Contains(box, "Add text template") || !strings.Contains(box, "$EDITOR") {
		t.Fatalf("form box:\n%s", box)
	}
	// An empty title is refused inline, no editor.
	_, cmd := v.update(m, keyMsg("enter"))
	if cmd != nil || v.formErr == "" {
		t.Fatalf("empty title: cmd nil %v err %q", cmd == nil, v.formErr)
	}
	ttType(v, m, "Standup")
	v.update(m, keyMsg("down"))  // to scope
	v.update(m, keyMsg("right")) // → this repo
	if v.scope != model.ProfileScopeRepo {
		t.Fatalf("scope toggle: %v", v.scope)
	}
	_, cmd = v.update(m, keyMsg("enter"))
	if cmd == nil || v.formErr != "" {
		t.Fatalf("valid title must prepare the editor (err %q)", v.formErr)
	}
	draft, ok := cmd().(textTemplateDraftMsg)
	if !ok || draft.err != nil || draft.title != "Standup" || draft.scope != model.ProfileScopeRepo || draft.editID != "" {
		t.Fatalf("draft = %+v", draft)
	}
	defer os.Remove(draft.path)
	if data, err := os.ReadFile(draft.path); err != nil || len(data) != 0 || !strings.HasSuffix(draft.path, ".md") {
		t.Fatalf("a new template starts from an empty .md file: %q %v %s", data, err, draft.path)
	}
	// esc leaves the form (once the handoff is over).
	v.handingOff = false
	v.update(m, keyMsg("esc"))
	if v.mode != ttBrowse {
		t.Fatalf("esc: mode %v", v.mode)
	}
}

func TestTextTemplatesEditSeedsFormAndLocksScope(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}
	v := &textTemplatesView{items: []model.TextTemplate{{ID: "a", Title: "Alpha", Body: "the body", Scope: model.ProfileScopeRepo}}}
	v.update(m, keyMsg("e"))
	if v.mode != ttForm || v.editID != "a" || v.fTitle.Value() != "Alpha" || v.scope != model.ProfileScopeRepo {
		t.Fatalf("e: mode %v id %q title %q scope %v", v.mode, v.editID, v.fTitle.Value(), v.scope)
	}
	v.update(m, keyMsg("down"))
	v.update(m, keyMsg("right"))
	if v.scope != model.ProfileScopeRepo {
		t.Fatal("the scope must be fixed while editing")
	}
	_, cmd := v.update(m, keyMsg("enter"))
	draft := cmd().(textTemplateDraftMsg)
	defer os.Remove(draft.path)
	if data, _ := os.ReadFile(draft.path); string(data) != "the body" || draft.before != "the body" || draft.editID != "a" {
		t.Fatalf("the editor must be seeded with the stored text: %q %+v", data, draft)
	}
	// e on an empty list does nothing.
	empty := &textTemplatesView{}
	empty.update(m, keyMsg("e"))
	empty.update(m, keyMsg("d"))
	if empty.mode != ttBrowse {
		t.Fatalf("e/d on an empty list: mode %v", empty.mode)
	}
}

func TestTextTemplateDraftMsgError(t *testing.T) {
	t.Parallel()
	v := &textTemplatesView{mode: ttForm}
	out, cmd := Model{}.pushLayer(v).Update(textTemplateDraftMsg{err: errors.New("disk full")})
	if cmd != nil || !strings.Contains(out.(Model).statusMsg, "disk full") {
		t.Fatalf("status %q", out.(Model).statusMsg)
	}
}

func ttEdited(t *testing.T, content string) textTemplateEditedMsg {
	t.Helper()
	p := filepath.Join(t.TempDir(), "gg-x-template.md")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return textTemplateEditedMsg{textTemplateDraftMsg: textTemplateDraftMsg{path: p, title: "New", scope: model.ProfileScopeGlobal}}
}

// Nothing is saved, the temp file goes, the window stays usable.
func TestTextTemplateEditedNothingToSave(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		content string
		mut     func(*textTemplateEditedMsg)
	}{
		"empty body":     {" \n\n", func(*textTemplateEditedMsg) {}},
		"editor failed":  {"text", func(m *textTemplateEditedMsg) { m.err = errors.New("exit status 1") }},
		"unchanged edit": {"same\n", func(m *textTemplateEditedMsg) { m.editID, m.before = "new", "same" }},
	} {
		msg := ttEdited(t, tc.content)
		tc.mut(&msg)
		v := &textTemplatesView{mode: ttForm, items: []model.TextTemplate{{ID: "new", Title: "New", Body: "same"}}}
		out, cmd := Model{}.pushLayer(v).Update(msg)
		if cmd != nil {
			t.Errorf("%s: a save command was issued", name)
		}
		if _, err := os.Stat(msg.path); !os.IsNotExist(err) {
			t.Errorf("%s: the temp file was not removed", name)
		}
		mm := out.(Model)
		if layerOf[*textTemplatesView](mm) == nil || v.mode != ttBrowse || mm.statusMsg == "" {
			t.Errorf("%s: window gone, or mode %v, or no status %q", name, v.mode, mm.statusMsg)
		}
	}
}

// The file is removed even when the window was closed meanwhile.
func TestTextTemplateEditedWithoutWindowRemovesFile(t *testing.T) {
	t.Parallel()
	msg := ttEdited(t, "text")
	if _, cmd := (Model{}).Update(msg); cmd != nil {
		t.Fatal("no window: nothing to save")
	}
	if _, err := os.Stat(msg.path); !os.IsNotExist(err) {
		t.Fatal("the temp file was not removed")
	}
}

func TestTextTemplateEditedInvalidBodyKeepsFormAndDraft(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}
	msg := ttEdited(t, "bad <seq> token\n")
	v := &textTemplatesView{mode: ttForm, fTitle: newTextField("New")}
	out, cmd := m.pushLayer(v).Update(msg)
	if cmd != nil || v.mode != ttForm || !strings.Contains(v.formErr, "seq") || strings.Contains(v.formErr, "template:") {
		t.Fatalf("cmd nil %v mode %v err %q", cmd == nil, v.mode, v.formErr)
	}
	if v.draft != "bad <seq> token" {
		t.Fatalf("the rejected text must be kept for the next editor run: %q", v.draft)
	}
	// enter reopens the editor on the rejected text, not on the old body.
	_, cmd = v.update(out.(Model), keyMsg("enter"))
	draft := cmd().(textTemplateDraftMsg)
	defer os.Remove(draft.path)
	if data, _ := os.ReadFile(draft.path); string(data) != "bad <seq> token" {
		t.Fatalf("editor reseeded with %q", data)
	}
	// esc drops the draft (once the handoff is over).
	v.handingOff = false
	v.update(out.(Model), keyMsg("esc"))
	if v.draft != "" {
		t.Fatal("esc must drop the draft")
	}
}

func TestTextTemplatesSaveRoundTrip(t *testing.T) {
	t.Parallel()
	m := loadedModel(t)
	v := &textTemplatesView{mode: ttForm}
	m = m.pushLayer(v)
	title := "Round trip " + t.Name()

	// The repo scope: each test repo has its own store file, while the
	// global one is shared by every parallel test (last writer wins).
	msg := ttEdited(t, "Hello <user:x>\n\n")
	msg.title, msg.scope = title, model.ProfileScopeRepo
	out, cmd := m.Update(msg)
	if cmd == nil || !v.loading {
		t.Fatal("no save command")
	}
	data, ok := cmd().(textTemplatesDataMsg)
	if !ok || data.err != nil || data.selectID == "" || data.selectScope != model.ProfileScopeRepo || data.status == "" {
		t.Fatalf("save = %+v", data)
	}
	out, _ = out.(Model).Update(data)
	saved, ok := v.selected()
	if !ok || saved.Title != title || saved.Body != "Hello <user:x>" || v.mode != ttBrowse {
		t.Fatalf("after save: %+v mode %v", saved, v.mode)
	}

	// Edit: a new title renames, the body changes.
	edit := ttEdited(t, "Bye\n")
	edit.title, edit.editID, edit.before, edit.scope = title+" 2", saved.ID, saved.Body, model.ProfileScopeRepo
	_, cmd = out.(Model).Update(edit)
	data = cmd().(textTemplatesDataMsg)
	all, _ := m.svc.TextTemplates(context.Background())
	var titles []string
	for _, tt := range all {
		titles = append(titles, tt.Title)
	}
	if data.err != nil || !strings.Contains(strings.Join(titles, "|"), title+" 2") || strings.Contains(strings.Join(titles, "|")+"|", title+"|") {
		t.Fatalf("rename: err %v titles %v", data.err, titles)
	}

	// Delete (after the confirm) removes it.
	v.onData(data)
	v.update(out.(Model), keyMsg("d"))
	_, cmd = v.update(out.(Model), keyMsg("y"))
	if data = cmd().(textTemplatesDataMsg); data.err != nil || data.status == "" {
		t.Fatalf("remove = %+v", data)
	}
	for _, tt := range data.items {
		if tt.Title == title+" 2" {
			t.Fatal("still stored after delete")
		}
	}
}

func TestTextTemplatesDeleteNeedsConfirm(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}
	v := &textTemplatesView{items: ttItems(2), sel: 1}
	_, cmd := v.update(m, keyMsg("d"))
	if v.mode != ttConfirmDelete || cmd != nil {
		t.Fatalf("d: mode %v", v.mode)
	}
	if box := plain(v.box(m)); !strings.Contains(box, "Delete text template Template 01?") {
		t.Fatalf("confirm box:\n%s", box)
	}
	_, cmd = v.update(m, keyMsg("n"))
	if v.mode != ttBrowse || cmd != nil {
		t.Fatal("n must cancel")
	}
	v.update(m, keyMsg("d"))
	_, cmd = v.update(m, keyMsg("y"))
	if v.mode != ttBrowse || cmd == nil {
		t.Fatal("y must issue the remove command")
	}
}

func TestTextTemplatesAdvertised(t *testing.T) {
	t.Parallel()
	var help strings.Builder
	for _, l := range helpContent() {
		help.WriteString(l.text + "\n")
	}
	if !strings.Contains(help.String(), "alt+x") {
		t.Error("alt+x is missing from help")
	}
	var entry *paletteCommand
	for _, c := range paletteCommands() {
		if c.keyHint == "alt+x" {
			entry = &c
		}
	}
	if entry == nil {
		t.Fatal("the command palette has no text templates entry")
	}
	// Running it from the palette closes the palette and opens the window.
	m := loadedModel(t)
	m, _ = m.openCommandPalette()
	out, cmd := entry.run(m)
	if layerOf[*textTemplatesView](out) == nil || layerOf[*commandPalette](out) != nil || cmd == nil {
		t.Fatal("the palette entry must swap the palette for the window")
	}
	footer := false
	for _, b := range globalBindings() {
		if b.key == "alt+x" {
			footer = true
		}
	}
	if !footer {
		t.Error("alt+x is missing from the footer bindings")
	}
}

func TestAltXIgnoredUnderALayer(t *testing.T) {
	t.Parallel()
	m := loadedModel(t).pushLayer(&prefixSettingsView{})
	out, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}, Alt: true})
	if layerOf[*textTemplatesView](out.(Model)) != nil {
		t.Fatal("alt+x opened the window over another layer")
	}
}

// A render result lands only while the view still waits for THAT render:
// moving on (esc, another row, the form) must not be yanked into "rendered".
func TestTextTemplateStaleRenderIsDropped(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}
	v := &textTemplatesView{items: []model.TextTemplate{{ID: "a", Title: "A", Body: "plain"}, {ID: "b", Title: "B", Body: "other"}}}
	mm := m.pushLayer(v)
	_, cmd := v.update(mm, keyMsg("enter"))
	if cmd == nil || !v.rendering {
		t.Fatal("enter must start a render and wait for it")
	}
	gen := v.renderGen
	// While waiting, keys other than esc are swallowed.
	v.update(mm, keyMsg("down"))
	v.update(mm, keyMsg("n"))
	if v.sel != 0 || v.mode != ttBrowse {
		t.Fatalf("keys leaked while rendering: sel %d mode %v", v.sel, v.mode)
	}
	// esc gives up on the render; its late result is dropped.
	v.update(mm, keyMsg("esc"))
	if v.rendering || layerOf[*textTemplatesView](mm) == nil {
		t.Fatal("esc must cancel the wait and keep the window")
	}
	mm.Update(textTemplateRenderedMsg{gen: gen, text: "late"})
	if v.mode != ttBrowse || v.rendered != "" {
		t.Fatalf("a canceled render landed: mode %v text %q", v.mode, v.rendered)
	}
	// A result of an older request is dropped too.
	v.update(mm, keyMsg("enter"))
	mm.Update(textTemplateRenderedMsg{gen: gen, text: "old"})
	if v.mode != ttBrowse || !v.rendering {
		t.Fatalf("an old render landed: mode %v", v.mode)
	}
	mm.Update(textTemplateRenderedMsg{gen: v.renderGen, text: "fresh"})
	if v.mode != ttRendered || v.rendered != "fresh" || v.rendering {
		t.Fatalf("the awaited render did not land: mode %v text %q", v.mode, v.rendered)
	}
}

// A save the store refuses keeps the form open with the written text as the
// next draft — the text from the editor is never thrown away.
func TestTextTemplateSaveFailureKeepsText(t *testing.T) {
	t.Parallel()
	m := loadedModel(t)
	v := &textTemplatesView{}
	m = m.pushLayer(v)
	title := "Dup " + t.Name()
	first := ttEdited(t, "first body\n")
	first.title, first.scope = title, model.ProfileScopeRepo // a per-test store file
	_, cmd := m.Update(first)
	saved := cmd()
	if d, ok := saved.(textTemplatesDataMsg); !ok || d.err != nil {
		t.Fatalf("the first save failed: %#v", saved)
	}
	out, _ := m.Update(saved)

	// The row vanishes from this view's list (another gg removed it) while
	// it is still stored: an add of the same title now reaches the store.
	v.items = nil
	v.openForm(model.TextTemplate{Scope: model.ProfileScopeRepo})
	v.fTitle = newTextField(title)
	second := ttEdited(t, "a long text written in the editor\n")
	second.title, second.scope = title, model.ProfileScopeRepo
	_, cmd = out.(Model).Update(second)
	msg := cmd()
	if _, ok := msg.(textTemplateSaveFailedMsg); !ok {
		t.Fatalf("a refused save must report as a save failure, got %T", msg)
	}
	res, _ := out.(Model).Update(msg)
	if v.mode != ttForm || v.loading || v.draft != "a long text written in the editor" || !strings.Contains(v.formErr, "already taken") || strings.Contains(v.formErr, "text template:") {
		t.Fatalf("mode %v loading %v draft %q err %q", v.mode, v.loading, v.draft, v.formErr)
	}
	// The window is usable again: esc leaves the form.
	v.update(res.(Model), keyMsg("esc"))
	if v.mode != ttBrowse || v.draft != "" {
		t.Fatalf("esc after a failed save: mode %v draft %q", v.mode, v.draft)
	}
}

// A title already used in the scope is refused in the form, before the editor.
func TestTextTemplatesFormRefusesDuplicateTitle(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}
	v := &textTemplatesView{items: []model.TextTemplate{
		{ID: "pr-description", Title: "PR description", Scope: model.ProfileScopeGlobal},
		{ID: "note", Title: "Note", Scope: model.ProfileScopeGlobal},
	}}
	v.update(m, keyMsg("n"))
	ttType(v, m, "pr description")
	if _, cmd := v.update(m, keyMsg("enter")); cmd != nil || !strings.Contains(v.formErr, "pr-description") || !strings.Contains(v.formErr, "PR description") {
		t.Fatalf("duplicate title: cmd nil %v err %q", cmd == nil, v.formErr)
	}
	// The other scope is free.
	v.update(m, keyMsg("down"))
	v.update(m, keyMsg("right"))
	_, cmd := v.update(m, keyMsg("enter"))
	if cmd == nil {
		t.Fatalf("the same title in the other scope must be allowed (err %q)", v.formErr)
	}
	os.Remove(cmd().(textTemplateDraftMsg).path)
	v.handingOff = false // the editor came back
	// Editing a template under its own title is not a duplicate; onto another's is.
	v.sel = 1
	v.update(m, keyMsg("esc"))
	v.update(m, keyMsg("e"))
	if _, cmd := v.update(m, keyMsg("enter")); cmd == nil {
		t.Fatalf("keeping the title while editing was refused: %q", v.formErr)
	} else {
		os.Remove(cmd().(textTemplateDraftMsg).path)
	}
	v.handingOff = false
	v.fTitle = newTextField("PR Description")
	if _, cmd := v.update(m, keyMsg("enter")); cmd != nil || v.formErr == "" {
		t.Fatal("a rename onto another template's title must be refused in the form")
	}
}

// ttBoxFits fails when a box overflows the terminal or its key hints do not
// sit under a blank line.
func ttBoxFits(t *testing.T, name, box string, w, h int, hintStart string) {
	t.Helper()
	lines := strings.Split(strings.TrimRight(box, "\n"), "\n")
	if len(lines) > h {
		t.Errorf("%s: box is %d lines tall on a %d-row terminal", name, len(lines), h)
	}
	hint := -1
	for i, l := range lines {
		if lipgloss.Width(l) > w {
			t.Errorf("%s: line %d is %d wide on a %d-column terminal", name, i, lipgloss.Width(l), w)
		}
		if hint < 0 && strings.Contains(l, hintStart) {
			hint = i
		}
	}
	if hint < 1 {
		t.Fatalf("%s: no %q hint\n%s", name, hintStart, box)
	}
	if strings.Trim(lines[hint-1], " ║│|") != "" {
		t.Errorf("%s: no blank line above the hints: %q", name, lines[hint-1])
	}
}

// More variables than rows: the fill step scrolls with the focused field and
// the box still fits the terminal.
func TestTextTemplatesFillScrollsWithManyVariables(t *testing.T) {
	t.Parallel()
	var body strings.Builder
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&body, "<user:var%02d> ", i)
	}
	for _, size := range [][2]int{{80, 24}, {100, 40}, {44, 16}} {
		m := Model{width: size[0], height: size[1]}
		v := &textTemplatesView{items: []model.TextTemplate{{ID: "a", Title: "Many", Body: body.String()}}}
		v.update(m, keyMsg("enter"))
		name := fmt.Sprintf("%dx%d", size[0], size[1])
		box := plain(v.box(m))
		ttBoxFits(t, name+" first", box, size[0], size[1], "[enter/tab]")
		if !strings.Contains(box, "> var00:") {
			t.Errorf("%s: the first field is not shown\n%s", name, box)
		}
		for i := 0; i < 25; i++ {
			v.update(m, keyMsg("enter"))
		}
		box = plain(v.box(m))
		ttBoxFits(t, name+" field 26", box, size[0], size[1], "[enter/tab]")
		if !strings.Contains(box, "> var25:") {
			t.Errorf("%s: the focused field scrolled out of view\n%s", name, box)
		}
		for i := 0; i < 4; i++ {
			v.update(m, keyMsg("enter"))
		}
		if box = plain(v.box(m)); !strings.Contains(box, "> var29:") {
			t.Errorf("%s: the last field is not shown\n%s", name, box)
		}
	}
}

// The rendered step's hints wrap on a narrow terminal and the box still fits.
func TestTextTemplatesRenderedHintsWrap(t *testing.T) {
	t.Parallel()
	text := strings.Repeat("a rendered line\n", 60)
	for _, size := range [][2]int{{44, 16}, {80, 24}} {
		m := Model{width: size[0], height: size[1]}
		v := &textTemplatesView{mode: ttRendered, rendered: text, items: ttItems(1)}
		ttBoxFits(t, fmt.Sprintf("%dx%d", size[0], size[1]), plain(v.box(m)), size[0], size[1], "[y] copy")
		if box := plain(v.box(m)); !strings.Contains(box, "back to templates") {
			t.Errorf("%v: a hint was cut off\n%s", size, box)
		}
	}
}

// One enter hands the text to the editor; a second one, while the temp file
// is still being written, must not queue another editor.
func TestTextTemplatesFormEnterHandsOffOnce(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}.pushLayer(&textTemplatesView{})
	v := layerOf[*textTemplatesView](m)
	v.update(m, keyMsg("n"))
	ttType(v, m, "Once")
	_, cmd := v.update(m, keyMsg("enter"))
	if cmd == nil {
		t.Fatal("no editor handoff")
	}
	draft := cmd().(textTemplateDraftMsg)
	defer os.Remove(draft.path)
	for _, k := range []string{"enter", "x", "esc"} {
		if _, again := v.update(m, keyMsg(k)); again != nil || v.mode != ttForm {
			t.Fatalf("%s during the handoff: cmd %v mode %v", k, again != nil, v.mode)
		}
	}
	if v.fTitle.Value() != "Once" {
		t.Fatalf("a key typed during the handoff reached the title: %q", v.fTitle.Value())
	}
	// A draft that could not be written gives the form back.
	m.Update(textTemplateDraftMsg{err: errors.New("disk full")})
	if _, cmd = v.update(m, keyMsg("enter")); cmd == nil {
		t.Fatal("the form stayed locked after a failed handoff")
	}
	os.Remove(cmd().(textTemplateDraftMsg).path)
	// So does the editor coming back (here: with a text that cannot be saved).
	edited := ttEdited(t, "bad <seq>\n")
	edited.title = "Once"
	m.Update(edited)
	if _, cmd = v.update(m, keyMsg("enter")); cmd == nil {
		t.Fatal("the form stayed locked after the editor returned")
	}
	os.Remove(cmd().(textTemplateDraftMsg).path)
}

// A title cut with … is shown whole on the bottom bar (plain colours); a
// title that fits leaves the bar alone.
func TestTextTemplatesCutTitleShowsOnBottomBar(t *testing.T) {
	t.Parallel()
	long := "A very long template title " + strings.Repeat("that goes on ", 5) + "END"
	m := Model{width: 60, height: 24}
	below := strings.Repeat(strings.Repeat("b", 60)+"\n", 23) + "[hints]"
	v := &textTemplatesView{items: []model.TextTemplate{{ID: "l", Title: long, Body: "x"}, {ID: "s", Title: "Short", Body: "y"}}}
	last := func() string {
		lines := strings.Split(plain(v.render(m, below)), "\n")
		return lines[len(lines)-1]
	}
	if got := last(); !strings.Contains(got, "A very long template title") || strings.Contains(got, "[hints]") {
		t.Fatalf("cut title: bottom bar = %q", got)
	}
	if strings.Contains(plain(v.box(m)), "END") {
		t.Fatal("the title was not cut in the list — the test proves nothing")
	}
	v.update(m, keyMsg("down"))
	if got := last(); !strings.Contains(got, "[hints]") {
		t.Fatalf("short title: bottom bar = %q", got)
	}
	// Only the list has a cut row: the other steps leave the bar alone.
	v.update(m, keyMsg("up"))
	v.update(m, keyMsg("d"))
	if got := last(); !strings.Contains(got, "[hints]") {
		t.Fatalf("confirm step: bottom bar = %q", got)
	}
}

// The same id may exist in both scopes: a save lands on the row of ITS scope.
func TestTextTemplatesDataMsgSelectsRowByScope(t *testing.T) {
	t.Parallel()
	items := []model.TextTemplate{
		{ID: "note", Title: "Note", Scope: model.ProfileScopeGlobal},
		{ID: "other", Title: "Other", Scope: model.ProfileScopeGlobal},
		{ID: "note", Title: "Note", Scope: model.ProfileScopeRepo},
	}
	v := &textTemplatesView{sel: 1}
	v.onData(textTemplatesDataMsg{items: items, selectID: "note", selectScope: model.ProfileScopeGlobal})
	if v.sel != 0 {
		t.Fatalf("global note: sel %d, want 0", v.sel)
	}
	v.onData(textTemplatesDataMsg{items: items, selectID: "note", selectScope: model.ProfileScopeRepo})
	if v.sel != 2 {
		t.Fatalf("repo note: sel %d, want 2", v.sel)
	}
}

// The bottom row is also where the window reports what happened: an outcome
// stays readable there until the next key, and only then the cut title takes it.
func TestTextTemplatesCutTitleDoesNotHideAnOutcome(t *testing.T) {
	t.Parallel()
	long := "A very long template title " + strings.Repeat("that goes on ", 5) + "END"
	items := []model.TextTemplate{{ID: "l", Title: long, Body: "x"}, {ID: "s", Title: "Short", Body: "y"}}
	m := Model{width: 60, height: 24}.pushLayer(&textTemplatesView{loading: true})
	below := strings.Repeat(strings.Repeat("b", 60)+"\n", 23) + "[status]"
	last := func(m Model) string {
		lines := strings.Split(plain(layerOf[*textTemplatesView](m).render(m, below)), "\n")
		return lines[len(lines)-1]
	}
	out, _ := m.Update(textTemplatesDataMsg{items: items, status: "deleted text template X"})
	mm := out.(Model)
	if got := last(mm); !strings.Contains(got, "[status]") {
		t.Fatalf("after an outcome the bottom row = %q", got)
	}
	v := layerOf[*textTemplatesView](mm)
	v.update(mm, keyMsg("down"))
	v.update(mm, keyMsg("up"))
	if got := last(mm); !strings.Contains(got, "A very long template title") {
		t.Fatalf("after a key the bottom row = %q", got)
	}
	// The editor coming back with nothing to save is an outcome too.
	v.update(mm, keyMsg("e"))
	edited := ttEdited(t, "x\n")
	edited.title, edited.editID, edited.before = long, "l", "x"
	out, _ = mm.Update(edited)
	if got := last(out.(Model)); !strings.Contains(got, "[status]") {
		t.Fatalf("after an unchanged edit the bottom row = %q", got)
	}
}

// y takes the counters in one step: a name the view holds twice is consumed
// once.
func TestTextTemplatesYTakesEachCounterOnce(t *testing.T) {
	t.Parallel()
	m := loadedModel(t)
	m.clipWrite = func(io.Writer, string) (string, error) { return "", nil }
	v := &textTemplatesView{mode: ttRendered, rendered: "final text", seqNames: []string{"ydup", "ydup"}, items: []model.TextTemplate{{ID: "a", Title: "A"}}}
	m = m.pushLayer(v)
	out, cmd := v.update(m, keyMsg("y"))
	out.Update(cmd())
	if next, _, _ := m.svc.RenderTextTemplate(context.Background(), "<seq:ydup>", nil); next != "2" {
		t.Fatalf("next = %q, want 2", next)
	}
}

// The delete question is answered by y, n or esc only: any other key leaves
// it open.
func TestTextTemplatesDeleteConfirmIgnoresOtherKeys(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}
	v := &textTemplatesView{items: ttItems(2), sel: 1, mode: ttConfirmDelete}
	for _, k := range []string{"x", "enter", "tab", "d", "Y"} {
		if _, cmd := v.update(m, keyMsg(k)); v.mode != ttConfirmDelete || cmd != nil {
			t.Fatalf("%q answered the question: mode %v cmd %v", k, v.mode, cmd != nil)
		}
	}
	if _, cmd := v.update(m, keyMsg("esc")); v.mode != ttBrowse || cmd != nil {
		t.Fatalf("esc must cancel: mode %v", v.mode)
	}
}

// A long title gives way to the fill step's position: "(n/m)" stays on the
// title line, and the whole title goes to the bottom bar.
func TestTextTemplatesFillKeepsPositionWithLongTitle(t *testing.T) {
	t.Parallel()
	m := Model{width: 60, height: 30}
	title := strings.Repeat("Long title ", 7) + "END"
	v := &textTemplatesView{items: []model.TextTemplate{{ID: "a", Title: title, Body: "<user:one> <user:two>"}}}
	v.update(m, keyMsg("enter"))
	box := plain(v.box(m))
	if !strings.Contains(box, "fill variables (1/2)") {
		t.Fatalf("the position is cut:\n%s", box)
	}
	ttBoxFits(t, "fill", box, 60, 30, "[enter/tab] next")
	if v.tipFull != title {
		t.Fatalf("tipFull = %q, want the whole title", v.tipFull)
	}
	// A title that fits is drawn whole and needs no bottom bar.
	v.items[0].Title = "Short"
	if box := plain(v.box(m)); !strings.Contains(box, "Short — fill variables (1/2)") || v.tipFull != "" {
		t.Fatalf("short title: tipFull %q\n%s", v.tipFull, box)
	}
}

// The text is copied but its counters could not be written: the window still
// closes (the text is taken) and the status says the numbers did not advance.
func TestTextTemplatesYReportsCountersNotAdvanced(t *testing.T) {
	t.Parallel()
	m := loadedModel(t)
	m.clipWrite = func(io.Writer, string) (string, error) { return "", nil }
	cd, err := m.svc.GitCommonDir(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(strings.TrimSpace(cd), "gg", "state.toml")
	if err := os.MkdirAll(filepath.Dir(state), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state, []byte("[[seq\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	v := &textTemplatesView{mode: ttRendered, rendered: "final text", seqNames: []string{"ybad"}, items: []model.TextTemplate{{ID: "a", Title: "A"}}}
	m = m.pushLayer(v)
	out, cmd := v.update(m, keyMsg("y"))
	res, _ := out.Update(cmd())
	mm := res.(Model)
	if layerOf[*textTemplatesView](mm) != nil || !strings.Contains(mm.statusMsg, "counters did not advance") {
		t.Fatalf("window open %v, status %q", layerOf[*textTemplatesView](mm) != nil, mm.statusMsg)
	}
}

// The delete question names every key that answers it.
func TestTextTemplatesDeleteConfirmHintNamesEsc(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}
	v := &textTemplatesView{items: ttItems(2), mode: ttConfirmDelete}
	box := plain(v.box(m))
	if !strings.Contains(box, "[y] delete  [n/esc] keep") {
		t.Fatalf("confirm hint:\n%s", box)
	}
	ttBoxFits(t, "confirm", box, 100, 40, "[y] delete")
}

// A stack trace pasted into a variable used to draw every one of its lines:
// the fill box grew past the terminal and overlayCenter drew it off-screen.
// The focused field now shows a window that follows the cursor, the other
// fields a line each, and ↑/↓ walk the pasted text.
func TestTextTemplatesFillPastedStackTraceFits(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&b, "\tat frame%03d (src/pkg/file.go:%d)\r\n", i, i)
	}
	trace := strings.TrimRight(b.String(), "\r\n")
	for _, size := range [][2]int{{80, 24}, {100, 40}, {60, 20}, {60, 12}} {
		for _, maxed := range []bool{false, true} {
			m := Model{width: size[0], height: size[1]}
			v := &textTemplatesView{items: []model.TextTemplate{{ID: "a", Title: "A", Body: "<user:trace>\n<user:note>"}}}
			v.maximized = maxed
			v.update(m, keyMsg("enter"))
			v.update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(trace), Paste: true})
			fits := func(when string) string {
				box := plain(v.box(m))
				lines := strings.Split(strings.TrimRight(box, "\n"), "\n")
				if len(lines) > size[1] {
					t.Errorf("%v maxed=%v %s: fill box is %d lines tall", size, maxed, when, len(lines))
				}
				for i, l := range lines {
					if lipgloss.Width(l) > size[0] {
						t.Errorf("%v %s: line %d is %d wide", size, when, i, lipgloss.Width(l))
					}
				}
				if strings.Contains(box, "…") {
					t.Errorf("%v %s: a pasted tab pushed a row past the edge\n%s", size, when, box)
				}
				for _, want := range []string{"A — fill variables", "[esc] back"} {
					if !strings.Contains(box, want) {
						t.Errorf("%v maxed=%v %s: box misses %q\n%s", size, maxed, when, want, box)
					}
				}
				return box
			}
			if box := fits("after paste"); !strings.Contains(box, "frame199") || strings.Contains(box, "frame000") {
				t.Errorf("%v: the window must follow the cursor to the end of the paste\n%s", size, box)
			} else if size[1] >= 20 && !strings.Contains(box, "note:") {
				t.Errorf("%v: the second field must stay on screen\n%s", size, box)
			}
			for i := 0; i < 199; i++ {
				v.update(m, keyMsg("up"))
			}
			if box := fits("after up"); !strings.Contains(box, "frame000") {
				t.Errorf("%v: up must walk back to the first line\n%s", size, box)
			}
			v.update(m, keyMsg("pgdown"))
			if box := fits("after pgdown"); strings.Contains(box, "frame000") {
				t.Errorf("%v: pgdown must page on\n%s", size, box)
			}
			v.update(m, keyMsg("tab"))
			if box := fits("on the second field"); !strings.Contains(box, "> note:") || (size[1] >= 20 && !strings.Contains(box, "frame000")) {
				t.Errorf("%v: the focused second field must show, the trace its first line\n%s", size, box)
			}
			if got := v.fill.inputs()["trace"]; got != strings.ReplaceAll(trace, "\r\n", "\n") {
				t.Fatalf("the pasted value changed: %d runes", len([]rune(got)))
			}
		}
	}
}

// ctrl+d on the add/edit form opens the token cheat sheet, as the branch
// prefix form does; the form keeps its state, and its hint advertises the key.
func TestTextTemplatesFormCtrlDOpensTokenHelp(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}
	for _, key := range []string{"n", "e"} {
		v := &textTemplatesView{items: []model.TextTemplate{{ID: "a", Title: "Alpha", Body: "x", Scope: model.ProfileScopeRepo}}}
		v.update(m, keyMsg(key))
		if box := plain(v.box(m)); !strings.Contains(box, "[ctrl+d] tokens") {
			t.Fatalf("%s: the form hint must advertise [ctrl+d] tokens:\n%s", key, box)
		}
		title := v.fTitle.Value()
		m2, _ := v.update(m, tea.KeyMsg{Type: tea.KeyCtrlD})
		sheet := layerOf[*contentPopup](m2)
		if sheet == nil {
			t.Fatalf("%s: ctrl+d must push the token help sheet", key)
		}
		if sheet.title != textTemplateTokensHelpTitle() {
			t.Fatalf("%s: ctrl+d pushed %q, want %q", key, sheet.title, textTemplateTokensHelpTitle())
		}
		if v.mode != ttForm || v.fTitle.Value() != title {
			t.Fatalf("%s: form state must survive opening the help sheet", key)
		}
	}
}

func ttNamed(titles ...string) []model.TextTemplate {
	out := make([]model.TextTemplate, len(titles))
	for i, ti := range titles {
		out[i] = model.TextTemplate{ID: fmt.Sprintf("t%02d", i), Title: ti, Body: "body of " + ti}
	}
	return out
}

// `/` narrows the list by title; letters typed in the prompt are query text,
// never the window's keys (n would open the add form).
func TestTextTemplatesSlashFiltersByTitle(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}
	v := &textTemplatesView{items: ttNamed("Bug report", "Release notes", "release CHECKLIST")}
	v.update(m, keyMsg("/"))
	ttType(v, m, "ren")
	if v.mode != ttBrowse || !v.typing || v.query != "ren" {
		t.Fatalf("mode %v typing %v query %q", v.mode, v.typing, v.query)
	}
	v.update(m, keyMsg("backspace"))
	ttType(v, m, "l")
	box := plain(v.box(m))
	for _, want := range []string{"/rel█", "Release notes", "release CHECKLIST", "body of Release notes"} {
		if !strings.Contains(box, want) {
			t.Errorf("box misses %q\n%s", want, box)
		}
	}
	if strings.Contains(box, "Bug report") {
		t.Errorf("a title without the query is still listed\n%s", box)
	}
	// The selection jumped to the first match and moves among matches only.
	if v.sel != 1 {
		t.Fatalf("sel %d, want the first match (1)", v.sel)
	}
	v.update(m, keyMsg("down"))
	v.update(m, keyMsg("down"))
	if v.sel != 2 {
		t.Fatalf("down among matches: sel %d", v.sel)
	}
	v.update(m, keyMsg("up"))
	v.update(m, keyMsg("up"))
	if v.sel != 1 {
		t.Fatalf("up stops at the first match: sel %d", v.sel)
	}
}

// enter locks the filter and gives the keys back; esc then clears it, and a
// second esc closes the window.
func TestTextTemplatesSlashEnterLocksEscClears(t *testing.T) {
	t.Parallel()
	m := loadedModel(t)
	v := &textTemplatesView{items: ttNamed("Bug report", "Release notes")}
	m = m.pushLayer(v)
	m, _ = v.update(m, keyMsg("/"))
	ttType(v, m, "notes")
	m, _ = v.update(m, keyMsg("enter"))
	if v.typing || v.query != "notes" {
		t.Fatalf("enter: typing %v query %q", v.typing, v.query)
	}
	if box := plain(v.box(Model{width: 100, height: 40})); !strings.Contains(box, "/notes") || strings.Contains(box, "█") {
		t.Errorf("a locked filter shows its query without a cursor\n%s", box)
	}
	m, _ = v.update(m, keyMsg("e"))
	if v.mode != ttForm || v.editID != "t01" {
		t.Fatalf("e on the locked filter edits %q (mode %v), want t01", v.editID, v.mode)
	}
	m, _ = v.update(m, keyMsg("esc")) // leave the form
	m, _ = v.update(m, keyMsg("esc"))
	if v.query != "" || layerOf[*textTemplatesView](m) == nil {
		t.Fatalf("first esc: query %q, window open %v", v.query, layerOf[*textTemplatesView](m) != nil)
	}
	if v.sel != 1 {
		t.Fatalf("clearing the filter keeps the selected template: sel %d", v.sel)
	}
	m, _ = v.update(m, keyMsg("esc"))
	if layerOf[*textTemplatesView](m) != nil {
		t.Fatal("second esc did not close the window")
	}
}

// esc while typing cancels the search; the window stays.
func TestTextTemplatesSlashEscWhileTyping(t *testing.T) {
	t.Parallel()
	m := loadedModel(t)
	v := &textTemplatesView{items: ttNamed("Bug report", "Release notes")}
	m = m.pushLayer(v)
	m, _ = v.update(m, keyMsg("/"))
	ttType(v, m, "rel")
	m, _ = v.update(m, keyMsg("esc"))
	if v.typing || v.query != "" || layerOf[*textTemplatesView](m) == nil {
		t.Fatalf("typing %v query %q open %v", v.typing, v.query, layerOf[*textTemplatesView](m) != nil)
	}
	// `/` again starts a fresh prompt.
	v.update(m, keyMsg("/"))
	if !v.typing || v.query != "" {
		t.Fatalf("second /: typing %v query %q", v.typing, v.query)
	}
}

// Nothing matches: the list says so, the text pane is empty and enter, e and
// d do nothing.
func TestTextTemplatesSlashNoMatch(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}
	v := &textTemplatesView{items: ttNamed("Bug report", "Release notes")}
	v.update(m, keyMsg("/"))
	ttType(v, m, "zzz")
	v.update(m, keyMsg("enter"))
	box := plain(v.box(m))
	if !strings.Contains(box, "(no match)") || strings.Contains(box, "body of") {
		t.Errorf("no-match box\n%s", box)
	}
	for _, k := range []string{"enter", "e", "d"} {
		_, cmd := v.update(m, keyMsg(k))
		if v.mode != ttBrowse || cmd != nil || v.rendering {
			t.Fatalf("%s acted on a hidden template: mode %v", k, v.mode)
		}
	}
	// PgDn while typing moves among matches, never the text pane.
	v.update(m, keyMsg("/"))
	v.update(m, keyMsg("pgdown"))
	if v.bodyScroll != 0 {
		t.Fatalf("pgdown while typing scrolled the text pane: %d", v.bodyScroll)
	}
}

// A reloaded list (after a save or delete) drops the filter, so the saved
// template is visible and selected.
func TestTextTemplatesReloadClearsFilter(t *testing.T) {
	t.Parallel()
	v := &textTemplatesView{items: ttNamed("Bug report", "Release notes"), query: "bug"}
	v.onData(textTemplatesDataMsg{items: ttNamed("Bug report", "Release notes", "Zebra"), selectID: "t02"})
	if v.query != "" || v.typing || v.sel != 2 {
		t.Fatalf("query %q typing %v sel %d", v.query, v.typing, v.sel)
	}
}

// `/` on an empty list opens nothing: n still adds, esc still closes.
func TestTextTemplatesSlashOnEmptyListIgnored(t *testing.T) {
	t.Parallel()
	v := &textTemplatesView{}
	v.update(Model{width: 100, height: 40}, keyMsg("/"))
	if v.typing {
		t.Fatal("/ opened a search over an empty list")
	}
}

// A query wider than the header keeps its newest characters and the cursor.
func TestTextTemplatesLongQueryKeepsItsTail(t *testing.T) {
	t.Parallel()
	m := Model{width: 60, height: 30}
	v := &textTemplatesView{items: ttNamed("Bug report"), typing: true, query: strings.Repeat("a", 80) + "TAIL"}
	box := plain(v.box(m))
	if !strings.Contains(box, "TAIL█") {
		t.Errorf("the query's end and cursor were cut\n%s", box)
	}
	for i, l := range strings.Split(box, "\n") {
		if lipgloss.Width(l) > m.width {
			t.Errorf("line %d is %d wide", i, lipgloss.Width(l))
		}
	}
}

// Walking and searching never change the window's height: it is sized for the
// whole list, not for the selected template or the shown rows.
func TestTextTemplatesHeightIsFixed(t *testing.T) {
	t.Parallel()
	items := ttNamed("Alpha", "Beta", "Gamma", "Delta")
	items[0].Body = "short"
	items[1].Body = strings.Repeat("line\n", 6) + "end"
	items[2].Body = "Rebase onto <user:URL=as before> <date>"
	items[3].Body = "x <user:one> <user:two> <user:three> <user:four> <user:five> <user:six> <user:a longer label here> <user:and one more of them>"
	// A tab is drawn as spaces: it must be measured as one.
	items = append(items, model.TextTemplate{ID: "tab", Title: "Tab", Body: "<user:URL=a\t" + strings.Repeat("b", 500) + ">"})
	height := func(v *textTemplatesView, m Model) int { return lipgloss.Height(v.box(m)) }
	for _, size := range [][2]int{{100, 40}, {80, 24}, {60, 20}, {44, 24}} {
		for _, maxed := range []bool{false, true} {
			m := Model{width: size[0], height: size[1]}
			v := &textTemplatesView{items: items}
			v.maximized = maxed
			name := fmt.Sprintf("%v maxed=%v", size, maxed)
			want := height(v, m)
			if want > size[1] {
				t.Errorf("%s: %d lines tall", name, want)
			}
			check := func(state string) {
				t.Helper()
				if got := height(v, m); got != want {
					t.Errorf("%s: %s is %d lines, want %d\n%s", name, state, got, want, plain(v.box(m)))
				}
			}
			for range items {
				v.update(m, keyMsg("down"))
				check("row " + v.selTitle())
			}
			v.update(m, keyMsg("/"))
			check("search open")
			for _, q := range []string{"a", "lp", "zz"} {
				ttType(v, m, q)
				check("search " + v.query)
			}
			v.update(m, keyMsg("enter"))
			check("kept search, no match")
			v.update(m, keyMsg("esc"))
			check("search cleared")
		}
	}
}

// The height is the tallest template's, up to 12 text rows, and a changed
// list or terminal is measured again.
func TestTextTemplatesHeightFollowsTallest(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}
	v := &textTemplatesView{}
	at := func(lines int) int {
		items := ttNamed("A", "B")
		items[1].Body = strings.TrimSuffix(strings.Repeat("x\n", lines), "\n")
		v.onData(textTemplatesDataMsg{items: items})
		return lipgloss.Height(v.box(m))
	}
	h5 := at(5)
	if got := at(9); got != h5+4 {
		t.Errorf("9 lines: %d, want %d", got, h5+4)
	}
	if h12 := at(12); h12 != h5+7 || at(40) != h12 {
		t.Errorf("12 lines: %d, 40 lines: %d, want both %d", h12, at(40), h5+7)
	}
	at(5)
	m.height = 17
	if got := lipgloss.Height(v.box(m)); got >= h5 || got > 17 {
		t.Errorf("shrunk terminal: %d lines", got)
	}
}

// A variable's default is dim text in its empty field: enter accepts it (the
// value stays empty — the resolver applies the default), typing replaces it.
func TestTextTemplatesFillShowsDefault(t *testing.T) {
	t.Parallel()
	m := Model{width: 100, height: 40}
	v := &textTemplatesView{items: []model.TextTemplate{{ID: "r", Title: "Rebase", Body: "onto <user:URL=as before> <user:who=日本語の人>"}}}
	if box := plain(v.box(m)); !strings.Contains(box, "Variables: URL (as before) · who (日本語の人)") {
		t.Errorf("browse\n%s", box)
	}
	v.update(m, keyMsg("enter"))
	box := plain(v.box(m))
	if !strings.Contains(box, "> URL: as before") || !strings.Contains(box, "who: 日本語の人") {
		t.Fatalf("the defaults are not shown\n%s", box)
	}
	if in := v.fill.inputs(); in["URL"] != "" {
		t.Fatalf("the default became a value: %v", in)
	}
	v.fill.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("http://x"), Paste: true})
	if box = plain(v.box(m)); !strings.Contains(box, "> URL: http://x") || strings.Contains(box, "as before") {
		t.Errorf("a pasted value\n%s", box)
	}
	for range "http://x" {
		v.update(m, keyMsg("backspace"))
	}
	if box = plain(v.box(m)); !strings.Contains(box, "> URL: as before") {
		t.Errorf("a cleared field\n%s", box)
	}
}

func TestPlaceholderLineIsOneFullLine(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"x", strings.Repeat("long ", 30), strings.Repeat("日本", 30), "a\tb"} {
		for _, focused := range []bool{true, false} {
			for _, w := range []int{1, 7, 20} {
				if got := placeholderLine(text, focused, w); lipgloss.Width(got) != w || strings.ContainsAny(got, "\n\t") {
					t.Errorf("%.8q focused=%v w=%d: width %d %q", text, focused, w, lipgloss.Width(got), got)
				}
			}
		}
	}
}

// A default must not look like a typed value, in any theme. Serial: it sets
// the colour profile and the theme.
func TestPlaceholderLineIsDim(t *testing.T) {
	forceColor(t)
	prev := st().th
	defer setTheme(prev)
	for name, th := range map[string]theme.Theme{"terminal": theme.Terminal, "dark": theme.Dark, "light": theme.Light} {
		setTheme(th)
		typed := st().field.Render(padRight("as before", 20))
		got := placeholderLine("as before", false, 20)
		if plain(got) != plain(typed) || got == typed {
			t.Errorf("%s: the default is drawn like a value: %q", name, got)
		}
		for what, c := range map[string]lipgloss.TerminalColor{"dim": st().dim.GetForeground(), "the field": st().field.GetBackground()} {
			if st().fieldHint.GetForeground() == c {
				t.Errorf("%s: the default has the colour of %s", name, what)
			}
		}
		t.Logf("%s: %v on %v", name, st().fieldHint.GetForeground(), st().field.GetBackground())
	}
}
