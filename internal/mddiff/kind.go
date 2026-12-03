package mddiff

import (
	"path/filepath"
	"strings"

	"github.com/homeend/gigagit/internal/htmldoc"
	"github.com/homeend/gigagit/internal/markdown"
)

// Kind is a kind of file the rendered view reads. Every kind becomes the same
// block tree, so everything past Parse — units, rows, marks, notes — is one
// code path.
type Kind string

const (
	Markdown Kind = "md"
	HTML     Kind = "html"
	// Mermaid and PlantUML are files that ARE one diagram (.mmd, .puml): the
	// whole text is one diagram block, drawn by whoever draws a markdown
	// file's diagram fences (internal/diagram, which a frontend hooks in).
	Mermaid  Kind = "mermaid"
	PlantUML Kind = "plantuml"
)

// KindOf is the kind of file path names, "" when the rendered view is not
// offered for it. The ONE rule: the TUI and gg web both ask here (the page
// through mdunits.js's renderedKind, pinned against this by a test).
func KindOf(path string) Kind {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown", ".mdown":
		return Markdown
	case ".html", ".htm", ".xhtml":
		return HTML
	case ".mmd", ".mermaid":
		return Mermaid
	case ".puml", ".plantuml", ".pu":
		return PlantUML
	}
	return ""
}

// Valid reports whether k is a kind Parse reads (a wire value is checked
// here before it is used).
func (k Kind) Valid() bool { return k == Markdown || k == HTML || k.Diagram() }

// Diagram reports a kind whose whole file is one diagram.
func (k Kind) Diagram() bool { return k == Mermaid || k == PlantUML }

// Diagrams reports whether a file of kind k can hold diagrams to draw: a
// markdown file's fences, a diagram file itself.
func (k Kind) Diagrams() bool { return k == Markdown || k.Diagram() }

// Parse reads text as a FILE of kind k, every block naming its source lines.
// An unknown kind is read as markdown.
func Parse(k Kind, text string) markdown.Doc {
	switch {
	case k == HTML:
		return htmldoc.Parse(text)
	case k.Diagram():
		return diagramDoc(k, text)
	}
	return markdown.ParseWith(text, markdown.Options{SoftBreaks: true, Lines: true})
}

// diagramDoc is a diagram file as a document: ONE code block in the
// diagram's language holding every line of the file (so nothing in the text
// can end it, and line N of the block is line N of the file), which
// internal/diagram draws as it draws a markdown fence. Trailing blank lines
// are not part of it; a file of blank lines is an empty document. Past the
// parser's bounds the text is refused by the callers (markdown.MaxInput).
func diagramDoc(k Kind, text string) markdown.Doc {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return markdown.Doc{}
	}
	b := markdown.Block{Kind: markdown.KindCode, Lang: string(k), Line: 1, End: len(lines),
		Lines: make([]markdown.CodeLine, len(lines)), RowLines: make([]markdown.LineSpan, len(lines))}
	for i, l := range lines {
		b.Lines[i] = markdown.CodeLine{Text: l}
		b.RowLines[i] = markdown.LineSpan{Line: i + 1, End: i + 1}
	}
	return markdown.Doc{Blocks: []markdown.Block{b}}
}
