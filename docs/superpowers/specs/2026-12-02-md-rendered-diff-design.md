# Rendered view of a markdown file's diff (TUI, step 1)

## Intent

Reading the diff of a spec or any other markdown file as source is tiring and
mostly noise: what matters is the text a reader sees, not how the markdown was
wrapped or formatted. In a diff, `M` shows the file **rendered** — the old and
the new version — with the changes marked, and a change that only touches the
formatting is no change at all.

A prototype (`abe76d9d`, `internal/tui/md_diff_spike.go`) was tried by the
user on real files and accepted as the shape of the feature. This step makes
that exact screen fit to merge. Nothing else is added.

## Goals

1. `M` in a diff (single file or stacked) opens the rendered view of the
   cursor's file when it is markdown (`.md`, `.markdown`, `.mdown`).
2. Two layouts, `tab` between them:
   - **two columns** — old rendered on the left, new rendered on the right,
     rows aligned;
   - **one column** — unchanged text once; a changed stretch as the old rows
     (red, `-`) followed by the new rows (green, `+`).
3. Each column is at most `[ui] reading_width` wide (the overview's setting),
   the layout centred. Below that width a column takes what there is.
4. Changes are found by comparing the RENDERED rows, so a re-wrapped
   paragraph, a different list bullet or a re-aligned table source shows as
   unchanged.
5. `m` tints the changed rows in two columns (off when first used); `f` shows
   only the changed rows with three rows around each, a `⋯ N unchanged rows`
   line standing in for the rest.
6. `n` / `p` jump to the next / previous change; the header shows
   `change X/N`.
7. The layout (`tab`), the tint (`m`) and the fold (`f`) are remembered
   between opens and between runs.
8. Scrolling: arrows / `j` `k`, `pgup` / `pgdn` / `space`, `home` / `end`,
   the mouse wheel. `esc` (and `M` again) returns to the diff exactly where
   it was.
9. Everything on the screen is translated (ja/ko/zh/ru), `M` is in the `?`
   help and in the diff's `.` menu.

## Non-goals (each its own later step)

- A cursor, `/` search, go-to-line, copy, selection in the rendered view.
- Review notes in the rendered view (shown or added).
- Word-level marks inside a changed row.
- gg web, HTML files, Mermaid / PlantUML diagrams.
- Rendered markdown outside a diff (the Files tab, View file).
- A setting that opens markdown diffs rendered by default.

## Anti-goals

- The rendered view never changes what the diff view itself shows, its hunk
  numbers or its notes: it is a second look at the same two versions.
- No key in the rendered view may be a dead end: `esc` always goes back.

## Approaches considered

1. **A layer over the diff, compared by rendered rows (chosen — the
   prototype).** Both versions are parsed whole, laid out at the column
   width, and the two row lists are aligned with the existing line aligner.
   Cheap, and the only one of the three that hides formatting-only changes.
   Cost: row marks only, and the alignment depends on the column width.
2. **Map the source diff's changed lines onto rendered blocks.** Keeps a
   line ↔ block link (which notes will need), but a re-wrapped paragraph
   still shows as changed — against the reason for the feature. The link
   itself is still wanted later; it is not needed for this step.
3. **A mode of the diff view itself** (rendered rows in place of source
   rows). The natural home once cursor, notes and search exist, but it
   touches every diff key at once. Deferred: the layer can be folded into
   the view when those steps come.

## Design

### Parser: a file mode

`internal/markdown` reads every newline inside a paragraph as a line break,
which is right for forge comments and wrong for files. `Options` gains
`SoftBreaks bool`: when set, a newline inside a paragraph is a space, and a
line break is produced only by a hard break — two or more trailing spaces, or
a trailing backslash. `Parse` (zero options) is unchanged, so no existing
consumer moves. The prototype's `softBreaks` tree rewrite is deleted.

### The view

`md_diff_spike.go` becomes `md_diff.go` (`mdDiffLayer`), a full-screen layer
pushed over the diff view, as in the prototype:

- The two texts are rebuilt from the diff's aligned rows (`diffView.full`),
  so no extra read is made and the view shows exactly the bytes the diff
  shows. In a stack the cursor's file's own diff supplies them.
- Layout is cached per (column width, fold); a resize re-lays out and keeps
  the change in view.
- `M` is refused with a bottom notice when the file is not markdown, the
  diff is still loading, binary or too large, the alignment was skipped
  (large file), or either side is over the parser's 256 KB bound — never a
  silently degraded render.
- Header: `rendered: <path>` + the diff's context, right-aligned
  `change X/N  rows a–b/n`. The bottom line is the key hint; when it does
  not fit it is cut and `?` opens the help with this window's keys.

### Remembered choices

Three bools in `promptstate` beside `StackedDiff` (`MdDiffSingle`,
`MdDiffMarks`, `MdDiffPartial`), read when the layer opens and written when
a key flips one.

### Advertising the key

`M` goes into the `?` help (Diff view section) and the diff's `.` action
menu. It is NOT added to the diff footer: that line is pinned at 140 columns
and holds 139 (`TestDiffHintFitsTheBudget`); `L` is the precedent for a
help-and-menu-only key.

### Tests

- `markdown`: soft breaks (re-wrapped paragraph = one paragraph; two-space
  and backslash hard breaks kept; `Parse` unchanged), golden + fuzz stay
  green.
- `tui`: opens only for markdown; a re-wrapped paragraph yields no change;
  both layouts at a narrow and a wide width never exceed the frame or the
  reading width; fold; `n`/`p`; refusals; `esc` restores the diff; the
  remembered choices round-trip; stacked view picks the cursor's file.
- One e2e TUI scenario with golden screens for the two layouts.

### Docs

CHANGELOG, README (diff keys), `docs/CLAUDE-details.md` (a short section).
No CLAUDE.md change (no new package).

## My calls (not discussed — say if any is wrong)

- `M` is the key (free in the diff view).
- A hard break is two trailing spaces or a backslash, as on GitHub.
- The tint in two columns starts off; one column is always marked.
- Over-limit and unaligned files are refused rather than rendered roughly.
- Not in the footer (no room), help and `.` menu only.
- The prototype's `[PROTOTYPE]` header and `column N of W` readout go away.
