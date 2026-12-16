# Branch marks (terminal UI) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task (this repo forbids implementer subagents). Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `space` pairs, `m` collects and `d` deletes the marked branches on the TUI's Branches tab, as on Commits.

**Architecture:** A new engine op `DeleteBranches` asks at most two questions for any number of branches. In the TUI one ordered list of marked branch names replaces the single `m.mark`; keys, menu, footer and the pair popup all read it. gg web (spec step 2) gets its own plan after this merges.

**Tech Stack:** Go 1.26, Bubble Tea, real git in tests, TOML e2e scenarios.

**Spec:** `docs/superpowers/specs/2026-12-16-branch-marks-design.md`

## Global Constraints

- No git verb or `internal/git` import in `internal/tui`; ops run through `startOp`.
- Every user-visible TUI string is an `i18n.T` literal present in ja, ko, zh and ru; engine formats too. Decision ids and option values stay English.
- In a destructive question the first option is the safe one; `esc` never destroys.
- Marked branches keep the `◆` prefix.
- The single `DeleteBranch` op, its ids and option order do not change.
- New tests call `t.Parallel()` unless they touch process-global state. Commit messages end with the session's Co-Authored-By trailer.

## Review Focus

- A branch list taller than the terminal in the confirmation: options and footer stay on screen and the list scrolls (Task 2).
- `esc` on the unmerged question: keeps the branches, although `keep` is the first option (Task 2).
- `space`/`m` in the second member of a workspace, whose row keys are prefixed: the pair menu and the delete get the bare branch name (Task 4).
- A marked branch deleted outside gg between marking and `d`: the rest are still deleted, the missing one is reported (Task 1).
- `d` pressed with marks while the cursor is on a row that is not a branch: the marked branches are the target (Task 5).

---

### Task 1: Engine op `DeleteBranches`

**Files:**
- Create: `internal/engine/delete_branches.go`
- Test: `internal/engine/delete_branches_test.go`

**Interfaces:**
- Produces: `type DeleteBranches struct{ Names []string }`, `LockMode() = repogate.RefWrite`; constants `DeleteBranchesDecisionID = "delete-branches"` (options `abort`, `delete`) and `BranchesUnmergedDecisionID = "branches-unmerged"` (options `keep`, `force-delete`).

- [ ] **Step 1: Write the failing tests** (helpers `newRepo`, `gitIn`, `unmergedBranch`, `branchExists` exist). A recording decider `askLog` stores each request and answers from a map.

| Test | Setup | Assert |
|---|---|---|
| `TestDeleteBranchesMerged` | `a`, `b` merged; delete | both gone; asked ids == `["delete-branches"]`; `Summary == "deleted 2 branches"` |
| `…UnmergedAskedOnce` | `a` merged; `x`, `y` unmerged; delete, force-delete | all gone; ids == `["delete-branches","branches-unmerged"]`; second prompt contains `x` and `y`, not `a` as a list line |
| `…UnmergedKept` | same; keep | `a` gone, `x` `y` exist; `Changed`; summary `deleted 1 branch; kept x, y (not fully merged)` |
| `…SkipsCheckedOut` | `main` is HEAD, `wt` checked out in a second worktree, `a` free | only `a` gone; first prompt names `main` and `wt` under the skipped heading; summary ends `; skipped main, wt (checked out)` |
| `…SkipsRebaseHeld` | worktree stopped in a conflicting rebase of `r` | `r` exists, reported as skipped |
| `…NothingToDelete` | only `main` | error contains `checked out`; nothing asked |
| `…MissingReported` | `a` and `ghost` (never created) | `a` gone; summary contains `; not deleted: ghost` |
| `…OneFailureGoesOn` | `.git/refs/heads/b.lock` file present; `a`, `b`, `c`; force-delete | `a`, `c` gone, `b` exists, `Changed`, summary contains `; not deleted: b` |
| `…Abort` | abort | all exist, `Changed == false`, summary `cancelled` |
| `…UnmergedDeciderError` | decider errors at the second question | returns that error AND a result with `Changed == true` |
| `…Restorable` | versions enabled as in the existing delete-branch snapshot test | a `delete-branch` version ref exists for every deleted branch |
| `…DuplicatesAndEmpty` | `["a","a",""]` → `a` deleted once; `nil` → error `delete branches: no branches named` |

