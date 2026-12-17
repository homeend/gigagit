# Branch marks (gg web) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task (this repo forbids implementer subagents). Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** the sidebar's Branches list in gg web marks, pairs and deletes branches as the terminal does.

**Architecture:** The engine op `DeleteBranches` (merged 397248e8) gets a wire name in its own file. A new `branchmarks.js` holds the rules as pure functions over an ordered list of names, `state.bmarks`; `sidebar.js` paints it and owns clicks and menus; `panefocus.js` hands the sidebar's keys over first.

**Tech Stack:** Go 1.26, plain ES modules (no bundler), node for pure-JS tests, Playwright from the scratchpad for browser checks.

**Spec:** `docs/superpowers/specs/2026-12-16-branch-marks-design.md`, "Step 2: gg web" and the rules of step 1 it refers to.

## Global Constraints

- `internal/web` is a domain-only frontend; the op runs through the existing op transport.
- Marks are bare branch names of the repository on screen, in marking order; the first marked is the source of the pair menu.
- Marked rows show `◆` (`◉` already means "in the commit view"). The mark is a span, never a class on the `li`: `panefocus.js` `rowKey` includes the class and would lose the cursor.
- A plain click, the single delete, and the pair menu's rows and wording do not change.
- With 2+ marks the right-click menu holds only the marked actions, wherever in the branches list the click lands.
- The first option of a destructive question is the safe one; `esc` never destroys.
- New Go tests call `t.Parallel()`. Probe servers run with scratch `XDG_STATE_HOME`/`XDG_CONFIG_HOME`. Commits end with the session's Co-Authored-By trailer.

## Review Focus

- shift+click: the press moves the sidebar cursor before the click arrives, so the run must start from the cursor as it was before the press (Task 3).
- 40 marked branches: the dialog's buttons stay on screen and the names scroll, with the keyboard too (Task 2).
- Marks hidden by a search or a branch filter: still counted, still named in the question, still deleted (Tasks 3, 5).
- A switch to another repository of a workspace, or a branch deleted elsewhere while marked: no mark survives to hit a same-named branch (Task 3).
- `esc` on "not fully merged": keeps the branches (Task 1 on the wire, Task 5 in the browser).

---

### Task 1: The op on the wire

**Files:** Create `internal/web/op_delete_branches.go`, `internal/web/opdeletebranches_test.go`; modify `internal/web/ophttp.go` (the comment listing ops), `internal/web/modalescjs_test.go`.

**Interfaces:**
- Consumes: `engine.DeleteBranches{Names []string}`; decisions `delete-branches` (`abort`, `delete`) and `branches-unmerged` (`keep`, `force-delete`).
- Produces: `POST /api/op {"op":"delete-branches","branches":["a","b"]}`; new field `Branches []string` with tag `json:"branches"` on `opStartRequest`.

- [ ] **Step 1: Write the failing tests** (helpers `newRepoDir`, `serve`, `startOpBody`, `waitDecision`, `readSSE`)
  - `TestOpHTTPDeleteBranchesUnmergedForce`: `a` merged, `x` and `y` unmerged; answer `delete`, then `force-delete`. Pending ids are `delete-branches`, then `branches-unmerged`; all three are gone; summary `deleted 3 branches`.
  - `TestOpHTTPDeleteBranchesKeep`: same setup, answer `keep`: only `a` is gone, done has `changed == true`.
  - `TestOpHTTPDeleteBranchesAbort`: all exist, `changed == false`.
  - `TestOpHTTPDeleteBranchesOnlyLocalBranches`: `["a","v1","origin/main"]`, with `v1` a tag and `origin/main` a remote ref: only `a` goes, the tag and the remote ref remain, the summary contains `no such branch: v1, origin/main`.
  - `TestOpHTTPDeleteBranchesBadNames`: no `branches`, `[]`, `[""]`, `["a","--force"]` → 400 and `a` still exists.
  - Add `{"keep","force-delete"} → "keep"` to `TestModalEscapeOptionJS` (already true; it pins the rule).
