# Rendered markdown diff: search, copy, word marks (TUI, step 2)

Follows `2026-12-02-md-rendered-diff-design.md` (merged `b041dda6`).

## Intent

The rendered view (`M` in a diff) can only be scrolled. Reading a long spec
there, the user needs what every other gg text view has: find a word, copy a
passage, and see WHAT changed inside a changed row.

## Goals

1. **Search** — `/` and `@` find text forward / backward in the rendered
   rows, `]` / `[` step the hits (wrapping), the header shows the query and
   `i/N`. `esc` backs out one thing at a time: a query being typed, a kept
   query, then the view. Same keys and behaviour as the diff, blame and
   file views (`textsearch.go`).
2. **Copy** — `v` enters the character selection (`charsel.go`, the same
   mode as everywhere): move, `space` fixes the start, `enter` / `y` copies
   the RENDERED text. A wrapped paragraph copies as one line; a list
   item's hang indent is not copied.
3. **Word marks** — inside a changed row the words that differ are
   emphasised: always in one column, in two columns when `m` (marks) is on.
   A row whose text is the same and only its look differs (bold → plain)
   marks the runes whose look changed.

## Non-goals (the next step, 2c)

- Review notes and `:` go-to-line. Both mean SOURCE lines, so both need a
  source-line ↔ rendered-row link on `markdown.Block` (the web's wire shape)
  — its own step.
- A persistent line cursor: nothing here needs one; it comes with notes.

## Approaches

1. **Keep the layer, host the shared helpers (chosen).** `textSearch` and
   `textSel` are host-agnostic — the blame view hosts both in ~150 lines.
   The rendered view becomes a fifth host.
2. **Fold the rendered rows into the diff view as a mode.** Still the
   likely home once notes exist (they are welded to `diffView`), but search
   and copy do not need it; decided again in 2c.

## Design

- Display rows keep the row numbers of their sides (`na`, `nb`; 0 = no row
  there) and, for a changed pair, their emphasis masks.
- **Search** runs over the laid-out display rows (two columns: side 0 = old,
  1 = new; one column: side 0). Rows hidden by `f` are not searched — the
  search covers what is shown. A hit off screen scrolls into view a few rows
  under the header. A rebuild (`tab`, `f`, resize) re-finds from the top row.
- **Selection** is locked to one column in two columns, as in the diff (one
  column selects the rows as shown, so a copy across a changed stretch holds
  its old rows, then its new ones): `v` starts where the text on screen is —
  the current hit's row and column, else the top row, in the new column when
  it has text there; in two columns `tab`
  switches the column while selecting (the selection restarts on the same
  row). A fold line and an absent cell are stepped over. A resize while
  selecting leaves the mode (the rows moved under it). The view scrolls
  with the cursor.
- **Word marks**: each changed STRETCH is compared as one text — its old
  rows joined against its new rows (`textdiff.WordSpans`, exported) — so a
  word the wrap moved to another row is no change; equal text → the runes
  whose class differs. A stretch with one side only, or a rewrite past
  textdiff's edit-distance guard, has none.
- The mouse wheel does nothing while selecting or typing a query; a
  middle-click (esc) is ignored then.
- Hint: `[tab] 1/2 columns  [m] marks  [f] changes only  [n/p] change
  [/] search  [v] select  [esc] back` (fits 100 columns); while selecting,
  the shared selection hint (plus `[tab] other column` in two columns).

## Calls I made

- `space` stays page-down outside the selection (the accepted screen is
  unchanged); inside it, it fixes the start, as everywhere.
- No line cursor yet (see non-goals).
