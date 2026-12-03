# Rendered view: the second round of leftovers

Follows `2026-12-03-md-rendered-leftovers-design.md` ("Left for later" and
"Left as is" there). TUI and gg web.

## What the user asked

Seven items, in this order, each its own commit on one branch. No design
questions for parity work — the calls below are mine. Item 7 is the one the
user decides; nothing is built for it.

Decided earlier, not reopened: Mermaid stays text in gg web.

## 1 + 2. A place inside a line: `line:column`, and blocks sharing a line they do not start on

One commit: both rest on the same rule, and fixing either alone leaves the
other wrong.

**The rule.** The place of a rendered block is where it STARTS: (first
line, byte column). The earlier code compared a block's LAST line with its
START column, so in `<p>x…</p><p>a⏎b</p><p>c</p>` a re-layout moved the
cursor from "c" to the two-line paragraph before it.

- `htmldoc.columns`: a leaf carries its column when its first line holds
  another leaf too — one starting there (as before) or one that began
  earlier and ENDS there (new). `<p>a⏎b</p><p>c</p>`: "c" reads `line 2:9`.
  A file with a block per line still carries no column (pinned for lists
  with unclosed items, tables, `pre`, quotes).
- Re-anchor (TUI `mdRowAtCol`, web `rowForLine(…, col)`): the first block
  starting at or past (line, column).
- `:` takes `line` or `line:column` in the rendered view only (TUI:
  `lineJump.cols`, the other five hosts stay digits-only; web:
  `openGotoLine(fn, {cols: true})`, `parsePlace` / `placeAnswer`). It lands
  the block that HOLDS that byte: the last block starting at or before the
  column among those whose lines hold the line (TUI `mdRowHoldingCol`, web
  `rowForLine(…, col, hold)`). A column inside a paragraph lands that
  paragraph, not the next one; a column before the line's first block lands
  that block; past the last one, the last.

My calls:

- The column is accepted in every rendered view, markdown too: where each
  block has its own line it changes nothing (`3:7` is line 3). No refusal —
  the reader need not know whether this file has columns.
- 7 digits for the column, as for the line: a file past 256 KB is refused
  by the view anyway.
- `0:5`, like `0`, is a quiet cancel; `:5` and `1:2:3` are refused by the
  web prompt (the TUI prompt cannot type them).
- Notes stay line-addressed.

## 3. Tests for gg web's one-file view that run behaviour

The one-file view's follow, landing line and note keys were covered by
browser probes only. Now `internal/web/mdfilejs_test.go` lifts the real
functions out of `mddiff.js` by name and runs them under node against a
stand-in page (a host object, a few elements with boxes and `data-*`):

- `lineOnScreen`: the cursor's line while on screen, else the top row;
  nothing painted, no box.
- `followFile`: other lines → rendered again; a host with no text → the
  last text kept, said in the title, no notes; a note change → a repaint
  only; nothing changed → nothing done; a failed re-read recovers; no host
  (blame) → nothing.
- `onFilePaint` (the `gg:filepaint` listener, now a named function): many
  paints → one follow on the next frame; not for a diff's view.
- `fileKey` (the one-file keys, now a named function): `d` / `r` on the
  note of the cursor's lines, on the note hanging under the cursor's row, a
  read-only remark refused, no note → the key is not the view's; `}` / `{`
  walk and stop at the ends.
- `fileNoteClick` (the box buttons, now a named function): delete / the
  reference through the host; a box of a note the host no longer has, or of
  another text, does nothing.

Each was watched failing with its guard removed.

Still needs a browser: real layout (rows that wrap, `scrollIntoView`), the
viewer's and the preview's own paints reaching `gg:filepaint`, the box a
note is drawn as, and the layer's place over the viewer.

## 4. `.mmd` and `.puml`: a file that IS one diagram

## 5. The stacked split: `M` on the cursor's file

## 6. A heading whose level alone changed (TUI)

## 7. `[ui] rendered_diff = true` in a repository's config — proposal only

## Left for later
