# Text templates: `/` search by title — design

Approved 2026-12-21. Small change.

## Intent
The text templates window (TUI alt+x, gg web's Text templates window) lists
every template with no way to narrow it. `/` should search the list by title,
as `/` does in other gg lists.

## Behaviour (TUI and gg web alike)
- `/` in the template list opens a `/` prompt; typing narrows the list to
  titles containing the text (case-insensitive substring). Order unchanged.
- While typing: ↑/↓ and PgUp/PgDn move the selection; every printable key
  (j/k, n/e/d, `/`) is query text; backspace deletes; `enter` locks the filter
  and returns to the normal keys; `esc` cancels the search (query cleared).
- With a locked filter: `enter`, `e`, `d` act on the selected visible row;
  `/` reopens the prompt with the query; the first `esc` clears the filter,
  the second closes the window.
- No match: `(no matches)`; the text pane and variables lines are empty and
  enter/e/d do nothing.
- After a save or delete the filter is cleared, so the saved template is
  visible and selected.
- Hints gain `[/] search`; the `?` help (TUI) mentions it.

## Non-goals
- Searching template text or scope. Fuzzy ranking. Search-history recall.

## Approaches
1. **Filter inside the window** (picked): a query + typing flag on the
   window, a visible-index list over `items`; the selection indexes `items`
   so add/edit/delete/fill code is untouched.
2. Reuse `contentPopup` — rejected, it is read-only and not interactive.
3. Fuzzy (`internal/fuzzy`) — rejected; a plain substring keeps the list
   order and matches the user's ask.
