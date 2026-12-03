package htmldoc

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/markdown"
)

// dump writes a doc as one line per leaf, with its source lines when lines
// is set — a form a test can read.
func dump(doc markdown.Doc, lines bool) string {
	var b strings.Builder
	dumpBlocks(&b, doc.Blocks, "", lines)
	rows := strings.Split(b.String(), "\n")
	for i := range rows { // no row ends in a space: an expectation is typed by hand
		rows[i] = strings.TrimRight(rows[i], " ")
	}
	return strings.Join(rows, "\n")
}

func at(b markdown.Block, lines bool) string {
	if !lines {
		return ""
	}
	return fmt.Sprintf("[%d-%d]", b.Line, b.End)
}

func spanAt(sp markdown.LineSpan, lines bool) string {
	if !lines {
		return ""
	}
	return fmt.Sprintf("[%d-%d]", sp.Line, sp.End)
}

func dumpBlocks(w *strings.Builder, blocks []markdown.Block, ind string, lines bool) {
	for _, b := range blocks {
		switch b.Kind {
		case markdown.KindHeading:
			fmt.Fprintf(w, "%sh%d%s %s\n", ind, b.Level, at(b, lines), inl(b.Inline))
		case markdown.KindPara:
			fmt.Fprintf(w, "%sp%s %s\n", ind, at(b, lines), inl(b.Inline))
		case markdown.KindRule:
			fmt.Fprintf(w, "%shr%s\n", ind, at(b, lines))
		case markdown.KindQuote:
			fmt.Fprintf(w, "%squote%s\n", ind, at(b, lines))
			dumpBlocks(w, b.Blocks, ind+"  ", lines)
		case markdown.KindList:
			kind := "ul"
			if b.Ordered {
				kind = fmt.Sprintf("ol %d", b.Start)
			}
			fmt.Fprintf(w, "%s%s%s\n", ind, kind, at(b, lines))
			for _, it := range b.Items {
				fmt.Fprintf(w, "%s- %s\n", ind, it.Task)
				dumpBlocks(w, it.Blocks, ind+"  ", lines)
			}
		case markdown.KindCode:
			fmt.Fprintf(w, "%scode%s %s\n", ind, at(b, lines), b.Lang)
			for i, l := range b.Lines {
				fmt.Fprintf(w, "%s  %s|%s\n", ind, spanAt(b.RowLines[i], lines), l.Text)
			}
		case markdown.KindTable:
			fmt.Fprintf(w, "%stable%s\n", ind, at(b, lines))
			if len(b.Head) > 0 {
				fmt.Fprintf(w, "%s  H%s %s\n", ind, spanAt(b.RowLines[0], lines), cells(b.Head))
			}
			for i, r := range b.Rows {
				fmt.Fprintf(w, "%s  R%s %s\n", ind, spanAt(b.RowLines[i+1], lines), cells(r))
			}
		}
	}
}

func cells(row [][]markdown.Inline) string {
	var out []string
	for _, c := range row {
		out = append(out, inl(c))
	}
	return strings.Join(out, " | ")
}

func inl(in []markdown.Inline) string {
	var b strings.Builder
	for _, n := range in {
		switch n.Kind {
		case markdown.InText:
			b.WriteString(n.Text)
		case markdown.InStrong:
			b.WriteString("**" + inl(n.In) + "**")
		case markdown.InEm:
			b.WriteString("_" + inl(n.In) + "_")
		case markdown.InDel:
			b.WriteString("~" + inl(n.In) + "~")
		case markdown.InCode:
			b.WriteString("`" + n.Text + "`")
		case markdown.InLink:
			b.WriteString("[" + inl(n.In) + "](" + n.URL + ")")
		case markdown.InImage:
			b.WriteString("![" + n.Text + "](" + n.URL + ")")
		case markdown.InBreak:
			b.WriteString("⏎")
		}
	}
	return b.String()
}

func want(t *testing.T, src, exp string, lines bool) {
	t.Helper()
	got := dump(Parse(src), lines)
	exp = strings.TrimLeft(exp, "\n")
	if got != exp {
		t.Errorf("Parse(%q)\n got:\n%s\nwant:\n%s", src, got, exp)
	}
}

