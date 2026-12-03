# Rendered markdown diff in gg web (web step 1)

Follows the TUI's three steps (`2026-12-02-md-rendered-diff-design.md`,
`…-nav-design.md`, `…-notes-design.md`; merged `2da12a69`). The TUI is the
spec: this is its port.

## Intent

The reader of a markdown file's diff wants the text a reader sees, not how
the markdown was wrapped. gg web gets the TUI's `M`: both versions rendered,
the changes marked, formatting-only changes gone.

## Goals

1. `M` in the diff pane — and a **rendered** button, the palette and the ☰
   menu — opens the rendered view of the markdown file being read (`.md`,
   `.markdown`, `.mdown`): the open diff, or in a stack the file being read.
   Every kind of diff: a commit, the working tree, staged, a merge preview,
   a comparison, a review, a stack's file.
2. Two layouts, `tab` between them: two columns (old │ new, aligned) and one
   column (a changed stretch as its old text `−`, then its new text `+`).
3. `m`: two columns tint the changed rows and mark the words that differ
   (one column always does). `f`: changed rows only, three around each; a
   `⋯ N unchanged rows` line opens on a click.
4. `n` / `p` (and the web's `.` / `,`) and two buttons step change to change;
   the header shows `change X/N`.
5. `/` `@` `]` `[` search the rendered text; a drag selects ONE column.
6. Layout, marks and fold are remembered (`/api/uistate`).
7. `esc`, `M`, the close button or a click on the backdrop return to the
   diff exactly where it was. Every key has a pointer path.

## Non-goals (the next web step)

- The line cursor, `:` go to line, and review notes in the rendered view
  (shown or written). The wire already carries each unit's source lines
  (`l` / `e`), so that step needs no wire change.
- HTML files, diagrams, rendered markdown outside a diff.

## Approaches

1. **Compare rendered UNITS on the server, paint them in a grid (chosen).**
   A browser wraps text itself, so the TUI's unit — a row wrapped at the
   column width — does not exist here. `internal/mddiff` flattens each
   parsed version into the leaves a reader sees one under another (a
   paragraph, a heading, one line of a fenced block, one table row, a rule),
   each carrying its containers (quote bars, list markers), aligns the two
   lists with the line aligner, and marks the changed words. The page paints
   each unit on its own in a two-cell grid row, so aligned units are level
   whatever their heights.
2. **Paint both versions whole (mdHTML) side by side and scroll them
   together.** No alignment: a paragraph added at the top shifts everything
   after it. Rejected.
3. **Send the TUI's wrapped rows.** Needs a fixed character width in a
   proportional-font page. Rejected.

## Design

### `internal/mddiff` (pure; markdown + textdiff)
- `Units(text)`: parse as a file (`SoftBreaks`, `Lines`) and flatten. A unit
  has its `Lead` (containers, outermost first; an item's marker — `•`, `3.`,
  `☐`, `☑` — on the item's first unit only), its source lines, and for a
  code line / table row its place in its block (`first`/`mid`/`last`/`only`)
  so separately painted units still draw as one box.
- `Compare(old, new)`: units are PAIRED by kind, containers and text; a pair
  is `same` only if it is also drawn the same (bold → plain is a change, but
  the paragraph still pairs with itself). A blank text has no units.
- Marks, per changed stretch (the TUI's rule): a pair with equal text marks
  the runes drawn differently; the rest of the stretch is compared as one
  text (`textdiff.WordSpans`), so a paragraph split in two marks only the
  words that changed. Marked text is wrapped in `mark` inline nodes on the
  server (the painter stays dumb); a code line carries rune ranges.
- `Texts` / `Join`: the one rule both frontends rebuild a side's text by (a
  line's `\r` dropped, an inner one a space) — the TUI calls it too.

### Route
`POST /api/mddiff` `{old: [lines], new: [lines]}` → the comparison. The page
sends the lines of the diff it is ALREADY showing, so the view is of exactly
those bytes and every diff form works without a route of its own. Pure:
nothing is read from the repository. Behind `writeGuard`; a text over the
parser's 256 KB bound is refused (413), never drawn degraded.

### Page
- `mdunits.js` (pure, node-tested against the server's own output):
  `planRows` (what a layout shows: pairs / one-column runs / folds, and where
  each change starts), `unitHTML`. Safety is `markdown.js`'s: every wire
  string through `esc`, a fixed set of tags.
- `mddiff.js`: the layer (`#mdd`), keys, buttons, search through
  `docsearch.js`, the three stored choices.
- A table row is a table of its own with fixed layout and equal columns, so
  rows — and the old and new side — line up.
- Refusals are the TUI's, as an op-line notice: not markdown, the diff still
  loading, not a text file, too large / not aligned.

## Calls I made
- Units, not rows: `change X/N` counts the same changes as the TUI, but a
  "row" here is a paragraph, and `f` keeps three PARAGRAPHS around a change.
- Pairing ignores how text is drawn (the TUI's row aligner does not): a
  restyled paragraph beside a newly added one pairs with itself.
- Pairing also ignores WHICH marker an item has: an item renumbered by one
  inserted above it, or a task ticked off, pairs with itself and shows as a
  changed row (review, 2026-12-03).
- Changing a link's target only is no change (the text is the same) — as in
  the TUI.
- The page posts the lines instead of the server re-reading the diff: one
  route for seven diff forms, at the cost of a request body of the file's
  size (bounded at ~1.5 MB).
- Web keeps its own three choices (`md_single`, `md_marks`, `md_partial` in
  `[web_ui]`), as it does for every other preference.
- In a stack "the file being read" is the stack's own notion (the file whose
  header is at the top, or the one last stepped to) — the same file `c`
  writes a note on.
- A fold opens on a click (the web diff's habit); the TUI has no per-fold
  open.

## Left for later
- Review minors not taken: none — the eight findings of the 2026-12-03
  review were fixed (the diff's own path and a "still on screen" check for
  the source; renumbered items; one-column selection; fold starts in one
  pass; code lines and cells wrap instead of scrolling; refusal wording).
- Cursor, `:` and notes (above).
- The view is a snapshot: a refresh of the diff under it does not repaint it
  (the TUI re-reads); close and reopen.
- A suggestion block's caption and an empty list item have no text.
