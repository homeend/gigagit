// Package htmldoc reads an HTML file as the TEXT a browser would show and
// returns it as internal/markdown's block tree — headings, paragraphs, lists,
// quotes, preformatted text, tables — so every consumer of that tree (the
// rendered diff of the TUI and of gg web) shows an HTML file with no code of
// its own.
//
// It is a reading aid, not a browser: no script runs, no stylesheet is
// applied, nothing is fetched. What is not text — the head, scripts, styles,
// templates, embedded media, form controls, anything marked hidden — shows
// nothing. An image is its alt text.
//
// Every block carries the source lines it was read from (Block.Line / End,
// and RowLines for a preformatted block's lines and a table's rows). On
// broken markup the STRUCTURE may degrade to plain paragraphs; a line number
// never names a line outside the text.
//
// Parse is total — it never fails and never panics — and bounded like the
// markdown parser: nesting past markdown.MaxDepth flattens, a table wider
// than markdown.MaxTableCols becomes paragraphs.
//
// Only the tokenizer of golang.org/x/net/html is used (its tree builder
// keeps no source positions). Pure: that, stdlib and internal/markdown.
package htmldoc

import (
	"bytes"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"github.com/homeend/gigagit/internal/markdown"
)

// maxNest bounds the element stack: a start tag past it is not opened (its
// content joins its parent), so no input makes the tree — or the walks over
// it — deep.
const maxNest = 200

// node is one element or one text of the light tree the tokens are folded
// into before conversion.
type node struct {
	tag  string // "" = a text
	text string // a text: decoded
	at   int    // the line the token starts on
	col  int    // the byte column (1-based) it starts at; a text: its first non-space byte's, on line
	// line / end: a text's first and last line holding something other than
	// white space (0: blank).
	line, end int
	nl        int  // a text: the newlines in its source bytes
	leaf      bool // written self-closing: an element with no content
	attr      map[string]string
	kids      []*node
	blocky    int8 // hasBlock's memo: 0 unknown, 1 yes, 2 no
}

// Parse reads src as an HTML file.
func Parse(src string) markdown.Doc {
	root, _ := build(src)
	c := conv{total: strings.Count(src, "\n") + 1}
	s := sink{c: &c}
	s.walk(root.kids)
	s.flush()
	c.clamp(s.out)
	columns(s.out)
	if s.out == nil {
		s.out = []markdown.Block{}
	}
	return markdown.Doc{Blocks: s.out}
}

// ---- tokens → tree -------------------------------------------------------

var (
	voidTags = set("area", "base", "br", "col", "embed", "frame", "hr", "img", "input", "keygen", "link", "meta", "param", "source", "track", "wbr")
	// closesP: a start tag that ends an open paragraph.
	closesP = set("address", "article", "aside", "blockquote", "center", "details", "dialog", "dir", "div", "dl", "dd", "dt",
		"fieldset", "figcaption", "figure", "footer", "form", "h1", "h2", "h3", "h4", "h5", "h6", "header", "hgroup", "hr",
		"li", "main", "menu", "nav", "ol", "p", "pre", "section", "summary", "table", "ul")
	pScope    = set("table", "td", "th", "caption", "button", "object", "template")
	headings  = set("h1", "h2", "h3", "h4", "h5", "h6")
	tableTags = set("table", "thead", "tbody", "tfoot", "tr", "td", "th", "caption")
	cellScope = set("table", "td", "th", "caption")
	// keptAttrs are the only attributes the conversion reads.
	keptAttrs = set("href", "src", "alt", "start", "class", "hidden", "style", "type", "checked", "colspan", "open")
)

func set(tags ...string) map[string]bool {
	m := make(map[string]bool, len(tags))
	for _, t := range tags {
		m[t] = true
	}
	return m
}

type builder struct {
	stack []*node // stack[0] is the root
}

func (b *builder) top() *node { return b.stack[len(b.stack)-1] }

func (b *builder) add(n *node) { t := b.top(); t.kids = append(t.kids, n) }

// nearest is the index of the innermost open element named in want, or -1
// when none is open before one named in stop.
func (b *builder) nearest(want, stop map[string]bool) int {
	for i := len(b.stack) - 1; i > 0; i-- {
		t := b.stack[i].tag
		if want[t] {
			return i
		}
		if stop[t] {
			return -1
		}
	}
	return -1
}

