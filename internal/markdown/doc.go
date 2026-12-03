// Package markdown parses the GitHub-flavoured subset of markdown that forge
// text (a pull request's description, comments and review threads) is written
// in, into a small JSON-serialisable block tree.
//
// There is ONE parser, and it is this one: the web paints the tree it is sent
// (static/markdown.js never parses), and the TUI lays the same tree out in
// rows. The JSON tags below are therefore a wire contract.
//
// Parse is total — it never fails and never panics — and bounded: oversized
// input, deep nesting and very wide tables degrade to plain paragraphs. Raw
// HTML is never interpreted; it is ordinary text — except an HTML comment
// outside code, which (as on GitHub) shows nothing. A link or image destination
// survives only when it is http(s) (see safeURL), so no consumer ever holds
// another scheme in an InLink's or InImage's URL. ParseWith lets one caller
// keep other destinations it accepts — as InAnchor, never as a link.
//
// Pure: stdlib + internal/syntax (fenced code colouring). No git, domain, TUI
// or web imports.
package markdown

// Block kinds.
const (
	KindPara    = "p"
	KindHeading = "h"
	KindList    = "list"
	KindQuote   = "quote"
	KindCode    = "code"
	KindTable   = "table"
	KindRule    = "hr"
)

// Inline kinds.
const (
	InText   = "text"
	InStrong = "strong"
	InEm     = "em"
	InDel    = "del"
	InCode   = "code"
	InLink   = "link"
	InImage  = "image"
	InRef    = "ref" // an @mention or a #123 reference: styled, never an action
	InBreak  = "br"
	// InAnchor is a link whose destination the caller's Options.Anchor
	// accepted (ParseWith only): URL is the destination as written, In the
	// label. The parser leaves Text empty — a consumer may number anchors there.
	InAnchor = "anchor"
)

// Options tunes ParseWith. The zero value is Parse.
type Options struct {
	// Anchor is asked about every link destination that is not http(s) and
	// not a dropped scheme; a destination it accepts becomes an InAnchor.
	Anchor func(dest string) bool
	// SoftBreaks reads the text as a FILE, not a forge comment: a newline
	// inside a paragraph is a space, and only a hard break — two or more
	// trailing spaces, or a trailing backslash — is an InBreak.
	SoftBreaks bool
	// Lines stamps every block with the source lines it was read from
	// (Block.Line / End) — the link a reader of a FILE needs to name a line.
	Lines bool
}

// Task states of a list item.
const (
	TaskOpen = "open"
	TaskDone = "done"
)

// The bounds past which Parse degrades rather than recursing or allocating
// without limit.
const (
	MaxInput     = 256 << 10 // bytes; larger input is split into paragraphs only
	MaxDepth     = 8         // container (quote/list) and inline nesting
	MaxTableCols = 64
	MaxLexLines  = 2000 // a fenced block longer than this is not coloured
)

// Doc is one parsed text.
type Doc struct {
	Blocks []Block `json:"blocks"`
}

// Block is one block node; which fields are set depends on Kind.
type Block struct {
	Kind    string       `json:"k"`
	Level   int          `json:"level,omitempty"`   // h: 1–6
	Inline  []Inline     `json:"in,omitempty"`      // p, h
	Ordered bool         `json:"ordered,omitempty"` // list
	Start   int          `json:"start,omitempty"`   // list: the first number
	Items   []Item       `json:"items,omitempty"`   // list
	Blocks  []Block      `json:"blocks,omitempty"`  // quote
	Lang    string       `json:"lang,omitempty"`    // code: the info string's first word
	Lines   []CodeLine   `json:"lines,omitempty"`   // code
	Head    [][]Inline   `json:"head,omitempty"`    // table
	Rows    [][][]Inline `json:"rows,omitempty"`    // table
	Align   []string     `json:"align,omitempty"`   // table: "" | left | center | right
	// Line / End are the block's source lines, 1-based and inclusive, in the
	// text given to ParseWith — set only with Options.Lines. A container's
	// range holds its children's.
	Line int `json:"l,omitempty"`
	End  int `json:"e,omitempty"`
	// Col is the byte column (1-based) the block starts at on its first
	// line — set only by internal/htmldoc, and only for a block that shares
	// that line with another one (a minified page): the line alone does not
	// name its place then. 0: the line does.
	Col int `json:"c,omitempty"`
	// RowLines names the source lines of a code block's lines (one span per
	// entry of Lines) or of a table's rows (the head's span first — zero for
	// a table without one — then one per entry of Rows), for a source whose
	// lines do not simply follow the block's first one. The markdown parser
	// never sets it: a fenced block's lines and a table's rows are counted
	// from Line. internal/htmldoc does.
	RowLines []LineSpan `json:"rl,omitempty"`
	// Diagram marks a code block whose Lines are a DRAWN diagram (text-art)
	// rather than source, and names what drew it ("mermaid", "plantuml");
	// SVG is its picture when the tool made one. Set by internal/diagram
	// only — neither parser draws.
	Diagram string `json:"dg,omitempty"`
	SVG     string `json:"svg,omitempty"`
}

// LineSpan is a range of source lines, 1-based and inclusive; Col as
// Block.Col, for a code line or a table row.
type LineSpan struct {
	Line int `json:"l,omitempty"`
	End  int `json:"e,omitempty"`
	Col  int `json:"c,omitempty"`
}

// Item is one list item.
type Item struct {
	Task   string  `json:"task,omitempty"` // "" | open | done
	Blocks []Block `json:"blocks"`
}

// CodeLine is one line of a fenced block, with its token runs when the
// block's language is known.
type CodeLine struct {
	Text string    `json:"t"`
	Toks []WireTok `json:"toks,omitempty"`
}

// WireTok is one coloured run: rune offsets [Start, End) and the class suffix
// syntax.Class.String() hands out ("kw", "str", …).
type WireTok struct {
	Start int    `json:"s"`
	End   int    `json:"e"`
	Class string `json:"c"`
}

// Inline is one inline node.
type Inline struct {
	Kind string   `json:"k"`
	Text string   `json:"t,omitempty"`   // text, code, ref; image: the alt text
	URL  string   `json:"url,omitempty"` // link, image — only ever http(s)
	In   []Inline `json:"in,omitempty"`  // strong, em, del, link
}
