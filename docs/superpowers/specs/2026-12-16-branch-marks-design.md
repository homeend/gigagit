# Branches tab: mark branches the way Commits marks commits

Date: 2026-12-16 · Branch: `feat/branch-marks`

## Why

On Commits, `space` marks a pair and opens what a pair is for, and `m` collects
any number of rows for the `.` menu. On Branches, `m` does the pair gesture,
`space` does nothing, and several branches cannot be marked at all, so deleting
five stale branches means five separate deletes. The user wants one selection
habit that works on both tabs.

## Goals

- `space` is the pair key on Branches; `m` is the collect key.
- Several marked branches can be deleted in one go.
- The same marks and the same delete in gg web, as a second step.

## Non-goals

- Deleting remote branches, or the remote copy of a deleted local branch.
- Marks on the Remotes, Tags or Worktrees tabs.
- `gg branch delete a b c` in the CLI.
- New operations on a pair; the pair menu keeps its rows and wording.

## Anti-goal

A destructive action whose targets the user cannot see. Every branch a delete
will remove is named before it runs, including marked ones a filter hides.

## Approaches

**Marks (TUI)**
- *Chosen: one ordered set replaces the single mark.* Both keys work on it, as on
  Commits. It is ordered because the pair menu has a direction.
- *Rejected: keep the single mark for `space`, add a set for `m`.* Less code to
  move, but two kinds of mark on one tab, and `m` then `space` would not pair.

**Delete**
- *Chosen: a new engine operation, `DeleteBranches`.* One confirmation, one
  question for all unmerged branches, one result, shared by the TUI and web.
- *Rejected: each frontend runs `DeleteBranch` in a loop.* It asks per branch,
  and the user chose to be asked once.
- *Rejected: give `DeleteBranch` a list.* Its prompts, its refusal of a
  checked-out branch and its decision ids are agent-facing and stay as they are.

## Step 1: terminal UI

### Keys on the Branches tab

Same table as `space` on Commits (spec 2026-07-03-commits-space-mark-compare).

| Key | On | Marks | Result |
|---|---|---|---|
| `space` | a marked branch | any | unmark it |
| `space` | an unmarked branch | 0 | mark it |
| `space` | an unmarked branch | 1 | mark it and open the pair menu |
| `space` | an unmarked branch | 2 or more | refused, with a hint on the status line |
| `m` | any branch | any | mark or unmark it; never opens anything |
| `shift+↑/↓` | any branch | any | mark a run of branches, as on Commits |
| `esc` | the tab | 1 or more | unmark all |
| `d` | the tab | 2 or more | delete the marked branches |
| `d` | a branch | 0 or 1 | delete the branch under the cursor, as today |

- **Direction.** The branch marked first is the source: "Merge *first* into
  *second*". This holds for two `m` marks too.
- **Pair menu.** `esc` in it returns to the tab with both branches marked.
  Running a row clears the marks, as today.
- **The checked-out branch can be marked**; "merge X into main" needs it.
- **Rows that are not branches** (workspace headings, sessions, reviews,
  overviews) cannot be marked. `shift+↑/↓` passes over them. A detached worktree's
  row answers `space` the way it answers `m` today: there is no branch on it.
- `esc` clears branch marks only while Branches has the focus, as on Commits.
  Today it clears the mark from any tab.

### What marks look like

A marked row keeps today's `◆`. Commits uses `◉`, but on a branch row `◉` already
means "shown in the commit view". The status line says `◆ marked: feat/x` for one
branch and gives the count for more.

### The `.` menu

- **0 or 1 marked:** the options of the branch under the cursor, as today, plus
  mark / unmark, and "Unmark all" when the one mark is on another row.
- **2 or more marked:** only these, whichever row of the tab the cursor is on:
  - "Delete N marked branches…"
  - "Merge, rebase, compare A and B…": with exactly two; opens the pair menu
  - "Unmark all branches"

Other keys (`enter`, `s`, `b`, …) keep acting on the row under the cursor. The
footer advertises the keys above only where they apply.

### Life of a mark

