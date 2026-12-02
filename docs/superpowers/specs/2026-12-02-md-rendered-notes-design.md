# Rendered markdown diff: line cursor, go to line, review notes (TUI, step 3)

Follows `2026-12-02-md-rendered-nav-design.md` (merged `0d22d359`).

## Intent

A spec is reviewed in the rendered view (`M` in a diff), but a remark can
only be written in the source diff: the reader leaves, finds the same place
among the markup, writes the note, comes back. The rendered view should show
the diff's notes where they belong and take new ones, and `:` should land a
source line (what a compiler, a link or a colleague names).

## Goals

1. **Source lines** — every rendered row knows the source lines it came from.
2. **Line cursor** — one row (and, in two columns, one column) is the
   cursor; the header names its source line(s).
3. **Go to line** — `:` + number + `enter`, the same prompt as every view.
4. **Notes shown** — the diff's notes are drawn as the same boxes, under the
   rendered block that holds the line they hang off.
5. **Notes written** — `c` add, `E` edit, `R` reply, `x` resolve / reopen,
   `o` fold / unfold a thread, `}` / `{` next / previous note. The same
   forms, choosers and refusals as the diff.

## Non-goals

- Notes marked over several rows (the diff's line marks), the `.` menu's
  note rows (list, delete, remove all, links), `O` and `a`: they stay in
  the diff, one `esc` away. The diff's `a` (agent notes hidden) and fold
  states are honoured here.
- Searching inside note boxes.
- gg web, HTML files, diagrams, markdown outside a diff: later steps.

## Approaches

1. **Keep the layer; reach the diff under it (chosen).** The note forms are
   parameterised (`notePopup`, `openNotePopupFor(mode, noteTarget)`), a
   write's reload already lands on the diff below (`m.diffLayer()` searches
   the stack), and the box painter (`noteBoxLines` / `noteBoxCell`) is
   host-agnostic — the overview's split diff is the precedent for boxes on
   rows that are not diff rows. The layer reads the diff's notes and stamps
   each time it lays out; it stores none.
2. **Fold the rendered rows into `diffView` as a mode.** Every diff feature
   (marks, hunks, stage, links, steer) would have to learn a row that is not
   a source line. Rejected: far more surface for the same result.

## Design

### Source lines
- `markdown.Options.Lines` makes the parser stamp each block with
  `Line` / `End` (1-based, inclusive, of the text given). Off by default and
  `omitempty`: the forge wire shape and its goldens do not change.
- `mdRow.src` / `srcEnd`: a code line and a table row are exactly one source
  line; a paragraph's, heading's or list item's rows carry the block's whole
  range (the inline pass joins its lines — no finer link exists). A blank
  separator row has none.
- The view reads its two texts from the diff below EVERY time that diff's
  rows change (a refresh under the view), so a line number is never one of
  an older text. A bare `\r` inside a line is shown as a space: the parser
  would read it as a line end and shift every later number.

### Cursor
- `up`/`down`/`pgup`/`pgdown`/`home`/`end` move the cursor; the view
  scrolls to keep it on screen. The mouse wheel scrolls the view and the
  cursor follows it onto the screen. `n` / `p`, a search hit and `:` put the
  cursor where they land.
- Two columns: `alt+left` / `alt+right` choose the column (the diff's
  keys); a row with nothing on the cursor's column shows the cursor on the
  other one. A fold line and a note box are stepped over.
- The cursor row wears the diff's cursor-row background; the header shows
  `line N` or `lines A–B` (and `old` on the old side).
- `v` starts the selection at the cursor row and column.

### Go to line
- The new side's line, or the old side's when the file has no new side — the
  diff's rule. The row whose range holds the line gets the cursor, centred.
  A line that renders nothing (blank, a fence, a table's delimiter, a
  comment) lands the next row after it. A line under a fold (`f`) opens the
  folds. Past the end: the last row, and the notice every view shows.

### Notes
- Read from the diff below: its file's resolved notes (`notesOf` — a stack
  keeps them per file), its fold map and `a` state. Laid out by the diff's
  own `noteBoxLines`, painted by `noteBoxCell` at the column's width.
- A thread sits under the LAST rendered row, on its side, whose range holds
  the line its (resolved) range ends on; a line that renders nothing uses
  the nearest row before it; a file-level forge comment the first row. One
  column: an old-side note on an unchanged line sits under the unchanged
  row. A thread whose row is under a fold marks the fold line (◆).
- `c` anchors ONE line: a code / table row's own line, else the LAST line of
  the row's block (a note hangs off its range's end, so it shows under that
  block in both views). The side is the cursor's column; one column: the
  row's side (an unchanged row: new). Refusals are the diff's: no note
  address (a compare, a review), the old side of a preview or pair.
- `E` / `R` / `x` / `o` act on the threads under the cursor's block; several
  → the diff's chooser.
- `}` / `{` move the cursor to the next / previous row that carries a
  thread (opening the folds for one under a fold); at the end a notice, no
  file step.

### Hint
`[tab] columns  [f] changes only  [n/p] change  [/] search  [v] copy
[c] note  [:] line  [esc] back` (99 columns; under 100 in every language)
— `m` (marks) moves to the help only.

## Calls I made
- A paragraph note anchors its last source line, not the paragraph's range:
  a one-line anchor survives an edit elsewhere in the paragraph.
- `up`/`down` now move a cursor instead of scrolling by one row.
- Opening the folds for `:` / `}` does not change the remembered `f` choice.
- The view is of ONE file: when a stack's cursor leaves it under the view (a
  status refresh dropped the file), the text stays as it was, the notes go
  and the note keys refuse — nothing is ever written to another file.
- A reload under a selection waits until the selection ends.

## Left for later (review, 2026-12-02)
- A note box taller than the screen is read with the wheel only (the cursor
  steps over boxes).
- An empty list item and a suggestion's caption row have no source line: no
  cursor, no `c` there.
- `x` on a GitHub thread outside its PR sets the diff's notice, which shows
  only after `esc`.
- Older than this step: when a status refresh empties a stack's section,
  `reconcileStatusStack` pops the top layer — the rendered view, not the
  diff.
