# Rendered markdown diff (TUI, step 1) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task (this repo: the main session only, no implementer subagents). Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `M` in a diff opens the rendered view of a markdown file's two versions — two columns or one — fit to merge.

**Architecture:** The accepted prototype (`internal/tui/md_diff_spike.go`, commit `abe76d9d`) is reworked in place into `md_diff.go`: a full-screen layer over the diff view that parses both versions with a new parser file mode, lays them out at the reading width and aligns the RENDERED rows with `textdiff.Compare`. Three remembered choices live in `promptstate`.

**Tech Stack:** Go 1.26, Bubble Tea v1, lipgloss; `internal/markdown`, `internal/textdiff`, `internal/promptstate`, `internal/i18n`.

**Spec:** `docs/superpowers/specs/2026-12-02-md-rendered-diff-design.md`

## Global Constraints

- Worktree `/work/gigagit/.claude/worktrees/md-rendered-diff`, branch `feat/md-rendered-diff`; absolute paths, `git -C`.
- Every user-visible TUI string goes through `i18n.T` with a literal key present in ja/ko/zh/ru (skill `adding-translations`).
- New tests call `t.Parallel()` unless they touch process-global state (a prompt store via `tempPromptStore` does).
- New glyphs must be East-Asian-width neutral; the view uses only `│`, `⋯`, `+`, `-` (all already used by the diff view).
- `markdown.Parse` (zero options) must not change behaviour.
- No footer entry for `M` (the diff footer is pinned at 140 columns): help + `.` menu only.
- A row never exceeds the frame width; a column never exceeds `[ui] reading_width`.
- Gate before merge: `./test.sh race`, green only when the log says "all green".

## Review Focus

1. A file ADDED or DELETED in the diff (one side empty): the view opens, the empty side is blank, every row is one change. → Task 3 test.
2. A table or code line wider than the column: clipped at the column, never past the frame, in both layouts. → Task 3 test.
3. A very narrow terminal (40 columns): no negative widths, no panic, rows fit. → Task 3 test.
4. CRLF line endings: `\r` must not reach the rendered rows (source rows come from `diffView.full`). → Task 3 test.
5. A resize while the view is open: re-layout, offset clamped, the focused change stays in view. → Task 3 test.

---

### Task 1: Parser file mode (`SoftBreaks`)

**Files:**
- Modify: `internal/markdown/doc.go` (Options), `internal/markdown/inline.go` (line-break handling), `internal/markdown/block.go` if paragraph lines are joined there
- Test: `internal/markdown/softbreak_test.go`

**Interfaces:**
- Produces: `markdown.Options.SoftBreaks bool`; `markdown.ParseWith(src, markdown.Options{SoftBreaks: true})`.

- [ ] **Step 1: failing tests** in `softbreak_test.go`:
  - `TestSoftBreaksJoinParagraphLines`: `"one\ntwo\nthree"` → one `KindPara` whose inline holds no `InBreak` and whose flat text is `"one two three"`.
  - `TestSoftBreaksKeepHardBreaks`: `"one  \ntwo"` and `"one\\\ntwo"` → exactly one `InBreak` each; text before it is `"one"`.
  - `TestSoftBreaksSameTreeForRewrap`: the JSON of `ParseWith("a b c d", o)` equals that of `ParseWith("a b\nc d", o)`.
  - `TestParseDefaultStillBreaks`: `Parse("one\ntwo")` still holds one `InBreak`.
  - A list item and a quote with a wrapped line behave as the paragraph does.
- [ ] **Step 2:** `go test ./internal/markdown -run SoftBreak` → FAIL (unknown field).
- [ ] **Step 3:** add the field; thread it to the inliner; in soft mode a newline is a space unless the line ended in two or more spaces or a backslash (strip those). Adjacent spaces around the join collapse to one.
- [ ] **Step 4:** `go test ./internal/markdown` → PASS (golden + fuzz included).
- [ ] **Step 5:** commit `feat(markdown): a file mode where a newline inside a paragraph is a space`.

### Task 2: Remembered choices

**Files:**
- Create: `internal/promptstate/mddiff.go`
- Modify: `internal/promptstate/file_store.go` (records), `internal/promptstate/store.go` (interface), every other `Store` implementation the compiler names
- Test: `internal/promptstate/mddiff_test.go`

