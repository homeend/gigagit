# Rendered markdown / HTML outside a diff, and rendered diffs by default

Date: 2026-12-03 · Branch: `feat/md-rendered-files` · Follows
`2026-12-03-md-diagrams-design.md`.

## What the user asked

"Rendering md/html files in views that do not show diffs across app": every
view that shows a file WITHOUT a diff — the file view opened from `F`, blame,
a file opened from the Files tab, any other such view — in the TUI and in
gg web. Plus a setting to open markdown diffs rendered by default. Same idea
as in a diff: the text that is rendered, not the markup. Reuse the rendered
diff's layer, keys, layouts, notes and diagrams wherever they fit.

## Goals

- One key, `M`, wherever one file's own text is on screen; the same key and
  the same view as in a diff.
- One seam: `mddiff.KindOf` says which files, `mddiff.Parse` reads them,
  `internal/diagram` draws their diagrams. No second renderer.
- The view never shows text or notes of another file (a diff further down
  the window stack is not its source).
- Nobody is trapped: `esc` and `M` go back to exactly where `M` was pressed.

## Approach

Three were weighed:

1. **Render in place** (the viewer already has `openFile.markdown` for prose
   reviews): the viewer's own rows become rendered rows. Rejected: every
   feature of the viewer is addressed by SOURCE line (the cursor, `:`, the
   line selection, agent notes, anchors, steering) and would need a second
   mapping; four hosts (viewer, preview, split side, blame) would each grow
   it.
2. **A second layer type** for one file. Rejected: a copy of the layout,
   search, copy, cursor and diagram code.
3. **The diff's layer in a one-text mode** — chosen. `mdDiffLayer.file`
   (TUI) and `view.file` (gg web): the text is the new side, there is no old
   side, the rows are built without an alignment. Everything that reads the
   rendered rows (search, character copy, line cursor, go-to-line, diagrams,
   the diagram question, the install offer) works unchanged.

## Where `M` works

| View | TUI | gg web |
|------|-----|--------|
| File viewer (View file: working tree, a commit, a shelf entry, an external file) | yes | yes |
| Focused View-file preview in the commit / shelf files view | yes | (gg web opens the viewer there) |
| Focused `F` preview | yes (`enter` / `→` focuses it first; in the list `M` stays a filter letter) | yes (same) |
| The file side of an overview split | yes | yes (the viewer's file keys) |
| Blame | yes | yes |
| A file opened from the Files / Staged tab, an untracked file, "full file" | these are diffs: `M` already worked | same |
| Stacked files of an overview split (`S`) | no — a stream of many files | no |
| Overview documents, prose reviews | no — already rendered | no |
| The viewer's `D` diff flip | no — the diff view has its own `M` | no |
| Images, binary / too large / loading placeholders | refused with the view's own notice | refused |

The key line of each view shows `[M] rendered` (TUI) / an `M rendered` chip
(gg web) only when the file is a markdown or HTML file.

## The one-file view

- One column at the reading width; no `+`/`-`, no tint, no change counter.
- Keys: `↑ ↓ j k pgup pgdn home end space`, `:` go to a source line, `/ @ ] [`
  search, `v` copy (TUI), `g` diagrams, `?` help (TUI), `esc` / `M` back.
  `tab`, `m`, `f`, `n` / `p`, the column keys and the note keys do nothing.
- It opens ON THE READER'S LINE: the viewer's / preview's line cursor (else
  its top line), blame's cursor line.
- The header says `rendered: <path>` and where the text is from (working
  tree, a short commit hash, shelf).
- The remembered diff choices (two columns, marks, changes only) are neither
  applied nor changed here; the diagram choice is shared with the diff view.

## My calls (not asked — parity work)

1. **A snapshot.** The view holds the text that was on screen when `M` was
   pressed; it does not follow a later change of the file. (gg web's diff
   view is a snapshot too.) `esc`, `M` reads it again. Cost: a reader who
   keeps the view open while an agent edits the file sees the old text.
2. **No notes in the one-file view.** The viewer's agent notes (and gg
   web's read-only review remarks) are not drawn in the rendered view; they
   stay one key away in the view under it. The diff's rendered view draws
   REVIEW notes through the diff's own store and keys; the viewer's notes
   are a different store with different keys (`d` dismiss, `r` reference).
   Left for later (below). Cost: a note is not visible while reading
   rendered.
3. **Blame's rendered view has no blame.** It is the file as it reads; the
   commit column does not survive a reflow.