Options order is asserted exactly in `Merged` and `UnmergedAskedOnce`.

- [ ] **Step 2:** `rtk proxy go test ./internal/engine -run TestDeleteBranches` → FAIL, undefined `DeleteBranches`.
- [ ] **Step 3: Implement.** Order: dedupe; one `Worktrees` read (+ `CurrentBranch`) → skipped via `HeldBranch()`; one `Branches` read → missing; stop if no targets; confirm; per target `snapshotBranchTip(…, "delete-branch", "", "")`, `Progress{Step: "deleting branch", Detail: name}`, safe delete; refused ones collected (a refusal means unmerged, as in `DeleteBranch`); one question; forced delete, whose failure joins the missing names under "not deleted". Check `ctx.Err()` after each delete, so a cancel is not read as "unmerged". `Done` only on success.

  Prompts, one name per line:
  `"Delete %d branches?\n\n%s"`; with skips `"Delete %d branches?\n\n%s\n\nSkipped, checked out in a worktree:\n%s"`; `"%d branches are not fully merged; force-delete discards their unmerged commits.\n\n%s"`. Each has its own singular format (`"Delete 1 branch?…"`, `"1 branch is not fully merged; force-delete discards its unmerged commits.…"`).
  Summary built with `WithSummary` + `AppendSummary`: `deleted %d branches` / `deleted 1 branch` / `no branch deleted`, `; kept %s (not fully merged)`, `; skipped %s (checked out)`, `; not deleted: %s`.
- [ ] **Step 4:** same command → PASS.
- [ ] **Step 5:** Commit `feat(engine): delete several branches with one confirmation`.

### Task 2: TUI plumbing for the op's questions

**Files:**
- Modify: `internal/tui/model.go` (`abortOption`, modal keys), `internal/tui/op.go` (`decisionState.scroll int`), `internal/tui/view.go` (`renderModal`), `internal/tui/source.go`, `internal/i18n` bundles
- Test: `internal/tui/modal_scroll_test.go`

**Interfaces:**
- Consumes: Task 1's op and ids.
- Produces: a modal any long prompt can use; `opAffectedSources(engine.DeleteBranches{})` equal to `DeleteBranch`'s.

- [ ] **Step 1: Write the failing tests**
  - `TestEscKeepsWhenKeepIsFirst`: `abortOption([]string{"keep","force-delete"}) == "keep"`; `{"force-delete","keep"}` → `"keep"`; `{"keep","abort"}` → `"abort"`.
  - `TestLongModalPromptScrolls`: 80x24, 60 names, options `abort`/`delete`. Rendered height ≤ 24; both options, the footer and `[pgup/pgdn] scroll` visible; the first name visible and the last not; after enough `pgdown` the last name visible; `pgup` never goes above 0.
  - `TestShortModalUnchanged`: no scroll hint for a three-line prompt.
  - `TestDeleteBranchesSources`: equals the result for `engine.DeleteBranch{}`.
- [ ] **Step 2:** `rtk proxy go test ./internal/tui -run 'TestEscKeeps|ModalPrompt|ShortModal|DeleteBranchesSources'` → FAIL.
- [ ] **Step 3: Implement.** Only prompt lines scroll, clamped where they are drawn and where the key is handled (one helper `modalPromptWindow(total int) int` returns the visible prompt rows). `pgup`/`pgdown` move by that many rows; up/down keep choosing the option.
- [ ] **Step 4:** Add every Task 1 and Task 2 string to the four bundles (skill `adding-translations`); `rtk proxy go test ./internal/tui ./internal/i18n` → PASS.
- [ ] **Step 5:** Commit `feat(tui): a long question scrolls, esc keeps`.

### Task 3: The ordered mark set replaces `m.mark`

Behaviour after this task: `m` only toggles; the pair popup opens from `space` (both in this task, so the pair menu is never unreachable).

