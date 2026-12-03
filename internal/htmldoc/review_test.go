package htmldoc

import (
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
