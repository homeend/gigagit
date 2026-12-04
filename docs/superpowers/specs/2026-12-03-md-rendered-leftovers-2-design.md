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

`mddiff.KindOf` knows two more kinds: `mermaid` (`.mmd`, `.mermaid`) and
`plantuml` (`.puml`, `.plantuml`, `.pu`). `mddiff.Parse` reads such a file
as ONE code block in the diagram's language, built directly (not by
wrapping the text in a markdown fence: a ``` inside the file would end it,
and every line would be off by one). Line N of the block is line N of the
file. Everything after Parse is the markdown path: `diagram.Fences` finds
the block, the frontends draw it as they draw a fence, a changed diagram
compares whole (old drawing, new drawing). So `M` works wherever it works
for markdown — a diff, the file viewer, a preview, blame — in the TUI and
gg web, with the same limits (Mermaid: flowchart / sequence / ER as text;
PlantUML: the external program, sandboxed, with the install offer).

My calls:

- **Drawn at once, no question.** `M` on a diagram file asks for the
  drawing; the "Draw / Always / Never" question is about diagrams inside a
  prose file. A remembered "Never draw" does not apply either: rendered, the
  file is nothing but its drawing.
- **`g` shows the source for that view only** and does not rewrite the
  remembered choice (which stays about markdown files).
- **`[ui] rendered_diff` leaves a diagram file's diff as source.** The
  setting is worded for text files; opening every `.puml` diff rendered
  would start PlantUML (a JVM) per file walked, and raise the install offer
  on machines without it. `M` is one key away.
- A file of blank lines is refused like any file that shows no text.
- The block is not syntax-coloured when shown as source (the fence
  colouring lives inside the markdown parser).

## 5. The stacked split: `M` on the cursor's file

An overview's split shows its files one at a time or STACKED (`S`): every
file one after another in one stream. `M` there did nothing — the stream is
not a file.

- TUI (`openRenderedStackFile`, `stackPane.stackFileAt`): the file the
  reader is on — the cursor's while the cursor is on screen, else the one
  at the top line, the rule the other file views use — is rendered from
  ITS OWN lines, opened on the reader's line of that file. The key line
  shows `[M] rendered` while that file is markdown, HTML or a diagram.
- gg web (`renderStackFile`): `M` and an `M rendered` chip in the stack's
  bar; the cursor's file (the web stack has no scroll-without-cursor).
- A file that is folded, still loading or not text says so; another kind
  of file gets the usual "markdown, HTML and diagram files only".

My calls:

- **A snapshot without notes**, as blame's view. The one-file view follows
  a file DOCUMENT; the stack's document is the whole stream, so handing it
  over would render every file as one text. A per-file host could be built
  (the stream knows each file's lines and boxes); not done — the stack is
  the place for an overview's walk, and `S` (single) then `M` gives the
  following view with notes.
- esc comes back to the stacked split where it was.

## 6. A heading whose level alone changed (TUI)

`## Title` → `### Title` read "no changes in the rendered text" in the TUI:
it draws every heading level alike, and the comparison is over what is
drawn. gg web sizes headings by level and showed the change.

Now the TUI's rendered diff:

- compares a heading row's LEVEL too (`mdRow.lvl` in `mdRowsText`), so the
  pair is a change — counted, stepped by `n` / `p`, shown by `f`, and
  enough for `[ui] rendered_diff` to open the view;
- names the level on both rows where the level is ALL that changed (same
  text, drawn the same, in one changed stretch): `Section title  (level 2)`
  / `Section title  (level 3)`, dim, after the text (`mdLevelTags`,
  `mdTagged`).

Why a tag and not a different look per level: the layout (`mdRows`) is
shared with every markdown the TUI draws — overviews, review text, forge
comments — and their golden screens; restyling headings there is a design
change nobody asked for. The tag is honest about what the TUI draws: the
two rows DO look the same, and the tag says what the reader cannot see.

My calls:

- The tag is not text: a search does not find it, `v` does not copy it, a
  note's line is unaffected.
- It shows only where the level alone changed. A reworded heading that
  also changed level shows as any reworded heading does (no tag): the words
  already say it changed.
- A heading that fills its column gives up its end (`…`) so the tag always
  shows — a changed row with no visible difference is the thing being fixed.
- The one-file view never tags (nothing is compared).

## 7. `[ui] rendered_diff = true` in a repository's config

**What happens.** The bool overlay is OR-only (`overlayUI`: a `true` in
any layer wins; a `false` never clears one). Settings → Rendered diffs
writes the GLOBAL file. With `rendered_diff = true` in the repository's
config, switching it off in Settings writes `false` globally, the row shows
"off" until the next config load, and diffs go on opening rendered.

**Proposed (smallest, no new key, no overlay change):** after the write,
Settings re-reads the effective config, as the file-width row already does.
When the repository's config still turns the setting on, the row stays "on"
and the status line says so: "rendered diffs saved off globally; this
repository's settings turn them on". gg web's Settings gets the same note.
The reader learns where to change it; nothing is promised that does not
happen.

**Alternatives, not proposed:** an inverted `disable_rendered_diff` key
(the project's rule for default-ON behaviour — this one is default-off, and
two keys for one switch is worse); a tri-state overlay for this one bool
(breaks the one rule every other `[ui]` bool follows); having Settings
write `false` into the repository's file (Settings writes global for every
other row, and a committed repo config is not the reader's to edit from a
toggle).

**Decided 2026-12-03: the user said build the proposal.** Built on `fix/rendered-diff-repo-setting`: TUI `toggleRenderedDiff` re-reads the effective config after writing off; gg web's Settings shows the same note after its save (the answer of `GET /api/settings` is already the value in effect). Turning the setting ON needs no note.

## Review (read-only, 2026-12-03)

No crash found. Fixed:

- **gg web: after a re-read the cursor jumped off a block that spans lines
  and shares its first one** (the two-line paragraph of
  `<p>x</p><p>a⏎b</p><p>c</p>`, a two-line table row): the page kept the
  unit's LAST line with its start column. It keeps where the unit starts
  (`unitPlace`); a test finds every unit of several pages again by its place.
- The `.` menu called a diagram file's row "Rendered HTML"; it reads
  "Rendered diagram".
- A level tag in a column too narrow for it made the row wider than the
  frame; such a column shows no tag.

Left as is: `mdLevelTags` pairs headings within one changed stretch by
looking through the stretch's headings (quadratic in a stretch of thousands
of level-changed headings; the texts are bounded at 256 KB).

## Left for later

- A per-file host for the stacked split's rendered view (follow + notes).
- Syntax colour for a diagram file shown as source in the rendered view.
- Notes addressed inside a long line (they stay line-addressed).
- A page-look HTML preview.

## 7. `[ui] rendered_diff = true` in a repository's config