func (b *builder) closeNearest(want, stop map[string]bool) {
	if i := b.nearest(want, stop); i > 0 {
		b.stack = b.stack[:i]
	}
}

var (
	liTags, liStop    = set("li"), set("ul", "ol", "menu", "dir", "table", "td", "th")
	dtTags, dtStop    = set("dt", "dd"), set("dl", "table", "td", "th")
	trTags, tableStop = set("tr"), set("table")
	tdTags            = set("td", "th")
	secTags           = set("thead", "tbody", "tfoot")
	optTags, optStop  = set("option"), set("select", "datalist")
	pTags             = set("p")
	noStop            = map[string]bool{}
	headTag           = set("head")
	headContent       = set("head", "base", "link", "meta", "title", "style", "script", "noscript", "template")
	newline           = []byte("\n")
)

// asciiSpace is HTML's white space: what collapses. A no-break space is text.
const asciiSpace = " \t\n\r\f"

// build folds the token stream into a tree. It also returns how many bytes
// the tokens covered: every byte of src, which is what makes a token's line
// (counted from the newlines of the tokens before it) exact.
func build(src string) (*node, int) {
	root := &node{tag: "#root"}
	b := builder{stack: []*node{root}}
	z := html.NewTokenizer(strings.NewReader(src))
	z.AllowCDATA(true)            // XHTML: a CDATA section is text
	line, seen, lineAt := 1, 0, 0 // lineAt: the bytes before the current line
	for {
		tt := z.Next()
		raw := z.Raw()
		at, col := line, seen-lineAt+1
		if i := bytes.LastIndexByte(raw, '\n'); i >= 0 {
			lineAt = seen + i + 1
		}
		seen += len(raw)
		line += bytes.Count(raw, newline)
		switch tt {
		case html.ErrorToken:
			return root, seen
		case html.TextToken:
			n := &node{at: at, col: col, nl: bytes.Count(raw, newline)}
			if i := bytes.IndexFunc(raw, notSpace); i >= 0 {
				n.col = col + i
				if k := bytes.LastIndexByte(raw[:i], '\n'); k >= 0 {
					n.col = i - k
				}
				if b.top().tag == "head" { // text ends a head whose end tag was left out
					b.stack = b.stack[:len(b.stack)-1]
				}
				j := bytes.LastIndexFunc(raw, notSpace)
				n.line = at + bytes.Count(raw[:i], newline)
				n.end = at + bytes.Count(raw[:j], newline)
			}
			n.text = string(z.Text()) // after raw: unescaping rewrites the buffer
			b.add(n)
		case html.StartTagToken, html.SelfClosingTagToken:
			name, more := z.TagName()
			n := &node{tag: string(name), at: at, col: col, leaf: tt == html.SelfClosingTagToken}
			if n.leaf { // <script/> holds no script: what follows is the page
				z.NextIsNotRawText()
			}
			for more {
				var k, v []byte
				k, v, more = z.TagAttr()
				if keptAttrs[string(k)] {
					if n.attr == nil {
						n.attr = map[string]string{}
					}
					if _, dup := n.attr[string(k)]; !dup { // the first one wins, as in a browser
						n.attr[string(k)] = string(v)
					}
				}
			}
			b.start(n)
		case html.EndTagToken:
			name, _ := z.TagName()
			b.end(string(name), at)
		}
	}
}

func notSpace(r rune) bool { return !strings.ContainsRune(asciiSpace, r) }

func (b *builder) start(n *node) {
	t := n.tag
	// </head> and <body> are optional: anything that is not head content
	// ends an open head, or the whole page would sit inside it, unseen.
	if !headContent[t] {
		if i := b.nearest(headTag, noStop); i > 0 {
			b.stack = b.stack[:i]
		}
	}
	switch {
	case t == "li":
		b.closeNearest(liTags, liStop)
	case t == "dt" || t == "dd":
		b.closeNearest(dtTags, dtStop)
	case t == "tr":
		b.closeNearest(trTags, tableStop)
	case t == "td" || t == "th":
		b.closeNearest(tdTags, tableStop)
	case secTags[t]:
		b.closeNearest(secTags, tableStop)
	case t == "option" || t == "optgroup":
		b.closeNearest(optTags, optStop)
	}
	if closesP[t] {
		b.closeNearest(pTags, pScope)
	}
	if headings[t] && headings[b.top().tag] {
		b.stack = b.stack[:len(b.stack)-1]
	}
	b.add(n)
	// Past the bound an element is not opened — except one that shows
	// nothing, so that its content stays inside it (one level, no deeper).
	if !voidTags[t] && !n.leaf && (len(b.stack) < maxNest || (len(b.stack) == maxNest && skipped(n))) {
		b.stack = append(b.stack, n)
	}
}

