# Detached-worktree Branches row — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task (this repo: the one session executes, no implementer subagents). Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every non-bare worktree on a detached HEAD has its own row in the Branches tab (TUI) and the sidebar branches list (gg web), carrying its session sub-rows.

**Architecture:** `brEntry` gains a worktree path (`wt`); such an entry has `br == -1` and is never a `model.Branch`, so `backingIndex`/`selectedBranch()` refuse it and no branch operation can start from it. `branchEntries()` prepends one block per detached worktree; `displayIndicesBase` pins the block above the sorted rows. Landing/walk helpers learn the row; keys on it are handled by a small dedicated file. gg web mirrors the row in `sidebar.js` + `walk.js`.

**Tech Stack:** Go 1.26, Bubble Tea TUI (`internal/tui`), embedded SPA (`internal/web/static`), e2e TOML scenarios.

**Spec:** `docs/superpowers/specs/2026-12-14-detached-worktree-row-design.md`

All paths are relative to `/work/gigagit/.claude/worktrees/detached-row`.

## Global Constraints

- The row never reaches git as a branch name: it is not a `model.Branch`.
- Row exists iff the worktree is not bare and `HeldBranch() == ""`.
- Row text: `(detached) <shortWorktreeName(path)>  <Head[:7]>`, plus ` · <op>` when `Worktree.Paused != ""` (the paused words `worktree_marks.go` already has).
- Pinned at the top (under its member heading in a workspace) under every sort mode, in `m.worktrees` order; sub-rows directly under their row.
- A branch-filter slot never hides it; `/` matches row + sub-rows as one unit.
- List key = `model.KeyOf(path)` based, member-qualified; never an empty branch name.
- Refused keys set exactly: `no branch on this row: the worktree is on a detached HEAD`.
- No extra git call per refresh.
- Every user-visible TUI string through `i18n.T`, literal key, in all four bundles (use the `adding-translations` skill). New key advertised in help and footer.
- New tests call `t.Parallel()` unless they touch process-global state (`domain.Sessions()` is process-global: follow what `branch_session_rows_test.go` does).
- TUI half finished (Tasks 1–5) before the web half (Task 6).

## Review Focus

1. Two detached worktrees at once: two rows, distinct keys, cursor restore lands on the right one (Task 1 test).
2. The CURRENT worktree is the detached one (gg started in it): row has `*`, `enter`/`s` behave, `s` says it is already here rather than re-rooting (Task 4 test).
3. A `/` filter or a filter slot active while the row appears/disappears: the cursor is not left out of range (Task 3 test).
4. A workspace: a sleeping member's detached worktree shows under that member's heading and its keys switch member first like any other member row (Task 3 test).
5. A detached worktree whose path no longer exists / has an empty `Head`: row renders without a sha and nothing panics (Task 2 test).

## File Structure

- `internal/tui/worktree_sessions.go` — `brEntry.wt`, `branchEntries()` block.
- `internal/tui/viewstate.go` — `branchList` methods, pin, `backingIndex`.
- `internal/tui/view.go` — `branchRowsFor`, new `detachedRowText`.
- `internal/tui/detached_row.go` (new) — `selectedDetachedWorktree`, `detachedRowIndex`, key handling, menu rows.
- `internal/tui/worktree_view.go`, `worktree_walk.go`, `workspace_tabs.go`, `console.go` — landing and walk order.
- `internal/tui/model.go`, `footer.go`, `help.go`, `action_menu.go` — wiring.
- `internal/tui/detached_row_test.go` (new) — all TUI unit tests of this feature.
- `internal/web/static/sidebar.js`, `walk.js`, `console.js`, style — web row.
- `e2e/scenarios/tui_detached_worktree_row.toml` (new) + golden.

---

### Task 1: The entry, the list type, the pin

**Files:** Modify `internal/tui/worktree_sessions.go`, `internal/tui/viewstate.go`, `internal/tui/view.go`. Test: `internal/tui/detached_row_test.go`.

**Interfaces — Produces:**
- `brEntry.wt string` — the worktree path of a detached row or of a sub-row under one; `""` otherwise. Such entries have `br == -1`.
- `func (e brEntry) detached() bool` — `e.wt != "" && !e.sub()`.
- `func (m Model) detachedWorktrees() []model.Worktree` — non-bare, `HeldBranch() == ""`, in `m.worktrees` order.
- `type pinned interface{ Pinned(i int) bool }` — optional `panelList` capability; `branchList.Pinned(i)` is `ents[i].wt != ""`.