func TestStructure(t *testing.T) {
	t.Parallel()
	src := `<!doctype html>
<html>
<head><title>Not shown</title><style>p { color: red }</style></head>
<body>
<h1>Guide</h1>
<p>First <b>bold</b> and <em>soft</em>,
   wrapped   over lines.</p>
<ul>
  <li>one</li>
  <li>two <code>x := 1</code></li>
</ul>
<ol start="3"><li>three<li>four</ol>
<blockquote><p>quoted</p></blockquote>
<hr>
<script>alert("no")</script>
</body>
</html>`
	want(t, src, `
h1[5-5] Guide
p[6-7] First **bold** and _soft_, wrapped over lines.
ul[9-10]
-
  p[9-9] one
-
  p[10-10] two `+"`x := 1`"+`
ol 3[12-12]
-
  p[12-12] three
-
  p[12-12] four
quote[13-13]
  p[13-13] quoted
hr[14-14]
`, true)
}

// The reason for the view: how the markup is written is not a change.
func TestMarkupOnlyChangesReadTheSame(t *testing.T) {
	t.Parallel()
	a := `<div class="a"><h2 id="x">Title</h2><p>Some text <a href="https://a.example/">here</a> and more.</p><ul><li>one</li><li>two</li></ul></div>`
	b := `<section   class="other" data-x="1">
  <h2 id="renamed"
      class="big">
    Title
  </h2>
  <p style="color: red">
    Some   text
    <a href="https://a.example/" target="_blank">here</a>
    and more.
  </p>
  <ul>
    <li>one
    <li>two
  </ul>
</section>
`
	if x, y := dump(Parse(a), false), dump(Parse(b), false); x != y {
		t.Errorf("the same text read differently:\n%s\n----\n%s", x, y)
	}
}

func TestWhiteSpace(t *testing.T) {
	t.Parallel()
	want(t, "<p>  a   <b> b </b>  c  </p>", "p a **b** c\n", false)
	want(t, "<p>a<b>b</b>c</p>", "p a**b**c\n", false)
	want(t, "<p>a&nbsp;&nbsp;b</p>", "p a  b\n", false)
	want(t, "<p>x<br>  y<br><br></p>", "p x⏎y\n", false)
	want(t, "<p><br>lead</p>", "p lead\n", false)
	want(t, "loose <i>text</i>\n<div>in a div</div> tail", "p loose _text_\np in a div\np tail\n", false)
	want(t, "<p>a &amp; b &lt;c&gt;</p>", "p a & b <c>\n", false)
	want(t, "<p>say <q>hi there</q> now</p>", "p say “hi there” now\n", false)
}

func TestPreformatted(t *testing.T) {
	t.Parallel()
	want(t, "<pre>\nfirst\n  second\n\nfourth\n</pre>", `
code[2-5]
  [2-2]|first
  [3-3]|  second
  [4-4]|
  [5-5]|fourth
`, true)
	want(t, "<p>x</p>\n<pre><code class=\"hl language-go\">a := 1\nb := 2</code></pre>", `
p[1-1] x
code[2-3] go
  [2-2]|a := 1
  [3-3]|b := 2
`, true)
	want(t, "<pre>a<br>b &lt;i&gt; <b>c</b></pre>", "code\n  |a\n  |b <i> c\n", false)
	want(t, "<pre>   \n</pre><p>after</p>", "p after\n", false)
}

func TestNotShown(t *testing.T) {
	t.Parallel()
	src := `<html><head><title>T</title><meta charset="utf-8"><link rel="x" href="y"></head><body>
<p hidden>hidden</p><div style="display : none">gone</div><template><p>tpl</p></template>
<noscript>no js</noscript><style>.a{}</style><script>var a = "<p>js</p>";</script>
<svg><text>vector</text></svg><select><option>opt</option></select><input value="typed">
<!-- a comment --><dialog>closed</dialog><dialog open>open</dialog>
<p>shown</p></body></html>`
	want(t, src, "p open\np shown\n", false)
	if got := Parse(`<div id="root"></div><script src="app.js"></script>`); len(got.Blocks) != 0 {
		t.Errorf("an empty shell has text: %s", dump(got, false))
	}
}

