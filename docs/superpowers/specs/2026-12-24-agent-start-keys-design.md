# T / A on worktree rows, numbers in the Start agent popup

**Why:** starting an agent or a terminal in a worktree takes the `.` menu, a
search in it and enter. It should take one key, and one more to pick the agent.

## What the user gets

- **`T`** on the Branches and Worktrees tabs: open a terminal in the row's
  worktree. The same as the `.` menu's Open terminal.
- **`A`** there: the Start agent popup for the row's worktree. The same as the
  `.` menu's Start agent.
- **In the popup a number starts the agent at once**, unnamed: `1`–`9`, and `0`
  the tenth, whose row reads `0`. Rows past the tenth carry no number.
- **`enter` on a row asks for the optional name first**, as before; so does a
  list of one agent, which opens on that step.
- A command that has not run in this repository still asks for approval, and
  starts from there when a number picked it.

Rows with a worktree: every Worktrees row; a Branches row whose branch is
checked out in a worktree; a detached worktree's own row. On any other row of
the two tabs (a branch no worktree has, a session or task sub-row) the key
starts nothing and the status line says so.

In a workspace, a row of another repository switches there first, as the other
row keys do. `A` on the Pull requests tab still searches pull requests.

## Not in scope

- Keys that start agent N straight from a tab (`alt+shift+digit`): dropped by the
  user; terminals send the layout's shifted symbol, not the digit.
- gg web: no `T` / `A`, and a number in its dialog still leads to the name.

## Approaches

1. **Row keys that call the menu's own actions** (picked): one path resolver,
   `sessionTargetPath`, serves the keys, the footer hints and both `.` menus, so
   they cannot disagree about which rows qualify.
2. Direct per-agent chords: see above.
3. Per-agent keys in the config: survives reordering, but needs setting up.

## Plan

1. `agent_start_popup.go`: `sessionTargetPath` out of the two menu builders;
   `sessionRowKey` (T / A); `agentDigit` for the popup's rows and keys.
2. `model.go`: `T`, and `A` beside the Pull requests search.
   `workspace_tabs.go`: both are row keys (`memberSwitchKey`).
3. `footer.go`: `[A] agent`, `[T] terminal`; `help.go`; four language bundles.
4. Tests: the keys on each kind of row, a workspace row of another member, `0`
   on a ten-agent list, an e2e golden of the popup.
5. README, CHANGELOG, CLAUDE-details.
