package mddiff

import (
	"testing"

	"github.com/homeend/gigagit/internal/markdown"
)

// drawFence stands in for internal/diagram: every "mermaid" fence becomes a
// drawing of one row, its source's last line.
func drawFence(_ int, doc markdown.Doc) markdown.Doc {
	out := make([]markdown.Block, len(doc.Blocks))
	copy(out, doc.Blocks)
	for i := range out {
		b := &out[i]
		if b.Kind == markdown.KindCode && b.Lang == "mermaid" && len(b.Lines) > 0 {
			b.Lines = []markdown.CodeLine{{Text: "[" + b.Lines[len(b.Lines)-1].Text + "]"}, {Text: "second row"}}
			b.Lang, b.Diagram = "", "mermaid"
		}
	}
	doc.Blocks = out
	return doc
}

func TestADrawnDiagramIsOneUnitComparedWhole(t *testing.T) {
	t.Parallel()
	old := "intro\n\n```mermaid\ngraph LR\nA --> B\n```\n\ntail\n"
	new := "intro\n\n```mermaid\ngraph LR\nA --> C\n```\n\ntail\n"
	res := CompareWith(Markdown, old, new, Options{Doc: drawFence})
	if len(res.Old) != 3 || len(res.New) != 3 {
		t.Fatalf("units %d / %d, want 3 each (intro, the diagram, tail)", len(res.Old), len(res.New))
	}
	u := res.New[1]
	if u.Kind != UnitDiagram || u.Lang != "mermaid" || len(u.Art) != 2 || u.Art[0] != "[A --> C]" || u.Line != 3 || u.End != 6 {
		t.Fatalf("diagram unit = %+v", u)
	}
	if len(res.Rows) != 3 || res.Rows[1].Kind != RowChange || res.Rows[1].A != 2 || res.Rows[1].B != 2 {
		t.Fatalf("rows = %+v: the two drawings pair as one changed row", res.Rows)
	}
	if len(u.Marks) != 0 || len(res.Old[1].Marks) != 0 {
		t.Fatal("a drawing carries word marks")
	}
	if same := CompareWith(Markdown, old, old, Options{Doc: drawFence}); len(same.Changes) != 0 {
		t.Fatalf("the same drawing twice: %d changes", len(same.Changes))
	}
	// without the hook nothing changes for anyone else
	if plain := CompareAs(Markdown, old, new); plain.Old[1].Kind != UnitCode {
		t.Fatalf("CompareAs drew: %+v", plain.Old[1])
	}
}
