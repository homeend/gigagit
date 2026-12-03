package web

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/mddiff"
)

func mdFlowLines(last string) string {
	lines := []string{"# T", "", "```mermaid", "graph LR", "Web --> " + last, "```", "", "tail"}
	b, _ := json.Marshal(lines)
	return string(b)
}

func decodeMdDiff(t *testing.T, body string) mdDiffAnswer {
	t.Helper()
	rec := postMdDiff(t, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var res mdDiffAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	return res
}

// Nothing is drawn until the page asks: the answer only COUNTS the diagrams,
// which is what the page's question needs.
func TestMdDiffCountsDiagramsButDrawsOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	res := decodeMdDiff(t, `{"old":`+mdFlowLines("One")+`,"new":`+mdFlowLines("Two")+`}`)
	if res.Diagrams == nil || res.Diagrams.Count != 1 || res.Diagrams.Drawn {
		t.Fatalf("diagrams = %+v, want 1 counted, none drawn", res.Diagrams)
	}
	for _, u := range res.New {
		if u.Kind == mddiff.UnitDiagram {
			t.Fatal("a diagram was drawn unasked")
		}
	}
	if plain := decodeMdDiff(t, `{"old":["# T"],"new":["# T","","text"]}`); plain.Diagrams != nil {
		t.Fatalf("a file with no diagrams reports %+v", plain.Diagrams)
	}
}

func TestMdDiffDrawsADiagramAsOneUnitComparedWhole(t *testing.T) {
	t.Parallel()
	res := decodeMdDiff(t, `{"diagrams":true,"old":`+mdFlowLines("One")+`,"new":`+mdFlowLines("Two")+`}`)
	if res.Diagrams == nil || !res.Diagrams.Drawn || len(res.Diagrams.Notes) != 0 {
		t.Fatalf("diagrams = %+v", res.Diagrams)
	}
	var dia []mddiff.Unit
	for _, u := range res.New {
		if u.Kind == mddiff.UnitDiagram {
			dia = append(dia, u)
		}
		if u.Kind == mddiff.UnitCode {
			t.Fatalf("the fence's source is still a code unit: %+v", u)
		}
	}
	if len(dia) != 1 || dia[0].Lang != "mermaid" || len(dia[0].Art) == 0 || !strings.Contains(strings.Join(dia[0].Art, "\n"), "Two") {
		t.Fatalf("diagram units = %+v", dia)
	}
	if dia[0].Line != 3 || dia[0].End != 6 || len(dia[0].Marks) != 0 {
		t.Fatalf("the unit names lines %d-%d (want the fence 3-6), marks %v", dia[0].Line, dia[0].End, dia[0].Marks)
	}
	changed := 0
	for _, r := range res.Rows {
		if r.Kind != mddiff.RowSame {
			changed++
		}
	}
	if changed != 1 || len(res.Changes) != 1 {
		t.Fatalf("%d changed rows, %d changes: a changed diagram is one change", changed, len(res.Changes))
	}
	// the same picture on both sides is no change
	same := decodeMdDiff(t, `{"diagrams":true,"old":`+mdFlowLines("Same")+`,"new":`+mdFlowLines("Same")+`}`)
	if len(same.Changes) != 0 {
		t.Fatalf("identical diagrams show %d changes", len(same.Changes))
	}
}

func TestMdDiffSaysWhyADiagramWasNotDrawn(t *testing.T) {
	t.Parallel()
	lines, _ := json.Marshal([]string{"```mermaid", "classDiagram", "A <|-- B", "```"})
	res := decodeMdDiff(t, `{"diagrams":true,"old":[],"new":`+string(lines)+`}`)
	if res.Diagrams == nil || len(res.Diagrams.Notes) != 1 || !strings.Contains(res.Diagrams.Notes[0], "cannot be drawn") {
		t.Fatalf("diagrams = %+v", res.Diagrams)
	}
	if res.Diagrams.Missing || res.Diagrams.Install != "" {
		t.Fatalf("a Mermaid refusal offers an install: %+v", res.Diagrams)
	}
	kept := false
	for _, u := range res.New {
		kept = kept || (u.Kind == mddiff.UnitCode && u.Code != nil && u.Code.Text == "classDiagram")
	}
	if !kept {
		t.Fatal("the source of an undrawn diagram is gone")
	}
}