- [ ] **Step 2:** `rtk proxy go test ./internal/web -run 'DeleteBranches|ModalEscape'` → the new HTTP tests FAIL (unknown op).
- [ ] **Step 3: Implement** `buildDeleteBranches`, registered with `RegisterOp("delete-branches", …)`. It refuses an empty list and any name that is empty or fails `isGitArgSafe` with 400. Existence is the engine's check: it looks every name up in a fresh local branch list, never passes another name to git, and reports it, so one branch deleted meanwhile does not block the rest.
- [ ] **Step 4:** same command → PASS.
- [ ] **Step 5:** Commit `feat(web): delete several branches in one op`.

### Task 2: A long question scrolls

**Files:** Modify `internal/web/static/style.css` (`#modal-box`, `#modal-prompt`), `internal/web/static/ops.js` (`showModal`); test `internal/web/modalescjs_test.go`.

**Interfaces:**
- Produces: pure `modalScroll(key, page) number` in the guarded modal section: `PageDown` → `page`, `PageUp` → `-page`, any other key → `0`.

- [ ] **Step 1:** Write `TestModalScrollJS`: `modalScroll` for `PageDown`, `PageUp`, `Enter` with page 100 → `100 -100 0`. Run `rtk proxy go test ./internal/web -run ModalScroll` → FAIL.
- [ ] **Step 2: Implement.** A text prompt (not `.wide`) gets `max-height: 60vh; overflow-y: auto; overflow-wrap: anywhere`, and starts at the top each time; `showModal`'s `onKey` scrolls it by its own height less one line. ←/→, tab, enter and esc keep their meaning.
- [ ] **Step 3:** same command → PASS. **Step 4:** Commit `feat(web): a long question scrolls inside its dialog`.

### Task 3: Marks, their life and the mouse

**Files:** Create `internal/web/static/branchmarks.js`, `internal/web/branchmarksjs_test.go`; modify `core.js` (state), `sidebar.js`, `ops.js` (`softSwitch`), `panefocus.js`, `style.css`.

**Interfaces:**
- Produces, pure (guarded section, tested under node):
  - `toggleBMark(marks, name) string[]`: a new array, the name removed or appended.
  - `pruneBMarks(marks, branches) string[]`: drops names not in `branches[].name`.
  - `branchRun(names, from, to) string[]`: the names between the two inclusive, ordered from `from` to `to`; `[to]` when `from` is not in `names`.
  - `addBMarks(marks, names) string[]`: appends the missing ones in order.
  - `spaceBMark(marks, name) {marks, pair, refused}`: the spec's `space` rows; `pair` is `[first, second]` or `null`.
- Produces: `state.bmarks = []`; `sidebar.js` `setBranchMarks(marks)` (stores, repaints); `panefocus.js` `sideRowBeforePress()`, the cursor's row as the last press found it.

- [ ] **Step 1: Write the failing tests**
  - `TestBranchMarksRulesJS`: toggle on and off keeps order and does not change its input; prune; a run downwards, upwards and from an absent anchor; `spaceBMark` with 0, 1, 2 marks, on a marked name, and as a refused third.
  - `TestBranchMarksWiring` (source pins, as `TestPaneFocusWiring`): both places that assign `state.branches` from `/api/branches` prune; `softSwitch` clears `state.bmarks` when crossing; `focusFromPointer` records the row before `setSideRow`.
- [ ] **Step 2:** `rtk proxy go test ./internal/web -run BranchMarks` → FAIL.
- [ ] **Step 3: Implement.**
  - Paint: `◆` in its own span before the name, live repository's rows only; take its 2 columns off the path budget as `scopeMark` does.
  - Click: ctrl/cmd toggles; shift marks the run from `sideRowBeforePress()` to the clicked branch over the rows on screen (`li[data-n]` of the live repository, so filtered rows stay out); neither navigates, selects text or clears the landing mark. A modified click on a session, review, overview, detached or heading row does nothing.
  - Workspace: on another member's row, with marks → `marks stay within one repository`; without → switch to that member and mark there (`actOnRow`).
  - Line after a change: `◆ marked: feat/a`, or `◆ 3 branches marked`.