func TestImpliedEnds(t *testing.T) {
	t.Parallel()
	want(t, "<p>a<p>b<div>c</div>d", "p a\np b\np c\np d\n", false)
	want(t, "<ul><li>a<li>b<ul><li>c</ul><li>d</ul>", `
ul
-
  p a
-
  p b
  ul
  -
    p c
-
  p d
`, false)
	want(t, "<dl><dt>term<dd>meaning<dt>other</dl>", "p **term**\np meaning\np **other**\n", false)
	want(t, "<h2>one<h3>two</h3>after", "h2 one\nh3 two\np after\n", false)
	want(t, "</div></p>stray ends</span>", "p stray ends\n", false)
	want(t, "<span>inline <div>with a block</div> inside</span>", "p inline\np with a block\np inside\n", false)
}

func TestTables(t *testing.T) {
	t.Parallel()
	want(t, `<table>
<caption>Sizes</caption>
<tr><th>name<th>size
<tr><td>a</td><td>1</td></tr>
<tr>
  <td>b <b>bold</b></td>
  <td><p>2</p><p>two</p></td>
</tr>
</table>`, `
p[2-2] Sizes
table[3-7]
  H[3-3] name | size
  R[4-4] a | 1
  R[6-7] b **bold** | 2 two
`, true)
	// no header row: every row is a body row
	want(t, "<table><tbody><tr><td>a<td>b<tr><td>c</table>", "table\n  R a | b\n  R c |\n", false)
	// a thead's row is the head whatever its cells; a span pads
	want(t, "<table><thead><tr><td colspan=2>wide</td><td>x</td></tr></thead><tr><td>1<td>2<td>3</table>", "table\n  H wide |  | x\n  R 1 | 2 | 3\n", false)
	// a table in a cell is the cell's text
	want(t, "<table><tr><td>out <table><tr><td>in</td></tr></table> after</td></tr></table>", "table\n  R out in after\n", false)
	wide := "<table><tr>" + strings.Repeat("<td>c</td>", markdown.MaxTableCols+1) + "</tr></table>"
	if got := Parse(wide); len(got.Blocks) != 1 || got.Blocks[0].Kind != markdown.KindPara {
		t.Errorf("a table past the column bound is not a paragraph: %s", dump(got, false))
	}
}

func TestLinksAndImages(t *testing.T) {
	t.Parallel()
	want(t, `<p><a href="https://x.example/a?b=1">site</a> <a href="/docs">local</a> <a href="javascript:alert(1)">bad</a> <a href=" JaVa&#9;script:x">worse</a> <a name="n"></a></p>`,
		"p [site](https://x.example/a?b=1) [local]() [bad]() [worse]()\n", false)
	want(t, `<p>see <img src="https://x.example/i.png" alt="a  chart"> and <img src="i.png"> <img src="data:image/png;base64,AAAA" alt="inline"></p>`,
		"p see ![a chart](https://x.example/i.png) and ![]() ![inline]()\n", false)
}

func TestTasks(t *testing.T) {
	t.Parallel()
	want(t, `<ul><li><input type="checkbox" checked> done<li><label><input type=checkbox> open</label><li>plain</ul>`,
		"ul\n- done\n  p done\n- open\n  p open\n-\n  p plain\n", false)
}

func depth(blocks []markdown.Block) int {
	d := 0
	for _, b := range blocks {
		switch b.Kind {
		case markdown.KindQuote:
			d = max(d, 1+depth(b.Blocks))
		case markdown.KindList:
			for _, it := range b.Items {
				d = max(d, 1+depth(it.Blocks))
			}
		}
	}
	return d
}

func inlineDepth(in []markdown.Inline) int {
	d := 0
	for _, n := range in {
		if len(n.In) > 0 {
			d = max(d, 1+inlineDepth(n.In))
		}
	}
	return d
}

