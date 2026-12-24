# T / A on worktree rows, numbers in the Start agent popup

**Why:** starting an agent or a terminal in a worktree takes the `.` menu, a
search in it and enter. It should take one key, and one more to pick the agent.

## What the user gets

- **`T`** on the Branches and Worktrees tabs: open a terminal in the row's
  worktree. The same as the `.` menu's Open terminal.
- **`A`** there: the Start agent popup for the row's worktree. The same as the
  `.` menu's Start agent.
- **In the popup a number picks the agent**, with no arrows and no enter.
  `1`–`9` did so already; `0` now picks the tenth, and its row reads `0`. From
  the eleventh the keys are letters, without `j` and `k`, which move the cursor.
- What follows the pick is unchanged: the approval box for a command that has
  not run in this repository, then the optional name.

Rows with a worktree: every Worktrees row; a Branches row whose branch is
checked out in a worktree; a detached worktree's own row; an agent's or
terminal's sub-row, for the worktree it is listed under (its `.` menu stays the
session's own). On any other row of the two tabs (a branch no worktree has, an AI
task or overview sub-row) the key starts nothing and the status line says so.

In a workspace, a row of another repository switches there first, as the other
row keys do. `A` on the Pull requests tab still searches pull requests.

## Not in scope

- Keys that start agent N straight from a tab (`alt+shift+digit`): dropped by the
  user; terminals send the layout's shifted symbol, not the digit.
- gg web: its dialog has 1–9 already and no `T` / `A`.

## Approaches

1. **Row keys that call the menu's own actions** (picked): one path resolver,
   `sessionTargetPath`, serves the keys, the footer hints and both `.` menus; the
   keys and hints add the session sub-rows (`startKeyPath`).
2. Direct per-agent chords: see above.
3. Per-agent keys in the config: survives reordering, but needs setting up.

## Plan

1. `agent_start_popup.go`: `sessionTargetPath` out of the two menu builders;
   `sessionRowKey` (T / A); `agentRowKey` for the popup's rows and keys.
2. `model.go`: `T`, and `A` beside the Pull requests search.
   `workspace_tabs.go`: both are row keys (`memberSwitchKey`).
3. `footer.go`: `[A] agent`, `[T] terminal`; `help.go`; four language bundles.
4. Tests: the keys on each kind of row, a workspace row of another member, `0`
   on a ten-agent list, an e2e golden of the popup.
5. README, CHANGELOG, CLAUDE-details.