func (b *builder) end(t string, at int) {
	switch {
	case t == "br": // </br> is a line break
		b.add(&node{tag: "br", at: at})
	case headings[t]:
		b.closeNearest(headings, cellScope)
	case tableTags[t]:
		b.closeNearest(set(t), noStop)
	default:
		b.closeNearest(set(t), cellScope)
	}
}

// ---- tree → blocks -------------------------------------------------------

var (
	// skipTags show no text of their own in a page.
	skipTags = set("head", "script", "style", "template", "noscript", "svg", "math", "canvas", "audio", "video", "iframe",
		"object", "embed", "select", "datalist", "map", "title", "meta", "link", "base", "area", "col", "colgroup", "frame",
		"frameset", "param", "source", "track", "input", "wbr", "noframes", "noembed", "textarea")
	blockTags = set("address", "article", "aside", "blockquote", "body", "caption", "center", "dd", "details", "dialog", "dir",
		"div", "dl", "dt", "fieldset", "figcaption", "figure", "footer", "form", "h1", "h2", "h3", "h4", "h5", "h6", "header",
		"hgroup", "hr", "html", "legend", "li", "main", "menu", "nav", "ol", "p", "pre", "section", "summary", "table", "tbody",
		"td", "tfoot", "th", "thead", "tr", "ul")
	listTags   = set("ul", "ol", "menu", "dir")
	strongTags = set("b", "strong")
	emTags     = set("i", "em", "cite", "var", "dfn")
	delTags    = set("s", "del", "strike")
	codeTags   = set("code", "kbd", "samp", "tt")
)

type conv struct {
	total int // lines in the text: no block names a line past it
}

// skipped reports whether n shows nothing: a tag that never does, or an
// element the markup itself hides.
func skipped(n *node) bool {
	if skipTags[n.tag] {
		return true
	}
	if n.tag == "dialog" {
		if _, open := n.attr["open"]; !open {
			return true
		}
	}
	if _, ok := n.attr["hidden"]; ok {
		return true
	}
	if st, ok := n.attr["style"]; ok {
		squeezed := strings.ToLower(strings.Join(strings.Fields(st), ""))
		if strings.Contains(squeezed, "display:none") {
			return true
		}
	}
	return false
}

// hasBlock reports whether n is, or holds, a block element that shows.
func hasBlock(n *node) bool {
	if n.blocky == 0 {
		n.blocky = 2
		if n.tag != "" && !skipped(n) {
			if blockTags[n.tag] {
				n.blocky = 1
			} else {
				for _, k := range n.kids {
					if hasBlock(k) {
						n.blocky = 1
						break
					}
				}
			}
		}
	}
	return n.blocky == 1
}

// flow is the state of one run of inline text: HTML's white-space collapsing
// and the source lines the run was read from.
type flow struct {
	any       bool // something was emitted
	fresh     bool // nothing since the start or a break: a space is not owed
	space     bool // white space was seen since the last emitted text
	line, end int
	col       int // the column the run starts at on line
}

func newFlow() flow { return flow{fresh: true} }

func (f *flow) mark(line, end, col int) {
	if line <= 0 {
		return
	}
	switch {
	case f.line == 0 || line < f.line:
		f.line, f.col = line, col
	case line == f.line && col > 0 && (f.col == 0 || col < f.col):
		f.col = col
	}
	f.end = max(f.end, end, line)
}

// owed takes the space owed before the next piece of text, if any.
func (f *flow) owed() bool {
	o := f.space && !f.fresh
	f.space, f.fresh, f.any = false, false, true
	return o
}

