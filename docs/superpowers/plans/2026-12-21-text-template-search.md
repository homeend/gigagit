# Text template search Implementation Plan

> **For agentic workers:** executed natively by the session that wrote it (CLAUDE.md: no implementer subagents). Steps use checkbox (`- [ ]`) syntax.

**Goal:** `/` searches the text templates window by title, in the TUI and gg web.

**Architecture:** the window keeps `items` and a selection index INTO `items`;
a query narrows which indexes are shown. Movement walks the shown indexes; a
selection that the query hides snaps to the first shown row. Add/edit/delete/
fill code keeps using `selected()`/`current()` unchanged, guarded so a hidden
selection never acts.

**Spec:** `docs/superpowers/specs/2026-12-21-text-template-search-design.md`

## Global Constraints
- Every user-visible TUI string through `i18n.T` with a literal key present in all four bundles (ja/ko/zh/ru).
- New key advertised in the `?` help row for alt+x and the window's own hint line.
- Match = case-insensitive substring of the title (`strings.ToLower`/`toLowerCase`, query trimmed of nothing — spaces are query text).

## Review Focus
- Typing `n`/`e`/`d`/`j`/`k`/`/` in the prompt is query text, never an action.
- Query matching nothing: enter/e/d do nothing, body pane empty, no panic on `v.items[v.sel]`.
- A save/delete while a filter is locked: the filter clears, saved row selected.
- PgUp/PgDn while typing moves the selection (spec), not the body pane.
- Esc order: typing → cancel query; locked → clear; none → close.

---

### Task 1: TUI filter (`internal/tui/text_templates.go`)

**Files:** Modify `internal/tui/text_templates.go`, `internal/tui/help.go`, `internal/i18n/*.toml` bundles. Test: `internal/tui/text_templates_test.go`.

**Interfaces — produces:** fields `query string`, `typing bool` on `textTemplatesView`; `func (v *textTemplatesView) visible() []int` (indexes into items matching query, all when ""); `moveSel(d)` walks `visible()`; `selected()` returns ok=false when `v.sel` is not in `visible()`.

- [ ] Step 1: tests `TestTextTemplatesSlashFiltersByTitle` (open, `/`, type "rel" → View shows "Release notes", not "Bug report"; `n` typed while typing does not open the form), `TestTextTemplatesSlashEnterLocksEscClears` (enter locks: `e` opens edit for the matched row; esc clears query; second esc closes), `TestTextTemplatesSlashNoMatch` (query "zzz" → "(no matches)", enter does nothing), `TestTextTemplatesSlashEscWhileTyping` (esc cancels query, window stays), `TestTextTemplatesSaveClearsFilter` (textTemplatesDataMsg with selectID clears query).
- [ ] Step 2: run `go test ./internal/tui -run TestTextTemplatesSlash` → FAIL.
- [ ] Step 3: implement; render the prompt line `/<query>` under the title while typing or locked; `(no matches)` row; hints gain `[/] search`; help row mentions `/`. Typing uses `filterMotion(msg, v.moveSel, popupFilterPage)` for arrows/pages, like repo_popup.
- [ ] Step 4: `go test ./internal/tui ./internal/i18n` → PASS (i18n gates).
- [ ] Step 5: commit.

### Task 2: gg web filter (`internal/web/static/texttemplates.js`)

**Files:** Modify `internal/web/static/texttemplates.js`. Test: new `internal/web/texttemplatesjs_test.go` (runPureJS over a guarded pure block).

**Interfaces — produces:** pure `ttVisible(list, q) -> number[]` (indexes whose title lower-case contains q lower-case; all when q is ""), `ttSnap(vis, sel) -> number` (sel if in vis, else vis[0], else sel).

- [ ] Step 1: test `TestTextTemplatesFilterJS` asserting `ttVisible` on ["Release notes","Bug report","release CHECK"] with "rel" → [0,2], "" → [0,1,2], "zz" → []; `ttSnap([0,2],1)` → 0, `ttSnap([0,2],2)` → 2, `ttSnap([],1)` → 1.
- [ ] Step 2: run → FAIL.
- [ ] Step 3: implement: a `<input id="tt-filter">` row shown while `query !== null`; `/` in browse opens it; input event refilters; Enter in it locks (blur, keys back to the list), Escape in it cancels; with a locked query Escape clears it first; list renders only visible rows (data-i stays the items index); `current()` null when sel hidden; `(no matches)`; footer gains `/ search`; reload clears the query.
- [ ] Step 4: `go test ./internal/web -run TextTemplates` → PASS; browser probe (Chromium) of `/`, typing, enter, e, esc, esc.
- [ ] Step 5: commit.

### Task 3: docs + gate
- [ ] CHANGELOG entry; `docs/web-tui-parity.md` if it lists the window; `./test.sh race` → "all green"; build `bin/gg`.