func TestMdDiffDrawsNoDiagramsInAnHTMLFile(t *testing.T) {
	t.Parallel()
	rec := postMdDiff(t, `{"kind":"html","diagrams":true,"old":["<p>a</p>"],"new":["<pre>graph LR","A --> B</pre>"]}`)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"diagrams"`) || strings.Contains(rec.Body.String(), `"k":"diagram"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestDiagramChoiceSurvivesUIState(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"on": "on", "off": "off", "": "", "yes": "", "<script>": ""} {
		if got := allowedDiagrams(in); got != want {
			t.Errorf("allowedDiagrams(%q) = %q, want %q", in, got, want)
		}
	}
}

// The page paints a diagram unit as text in a <pre>, or its SVG as an IMAGE:
// nothing of the unit is ever written as markup.
func TestDiagramUnitIsPaintedInertJS(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; the JS guard needs it")
	}
	dir := t.TempDir()
	for _, f := range []string{"markdown.js", "mdunits.js"} {
		src, err := os.ReadFile(filepath.Join("static", f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), src, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"type":"module"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `
import { unitHTML } from "./mdunits.js";
const esc = (s) => String(s).replace(/[&<>"']/g, (c) => "&#" + c.charCodeAt(0) + ";");
const art = unitHTML({ k: "diagram", lang: "mermaid", art: ["<b>A</b> --> \"B\"", "<script>x</script>"], l: 3, e: 6 }, esc);
const svg = unitHTML({ k: "diagram", lang: "plantuml", svg: "<svg onload=\"alert(1)\"><script>x</script>'\"</svg>", l: 3, e: 6 }, esc);
const bad = unitHTML({ k: "diagram", lang: "\"><img onerror=x>", art: 7, svg: {} }, esc);
console.log(JSON.stringify({ art, svg, bad }));
`
	if err := os.WriteFile(filepath.Join(dir, "t.mjs"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, filepath.Join(dir, "t.mjs")).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	var got struct{ Art, Svg, Bad string }
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if !strings.Contains(got.Art, `<pre class="md-code mdd-art"`) || strings.Contains(got.Art, "<b>") || strings.Contains(got.Art, "<script") {
		t.Errorf("text drawing not inert: %s", got.Art)
	}
	if !strings.Contains(got.Svg, `<img alt="plantuml diagram" src="data:image/svg+xml;charset=utf-8,`) {
		t.Errorf("a picture is not an image: %s", got.Svg)
	}
	if strings.Contains(got.Svg, "<svg") || strings.Contains(got.Svg, "<script") || strings.Count(got.Svg, `"`) != 8 {
		t.Errorf("the SVG reached the markup, or broke out of its attribute: %s", got.Svg)
	}
	if strings.Contains(got.Bad, "onerror") || strings.Contains(got.Bad, "<img") {
		t.Errorf("a hostile unit reached the markup: %s", got.Bad)
	}
}

// A diagram file (.mmd): the whole text is one diagram, drawn when the page
// asks (it asks at once for such a file) and compared whole.
func TestMdDiffDrawsADiagramFile(t *testing.T) {
	t.Parallel()
	body := func(draw bool, last string) string {
		lines, _ := json.Marshal([]string{"graph LR", "Web --> " + last})
		old, _ := json.Marshal([]string{"graph LR", "Web --> Old"})
		return `{"kind":"mermaid","diagrams":` + map[bool]string{true: "true", false: "false"}[draw] + `,"old":` + string(old) + `,"new":` + string(lines) + `}`
	}
	src := decodeMdDiff(t, body(false, "New"))
	if src.Diagrams == nil || src.Diagrams.Count != 1 || src.Diagrams.Drawn || len(src.New) != 2 || src.New[0].Kind != mddiff.UnitCode {
		t.Fatalf("undrawn: %+v units %+v", src.Diagrams, src.New)
	}
	res := decodeMdDiff(t, body(true, "New"))
	if res.Diagrams == nil || !res.Diagrams.Drawn || len(res.Diagrams.Notes) != 0 {
		t.Fatalf("diagrams = %+v", res.Diagrams)
	}
	if len(res.New) != 1 || res.New[0].Kind != mddiff.UnitDiagram || res.New[0].Line != 1 || res.New[0].End != 2 || len(res.Changes) != 1 {
		t.Fatalf("new units %+v, changes %v", res.New, res.Changes)
	}
	if rec := postMdDiff(t, `{"kind":"dot","old":[],"new":["x"]}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("an unknown kind: %d", rec.Code)
	}
}