**Interfaces:**
- Produces:
  ```go
  type MdDiff struct {
      Single  bool `toml:"single,omitempty"`  // one column
      Marks   bool `toml:"marks,omitempty"`   // tint in two columns
      Partial bool `toml:"partial,omitempty"` // changed rows only
  }
  func (fs *FileStore) MdDiff() MdDiff
  func (fs *FileStore) SetMdDiff(v MdDiff) error
  ```
  records field: `MdDiff MdDiff \`toml:"tui_md_diff,omitempty"\``; both methods join the `Store` interface.

- [ ] **Step 1:** failing test: a fresh store reads the zero value; `SetMdDiff({true,true,false})` round-trips through a new `FileStore` on the same path; a sibling `SetStackedDiff(true)` written in between survives.
- [ ] **Step 2:** run → FAIL. **Step 3:** implement (read-merge, as `SetStackedDiff`). **Step 4:** `go test ./internal/promptstate` + `go build ./...` → PASS.
- [ ] **Step 5:** commit `feat(promptstate): remember the rendered markdown diff's layout`.

### Task 3: The view (`md_diff.go`)

**Files:**
- Rename: `internal/tui/md_diff_spike.go` → `internal/tui/md_diff.go`
- Test: `internal/tui/md_diff_test.go`

**Interfaces:**
- Consumes: Task 1 `Options.SoftBreaks`; Task 2 `promptstate.MdDiff`.
- Produces:
  ```go
  type mdDiffLayer struct { /* title, context, old, new string; pref promptstate.MdDiff; offset, cur int; cache */ }
  func isMarkdownPath(path string) bool
  // mdDiffSource: the cursor file's diff and path (the view itself, or the stack's file).
  func (m Model) mdDiffSource() (d *diffView, path string, ok bool)
  // openMdDiff pushes the layer, or returns the reason it cannot (already translated).
  func (m Model) openMdDiff() (Model, string)
  func (l *mdDiffLayer) scroll(m Model, delta int) // rows; the mouse wheel uses it
  ```
- Refusal reasons (i18n keys, shown as `m.diffNotice`):
  - `rendered view: markdown files only`
  - `rendered view: the diff is still loading`
  - `rendered view: not a text file`
  - `rendered view: the file is too large`  (binary/tooLarge → "not a text file"; `v.truncated` or a side > `markdown.MaxInput` → "too large")
- Screen text (i18n keys): header `rendered: %s`, `change %d/%d` and `rows %d–%d/%d` (existing keys), fold line `⋯ %d unchanged rows`, hint
  `[tab] one column / two columns  [m] marks  [f] changes only  [n/p] change  [esc] back`.

- [ ] **Step 1: failing tests** (`md_diff_test.go`; helper `mdLayerFor(t, old, new string, w, h int) (Model, *mdDiffLayer)` builds rows with `textdiff.Compare`, a `diffViewWith` titled `spec.md`, pushes it, sizes the model, calls `openMdDiff`):
  - `TestMdDiffOpensOnlyForMarkdown`: title `a.go` → reason `rendered view: markdown files only`, no layer.
  - `TestMdDiffRewrapIsNoChange`: old one-line paragraph, new the same words on three lines → `nChanges == 0`.
  - `TestMdDiffChangeCount`: one bullet edited + one paragraph added → 2 changes.
  - `TestMdDiffRowsFitFrame`: for w in {40, 100, 200, 300} and both layouts, every `ansi.Strip` line of `render` has `lipgloss.Width == w` and there are exactly h lines; at w=300 with reading width 120 each column's text is ≤ 120 (a 200-rune paragraph wraps at ≤ 120).
  - `TestMdDiffWideTableClipped`: a 150-column table at w=100 → no line wider than 100, both layouts.
  - `TestMdDiffAddedAndDeletedFile`: old empty / new empty → opens; one change; no panic.
  - `TestMdDiffCRLF`: rows carrying `"text\r"` → no `\r` in the rendered output.
  - `TestMdDiffFold`: 40 unchanged paragraphs + one change, `f` → a line containing `unchanged rows`, fewer rows than unfolded; `f` again restores.
  - `TestMdDiffNextPrevChange`: three changes; `n` `n` → header shows `change 3/3`, offset moved so the change is visible; `p` → `2/3`; `n` at the last and `p` at the first stay put.
  - `TestMdDiffOneColumnOrder`: a changed bullet → in one column the `- ` old row is directly above the `+ ` new row.
  - `TestMdDiffMarksOffThenOn`: two columns: no add/del background before `m`, present after (compare styled output).
  - `TestMdDiffResizeKeepsChange`: open at 200, `n`, shrink to 80 → offset within bounds and the focused change's first row is on screen.
  - `TestMdDiffEscRestoresDiff`: `esc` → top layer is the `*diffView`, its `offset`/`curLine` unchanged; `M` closes too.
  - `TestMdDiffStackPicksCursorFile`: a two-file stack (`a.go`, `b.md`), cursor in `b.md` → the layer's title is `b.md`; cursor in `a.go` → refusal.
