# Rendered markdown diff in gg web: line cursor, go to line, review notes

Follows `2026-12-03-web-md-rendered-design.md` (merged `39e60402`); ports
the TUI's step 3 (`2026-12-02-md-rendered-notes-design.md`).

## Intent

The rendered view is where a spec is read, but a remark could only be
written in the source diff under it. The view shows the diff's notes where
they belong, takes new ones, and `:` lands a source line.

## Goals

1. **Line cursor** on one unit (a paragraph, a heading, a code line, a table
   row) and, in two columns, one side; the header names its source lines.
2. **Go to line** — `:`, the prompt every view opens.
3. **Notes shown** — the diff's own boxes, under the unit that holds the
   line they hang off; a fold line counts the threads under it.
4. **Notes written** — the diff pane's keys and menu, through its own code.
5. **Never on the wrong line or file** — see Safety.

## Non-goals

- A note over several units (the diff's line band), the notes list, links:
  one `esc` away in the diff (the list is also in a thread's menu).
- Searching inside note boxes on purpose (a forge note's markdown is found
  because it is painted as paragraphs).
- HTML files, diagrams, markdown outside a diff: later steps.

## Approaches

1. **Read and act through the diff under the view (chosen).** `files.js`
   hands the view a host: what the pane shows now, the box builder, the
   note actions. One store of notes, one fold set, one set of refusals; a
   write's reload lands on the pane and the view follows its paint.
2. **The view fetches and writes notes itself.** A second reader of
   `/api/notes` with its own context rules for six diff forms: the same
   note could be drawn from two answers of different age. Rejected.

## Design

### Source lines
A unit's `l` / `e` number the lines the page SENT. `lineMaps(rows)` maps
them to the diff's `left_no` / `right_no`; cursor, `:`, notes speak file
lines only.

### Cursor
- `↑ ↓ j k`, `pgup` / `pgdn` / `space`, `home` / `end`, a click. `←` / `→`
  choose the column in two columns; a row with nothing on the chosen side
  shows the cursor on the other. Folds and note boxes are stepped over.
- `n` / `p`, a search step, `:` and `}` / `{` put the cursor where they land.
- The cursor is a tinted cell with a bar; the current change keeps the
  row's edge bar (renamed `.chg`).

### Go to line
The new side's line, or the old side's when the file has no new side. The
unit that holds the line, else the next one after it; past the end: the
last unit and "line N is past the end of PATH (L lines)". A unit under a
fold opens the folds without changing the remembered `f` choice.

### Notes
- Placement (`placeNotes`, pure, node-tested): the LAST unit of the note's
  side whose lines hold its line; a line that renders nothing uses the unit
  before it, else the side's first; a whole-file thread leads the view.
  Every shown thread is placed exactly once. One column: an old-side thread
  on an unchanged line sits under the unchanged row.
- `c` anchors ONE line: a code line's or table row's own, else the LAST
  line of the block. The side is the cursor's. Refusals are the diff's
  (`noteAddRefusal`): a review, a diff that takes no notes, the old side of
  a preview or compare.
- `E` / `R` / `z` act on the thread `}` / `{` last landed on while it hangs
  off the cursor's unit, else the first under that unit, else the last one
  above the cursor (the diff pane's rule). `Z` folds all, `a` hides the
  agents' notes. A click on a title folds, on a link line opens it (the
  view closes), a right-click opens the diff's thread menu.

### Safety
- `fresh()` before every write and `:`: the pane must still be on this
  file, and its diff object the one rendered — else the view says so and,
  for a newer diff of the same file, renders it again (cursor kept by line).
- On every pane paint (`gg:diffpaint`): another file → the notes go and the
  note keys refuse; another diff object → rendered again; same notes → no
  repaint.
- Working tree: the page does not re-read an open diff when the file
  changes on disk, so a diff's line numbers can be an older text's.
  `noteLinesStill` re-reads the diff when a note is submitted and refuses
  it if its lines changed. This guards the diff pane's `c` too.

## Calls I made
- Keys are the web diff pane's, not the TUI's: `z` / `Z` (TUI `o`), resolve
  in the menu (TUI `x`), `}` / `{` wrap. `←` / `→` for the column: alt+arrows
  are the browser's history keys.
- `↑` / `↓` now move the cursor instead of scrolling a step; the wheel
  scrolls without moving the cursor (the web diff's behaviour).
- The stale-line guard and the `a`-in-a-stack repaint are fixes to the diff
  pane itself, made here because the new `c` reaches them.

- While a newer diff of the file is being rendered, and after one that
  could not be, the view refuses writes (`view.loading` / `view.failed`): the
  rendered text and the diff under it are never mixed.
- A refused working-tree note reopens its prompt with what was typed.

## Left for later
- "Open link" in a thread's right-click menu navigates under the view
  without closing it (a click on the link line closes it).
- The pane (and so the view) still does not refresh a working-tree diff on
  a file event; the guard only refuses the write.
- A note box's title is not fitted to the column (CSS ellipsis only).
- An empty list item has no source line: no `c` there.
- `M` is not pressed for the reader after "open the file again".
