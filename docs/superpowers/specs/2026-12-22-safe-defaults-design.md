# Safe defaults and repository-tag leftovers

## Why

"Delete branch …?" opens with "delete" highlighted, so `d` then enter deletes.
The project rule says the default cursor is never destructive; the batch delete
follows it, about twenty other questions do not. The repository-tag feature
(6aadc43f) also left four small gaps.

## 1. Enter is never destructive

A question that deletes or discards something opens on its safe option.
Option names do not change, so CLI flags, MCP answers and web calls keep
working. Esc still answers the safe option.

**Engine questions** (order matters to every frontend): the safe option moves
first.

| Question | New order |
|---|---|
| `delete-branch`, `delete-remote-branch`, `delete-remote-tag` | abort, delete |
| `branch-unmerged` (branch delete and worktree removal) | keep, force-delete |
| `remove-scope` | abort, worktree-only[, worktree-and-branch] |
| `worktree-locked` | abort, unlock-and-remove |
| `worktree-dirty` | abort, force |
| recycle a worktree that is in use | abort, recycle anyway |
| `reset-confirm`, `restore-dirty` | cancel, proceed |
| `overwrite` (write or export over an existing file or directory) | cancel, overwrite |
| discard gg's pending GitHub review | abort first |

`abortOption` (TUI esc) learns "cancel"; today it relies on cancel being last.

**TUI popups** keep their order and open on Cancel (`sel: 1`), as the note and
review deletes already do: tag delete, stash drop, discard (selected and all),
branch-version delete, shelf remove, bookmark remove.

**gg web popups** put the safe option first, as its note deletes already do:
delete tag, drop stash, discard (all four), delete snapshot, drop marked
commits, reset to a remote branch, abort a paused operation, discard a
conflicted apply, delete a conflicted file, forget a pull request, kill a
session, release a claim, remove a bookmark or shelf entry, and the two
"replace the message you typed" questions. In the last, "keep mine" becomes
"keep" so esc answers it.

**Popups with their own keys** (found in review): enter no longer accepts
"Replace current message?" in the TUI commit box, nor overwriting a settings
file when its location changes (TUI and gg web); `y` does.

**Left alone:** removing a stale fetch mapping (loses no work); every push question (force is offered first on purpose after a
rewrite), and questions that start
work rather than discard it (merge, pull, cherry-pick, squash, amend, undo
last commit, restore a branch version, unlock-and-move).

**Guards:** one test each for engine, TUI and web scans the source and fails
when a question's default option is on a destructive list. Push
questions are named exceptions with a reason.

## 2. GitHub send confirmation

gg web shows the tag from the running operation (`state.op.repoTag`) before
"Send to …", escaped. The TUI passes the tag to `sendConfirmTextFit`, which
counts it when wrapping the first line, so the prompt fits its row budget.

## 3. gg web guard for the tag

A test lists every direct `showLocalConfirm(` call and fails on one that is not
on an allowlist with a reason. New confirmations use `showRepoConfirm` or
explain why not.

## 4. The tag does not break

Found while building: it already holds. The tag starts the prompt, so wrapping
breaks it only when it is wider than the popup. A test at every width pins it;
no code changes.

## 5. Same-named repositories in the switcher

`R` in the TUI, and gg web's repository switcher and workspace picker, label
same-named repositories `api (shop)` / `api (billing)` using the workspace
headings' rule (`workspace.HeadingLabels`), computed over the whole list so a
filter does not change a label. The filter matches the label. Rows grouped
by project keep the project name. `gg repo` output stays as it is: it prints
the path and is read by scripts.

## Approaches

- **Safe option first / cursor on Cancel, per question (chosen):** follows
  what each frontend already does.
- **Pick the default cursor centrally from a word list:** less code to touch,
  but a missed word silently defaults to destructive. The list is used only
  in the tests.

## Testing

The guards above, plus: enter and esc on the reordered questions change
nothing in a real repository; send prompt within its rows with a long tag;
wrapping at widths around the tag's; switcher labels and filter; web clicks
checked in Chromium and Firefox; the `02-delete-question` golden updated.
Docs: CHANGELOG, README where it describes these keys, details doc.
