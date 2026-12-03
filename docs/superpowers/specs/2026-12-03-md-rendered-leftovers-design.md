# Rendered markdown / HTML: the leftovers

Date: 2026-12-03 · Branch: `feat/md-rendered-leftovers` · Follows
`2026-12-03-md-rendered-files-design.md` (its "Left for later" list).

## What the user asked

Finish what the earlier steps left: notes in the one-file rendered view, the
view following a file that changes, gg web landing on the line the reader
scrolled to, the "diagram cut" note for nested diagrams, a usable position in
a minified HTML file, one parse instead of two in the TUI, an e2e golden
scenario, and — research only, the user decides — a real Mermaid picture in
gg web. Plus two minors of the first review if cheap.

## 1 + 2. The one-file view reads its host (notes, and a file that changes)

Designed together: a note names lines of the document AS IT IS NOW, so notes
over a snapshot text would sit on the wrong blocks.

**TUI.** The one-file layer keeps the document it was opened over
(`mdDiffLayer.doc`, an `*openFile`; nil for blame). Each layout it reads that
document again:

- the text, when the document's lines are another slice than the one read
  (the cheap identity check the diff's `refresh` uses) and the text differs:
  the rows are laid out anew and the cursor stays on its source line (the
  re-anchor a reloaded diff already uses). The document under the layer is
  re-read by the open-files watcher exactly as when it is on top.
- the notes: `doc.shownNotes()` — the agent's notes and a review's remarks —
  each drawn as the viewer's own box under the last row of the block that
  holds the line the note ENDS on (the viewer hangs a box under that line).

Keys, the viewer's own: `}` / `{` next / previous note, `d` delete (the
viewer's confirm), `r` copy the reference, `enter` the whole note. `d` / `r`
/ `enter` act on a note whose lines the cursor's block holds; on any other
row they do nothing. A review's remark refuses `d` / `r` with the viewer's
words.

**gg web.** `openRenderedFile` takes a host: `{live(), boxHTML(n), del(n),
ref(n)}`. `live()` is the host's lines and notes now, or null when it shows
another file. The viewer and the F preview fire `gg:filepaint` after they
paint; the view then reads `live()`: other lines → rendered again, the cursor
kept on its line (the diff view's `reload`); other notes → repainted. Boxes
are the viewer's (`noteBoxHTML`), with its `delete` / `copy reference`
buttons; keys `}` `{` `d` `r` as in the viewer.

My calls:

1. **`}` / `{` stay in the file.** In the viewer they walk on to the next
   open file with notes; under the rendered layer that would swap the file
   below it. Here they say "no more notes". Cost: one `esc` more to walk on.
2. **Notes only while the layer shows the document's text.** A document that
   is being re-read, was deleted or became too large keeps the last text on
   screen with the header note "(the file changed — showing the last text
   read)" and draws no notes until its lines are back.
3. **Blame stays a snapshot with no notes** — blame has no open document and
   does not re-read itself. The F preview in gg web has no notes either (the
   preview draws none).
4. **A selection waits.** While text is selected (TUI `v`) a changed file is
   not laid out again — the diff view's rule; it is read on the next key
   after the selection ends.
5. **The box is the viewer's box, uncapped.** The viewer caps a tall note at
   half its window and opens the rest with `enter`; the rendered view shows
   the whole note (there is no code under it to keep on screen) and `enter`
   still opens it alone.
6. **A note on a line that renders nothing** (a blank, a fence line) sits
   under the nearest block before it, as in the diff's rendered view.

## 3. gg web lands where the reader is

The viewer and the F preview hand the cursor's line when it is on screen,
else the first line on screen (the TUI's rule). Blame hands its first visible
line. My call: "on screen" is measured from the painted rows
(`getBoundingClientRect`), not from scroll arithmetic — the rows are painted
in chunks and wrap.

## 4. "Diagram cut" for a nested diagram

The TUI judged the cut by the drawing's width against the whole column, so a
diagram inside a list or a quote was cut with no word about it. Now the
layout marks a row it really cut (`mdRow.cut`, set by `mdClip`) and the
header note reads the drawing's rows. Found on the way: a nested drawing's
rows lost their `art` name in `mdPrefix` / `mdClip`, so a changed nested
diagram was compared row by row instead of whole — fixed. gg web scrolls a
wide drawing inside its own box: nothing is cut there.

## 5. A position inside one long line (minified HTML)

A minified page is one line: every row said "line 1", and a re-layout (a
resize, a re-read) put the cursor back on the first row.

- `htmldoc` names the COLUMN a block starts at (`markdown.Block.Col`,
  `LineSpan.Col`; 1-based, counted in bytes of the line — what an editor's
  "go to column" and `cut -b` take) — only for a block that shares its
  start line with another one. An ordinary file is unchanged, on the wire
  and on screen.
- The header then says `line 1:2345`; the re-anchor after a re-layout (TUI)
  and a re-read (gg web) orders rows by (line, column).

My calls: notes stay line-addressed (a note on line 1 of a minified file
hangs under the last block of that line, as before); `:` still takes a line
only. Markdown never sets a column: two blocks cannot share a line there.

## 6. The TUI parses each text once

`mdDiffLayer.docs` holds the two parsed documents for the texts on hand
(`parsed()`; dropped when a text changes). `openMdDiff` / `openRenderedText`
parse once and hand the result to the layer; a `tab`, `f`, resize or note
change lays the same documents out again. `diagram.Replace` copies what it
changes, so the kept documents are never altered. The diagram count is read
from them too.

## 7. e2e golden scenarios

`tui_md_rendered_file.toml`: a noted file on a markdown file → `M` → the rendered
screen → `esc`. `tui_md_rendered_setting.toml`: `[ui] rendered_diff = true`, a
markdown diff opens rendered, `M` shows the source. No diagram in the
fixtures (the question would be the screen, and test binaries draw
in-process).

## 8. A real Mermaid picture in gg web — research only

See "Mermaid in gg web: the cost" below; nothing is built.

## Mermaid in gg web: the cost

Researched 2026-12-03 (mermaid 12.4.1; sizes measured from the npm tarballs,
behaviour measured in headless Chromium). Nothing is built.

| Option | Added to the binary | Diagrams | Licence | Verdict |
|--------|--------------------|----------|---------|---------|
| `mermaid.min.js` (one file) | 5.76 MB (1.66 MB gzip) | all | bundles ELK, **EPL-2.0**, as the default layout | breaks the permissive-only rule |
| `@mermaid-js/tiny` (one file) | 3.07 MB (0.83 MB gzip) | all but mindmap, architecture; no maths | MIT + permissive deps (DOMPurify taken as Apache-2.0) | the only one that fits |
| pure-Go renderers | 0 in the page | 20 types / a 12.2.0 port | MIT | young (13 and 6 stars), one needs Go 1.27 |
| keep the text drawing | 0 | flowchart, sequence, ER | — | today |

The binary is 58.3 MB today; Go embeds the file uncompressed.

What a safe build needs, beyond dropping the file in:

- The picture as `<img src="data:image/svg+xml,…">`, never live SVG in the
  page. That works only with `htmlLabels: false` (with HTML labels the SVG
  is not well-formed and the image does not load).
- A diagram can override the page's config from its own source
  (`%%{init}%%`, front matter): `htmlLabels`, `flowchart`, `layout`,
  `fontFamily`, `themeCSS`, `themeVariables` must be locked (`secure`).
- A hostile diagram makes the browser FETCH (`url(...)` in `themeCSS` /
  `fontFamily`) even in strict mode. Only a Content-Security-Policy stops
  it — gg web sends none today, so this is a page-wide change.
- Mermaid draws in an element it attaches to the page for a moment; the
  script must be loaded on demand as a classic script (a dynamic `import()`
  of the one-file build fails). Load + first flowchart: about 150 ms.
- 17 releases in the last 12 months, 12 security advisories in three years
  (none open in 12.4.1); an update replaces the whole 3 MB file.

My recommendation: do not vendor now. The cost is 3 MB, a CSP for the whole
page and a dependency to keep patched, for a picture of the same diagrams
the text drawing already shows (plus class, state, gantt and the rest). If
real pictures matter, the tiny build behind `<img>` + CSP is the way.

## Minors of the first review

- **The focused change no longer drifts across `tab` / resize**: after a
  re-layout the focus is the change the cursor stands in (`n` / `p` put the
  cursor on the change they land); on an unchanged row, as before.
- **A heading-level-only change** stays "no change" in the TUI: it draws
  every level alike, so there is nothing on screen to mark. (gg web sizes
  headings by level and already shows it as a change.)

## Review (read-only, 2026-12-03)

No crash found. Fixed:

- **`n` stopped working after a re-layout** when the cursor stood deep in a
  long change: the kept focus was a change starting above the top row,
  which `n` reads as "past the last change". The focus is kept only while
  that change starts on screen.
- **A note on a line that renders nothing was drawn but out of reach**: `d`
  / `r` / `enter` looked for a note by the cursor's lines only. They now
  also take the note whose box hangs under the cursor's block (TUI and
  gg web).
- **gg web: a re-read that failed left the old text with the new text's
  notes** and was never tried again. The view now says the text is the last
  one read, draws no notes, and the host's next paint retries; while a
  re-read is under way no notes are drawn either.
- A file that grew too large was joined into one string on every frame
  (TUI); it is judged once per load.
- A `<pre>` line after the tag's own line carried the tag's column; it is
  column 1 of its line.

Left as is:

- Columns are only for blocks that START on a shared line. Two blocks
  sharing a line where the first began on an earlier one (`<p>a⏎b</p><p>c</p>`)
  still read "line 2" both.
- The TUI holds the document by pointer. No path replaces a preview's
  document while the layer is on top; if one ever did, the view would stop
  following without saying so.
- gg web's follow, landing line and note keys are covered by the browser
  probes (Chromium, Firefox), not by tests — the Go tests pin the wiring and
  run the pure half (`rowForLine`, `unitCol`) under node.

## Left for later

- `:` taking `line:column`; notes addressed inside a long line.
- The stacked split, `.mmd` / `.puml` files, a page-look HTML preview.
- `[ui] rendered_diff = true` in a repository's config cannot be switched
  off from Settings (the rule for default-off bools).