- Marks are kept by branch name and survive a refresh, sorting and filtering. A
  marked branch that a filter hides stays marked and counts.
- A mark whose branch is gone is dropped, so a later branch of the same name does
  not come back marked.
- In a workspace, marks belong to one repository. With marks in the repository on
  screen, `space`, `m` and `shift+↑/↓` on another member's row are refused with a
  message; without any, gg goes to that member and marks there, as now.

### Deleting the marked branches

1. **Sort out what cannot go.** A branch checked out in any worktree, or held by a
   paused rebase there, is skipped. If nothing is left, the operation stops with
   that reason and asks nothing.
2. **Confirm once.** The question gives the count and names the branches, and names
   the skipped ones with "checked out". Every name is shown;
   a list taller than the screen scrolls inside the dialog.
   Options: `abort`, `delete`.
3. **Delete the merged ones** with git's safe delete. Each branch's tip is recorded
   in branch versions first, as for a single delete, so it can be restored.
4. **Ask once about the rest:** "3 branches are not fully merged: … Force-delete
   discards their unmerged commits." Options: `keep`, `force-delete`. `esc` keeps
   them. Not asked when everything was merged.
5. **Report:** how many were deleted, kept, skipped and failed, with names for all
   but the deleted. One failure does not stop the others, and a cancel at step 4
   still reports what step 3 deleted.

Cancelling at step 2 leaves the marks. A run that deleted anything clears them.

In both questions the cursor starts on the safe option, which is the project's
rule for destructive questions. The single delete starts on "delete" today and is
not changed here.

## Step 2: gg web

Built after step 1 is merged, as its own branch.

- **ctrl/cmd+click** on a branch in the sidebar marks or unmarks it; **shift+click**
  marks the run from the sidebar cursor. These are gg web's gestures for commits.
  A plain click works as today.
- Marked rows show `◆`, because the sidebar also uses `◉` for "in the commit view".
- **Right-click with 2 or more marked** shows the same three actions as the
  terminal, wherever in the branches list the click lands. With exactly two, the
  pair row opens the menu that dragging one branch onto another opens.
- **Right-click with 0 or 1 marked** shows today's menu plus mark / unmark.
- **Keyboard:** with the sidebar focused and the cursor on a branch, `space`, `m`,
  `shift+↑/↓` and `esc` do what they do in the terminal.
- Marks follow the same rules for refreshes, filters and workspaces.
- The delete is the same engine operation, and its two questions appear in the
  browser's dialog. The server accepts only names of existing local branches.

## Constraints

- `abortOption` (TUI) answers `esc` with "abort", else with the LAST option. With
  `keep` first, `esc` would force-delete, so it must learn that `keep` is safe. gg
  web's dialog needs the same check.
- `space` is dispatched before the workspace row switch and the detached-row
  handler in `model.go`; on Branches it must pass through both.
- The fast-forward probe answers later and checks that the mark is still the one it
  was asked about. It must now check the pair.
- Branches are read and worktrees listed once per delete, not once per branch.
- The operation needs `RefWrite` only, as `DeleteBranch` does.
- All new TUI text goes through the four language bundles; decision ids and option
  values stay English.

## Tests

- **Engine, real git:** all merged; a mix (asked once, both answers); checked-out
  and rebase-held branches skipped; all skipped asks nothing; one failure does not
  stop the rest; cancel at each question; each deleted branch is restorable.
- **TUI:** every row of the key table; direction after `space`+`space`, `m`+`space`
  and `m`+`m`; both menus; `esc` on the unmerged question keeps; a filtered-out mark
  is named in the confirmation; a vanished branch loses its mark; a workspace
  refusal; non-branch rows.
- **e2e:** a golden-screen scenario that marks three branches, deletes them and
  checks the refs, and one for `space`, `space`, pair menu.
- **Web:** real clicks and keys in a browser through each flow, reading git after.

## Left to the builder

Names in code, exact wording of hints, how the mark set is stored, how long names
are fitted into the dialog, and how git's "not fully merged" is told apart from
another failure.

## Docs

`CHANGELOG.md`, `README.md`, the `?` help and footer, and `docs/CLAUDE-details.md`.