- [ ] **Step 2:** `go test ./internal/tui -run MdDiff` → FAIL.
- [ ] **Step 3:** rework the prototype:
  - drop `softBreaks`; parse with `ParseWith(…, Options{SoftBreaks: true})`;
  - strip a trailing `\r` when rebuilding the texts;
  - keep `res.Blocks`; map each change to its first DISPLAY row (per layout, after folding) for `n`/`p` and the header; `cur` is the focused change;
  - `n`/`p` scroll so the change's first row sits three rows under the header (clamped);
  - the header: `rendered: <path>  <context>` left, `change X/N  rows a–b/n` right (the diff view's own arithmetic); no prototype readout;
  - on a width change keep `cur` in view;
  - all prose through `i18n.T`.
- [ ] **Step 4:** `go test ./internal/tui -run MdDiff` → PASS.
- [ ] **Step 5:** commit `feat(tui): the rendered markdown diff view`.

### Task 4: Wiring — key, menu, help, wheel, memory, translations

**Files:**
- Modify: `internal/tui/diff_view.go` (the `M` case), `internal/tui/action_menu.go` (a diff-menu row), `internal/tui/help.go` (Diff view section + a "Rendered markdown diff" section), `internal/tui/mouse.go` (wheel → `scroll`), `internal/tui/layer_stack.go` (already lists `*mdDiffLayer`), the four bundles under `internal/i18n/`
- Test: `internal/tui/md_diff_wiring_test.go`; extend `diff_menu_parity_test.go`

**Interfaces:**
- Consumes: `openMdDiff`, `scroll`, `promptstate.MdDiff`.
- Menu row label (i18n): `Rendered markdown` — offered only when `mdDiffSource` is a markdown file; runs the same `openMdDiff` as the key.
- Help rows (i18n): Diff view — `M`: `a markdown file rendered: the old and the new version, changes marked (tab: two columns / one column)`; the view's own section lists tab, m, f, n/p, scrolling, esc.
- The layer reads `m.promptStore.MdDiff()` when it opens (nil store = zero value) and calls `SetMdDiff` after `tab`/`m`/`f`; a write error is ignored (UX memory is best-effort).

- [ ] **Step 1: failing tests:** `M` on a markdown diff pushes the layer; on `a.go` sets `diffNotice`; the `.` menu of a markdown diff holds the row and running it opens the layer (single + stacked, via the parity test); wheel down moves `offset` by the diff view's wheel step; `tab` then reopening (with `tempPromptStore`) opens in one column; help text for the Diff view contains `M`.
- [ ] **Step 2:** run → FAIL. **Step 3:** implement; add every new key to ja/ko/zh/ru. **Step 4:** `go test ./internal/tui ./internal/i18n` → PASS (the AST gates included).
- [ ] **Step 5:** commit `feat(tui): M opens the rendered markdown diff (help, menu, wheel, remembered layout)`.

### Task 5: e2e screens + docs

**Files:**
- Create: `e2e/scenarios/tui_md_rendered_diff.toml` + `.screens` (skill `writing-e2e-scenarios`)
- Modify: `CHANGELOG.md`, `README.md` (diff keys), `docs/CLAUDE-details.md`

- [ ] **Step 1:** scenario: a repo with `spec.md` committed, then edited in the working tree (a re-wrapped paragraph, an edited bullet, an added paragraph, a changed table cell); `[tui]` steps: open the file's diff, `M` (golden: two columns), `tab` (golden: one column), `f` (golden: folded), `esc` (golden: the diff).
- [ ] **Step 2:** `go test ./e2e -run 'TestScenarios/tui_md_rendered_diff' -update`, read the four screens, then run without `-update` → PASS.
- [ ] **Step 3:** docs. **Step 4:** commit `test(e2e)+docs: rendered markdown diff`.

### Task 6: Gate, live check, review

- [ ] **Step 1:** `go build -o bin/gg ./cmd/gg`; drive it with `./tui-capture.sh` at 100 and 200 columns on the scratch repo; read the screens.
- [ ] **Step 2:** `./test.sh race > <log> 2>&1`; read the verdict in a separate call ("all green").
- [ ] **Step 3:** a read-only whole-branch review subagent on the most capable model; fix what it finds, re-run the gate.
- [ ] **Step 4:** ask the user to merge.
