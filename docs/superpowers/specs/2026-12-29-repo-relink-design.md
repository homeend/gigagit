# Reconnecting a renamed or moved repository

Status: draft, waiting for approval.

## Why

gg knows a repository only by its folder path. When an agent renamed
`voice2text-page` to `voice2text.page`, the workspace showed it as "(missing)"
with no way forward except an error. Worse, everything gg had saved under the
old path (notes, bookmarks, shelves, private config, agent history) would have
been silently detached from the repository.

## What the user decided

- gg may put a small ID file in the repository so it can be recognised later.
- Reconnecting is **manual**. A folder that disappears is only reported; gg
  never searches or changes anything until the user asks.
- Two places start the same action: the `.` menu on the missing repository, and
  a warning under `!`.
- The search looks at the folders next to the old one for the ID file. When it
  is found, what belonged to the old path is connected to the new one.

## Goals

- A renamed repository is reconnected in a few keys, with its saved data.
- gg never connects the wrong repository, and never loses or overwrites data.

## Non-goals

- Automatic reconnection, rename events, background searching.
- Searching a whole disk. A repository moved far away is picked by hand.
- A CLI command or MCP tool for this.
- Restoring what was detached by renames before this feature, beyond picking
  the folder by hand (see "No ID known").

## Approaches

1. **ID file in the git folder (chosen).** Exact; survives a rename, a move to
   another drive, and gg being closed. Costs one small file per repository.
2. **The disk's folder number.** No file, but lost when a folder is copied or
   moved to another drive, and gg must have recorded it beforehand anyway.
3. **Same remote.** Nothing to record, but two clones of one project look
   alike, and gg forgets the remote of a folder that is gone.
4. **File-system rename events.** Not delivered reliably on Windows drives
   under WSL, and missed while gg is closed.

## What the user sees

Missing repository, cursor on its heading, `.` pressed:

```
[apps.page.source]
*: master (/mnt/t/others/apps.page.source)
[voice2text-page (missing)]          <- the cursor can rest here
   +- Actions ---------------------------+
   | Find the renamed repository         |
   | Choose its folder...                |
   | Remove from this workspace          |
   +-------------------------------------+
```

The warning under `!`:

```
voice2text-page is missing
/mnt/t/others/voice2text-page is not there any more.
  Find the renamed repository
  Choose its folder...
  Not now (ask again next load)
  Never for this repo
```

One match found:

```
Reconnect voice2text-page?
  was  /mnt/t/others/voice2text-page
  now  /mnt/t/others/voice2text.page
Saved for it: 4 notes, 2 bookmarks, 1 shelf, private config
  Reconnect
  Cancel
```

Afterwards the group shows its branches again, and the status line says
"voice2text-page is now voice2text.page". Anything that could not be carried
over is listed in a window, with the reason.

## Behaviour

### The ID file

- `<common git dir>/gg/repo-id`, a random ID. gg already keeps its counters in
  `.git/gg/`. It is never committed, and all worktrees of a repository share it.
- Written when the TUI or gg web opens a repository, including each workspace
  member. This part is automatic: it has to exist before the rename. If it
  cannot be written (read-only folder), gg carries on without a message.
- gg's state folder gets `repo-ids.toml`: for each ID, the main checkout path
  and the common git dir. Entries for folders that are gone are kept, unlike
  the recent list, which drops them.

On opening a repository that already has an ID:

| Recorded path for that ID | Meaning | gg does |
|---|---|---|
| this path | normal | nothing |
| none | first time on this machine | records it |
| another path, still holding the same ID | this folder is a copy | gives this one a new ID |
| another path, which is gone | renamed or moved | raises the warning below; keeps the old record until answered |
| another path, where a different repository now sits | renamed, and the old name reused | records this path; says once that data saved under the old path stays with the repository there |

The "gone" row covers repositories outside a workspace, and one the user already
re-added by hand: "This repository used to be at <old path>", with **Reconnect
its saved data**, **Not now**, **Never for this repo**. "Never" records the new
path and leaves the old data on disk, unconnected.

### When a repository is reported missing

- A sleeping workspace member: as today, plus the warning.
- The repository on screen: today it is never marked missing and its reads just
  fail. It now raises the same warning; the panels keep what they last showed.
  gg web keeps its own behaviour of marking it missing, and gains the warning.
- The warning goes away by itself when the folder comes back or is reconnected.