- [ ] **Step 1: Failing tests** (build the Model the way `branch_session_rows_test.go` does; a session is started with its helper):

```go
// the report: detached mid cherry-pick + one running session
func TestDetachedWorktreeListsItsSessions(t *testing.T)
//   m.worktrees = {main on "main", wt Detached Paused:"cherry-pick" Head:"fa4e3f5…"}; one session with Dir = wt path
//   ents := m.branchEntries()
//   ents[0] = {br:-1, wt: wtPath}; ents[1] = {br:-1, wt: wtPath, sess: id}; ents[2].br == index of main

func TestDetachedRowWithoutSessions(t *testing.T)        // one entry, no sub-rows
func TestBareAndRebasingWorktreesGetNoDetachedRow(t *testing.T) // Bare:true → none; Rebasing:"feat" → none, sessions under "feat"
func TestTwoDetachedWorktreesHaveDistinctKeys(t *testing.T)     // listFor(panelBranches).Key(0) != Key(1)
func TestDetachedBlockStaysOnTopUnderEverySort(t *testing.T)    // for each of sortNameAsc/Desc, sortDateAsc/Desc: displayIndices(panelBranches)[0:2] are the row and its sub-row
func TestBranchFilterSlotNeverHidesDetachedRow(t *testing.T)    // a slot hiding everything but HEAD still shows the row
func TestTextFilterMatchesDetachedRowBySubRow(t *testing.T)     // filterQuery = session title → row + sub-row shown
func TestDetachedRowIsNoBranch(t *testing.T)                    // cursor on row: selectedBranch() ok == false; on its sub-row too
```

- [ ] **Step 2:** `go test ./internal/tui -run 'Detached|BareAndRebasing' -count=1` → FAIL (no `wt` field).
- [ ] **Step 3: Implement.**
  - `branchEntries()`: before the branch loop, for each `detachedWorktrees()` entry append `brEntry{br: -1, wt: path}` then one `brEntry{br: -1, wt: path, sess: id}` per session in `byDir[Clean(path)]`. Build `byDir` before it.
  - `branchList`: `Parent` returns `-1` for `wt != ""`; the caller in `displayIndicesBase` skips the verdict when `pi < 0`. `Name`/`Date` zero for these (the pin makes them irrelevant). `Key` for `wt != ""`: `memberKeyPrefix(member) + "\x00wt:" + string(model.KeyOf(wt))` + the `\x00<sess>` suffix. `Haystack` unchanged (a detached row is not `sub()`).
  - Pin: in `displayIndicesBase`, after `sortIndices`, when `l` implements `pinned` do a stable partition (pinned first, original backing order) — only when `mode != sortDefault`.
  - `backingIndex(panelBranches)`: also refuse `ents[u].br < 0`.
  - `branchRowsFor`: `e.detached()` → `m.detachedRowText(e.wt, gutterW)` (Task 2; until then a placeholder `"(detached) " + shortWorktreeName(e.wt)`); never index `rows[-1]`.
- [ ] **Step 4:** the same `go test` → PASS; `go test ./internal/tui -count=1` → PASS (no existing test regresses).
- [ ] **Step 5:** Commit `feat(tui): a Branches row for a worktree on a detached HEAD`.

### Task 2: Row text, gutter, elision

**Files:** Modify `internal/tui/view.go`. Test: `detached_row_test.go`.

**Interfaces — Produces:** `func (m Model) detachedRowText(path string, gutterW int) string`.

- [ ] **Step 1: Failing tests**

```go
func TestDetachedRowText(t *testing.T)
//   Head "fa4e3f56aa…", Paused "cherry-pick" → row ends "(detached) wt-local-providers  fa4e3f5 · cherry-picking"
//   Paused "" → no " · " part;  Head "" → "(detached) wt-local-providers"
func TestDetachedRowGutterMarks(t *testing.T)
//   path == m.currentWorktree → gutter has '*'; markViewedBranch && viewed → ':'; never '◉'
//   names of branch rows and the detached row start in the same column (gutter width shared)
func TestDetachedRowKeepsNameWhenNarrow(t *testing.T)
//   a 30-col panel: the rendered row still contains "(detached)" and an elided worktree name; the sha is what is dropped
```

- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3: Implement** `detachedRowText`. Gutter: same active columns as `branchOnlyRows` (make `branchOnlyRows` return the `active` flags or compute the gutter through one shared helper); the head column is active when ANY branch is head OR the current worktree is detached. Paused word: reuse the helper behind `branchPausedMark` in `worktree_marks.go` (extract a `pausedWord(model.Worktree) string` if it is inlined). Elision: `elidePath` on the worktree name, as-is.
- [ ] **Step 4:** run → PASS. **Step 5:** Commit `feat(tui): the detached row's text and gutter marks`.

