package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The rendered view outside a diff (M in the viewer, the F preview, blame)
// and the [ui] rendered_diff setting: every surface is wired.
func TestRenderedFileIsWiredEverywhere(t *testing.T) {
	t.Parallel()
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join("static", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	checks := []struct{ file, want, why string }{
		{"mddiff.js", `export { closeMdDiff, lineOnScreen, mdDiffRefusal, openMdDiff, openRenderedFile };`, "the one-file open is exported"},
		{"mddiff.js", `if (view && view.file) return { single: true, marks: false, partial: false, diagrams };`, "one text: one whole column, nothing marked, whatever the diff view remembers"},
		{"mddiff.js", `  if (view && view.file) return fileKey(e.key) ? take(() => {}) : false;`, "the diff-only keys are not taken"},
		{"mddiff.js", `return openMdDiff({ path: src.path, title: src.title, diff: fileDiff(src.lines), file: true, line: src.line, lines: src.lines, fhost, step: src.step }, still, null);`, "no DIFF note host: a diff under the page is not this file's source"},
		{"mddiff.js", `document.addEventListener("gg:filepaint", onFilePaint);`, "the view follows the view it was opened over"},
		{"mddiff.js", `placeNotes(view.res, view.maps, fn.map((n) => ({ ...n, side: "new", line: n.end })))`, "a file's note hangs under the unit holding its last line"},
		{"viewer.js", `document.dispatchEvent(new Event("gg:filepaint"));`, "the viewer says when it painted"},
		{"wtfinder.js", `document.dispatchEvent(new Event("gg:filepaint"));`, "the preview says when it painted"},
		{"viewer.js", `line: lineOnScreen(viewerEl(), ".vline", view.cur) }`, "the viewer hands the line the reader is on"},
		{"wtfinder.js", `line: lineOnScreen(wtfEl(), ".vline", pv.cur + 1) }`, "the preview hands the line the reader is on"},
		{"filehist.js", `line: lineOnScreen(blameEl(), ".bline") }`, "blame hands its first line on screen"},
		{"viewer.js", `case "M": if (!canRenderViewer()) return false; renderViewerFile(); break;`, "M in the file viewer"},
		{"viewer.js", `return !view.ov && !view.diff && !view.image && !view.placeholder && view.lines.length > 0 && !!renderedKind(view.path);`, "only a file's own text"},
		{"viewer.js", `<button data-vact="rendered"`, "the viewer's footer has the pointer path"},
		{"wtfinder.js", `case "M": renderPreview(); break;`, "M in the focused F preview"},
		{"wtfinder.js", `<button data-wact="rendered"`, "the preview's footer has the pointer path"},
		{"filehist.js", `if (e.key === "M") {`, "M in blame"},
		{"index.html", `M rendered (markdown, HTML)`, "blame's hint names it"},
		{"style.css", `#mdd-box.file #mdd-count, #mdd-box.file #mdd-prev, #mdd-box.file #mdd-next, #mdd-box.file #mdd-layout, #mdd-box.file #mdd-marks, #mdd-box.file #mdd-fold { display: none; }`, "the diff-only buttons are hidden for one text"},
		{"files.js", `autoRendered = byHand && !!(state.health && state.health.rendered_diff) ? { i } : null;`, "the setting acts on a file the reader opened, never on one the list's cursor passed"},
		{"files.js", `if (!src || state.stack || !renderedKind(src.path) || isDiagramKind(renderedKind(src.path)) || mdDiffRefusal(src)) return; // stays the source diff`, "a stack and a diff that cannot be rendered stay as they are"},
		{"keys.js", `openFileByHand(state.fileCursor);`, "enter on a file is an open by hand"},
		{"mddiff.js", `if (src.auto && !(res.changes || []).length && !res.truncated) return opLine(`, "a change the rendered text does not show stays the source diff"},
		{"settings.js", `toggleBtn("rendered_diff", d.rendered_diff)`, "the setting has its row"},
	}
	for _, c := range checks {
		if !strings.Contains(read(c.file), c.want) {
			t.Errorf("%s: missing %q (%s)", c.file, c.want, c.why)
		}
	}
	// the cursor-follow open must stay the plain one
	if !strings.Contains(read("keys.js"), `if (state.layout === "diff" && focusTarget() === "files" && !conflictPick) openFile(state.fileCursor);`) {
		t.Error("keys.js: followFile must not be an open by hand")
	}
}

// One text sent as both sides — what openRenderedFile posts — comes back
// with no change and every unit paired: the view paints it once.
func TestMdDiffOfOneTextHasNoChanges(t *testing.T) {
	t.Parallel()
	lines := []string{"# Title", "", "Some **bold** text.", "", "- one", "- two"}
	body, _ := json.Marshal(map[string]any{"kind": "md", "old": lines, "new": lines})
	req := httptest.NewRequest(http.MethodPost, "/api/mddiff", strings.NewReader(string(body)))
	rec := httptest.NewRecorder()
	(&Server{}).handleMdDiff(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var ans struct {
		Old, New []json.RawMessage
		Changes  []json.RawMessage
		Rows     []struct {
			A, B int
			Kind string
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	if len(ans.Changes) != 0 || len(ans.New) == 0 || len(ans.Old) != len(ans.New) {
		t.Fatalf("changes %d, old %d, new %d", len(ans.Changes), len(ans.Old), len(ans.New))
	}
	for _, r := range ans.Rows {
		if r.A == 0 || r.B == 0 {
			t.Fatalf("an unpaired row: %+v", r)
		}
	}
}