- [ ] **Step 4:** whole `./internal/web` package → PASS. **Step 5:** Commit `feat(web): mark branches with ctrl+click and shift+click`.

### Task 4: The menu and the keys

**Files:** Modify `sidebar.js`, `panefocus.js`, `ops.js` (`startOp` takes an optional `onDone(ev)` that runs in addition to the generic handling); test `branchmarksjs_test.go`.

**Interfaces:**
- Consumes: Task 3's functions, Task 1's op, `showBranchPairMenu(src, dst, x, y)`.
- Produces: `panefocus.js` `onBranchRowKey(fn)`; `sideKey` offers `fn(e, row)` every unmodified or shift+arrow key while the cursor is in the branches section, and stops when it returns true. Pure `markedMenu(marks) {label, id, danger}[]`.

- [ ] **Step 1: Write the failing tests**
  - `TestMarkedMenuJS`: 3 marks → `delete 3 marked branches…` (danger), `unmark all branches`; 2 marks → also `merge, rebase, compare A and B…` with the first marked as A; 0 or 1 → empty.
  - Wiring pins: `sideKey` asks the branch handler before `SIDE_DEAD` and before `Escape` leaves the sidebar; the contextmenu handler checks for 2+ marks before any row kind.
- [ ] **Step 2:** `rtk proxy go test ./internal/web -run 'MarkedMenu|BranchMarks'` → FAIL.
- [ ] **Step 3: Implement.**
  - Menu with 0 or 1 marked: today's, plus `mark this branch (ctrl+click)` / `unmark this branch`, and `unmark all branches` when the one mark is on another row.
  - Keys on a branch row: `space` per `spaceBMark` (pair → the pair menu at the row; a third is refused with the terminal's text), `m` toggles, `shift+↑/↓` marks the run and moves, passing over sub-rows and stopping at the repository's edge. `esc` unmarks all first; with no marks it leaves the sidebar as today. `d` with 2+ marks deletes them; with fewer it does nothing, as today.
  - Marks clear when a pair row runs an op and when a delete reports `changed`; a cancelled question and a closed menu keep them. No key or delete acts while an op runs.
  - `registerHelp` rows for the mouse gestures and the keys; add the keys to the sidebar's footer hint if it has one.
- [ ] **Step 4:** whole package → PASS. **Step 5:** Commit `feat(web): the marked-branches menu and the sidebar's mark keys`.

### Task 5: Browser check, docs, gate

**Files:** Modify `CHANGELOG.md`, `README.md`, `docs/CLAUDE-details.md`; the parity document is updated after the merge, as it asks.

- [ ] **Step 1: Real browser**, Chromium and Firefox, on a fixture repository and a two-repository workspace, with real clicks and keys and git read after each. Each line is one check:
  - ctrl+click two, right-click, pair menu, merge: the first is merged into the second.
  - `space`, `space`, `esc`: both stay marked; `space` on a third is refused.
  - shift+click up and down; shift+↓ across a session sub-row; text is not selected.
  - mark 3 (1 merged, 2 unmerged), hide one with the search, delete, `esc` on the second question: the merged one is gone, the two remain.
  - the same with force-delete: all gone and restorable from previous versions.
  - 40 marks in a 600px-high window: both buttons visible, `pgdn` reaches the last name.
  - workspace: refusal on the other repository; a switch there leaves no marks.
  - plain click, drag and drop, and a right-click with no marks behave as before.
- [ ] **Step 2:** Fix what fails, each with a test first where the fault is testable in Go or node.
- [ ] **Step 3:** Docs; commit `docs: branch marks in gg web`.
- [ ] **Step 4:** Read-only review subagent on the whole branch; one fix pass.
- [ ] **Step 5:** Merge `main` into the branch if it moved; `./test.sh race` to a log, which must say "all green"; build `bin/gg`; ask about the merge.
