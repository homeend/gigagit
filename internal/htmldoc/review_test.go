package htmldoc

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/markdown"
)

// Review, 2026-12-03: </head> and <body> are optional tags; leaving them out
// must not put the page inside the head, where nothing shows.
func TestOmittedHeadEnd(t *testing.T) {
	t.Parallel()
	want(t, "<!DOCTYPE html><html><head><meta charset=utf-8><title>X</title><body><h1>Hello</h1><p>World", "h1 Hello\np World\n", false)
	want(t, "<html><head><title>T</title>\n<h1>no body</h1>", "h1 no body\n", false)
	want(t, "<html>\n<head>\n<meta charset=\"utf-8\">\n<body>\n<p>body text</p>", "p body text\n", false)
	want(t, "<head><title>T</title>loose text<p>para", "p loose text\np para\n", false)
	want(t, "<head><style>a{}</style><script>x()</script><link rel=x><noscript>n</noscript></head><p>shown", "p shown\n", false)
}

// A self-closing tag is an element with no content (XHTML): it opens
// nothing, and it does not turn the rest of the file into script text.
func TestSelfClosingTags(t *testing.T) {
	t.Parallel()
	want(t, `<head><title>t</title><script src="a.js"/></head><body><h1>Title</h1><p>text</p>`, "h1 Title\np text\n", false)
	want(t, `<span style="display:none"/><p>two</p><p>three</p>`, "p two\np three\n", false)
	want(t, `<p><a name="top"/>Intro <b>bold</b></p>`, "p Intro **bold**\n", false)
	want(t, "<p>a<![CDATA[ x ]]>b</p>", "p a x b\n", false)
	want(t, "<p>one<br/>two<hr/>three", "p one⏎two\nhr\np three\n", false)
}

// A newline written as an entity moves no source line: the lines after the
// block keep their numbers, and no code line names one of them.
func TestPreEntityNewlines(t *testing.T) {
	t.Parallel()
	want(t, "<pre>a&#10;b&#10;c</pre>\n<p>line two</p>\n<p>line three</p>", `
code[1-1]
  [1-1]|a
  [1-1]|b
  [1-1]|c
p[2-2] line two
p[3-3] line three
`, true)
	want(t, "<pre>a\rb\rc</pre>\n<p>two</p>", "code[1-1]\n  [1-1]|a\n  [1-1]|b\n  [1-1]|c\np[2-2] two\n", true)
	// real newlines still count
	want(t, "<pre>a\nb &amp; c\nd</pre>", "code[1-3]\n  [1-1]|a\n  [2-2]|b & c\n  [3-3]|d\n", true)
}

// Past the nesting bound a hidden element still hides its content.
func TestHiddenPastTheNestingBound(t *testing.T) {
	t.Parallel()
	src := strings.Repeat("<div>", maxNest+5) + "<script>var x=1</script><style>p{}</style><p hidden>h</p><select><option>o</select><p>seen"
	want(t, src, "p seen\n", false)
}

// Where a space sits around a tag is markup, not text.
func TestSpaceAroundStyledText(t *testing.T) {
	t.Parallel()
	for _, pair := range [][2]string{
		{"<p>a <b>b</b> c</p>", "<p>a<b> b </b>c</p>"},
		{`<p>see <a href="https://x.example/">here</a> now</p>`, `<p>see<a href="https://x.example/"> here </a>now</p>`},
		{"<p>run <code>x</code> now</p>", "<p>run<code> x </code>now</p>"},
		{"<p>a <b><i>deep</i></b></p>", "<p>a<b><i> deep</i></b></p>"},
	} {
		if x, y := dump(Parse(pair[0]), false), dump(Parse(pair[1]), false); x != y {
			t.Errorf("%q and %q read differently:\n%s%s", pair[0], pair[1], x, y)
		}
	}
	want(t, "<p>a<b> b</b></p>", "p a **b**\n", false)
}