### Task 3: Landing, walks, lifetime

**Files:** Modify `internal/tui/worktree_view.go`, `worktree_walk.go`, `workspace_tabs.go`, `console.go`; new `internal/tui/detached_row.go`. Test: `detached_row_test.go`.

**Interfaces — Produces:**
- `func (m Model) detachedRowIndex(path string) (int, bool)` — display row of the live member's detached row for `path`.
- `func (m Model) selectedDetachedWorktree() (model.Worktree, bool)` — the cursor is on a detached row (not a sub-row) of the live member.

- [ ] **Step 1: Failing tests**

```go
func TestWorktreeBranchRowFindsDetachedRow(t *testing.T)   // worktreeBranchRow(wtPath) == (0, true)
func TestSelectWorktreeBranchLandsOnDetachedRow(t *testing.T)
func TestSelectSessionRowUnderDetachedRow(t *testing.T)    // cursor on the sub-row
func TestCursorWorktreeOnDetachedRowAndSubRow(t *testing.T) // cursorWorktree() == (wtPath, true) for both
func TestWorktreeOrderPutsDetachedFirst(t *testing.T)      // worktreeOrder()[0] is the detached worktree's index
func TestDetachedRowGoneWhenBranchReturns(t *testing.T)
//   cursor on the detached row; worktrees reloaded with Branch:"feat" → cursor on "feat" row
//   cursor on its session sub-row → cursor on the same session under "feat"
func TestDetachedRowAppearsUnderActiveFilter(t *testing.T) // filter active, row appears/disappears: sel stays within len(displayIndices)
func TestWorkspaceDetachedRowUnderItsMember(t *testing.T)  // grouped entries: heading, then that member's detached row
```

- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3: Implement.**
  - `worktreeBranchRow`: when `HeldBranch() == ""` and not bare → `detachedRowIndex(path)`.
  - `cursorWorktree` and `workspace_tabs.go:38`: `e.wt != ""` → that path.
  - `worktreeOrder` and `console.go:759`: an entry with `wt != ""` names its worktree directly (match by `model.SamePath`); guard `br < 0` before indexing `m.branches`.
  - Lifetime: find where a worktrees reload restores the Branches cursor (by `Key`); when the old key was a `wt:` key that no longer exists, re-aim at `worktreeBranchRow(path)` or, for a sub-row, `selectSessionRow(id)` without changing the shown tab. Clamp `sel` as the existing restore does.
- [ ] **Step 4:** run → PASS; `go test ./internal/tui -run 'Walk|Worktree|Session|Workspace' -count=1` → PASS.
- [ ] **Step 5:** Commit `feat(tui): walks and the cursor land on the detached row`.

### Task 4: Keys, menu, footer, help

**Files:** Modify `internal/tui/detached_row.go`, `model.go`, `footer.go`, `help.go`, `action_menu.go`, `internal/i18n` bundles. Test: `detached_row_test.go`.

**Interfaces — Consumes:** `selectedDetachedWorktree()` (Task 3), `guardedReRoot(path, true, true)`, the commits jump behind `commitGotoTipRow` (`commit_scope.go:312`).
**Produces:** `func (m Model) detachedRowKey(key string) (tea.Model, tea.Cmd, bool)` — handled is true only when the cursor is on a detached row with focus on Branches; `func (m Model) detachedRowActions() []actionRow`.

- [ ] **Step 1: Failing tests**

```go
func TestDetachedRowEnterJumpsToItsHead(t *testing.T)   // same effect as commitGotoTipRow's run with hash = w.Head
func TestDetachedRowSwitchGoesToWorktree(t *testing.T)   // "s" and "ctrl+s" → the guardedReRoot path for wtPath
func TestDetachedRowSwitchWhenAlreadyThere(t *testing.T) // row is the current worktree → status i18n.T("already in this worktree"), no cmd
func TestDetachedRowRefusesBranchKeys(t *testing.T)
//   for each of "b","B","w","W","d","m","ctrl+g","P": model unchanged except
//   statusMsg == i18n.T("no branch on this row: the worktree is on a detached HEAD"); no modal, no popup, no op
func TestDetachedRowMenu(t *testing.T)                   // availableActions: exactly "Go to worktree" and "Show commits" as row-scoped rows (copy rows aside)
func TestDetachedRowFooterAndHelp(t *testing.T)          // footer shows "[s]witch" and "[enter] tip" on the row; help has the new line
func TestSessionSubRowUnderDetachedRowKeepsItsKeys(t *testing.T) // enter on the sub-row opens the console, not the row's action
```

- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3: Implement.** Call `detachedRowKey` in `model.go` at the top of the base-panel key switch, after the session-sub-row checks and before the per-key cases. The refused set is the list of Branches keys whose availability predicate calls `selectedBranch()` (collect from `avail.go` + `commit_scope.go`; a key not in that set falls through untouched). Check with the list the first time: does `P`/`p` on Branches act on the selected branch (`branch_pull.go`, `branch_push.go`)? Include exactly those that do. Footer: two bindings with `id: ""` gated on `selectedDetachedWorktree()`. Help: one `r("", …)` line in the Branches section. Translate every new key in ja/ko/zh/ru.
- [ ] **Step 4:** run → PASS; `go test ./internal/tui ./internal/i18n -count=1` → PASS (AST gates).
- [ ] **Step 5:** Commit `feat(tui): keys, menu and help of the detached row`.

### Task 5: e2e golden + headless look

**Files:** Create `e2e/scenarios/tui_detached_worktree_row.toml` (+ golden). Use the `writing-e2e-scenarios` skill.

- [ ] **Step 1:** Scenario: repo with `main` and a linked worktree; in the worktree `git checkout --detach` then a conflicting `git cherry-pick`; `[tui]` step opens the Branches tab. Golden shows `(detached) <name>  <sha> · cherry-picking` on top. (Sessions cannot run in e2e: the unit tests cover the sub-rows.)
- [ ] **Step 2:** `go test ./e2e -run 'Scenarios/tui_detached_worktree_row' -update` then read the golden; rerun without `-update` → PASS.
- [ ] **Step 3:** Build `bin/gg`; with `./tui-capture.sh` (skill `driving-tui-headless`) open a real repo in that state with a terminal session started in the detached worktree; confirm row + sub-row on screen, `alt+w` lands on it, `d` shows the status. Compare with the report screenshots.
- [ ] **Step 4:** Commit `test(e2e): the detached worktree row`.

### Task 6: gg web

**Files:** Modify `internal/web/static/sidebar.js`, `walk.js`, `console.js`, the stylesheet that styles `#branches-list` rows; the JS test file(s) that cover `walk.js` and the branches list (`internal/web/*js_test.go`). Read `memory/web.md` first.

**Interfaces — Produces (walk.js):** `detachedWorktrees(worktrees)` — non-bare, `heldBranch(w) === ""`; `detachedLabel(w)` — the TUI row text.

- [ ] **Step 1: Failing JS tests:** `detachedWorktrees` (bare / rebasing / plain detached); `branchesWalkOrder` puts detached worktrees first in list order; `worktreeBranch`-based landing resolves a detached path to its row.
- [ ] **Step 2:** run that test file → FAIL.
- [ ] **Step 3: Implement.** `renderBranches`: before the sorted branch rows (per group in a workspace) emit `<li class="bdet…" data-wt="<path>">` + `sessionSubRows(path, cols, true)`; no `data-n`, not draggable (so the branch menu and drops skip it, like `.brev`). Not filtered by `b.hidden`; a sidebar search matches label or sub-row text. Click and context menu: Go to worktree (the action a click on a held branch's worktree uses in `ops.js:187`), Show commits. Landing mark: `landedClass` for a new kind `"wt"`. `wtOrder`: feed `data-wt` rows into the order.
- [ ] **Step 4:** tests → PASS; `go test ./internal/web -count=1` → PASS.
- [ ] **Step 5:** Browser check (recipe in `memory/web.md`): the same repo as Task 5 in `gg web`; screenshot the sidebar next to the TUI capture — same row, same place, sub-rows under it; click goes to the worktree; alt+w mark lands on it; with a filter slot active the row stays. Check Chromium and Firefox.
- [ ] **Step 6:** Commit `feat(web): the detached worktree row in the sidebar's branches`.

### Task 7: Docs, gate, review

- [ ] `CHANGELOG.md`, `README.md` (Branches tab), `docs/CLAUDE-details.md` (Branches entries). Commit.
- [ ] `./test.sh race > <scratchpad>/race.log 2>&1`; read the verdict in a separate call: green only on "all green".
- [ ] Whole-branch read-only review by a fresh subagent on the most capable model; fix findings; rerun the gate.
- [ ] Build `bin/gg`, report its absolute path, ask about the merge.
