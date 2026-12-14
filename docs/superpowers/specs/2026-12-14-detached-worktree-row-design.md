# A Branches row for a worktree on a detached HEAD

Date: 2026-12-14 · Branch: `feat/detached-worktree-row`

## Why

The Branches tab lists a worktree's agents and terminals as sub-rows under
the branch that worktree has checked out. A worktree on a detached HEAD has
no branch, so it has no row, and its sessions vanish from the tab.

Reported case (`T:\others\no-agent-window-attached-to-branch-during-rebase`):
an agent rebased a stack of PRs by detaching HEAD and cherry-picking. While
that ran, `wt-local-providers` showed `branch (detached)` in the header and
its Claude and Terminal sessions were on no Branches row; only the `ctrl+\`
Agents popup and the Worktrees tab still listed them.

What is NOT broken: a paused `git rebase` of a named branch. Git records the
branch being rewritten (`rebase-merge/head-name`), `Worktree.HeldBranch()`
returns it, and the row and its sub-rows stay. The footer in the report says
`cherry-picking fa4e3f56`; gg tests for a rebase before a cherry-pick in every
probe (`PausedOpIn`, `conflictState`), so that word means no rebase directory
existed — the HEAD was detached by hand. Git names no branch for such a tree,
so there is nothing to detect better; the tree needs a row of its own.

## Goals

- Every non-bare worktree always has one row in the Branches tab, so its
  sessions are always listed there.
- The worktree and session walks land on that row.
- gg web's sidebar branches list shows the same row.

## Non-goals

- Guessing which branch a detached worktree "belongs" to (reflog, stack
  names). Wrong for a stack, where the agent hops between branches.
- Any change to the Worktrees tab, the Agents popup, or how a paused
  `git rebase` of a named branch is shown.
- Reviews and overviews under the new row (they belong to a branch tip).

## Anti-goal

The row must never reach git as a branch name. It is not a `model.Branch`
and no branch operation may run from it.

## Approaches

1. **A row kind of its own in the Branches entries** — chosen. `brEntry`
   gains the worktree path; the entry has no branch index. Every
   branch-only code path already asks `selectedBranch()` and gets "no
   branch", so branch operations are refused by construction.
2. **A synthetic `model.Branch` named `(detached) …` in the branch list** —
   dropped: every consumer of the branch list (switch, delete, merge, push,
   filters, the commit scope) would have to learn to skip it, and one miss
   hands a made-up name to git.
3. **Keep the sessions under a guessed branch** — dropped, see non-goals.

## What the user sees

```
    (detached) wt-local-providers  fa4e3f5 · cherry-picking
      └ ● Claude (yolo)  working 6m28s
      └ ● Terminal  running 5h25m
  ◉ main (/home/…/junie-pi)
      └ ● Claude (yolo)  working 5m56s
    mrutkowski/local-providers (↓8)