func TestTableReview(t *testing.T) {
	t.Parallel()
	// a row spanning "all" columns does not widen the table past its rows
	want(t, "<table><tr><th>a<th>b<th>c<tr><td colspan=100>note<tr><td>1<td>2<td>3</table>", "table\n  H a | b | c\n  R note |  |\n  R 1 | 2 | 3\n", false)
	want(t, "<table><tr><td colspan=2>wide<td>x<tr><td>1<td>2<td>3</table>", "table\n  R wide |  | x\n  R 1 | 2 | 3\n", false)
	// a caption written after the rows shows after them: lines keep rising
	want(t, "<table>\n<tr><td>a</td></tr>\n<caption>cap</caption>\n</table>", "table[2-2]\n  R[2-2] a\np[3-3] cap\n", true)
	want(t, "<table>\n<caption>cap</caption>\n<tr><td>a</td></tr>\n</table>", "p[2-2] cap\ntable[3-3]\n  R[3-3] a\n", true)
	// cells with no row are one row
	want(t, "<table><td>a<td>b</table>", "table\n  R a | b\n", false)
}

func TestMoreNotShown(t *testing.T) {
	t.Parallel()
	want(t, "<noframes><p>no frames</p></noframes><noembed><b>x</b></noembed><textarea>typed</textarea><button>Go</button>", "p Go\n", false)
	// a task list as markdown renderers write a loose one
	doc := Parse(`<ul><li><p><input type="checkbox" checked> done</p></li></ul>`)
	if doc.Blocks[0].Items[0].Task != markdown.TaskDone {
		t.Errorf("a checkbox inside the item's paragraph is no task: %s", dump(doc, false))
	}
}

// A minified page is one line: each block then names the byte column it
// starts at, in order — the line alone names no place. A file with one
// block per line carries no column at all.
func TestColumnsOnlyWhereALineIsShared(t *testing.T) {
	t.Parallel()
	src := `<html><body><h1>Title</h1><p>First <b>para</b>.</p><ul><li>one</li><li>two</li></ul><hr><table><tr><td>a</td><td>b</td></tr><tr><td>c</td><td>d</td></tr></table><pre>code</pre><p>Last.</p></body></html>`
	type at struct {
		col  int
		want string
	}
	var got []at
	var walk func(bs []markdown.Block)
	walk = func(bs []markdown.Block) {
		for _, b := range bs {
			switch b.Kind {
			case markdown.KindList:
				for _, it := range b.Items {
					walk(it.Blocks)
				}
			case markdown.KindQuote:
				walk(b.Blocks)
			case markdown.KindCode, markdown.KindTable:
				if b.Col != 0 {
					t.Errorf("a %s block carries a column of its own", b.Kind)
				}
				for _, sp := range b.RowLines {
					if sp.Line > 0 {
						got = append(got, at{sp.Col, ""})
					}
				}
			default:
				got = append(got, at{b.Col, ""})
			}
		}
	}
	walk(Parse(src).Blocks)
	wants := []string{"Title", "First", "one", "two", "<hr>", "a</td>", "c</td>", "<pre>", "Last."}
	if len(got) != len(wants) {
		t.Fatalf("leaves %d, want %d: %+v", len(got), len(wants), got)
	}
	last := 0
	for i, g := range got {
		if g.col <= last {
			t.Fatalf("leaf %d: column %d does not follow %d", i, g.col, last)
		}
		last = g.col
		if !strings.HasPrefix(src[g.col-1:], wants[i]) {
			t.Errorf("leaf %d: column %d is at %q, want %q", i, g.col, src[g.col-1:min(len(src), g.col+9)], wants[i])
		}
	}
	// one block per line: the line names the place
	plain := "<h1>Title</h1>\n<p>First.</p>\n<ul>\n<li>one</li>\n<li>two</li>\n</ul>\n<pre>a\nb</pre>\n"
	got = nil
	walk(Parse(plain).Blocks)
	for i, g := range got {
		if g.col != 0 {
			t.Errorf("an ordinary file's leaf %d carries column %d", i, g.col)
		}
	}
	// two blocks on the second line of a file: columns count from that line
	two := "<h1>T</h1>\n  <p>a</p><p>b</p>\n"
	got = nil
	walk(Parse(two).Blocks)
	if len(got) != 3 || got[0].col != 0 || got[1].col != 6 || got[2].col != 14 {
		t.Fatalf("columns on a later line: %+v", got)
	}
}