**Files:**
- Create: `internal/tui/branch_marks.go` (state and key handlers)
- Modify: `internal/tui/mark.go`, `model.go` (field, `pairOpsMsg`, `esc`, space dispatch, reRoot, the two `m.branches =` sites), `worktree_view.go:443`, `avail.go`, `pairop_popup.go`, `symmetric_popup.go`, `repo_view.go`, `view.go`
- Test: `internal/tui/branch_marks_test.go`; update the tests that use `m.mark`/`pressPair`

**Interfaces:**
- Produces, on `Model`: field `branchMarks []string` (bare names, marking order, never edited in place: the Model is copied by value);
  `markableBranch() (string, bool)` (the cursor's branch in the live repository; false on heading, session, review, overview and detached rows);
  `branchMarked(name string) bool`; `toggleBranchMark(name string) Model`; `pruneBranchMarks() Model`;
  `handleBranchSpaceKey() (tea.Model, tea.Cmd)`; `openBranchPair(marked, selected string) (tea.Model, tea.Cmd)`.
- Removed: `markState`, `m.mark`, `markAlive`, `markDisplayIndex`, `markOnFocusedPanel`, `cursorOnMark`.

- [ ] **Step 1: Write the failing tests** (base `markModel()`: main, feat/a, feat/b)
  - `TestBranchSpaceMarksThenPairs`: space on `feat/a`, space on `main`, run the probe → popup `marked=="feat/a"`, `selected=="main"`, `branchMarks == [feat/a main]`.
  - `TestBranchSpaceUnmarks`; `TestBranchSpaceThirdRefused`: marks stay 2, no popup, status `2 branches already marked — space a marked one to unmark, esc to unmark all`.
  - `TestBranchMThenSpacePairs`: `m` on `feat/b`, space on `main` → popup `feat/b`, `main`.
  - `TestBranchMNeverPairs`: three `m` → three marks in order, no popup, no cmd; a second `m` on one removes only it.
  - `TestBranchPairEscKeepsBoth`; `TestBranchPairRunClears`.
  - `TestBranchEscClearsOnlyWhenFocused`: esc on Files keeps the marks, on Branches clears all.
  - `TestBranchMarksPruned`: a branches reload without `feat/a` drops its mark; a later reload with it again leaves it unmarked.
  - `TestBranchMarksSurviveSortAndFilter`: `◆` is on the right row; a mark hidden by `/` stays.
  - `TestBranchMarkNotOnSubRows`: space and `m` on a session sub-row change nothing.
  - `TestPairProbeStaleAfterUnmark`: a probe answer for a pair no longer both marked opens nothing.
  - Status line: `◆ marked: feat/a` for one, `◆ 3 branches marked` for three.
- [ ] **Step 2:** `rtk proxy go test ./internal/tui -run 'TestBranch|TestPair'` → FAIL to compile.
- [ ] **Step 3: Implement.** `handleMarkKey`'s Branches arm becomes `toggleBranchMark`; its probe/popup half moves to `openBranchPair`. Gate both keys on `opsIdle()`. `pairOpsMsg` accepts only when both names are still marked.
- [ ] **Step 4:** whole `./internal/tui` package → PASS after moving old pairing tests from `m` to space. Delete a test only when its subject is gone.
- [ ] **Step 5:** Commit `feat(tui): space pairs branches, m marks any number`.

### Task 4: Runs, workspace rows, detached rows

**Files:**
- Modify: `internal/tui/branch_marks.go`, `model.go` (`shift+up/down`, dispatch order), `workspace_tabs.go`, `detached_row.go`
- Test: `branch_marks_test.go`, `workspace_tabs_test.go`, `detached_row_test.go`

**Interfaces:**
- Produces: `growBranchMarks(delta int) Model`.

- [ ] **Step 1: Write the failing tests**
  - `TestBranchShiftMarksRun`: shift+down twice from the first branch marks three in order; a session sub-row between two branches is passed over and not marked; at the last branch nothing moves.
  - `TestSpaceOnOtherMemberSwitches`: no marks → the member becomes live and its branch is marked by its bare name (no `"\x00"`).
  - `TestMarkKeysRefusedAcrossMembers`: with a mark in the live member, space, `m` and shift+down reaching another member's row leave marks and live member unchanged; status `marks stay within one repository`.
  - `TestPairInSecondMemberUsesBareNames`: both popup names are bare.
  - `TestSpaceOnDetachedRow`: status `no branch on this row: the worktree is on a detached HEAD`.
- [ ] **Step 2:** run them → FAIL.
- [ ] **Step 3: Implement.** Branches' space runs `switchForCursorRow` and `detachedRowKey` first (add space to both key lists). Arrow runs stop at the live member's edge with the refusal message.
- [ ] **Step 4:** package → PASS. **Step 5:** Commit `feat(tui): branch marks in runs, workspaces and detached rows`.

### Task 5: Delete and the `.` menu

**Files:**
- Modify: `internal/tui/branch_marks.go`, `action_menu.go` (early return beside `workingReviewRowMenu`; labels), `avail.go`, `footer.go`, `help.go`, `model.go` (`d`, `opFinishedMsg`), bundles
- Test: `internal/tui/branch_marks_delete_test.go`

**Interfaces:**
- Produces: `branchMarksMenu() ([]actionRow, bool)` (true with 2+ marks on Branches), `deleteMarkedBranches() (tea.Model, tea.Cmd)`, field `pendingMarksClear bool`.

- [ ] **Step 1: Write the failing tests**
  - `TestMarkedMenuOnlyMarkedRows`: 3 marks → labels exactly `Delete 3 marked branches…`, `Unmark all branches`; 2 marks → `Delete 2 marked branches…`, `Merge, rebase, compare feat/a and main…`, `Unmark all branches`; same with the cursor on a session sub-row.
  - `TestOneMarkMenuKeepsBranchRows`: the normal rows are there; `Unmark all branches` only when the mark is off the cursor.
  - `TestPairRowUsesMarkOrder`.
  - `TestDeleteMarkedRealRepo`: real repo, marks `a`, `b`, one hidden by `/`; `d` → modal names both; choose delete; both gone from git, marks empty.
  - `TestDeleteMarkedAbortKeepsMarks`; `TestDeleteMarkedWithCursorOnDetachedRow` (the op starts, not the "no branch" message); `TestDOneMarkDeletesCursorBranch` (single `DeleteBranch` of the cursor's branch).
  - Footer: 0 marks `[space] mark`; cursor on a mark `[space] unmark`; one mark elsewhere `[space] pair`; 2+ marks `[d]elete marked`; never a hint for a refused key.
- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3: Implement.** Marks are cleared in `opFinishedMsg` when `pendingMarksClear && res.Changed`; the flag resets either way. `d` with 2+ marks is handled before the workspace switch and the detached row, and works from the Branches focus only. Update the `?` help rows for `m`, `space`, `shift+↑/↓`, `d`, `esc`.
- [ ] **Step 4:** package → PASS. **Step 5:** Commit `feat(tui): delete the marked branches`.

### Task 6: e2e, docs, gate

**Files:**
- Create: `e2e/scenarios/tui_branch_marks.toml` + `.screens`
- Modify: `CHANGELOG.md`, `README.md`, `docs/CLAUDE-details.md`, goldens whose footer changed

- [ ] **Step 1:** Scenario (skill `writing-e2e-scenarios`): `main`, merged `old/a`, `old/b`, unmerged `wip/c`. Screens: space + space → pair menu → esc, two `◆`; esc → none; `m` ×3 → `.` menu; `d` → confirmation naming all three; delete → unmerged question naming `wip/c` only; keep. Final state: `old/*` gone, `wip/c` exists.
- [ ] **Step 2:** Run e2e; review every changed golden by eye before `-update`.
- [ ] **Step 3:** Docs. **Step 4:** Commit `docs: branch marks`.
- [ ] **Step 5:** Build `bin/gg`; drive the real TUI with `tui-capture.sh` through pair, multi-delete and a 40-branch confirmation.
- [ ] **Step 6:** `gofmt -l internal cmd e2e`; `./test.sh race > <scratch>/race.log 2>&1` → log says "all green". Then a read-only whole-branch review on the most capable model; fix findings; re-run the gate.