```

### Which worktrees

Every worktree that is not bare and has no held branch (`HeldBranch() ==
""`): detached by hand, mid cherry-pick or revert on a detached HEAD, a
rebase of a detached HEAD, a bisect. With or without sessions — the row is
the worktree's place in the tab, the sessions are what hangs under it. The
main checkout counts like any other worktree.

### The row text

`(detached) <worktree name>  <short sha>`, then ` · <op>` when a sequencer
op is paused there (`Worktree.Paused`: rebasing / merging / cherry-picking /
reverting — the words the Worktrees tab already uses). The worktree name is
the one the Worktrees tab and the session status line show
(`shortWorktreeName`). The gutter marks apply as on a branch row: `*` when
it is the worktree gg stands in, `:` when it is the viewed one. Never `◉`
(it cannot join the commit scope).

A row too long for the panel is cut like any Branches row; the worktree
name is elided in the middle (`elidePath` rules) before the sha is dropped.

### Where

At the top of the list, in worktree-list order when there are several; in a
workspace, at the top of its repository's group, under the heading. The
block stays on top under every sort mode (name or date, either direction):
it has no branch name or tip date to sort by. Its sub-rows stay directly
under it.

### Filters

- A branch-filter slot (`alt+1…5`) never hides it, like a branch checked out
  in a worktree today.
- The `/` text filter treats the row and its sub-rows as one unit, like a
  branch and its sub-rows: it matches on the row text or any sub-row's.

### Lifetime

The row exists exactly while the worktree has no held branch. When the
worktree is back on a branch the row is gone on the next worktree refresh
and the sessions are under that branch. A cursor that was on the row or one
of its sub-rows follows the session (sub-row) or the worktree's new branch
row (the row itself).

### Keys on the row

| Key | Result |
|-----|--------|
| `enter` | Commits jumps to that worktree's HEAD commit (a branch row's "tip"). |
| `s` | gg goes to that worktree — what `alt+w` onto it does. |
| `.` | A menu with two rows: Go to worktree, Show commits. |
| `/`, sort, arrows, `t`, `ctrl+t`, `f`, `?` | As on any row. |
| every other Branches key (`b`, `w`, `d`, `m`, `ctrl+g`, `c`…, pull/push on a branch) | Status line: `no branch on this row: the worktree is on a detached HEAD`. Nothing runs. |

Keys that do not look at the cursor's row (`c` commit, `p` pull of the
current tree, `S`, `u`, …) are unchanged.

The session sub-rows under it behave exactly as under a branch row
(`enter` opens the console, `x` removes an exited one, their `.` menu).

The footer on the row shows `[s]witch [enter] tip` first; the `?` help's
Branches section gains one line describing the row.

### Walks

- `alt+w` / the worktree ring: a detached worktree is a stop in the order
  of the list, so it comes first, not appended after every branch as today.
- `alt+a` / `alt+t` / `alt+q` / `alt+s`: the cursor lands on the session's
  sub-row, or on the detached row for the plain-worktree stop. Today the
  cursor stays where it was.
- From the Branches tab, `alt+q` on the detached row or one of its sub-rows
  walks that worktree.

## gg web

The sidebar's branches list gets the same row and sub-rows, with the same
placement, filter and lifetime rules. A click selects it as a click on a
branch another worktree holds does today; its row actions are the two the
TUI menu has (go to the worktree, show its commits). The walk landing mark
lands on it as in the TUI. Built after the TUI half; the page is compared
with a TUI capture of the same repository.

## Constraints

- `brEntry.br` is `-1` on the new row and its sub-rows. Every site that
  indexes a branch list with it must be checked: `branchList.branch`,
  `Parent` (feeds the branch-filter verdicts), `Key`, `branchRowsFor`,
  `backingIndex`, `worktreeOrder`, `cursorWorktree`, `selectSessionRow`,
  `worktreeBranchRow`, `workspace_tabs.go`, `branch_actions.go`.
- The row's list key is the worktree path (`model.KeyOf`), never an empty
  branch name: two detached worktrees must not share a key, and a member's
  rows stay qualified in a workspace.
- The pin to the top is applied after `sortIndices`, so the stable sort
  cannot move the block.
- All new text goes through `i18n.T` with keys in the four bundles; the
  status prose is a `cannot`-style error status only if the gates require.
- No extra git call per refresh: everything the row shows is already in
  `model.Worktree` (`Path`, `Head`, `Paused`).

## Tests

- Unit (TUI): entries for a detached worktree with and without sessions;
  two detached worktrees; pinned under each sort mode; never hidden by a
  filter slot; `/` matches a sub-row; `selectedBranch()` is false on the
  row; each refused key leaves the model unchanged but for the status;
  `enter` and `s`; walk order and landing; the row goes and the cursor
  follows when the worktree regains a branch; workspace group placement.
- A regression test for the report itself: a worktree on a detached HEAD
  mid cherry-pick with one running session lists that session.
- e2e: one `[tui]` scenario with a golden screen of the Branches tab.
- Web: the sidebar list checked in a browser against the TUI capture.

## Left to the builder

The exact elision widths, the web row's markup and CSS class, the help and
footer wording, and whether `(detached)` is dimmed like a row's path
suffix.

## Docs

`CHANGELOG.md`, `README.md` (Branches tab section), `docs/CLAUDE-details.md`
(the Branches entries paragraph). No CLI surface changes.