4. **The setting covers diffs only**, as asked: `[ui] rendered_diff`
   (default off; Settings → "Rendered diffs" in the TUI, "rendered diffs" in
   gg web's settings). File views are not opened rendered by themselves —
   they are landing places for go-to-line, anchors and steering, all of
   which address source lines.
5. **What the setting does (TUI).** When the diff of a markdown or HTML file
   finishes loading, the rendered view opens over it at once. `esc` leaves
   the view AND its diff (the view stands for the diff the reader opened);
   `M` shows the source diff, and from there `M` / `esc` behave as always.
   Once per file opened: a reload of the diff never brings the view back.
   Not for a stacked diff (`M` there acts on the cursor's file), a compare,
   or a diff that something is about to land in (a `gg session navigate`, a
   note step, the line kept when leaving a stack).
6. **A change the rendered text does not show stays the source diff**, with
   the notice "no changes in the rendered text". Opening such a diff on an
   empty rendered view would hide a real change. A diff that cannot be
   rendered (binary, too large, no text) also stays the source diff, quietly.
7. **What the setting does (gg web).** Only a file the reader OPENED — `enter`
   on it or a click — opens rendered. In gg web the diff also follows the
   file list's cursor; the rendered view is a layer and would take the keys
   the list is being walked with, so a cursor move never opens it. `esc`
   closes the layer; the source diff is in the pane under it (the page has
   no "close the diff" step to merge with).
8. **gg web sends the one text as both sides** of `POST /api/mddiff`. No new
   route and no new wire field; the answer has no changes and every unit
   paired, and the page paints one column. Cost: the server parses the text
   twice.
9. **gg web's rendered layer is moved last in the body when it opens**: the
   file viewer shares its z-index and is mounted later, so the view would
   otherwise open under it. (Raising the z-index would put it over the
   go-to-line prompt.)

## Left for later

- The viewer's agent notes / review remarks drawn in the one-file view.
- Following a file that changes while the view is open.
- The stacked split and `.mmd` / `.puml` files.
- A real Mermaid picture in gg web, the "diagram cut" note for diagrams
  nested in lists, minified one-line HTML ("line 1" for everything), the
  double parse on open in the TUI — unchanged from the earlier steps.
- An e2e golden scenario for the one-file view (unit tests and the checks
  below cover it).

## Checked

- TUI (tmux capture, scratch repo): `F` → preview → `M`; View file → `M`;
  blame → `M`; the diagram question, `esc` back to each host; the setting:
  open → rendered, `M` → source, `esc` → both closed.
- gg web (Chromium and Firefox, real keys): `M` in the F preview, the
  viewer and blame; the view is on top of the viewer (`elementFromPoint`);
  the diff-only buttons are hidden; a Go file is refused; the setting on:
  a click and `enter` open rendered, walking the list with the arrows does
  not.

## Review (read-only, 2026-12-03)

No crash and no path where the one-file view reads a diff below. Fixed:

- **The setting only acts on a diff opened fresh** (TUI). A view reused for
  another file — a file step, a navigate, leaving a stack — is a reader
  walking the source diff: the view took the next step key and its esc
  closed the diff. Such a view is marked (`mdAutoReused`) and left alone;
  this also keeps the source the reader chose with `M` when an agent
  navigates to the same file.
- **The setting yields to what is on screen** (TUI): a search or selection
  on the loading diff, the `.` menu, and any modal — an operation's question
  was replaced by the diagram question and never answered.
- **A drawing pass keeps the cursor on its source line** (TUI): the rows
  under a drawn diagram shift, and the view had only just landed on the
  reader's line.
- **gg web's layer goes back to its place on close**, and moves last only
  for a one-file view: left at the end it painted over a viewer opened
  later, which had the keys.
- gg web: the open by hand is tied to its row (a conflict resolved or a
  hunk staged no longer opens the next file rendered); blame's late answer
  no longer opens over a closed blame; the `M rendered` chip shows only
  when `M` would work.
- TUI: a narrow resize no longer removes a one-file view with a diff that
  is not its own; the landing line is the cursor only while it is on
  screen, else the top line; blame's `[M]` sits after the way back.

Left as is:

- `[ui] rendered_diff = true` in a REPOSITORY's config cannot be switched
  off from Settings (the toggle writes the global file; the bool overlay
  only turns on) — the project's rule for default-off bools.
- gg web lands on the cursor's line, not on the scrolled-to line; blame
  (no cursor there) opens at the top.
- gg web's tests for this step pin the wiring; the behaviour was checked in
  Chromium and Firefox by hand-driven probes.