### Finding it

1. Look in the folders directly beside the old path, and in the repositories gg
   already knows, for the recorded ID. Only small files are read; no git runs.
   It runs in the background and `esc` stops it.
2. **One match:** the Reconnect question above.
3. **Several** (a renamed folder and a copy of it): a list to pick from.
4. **None:** say so, and offer **Choose its folder...**.
5. **No ID known** (missing since before this feature): there is nothing to
   search for, so gg says so and opens **Choose its folder...**.

A folder chosen by hand must be a git repository. If its ID differs from the
recorded one, or none was recorded, the question says that gg cannot confirm it
is the same repository, and **Cancel** comes first. The same applies when the
folder that held the old path is gone too: the drive may only be unmounted and
the match a copy, and the question says so.

### What is reconnected

Paths are rewritten by prefix, so worktrees kept *inside* the repository folder
(`.claude/worktrees/x`) follow too. Worktrees elsewhere keep their path.

- **Lists:** every workspace holding the old path (including its settings
  repository) and the recent list.
- **Per-repository data:** notes, bookmarks, shelves, saved comparisons,
  prefixes, profiles, text templates, search history, copied links, the
  pull-request cache; the per-repository answers in `prompts.toml` (dismissed
  warnings, approved tool commands, branch-filter slot); the private config;
  session documents.
- **Paths inside records:** worktree notes, bookmarks, shelf origins, agent
  history, AI-task history, custom skill folders in `agent-targets.toml`, and
  local `gg://` links in saved comparisons, link history and a note's link field.
- **Git's own links:** `git worktree repair` for the linked worktrees.
- **The running gg:** the workspace group, open views, watchers and the hosted
  page move to the new path. Agents started there are not restarted; their rows
  move with the repository.

Records keep their IDs, so links and references to them still work.

Not carried:

- The session snapshot and steering inbox, which gg recreates.
- Local links written inside note text, overviews and session documents. gg does
  not edit prose. Only repositories without a remote have such links.
- Data of submodules that were opened as repositories of their own. The final
  window says so when the repository has submodules.
- An agent conversation whose agent insists on its original folder (Junie): it
  stays listed but is marked as not resumable.

### When the new path already has data

Common, because the user may have worked there before reconnecting.

- Lists of records are combined. For the same record, the new path's wins.
- Per-repository settings that hold one value (branch-filter slot) keep the new
  path's value.
- Private config: if both exist, the new one stays, the old file is left where
  it is, and the final window names it. The old file is also kept when another
  known repository uses the same config folder name (`/a/b-c` and `/a/b/c` do).
- The pull-request cache is only a cache: the new path's stays.
- If both paths are members of one workspace, they become one, in the old
  one's position.

### Safety

- Old data is removed only after its new copy is written. A store that cannot
  be read, or that a newer gg wrote, is left alone and reported; the rest goes on.
- The ID record is updated last, so an interrupted reconnect can be run again
  and finishes the job.
- One reconnect at a time across all running ggs. The lock is kept fresh while
  data is copied: the shared file lock counts as abandoned after 30 seconds.
- Another running gg that shows the repository does not stop a reconnect: the
  folder is gone for it as well. Only the session documents it is showing stay,
  and it can find and reconnect the repository in its turn. (Changed
  2026-12-30; it was a refusal that asked to close the other gg.)
- If another repository now sits at the old path, saved data there may belong
  to either. gg refuses to move it and says why.
- An unmounted drive looks missing too. Nothing changes unless the user confirms
  a folder, with the extra warning above.
- Refused while an operation runs in that repository.

## gg web

The same actions, wording and warning: a menu on the missing repository's
heading and an entry in its notifications. In a page hosted by the terminal,
the terminal does the work. Built after the terminal half is finished.

## Testing

- A real repository with notes, a bookmark, a shelf, private config, one linked
  worktree inside and one outside, renamed, then reconnected: all of it is there
  at the new path, and git works in both worktrees.
- The same with data already at the new path; with a copy beside the original;
  with a different repository at the old path; interrupted halfway and re-run.
- A guard test that fails when a new per-repository store is added but not
  carried over.
- A real run in the terminal (screen capture) and in gg web by real clicks, in
  a workspace of two repositories.

## Left to the builder

Package names, the operation's shape, where the shared list of stores lives,
exact wording, and the search's folder limit.
