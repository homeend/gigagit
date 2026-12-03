package mddiff

import (
	"testing"

	"github.com/homeend/gigagit/internal/diagram"
	"github.com/homeend/gigagit/internal/markdown"
)

// A diagram file is ONE block in the diagram's language, line N of the block
// being line N of the file — whatever the text holds.
func TestDiagramFileIsOneBlock(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]Kind{"a/flow.mmd": Mermaid, "X.MERMAID": Mermaid, "seq.puml": PlantUML, "s.plantuml": PlantUML, "s.pu": PlantUML, "mmd": "", "a.mmd.txt": ""} {
		if got := KindOf(path); got != want {
			t.Errorf("KindOf(%q) = %q, want %q", path, got, want)
		}
	}
	for _, k := range []Kind{Mermaid, PlantUML} {
		if !k.Valid() || !k.Diagram() || !k.Diagrams() {
			t.Errorf("%s: valid %v diagram %v diagrams %v", k, k.Valid(), k.Diagram(), k.Diagrams())
		}
	}
	if Markdown.Diagram() || !Markdown.Diagrams() || HTML.Diagrams() || Kind("x").Valid() {
		t.Error("markdown holds diagrams and is not one; HTML has none")
	}
	// a fence inside the text, CRLF, and blank lines at the end
	src := "graph TD\r\n  A --> B\n```\n# not a heading\n\n  B --> C\n\n\n"
	doc := Parse(Mermaid, src)
	if len(doc.Blocks) != 1 {
		t.Fatalf("blocks: %+v", doc.Blocks)
	}
	b := doc.Blocks[0]
	if b.Kind != markdown.KindCode || diagram.Kind(b.Lang) != diagram.Mermaid || b.Line != 1 || b.End != 6 || len(b.Lines) != 6 || len(b.RowLines) != 6 {
		t.Fatalf("block: %+v", b)
	}
	if b.Lines[0].Text != "graph TD" || b.Lines[2].Text != "```" || b.RowLines[5] != (markdown.LineSpan{Line: 6, End: 6}) {
		t.Fatalf("lines: %+v %+v", b.Lines, b.RowLines)
	}
	if f := diagram.Fences(doc); len(f) != 1 || f[0].Kind != diagram.Mermaid || f[0].Line != 1 || f[0].End != 6 {
		t.Fatalf("fences: %+v", f)
	}
	if f := diagram.Fences(Parse(PlantUML, "@startuml\nA -> B\n@enduml\n")); len(f) != 1 || f[0].Kind != diagram.PlantUML || f[0].Src != "@startuml\nA -> B\n@enduml" {
		t.Fatalf("plantuml fences: %+v", f)
	}
	for _, empty := range []string{"", "\n\n", "  \n\t\n"} {
		if d := Parse(Mermaid, empty); len(d.Blocks) != 0 {
			t.Errorf("%q: %+v", empty, d.Blocks)
		}
	}
	// the units a page compares: the file's lines, each with its own line
	us := UnitsOf(Mermaid, "graph TD\nA --> B\n")
	if len(us) != 2 || us[0].Kind != UnitCode || us[1].Line != 2 {
		t.Fatalf("units: %+v", us)
	}
}