// A <pre> line after the tag's own line starts its own source line: column
// 1, in order before what follows the block on that line.
func TestPreLineColumnOnALaterLine(t *testing.T) {
	t.Parallel()
	doc := Parse("<p>aaaaaaaaaaaaaaaa</p><pre>l1\nl2</pre><p>z</p><p>w</p>")
	var pre *markdown.Block
	var z markdown.Block
	for i, b := range doc.Blocks {
		if b.Kind == markdown.KindCode {
			pre = &doc.Blocks[i]
		}
		if b.Kind == markdown.KindPara && len(b.Inline) == 1 && b.Inline[0].Text == "z" {
			z = b
		}
	}
	if pre == nil || len(pre.RowLines) != 2 {
		t.Fatalf("no two-line pre: %+v", doc.Blocks)
	}
	if l2 := pre.RowLines[1]; l2.Line != 2 || l2.Col != 1 || z.Line != 2 || z.Col <= l2.Col {
		t.Fatalf("l2 at %d:%d, z at %d:%d", l2.Line, l2.Col, z.Line, z.Col)
	}
}

// leafCols lists every leaf's "line:col" in reading order.
func leafCols(doc markdown.Doc) []string {
	var out []string
	var walk func(bs []markdown.Block)
	walk = func(bs []markdown.Block) {
		for _, b := range bs {
			switch b.Kind {
			case markdown.KindList:
				for _, it := range b.Items {
					walk(it.Blocks)
				}
			case markdown.KindQuote:
				walk(b.Blocks)
			case markdown.KindCode, markdown.KindTable:
				for _, sp := range b.RowLines {
					out = append(out, fmt.Sprintf("%d:%d", sp.Line, sp.Col))
				}
			default:
				out = append(out, fmt.Sprintf("%d:%d", b.Line, b.Col))
			}
		}
	}
	walk(doc.Blocks)
	return out
}

// A block that starts on the line an earlier block ENDS on shares that line
// too: it carries its column, or "line 2" would name two places.
func TestColumnWhereAnEarlierBlockEndsOnTheLine(t *testing.T) {
	t.Parallel()
	got := leafCols(Parse("<p>a\nb</p><p>c</p>"))
	if want := []string{"1:0", "2:9"}; !slices.Equal(got, want) {
		t.Fatalf("leaves at %v, want %v", got, want)
	}
	got = leafCols(Parse("<p>x</p><p>a\nb</p><p>c</p>"))
	if want := []string{"1:4", "1:12", "2:9"}; !slices.Equal(got, want) {
		t.Fatalf("leaves at %v, want %v", got, want)
	}
	// an ordinary page, however its lines break, carries none
	for _, src := range []string{
		"<p>a\nb</p>\n<p>c</p>\n",
		"<p>a\n</p>\n<p>b</p>\n",
		"<ul>\n<li>a\n<li>b\n</ul>\n",
		"<ul>\n  <li>one\n    <ul>\n      <li>in</li>\n    </ul>\n  </li>\n  <li>two</li>\n</ul>\n",
		"<h1>T</h1>\n\n<p>long\ntext\nhere</p>\n<pre>l1\nl2\n</pre>\n<table>\n<tr><td>a</td></tr>\n<tr><td>b\n</td></tr>\n</table>\n<p>end</p>\n",
		"<blockquote>\n<p>q\nq2</p>\n</blockquote>\n<hr>\n<p>z</p>\n",
	} {
		for _, at := range leafCols(Parse(src)) {
			if !strings.HasSuffix(at, ":0") {
				t.Errorf("%q: a leaf at %s carries a column", src, at)
			}
		}
	}
}
