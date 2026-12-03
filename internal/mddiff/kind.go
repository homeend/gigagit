package mddiff

import (
	"path/filepath"
	"strings"

	"github.com/homeend/gigagit/internal/htmldoc"
	"github.com/homeend/gigagit/internal/markdown"
)

// Kind is a kind of file the rendered view reads. Both kinds become the same
// block tree, so everything past Parse — units, rows, marks, notes — is one
// code path.
type Kind string

const (
	Markdown Kind = "md"
	HTML     Kind = "html"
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
	}
	return ""
}

// Valid reports whether k is a kind Parse reads (a wire value is checked
// here before it is used).
func (k Kind) Valid() bool { return k == Markdown || k == HTML }

// Parse reads text as a FILE of kind k, every block naming its source lines.
// An unknown kind is read as markdown.
func Parse(k Kind, text string) markdown.Doc {
	if k == HTML {
		return htmldoc.Parse(text)
	}
	return markdown.ParseWith(text, markdown.Options{SoftBreaks: true, Lines: true})
}