// text collapses s: a run of ASCII white space is one space, none at the
// start of the run or after a break. (A no-break space is text.)
func (f *flow) text(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x80 && strings.ContainsRune(asciiSpace, r) {
			f.space = true
			continue
		}
		if f.owed() {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// inlineKids is the inline content of n's children.
func (c *conv) inlineKids(f *flow, n *node, depth int) []markdown.Inline {
	var out []markdown.Inline
	for _, k := range n.kids {
		out = append(out, c.inline(f, k, depth)...)
	}
	return out
}

// lead emits the space owed before a styled element, so it sits outside the
// style ("a <b>b</b>" is "a ", then a bold "b").
func lead(f *flow, out []markdown.Inline) []markdown.Inline {
	if f.space && !f.fresh {
		out = append(out, markdown.Inline{Kind: markdown.InText, Text: " "})
		f.space, f.fresh = false, true
	}
	return out
}

// hoist moves a space that opens a styled run out in front of it: where the
// space sits around a tag is markup, not text.
func hoist(out, in []markdown.Inline) ([]markdown.Inline, []markdown.Inline) {
	if len(in) == 0 || in[0].Kind != markdown.InText || !strings.HasPrefix(in[0].Text, " ") {
		return out, in
	}
	out = append(out, markdown.Inline{Kind: markdown.InText, Text: " "})
	if in[0].Text = strings.TrimLeft(in[0].Text, " "); in[0].Text == "" {
		in = in[1:]
	}
	return out, in
}

// inline is n as inline content. A block element met here (inside a heading
// or a table cell) is its text, set off by a space.
func (c *conv) inline(f *flow, n *node, depth int) []markdown.Inline {
	if n.tag == "" {
		if t := f.text(n.text); t != "" {
			f.mark(n.line, n.end, n.col)
			return []markdown.Inline{{Kind: markdown.InText, Text: t}}
		}
		return nil
	}
	if n.tag == "br" {
		if !f.any {
			return nil // a break before any text is no line
		}
		f.space, f.fresh = false, true
		return []markdown.Inline{{Kind: markdown.InBreak}}
	}
	if skipped(n) {
		return nil
	}
	wrap := func(kind string) []markdown.Inline {
		if depth >= markdown.MaxDepth {
			return c.inlineKids(f, n, depth)
		}
		out := lead(f, nil)
		out, in := hoist(out, c.inlineKids(f, n, depth+1))
		if len(in) == 0 {
			return out
		}
		return append(out, markdown.Inline{Kind: kind, In: in})
	}
	switch {
	case n.tag == "img":
		out := lead(f, nil)
		f.owed()
		f.mark(n.at, n.at, n.col)
		return append(out, markdown.Inline{Kind: markdown.InImage, Text: strings.Join(strings.Fields(n.attr["alt"]), " "), URL: httpURL(n.attr["src"])})
	case strongTags[n.tag]:
		return wrap(markdown.InStrong)
	case emTags[n.tag]:
		return wrap(markdown.InEm)
	case delTags[n.tag]:
		return wrap(markdown.InDel)
	case codeTags[n.tag]:
		out := lead(f, nil)
		t := flat(c.inlineKids(f, n, markdown.MaxDepth))
		if strings.HasPrefix(t, " ") {
			out, t = append(out, markdown.Inline{Kind: markdown.InText, Text: " "}), strings.TrimLeft(t, " ")
		}
		if t != "" {
			out = append(out, markdown.Inline{Kind: markdown.InCode, Text: t})
		}
		return out
	case n.tag == "a":
		if depth >= markdown.MaxDepth {
			return c.inlineKids(f, n, depth)
		}
		out := lead(f, nil)
		out, in := hoist(out, c.inlineKids(f, n, depth+1))
		if len(in) == 0 {
			return out
		}
		return append(out, markdown.Inline{Kind: markdown.InLink, URL: httpURL(n.attr["href"]), In: in})
	case n.tag == "q":
		out := []markdown.Inline{{Kind: markdown.InText, Text: f.text("“")}}
		out = append(out, c.inlineKids(f, n, depth)...)
		f.space = false
		return append(out, markdown.Inline{Kind: markdown.InText, Text: f.text("”")})
	case blockTags[n.tag]:
		f.space = true
		out := c.inlineKids(f, n, depth)
		f.space = true
		return out
	}
	return c.inlineKids(f, n, depth)
}

// flat is the text of an inline run.
func flat(in []markdown.Inline) string {
	var b strings.Builder
	for _, n := range in {
		switch n.Kind {
		case markdown.InBreak:
			b.WriteByte(' ')
		default:
			b.WriteString(n.Text)
			b.WriteString(flat(n.In))
		}
	}
	return b.String()
}

// trimTail drops what ends a run without showing: breaks and a last space.
func trimTail(in []markdown.Inline) []markdown.Inline {
	for len(in) > 0 {
		l := &in[len(in)-1]
		switch l.Kind {
		case markdown.InBreak:
		case markdown.InText:
			if l.Text = strings.TrimRight(l.Text, " "); l.Text != "" {
				return in
			}
		default:
			return in
		}
		in = in[:len(in)-1]
	}
	return in
}

// httpURL is dest when it is a clean http(s) URL, else "" — the block tree's
// rule (markdown's safeURL): no consumer ever holds another scheme.
func httpURL(dest string) string {
	dest = strings.TrimSpace(dest)
	low := strings.ToLower(dest)
	if !strings.HasPrefix(low, "http://") && !strings.HasPrefix(low, "https://") {
		return ""
	}
	if len(dest) > 2048 {
		return ""
	}
	for _, r := range dest {
		if r <= ' ' || r == 0x7f || r == '"' || r == '<' || r == '>' || r == '`' {
			return ""
		}
	}
	return dest
}

// sink collects the blocks of one container; cur is the paragraph being
// gathered from loose inline content.
type sink struct {
	c     *conv
	depth int // quote / list nesting
	out   []markdown.Block
	f     flow
	cur   []markdown.Inline
	began bool
}

func (s *sink) flush() {
	if in := trimTail(s.cur); len(in) > 0 {
		s.out = append(s.out, markdown.Block{Kind: markdown.KindPara, Inline: in, Line: s.f.line, End: s.f.end, Col: s.f.col})
	}
	s.cur, s.f = nil, newFlow()
}

func (s *sink) walk(kids []*node) {
	if !s.began {
		s.f, s.began = newFlow(), true
	}
	for _, n := range kids {
		switch {
		case n.tag == "":
			s.cur = append(s.cur, s.c.inline(&s.f, n, 0)...)
		case skipped(n):
		case hasBlock(n):
			s.flush()
			s.block(n)
			s.flush()
		default:
			s.cur = append(s.cur, s.c.inline(&s.f, n, 0)...)
		}
	}
}

// sub is a sink for a nested container.
func (s *sink) sub() *sink { return &sink{c: s.c, depth: s.depth + 1} }

func (s *sink) block(n *node) {
	switch {
	case headings[n.tag]:
		f := newFlow()
		if in := trimTail(s.c.inlineKids(&f, n, 0)); len(in) > 0 {
			s.out = append(s.out, markdown.Block{Kind: markdown.KindHeading, Level: int(n.tag[1] - '0'), Inline: in, Line: f.line, End: f.end, Col: f.col})
		}
	case n.tag == "hr":
		s.out = append(s.out, markdown.Block{Kind: markdown.KindRule, Line: n.at, End: n.at, Col: n.col})
	case n.tag == "dt":
		f := newFlow()
		if in := trimTail(s.c.inlineKids(&f, n, 1)); len(in) > 0 {
			s.out = append(s.out, markdown.Block{Kind: markdown.KindPara, Inline: []markdown.Inline{{Kind: markdown.InStrong, In: in}}, Line: f.line, End: f.end, Col: f.col})
		}
	case listTags[n.tag] && s.depth < markdown.MaxDepth:
		s.list(n)
	case n.tag == "blockquote" && s.depth < markdown.MaxDepth:
		in := s.sub()
		in.walk(n.kids)
		in.flush()
		if len(in.out) > 0 {
			b := markdown.Block{Kind: markdown.KindQuote, Blocks: in.out}
			b.Line, b.End = span(in.out)
			s.out = append(s.out, b)
		}
	case n.tag == "pre":
		s.pre(n)
	case n.tag == "table":
		s.table(n)
	default: // a container with no look of its own, or one past the nesting bound
		s.walk(n.kids)
	}
}

// span is the line range the blocks cover (0, 0 when none carries lines).
func span(blocks []markdown.Block) (line, end int) {
	for _, b := range blocks {
		if b.Line <= 0 {
			continue
		}
		if line == 0 || b.Line < line {
			line = b.Line
		}
		end = max(end, b.End, b.Line)
	}
	return line, end
}

func blank(n *node) bool { return n.tag == "" && n.line == 0 }

func (s *sink) list(n *node) {
	b := markdown.Block{Kind: markdown.KindList, Ordered: n.tag == "ol"}
	if b.Ordered {
		b.Start = 1
		if v, err := strconv.Atoi(strings.TrimSpace(n.attr["start"])); err == nil && v > -1_000_000 && v < 1_000_000 {
			b.Start = v
		}
	}
	var all []markdown.Block
	item := func(kids []*node) {
		in := s.sub()
		in.walk(kids)
		in.flush()
		it := markdown.Item{Task: task(kids), Blocks: in.out}
		if it.Blocks == nil {
			it.Blocks = []markdown.Block{}
		}
		b.Items = append(b.Items, it)
		all = append(all, in.out...)
	}
	var stray []*node // content outside any <li>: an item of its own
	for _, k := range n.kids {
		switch {
		case k.tag == "li" && !skipped(k):
			if len(stray) > 0 {
				item(stray)
				stray = nil
			}
			item(k.kids)
		case k.tag == "li" || blank(k) || (k.tag != "" && skipped(k)):
		default:
			stray = append(stray, k)
		}
	}
	if len(stray) > 0 {
		item(stray)
	}
	if len(b.Items) == 0 {
		return
	}
	if b.Line, b.End = span(all); b.Line == 0 {
		b.Line, b.End = n.at, n.at
	}
	s.out = append(s.out, b)
}

// task reads a list item that opens with a checkbox (bare or inside its
// label) as a task.
func task(kids []*node) string {
	for _, k := range kids {
		switch {
		case blank(k):
			continue
		case k.tag == "label" || k.tag == "p": // a loose item's paragraph
			return task(k.kids)
		case k.tag == "input" && strings.EqualFold(strings.TrimSpace(k.attr["type"]), "checkbox"):
			if _, ok := k.attr["checked"]; ok {
				return markdown.TaskDone
			}
			return markdown.TaskOpen
		}
		return ""
	}
	return ""
}

// pre is a preformatted block: its text as written, one code line per line,
// each naming its own source line.
func (s *sink) pre(n *node) {
	var (
		lines []markdown.CodeLine
		spans []markdown.LineSpan
		cur   strings.Builder
		at    int // the source line of the line being gathered (0: not begun)
		lang  string
	)
	if c := class(n); c != "" {
		lang = c
	}
	push := func(src int) {
		if at == 0 {
			at = src
		}
		lines = append(lines, markdown.CodeLine{Text: cur.String()})
		spans = append(spans, markdown.LineSpan{Line: at, End: at})
		cur.Reset()
		at = 0
	}
	var walk func(k *node, depth int)
	walk = func(k *node, depth int) {
		switch {
		case k.tag == "":
			// A newline the source wrote as an entity (or a bare \r) is no
			// source line: then every line of this text is the text's own.
			src, exact := k.at, strings.Count(k.text, "\n") == k.nl
			for _, r := range k.text {
				if r == '\n' {
					push(src)
					if exact {
						src++
					}
					continue
				}
				if at == 0 {
					at = src
				}
				cur.WriteRune(r)
			}
		case k.tag == "br":
			push(k.at)
		case skipped(k):
		default:
			if lang == "" && k.tag == "code" {
				lang = class(k)
			}
			for _, kk := range k.kids {
				walk(kk, depth+1)
			}
		}
	}
	for _, k := range n.kids {
		walk(k, 0)
	}
	if cur.Len() > 0 {
		push(at)
	}
	if len(lines) > 1 && lines[0].Text == "" { // the newline right after <pre> is not text
		lines, spans = lines[1:], spans[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1].Text) == "" {
		lines, spans = lines[:len(lines)-1], spans[:len(spans)-1]
	}
	if len(lines) == 0 {
		return
	}
	for i := range spans { // a newline written as an entity moves no source line
		l := min(max(spans[i].Line, n.at), s.c.total)
		col := 1 // a later line of the block starts its own source line
		if l == n.at {
			col = n.col // on the tag's line: the block's column
		}
		spans[i] = markdown.LineSpan{Line: l, End: l, Col: col}
	}
	b := markdown.Block{Kind: markdown.KindCode, Lang: lang, Lines: lines, RowLines: spans,
		Line: spans[0].Line, End: spans[len(spans)-1].End}
	for _, sp := range spans {
		b.Line, b.End = min(b.Line, sp.Line), max(b.End, sp.End)
	}
	markdown.ColourCode(&b)
	s.out = append(s.out, b)
}

// class is the language a class attribute names ("language-go", "lang-go").
func class(n *node) string {
	for _, c := range strings.Fields(n.attr["class"]) {
		for _, p := range []string{"language-", "lang-"} {
			if l, ok := strings.CutPrefix(strings.ToLower(c), p); ok && langOK(l) {
				return l
			}
		}
	}
	return ""
}

func langOK(l string) bool {
	if l == "" || len(l) > 32 || l == markdown.LangSuggestion { // a forge's block, not a language
		return false
	}
	for _, r := range l {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || strings.ContainsRune("_+#.-", r)) {
			return false
		}
	}
	return true
}

type tableRow struct {
	cells [][]markdown.Inline
	spans []int // each cell's colspan
	span  markdown.LineSpan
	head  bool
}

// table is a table's rows; a first row of header cells (or a <thead>'s) is
// its head. A table too wide for the tree is one paragraph per row.
func (s *sink) table(n *node) {
	var rows []tableRow
	row := func(tr *node, inHead bool) {
		r := tableRow{head: true}
		f := newFlow()
		got := false
		for _, k := range tr.kids {
			if blank(k) || (k.tag != "" && skipped(k)) {
				continue
			}
			cf := newFlow()
			var in []markdown.Inline
			if k.tag == "td" || k.tag == "th" {
				in = trimTail(s.c.inlineKids(&cf, k, 0))
			} else {
				in = trimTail(s.c.inline(&cf, k, 0))
			}
			if in == nil {
				in = []markdown.Inline{}
			}
			f.mark(cf.line, cf.end, cf.col)
			if k.tag != "th" {
				r.head = false
			}
			got = true
			r.cells = append(r.cells, in)
			v, _ := strconv.Atoi(strings.TrimSpace(k.attr["colspan"]))
			r.spans = append(r.spans, v)
		}
		if !got {
			return
		}
		r.head = r.head || inHead
		r.span = markdown.LineSpan{Line: f.line, End: f.end, Col: f.col}
		if f.line == 0 {
			r.span = markdown.LineSpan{Line: tr.at, End: tr.at, Col: tr.col}
		}
		rows = append(rows, r)
	}
	// before / after: a caption, or content a browser would move out of the
	// table, shown on the side of the rows it was written on.
	var before, after, loose []*node
	cellsDone := func() { // cells with no row of their own are one row
		if len(loose) > 0 {
			row(&node{tag: "tr", at: loose[0].at, kids: loose}, false)
			loose = nil
		}
	}
	var sect func(kids []*node, inHead bool)
	sect = func(kids []*node, inHead bool) {
		for _, k := range kids {
			switch {
			case blank(k) || (k.tag != "" && skipped(k)):
			case k.tag == "td" || k.tag == "th":
				loose = append(loose, k)
			case k.tag == "tr":
				cellsDone()
				row(k, inHead)
			case secTags[k.tag]:
				cellsDone()
				sect(k.kids, k.tag == "thead")
				cellsDone()
			case len(rows) == 0 && len(loose) == 0:
				before = append(before, k)
			default:
				cellsDone()
				after = append(after, k)
			}
		}
	}
	sect(n.kids, false)
	cellsDone()
	if len(before) > 0 {
		s.walk(before)
		s.flush()
	}
	defer func() {
		if len(after) > 0 {
			s.walk(after)
			s.flush()
		}
	}()
	cols := 0
	for _, r := range rows {
		cols = max(cols, len(r.cells))
	}
	if cols == 0 {
		return
	}
	if cols > markdown.MaxTableCols {
		for _, r := range rows {
			var in []markdown.Inline
			for _, c := range r.cells {
				if len(c) == 0 {
					continue
				}
				if len(in) > 0 {
					in = append(in, markdown.Inline{Kind: markdown.InText, Text: "  "})
				}
				in = append(in, c...)
			}
			if len(in) > 0 {
				s.out = append(s.out, markdown.Block{Kind: markdown.KindPara, Inline: in, Line: r.span.Line, End: r.span.End, Col: r.span.Col})
			}
		}
		return
	}
	// A span is padded with empty cells, but never past the widest row: a
	// "spans everything" colspan=100 does not make the table 100 wide.
	for i, r := range rows {
		room := cols - len(r.cells)
		out := make([][]markdown.Inline, 0, cols)
		for j, c := range r.cells {
			out = append(out, c)
			for v := r.spans[j]; v > 1 && room > 0; v, room = v-1, room-1 {
				out = append(out, []markdown.Inline{})
			}
		}
		rows[i].cells = out
	}
	pad := func(cells [][]markdown.Inline) [][]markdown.Inline {
		for len(cells) < cols {
			cells = append(cells, []markdown.Inline{})
		}
		return cells
	}
	b := markdown.Block{Kind: markdown.KindTable, Rows: [][][]markdown.Inline{}, Align: make([]string, cols), RowLines: []markdown.LineSpan{{}}}
	if rows[0].head {
		b.Head, b.RowLines[0] = pad(rows[0].cells), rows[0].span
		rows = rows[1:]
	}
	for _, r := range rows {
		b.Rows = append(b.Rows, pad(r.cells))
		b.RowLines = append(b.RowLines, r.span)
	}
	for _, sp := range b.RowLines {
		if sp.Line <= 0 {
			continue
		}
		if b.Line == 0 || sp.Line < b.Line {
			b.Line = sp.Line
		}
		b.End = max(b.End, sp.End)
	}
	s.out = append(s.out, b)
}

// columns keeps a column only where the line alone does not name a place:
// on a leaf (a paragraph, a heading, a rule, a code line, a table row) whose
// first line holds another leaf too — one that starts there (a minified page
// is one line) or one that began earlier and ends there (`<p>a⏎b</p><p>c</p>`).
// An ordinary file, one block per line, carries none.
func columns(blocks []markdown.Block) {
	on := map[int]int{} // line → leaves whose lines hold it
	var walk func(bs []markdown.Block, fn func(line, end int, col *int))
	walk = func(bs []markdown.Block, fn func(line, end int, col *int)) {
		for i := range bs {
			b := &bs[i]
			switch b.Kind {
			case markdown.KindList:
				b.Col = 0
				for j := range b.Items {
					walk(b.Items[j].Blocks, fn)
				}
			case markdown.KindQuote:
				b.Col = 0
				walk(b.Blocks, fn)
			case markdown.KindCode, markdown.KindTable:
				b.Col = 0
				for j := range b.RowLines {
					fn(b.RowLines[j].Line, b.RowLines[j].End, &b.RowLines[j].Col)
				}
			default:
				fn(b.Line, b.End, &b.Col)
			}
		}
	}
	walk(blocks, func(line, end int, _ *int) {
		if line <= 0 {
			return
		}
		// a leaf's first and last line are the only ones another leaf can
		// share with it (the lines between are inside its own markup)
		on[line]++
		if end > line {
			on[end]++
		}
	})
	walk(blocks, func(line, _ int, col *int) {
		if on[line] < 2 {
			*col = 0
		}
	})
}

// clamp is the last word on line numbers: whatever the markup did, a block
// with lines names lines of the text, in order.
func (c *conv) clamp(blocks []markdown.Block) {
	fix := func(line, end *int) {
		if *line <= 0 {
			*line, *end = 0, 0
			return
		}
		*line = min(*line, c.total)
		*end = min(max(*end, *line), c.total)
	}
	for i := range blocks {
		b := &blocks[i]
		fix(&b.Line, &b.End)
		for j := range b.RowLines {
			fix(&b.RowLines[j].Line, &b.RowLines[j].End)
		}
		c.clamp(b.Blocks)
		for j := range b.Items {
			c.clamp(b.Items[j].Blocks)
		}
	}
}