func TestBounds(t *testing.T) {
	t.Parallel()
	deep := strings.Repeat("<ul><li>x", 40) + strings.Repeat("<blockquote>", 40) + "end"
	doc := Parse(deep)
	if d := depth(doc.Blocks); d > markdown.MaxDepth {
		t.Errorf("container depth %d past the bound %d", d, markdown.MaxDepth)
	}
	if !strings.Contains(dump(doc, false), "end") {
		t.Error("text past the nesting bound was lost")
	}
	styled := Parse("<p>" + strings.Repeat("<b><i>", 30) + "deep" + "</p>")
	if d := inlineDepth(styled.Blocks[0].Inline); d > markdown.MaxDepth {
		t.Errorf("inline depth %d past the bound %d", d, markdown.MaxDepth)
	}
	want(t, strings.Repeat("<div>", 5000)+"bottom", "p bottom\n", false)
}

// check is the invariant every input keeps, however broken: the tokens cover
// every byte (so a token's line is exact), and no block names a line outside
// the text or a range that runs backwards.
func check(t *testing.T, src string) {
	t.Helper()
	if _, seen := build(src); seen != len(src) {
		t.Fatalf("tokens cover %d of %d bytes", seen, len(src))
	}
	total := strings.Count(src, "\n") + 1
	doc := Parse(src)
	var walk func(blocks []markdown.Block)
	ok := func(what string, line, end int) {
		if line == 0 && end == 0 {
			return
		}
		if line < 1 || end < line || end > total {
			t.Fatalf("%s names lines %d-%d of a %d line text", what, line, end, total)
		}
	}
	walk = func(blocks []markdown.Block) {
		for _, b := range blocks {
			ok(b.Kind, b.Line, b.End)
			for _, sp := range b.RowLines {
				ok(b.Kind+" row", sp.Line, sp.End)
			}
			switch b.Kind {
			case markdown.KindCode:
				if len(b.RowLines) != len(b.Lines) {
					t.Fatalf("code: %d lines, %d spans", len(b.Lines), len(b.RowLines))
				}
			case markdown.KindTable:
				if len(b.RowLines) != len(b.Rows)+1 {
					t.Fatalf("table: %d rows, %d spans", len(b.Rows), len(b.RowLines))
				}
				if len(b.Head) > markdown.MaxTableCols {
					t.Fatalf("table: %d columns", len(b.Head))
				}
			}
			walk(b.Blocks)
			for _, it := range b.Items {
				walk(it.Blocks)
			}
		}
	}
	walk(doc.Blocks)
	if d := depth(doc.Blocks); d > markdown.MaxDepth {
		t.Fatalf("container depth %d", d)
	}
}

func TestLinesStayInTheText(t *testing.T) {
	t.Parallel()
	for _, src := range []string{
		"", "plain", "<", "<p", "<!--", "<pre>a&#10;b&#10;c</pre>", "<pre>\n\n\n", "<table><tr><td>\n\n<p>x",
		"<script>\n\n</script><p>a\n\nb", "<textarea>\n<p>raw</p>\n</textarea>x", "<title>\n\n</title>\n<p>t", "a\r\nb\rc",
		"<![CDATA[x]]>\n<p>y", "<p>a<?php echo 1 ?>\nb", "\x00<p>\x00\n</p>", "<svg><p>\nq</p></svg>\nz",
	} {
		check(t, src)
	}
}

// gg web's own page is a real file with scripts, a head and a deep body.
func TestRealPage(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("../web/static/index.html")
	if err != nil {
		t.Skip(err)
	}
	check(t, string(src))
	if len(Parse(string(src)).Blocks) == 0 {
		t.Error("the page reads as empty")
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{
		"<p>a<b>b</p>", "<ul><li>a<li>b</ul>", "<table><tr><td colspan=99999999>x", "<pre>\na\n</pre>", "<a href=x><div>y</div></a>",
		"<h1><h2><h3>", "</p></li></table>", "<ol start=-5><li>", "<td>loose", "<pre><br><br>", "&#10;&nbsp;&zzz;",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 1<<16 {
			return
		}
		check(t, src)
	})
}
