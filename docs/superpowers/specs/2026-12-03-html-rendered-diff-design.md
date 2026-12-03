# HTML files in the rendered diff (TUI and gg web)

Follows the rendered markdown diff (`2026-12-02-md-rendered-diff-design.md`,
`…-nav-design.md`, `…-notes-design.md`, `2026-12-03-web-md-rendered-design.md`,
`2026-12-03-web-md-rendered-notes-design.md`; merged `fdac0618`).

## Intent

The ask (2026-12-02): in a diff, show `.md` **and `.html`** files rendered —
"not interested how formatting was done, but what text is rendered". The
diff of an HTML page is mostly markup: a re-indented block, a renamed class,
a wrapper `<div>`. `M` in the diff of an HTML file shows the TEXT a browser
would show — both versions, the changes marked — and a change that only
touches the markup is no change.

## Goals

1. `M` (and gg web's **rendered** button, palette and ☰ rows) opens the
   rendered view for `.html`, `.htm` and `.xhtml` files, in every diff the
   markdown view opens in: a commit, the working tree, staged, a merge
   preview, a stack's file.
2. It is the SAME view: both layouts (`tab`), marks (`m`), changes only
   (`f`), change steps, search, copy, the line cursor, `:` go to line, the
   diff's review notes shown and written. No key, layout or setting of its
   own; the remembered choices are shared with markdown.
3. What shows is text: headings, paragraphs, lists (numbered, bulleted,
   check boxes), quotes, preformatted text (coloured when it names a
   language), tables, rules; bold / italic / struck / code / links inline.
4. Every rendered row knows its source lines, so the cursor's header, `:`
   and a note's anchor name real lines of the file.
5. Reading an HTML file runs nothing and fetches nothing.

## Non-goals

- The page as a browser paints it (stylesheets, layout, images, fonts) —
  see "Approaches".
- Rendered HTML outside a diff (the file view, blame, the Files tab):
  step 3 of the remaining list, with markdown.
- Diagrams (Mermaid / PlantUML): the next step.

## Anti-goals

- A script of the file under review ever running, or a URL in it ever being
  requested, because gg showed it.
- A line number that names the wrong line: structure may degrade on broken
  markup, line numbers may not.

## Approaches

1. **One converter, HTML → the markdown block tree (chosen).** A pure
   package turns an HTML text into `markdown.Doc` — the tree both rendered
   views already lay out, compare, mark, anchor notes on and search. The
   whole feature is then one parse seam (`mddiff.Parse(kind, text)`): the
   TUI's layer and gg web's units need no HTML code of their own, and every
   later improvement to the view serves both kinds.
2. **gg web: each version in a sandboxed, script-less `<iframe>`** (the
   starting point my hand-off prompt named). It shows the page's look, but
   it cannot do what the view is for: two iframes have no aligned rows, no
   marked words, no source lines for the cursor, `:` or notes, and no
   search or one-column layout. It also needs a security surface the page
   does not have today — a sandbox, a CSP inside `srcdoc`, and a rule for
   remote stylesheets and images (an untrusted repository's page would
   otherwise fetch them the moment it is opened). And the TUI could not
   follow it at all. **Rejected for this step**; a "page preview" beside
   the text view stays possible later and is listed under "Left for later".
3. **Strip the tags and diff the plain text.** Loses headings, lists,
   tables and code — the structure a reader needs — and the reuse of the
   view. Rejected.

## Design

### `internal/htmldoc` (new; pure: `golang.org/x/net/html` tokenizer, markdown)

`Parse(src) markdown.Doc`, total and bounded.

- **Tokens → a light tree → blocks.** Only the *tokenizer* of x/net/html is
  used: its tree builder keeps no source positions. The tokens are folded
  into a small tree with the handful of implied-end rules that matter for
  text (`<p>` closed by a block, `<li>` by `<li>`, `<dt>`/`<dd>`, table
  rows and cells, a heading by a heading), then walked.
- **Lines.** A token's line is the count of newlines in the raw bytes of
  the tokens before it; the tokens cover every byte (a test and the fuzz
  target hold this). A paragraph's range is the lines of its text, not of
  its tags. A preformatted block's lines and a table's rows each carry
  their OWN span (`markdown.Block.RowLines`) — in HTML nothing says they
  follow the block's first line one by one, as a fenced block's do. A last
  pass clamps every number into the text.
- **Not shown:** `head` (the title too), `script`, `style`, `template`,
  `noscript`, `svg`, `math`, media and embeds, `select`, `input`, a closed
  `dialog`, anything with `hidden` or an inline `display:none`. Comments.
- **Text rules:** ASCII white space collapses (a no-break space is text);
  `<br>` is a break; the newline right after `<pre>` is dropped; entities
  are decoded.
- **Structure:** `h1`–`h6`, `p` and every generic container (their loose
  inline content is a paragraph), `ul` / `ol` (`start`) with `li` — an item
  opening with a checkbox is a task —, `blockquote`, `pre` (language from
  `class="language-x"` on it or its `<code>`), `table` (a first row of
  `th`, or a `thead` row, is the head; `colspan` pads; a `caption` is a
  paragraph before it; a nested table is its cell's text), `hr`, `dl`
  (`dt` bold, `dd` a paragraph). An inline element that holds a block is
  walked as a container.
- **Links and images:** `a` is a link; its destination is kept only when it
  is http(s) — the block tree's rule — so a local link is link-styled text
  with no URL. An image is its `alt` (`[image: alt]`); nothing is fetched
  in either frontend (the web painter never writes `<img>`).
- **Bounds:** element nesting 200 (deeper content joins its parent), quote
  / list nesting and inline nesting `markdown.MaxDepth`, a table wider than
  `markdown.MaxTableCols` becomes one paragraph per row. The callers keep
  the markdown size bound (256 KB a side): larger is refused, not drawn.

### The seam: `internal/mddiff`

`Kind` (`md` / `html`), `KindOf(path)` — the ONE rule for which files get
the view —, `Parse(kind, text)`, `UnitsOf`, `CompareAs`. The flattener and
the TUI's `mdBlock` read `RowLines` when a block carries them and accept a
table with no head.

### TUI

`mdDiffLayer.kind`; `openMdDiff` asks `mddiff.KindOf`. The `.` menu row
reads **Rendered HTML** for an HTML file. Refusals: "markdown and HTML
files only"; new "this file shows no text" when neither version renders
anything (a page built by its scripts) — instead of a blank view. The help
section is **Rendered diff (M)**.

### gg web

`POST /api/mddiff` gains `kind` (allow-listed; missing = markdown).
`mdunits.js` `renderedKind(path)` decides the button and the kind sent; a
test holds it to `mddiff.KindOf`. The action is named **rendered view** on
the palette, the ☰ menu and the help (it was "rendered markdown").

### Dependency

`golang.org/x/net v0.43.0` (BSD-3-Clause) — the newest release that moves
no other module in `go.mod`. gg calls only `html.Tokenizer`, never the
package's tree builder (`html.Parse`).

## Calls I made

- **No iframe** (above) — against the starting point in my own hand-off
  prompt. Say if the page's look is wanted too.
- `.xhtml` joins `.html` / `.htm`. Templates (`.tmpl`, `.vue`, `.erb`, …)
  do not: they are not HTML until rendered.
- The `<title>` is not shown: it is not in the page.
- `noscript` is not shown (a browser with scripts on does not show it).
- Form controls show nothing; a button's and a label's text does.
- A local link keeps its link look but shows no destination; an http(s)
  link shows `text (url)` in the TUI, as in markdown. So a changed `href`
  alone is a change in the TUI only when it is http(s).
- A CSS class cannot be followed, so text hidden by a stylesheet shows.
- A page with no text is refused with a notice — for markdown as well (a
  file of comments), where it used to open blank.
- The TUI compares rows at the column width (as for markdown), so a table
  whose column grew shows all its rows changed there; gg web compares row
  by row.
- gg web's action is renamed "rendered view" on every surface.

## Tests

- `htmldoc`: structure with lines; markup-only rewrites read the same;
  white space; `pre`; what is not shown; implied ends; tables; links /
  images (`javascript:` and `data:` never a URL); tasks; bounds; the line
  invariant on broken inputs, on gg web's own `index.html`, and as a fuzz
  target (1.5 M runs clean).
- `mddiff`: `KindOf`; an HTML markup-only change is no row change (and IS
  one when the same bytes are read as markdown); units name their lines; a
  head-less table has no head unit.
- `tui`: opens for HTML; markup-only = no change; rows name source lines;
  head-less table; no-text refusal; the menu label; link suffixes.
- `web`: the route reads `kind`, refuses an unknown one, sends no markup;
  node: `renderedKind` = `mddiff.KindOf`, HTML units painted by the
  markdown painter hold no `<img>`, `<script>` or local `href`.
- Real runs: the TUI under tmux (two columns, one column, refusal), gg web
  in Chromium and Firefox (commit, working tree, `:`, a note, refusal; no
  request left the page).

## Review (2026-12-03, after the merge — fixed on `fix/html-rendered-review`)

- An omitted `</head>` (valid HTML) put the whole page inside the head:
  nothing showed. A start tag that is not head content, or text, now ends it.
- A self-closing tag (`<script src="a.js"/>`, `<a name="x"/>` — XHTML)
  opened an element and could swallow the rest of the file: it is now an
  element with no content, and a CDATA section is text.
- A newline written as an entity inside `<pre>` moved the line count, so a
  code line could name a line after the block: such a text's lines now all
  name the text's own line.
- Past the nesting bound a hidden element's content showed; a leading space
  inside a styled element stayed inside it (a markup-only change read as a
  change); `colspan=100` on one row turned the table into paragraphs; a
  caption written after the rows showed before them; `<noframes>`,
  `<noembed>` and `<textarea>` showed; cells with no row were paragraphs; a
  checkbox inside an item's paragraph was no task.

## Left for later
- A minified one-line file: every block is line 1, so the header reads
  "line 1" everywhere, `:` and a reload's cursor re-anchor land the first
  block, and a note shows under the last one. The view is still readable;
  remembering the block beside the line would fix the re-anchors.
- The TUI parses each side twice on open (the no-text check, then the
  layout); deeply nested inline styles parse slowly (about a second for an
  adversarial 256 KB file).

- A page preview (the look, not the text) — approach 2, with its sandbox.
- `rowspan`, column alignment (`align`), `<details>` folding, `<sup>` /
  `<sub>`, definition-list indentation.
- No e2e golden scenario for the HTML view (the markdown one covers the
  layer; the converter is pinned by unit tests).
