# Changelog

All notable changes to gigagit (`gg`) are documented here.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
No tagged release has been cut yet; everything lives under **Unreleased**.

## Enter on a branch shows its commits, whatever is on the right

### Changed
- **`enter` on a branch row opens the Commits list** on the branch's tip even
  when an agent or terminal is shown there: that window is hidden, its session
  keeps running, and `enter` on the session's row shows it again. Before, the
  cursor moved in a list nobody could see. The same goes for a double click,
  the `.` menu's *Go to tip in commits*, and the row of a worktree on a
  detached HEAD.

## A renamed repository is reconnected while another gg shows it

### Fixed
- **Reconnecting is no longer refused because another gg is open** on the same
  workspace or was started in the renamed folder. Session documents that gg is
  showing stay with it; everything else moves.
- That other gg can then find and reconnect the repository as well, instead of
  saying it never gave it an ID.

## A renamed repository is reconnected, not lost

### Added
- gg gives every repository it opens an ID (`.git/gg/repo-id`, never
  committed) and remembers where it last saw it. When the folder is renamed or
  moved, by you or by an agent, gg can find it again.
- **Find the renamed repository** (`.` on a missing repository's heading in a
  workspace, or its warning under `!`; right-click the heading or the bell in
  gg web): gg looks in the folders beside the old path and in the repositories
  it knows for the ID, shows what it found and what is saved, and asks.
  Reconnecting moves everything kept under the old path to the new one: notes,
  bookmarks, shelves, saved comparisons, agent sessions, prefixes, profiles,
  text templates, the private config, the workspaces and the recent list.
  Nothing is moved unasked.
- **Choose its folder…** does the same for a folder you type, for a repository
  moved further away or one that never got an ID.
- A repository opened at a new path says so under `!` and offers to reconnect
  what was saved at the old one. A copy of a repository is told apart from a
  renamed one and gets an ID of its own.

### Changed
- A missing repository is marked and warned about within seconds, also when it
  is the one on screen and when gg is idle.

## A start screen outside a repository

### Added
- **`gg` in a folder that is no git repository opens a menu** instead of
  stopping with an error: **Open recent** (every repository gg remembers),
  **Open a path**, **Explore folders** (a basic folder browser from the current
  folder; repositories are marked and enter opens them) and **Quit**. With the
  shell wrapper, the shell is in the chosen repository afterwards.
- Subcommands, `gg web`, `gg --workspace` and runs without a terminal keep the
  error message.

## Session rows say what the session is about

### Added
- **An agent session's row in Branches and Worktrees ends with its title**, the
  one the `alt+r` window shows, in the TUI and gg web. The state stays in front
  of it; where the title does not fit, the selected row's tooltip (gg web: the
  row's tooltip) shows it whole. Terminals have none, nor do sessions started
  with the session history switched off.

### Changed
- The `alt+r` window leaves an empty line between its days (or repositories, in
  the other view), and in the TUI its list starts at the left edge.

### Fixed
- A cut row in the left panels shows its tooltip while an agent console is open
  beside them.

## Settings in groups

### Changed
- **Settings (`,`) is grouped**: Display, Branches & worktrees, Refresh,
  Agents, tools & web, Repository, History & logs. The values stand in a column
  of their own, and `…` after an option means it opens another window; an
  option without it changes in place. Typing a group's name keeps the whole
  group. On a short terminal the list scrolls.
- gg web's settings page has the same groups in the same order.

### Fixed
- `/` in Settings, in the TUI and gg web, opens the filter instead of becoming
  its text and matching nothing.

## Settings opens wide enough for its rows

### Changed
- The Settings window (`,`) and its agent-skills list are as wide as their
  longest row, up to the width of the terminal, so a log path or a long value
  is no longer cut while there is room to show it. Filtering does not resize
  the window.

## Pull and push follow the cursor in a workspace

### Changed
- **`P` pushes the repository under the cursor.** With the cursor on another
  repository's row of the Branches or Worktrees tab, `P` goes to that
  repository first and pushes the branch checked out there, as `p` already did
  for pull. Before, it pushed the repository on screen. gg web does the same,
  for both keys, when the sidebar has the keyboard.
- Two settings (`,`; *workspace* on the web page): **Pull (p) in a workspace**
  and **Push (P) in a workspace**, each *the repository under the cursor*
  (default) or *the repository on screen*. In the config: `[ui]
  disable_pull_follows_cursor`, `disable_push_follows_cursor`.

### Fixed
- `P` right after a repository or worktree came on screen did nothing and said
  nothing until its status was read, or pushed the branch remembered from the
  last visit. It now asks git which branch is checked out.
- `P` on a detached HEAD says there is nothing to push, instead of git's
  refspec error.

## The status line names the repository in a workspace

### Changed
- In a workspace the status line starts with the repository an operation runs
  in, from its first word to its result: `[gigagit] pushing: origin main`,
  `[gigagit] pushed`, and the same for pull, fetch, commit and errors, in the
  TUI and gg web. With `main` in every repository, "pushed" did not say which.
- The folder of a console shown beside another worktree reads `console in
  <path>` instead of `worktree: <path>`: after "pushed" it looked like the
  place that was pushed.

## Pi sessions in the agent sessions window

### Added
- **`alt+r` lists, searches and resumes Pi's conversations**, in the TUI and gg
  web: one started with Start agent, and on Linux also one typed into a gg
  terminal. The row shows the name you gave it (`/name`) or your first message.
  Pi tells its terminal which conversation it holds (OSC 7577), so nothing is
  added to its command line. It needs Pi 1.7 or newer (tried with 1.11).
- Pi reopens a conversation only in the folder it was held in, so gg starts it
  there, also in a subfolder of the worktree. When the worktree is gone and you
  resume in the main checkout, Pi asks first whether to continue as a copy
  there; answer `y`. The copy gets a row of its own.
- A Pi whose flags it cannot report (a very long text, or one of several lines)
  is listed but cannot be resumed; so is a conversation whose file lies outside
  Pi's own folders. One started with `--no-session` keeps no
  conversation and is not listed.
- `ctrl+y` on a Pi row says that Pi has no other mode.

### Fixed
- The approval of a resume in gg web said for every agent that gg adds a hook;
  it now says so only where gg does.

## Ending an agent no longer locks the session history

### Fixed
- Killing an agent, or quitting gg while one ran, could catch the agent's hook
  in the middle of a write. The session history (`alt+r`) then stayed locked for
  30 seconds: quitting took 2 seconds longer, the ended sessions were not
  cleared, an agent started meanwhile was not recorded and a resume was refused.
  gg now lets the hook finish first (it waits half a second at most).

## Pi is one of gg's agents

### Added
- **[Pi](https://pi.dev) can be started and given gg's tasks**, in the TUI and
  gg web: `Pi` in Start agent (also as a worker of another agent), `Pi` and `Pi
  (interactive)` for commit messages and reviews, `Pi` and `Pi (headless)` for
  conflicts and for resolve & complete. gg shows when Pi works, is idle or needs
  input; `gg review --model` picks its model; `gg init` installs gg's skills for
  it (`~/.pi/agent/skills`, `.pi/skills`).
- Pi has no "(yolo)" rows: it never asks before it runs a command or changes a
  file, so a plain Pi row acts as the other agents' yolo rows do.
- If you already have agents in your config, add Pi in Settings → External
  tools.

## Agents tell gg their state themselves

### Added
- **gg reads the Program Status Protocol (OSC 7501).** Claude Code, Codex,
  Junie, Antigravity and Kimi Code report what they are doing; gg answers their
  question for support and believes the report over the screen. An agent that
  does not report is read as before.
- **More to see on a session's row, in the console title and in gg web:**
  `needs permission` and `needs sign-in` beside `needs input`, `failed 3m` after
  a turn that ended with an error, and `idle 3m · 1 in background` when a turn is
  over but a background task still runs. The status line and the page's toasts
  carry the agent's own words: `Claude in feat-x needs your permission: approve
  Bash: npm test`.
- **Any program that uses the protocol has a state**, also a custom command and
  one typed into a gg terminal.
- `agent_list`, `agent_screen`, `agent_wait` and `gg agent` give `asks`,
  `message`, `failed` and `background`.

### Fixed
- Claude's `/model` list no longer counts as a question.
- A question whose choices have a line of description offers all of them, not
  only the first.
- A second dialog right after the first is announced when the agent reports it,
  and `agent_wait` returns it.
- Codex's spinner no longer becomes part of the conversation's name in the
  `alt+r` window.

## Start an agent or a terminal with one key

### Added
- **`A` and `T` on the Branches and Worktrees tabs.** `A` opens the Start agent
  list for the row's worktree, `T` opens a terminal in it — what the `.` menu's
  Start agent and Open terminal do. They work on every Worktrees row, on a branch
  checked out in a worktree, on a detached worktree's row, and on an agent's or
  terminal's row for the worktree it runs in; on any other row the status line
  says why nothing starts. In a workspace, a row of another
  repository switches there first. `A` on the Pull requests tab still searches.
- **Every agent in the Start agent list has a key**: `1`–`9` as before, now `0`
  for the tenth and letters from the eleventh (without `j` and `k`, which move
  the cursor): no arrows, no enter. The rows show the key that picks them.

## Windows: saved files survive being read

### Fixed
- **On Windows a save is no longer lost because something is reading the same
  file.** Windows refuses to replace a file another gg window, an agent or a virus
  scanner has open. Bookmarks, notes, the shelf, saved comparisons, prefixes,
  profiles, templates, workspaces, the repository list, link, search and task
  history, config files, remembered prompts, approvals and the files `gg session`
  works through now wait up to a second for it, as the agent session history
  already did. A read that met such a save could also count as an empty file, and
  the next save would then have emptied the repository list, the search history or
  the remembered prompts and approvals.

## Agent sessions on Windows without Git Bash

### Fixed
- **Claude started with Start agent shows up in the `alt+r` window again.** Where
  Claude Code finds no Git Bash it runs hooks in PowerShell, which could not run
  gg's line: Claude showed `SessionStart:startup hook failed` and the session was
  never listed. The line now works in PowerShell, Git Bash and cmd. Left: a
  `gg.exe` in a folder with a space on a drive without short (8.3) names still
  needs Git Bash.
- **A session is no longer lost when its record is written while the list is
  read.** Windows refuses to replace a file that is open; gg now waits the moment
  out.

## Agent sessions: the first enter resumes

### Fixed
- **In a workspace, `enter` in the `alt+r` window resumes the session the first
  time.** For a session in a linked worktree of the repository on screen, the
  first `enter` only switched there and added a false `(detached) <worktree>` row
  to the Branches tab; the second one started the session. Now it starts at once,
  under its branch, and no row is added.
- The same for a worktree gg has not listed yet (made a moment ago, or in a
  repository of the workspace still being read), for `ctrl+\` on a session there,
  and for tours and pasted `gg://` links. Such a worktree now shows its real
  branch at once, and gg reads the lists again.

## Slow git no longer freezes the screen after a switch

### Fixed
- **The feature checks behind the notices run in the background.** They used to
  run git on every notice rebuild and each time the `.` menu or the command
  palette opened, and the screen waited: with a slow `git worktree list`, gg
  froze for seconds after a first switch to a repository of a workspace. An
  "unavailable in this repository" notice now appears when its check is done.
- **Starting or resuming an agent, and opening a terminal, no longer wait for a
  worktree list.** gg read it up to four times first, for the repository's name
  and the branch; in a repository with many worktrees or a slow disk the agent
  came up seconds late.

## The cursor stays on its session

### Fixed
- **A session that leaves or joins the list no longer moves the cursor.** With
  three sessions under one branch, `X` on the middle one and the cursor moved to
  the last, the cursor jumped to the next branch — in a workspace, to the next
  repository — once the killed session was gone. It now stays on its row, on the
  Branches and the Worktrees tab, also when a session starts, a headless AI task
  ends, or a review or overview row appears above it.
- When the cursor's own session is removed, the cursor stays under that branch:
  on the next session there, or on the row above when it was the last one. The
  same in gg web, where a cursor in the Worktrees section also no longer jumps to
  the session's row under Branches.

## gg web: one look

### Removed
- **The old gg web look (`?classic` in the page URL) is gone.** The current look
  is unchanged.

### Changed
- An exported overview page has gg web's current look too: the UI font for its
  text, monospace for files and code blocks, thin scrollbars.

### Fixed
- Inline `code` in rendered markdown (overviews, notes, pull requests, the
  rendered diff) is monospace again, in gg web and in an exported overview page.

## Agent sessions window

### Added
- **`alt+r` lists every agent session ever started in gg** — with Start agent,
  or typed into a gg terminal (Claude Code, Codex, Junie) — and resumes any of
  them after gg was closed. Rows look like the Branches tab's: repository,
  branch and worktree, sessions, with title, time and a `yolo` mark; `tab`
  groups by day or by repository (remembered). Typing searches titles, agents,
  names, branches, repositories, paths and `yolo`. `ctrl+s` keeps the open
  repository, or the open workspace, whose members come first otherwise.
- `enter` opens a running session and resumes an ended one in its own worktree,
  in the mode it ran in, going to its repository first when needed; `ctrl+y`
  resumes it in the other mode (yolo ↔ not). When the worktree is gone it
  offers the main checkout, for agents that can resume there. A session that
  runs in another gg is not opened twice. `ctrl+x` removes a row; the agent
  keeps its conversation.
- gg web has the same window: `alt+r`, ☰ or the palette.
- Not listed: commit messages, reviews, conflict and rebase helpers, and
  one-shot runs such as `claude -p`. Other agents' sessions (Kimi,
  Antigravity, your own commands) are listed when started with Start agent, but
  cannot be resumed.
- gg records the session with a hook on the agent's own command line, for that
  run only; no agent's settings file is changed, and the approval says so.
  `[console] history_key` changes the key. **Settings → "Agent session
  history"**, in the terminal and in gg web, turns the recording on or off
  (`[console] disable_session_history`): it counts from the next session
  started, and the listed ones stay.

### Fixed
- A resume whose agent does not come up leaves the row in the mode and worktree
  it had.
- A Codex command with quotes around its prompt slot (`codex "<prompt>"`)
  resumes its conversation; it opened a new one.
- Leftovers of a gg that was killed are cleaned when the next agent starts, not
  only when the window is opened, and resuming reads no file on the UI thread.

## Branch filters in a workspace

### Fixed
- **`alt+1`…`alt+5` in a workspace act on one repository, and show it.** Each
  repository's heading on the Branches tab carries its own filter mark
  (`[api] ▾1 stale · 12 hidden`); the tab title showed only the viewed
  repository's, so switching one filter off looked like switching off both.
- The cursor stays on its branch when a filter hides or shows rows, or moves to
  the nearest one left in the same repository. It slid into the next
  repository, where the next `alt+1` then acted.
- A repository of the workspace that was not visited yet shows the filter it
  remembers, and `alt+1` there no longer switches on an empty "slot 0".
- gg web: each repository's heading has its own filter chip. A click sets that
  repository's filter without going there; `alt+1`…`alt+5` act on the
  repository on screen.
- A filter changed in gg web shows in the terminal when you switch back to it.

## Enter never deletes by default

### Changed
- **A question that deletes or discards something opens on its safe option**,
  in the TUI and gg web, so `d` then `enter` no longer deletes a branch: move
  to "delete" first. This covers deleting a branch, remote branch, tag or
  branch version, force-deleting an unmerged branch, removing or recycling a
  worktree, dropping a stash or commits, discarding changes, overwriting a
  file, resetting off a branch's commits, and removing bookmarks and shelf
  entries. A generated commit message no longer replaces typed text on `enter`
  (press `y`), and `enter` cancels overwriting a settings file. Option names are unchanged, so CLI flags and
  MCP answers work as before. Push questions keep their order.
- In a workspace gg web's GitHub send confirmation starts with the repository
  name too, and the TUI's counts the name when it fits the text to the screen.
- The repository switcher (`R`, and gg web's switcher and workspace picker)
  tells same-named repositories apart: `api (shop)`, `api (billing)`. The
  filter matches that text.

### Fixed
- gg web: `esc` answers the "Replace the commit message you typed?" question.

## Text templates: default values, a window that keeps its height

### Added
- **A template variable can have a default: `<user:URL=as before>`.** The fill
  step shows it as dim text in the empty field; `enter` accepts it, typing or
  pasting replaces it. An empty value means the default everywhere (TUI, gg
  web, `gg template render`, which then needs no `--set` for it). One label
  used several times is one variable, and its first non-empty default serves
  every use; `<user:NAME=>` is optional with an empty default. The default is
  plain text: one holding `<` is refused on save. Branch prefixes, worktree
  templates and tool commands keep their own rule.

### Changed
- **The text templates window (alt+x) no longer changes height** while its
  list is walked or searched, in the TUI and gg web: it is sized once for the
  whole list, by the tallest text (at most 12 rows, 38% of the window in the
  browser) and the most variable lines.
- A text template whose variable NAME held a `=` now reads it as a default.

## Workspaces: confirmations name their repository

### Added
- **In a workspace, every confirmation about a repository's git state starts
  with that member's name**, as its heading shows it (`[api (billing)] Delete
  branch main?`), in the TUI and gg web: pull, switch, merge, rebase, check
  out, delete branch(es), stash drop, tag delete, discard, cherry-pick,
  reset, version restore and every question an operation asks on the way.
  A question that arrives later names the member the operation started in.
  Outside a workspace nothing changes; prompt texts, the CLI and MCP are
  unchanged (the tag is drawn by the frontend).

## Text templates: search by title

### Added
- **`/` searches the text templates window (alt+x) by title**, in the TUI
  and gg web. Typing narrows the list to titles containing the text (case
  ignored); arrows move among the matches, `enter` keeps the search and gives
  the keys back (`enter`, `e`, `d` act on the shown row), `esc` drops it. With
  a kept search the first `esc` clears it, the next closes the window. A save
  or delete clears the search so the template it lands on is shown.

## gg web: mark branches in the sidebar

### Added
- **The terminal's branch marks, in the browser.** ctrl/cmd+click marks a
  branch in the sidebar (`◆`), shift+click the run from the cursor; on the
  focused list `space` marks and pairs, `m` marks any number, `shift+↑/↓` a
  run, `d` deletes the marked branches and `esc` unmarks all (a second `esc`
  leaves the sidebar). With 2 or more marked, a right-click anywhere in the
  list offers only: delete them, the pair menu (exactly two, the first marked
  is the source), unmark all. The delete is the engine's `DeleteBranches`
  (`delete-branches` on `/api/op`) with its two questions in the dialog.

### Changed
- A question longer than its dialog scrolls inside it (`pgup`/`pgdn`), so the
  buttons stay on screen.

## Branches: mark like Commits

### Changed
- **`space` is the pair key on the Branches tab, `m` marks any number of
  branches** (TUI), the way both work on Commits. `space` marks a branch, a
  second `space` opens the pair menu (merge, rebase, fast-forward, interactive
  rebase, compare, previews) with the branch marked first as the source; `m`
  no longer opens it. `shift+↑/↓` marks a run, `esc` on the tab unmarks all.
  With exactly one mark on another row, `.` also offers Unmark all branches.

### Added
- **Delete several branches at once:** with 2 or more marked, `d` or `.` →
  "Delete N marked branches…". One question names them all (also those a
  filter hides); git's safe delete takes the merged ones, then ONE question
  covers those not fully merged (keep / force-delete, `esc` keeps). A branch
  checked out in a worktree is skipped, one that cannot be deleted does not
  stop the rest, and the result names every branch that stayed, with git's reason when it
  failed (a stale lock is not called "not fully merged"). Each deleted
  branch's tip is in its branch versions, and its AI reviews go with it, as
  for a single delete. The `.` menu then holds only the marks' actions: with
  exactly two, the pair menu too. Engine op `DeleteBranches` (decisions
  `delete-branches`, `branches-unmerged`). e2e scenario `tui_branch_marks`.
- **A question taller than the screen scrolls** (`pgup`/`pgdn`); its options
  and key hints stay in view.

### Fixed
- The pair menu on a workspace's second repository was given an internal row
  key instead of the branch name.
- The full-text strip drawn over a long selected row hid the row's `◆` / `◉`
  mark.

## A Branches row for a worktree on a detached HEAD

### Fixed
- **A worktree on a detached HEAD lost its agents and terminals from the
  Branches tab.** Sessions are listed under the branch their worktree has
  checked out; a worktree with no branch — detached by hand, mid cherry-pick
  or revert on a detached HEAD, a bisect: what an agent does when it rebases
  a stack of branches by picking — had no row, so its sessions were on none
  (a paused `git rebase` of a named branch was never affected: git records
  the branch). Such a worktree now has a row of its own at the top of the
  list, `(detached) <worktree>  <commit>` plus the paused-op mark a branch
  row carries, with its sessions under it. It stays on top under every sort,
  no branch filter hides it, and it is gone when the worktree is back on a
  branch (the cursor follows the session or the worktree's branch row).
  `enter` goes to its commit when the Commits list holds it (commits picked
  there, on no branch, show only from that worktree: the status line says
  `s` goes there, instead of a history search), `s` / `ctrl+s` to the worktree, the `.` menu
  offers both plus Start agent / Open terminal there; a key that needs a
  branch (`b B w W d m ctrl+g`) says `no branch on this row`. `alt+w` visits
  it where it is listed (it used to come last) and every walk lands on it.
  **gg web** shows the same row in the sidebar's branches (click: into the
  worktree and to its commit; right-click: go to worktree, show commits).
  e2e scenario `tui_detached_worktree_row`; the harness gained a `{detach}`
  input step.

## Rendered markdown diff

### Added
- **`N` / `P` in the rendered view step to the next / previous file that can
  be rendered** (TUI and `gg web`), opened rendered at once: of the list a
  diff was opened from, of a stacked diff, or of an overview split's stacked
  files. Files that are not markdown, HTML or a diagram file are passed over;
  one press, no wrap; a file that cannot be rendered after all stays as its
  source, with the reason. Before, choosing another file meant leaving the
  view, moving the cursor and pressing `M` again. Spec:
  `docs/superpowers/specs/2026-12-04-md-rendered-marks-and-file-step-design.md`.

### Changed
- **The rendered diff's two columns mark the changes from the start, and the
  key is `h`** (TUI and `gg web`). Changed rows are tinted red on the old side
  and green on the new one, with the words that differ marked, as one column
  always did; before, two columns opened plain until `m` was pressed. The
  toggle moved from `m` to `h` ("highlight"), because `M` opens and leaves the
  view, and the key line now names it. On a terminal too narrow for the whole
  key line the TUI drops whole entries (diagrams first) instead of cutting
  the last ones mid-word. The choice is remembered as
  before, stored inverted (`no_marks` / `md_no_marks`): a `marks = true` saved
  earlier is no longer read, so everyone starts with the marks on.

### Added
- **`:` takes `line:column` in the rendered view** (TUI and `gg web`). In a
  file whose blocks share a line — a minified HTML page — `:1:2345` lands
  the block holding that byte of the line. Where every block has its own
  line the column changes nothing. Every other go-to-line prompt is as it
  was.
- **Diagram files** (TUI and `gg web`). `M` now reads a file that IS one
  diagram — `.mmd`, `.mermaid`, `.puml`, `.plantuml`, `.pu` — in a diff
  (old drawing, new drawing) and wherever one file is shown. It is drawn at
  once, without the question a markdown file's diagrams ask; `g` shows the
  source for that view and leaves the remembered choice alone. `[ui]
  rendered_diff` leaves such a file's diff as source.
- **`M` in an overview split's stacked files** (`S`): the file the cursor
  is in, rendered, at the cursor's line (TUI and `gg web`). The text as it
  was read, without notes — `S` back to one file gives the view that
  follows the file and draws its notes.
- **A heading whose level alone changed shows in the TUI's rendered diff.**
  The TUI draws every heading level alike, so `## Title` → `### Title` read
  "no changes". It is now a change, and both rows name their level:
  `Title  (level 2)` / `Title  (level 3)`. The tag is not text: a search
  does not find it and a copy does not take it.
- **The one-file rendered view follows its file and shows its notes** (TUI
  and `gg web`). The view `M` opens on a file outside a diff now reads the
  view it was opened over: when the file changes on disk it is rendered
  again and the cursor stays on its source line; a file that is gone keeps
  the last text and the header says so. The file's notes — an agent's
  notes, a review's remarks — are drawn under the block that holds their
  line, with the viewer's keys: `}` / `{` step between them (staying in
  this file), `d` deletes, `r` copies the reference, `enter` (TUI) shows
  the whole note. Blame's rendered view stays the text as it was, without
  notes. In `gg web` the view opens where you were reading: the cursor's
  line while it is on screen, else the first line on screen (also from
  blame).
- **A place inside one long line.** A minified HTML page is one line, so
  every row of its rendered view said "line 1". Blocks that share a source
  line now name their byte column too (`line 1:2345`), and the cursor keeps
  its block across a resize or a re-read instead of jumping to the first
  one. Ordinary files are unchanged. Notes and `:` still address lines.
- **Rendered markdown / HTML outside a diff** (TUI and `gg web`). `M` now
  works wherever one file's own text is on screen, not only in a diff: the
  file viewer (View file), a focused View-file or `F` preview, the file side
  of an overview split, and blame. It opens the same rendered view on that
  one file — one column, nothing marked — at the line you were on, with the
  line cursor, `:` go to line, search, copy (TUI) and `g` diagrams. `esc` or
  `M` goes back. The view's key line shows `[M] rendered` when the file is a
  markdown or HTML file.
- **`[ui] rendered_diff`** (Settings → Rendered diffs; off by default). With
  it on, the diff of a markdown or HTML file opens rendered at once: in the
  TUI `esc` leaves the diff and `M` shows the source; in `gg web` a file you
  open with `enter` or a click shows rendered (walking the list with the
  arrow keys does not). A change the rendered text does not show, a stacked
  diff, and a file that cannot be rendered open as the source diff.
- **Diagrams in the rendered view** (TUI and `gg web`). In the rendered
  view of a markdown file, a fenced block written in **Mermaid**
  (` ```mermaid `, `mmd`) or **PlantUML** (` ```plantuml `, `puml`) can be
  shown as the diagram instead of its source. gg asks first — *"This file
  has N diagrams. Draw them?"* (draw / always / never / not now; esc = not
  now) — and `g` (the **diagrams** button in `gg web`) switches them on and
  off at any time, remembered. A changed diagram shows WHOLE, old picture
  and new picture, never line by line; two sources that draw the same
  picture are no change; a diagram that cannot be drawn keeps its source
  and the header says why. Mermaid is drawn as text (flowcharts, sequence and ER
  diagrams — nothing to install) by a short-lived child process of gg that
  ends itself past a memory or time limit: a hostile diagram cannot take gg
  down. PlantUML is a separate
  program: gg runs it sandboxed (`PLANTUML_SECURITY_PROFILE=SANDBOX`, an
  empty working directory, time and size limits), refuses a version too old
  to honour the sandbox (before 1.2020.26), and — when it is missing —
  offers the install command for this system (`brew install plantuml`; apt
  only when its version is new enough; scoop on Windows): the TUI runs it
  in the terminal on your confirm, `gg web` shows it with **copy** and
  **check again**. In a terminal PlantUML draws sequence diagrams only; in
  `gg web` every PlantUML diagram is a picture. New package
  `internal/diagram`; new dependency `github.com/AlexanderGrooff/mermaid-ascii`
  (MIT). Spec: `docs/superpowers/specs/2026-12-03-md-diagrams-design.md`.
- **HTML files in the rendered view** (TUI and `gg web`). `M` in the diff of
  an `.html`, `.htm` or `.xhtml` file shows the TEXT a browser would show —
  headings, paragraphs, lists, quotes, preformatted text, tables — for the
  old and the new version, the changes marked; a change that only touches
  the markup (a re-indented block, a renamed class, a wrapper element) is no
  change. It is the markdown view: the same layouts, keys, search, copy,
  line cursor, `:` go to line and review notes, each row naming its real
  source lines. Nothing in the file runs and nothing is fetched: the head,
  scripts, styles, templates and hidden elements show nothing, an image is
  its alt text, and only an http(s) link keeps its destination. A page that
  shows no text (one built by its scripts) says so instead of opening blank.
  The TUI's `.` row reads **Rendered HTML**; gg web's action is now named
  **rendered view** (palette, ☰ menu, help). New pure package
  `internal/htmldoc` (HTML → the markdown block tree, on the tokenizer of
  `golang.org/x/net/html`, BSD-3-Clause); `mddiff.KindOf` is the one rule
  for which files get the view. Spec
  `docs/superpowers/specs/2026-12-03-html-rendered-diff-design.md`.
  Review fixes: a page whose `</head>` is left out no longer reads as
  empty; a self-closing tag (XHTML) no longer swallows what follows it; a
  newline entity inside `<pre>` no longer shifts line numbers; a space just
  inside a styled element is no change; `colspan` past the table's width,
  a caption after the rows and cells without a row keep the table a table.
- **`M` in a diff shows a markdown file rendered** (`.md`, `.markdown`,
  `.mdown`): the old and the new version as formatted text instead of
  source, with the changes marked. The two versions are compared by what
  they RENDER to, so a change that only touches the formatting — a
  re-wrapped paragraph — is no change. `tab` switches between two rendered
  columns (old │ new) and one column (a changed stretch shows its old rows
  `-`, then its new rows `+`); each column is at most `[ui] reading_width`
  wide, like an overview. `m` tints the changed rows in two columns, `f`
  keeps only the changed rows with three around each, `n`/`p` step change
  to change, the wheel scrolls, `esc` (or `M`) returns to the diff where it
  was. tab, m and f are remembered per machine. In a stacked diff it shows
  the file the cursor is in. Also the `.` menu's **Rendered markdown** row
  (the diff footer has no room for the key). A file over 256 KB, or one
  whose diff skipped alignment, is refused with a notice.
- `markdown.Options.SoftBreaks`: the parser's file mode — a newline inside
  a paragraph is a space, and only two trailing spaces or a trailing
  backslash break the line. Forge text (`Parse`) is read as before.

- **Search, copy and word marks in the rendered view.** `/` and `@` find
  text in the rendered rows, `]` / `[` step the hits, the header shows the
  query and `i/N` (rows hidden by `f` are not searched). `v` selects
  rendered text to copy — the same selection mode as every other view: a
  wrapped paragraph copies as one line, a list's hang indent is left out;
  it stays in one column (the new one; `tab` switches while selecting).
  Inside a changed row the words that differ are emphasised — always in one
  column, with `m` in two; text that only changed its look (bold → plain)
  marks the runes that look different. `esc` backs out one thing at a time:
  a typed search, the selection, a kept query, the view.

- **A line cursor, go to line and review notes in the rendered view.**
  Every rendered row knows the source lines it came from (a code line and a
  table row exactly; prose its block's lines), so the view has a line
  cursor (`↑`/`↓`, pgup/pgdn, home/end; `alt+←`/`alt+→` pick the column in
  two columns) and the header names its source line. `:` + a number lands
  the row rendered from that line (opening the folds for it). The diff's
  review notes show as the same boxes under the block that holds their
  line (a fold that hides one is marked ◆), and the diff's note keys work
  on the cursor's block: `c` add (one line: the row's own, or the last line
  of its block), `E` edit, `R` reply, `x` resolve / reopen, `o` fold,
  `}` / `{` next / previous note. A note written here hangs off the same
  source line in the diff. The view re-reads its text when the diff under
  it reloads. `v` now starts at the cursor; `↑`/`↓` move the cursor rather
  than scroll (the wheel scrolls).
- `markdown.Options.Lines`: the parser stamps each block with its source
  line range (`Block.Line` / `End`); off by default, so the forge wire
  shape is unchanged.

- **gg web: `M` in a diff shows a markdown file rendered too.** The same
  view as the TUI's, over the diff pane: the **rendered** button (shown for
  a markdown file), `M`, the command palette or the ☰ menu open it for the
  file being read — any diff: a commit, the working tree, a merge preview, a
  comparison, a review, a stack's file. `tab` two columns ↔ one column, `m`
  tint + word marks in two columns (one column always marks), `f` changed
  rows only (a `⋯ N unchanged rows` line opens on a click), `n` / `p` or
  `.` / `,` step change to change, `/` `@` `]` `[` search the rendered text,
  a drag selects one column only, `esc` / `M` / close returns to the diff
  where it was; every key has a button. The three choices are remembered.
  The browser wraps the text itself, so the page compares whole rendered
  UNITS (a paragraph, a heading, a code line, a table row) instead of the
  TUI's wrapped rows: the changes are the same, a "row" is a paragraph. A
  paragraph that only changed its look (bold → plain), a list item
  renumbered by one inserted above it and a task ticked off still pair with
  themselves. New pure package `internal/mddiff` (units, alignment, word marks)
  and `POST /api/mddiff`, which renders the lines the page already shows.

- **gg web: a line cursor, go to line and review notes in the rendered
  view.** A cursor sits on one paragraph, code line or table row (arrows,
  `j` / `k`, page keys, a click; `←` / `→` choose the old or the new
  column) and the header names the source lines it was written on. `:` goes
  to a line of the new version; a line that renders nothing (a blank, a
  fence) lands the next thing after it. The diff's review notes are drawn
  under the block that holds their line, as the same boxes: `c` writes one
  on the cursor's block (a paragraph's last line, a code line's or a table
  row's own), `E` edits, `R` answers, `z` / `Z` fold, `}` / `{` step
  between threads, `a` hides the agents' notes, and a right-click on a
  thread opens the diff's menu (resolve, mark, links, remove). The view
  keeps no notes of its own: it shows the diff's, follows them when they
  change (a note from the CLI appears while the view is open), and a thread
  folded here is folded in the diff.

### Fixed
- **Settings said "rendered diffs off" while they stayed on.** With `[ui]
  rendered_diff = true` in a repository's own config, switching the setting
  off in Settings writes the global file — and the repository's value still
  wins. The row now stays "on" and Settings says why: "rendered diffs saved
  off globally; this repo's settings turn them on" (TUI and `gg web`).
- **A block that starts on the line an earlier block ends on lost the
  cursor on a resize or a re-read** (`<p>a⏎b</p><p>c</p>`: the cursor on
  "c" moved to the paragraph before). Such a block now carries its column
  (`line 2:9`), and a block's place is where it starts. TUI and `gg web`.
- TUI rendered view: a diagram inside a list or a quote that is cut at the
  column now says "diagram cut" in the header (only a top-level one did),
  and a changed nested diagram is compared whole, old picture and new, not
  row by row.
- TUI rendered diff: the focused change (`change 3/7`) no longer moves to an
  earlier change on `tab` or a resize.
- TUI rendered view: each version of the file is parsed once when the view
  opens (it was parsed up to four times, and again on every `tab`, `f` and
  resize).
- **gg web: a note on a working-tree file edited since its diff was read is
  refused** instead of landing on whatever line now has that number (the
  diff pane and the rendered view). The page does not re-read an open
  working-tree diff when the file changes on disk; the note write now
  checks that its lines still read as shown and says to open the file again.
- **gg web: `a` (hide the agents' notes) in a stacked diff** repainted
  nothing until the next refresh.

Not in this step: HTML files and diagrams.

## Branch `*` after a switch

### Fixed
- **The `*` in Branches moves with a branch switch at once.** After `s` on
  a branch (and after a merge or rebase that paused and resumed) the `*`
  could stay on the branch you left until the next refresh, and so did the
  `*name` in Commits; gg then refused to delete the branch you had left and
  offered the actions meant for other branches on the one you were on.
  The mark was re-derived from the worktree list, which is re-read at the
  same moment and often landed later. A branch list read through the
  worktree on screen now keeps git's own mark, and the worktree list moves
  the mark when it arrives.

## Fetch on start

### Added
- **gg fetches all remotes once when it opens a repository, in the
  background, so a branch that is behind its remote says so.** The `(↓N)`
  count on a branch row is measured against the local copy of the remote
  branch, and until now nothing refreshed that copy unless you pulled or
  pressed `f` on Remotes — `main` could be far behind `origin/main` with
  nothing on screen. The fetch starts after the first screen is up, shows
  `⟳ fetch…` in the status line, and re-reads Branches, Remotes and the
  commit list when it lands. Once per repository per session; in a workspace
  every loaded member gets its own, one after another, the one on screen
  first. On by default: **Settings → Fetch on start** (TUI and gg web), or
  `[refresh] disable_fetch_on_start = true`. Independent of the auto-refresh
  master switch and of the `fetch` interval. gg web does the same for the
  repository its page shows.
- **A fetch nobody asked for never makes you wait.** Any operation that needs
  more than a read — from the terminal, the web page, an agent tool, an AI
  task — cancels a running background fetch of that repository and goes
  first (`domain.FetchUnattended`). The fetch also takes the repository only
  when it is free (it never queues, so no read stalls behind it), gives way
  the moment anything waits behind it (an operation that needs the working
  tree only mid-run), and is terminated together with the helper processes
  git started, so the repository frees at once rather than after git's 2 s
  cancel grace. It is tried again when things are quiet, with a pause that
  doubles per repository (5 s up to 2 min) — a fetch restarts from nothing,
  so in a repository you are busy in it completes in the first quiet stretch
  as long as the fetch itself. It gives up after 10 minutes on a remote that
  never answers. The interval fetch and the workspace member fetches yield
  the same way, where before an operation started outside the TUI's own keys
  could queue behind them. The start fetch also runs outside the TUI's single
  background lane, so panels keep refreshing during a long fetch.

### Changed
- **Background fetches no longer trigger git's auto maintenance or a
  credential window.** Every fetch gg starts on its own runs with
  `maintenance.auto=false`, `gc.auto=0` and `credential.interactive=false`: on
  a very large repository an unprompted fetch could otherwise start a repack
  that runs for minutes. They also no longer offer the stale-fetch-mapping
  repair (it asks a question nobody is there to answer). A fetch or pull you
  start is unchanged.

## Recycle a worktree waits out another program's git lock

### Fixed
- **Recycling a worktree with "discard" no longer fails halfway because
  another program touched that worktree's git index.** An IDE, an agent or
  a terminal running `git status` there holds `index.lock` for a moment.
  When that moment fell between the discard and the branch switch, gg
  reported "Unable to create … index.lock: File exists" although the changes
  were already gone, and only a second recycle switched the branch. Now
  every step of the recycle (and its up-front lock check) waits for such a
  lock, up to 15 seconds, with "waiting for a git lock" on screen, and only
  a lock still held after that is refused. The same applies to the commit
  and shelve answers and to pull's discard/shelve answer.
- A recycle whose reset is refused no longer deletes the untracked files
  anyway (it left the worktree half-discarded), and a switch refused after
  the changes were committed, shelved or discarded says so, naming the
  branch the worktree is still on.

## gg web: a search box in every sidebar section

### Added
- **Every sidebar section has a search box under its header** — branches,
  remotes, worktrees, previews, tags, stashes, reflog, bookmarks and shelf
  (pull requests keep their own forge search). Typing narrows the list to
  the rows whose name holds the text, case-insensitive. Remotes, tags and
  the reflog are searched by the server across the whole list, so a branch,
  tag or reflog entry past the shown page is found too. A search also finds
  rows the branch filter hides. `esc` clears the box, a second `esc` (or
  `enter`) leaves it; `/` on a focused sidebar row puts the caret in its
  section's box. A remotes search with no match offers "look for … on the
  remote", which opens the check-out-remote-branch picker with the text.
  The box hides while its section is folded or empty.

### Changed
- The stash filter is now the stashes section's search box (the header's
  `/` control puts the caret in it) instead of a row that appeared on demand.

### Fixed
- **The tags section's last row, `… show 100 more`, loads the next 100
  tags.** It read "… more (capped at 100)" and did nothing when clicked.

## gg web: check out any remote branch by name; the Remotes list pages

### Added
- **`check out remote branch…` in the command palette (ctrl+p)**, the ☰
  menu and every remote row's menu (it replaces "browse remote branches…").
  Type or paste a branch name — `feat/x`, `origin/feat/x` or a full ref —
  and check it out, staying put or switching. The list now holds EVERY
  branch on the remote, the tracked ones flagged "tracked", with an exact
  name first so enter takes a pasted one. Before, it listed only branches
  the fetch refspec had never fetched, so on an ordinary clone it said
  "every branch on origin is already tracked" and no pasted name matched.
  With several remotes, a pasted `origin/feat/x` goes straight to origin,
  and a bare `feat/x` keeps every remote listed and is looked for in the
  one you pick. A tracked branch checks out from its remote-tracking ref;
  one not fetched yet is fetched first — with a per-branch fetch mapping
  only when the fetch refspec is narrowed (an ordinary clone's config is
  left alone). An unreachable remote still lists the tracked branches.

### Fixed
- **The Remotes section's last row, `… show 100 more`, loads the next 100
  branches.** It read "… more (capped at 100)" and did nothing when
  clicked. The grown list survives refreshes and sort/filter changes.
- **The checkout menu of the remote-branch picker can be clicked.** It
  opened underneath the picker.

## TUI: F's preview is no longer hidden under a docked agent console

### Fixed
- **With an agent console docked in the right column, F's window now shows
  the file preview there.** Before, the preview opened under the console:
  the console stayed on screen, and enter handed the keys to a preview you
  could not see — the footer switched to the file keys while nothing moved.
  The console now steps aside for the preview, as it does for the stash
  list and a commit's file preview; the session keeps running.

## TUI: y copies the whole message from the [E] viewer

### Added
- **`y` in the `[E]` message viewer (Last error / Full message) copies the
  whole text to the clipboard** — the message line by line, not the rows
  the box wrapped it into. The box says "Copied the message" (or why the
  copy failed) in the same band `s` uses for its "saved to …" note, and a
  `[y] copy` line sits above the hints. `s` still writes the text to a temp file.

## TUI: a fetch shows which branches fell behind

### Fixed
- **After a fetch the Branches rows show `(↓N)` for a branch now behind its
  upstream, and the header's `(↑ ↓)` counts move too.** Before, a fetch
  (`f`, the background fetch, a workspace member's fetch) re-read only the
  remote-tracking list: the Commits panel showed `origin/main` ahead of
  `main` while the `main` row said nothing until `r`. The header's counts are
  taken from the same branch read — no extra `git status`.

## TUI: Not now on the paused-operation prompt holds until the operation ends

### Fixed
- **Not now (esc) on the "⏸ rebase paused — all conflicts resolved" window
  keeps it closed for the rest of that operation.** Before, a rebase that
  stopped on conflicts again at a later step (an agent resolving step by step)
  popped the window at every resolved step. Now the ⏸ segment in the bottom
  bar is the only reminder until the rebase/merge/cherry-pick/revert ends; the
  next operation asks again, and `x` still continues or aborts it any time. The window says
  so in a new line.

## The Files panel's Review row can be deleted from its . menu

### Fixed
- **`.` on the Files panel's Review row (`✎ Review: …`) offers the review's
  own menu: Open review · Copy gg link · Delete review.** Before, it showed
  the file actions of the panel (Mark file, Discard changes…, Stage all
  files…), so the review of the working changes could not be deleted there.
  Delete asks first; the row and its ✎ marks go with the review.

## gg web reaches every worktree of the repository on screen by a click

### Fixed
- **A click on a gg web Branches row whose branch is checked out in another
  worktree switches into that worktree**, then shows the branch's tip. Before,
  this worked only for another repository of a workspace; for the repository
  on screen the click only jumped to the tip, so its second worktree could not
  be reached from the Branches list. The right-click menu does not switch (it
  offers *go to its worktree*).
- **A click on a Worktrees row, or enter on the sidebar cursor, switches into
  that worktree**, as enter does on the TUI's Worktrees tab. Before, only the
  right-click menu's *switch here* did. A click on the worktree on screen does
  nothing.

## Delegated investigations answer from the code

### Changed
- **An *investigate* worker works out the change, not the ticket.** gg-delegate now
  says the user has read the ticket: for a ticket that asks for a change, the
  worker finds the code it touches, what exists, what is missing and how to make
  the change, file by file, with anchors. The brief's `## Task` names concrete
  questions (never only "investigate the ticket"), the worker keeps working after
  it shows the task, and the result's first line is the answer — never a
  restatement of what the ticket asks for. The worker's start line says the same.

## Agents show the task and the result, never their rules

### Changed
- **A worker shows its task, not its brief.** gg splits a delegated brief in two:
  the task the user reads and the rules only the worker follows (`## Rules`,
  `## Do not`, `## Done when`, `## Files`). The worker prints the task under
  `Task` (was the whole brief under `Instructions`), and the Brief overview shows
  the task only. `agent_task` returns `task` and `rules`; `gg agent task` prints
  the rules after a `--- Rules` line. The worker shows its rules only when the
  user explicitly asks for its instructions.
- **Briefs no longer copy the repository's rules.** gg-delegate tells the overseer
  to leave out the repository's code style, test conventions and commit trailers:
  the worker reads AGENTS.md / CLAUDE.md in its worktree itself.
- **Every gg skill keeps process text out of what the user reads.** The review,
  cross-review, overview, delegate and review-notes skills say: the user reads the
  task and its result, never the instructions, the rules followed or the steps
  taken. The suggested review meta drops `intent` ("what made you write this
  note"), which showed the reviewer's method as a line on every remark and in
  GitHub comments. gg-overview no longer names the gg binary in every reply.

### Fixed
- **gg web: no data race when a workspace member is dropped** while it is still
  being opened (found by the race gate).

## TUI: the pull confirm names the branch before the status lands

### Fixed
- **`p` names the current branch at once.** Right after switching to a workspace
  member (or opening a big repository), the first `git status` can take seconds;
  `p` on the current branch asked a bare "Pull? …" until it landed. It now names
  the branch the Branches list marks as current.

## gg web: the External tools window is readable

### Changed
- **The window opens on what the notice announced.** Template updates to review
  used to sit below every tool's rows, out of sight. They are now on top, with the
  cursor on the first; `t` or `k` answers one and opens the next, and the bar's
  notice count follows.
- **One tool at a time.** The flat list of every tool × category is now a list of
  tools and the chosen tool's commands, grouped by what they are for ("Resolve
  conflicts", not `conflict_complete`), with the tool's name no longer repeated on
  each row.
- **Each command says where it stands:** added, update available, not added,
  unsupported or broken. Only a command not added yet has a tick box: a tick on a
  configured row used to do nothing. The separate "configured commands" list is
  gone; its facts moved to the rows, and commands no detected tool offers appear
  under "Your own commands". The command shown is the one in your config, not the
  catalog's.
- **Adding stays open**, so the added rows read "added" in place of a status line
  behind the closed window.

### Fixed
- **`!` closes the notification centre again.** A second press closed it and
  reopened it at once.

## Delegated work: briefs and overviews hold only what the user needs

### Changed
- **A worker's brief no longer repeats the worker protocol.** The user reads the
  brief as a tour, but gg-delegate's template asked for standing rules there: the
  limits of the kind, how to report, how to ask a question. The template now holds
  only what is specific to the task; the overseer reads the brief as the user will
  and deletes each line that would be true for any task.
- **The worker protocol carries those rules.** It now says that no kind pushes,
  merges, stashes, switches branch or changes a ticket or pull request unless the
  brief asks, that an oversized fix stops and asks, and that the report records the
  checks that ran.
- **Overviews and reports leave out process text.** gg-overview and the worker
  protocol tell the writer to omit the task's text, instructions to an agent, the
  rules followed and the steps of the process.
## gg web main menu order

### Changed
- **The ☰ menu's Actions group now ends with compare with link and the merge
  previews,** and **settings…** opens the Config group.

## gg web command palette scrolling

### Fixed
- **The selected row stays in sight in the command palette.** Pressing down past
  the visible rows moved the selection out of view, because the list did not
  scroll with it. This also covers the repository list and the command picker in
  Settings → **top bar buttons**, which share the list.
- **The palette reopens at the top.** After scrolling down and closing it, the next
  open started on the first row with the list still scrolled, so the selection was
  out of view.

## gg web: your own buttons in the top bar

### Added
- **Up to ten command-palette commands as top bar buttons.** They follow `refresh`
  after a separator line, in the order you choose in Settings → **top bar buttons**
  (add, move, remove; every change applies at once). The list is `[web] toolbar`
  in the global config only: a repository's own config cannot set it.
- **Short of room, buttons move into `⋯`,** from the end, and its vertical menu opens
  below it, so the worktree path stays whole. Only with every button inside `⋯` is the
  path cut in the middle (the full path is in its tooltip). With no custom buttons
  the top bar is unchanged.

## gg web branch menu: copy gg link and copy commit sha

### Added
- **gg web's branch menu copies a branch's gg link and its full commit id.**
  *copy gg link* names the branch's tip (`gg://<repo>@ref:<branch>`), so the
  link follows the branch as it moves. *copy commit sha* copies the full id,
  next to *copy commit id*'s short one. Both match the terminal's rows.

## gg web create branch from a row, with a prefix

### Fixed
- **A prefix in gg web's create-branch dialog names the branch you opened it
  from.** With "create branch from here…" on a branch or commit, `<parent-branch>`
  used the active worktree's branch, so `<parent-branch>_BCK` named a backup of
  the wrong branch. It now uses the dialog's start point, as the terminal does.

## gg web focus ring and context menu keys

### Fixed
- **The gg web focus border shows all four edges.** The selected top or bottom
  commit row and the file list's header covered part of it.
- **gg web's alt+w, alt+q and alt+s give the keyboard to the Branches list at a
  worktree stop, as the TUI does.** The list shows, its cursor is on the
  worktree's branch and it takes the keys. A session stop leaves the keys with
  its console. As in the TUI, alt+w's first press goes to the shown worktree's
  row when the list does not have the keys or its cursor is elsewhere, and the
  next press steps.

- **alt+letter in gg web no longer opens the browser's menu.** alt+b opened
  Firefox's Bookmarks while also working as gg's key. alt+letter and alt+digit now
  stay with the page on every surface; AltGr and macOS's option still type.

### Changed
- **↑ and ↓ wrap round a gg web context menu.** ↑ on the first row goes to the
  last, and ↓ on the last goes to the first.

## ctrl+p opens the agents popup

### Added
- **The command palette has an entry for the `ctrl+\\` popup:** *Agents, AI tasks,
  overviews & notes…* in the TUI's and gg web's palette. The TUI's entry shows
  the key `[console] sessions_key` sets.
- **The TUI's command palette has Quit,** as gg web's has. It asks first when
  agents or AI tasks are still running, as `q` does.

## gg web has one keyboard focus

### Fixed
- **Tab, clicks and keys in gg web agree on what is focused.** Tab walked the
  browser's buttons while the arrows drove the commit list, so a button could
  keep the focus and enter pressed pull or push as well as opening a commit.
  Tab / shift+tab and ←/→ now move between the controls on screen (sidebar,
  commit list, diff, file list), a click focuses the control under it, the
  focused one has an outline, and it alone takes the keys. A mouse press
  leaves no page button focused, and tab inside a popup stays in the popup.
- **ctrl+p in gg web no longer opens the browser's print dialog.** Whatever is on
  screen, and with caps lock on, the key stays with gg.
- **gg web's alt walks go down the Branches list.** alt+w, alt+a, alt+t, alt+q and
  alt+s followed the Worktrees section's own sort; they now follow the Branches
  rows top to bottom, as the TUI does.
- **Text selected in a gg web console can be copied.** Every new frame of the
  screen wiped the selection, and ctrl+c went to the program as an interrupt. A
  selection now holds the screen still until you copy, type or click, and ctrl+c
  or ctrl+shift+c copy it. With nothing selected ctrl+c is still the program's.

### Added
- **The gg web sidebar has a keyboard cursor.** ↑/↓ j/k, pgup/pgdn and home/end
  walk its rows and section headers, enter does what a click does (a header
  folds), `.` opens the row's menu, →/esc go back to the list. Right-click menus
  walk with ↑/↓ and enter.

### Changed
- **A click on a commit or a file keeps the focus there.** The arrows go on
  walking that list; the file list beside a diff keeps the diff on its cursor.
  Enter still goes on to the next stage.
## Which binary is this?

### Added
- **`version` in the command palette (`ctrl+p`), in the TUI and in gg web**: shows the
  running binary's version, commit, build time, path and platform. `build.sh`,
  `build.cmd` and releases stamp the build time. A plain `go build` has no stamp, so
  it shows the binary file's time and says so.

### Changed
- In the command palette, a command whose full name you typed comes first, so
  `version` + `enter` opens Version rather than Branch versions.

## gg web terminals are readable

### Fixed
- **The terminal in gg web has its own colour palette.** It painted the raw xterm
  values, so a shell prompt's blue and red came out as navy and maroon on a dark
  panel. The 16 basic colours now use a palette made for that panel, and only the
  terminal uses it. Text a program paints on its own background keeps the program's
  colours, and so do 256-colour and true-colour values outside the basic 16.

## Paused worktrees are visible from anywhere

### Added
- **Every worktree says when an operation is stopped in it**, in the TUI and in gg
  web, on its Worktrees row and on its branch's row, for every member of a
  workspace: `↻ rebase in progress`, `⑂ merge in progress`, and `✗ rebase conflict`
  / `✗ merge conflict` while conflicts hold it (cherry-pick and revert too).
- **A notice for each one elsewhere** (`!`): which worktree, with a button that
  switches to it. A conflict is a new notice even after "rebase in progress" was
  dismissed, and the notice goes by itself when the operation ends. The worktree
  on screen keeps its own banner and raises none.

### Fixed
- The marks follow a paused operation live with auto-refresh on, whatever the
  `[refresh]` worktree settings say: a merge or rebase starting, stopping or ending
  in any worktree, and a conflict being staged, re-read the worktree rows and nothing
  else. On a filesystem gg cannot watch (WSL `/mnt`) they follow the next refresh.

## Shift+click a run of files in gg web

### Added
- **The working-tree file list in gg web selects like any file list.** A click
  selects that file alone and clears the rest; ctrl+click adds or removes one;
  shift+click selects from the selected row to the clicked one, in place of the
  selection, so it can shrink (ctrl+shift adds the run). Runs cross Changes, Staged
  and Untracked, skipping conflict rows and rows a filter hides. Esc, or a click
  beside the files, clears. `m` still marks one from the keyboard.
- **Right-clicking a selected file offers the set first**: stage N, unstage N, clear
  marks and discard N head the menu. Right-clicking a file outside the selection
  replaces the selection with that file.

### Fixed
- **A marked file is visible**: the mark was a faint tint, and the row just clicked
  lost it to the hover colour, so a ctrl+click looked like nothing happened. Marked
  rows are strongly coloured, and the header says `N marked · right-click`.

## Memory documents

### Added
- **A text with no file, for other agents in the same gg.** `gg session overview
  add --title "…" --memory --plain --background --text "…"` leaves it in the
  running gg and prints its `gg://` link; another agent reads it with `gg overview
  show <link>`, also from another worktree. It is gone when deleted or when gg
  exits, and with no gg running the add is refused and writes nothing.
- **ctrl+\\ `n`** writes one by hand, in the TUI and in gg web: a title and a text.
  It opens full-screen as written. The tree tags it `memory`; `y` copies the whole
  text and the link copies stay as for any overview.
- Backing is decided per overview, not per worktree. `--plain` and `--text` also
  work on file-backed overviews, and `--json` on add and set gains `link` and
  `backing`. The JetBrains plugin does not see memory documents, and they have no
  HTML export.

## Workspaces in the web page

### Added
- **The agent window on screen follows a switch of interface, both ways.**
  Switch to the web UI with an agent window open in the terminal and the page
  opens it; switch to the TUI and the terminal shows the one the page showed,
  or none if the page showed none. The side you leave no longer keeps its own
  behind the block. A hosted page reloaded while active reopens its agent window.
- **The web page opens workspaces, hosted and standalone.** `gg --web
  --workspace shop` and `gg web --workspace shop` open one; `gg --web` and
  `gg web` in a member repository ask which to open on the page (esc = the
  repository alone). The Branches and Worktrees lists group every member under
  a `[name]` heading; a click on a heading goes there, and an action on another
  member's row goes there first. Switching between members does not reload the
  page: the console, the open files and a half-typed commit message stay.
- **`alt+w`, `alt+a`, `alt+t` and `alt+s` run over every member;** `alt+S` keeps
  to the member on screen. `R` opens the repository list on the page, workspaces
  first. The palette offers **Workspaces…** (the TUI popup's screens and keys)
  and **Leave workspace**; running sessions in a member being dropped ask first.
- Sleeping members' lists stay current while the page is active, with no reads
  added to a refresh of the member on screen. Page Settings name the repository
  each section writes to: `[ui]` the settings repository, the rest the member on
  screen.

### Fixed
- **Bug hunt on workspaces in the page.** A refused change now changes nothing:
  no session stopped, no workspace closed, no switch away, and a `workspaces.toml`
  that cannot be read says so instead of reading as empty. Dragging within a
  sleeping member moves there before its merge and rebase rows. A member's solo,
  open commit and previews stay with it; a click back during a switch wins; a
  member that came back takes one click. In the terminal, Commits no longer comes
  up empty after a page's member switch, a member only visited from the page still
  gets its first read, leaving from the page raises no launch question, and opening
  a workspace asks about sessions before anything moves. Standalone: a slow member
  delays neither the port nor the page; fetched sleeping members show their new
  behind counts; a member deleted, renamed or recreated is noticed; the settings
  repository's sort and graph take effect, and a deleted one is not written back.
  Watchers see nested branches, a repository's first worktree and a linked
  worktree's switch or move. `gg web` refuses a stray positional.

## One active interface: the terminal or the web page, never both

### Changed
- **A gg process now shows either its terminal UI or its hosted web page.**
  The other side is blocked: it says which one is active and offers two
  buttons, Activate and Quit. No other key or click reaches it, its server
  refuses a blocked page's requests, and it makes no git calls. Agents,
  consoles and AI tasks keep running through a switch, and an AI task's result
  applies when the side that started it is active again.
- **Switch to web UI** replaces *Open web UI in browser* in the palette and
  *Open in browser* in Settings → Web page, and asks first. The page's palette
  and ☰ menu gain **Switch to TUI**. A switch is refused while an operation
  runs, closes open windows, and follows you: the page opens on the worktree
  the terminal was looking at. The browser opens only if no tab is connected.
- **`gg --web` starts with the web UI active** and opens the browser. `[web]
  serve` still only has the page ready, with the terminal active. A page that
  cannot start leaves the terminal active with the error on the status line.
- **`gg session` reaches the active side**, also for an agent started before a
  switch. `--to <blocked side>` is refused. `gg open --web` makes the web UI
  active, without asking; `gg open` sends the link to the active page.
  `gg session status` reports a blocked side, and the `gg_ui_state` session
  gains `interface`.

## gg web: a worktree paused mid-rebase stays under its branch

### Fixed
- **gg web showed a worktree whose rebase stopped on a conflict as a bare
  `(detached)` tree**, as the TUI did before: its branch row lost the
  worktree path, switching to the branch failed in git instead of offering
  to go to that worktree, the commit menu offered a branch delete git
  refuses, and alt+w / alt+q landed on no branch row. `/api/worktrees` now
  carries the branch a paused rebase rewrites (`rebasing`) and the page
  treats the tree as holding it; the Worktrees list shows
  `<branch> (rebasing)`.

## TUI: a worktree paused mid-rebase stays under its branch

### Fixed
- **A worktree whose rebase stopped on a conflict dropped out of the
  Branches tab** (in a workspace and in a single repository): git lists a
  rebasing tree detached, so its branch row lost the worktree path, the
  viewed-tree `:` marker and its agent-session sub-rows, a branch filter
  could hide the branch, and alt+w walked the tree last. gg now reads the
  branch a paused rebase is rewriting (its `head-name` file, either rebase
  backend — no extra git call) and keeps the tree under that branch; the
  Worktrees tab shows it as `<branch> (rebasing)` instead of `(detached)`.
  alt+w / alt+s landing on that tree put the cursor on its branch row again.
- **Restoring a branch version could strand a paused rebase of that
  branch**: the ref moved under it and `git rebase --continue` then failed
  to lock the branch. Restore now refuses, naming the worktree. Recycling a
  worktree onto a branch another tree's paused rebase holds is refused
  before the dirty-tree question (it used to discard/commit/shelve first,
  then fail in git).

## TUI: filtering a workspace's Branches/Worktrees tab no longer panics

### Fixed
- **Typing a `/` filter in a workspace's Branches or Worktrees tab panicked**
  (`index out of range` in `branchList.branch`) when the tab was sorted and
  the query shrank the grouped list below the cursor's old row — e.g. two
  members each holding a branch with the typed substring. The grouped tabs
  are rebuilt filtered, so the cursor's row number meant nothing in the new
  list; the filter now remembers the cursor row's place in the unfiltered
  grouped list and re-seats it on the first match at or after it (wrapping
  to the first match, never onto a member heading). Unsorted tabs did not
  panic but sent the cursor back to the top match instead of the one below
  it; that is fixed too.

## gg web: opened review and commit overviews join the ctrl+\ tree

### Added
- **gg web's ctrl+\ "Overviews & notes" tree lists the review and commit
  overviews you open**, as the TUI's does (spec
  `docs/superpowers/specs/2026-10-29-web-stored-overview-tree-design.md`): a
  stored review's overview or a commit's / branch's permanent overview is
  now an entry of the page's shared open-files list (every tab sees it),
  `○ Overview: <label>  overview · <n> anchors`, never pushed out over the
  cap. Expanded, its files show at its commit (`@ <sha7>`; a working
  review's: `working tree`); `enter` reads it again and shows it, on a file
  at that file's first anchor; `y` copies its gg link; `D` says there is
  nothing to delete. `esc` closes it, `ctrl+]` sends it to the background —
  after that `esc` backgrounds it again — and `x` closes it in every tab.
  One deleted since is closed with "that overview (review) no longer
  exists"; a deleted permanent overview also leaves the list on the page's
  next note-counts read. `gg session files` lists it as an `overview`.
  (Supersedes the 2026-10-19 note that the web's list holds session
  overviews only.)

## gg web: `#` switches to a link's checkout

### Added
- **gg web's `#` asks to switch to a link's other checkout**, as the TUI's
  does: a link into another worktree or repository shows `that link names
  another checkout: <path>` with **switch there** (enter) / **stay** (esc);
  switching goes there through the page's own switch and lands the link
  once it has loaded (a repository link only switches). It used to say
  "open gg web there". A note's link opens the same way.

## Overview-link fixes

### Fixed
- **An agent steering gg web to an overview that is gone is told so**:
  `gg session navigate` / `gg open --web` print `web: overview <id> no
  longer exists` and exit 1 instead of `web: sent` (the page still says
  so too). The page's other refusals on this path — the ask to switch
  worktree, a retired verb's fix — now reach the agent the same way, as the
  TUI's do.
- A Switch in a standalone gg web no longer loses the overview it replays
  when a tab asks for it before the new worktree's documents are read.
- Opening a session overview link from `#` (or a start-at) no longer
  reorders gg web's open files on the server before the page opens it; a
  steered one is landed by id only, never an open file named like it.

## gg web: overview links

### Added
- **gg web copies every overview's gg:// link**, from the places the TUI
  does: `y` (and a `y copy link` button, and **Copy gg link** in the
  right-click menu) on an overview row of ctrl+\'s Overviews & notes tab;
  **Copy gg link** in a commit's or a Branches `└ Overview` row's menu
  (after Export as HTML); `L` and an `L copy link` chip in an open overview
  — on its own, in the split's left column and as a stored or review
  overview. A memory-only overview says it has no link.
- **gg web opens a session overview link**, from `#`, `gg session navigate
  --to web`, `gg open --web` (a live page, or a new `gg web` started at it)
  and a plain `gg open` that reaches a lone live page. It is looked up by
  id in the shown worktree's session docs (read again when just written),
  then as a permanent overview; one gone says `overview <id> no longer
  exists`. Steered at a page showing another worktree, the page asks first.

### Changed
- `gg session navigate --to ide` with a session overview link says `a
  session overview link opens in the gg terminal or gg web, not the IDE`
  (exit 2).

### Fixed
- The "an agent wants to show … in <worktree>" notice (TUI and web) named
  nothing for a session overview link; it says `overview <id>`.
- `gg overview show` of a review whose commit is gone prints its anchors as
  bare paths, never a link into the reader's working tree; where no link
  can be built at all (a bare repository with no remote) it warns `anchors
  carry no links` and prints bare paths instead of broken `gg:///…` links;
  `--json` keeps `anchors` a list (`[]`, never `null`).
- The TUI found a just-written session overview by id only: an open file
  named like the id no longer stopped the docs reload.
- using-gg v183: a session overview link opens in gg web too.

## Overview links

### Added
- **Every overview has a gg:// link to hand to another agent.** Copy it
  with `y` on an overview row in ctrl+\'s Overviews & notes tab, or with
  **Copy gg link** in an open overview's `.` menu and on a commit's (or a
  PR view's, or a Branches `└ Overview` row's) Overviews entry. A session
  overview's link names its worktree (`gg://<worktree>?overview=<id>`), a
  permanent one its commit, a review's overview the review
  (`?review=<id>`). An overview held only in memory has no link and says so.
- **`gg overview show <link>` reads any of them from any worktree or
  repository**: a session overview's link, a permanent one, and a review
  link whose review carries an overview (one without exits 1 and points to
  `gg review show`). Every kind now ends with `anchors:` — each anchor as a
  `gg://` link into the overview's OWN checkout (`gg link text` then reads
  those lines, not the reader's copy), and a `note:` anchor with its note;
  `--json` carries `anchors`.
- A session overview link opens the overview in the gg terminal through
  `#`, `gg open` and `gg session navigate` (gg web and the IDE refuse it for
  now — the web follow-up), including one closed with `x`; one deleted
  since it was copied says `overview <id> no longer exists`. Verbs that
  need files (`gg diff`, `gg note add`, `gg link text`, compare) refuse it
  and point to `gg overview show`.
- using-gg v182 and gg-overview v19 tell agents how to read a handed-over
  overview link.

## gg web: alt+b steps out to the session's Branches row

### Changed
- **gg web: `alt+b` on a bound console** now unbinds it and marks the
  session's sub-row in the sidebar's branches (the section unfolds and
  scrolls to it); a maximised console docks so the row shows. The page
  has no sidebar cursor, so the unbound console keeps the keyboard.
  **`alt+B`** is the old step-out in place. Unbound, both bind. The
  console's footer offers `alt+b Branches row` and `alt+B / ctrl+] step out`.

## gg web: alt+s walks every worktree's sessions

### Added
- **gg web: `alt+s` / `alt+S`** walk every worktree that runs an agent or
  a terminal, as the TUI does: each worktree's page (an in-place switch,
  its branch marked in the sidebar), then its sessions in their `└ ●`
  rows' order, then the next such worktree, around again. The page has no
  workspaces, so `alt+S` is the same walk. Works inside a focused console.

## alt+s walks every worktree's sessions

### Added
- **TUI: `alt+s` walks every worktree that runs an agent or a terminal.**
  It is `alt+q`'s walk carried on from worktree to worktree, in the
  Branches tab's order: each worktree's plain view (its open windows put
  aside), your windows, then its agents and terminals as their sub-rows
  list them; past the last session the next such worktree, and past the
  last one the first again. A worktree without a running session is no
  stop. In a workspace it covers every open repository; **`alt+S`** keeps
  to the repository on screen (outside a workspace it is `alt+s`). Works
  inside a bound console. gg web parity is a follow-up.

## alt+b steps out to the session's Branches row

### Changed
- **TUI: `alt+b` on a bound console** now unbinds it and moves the
  keyboard to the **Branches tab**, the cursor on the session's sub-row
  (the console stays shown; a full-screen one docks so the tab is
  visible). On an unbound console `alt+b` still binds.
- **`alt+B`** is the old `alt+b`: toggle bound ↔ unbound, the keyboard
  staying on the console.

## alt+q walks the screens in the Branches tab's order

### Fixed
- **TUI + gg web:** `alt+q` / `alt+Q` walked a worktree's agents first and
  its terminals after, whatever order the Branches tab showed them in. It
  now follows the rows top to bottom: the worktree's own row (the plain
  worktree, then your open windows), then each session sub-row as listed —
  agents and terminals mixed — and around again past the last.

## gg web: dropping a branch on another offers a merge preview

### Fixed
- **gg web: drag one branch onto another → `merge preview A → B…`.** The
  drop menu offered compare and the symmetric merge preview but not the
  plain merge preview the TUI's pair menu has. The row now sits between
  them, as in the TUI, and asks the same question: show once, show and
  save, swap direction.

## Search lands on a hit far along a very long line

### Fixed
- **gg web, scroll mode:** stepping to a search hit thousands of columns
  into a line (docs/CLAUDE-details.md's 40,000-character package-map rows)
  showed an empty cell. The reveal scrolled the line's cell itself and then
  panned it as well, so the hit moved twice its distance off screen. The
  cell can no longer be scrolled on its own; only the pan bar moves it.
- **TUI, scroll mode:** a hit at the pane's edge had its last (or first)
  letter hidden under the › (‹) pan marker. It now lands between them.
- **TUI, wrap mode:** a hit deep inside a long wrapped line stayed off
  screen — the view stopped at the line's first row. It now scrolls to the
  row the hit is on.

## gg web: line numbers fit their column

### Fixed
- **Five-digit line numbers wrapped in gg web's diffs.** The number column
  was a fixed width that held four digits, so from line 10,000 on every
  number broke over two lines ("1045" above "5") and every row doubled in
  height — in wrap, scroll and cutoff alike. The column is now as wide as
  the largest line number the view shows, as in the TUI: one diff sizes it
  from its own file, a stacked view from the longest file loaded so far, so
  every file's numbers stay in one column. Files under 10,000 lines look as
  before. The file viewer, F's preview, blame and the overview export
  (which fitted five digits) size theirs the same way.

## ←/→ pan long lines in every file view; long lines no longer slow scrolling

### Changed
- **←/→ pan a file's long lines, and only pan.** In the TUI's scroll mode
  (ctrl+w), plain ←/→ (shift+←/→ as before) pan the F window's preview, a
  commit's files-view preview, the file viewer and blame — as they already
  did in a diff. The previews could not be panned at all before (shift+→
  in a files-view preview panned the tree behind it). → stops where the
  widest line's end reaches the right edge. ← no longer leaves a preview:
  tab or esc gives the keys back to the list or tree.
- **gg web:** in F's preview → was the browser's own scroll and ← jumped
  back to the list with the view still shifted, so the first columns could
  not be reached again. Both arrows now pan; tab or esc goes back. A diff
  in scroll mode (one file, the stacked view, the file-history overlay)
  now pans with ←/→ too.

### Fixed
- **Scrolling through very long lines was slow in the TUI.** Cutting a
  line to the window's width measured it once per dropped character, so a
  1,400-column row (CLAUDE.md's package map) cost about 76 ms per frame in
  F's preview and blame. It now costs about 3 ms.
  Measured over CLAUDE.md at its package map, default cutoff mode: the F
  preview, the file viewer, blame and a commit's file preview went from
  80–90 ms per key (blame's in-view search 190 ms) to 3–10 ms; diffs and
  file history were already fast.
- **gg web: panning a long diff with ←/→ stuttered.** A stacked full-file
  view of a 20-file commit took 0.9–1.4 s per step once painted. The
  off-screen skipping every diff relies on never worked for diffs — a
  `<table>` cannot be size-contained, so all rows of every file stayed laid
  out — and each step restyled every cell of the file (an inherited CSS
  variable). Diff chunks now sit in contained wrappers at their measured
  height, a step writes only the rows near the screen (the rest catch up as
  they scroll in), and the scrollbar is measured once: about 25 ms per step
  in that stack, 20–35 ms in every other view. The stack also finishes
  painting several times sooner.

## Every workspace member is fetched

### Fixed
- **In a workspace, every repository is fetched, not only the one on
  screen.** The background fetch (`[refresh] fetch`) ran only for the
  repository you were looking at, so the other groups' ahead/behind counts
  stayed where they were until you switched to them. Now each member is
  fetched on its own `[refresh] fetch` interval (its first fetch one
  interval after the workspace opens), and the fetches take turns on the
  one background lane: one `git fetch` at a time, never five side by side.
  The status line names the repository being fetched (`⟳ fetch shop-web…`).
  A switch between repositories lets a member fetch in flight finish
  (cancelling it would start the next one beside its exiting git); an
  operation you start still cancels it, and it runs again on its next
  interval.

## Big files show at once everywhere, colours after

### Changed
- **Every place a file is shown now shows a big one at once and colours it
  after**, the way the diff pane already did. Before, blame, the file
  viewer, the F preview and each file of the stacked view coloured the
  whole file before showing a line of it (CHANGELOG.md: blame 2.6 s, the
  viewer 2.0 s, a stacked file 1.8 s with a one-second freeze). Now the
  text shows in about 0.05–0.35 s, the rest of the rows fill in while you
  read, and the colours land in place about a second later — the scroll,
  the cursor, a search and a text selection all stay. Same in the TUI:
  blame, the file viewer and preview, and the bookmark, shelf and
  overview-split diffs show their text first.
- **A file's colours are worked out once.** Every view of the same text
  shares them: opening blame again, or the viewer on a revision you just
  diffed, colours at once.

### Fixed
- **gg web: hiding or showing the file list, or w, keeps you on the change
  you were reading.** In wrap mode it could land one change block off. `w`
  on a big diff also stops freezing the page (0.6–0.8 s → about 0.1 s).

## TUI palette: "Open web UI in browser"

### Changed
- **The TUI command palette's `Open in browser` is now `Open web UI in
  browser`**, so typing "web" finds it. It does what it did: the first
  use starts the web interface inside the running gg, every use opens it
  in the browser. The Settings popup's web row keeps its old name.

## gg web: decision and confirm dialogs work from the keyboard

### Added
- **The gg web decision modal (the quit confirm, pull/reset confirms,
  an operation's mid-flight questions) can be answered from the
  keyboard.** A cursor starts on the first, safe option; ←/→ or
  tab/shift+tab move it along the buttons, enter picks it, esc still
  takes the cancel/abort option.

## gg web: quit from the command palette

### Added
- **The gg web command palette (ctrl+p / ctrl+k) has a `quit gg…`
  row**, so the page quits from the keyboard without the ☰ menu. It is
  the menu's quit: it asks first, names any agents and AI tasks still
  running, and quits gg web — or the terminal UI serving the page.

## gg web: ctrl+p over an unbound console opens the palette

### Fixed
- **ctrl+p (and ctrl+k) on an agent console that alt+b stepped out of
  opens the command palette** over it, as in the TUI, instead of the
  browser's print dialog. A maximised unbound console keeps the palette
  out, as the TUI does, but no longer lets the key reach print either.

## A review lists its Overview above its Summary

### Changed
- **A review's `≡ Overview` row now sits above `≡ Summary`** (TUI and gg
  web). The stacked view reads the Summary and then goes straight on into
  the first file, but the list had the Overview in between, so scrolling
  the stack looked like it skipped a row. Now the list reads Overview,
  Summary, then the files, in the same order as the stack. A review still
  opens on its Summary; in the TUI, `↑` from there reaches the Overview.

## Saved comparisons open from every worktree

### Fixed
- **A saved comparison or merge preview opens from any worktree of its
  repository.** The saved list is shared by all worktrees, but in a
  repository with no remote a row names the checkout that saved it, and
  opening it from another worktree failed with "names a different
  repository … cross-repository compare is not supported yet". A link to
  another worktree of the same repository is now read there (its HEAD is
  its own); only that worktree's uncommitted state is refused, with "names
  another worktree's uncommitted state; run it in that worktree". New saves
  in a remoteless repository name its main checkout, so a row outlives the
  worktree it was saved from.

## Opening a review runs a handful of git calls, not dozens

### Fixed
- **Opening a review is fast again on a slow disk.** One open resolved the
  same two to four commits 18–33 times — a git process each, 0.05–0.3 s
  apiece on a /mnt or network checkout, so a review took several seconds.
  Within one gg web request (and one TUI review load) a full commit id now
  resolves once; nothing is kept past it, so a commit deleted by a gc is
  still seen as gone. A review file's two sides come from the per-commit
  file cache the rest of gg uses. Measured on a /mnt repo: a branch review
  21 → 6 rev-parses, a commit review 19 → 3.

## Big diffs: leftovers of the progressive paint

### Fixed
- **gg web: `f` and unfolding keep a big diff painting in chunks.**
  Re-rendering the diff on screen used to finish the whole table first,
  twice. On CHANGELOG.md, `f` back to the full file took 0.7–0.9 s and
  now takes ~15 ms; the reader still lands on the change block they were
  reading. `w` and hiding the file list gain less (about 1.4 s → 0.6–1 s):
  the browser still re-lays out the old table at its new geometry first.
- **gg web: leaving a big diff cancels its colour fetch.** Esc to the file
  list or the commits, a stack, a review summary, a conflict picker or an
  empty comparison row no longer leaves the server lexing the file for
  ~1 s for nobody.
- **gg web: colours arriving while text is selected.** A selection left
  standing in the diff kept the whole file plain until a click. Now every
  cell takes its colours at once except the two holding the selection's
  ends, which colour once it lets go. A selection reaching in from outside
  the diff is no longer cut where it enters it.
- **TUI: a file-history pane closed while its diff is loading** no longer
  starts colouring that diff when it arrives.
- **Renamed files take the old name's grammar on the old side** in a
  comparison's file diff (gg web) and in the TUI's file history. After
  `a.go → a.py`, the old side was lexed as Python.

## A commit's overviews list beside its reviews

### Changed
- **A commit's permanent overviews are rows of its file list**, the way its
  reviews are: an **Overviews** block right under **Reviews**
  (`└ <title> · <date> <agent>`, newest first, on every branch the commit
  is on). `enter` (TUI) or a click (gg web) opens the overview; `.` or a
  right-click offers Open overview / Export as HTML / Delete overview. The
  block follows the notes: an overview saved or removed while the list is
  open comes or goes at once. The commit's own `.` / right-click menu no
  longer lists "Open overview: <title>" / "Export as HTML: <title>"; `≡` on
  the commit row and the Branches `└ Overview` rows stay. A commit opened
  by a short sha (from Tags, or a remote branch in gg web) lists them too.
  The gg-overview skill tells agents where the user finds the overview
  (run `gg init --update`).

### Fixed
- **TUI: `enter` on a pull request view's Overviews row opens the
  overview** — the files tree took it for a heading and did nothing.

## gg web: w, A and j/k act on the focused place

### Fixed
- **`j`/`k` in a diff move its line cursor** (the TUI's): the marked line
  that `c`, `E`/`R` and `L` act on steps one line on its side, starting on
  the first change, and lines a changes-only fold hides are stepped over.
  Before, they walked the file list behind the diff. A comparison's lines
  carry no address, so there is no cursor there (as with a click).
- **`home`/`end` at a one-file diff's top / bottom step files**, as in the
  TUI: the first press at the edge arms the step ("end again → next file"),
  the same key again opens the next / previous file ("now: <path>"); any
  other key drops the arm. A stack keeps its plain whole-stack ends.
- **`w` changes long lines only in a diff**; with the commit or file list
  focused it says those lists have no long-line mode instead of silently
  switching the diff's. The footer chip follows.
- **`A` searches pull requests only from the Pull requests section** (the
  TUI's A works on that tab): a click in the section gives it the focus;
  from elsewhere `A` says so.

## gg web: `/` filters the focused list

### Fixed
- **`/` filters the list that has the keyboard**, as the TUI's `/` does.
  Before, it always opened the commit list's filter, even with a commit's
  file list focused. On the file list it narrows the rows to the paths
  holding the query (`N / M` beside the field); the cursor walks only the
  files shown, `enter` keeps the filter and gives the keys back to the
  list, `esc` clears it. A filter belongs to the list it was typed over —
  another commit or the working tree drops it. The footer's `/ filter` chip
  follows the same rule.
- **`@` is the commit list's key only**: with the file list focused it no
  longer pulls the keyboard over to the commit list.
- **`pgup`/`pgdn` on the commit and file lists move a quarter of the rows
  shown**, the TUI's page step (they moved a whole screen).
- **A popup keeps its keys.** A navigation key a popup does not use now
  scrolls the popup's own body (or does nothing), and `/` no longer opens
  Firefox's quick find — before, `pgdn` under a context menu scrolled the
  commit list behind it and closed the menu. The `?` help and an AI task's
  result scroll with `↑`/`↓`, `j`/`k`, `pgup`/`pgdn`, `home`/`end`.
- **List popups page 12 rows**, as the TUI's: the command palette and repo
  switcher, remote heads, List notes… and All notes; the F window pages
  while its filter is typed.
- **`↑`/`↓` and `pgup`/`pgdn` typed in a `/` filter field move that list's
  cursor** (commit list or file list), as in the TUI.
- **The conflict picker's arrow and page keys scroll the picker**; they moved
  the file list's cursor behind it.
- `j`/`k` scroll blame a line, and the console's scroll mode takes
  `j`/`k`/`home`/`end` (they left scroll mode and typed into the agent).

## gg web: page keys move the focused list

### Fixed
- **`pgup`/`pgdn`/`home`/`end` move the cursor of the focused list** — the
  commit list or a commit's file list — a page at a time or to its ends, as
  in the TUI. Before, the browser took them and scrolled whichever list the
  mouse had last touched (pgdn with the file list focused scrolled the
  commits). A page jump in the file list keeps the cursor on screen; `end`
  on the commit list loads the next batch. In a diff they still scroll the
  diff.
- **`pgup`/`pgdn` in the file-history overlay move the commit selection a
  page**, the diff following; `pgdn` on the last row loads the older
  commits, as `↓` does. The hint line and `?` help name the keys.

## The width cap reaches the overview split and the diffs

### Added
- **`[ui] file_width` now caps the file beside an overview and each side of
  a diff**, in the TUI and in gg web. The split's right column lays the file
  (or the stacked files) in a centred column of at most that many
  characters inside its half. A diff — the diff pane, a stacked diff, the
  history view, side by side or unified — shows at most that many
  characters per side, the two sides together and centred, so a wide
  monitor no longer spreads them across the screen. On the web a stacked
  file's header and the scroll mode's pan bars span the narrowed table; in
  the TUI a click still lands on the side drawn under it. Images keep the
  whole width.

## A width cap for a file in the TUI, and a Settings row for it

### Added
- **`[ui] file_width` now caps the TUI too.** View file, the F window's /
  files view's preview and blame lay one file's text in a centred column of
  at most that many characters (gutter on top); the long-line modes
  (`ctrl+w`) wrap, cut or scroll inside it. Split panes, overviews, prose
  documents (they keep `reading_width`) and images are unchanged.
- **Settings → File width** (TUI `,`, and the web page's Settings panel)
  sets it: `-1` = unlimited, at least 20; it writes the global config. A
  repo `.gg.toml` with its own width still wins — the TUI says so. A save on
  a page served by the terminal reaches the terminal at once; in a
  workspace every member takes it. A narrow column keeps the view's title
  and keys at the full width.

## gg web: a width cap for a file shown alone

### Added
- **`[ui] file_width` caps how wide the text of a single file runs in gg
  web** — the file viewer showing one file, the F window's preview and
  blame. Default 200 characters (min 20); `-1` = unlimited (as wide as the window
  allows). The view's box narrows to its gutter and line numbers plus that
  many characters, centred; the long-line modes (`w`) wrap, cut or scroll
  inside it. Blame used to run its text across the whole screen. The
  half-width rule for a file shown alone stays; the cap only narrows
  further, and `m` in F (the whole width) still stops at the cap. The diff
  pane, the overview split and the TUI are unchanged.

## gg web: a search in a stacked view stays on the hit you landed on

### Fixed
- **In a stacked diff, a found line no longer jumps off screen while
  files are still loading.** Each file that arrived re-ran the search from
  where typing began. A backward `@` search wraps to the stack's last hit,
  so every arriving file moved the current hit into itself, off screen and
  unpainted. Now a re-run caused by an arriving file keeps the hit you are
  on, as the TUI does (it re-finds from its cursor); only a typed key
  searches from where typing began. A file redrawn above the current hit
  also keeps that hit in place on screen. The same fix applies to the
  stacked files beside an overview.

## gg web: one file search, and a file shown at half width

### Fixed
- **`/` in the file viewer is quick on large files.** The viewer opens from
  View file on a commit's file, an overview link or the open-files
  switcher. Every key used to re-render the whole file: 0.7–1.5 s a key on
  CHANGELOG.md, about 13 700 lines. It now takes 50–150 ms, in its diff
  mode (`D`) too.
  - The viewer and the F preview now search through one shared piece of
    code (`linesearch.js`), so the two "View file" windows search the
    same way.
  - In the diff mode, folded runs are not searched, as the TUI searches
    only the lines it draws.

### Changed
- **A file opens at half the width, centred.** This applies to the F
  window's preview and to the viewer showing one file. Both are never
  narrower than 760px, or the whole width if that is less. `m` in the F
  preview still takes the whole width, and the overview split keeps its
  full width.

## gg web: `/` searches overviews and the stacked files

### Added
- **`/` `@` `]` `[` search an overview in gg web**, as they do in the TUI:
  an overview opened on its own, the split's left column (its own bar,
  under the left title), and the stacked files in the right column. Every
  hit is tinted and the current one outlined. `enter` keeps the query, and
  `esc` clears a kept query before it closes anything. A search starts
  from the selected link while it is on screen, so in the split the first
  hit is the one after that link, as in the TUI. Stepping does not move
  the link selection.
- In the stack, the search covers every file's header and lines across
  the stack, and the count is the whole stack's. The cursor lands on each
  hit, so the title follows to its file. Files not read yet are read once
  a search opens, as the TUI's stack reads them, and the count grows as
  they arrive. Hits are painted only near the screen, so a stack of large
  files stays quick to type into.

### Fixed
- `/` and `@` in the stacked files no longer say "this acts on a single
  file — S opens it".

## TUI file history: pgup/pgdn

### Added
- **`pgup`/`pgdn` in the file history (`h`) move the commit selection a
  page at a time**, as in the F window and the files tree; the diff on the
  right follows. `pgdn` on the last commit of a full page loads the older
  ones, as `↓` does. The hint line and `?` help name the keys.

## gg web: no more stutter while a big diff fills in

### Fixed
- **Opening a big file's diff (CHANGELOG.md from the file history, say) no
  longer makes the page choppy for its first seconds.** The rows below the
  screen used to be appended to one table, and every append made the browser
  lay out and repaint the whole file again: the longest freeze reached 0.14 s
  in Firefox and 0.36 s in Chromium, over about four seconds. They now go in
  as separate blocks the browser skips while they are off screen. The
  longest freeze is about 0.07 s (Chromium 0.07–0.12 s) and the file is
  complete in about 1.6 s. The first paint now covers three screens.

## Big diffs show at once; colours follow

### Changed
- **A large file's diff now shows its text at once and colours it a moment
  later**, in the TUI and in gg web — the file history, the full-screen diff
  and the commit, status and compare diffs. Before, nothing showed until
  syntax colouring finished: about a second for an 800 KB file such as
  CHANGELOG.md, on every revision. Files up to 64 KB still arrive coloured.
- **Colours are remembered per file version**, so stepping back through a
  file's history colours one side per step instead of two, and moving on
  stops the colouring of the revision you left.
- **gg web paints a big diff's first screen at once and the rest while
  idle.** Search, change steps, go to line, notes and copy still see every
  row. On CHANGELOG.md a history revision now shows in about 0.1 s (was
  1.3–2.3 s).

## Workspaces: up to ten repositories

### Changed
- **A workspace now holds up to ten repositories** (was five). The
  Workspaces popup counts members against the new cap, and a hand-edited
  `workspaces.toml` is cut at ten.

## gg web: the diff pane's `/` search is quick on large files

### Fixed
- **Typing a `/` query in a large diff no longer takes seconds a key.**
  Every key re-rendered the whole diff, or in a stack every file holding a
  hit, and folded every line again. On CHANGELOG.md, about 13 000 rows,
  that took 2–4 s a key. Now each line's fold is made once, a key only
  re-finds, and the hits are painted on the rows near the screen; rows
  further away are painted as they scroll near, as in blame. The count is
  still the whole diff's, or the whole stack's, and `]`/`[` land anywhere.
  Measured on a 15-file stack with CHANGELOG.md: about 0.1–0.3 s a key
  (it was 1.7–4 s).

## gg web: file history opens the file's change

### Added
- **`enter` (or a click) on a row of the file-history overlay opens that
  file's change at that commit, on its own and full width**, as the TUI's
  history does. The title reads `path @ <short> <subject>`. There is no
  commit header and no file list. Every diff key works: `/` find, `.`/`,`
  changes, marks, notes, `:`. File stepping is off, as in the TUI. `esc`
  brings the history back on the same commit, and a second `esc` returns
  the page to what it showed before, including a diff that was open.
  `j`/`k` still preview each commit inside the overlay. When the history
  was opened from the F window, F closes first.

### Fixed
- `/` (and any other key the overlay does not use) no longer reaches the
  browser while the file history is open. Before, it started Firefox's
  find-in-page over the overlay.

## Git lock notice: no false alarms, says where and what it blocks

### Fixed
- **The git lock notice no longer fires on gg's own `git status`.** git
  status takes `index.lock` to write back its stat refresh — on a slow
  mount (WSL `/mnt/…`) for most of its run — and the repo-load lock probe
  ran beside the load's status, so nearly every repository or workspace
  member switch reported gg's own live lock as a stranded one ("less than
  a minute old"). gg's status reads now run with `GIT_OPTIONAL_LOCKS=0`
  (git's switch for background readers): they take no lock, never collide
  with an IDE's or a terminal's git, and a status cancelled by a hard kill
  (Windows) can no longer strand `index.lock`. The cost: a stale stat cache
  is re-checked by each status until any index write refreshes it.
- **The notice retracts when its lock goes away.** It used to stand until
  the next repository load; now each status refresh and opening `!`
  re-stat the reported locks, and a lock that is gone drops out (the
  notice with its last one).

### Changed
- **The git lock notice says where and what.** The title names the
  checkout (`A git lock file is present in <checkout> — …`), the body its
  full path, and each lock its file path, whether it stops this worktree
  only or every worktree of the repository, and what it blocks (staging,
  committing, switching branches, … for `index.lock`; config writes for
  `config.lock`; …). Same in the TUI and gg web.

## F window: enter opens the preview

### Changed
- **`enter` on a file in the F window moves the keys into its preview**
  (TUI and gg web), as `→` and `tab` do. The actions menu is now `.`
  alone.

### Added
- **gg web: the F preview takes the keys**, as in the TUI. `enter`, `→`,
  `tab` or a click in the preview hand it the keys. A click on the list,
  `←`, `tab` or `esc` hand them back. The side that has the keys shows an
  accented title, and the bottom bar shows its keys. In the preview:
  `↑↓`/`j k` and the page keys scroll; `alt+↑↓` move a line cursor;
  `space` marks lines (`enter` copies them, `L` copies their link, `esc`
  unmarks); `/ @ ] [` find in the file; `:` goes to a line; `m` fills the
  screen; `w` changes how long lines show. A click on a line puts the
  cursor there.

### Changed
- gg web's blame search and the F preview's search share one module that
  paints hits only near the screen.

## gg web: external tools wizard and repo settings location

### Added
- **The External tools wizard on the page**, as in the TUI: the external
  tools overlay opens on one row per detected catalog tool × template
  (yolo and every resolve-&-complete row start unchecked; configured rows
  say `(configured)`, `(update available — u)` or `(agent version
  unsupported)` and are never rewritten), the focused row's destination and
  command, ↑/↓, space, `u` (the update offer) and enter / **write to global
  config**. The op line says `external tools: N command(s) written to
  <path>` or `nothing to write`. Settings gains an **external tools** row.
- **Repo settings location on the page**: settings → **repo settings
  location → move…** shows the committed `.gg.toml` and the private file
  (present / absent), the copies and moves that apply, the TUI's hint, and
  `Overwrite <dst> ?` before a destination with content is replaced. A move
  re-reads the settings panel and reloads the page.
- A terminal serving the page follows its config writes: added tool blocks
  are in its config at once (its wizard never appends them twice), and
  after a page relocation its Settings writes go to the active file.

### Changed
- The relocation rules and the wizard's default check moved into
  `internal/domain`, shared by the TUI and gg web.
## gg web: fast search in blame

### Fixed
- **Search in the blame overlay keeps up with typing on a big file.** Each
  keystroke redrew the whole blame: 1–4 s per key on a 13,500-line file,
  so the overlay could not be used. Now a keystroke finds the matches in
  the whole file, so the count stays correct, but it repaints only the
  rows on screen and a screenful each side. Other rows get their paint
  when you scroll to them. A key now takes well under 0.2 s.


## gg web: open in external editor

### Added
- **The external editor from the page**, as in the TUI: the server's
  `$VISUAL` / `$EDITOR` runs in a console over the panes. **Edit in
  editor** (a working-tree file's menu) edits the file itself, and the list
  reloads when the editor exits. **Open staged version in external
  editor**, a commit file's, a bookmarked or shelved file's **open in
  external editor**, and `I` on a commit (its message) open a read-only
  copy, removed afterwards. `e` in a diff opens the file at the clicked line
  (the diff menu offers **open in editor at line N**). `e` in the file
  history opens the selected version and `e` in blame the blamed one. The
  op line says `edited f.txt` / `viewed f.txt`.

### Changed
- The editor rules (`$VISUAL` → `$EDITOR` → vi/notepad, the per-editor
  line flag, the read-only temp copies) moved into `internal/domain`, so
  the TUI and gg web share them.

## gg web: the walk landing mark

### Added
- **The walks mark where they landed** in the sidebar's branches, as the
  TUI's Branches cursor does: `alt+a` / `alt+t` / `alt+A` / `alt+T` and
  `alt+q`'s session stops mark the shown session's `└ ●` row, `alt+w` and
  `alt+q`'s page stop the worktree's branch. With two agents in one worktree
  the mark is what tells them apart. A landing unfolds a folded branches
  section and scrolls the row into view; the mark stays when the console
  closes and moves with the next walk. Opening a session from its branches
  row marks it; a click on another branches row clears the mark, and a
  console opened elsewhere clears a mark naming another session.

## gg web: multi-branch commit view and all files

### Added
- **Add to commit view / Remove from commit view** (branch menu): the
  commit list shows the history of a SET of branches, as the TUI's Commits
  panel does. Each member's row carries ◉, the chip reads `2 branches ✕`
  (`solo: X ✕` for one); removing the last member shows every branch again.
  **Show all branches** (branch or commit menu, or the chip) clears the set.
  The set is the server's, so every tab sees it, and review visibility
  follows the whole set.
- **The commit list walks the branches' upstreams**, as the TUI's does: a
  remote tip ahead of its local branch shows in the list (unscoped: every
  local branch's upstream; scoped: the members'). A branch that gains an
  upstream is walked from the next list read.
- **Territory colours for a commit view of several branches** (the dots of
  a scoped, unfiltered list), not only for a solo.
- **`a` — all files** in a commit's file list: every file of the commit's
  tree instead of the files it changed (`(all files)` in the title, a foot
  chip, help). The mode stays while you move to other commits until the file
  list closes; a file of the tree opens against the working tree, on its
  own. A tree of more than 20 000 files is listed up to there, with a line
  saying so (the page cannot paint a whole monorepo head).

## gg web: quit from the ☰ menu

### Added
- **☰ → quit gg…** (the menu's last row) quits from the page. It asks
  first — cancel or quit — and names the agents and AI tasks still running,
  which quitting ends. A standalone `gg web` stops its server; a page the
  terminal UI serves quits the terminal UI too (the page shows its
  server-down bar).

## First launch offers to install the agent skills

### Added
- **The first `gg` launch for a new user asks whether to install gg's skills**
  for the AI agents it detects (`Install gg's skills now? [Y/n]`), before the
  TUI opens. Yes (or enter) shows the `gg init` dialog — the detected agents
  and the `Apply?` line — and the TUI starts once it is done, instead of gg
  exiting the way `gg init` does. Answering no names `gg init` for later. The
  question is asked once per user (remembered in the machine-local
  `prompts.toml`); a user whose own agents (home-scoped, or a `gg init --to`
  target) already have the skills is never asked — skills a repository
  commits do not count — nor is a launch whose stdin is not a terminal.
  With no agent detected yet, the question waits until there is one.

## gg web: notices and bars after a worktree switch

### Fixed
- **"! 1 notice" after alt+a, "nothing to report" when opened**: the
  centre counted a lock git was holding that moment (the page's own status
  scan right after the switch). A lock only seconds old is no longer a
  notice, and the switch reads the notices after the new status lands; the
  lock bar's second look (also taken when an operation ends) still shows a
  stranded lock.
- **A console opened before the big-repository bar appeared** stayed over
  it; it now moves below any bar that appears above the page.
- **The big-repository bar's message** is cut with … when the bar is
  narrow, the whole of it in its tooltip.

## gg web: console prompt icons, row backgrounds, menu line

### Fixed
- **Start agent in … / Open terminal in …** sit under a separator line in
  the branch and worktree menus, apart from the rows above them.
- **An agent that paints a background on every cell** (Junie) showed thin
  stripes of the page between the console's rows: a run's background covered
  the glyph box only, not the 16px row. Each run fills its row now.
- **A shell prompt's Nerd Font icons** (folder, branch, clock) drew as hex
  boxes in a gg web console: the new look's monospace list replaced the
  console's, which ends in the Nerd Font fallbacks (`MesloLGS NF`,
  `JetBrainsMono Nerd Font`, `Symbols Nerd Font Mono`, …). The console keeps
  them again; an installed Nerd Font draws the icons.

## gg web: worktree switches in place; a console shows in its own worktree; alt+w

### Changed
- **Switching to another worktree of the repository no longer reloads the
  page** ("switch here", alt+w, a console of another worktree, the hosting
  terminal switching): no veil, no repaint. The header, the ✓ marks and the
  commit box (one draft per worktree) change at once; status, the
  worktree's side of the sidebar (branches, worktrees, HEAD's reflog),
  health, note counts, notices and the feed then refresh in place — tags,
  remotes, stashes, bookmarks, shelf, previews and PRs are not re-read.
  Switching to another repository still reloads.

### Fixed
- **alt+a / alt+t (and every other way a console opens)** to a session of
  another worktree now switch the page to that worktree, as the TUI does;
  the console opens at once and stays. Its own close (esc, ctrl+] twice,
  the foot's close, the session gone) switches back to the worktree the
  walk started from. An operation running keeps the page where it is and
  says "an operation is running — switch once it has finished".
- **The git-lock bar** no longer flags a lock git is holding right now
  ("index.lock (0s old)" — the page's own status scan, an agent's git): a
  lock shows only when a second look 3s later finds the same one, older.

- **A worktree Windows gg created, seen from WSL** (git lists it glued onto
  its admin dir: `<repo>/.git/worktrees/x/T:/…/x`) is recognised as the
  other environment's worktree: switching to it — in the web and in the TUI
  — offers the repair ("linked for another environment — repair it for this
  one?") instead of failing with "not a git repository".
- **gg web: a listed worktree that cannot be reached** (its directory gone)
  refuses with "cannot switch: … is not reachable from here", the TUI's
  words, not the startup preflight's error.

### Added
- **alt+w** (the TUI's worktree cycle): the first press closes the console
  and the file windows over the page, the next ones step the Worktrees
  list ("wt-b — 2 of 3 worktrees"), passing over and naming the worktrees
  that cannot be reached from here, as the TUI's ring does.

## gg web: bookmark and shelf rows as the TUI switchers

### Changed
- **Bookmark and shelf rows** lead with a kind letter — **F** a file,
  **C** a commit, **S** a shelved set of files — then the TUI switcher's text
  (`<container> / <commit-or-state> / <path>`, and the name), the path cut in
  the middle like a file path so the file name stays; they re-cut when the
  sidebar is resized.
- **Their right-click menus are the TUI `g` / `G` switchers' actions**: a
  file entry diffs against the working-tree file, pastes / restores to a
  path, copies to a new dir under `<repo>.tmp` (formerly only from ☰), and
  copies its path / absolute path / name from one `copy path…` row; a commit
  bookmark compares against the selected commit and cherry-picks; a shelved
  commit or set browses and restores its frozen files. File history and show
  commit move below. A left click runs the menu's first row (the TUI's
  enter).

## gg web: agent walks, console scrollback and mouse (D)

### Added
- **Agent walks, as in the TUI**: `alt+a` / `alt+t` walk this repository's
  running agents / terminals in the Worktrees list's order (the viewed
  worktree's own first; from a focused console, the next one, round
  again), `alt+A` / `alt+T` only the viewed worktree's, `alt+q` / `alt+Q`
  its screens (the page, its agents, its terminals). They work inside a
  focused console too, with the TUI's status words.
- **alt+f / alt+b** on the console: maximise ↔ dock (focused after either
  way; an alt+f maximise survives stepping out), keys to the session or to
  the page.
- **Console scrollback**: the wheel over a program that does not take the
  mouse (or `alt+pgup` focused, `pgup` unfocused) freezes its history
  (`/api/session-history`): ↑/↓ pgup/pgdn g/G move, space marks a line
  range, enter copies, a drag copies text, esc / q leave, any other key
  leaves and goes to the agent.
- **Mouse pass-through**: a program that asks for the mouse (Claude Code's
  fullscreen mode, mc) gets clicks, drags and the wheel
  (`/api/session-mouse`); a full-screen one without mouse support gets ↑/↓
  for the wheel.

## gg web: small rows (F4)

### Added
- **Stash filter**: the Stashes header's `/` filters the list (a
  case-insensitive substring of ref and subject, the TUI stash window's `/`);
  enter keeps it, esc drops it, × clears a kept one.
- **Find current on Worktrees**: a ⌖ in the Worktrees header (Branches had
  one) scrolls to the shown worktree; both say the TUI's words when they
  cannot (`no current branch: HEAD is detached`, `<branch> is hidden by the
  branch filter`, `current worktree unknown`).
- **Settings filter**: type to filter the Settings rows (a heading keeps its
  section); the first esc clears the filter, the next closes.
- **Token cheat sheets**: `ctrl+d` (or the form's **formats** button) in the
  new-prefix and text-template forms opens the TUI's token / date-format
  sheet with live examples; `alt+x` opens text templates over an unfocused
  console.
- **List notes…** in a diff's right-click menu (and a ◆ note's): every
  thread on the open diff — or every loaded file of a stack — as the TUI
  lists them, type to filter, enter goes to one.
- **◇ Staged row** under ◇ Working tree while anything is staged: click
  compares HEAD ↔ the index; markable, and two marks among working tree,
  staged and a commit compare in that order.

## gg web: the create-worktree dialog

### Added
- **The TUI's create-worktree dialog** behind every web "new worktree"
  entrance — a branch (create worktree for this branch… / create worktree &
  switch…), a commit (create worktree here…), a tag, and a new remote-branch
  row (create worktree from <remote>…). The path comes from
  `[worktree] path_template` (its `<user:…>` fields asked first, `<random>`
  and `<date>` fixed while the dialog is open, `<seq>` counters bumped only
  after a successful create); keys `e` edit name (on a branch, another name
  cuts a NEW branch from it), `E` edit path, `p` use a prefix (resolved
  against the dialog's start point), `w` create, `W` create & switch, `h`
  the post-create hook on or off, `m` (a commit) at this commit or at its
  parent with the change staged / unstaged, `esc` cancel.

### Changed
- The commit menu's two "worktree here, keeping the change…" rows are the
  dialog's `m`; the client-side path guess (`<main>-<branch>`) is gone.

## gg web: worktree claims and reservations, the quit guard

### Added
- **Worktree claims and reservations, as in the TUI**: a Worktrees row
  shows **⚑ <agent>** while an agent holds its claim and **⊘** when it is
  reserved; the row's tooltip says since when and why (the TUI's bottom
  bar). The worktree menu adds **Release claim (<agent>)** (asks first) and
  **Reserve (no agents)** / **Unreserve**, after Start agent and Open
  terminal.
- **The quit guard in a standalone gg web**: Ctrl+C with agents or AI tasks
  still running asks first — in the terminal and in every open page's
  ctrl+\ switcher (the TUI's quit mode: its question, Agents and AI tasks
  only, **Q** kill all and quit, **esc** cancel). A second Ctrl+C or **Q**
  ends the tasks, then the sessions, within five seconds; whatever ends
  `gg web`, nothing it started outlives it.

## gg web: PR hub keys, the TUI's notification centre, the operation log

### Added
- **Pull request details answer the TUI hub's keys**: **y** copy URL, **L**
  copy gg link (fetching the PR first when needed), **r** reload, **s** Send
  to GitHub…, **v** Verdict…, **/** filter — and the same actions as buttons
  under the title. The filter keeps the blocks that match and each heading
  only while something under it does; enter keeps it (and remembers it for
  alt+↓ / alt+↑), esc drops it, the next esc closes; **enter** and **q** close.
- **The notification centre carries the TUI's notices**: a git lock file
  left behind (with each lock's age, and Remove the lock file(s)), the
  commit-graph recommendation (write now + keep fresh, or enable auto-refresh
  only), every feature this repository cannot use, external-tool template
  updates and unsupported agents (Open external tools), and an agent asking to
  show a place in another worktree.
- **Not now and Never for this repo** on every notice, in the TUI's words:
  any action hides a notice until gg web restarts (shared by every tab), Never
  also remembers it for the repository, shared with the TUI. **The bell
  blinks** while a new notice is unread.
- **An operation that fails on a git lock** brings the lock notice back and
  says "press ! to remove the lock".
- **A standalone `gg web` writes the operation log** (`[debug]
  log_operations`) like the TUI: the weekly `operations.log`, switched on and
  off live from Settings. A page the TUI hosts leaves it to the terminal.

### Changed
- **An agent's navigate or highlight for another worktree is no longer
  applied to the page's own checkout**: the centre asks (Switch to … and show
  / Ignore), the agent hears that the user was asked, and Switch re-roots the
  page and then lands on the place.

### Fixed
- **Switching repository from the page could leave `gg session` unable to
  reach it** (every call 404) when the tab reloaded before the switch request
  finished.

## gg web: search parity with the TUI

### Added
- **File history pages past 200 commits**: ↓ past the last row (or a click on
  the "↓ load 200 older" row) appends the next 200, walked from the commit the
  list started at, so commits arriving meanwhile never shift the pages.
- **The `#` prompt recalls the link history**: ↓ / ↑ step through the repo's
  recently copied `gg://` links (the TUI's `#` ring); ↑ on the first link
  gives back what you typed, typing drops the list.
- **Search history (alt+↓ / alt+↑)** in the commit filter, the in-view search
  (diff, conflict picker, blame, help, viewer) and the file finder: enter
  records the phrase, alt+↓ puts the last one back and goes older, alt+↑ goes
  newer and past the newest restores what you were typing — the TUI's
  per-scope rings, shared with it (`GET`/`POST /api/search-history`, a phrase
  at most 500 characters).
- **`@` on the commit list highlights**: matching commits stay bright, the rest
  dim, every row (and the graph) stays; the cursor snaps to the nearest match
  as you type, ctrl+↑ / ctrl+↓ jump to the previous / next match, enter keeps
  the query, esc clears it, ctrl+f digs deeper. All of it is in the `?` help.
- **`/ @ ] [` search inside the conflict picker**, over its text blocks and
  side lines, like the TUI's hunk picker.

## gg web: open working tree on a clean checkout

### Fixed
- **The palette's "open working tree" no longer does nothing** when the
  checkout has no changes: there is no working-tree list to open, and a
  toast now says so ("No changes in the working tree — nothing to open").

## Tests: the tui suite no longer exhausts inotify

### Fixed
- **`TestDocWatch*` / `TestReRootClosesDocWatch` failing under `-race`** or
  beside another test run: since workspace members attach their session-docs
  directory on a switch, every workspace test left a directory watcher on the
  process-wide docs store (~80 per run) and the per-user inotify limit (128)
  ran out. `loadedModel`/`loadedModelAt` now give each test Model its own
  docs store, closed when the test ends (shared-store attaches per run: 83 → 2).

## Command palette wraps

### Changed
- **ctrl+p — ↑/↓ wrap around the ends**: up on the first command lands on
  the last, down on the last lands on the first, like the `.` menu and the
  Settings menu. pgup/pgdn still stop at the ends.

## gg web: small list rows from the TUI

### Added

- **Repo switcher: ctrl+p copies a row's path, ctrl+d forgets it** (it leaves
  the list; nothing on disk changes).
- **Branch menu: go to its worktree** on a branch checked out in another
  worktree (the TUI's ctrl+s).
- **Tag menu: check out as a new worktree…** (a new branch at the tag) and
  **refresh remote status** (one listing of the remote's tags now; the ▲
  markers follow).
- **Stash menu: copy stash ref.**
- **Bookmark and shelf menus: copy absolute path, copy name** beside copy path.
- **Branch prefixes: copy** a prefix's template.
- **Palette: go to current worktree.**

## gg web: the working tree as a compare side

### Added

- **Compare against working tree / Compare against staged** on a commit's menu:
  the commit's whole tree against your working copy or the index, each file
  diffed against the live side.
- **The working-tree row marks like a commit** (ctrl+click, or its right-click
  menu): with one commit marked, "compare the 2 marked commits" diffs the
  commit against the working copy. A 3+ range and the commits-only actions
  (squash, drop, cherry-pick, save to previews, review) refuse it, in the TUI's
  words.
- **Compare against working dir / Copy to working dir** on a commit's, a
  stash's or a staged file's menu: that version of the file against the
  working-tree copy, or written over it (asking first when the working file
  differs).

## gg web: the conflict window's tools picker

### Added

- **The conflict banner's tools… button** is the TUI's `t` in the conflict
  window: a picker with **Resolve with an agent…** (the agent resolves the
  conflicted files and leaves the operation paused for you to continue — kind
  `conflict`) and **Resolve & complete with an agent…** (it also continues),
  each offered only when an agent is configured for it and opening the AI-task
  launch dialog. A resolve run's overview opens in the report viewer and the
  status reloads.
- **The same picker runs the in-place tools**: per-file mergetools (Meld,
  vimdiff…) on the focused conflicted file and commands that ask for
  `<user:…>` input. Each value is asked for, the resolved command is shown
  before its first run, and — there being no terminal to hand over in a
  browser — the tool runs in a console session. When it ends: "The tool
  changed <file>. Mark it as resolved (git add)?", a resolve & complete tool's
  overview opens, a failure says so. tools… also shows on a conflicted stash
  apply (the agents only for a paused operation).

## gg web: AI actions go through the task scheduler

### Changed

- **Every AI action in gg web opens the TUI's launch dialog** — a review (working
  changes, a branch, a commit, a marked range, a preview), the commit box's
  **generate** and the conflict banner's **AI resolve**. It is titled with the
  task key; **←/→** picks the agent, **↑/↓** the mode and variant: *interactive in
  the background* (a session, no console), *interactive in the foreground* (its
  console opens) or *headless* (queued, captured). A mode the agent has no command
  for is greyed, a program not on PATH says "not found", the scheduler says when a
  task will wait, the last pick per kind is preselected (shared with the TUI),
  and a command not yet approved is shown in full before its first run. The first
  launch adds the detected agents' interactive commands to the global config.
- The task runs in the process's task scheduler, so it no longer holds gg web's
  single operation lane: several AI tasks run at once (`[tasks] max_parallel`),
  and they show in ctrl+\ → AI tasks, the Worktrees ◆ rows and the TUI hosting
  the page.
- Results land where the TUI puts them: a commit message in the commit box
  (asking before replacing typed text), a review opens as its review, a
  resolution overview in the report viewer — or a toast ("… ready — ctrl+\")
  when it would get in the way; a failure toasts with its error.

### Removed

- The single-lane review / AI resolve / generate runs (`/api/review`,
  `/api/review/tools`, `/api/conflict/complete`, `/api/conflict/tools`,
  `/api/commit-message/tools`, `/api/commit-message/generate`, `/api/op/{id}/cancel`)
  and the review lane's "run in background" chip: a running task is collected
  (and cancelled) from the AI tasks tab.

## gg web: the AI tasks tab acts, ◆ task rows

### Added

- **The ctrl+\ AI tasks tab is the TUI's Headless tab.** It lists live tasks,
  then the history (the last 50, every repo), with the TUI's columns (an ended
  row shows its date and time and how long ago). **enter** shows a result — a
  review opens as its review, a commit message opens with **apply** (in its own
  worktree: fills the commit box, asking before replacing a typed message), a
  failed task shows its output — or a running agent's console. **k k** cancels
  a live task, **x** removes a finished one, **s** retries a review whose save
  failed, **/** filters; the foot shows only the keys that apply.
- **◆ rows in Worktrees**: a worktree's queued and running headless AI tasks,
  `◆ <kind> <target>  <state> <elapsed>`; click opens the AI tasks tab on the
  task, right-click cancels it or shows it in the tab.
- The tab and the rows follow every task change live (a `tasks` event).

## Go to line — follow-ups

### Fixed
- **A diff showing only a notice** ("binary file — D shows the file", "no
  change …") brings the file back at the line, as a hidden line does;
  before, the hidden file's cursor moved and nothing visible changed (TUI
  and gg web).
- **TUI review stack:** `:` on a folded or unread file says "this file
  shows no lines — unfold it first", as gg web does, instead of silently
  resting on the header.
- **gg web — a working-tree review or a compare whose right side is the
  working tree or a commit** opens the file at a hidden line, as the TUI
  does, instead of unfolding it in place.
- **gg web — stacked diff:** `:` on a file not read yet waits for its rows
  before choosing its side and clamping (a deleted file no longer opens
  the viewer on a missing file). A `gg://` link landing in a stack whose
  file sits after another group's files no longer rebuilds the stack on a
  different file.
- **gg web — the prompt:** `0` or an empty field cancels quietly, and
  digits past the seventh are ignored, both as in the TUI.

### Changed
- **The file viewer's hint leads with its exits** (`[esc] close`,
  `[esc] background  [X] close`), so a file opened from an overview still
  shows them at 100 columns; `[alt+↑↓] line` is now `[alt+↑↓] cursor`, so
  no two keys share the word "line" (`[:] line` is the jump).

## Go to line

### Added
- **`:` — go to line, in every window that shows a file** (TUI and gg
  web): the file viewer (F → View file content, open files, a file an
  overview opened), the View-file preview, a split's file and the
  review's stacked files, blame, file history and every diff. Type the
  line number (the TUI shows `:42█` in the title), `enter` jumps there,
  centred; `esc` cancels and leaves the view as it was; past the end
  lands on the last line and says so. In a diff a line the diff shows is
  landed in place; one the changes-only view hides opens the file at
  that line in the viewer (esc comes back) when the diff's newer side is
  the working tree or a commit, and unfolds in place otherwise (staged,
  shelf, bookmark and compare diffs). In file history `:` opens the file
  as it is at the selected commit. A split's diff (D) brings the file
  back at the line instead of covering the split.

### Changed
- The diff footer's `[f] part` chip gave its place to `[:] line` (single
  and stacked); `f` keeps its `?` help row and gained a `.` menu row
  (**Toggle full file ↔ changed lines only**).

## Readable diff backgrounds

### Changed
- **Added/removed lines wear dark, desaturated tints** in the `terminal`
  and `dark` themes (add `#15301E`, cursor `#1C4428`; del `#3A1418`,
  cursor `#5C2229`) instead of the 256-cube greens/reds 22/28 and 52/88.
  Grey comments and purple keywords were near-invisible on those — a
  comment on the cursor's add row was at 1.4:1 contrast, now 3.2:1 (4.1:1
  off the cursor). Override per theme with `diff_add_bg`/`diff_del_bg`/
  `diff_add_cursor_bg`/`diff_del_cursor_bg` under `[themes.<name>]`.

## gg web: what marked commits can do

### Added

- **The commit menu acts on the ◉ marked commits the way the TUI's `.` menu
  does.** With commits ctrl+click-marked, the right-click menu offers:
  - **compare range of N commits (combined diff)** for 3+ marks
    (oldest^..newest; refused from the root commit);
  - **save to previews / save reversed to previews** for exactly 2 marks: a
    commit pair named after the newer commit's subject (a duplicate says which
    entry it already is);
  - **review marked range (AI)…** — exactly what the compare rows show;
  - **drop N marked commits…** — one interactive rebase, gaps allowed
    (`POST /api/commit-drop`);
  - **cherry-pick N marked commits onto <branch>** — one sequencer run, oldest
    first; a merge commit is refused by name (`POST /api/commit-cherry-pick`).
- **Reorder & squash.** Squashing commits that are not adjacent asks "Selected
  commits aren't adjacent. Reorder them adjacent, then squash?"; yes moves the
  skipped commits to just after the squash.
- **shift+click and shift+↑/↓ mark a run** of commits on the Commits pane.
- **Rename / delete a branch from its tip commit**: one pair per local branch on
  the row; delete is hidden for the checked-out branch.

## Workspaces: several repositories open at once

### Added
- **Workspaces.** A workspace is a named, ordered set of up to five
  repositories the TUI opens together, like a VS Code multi-root
  workspace. Define them in the command palette's **Workspaces…** popup
  (`n` new, `r` rename, `d` delete, `o` open; inside one: `a` add a
  repository — the ones open now, the `R` registry's recents, or a typed
  path — `d` remove, `K`/`J` move, `s` pick the settings repository), or
  edit `workspaces.toml` beside `repos.toml` under the state dir. Every
  edit saves at once and applies live to the open workspace.
- **A probe round across every surface a workspace touches** (three
  review agents, 39 defects reproduced, all fixed): per-member settings
  (branch filters, tools, refresh, versions, the hook) are written to the
  viewed member's own config and a full reload no longer rebinds the
  Settings target; the `<seq>` counters, the session-docs directory, the
  published snapshot and a page-started session all follow the right
  member; the settings repository stays the member gg was opened in. A
  worktree a member just gained, a workspace sharing a member with the
  open one, a removed viewed worktree, a console's or a tour's way back
  all stay inside the workspace. The store refuses a newer gg's file,
  moves a corrupt one aside, applies popup edits to the file as it is
  (two gg processes keep each other's changes), asks about running
  sessions before deleting the open workspace, and normalises a
  hand-edited definition (one member per repository, the cap). A bare
  member is never a worktree, a remounted member is watched again, a
  failed first read is retried, a stale member read is dropped, a
  submodule's identity is its checkout, alt+N on a fresh member sticks.
  A late Path… pick joins the workspace it was picked for; R opens on
  the current repository; the slow-filesystem warning and the ● marks
  follow the right rows; `--workspace` edge spellings are usage errors.
  Parked navigates in sleeping members expire, a commit-message result
  for a member is kept, a commit reveal from another member asks to
  switch. Three more e2e scenarios pin R → workspace and Leave, the
  popup edits, and a one-workspace launch.
- **A second probe round** (three review agents, 31 defects reproduced,
  all fixed). A member's service owns its repository state: its forge
  verdict, pull-request caches, base repository and tag cache were home's
  (member B on GitHub showed no pull requests when A had none, and B's
  PR #7 was A's); a member's first visit probes its forge and reads its
  remote name for `gg://` links. While a member sleeps: one that went
  missing and came back is read and watched again; a removed last-viewed
  worktree no longer refuses the switch into it; a refresh of its group
  keeps the cursor on its row; two reads land in order; a failed first
  read polls only until one lands, then the watcher starts; a member gone
  missing drops its rows and ring stops; a heading click revives a
  remounted member; a window's answer for its parked slot queues there
  instead of landing in the member on screen; a member switched to before
  its load landed gets its own session-docs directory once known.
  Interrupted GitHub sends and the typed send body stay with their member
  and a member switch frees the PR read slot. Moving a member's repo
  config and the first-run detections (page session start, Start agent,
  task launch) no longer rebind or overwrite the settings repository's
  file. Membership is judged on the workspace as it opens: a repository a
  hand-edited file lists past the cap is refused, never re-rooted away
  from; a linked worktree listed beside its main is one member; an edit
  in a popup whose workspace another gg deleted or renamed no longer
  brings it back; Path… accepts a bare repository. Two same-second
  quarantines keep both files and a read-only state dir fails fast with
  the real reason. The add picker's filter takes spaces, R's cursor stays
  on the current repository after a filter edit, the launch dialog and the
  drop prompt wrap on words, popup rows stay on one line, hint lines break
  between keys, `gg --workspace <name> version` is a usage error, and a
  worker's tour in another member survives the look into it.
- **Launched from a linked worktree, a repository is still itself.** The
  home slot's identity (its main checkout) is final only once the worktree
  list or the health probe landed; until then a linked-worktree launch
  spelled the launch path, so `R` → a workspace naming the main checkout
  switched to the main checkout and dropped the request, and the launch
  question skipped itself. Membership now also matches any listed
  worktree of the repository, a start request survives a probe that beats
  the load, and `gg --workspace <name> <subcommand>` is a usage error
  instead of a silently dropped flag. `R` on a member's own entry lands on
  the worktree that member was last viewed in; a refused workspace name is
  explained in the user's language. ctrl+\ on another member's session
  adopts into that member (spec §4). A refresh of the member on screen
  keeps the sleeping members' head dates and ⚑ marks. The Workspaces popup
  reads the registry and stats member paths off the Update thread, and a
  member slot is made without a git round trip; a member's own load says
  whether its path exists. Removing the member on screen moves the view
  first, so a refused switch refuses the whole edit (file and screen stay
  in step). Every edit is applied to `workspaces.toml` as it is at that
  moment, under the file lock, so two gg processes editing at once no
  longer lose each other's workspaces.
- **The launch question.** Opening gg in a repository that belongs to a
  workspace asks which to open — one row per workspace, then "alone" —
  over the already loaded screen; esc opens the repository alone.
  `gg --workspace <name>` opens one without asking (the repository must be
  a member, else gg exits with a message).
- **Grouped Branches and Worktrees tabs.** Inside a workspace both tabs
  list every member under a heading row (its directory name; the parent
  directory added when two members share a name). The sort mode and the
  `/` filter are per panel and apply to every group; the alt+1…5
  branch-filter slot is per repository and acts on the group the cursor is
  in. Every other panel shows the member
  on screen. An action key or a click on another member's row shows that
  member first (a look), then acts there; a click on a heading adopts into
  that member; the cursor never rests on a heading. Every group carries
  its own head star, so the Branches tab marks the branch checked out in
  the worktree ON SCREEN with `*:` (the Worktrees tab's star is that
  worktree); the `?` help has a Workspaces section.
- **The walks span the workspace.** alt+w steps through every member's
  worktrees, group by group, in the order the Branches tab lists them;
  alt+a / alt+t walk every member's running agents / terminals; alt+A /
  alt+T stay with the worktree on screen; alt+q walks whatever worktree
  is shown. A step into another member is a look — gg's own worktree
  stays home.
- **Every member is watched.** A sleeping member keeps its own
  repository-level watcher (branches, worktrees); its rows stay current
  while another member is on screen (polling where the filesystem cannot
  be watched).
- **`R` switches workspaces and repositories.** Defined workspaces head
  the repository switcher (the open one marked ●); inside a workspace the
  member repositories carry ●; picking a repository outside the workspace
  re-roots and leaves it. The palette gains **Leave workspace**.
- **One look per workspace.** The process-wide config (`[ui]` with the
  theme, `[console]`, `[tasks]`, `[agents]`, `[web]`, `[forge]`,
  `[debug]`) comes from the workspace's *settings repository* (`s` in the
  popup; the member gg was opened in by default) and stays while the
  workspace is open; each member keeps its own `[worktree]`, `[branches]`,
  `[tools]`, `[refresh]`, `[versions]` and `[notes]`. The Settings popup
  names the settings repository in its title.

### Changed
- An adopt into another member (enter on its worktree row, a heading
  click, `R`, a link) moves gg's home there — the exit directory, the
  session snapshot, the published worktree and the hosted web page follow —
  without a reload: open windows stay in their worktree's slot. ctrl+\
  into a member's session adopts too. Leaving a workspace, opening another
  or removing a member asks before dropping a member with running sessions
  (leave them running, stop them, cancel).
- The e2e harness builds sibling repositories (`[input] extra`) and seeds
  `workspaces.toml` / `--workspace` for TUI scenarios.

## gg web: a finished look

### Changed
- **gg web looks less like a terminal.** The sidebar, bars, menus, palette,
  help and buttons use the system's UI font; diffs, blame, the file view,
  consoles, the commit message and the sha/date column stay monospace.
  Sidebar sections carry icons and small-caps headers; pull / push /
  refresh are icon buttons; the palette, menus and dialogs are rounded with
  a shadow; list rows highlight on hover; every focused control shows one
  focus ring; hovers fade in (off under reduced motion); scrollbars are thin
  and themed; pane dividers are a hairline that lights up on hover; the
  footer reads as a status bar. Add `?classic` to the page URL for the old
  look. The TUI is unchanged.

## Hidden HTML comments in pull-request text

### Fixed
- **HTML comments in pull-request text no longer show.** Bots and templates
  hide markers in comments (`<!-- junie-review-comment -->`); GitHub shows
  nothing of them, but gg printed them as text in the TUI's review notes and
  the web's PR view. A comment block, an inline comment and a comment that
  only trails a one-line review comment now all vanish; a summary skips a
  comment it opens with. Inside code they stay as written. Other raw HTML is
  still literal text.

## `r` repaints the screen

### Fixed
- **`r` redraws the screen at the terminal's current size.** When gg misses
  a resize (the terminal shrank but no resize reached it), it kept drawing at
  the old, wider size: the header's path lost its end (`…/wt-` for
  `…/wt-orange`) and the right column was cut. `r` now reads the terminal
  size again and redraws every row, also while a reload is refused.

## Overviews from a worktree gg is not showing

### Changed
- **gg-overview no longer stops when the window shows another checkout.**
  Notes and session overviews are files in the agent's own worktree and a
  permanent overview lives on its commit, so the agent writes them anyway
  and says in one line where they show. Before, it told you to switch and
  wrote nothing (skill gg-overview v17, gg-overview-v2 v4, using-gg v180).
- **`gg session status` leads with the caller's checkout**: `this worktree:
  <path> — shown` or `— not shown (the window shows <other>)` (JSON
  `this_worktree`, `shown`). The window's home line is now `runs in:` (it
  was `worktree:`, which an agent read as "the window shows"); the JSON key
  `worktree` is unchanged.

### Fixed
- The `file_focus` that `gg session overview add` sends after writing now
  names the writer's worktree. A TUI or gg web page showing another one
  answers `gg is showing worktree <a>, not <b>: the document is saved and
  shows when the user opens that worktree` instead of `no open file <id>`.

## alt+q / alt+Q: walk one worktree's screens

### Added
- **`alt+q`** walks the shown worktree's own screens, round and round:
  **your windows** (the diff, history, blame, file view, files view or
  stash list you had open, kept exactly as they were) → its **agents** →
  its **terminals** → the **plain worktree** (no window, the Branches tab
  on its row) → your windows again. **`alt+Q`** walks the same ring
  backwards. Each session is bound when shown and, over a full-screen
  view, shows full-screen as with `alt+a`; `esc` from it brings your
  windows back.
- At the plain stop your windows wait aside — a history keeps streaming,
  a diff still loading gets its answer when they come back. Opening
  another window there drops them (each closed as its `esc` would; an
  open file stays in the background). A popup does not.
- From the Branches tab with no window open, the cursor's row picks the
  worktree (another worktree is switched to first; a branch no worktree
  has: nothing — unless a walk is in progress). No session and no window:
  a status line. `alt+a`, `alt+t` and `alt+w` switch the worktree it
  walks; leaving with `alt+w` keeps the parked windows with their
  worktree.
- The footer offers `[alt+q] this worktree` when there is something to
  walk; help rows for both keys.

### Fixed (alt+q follow-ups)
- A `t`-maximised top-left tab comes back maximised with the keyboard after
  a round trip through the plain stop (focus no longer lands on a hidden
  panel).
- A commit's AI reviews read while its files view was set aside now show
  when it comes back.
- A set-aside full commit tree / F file list is given up while its worktree
  sleeps and re-read on return, like a visible one (memory on huge repos).
- A popup still open when the set-aside windows come back keeps its
  in-flight read.

## ctrl+\ "Overviews & notes": the open-files tab becomes a tree

### Changed
- The TUI's `ctrl+\` **Open files** tab is renamed **Overviews & notes** and
  drawn as a tree (spec `docs/superpowers/specs/2026-10-19-documents-tree-design.md`):
  every overview on top — an agent's session overview, a stored review's,
  a commit's or branch's permanent one — collapsed, with the files it uses
  underneath (its path anchors and the files its note anchors sit on, in
  the order it names them; a stored overview's files show `@ <sha>`); then
  a **Notes** group (noted files no overview names) and an **Opened** group
  (everything else). A file an overview names is shown under it only.
- `→` expands an overview or a group, `←` folds it (from a file: back to
  its overview or group); `enter` opens the row — an overview itself, not
  its files; on a file under an overview, the overview beside that file at
  its first anchor there (an open split re-steers). `enter` on a group
  toggles it. What is expanded is remembered per worktree while gg runs;
  `/` opens whatever it matches for the filter only. `x` and `D` are
  unchanged.
- gg web's `ctrl+\` switcher gets the same tree (plan
  `docs/superpowers/plans/2026-10-19-documents-tree-2-web.md`): its Open
  files tab is renamed **Overviews & notes**, the same rows, keys and
  filter, a click on `▸`/`▾` folds, the row menu gains **Expand** /
  **Collapse**, and `enter` on a file under an overview opens the
  overview's split with that file on the right (a split already showing
  the overview re-steers). The web's list holds agent session overviews
  only (a stored review or commit overview is never in it), so its files
  have no `@ <sha>` form. `x` / `D` on a row with no document say so. What
  is expanded lives as long as the page.

## Overview anchors written in backticks are caught

### Fixed
- An agent that wrapped an overview's links in backticks
  (`` `[maybeReStick](internal/tui/viewport.go:135-150)` ``) stored an
  overview where nothing opens the code: a link inside a code span is plain
  text in the TUI, gg web and the IDE. `gg overview save` now refuses such a
  document and names the fix; `gg review save` (its overview) and `gg
  session overview add`/`set` report each one as `in backticks: …` (JSON
  `in_backticks`). All three warn when an overview has no anchor at all.
  A code span that merely contains brackets (`arr[i](x)`) and fenced blocks
  are not reported.
- The skills that teach anchors (gg-overview, gg-review, gg-cross-review,
  their -v2 versions, reviewing-with-gg, gg-delegate, using-gg) showed their
  anchor examples inside backticks, which an agent copied literally. They
  now write the examples bare, gg-overview shows a fenced example, and each
  says: backticks around a link make it plain text; for a code look put
  them inside the brackets (`` [`name`](path:N) ``).

## Experimental v2 skills: overview and review (`gg init --experimental`)

### Added
- `gg init --experimental` installs three experimental skills beside the
  regular ones, so they can be compared with v1 before they replace it:
  `/gg-overview-v2`, `/gg-review-v2` and `/gg-cross-review-v2`. Each runs
  only when the user types its command. Compared with v1, they read the
  change before writing (commit subjects and the PR description, the old
  code via `gg link … :old:` + `gg link text`, the callers, mechanical
  files), and the overview gains before → after, new terms (with changed
  meanings), core idea, contracts, `(inferred)` reasons and a rule that
  scales the sections to the size of the change. The reviews state before
  → after in the summary, always check contracts and list mechanical files.
  A plain `gg init --update` keeps an installed v2 copy current; `gg skill
  path` serves the v2 skills too.

### Fixed
- The gg-overview skill (v14) told agents to read a file at a commit with
  `gg show <sha>:<path>`, which gg show refuses. It now says `gg link --rev
  <sha> <path>:<a>-<b>` + `gg link text`.

## Session docs, part 4: the CLI writes the files, the steer verbs retire

### Changed
- `gg session note add|list|show|rm|clear` and `gg session overview
  add|set|list|show|rm|export` are FILE operations on the worktree's
  session-docs directory (spec
  `docs/superpowers/specs/2026-10-18-gg-session-docs-design.md` §6.2): a
  verb attaches a throw-away agentdocs store to the directory — the same
  validation prose, minted ids and temp+rename every reader trusts — and no
  window needs to be running. Ids are the file names (`20261019T110651-4dd2`).
  `note add` takes a path (read from the worktree, CRLF-tolerant; `f<n>:…`
  no longer names an open file); `note clear <path>` says `removed N notes
  on <path>` (`no notes on <path>`, exit 1); `rm` says `removed <id>`.
  `overview list` is `<id>\t<n> anchors\t<title>`, newest first (no state
  column); `show` prints `<id>\t<title>\t<author>\t<created>`, a blank
  line, the text; `export` reads the directory. `--json` notes carry
  `created`, overviews `author`/`created`.
- Writing a file shows nothing by itself: `overview add` and `set` end by
  posting one `file_focus` for the new id to the live window (routed as any
  bare verb; `--to` applies) and print its reply (`focused overview <id>
  "<title>"`); `--background` (now on `set` too) skips it; with no window
  live the verb prints nothing more and exits 0 — the file waits for the
  next reader. A reader asked to focus an id its watch has not delivered
  yet re-reads the directory once before refusing (the TUI and gg web).
- The steer verbs `note_add`, `note_list`, `note_show`, `note_rm`,
  `overview_add`, `overview_set`, `overview_list`, `overview_show`,
  `overview_rm` are RETIRED (spec §6.3): the TUI and gg web answer
  `error: "<verb> is retired: write the file (gg session note add)"`
  (`… (gg session overview add)` for an overview verb) before any other
  check, as a reply, so an old gg prints the fix. `steer.RetiredVerb` is the
  one list; the handlers (`internal/tui/steer_file_notes.go`,
  `steer_overview.go`, `internal/web/steer_notes.go`, `steer_overviews.go`)
  are gone. `docs/specs/gg-steer/steer-cases.json` carries two `retired`
  cases (the TUI's `TestSteerCases` and the web's
  `TestWebAnswersRetiredSteerVerbs` run them); `command.schema.json`
  names them; the steer design spec gains a dated revision section.
- The TUI's `gg session files` reply carries an overview document's
  `author`, `created` and `anchors`, as the web's rows did
  (`reply.schema.json` names the fields, plus `created` on notes and
  `author`/`created` on overviews).
- The TUI lists a noted working-tree file that is not open in the
  background (as gg web's follow pass did since part 3): the note's box
  shows once the file loads and `gg session files focus <path>` reaches it
  — what the retired `note_add` did by opening the file itself.
- `gg session note add` refuses a binary file and one over the diff size
  cap (`<path> has no lines to note`), reading through the service's
  worktree I/O (the repo's escape rule), as the retired handlers did.

### Added
- `gg session docs path` prints the worktree's session-docs directory
  (creating nothing — for an agent that writes the files itself);
  `gg session docs ls [--json]` lists every overview and note in it
  (`<kind>\t<id>\t…`).
- e2e: `s104`/`s105` drive the file verbs against a live page (the add's
  focus lands before the watch fires), `s107_session_docs_cli` runs with no
  window at all; the TUI harness's `overview =` step is gone — a scenario
  writes a `doc =` file instead (`tui_overview_anchor_bands`).

### Skills
- using-gg v178, gg-overview v16, gg-overview-v2 v3, gg-delegate v9: the
  session recipe (files in the worktree's directory, shown by every reader,
  kept until deleted; no window needed; never start gg web for it), the
  direct-write recipe (the directory rule, the id rule, the two file shapes,
  temp + `mv`, `lines` as the agent read them), the new verbs, the retired
  steer verbs, and that a worker's tours are files in its own worktree's
  directory. Run `gg init --update`.

## Session docs, part 3: gg web reads the directory

### Added
- gg web is a session-docs reader (spec
  `docs/superpowers/specs/2026-10-18-gg-session-docs-design.md`): a page the
  TUI hosts reads the terminal's attached store; a standalone `gg web`
  attaches its own store to the served worktree's docs directory at start
  and on every repository switch, and closes it on exit. A document an
  agent writes there by hand appears within the watch's wake: an overview
  as a row of the `ctrl+\` switcher's Open files tab (title, `overview · N
  anchors · author · age`), a note as a box on the file.
- Deleting is a separate, confirmed action on the page: `D` on an Open
  files row (or its right-click menu) deletes an agent's overview document
  or every note on a file; the note box's **delete** button, the viewer's
  `d` key and its `.` menu's **Delete note** / **Delete all notes on this
  file**; `D` in an open overview (a **delete overview** button in the
  split, where `D` flips the diff). A delete the directory refuses says so
  and leaves the row.
- `POST /api/session-docs` (`delete-overview` / `delete-note` /
  `delete-notes`); the open-files rows carry `author`, `created` and
  `anchors` for an overview (`gg session files --json` too).
- A note anchor in an overview names any document id (`note:<id>`), not
  only a memory `t<n>`: an overview written by hand that links its own
  note file had that anchor dropped.
- e2e: `{ doc = "<name>", content = "…" }` input steps write into the local
  repo's docs directory for `web = true` scenarios; `s106_session_docs_web`.

### Changed
- Closing is local on the page: `esc` and `x` (close in every tab) on an
  agent's overview or a noted file put it in the background — the document
  holds it in the list. `x` no longer removes notes or overviews; the
  interim gate of part 2 is gone. `POST /api/file-notes {op: dismiss}` is
  retired. An overview that left the directory is reported as "deleted",
  not "closed".
- The web's steer `overview_rm` deletes the document and answers
  `removed <id>` (the TUI's words); `note_show` reads a cold note's file so
  its answer carries the lines. Every web endpoint and the steer wire accept
  a document id (a file name) where they took `f<n>` / `t<n>`; `gg session
  overview set|show|rm|export <id>` and `gg session note show|rm <id>`
  accept one too. Overviews and notes a standalone `gg web` files for an
  agent get minted ids (`<UTC second>-<4 hex>`), as the TUI's do.

## Session docs, part 2: the TUI reads the directory

### Added
- The TUI attaches every worktree it shows to that worktree's session-docs
  directory (`<steer inbox>/docs/`, spec
  `docs/superpowers/specs/2026-10-18-gg-session-docs-design.md`): the home
  worktree as it loads, every fast-switch slot as it shows. A document an
  agent writes there by hand — no gg verb — appears within the watch's
  wake (2 s at most): an overview as a row of the `ctrl+\` Open files tab
  (title, anchor count, author, age), a note as a box on the open file it
  names (placed cold from its `lines`, then re-anchored as today).
- `D` on an Open files row deletes an agent's overview document, or every
  note of a file, after the usual Delete / Cancel modal; the `.` menu gained
  **Delete overview**, **Delete note** (the `d` key now asks first) and
  **Delete all notes on this file**.
- Agent tours (a worker's brief and reports) are written as overview files
  in the worker's worktree directory (`tour-brief-…` / `tour-report-…`,
  author `gg`); a report replaces its file in place, a deleted tour returns
  only with a new report.
- e2e: `[[tui.step]]` takes `doc = { name, content }` / `remove_doc` to
  write or delete a session document by hand; scenario `tui_session_docs`.

### Changed
- Closing is LOCAL: `X`/`esc`/`x` on an agent's overview takes it off the
  screen and keeps its row and its file; closing a file keeps its notes. An
  overview whose file disappears closes with "overview … was deleted".
- A delete the directory refuses (permissions, a lock) keeps the row and
  says "could not delete …"; "Delete all notes" counts what it unlinked.
- Interim, until part 3 (gg web): the hosted page's `x` (close everywhere)
  no longer removes an overview or a file's notes from the store when the
  worktree is attached — those are an agent's files and the page has no
  confirm yet.
- The steer verb `overview_rm` deletes the document (reply `removed <id>`),
  `note_rm` keeps deleting; both still work until plan 4 retires them. An
  overview's id is its file name (`f<n>` stays for open files).

## Session docs, part 1: the file layer (no user-visible change yet)

### Added
- `internal/agentdocs` can attach a worktree to its session-documents
  directory (`<steer inbox>/docs/`): `<id>.md` overviews (a `+++` TOML front
  matter, then markdown whose links are anchors) and `<id>.toml` notes that
  carry the lines they sit on. The store loads the directory, watches it
  (fsnotify with a 2 s poll fallback), reconciles by file name, places a
  loaded note from its lines (cold anchoring) and then re-anchors as before,
  and writes every mutation of an attached root as a file (temp + rename,
  writer-minted ids, no lock). Nothing attaches yet: the TUI (part 2), gg web
  (part 3) and the CLI/skills (part 4) follow. Spec:
  `docs/superpowers/specs/2026-10-18-gg-session-docs-design.md`; conformance
  material for the IDEA plugin in `docs/specs/gg-session-docs/`.

## gg session: the IDE needs no flag when it is the only window

### Changed
- A bare `gg session <verb>` reaches the IDE plugin when no gg TUI and no
  gg web page is live for the worktree. Before, the IDE was a target only
  with `--to ide` (or `GG_SESSION_TO=ide`), so every agent beside an IDE
  had to be told to add the flag to every verb. While a TUI or a web page
  is live nothing changes: they keep the bare verb and `--to ide` picks the
  IDE. The spec records the superseded ruling.
- gg-overview skill (v12): the user says only WHAT to present. The skill
  now finds the window itself (`gg session status`, no `--to`), picks the
  newest gg when an old one shadows it, falls back to the in-memory kind
  when the commit cannot carry the save, and writes the overview as a
  walkthrough in execution order (how it works, why this shape, edges,
  not covered) — never a list of files. using-gg (v175) describes the new
  routing.
- gg-overview skill (v13): a verb answered `queued: no answer from the IDE
  within 2s` is neither repeated nor a reason to start gg web beside a live
  window — the skill waits, checks with the matching list verb, and after
  two misses tells the user the window did not take it and stops.

## gg session --to ide: an IDE as a third steering target

### Added
- `gg session <verb> --to ide` (or `GG_SESSION_TO=ide` as the default `--to`)
  reaches an IDE plugin that publishes `ide.json` in the worktree's steering
  inbox and drains its own `ide/` sub-inbox — the TUI drains and unlinks every
  top-level command, so the IDE's files live beside, not among, them. Never
  implicit: without `--to`/the env var, routing is unchanged. `gg session
  status` lists the IDE. Spec:
  `docs/superpowers/specs/2026-10-15-gg-steer-ide-consumer-design.md`;
  conformance material (command/reply/presence schemas, a replay corpus,
  reanchor cases, EncodeRepoKey vectors) under `docs/specs/gg-steer/`.

## gg web: an agent showing a review or overview closes its console

### Fixed
- gg web agent console: an agent that ran `gg session navigate <review
  link>` (the end of `/gg-review`, with or without an overview) opened the
  review on the panes UNDER its own console — only a strip of the review
  showed beside the sidebar, and the user had to step out of the agent and
  close the console to read it. The console now gives way (closes; the
  session keeps running, ctrl+\ brings it back) whenever an agent shows the
  user something: a review, a permanent overview (`?overview=` link), a
  temporary overview or file it brings up (`gg session overview add`,
  `gg session files focus`), or a place on the panes, as before.

## gg notes store format: a spec other tools can read overviews with

### Added
- `docs/superpowers/specs/2026-10-15-gg-notes-store-format-design.md`: the
  stored form of a permanent overview — where the store is (`<state>/gg/
  notes/<key>/commits.toml`, the key = the first 8 bytes of SHA-256 over the
  cleaned git common dir), the `[[notes]]` envelope, the canonical document,
  the anchor grammar, the markdown subset and the reader rules — written so
  a reader that is not gg (first: an IDEA plugin) can show the same overview
  from the same files. Conformance material ships in
  `docs/specs/gg-notes-store/`: a strict JSON Schema (gg's own drift guard,
  checked against gg's canonical output by a test), a lenient twin for
  readers, and a two-file fixture store gg itself reads in a test.
- `gg overview store [--json]`: the store directory, its key and the two
  files overview records live in (`commits.toml` for a commit's,
  `previews.toml` for a pull request's) — the oracle a reader checks its
  key derivation with; works in a repository with no commit yet.
- Part 2 of the spec
  (`docs/superpowers/specs/2026-10-15-gg-notes-store-format-part2-design.md`):
  review records and their document (both diff sides, scope, PR fields,
  remark identity), committed line notes and replies with thread
  resolutions, live notes in per-worktree parts with gg's relocation rule
  spelled out, the meta/display declaration, and what is not in the store.
  Conformance material: review-document schemas, a fixture of every record
  kind written by gg's own store (`-update-fixture`), fingerprint vectors
  and relocation cases as JSON a reader can run.

## gg web: `}` / `{` reach every noted file of a stack

### Fixed
- gg web stacked diff: `}` / `{` stepped only between the note rows already
  on the page, and a stack reads its files lazily — in a pull request or
  review with notes further down (every file not scrolled near yet, every
  file of a stack past 100), the keys did nothing, silently, as if the notes
  had never loaded. The step now walks the files that CARRY notes, like the
  terminal's: a file's next note first, then the next file whose ◆ count
  says it has notes — unfolded, fetched, landed on its first (or last) note,
  one file per press — and the ends say "no next / previous file with
  notes". The ◆ badge and the step read ONE count rule (`rowNoteCount`), so
  they can never disagree. The PR's own review stack and the gathered
  pull-request threads both walk this way.

## Stacked diff: the current file follows ↑/↓ and the wheel

### Fixed
- TUI stacked diff: `↑`/`↓` and the mouse wheel scrolled the view but left
  the cursor behind, so the title, `file N/M`, `h`, `b`, `H` and the note
  keys still acted on a file scrolled off screen (`h` opened the history of
  the wrong file). The cursor now stays put while it is on screen and moves
  to the nearest visible line once a scroll would leave it behind.


## Big stacks: files on screen load at once; ‹ change › stay live

### Fixed
- A stack past 100 files left the files on screen when it opened folded
  until you scrolled — a review opened on its Summary showed a column of
  folded headers that never loaded. Every file a stack folded itself now
  unfolds and loads whenever it is on screen, at open too (TUI stacked diff
  and overview split, gg web stacked diff and overview split). A fold by
  hand still stays.
- gg web: in a stack, **‹ change** / **change ›** were disabled while no
  change rows were loaded yet; they stay enabled while a folded or unread
  file can still hold a change, and the step opens it.

## Big stacks unfold as you read: the overview split and gg web

### Changed
- The rule the TUI's stacked diff got — past 100 files the stack opens
  folded, and a folded file unfolds (and loads) once a scroll brings it on
  screen or the cursor moves onto it; a fold by hand stays — now holds in
  the TUI overview split's file column, in gg web's stacked diff and in gg
  web's overview split. In the browser it is the scroll that brings a file
  in (wheel, keys, the scrollbar).

## Big stacks unfold as you read

### Changed
- TUI: a stacked diff of more than 100 files still opens with every file but
  the opened one folded, but a folded file now unfolds — and loads — as soon
  as paging or scrolling brings its header on screen, or the cursor moves
  onto it. Paging through a big commit or review reads like a small one
  instead of a list of headers. A file folded by hand (`-`, `_`) stays
  folded, and the headers on screen when the stack opens stay folded until
  you move.

## Review stacks: } / { reach every remarked file

### Fixed
- TUI: in a STACKED review diff, } / { stepped only into files already
  loaded. A file not fetched yet — every file of a stack past 100 files
  opens folded, and a smaller stack loads only near the screen — counted as
  having no remarks, so the walk stopped with "no next file with notes".
  The step now reads the review's own counts, unfolds the file, fetches it
  and lands on its remark.

## alt+w: close every window, then walk the worktrees

### Changed
- **alt+w first shows where you are, then moves.** When the Branches tab has the keyboard and its cursor is on the shown worktree's branch, alt+w moves to the next worktree, as before. Otherwise the first press closes every window — a diff, a history, a blame, the files view (a commit's files, a compare, a pull request or its review), the stash list; an open file goes to the background; a shown agent or terminal console hides and keeps running — and shows the current worktree in the Branches tab, cursor on its branch; the next press moves on. Arriving at a worktree closes its parked windows too, so alt+w always lands on the Branches tab. Before, an open pull request kept covering the Branches tab, and alt+w over other windows moved on at once and kept them with the worktree.
- **alt+w, alt+a, alt+t, alt+A and alt+T do nothing while a popup is open** (also during a decision, or while text is being typed). Before, a popup that could wait was parked with the worktree and came back on return; the user's own switch from a worktree row still parks it.

## Permanent overviews: the leftovers

### Added
- gg web: View all notes — right-click an overview row for its menu:
  open, export as HTML, delete.
- TUI: a Branches └ Overview sub-row's footer says **[enter] open**.

### Changed
- `gg overview save`: a remark path's leading `./` is dropped, as an
  anchor's is (`./a.go` is `a.go`). A directory anchor is refused as "a
  directory — link a file"; a text file too large to show its lines as
  "too large to show its lines — link the file" (it was called binary).
  Each problem is listed once; a path holding a NUL is refused on its own
  and the other paths are still checked.
- `gg overview list --json` rows carry `pr` and `scope`; `gg overview show
  --json` of a stored document that no longer parses exits 1 with `warn`.
- `gg links` / a note link of an overview id is the overview's
  `?overview=` link, not a `?note=` one.

### Fixed
- The save check's git reads take the per-repo reservation and run in
  batches.
- TUI: deleting an open overview shows one status line, not two; an
  overview open in a sleeping worktree closes when that worktree shows
  again; the PR view's cursor stays on its Overviews row when the counts
  reload; a `?overview=` navigate answers after the document is read (a
  document gone in between answers fail).
- gg web: in the narrow layout, deleting the overview an anchor's file
  came from drops the way back — Back no longer brings the deleted copy
  back; an open PR view shows an overview saved or deleted behind the
  page at once; a steered link reads the document once; one delete at a
  time; `r` on a permanent overview's anchor says where its link is.

## Copy a branch prefix

### Added
- **Settings → Branch prefixes: `y`** copies the selected prefix's template
  text (e.g. `<parent-branch>_BCK_<date:yyyy-MM-dd_HH-mm>`) to the clipboard;
  the footer and the Settings help say so.

## Export an overview from where it is listed

### Added
- **View all notes: `ctrl+e`** exports the overview under the cursor — a
  permanent overview, or a review's stored overview — as one HTML file (TUI:
  asks where to write it; gg web: a download). The footer offers it only on
  such a row.
- **gg web:** *Export as HTML* in the right-click menu of a permanent
  overview's row (the branch sidebar's └ Overview, a PR view's Overviews
  entry) and of the review view's ≡ Overview row, and *export as HTML:
  <title>* beside each *open overview* in the commit menu — the TUI's rows,
  in the browser. Every web export goes through one gate, so a repeat start
  while a page builds is dropped.

## Note meta: a bold summary survives gg's read-back

### Fixed
- **A note whose summary is one bold line keeps it in gg's PR view after it is sent.** gg took such a line for the badge line it writes and hid it. A plain (non-alert) badge line now comes with a hidden `<!-- gg-badges -->` line above the marker, and gg strips a plain bold line only when that tag is there. GitHub shows nothing of it (checked with GitHub's markdown renderer). Plain badge lines sent before this change (none outside the sandbox PR) read back with their badge word as the title.

## A worker's kickoff asks for its task and result on screen

### Changed
- **The one line gg starts a worker with now asks it to print its task first (under `Instructions`) and to end with its whole result (under `Result`)**, besides pointing at the gg-delegate worker protocol. A model that skims the skill still leaves both in its console.

## Agent skills: user-facing text in ASD-STE100

### Changed
- The skills that write text the user reads — using-gg, reviewing-with-gg,
  gg-review, gg-cross-review, gg-overview and gg-delegate — tell the agent
  to write notes, summaries, overviews, briefs and reports in ASD-STE100
  Simplified Technical English (80% compatibility when possible). Code,
  paths and commands stay as they are. Run `gg init --update` to refresh
  installed copies.

## Overview HTML export: small fixes

### Fixed
- gg web: pressing `E` twice (or `E` and the *E export html* chip) while
  the page is being built no longer downloads the overview twice.
- The exported page: picking a file from the file list no longer leaves
  the list holding the keys — **n / p / D** work at once.
- A too-large export stops reading files as soon as it passes the 30 MB
  cap (it read every file first), and its message no longer under-counts:
  while reading it says "at least N MB", a built page names its real size.
- `gg overview export` and the TUI read a permanent overview once per
  export, not once per file.

## The overview split: } / { walk every remark, no Send to background

### Changed
- **`}` / `{` in the overview split's file pane walk all the overview's
  remarks**, as the stacked view does: past the shown file's last remark,
  the overview's next file that has one comes into the pane on it (the
  stacked view's file order; `{` goes back the same way). Before, they
  stopped at the shown file. *Next note* / *Previous note* in the `.` menu
  do the same.
- **A permanent overview's remark box says `overview`** (`Claude · overview ·
  line 4`), in the split, its D diff and the stacked view — as gg web
  does; a review's remarks keep `review`.
- **No *Send to background* in the split.** The overview drives which file
  the pane shows, so the row is gone from both panes and `ctrl+]` does
  nothing in the file pane; `esc` puts the overview (and its file) in the
  background as before.

## A stacked diff loads the files the mouse wheel scrolls to

### Fixed
- **Scrolling a stacked diff with the mouse wheel left files at "(not loaded yet)".** The stack loads the files near the viewport after every key, but the wheel (and a click) never asked for them, so files past the last key-loaded window stayed empty until a key was pressed.

## A click on the files tree takes the keys from the agent console

### Fixed
- **Clicking the files tree (a commit's or a review's files, an overview) beside a focused agent console now moves the focus there.** The tree shares the console's column focus, so the click lit the tree but the console kept its blue border and every key; it now steps out of the console as ctrl+] does.

## Note meta on GitHub and in the skills

### Changed
- **What gg posts to GitHub is rendered by the forge from neutral parts.**
  - A sent note or remark opens with its declared badge words in bold (`**issue · high**`), inside a GitHub alert when its level is high (CAUTION), medium (WARNING) or low (NOTE).
  - The details fold holds the rationale and the declared `line` rows; the raw tag list and the `confidence:` line are gone.
  - Meta never leaves gg as data: keys without a place, meta added later (a Mark, a double-check) and the display declaration stay home. Badge and line text is markdown-escaped.
- **gg's own comments read back with their summary first:** in a PR's view the badge line a gg-sent comment opens with is dropped again, so its row shows the summary, not "quote" or the badge words.
- **Skills (using-gg v171, reviewing-with-gg v19, gg-review v6, gg-cross-review v6, gg-overview v9):** reviewing-with-gg gains "Meta and display" — the fixed mechanism, the suggested vocabulary (`kind`, `severity`, `intent`, `confidence`), the audience rule, the default display block and worked examples. The review prompt carries the same block. Cross-review merges in the new vocabulary and keeps an undecidable point as a `question`. The old `severity = bug | risk | design | nit` is gone.

## A worker reads back its own report

### Added
- **`agent_screen` / `gg agent screen` without an id is your own session.** A worker can now read back the reports it sent with `gg agent screen --reports`, without knowing its own id. Before, it needed `gg agent screen <id> --reports` and was never told its id. using-gg v170, gg-delegate v6; run `gg init --update`.

## The overview split's file pane copies lines

### Fixed
- **The `.` menu of the overview split's file pane** now offers what the
  full-screen viewer of the same file does: **Copy line** (and **Copy
  selected lines** under a marking), **Copy link**, the file's path,
  absolute path, name and commit id, **Bookmark this file**, **Add to
  shelf** and the compares — the file at its commit, also in the D diff.
  Before, only *Copy file link* was there, and rows of the files view under
  the split leaked in.
- **An overview is no file:** its menu (split or full-screen) no longer
  offers a path, a file link, a bookmark, the shelf or a compare for
  `overview-<id>.md`.
- **A file at a commit bookmarks that commit's version** (the full-screen
  viewer bookmarked the working-tree file of the same path).

## Permanent overviews in gg web

### Added
- **gg web (and the page a TUI hosts) shows permanent overviews as the TUI does.**
  - A commit holding one shows `≡` on its row, from any branch; its right-click menu offers **open overview: <title>** per overview.
  - A branch whose tip is an overview's commit (made on it) lists a `└ Overview` row under it: a click opens it, right-click offers **Open overview** / **Delete overview** (asks first).
  - View all notes lists a commit's overviews under **Overviews** (enter opens over the list, esc comes back; ctrl+d deletes; ctrl+l copies the link). A pull request's view lists the PR's overviews under **Overviews** (`older tip` when the head moved on).
  - An overview opens in the overview split: the file at the overview's commit, its remarks in boxes titled `overview · <agent> · line N`, D flips to the commit's change, S stacks, E exports.
  - `?overview=` links open it; a deleted overview's link opens its commit and says so. An open overview deleted elsewhere closes on the next notes refresh, saying so.

## gg web: the PR re-list stops with the server

### Fixed
- **Closing gg web now waits for a PR list refresh it started** (one runs after every PR fetch or forget, and on the list interval). It used to keep running unowned, so it could still write the PR cache after the server was gone; in CI this broke a test's temp-dir cleanup ("directory not empty").

## alt+x past an unfocused console

### Fixed
- **alt+x opens the text templates window over an unfocused agent or terminal console**, docked or full-screen. The console used to swallow the key, so writing a text for it meant leaving its column first. Closing the window returns to the console. A focused (bound) console still sends alt+x to its program.

## gg-delegate: the worker shows its work

### Changed
- **The overseer starts the worker and hands back** (gg-delegate v5).
  - It prepares the worktree, writes the brief and starts the worker, then tells you where it runs. It no longer waits by default.
  - It waits, checks or relays a result only when you ask. A result asked for later is read with `agent_screen` and shown in its reply, not left behind a menu.
  - A finished worker is left running, so its console keeps the instructions and the result.
- **The worker shows its instructions and its result in its own console.**
  - Its first message prints the brief under `Instructions`; its last message prints the whole report under `Result`.
  - It still files the final `agent_report` (Open report, a waiting overseer).
  - A question it cannot answer from the brief is asked in its console too.
- **Files only when asked:** a brief's `## Files` section names where the instructions and/or the result go (default `<worktree>/BRIEF.md`, `<worktree>/REPORT.md`). The worker never commits them.
- using-gg v169 and gg-overview v8 say the same. Run `gg init --update`.

## Copy a pull request's link before opening it

### Fixed
- **Copy pull request link works on a PR you never opened.** `L` on the
  Pull requests list (and its `.` menu row and the details popup) used to
  refuse an unfetched PR with a status line; it now fetches the PR's head
  first, then copies. The status line wears `⏳` and the elapsed seconds from
  the key press until the link is copied, so a slow fetch never reads as a
  dead key. The web's PR menu offers `copy gg link` on every PR: an
  unfetched one is fetched under the PR mask first.

## Export a permanent overview as HTML

### Added
- **A permanent overview exports as one HTML file**, like a review's or an
  agent's overview: every file a link names at the overview's commit, its
  diff as the split's **D** shows it (the commit's own change; a PR
  overview's: merge base → head), no remarks.
  - **TUI:** **Export as HTML** in the `.` menu of a Branches *└ Overview*
    row and of a PR view's Overviews entry, and **Export as HTML: <title>**
    beside each **Open overview: <title>** in the Commits `.` menu (the open
    overview's own `.` menu already had it).
  - **CLI:** `gg overview export [--out <path>|-] [--force] <id|gg-link>`.
  - **gg web:** `GET /api/overview-export?overview=<id>`; the page's `E`
    on an open permanent overview downloads it.

## Note meta in gg web

### Added
- **gg web shows note meta the way the TUI does.**
  - Diff note boxes, the viewer's temporary notes and a review's remark boxes now lead their title with the declared chips (filled or text, in the seven meta colours) and the audience marker (`→ author` / `for you`).
  - The declared frame colours the border; a stale note stays dim.
  - `line` keys are dim rows under the title, and a details row lists stored meta, added meta and display problems.
  - Each reply shows its own chips.
  - A too-wide title elides its path in the middle first, then cuts its words; the chips go last.
- **Review view:**
  - The header gains a counts line (`2 issue · 1 for author`).
  - File rows end with a compact `issue 1` while it fits.
  - Other notes carry their chips.
- **Send to GitHub panel:**
  - An opened row shows one meta row.
  - The severity chip takes its badge colour.
  - Nothing is ticked, filtered or dimmed by meta.
- **Mark** in a note box's right-click menu: agreed / disagreed / deferred / clear (`POST /api/notes/mark`).
  - It is a `status` tag only, and is never offered on a GitHub thread.
  - Inside a review view, the counts follow the mark.
- **The note-edits notice:** a notes file a newer gg wrote raises the TUI's own "note-edits is unavailable" notice in the notification centre.
  - Dismissing it in either frontend silences both.
  - Mark is hidden while note-edits is unavailable.

## Note meta in the TUI

### Added
- **Note boxes show what a note is.** The declared badges (coloured chips or
  words) and the audience marker (`→ author` / `for you`) lead the box title,
  the declared frame colour paints the border, `line` keys are dim
  `label: value` rows under the title, and a details row lists stored-only
  meta, meta added later (`added: severity: high → low (MR)`) and any
  display problems. Meta with no declaration (converted tags) shows as line
  rows. A too-wide title elides its path in the middle first, then cuts its
  words, the badges last. Temporary agent notes and the remark boxes of a
  review's overview split show the same.
- **Review view counts.** The header line counts the remarks in plain words
  (`2 issue · 1 good · 2 for author · 1 for you`), each file row ends with a
  compact `issue 1 note 1` while it fits, and the summary's Other notes rows
  carry their badges.
- **Send to GitHub panel:** an opened row (→) shows one meta row — badges,
  audience marker, line entries. Nothing is ticked, filtered or dimmed by
  meta.
- **Mark…** in a note's `.` menu: agreed / disagreed / deferred / clear — a
  `status` tag on the note (a remark's lives on its review), shown as a
  badge. It resolves, sends and folds nothing.
- Theme roles `meta_red` … `meta_grey` (Dark, Light, Terminal; override
  under `[themes.<name>]`).
- A notes file written by a newer gg raises a notice (`note-edits is
  unavailable`): notes stay readable, this build will not change them.

## Permanent overviews in the TUI

### Added
- A commit holding a permanent overview shows `≡` in its own marker cell
  right of `✎` in the Commits list (from any branch). The commit's `.` menu
  offers **Open overview: <title>** per overview; a branch whose tip is an
  overview's commit (made on it) lists a `└ Overview: <title>` row under it
  (enter opens it; `.` = Open overview / Delete overview, Delete asks).
  View all notes lists a commit's overviews under **Overviews** (enter
  opens, `ctrl+d` deletes, `ctrl+l` copies the link); a pull request's view
  lists the PR's overviews under **Overviews** (an overview of an older
  head says *older tip*). An overview opens as the overview split: the
  document on the left, the file AT the overview's commit on the right with
  the overview's remarks; `D` flips to the commit's own change of the file,
  `S` stacks the linked files, a narrow terminal opens it full-screen.
- `?overview=` links (`gg session navigate`, `gg open`, the `#` prompt)
  open the overview; a removed overview's link opens its commit and says so.
- An open overview deleted anywhere (the CLI, another window) closes when
  the note counts reload, saying so.

### Changed
- The Commits row's marker area is 5 cells (`↓ ↑/badge ✎ ≡ space`): every
  commit row moved one column right.
- The gg-overview skill (v7): an overview is PERMANENT by default (`gg
  overview save`, then `gg session navigate` to its link when a gg window
  is open — gg web is never started for it); a temporary in-memory overview
  only when the user asks for one. using-gg v167 says so.

## Note meta (core)

### Added
- Every note can carry free `meta` key/values and a `display` declaration
  saying how each key is shown (badge, frame, count, line); a review
  document declares it once for all its remarks (file and remark override).
  `gg note add|reply --meta k=v --display <json|@file>`,
  `gg note meta <id> set|unset|display`, the MCP `gg_note_meta` tool, meta
  and display on `gg_note_add` / `gg_note_reply` / `gg_notes_apply` and on
  `gg session note add`. `gg note show` / `list` print a note's meta. Meta
  is a glance aid: it never sends, resolves or blocks anything.

### Changed
- Notes files are format 3: `key: value` tags and the confidence number
  become meta when a file is read; a notes file written by a newer gg is
  read-only. A re-saved review keeps the marks written on its remarks.

## Smaller Go build cache across worktrees

### Changed
- **`test.sh` / `test.cmd` build with `-trimpath`** (as `build.sh` already
  did). The checkout's path no longer enters Go's build-cache keys, so each
  feature worktree reuses main's entries for every package it hasn't changed
  instead of storing its own copy (`internal/tui` alone is ~85 MB per copy) —
  including the gg binaries tests build. The fake `gh` the forge tests build
  finds its source through `go env GOMOD`, since `runtime.Caller` paths are
  module-relative under `-trimpath`.

## Permanent overviews (CLI)

### Added
- **`gg overview save|list|show|rm`.** An agent's overview stored on a
  commit — HEAD, a commit or branch-tip link, or a pull request — as a note
  tagged `overview`: the gg-overview document with its remarks on lines of
  the files at that commit. The save checks the whole document against the
  commit and refuses it as a whole (nothing stored, every problem listed)
  when a link names a note, a missing path or lines past a file's end, or
  when an anchored file has uncommitted changes. The same commit and title
  replaces. An overview is shown only as itself — never as a note, a remark
  or a review, never sent to GitHub. `?overview=<id>` links resolve, and are
  refused when moved onto another commit or the overview is gone. (The TUI
  and web surfaces follow.)

## Export an overview as one HTML file

### Added
- **Export as HTML** turns any overview into ONE self-contained `.html` file
  to hand to someone outside gg: an agent's in-memory overview, or the
  stored overview of a commit, range, preview, branch or pull-request
  review. Opened from disk, with no gg and no network, it shows the same
  split as gg web — the overview on the left, the code on the right; a click
  on a link opens its file with the lines marked, **n / p** walk the links,
  **D** flips file ↔ diff, a file list opens any included file, and below
  900 px the panes stack.
- It carries every file a link names, in full at its frozen version (the
  review's tip; the working tree for an agent's overview), and that file's
  diff (the review's range; HEAD → working tree). Files no link names, and
  **notes of any kind**, are left out; a link the export cannot open draws
  as plain text. The page is capped at 30 MB (the error names the largest
  files).
- Where: **gg web** — `E` on an overview, or the `E export html` chip (a
  download); **TUI** — **Export as HTML** in the `.` menu of an open
  overview or of a review's *≡ Overview* row (asks where to write it); **CLI** — `gg review export [--out <path>|-] [--force]
  <review-link|id|latest>` and `gg session overview export <id> [--out …]`.

### Changed
- gg web's embedded page is now its own package (`internal/web/static`), so
  the export inlines the same `style.css`, `markdown.js` and `splitdiff.js`
  gg web serves.

## TUI: n / p in an overview's file leave the overview's selection alone

### Changed
- In the full-screen file viewer an overview's link opened (the narrow
  terminal's way), **n / p** move the cursor and the current band only — the
  overview's selected link stays where it was, as in the split and in gg web,
  so backspace returns to the link you opened the file from.

### Fixed
- Two emergency state dumps (alt+U) in the same millisecond no longer write
  one file: the second is named `state-<time>-2.txt` (created exclusively).
- The fuzzy matcher's speed test takes the fastest of five runs, so a busy
  moment of a parallel `-race` run no longer fails it.

## The overview split's diff: copy mode follow-ups

### Fixed
- The review diff reloading while `v` runs in its cut view keeps the cut
  view (it used to come back scrolling for good), and the status line says
  "▸ the text reloaded: copy mode ended".

## gg web: Send to GitHub… on a pull request's review

### Added
- A review's right-click menu in a pull request's Reviews block — and on
  the review opened from there — offers **Send to GitHub…**, the same send
  panel the pull request's own menu opens (only for an open pull request).

## Send panel: → and ← show and hide a row

### Added
- In the Send to GitHub panel — the TUI's and the web page's — `→` shows
  the current row whole: its summary wrapped to the end, the rationale and
  the code under it. `←` hides it again, and on a hidden row climbs to its
  group's header, the way a tree's left does. The TUI used to show only the
  code of the current row; its long rows stay cut until `→` opens them.

## gg web: the overview split's stack, small fixes

### Fixed
- S back from the stack on a file that cannot be read keeps the stack (the
  cursor where it was) and says `could not open <path>: <why> — the stack
  stays`, instead of a right column stuck on "(opening …)".
- ctrl+] in the stack names the overview it sends to the background
  (`overview f2 "Tour" is in the background`); a stored overview just closes.
- S pressed while a link's file is still loading stacks on that link, not on
  the file the previous link showed.
- A stack the split leaves (S back, another overview) cancels its file reads
  and lets go of its watcher.
- An empty stack's title reads `Files: <title> · no files`, not `file 1/0`.

## gg web: the overview split stacks its files (S)

### Added
- **S** (from either column of gg web's overview split, or the footer's
  *S stack files*) turns the file column into one scroll of every file —
  the review's files in its order when that review is open, else the files
  the overview's links name, in the order first linked — each under a header
  with its status letter and its path (a file the review deleted says
  `(deleted at the reviewed commit)`). Files are read as they come near the
  view, at most four at a time, and carry the links' bands and the review's
  remarks (an agent's overview: its notes) as read-only boxes. ↑↓ / j k move
  across files, N / P step the headers, n / p the bands (the overview's
  selection stays), `-` folds the file at the cursor and `_` all of them; a
  step on the overview scrolls the stack to the link's line and marks its
  band. **S** again opens the file at the cursor — as the review's diff when
  D was on. D, /, L and the . menu say `this acts on a single file — S opens
  it`; d / r on a box say the notes are read-only in the stack. The choice is
  remembered for the next split (`stacked_review_files` in the web layout).
- A test that parses every gg web module as the browser does (a broken
  module once passed `node --check` unnoticed).

## gg web: the send panel shows a remark's whole summary

### Fixed
- In the Send to GitHub panel an opened row — its ▸, now at the front of
  every row, or `c` for all — wraps, so the whole summary reads above the
  rationale and code instead of ending in "…". A closed row stays one line
  and shows its full summary on hover. The ▸ no longer drops onto a line of
  its own under a long row.

## TUI: the overview split shows the file or its review diff

### Added
- In an overview's split, **D** (from either side, or a click on the
  **file | diff** switch at the right end of the file's title) flips the file
  a link opened to the change the review made to it — the review's stored
  range, a commit's own change, or HEAD → the working tree for a working
  review or an agent's overview — as one column: every line of the file,
  each with its number, deleted lines on the red tint with −, added on the
  green with +, the changed words marked, the link's lines banded in the
  gutter and the review's remarks under their lines (one on a deleted line
  too). The cursor, search, v, line marking, n / p and } / { work on the
  rows; a link or a mark on deleted lines only says it has no link in the
  reviewed version. The choice holds while you step the overview's links
  (and through a resize to the narrow viewer, where D flips the same way)
  until D again or the split closes; **f** shows the changed lines only, a
  ⋯ fold opening with enter. A file the review left alone, a binary or too
  large one, or a gone review says so instead.
- Two links in a row that open identical files say `same content as <path>`.
- `domain.WorkingFileDiff` (HEAD → disk for one file) behind an agent
  overview's diff.

## Overview anchors: the missing mark follows the file

### Fixed
- In an overview split, an anchor whose file is gone is marked ✗ whichever
  way it is found: a working file deleted after the agent added the
  overview (it loads as "file deleted on disk"), or a file the stacked pane
  fails to read. The mark reaches the store, so gg web shows it too and a
  later sync keeps it.
- A file that appears after its anchor was marked clears the ✗ the next
  time a steer or the stack reads it.
- A working file that is there but cannot be read (permissions) is not
  marked ✗, and "no file x" is no longer re-said on the status line each
  time a deleted file's notes reload it.

## gg web: the overview split shows the file or its review diff

### Added
- In an overview's split, **D** (or the **file | diff** switch in the right
  column's title) flips the file a link opened to the change the review made
  to it — the review's stored range (a PR: merge base → head), a commit's own
  change, or HEAD → the working tree for a working review or an agent's
  overview — drawn as one column with the whole file, deleted lines red with
  −, added green with +, the link's lines banded and the review's remarks
  under their lines (one on a deleted line too). The choice holds while you
  step the overview's links until D again or esc; **f** shows the changed
  lines only. The narrow one-document viewer flips the same way.
- Two links in a row that open identical files say `same content as <path>`.

## Character selection: the last minors

### Changed
- While ↓/↑ page an overview split past its last (first) anchor, the
  status line keeps naming the selected anchor ("anchor k/n · label").
- `v` on a folded file in the stacked pane says "▸ unfold the file (-) to
  select in it" instead of "▸ nothing to select".
- A key the copy mode swallows because its text reloaded says so: "▸ the
  text reloaded: copy mode ended".

### Fixed
- The copy mode's pan back to a row's indent measures the indent and the
  cursor in screen cells: a tab indent no longer stays half hidden, and a
  wide first character is never cut by the pane's edge.
- Text reloaded under the copy mode (a load, a resize that re-wraps an
  overview) no longer ends the mode silently on the next frame: the next
  key ends it and is swallowed, so a ↓ meant for the cursor never steps the
  overview's anchor.
- Paging from an overview anchor whose file is not there (or whose note is
  gone) no longer names it as "anchor n/n" on the status line.

## gg web: every overview opens beside its code

### Added
- In gg web an overview — a review's stored one (the *≡ Overview* row) or an
  agent's (`gg session overview`, the open-files switcher, `gg session files
  focus`) — opens as two columns inside the viewer when the box is 900px
  wide or more: the overview on the left, the file its selected link points
  to on the right. ↑/↓ walk the links and the file follows, enter or tab
  moves into the file, tab / backspace come back, `N`/`P` step the overview
  from the file, a click on a link shows its file. The link whose band holds
  the file's cursor is marked in the bands' colour. Esc closes both (an
  agent's overview stays in the switcher). A narrower window shows one
  document as before; backspace from a file opened there comes back into the
  split when the window has grown.
- A file opened from a review's overview shows the review's remarks as
  read-only boxes under their lines (a remark on a line the change deleted
  is left out); `/api/file-content` takes `review=<id>` for them.

### Changed
- `n`/`p` in a file an overview opened step its bands without moving the
  overview's selection, so backspace returns to the link you opened.

## Character selection follow-ups: the deferred minors

### Changed
- ↓ on an overview split's last anchor pages through the text below it and
  wraps to the first anchor only once the end is on screen; ↑ on the first
  anchor pages up through text above it the same way.

### Fixed
- The copy mode keeps its cursor on screen on a row whose indent alone is
  as wide as the pane (deep nesting in a narrow split pane).
- A key pressed after the text under the copy mode reloaded no longer runs
  as a plain key (in the split it stepped the overview's anchor).
- The stacked file pane says "the selection stays in this file" when the
  copy cursor stops at the file's edge, as the stacked diff does.
- A popup handing off to an operation no longer leaves a split's pane in
  the copy mode.

## Character selection in the overview split

### Added
- `v` selects characters to copy on either side of an overview's split —
  the overview, the file and the stacked files — with the same modal copy
  mode as the viewer. While it is on, `tab`, backspace, `alt+←/→` and `N`/`P`
  wait and `esc` backs out of the mode before it closes the split; a click
  on the other side moves there and leaves the mode. Stacked, the selection
  stays inside the file it started in and survives other files loading.

### Fixed
- `v` on a view already scrolled right (diff, blame, the file preview)
  brings the cursor into view at once instead of on the first key.
- The preview's copy mode no longer stops the cursor short of the column's
  edge on an indented overview row (a code block inside a list item).
- In the copy mode a file opened from an overview anchor no longer leads its
  hint with `[bksp] back` / `[n/p] anchors` (both wait), and a click on an
  overview's anchor waits instead of selecting or opening it.

## Every overview opens beside its code

### Added
- An agent's overview (`gg session overview`) opens as the split too, in a
  window 60 columns or wider: the overview on the left, the working-tree
  file its selected anchor points at on the right, with the agent's notes.
  A note anchor shows the note's line; a gone note is struck through. `S`
  stacks the files the anchors name. The ctrl+\ switcher, `gg session files
  focus` and backspace from a file an anchor opened bring an overview back
  the same way; narrower, the full-screen viewer opens as before.
- The review's remarks show beside the code: read-only boxes under the lines
  they talk about, in the single file pane and in the stacked one (each
  box names its file's line). A remark on a line the change deleted stays
  in the diff. `d` and `r` on one say it is read-only.

### Changed
- In the split, moving on the file — the arrow keys, clicks, search, paging
  and also `n` / `p` — no longer moves the overview's selection: the anchor
  whose block the cursor is in is marked on the overview in that block's
  colour instead. ↑/↓ on the overview and `N` / `P` on the file pane still
  move it. A reopened review overview stacks its anchored files when the
  review view is closed (it used to refuse).

## Review split: clicks land on the line drawn

### Fixed
- A click on a file in the review overview split puts the cursor on the
  line drawn under the pointer when lines wrap (ctrl+w) or a note box hangs
  under a line — it used to count rows as lines and land further down. A
  click on a note box lands on the line the note belongs to.
- n / p in the split's file pane keep the overview's selection in view by
  the overview pane's own height.
- The file pane's footer names N / P shorter (`[N/P] overview`), and the
  help's review-view row says ≡ Overview opens beside the files.

## Character selection follow-ups: blame, the View-file preview, and fixes (TUI)

### Added
- **Blame** and the **View-file preview** (the files view's right column
  and the full-screen viewer) host the `v` copy mode too — the same keys as
  the diff's. Blame copies the code (tabs kept), never the commit gutter;
  the preview skips placeholders, image rows and note boxes, and an
  overview's wrapped paragraph copies joined with one space.
- The mouse wheel scrolls the review's **Summary** popup (it did nothing);
  in the copy mode it moves the pager only, the cursor stays.

### Fixed
- The cursor was invisible on an **empty row** — it now sits on one blank
  cell (the diff, the Summary popup, the stacked summary, blame, preview).
- A cut view hid the cursor past the cut: the diff's truncate mode and the
  blame / preview cutoff mode run as scroll while the mode is on (the pane
  pans with the cursor); the Summary popup wraps. Leaving puts the reader's
  view back.
- A **CRLF** line's `\r` is no longer copied — by Copy line, the line
  selection or the character selection (diff and blame).
- An **empty selection** says "▸ the selection is empty — nothing to copy"
  and keeps the mode, instead of leaving in silence.
- `v` on a stack header moves the line cursor with the character cursor at
  once, not on the next key.

## Review split: N/P step the overview from the file pane

### Added
- In the review overview split, N / P on the (single) file pane step to the
  overview's next / previous anchor — the order ↑/↓ walk on the overview —
  opening its file on the right while the focus stays there. n / p still
  walk this file's anchors; stacked, N / P stay the file headers. The help
  screen gained the split's keys.

### Fixed
- A path too wide for its frame title now keeps the directory holding the
  file, cut in its middle, instead of dropping it: sibling files (copies of
  one `bench.js` in `load-a-…/` and `load-b-…/`) no longer show the same
  title, so stepping anchors between them visibly moves. The web page
  shortens paths the same way.
- The gg-overview and gg-review skills tell the agent to anchor the lines
  that show the point — the file that differs, not an identical copy beside
  it.

## Tidy `gg init` output

### Changed
- `gg init` (and `--update`, `--list`) lists each agent's status first and
  then where its skills live — the skills folder (`~/.claude/skills/`) or the
  one managed file (`~/.codex/AGENTS.md`), with the home folded to `~` — and
  names the installed skills once on a `Skills:` line. Each result is one
  short line per agent (`✓ refreshed Claude Code (global)`; `updated` when
  the copy was outdated) instead of every skill's full path.

## The review overview beside its files

### Added
- Enter on a review's "≡ Overview" row opens a SPLIT: the overview on the
  left, the file it points at (at the reviewed commit) on the right. ↑/↓ on
  the overview step anchor to anchor and the file pane follows; enter
  focuses the file; tab / shift+tab / alt+←/→ switch sides, backspace
  focuses the overview, esc closes the split back to the review tree with
  the cursor on the Overview row. The file pane keeps every viewer key
  (cursor, selection, search, anchor bands with n/p, `.` menu); the mouse
  focuses the side it clicks, selects (and steers to) an anchor, and a
  double click on one focuses the file.
- `S` in the split stacks every reviewed file into one lazily loaded scroll:
  a header per file with its note count, `-` / `_` fold one / all, N/P step
  files, n/p walk the overview's anchors across files (opening a folded or
  unread file on the way). The choice is remembered on its own, apart from
  the diff view's stacked mode.

### Internal
- `internal/tui/split_view.go`: a generic two-pane full-screen layer
  (`splitView` + the `pane` interface), reusable for other left/right
  pairings; `docPane` wraps an open file in the preview box, `overviewPane`
  steers, `stackPane` is the stacked stream (`split_stack.go`). The six
  "which document is the keyboard on" seams answer through `splitFocus`.
  The diff view is untouched. Headless e2e runs isolate the new preference.

## Character selection: the v copy mode (TUI)

A modal copy mode in the spirit of vim's visual mode and tmux's copy mode,
spec `docs/superpowers/specs/2026-10-10-char-select-design.md`: `v` enters
it and shows a character cursor, `←→↑↓` / `hjkl` / `w b` / `home end` /
`pgup pgdn` move, `space` fixes the start (again: restart), `enter` or `y`
copies the covered text and leaves, `esc` drops the start, then leaves.
While it is on every other key waits.

- **Where.** The review's Summary popup, the stacked review view (its
  summary element, or one file on the cursor's side — the element bounds
  the selection) and the single diff view (the cursor's side; `v` clears a
  live line selection, one kind at a time). Blame and the View-file preview
  joined in the follow-ups (above).
- **What is copied.** The rendered text, never the markdown: a wrapped
  prose row joins with one space, any other row with a newline; a diff
  copies the side's source lines (tabs kept), absent cells and folded
  lines skipped. The status line counts the characters.
- **How it is drawn.** The covered runes wear the `selection_bg` stripe,
  the cursor cell the current-hit style over it; the footer shows the
  mode's keys. One pure model (`charsel.go`) with thin host adapters; the
  painting rides the per-rune emphasis mask (`emphSel`, `emphSelCur`).
- The mode leaves when its rows change meaning: a popup resize or `ctrl+t`,
  a diff reload; stacked, it survives another file arriving and leaves
  only when its own element's lines change.
## One focused border at a time beside a docked console

### Fixed
- A commit's or review's files tree with a docked agent console beside it
  drew **both** borders focused, though the keys went to the tree. The
  lit border now follows the keys: the tree's while it has them, the
  console's once it is focused (enter, a click) — and a click on a left
  panel no longer leaves the console lit beside it.

## A PR's review sends its remarks; a scroll closes the web menu

### Fixed
- A review opened from a pull request's **Reviews** block (TUI and gg web,
  single file or stacked) offered no *Send as GitHub comment* on its
  remarks — the review view had dropped the PR it came from. A remark's
  `.` menu (TUI) and right-click menu (web) now send it to that PR, the
  same one-note send as from the PR's own diff. A review opened any other
  way (View all notes, a link) still has no PR to send to.
- gg web: the right-click menu stayed on screen when the page under it
  scrolled (the mouse wheel over a diff), floating over unrelated lines. A
  scroll outside the menu, or a window resize, now closes it.

## alt+w under a console: hide first, then move

### Changed
- `alt+a` / `alt+t` (and the scoped `alt+A` / `alt+T`): the Branches tab
  now **shows a dimmed cursor on the session's row** while the console has
  the keyboard — the walk always put the cursor there, but an unfocused
  panel drew none, so you could not see which agent or terminal you were
  on. Only the active left tab under a bound console draws it; every other
  unfocused panel stays cursorless.
- `alt+w` pressed while an agent or terminal console is shown now only
  **hides the console** and shows the worktree it was looking at — its
  panels, the Branches cursor on its branch, the status line saying
  `console hidden — alt+w again for the next worktree` — so you see where
  you are before moving on; the **next press** moves to the next
  worktree. The session keeps running. (Reverses "one press hides and
  moves on"; with no console shown, one press moves as before.)

## PR review, plan 3: the web

The gg web page gets what plans 1 and 2 gave the domain and the TUI (spec
`docs/superpowers/specs/2026-10-09-pr-review-send-panel-design.md`, plan
`docs/superpowers/plans/2026-10-10-pr-review-send-panel-web.md`).

- **≡ Summary / ≡ Overview.** The review wire (`/api/review/{id}`, the
  AI-review done event) hands the review's text as `summaryMd`; the review
  view's first row and pane are "≡ Summary". A review whose document
  stores an overview sends it as `overviewMd` + `overviewAnchors` (an
  anchor the review cannot resolve is `plain`) + `overviewTip`, and gets an
  "≡ Overview" row that opens it in the viewer's **stored mode**: page-local
  (never an open file), its anchors open the file at the reviewed tip (a
  working review: the working tree) with bands, backspace / the browser's
  Back returns to the kept copy; plain anchors are text — tab skips them,
  enter says "anchor … does not resolve at the reviewed commit".
- **A pull request's stored reviews** head its file list under Reviews:
  `/api/pr/notes` answers them beside the counts (W1), so the block follows
  every open, send and note change; a review opened from it returns to the
  PR (back kind `pr`).
- **Send to GitHub… panel** on the pull request's right-click menu, over
  `GET /api/pr/send/candidates?n=` (W2): every unsent note, remark and
  draft reply by group, nothing ticked on open; space / a / b / c / enter /
  ctrl+s as in the TUI, Send posts ONE GitHub review with a verdict behind
  the ordinary confirm. The ticks and the body are kept per PR while the
  page lives (esc, enter on a row, a cancel, a refusal keep them); only a
  send that changed GitHub closes the panel (W7); the head moving closes it
  too. Pure builders (`panelRows`, `bodyOptions`, `panelRequest`,
  `tickAllInGroup`) in `prsendrows.js`, node-pinned (W4).
- **`/api/pr/send`** kind `notes` takes `verdict` and `body_from`; kind
  `group` and `GET /api/pr/send/groups` are gone with "Send review…" and
  the note menu's "Send my draft review… / Send this AI review…" rows (R9,
  W6); "Verdict…" stays.
- **Copy note link.** `GET /api/notes/link?id=` (a reply: its thread's link
  with its own id; 404 gone, 400 a GitHub comment or shelf note); the note
  menu's "Copy note link" row (a remark keeps "copy remark link"); View all
  notes copies on `ctrl+l` (a review row: its review link; never a shelf
  note), with the hint (W8).
- Amendments while planning: W1 PR reviews ride `/api/pr/notes`; W2 the
  candidates route takes `?n=`; W3 candidate text is plain; W4 the pure
  builders live in `prsendrows.js`; W5 the stored overview is a page-local
  viewer mode; W6 the panel's entry is the PR menu row; W7 the panel
  closes on a changing send only; W8 Copy note link copies the clicked
  note's link; W9 the TUI's open-files naming of a stored overview stays
  deferred. Browser-checked over CDP (headless Chromium) on scratch repos.
- using-gg: `--body-from` settles like `--review` (a review whose every
  remark and summary are on GitHub is removed; one with a stored overview
  is kept) — v162.
- Review pass (Opus): the stored overview's `y` copies its markdown
  (`overviewText` on the wire — it copied an empty string); the bands of a
  file opened from a stored overview survive an agent's docs changing (the
  page-local way back is never in the stamps); help rows for ≡ Overview and
  Copy note link; a working review's empty `overviewTip` pinned; the dead
  kind-`group` branch left `prkept.js`.

## PR review, follow-ups: the deferred minors of plans 1 and 2

The review findings plans 1 (core) and 2 (TUI) carried as minors, fixed
one by one.

- **A reply to a review remark** links as its remark (the review link at
  the remark's lines, not a pathless link at the review note), and `gg
  note show` on it — or on the remark id itself — answers the remark as
  the thread's root with that remark's replies and resolution. The
  remark is found by its fingerprint, so a re-save that moved it is
  followed; one that dropped it leaves the reply no link and an outdated
  thread. A working review's remark root sits at the worktree's file.
- **Send candidates.** Each review is read once (the group and its remark
  rows share the read); a prose review
  is titled by its text's first line; two reviews saved in the same
  instant keep one order (by id); a draft reply row carries the planner's
  skip reason (its thread not in the PR), as note rows do.
- **Note links.** A range note whose block now runs past the file's end
  links without a fingerprint (a range carries a block fingerprint or
  none — a line's read as a stale block).
- **Send panel.** Only the panel's own `ctrl+s` closes it on a change — a
  one-note send from the diff's menu while the panel waits below leaves
  its ticks (and its candidates as listed — a note sent that way is
  skipped as already on GitHub when ticked); a second `ctrl+s` while the
  plan is being prepared waits, and "preparing…" and the plan's words
  (errors, a dialog in the way) go to the panel's notice while the panel
  is on top and belong to its PR; `enter`
  on a row whose file the list's filter hides clears the filter, opens
  the diff and parks the list's cursor on the file.
- **Overview bands.** A stored overview's plain anchor gets no band and is
  never current, so `n` / `p` cannot land on it.
- **View all notes.** `ctrl+l` is offered on no shelf note (a shelved file's
  note showed the hint and the copy failed).
- **`}` / `{` in a review view** (found while testing: a review opened from
  a commit-pair link). The walk from one file's last remark to the next
  file asked the note store's counts, which hold no review remark, so it
  said "no next file with notes". It now asks the review view's own
  counts, single and stacked alike.
- Tests pin the old-side candidate row, rows being sent, staged and range
  note links, a gone review in a send, the summary stamp after a mixed
  CLI send, the older review row's esc return and the panel's enter with
  the PR's file list closed.

Not changed, by ruling: `gg pr notes --json` reads the PR twice (both
cached); `linkNote` stays in `cli/review_show.go`; a dropped send step
under another dialog still says "send cancelled … send again"; `L`
copies the note link on every line of a ranged note (the remark
behaviour). Deferred to plan 3's skill bump: the `--body-from` settle
note in using-gg, and the open-files protocol naming a stored overview's
review id.

## Fast worktree switch (TUI)

### Added
- `alt+w`, `alt+a` and `alt+t` work over a popup you are filling in — a
  commit message, a branch name, a note, a versions or git-config
  browser: the popup waits in its worktree with what you typed and
  submits there when you return. A swap asked by an agent (a console
  opened for a task, a `gg session` switch ask, a console's return) still
  waits for the popup to clear; the command palette, the sessions list, a
  send or a detect in flight and the notices dialog keep refusing.

### Changed
- **Session window keys.** `alt+A` / `alt+T` walk the viewed worktree's
  own agents / terminals (nothing with none there); `alt+a` / `alt+t`
  walk every one of the repository in the Branches tab's order. `alt+f` on
  a focused console toggles docked ↔ maximised and binds it; `alt+b`
  toggles whether keys go to the session. Every walk puts the Branches
  cursor on the shown session's row (the tab comes forward; the console
  keeps the keyboard), as `alt+w` puts it on the worktree's branch.
- The emergency unlock moved from `alt+A` to **`alt+U`** (alt+shift+u):
  `alt+A` now walks the viewed worktree's agents (above).
- `alt+a` / `alt+t` into an agent of another worktree size the console by
  THAT worktree: a full-screen diff left behind in the one you came from
  no longer maximises it (the diff waits where it was opened).
- `alt+w` moves to the next worktree on every press, whatever is on
  screen — a diff, a history, the F window, a popup you are filling in, a
  console (hidden on the way) — and puts the keyboard on the Branches tab.
  The old first press, which only focused the Branches panel, is gone;
  only an operation, a decision, a process, a popup with work in flight
  and the few popups whose result moves the panels by themselves (the
  repo and worktree switchers, settings, text templates, the sessions
  list, the palette, the notices dialog) still keep the key.
- The worktrees you look at share the repository's caches (commit diffs,
  blames, commit file lists, compare file sets, preview summaries): one
  budget per repository instead of one per worktree, and a commit's diff
  viewed from one worktree is a hit from another. Nothing worktree-bound
  enters them — a diff or blame of uncommitted changes is never cached.

### Fixed
- **Post-merge hunt (three read-only reviews).** A worktree switch wrote the
  arriving worktree's status while the leaving worktree's windows were
  still live: a clean arriving tree popped the leaving working-tree diff
  stack for good. A stash operation ending with a stash list open and a
  console closed meanwhile dereferenced nil (the list reload is now built
  before the queued return, stamped for its worktree). Nine window-addressed
  results carried no slot stamp — a commit's stacked diff stayed loading
  with its inflight count stuck, a full-tree files read left the files
  view unable to move, one worktree's review notes painted the other's
  diff of the same path, a steered open or note replied on the wrong
  worktree, a version hint could collide — they queue for their worktree
  now, and a guard test names them. A full load took the `gg session
  highlight` bands on working files off the screen (the slot save moved
  them; only a swap does now). `alt+f`/`alt+b` acted under a popup or the
  `.` menu; `alt+b` did not dock a ctrl+t-maximised console as the step-out
  key does; `alt+w` during an operation hid the console and moved the
  focus without switching; the maximised console's footer offered
  `[alt+f] max` instead of dock. A worktree removed with a `gg session
  navigate` parked in its slot left the sender waiting out its timeout;
  the slot answers before it goes (a repository switch too). A rebase,
  squash or drop range read started in one worktree ran through the
  other's service after a switch. A console whose show was queued during
  an operation and then stepped aside for a stash list left the panels
  jumping to its worktree afterwards. The stash, add-worktree and tag
  popups park with their worktree; a text field no longer inserts the
  letter of an alt key (alt+w typed a `w`). A worktree's F file list that
  lands after its F window slept is dropped at the gate instead of queued.
  The four bundles' `alt+U` help row said "a capital A"; the bound
  console's footer now offers `[alt+f] max  [alt+b] unbind`; the scoped
  walks' "only session" line names the worktree; docs and comments that
  still described the first-hit `alt+w`, the cycle's return stop or
  `alt+A` as the unlock were corrected.
- **Hunt follow-ups.** Every worktree you looked at probed GitHub again
  and re-read the tags — the forge verdict, the PR caches and the tag
  cache are the repository's now, shared by every worktree's slot (one
  `gh` probe per session, as documented; each worktree still calls `gh`
  from its own directory, so a removed worktree cannot take the forge
  down with it), and a slot's `gh` calls reach the operation log. A
  worktree recycled (or checked out onto another branch
  from a terminal) while another was on screen came back with the windows
  parked over its old tree — a commit box or a hunk picker would have
  submitted into the new branch; they are dropped when the worktree list
  shows the branch changed (a commit made there keeps them, and so does
  a rebase or a bisect listing it detached meanwhile). A commit's
  full file tree (`a`) stayed in memory while its worktree slept; it is
  given up and re-read on return like the F list, the cursor back on its
  file. The open PR view's "refreshing…"/"updated" state and its one read
  slot were process-wide: a refresh in flight in one worktree blocked the
  PR view in another and cleared its mark; the state parks with the view,
  and a PR row still follows the forge at once. Housekeeping: the viewed
  slot no longer keeps a copy of its windows, the replay queue's trim
  releases what it drops, a removed worktree's open files are released,
  and a listed worktree's slot is made without a `git rev-parse` on the
  UI thread.
- A console closed while an operation ran returned the panels home at the
  operation's end BEFORE its chained step dispatched — a dirty switch's
  branch switch (shelve, then switch) could then run in your own worktree
  instead of the one the console looked at. The return now waits for the
  chain's end; a merge/rebase continuation keeps the panels where it runs.
- A worktree shown through a console ran its operations with the default
  branch-version policy: with `[versions] disabled = true` (or a custom
  retention) a commit or merge made there still wrote version refs. The
  shown worktree now follows the config, and a Settings change or config
  reload reaches every remembered worktree.
- **Second hunt.** Seventeen more fixes from three read-only reviews
  (the operation boundary, the three keys as a state machine, the replay
  queue and the shared state). The ones you could meet: `P` with a tagged
  tip waited up to 5 s for the remote-tag check with nothing marked busy,
  and a swap meanwhile pushed the OTHER worktree's branch (no prompt when
  the tags were already remote) — the check and the bookmark switcher's
  cherry-pick probe now name their worktree and are dropped on a
  mismatch; the editor's exit re-read cleared the busy flag of an
  operation started before it landed (the swap refusal lifted mid-op, and
  a second op key could cancel or orphan the first); a half-typed commit
  box parked under a console (`alt+a` onto that worktree's agent) refused
  every switch with "a window is open" and nothing on screen; closing a
  console opened from the Worktrees (Remotes, Previews, PRs) tab put the
  keyboard on that hidden tab after the walk showed Branches; the Reflog
  tab kept the previous worktree's HEAD reflog after `alt+w` (it is per
  worktree, now kept by the slot and re-read on the swap); a branches
  read in flight through the leaving worktree put the `*` back on its
  branch; a shelf write that landed after a swap consumed the marks of
  the worktree on screen; a PR fetch's diff opened in the worktree a
  queued return swapped to; a remote-tags read was dropped by every
  in-repo swap; a commit-message task for a sleeping worktree was not
  kept as its pending message (and `c` there opened an empty box); a
  checkout followed by a queued return had its own worktree read as
  recycled (windows dropped); the file-path popup parked while loading
  and read "(loading…)" for good; a parked hunk picker never got its
  syntax colours; a stash list or preview displaced under a console lost
  its read; a shared shelf list or PR row addressed to a removed
  worktree was dropped whole; the ghost cursor was drawn beside a
  clicked panel's real one; the footer advertised `alt+w` beside a bare
  entry and the hide-first hint promised a next worktree with one.
- **Each worktree keeps its own windows.** A window of the worktree you
  were leaving — a diff, a blame, a file viewer, a history, a compare, the
  F window, the stash list — used to stay on top after `alt+w` / `alt+a`
  swapped the panels, and the keys of a working-tree one (`H`, `e`, `c`)
  then acted on the NEW worktree's file of the same name. Now a swap parks
  every window, the pending steps of a `gg session` navigate and the
  `highlight` bands on working files in the worktree they belong to, and
  brings them back exactly as they were when that worktree returns;
  nothing crosses, a commit's diff included (it waits in its worktree
  instead of following you). A result that arrives for a worktree not on
  screen — a diff, a file list, a popup's read — waits for that worktree
  and is applied when it returns, never shown over another. The F window
  gives up its file list while its worktree sleeps and re-reads it when
  you return (the filter and the cursor's file stay).
  What a console covers (the diff under it, the stash list, a preview)
  belongs to the worktree it was shown over too: leaving the console on
  another worktree brings back only that worktree's own windows, and the
  covered ones are back when theirs returns. A console opened into a
  worktree whose windows wait there covers them the same way — a focused
  console never leaves a window on top that would feed your keys to an
  agent you cannot see. A `gg session` navigate parked in a worktree you
  left expires there like a live one.
- The panels could swap under a popup, a decision or a conflict process
  (a session removed by an overseer, a worktree gone, a console opened for
  a task): a commit question filled for one worktree then ran in another.
  A swap now waits for the surface to clear, and so does a console's
  return home — which also no longer waits for a full operation when only
  a staging round was in flight.
- A status read, hunk picker, conflict file or amend message loaded for
  one worktree could land after a swap and open over another; each now
  names the worktree it was read for and is dropped when that is not the
  one on screen.
- A worktree that vanished while shown left its file watcher open and let
  its in-flight reads land on your own worktree's panels.
- `gg session` file commands (navigate, note, overview) from an agent
  compared the agent's worktree with gg's OWN while resolving files in the
  worktree on SCREEN: a note from your own worktree's agent while you
  looked at another was anchored there. They now compare with — and name
  in their refusal — the worktree on screen.
- A worktree shown for the first time rendered as CLEAN until its first
  status read landed (seconds on a large repository); the status row now
  says `⏳ loading…` until then. The ✎ note badges are re-read on every
  swap (they are the checkout's).
- The session snapshot (`gg session status`) mixed identities: your own
  worktree's path with the shown worktree's branch, head and cursors. It
  now names the shown worktree separately (`viewed`) and keeps `branch` /
  `head` your own worktree's.
- A `gg session` switch ask accepted from the notice and a `gg://` link's
  checkout still reloaded for a worktree of the same repository; both take
  the slot swap now (the CHANGELOG claimed it before the code did).
- A TUI looking at another worktree now publishes that worktree in the
  session registry too, so another gg process's guard (a recycle, a claim)
  refuses to take the tree whose panels are on your screen.
- Switching into a worktree registered it in the repo switcher's MRU only
  on the next start; an in-repo switch records it at once.
- Moving a worktree that was only shown (not your own) renamed the
  directory under its panels; the panels go home first.
- The `alt+U` state dump names home, the viewed worktree and a queued
  return.
- On Windows and macOS a session, a `gg://` link or your shell's cwd can
  spell a worktree in another case than `git worktree list` does; the
  remembered worktrees compared paths byte for byte, so such a console
  never swapped the panels, a second slot could be made for one directory
  and the self-guard could offer to delete your own worktree. Every
  worktree identity now uses one checkout key (`model.CheckoutKey`: the
  rule the link resolver already used), and disk, git and the screen get
  the listed spelling.
- The checkout key above made a `gg://` link's file resolve inside a
  SIBLING checkout whose directory name extends the checkout's
  (`…/feat-2/x.go` read as `2/x.go` of `…/feat`); the containment test is
  separator-exact again.
- `alt+a` on a console whose worktree could not be shown yet (an operation
  running, a popup open) showed the console over the OLD worktree's panels
  and never caught up; the swap is now queued and happens once the
  operation or the surface clears — unless the console closed first.
- The Commits list walked history from your OWN worktree's HEAD whatever
  the panels showed: a worktree on a detached HEAD had its own commits
  missing, and after switching into a worktree and deleting the old one the
  walk ran from a directory that was gone. The feed now walks from the
  worktree on screen and reconciles on every swap.
- Swapping from a worktree with a current review to one without could leave
  a `✎ Review` row over the second worktree's files.
- A swap closed EVERY files window; a commit's, a stash's and a
  commit-to-commit compare's files are the repository's and now stay (the
  `F` window of files on disk and a compare against the working tree or
  the index close).
- A `gg session` switch ask for your OWN worktree, accepted while another
  was shown and an operation ran, armed the navigate against the worktree
  still on screen; a refused swap arms nothing.
- The continue/abort prompt of a paused merge/rebase fired again every time
  the panels returned to that worktree; the one-shot is remembered per
  worktree now.
- A worktree whose first status read failed (a broken `.git` file, a
  permission) showed `⏳ loading…` for good; the error is said and the
  panels settle.
- `alt+w` stopped dead in front of a worktree that cannot be reached from
  here (another environment's notation, a directory gone); it now skips it,
  names it, and moves on — or says no other worktree is reachable.
- A bare main repository was a stop of the `alt+w` ring, an `enter` target
  on its Worktrees row and a switch target; it has no working tree and is
  none of those now.
- A console's return to a worktree removed meanwhile reported an empty name
  (`"" is not a worktree…`) and left the panels where they were; it goes
  home and says which worktree is gone.
- The `WIP` rows of the Commits list stayed the leaving worktree's when no
  head mark moved on the swap (both worktrees detached, their tips off the
  loaded page).
- A shown worktree removed while an operation ran lost its queued return
  home (the queue was written to a discarded copy); the panels now go home
  when the operation ends.
- An agent working in a worktree gg did not start it in could not reach
  the TUI SHOWING that worktree: `gg session` commands found no inbox
  there. They now route to the TUI whose panels show the worktree (a TUI
  running there still wins, and so does a standalone `gg web` page there
  unless `--to tui`), and `gg session status` prints `showing:` (JSON
  `showing`) when the TUI shows a worktree that is not its own. The
  `using-gg` skill says both (v161 — `gg init --update`).
- The worktree guard called a worktree a TUI merely shows "a gg TUI is
  open here"; it now says the TUI shows it and runs in another.
- `alt+w` during a repository switch refused silently; it says the
  repository is still loading.
- An agent tour parked for a worktree's status, `gg session highlight`
  bands on working files and a navigate waiting for one status re-read all
  outlived a swap and landed on the NEXT worktree's file of the same name;
  the swap drops the tour and the working-file bands (a commit's stay) and
  the parked navigate is answered as failed.

### Added
- A switch between worktrees of ONE repository is now a swap of remembered
  per-worktree state (Status, cursors, marks, open files, working reviews),
  not a reload: the screen never blanks, the Commits cursor survives (an
  open window waits in its worktree), and gg's identity follows — the exit directory, the steering
  inbox, the session registry's worktree, the session snapshot and the
  hosted web page. The Worktrees-row `enter`, the move/repair chains, `gg
  session` switch asks, `gg://` link checkouts and the web page's own switch
  all take it. Another repository keeps the full reload.
- `alt+a` / `alt+t` (and `ctrl+\` enter on a session of this repository)
  show the session's console AND the panels of the worktree it runs in — tab
  out of the console and you are there; what you start (diffs, staging, a
  commit, a stash) runs in that worktree. Closing the console (esc, `x`)
  brings your own worktree back with its cursors.
  The Worktrees panel's `*` follows the shown worktree; the status row names
  the console's worktree only when the panels show another one (you pressed
  enter on a row under a docked console). A worktree removed while shown
  falls back to your own. Two things to know about a look: `W` (create a
  worktree and switch) runs in the worktree ON SCREEN and then makes the
  new one your own; and the hosted web page keeps following your own
  worktree — it never learns of a look.
- `alt+w` is worktree mode. Each press shows the next worktree
  in the Branches tab's order (its branch rows with a checkout, top to
  bottom under its sort — by date newest first unless changed; not the
  raw list), around again past the last — its files, branch, conflicts, remembered per worktree —
  and moves the Branches cursor to that worktree's branch; the status row
  says `wt-x — 2 of 3 worktrees`. The same fast switch, no session needed.
  A fast switch never blocks: its status read is silent (no "⏳ reloading…",
  the next press is never refused), and the Branches panel's `*` and the
  Commits identity's `*name` follow the shown worktree's branch at once.
- **alt+a / alt+t walk the sessions in Worktrees order and bind them.** The
  ring is the Branches tab's order of the worktrees (oldest session first
  within a worktree),
  not last use, so the next one is the one your eye expects; the session
  shown is bound at once — you type. With gg's keyboard the viewed
  worktree's own session comes first (hidden → shown, shown unbound →
  bound), else the nearest below in the list; from a bound session the
  next one, around again past the last. The stop at the starting screen is
  gone: you leave a console with alt+w, esc or the step-out key. One
  session of its kind, bound: nothing but a status line (`the only running
  agent session in this repository — already focused`). The status line
  says `Claude in wt-x — agent 2 of 5`; the footer hints read
  `[alt+a] agent` / `[alt+t] terminal`. (Reverses the 2026-10-06 ring with
  a return point.)

## PR review, plan 2: ≡ Summary / ≡ Overview rows, PR Reviews rows, the Send to GitHub panel, Copy note link (TUI)

The terminal side of the PR-review feature (spec
`docs/superpowers/specs/2026-10-09-pr-review-send-panel-design.md`, plan
`docs/superpowers/plans/2026-10-09-pr-review-send-panel-tui.md`).

- **≡ Summary.** The review view's first row is the review's summary — the
  text GitHub gets — under that name (the popup, the stacked review's first
  element and the help line say so; R12).
- **≡ Overview.** A review whose document stores an overview gets a second
  row that opens it in the overview viewer: the temporary overview's layout,
  anchors, `tab` / `shift+tab` / `enter` / `backspace`, bands and `n` / `p`,
  with every anchor opening the file at the reviewed commit (the file
  viewer, not the review's diff — the diff has no bands and its `n` / `p`
  step changes). Anchors the review cannot resolve (a file outside its set,
  a range past the file, a `note:` anchor) are drawn plain, skipped by
  `tab`, and say why on enter. `y` copies the markdown; there is no anchor
  reference (`r`) for a stored overview. `ctrl+\` lists it with the open
  files; the agent-docs sync and `gg session overview` leave it alone.
- **A PR's reviews.** A review stored on a pull request is a row under
  *Reviews* in the PR's file list (the PR open path never asked for them);
  enter opens the review view titled with the PR, esc returns to the PR —
  its number and title kept (`previewReturn` carries them) — with the cursor
  on the review's row. A review of an older head keeps its *older tip* mark.
- **Send to GitHub…** replaces *Send review…* everywhere in the TUI: the PR
  diff's `.` row and the PR details' `s` open the send panel — every unsent
  comment of the pull request by group (each AI review newest first, *My
  notes*, *Draft replies*), nothing ticked on open. `space` ticks (a row the
  planner would skip says why in the bottom bar), `a` ticks or clears a
  group, `b` cycles the body (none → each ticked review's text → typed), `e`
  edits the body prefilled with the current choice (the typed text is kept
  per PR while the TUI runs), `c` toggles the
  code excerpt under the current row, `enter` opens the row's file in the PR
  diff above the panel (esc returns, the thread under the cursor — a draft
  reply lands on its thread too), `ctrl+s` sends ONE GitHub review through
  the usual confirm (comment, approve or request changes); draft replies go
  right after it. The panel stays under the confirm and closes once the send
  went out; an abort leaves it as it was; a repository switch drops it.
  *Verdict…* (`v`) stays with its own box.
- **The note menu sends one note.** *Send my draft review… / Send this AI
  review…* leave a note's `.` menu (R9); *Send as GitHub comment*, *Reply &
  send…* and *Send draft reply* stay. The old group chooser and body step
  are gone.
- **A posted review whose draft replies then failed** is still the user's
  own change: the PR is re-read as "my send" and the typed body, which
  reached GitHub, is dropped.
- **Copy note link.** Every hand-written thread has a link: the `.` menu's
  *Copy note link* from the note's line and the first line below its box
  (several threads ask which), `L` on the note's line (the line below the
  box keeps the line link), `ctrl+l` on a thread row in View all notes. A
  review remark keeps *Copy remark link* (`L` there too). A review's diff
  offers the plain *Copy link* of the reviewed tip's line, which it never
  had. The single-vs-stacked menu parity suite pins each context's link row.
- e2e: `tui_stored_overview`, `tui_pr_reviews`, `tui_note_link` are new;
  `tui_pr_send` sends a remark and a note from the panel; the harness
  expands `{{rev:<name>}}` in `[[run]]` arguments too.

## PR review, plan 1: the stored overview, PR reviews, mixed sends, note links (core)

The domain, document, engine, CLI and skill side of the PR-review feature
(spec `docs/superpowers/specs/2026-10-09-pr-review-send-panel-design.md`).
The TUI rows and send panel (plan 2) and the web (plan 3) follow.

### Added

- **A review can store an overview.** The review document takes an optional
  `"overview"` string — the gg-overview document kind (markdown whose links
  are anchors `path`, `path:N`, `path:N-M` into the reviewed change), ≤ 64
  KiB, ≤ 100 anchors, kept with the review and never sent to GitHub.
  `gg review save` prints `unresolved: <dest>` (JSON `"unresolved"`) for an
  anchor naming no file of the reviewed change or lines past its end;
  `gg review show` prints it under `Overview` after the summary, and its
  JSON carries it as `"overview"`. The gg-review and gg-cross-review skills
  write one only when the user asked for an overview / tour / walk-through.
- **A fully sent review keeps its overview.** A review whose every remark
  went to GitHub used to be removed locally; one with a stored overview now
  stays, its remarks moved and its summary stamped sent.
- **A pull request's reviews are listed from the PR.** `PreviewReviews`
  answers for a PR's set (current / older / gone, like a preview's) — the
  rows the TUI and web draw in plan 2/3.
- **One mixed send.** `gg pr send <n> --note <id>… [--verdict] [--body
  <text> | --body-from <review>]` takes review remarks, your notes and draft
  replies together: one GitHub review (with a verdict when asked, the body
  typed or taken from a stored review's summary), then the replies, under
  one confirm; a failure among the replies says `the review was posted;
  replies: N of M failed`. Drafts alone are still the actions send.
- **Send candidates.** `PRSendCandidates` lists everything a PR's send panel
  offers — each AI review newest first, your notes, the draft replies — each
  row with its severity, a ≤ 4-line code excerpt and the reason it cannot be
  ticked; `gg pr notes --json` gains `severity` and `code`.
- **Links to a note.** `gg://…?note=<id>` names a stored note (a root or a
  reply) on its own anchor line: `gg link --note <id>` prints one, `gg note
  show <id|link>` prints the thread (`--json`: `{note, replies, resolved,
  link}`), and `gg note reply|resolve|unresolve` take the link in place of
  the id. A link to a note deleted since is refused (`note <id> is not
  here`); the link history labels it `note: <id> <author> · <summary>`.

### Changed

- **The review's text is its summary.** `ReviewDoc.Overview` is now
  `ReviewDoc.Summary`, and `gg review show --json` (and MCP `gg_review_show`)
  carry it as `"summary"` — `"overview"` is the stored overview from now on.
  Agents reading the old key: this is a wire change.
- Skills: using-gg v161, reviewing-with-gg v17, gg-review v4,
  gg-cross-review v5, gg-overview v2 (`gg init --update`).

## Stacked review diff: the remark rows are back, and the menus are checked

### Fixed

- **TUI:** in a STACKED review diff (the review view with `S` on), the `.`
  menu on a remark had no *Copy remark link* / *Copy remark id*, and `L`
  copied nothing: both read the review id off the stack's top view, which
  names no review — its files carry the id their own loaders stamped. They
  now ask the cursor's file, as the note rows do.

### Changed

- **TUI:** a one-line note draws the gutter bar (`▎`) beside its line, as a
  ranged note does beside each of its lines. Until now only a note about
  several lines had one, so next to such a note a single-line box looked as
  if it belonged to no line.

### Tests

- **TUI:** single-vs-stacked `.` menu parity. Four tests open the same diff
  single-file and stacked — a review's remark, a commit's note, a working-tree
  note, a pull request's note — land on the note and compare the whole menu;
  the only rows allowed to differ are the stack's own (fold, fold all, jump),
  each with its reason in the test. A row that reads the stack's top view
  instead of the cursor's file fails the build instead of waiting to be found.

## Stacked PR diff: the note rows are back

### Changed

- **TUI + gg web:** the note menu's one-note send reads **Send as GitHub
  comment** (and *Retry sending as GitHub comment* after a failure) instead of
  *Send to GitHub*, so it no longer reads like the whole-review sends beside
  it.

### Fixed

- **TUI:** in a STACKED diff of a pull request, the `.` menu on a note or an
  AI remark lost every note row — Send to GitHub, Send this AI review…, Reply
  & send…, Resolve thread, Open / Edit / Delete note, Collapse note — and
  only the PR-level Send review… survived; the send marks and group bars did
  not draw either. Two causes: the note reach read the single-file note list
  (a stack keeps its notes per file), and a stack view, which names no file,
  never got the PR number its files carry. The reach is now the cursor's
  file (an anchor resolved inside that file's own line range, so a line
  number that repeats across files never reaches a neighbour's note), and a
  stack of the PR's files is the PR's diff.

## gg-overview: a name for presenting a result in gg

### Added

- **gg-overview skill.** Notes on the lines plus an overview tour now have
  a name: tell an agent "use gg-overview to visualise the result" (or type
  `/gg-overview [what to present]`) and it finishes its edits, adds notes on
  the exact lines, writes the overview with anchors in explaining order and
  replies with the overview's id and a short summary instead of a long chat
  answer. With no gg running in that worktree it tells you so and starts
  `gg web --open` itself (detached); it never starts the TUI. A worker
  agent's gg-overview is its final report. Installed by `gg init` beside the
  other skills; `gg skill path gg-overview` prints it.

### Changed

- **The delegate skill is now gg-delegate** — gg's own skills carry the
  `gg-` prefix. Type `/gg-delegate <task>`; the worker kickoff line points
  at `gg skill path gg-delegate` (`gg skill path delegate` still answers).
  `gg init --update` removes the copy installed
  under the old name — the `delegate/` skill folder, the `.mdc` file or the
  block in a shared AGENTS.md — but only one gg wrote (it carries gg's
  marker); a `delegate` skill of your own stays.

## Pull requests tab marks a local review

### Added

- **A pull request with a local review now says so in the TUI's Pull
  requests tab.** Its status cell starts with `✎` — the Commits list's
  review mark — when an AI review was saved on the PR or notes were written
  in its diff (gg keeps both locally; a sent note keeps the mark). The mark follows the
  PR by number whatever its base's spelling, shows on merged and closed rows
  too, and appears in the `A` search results as well
  (`NoteCounts.PRReviewed`).
- **gg web's Pull requests list carries the same `✎`**, in the accent
  colour, before the verdict — in the list and the search results. It
  arrives with the note counts (`/api/notes/counts` → `pr_reviewed`), so a
  note written anywhere (the TUI, the CLI, an agent) marks the row live,
  without a reload.

## Web dialogs: buttons on Start agent, a wider GitHub send confirm

### Fixed

- **gg web's Start agent dialog needed the keyboard to finish.** Every step
  now has buttons: the name step **start** and **back**, the approval
  **run** and **back** (cancel when there is only one agent), the agent
  list and the detecting wait **cancel**. A button does exactly what its
  key does.
- **The GitHub send confirm scrolled sideways on a long file path.** The
  box was capped at 560px; it now grows with the window (up to 1200px,
  never past the viewport) and wraps whatever still does not fit, so an
  item's path and its first line read without a horizontal scrollbar.

## Mouse after a terminal handover

### Fixed

- **The mouse went dead for the rest of the session after the first editor,
  `ctrl+o` subshell, "Run shell command…", terminal-mode external tool or
  AI agent, tool-config edit or template edit.** Clicks on the tabs, rows
  and the `.` menu and the wheel all stopped — the terminal, not gg,
  dropped them: Bubble Tea's terminal release switches mouse tracking off
  and its restore brings back the alt screen and bracketed paste but never
  the mouse. Every handover now re-enables mouse tracking the moment the
  TUI is back (`handoverDoneMsg` in `internal/tui/autowrap.go`, answered
  at the top of `Update`). Proven under tmux: the pane's mouse flags drop
  during the child and are back once it exits.
## Conflict tools: long pasted values fit the window

### Fixed

- **A stack trace pasted into a conflict tool's `<user:…>` value no longer
  draws the tool-inputs box or the approval box past the screen.** The
  inputs box windows its fields like the text templates' fill step (↑/↓ and
  PgUp/PgDn walk the value). The approval box shows the command in a pane
  that ↑/↓ and PgUp/PgDn scroll, with its shown range on the rule; the
  approval note now wraps instead of being cut.

## Text template token help

### Added

- **`ctrl+d` on the text-template form (`alt+x` → `n`/`e`) opens a token
  cheat sheet**, like the branch-prefix form's: every token with what it
  becomes, `<branch>`, the rule that any other `<…>` stays as written, the
  date-format verbs and live examples. The form's key hints advertise it.

## Text templates: long pasted values fit the window

### Fixed

- **A stack trace pasted into a text template's variable (alt+x) no longer
  draws the window past the screen.** The focused field shows a window that
  follows its cursor, the other fields keep a line and a scroll marker, and
  ↑/↓ and PgUp/PgDn walk the pasted lines (the hints say so once a value has
  more than one line).
- A tab in an editable field is drawn as one space: it was drawn four cells
  wide while the field counted one, so every row of a tab-indented paste was
  cut at the window's edge. The value keeps its tabs.

## Pull request follow-ups 5

### Changed

- **Agents learn how to review a pull request.** The reviewing-with-gg skill
  (v16) has a "Reviewing a pull request" workflow: list, view, read the open
  threads, fetch, diff, write notes or one review on the PR, draft replies,
  hand back `gg link --pr <n>` — the user sends. using-gg (v159) documents
  `gg note list`'s sync state (`[sending]`, `[failed: …]`; JSON `sync`,
  `send_error`, `group`). The planned read-only MCP PR tools are postponed:
  `gg pr … --json` already serves agents.
- `gg review save`, `gg compare` and `gg link resolve` on a link to a pull
  request this machine has not fetched now say "pull request #n is not
  fetched in <checkout> — run gg pr fetch n there first" instead of naming
  a missing ref.
- `gg session navigate` and `gg open` wait up to 30s for a pull request the
  TUI has to fetch before it can land on the file, and when that runs out
  say the fetch is the reason. A repository switch in the TUI now answers
  a link it was still landing ("the repository changed before the link
  landed") instead of leaving the agent waiting.
- `gg pr reply` inside a session gg started writes the draft as the agent's
  (`--source agent`), so the user never sends it as their own.

### Fixed

- A review link written on a pull request's merge preview
  (`@main...refs/gg/pr/7?review=<id>`) opens that PR's own review whether or
  not the PR is fetched, and refuses another change's review either way
  (before, a fetched PR with more than one commit refused its own review).
- TUI: a repository switch while a pull request's fetch runs no longer
  opens that PR in the new repository.
- gg web: the "⟳ fetching pull request head #n…" line no longer stays on
  screen after the PR opened.

## Pull request follow-ups 4

### Changed

- **A link to a pull request this repository has not fetched yet now
  opens.** `gg open`, `gg session navigate`, the TUI's `#` and gg web's link
  box used to refuse it ("no checkout … holds both main and refs/gg/pr/7");
  when the PR is listed, its view now fetches the head first and lands on
  the file and line; a link to a PR neither listed nor fetched says so in one
  line (TUI and web alike), and a checkout that has fetched the PR is
  preferred. `gg review`, `gg compare` and the MCP link tools still need the
  PR fetched. Skill v158.
- gg web: a note refused because its PR left the pull request list now says
  to search for the PR ("… — search for it and open it again").

### Fixed

- TUI: a PR link landing no longer runs out of time while the PR's fetch
  runs; pressing enter on the same PR during an agent's landing no longer
  fails it; a fetch that cannot start says why on the status line; a fetch
  resolved just before a repo switch no longer starts in the new repository.
- gg web: a failed PR open no longer logs a second unhandled error.

## Pull request follow-ups 3

### Changed

- **A note written in a pull request's view is never stored plain.** When
  the PR has left the page's list, or its diff is gone here (`gg pr forget`
  elsewhere, merged), gg web refuses it with a red line ("… — reopen pull
  request #7") instead of saving a note that silently leaves the PR.
- gg web: a link to a pull request the page does not list says so in one
  line ("pull request #99 is not in the pull request list — list or search
  for it, then open the link again") instead of a plain-preview fallback that
  failed twice.

### Fixed

- gg web: a PR link that arrives while another PR is opening waits for that
  open and then lands (it used to do nothing, silently); a link opened as the
  page loads (`gg open --web`) waits for the pull request list instead of
  falling back.
- gg web: a moved-head comments read replaced while it waited no longer
  loses the PR's "updated" mark.
- TUI: a PR link to a listed PR whose head is not local fetches it first (the
  enter path) instead of opening an empty view; a fetch that fails answers
  the agent at once, and the fetch's time no longer runs out the landing.
- TUI: a link to a PR the list does not hold keeps its "not in the pull
  request list" notice; a PR link copied (`L`) just before a repo switch no
  longer copies the old repository's link.

## Operations beside a running AI task

### Changed

- **An operation that needs the whole repository is refused, not queued,
  while a headless AI task runs.** Committing, switching, stashing or
  `B` (create-and-switch) during an agent's conflict resolution used to
  sit on "working…" — and freeze every refresh behind it — until the agent
  finished. The TUI now shows a notice at once ("This operation needs the
  repository to itself, but an AI agent resolving conflicts is running")
  with the Headless tab as the place to wait or stop it; `gg web` shows the
  same refusal as an error line. A short operation (a commit) still queues
  the next one as before.

### Fixed

- Creating or deleting a branch or a tag while a headless AI agent resolves
  conflicts no longer hangs on "working…" — and no longer freezes every
  refresh behind it — until the agent finishes. These operations move refs
  only, so they now run alongside the agent's read hold instead of queuing
  for an exclusive one.

## Pull request follow-ups

### Added

- **Links to pull requests.** `L` on a Pull requests row (and in the PR
  details), *Copy pull request link* in an open PR's `.` menu, *copy gg link*
  in gg web's PR menu, and `gg link --pr <n>` copy the PR's gg link
  (`gg://…@<base>...refs/gg/pr/<n>`). Hand it to an agent as
  `/gg-review <link>` — the review shows in the PR's view — or open it
  (`gg open`, `gg session navigate`, `#`, gg web): it lands in the PR's own
  view with its GitHub threads, and on the file and line it names. Skill
  v156, gg-review v3.

### Changed

- **A note written in a pull request's diff joins the PR on any of its
  commits** — an older head the page still shows included — and is refused
  ("pull request #7 no longer holds … — reopen it") when the PR no longer
  holds the commit (a force-push), instead of silently leaving the PR.
  Writing it never asks GitHub.
- **One pull request is one review** whatever base its notes were written
  over: one Range review row, opening from any spelling with all of them; a
  PR's AI review is titled "PR #7".
- `gg pr send --review` / `--note review:…` take only a review the PR shows
  (a review saved on a PR before PR note scope is no longer sendable from it).

### Fixed

- gg web: opening a PR on a full PR cache keeps its diff data; a moved head
  is followed once (no red "another operation is running"); the reopen's
  comments read waits for a running read instead of being dropped.
- A PR listing that ran out of time no longer throws away the remembered
  forge verdict.
- Terminal UI: the re-read after your own send survives a failed read.
- The PR cache retries transient Windows file errors when trimming and when
  setting a corrupt file aside.

## Pull requests show only their own notes

### Changed

- **A pull request's view shows only what was written for it**: GitHub's
  review threads, your draft replies to them, the notes written in that PR
  and the AI reviews run on it. It no longer shows notes from elsewhere
  whose lines reappear in the PR ("carried" notes — removed, with their
  "from …" label), other notes on the PR's commits, or reviews of its
  commits. *Send review…*, the PR list's counts and `gg pr notes` follow.
- A note written in a PR's diff (terminal UI, gg web) and a review run on a
  PR record the PR (`<base>...refs/gg/pr/<n>`, matched by PR number, so a
  moved base keeps them); agents write one with `--preview
  <base>...refs/gg/pr/<n>`. Notes written in a PR view before this change
  carry no PR and stay on their commit. Skill v155.

## Sending to GitHub — cache minors

### Changed

- **A pull request that moved says how many new commits it got** — "PR #7
  updated: 2 new commits" in the terminal UI (counted against the head that
  was on screen; a force-push counts every commit not in the old head).
- **`[forge] cache_hours = 0` now documented as it behaves:** every open
  reads GitHub first, a row visible in the list too.

### Fixed

- **A PR-list refresh no longer swallows the open pull request's refresh**
  in the terminal UI: "new commits" and "updated" used to go missing when
  the two overlapped. After switching repositories (`R`) the new
  repository's first refresh is never blocked by the old one, and a Reply &
  send written before the switch is saved but not sent.
- **A typed review or verdict body is kept until its own send reaches
  GitHub** (terminal UI and gg web): sending a note, resolving a thread or
  sending another pull request no longer throws it away, and a failed
  resolve no longer claims the text was kept.
- **gg web reads one pull-request refresh at a time** and never gives up on
  the read after your own send (it used to stop after 10 s).
- **The pull-request cache keeps the PRs you opened most recently** — the
  background refresh and prefetch no longer count as opens, and opening an
  already-fetched PR in gg web now does.
- **Prefetch is cheaper:** one ref read per list refresh instead of reading
  every cached PR and resolving each head.
- **A cancelled PR listing** (a closed page, a spent time budget) no longer
  makes gg distrust a working `gh` and re-detect it.
- **Windows: a PR cache write is retried** when another gg process is
  reading the same file, instead of being dropped.
- **Sending from gg web on a big pull request** is no longer cut off after
  30 s of local work; the plan's backstop is 2 minutes (each `gh` call keeps
  its own 30 s limit).

## Sending to GitHub — follow-ups

### Fixed

- **A note named twice is sent once** (`gg pr send --note a --note a`, or a
  repeated id from gg web), and a thread named by its id and by one of its
  comments is resolved once.
- **Finishing or discarding an interrupted send lists the notes by their
  summaries**, not by internal keys (terminal UI and gg web).
- **Your own send no longer marks the pull request "updated"** — in gg web
  and the terminal UI — while a genuine update that follows it still shows;
  an aborted or failed send no longer hides the next one.
- **Verdict… in gg web keeps what you typed** when the send is refused, like
  Send review… does; an aborted confirm keeps it too.
- **The terminal UI keeps the review body you typed** when the send fails
  after the popup closed: the next Send review… or Verdict… starts from it.
- **A send planned before switching repositories (`R`) no longer starts in
  the new one.**
- **A pull request's group colour bars stay** after you add or edit a note
  in its diff (they used to vanish).
- **Two AI reviews with the same summary** get distinct rows in Send
  review…'s chooser, each opening its own review.
- **Translated send confirms read as whole sentences** ("<note> (skipped:
  …)" is one phrase per reason).
- **gg web answers a send within 30 s** when GitHub does not respond (504),
  and says 422/502 — not 400 — when the pull request could not be read.
- **`gg pr send` exits 1 when you answer abort** (nothing was posted).
- **A pull request's view re-reads its files less**: file text at a commit
  is cached, so badges and AI-review remarks no longer run `git show` on
  every comment refresh.

## Sending to GitHub from gg web; agents never send

### Added

- **gg web shows where every note of a pull request lives** — `○` only on
  this machine, `◌` being sent, `○!` the last send failed (the error inside
  the box), `●` on GitHub — and colours each review group's notes (a left
  border, and stripes on the file list's ◆ badges), with the same colours as
  the terminal UI's dark theme. A note carried from another commit names
  where it is stored.
- **Send from gg web.** Right-click a note in a pull request's diff: *Send to
  GitHub* (*Retry* after a failure), *Send my draft review…* / *Send this AI
  review…*; on a GitHub thread *Reply & send…*, *Resolve / Reopen on
  GitHub* and *Send draft replies*. The pull request's right-click menu has
  *Send review…* (pick a group, edit the body) and *Verdict…*.
- **Every send in gg web shows what will be posted and asks first**: the
  target, the review body, each comment (30 shown, then "+ N more"), each
  note that is skipped and why; the buttons are the verdicts (*Comment*,
  *Approve*, *Request changes*) or *Send* / *Cancel*.
- **gg web says "updated"** when a refresh of the open pull request found
  new comments or commits — not on its first read and not for your own send.
- **An interrupted send shows a bar** under the open pull request in gg web:
  *Finish sending* or *Discard* (never discarding your own pending review).

### Changed

- **Agents never send to GitHub.** An AI agent writes local notes and
  reviews; only you send them. Inside any session gg started (agent consoles
  and gg terminal tabs) `gg pr send`, `gg pr reply --send`, `gg pr resolve`
  and `gg pr unresolve` refuse, and outside one they post only after you
  answer the confirm at your terminal.
- **Clearing an AI review's body sends no body** (it no longer falls back to
  the stored summary). `gg pr send --review <id>` without `--body` still
  sends the summary; `--body ""` sends none.

### Removed

- The pending-send queue: `gg pr pending …`, the terminal UI's notices for
  an agent's queued send, and the agent-verdict preselection.
- `gg pr send --yes` and `--event`, and `gg pr reply --send --yes`: the
  confirm is always answered at your terminal.

## Reviewing a repository's first commit

### Fixed

- **`gg review <rev>` works on a repository's first commit.** It reviewed
  `<rev>^..<rev>`, which does not exist for a commit with no parent, and
  failed with `unknown revision`. A root commit is now reviewed as
  everything it adds (diffed against the empty tree, SHA-1 or SHA-256). The
  TUI's and a link's root-commit review had quietly given the reviewer the
  wrong diff (the working tree against that commit); they get the same fix.
  A shallow clone's oldest commit only looks parentless: reviewing it alone
  is refused with `fetch more history (git fetch --deepen=1)` rather than
  handing the reviewer the whole tree. Skill: using-gg v153.

## Review links: the remaining rough edges

### Fixed

- **A review link answers in the review's terms.** Opening a review link
  whose file the review does not hold now answers `<file> is not in this
  review` (it said `not in commit <sha>`, and `not in ..` for a review of
  uncommitted changes); a landing says `opened <file> in this review`.
- **No link to a file the review does not hold.** `Copy review link to this
  file` (TUI, web, `/api/review/{id}/link?path=`) refuses a path the
  review's view does not list — the files its link can land on:
  `<path> is not in review <id>` (web: 404).
- **`gg review show <file or remark link>` leaves out outdated threads.**
  They record no file, so none belongs to the narrowed view; it says
  `N outdated threads not shown — gg review show <id> lists them` (JSON:
  `outdated_hidden`). Skill: using-gg v152.
- **Copy remark id checks the review is still there.** In the TUI and web,
  a review deleted meanwhile copies nothing and says `review <id> no
  longer exists` (or `has no remark <n>`). It checks what `gg note reply`
  checks, so an id still copies when the review's commit is gone.

## Cross-review: model flag guard

### Fixed

- **`gg review --model` no longer runs a review on the wrong model.** gg
  appends the agent's model flag to the end of its review command; when that
  command goes on after the agent's own arguments (`claude -p … | tee log`,
  a `;`, `&&`, a second command line or a `# comment`), the flag reached
  another program or a comment and the review silently ran on the default
  model. Such a command is now refused (exit 2) with the fix: put
  `<model:FLAG>` right after the agent's arguments. `gg review --tools`
  reports `model: false` for it. Every built-in review template is checked
  on Linux and Windows.
- **`/gg-cross-review` says what to do with two matching review tools:** ask
  the user which one, and run every reviewer on it. Skills: using-gg v151,
  gg-cross-review v4.

## Sending to GitHub from the terminal UI

### Added

- **Every note in a pull request's diff says where it lives.** `○` only on
  this machine, `◌` being sent, `○!` the last send failed (the error is shown
  inside the box), `●` on GitHub. Outside a pull request only `◌` and `○!`
  show.
- **Review groups have colours.** Your own notes ("my draft review"), each AI
  review of the pull request's commits and each GitHub review wear a coloured
  bar on the left of their boxes and on the file list's badges; a group you
  send keeps its colour on GitHub. Six new theme roles, `note_group_1` …
  `note_group_6`, recolour them.
- **AI reviews of a pull request's commits show in its diff**, remark by
  remark, so they can be sent from there.
- **Send from the `.` menu.** On a note: *Send to GitHub* (*Retry* after a
  failure) and *Send my draft review…* / *Send this AI review…*. On a GitHub
  thread: *Reply to note*, *Reply & send…*, *Resolve / Reopen thread* (at
  once, on GitHub), and *Send draft reply*. `R` and `x` work on GitHub threads
  inside a pull request's diff.
- **Send review… and Verdict…** in the pull request details (`s` / `v`) and
  the diff's `.` menu: pick your draft review or an AI review, edit the body
  (an AI review's summary is filled in), then choose comment, approve or
  request changes. Approve and request changes are not offered on your own
  pull request.
- **Every send shows what will be posted and asks first**, in your language:
  each comment, each skipped note and why, the review body — cut to fit the
  screen.
- **An agent's queued send appears in the notice centre (`!`)**: *Review and
  send…* (the same confirm, the agent's verdict preselected), *Reject*,
  *Later*. Nothing is posted until you confirm; the agent gets the answer.
- **An interrupted send appears in the notice centre** after the pull request
  is refreshed: *Finish sending* or *Discard*.
- The pull request's title says **updated** after a refresh that found new
  comments or commits.
- `gg pr send --review <id> --body <text>` now replaces the review's summary
  as the GitHub review body.

### Fixed

- A review re-saved with a new summary sends that summary again when it is
  re-sent; an unchanged summary is still never posted twice.
- A fully sent review is removed in the same locked write that decided it,
  so a reply written at that moment is never caught half-way.
- A note store that cannot be read is reported as such when you send,
  instead of "send new comments and replies separately".
- `gg pr send --note <id> --event approve` is refused (a verdict needs
  `--review`, `--mine` or `--verdict`); with your own review pending on
  GitHub the "rerun with --yes" hint is no longer printed (`--yes` is refused
  there).
- The diff a send anchors on ignores external diff tools and textconv
  filters.
- Skills: using-gg v150.

## Review skill follow-ups

### Added

- **`gg review --focus <text>`: tell the reviewer what to look at hardest.**
  gg writes the text into the review brief every review tool reads (a
  `## Focus` section), never into the tool's command, so any text works;
  an empty focus or one over 2000 characters exits 2.
  `/gg-cross-review <link> [2|3] [focus]` now hands the focus to every
  reviewer, not only to its own merge. Skills: using-gg v149,
  gg-cross-review v3.

### Fixed

- **`/gg-review` and `/gg-cross-review` named a command gg does not have.**
  Their last step said `gg session list`; it is now
  `gg session navigate <review link>`, which opens the review in the gg window
  on the link's worktree and answers `no gg session for this worktree` (exit
  1) when none is open. A test fails when any skill names a `gg session` verb
  or sub-verb gg lacks. Skills: gg-review v2 (gg-cross-review: v3 above).

## Review links to files and remarks

### Added

- **Copy a link to one file or one remark of an AI review.** In an opened
  review, a file row's menu has **Copy review link to this file**, and a
  remark's menu **Copy remark link** (also `L`) and **Copy remark id**
  (`review:<id>:<n>`, the handle `gg note reply` / `gg note resolve` take)
  — in the TUI and in gg web (where they replace a remark's misleading
  "copy gg link to this note"). The links are the review link with the
  file and line: opening one opens the REVIEW on that file, at that line.
- **`gg review show <file or remark link>`** prints only that file's
  remarks, or the remark at that line; every remark now also prints its
  review link (`review_link` in `--json`). using-gg skill v148.

### Fixed

- `L` on a review remark in a one-commit review answered "no gg link for
  this place"; it copies the remark link.

## Sending to GitHub: follow-ups

### Fixed

- **A review sent in part keeps its summary on GitHub.** When a stored
  review was sent but some of its comments did not arrive, sending it again
  posted its summary a second time. Now only the missing comments go; the
  confirm says the summary is already on GitHub.
- **`gg pr pending approve` no longer fails an agent's send you could not
  confirm.** Approving with no terminal, or with `--yes` while your own
  review is pending on GitHub, leaves the entry pending (nothing was
  posted); the second case now says what to do instead of an option error.
- **An agent's `--event` survives the queue.** `gg pr pending` shows
  `(asks: approve)`, and `approve --yes` answers with it. Approve or
  request-changes on your own pull request is refused by name.
- **Comments land on the lines GitHub shows.** Finding a line's hunk now
  ignores your `diff.interHunkContext`, `diff.algorithm` and
  `diff.indentHeuristic` settings, which could make GitHub refuse a whole
  review.
- A draft reply mixed with new notes in one `gg pr send --note` list is
  refused (send it on its own) instead of being skipped silently; a draft
  deleted before its queued send was approved is skipped as "it no longer
  exists".
- A quoted line holding ```` ``` ```` no longer breaks the quote of a
  file-level comment.
- A send could hang the first time it ran in a fresh gg (the note store
  opened behind the repository lock); and a refresh could clear a send
  another gg process had just started.
- Skills: using-gg v147.

## Cross-review: several models, one review

### Added

- **`/gg-cross-review <gg-link> [2|3] [focus]`** — a new embedded skill
  (user-invoked): the agent asks how many reviewers (2 or 3) and which of
  its own models, runs that many headless copies of itself on the link in
  parallel, merges their reviews — one remark per agreed issue, crediting
  the models that raised it — investigates every disagreement itself and
  rules on it (`## Disagreements resolved`), and stores ONE review with
  `gg review save`. Run `gg init --update` to install it.
- **`gg review --model <m>`** runs the review tool on a model: gg adds the
  agent's own flag (Claude `--model`, Codex `-m`, Junie `--model=`, Kimi
  `-m`, Antigravity `--model`) or fills `<model:FLAG>` / `<model>` in a
  custom command; a tool with neither refuses it, and a model name holding
  `"`, `%` or a line break is refused.
- **`gg review --link <gg-link>`** reviews what a link names, as
  `gg review save` does; **`--no-save [--json]`** prints the review (the
  document JSON) and stores nothing; **`gg review --tools [--json]`** lists
  the review tools and whether each takes a model.
- Skills: using-gg v145 and reviewing-with-gg v15.

## Sending review notes to GitHub (CLI)

### Added

- **Send your local notes to a GitHub pull request.** `gg pr send <n>
  --note <id>` posts one note as a comment on its line (or, when the line is
  outside the PR's diff, as a comment on the whole file that quotes the
  line); `--mine` sends every local note the PR shows as one review;
  `--review <id>` sends a stored AI review — its summary as the review text,
  its remarks as comments; `--verdict` sends just a verdict. One confirm
  lists exactly what will be posted and what is skipped (a file the PR does
  not change, lines that changed since). A review is all or nothing: if
  anything fails, nothing appears on GitHub and the notes stay local, marked
  with the error.
- **A sent note leaves gg.** Once GitHub has it, the local copy is deleted —
  GitHub is its only home from then on. A thread moves whole: its local
  replies and its resolved mark go with it. A remark sent out of an AI
  review is hidden in that review, also after the review is saved again.
- **Replies and resolve.** `gg pr reply <n> <thread> <text>` writes a local
  draft under a GitHub thread (`--send` posts it); `gg pr resolve|unresolve
  <n> <thread>` acts at once. `gg pr comments` now prints each thread's id.
- **`gg pr notes <n>`** lists everything the PR's view holds: local notes on
  its commits, notes from elsewhere whose lines the PR contains verbatim
  (shown `(from <origin>)`), GitHub threads and draft replies.
- **Agents never post on their own.** Inside a gg session the write verbs
  queue the send; the user approves it with `gg pr pending approve <id>`
  (or rejects it) and the agent's command returns the outcome.
  `gg pr pending` lists the queue; entries expire after 24 hours.
- **`gg note list` shows a note's sync state** — `[sending]` or
  `[failed: <error>]` — and `--json` carries `sync`, `send_error`, `group`
  and `origin`.
- **Interrupted sends recover.** If gg stops mid-send, the next refresh
  settles it: what GitHub has is deleted locally, what never arrived is
  local again, and a review left pending on GitHub is finished with
  `gg pr send <n> --finish` or dropped with `--discard`.
- Skills: using-gg v146.

## Pull requests open from a cache

### Changed

- **A pull request you looked at in the last hours opens at once — also
  after a restart.** gg keeps a cache on disk per repository: the PR list,
  each recently opened PR (its details and review comments) and the git
  work behind its diff (merge base, commit list, changed files). The view
  draws from it immediately and asks GitHub in the background; when the
  answer differs, the view updates in place — new comments appear, and a
  head that moved reloads the diff with the cursor on the same file and,
  in an open diff, the same line. The title says `refreshing…` while
  GitHub is asked and `offline · read 3h ago` when it cannot be reached.
  In a test with GitHub slowed to 2 s per call, the PR list came back
  after a restart in 0.4 s instead of 4.8 s.
- **One GitHub call per refresh instead of two.** The background check and
  the comment poll are one combined GraphQL read (the PR, its threads,
  reviews and the ids a later write-back needs).
- **No detection call at startup after a good session**, and the base
  repository is cached too (`gh repo view` ran on every first open).
- **The diff's git work survives the base branch moving.** It is keyed by
  merge base and PR head, so background fetches and pulls of `main` no
  longer throw it away.
- **Prefetch:** after the PR list refreshes, up to 5 recently opened PRs
  whose head moved are fetched and prepared in the background, one at a
  time, stepping aside while one of your operations runs.

### Added

- `[forge] cache_hours` (default 8; `0` = always read from GitHub first)
  and `[forge] prefetch` (default 5; `0` = off). An entry older than
  `cache_hours` is read from GitHub first; the cache keeps the 50 most
  recently opened PRs.

## Overview anchor bands: see and walk every anchor of a file

### Added

- **A file an overview's anchor opened draws all of that overview's anchors
  in it.** Every line (`path:N`) and range (`path:N-M`) anchor the overview
  has in the file is a band: the one you opened (or stepped to) in the new
  theme role `anchor_current_bg`, the others in `anchor_bg`; the gutter marks
  them `┃` / `╎`, so the colourless `terminal` theme shows them too. `n` /
  `p` step to the next / previous one in line order, wrapping inside the
  file; the status line names it (`anchor 2/5 in this file · <label>`), and
  backspace returns to the overview on the anchor you stepped to. The bands
  follow `gg session overview set` and leave with the overview. TUI and gg
  web alike; the `.` menu, the hint line and `?` help list the keys.
- `/api/overview` anchors carry their link text (`label`); an `agentdocs`
  live event always carries `stamps` (`{}` once no overview is left), so a
  file whose overview was closed from the switcher drops its bands.
- e2e: a `[[tui.step]]` may hand the TUI an agent overview first
  (`overview = { title, text }`), as `gg session overview add` does.
- Skill: using-gg v144 — a file's line / range anchors are drawn as bands and
  `n` / `p` walk them; point at each place with its own anchor.

### Changed

- Opening a range anchor no longer SELECTS the range: it is the current band,
  which stays while you move and scroll (space/space still selects).
- gg web: `n` / `p` in the file viewer are the viewer's own (inert in a file
  with no bands).

## Agent names

### Added

- **Name an agent when you start it.** After picking a command in Start
  agent (TUI and gg web), an optional name step: type `viewer`, `worker`, …
  and the session shows as `Claude (yolo) [viewer]` on its Worktrees /
  Branches row, in the console title, the sessions popup (filterable by the
  name), alt+a and the activity notices. Enter on an empty field starts it
  unnamed, as before. alt+↓ recalls the names used before in this
  repository (the web's input offers them as suggestions). A narrow web
  sub-row cuts the command label before the name. `agent_list` /
  `gg agent list` and the machine-wide session registry carry `name`
  (using-gg skill v143).

## Preview reviews: stored as the preview's own, `gg review save`, `/gg-review`

### Added

- **Web: preview reviews where the preview lives.** The sidebar's Previews
  list shows a merge preview's or commit pair's AI reviews as sub-rows
  (`· older tip` for a review of a tip the preview has moved past; hidden
  once its commits are gone); click opens it, right-click is Open review /
  Copy gg link / Delete review. A preview's or pair's right-click menu gains
  **review (AI)…** (started by the saved row's id, which the server looks up
  itself — no ref name comes from the page) and **show review**. The opened
  preview lists its reviews under **Reviews**; back from one returns to the
  preview with its row selected (or to the list, with a notice, when the
  preview no longer opens). The review view's title names the preview and
  says `older tip`. A stored review emits `notes` once its run ends, so every
  open page shows it; a review link re-reads the counts and previews first.
- **TUI: preview reviews where the preview lives.** The Previews list shows
  a merge preview's or commit pair's AI reviews as sub-rows under it
  (`└ Review: <date> <agent> <tally>`, `· older tip` for a review of a tip the
  preview has since moved past — it still opens exactly what was reviewed;
  one whose commits are gone is hidden — a merged preview, or one whose
  source was deleted, keeps its reviews while their commits exist). Enter
  opens the review; its
  `.` menu is Open review / Copy gg link / Delete review. A preview row's
  `.` menu gains **Review (AI)** (a previewable merge preview or a pair with
  both commits, a review tool configured) and **Show review** (the newest
  review of the current tip). The opened preview lists its reviews under
  **Reviews** above its files; esc from one returns to the preview, the
  cursor on its row. The review view's title names the preview
  (`feat/x → main`) and says `older tip` when it applies. A `?review=` link
  (an agent's `gg session navigate` after `gg review save`) re-reads the note
  counts and the Previews rows, so a review just saved shows on arrival.
- **`gg review save <gg-link> --agent <name> (--stdin | --file <path>) [--json]`**
  stores a review document an agent wrote itself — the same overview +
  per-file remarks the review lane produces — as the review of the change
  the link names: a merge preview or commit pair, a commit, a `@ref:`
  branch (against the trunk) or the working changes. A file or line in the
  link narrows nothing. **`--dry-run [--json]`** stores nothing and prints
  what would be reviewed plus the `gg diff` argument that shows it.
- **`/gg-review <gg-link> [focus]`** — a new embedded skill (user-invoked)
  that reviews the change, writes the review document and stores it with
  `gg review save`, then opens it in the live gg window. Run
  `gg init --update` to install it.

### Changed

- **A review of a merge preview or a commit pair belongs to that preview.**
  `gg review --preview` (and every new preview review) tags the review with
  the preview's name: it no longer puts ✎ on the source tip or shows in a
  commit's or branch's Reviews list; View all notes still lists it. A
  review of an older tip stays listed while both reviewed commits exist and
  is hidden once one is gone. Reviews stored before this change are left
  where they were. (The TUI and web surfaces for preview reviews follow.)
- Skills: using-gg v142 and reviewing-with-gg v14 document `gg review save`.


## Tests: the maintenance-lock flake, second hole

### Fixed

- **CI: `copy template "basic:hi\n": open .git/objects/maintenance.lock`
  again** (`TestSetGitConfigWritesLocalScope`). A test that sets its own
  `GIT_CONFIG_GLOBAL` replaced the pinned test config — and with it
  `maintenance.auto = false` — so when it was the first to build a template,
  the fixture's commit left a detached maintenance child behind. The
  fixture helper now passes `-c maintenance.auto=false -c gc.auto=0` on
  every git call, and a template waits (up to 30s) for any maintenance lock
  to clear before it is copied, covering builders with their own git helper.

## Agent console mouse: follow-up fixes

### Changed

- **Scroll mode keeps the mouse until you leave it.** When the program in a
  scrolled console switches to fullscreen or turns on mouse tracking, the
  wheel still scrolls the frozen view and a drag still copies from it;
  the program gets the mouse once you leave scroll mode. Before, the next
  click or wheel left scroll mode and the view jumped to the live screen.
- **A program's clipboard write is copied only while its console has
  focus.** A console shown unfocused with `alt+a` no longer copies whatever
  its agent writes. A click into a fullscreen agent focuses the console
  first, so its own selections still copy.

### Fixed

- "new output" in the scroll-mode title lit up on every redraw, so a spinner
  kept it on while an agent worked; it now means lines the frozen view does
  not have.
- The wheel's `↑`/`↓` for a full-screen program without mouse support
  counted as typing to the agent, which affected `agent_wait` and when
  reports showed.
- When a mouse release got lost (button let go outside the terminal), the
  console kept the button held and took the next click anywhere. That click
  now ends the drag (a scroll-mode selection is copied) and goes where it
  landed.
- A console showing a program wider than its box (an unfocused console
  keeps the size it had, e.g. from being maximised) pushed the right border
  and the whole screen out of line. Rows are now cut to the box.
- A console shown with `alt+a` kept whatever size its program last had
  (for example from being maximised), so its lines were cut at the box edge.
  It now takes its box's size when shown. Lines printed before the resize
  are not rewrapped (the emulator does not reflow), but everything the
  program prints after it fits.
- An empty clipboard write from a program put an empty string on the
  clipboard with "Copied 1 line"; it is now ignored. A copy ending in a
  newline no longer counts one line too many.

## The mouse reaches programs in an agent console

### Added

- **Scroll back through what an agent printed.** Over a console whose
  program does not take the mouse — Claude Code's normal mode, Junie, a
  shell — the wheel (or `alt+PgUp`, or `PgUp` on an unfocused console) opens
  scroll mode: a frozen view of the whole history (up to 10,000 lines) while
  the program keeps running; the title shows the position and "new output"
  once more has arrived. `↑`/`↓`, `PgUp`/`PgDn`, `g`/`G` move a cursor row;
  `space`…`space` then `enter` copies whole lines; a drag copies text (a
  double-click a word, a triple-click a line), scrolling when it passes the
  edge. `esc` or `q` leaves and never reaches the agent; any other key leaves
  and goes to the agent; scrolling past the bottom leaves too.
- **Wheel, clicks and drags go to a console program that asks for the
  mouse.** Claude Code in its fullscreen mode scrolls its transcript with the
  wheel and selects text with a drag; `mc` and other mouse-aware programs in
  Open terminal get clicks and the wheel. A drag that ends outside the
  console still delivers its release. The wheel works by hover — the focused
  left panel keeps the focus — and a click focuses the console as before.
- **What a console program copies reaches the clipboard.** Its OSC 52
  clipboard writes (Claude Code's own selection) go through gg's clipboard
  path (`clip.exe` on WSL, a native tool, or OSC 52 to the host terminal),
  with a "Copied N lines" status; a write over 1 MiB is dropped and says so.
  Clipboard read requests are never answered.
- A full-screen program without mouse support gets `↑`/`↓` for the wheel.

## The error and operation logs rotate weekly

### Changed

- **`errors.log` and `operations.log` rotate every week.** Both used to grow
  forever. Now the first write in a new week (Monday 00:00 local) moves the
  old file to a dated archive beside it — `errors-2026-W40.log`,
  `operations-2026-W40.log`, named for the ISO week of its last line — and
  starts a fresh file. A TUI left running over the weekend rolls over too.
  The newest 4 archived weeks are kept, older ones are deleted. Several gg
  processes (TUIs, `gg web`) may write one log: only one of them rotates it,
  and an archive is never overwritten. On Windows the logs are opened with
  delete sharing, so a rollover works while another gg holds the file; should
  a rename still fail, the log keeps appending and retries an hour later. The
  Session-errors viewer (TUI and web) says so beside the path.

## A pull blocked by uncommitted files asks what to do with them

### Changed

- **Pull no longer just fails when uncommitted files are in the way.** When
  git refuses a pull because local changes or untracked files would be
  overwritten — in the current worktree or in the worktree where the pulled
  branch is checked out — gg asks, like recycling a worktree: **shelve**
  (every change, untracked too, becomes one shelf entry `WIP on <branch>`),
  **discard**, or **abort**. The question lists the first ten changed files
  (`?? new.txt`, `.M f.txt`, `… and N more`). Shelve and discard retry the
  pull; abort leaves everything as it was. Dirt the pull does not touch
  still never asks. On the current branch such a refusal used to show the
  wrong "diverged — rebase/merge/reset" question; a rebase answer that meets
  a dirty tree now gets the same question. TUI, web and CLI
  (`gg pull --on-dirty shelve|discard|abort`).

## alt+A unlocks a stuck "⏳ reloading…" and writes a state dump (the key is now alt+U)

### Fixed

- **"⏳ reloading…" could stay up for good, blocking every action (`r`
  included).** A quiet refresh (an agent session starting or exiting, a
  worktree claim released, a steer refresh, a note change) that overlapped a
  manual reload of the same data threw the manual result away and never
  cleared the spinner. On a big monorepo, where `git status` takes seconds,
  the overlap was easy to hit. Now any refresh that replaces a manual one
  clears the spinner when it lands.

### Added

- **`alt+A` (alt+shift+a) — emergency unlock, from any window.** A capital
  A, so a stray `alt+a` (the agent cycle) never fires it. When "⏳ reloading…" or
  an operation never ends (a git that hangs), `alt+A` drops the stuck reads
  (their late results are ignored; `r` reloads), ends the git processes
  still running and asks a running operation to stop. git gets SIGTERM and
  releases its lockfiles. A hung read would otherwise keep its repo lock, so
  the next `r` would only join it. If an operation is waiting on a question,
  `alt+A` answers it with abort. After 5 s of
  reloading, or 10 s of an operation, the status line and footer show
  `[alt+A] unlock` / `[alt+A] stop it`. The blank loading screen shows it
  too.
- **Every `alt+A` writes a state dump**, even when nothing is stuck, to
  `<state>/gg/dumps/state-<time>.txt` (`~/.local/state/gg` on Linux,
  `%LocalAppData%\gg` on Windows). The status line names the file, and `E`
  shows the full line. The dump
  lists what holds the interface (op, loading flags, each source's read
  and how long it has run), the git processes still running (pid, age,
  redacted argv) and the git-slot ceiling, the repo reservations held or
  awaited, the session's recent failures and every goroutine's stack. It
  runs no git, so it still works when git is what hangs.

## File history streams in, and loads more

### Changed

- **File history (`h`) shows commits as git finds them.** The newest commit
  is selected and its diff opens at once; the header counts
  `loading… N found` until the walk ends. On a huge repo a rarely touched
  file used to show nothing for the whole walk (19 s for
  `drivers/net/ethernet/3com/3c509.c` on linux) — now its newest change is
  on screen in well under a second, and you can browse, `enter` the diff and
  use its `.` menu (Copy to working dir) while older commits still arrive.
- **Leaving the window stops the walk** (the git process ends).
- The walk holds no repo lock, so a write started mid-load (Copy to working
  dir, a commit) runs at once instead of waiting for it.

### Added

- **Load more:** a full 200-commit page ends with `↓ load 200 older
  commits`; `↓` past the last commit fetches the next page and steps onto
  its first commit.

## A branch review covers the whole branch in any repository

### Fixed

- **"Review branch" reviewed only the last commit outside a `main`
  repository.** The review's base was the merge-base with a local `main`;
  a repository whose trunk is `master` (or anything else) fell through to
  the branch's upstream and then to its tip commit alone. The base is now
  the merge-base with the trunk — origin's default branch, else `main`,
  else `master` (the same order the compare base picker uses) — in the TUI,
  the web page and `gg review`.
- **A branch tracking its own pushed copy is reviewed in full**, from the
  trunk, not just its unpushed commits. The upstream is only the base when
  the repository has no trunk.

## alt+a / alt+t come back where they started

### Changed

- **The alt+a / alt+t cycle ends on the screen it started from.** It walks
  this repository's agents (terminals) by last use, unfocused, and then
  returns to the screen the cycle began on — then around again (it used to
  wrap from the last session to the first).
- **It works inside a focused agent.** gg keeps alt+a / alt+t there (the
  agent no longer receives them); the way back is the screen the agent was
  opened over.
- **It works over a diff, history, blame or file view.** The sessions show
  full-screen, unfocused, and the view comes back untouched (cursor, scroll,
  folds). A ctrl+t-maximised panel is such a screen too — opening a session
  over one no longer drops the maximise; the panel comes back on close.
- **An unfocused full-screen agent:** enter (or ctrl+t) focuses it, esc
  goes back; besides alt+a / alt+t only quit, `?` and ctrl+o reach gg —
  the panels and the view are hidden, so nothing opens behind it. A view
  under it keeps loading (a diff or history still arriving is complete
  when you come back).
  ctrl+] in a focused full-screen agent leaves it full-screen and
  unfocused; a second ctrl+] or esc goes back.
- **esc on an unfocused console** puts back what it covered — the stash
  list, a file preview, a maximised panel, a parked view — instead of only
  moving focus.

## Review answers — a review's remarks are threads (review links stage 2)

### Added

- **Answer a review remark by remark.** Every remark of a stored review is a
  thread: anyone — another agent, or you — replies in it (`gg note reply
  review:<id>:<n>`, `R` on the remark in the TUI review, Reply… in gg web),
  and a reply may point at the fix (`--link <commit|gg://…>`; opened from
  the `.` menu or by a click on the page). `gg note apply` takes a whole
  batch of answers. `gg review show` prints each remark's id, its replies
  and whether it is resolved, so the review's author reads the answers back.
- **Resolve any note thread, the GitHub way.** `x` in a diff (or Resolve
  thread in the `.` menu / the page's note menu, `gg note resolve|unresolve`,
  MCP `gg_note_resolve`) marks a thread resolved for everyone; a resolved
  thread starts folded and `o` unfolds it. Pull-request threads keep
  GitHub's own resolved state.
- **Review rows carry a tally** — `2 remarks · 1 resolved`, or `1/2
  resolved` where the row is narrow — in the Files view, the Branches
  sub-row, the working-tree row and View all notes (TUI and gg web).

### Fixed

- A review link that resolves after a repo switch no longer acts in the new
  repository.

### Note

- An answer hangs off its review note, so a gg built before this change
  keeps it; that older gg still drops the resolved marks and the reply links
  when it rewrites a note file — restart running gg sessions after updating.

## Stacked diff — opening on a late file shows that file

### Fixed

- **A stack opened on one of its last files now shows that file.** Before,
  the files above it arrived on screen as they loaded and pushed the opened
  file off the bottom: the title named it (`f10.txt … file 10/10`) while the
  screen showed another (`f07.txt`). A loading file now keeps the cursor's
  line where it is on screen, and the opened file, once its rows arrive,
  takes its usual place under the top lead with its own change count
  (`change 19/20`, not `1/20`).

## Agent console — its worktree path in the status line

### Added

- **The status line names the docked console's worktree.** While an agent
  or terminal console is shown unfocused (as alt+a / alt+t leave it), or
  works in another worktree than this gg, the status line ends with
  `worktree: <path>` — the full path, cut in the middle when the row is
  short (its start and its directory name survive). The path keeps up to
  half the row: the text before it is cut first. A focused console on gg's
  own worktree shows nothing extra.
- **A docked console hides the Commits row hint** (`working tree · 3 files`,
  `⎇ main · # …`): the console covers that row, and beside the worktree
  path it read as a second "worktree".

## Branches: `ctrl+s` goes to the branch's worktree

- On the Branches panel, `ctrl+s` on a branch checked out in another worktree
  switches gg to that worktree at once — no question (`s` still asks "go to
  worktree?" first). On any other branch it only says the branch is not
  checked out in another worktree. The footer shows `[ctrl+s] go to worktree`
  on such rows, and the `.` menu offers the same as **Go to its worktree**.

## Agent console — click to focus

### Fixed

- **A click on a docked agent console focuses it again**, as enter does —
  the mirror of a click on a left panel taking focus away. Since the fix
  that kept the wheel off the hidden commit list, every mouse event over
  the console was swallowed, the focusing click included.

## Agent sessions — state minors

### Fixed

- **A run at its 10-minute cap is not called stalled.** The spinner-only
  stall now needs 11 minutes: Claude's Bash tool and `agent_wait` both end
  by 10, and a result that rendered a moment late could read as a stall.
- **`gg agent report --file=<f>` / `-F=<f>` read the file** (they were
  posted as the report's text); a bare word with `=` is still prose.
- **`gg agent wait --until=` (empty) is a usage error**, not "any".

## Working-changes reviews — follow-ups

### Fixed

- **gg web's ✎ marks the files of every current working review**, as the
  TUI does, not only the newest review's files — and never a Staged row:
  the review's notes are not drawn on the staged diff.
- **A review that cannot be saved is still shown.** When the note store
  cannot keep a review (notes off, no state directory), `gg review`
  prints the report and then `error: review not saved: …`, exit 1; gg web
  opens the report, its path line saying it was not saved. Before, the agent's report was
  lost. Commit, branch and working reviews alike.
- **Remove all notes… skips a working review's notes.** They are drawn on
  the unstaged diff read-only and cannot be removed: they no longer offer
  the row or count in its confirmation.

## Agent console — [x] close once the agent exits

### Added

- **An exited agent's console closes with x.** Once the agent has exited,
  its docked console title and the footer offer `[x] close` in place of
  `[enter] type`: x removes the session (as the ctrl+\ popup's x does) and
  gives the Commits column back. esc now reads `hide` there — it keeps the
  exited session listed. On a running agent x is unchanged.
- **X on a running agent's unfocused console kills and removes it**, as X
  on its session sub-row does: it asks first (Cancel is the default), then
  kills the agent and drops the session; the console closes with it. The
  title and the footer say `[X] kill+remove`. On an exited agent X is x.

### Changed

- **ctrl+g on a branch hides a docked agent console.** Solo + go to tip
  asks to see the soloed feed, which the console covered: the solo ran
  out of sight. The console now steps aside (its session keeps running;
  alt+a or the session row brings it back) and the cursor lands on the
  tip in Commits. Enter on a branch row still leaves the console docked.
- **The . menu's Solo this branch hides it too.** It is the same solo
  ctrl+g runs (ctrl+g only adds the jump to the tip), so it now clears the
  docked console the same way; focus stays on the branch row.

## Working-changes reviews are notes

### Changed

- **A review of uncommitted changes is stored.** "Review working changes"
  (TUI, web) and `gg review --working` save the review as a note in this
  worktree's notes and print `note: <id>`, like a commit or branch review.
  It records every file it read by path and git blob id, so each file's
  part of the review shows while THAT file still matches: edit a file and
  its annotations leave, the other files keep theirs. Staging an unchanged
  file keeps the review. A review shows only in the worktree it was made in.
- **Untracked files are reviewed.** The review input gains every untracked,
  non-ignored file as a new-file patch (it used to be `git diff HEAD` only,
  which silently skipped them); they count toward the diff size cap.
- **Where it shows.** A "✎ Review" row heads the TUI Files panel and the web
  working list while a review is current, and ✎ marks each file it still
  matches. The row opens the review as HEAD ↔ the working tree: matching
  files carry their notes, the others say "changed since the review" or
  "not reviewed". A matching file's working-tree diff draws the review's
  notes (read-only, new side), and `gg note list --file` lists them.
- **Outdated, then swept.** Once no reviewed file matches, the review leaves
  the Files panel and stays in View all notes labelled *outdated*; the
  startup cleanup deletes it after `[notes] max_age_days`.
- `gg review --working --notes` is now a usage error (exit 2): a working
  review is stored and draws its own notes.
- **Its link** is the checkout's working tree plus the review:
  `gg://<repo>?review=<id>` (Copy gg link on its row, `gg link --review`);
  `gg review show` reads it like any review, each remark linking its
  working-tree line.
## Review links — hand one agent's review to another

### Added

- **A stored AI review has a gg:// link**, `gg://<repo>@<commit>?review=<id>`
  (`@<base>..<tip>` for a range or branch review). Copy it with **Copy gg
  link** on the review's row in a commit's file list, in a Branches review
  row's menu, with **Copy review link** in the open review's `.` menu or
  `ctrl+l` in View all notes; gg web's right-click menus have it too. Build
  one with `gg link --review <id|latest>`.
- **The link opens the review itself**, wherever a link opens: `#` in the
  TUI or gg web, `gg open <link>` (`--web` too), `gg session navigate`. A
  review deleted since opens its change with a notice; a link edited to point
  at another change is refused.
- **`gg review show <link|id|latest> [--json]`** prints a stored review for
  an agent: the overview and every remark, numbered, with the remark's own
  gg:// line link (read the code with `gg link text`). MCP: `gg_review_show`.
  The reviewing-with-gg skill teaches checking another agent's review.
- The commit's Range reviews and Notes rows gained **Copy gg link** as well
  (the commit pair, and the file at the commit — `gg note list <link>` reads
  their notes).

## Review and note markers after a repo switch

### Fixed

- **Switching repositories now shows the new repo's review ✎ / ◆ markers,
  a commit's Reviews rows and the file note badges right away.** The note
  counts were read only at startup, on `r` and after a note change, so a
  switch kept the old repo's (matching nothing, or the wrong commits when
  two repos share history) until a refresh.

## Agent-state detection — one pipeline

### Internal

- Agent-state detection restructured, no behaviour change: one entry (the
  state watcher) reads each session as one observation through a
  per-agent profile of detectors (screen rules, window title, progress
  report — one table says which agent uses which), and a per-session
  tracker applies the holds, grace and stall rules; `agent_wait` reads the
  tracker's settle time instead of keeping its own rule. Follow-ups: the
  stall key is named `StallKey` (no longer a second `Progress`), the
  reading carries whether the agent's rules are dedicated, `First` keeps
  its own list, doc comments on the readers, and a test for a title and
  a progress report whose `ESC \` terminator arrives split across two
  reads.

## Note store split into parts

### Changed

- **One file per kind of note.** The per-repo note store is no longer one
  `notes.toml`: notes live in `commits.toml`, `previews.toml`,
  `shelf.toml` and one `worktrees/<key>.toml` per worktree. A working-tree
  read no longer parses every note in the repository, and a corrupt file
  of another worktree no longer hides this checkout's notes (adding or
  editing a note still reports it). A removed worktree's file is deleted
  by the startup cleanup.
- **Existing notes are converted automatically** the first time gg opens
  the repository — also after a repo switch and in `gg mcp` — without
  asking and without loss; the old file is kept as
  `notes.toml.migrated-<unix>` (a corrupt one is moved to
  `notes.toml.corrupt-<unix>`). An older gg still running that writes
  `notes.toml` again is merged the next time.

## Reviews and notes in a commit's file list — Open or Delete

### Changed

- **A review row is not a file.** The "." menu (right-click in gg web) on a
  commit's Reviews, Range reviews and Notes rows now offers exactly two
  actions: **Open** (what enter / a click does) and **Delete** (asks first,
  Cancel is the default). The review row used to offer file actions — copy
  path, View review as raw text, Open in external editor, Add to shelf,
  Bookmark, Compare…, Copy to working dir, Copy commit id — on a made-up
  `@notes/…` path; their hotkeys and `gg session`'s snapshot no longer see
  it either. Delete on a Range review row removes every note of that range
  review at the commit; on a Notes row, the plain notes on that file; the
  row disappears. The Branches review sub-row's web menu gained Open review.

## Agent sessions — the title says working

### Changed

- **A turn reads as working from start to end.** Claude Code and Codex
  announce their turn in the terminal title (a spinning glyph); Kimi Code
  in its progress report (only under Windows Terminal, ConEmu, ghostty
  or WezTerm — elsewhere Kimi sends none and is read from the screen
  alone). gg now reads those beside the screen: the row
  stays working while the agent pauses between two steps, and turns idle
  about 0.7 s after the turn ends instead of 2 s — `agent_wait` wakes as
  soon. Questions still come from the screen; Codex's "Action Required"
  title is one too. Junie and Antigravity are unchanged.
- Agents no longer see `STY` / `ZELLIJ*` from the terminal gg runs in
  (like `TMUX` already): under a multiplexer Claude stops spinning its
  title.

## Agent sessions — states, wait/report and tours polished

### Changed

- **Idle shows once it holds.** A working agent reads idle — on its row,
  console title and in the "finished its turn" notice — only after idle
  has held 2 s, dated from when it began: Claude Code's pause between two
  steps of one turn no longer flips the row and posts a notice.
- **Stalled also when only the spinner moves.** A session whose screen
  showed nothing but its spinner (glyph and timer) for 10 minutes while
  working is stalled — a hung model call keeps the timer ticking. The
  notice says "has shown only its spinner for 10m — stalled?". Ten, not
  two: a long think looks the same on Claude's screen.
- **Claude's own menus keep the state.** An MCP server's menu, /config or
  a login screen opened inside Claude Code no longer reads as needs input;
  the row keeps what it had. Permission dialogs still do.
- `gg agent list` prints aligned columns (`-` for an empty cell).
- `gg agent report`: flags count only before the text (`--` ends them), so
  "fixed the --final flag" stays prose; `-F` reads at most 64 KiB.
  `gg agent wait` takes `-until=x` / `-timeout=x` and refuses a timeout
  outside 1 … 600; `agent_wait` refuses `timeout_s` 0 or below (left out it
  is still 45 s).
- A worker's report notices go out at most once every 5 s (a final report
  always); every report is still stored and delivered.
- **delegate skill** (from a first real run): `agent_wait` stays at 90 s at
  most (Claude Code moves a 2-minute tool call to the background, where the
  orphaned wait takes the next event); a recipe for tasks ABOUT an existing
  worktree ("describe / review the changes in X") — the worker works in
  it, the overseer only finds the range; a short hand-over when the report
  is the deliverable. The worker's kickoff names the skill's "Worker
  protocol" section.

### Fixed

- A narrow console title keeps the label and the state: the key hints go
  first, then the worktree name.
- A start in a worktree that needs repair keeps the warning about invalid
  `screen_*` rules; a template upgrade's review shows the `screen_*` lists
  the upgrade keeps.
- A second TUI model in one process no longer replays old notices; the
  state watcher no longer holds its lock while reading screens; the
  activity clocks survive a wall-clock step.
- Tours: tours the TUI files strike through anchors whose file is missing;
  one refused at the 20-overview cap comes back once there is room; two
  filings at once no longer leave a stray overview; a long label or
  worktree name no longer stops a brief or report from being filed; a
  refused switch never hands its tour to an earlier one; the web opens a
  switch's tour after a `gg open --web` landing.

## /delegate — a skill for handing work to worker agents

### Added

- **The `delegate` skill** (installed by `gg init` next to `using-gg` and
  `reviewing-with-gg`): the overseer's playbook — read the task from any
  source (prompt text, a file, a GitHub / Jira / … issue through the agent's
  own tools; the brief carries the task itself, the source rides on the
  worktree claim), name its kind (investigate · check · fix, plus a report
  as a tour), write a self-contained brief with anchors, `agent_start`, the
  `agent_wait` loop (report / question / idle / exit / timeout), verify the
  worker's changes, finish — and the worker protocol (the kind's limits, ask
  through a non-final report, the final report IS the worker's overview,
  review notes with `gg note`). Your prompt holds only the task:
  `/delegate investigate and fix <issue URL>, then report as a tour`.
- Every spawned worker's kickoff line points it at the delegate skill's
  worker protocol, so briefs need not repeat it.

## Briefs and reports open as tours

### Added

- **A worker's brief and its reports are tours.** When an agent starts a
  worker, gg files the brief as an overview document in the worker's
  worktree (`Brief — Claude · job (14:03)`); every `agent_report` files or
  replaces that session's report tour (`Report — …`, `Final report — …`).
  Links like `[parser](internal/x/parse.go:40-60)` are anchors: tab / enter
  walk them in the worker's own files. Nothing opens by itself; a brief over
  64 KiB is cut at a line end (the worker still gets all of it).
- **Open brief / Open report** on a worker's session row — the `.` menu in
  the TUI, the right-click menu on the web page. gg switches to the worker's
  worktree first (a hosted page: the terminal too) and shows the tour; one
  you closed is filed again. Tours stay until gg quits.

### Changed

- The `using-gg` skill (v132) asks overseers to put anchors into briefs and
  workers to put a one-line summary and anchors into reports.

## Claude sessions with a name read as idle again

### Fixed

- **A finished Claude Code turn kept saying `working`.** Once a session has
  a name, Claude Code writes it into the input box's top rule (`──── merge
  conflict resolution ─`); gg's idle rule wanted a rule of dashes only, so
  the end of the turn was never seen and the row, the console title and
  `agent_list` kept the last state (`working`). The rule now only has to
  lead the line.

## Agents wait for and report to each other

### Added

- **`agent_wait` — a parent blocks until a worker has news.** One call
  (`agent_wait {id?, until?, timeout_s?}`, CLI `gg agent wait [<id>]
  [--until idle|question|exit|report|any] [--timeout <s>]`) returns one
  event of a worker the caller started: its turn ended (`idle`), it asks a
  decision (`question`, with the dialog's options), it exited (`exit`, with
  the code) or it reported (`report`). Without an id it watches every worker
  the caller started directly. An idle or a question counts only when it
  began after the last input to that worker (so "send, then wait" never
  returns the idle the worker was already in) and an idle only after it held
  two seconds; an exit ends every wait, whatever was asked; each event is
  delivered once per caller; a timeout (45 s by default, up to 600) is a
  normal answer that says whether the worker still runs — call again. The
  CLI exits 0 on an event, 3 on a timeout, and an interrupted `gg agent
  wait` cancels its call so the next wait gets the event.
- **`agent_report` — a worker hands its result back.** `agent_report {text,
  final?}` (CLI `gg agent report [--final] (<text> | -F <file> | -F -)`)
  stores the worker's result on its session: the parent's `agent_wait`
  returns it, `agent_list` shows `report_at` / `report_final`,
  `agent_screen` the latest report and all kept ones (`gg agent screen <id>
  --reports`; 20 per session, 64 KiB each). The text is stored without
  terminal control sequences. A report never ends the worker — the parent
  kills it when done.
- **Rows say `reported` / `done`.** In the TUI and on the gg web page a
  session's row shows `reported 2m` — `done 2m` for a final report — in the
  attention colour instead of the activity, until someone types into that
  session or it exits (a dialog waiting for a decision still wins). The `ctrl+\` popup
  and the web switcher add the report's first line; the status line / a
  toast says `<agent> in <worktree> reports: …` once.

### Changed

- The `using-gg` skill (v131) teaches the worker to finish with
  `agent_report --final` and stay running, and the parent to loop on
  `agent_wait` instead of polling `agent_list`.

## Session rows say what the agent is doing

### Added

- **Session states on both frontends.** gg reads each agent session's screen
  and says what the agent is doing: `working 7m`, `idle 3m` (its turn is
  over), **needs input** (a dialog waits for a decision) or `stalled · …`
  (nothing printed for two minutes while apparently busy). The Worktrees and
  Branches sub-rows show the state in place of the running age, the `ctrl+\`
  popup rows and the console title show it after the age — in the TUI and on
  the gg web page alike; needs input and stalled wear the attention colour.
  When a session starts needing you, finishes its turn or stalls, the status
  line (TUI) or a toast (web) says so once — not for the session you are
  typing into, and not during the first 30 seconds after a start. Built-in
  screen rules for Claude Code, Codex, Junie, Kimi Code and Antigravity, all
  verified on live screens; terminals and plain custom commands are not
  read.
- **`screen_working` / `screen_waiting` / `screen_question`** on a
  `[[tools.command]]` session block: RE2 pattern lists that replace the
  built-in rules of that kind for the command's agent (a list left out keeps
  the built-in; an invalid pattern is reported once at start and the
  built-ins apply).
  They survive a template upgrade and do not count as editing the template.
- **Agents see it too:** `agent_list` rows carry `activity`,
  `activity_since` and `stalled`; `agent_screen` carries `activity` and a
  dialog's `options` (numbered keys, or `pick:<i>` for cursor-style
  choices). `gg agent list` / `gg agent screen` print them. Skill v130.
- New leaf `internal/agentstate` (a port of erbrus's screen classifier) and
  `domain.SessionStates()`, the process-global watcher behind all of it.

## Marking lines from the keyboard stays quick on large files

### Fixed

- **gg web: shift+↓ / shift+↑ no longer hide the line they marked.** The
  band's moving end used to scroll up to just under the sticky diff header
  (and, in a stacked diff, under the file's own header); it now stops below
  them, and above the bottom scroll bars.
- **gg web: holding shift+↓ on a large file no longer lags.** Each step
  repainted the whole diff — about a second per line on a 20,000-line file.
  The band now moves on the rows already on screen (a step costs a few
  milliseconds); only a step into a folded run repaints, and while the key
  is held those repaints are shared, so the band catches up within a
  fraction of a second of letting go. The file viewer's band moves the same
  way. Shift+click and opening a range link get the same speed-up; shrinking
  a band no longer folds back the lines it had opened.

## The hunk picker shows which side each output line came from

### Added

- **TUI: side colours in the hunk picker (`H` staging and the conflict
  resolver).** The output pane gains a first column: a bar `▌` beside every
  line a pick produced, in the colour of the side it came from — blue for
  the left pane, amber for the right. Unchanged lines and the lines of a hunk
  you have not touched carry no bar, so the bars show exactly what your ticks
  changed. Above, each side's labels (the column header and every hunk
  header) and its ticked `[x]` wear the same colour. The colours are two new
  theme roles, `picker_left` and `picker_right`, set for the dark and light
  themes and overridable in `[themes.<name>]`; they avoid green and red,
  which mean added/removed in the diff views.

## Hunk staging opens with nothing ticked

### Changed

- **TUI: the `H` stage / unstage window opens with nothing ticked.** It used
  to open with every index-side (left) line ticked — the "nothing staged yet"
  default drawn as a selection. Now no line on either side is ticked until
  you tick it, and a hunk you never touch is left as it is (unstaged in the
  stage window, staged in the unstage window). The first tick in a hunk
  starts from nothing: exactly the ticked lines, in the order ticked, become
  the hunk. Removing a hunk's last tick returns it to untouched instead of
  staging an empty hunk, and `s` does the same in one key. A hunk with no
  line on the right side (a pure deletion) has nothing to tick: `i` on it
  takes the empty side — it reads `— removed` — and `i` again lets go; `I`
  takes those too. The conflict resolver is unchanged.

## The browser console draws the agent's screen as the terminal does

### Fixed

- **A deformed screen in the gg web console.** Console rows shared a CSS
  class with the commit list's rows, which collapsed runs of spaces and
  padded every row: logos and boxes fell apart and the cursor sat left of
  its place. Rows have their own class now.
- **The console asked for more rows than it could show**, so the bottom of
  the agent's screen — its input box, what you type — was below the fold.
  The cell height was measured from the font instead of from a row.
- **Columns drift after block, box-drawing, icon and CJK glyphs.** A browser
  takes a glyph the monospace font lacks from another font, at that font's
  width. Such stretches now sit in boxes of whole cells (a wide glyph in a
  two-cell box, by the emulator's own width).
- **Prompt icons showed as missing-glyph boxes.** The console's font list now
  ends in the common Nerd Fonts (MesloLGS NF, JetBrainsMono, CaskaydiaCove,
  FiraCode, Hack, Symbols Nerd Font): with one installed, the icons draw.
- **The Start agent dialog's run button** had the browser's default look.
- **A repository is named after its main checkout, not the worktree you are
  in.** A repository without a remote took its name from the current
  worktree's directory, so the sessions popup grouped the sessions of one
  repository under a different name per worktree (`b` for
  `test-1.worktrees/b`) and gg web's top bar and tab title said the same.
  Both now say the main checkout's directory (`test-1`); a repository with
  a remote keeps the remote's name for its sessions.
- **The sessions popup in gg web shows a repository name as written** — it
  was uppercased, so a repository called `b` read as a stray `B`.

- **The console gives way when you ask the page for something else.** A
  review, a branch tip, a compare or Settings opened while an agent console
  was shown landed underneath it, out of sight. A click on a sidebar row, a
  pane navigation that follows your own click outside the console, a surface
  that would open under it, and an agent's `gg session navigate` now close
  the console's screen first — the session keeps running, `ctrl+\` or its
  row brings it back. Background refreshes never close it.

- **A repo switch from the page with Settings still open in the terminal**
  was refused ("a window is open that owns the keyboard"). The terminal now
  closes its Settings window and switches, unless you are typing into a
  field there; any other refusal now ends with the way out ("press esc in
  the terminal, then switch again").

### Added

- **Sessions under a branch in gg web.** A branch checked out in a worktree
  lists that worktree's sessions beneath it, as the terminal's Branches tab
  does: click opens the console, right-click offers Open / Kill / Kill and
  remove / Remove.

## Start, kill and remove agent sessions from the browser

### Added

- **Start an agent or a terminal from gg web.** A worktree's right-click
  menu — and a branch's, when the branch is checked out in a worktree —
  offers **Start agent in `<wt>`** and **Open terminal in `<wt>`**. Start
  agent lists the configured session commands with their state (`approved`
  / `approve on start` / `not found`); a command never run in this
  repository shows its text and asks once (the approval is shared with the
  terminal). With no session command configured the dialog detects the
  installed agents first and adds their safe commands to the global config.
  The session opens as a focused console at the page's size.
- **Kill and remove from the page.** `k` kills a running session (asks
  once), `X` kills and removes it, `x` removes an exited one: in an
  unfocused console, in the `ctrl+\` popup's Agents tab, and in a session
  sub-row's right-click menu (Open / Kill / Kill and remove / Remove).
- **A start from a TUI-hosted page is the terminal's own start.** The agent
  gets the terminal's inbox and agent channel (it can spawn workers); the
  terminal's status line reads `<name> started in <wt> from the web page`
  and its console stays as it was. A standalone `gg web` starts the session
  itself, without the agent channel.

### Changed

- **`k` on the popup's Agents tab kills** (the terminal popup's key) instead
  of moving up; `↑`, `↓` and `j` move. `k` still moves up on the AI tasks
  and Open files tabs.

## Old-side links in the narrow browser layout; marking lines from the keyboard

### Added

- **Mark lines from the keyboard in gg web.** In a diff, a stacked diff or
  the file viewer, **shift+↓ / shift+↑** grow or shrink the band one line at
  a time at the end away from the marked line (which stays, as with
  shift+click). With nothing marked the diff starts at the first change —
  where `c` lands; the viewer starts at its cursor. In a stacked diff the
  band stays inside its file and stops at its last line.
- **`L` copies the link** of the band, else of the marked line (the
  terminal's `L`): in the diff the same link the right-click menu offers on
  that row, in the viewer the menu's "copy file link". With nothing marked
  the status line says how to mark a line.

### Fixed

- **A link to the old side of an unchanged line lands in the narrow
  layout.** Below ~950px gg web draws one text column, and an unchanged
  row there answered only to its new line number: `gg://…:old:8` (or a
  range `:old:7-9`) said "line 8 is not in a.txt's diff" — in the single
  diff and in the stacked diff. Such a row now carries its old line too.

## A review shows where it was made

### Changed

- **What was created on a branch shows on that branch only.** A range review
  (notes written over a commit pair) and a branch's AI review were shown on
  their commit from any branch — so after a merge they turned up in the
  target's history, where they are noise. They now show only while the
  reader is ON the branch they were created on: that branch checked out, or
  the commit list narrowed to it (solo). On another branch — the one it was
  merged into included — the commit has no ✎ and no Reviews / Range reviews
  row, and View all notes leaves them out. Nothing is deleted. A range
  review note records the branch it was written on (`preview_branch`, the
  one checked out at the time); a range review older than that record, and a
  commit's own AI review, have no branch and show anywhere, as does
  everything on a detached HEAD. TUI and web (`domain.ReviewShownOn`,
  `NoteCounts.ScopesShownOn`, `NotesOverview.ShownOn`, `ReviewsShownOn`;
  the page sends its branch as `/api/notes/overview?on=`).
- **A merge preview's review is the preview's.** Its notes are stored on the
  source tip, but that commit no longer shows them in any form — no ✎, no
  row: they are read in the preview (the Previews tab, a preview link) and
  listed in View all notes, where one opens in its preview review. The
  commit's Range reviews rows are for commit pairs only. A preview note now
  records where its range began (`preview_base`), so its review still opens
  from View all notes after the branch was merged into the target.
- Skill v129; new e2e scenario `tui_review_other_branch` (the view from main
  after the merge), `tui_range_review_marker` rewritten for the three kinds.

## Recycle a worktree: what is uncommitted

### Changed

- The question a recycle asks about a worktree with uncommitted changes
  (commit / shelve / discard / abort) now lists what those changes are: up to
  ten files, each with its status — the first letter is the staged change,
  the second the not-staged one, `.` means none (`M.` staged, `.M` not staged,
  `MM` both), `??` an untracked file, `UU` a conflict, a rename reads
  `old → new`. Past ten files the list ends with `… and N more`. The same
  text shows in the TUI, in gg web and in `gg worktree recycle`.
  In the TUI a path too wide for the question is cut in the middle, keeping
  the file name; it is never wrapped.

## Range links and range notes: follow-up fixes

### Fixed

- **A link's line number is digits only.** `gg://…:3-+7` and `:+3` are
  refused; they used to read as lines 3-7 and 3.
- **A range note names its lines everywhere.** The note box title reads
  `R8-10` (terminal and browser), and the terminal's edit / reply form is
  headed "lines 8-10" like the add form.
- **Terminal refusals say more.** "nothing to note on this side" now ends
  with "[esc] unmark"; the old side of a commit pair is refused as "notes in
  a compare anchor on the new side" (it said "preview"), in the browser too.
- **gg web, landing a range link:** a range whose first line the diff lacks
  lands on the first line it holds; one the diff holds none of says "lines
  a-b are not in …'s diff".
- **gg web, stacked diff:** marking a range repaints only the files whose
  band changed, not every loaded file; a file that changed on disk drops
  its band, as the single-file view does.
- **gg web, narrow (one-column) layout:** a deleted row inside a new-side
  band is no longer half tinted; a mark on the old side of a context row
  survives a repaint.
- **gg web, `c` over a band the diff holds only in part** is refused ("lines
  a-b are not all in this diff") instead of noting lines never shown marked.
- **gg web file viewer:** a text drag that ends on the line it began on no
  longer drops the band; the band is cut to the file when the file shrinks
  on disk.
- `POST /api/notes/add` answers 400 (not 500) for lines the side does not
  hold (`domain.ErrNoteRange`).

## A note over marked lines in gg web

### Added

- **`c` with a range marked writes one note over it.** In the browser, mark
  lines with shift+click on a line number and press `c`: the prompt is
  titled "Add note on new lines 3-5" and the note covers those lines, on the
  band's side, shown under the last one with the bar beside the lines — the
  twin of the terminal's `c` over marked lines. In a stacked diff the file
  that holds the band takes the note, whichever section is current (the
  prompt then names the file); folding a section drops its band. The band
  is dropped once the note is saved; a failed write or a cancelled prompt
  leaves it. One marked line is the ordinary note. A merge preview's old
  side is refused ("notes in a preview anchor on the new side") and the band
  stays.
- `POST /api/notes/add` takes an optional `first` line: the note's range is
  `first..line` (`first` past `line` or negative is a 400). Without it, or
  with 0, the note is one line, as before.

## Text templates: follow-up fixes 2

### Changed

- **CLI:** `gg template show` / `render` / `edit` / `rm` exit **1** when a
  store file cannot be read (it was 2); 2 stays for an unknown or ambiguous id.
- **TUI:** the delete question is answered by `y` (delete) or `n` / `esc`
  (keep) only; any other key used to cancel it. Its hint names esc.
- **Web:** rendering or copying a template whose store file cannot be read
  answers with the reason (HTTP 500); it said "unknown text template".
- **Web:** switching only the scope in the add form is not unsaved text —
  leaving it asks nothing.

### Fixed

- Copying a rendered text (`y` in the TUI, copy in the web view) advances all
  of its `<seq>` counters in one write, as `gg template render` does; they
  were written one at a time.
- **TUI:** in the fill step a very long title no longer pushes the "(n/m)"
  position off the line; the title is cut and shown whole on the bottom bar.
- **Web:** the unsaved-text notice no longer replaces a pending "not saved: …"
  error (both are shown), names no key ("leaving again discards it" — it also
  follows the cancel button and a click outside), and goes away once the text
  is edited again.
- **TUI:** when `y` copied the text but its `<seq>` counters could not be
  written, the status line says so (the web view already did); it was silent.
- `gg template show <unknown> --global` (and `render` / `edit` / `rm`) says
  the id is unknown (exit 2) when only the **repo** store is damaged — a
  search reports a damaged scope only when it covers that scope.
- **Web:** a save or delete that is answered after you left its step (and
  maybe opened another form) no longer closes the form now open or puts its
  error there: a late success only refreshes the list, a late failure is
  reported on the status line. Save ignores a second click while it is being
  sent.

### Internal

- The web overlay's decisions (form guard, notice line, delete-confirm keys,
  the row a reload selects, where a late answer lands) are pure functions in
  `texttemplates.js`, tested under node by
  `internal/web/texttemplatesjs_test.go`.

## Range links in gg web

### Added

- **Opening a range link marks its lines in the browser.** A `gg://…:a-b`
  link (pasted into the page's `#` prompt, `gg open --web`, `gg session
  navigate`) lands on the first line and draws a band over lines a-b on the
  link's side — in a diff, in the stacked diff (inside the file's own
  section) and in the file viewer. Folded lines inside the range are
  unfolded. A diff that holds only part of the range bands what is there and
  says so; a range of uncommitted lines that changed is refused in the
  resolver's words ("the link is no longer valid: lines a-b of … have
  changed since it was copied").
- **Marking lines and copying a range link.** Shift+click on a line NUMBER
  marks the lines from the marked line to it, on that number's side. Inside
  the band the right-click menu offers **copy gg link to lines a-b** (the
  viewer: **copy file link (lines a-b)**); uncommitted lines carry the block
  fingerprint, exactly as the terminal's `L` writes it. `esc` drops the band
  first (then the staging selection, then what it did before); a plain click
  drops it too. The staging selection ignores the gesture: shift+click on a
  changed row's code still selects rows to stage.
- **A bar beside the lines of a note that covers several** (the terminal's
  `▎`), in the diff and the stacked diff, on the note's side.

## A note over marked lines

### Added

- **`c` with lines marked writes one note over them.** In the diff view
  (single file or stacked), mark lines (`space`, move, `space`) and press
  `c`: the form reads `Add note  new side lines 3-5`, and the saved note sits
  under the last marked line on the cursor's side with the gutter bar beside
  the lines it covers — what only `gg note add <range link>` did before. The
  range follows `L`'s rule (edge rows with no line on that side are trimmed,
  lines a fold hides inside count). A saved note clears the marks; `esc` in
  the form, or a write that fails, keeps them. One marked line with the
  cursor on it is the ordinary one-line note, side choice included; a frozen
  mark the cursor has left takes the note itself, as its link does. Refused with a notice: marks reaching into a second file of a
  stack, the old side of a merge preview, and marks with no line on the
  cursor's side.
- The footer shown while lines are marked now names `[L] link` and
  `[c] note`.

## Text templates: follow-up fixes

### Changed

- **CLI:** `gg template add` stores the template **globally** (every repo),
  like the TUI window and the web view; `--repo` stores it for this repo only.
- **CLI:** `gg template render --set label=value` with a label the template
  does not ask for exits 2 naming it (it was ignored); `gg template list` and
  `gg templates` refuse arguments.
- A title that collides with another says which **id** is taken and which
  title holds it (`"bug-report"` is the id of `"Bug report"`).

### Fixed

- A damaged `texttemplates.toml` is reported and left untouched; it was read
  as an empty list and replaced by the next save.
- `<branch:…>` (it takes no argument) and `<user:>` (no label) are refused
  when a template is saved; a title may not hold a tab.
- A template's `<seq>` counters are consumed together, in one write.
- `gg template show no` and the other verbs: an id prefix that names one
  template held by both scopes resolves to this repo's row.
- `gg template add -F` stops reading at the 64 KiB limit and refuses a
  larger input.
- When one scope's file is damaged, the other scope's templates are still
  listed, found and rendered (TUI, CLI and web); the damage is reported.
- **TUI:** the fill step scrolls when a template asks for more variables than
  fit; the fill and rendered key hints wrap on a narrow terminal; a title cut
  in the list is shown whole on the bottom bar (a message the window just
  reported stays there until the next key); a second `enter` in the form
  no longer queues a second editor; after a save the cursor lands on the saved
  row even when both scopes hold the title.
- **Web:** leaving the add/edit form with unsaved text asks once (`esc` again
  discards — also the cancel button and a click outside); the delete question
  is answered only by `y`, `n` or `esc`; after a save the saved row is
  selected even when both scopes hold the title.

## Text templates

### Added

- **TUI:** `alt+x` (also `ctrl+p` → **Text templates…**) opens the text
  templates window: reusable multi-line texts — a PR description, a bug
  report — kept globally or for this repo. The window lists the titles (8
  rows, scrolling), the selected template's text and, under it, the variables
  it asks for. `enter` asks for each `<user:LABEL>` value and shows the
  rendered text; `y` copies it and closes the window. `n` adds and `e` edits
  (the title in the window, the text in `$EDITOR`), `d` deletes.
- **Tokens:** the branch-prefix ones (`<user:LABEL>`, `<date>`, `<date:FMT>`,
  `<seq:NAME:N>`, `<parent-branch>`, `<repo>`, `<random-*>`) plus `<branch>`,
  the current branch. Any other `<…>` (`<br>`, `<me@example.com>`) stays as
  written. A `<seq:…>` counter advances only when the rendered text is taken.
- **CLI:** `gg template list | show | render | add | edit | rm`. `render <id>
  --set label=value` prints the resolved text (`--peek` leaves the counters
  alone); `add --title … -F <file|->` reads the text from a file or stdin.
- **Web:** the same view in `gg web` — `alt+x`, ☰ → **text templates…** or
  the palette: list, text, variables, a fill dialog, the rendered text with
  **copy and close**, and add/edit in a text box.
## Links to a range of lines

### Added

- **A `gg://` link can name a range of lines.** Mark lines in the diff view
  (either side, single file or stacked), the file viewer or the View-file
  preview (`space`, move, `space`) and `L` / "Copy link to selected lines (N)"
  copies `gg://…/<path>[@<target>]:<a>-<b>` (`:old:<a>-<b>` on the old side).
  Opening the link — the `#` prompt, `gg open`, `gg session navigate` — marks
  the same lines on the same side again, cursor on the first, and the notice
  reads `opened <path>:<a>-<b>`. `L` keeps the selection, so enter can still
  copy the text. A stacked selection that reaches into a second file has no
  link.
- **`gg link text <link> [--json]`** (MCP `gg_link_text`) prints exactly the
  lines a line or range link names, from the version and side it names — how
  an agent turns a pasted link into the code the human marked. The old side
  of a renamed file is read at its old path; a file with no old side says so
  (`<path> has no text on the old side of <commit>`).
- `gg link <path>:<a>-<b>`; `gg link resolve --json` / `gg_link_resolve`
  report `end_line`; `gg session highlight add <link>` bands a range link's
  lines; `gg note add <range link>` writes a note covering the range.
- **A note about several lines marks them**: a bar in the gutter beside every
  line of its range, in the note's colour, above the note's box (hunk notes
  from agents included). No box, no bar: a note whose anchor line is gone
  from the view or folded away marks nothing.

### Changed

- **An uncommitted range link is strict.** It carries one fingerprint of the
  whole marked block (`:<a>-<b>~<fp>`), and gg never re-finds a range: if any
  marked line changed, or the block moved, every consumer refuses the link —
  `the link is no longer valid: lines <a>-<b> of <path> have changed since it
  was copied` (CLI exit 1). Single-line links keep following their text.
- The web page lands a range link on its first line and names the range on
  its op line; marking and copying ranges in the browser is a follow-up.

## A range review is one row of the commit that holds it

### Changed

- **A commit's Files view lists a range review as one row, not as loose
  files.** Notes written in a merge preview or a commit pair are all stored
  on the range's newest commit, mostly on files that commit does not change;
  its Files view used to list those files one by one under "Notes" (with a
  `(preview: …)` tag a narrow column dropped), and enter showed the note
  text without its code. Now the commit shows a **Range reviews** heading
  with one row per range — `feature → main  ◆ 3`, `8350e12..124d84b  ◆ 1`,
  counting every note of that range on the commit — and **enter opens the
  range the notes were written in, frozen at this commit**: a commit pair as
  its own two commits, a merge preview as where the commit left the target
  up to the commit, however far the branch moved since. Every file of the
  range is listed with its ◆ N and the notes sit on their lines; esc returns
  to the commit's files, the cursor on the row. A commit already merged into
  the preview's target has no range left: the status line says so. Notes
  written outside any range on a file the commit does not change keep their
  "Notes" row. `domain.NoteCounts` carries `ScopesByCommit` and
  `PlainByCommitPath` (replacing `PreviewsByCommitPath`);
  `domain.ScopeAtCommit` resolves a scope from the commit.
- **The web page lists a commit's range reviews too.** A commit's file list
  shows the same **Range reviews** rows above its files (after its Reviews);
  click or enter opens the range frozen at that commit — every file with its
  ◆ N, the notes on their lines — and esc returns to the commit, the cursor
  on the row. `/api/notes/counts` carries `scopes_by_commit`; the new
  `GET /api/scope-range?commit=&scope=` resolves one (only a scope the
  commit's own notes name) to the two commits the page opens as a pair
  landing. Before, the page could not reach those notes from the commit at
  all.

- **View all notes opens a review's note in its review.** A note written in
  a merge preview or a commit pair opened on the commit it is stored on —
  where it is no longer drawn, and which often does not change the file (the
  web answered "The commit does not change …", the TUI opened an empty
  diff). enter (TUI) or a click (web) now opens the file's diff over the
  range the note was written in, frozen at that commit, with the review's
  notes drawn and the cursor on the note; esc returns to the list. A range
  that can no longer be worked out falls back to the stored commit.
- **The web page lists a commit's "Notes" rows.** Plain notes on a file the
  commit does not change had no row to carry them in the web's commit view.
  They are now listed under a **Notes** heading (after Reviews and Range
  reviews, as in the TUI), ◆ N per path; a click or enter reads them in the
  notes window.
- **A preview or a pair shows the notes written in it, and no others.** The
  rule a review opened from a commit's Range reviews row already followed
  now holds for every scope: a saved merge preview or commit pair (the
  Previews tab, a pair link, `gg note list --preview`, MCP's preview reads)
  lists the notes written IN it — on whichever commit of the branch was its
  tip at the time, `outdated` when later commits changed the lines — and no
  longer the plain notes of the commits it covers, nor another review's.
  General notes are read where they were written: on their commit. A pull
  request's view is unchanged (its local notes carry no portable name).
  Notes written in a preview before 2026-10-01 carry no preview name and now
  read as their commit's notes. `PreviewNoteSet.scope`; skill v127.
- **A range review's notes show in the review, and only there.** Notes
  written in a merge preview (a branch review) or a commit pair no longer
  appear in the commit's own view: a file the commit changes is not badged
  ◆ N for them, and the commit's own diff of that file (single file and
  stacked) does not draw them — in the TUI and in the web page. They are the
  review's: counted on its **Range reviews** row and drawn when the review is
  opened from it. The opened review in turn shows **its own notes only** —
  not a plain note on a commit of the range, not another review's — so the
  per-file counts add up to the row's ◆ N, and a note written there joins the
  review. View all notes still opens a note where it is stored, with the
  range notes drawn. Notes written outside any range are unchanged. (A saved
  merge preview or commit pair opened from the Previews tab still gathers
  every note along its range.) `domain.PlainNotes`, `PreviewNoteSet.Only`;
  the web's `/api/notes` leaves range notes out unless `scoped=1`,
  `/api/notes/counts` carries `plain_by_commit_path`, `/api/pair/notes`
  takes `scope`. CLI and MCP reads are unchanged — an agent still sees
  every note at an address.
- **A commit holding a range review reads as reviewed: ✎.** In the TUI's
  Commits list and in the web page's commit list, a commit whose notes were
  written in a merge preview (a branch review) or a commit pair carries the
  ✎ an AI-reviewed commit has. In the TUI those notes are no longer counted
  again in the row's ◆ N — it counts the notes written outside any range
  (`NoteCounts.PlainCommitNotes`), so a tip that read `◆ 8` for one branch
  review now reads `✎`. The web row's tooltip says which kind of review it
  is (`reviewMarkTitle`). New e2e scenario `tui_range_review_marker` pins
  both forms with golden screens.

### Fixed

- **Opening a commit in the web page brings a folded file list back.** With
  the file list folded to its strip (the » control, remembered per machine),
  clicking a commit showed nothing but the strip. Opening a commit now
  unfolds the list (and stores that); only an opener that goes straight on
  to one file's diff — a steered link, the viewer's diff, View all notes —
  keeps the fold, since it exists to give the diff room.

## The TUI follows an agent's gg changes

### Fixed

- **TUI:** a `gg` command that changes git from inside a gg console (an
  agent's `gg branch create`, `gg worktree recycle`, `gg commit`, …) now
  refreshes the panels it touched in the TUI hosting that console — before,
  only a worktree claim did, and with the watchers off by default the
  Branches tab kept its old list. A status read is skipped when the change
  was in another worktree, and the notice says what changed.
- **TUI:** a worker started by an agent shows on the Branches tab at once
  (its session sub-row under the branch), not only on the Worktrees tab.

## Branches sub-row indent

### Fixed

- **TUI:** on the Branches tab a branch's review sub-row was drawn two
  columns deeper than its agent-session sub-row, so starting an agent made
  the review look like the session's child. Session and review sub-rows now
  share one column under the branch name.

## Console: ctrl+] twice

### Changed

- **TUI + web:** the step-out key (`ctrl+]`, or `[console] step_out_key`)
  pressed on an UNFOCUSED agent console now closes it, as `esc` does — so
  pressing it twice puts a focused console in the background. The session
  keeps running.

## gg prefix resolve

### Added

- **CLI:** `gg prefix resolve <id> [--set label=value]… [--parent <branch>]
  [--bump]` prints a branch prefix resolved exactly as the TUI's prefix
  picker does — `<user:…>` labels from `--set` (a missing one exits 2 naming
  the flag), `<date:…>`, `<repo>`, `<parent-branch>`, `<seq:…>`.
  Read-only unless `--bump`, which advances the prefix's `<seq>` counters
  once, as creating the branch in the TUI does. `--template <value>`
  resolves a raw template. An agent can now name a branch by the user's
  scheme. The using-gg skill is v121.

## Agent spawn follow-ups

### Fixed

- **Agent channel:** `agent_send` text is capped at 64 KiB and the
  `agent_start` note at 1 KiB; a send or kill to an id that names no
  session says "no session …" instead of "started by the user".
- **TUI:** quitting no longer waits a second for an agent's open channel
  stream.
- **Agent spawn:** a spawn's git calls run with ssh BatchMode, like the
  TUI's own, so an ssh prompt can never land on the TUI's raw terminal.
- **TUI:** a tool command approved before the repo's health probe landed
  is remembered for the repository, so `agent_start` sees the approval.
- **Worktrees:** a typo in `[agents] stale_after` no longer fails every
  recycle and worktree listing — it keeps only dirty worktrees from
  counting as stale, and `gg worktree list`/`claim` warn about it.
- **CLI:** `gg agent start` refuses `--prompt` together with
  `--prompt-file` (the file used to win silently); `gg agent` in a gg
  console that has no agent channel says so instead of "run this inside
  a gg console"; an error the channel answers with is reported as
  rejected, not "not reachable"; the `gg init --mcp` manual hint quotes a
  gg path with spaces.
- **Skill:** the worktree-picking and agent sections no longer split the
  command list; `gg agent list` works outside a console. The using-gg
  skill is v120.

## Overviews in the TUI: the deferred minors

### Changed

- **TUI overviews follow ctrl+w like any other text.** A table or code row
  wider than the window scrolls sideways by default (shift+←/→ pan, and tab
  pans to an anchor out of sight); ctrl+w switches to cut (an ellipsis; tab
  skips anchors past the cut) or wrapped (the row breaks onto more rows).
  Before, the row was cut and its anchors could not be reached.
- **Up to 100 open files per worktree** (was 20), in the TUI and gg web:
  overviews are never pushed out, so 20 of them used to leave room for about
  one of your own files. The using-gg skill is v123.

### Fixed

- **`gg session overview add|set`** with neither `--file` nor piped text no
  longer waits on the terminal: it says `give the text with --file or on
  stdin` (exit 2).
- **`gg session overview set|show|rm`** from another worktree are refused
  (`gg is showing worktree …`), as `add` was, in the TUI and gg web.
- **TUI overviews:** an anchor label over a line break shows its two words
  apart; checking an anchor's file no longer blocks the screen on a slow
  disk; a double click on an anchor whose first row was scrolled off no
  longer misses.

## Overviews in gg web: the last minors, round 2

### Fixed

- **gg web, browser Back:** a Back (or backspace) whose overview could not
  be fetched keeps the way back — the next one returns to the overview
  instead of leaving gg web. Back while an agent console sits over a file
  an anchor opened closes the console (the agent keeps running); the next
  Back returns to the overview.
- **gg web, anchors:** an anchor clicked while the same overview is
  re-opened no longer says `that anchor is no longer in the overview`.
- **gg web:** a close or background right after a failed open no longer
  leaves `gg session files` saying the file is shown; x in the open-files
  switcher on a file still loading in this tab no longer shows it once it
  loads.

## Overviews in gg web: the last minors

### Fixed

- **gg web, browser Back:** Back, Forward and another anchor no longer take
  two Backs to leave gg web; Back while the open-files switcher (or another
  popup) is over the file leaves both as they are; after a Back that could
  not fetch the open-files list, the next Back still comes back.
- **gg web:** pressing esc while a file is still loading (or a load that
  fails) no longer leaves `gg session files` saying that file is shown, and
  that correction can no longer overwrite the next file you open.
- **gg web, anchors:** a re-open of the overview during an anchor's re-check
  is no longer reported as "could not re-check"; an anchor the agent removed
  meanwhile says `that anchor is no longer in the overview` instead of
  nothing.

## Overviews in gg web: browser Back, large screens, follow-ups

### Added

- **gg web:** the browser's Back (its button, Alt+←, a mouse's back button)
  in a file an anchor opened returns to the overview, like backspace —
  before, it left gg web.
- **gg web:** an overview's text and reading column grow with a large
  window (12px up to ~1200px wide, at most 17px).

### Fixed

- **gg web:** an anchor whose re-check failed opens nothing and says so,
  instead of opening on the list from before the click.
- **gg web:** re-opening the overview on screen while it changes no longer
  lets an older reload's text land over the fresher one.
- **gg web:** the selected anchor is selected again when the agent removes
  it and adds it back.
- **gg web:** a tab that could not load an overview no longer counts as
  showing it in `gg session files`. The using-gg skill is v119.

## Agents start agents (orchestration stage 2)

### Added

- **An agent running in a gg console can start another agent.** The TUI now
  hosts an agent channel: an MCP server on loopback that only sessions gg
  started can use — each agent session gets `GG_MCP_URL` and its own
  `GG_SESSION_TOKEN` (checked on every request; it stops working when the
  session exits). Six tools: `agent_start` (a worker in a worktree, with a
  free-form task), `agent_list`, `agent_screen`, `agent_send`, `agent_kill`
  and `agent_task` (a worker reads its task). The worker starts the way
  Start agent starts one — same session command, a sub-row, a status line,
  no focus change — with `GG_PARENT_SESSION` set.
- **Allow-list and limits:** `[agents] spawn` names the session commands an
  agent may start and `[agents] max_spawned` (default 4) caps them; both are
  read from the GLOBAL config only. Each command must also have been approved
  once from Start agent. A worker may not start workers; `agent_send` and
  `agent_kill` reach only the agents you started.
- **Claims follow the work:** the overseer's worktree claim passes to the
  worker, and goes back to the overseer when the worker ends.
- **Session commands take a `<prompt>` slot** (Claude, Codex, Junie,
  Antigravity): empty on a manual start, a one-line "call agent_task" kick-off
  on a spawn. Settings → External tools offers the update to existing
  configs.
- **`gg mcp` inside a gg console forwards the agent tools**, and
  **`gg agent start|list|screen|send|kill|task`** are their CLI twins
  (`gg agent list` outside gg lists the running TUIs from their registry
  files). **`gg init --mcp`** registers gg's MCP server with Claude Code
  (`claude mcp add -s user`). The using-gg skill is v118.

## Links to uncommitted lines follow their text

### Added

- **A link to an uncommitted line carries a fingerprint of that line**:
  `gg://repo/path:33~9f2c41aa` (also `@staged` and `?view=content` links).
  The copy paths add it — `L`, the `.` menu's Copy link and Copy file link,
  the web's *copy gg link to this line* and its file viewer's *copy file
  link (line N)*, `gg link`. When the link is opened
  after the file has moved on, gg finds the text again: it lands on the line
  where the text is now and says `line 33 moved to 41` (or, when several
  lines match, `nearest of N matching lines`). When the text is gone it lands
  on the original line and says `line 33 has changed since this link was
  copied`. It never refuses. The note shows in the diff's notice box, on the
  web's op line, on stderr for `gg diff` / `gg note add` / `gg open` / `gg
  session navigate`, and in the steer reply.
- **`gg link resolve --json` and MCP `gg_link_resolve`** report `asked_line`,
  `anchor` (`same` | `moved` | `changed`) and `anchor_matches`; `line` is
  where the text is now.
- **`gg link --no-fingerprint`** prints the plain form.

### Fixed

- **A fingerprinted link pasted into `#` that names another checkout** kept
  its line but lost the note across the switch: the landing in the other
  checkout now says the line moved or changed, like any other landing.
- **A text file with a stray NUL byte past its first 8000 bytes** got
  fingerprinted links that always read "has changed": the resolver called
  the file binary where the diff calls it text. It now uses the diff's rule
  (a NUL in the first 8000 bytes), and its size cap too — a file over 10 MB
  is not scanned and gets no fingerprint.
- **gg web's file viewer** copied the plain `:N?view=content` form; its
  *copy file link (line N)* now carries the line's fingerprint while the
  viewer shows the file on disk (a commit's or a shelf's version of the line
  is not what the link names, so it stays plain there).

### Changed

- A blank line gets no fingerprint, and a commit, pair, preview or ref link
  never carries one (`~<fp>` on those is refused): they already name fixed
  content.
- A gg build older than this one refuses a fingerprinted link as malformed.
- gg web copies the plain form for a line that is not valid UTF-8 (the page
  never sees its real bytes).

## Line links: the landing pane, the web's other comparisons, the help line

### Changed

- **A link to an old-side line lands in the old pane.** Pasting a
  `:old:<line>` link (or `gg session navigate --old-line`) put the cursor on
  the right row but left it in the new pane; it now sits in the old one, in
  the single-file and the stacked view, so `L` right after copies the link
  that brought you there. A new-side landing brings it back.
- **gg web:** *copy gg link to this line* also works in a comparison
  addressed by its two sides (Compare with link…, a stored copy against a
  file), single-file and stacked: two commits give the pair link, otherwise
  the clicked side is linked as the version it shows — the working file,
  `@staged`, or that commit. A bookmark or shelf side has no link.
- **`?` help:** the `L` entry says it works in a comparison, on the side the
  cursor is on.

## A link to a line of any two-commit comparison

### Added

- **`L` (and the `.` menu's Copy link) in a comparison of two commits**
  copies a `gg://` link to the cursor line, in the single-file and the
  stacked view: `gg://<repo>/<path>@<a>..<b>:<line>`, or `:old:<line>` when
  the cursor is on the older side — a removed line included. Before, a
  comparison opened by hand had no link at all ("no gg link for this
  place"). No notes are turned on for it.
- **A comparison against the working tree or the index** (TUI) links each
  side as the version it shows: the working file, `@staged`, or the commit.
- **gg web:** right-click → *copy gg link to this line* in a two-commit
  comparison, single-file and stacked.

### Fixed

- **Copy link on a file row of a two-commit comparison** (TUI) copied the
  newer commit's own link (`path@<b>`, its parent → it) instead of the
  comparison's; it now copies `path@<a>..<b>`. gg web offered no link on
  that row and now offers the same one.

### Changed

- **A saved commit pair's old side keeps its line** (`:old:<line>`) instead
  of degrading to a link to the file. A merge preview is unchanged: its old
  side is the merge base, which no link names.
- **A copy made in the full-screen diff confirms in the diff's notice box**
  (it draws no status bar, so `L` and the copy rows used to confirm
  nowhere); a long link is cut in the middle, keeping its line.

## Agent docs: a failed overview reload keeps the older answer

### Fixed

- **gg web:** when an agent changes an overview twice quickly and the
  second reload fails, the first reload's answer now shows instead of being
  dropped — the overview no longer stays on its old text until it changes
  again. A late older answer still never overwrites a newer one.

## Agent consoles belong to their repository

### Changed

- **A console shows only the repository's own sessions.** Switching to a
  repository that does not own the shown agent or terminal closes its screen
  (the session keeps running; the status line says `ctrl+\` brings it back);
  switching between worktrees of the same repository keeps it.
- **`alt+a` / `alt+t` cycle this repository's sessions only**, and their
  footer hints show only when it has one.
- **`enter` on another repository's session in the `ctrl+\` popup** (or a
  live agent in its AI tasks tab) switches to that repository first, then
  opens the console; refused while another window still owns the screen.

## Agent docs: the last leftovers

### Fixed

- **Overviews are named by id and title everywhere.** The TUI's ctrl+] now
  says `overview f5 "Title" is in the background`, its closed-in-the-browser
  line carries the title, and `gg session files` prints an overview's
  quoted title instead of `overview-5.md`. The using-gg skill is v115.
- **gg web:** a late answer to an older overview refresh no longer
  overwrites a newer one; a repo switch no longer shows the old list's
  "closed … (20 files open)" line; eviction lines take the cap from the
  server; a web note's file is stat'ed before the tabs hear of it.

## Agent docs: the deferred minors

### Fixed

- **gg web, overviews:** a click on the backdrop leaves an overview (or a
  file with an agent's notes) as esc does — in the background, the tab's
  place kept. ctrl+] says `overview f5 "Title" is in the background`.
  Backspace whose list request fails says `back failed` and keeps the way
  back, instead of reading as "the overview was closed". A tab re-reads the
  overview it shows (re-checking up to 100 anchors) only when that overview
  or a note it points at changed, not on every note anywhere; a file deleted
  on disk shows as gone on the next anchor click or reopen.
- **gg web, open files:** when an agent's note or overview pushes a plain
  file out of the 20-file list, every tab says `closed <path> (20 files
  open)` — also when the TUI that hosts the page answered the agent. A note
  the page refuses no longer leaves its file in the list; two store passes
  no longer race to a stale pin.
- **`gg session files focus` on an overview** answers `focused overview f5
  "Title"` (TUI and web), not its internal file name.
- **`gg session --to`:** `-to web` before the verb and a repeated `--to`
  are refused (exit 2). `--` now ends a session verb's flags, so a file
  named `-x.go` can be named. The using-gg skill is v114.
- **TUI:** X on a file whose notes arrived while it was being re-read drops
  them from the store too, and the 20-file cap never pushes such a file
  out. Plain files and overviews draw ids from one counter in every model.

## Choose the TUI or the page for a session verb

### Added

- **`gg session <verb> --to tui|web`** picks which live session gets the
  command, even while the TUI and a gg web page both run (by default the TUI
  answers, and navigate, reload, focus, highlight and background opens reach
  the browser too). `gg session overview add
  --to web …` shows the tour in the browser and leaves the terminal where it
  is. A side that is not running says so (exit 1); `status` refuses `--to`.
  The using-gg skill is v113.

## Web: copy the worktree path

### Added

- **gg web's worktree path (top right) copies.** A double-click copies the
  whole path; a right-click opens a menu with **copy path** (plus **copy
  selection** when part of it is highlighted). The help overlay lists it.


## Overviews in gg web

### Added

- **An agent's overview shows in gg web.** `gg session overview add` now
  reaches a gg web page too: the viewer opens the overview as a document,
  `tab` / `shift+tab` select an anchor, `enter` or a single click opens it (a
  file at its line, a range tinted, a note's file at its box), `backspace` in
  that file comes back with the anchor selected, `r` copies the anchor's
  reference and `y` the text. A missing anchor is struck through and says
  why. The switcher lists an overview by its title; esc steps aside, x
  closes it.
- **One set of overviews when the TUI serves the page.** Overviews moved
  into the shared store (`internal/agentdocs`): the page lists the TUI's
  overviews under the TUI's ids, and closing one in either closes it in the
  other (`overview f7 was closed in the browser` in the terminal).
- **A standalone `gg web` answers `gg session overview add|set|list|show|rm`**
  itself when no TUI is running (with the TUI's reply text).

### Changed

- `gg session overview` no longer refuses with "overviews need a gg TUI"
  when only gg web is live. The using-gg skill is v112.

## Preview notes remember their preview

### Added

- **A note written in a merge preview (or a commit pair) remembers it.** The
  note is still stored on the tip, now with `preview = "<target>...<source>"`
  (`"<a7>..<b7>"` for a pair). The tip's Files view names it on the Notes
  row — `a.txt  ◆ 1  (preview: feature → main)` — and `gg note … --json`,
  MCP and the web carry `"preview"`. Stamped by `gg note add|apply
  --preview` (and a preview link), MCP, the TUI's note form and the web
  page (the server resolves the name and stamps only when the preview's tip
  is the note's commit) and `gg review --preview --notes`. A pull request's
  diff records none (its names are forge refs). The name is a label kept as
  written: renaming the branch later does not rewrite it. Notes written
  before this carry no name.
- **More golden screens:** the stash window and an untracked-including
  stash's files (`tui_stash`), a paused rebase and the conflict process
  (`tui_rebase_conflict`), the commit dialog and its result
  (`tui_commit_dialog`).

### Fixed

- **The Reflog tab counts a commit at once.** Commit, merge, rebase,
  fast-forward, cherry-pick, patch apply, remote-branch checkout, branch
  rename and version restore did not reload the reflog, and with
  auto-refresh off (the default) it stayed one entry behind.

## TUI golden-screen tests

### Added

- **e2e scenarios can drive the TUI and pin its screens.** A `[tui]` block
  presses keys in the real TUI (`tui.Headless`: the real model in a
  deterministic in-process loop, drawn through a virtual terminal) and
  compares each named step's screen with a committed golden file;
  `go test ./e2e -update` writes them. No tmux, no timing: a step settles
  when every command it started has finished, timers fire only when a step
  says `wait`, and an operation's question settles with its prompt on
  screen. First scenarios pin a commit with reviews and a line note (what
  `✎` and `◆ N` mark, no review stacked as a file) and the reading width.
- **`internal/clock`**: one freezable "now" for stored and drawn times, so
  a frozen test clock renders ages and dates identically on every run.
- **`gg --record` records alt keys** as `M-<key>` (they were comments).
- **More screens pinned:** a noted commit's Files view (`A  a.txt  ◆ 1`),
  the Branches review badge, and a review view's stack, whose Overview
  wraps in the centred 120-column reading column.

- **Shelves, merge previews and branch filters have golden screens:** G's
  quick-switcher and a shelved commit's files (`tui_shelves`), a saved
  merge preview's row and its files with the notes gathered along the branch
  (`tui_merge_preview`), and alt+1/alt+2 hiding and show-only on the Branches
  panel with the checked-out branch exempt (`tui_branch_filter`).

- **A commit's Files view lists the notes its ◆ N counts on files it does
  not change**, under a **Notes** heading (`a.txt  ◆ 1`). A note written in
  a merge preview is stored on the branch's tip, so the tip commit counted
  it while its Files view showed nothing; enter on the row reads the notes.

### Fixed

- **`gg shelf commit HEAD` records the commit, not the word "HEAD".** The
  entry showed as `commit / commit` and its id held `HEAD`; it named another
  commit as soon as HEAD moved. Any rev is now resolved to its sha first;
  an ambiguous short sha says so (it read "unknown commit").
- **Shelf entries made in the same instant list newest first** (the stable
  sort kept them oldest first).
- **`gg --record` keeps alt+<** (it took the `<` key for its `<...>`
  diagnostic and dropped it).
- **The raw-timer guard allow-lists lines, not files**: a second wall-clock
  timer in console.go or headless.go is caught.
- **A mistyped chord fails the step.** `C-xyz` used to be pressed as the
  letters `C`, `-`, `x`, … ; any `C-`/`M-` token is now a chord or an error.
- **`go test ./e2e -update` is refused on Windows**, where screens show
  Windows paths and goldens are never compared.

## Agent notes in gg web

### Added

- **An agent's temporary notes show in gg web.** `gg session note add` now
  reaches a gg web page too: the file viewer draws each note in a box under
  its last line, marks the lines it covers, and offers `d` (dismiss), `r`
  (copy the `gg note t<n> <path>:<lines>` reference), `}` / `{` (next /
  previous note, then the next file with notes) and **dismiss** / **copy
  reference** buttons; the switcher's row says `· N notes`. A noted file is
  pinned in the page's list (never pushed out at 20 files) and esc sends it
  to the background; x closes it and drops its notes.
- **One set of notes when the TUI serves the page.** The notes live in a new
  process-wide store (`internal/agentdocs`) that the TUI and the page it
  hosts share: same ids, a dismiss in either is gone from the other, and a
  note follows its lines whichever side reads the changed file first.
- **A standalone `gg web` answers `gg session note add|list|show|rm|clear`**
  itself when no TUI is running (with the TUI's reply text).

### Changed

- `gg session note` no longer refuses with "temporary notes need a gg TUI"
  when only gg web is live. Skill `using-gg` v111.

## Worktree inventory for agents

### Added

- **An agent can find a worktree to work in.** `gg worktree list --json`
  reports every worktree's facts — uncommitted changes and when they were
  last touched, a claim, agent sessions, an open gg TUI, a reserve, a paused
  merge/rebase, a git lock — with a `free` verdict and `blocked_by` reasons;
  `--free` keeps the free ones, clean first, then stale-dirty by oldest
  change, and says which `--on-dirty` a recycle needs.
- **Claims.** `gg worktree claim [--note <url>] <path>` lets an agent running
  inside gg take a free worktree atomically (of two racing agents exactly one
  wins); `gg worktree release` gives it back, and a claim ends by itself when
  its agent session ends — a crashed TUI's claims die with it (a reused pid
  is told apart by its start time), a merely stalled one keeps them. A
  claim records the host that wrote it, so a WSL gg never sweeps a Windows
  gg's claim on a shared repo (or the reverse). Re-claiming a worktree you
  hold succeeds.
- **Reserves.** `gg worktree reserve|unreserve <path>` (or the TUI Worktrees
  `.` menu) keeps a worktree away from agents (`[agents] reserved`, repo
  config only). New `[agents] stale_after` (default `14d`) and `allow_main`.
- **TUI.** ⚑ `<agent>` marks a claimed Worktrees row and ⊘ a reserved one;
  the bottom bar shows who claimed it, since when, and the note; the `.` menu
  reserves, unreserves and releases a claim (asking first). The recycle
  picker shows the same marks.

### Changed

- **Recycle asks before taking a worktree in use.** Recycling a worktree
  that another agent claimed, that is reserved, that has a running agent
  session or a gg TUI open, or that is the main checkout raises one
  `recycle.blocked` question (recycle anyway / abort) — the TUI's decision
  modal, `gg worktree recycle --force` in a pipeline. It replaces the TUI's
  own "agent session running" confirm. One set of worktree guards answers
  this for the inventory, claims and recycle alike.
- A CLI pipeline that hits a decision now prints the question with the
  decision id, so an agent learns why it was refused.
- Agent sessions get a machine-unique `GG_SESSION_ID`
  (`<pid>-<start>/<id>`), and each TUI publishes its sessions to
  `<state>/gg/sessions/` so other gg processes can see them.

## Web switch-repo table groups by project

### Added

- **`ctrl+g` groups gg web's switch-repo table by project**, as the TUI's `R`
  switcher does: a checkout with its linked worktrees (shared git common dir)
  plus clones of the same remote, under the project's name, the rows beneath
  it with a blank name. A hint line under the table shows the key, clickable,
  and whether the table is grouped. The choice is remembered in the web's own
  layout state (`repo_grouped`), independent of the TUI's. The server decides
  the projects — the grouping logic moved into the `repos` package, so both
  frontends share one implementation; `/api/repos` groups by remote name at
  once and `/api/repos/details` adds the common dirs as the probes land.

### Changed

- **The switch-repo table leads with the name**, then the branch (name ·
  branch · slow-fs · path · last opened), so a group's project name heads
  its rows.

## Repo switcher groups worktrees without a remote

### Fixed

- **The `R` switcher's `ctrl+g` grouping now joins a checkout with its linked
  worktrees even when the repository has no remote.** Grouping went by the
  remote repository name alone, so a local-only repository's worktrees were
  scattered through the list as separate rows. A project is now also every
  checkout sharing one git common dir (read from each entry's `.git` file —
  no git call — by the same background probe that marks slow filesystems);
  the remote name still joins separate clones. A group with no remote is named
  after its main checkout's directory. Worktrees created from Windows on a
  disk WSL shares (`gitdir: T:/…`) are followed through their `/mnt/t/…`
  spelling, and the other way round.

### Changed

- **The switcher's `ctrl+g` grouping is remembered across sessions** (it
  was forgotten when gg quit). It is machine-local UX memory beside the
  diff view's stacked mode, and the flat list is still the default for a
  new machine.

## Overview documents

### Added

- **An agent can walk you through several files.** `gg session overview add
  --title "…" [--file <md>] [--background]` (text on stdin by default) shows a
  markdown overview that lives only in the running TUI. Its links are anchors
  — a file, `path:N`, a range `path:N-M`, or one of the agent's temporary notes
  (`note:t7`). `tab` / `shift+tab` select the next / previous anchor, `enter`
  or a double click opens it (the file at that line, a range selected), and
  `backspace` in that file returns to the overview on the same anchor; the
  file stays open in the background. `r` copies a reference to the anchor,
  `y` the text. `set` replaces the text (the selection stays when its
  destination survives), `list` / `show` / `rm` manage them; `add` and `set`
  name the anchors that do not resolve. Limits: 64 KiB, 100 anchors, 20
  overviews per worktree. The `using-gg` skill (v107) teaches the verbs.
- `markdown.ParseWith` keeps link destinations a caller accepts as anchors;
  `steer.MaxCommandBytes` rose to 512 KiB for an overview's text; `gg session
  files --json` rows carry a `title`, and overviews show the `overview` source.

### Changed

- **Every full-screen viewer shows a message on its title line.** The viewer
  covers the status bar, so a missing anchor, a copy or a dismissed note used
  to leave no trace; the message now sits right-aligned on the title line
  until the next key (an op's "working…" message stays in the status bar).
- Landing on a line where an agent's note starts brings the note's box into
  view.

## Cycle agents and terminals by last use

### Added

- **`alt+a` / `alt+t` cycle the running agent sessions / terminals** by last
  use, like alt-tab. The first press docks the most recently used one in the
  Commits column unfocused; each further press shows the one used before it
  (wrapping, exited ones skipped, `N of M` on the status line). `enter`
  focuses the shown one and makes it the most recent. "Used" means focused in
  the TUI or typed into (TUI or web). Inside a focused console the keys go to its
  program. The footer shows `[alt+a] last agent` / `[alt+t] last terminal`
  while one of each runs. (Not `ctrl+a`: a common tmux prefix, gg never sees
  it.)

## Open-file notes

### Added

- **An agent can explain itself on the code.** `gg session note add
  <path>:<start>[-<end>] --summary "…" [--rationale "…"]` puts a temporary
  remark on the lines of a file open in the TUI (opening it in the
  background when it is not). The remark is drawn in a box under its lines —
  the diff view's note box — and the covered lines carry a `│` mark.
  `gg session note list|show|rm|clear` are the agent's other verbs;
  `gg session files` reports each file's note count.
- **Reading them.** `}` / `{` step to the next / previous note, then on to
  the next open file that has notes; `d` dismisses the note under the cursor;
  `r` copies a reference (`gg note t7 <path>:<lines>`) to paste back to the
  agent; `enter` opens the whole note in its own window (a note taller than
  half the window is cut in place). The same actions are in the `.` menu, and the ctrl+\ Open files tab
  shows a count per file.
- **They are temporary.** The notes live in the running TUI only: they follow
  their lines when the file changes on disk (edited lines mark a note
  `outdated`; it recovers when the text returns), and closing the file (X)
  drops them. A file that carries notes stays open on esc and is never pushed
  out by the 20-file cap. Nothing is written to the review-notes store.
- Skill `using-gg` v106 teaches the verbs and the walkthrough.
## Docked agent console keeps out of commit jumps

### Fixed

- **Enter on a branch no longer focuses a docked agent console.** Enter on a
  Branches row jumps the Commits cursor to the branch's tip and focuses the
  Commits column — which a docked console occupies, so the agent window took
  the keyboard and the next enter typed into it. While a console is docked
  the jump now moves the cursor only and focus stays where it was; the row is
  selected when the console closes. The same holds for every other jump into
  the Commits feed (a tag's enter and Solo, `ctrl+f` deep search, Commits
  touching this, `gg session focus commits`). Enter on a session sub-row is
  still the way into the console.

## Repo switcher: group by project, copy path

### Added

- **`ctrl+g` groups the repo switcher (`R`) by project.** The most recently
  opened checkout of each project leads, named after the project, and the
  project's other checkouts and worktrees move up under it with a blank name
  column; the next project left in the list starts the next group. A project
  with a single row keeps its directory name, as in the flat list. So the
  project you last switched to — or whose worktree you last switched to — is
  on top. A project is the remote repository name gg already stores, so
  grouping costs no git call; an entry with no remote stays a row of its own.
  Typing filters first and groups what is left. The flat list stays the
  default; the choice is remembered for the session.
- **`ctrl+p` copies the selected repository's absolute path** from the
  switcher, which stays open (every plain key there is a filter character).

## Cached git PATH lookup

### Changed

- **git's PATH lookup is cached per PATH** (`gitexec.resolveBinary`), so
  a git invocation no longer stats every PATH directory. The cached path is
  dropped when PATH changes; a missing git still fails exactly as before.

## test.sh failure reports

### Fixed

- **`./test.sh` names what failed.** A failing package printed its whole
  captured output — thousands of passing-test lines, each garbled with a
  `","OutputType":"frame` tail from newer `go test -json` — so the failing
  test scrolled out of view. It now prints only the failing tests' output
  (named, in failure order), then any test cut off mid-run (a panic, the
  timeout) and the package-level output.

## Versioned external-tool templates

### Added

- **gg offers newer tool templates for commands it once wrote into your
  config.** Blocks the Settings wizard (and first-run auto-configure) writes
  now carry a stamp — `template_version`, `agent_range`, and a normalised
  `fingerprint` (spaces, blank lines and comments don't count as edits).
  When the catalog ships a newer template, gg shows a notice, marks the row
  **(update available — u)** in Settings → External tools, and lists it in
  the web page's external-tools overlay. The review shows the reason and
  the new block's full text: **take new** rewrites just that block in place
  (global or repo file), **keep mine** stops offering that exact update,
  **edit** opens the config. Nothing is written without an answer. Blocks
  written before this release are offered the current template too.
- **Templates can depend on the agent's own version.** A catalog entry can
  have variants for ranges of the agent's version (`>=2.1`, `>=1.8 <2.1`);
  gg reads `<agent> --version` in the background (3 s cap, cached per
  binary) and offers the variant that fits. An agent outside every range
  gets a notice; its block keeps running unchanged.

### Fixed

- **A tool block written before a catalog change is no longer stuck with
  the old settings.** E.g. "Claude — resolve & complete (yolo, headless)"
  written while it was web-only never appeared in the TUI conflict menu;
  it is now offered the current template (`frontends = ["tui", "web"]`).
- **Rewriting a tool block can no longer touch anything else in the file.**
  gg's config writers read TOML strings properly (a hand-written block may
  close its `'''` on a content line, indent it, or add a comment; headers may
  be spaced or commented), refuse a write that would change anything outside
  the block, rewrite the effective block when a key appears twice, and hold
  the config's file lock — the TUI and the web page it hosts no longer
  overwrite each other's answer. The same applies to the review-command
  migration.

## Reading width for free text

### Added

- **`[ui] reading_width` (default 120): free text reads in a centred
  column.** The review overview and its other notes, AI task results and
  prose reviews, PR descriptions and comments, the commit message view,
  the error viewer and shelf-entry notes lay their text in a column at
  most that wide, left-aligned inside it and centred in the popup. A
  fullscreen (`ctrl+t`) popup keeps its frame; only the text stops
  running across the whole screen. Code, diffs, blame, file trees and the
  help popups keep the full width; a code or table line in markdown is
  cut at the column (`ctrl+w` scrolls it).
- **The stacked diff's Overview reads in the same column.** A review's
  overview section (and a shelved set's note) at the top of the stacked
  diff wraps at `reading_width` and is centred, instead of running the
  whole screen.
- **View all notes wraps a note instead of cutting it.** A long summary
  continues under the NOTE column, and the table sits in the same centred
  column; the bottom bar still spells out a WHO or WHERE its cell cut.
## Note badges in the TUI

### Fixed

- **A commit's Files view badges the files that carry notes.** A file
  noted at that commit shows the same trailing `◆ N` the Commits row
  does (as the web's commit file list already did); a review tree keeps
  its own badges.
- **The `◆` glyph no longer eats the note count.** Badges read `◆ N`:
  `◆` is East-Asian-ambiguous and many fonts draw it wider than its one
  cell, over a digit glued to it (Commits, Files, Branches, previews,
  shelves, the review view).
- **A commit's review is no longer a "file" in its diff.** Opening a file
  of a reviewed commit stacked the review's raw text first, as an
  all-added `@notes/review-….md`, and `N`/`P` stepped onto it. The
  `@notes/` row opens the review view and nothing else.
- **A commit's `◆ N` no longer counts its AI review.** The review has its
  own `✎` marker; `◆ N` counts the notes a diff can show, so a reviewed
  commit with no line notes is no longer badged with a note you cannot
  find.
- **A finished AI review shows up at once in Commits and Branches.** Its
  review marker and the branch's `◆ N` used to wait for an unrelated
  refresh; the saved review now reloads the note counts, whether or not
  its viewer opens.

## Switch repositories from the TUI-hosted web page

### Changed

- **The web page a TUI serves can switch repositories again, and the
  terminal switches with it.** Palette `switch repo…`/`open repo (path)…`,
  the ☰ Repositories entry, a worktree's `switch here` and the locks'
  `go to worktree` are back on the hosted page. The page resolves and
  preflights the target, then asks the TUI to switch; the TUI re-roots
  (status "switched from the web page") and the page follows it — one
  switch point, so the shell's `cd` on exit, the MRU and the steering
  inbox behave as for a terminal switch. While the TUI is busy (an
  operation, a decision, a popup, typing) the page shows "the terminal is
  busy: …" and nothing moves. A TUI switch still moves the page.
- **A switch from the web page veils it until the new repo loads.** A
  "switching to <name>…" overlay with a spinner covers the page from the
  request to the reload (keys are swallowed meanwhile); a refused or failed
  switch takes it down and shows the reason. Standalone `gg web` gets it too.
  A switch made in the TUI veils every open tab the same way and reloads it
  onto the new repo (the server says `switched` before ending the tabs'
  streams; a tab that missed it notices the new worktree on its reconnect's
  hello).

## Text popups scroll on the first key press

### Fixed

- **The review Overview, the pull-request hub and the Last error / Full
  message viewer scroll on every ↑/↓.** These popups have no row cursor, yet
  ↓ still moved an invisible one: the text only started to move once it
  passed the middle of the box, and at the end ↑ had to walk it back before
  the text moved again. They are now pagers — every ↓/↑ scrolls one display
  line (a wrapped paragraph line by line), ↓ stops at the last screenful, and
  the `N/M` counter in the hint counts display lines.

## Images in the TUI's stacked diff and file history

### Fixed

- **An image file in the stacked diff (`S`) shows its pair** — a small
  side-by-side thumbnail (one image alone for an added, deleted or untracked
  file), at most 12 rows, instead of `(binary file)`; the cursor passes over
  it, and the layout keys stay the single-file view's. The file history's
  diff pane draws an image pair too.

## Shelf entry notes in View all notes

### Fixed
- **View all notes** (TUI and `gg web`) now lists a shelf entry's own notes —
  a recycled worktree's "deleted …" / "renamed …" — right under the entry,
  before its files. They were counted in the header but never shown. `enter`
  (or a click in the web) reads the note in the read-only note window; `esc`
  comes back to the list. `GET /api/notes/overview` carries them as each
  shelf's `entry` list.

## Branch-version links: web drift copy, versions `.` menu, `gg link --version`

### Added

- **`gg web` drift panel: copy preview link.** Beside **dismiss**, when the
  compared version records a preview, the button copies its link
  (`gg://<repo>@<base>..<ours>?version=<id>`) into the link history; the
  panel stays open (the TUI notice's **Copy preview link**).
- **`.` on a Branch versions row** opens the action menu: Open preview,
  Restore version…, Delete version…, Copy commit sha and — on a row that
  records a preview — Copy link; each runs what its key does and the popup
  stays. The key hint shows `[.] menu`.
- **`gg link --version <branch> <id|latest>`** prints one version's preview
  link (the line `gg versions` prints under its row) and records it in
  `gg links`; a one-branch record has none (exit 1).

## Image diffs in the browser

### Added

- **`gg web` draws image diffs.** A diff of a PNG/JPEG/GIF pair shows the
  images instead of `binary file`, in the TUI's three layouts: `w` (or the
  chips) cycles side by side → stacked → one at a time, where `tab` or a
  click flips old ↔ new. Full-resolution bytes, fitted to the pane and never
  enlarged; an added or deleted image shows alone with no `old:`/`new:`
  marker. The stacked view (`S`) and the file-history overlay show each pair
  small, side by side. On a text diff `w` still cycles long lines.
- **`/api/diff` and `/api/entry-diff` name a pair's image sides** (`images`:
  format, original pixels, bytes) and serve a side's bytes at the same URL
  with `&img=old|new` (`image/<kind>`, nosniff, no-store; 404 for a side
  that is no image) — every diff source, one route.

## A backgrounded file stays open on esc

### Changed

- **TUI: esc on a file that has been in the background sends it back
  there.** Once a file was sent to the background (`ctrl+]`, the `.`
  menu's Send to background, or `ctrl+]` in the F window), esc in its
  full-screen viewer or the files view's preview backgrounds it again
  instead of closing it — every time, until it is closed. `X` closes it
  for good (the viewer and the preview; `x` in the `ctrl+\` Open files
  tab still does too). The hint line reads `[esc] background  [X] close`
  for such a file. A file never backgrounded closes on esc as before
  (`X` closes it too).

## Headless conflict resolution with Claude Code and Junie in the TUI

### Added

- **Headless resolve rows for Claude Code and Junie.** The conflict
  window's `t` picker can now run either agent in the background (gg keeps
  its TUI up with the "Running … [esc] cancel" box) instead of handing over
  the terminal:
  - `Claude (yolo, headless)` / `Junie (headless)` resolve and stage the
    conflicts, leaving the operation paused for you to continue;
  - `Claude — resolve & complete (yolo, headless)` (previously web-only)
    and the new `Junie — resolve & complete (headless)` also drive the
    `--continue` rounds and open their overview in the report viewer.

  All four are live-verified against a paused merge and a multi-round
  rebase. Add them from Settings → External tools… (the complete rows are
  unchecked by default). If you already added the Claude headless complete
  row, its saved block is still tagged `frontends = ["web"]`: delete that
  block and re-run the wizard to get it in the TUI.

### Changed

- Junie's `--task` mode turned out to approve its own edits and git
  commands without `--brave`, so the "Junie has no headless variant" rule
  is gone. An unauthenticated Junie still exits 0 after printing "Cannot
  find authorization" — the conflicts simply remain.

## The ctrl+\ popup gets its own Open files tab

### Changed

- **TUI `ctrl+\`: three tabs — Agents · AI tasks · Open files** (the web
  switcher's order). The former "Agents & files" tab split in two: Agents
  lists only the agent sessions, Open files only this worktree's open
  files (enter brings one back, x closes it, an empty tab says so). `tab`
  steps forward, `shift+tab` back, and Agents and Open files each keep
  their own cursor. With no sessions but open files the popup opens on
  Open files; quit mode has no Open files tab.

## Step between a review's noted files in the browser

### Added

- **`gg web`: `,` / `.` on a review's file list** move the cursor to the
  previous / next file the review places notes on (the TUI review view's
  `p` / `n`), from the ≡ Overview too; at the first / last noted file it
  stays. Inside a diff `,` / `.` still step changes.

## Reviewed commits are marked; review sub-rows fit the Branches tab

### Added

- **✎ on reviewed commits.** The Commits list marks a commit that has a
  stored AI review with `✎` in its own cell after the tip markers
  (`↓²✎ *main …`), read from the note counts the list already holds — no
  read per row. `gg web`'s commit rows carry the same `✎`.

### Changed

- A branch's review sub-row drops the year when the review is from the
  current year — `└ Review: 09-28 23:37 Claude Code` — so it fits the
  Branches tab at its default width (TUI and `gg web`); an older review
  keeps its full date.

## View all notes in the browser

### Added

- **`gg web`: view all notes…** (command palette, `ctrl+k`): the TUI's View
  all notes popup — every note this checkout can see as one tree (working
  tree unstaged / staged / untracked, commits newest first with their AI
  reviews, shelf entries → directory → file → note) with STATUS / WHO /
  WHERE / WHEN / NOTE columns. Type to filter, `←`/`→` fold, `enter` or a
  click on a note opens its diff and lands on it, on a review the review
  view; `esc` out of either returns to the list, filter and cursor kept.
  `ctrl+d` deletes the thread or review under the cursor after asking. Served
  by `GET /api/notes/overview` (one `domain.NotesOverview` read).

## Shelf-entry notes in the browser's file list

### Fixed

- **`gg web`: a shelved entry's files show `-` in the status column**, so
  their names line up with the Notes rows above them (a frozen member has
  no change letter of its own).
- **`gg web`: the note popup fits its content** (up to 92% of the window)
  and wraps long lines instead of scrolling sideways. Firefox's overlay
  scrollbar painted over the last line.

### Added

- **`gg web`: a shelved set's notes lead its file list.** Opening a shelf
  entry that carries notes (◆N — a recycled worktree's deletions and
  renames) lists them under a **Notes** heading above the frozen files, one
  `└ <date> <summary>` row each, as the TUI does. The summary is cut in its
  middle with the `(branch)` group kept whole; the full text is the row's
  tooltip. Clicking a row opens that one note. The stacked view opens with
  each note as a prose block above the first file.

## Reviews in the browser

### Added

- **`gg web`: stored AI reviews.** A commit's reviews head its file list
  under **Reviews** (`└ 2026-09-29 14:05 Claude`), and a branch's reviews of
  its current tip sit under its row (`└ Review: <date> <agent>`). Clicking
  one opens the review view: **≡ Overview** in the diff pane (the rendered
  summary, meta, the notes it could not place on a line, copy — a centred
  column; with the stacked view on, it tops the stack above the files), then the
  reviewed files with ◆N and each file's one-line summary; the diffs show
  only the review's notes, read-only (`c` refuses). A range review lists its
  range's files. esc returns to the commit it was opened from with the
  review row selected. Right-click a review row or the Overview →
  **Delete review** (confirm; esc cancels).

## Recycle a worktree from the browser

### Added

- **`gg web`: recycle a worktree.** Right-click a branch that no worktree
  has checked out → **recycle a worktree…** turns the menu into a picker of
  the other worktrees (path cut in the middle, the branch each has now; a
  worktree with a running agent session asks first). A dirty target brings
  up the usual commit / shelve / discard / abort prompt. The same row on a
  **remote** branch asks for the local name first (pre-filled), then checks
  the remote branch out under it and recycles onto it; a diverged local
  branch fails — rerun with another name. The server resolves the worktree,
  branch and remote ref against its own lists before anything runs.

## Recycle a worktree onto a remote branch

### Added

- **Recycle a worktree from the Remotes tab.** `.` on a remote branch
  (`origin/foo`) offers **Recycle a worktree** whenever its local branch is
  not checked out anywhere. The op checks the remote branch out first, the
  way `c` does: it creates `foo` tracking `origin/foo`, or fast-forwards an
  existing `foo`. Then it recycles the picked worktree onto `foo` (commit /
  shelve / discard / abort for a dirty target, as before). A diverged `foo`
  refuses with the target untouched and offers **check out as different
  name…**; that name prompt then recycles onto the new branch. Aborting at
  the dirty prompt keeps the checked-out branch.
  The summary names the remote before the worktree path
  (`recycled a → foo from origin/foo in <path>`), so the status bar's end
  cut drops the path, not the remote.
- **`gg worktree recycle <path> origin/foo`** does the same from the CLI:
  a local branch of that name wins, otherwise a remote-tracking branch is
  checked out first as `foo` (or `--as <name>`). A diverged branch fails
  with a hint to retry with `--as`.

## Shelf-entry notes in the shelved set's file list

### Added

- **A shelved set lists its notes above its files.** Browsing a shelved set
  or commit (`G` → enter) shows the entry's own notes under a **Notes**
  heading, one `└ <date> <summary>` row each — the way a commit's AI reviews
  read above its files. `enter` on a row opens that note (the same read-only,
  fit-width viewer as `n` in the switcher; esc returns to the list). A note
  row is not a file: blame, history, copy path, bookmark and restore pass it
  by. The stacked view carries each note as a prose block above the files,
  labelled with its summary, like a review's overview. A narrow list keeps
  the row's date, cuts the summary's path in its middle and keeps its
  `(branch)` group whole — or, with no room for the group, the worktree's
  name.

## Links to branch versions

### Added

- **Copy a link to a recorded branch version.** A version's preview — what
  `enter` opens in Branch versions — has a link:
  `gg://<repo>@<base>..<ours>?version=<unix>-<op>`. `L` in the versions popup
  and *Copy preview link* on the drift notice copy it (the notice stays
  open); `gg versions <branch>` prints it under each two-branch row, the
  CLI's post-operation drift report names it, and the web versions row menu
  offers *copy gg link*. Opening the link lands on the pair's diff and
  reveals the Branch versions popup (web: layer) on that row — by id,
  tie-broken by the pair (a pull records two branches under one id), else
  by the pair; a deleted record degrades to the plain diff and a notice.
  Machine-local: version refs are never pushed. The versions popup now
  sizes to its key hint instead of cutting it.

### Fixed

- **A version link's lookup that never returns is no longer silent.** The
  TUI's `?version=` reveal gives up after 5 s with *version lookup timed
  out; the link still landed* instead of leaving the diff open with no
  word, and a failed read (a git error) says *could not look up version …*
  rather than claiming the version is not recorded here.

## Recycle a worktree: shelve the target's work

### Added

- **`shelve` answer when the recycled worktree is dirty.** Next to `commit`,
  `discard` and `abort`: gg stages everything there (untracked files too),
  stores it as ONE shelf file set named `WIP on <leaving branch>`, then
  cleans the worktree and switches. Nothing is discarded unless the set is
  stored. CLI: `gg worktree recycle --on-dirty=shelve <path> <branch>`.
- **Notes on a whole shelf entry.** A set holds file contents only, so what
  it cannot carry — deleted files, the old side of a rename — is written to
  a note on the entry (when every change was a deletion the set holds one
  empty `delete.me` placeholder, and the note says so). gg writes these
  notes; users read them: the `G` shelf switcher marks such rows `◆N` and
  `n` opens the note, `gg web`'s shelf rows carry the same badge with a
  "view note" menu row, and `gg note list --shelf <id>` prints it. A shelf
  entry's notes are removed with the entry and never expire before it.

## Notice dialog follows its content

### Fixed

- **The `!` notice dialog cut its text and maximized to an empty screen.**
  The open notice's title was never wrapped, so a drift notice ("`<branch>`'s
  change set may have drifted…") lost its tail to `…`; a flagged path that
  did not fit was word-wrapped, which dropped the indent, stranded the
  status letter on its own line and chunked the path mid-name; and the box
  was a fixed 96 columns however wide the terminal, while `ctrl+t` jumped
  straight to the whole terminal even when the content needed two thirds of
  it. Now the title wraps like the detail prose, a path row keeps its
  indent and lead-in and is middle-elided so the file name survives, and the
  width follows the content: the usual box for short notices, up to three
  quarters of the terminal by default for long ones, and `ctrl+t` grows the
  box only as far as the widest line needs (never narrower than the normal
  box; the row cap still lifts). `popupFitWidth` (`popup_max.go`) is the
  shared rule for any content-fit popup.

## The TUI serves its own web page — the browser and the terminal share agent sessions

### Added

- **Open in browser** (command palette, `ctrl+p`): the TUI serves the gg web
  page from its own process and opens the browser on it. The page shows the
  TERMINAL's agent sessions (`ctrl+\` → Agents, `enter` → a live console) —
  `gg web` as a separate process could never see them, because a session is
  process memory. A second use reopens the browser; the URL sits in the
  status line and under Settings (`,`) → **Web page**.
- `[web] serve = true` serves at TUI startup (browser not opened);
  `[web] addr = "127.0.0.1:7777"` fixes the address (default: a random
  loopback port per run). The launch flags `gg --web` and
  `gg --web-addr <host:port>` do the same for one run (flag > config).
  Settings → **Web page** toggles the setting and edits the address.
- `gg open --web <link>` with a TUI live in that checkout and no page asks
  the TUI to serve (a new `serve` inbox command answered with the URL), then
  sends the link to that page — no second server beside a live TUI. A TUI
  that does not answer within the steer wait is reported (exit 1).

### Changed

- The hosted page follows the TUI's repository: a repo or worktree switch in
  the terminal re-roots the page (tabs reconnect on the new repo). The page
  hides its own switching while hosted (palette **switch repo…** / **open
  repo (path)…**, ☰ → repositories, a worktree row's **switch here**, the
  locks bar's **go to worktree**), and `POST /api/reroot` answers 409. A
  TUI-hosted page refuses to start over another live page's `web.json`
  (status line names its URL) instead of stealing the presence. Standalone
  `gg web` is unchanged.
- Quitting the TUI ends the page: open tabs get the shutdown message and
  paint their server-down veil. No new quit prompt.
- Change signals are fanned out: `agentsession.Broadcaster` gives every
  subscriber (the TUI's consoles and list, the web's streams and list
  watcher, the task tracker) its own coalescing wakeup. The old one-slot
  `Changed()` channels — which let two readers in one process steal each
  other's signals — are gone, and the web console's one-second removal poll
  went with them (removal now rides the manager signal).
## Shelve several marked files as ONE set

### Fixed

- **`.` → Add to shelf on the Files/Staged tab with `m`-marked files** shelved
  only the cursor row. Now **Add N marked files to shelf…** asks for a name
  (pre-filled `WIP on <branch>`, like a stash) and freezes every marked file
  shown in that panel into **one shelf entry** — a file SET, the same tar
  shape as a shelved commit — so related files stay together instead of
  scattering into N rows. In the shelf switcher the set behaves like a
  shelved commit: enter browses its files against the working tree, the
  files view's Copy to working dir restores one, `t` copies them all to a
  temp dir; `a` (cherry-pick) and the sha-based compares are refused, since
  nothing in git stands behind the bytes. One marked file away from the
  cursor stays a plain file entry (**Add the marked file to shelf**). The
  shelved files are unmarked once the entry lands (like stashed ones); a
  failed shelving keeps them marked. A diff, viewer, blame or history layer keeps
  shelving its own single file even while marks exist underneath. Shelving is
  atomic: one unreadable file (a deleted row) fails the whole set naming the
  path.
- New shelf kind `files` (`model.ShelfKindFiles`, `ShelfEntry.IsArchive`,
  `shelf.Store.PutFiles`, `domain.ShelfAddFiles`): member-wise reads, restore,
  export and the `gg://` shelf endpoint accept it alongside commit entries in
  the CLI, MCP (`kind: "files"`) and web (◈ badge, browse / restore a file).
  An older `gg` reading the index treats such an entry as a plain file.

## Recycle a worktree

### Added

- **Branches `.` → "Recycle a worktree…"** on a local branch no worktree has
  checked out: pick one of the repo's other worktrees and gg checks the
  branch out THERE. A dirty target asks `commit` (everything, untracked
  included, as `Committed changes due to worktree recycle <date>` on the
  branch that is leaving) / `discard` (hard reset + clean: untracked files
  deleted, ignored files kept) / `abort`. Paused ops, lock files and an
  already-checked-out branch are refused up front. The worktree gg runs in
  is never listed; one with a running agent session asks first.
- **The `.` action menu sizes itself to its content**: a long row (a worktree
  path, a copy-path row) widens the box up to the full popup width instead
  of being cut at 56 columns; the recycle picker shows whole paths whenever
  the terminal has room and aligns the branch column.
- **`gg worktree recycle [--on-dirty=commit|discard|abort] <path> <branch>`**
  — the same from the CLI; a pipeline without the flag fails rather than
  touch the tree. The path resolves like `worktree remove`'s (as given,
  absolute, or relative to the main worktree root).
- Engine: `RecycleWorktree{Dir, Branch}` and the `OpDeps.RepoAt` seam
  (`git.Repo.InDir`, a `-C <dir>` view) — the first op that acts on a
  worktree gg is not running in.

Follow-ups: a `shelve` answer (after the multi-file shelf), remote-only
branches, and the web UI.

## Reviews read as reviews in a commit's files

### Changed

- **A commit's reviews** are listed under a `Reviews` heading as
  `└ 2026-09-28 18:12 Claude Code` instead of a fake
  `R  review-<date>-<id>.md` file under `@notes/` (View all notes too).
- **A Branches review sub-row** reads `└ Review: 2026-09-28 18:12 Claude Code`,
  set in under the branch name (no age, no title).
- **Opening a review** shows an "Opening the review…" box that holds the keys
  until it opens (esc cancels) — the read takes seconds on a slow disk.
- **esc from a review opened from a commit's files** lands on that file tree,
  its cursor on the review's row, instead of on the commit list.

- **Moving along commits with a commit's files open (`l`, then ↑/↓) is fast
  again, reviews or not, slow disk or not.** A step reads the commit's file
  list alone — its reviews (a notes-store read per step, the slowdown) are
  read once the cursor rests for 150 ms and added on top. File lists are
  cached for the session (a commit's never changes) and every landed list
  prefetches the 16 commits below and 4 above the cursor, so a held arrow
  hits the cache and each step shows its own commit's files at once — on a
  `/mnt` repo, 20 presses a second now all land where one in three did.

### Fixed

- `gg note list` printed a branch review as `review 49cd781: (branch)`.

## Review view polish: delete a review, a calmer overview

### Added

- **Delete a review (TUI).** "Delete review" in the `.` menu on a Branches
  review sub-row and in the review view, and `ctrl+d` on a View all notes
  row (a review or a note thread), delete it after a confirmation that
  defaults to Cancel. A review view showing it closes as esc would; an open
  View all notes list re-reads.

### Changed

- **The review overview reads as prose.** No `> ` cursor and no bright band
  over its first paragraph; ↑/↓ scroll. The notes on files the commit does
  not change stay listed at its foot, and `o` opens them as a list where
  enter opens the file at the reviewed commit.
- **A structured overview.** The review brief now asks for the document's
  `summary` as markdown with `## Summary`, `## Findings` (bullets, paths and
  symbols in `code` spans) and `## Verdict`. Every review template already
  defers to the brief, so stored commands need no upgrade.
  reviewing-with-gg skill v10.
- **`gg note list`** shows a review as `review <sha> (<branch>)` instead of a
  line anchor gone "stale".
- **A window's own keys sit with its hints.** The review overview's `[y] copy
  [o] other notes` and the PR hub's `[y] copy URL [r] reload` are on the
  hint line's margin, one blank line below the text.
- **ctrl+t on a file tree** (a commit's, a review's) spans the whole body, so
  long paths show whole; moving focus to the commit list or a preview brings
  the split back.

### Fixed

- **A docked agent console took the review tree's keys.** Opening a review
  with a console docked and pressing enter on Overview focused the console;
  a focused files tree now keeps the keyboard (and the bottom bar shows its
  keys).

## Reviews open as a review view

### Added

- **One review document.** A review agent now replies with ONE JSON document
  written to `$GG_MESSAGE_FILE`: agent-context v1 whose top-level `summary`
  is the review's markdown overview, with a one-line `summary` per file,
  line notes (`newRange` / `oldRange`, `summary`, `rationale`) and a free-form
  `meta` object on the document, each file and each note (the prompt
  suggests `verdict`, `severity` and `confidence`; the old `tags` and
  `confidence` fields still parse and fold into `meta`). The review brief
  (`$GG_CONTEXT_FILE`) ends in a "Review output" section describing it, and
  every built-in review template asks for it — Claude no longer runs
  `/code-review` and may `Write` the file. A fenced block or Claude's JSON
  envelope is unwrapped; the document is stored canonical, still as ONE note
  on the reviewed commit.
- **The review view (TUI).** Opening a structured review — `@notes/` in a
  commit's files, a Branches review row, View all notes, the AI-tasks tab, or
  a finished run — shows the reviewed commit's files (a branch review: its
  range's files) in a review mode: `≡ Overview` first, `◆n` and the file's
  one-line summary on each file the review notes, `n` / `p` to step between
  them, and the agent · age · note count under the title. Enter on the
  Overview opens the overview rendered as markdown, its meta and **Other
  notes** (notes on files the commit does not change, or past a file's end;
  enter opens that file at the commit; `y` copies the markdown). Stacked, the
  overview is the first element above the first file. A diff opened from the
  view shows ONLY the review's notes at their lines, read-only, with their
  meta in the box title; the normal commit view never shows them.
- A review that is not the document opens in the viewer with its markdown
  rendered (and a status note), not as a raw diff.
- `gg review` prints the overview, its meta, then one `path:line — summary`
  line per note (`-line` = a removed line); a prose reply prints as it came
  with `warning: the review is not in gg review format`. `--notes` now keeps
  the document's notes as ordinary notes.
- `gg web`'s review dialog renders the overview (parsed server-side) and
  lists the notes with their meta.
- **Stored review commands are upgraded, with consent.** First-run detection
  wrote the built-in review commands into your config, so a new preflight
  migration (`structured-reviews`) finds commands identical to an old
  built-in — in the global config or the repo's — and, once you agree (TUI
  and web consent screens, `gg migrate --yes`), rewrites only those bodies to
  the current templates, keeping the binary you had. Edited commands and the
  rest of the file are left alone.

### Changed

- `$GG_NOTES_FILE` is gone: a review's notes are part of its document.
- The migration consent screens say "discards N entries" only for a
  migration that removes refs.
- `ErrReadOnlyNote` covers review notes (`review:<id>:<n>` ids) as well as
  forge comments; `c`, `E`, `R` and the `.` menu's note rows refuse them in
  the review view.

## Fullscreen a left panel while an agent console is docked

### Fixed

- ctrl+t on Branches/Worktrees/Files/Staged now fullscreens the panel while
  an agent console is shown in the Commits column. The console was wrongly
  treated as a surface the pin must yield to (like the stash list), so the
  key was inert; it now hides with the column and returns at its column size
  when the pin drops. Opening a console while a panel is fullscreen (a left
  panel or Commits) drops the pin so the agent is shown — closing the
  console then returns to the normal split rather than resuming fullscreen.

## Kill and remove an agent session with one key

### Added

- **`X` on a running session sub-row** (Worktrees and Branches tabs) asks
  (Kill / Cancel, default Cancel), then kills the agent or terminal session
  and removes its row once it has exited; `x` keeps
  removing an exited one only. The footer says `[X] kill+remove` on a running
  sub-row, the `.` menu gained **Kill and remove session**, and the refusal
  `x` gives on a running session now points at `X`. Any console docked on
  that session closes with the row. (`agentsession.Manager.KillAndRemove`:
  the session stays listed while it dies, so quitting still waits for it.)

## gg merge: a merge message (-m / -F) and --no-ff

### Added

- `gg merge [--no-ff] [-m <msg> | -F <file>] <source>`: `-m` or `-F` (`-` =
  stdin, so a multi-line message with trailers pipes straight in) sets the
  merge commit's message and implies `--no-ff` — a message is written for a
  merge commit, and a silent fast-forward would drop it. `--no-ff` alone
  forces a merge commit with git's own message. `-m` with `-F`, an empty
  message, or an unreadable file exit 2 before anything runs. The engine's
  `SmartMerge` carries `Message`/`NoFF` (zero values = today's behaviour) and
  the `Merge` git verb takes them; git keeps `-m` in `MERGE_MSG` across a kept
  conflict, so the eventual resolution commit still carries the message.
  Until now a custom merge message meant leaving gg for raw `git merge` (the
  one sanctioned exception to dogfooding); the `using-gg` skill is bumped to
  101.

## Agent consoles: ctrl+arrows and every other modified special key reach the agent

### Fixed

- In a TUI agent console (and the web console), ctrl+left / ctrl+right did
  nothing — Claude Code's word-jump never fired — and so did every other
  modified special key gg maps: shift+arrows, ctrl+up/down, ctrl+home/end,
  ctrl+pgup/pgdn, ctrl+shift+arrows, modified F-keys. The console mapped
  them correctly; the terminal emulator that encodes keys for the child
  (`x/vt`) knows only unmodified specials and wrote an empty string for
  anything carrying a modifier. `agentsession.Session.SendKey` now encodes
  these itself in xterm's CSI form (`ESC [ 1 ; m D`, `ESC [ 5 ; m ~`, …;
  `m = 1 + shift + 2·alt + 4·ctrl`), which is what the child expects
  regardless of its cursor-key mode; unmodified keys, ctrl+letter, shift+tab
  and alt+rune still take the emulator's mode-aware path. Both frontends go
  through that one seam, so the web console is fixed by the same change.

## gg web: binary files and images in the finder preview and the viewer

### Fixed

- The web finder's preview (`F`) and the file viewer rendered a binary file's
  bytes as text, like the TUI did. `/api/file-content` now reports a binary
  (`binary`, `size`) with no lines, naming an image's format and pixel size
  (`image`, `width`, `height`); the page shows `(binary file, 8 B — not
  shown)` for other binaries. A content link is refused for a binary.

### Added

- **Images in the browser.** A PNG, JPEG or GIF is shown as a real `<img>`
  scaled to the pane, with the same info line as the TUI, in both the finder
  preview and the viewer; the bytes come from the new `GET /api/file-raw`
  (`src`/`rev`/`path` as `/api/file-content`; images only — anything else is
  415 — served with the probed content type, `nosniff`, `no-store`). The
  working-tree preview re-fetches when the file's stamp changes.

## Image pairs in the diff view

### Added

- A diff whose sides are images (a modified, added or deleted PNG/JPEG/GIF
  — from the Files and Staged tabs, a commit's files, or a comparison) now
  draws both images instead of `(binary file)`, in one of three layouts
  cycled by `ctrl+w` (the text display modes mean nothing on an image):
  **side by side** (old left, new right), **stacked** (old above new, the
  full width each) and **one at a time** (one image at the full pane; `tab`
  flips between old and new in place — the quickest way to spot a change
  between two small thumbnails). Each side has an info line with its format,
  pixel size and byte size; the hint line names the layout; the choice lasts
  for the session. An added or deleted image has one side: it shows bare (no `old:`/`new:` marker) with no layout or `tab` keys, and `[tab]` is offered only in the one-at-a-time layout.
  The stacked all-files view (`H`) keeps the placeholder for now.

## Binary files are never previewed as text; images are previewed as cells

### Fixed

- Landing on a JPEG (or any binary file) in the working-tree files window
  rendered its bytes as text: an 11 KB "line" cost ~600 ms per frame, so the
  UI went unresponsive, and the C1 control bytes in it reached the terminal
  and garbled the screen. The preview and the full-screen viewer now refuse
  binary content (a NUL byte or invalid UTF-8, the compare's own rule) with a
  one-line placeholder naming the size. The display sanitiser also drops C1
  controls and bidi overrides, so a stray byte in a text file cannot draw
  escape sequences either.

### Added

- **Image preview.** A PNG, JPEG or GIF under the cursor is decoded and drawn
  in the preview (and the full-screen viewer) as half-block cells — the upper
  pixel as the glyph's foreground, the lower as its background — scaled to
  the pane and re-fitted on resize or `ctrl+t`, with an info line giving the
  format, pixel size and byte size. A terminal with no colour gets a
  luminance glyph ramp instead. Stdlib decoders only; no external tool.

## AI reviews are notes on the commit or branch they review

### Changed

- A commit, range or branch AI review — from the TUI, `gg web` or `gg review`
  — is stored as ONE note on the reviewed commit (a range's last commit; a
  branch review's tip, with the branch name). The `reviews/` report files and
  the per-review `task-results/` and history `.result` copies are gone; old
  runs' files are left as they are. A review of uncommitted changes has no
  commit and stays in the AI-tasks history.
- `gg review` prints `note: <id>` on stderr instead of `report: <path>`; the
  web report dialog shows the note id.

### Added

- A commit's reviews show as an `@notes/` directory at the top of its file
  list; in the stacked diff they read above the first file.
- Branches tab: a `◆n` marker and one row per review (of the branch's current
  tip) under the branch; enter opens it, `.` → **Show review** opens the newest.
- **View all notes…** lists reviews under their commit (a review of a commit
  that no longer exists still opens).
- The AI-tasks tab opens a review from its note; a save that failed is retried
  with `s`.
- Deleting or renaming a branch in gg deletes or renames its reviews.

### Details

- Review notes are never swept, never expire and never count toward the note
  cap. A held note lock is retried for up to 15 s at random 500 ms–2 s
  intervals; an unreadable `notes.toml` is moved aside to
  `notes.toml.corrupt-<time>` and the review saved into a fresh store.

## Fuzzy filters use fzf's matcher and syntax

### Changed

- Every fuzzy filter — the working-tree files window's `/`, the file
  path popup's suggestions, the branch-name suggestions (TUI and web), the
  web's files finder — is now scored by fzf's own matcher, imported as a Go
  package (no fzf binary involved, so every platform ranks alike), and reads
  fzf's syntax: a plain term is fuzzy (`fvgo` → `files_view.go`), `'darwin`
  needs the literal substring, `^docs` a prefix, `.md$` a suffix, `!test`
  excludes, space-separated terms must all match, and a capital letter makes
  a term case-sensitive. A literal hit outranks a scattered one, so `darwin`
  no longer lists `arrow-focus-design.md` above `darwin.go`; `'darwin` drops
  it altogether.
- The working-tree files window's filter line is an editable field: `←`/`→`
  move the cursor, `ctrl+←`/`ctrl+→` (or `alt+`) jump by word, `home`/`end`,
  `backspace`/`delete` erase around the cursor and `ctrl+w` a word; typing
  inserts at the cursor. `/` on a kept query reopens it with the cursor at
  the end.
## Web attach, plan 1: agent consoles in `gg web` (watch and type)

### Added

- **`gg web` shows the agent sessions of its process.** `ctrl+\` is now a
  tabbed switcher — **Agents** (every repo, grouped repo → worktree; `●`
  running, `○` exited, a task-backed session in the task colour), **AI
  tasks** (read-only in this plan) and **Open files** — opening on the
  freshest tab. `enter` on a session opens it as a **live console over the
  panes**: the server's screen painted as styled runs over the console's own
  SSE stream (`GET /api/session-screen`), so every frame is the whole truth
  and a slow tab can never show garbage. Typing and paste go to the agent
  (`POST /api/session-input`, the same emulator key events the TUI sends);
  a focused console sends every key except `ctrl+]` (step out) and
  `ctrl+\`; ctrl+w, ctrl+t and ctrl+n stay with the browser (the foot says
  so). Unfocused: `enter` focus, `m` maximize, `esc` close (the session
  keeps running). **The viewer that has the console focused owns the
  session's size** (`POST /api/session-size`); others scroll. The sidebar
  shows one sub-row per session under its worktree (`└ ● claude running
  12m`), a click opens it; a session exiting raises a toast. Sessions are
  started from the TUI in this plan; starting, killing and removing from
  the web is plan 2.
- `GET /api/sessions`, `GET /api/tasks` (read-only) and a `sessions` live
  event that bypasses the operation gate, so a session's exit shows mid-op.
- `agentsession.Session.ScreenRuns()` (the grid as styled runs) and
  `Text()`; `domain.ConsoleKeyEvent` (the browser key table) and
  `ClampConsoleSize`.

### Changed

- **TUI console size ownership:** an unfocused docked console no longer
  pushes its size on a window resize (it follows whichever viewer is
  typing and clips); gaining focus (`enter`, opening, `ctrl+t`) pushes it.

## License: PolyForm Noncommercial 1.0.0

### Changed

- **gigagit is now source-available under the PolyForm Noncommercial License
  1.0.0** (`LICENSE`): free for personal, hobby, research, educational and
  non-profit use; commercial use needs a license from the author
  (`COMMERCIAL.md`). Everything published before this change (the releases
  through v0.3.0 and the commits up to `0b844a31`) stays MIT. The project takes no
  outside code (`CONTRIBUTING.md`). `THIRD_PARTY_NOTICES.md` lists the bundled
  open-source modules with their license texts, regenerated by
  `./build.sh notices`, and every release archive now carries the license,
  the commercial note and the notices.

## Branches tab: agent/terminal sessions as sub-rows under their branch

### Added

- **Session sub-rows on the Branches tab.** A branch checked out in a
  worktree now lists the agent and terminal sessions running there directly
  beneath it — the Worktrees tab's `└ ● Claude  running 12m` /
  `└ ○ Terminal  exited (0)` rows, indented to the branch name — so the
  branch list says what is running where without switching tabs. The
  sub-row behaves as it does on Worktrees: `enter` opens the console, `x`
  removes an exited session (a running one is refused: kill it first, and
  the footer shows `[x] remove`), the `.` menu offers *Open session* and
  *Kill session* / *Remove session*. Every branch action refuses a sub-row.
  Sub-rows stay glued under their branch through every sort order and the
  alt+1…5 filter slots, and a `/` query matching a session's label keeps the
  branch it runs under in view. ◆ headless tasks stay on the Worktrees and
  Headless tabs.
- **Sub-row footer and filter parity.** A session sub-row's footer says
  `[enter] open` on both tabs (the parent row keeps its own `[enter] switch`
  / `[enter] tip`), and the Worktrees `/` filter now matches a worktree
  together with its sub-rows the way Branches does: a query naming only a
  session's label keeps the worktree it runs in.

## The working-tree files window (`F`) is a tree

### Changed

- `F` lists the working tree the way a commit's files view does: root files
  first, then one bold `dir/` heading per directory with its files indented
  beneath, so a file's full path reads off the heading instead of a cut row.
  Each row leads with its status letter (`M`, `A`, … from the Status panel,
  `?` for an untracked file — replacing the `(untracked)` suffix — blank when
  clean). A `/` fuzzy filter keeps its matches grouped under their
  directories; the cursor lands on the best-ranked match (the first file with
  no query), never on a heading, and the title counts files, not headings.
- The files view's first line is a sticky heading: it always names the
  directory of the row beneath it (`.` for root files), so a directory
  scrolled past its own heading still says where its files are. When the
  heading itself is the top row it takes that line, never showing twice. The
  same tree renderer serves a commit's, a stash's and a comparison's files,
  so they gain it too; the cut-row reveal follows the shared row geometry.

## Branches menu: Start agent / Open terminal on a checked-out branch

### Added

- **Start agent / Open terminal from the Branches tab.** The `.` menu on a
  branch that is checked out in a worktree (the rows that show a worktree
  path — the current worktree counts) now offers *Start agent in
  \<worktree\>* and *Open terminal in \<worktree\>*, the Worktrees tab's
  own actions run in that worktree, so a console can be opened without first
  finding the worktree. A branch checked out nowhere has nothing on disk to
  run in and gets neither row. The *Start agent* rows (here and on the
  Worktrees tab) have dropped their trailing ellipsis.
- **`x` removes an exited session in place.** On the Worktrees tab, `x` on an
  exited agent/terminal session sub-row removes it (its docked console closes)
  without opening the `.` menu; the footer shows `[x] remove` there. A running
  session is refused with "kill it first" — `x` never falls through to the
  conflict resolver on a session row.


## Fix: a removed agent session closes its console

### Fixed

- Removing an exited agent session (or terminal) from the `ctrl+\` popup left
  its console docked in the Commits column as an empty "(agent session gone)"
  box — in every worktree. The console now closes with its session and the
  Commits panel comes back; focus moves only if the console had it.

## Open files: the deferred minors

### Fixed

- **Two background opens of one file while the first is still loading keep
  the line that landed** (TUI, `gg open --background`): the later load no
  longer resets the cursor to the top, in either arrival order, and an open
  without a line no longer cancels the line the first one asked for.
- **`gg session files focus <id>` names the file when its load fails** — the
  reply read `reading : <err>`.
- **gg web: reopening a file lands where this tab left it AND tells the
  server**, so every tab's `ctrl+\` switcher shows that line (it kept the old
  one until the cursor moved).
- **gg web: focusing a file opened in the background takes down its
  "… opened in the background" notice.**
- **gg web: `ctrl+]` in the viewer says "… is in the background"** — the key
  hint stays in the bottom bar.
- **gg web: a notice's text is its message alone** — the error head's
  "Problem (double-click anywhere to hide)" is drawn by CSS, so it no longer
  rides along (hidden) in every notice.

## Agent console: no commit tooltip, no hidden-list wheel

### Fixed

- **The commit reveal tooltip no longer draws over a docked agent console.**
  The console hides the Commits panel, but the hidden commit row's full-text
  reveal still rendered as a yellow strip across the terminal, and the mouse
  wheel over the console scrolled the hidden commit list (dragging the strip
  with it). The reveal is suppressed while a console is open, and mouse input
  over the console box (or a maximised console) is swallowed the way its
  keyboard rule already swallowed Commits-scoped keys; the left panels keep
  their wheel and clicks.

## View all notes

### Added

- **View all notes…** in the command palette: every review note this checkout
  can see, as a tree — working tree (unstaged / staged / untracked), commits
  (newest first; a commit that no longer exists is listed last, marked
  missing), shelf entries — each down to its directory and file. Note rows
  share fixed columns: status (active / stale / orphaned / missing), who,
  where, when, the summary and a reply count. Type to filter (a match keeps
  its headings), `enter` or `←`/`→` fold a heading, `enter` on a note opens
  its diff over the list and lands on it — `esc` comes back — and a note that
  cannot be opened any more says why. Paths are cut in the middle; a
  selected row that had to be cut shows in full in the bottom bar. `ctrl+t`
  maximizes.

## F in gg web follows the disk and the pane width (5d minors)

### Fixed

- **F's preview reloads when its file changes on disk**, as the TUI's does:
  while F is up the previewed file is re-checked every second (a stat, never
  a read), and a change re-reads it where you were scrolled; a deleted file
  shows `(file deleted on disk)` and comes back when the file returns. The
  preview is still not an open file — it never joins the `ctrl+\` list.
- **F's rows and preview title re-cut when their width changes** — dragging
  the file-list divider or resizing the window — keeping the cursor and the
  list's scroll; paths are still cut in the middle, the file name kept.

## Open files on the web: the F finder (5d)

### Added

- **`F` in `gg web` lists every file in the working tree** in the file list —
  tracked files minus deleted ones, plus untracked ones marked `(untracked)` —
  over whatever screen is up. `/` filters fuzzily (the best 200 matches;
  without a query the list pages in as you scroll), the diff pane previews
  the file under the cursor once it rests, and `enter` / `.` / right-click
  open its actions: **view file**, **diff**, **file history**, **blame** and
  the copy rows (path, absolute path, file name, file link); a double-click
  views the file. `ctrl+]` opens a row in the background (`ctrl+\` lists
  it), and `esc` gives the panes back exactly as they were. The footer's
  `F files` chip opens it too.

### Changed

- F replaces the page's old overlay finder (tracked files only, `enter`
  opened the file's history); `GET /api/files` is gone, `GET
  /api/worktree-files` serves the new list.
- The viewer's diff row is **diff (working tree changes)** and opens the
  staged change when the file has no unstaged one (it said "no changes").

## Open files on the web: agent verbs (5c)

### Added

- **`gg open --background`, `gg session files [--json]` and `gg session files
  focus` work with `gg web`**: the page's server answers from its shared
  open-files list, in the TUI's words. A background open loads the file
  without moving any tab (every tab says `<path> opened in the background`);
  a focus brings the file up in every open tab, at the line when one is
  given. With a TUI and a `gg web` both live, a background open and a focus go
  to both — the TUI's answer decides, the page's is printed `web: …`; `files`
  answers from the TUI.
- e2e scenarios can serve their repo with a real `gg web` (`[input] web =
  true`).

### Changed

- With nothing live, the open-files verbs say `no gg session for this
  worktree` (was `no gg TUI session …` / `gg web does not keep open files
  yet`).

## TUI: the AI tasks tab as a table; consoles step out when their agent exits

### Changed

- **AI tasks tab** is a table — Task · Agent · State · Age under a dim
  header. A running or queued task counts up (`1m05s`); a finished one shows
  its date and time and how long ago in its largest unit only
  (`09-26 14:44 · 3h ago`), so settled rows do not tick.
- The tab's hint follows the selected row: `[enter]` only when it opens
  something (a result, a running agent's console, a failure's output — a
  queued or running headless task has nothing to open), `[k k] cancel` only
  for a live task, `[x] remove` only for a finished one.
- `ctrl+\` opens on the tab with the freshest item (the newest session start
  vs the newest task event).
- `ctrl+t` in the `ctrl+\` popup fills the screen.
- A focused agent console steps out by itself when its agent exits (nothing
  is left to type into) — no `ctrl+]` needed.

## Open files on the web: the shared list (5b)

### Added

- **Files opened in `gg web`'s viewer stay open** in one list per worktree,
  shared by every tab of that `gg web`: `ctrl+]` sends the viewer to the
  background, `ctrl+\` lists the open files (`●` the one this tab shows,
  `:line`, the version) — `enter` brings one back where this tab left it, `x`
  closes it in every tab; `esc` in the viewer lets go of the file (it stays
  while another tab shows it). Up to 20 per worktree; the 21st closes the
  least recently shown file no tab shows and names it.
- **Working-tree files follow the disk**: the server stat-polls them (shown
  every second, background every 5 s; a file watch wakes it early where the
  filesystem supports one) and the viewer reloads keeping its line; a deleted
  file shows `(file deleted on disk)` until it returns.
- `GET/POST /api/open-files` and the `open_files` / `file_changed` events on
  `/api/events` (a tab names itself with `?tab=`).
## TUI: the agents popup's tabs, AI results in the file viewer

### Changed

- **`ctrl+\` popup:** its two tabs show as a strip — `[Agents 2]  AI tasks 5`,
  the panels' convention (the active tab bracketed and bold, the other dim,
  each with its count) with a rule under it. The box keeps one height (the
  taller tab's), so `tab` never resizes it; `tab` also works in quit mode.
- **AI task results open in the file viewer** — the one View file content
  uses: line cursor, selection copy, `/` search, `ctrl+]` keeps a result open
  in the background (listed under the open files in `ctrl+\`). A review opens
  its saved report file; every other result (a conflict overview, a result
  reopened from the AI tasks tab, a failed task's output) is written under
  gg's state dir (the newest 50 are kept) and opened the same way. `y` copies
  the whole result; `a` uses a commit message. The old report viewer is gone.

## Repo switch: exact match

### Added

- **`gg repo switch --exact <query>`** matches the whole repository name or
  the whole path (case-insensitive, trailing separator ignored) instead of a
  substring, so `gg repo switch --exact /mnt/t/others/gigagit` resolves even
  when `gigagit.page`, `gigagit.media` or `gigagit.worktrees/…` are also known.

### Changed

- **`gg repo list`** prints an aligned table: names are space-padded so every
  path starts in the same column (it used to be one tab per row, so paths
  zig-zagged). `repo switch`'s ambiguity list is aligned the same way.

## AI tasks in the TUI: launch dialog, Headless tab, ◆ rows

### Added

- **Launch dialog for every AI action.** `ctrl+g` in the commit box, the
  Review … rows and the conflict window's new "Resolve with an agent…" /
  "Resolve & complete with an agent…" rows open one dialog, titled with the
  task key (`review — a1b2c3d..9f8e7d6`). `←/→` picks the agent; `↑/↓` picks
  the mode and variant: interactive in the background (an agent session, no
  console), interactive in the foreground (its console opens) or headless
  (queued, captured). Modes an agent has no command for are greyed; a program
  not on `PATH` is marked "not found". A wait line says when the task will
  queue. The last choice per kind is preselected (`enter` repeats it); a new
  command still asks for approval first. The first open writes the detected
  agents' safe interactive rows to the global config.
- **Results as they arrive.** Every result — each `$GG_MESSAGE_FILE` write of
  an interactive agent, or a headless run's output — is applied once: a
  commit message fills the open commit box (asking before it replaces text)
  or waits for the next `c`; a review is saved with the other reports and
  opens in the viewer; a conflict agent's overview opens and the status
  reloads. When the target would get in the way (a focused console, the
  conflict window, another worktree) a notice says `… ready — ctrl+\`.
- **Headless tab in `ctrl+\`** (`tab` switches): live tasks, then the last
  50 finished ones with state and age. `enter` shows a result (`y` copies,
  `a` applies a commit message) or a running agent's console or a failed
  task's output; `k k` cancels; `x` removes a finished record.
- **◆ rows under Worktrees** for queued and running headless tasks; `enter`
  opens the tab on it, `.` cancels it or shows its result. A `⟳ N AI task(s)`
  status segment replaces the old "reviewing …" blink.
- **Commit box:** a headless run shows its spinner (`queued…` /
  `generating…`); `esc` cancels it, `b` sends it to the background.
- `[tasks] max_parallel` is applied (with a one-time warning when out of
  range), a history-store failure raises one notice, and the quit guard
  counts AI tasks — `Q` cancels them before ending the sessions.

### Changed

- Reviews and generated commit messages are AI tasks: queued per key and
  kept running across a repo switch. The numbered tool choosers, the review
  lane and its "a review is in progress" lock are gone.
- A cancel while an interactive task is still starting ends it cancelled,
  not failed.

## Web: the file viewer (open files, stage 5a)

### Added

- **view file** in `gg web`'s file menus (working tree, a commit's files, a
  shelved file): the file full-page with line numbers, syntax colour, a line
  cursor, `/` find, and a `.` menu — copy file link at the cursor line, copy
  line, diff, file history, blame. Its keys show in the bottom bar.
- Content links land in the page: `gg session navigate`, `gg open --web`
  (no longer refused), and the `#` prompt, which now also takes any `gg://`
  link (`GET /api/link-command`).
- `GET /api/file-content` — a file at a version (working tree, commit, shelf).

### Fixed

- `gg web`: the `#` keystroke no longer types itself into the goto prompt it
  opens.

## Open files: agent verbs

### Added

- **`gg open <content-link> --background`** (and `gg session navigate …
  --background`): load a file into the live TUI's open files without touching
  the screen; answers `opened <path> in the background [at line N]`, or
  `<path> is already open on screen` (nothing moves). Needs a live TUI — never
  launches one (exit 1); exit 2 for a link that is not a content link or with
  `--web`.
- **`gg session files [--json]`** — the TUI's open files for the worktree it
  shows: id (`f<n>`), path, source (worktree / commit / shelf), cursor line,
  shown or background. Also in the session snapshot as `open_files` (MCP
  `gg_ui_state`).
- **`gg session files focus <id|path>[:<line>]`** — bring an open file to the
  front, optionally at a line; exit 1 `no open file <x>`.
- A content-link reply names a file closed over the 20-file cap
  (`…; closed <path> (20 files open)`).
- e2e runs can assert stderr (`stderr_contains`).

### Changed

- Steering: a malformed command is now refused for its shape even while the
  user is typing (validation runs before the busy check). `gg web` refuses
  the open-files commands by name.

## TUI: ctrl+t maximizes the Resolve conflicts list to fit its paths

- `ctrl+t` in the Resolve conflicts list widens the box to the longest full
  path (every path shows uncut, up to the terminal's width) and shows as many
  files as the terminal height allows. Unlike other popups' `ctrl+t` it fits
  the content rather than always taking the whole screen, and it never shrinks
  below the normal width. `ctrl+t` or `esc` restores; a second `esc` leaves.

## AI tasks: the task core

### Added

- **AI task scheduler (no UI yet).** Commit-message, review and conflict
  agents can run as tasks: headless (queued; `[tasks] max_parallel`,
  default 3, clamped to 1..10, counting every mode) or interactive (an agent
  session whose every `$GG_MESSAGE_FILE` write is the task's latest result).
  Tasks with the same key run one after another.
- **Task history:** the last 50 AI tasks across all repositories, with their
  results and output tails, under gg's state directory.
- **`mode = "interactive"`** for `commit_message`, `review`, `conflict` and
  `conflict_complete` tool commands, with catalogue rows for Claude, Codex,
  Junie and Antigravity (Kimi has no interactive-with-prompt mode). The
  headless commit-message chooser, review lane and `gg review` ignore
  interactive rows.

## TUI: the Resolve conflicts list keeps every filename

- A long list of long paths used to be unreadable: the box was a fixed 56
  columns and each row was cut at its end, so every row lost its filename and
  its conflict kind and looked like its neighbours. The box is now the wide
  path-list width (up to 96 columns, like the bookmark/shelf switchers), each
  path is cut in the middle (filename and the path's beginning survive), and
  the conflict kind sits whole in a right-hand column in git status's short
  words (`both modified`, `deleted by us`, `deleted by them`, `both deleted`).
  The title counts where you are (`Resolve conflicts  4/10`). `ctrl+w` still
  switches to wrap/scroll to read a full path.

## gg web: a navigate that misses says so

- `gg session navigate` (and a `gg://` link) naming a file the commit, the
  working tree, a comparison or a merge preview does not contain used to leave
  the web page on an empty diff pane with no word of why. It now says so —
  `gg link: a.txt is not in commit 1a2b3c4d` — and a line the file's diff does
  not have says `line 999 is not in b.txt's diff`, in the TUI's words.

## Show a branch's worktree

### Added

- **Branches `.` menu: *Show in Worktrees*.** On a branch checked out in a
  worktree (the current one included), the row switches to the Worktrees tab
  with the cursor on that worktree. A `/` filter on the Worktrees list that
  would hide it is cleared.

## File lists: names first, keys in the bottom bar

### Changed

- **A long path loses its middle, never its file name** — in F's list, the
  commit file tree, the `ctrl+\` open files, bookmarks, shelf entries, and
  the preview, history and blame titles (`internal/…/file.go`). Only when the
  name alone is too wide is the name itself shortened, keeping its end.
- **`ctrl+t` on a focused file preview** (F's, or the commit file tree's)
  fills the whole screen; again, or `←`/`tab` back to the list, restores the
  split.
- **`ctrl+]` in F's window** — on a row of the list or on the focused
  preview — keeps that file open in the background (the `ctrl+\` list,
  loaded off-thread; one already open is reused); the preview goes on
  following the cursor.
- **No hint line inside F's list, the commit file tree or their preview:**
  the app's bottom bar shows the focused box's keys (now with `[ctrl+t] full`
  and `[ctrl+]] background` for a preview), and the freed row shows the file.
  The cursor position (`12/40`) moves to the box's title. The full-screen
  viewer keeps its own hint line — there is no bottom bar under it.

## F: the working-tree files window

### Changed

- **`F` opens a window over the whole left column** instead of the centred
  finder popup: every file on disk (tracked files minus deleted ones, plus
  the untracked files the Status panel already lists — no extra git scan),
  filtered with `/` and the same fuzzy matching (`fvgo` → `files_view.go`,
  200 best matches). The right column previews the file under the cursor —
  its working-tree bytes, loaded once the cursor rests (150 ms, so holding an
  arrow on a slow mount reads nothing in between) and reloaded when the file
  changes; the preview does not join the open-files list. `→` scrolls it.
- `enter` or `.` opens the file's actions: **View file content** (the
  full-screen viewer, an open file), **Diff (HEAD ↔ working tree)**,
  **History**, **Blame**, **Edit in editor** (the file itself, not a
  read-only copy of HEAD), **Copy file name** (new), **Copy path**, **Copy
  absolute path**, **Copy file link**, **Commits touching this**. An
  untracked file has no git history, so it offers only the first and the
  copy/editor rows.
- `ctrl+t` spreads the list over the whole screen; `esc` returns to where F
  was pressed — from a diff, history, blame or the stash list, back to it.

## Open files: watching

### Added

- **An open working-tree file reloads when it changes on disk** — an agent's
  edit, your editor's save, a `git checkout`. The cursor stays on the same
  line number (clamped), the scroll top stays, a live search is re-run; a
  line selection is dropped (its lines may have moved). The file on screen is
  checked every second, background files every five; the check is a stat
  (size + mtime), never a git process. Where the filesystem delivers change
  events (not WSL's `/mnt` drives) fsnotify wakes the check at once.
- **A deleted file stays open** as `(file deleted on disk)` and comes back —
  at the line you were on — when the file does.
- Commit and shelf versions never change and are never watched.

### Changed

- **`F` (find file) → View content** opens the file's **working-tree**
  version in the full-screen viewer (cursor, selection, search, `ctrl+]`,
  watched and reloaded) instead of the old read-only popup of the HEAD
  version; `esc` returns to the finder.

### Known limits

- An edit that keeps the file's byte length within one mtime tick of the
  filesystem is missed until the next edit.

## Open files: background file viewers

### Added

- **`ctrl+]` sends a file to the background**, in the full-screen viewer and
  the files view's View-file preview (also the `.` menu's **Send to
  background**); `esc` still closes it. The file stays open with its cursor,
  scroll, selection and search.
- **`ctrl+\` lists the open files** under the agent sessions (`● path  :line
  version`); `enter` brings one back (full-screen, or focuses the preview it
  is in), `x` closes it, `/` filters both groups. The footer reads
  `[ctrl+\] agents & files` while files are open.
- Up to **20 open files per worktree**; the 21st closes the least recently
  shown one (named in the bottom bar). Opening an open file reuses it — a
  working-tree file is re-read at your place, a commit's is not re-read.
- A commit or shelf version shown full-screen follows the preview's Copy
  file link rule (copied only when the disk still shows that text).

## Open files: the file document

### Fixed

- Two files opened one after the other (e.g. an agent's `gg open` twice) no
  longer leave the first stuck on "(loading…)" once you close the second.
- The full-screen viewer's title names the version it shows: `(working
  tree)`, `@ <sha>` or `(shelf)`.

## AI tasks — plan 1: worktree terminal + GG_INBOX

### Added

- **Open terminal.** The Worktrees `.` menu now also offers *Open terminal*:
  an interactive shell in that worktree, in the same console as agent
  sessions (sub-row, `ctrl+\`, `ctrl+]`). `$SHELL` on Linux/macOS; `pwsh`,
  then `powershell`, then `cmd` on Windows; `[console] shell` overrides.
- **Agents reach the gg that started them.** Every session gg starts gets
  `GG_INBOX`, and `gg session …` inside it talks to that gg first — even after
  you switch gg to another worktree.
- **gg asks before following an agent to another worktree.** When an agent
  asks gg to show a file in a worktree gg is not showing, nothing moves: a
  notice offers *Switch to <worktree> and show* or *Ignore*, and the agent is
  told it asked you.

### Fixed

- **Windows: switching to a worktree created under WSL works again.** Since
  2026-08-25 a Windows gg reported every WSL-created worktree (`\mnt\t\…`)
  as "not reachable" instead of offering to repair it: the path translator
  only knew the `/mnt/t/…` spelling.
- **Windows: Start agent / Open terminal in a WSL-created worktree** start in
  its translated folder (`T:\…`) instead of failing with "The directory name
  is invalid"; the status line notes that git there needs the repair.

## Agent console polish

### Fixed

- **Agent console: the cursor on a wide character.** With the cursor on the
  right half of a CJK character or emoji, the console painted a reversed
  space there and pushed the rest of the row one column right. It now
  highlights the whole character.
- **Kill session says so at once.** *Kill session* from the Worktrees `.`
  menu, or a confirmed `k` in the sessions popup (`ctrl+\`), showed nothing
  until the exit notice; the status line now reads "killing <agent> in
  <worktree>…" immediately.
- **Windows: emoji typed or pasted into an agent console.** An emoji (any
  character outside the Basic Multilingual Plane) reached the agent as two
  `�` — Windows delivers it as two UTF-16 halves, one key event each. The
  console now joins the halves before sending.
- **Windows: agent sessions end promptly.** Every exit or kill on Windows
  waited out a 2 s drain, because the Windows pseudo console never closes
  its output on its own. The exit is now recorded once the output goes quiet
  (150 ms), which also shortens quitting gg with live sessions.

## Faster whole-file stage / unstage

- Staging or unstaging a whole file (TUI space, the web's stage / unstage,
  `gg add`) no longer runs the branch-versions preflight probe first: it only
  writes the index, so it can never record a version. That is three git
  processes less per action — on a WSL `/mnt` checkout a web stage / unstage
  went from ~190 ms to ~163 ms.

## Web: change stepping follows the viewport, and has keys

- gg web's **‹ change / change ›** used to step from the change they last
  landed on, so after scrolling with the wheel or PgDn a press threw you back
  up to where you had been. Like the TUI's `n`/`p`, they now step from what is
  on screen: with the last change scrolled away, **change ›** lands on the
  first change at or below the top of the diff and **‹ change** on the last
  one above it. Single file and stacked (the stack is one document).
- In a stack the step no longer stalls at the last file the page has loaded,
  or skips files: a folded or not-yet-loaded file on the way is opened and
  loaded, and the step lands on its first change (last, going up). The first
  step in a new stack no longer skips the first change. The same load wait
  also makes `]` / `[` search stepping and link landings reliable on a slow
  disk (they could read a file before it was drawn).
- New keys **`.`** / **`,`** (next / previous change) in the diff, plus a
  `. next change` footer chip and a help row.

## Stacked diff: line select / copy (plan 4d)

### Fixed

- **TUI: a space/space/enter selection now survives scrolling a stack.** Files
  in a stacked diff load as you scroll, and every load (and every `-`/`_`
  fold, arriving review notes, a working-tree refresh) used to drop a live
  selection. It now stays on its lines, across files; `f` still clears it, as
  in the single-file view.
- **Web: dragging over a diff copies one version.** A drag across a
  side-by-side diff — or across files in a stack — copied the old and new text
  glued with a tab, plus the file headers. Now ctrl+c and the right-click
  *copy* both give the lines of the side the drag STARTED on (left = old,
  right = new), with no header or fold text, and the highlight shows exactly
  that. A copy that spans files gives their lines back to back.
- **TUI: notes in a stacked merge preview.** Only the file you opened showed
  its review notes; every other file of a merge preview (or a saved preview /
  commit pair with notes) loaded with no note address and showed none. Each
  file now carries its own. A note box's title in a stack also named no file
  (`agent note · Junie ·  R75`) and lost the preview's `⊘ … (outdated)` mark.
- **Web: a text drag keeps the rows marked for staging.** Releasing a drag
  no longer counts as a click outside the selection.

`f` (changes only) already folds the whole stack in both frontends and is
remembered; `-` folds one file.

## Content links: line focus

### Added

- **A content link's `:<line>` lands the viewer's cursor on that line**:
  `gg open gg://<repo>/<path>:<line>?view=content` (or an agent's
  `gg session navigate`) opens the full-screen viewer with the line cursor on
  that line, centred. A line past the end (the file shrank since the link was
  copied) lands on the last line and the bottom bar says
  `line N is past the end of <path> (M lines)`.
- **The viewer's own `.` menu Copy file link carries the cursor line**
  (`…/<path>:<line>?view=content`); the file-list rows still copy a line-less
  link.
- **`gg link --content <path>:<line>`** prints a line-focused content link;
  a line the file does not have exits 1 (`<path> has N lines`).
- The mouse wheel scrolls the full-screen viewer (the cursor stays, as in the
  files view's preview).
- **The files view's View-file preview has Copy file link too**, carrying its
  cursor line — but only when the file on disk shows the same text as the
  previewed version; otherwise nothing is copied and the bottom bar says
  `<path> on disk differs from this version; no link copied`.
- **`gg open` / `gg session navigate` report where the cursor landed**:
  `opened <path> at line N`, or `… at line M (line N is past the end, M
  lines)`. The answer now waits for the file to load, and a file that
  cannot be read fails the navigate.

### Fixed

- The View-file preview no longer shows a blank phantom last line for a file
  with CRLF line endings.

## Content links: Copy file link

### Added

- **Copy file link** in the TUI `.` menu and the web file-row menu (right
  after Copy link) copies `gg://<repo>/<path>?view=content` — the file as it is
  ON DISK in this worktree, with no commit, even from a commit's file list.
  gg checks the file exists first; when it does not, the bottom bar (the web's
  status line) says `<path> is not in the working tree` and nothing is copied.
- **`gg link --content <path>`** prints the same link (exit 1 when the file is
  missing).
- **`gg open` / `gg session navigate` land a content link in a full-screen
  View-file viewer** — the files view's View file preview, over the file's
  working-tree text: syntax colouring, the alt+↑/↓ line cursor,
  space/space/enter select + copy, `/ @ ] [` search and the `.` menu's copy
  rows — so an agent asked to "open" a file can do it. `gg web` refuses content links for now; `gg diff`,
  `gg show`, `gg note` and `gg session highlight` refuse them (a content link
  is not a diff).

## Agent console: Windows title leak fixed

### Fixed

- **Stray "Claude Code" text in the agent console** (seen on Windows): the
  terminal emulator's parser read byte 0x9C inside a window-title sequence as
  a C1 String Terminator even mid-UTF-8, so a title like `✳ Claude Code` ended
  early and its tail was printed over the logo and into the input box. gg now
  strips non-ASCII bytes from escape-sequence payloads (titles, hyperlink
  targets) before they reach the emulator; screen text is untouched.

### Added

- **`GG_SESSION_TRACE=<dir>`** records every agent session's raw output
  (`<time>-<label>.raw`) and its size changes (`.raw.events`) — the evidence
  used to find the bug above, replayable offline.

## Agent sessions in the TUI

### Added

- **Run AI agents inside gg.** On a Worktrees row, `.` → **Start agent…**
  starts Claude Code, Codex, Junie, Antigravity, Kimi Code (or any configured
  command) in that worktree, in a live console over the Commits column. A
  focused console gets every key except `ctrl+]` (step out) and `ctrl+\`
  (sessions popup); unfocused, `enter` types again, `ctrl+t` maximises it over
  the whole body and `esc` closes it while the agent keeps running.
- **Session sub-rows** under each worktree (`└ ● Claude  running 12m`,
  `└ ○ Codex  exited (0)`), with Open / Kill / Remove in the `.` menu.
- **`ctrl+\` agent-sessions popup** — every session this gg runs, grouped
  repo → worktree; switching worktree or repository keeps sessions running.
- **Quit guard**: quitting with live sessions opens the popup in quit mode
  (`Q` kills them all and quits). A worktree with a running agent is not
  deleted until the agent is killed; an agent that exits while its console is
  not focused raises a status notice.
- **First run auto-configures**: with no `session` command set up, Start
  agent… detects the installed agents (with a "Detecting installed agents…"
  notice) and writes their safe commands to the global config.
- **`[console] step_out_key` / `sessions_key`** make the two reserved keys
  configurable.

## Agent sessions — core (no UI yet)

### Added

- **gg can run interactive AI agents in its own embedded terminals.** A new
  core (`internal/agentsession`) starts a program in a pseudo-terminal
  (ConPTY on Windows) with an in-memory terminal emulator, so a frontend can
  paint a live console and type into it. Sessions belong to the gg process,
  not to a repository: switching worktree or repository keeps them running.
  The TUI console that uses this arrives in the next stage.
- **A `session` external-tool category.** Claude Code, Codex, Junie,
  Antigravity and Kimi each get a plain interactive launch plus an opt-in
  *(yolo)* variant (`--dangerously-skip-permissions`,
  `--dangerously-bypass-approvals-and-sandbox`, `--brave`, `--yolo`); custom
  entries are `[[tools.command]]` blocks with `category = "session"` and
  `mode = "session"`. Settings → External tools lists them, yolo unticked.
  The first time an agent is started with no session command configured, gg
  detects the installed agents and writes their safe entries to the global
  config.

### Changed

- **Charm libraries upgraded** for the terminal emulator (`x/ansi` 0.11.7,
  `x/cellbuf` 0.0.15 and friends). The new width tables measure ☰ (U+2630)
  as two cells, matching how terminals draw it, so gg no longer rewrites it
  to `?` in commit rows.

## Line staging in gg web, the GitKraken way

### Changed

- **Staging rows is much faster on slow filesystems** (a repo on a Windows
  drive under WSL, where every git call costs 50–300 ms). A selection that
  spans files is staged in one request with one index write; the answer
  carries each file's fresh diff, so the rows are clickable again at once,
  and the file list updates from a status read in the background. Staging
  no longer pays the branch-version probe, and reading a working-tree file
  no longer asks git where the worktree root is. One row on a `/mnt` drive
  went from ~530 ms to ~120 ms before the rows are live again; two files
  from ~1.1 s to ~0.2 s.
- **One selection across the stacked view.** Rows marked in several files
  are one selection: the right-click menu counts them all ("Stage selected
  lines (5)") and stages them all, and a shift-click range runs across files
  in the order shown. A plain click in another file starts a new selection.
- **Deselecting works.** Click anywhere that is not a changed row — a context
  line, the header, the file list — or press Esc to clear the selection.
- **Double-click stages the selection.** Double-clicking a selected row
  stages every selected row; double-clicking any other row clears the
  selection and stages just that row (it used to wipe the selection first).
- **Staging part of a file works like GitKraken.** In a working-tree diff,
  click a row to select it, shift-click to select a range, ctrl/cmd-click to
  add or remove one; then right-click → **Stage selected lines**, or
  **Stage hunk** for the block under the pointer. Both act immediately — the
  staged rows leave the diff and the file shows up (partially) under Staged.
  A modified row is one change, whichever side you click. This replaces the
  earlier pick-then-stage bar (`stage selected (n)`, `all`, `none`).
- **Staging feels instant.** The diff shows the result the moment you act
  and the request runs behind it; if the server refuses, the diff goes back
  exactly as it was. Afterwards only the file you staged in is re-read, in
  place — no "loading…" flash, no jump to the top, and in the stacked view
  the other files are not repainted.
- **Double-click a row to stage it** (in the Staged diff: to unstage it).
- **The line-number columns are no longer tinted** on added or removed rows,
  so both number columns read alike.
- **The commit message box takes the whole sidebar width**, with its
  buttons underneath and a ⤢ control to switch between three and twelve
  lines; the size is remembered.

### Added

- **Unstaging part of a file in gg web.** Open the file from the Staged
  section, select rows, right-click → **Unstage selected lines** or
  **Unstage hunk**: the index gets HEAD's version of those rows back.
  Until now the web could only unstage whole files.

## Change navigation in the diff view

### Changed

- **In a stacked diff `n`/`p` now walk change to change across the whole
  stack**, crossing from one file into the next (unfolding and loading a file
  to reach a change in it), and **`N`/`P` step file to file** — the meaning
  they already carry in the single-file view. `ctrl+↑/↓` still walk the changes
  of the cursor's file alone, and `J` still jumps to a file by name. Before
  this, `n` stepped files: in a stack holding ONE file it had nowhere to go, so
  it wrapped to the top of the scroll and dropped the line cursor.
- **A stacked diff's header names both ordinals** — `change 3/12  file 2/4` —
  so the two steps are visible.

### Fixed

- **`n`/`p` step from the change you can SEE.** After scrolling the diff with
  the arrows or the wheel (which deliberately move the viewport and not the
  cursor), the focused change could be far off screen, and `n` stepped from it:
  with one change in the file it only primed the wrap, so the change came back
  on the SECOND press. `n` now takes the first change at or below the top of
  the pane and `p` the last one above it, in one press. With the focused change
  on screen nothing changes.

## Working-tree hunk staging from the diff view

### Added

- **`H` stages hunks of the file you are reading.** In a working-tree diff —
  one file at a time or the whole section stacked — `H` opens the region/line
  staging picker for the file under the cursor, and the Staged section's `H`
  opens the unstaging picker instead. It was previously reachable only from
  the Files / Staged panel row, so a stacked review had to leave the stack to
  stage anything. The picker opens over the view and returns to it: a stack
  keeps the file you were reading and re-reads the one the staging changed.

  `H` says why instead of opening where hunks cannot apply: a conflicted file
  (which keeps `enter` for the resolver), an untracked file, a file staged as
  new, or a commit / comparison diff.

- **In `gg web`, hunks can be picked inside a stacked working tree.** Clicking
  a changed block in a stacked file selects it, each file keeps its own
  selection, and **stage selected** stages the file it names — the stack then
  reconciles in place, re-reading the file that changed and keeping the file
  you were reading. Picks you made in other files survive as long as those
  files have not changed.

### Fixed

- **`H` now says why it cannot stage a file.** The refusal (an untracked file,
  a file staged as new, a conflict) was written to the panels' status bar,
  which a full-screen diff covers — so the key looked dead. It appears in the
  diff's own cue, and the footer no longer offers `[H] hunks` on a single file
  that can only refuse.
- **A single-file working-tree diff no longer shows a stale diff after its own
  staging round** — it re-reads itself once the status lands, and closes with
  a notice when the file has no change left in that section.
- **The web's `S` help no longer claims search only works in the single-file
  view** — it has spanned the whole stack since the previous release.

## In-view search inside a stacked diff

### Added

- **`/`, `@`, `]` and `[` search a whole stacked diff.** Typing a query
  matches every file of the stack whose diff has arrived, and `]` / `[` step
  hit to hit across files — reaching a hit in a file that is folded, or has
  never been read, by unfolding and loading it on the step (one file per step,
  so `/` itself never loads the stack). The hit counter is over the whole
  stack and carries a `+` while files remain unsearched; it drops the `+` once
  every file has been looked at. With nothing left to open, `]` wraps as it
  does in the single-file view.

  On the web the same keys work in a stack, where they used to be refused
  with "search works in the single-file view".

### Fixed

- **A stacked diff no longer loses the current search hit when a file above
  the reader finishes loading.** The query was re-found against the line index
  the cursor had in the previous stream, so the highlight jumped to another
  file's hit.

## Settings menu and repo switcher type-to-filter

### Changed

- **The `,` Settings menu filters as you type**, like the `ctrl+p` palette
  and the `.` action menu: any character narrows the list by option name
  (the live state after the colon never matches), `↑`/`↓` move within the
  matches, `enter` opens or toggles the highlighted one, and `esc` clears
  the filter first and closes on the next press. The filter survives a trip
  into a sub-screen and back.
- **The `R` repo switcher filters as you type, too** — no `/` first. Any
  character (`/`, `j` and `k` included, since paths hold slashes) narrows the
  table by name or path, a single `enter` switches (the old "first enter
  locks the filter" step is gone), and `esc` clears the filter before it
  closes. `ctrl+d` forgets and `ctrl+w` cycles the display mode as before.

## Stacked diff view in the TUI

### Added

- **`S` in the full-screen diff view shows every file of the list in one
  scroll.** Each file gets a header line — fold mark, status letter, path
  (`old → new` on a rename) and `+added −deleted` — with its diff directly
  below, so a whole commit, comparison, preview or working-tree section reads
  top to bottom without stepping file by file. The browser UI has had this
  since the previous two waves; the two preferences are remembered
  separately, per machine.
- **Files load as you reach them.** A file is read when it comes within about
  two screens of what you are looking at, at most three at a time, and a file
  arriving above the viewport never moves the line you are reading. A list of
  more than 100 files opens folded, except the file you opened.
- **Each file is set apart.** A blank line runs above every file's header and
  a rule the width of the screen under it, so the stack reads as a series of
  files rather than one unbroken column.
- **Keys.** `n`/`p` step from file header to file header (`ctrl+↓`/`ctrl+↑`
  too); `home`/`end` go to the top and bottom of the whole stack and no
  longer step to another file, since every file is already there; `-` folds
  or unfolds the file under the cursor and `_` does it for all of them; `J`
  lists the stack's files to jump to, typing to filter. `S` again returns to
  the single-file view, on the file you were reading.
- **Working tree.** The stack is the section the cursor is in — all unstaged
  or all staged, never mixed. It follows a live refresh: files that are gone
  drop out, new ones appear in list order, and a file you have already read
  stays on screen while it is re-read, so a background refresh never blanks
  the view. A conflicted file shows as a header with `enter` opening the
  conflict resolver, since a conflict has no plain diff.
- **The `.` menu and the `?` help carry all of it**, and the footer gains
  `[S] stack` — `[e] edit` moved into the menu and the help to pay for it.

### Notes

- In-view search, hunk staging and the changes-only fold stay single-file for now;
  press `S` to go back to one file for them. The stacked view's own model is
  built so each attaches per file later.

## Review notes inside the stacked diff

### Added

- **Review notes work file by file inside a stacked diff.** Every file of the
  stack carries its own note address, so `c` adds a note against the file
  under the cursor, `E` edits and `R` replies there, and each note box is
  drawn under its own file's line — never under another file that happens to
  share the line number.
- **`}` / `{` walk note to note across the whole stack.** When the next note
  is in a file that is folded, the file unfolds; when it is in a file that has
  not been read yet, that file is fetched and the cursor lands on the note as
  soon as it arrives. Nothing has to be armed: every file of the list is
  already in the view.
- **A link or a steering navigate lands on the LINE.** `gg open <link>` and
  `gg session navigate` with a line now put the cursor on that line inside the
  stack, rather than at the file's header — fetching the file first if it has
  not been read. Leaving the stack with `S` likewise keeps the line you were
  reading instead of dropping you on the file's first change.
- **`List notes…` covers the whole stack**, one row per thread with its file
  named, and jumping to one unfolds its file. `Remove all notes…` still acts
  on ONE address, so it clears the file under the cursor and is offered only
  while that file has notes.
- **`ctrl+↑` / `ctrl+↓` step change to change inside the file you are in.**
  Stacked, `n`/`p` step whole files, so the change walk moves one scope in;
  it stops at the file's ends rather than spilling into the next file.
- The footer gains `[c}{] note` in the stacked view, and the `?` help
  describes both the per-file notes and the in-file change walk.
- **The browser UI does the same.** Every file of a stack there loads its own
  notes as its diff arrives and paints them under its own lines; clicking a
  row marks it and makes that file the one `c` / `E` / `R` act on; `}` / `{`
  step through the whole stack's notes; `z` / `Z` fold a thread and all of
  them; and a `gg://` link or a `gg session navigate` with a line scrolls to
  that line inside the named file — unfolding and fetching it first.

### Fixed

- A conflicted file's header in a stack no longer shows `+n −n` counts: its
  body is the "open the resolver" line, not a diff.
- `tui-capture.sh` (dev tool) takes `--state <dir>` and isolates
  `XDG_STATE_HOME` by default, so a capture can no longer write the
  developer's own machine-local UI memory.

## TUI status bar names the commit's author

### Changed

- **The status bar shows the selected commit's author.** While moving
  through the Commits panel, the bottom status line reads branch, short id,
  then author (`⎇ feat · # 1a2b3c4 · @ Ada Lovelace`), and any status
  message now follows that, not the other way round. Error messages still
  lead the line.

## Symmetric merge preview: two branches measured against one base

### Added

- **Symmetric merge preview.** Pick two branches A and B, then name a base
  (there is no default), and gg saves ONE comparison: what A would bring into
  the base against what B would bring into it — two branches that fix the
  same thing, side by side. The entry holds branch names, so it stays live.
  It opens at once, and the Previews list shows it as a `sym` row whose menu
  also opens either side's merge preview. Start it from the TUI's Branches
  pair picker (`m`, `m` → **Symmetric merge preview A, B…**), from `gg web`'s
  branch drag & drop menu or its ☰ menu (**new symmetric merge preview…**),
  or with `gg preview add --symmetric --base <base> <a> <b>`. Saving an
  existing one opens it instead.
- The TUI shows its *comparing…* popup when `enter` opens any saved
  comparison on the Previews tab, not only after marking two rows.
- `gg web`'s branch prompts for a merge preview and a symmetric merge
  preview now suggest branch names as you type, ranked like the TUI (tab
  or enter takes the top one; click takes any). An unknown or repeated name
  is refused INSIDE the prompt, which stays open. Before, the refusal went
  to the status line behind the prompt's dimmed backdrop.
- `gg web`: a link comparison slower than 30 seconds keeps its
  *comparing…* line, now with the time waited, instead of losing it half way.
## `gg web`: the symmetric comparison's direction bar stays on screen

### Fixed

- In the symmetric view of a comparison, the direction bar (old side → new
  side) scrolled away as soon as **‹ change** / **change ›** moved the diff,
  and the toolbar under it jumped up under the cursor. The bar is now pinned
  with the diff header, so the buttons stay where they are.

## `gg web`: the stacked diff in the symmetric comparison

### Added

- **`S` works in the symmetric comparison.** Both aligned file lists stay;
  the middle column becomes one scroll of the rows the filter shows, each
  diffed in the arrow's direction. A header adds the row's `≠ = ◁ ▷` glyph
  and where each set stands (`left in · right deletes`); a file neither set
  has content for is a header with the familiar "neither set has content"
  note and is never fetched. Both lists' highlight follows the file you are
  reading, and a click in either list scrolls to it.
- A filter (`1`–`4`), a flip (`x`), `v`, a narrower window and a live
  refresh rebuild the stack on the file you were reading when it is still
  shown.

### Fixed

- A file near the end of a stack (any set without counts: links, entries)
  could not be scrolled to the top — the pane ran out of scroll, and the
  list highlighted the file above. The stack now ends with a one-pane tail.
- In the **scroll** long-line mode (`w`), a stack whose top file is one
  column wide (a file only one side has — an add or a delete) showed no
  scrollbar, while the two-column files below it had their lines cut off.
  The bars are now sized over every file in the stack, each line against
  its own cell, with a bar per side whenever any file is side by side.
- The scroll-mode bars (diff, stack, file history, blame) are now drawn by gg
  itself — a thumb you can drag, and a track to click. Firefox and macOS draw
  overlay scrollbars that only appear on hover, so the bars looked missing.
- In a stack, every file has its **own** scroll-mode bars, under the file
  (pinned to the pane's bottom edge while the file is on screen): a bar pans
  that file only — the old pane-wide pair moved every file's side at once.

## `gg web`: the stacked diff — every file in one scroll (`S`)

### Added

- **Stacked diff view.** `S` (or the **stacked** chip in the diff toolbar, the
  footer chip, or the ☰ / ctrl+k menus) shows every file of the open commit,
  comparison, merge preview, pull request or working-tree section in ONE
  scroll, the way GitHub's *Files changed* does: a header per file (status,
  path, `old → new` on a rename, `+added −deleted`) with its diff below. The
  header of the file you are reading sticks under the toolbar.
- Files load as they scroll near the view, at most three at a time; a change
  set of more than 100 files opens with every file folded to its header.
  `-` folds (or unfolds) the current file, `_` folds / unfolds all, a click on
  a header folds that one, and **fold all** in the toolbar does the same.
- The file list follows the file you are reading; clicking a file (or `j`/`k`,
  `‹ file` / `file ›`) scrolls to it. In the working tree the staged files and
  the rest are stacked separately; a conflicted file shows its header with an
  **open resolver** button. A status refresh keeps your place and folds.
- The choice is remembered per machine (`stacked_diff` in `/api/uistate`).
  New read-only `GET /api/numstat` (`?sha=` | `?left=&right=` |
  `?wt=staged|unstaged`) answers the header counts — asked only while a stack
  is open.
- Not yet inside a stack: in-view search (`/` says to switch back), review
  notes and the line cursor, inline hunk staging. The TUI gets the stack in
  its own follow-up.

## `gg web`: the symmetric comparison's file lists cut long paths from the middle

### Fixed

- In the symmetric view of a comparison (two aligned file lists around one
  diff), a path too long for its list was cut at the END, hiding the file
  name. Both lists now cut it the way the normal file list does: whole
  directories go from the middle (`src/very/…/elision/file.go`), the file
  name stays, the full path is on hover, and resizing the lists re-cuts it.

## Branch filters: a marker that does not crowd the slot number

### Fixed

- The active branch-filter marker in the Branches / Remotes header (and the
  `gg web` chip) is now `▾` instead of `▽`. U+25BD is an East Asian
  ambiguous-width character, so many terminals drew it two cells wide on top
  of the slot digit next to it, which made the header hard to read.

## `gg web`: drag one Previews row onto another to compare them

Comparing two saved change-sets meant copying one row's link, opening **compare
with link…**, pasting, copying the other, pasting again. The Previews section
now takes the branch list's gesture: **drag** a merge preview or a commit pair
onto another — the row under the pointer is outlined — and the drop opens a
small menu naming the pair in **both directions**, plus **compare and save…**
(asks for a label, saves the comparison, opens it). The comparison is the
ordinary link comparison of the two rows' own links — exactly what each row's
**copy gg link** copies — so two sets land in the ⇄ symmetric view, and the
server stays the one judge of a link: a preview whose branch is gone can be
dragged, and the refusal is said on the op line. A saved **comparison** row
holds two links, so it has no one link to compare: it is neither draggable nor
a drop target (the browser's own no-drop cursor), as is a row dropped on
itself. The way in without a drag is **compare with…** in a preview's or a
pair's right-click menu — the compare dialog, its left field holding that
row's link. Client only: no new route, no new preference.


## Previews tab: mark two rows and compare them

### Added

- In the TUI's **Previews** tab, `space` and `m` mark rows (◉) the way they
  mark commits. The second `space` opens the comparison of the two marked
  rows at once; `m` only marks, and with exactly two marked the `.` menu
  offers **Compare the 2 marked previews** (and **Unmark all previews**).
  `esc` clears the marks; a third `space` is refused with a hint.
- The comparison is each row's own `gg://` link — a merge preview's
  `<target>...<source>`, a commit pair's `@<a>..<b>` — run through the same
  door as `gg compare <link> <link>` and the `#` compare dialog, so the result
  is exactly what copying both links by hand gives, and `.` → **Save
  comparison…** works on it. The upper row is the left side, whichever was
  marked first.
- A saved comparison row (`<left> ↔ <right>`) is already two links and cannot
  be marked; `space`/`m` on it says so.
- A **comparing…** popup (naming the two rows, `esc` cancels) opens the moment
  the comparison starts — a link compare is dozens of git calls, seconds on a
  slow mount, and the view opens only when it lands. It owns the keyboard, so
  a second `space` can no longer unmark the row just marked.

- The TUI's **compare with link** dialog describes its links: under each
  field, what the link IS — `pair: Fix tests…`, `branch: master`, the same
  words the copied-link history shows — and, for a link carrying a landing
  hint, where it came from (`· copied from a saved preview`). Typed, pasted
  and picked links all get it; the row follows its link through `ctrl+s` and
  disappears the moment the field is edited.

### Fixed

- The TUI's **compare with link** dialog is locked while its comparison loads:
  it showed **comparing…** but still took typing, `ctrl+s`, `tab` and the
  arrows, so the form could drift from the comparison about to open. Only
  `esc` (withdraw the comparison) gets through now.

## `gg web`: two change-sets, side by side — the symmetric comparison view

Comparing two change-sets (two merge previews, a commit pair against a
preview, two agents' attempts at one job) used to paint as an ordinary file
list, and that list said it badly: `D` there meant "only the left set touches
this file", a file both sets changed **identically** vanished, a file one set
**deletes** and the other never touched vanished too, and nothing named the
diff's direction.

- A link comparison whose two sides are both *sets* now offers **⇄ symmetric**
  (chip on the comparison's bar, or `v`): the left set's file list on the left,
  the right set's on the right, **row for row**, with one diff between them.
- Each side says what THAT set holds: a normal row (it changes the file), a
  struck-through `D` row (the set **deletes** it), or an inert `· · ·` gap (the
  set does not touch it). A centre glyph sums the row up — `≠` differ, `=` the
  same in both, `◁` / `▷` only one side. Clicking either side selects the row
  on both.
- Filter chips with counts (`1`–`4`): **differ** · **all** · **one side** ·
  **same**. Identical files are dimmed and hidden by default; the counts are
  the summary ("3 differ · 1 same").
- The **arrow over the diff** names the direction — which set is the old side,
  which the new — and a click (or `x`) flips it. The two lists never move; only
  the diff turns around.
- A file with content on neither side (deleted by one set, untouched by the
  other) says so instead of opening an empty diff.
- Opt-in, remembered per user (`/api/uistate`), and off below a 1200px window,
  where the chip is disabled and the classic list shows. The classic view is
  unchanged. Pair landings and comparisons with a whole-tree side do not offer
  it — there are no two member lists to align.
- **The compare-with-link dialog says what its links are.** Under each field
  sits the link's description — `pair: Fix tests to use the right field name`,
  `preview: main...feat/x` — whether it was picked from the history, pasted or
  typed, plus *copied from a saved preview* when it carries that landing hint.
  The field itself still holds the link; two forty-digit ids told nobody which
  change they had picked.
- **Comparing says it is comparing.** Two large sets take seconds: the dialog
  shows a spinner line and disables its button, and the bottom line says
  *comparing… reading both sides* for a saved row or a pair landing too.
- **The file list's header names the kind of screen**: a *preview comparison*,
  *commit-pair comparison*, *link comparison* or *commit pair* badge ahead of
  the two descriptions, with both link texts in its tooltip.
- Under it: `domain.LinkComparison.SymmetricRows()` aligns two bounded sets
  (pure, no git call) and `/api/compare-links` answers them as `sym` beside the
  unchanged `files`. TUI, CLI and MCP are untouched.


## `gg web`: the page notices when the server is gone

### Added

- When `gg web` stops, the page says so. A red bar — **gg web is not
  running** — drops over a dimmed page that swallows every click and key, so
  a dead page no longer looks alive while each action fails on its own with
  an unrelated error. It is not dismissible: nothing can work until the
  server answers, and when it does (restarted on the same `--addr`) the bar
  clears by itself and the page reloads its data.
- Detection never trusts one signal. A dropped event stream or a failed API
  call only starts a probe of the new gate-free `GET /api/ping`; the bar
  appears on the **second** failed probe (~1.5 s), so a repo switch — which
  ends every stream on purpose — never raises it. `ctrl+c` is faster: the
  server now sends a last `shutdown` message on `/api/events` and waits (up
  to 2 s) for it to reach the tabs before exiting.
- After ten seconds down the bar adds a hint: `gg web` picks a new port on
  every start unless `--addr 127.0.0.1:<port>` is given, so a restarted
  server may be at a different URL.

## `gg web`: commit pairs catch up — note total on the row, file actions at `b`, live link comparisons

### Added

- A saved **commit pair**'s row in the Previews section shows its review-note
  total (◆N), as a merge preview's row and the TUI's pair row already did.
  `/api/saved-compares` carries `notes` on a pair row — the root notes along
  `a..b`, never `a`'s own.
- A pair's file rows get **file history / blame at this commit / bookmark
  this file / add to shelf** in their right-click menu, addressed at `b`. A
  link comparison has no single revision to be "here", but a pair landing
  does. A row whose bytes live off that side's own endpoint — a `-u` stash's
  untracked file, kept on a third parent — still gets none of them.
- An open **link comparison follows what moves under it**: when a side names
  a branch tip or the working tree, a live refs/status refresh re-asks the
  comparison with the same two links and, only when the rows differ, swaps
  them in place — the filter, the stage and the cursor's FILE stay, and an
  open diff closes only if its own row is gone. A pair (two frozen commits)
  is never re-asked. Like every live refresh it needs `[refresh] enabled`
  (and `branches_watch` or an interval for ref moves). Known limit: a file
  that was already listed and whose bytes changed again keeps its row, so an
  open diff of it is refreshed by re-opening it.
## `?preview=<id>` — a link copied off a saved Previews entry reveals its row

### Added

- A fourth landing hint, `?preview=<id>`, for the two set-shaped saved entries:
  a merge preview (`gg://r@main...feat/x?preview=<id>`) and a commit pair
  (`gg://r@<a>..<b>?preview=<id>`). It never changes what the link addresses;
  after the usual landing the consumer reveals the saved row — looked up **by
  id, else by the entry holding the same set, else a notice** ("preview <id>
  is not saved here; the link still landed"). The id is a lookup key, never a
  checksum: it hashes link text, which spells the repository differently on
  another machine. A `?preview=` hint with no address is refused by name.
- Producers, entry-level only: the TUI Previews tab's row copy, `gg web`'s
  "copy gg link" on a merge-preview or pair row, and `gg link --preview
  <id|label>` with no path. A typed `<target>...<source>` / `<a>..<b>` and a
  file or line inside a preview stay bare; a two-link comparison has no
  single link and never carries the hint.
- TUI: the Previews tab is left on the revealed row underneath the landed
  view, and closing that view returns the keyboard to it. Web: the row is
  scrolled into view and flashed (the collapsed Previews section opens).
- A hinted link describes as the saved entry's label (`preview: <label>`,
  `pair: <label>`) in `gg links` and the copied-link ring; unsaved, it reads
  as its address does today.

### Changed

- Both steer validators (TUI inbox, `gg web` endpoint) ask
  `model.LinkHintKindOK` rather than retyping the closed set. Embedded
  using-gg skill v90.
## Command palette: type to filter

### Changed

- TUI command palette (`ctrl+p`): just start typing to narrow the commands,
  exactly like the `.` action menu — a case-insensitive substring match on the
  label, the query shown next to the title, `(no match)` when nothing fits.
  `↑`/`↓`/`pgup`/`pgdn` move within the filtered rows, `enter` runs the
  selected one, `backspace` trims the query, and the first `esc` clears the
  filter (the next one closes). `j`/`k` are filter text now, so they no longer
  move the selection.

## Web: the pull-request loading mask no longer covers an open menu

### Fixed

- `gg web`: the mask that dims the panes while a pull request loads shared the
  menus' `z-index` (40) and came later in the page, so it painted OVER the
  main menu, a context menu, the palette and even a decision modal opened
  meanwhile. It now sits at 10 — above the panes' sticky chrome, below every
  overlay — and a static test pins that order.

## `}` / `{` reach a note that sits behind the freshly opened cursor

### Fixed

- TUI diff view: a diff opens with the cursor on its first change block, so a
  review note ABOVE that block was invisible to the first `}` — it found
  nothing ahead, answered "} again → next file with notes" and the second
  press left the file without ever visiting the note (common in a merge
  preview, whose new side is the whole file). While no note of the open file
  has been visited, a `}` with nothing ahead now lands on the file's FIRST
  note, and a `{` with nothing behind on its LAST. Once a note was visited —
  by a jump, a file step's landing, or a cursor parked on one by hand — the
  walk ends where it ends and arms the file step as before; it never wraps.
  `gg session navigate --next-comment|--prev-comment` shares the rule. `gg web`
  already wrapped and is unchanged.
## MCP: `gg_compare_list` — an agent can find a saved preview, pair or comparison

### Added

- `gg_compare_list {}` (read-only): the saved comparisons `gg compare --list`
  prints, one row each with `id`, `label`, `kind` (`preview` / `pair` /
  `comparison`), the entry's `gg://` link(s) and their descriptions, and
  `created`. Until now the MCP surface could only USE a saved entry it had
  been handed — the note tools' `preview` argument takes a preview's or
  pair's id or label, `gg_compare_links` takes a comparison's two links — and
  had no way to enumerate them (`gg_link_list` is the copied-link ring, not
  the saved store). Embedded using-gg skill v89.

## Pull-request search in `gg web`

### Added

- The sidebar's *pull requests* section has a **search** field and a state chip
  (`A` focuses the field, unfolding the section first): it asks the forge for
  pull requests of ANY state — the way to a closed or merged one gg never
  fetched. The text goes to the forge's own search, the chip cycles all →
  closed → merged → open, a bare number looks that pull request up, `Enter`
  searches. The 50 newest-updated matches show in a results block under the
  field (✕ puts it away) and act like list rows: click fetches and opens the
  diff, right-click is the pull-request menu. Opening a result makes it a
  (dimmed) row of the list; the results themselves never join it.
- `POST /api/pr/search` (write-guarded — it spends the forge call) and
  `GET /api/pr/search`, which answers the session's last result and never
  reaches the forge, so a reloaded page shows its results again for free.
  `/api/pr/open`, `/api/pr/revalidate` and the details routes accept the number
  of a searched-only pull request. With no usable `gh` there is no search UI.

## `gg compare --patch` renders any comparison the listing answers

`gg compare` has been total since the links work — any two endpoints or links
compare — but `--patch` was not: it took two ENDPOINTS, so it refused (exit 2)
a side that names a file set, and a reversed live pair.

### Changed

- `--patch` now prints the patch of exactly the rows the default listing
  shows, left → right as typed: a link with a `/<path>` renders that one file,
  an `@<a>..<b>` change-set its members (a `-u` stash's untracked file
  included — bytes come from the member's own source), a change-set against a
  shelf entry both sets, and `@worktree` against a commit the reversed diff.
  Both refusals and their messages are gone. Two whole endpoints still cost one
  git invocation; a file set renders one file at a time.
- `domain.ComparePatchSets` is the total door; the shelf lane and the new lanes
  share one per-member renderer (`patchPerMember`). `model.DiffSpec` did not
  grow a `Reverse` field — rendered per member, a reversed pair needs no `-R`.
- `using-gg` v87.

## A repository git cannot read is no longer "unknown revision"

### Fixed

- `domain.ResolveRev` folded every git failure into "not found", so a checkout
  git could not read (an unreadable object store, a broken `HEAD`) answered as
  if the revision were missing — `gg link resolve` said the repository "does not
  contain commit <sha>" about a commit it holds. An agent branching on that was
  sent after the wrong fault. A missing revision (an unknown name, a gc'd sha,
  a blob, an empty string) is still a clean "not found"; a git failure is now
  an error carrying git's own message, and is recorded in the failure log.
  New git verb `FindCommit` (`rev-parse -q --verify`, exit 1 = not found).

### Changed

- The rule that stops `gg compare --patch` from silently widening a file set
  (a link with a `/<path>`, an `<a>..<b>` change-set) moved from `internal/cli`
  into domain, behind `domain.ComparePatchSets`, and `FileSet.Narrowed` is no
  longer exported — a frontend offering a patch can no longer forget the rule.
  (The entry above then turned the refusal into a render.)

## Pull-request search: closed and merged PRs can be found (CLI + TUI)

### Added

- **`gg pr list --state all|open|closed|merged --search <text> --limit <n>`** —
  any of the three flags turns the listing into a forge search of ANY state
  (default `all`, 50 rows, 1…200, newest-updated first). The text is the
  forge's own search syntax, handed over unparsed (`author:kim`,
  `head:fix/login`, `-label:bug`); a text that is only a number (`123`, `#123`)
  looks that pull request up directly. When the forge has more than the limit,
  `more results — narrow the search` goes to stderr; `--json` stays a bare
  array. The plain `gg pr list` is unchanged.
- **TUI: `A` on the Pull requests tab** (also the `.` menu and the palette's
  *Search pull requests…*) opens a search popup: a prompt with a state chip
  (`tab` cycles all → closed → merged → open) over the result rows, which are
  painted by the tab's own row painter and act like its rows — `enter` opens
  the diff, `i` the details, `y` copies the URL. Closing the diff or the
  details returns to the results; the last search is shown again when the popup
  reopens (session-only, nothing on disk).
- Results are a transient set: a search never adds rows to the normal list. A
  found PR joins it the usual way — opening it fetches `refs/gg/pr/<n>`, which
  makes it a known row until it is forgotten (`d`).
- `forge.Provider.Search(PRQuery)` — the forge-neutral seam (`State`, opaque
  `Text`, `Limit`). The gh provider always passes `--search` with
  `sort:updated-desc` (unless the text brings its own `sort:`): `gh pr list`
  orders by creation date, and by best match once a search is given, so a cut
  at N would otherwise not be the N newest-updated. It asks for one row more
  than the limit to learn whether there is more.

- Opening a found PR arms both its diff and a re-read of the tab's list (that is
  how it shows up there as a known row); the op's follow-up commands are
  batched, so the re-read cannot displace the open.

## A link's bookmark / shelf hint finds its entry past the web's list page

### Fixed

- `gg web` lists 200 bookmarks and one shelf bucket; a `gg://…?bookmark=<id>` or
  `?shelf=<id>` hint naming an entry outside that page landed and then said
  "is gone" about an entry that exists (the TUI, which loads everything,
  revealed it). A miss in the loaded list now asks the store by id —
  `GET /api/bookmarks?id=` / `GET /api/shelf?id=` (every bucket) — and reveals
  the row. "is gone" is said only on the server's 404; a lookup that failed
  says it could not look the entry up. This replaces the page's per-bucket walk.
- A steered commit pair with a branch NAME for one half (`gg session navigate`
  written by hand; a `gg://` link always carries two ids) fell to the web's
  older endpoint-shaped compare and lost what the pair's own lane has — a `-u`
  stash's untracked file, the pair's review notes. The server now freezes each
  half that resolves to its full id before the page sees it, for a posted steer
  and for `gg open --web`'s start-at alike. A half that names nothing is left
  as it came, and the page reports it as before.
## Review notes on a commit pair, in `gg web`

A commit pair opened in the browser — from its Previews row, or landed by a
`@a..b` link (`gg open --web`, `gg session navigate`) — now carries its review
notes, as it already did in the TUI, the CLI and MCP. This closes the agent
hand-off: notes written with `gg note add --preview <a>..<b>` are on screen
when the reviewer lands.

### Added

- ◆N badges on the pair's files, the notes as rows of each file's diff (in the
  first paint), and `c` / `E` / `R` on a new-side line. A note is an ordinary
  committed note on `b`; an old-side line refuses, as in a merge preview. The
  badges follow a note written elsewhere while the pair is open.
- "copy gg link to this line" (and the ◆ note menu's copy row) in a pair diff:
  `gg://…/path@<a>..<b>:N`. An old-side line degrades to the file form.
- `GET /api/pair/notes?a=&b=[&path=]` (two full commit ids), and
  `/api/compare-links` names the `pair` for a pair landing.

### Changed

- "save comparison…" on a landed pair saves a PAIR, not two links — kept as a
  comparison it would re-open without its notes.
- Two TYPED links never arm the note scope, even when they spell a pair (the
  TUI's rule). A row whose bytes are not at `b` — a `-u` stash's untracked file
  — has no note lane.
## Wrap mode wraps on words

`ctrl+w`'s **wrap** display mode used to fill every line to its last column and
break wherever that fell — `https://exampl` / `e.com/spec`. It now breaks at
spaces, in every window that can wrap (panels, popups, the help window, commit
messages, the stash list, the PR hub…):

- A line ends after the last space that fits; only a word wider than the line
  is split. Nothing is dropped or re-spaced, so colours and search hits land
  exactly where they did.
- A **numbered** item (`1. `, `12) `) now hangs under its text like a bullet or
  a quote bar does, instead of under its number.
- **Code views keep the column-exact wrap** — blame, the file preview and
  *View content*: there a line's columns are its meaning.
- In the **PR hub**, code lines, tables and an outdated thread's hunk are no
  longer reflowed in wrap mode: they are cut with `…` (scroll mode shows them
  whole), so a table keeps its columns.
- The label a review thread is summarised by when it opens with a block —
  `suggestion`, `code`, `quote`, `table` — is now translated in the TUI.

## Pull-request text renders as markdown in the TUI

The PR hub popup (description, conversation, verdicts, outdated threads) and
the review-thread boxes inside the PR diff now show pull-request text rendered,
as `gg web` already did — same parser, laid out for a terminal.

- **Inline:** bold, italic, strikethrough and inline code lose their markers
  and take terminal attributes (inline code borrows the string colour); a link
  reads `text (url)` — text underlined, url dim; an image `[image: alt] (url)`;
  `@mentions` and `#123` are bold. They are attributes, not theme colours, so
  the Terminal theme renders them too.
- **Blocks:** headings (bold + underlined), `•` / numbered / `☐ ☑` lists with a
  hanging indent, `│` quotes, rules, fenced code indented and syntax-coloured
  (never reflowed — clipped), tables in aligned columns, and a dim
  `suggestion` caption over a suggestion block (shown, never applied).
- The hub is not pre-wrapped: the popup wraps each row as it draws, so ctrl+t
  maximize re-flows the text; `/` filter and scrolling work on the rendered
  text. An outdated thread's hunk is code and stays literal.
- A thread summarised as **suggestion** no longer repeats that word as the
  block's caption (web and TUI).
- Your own and agents' notes are still shown exactly as typed.

## A file link at a ref or commit describes as its file

### Fixed

- A `gg://` link naming a FILE at a ref, a commit or inside a merge preview
  (`gg://r/a.txt@ref:feat/x`) described as the point it was read at —
  `branch: feat/x` — so comparing one file across two refs was titled
  `branch: feat/x ↔ branch: main` in the TUI and in `gg web`, and `gg links`
  listed the copy under the branch. A path now wins: `file: a.txt`, the label
  the web's copy rows have always recorded. A hint still wins over a path, and
  a stash-shaped pair still reads `stash: <subject>`. Already-recorded history
  rows keep the label they were stored with.

## Pull-request text renders as markdown (web)

A pull request's description, its conversation and review verdicts, and the
review threads inside the PR diff are written in markdown — `gg web` now shows
them rendered instead of as raw text.

- **What renders:** headings, bold / italic / strikethrough, inline code,
  fenced code blocks (syntax-coloured when the fence names a language), bullet,
  numbered and task lists, quotes, tables, rules, links, `@mentions` and `#123`
  references. A GitHub **suggestion** block shows as a captioned code block —
  it is shown, never applied.
- **Links** open in a new tab and only when they are `http(s)`; any other
  destination is shown as text (`javascript:` and `data:` ones not at all).
  **Images are never fetched**: `![alt](url)` becomes an `[image: alt]` link.
  Raw HTML in a comment is shown literally, never interpreted.
- **A thread's bold summary line** follows the markdown: a comment that opens
  with a suggestion, a quote or a table is summarised as `suggestion` /
  `quote` / `table` rather than by a line of backticks, and its body stays
  whole. Plain-prose comments split exactly as before.
- **Unchanged on purpose:** your own and agents' review notes are shown exactly
  as typed; `gg pr view` / `gg pr comments` keep the raw markdown, and the note
  JSON handed to agents (`gg note list --json`, MCP) carries no parsed trees —
  a forge thread's `rationale` there is still raw markdown. Its one-line
  `summary` is the exception everywhere: it is now plain text with the markers
  stripped (`**Fix** \`x\`` reads `Fix x`), or the label described above.
- One parser, in Go (`internal/markdown`, no new dependency): the page is sent
  a parsed tree and only paints it, escaping every leaf — there is no markdown
  parser and no HTML sanitizer in the browser to get wrong.

## Compare with link… in `gg web`, and the whole Previews tab

The browser gets the dialog the TUI has, and its Previews tab now lists
everything the store holds.

- **compare with link…** (the command palette or the ☰ menu): two `gg://` link
  fields. **↓** (or ▾) lists the links you copied — in the web, the TUI or the
  CLI — and a pick fills the field without comparing; **ctrl+s** (or ⇅) swaps
  the sides; an error is shown under the field it belongs to.
- **A base row** appears under a link to a branch, a tag or a whole commit,
  prefilled with its upstream (else the trunk), or the commit's parent.
  **enter** on it (or **bound**) rewrites the link — `@<base>...<branch>`,
  target first, or `@<parent>..<full sha>`. Nothing is rewritten until you do.
  The page has no link parser, so the server classifies and rewrites
  (`GET /api/link-base`, over `model.Link.WithBase` — the one rewrite): a link
  typed in the browser and one typed in the TUI cannot bound differently.
- **One door.** `GET /api/compare-links` runs `domain.CompareLinks`, as the CLI,
  MCP and the TUI do. It takes two link texts, a saved id, or two full commit
  ids, so the dialog, a saved row and a `@a..b` landing are one lane.
- **The result** is a comparison screen whose files each read from the right
  place: a `-u` stash's untracked file lives on the stash's third parent, and
  its row says so. **save comparison…** on its bar keeps it (an empty label
  takes the store's default).
- **The Previews tab** lists saved **commit pairs** (`a..b`, with their file
  count, or which side is missing) and saved **comparisons** beside the merge
  previews: click to open; right-click for rename, save reversed, copy gg link
  (— left / — right on a comparison) and remove. They are the entries
  `gg compare --save` / `--list` and `gg preview add a..b` write.

### Fixed

- **A `gg://…@a..b` link to a `-u` stash, opened in `gg web`, did not list the
  stash's untracked files.** The landing went through the endpoint-shaped
  `/api/compare`, which cannot see a third parent; it now goes through the door.
  (The TUI's half of this was closed in the compare-dialog work.)
- **A renamed file's left side read the wrong path** in a stored-entry
  comparison: `/api/entry-diff` read both sides at the NEW path, so the old
  revision had nothing there and the file looked wholly added. It takes
  `old_path` now.

## Review notes on a commit pair

A commit pair — saved in the Previews tab, or just named by a
`gg://<repo>@<a>..<b>` link — is now a **note scope**, exactly like a merge
preview: an agent annotates the diff, you read the notes inside it.

- **Nothing new is stored.** A pair note is an ordinary committed note on the
  newer commit `b`, new side: it shows wherever `b` is shown and outlives the
  saved entry. Notes are gathered along `a..b`, so one written on an
  intermediate commit shows too (as *outdated* when `b` changed its lines). The
  older commit `a` is not addressable (exit 2), the rule a preview and
  `gg review a..b` already follow.
- **CLI:** every `gg note` verb and `gg session highlight add` accept a
  change-set link (`gg note add gg://repo/path@a..b:42 …`, `#N` numbered over
  the pair's own patch); `gg show <pair link>` still refuses. `--preview` now
  takes `<a>..<b>` or a saved pair's id/label on `gg diff`, `gg note
  add|list|apply`, `gg review` and `gg link`; `gg preview diff <pair>` prints a
  saved pair. One parser (`domain.NoteScopeResolve`) serves the CLI and MCP.
- **MCP:** the note tools' `preview` argument takes the same pair forms.
- **TUI:** opening a saved pair — or landing on a pair link through `gg open` /
  the `#` prompt — arms the notes: `◆N` on the Previews row and per file,
  note boxes in the diff, `c` to add, `}` / `{` to step, and *Copy link* yields
  the pair link with path and line. The scope arrives by its own message, gated
  on the two commits the view shows, so it does not depend on which opener
  built the view.
- A reversed pair (`b` an ancestor of `a`, what `s` saves) has an empty `a..b`;
  the scope always includes `b` itself so notes written to it still show.

## Compare with link… — any two `gg://` links, compared inside the TUI

**A palette command compares two links.** *Compare with link…* (`ctrl+p`) opens
a dialog with a left and a right `gg://` link: type them, paste them, or press
`↓` to pick from the links you copied. `ctrl+s` swaps the sides; `enter` on the
right link compares. A side that fails says why **under its own field**. The
result opens in the files view; `esc` there returns to the dialog with both
fields intact.

**The base picker.** A link that names a whole branch, tag or commit gets a
**base row** under it, prefilled and labelled with where the suggestion came
from: the branch's *upstream*, else the *trunk* (origin's default branch, else
a local `main`, else `master` — never the branch itself), or a commit's
*parent*. The row is an offer — tabbing through it changes nothing. `enter` on
it rewrites the link field into the bounded link: `@<base>...<branch>` (target
first, git's own three-dot order) or `@<parent>..<sha>` with the full sha. The
comparison then lists only what that branch or commit changed; leave the row
alone to compare the whole tree. `tab` completes a base you typed against the
branch names. There is no dialog state a `gg compare <left> <right>` could not
spell.

**Save it, find it again.** `.` → *Save comparison…* in a link comparison
stores its two links (an empty label takes a default; saving it twice names
the existing entry). The **Previews** tab lists saved comparisons beside merge
previews and commit pairs, as `<left> ↔ <right>`: `enter` runs it again, `e`
renames, `d` removes, `s` saves it reversed, and the `.` menu offers *Copy
left link* / *Copy right link*. A comparison whose link no longer resolves
keeps its row and says why when opened. These are the entries
`gg compare --save` / `--list` / `--saved` already wrote and read — one store.

**A stash link landed in the TUI now shows its untracked files.** `gg compare
<stash link>` listed a `-u` stash's untracked file while the same link pasted
into `#` (or opened with `gg open` / `gg session navigate`) did not: landing a
change-set was a two-commit tree diff, which cannot contain them. Landing now
goes through the same comparison the CLI runs, so both frontends give one
answer; the `gg session` reply is sent once the view has actually opened.

**bookmark ↔ shelf compares a commit against a file.** Picking a commit
bookmark and then a shelved *file* (or the other way round) was refused; the
two entries are now compared as links — a whole tree against one member.
Commit against commit goes the same way, file against file keeps its two-ref
diff (the two paths may differ), and a bookmark whose commit is gone still
says so in gg's own words.

**Fixed: `gg_compare_links` (MCP) compared the whole tree for a file link.** A
local-form link (`gg:///path/to/checkout/f.go@<sha>`, what every copy row emits
in a checkout with no remote) holds its checkout and its file undivided until
the link is *located*. The MCP tool evaluated without locating, so comparing
`…/a.txt@c1` with `…/a.txt@c2` listed every changed file, not `a.txt` — a wrong
answer with no error — and comparing two *different* files of one checkout was
refused as "different repositories". Both were proven against the shipped tool
before the fix.

Under the hood: `domain.CompareLinks` (and its one-sided half, `EvalLinkText`)
is now the one door from link text to a comparison — CLI, MCP and TUI all call
it, and an archtest forbids a frontend calling `EvalLink` itself.
`model.Link.BoundKind` / `WithBase` and `domain.SuggestBase` carry the base
picker and are what the web dialog will reuse.

## Copy no longer trusts a dead `WAYLAND_DISPLAY`

On WSL every copy action could paint a green "Copied" while the clipboard never
changed, with no notice. `WAYLAND_DISPLAY=wayland-0` was set, but
`XDG_RUNTIME_DIR` (`/run/user/<uid>`) did not exist — the live socket sat in
WSLg's own `/mnt/wslg/runtime-dir` — and WSL interop was off, so `clip.exe` was
rightly skipped. gg took the variable's word, selected a `wl-copy` that could
not connect, and the OSC 52 fallback reported success.

- The display now resolves against **live sockets only**: the inherited value
  when its socket exists, else a `wayland-N` in the runtime dir (the tmux
  case), else one in `/mnt/wslg/runtime-dir`.
- The `wl-copy` child is handed the display that resolved whenever it differs
  from the inherited one — it used to get it only when the variable was empty,
  so a set-but-dead value was inherited and failed.
- When no socket is live anywhere, `wl-copy` is not selected at all, so the
  existing "no clipboard" / WSL-interop notice can fire instead of a false
  "Copied".

## Saved commit pairs

The diff between two commits can now be **saved and named**, beside merge
previews. In the Commits panel mark two commits with `m`, open the `.` menu
and pick **Save to previews** (or **Save reversed to previews**); the entry
appears in the **Previews** tab as `label  <a7>..<b7>  N files`. `enter` opens
the diff (titled `Saved diff: <label>`), `e` renames, `d` removes, `s` saves the
reversed pair, and the row's copy-link action yields `gg://<repo>@<a>..<b>` —
a link `gg diff`, `gg open`, `gg compare` and an agent can all take.

- **The two commits are FROZEN.** Whatever was marked — even a branch tip — is
  stored as a full sha, so the entry never follows a branch. A moving
  comparison is what a merge preview is for. The direction is older → newer,
  exactly the one *Compare selection* diffs in; `space` is unchanged and still
  only opens the diff.
- The rows show only while **exactly two commits** are marked: a ◇ Working
  tree / ◇ Staged row cannot be frozen, and a 3+ range is a different
  change-set.
- A commit that is no longer in the repository (a gc, another clone) leaves the
  entry listed as `missing commit: <sha7>`; it cannot open but can still be
  renamed or removed.
- CLI: `gg preview add [--label <text>] <a>..<b>` (one argument holding `..`;
  any rev is accepted and frozen), and `gg preview list | show | rename | rm`
  cover both kinds. `list` keeps its seven columns — a pair prints its two full
  shas where a preview prints branch names, state `pair` (or `missing`), ahead 0.
- No new store: a saved pair is a set-shaped `savedcompare` entry
  (`Left: gg://<repo>@<a>..<b>`, no right half), the same shape a merge preview
  has — so `gg compare --list` shows it, and a pair and a preview are already
  comparable with `gg compare <link> <link>`.
- Not in this change: the web Previews tab, review notes inside a saved pair,
  and a `?preview=<id>` landing hint.

## Links in, links out — the TUI copies, records and re-opens `gg://` links

**The TUI now records every link it copies.** It was the one frontend that
never did: `gg links`, the web's history and the MCP list only ever showed
links copied from the CLI or the browser. Recording happens at the TUI's single
clipboard writer, so no copy row can forget — and it happens *before* the
clipboard write, whatever its outcome, because a broken clipboard (WSL interop
down) is exactly when the history is the only place the link survives.

**New copy surfaces.** `.` → *Copy link* on a **branch**, **remote-branch** or
**tag** row copies `gg://<repo>@ref:<name>` — the name rides, so the link
follows the branch. On a **stash** row it copies the change-set the stash holds,
`gg://<repo>@<parent>..<stash-sha>`: both halves resolved, never `stash@{N}`,
which every push and drop renumbers. **`L`** in the bookmark and shelf
switchers copies that entry's link with its `?bookmark=` / `?shelf=` landing
hint.

**The `#` prompt picks from what you copied.** `↓` moves into the last twenty
copied links (newest first, from any frontend); `enter` goes there. `esc` or
`↑` on the first row returns to the field, and typing always lands in it.

**A stash link means "what I stashed" — including untracked files.** A `-u`
stash keeps its untracked files in a third, parentless parent that
`<parent>..<stash>` cannot see, so a comparison silently omitted them (spec
§3.4, deferred since the algebra landed). Such a pair now enumerates them as
additions, read from that parent. The rule is structural — three parents, the
first is the pair's `a`, the third is a *root* — so an octopus merge, which
also has three parents, is untouched.

**`gg compare --remove <id|label>` and `--rename <id|label> <new-label>`.** Both
domain verbs existed with no CLI caller; removing a saved comparison meant
editing `savedcompare.toml` by hand.

Under the hood: `domain.DescribeLink` is now the one describer behind every
history row (it lived unexported in `internal/cli`, out of the TUI's reach),
and a member's bytes are read through `FileSet.Source(path)`.

## Web: the pull-request details popup opens at once, cached

Opening a PR's **details** used to show nothing for the seconds the forge
took. The popup now opens immediately with a loading line inside; a PR whose
details were read before shows its **cached** copy at once (`⟳ checking the
forge for changes…` under the title) and is replaced by the fresh read when it
lands — the scroll position stays. If the forge cannot be reached the cached
copy stays, with the reason; with nothing cached the popup says why. The
cache is the domain's shared PR cache (`PullRequest` now feeds it;
`PRDetailsCached`), served by a new cache-only `GET /api/pr/details` — the
forge-spending read stays the guarded POST.

## Web: a cut files-pane title shows whole on hover

The files pane's title is one elided line, and a pull request's (`PR #n · title
(source → target)`) never fits: hovering a CUT title now shows it whole (every
mode's title, not just a PR's). On a merge preview / PR the bar's file count no
longer shrinks to `all…` — the note beside it is what elides — and says what it
is on hover.

## Pull requests in the web UI: review threads, note folding, details

**A pull request's review threads now show inside its diff in `gg web`**, as
read-only note boxes (teal, titled `review · author · age · file R12`) on the
line they were written on — left-side comments included, and a comment on the
whole file leads the file. They can be folded and their place copied as a gg
link; they cannot be edited, answered or removed, the agent-notes switch (`a`)
never hides them, and `c` still adds a note of your own beside them. The file
list's `◆N` badges count them.

**Every note box in the web folds to its title line** — click the title, or
`z` for the note you are on and `Z` for every thread of the file (the TUI's
`o` / `O`; `o` is the web's sort key). The ◆ menu has the same row. A pull
request's *resolved* threads start folded; a fold you made by hand survives a
comment re-poll.

**`details…`** (a pull request's right-click menu, or the `details` chip on its
open diff) opens an overlay with the description, the conversation with each
review's verdict, and the *outdated* review threads — the ones the forge can no
longer place on a line — each with the hunk it was written on. `j`/`k` scroll,
esc or a click outside closes it.

Comments are read from the forge right AFTER the diff opens (the click path
stays local) and again on every `[refresh] prs` tick or **⟳**; the diff
redraws only when something changed. A PR diff's lines and notes copy a proper
link again: `gg://repo/file@main...refs/gg/pr/7:3`.

Under the hood: `domain.PreviewNotesAt` — the diff-less read the web, the CLI
and MCP use — now carries the forge's threads like the TUI's read always did
(`gg note list --preview … --file x` lists them too). The wire note gained
`read_only`, `resolved`, `file_level` and `created`. New routes, all keyed on
the PR NUMBER: `GET /api/pr/notes` (cache only — a GET never calls `gh`) and
the two that do spend a forge call, as guarded POSTs:
`/api/pr/comments/refresh` → `{changed}` and `/api/pr/details`.

## Pull requests in the web UI (list, open, forget)

**`gg web` lists the repository's pull requests** in a new sidebar section,
*pull requests*, right under *previews* — read-only, like the rest of the
feature, and only when a usable `gh` is found (without one the section is never
shown; there is no notice). Rows lead with the review verdict (`✓` approved ·
`✗` changes requested · `●` review required — the TUI's `…` reads as a
truncation in a browser — · `draft`); a pull request gg
already knows stays listed, dimmed, after it is closed or merged. **Click**
fetches the head into `refs/gg/pr/<n>` and opens the PR's diff (`base…head`,
titled `PR #7 · title`) on the merge-preview compare screen; a closed or merged
PR whose head is already here opens without a fetch. **Right-click**: copy URL,
forget. The header's **⟳** re-reads the list, and the server re-reads it every
`[refresh] prs` seconds (300; `0` = off) **whatever `[refresh] enabled` says**
— every open tab follows through the live stream.

**Opening a pull request is cached, and says that it is working.** Every
open used to cost two `gh` round trips before git even started, then a network
fetch — seconds with nothing on screen. Now a pull-request cache in the domain
layer (so the TUI and the web share it) serves the head sha from the listing
and the base repository from the session: a PR whose head is already local
opens **at once** from what is here, and the forge is asked *afterwards*, in
the background — only a head that really moved is fetched and the diff
re-opened (`PR #7 has new commits — updating…`). Cached PRs nobody used for
five minutes are evicted; the fetched refs themselves never are. On lazygit a
repeat open went from ~4 s to ~50 ms. While a first open runs, `gg web` masks
the panes with *fetching pull request #7 · title…* (click to dismiss) and spins
the row; the TUI says `fetching PR #7…` then `opening PR #7…`. The PR diff's
filter bar no longer shows two dead, elided *only …* buttons — it reads
`all (N)` plus `source → target · read-only` (merge previews get the same
treatment) — and right-clicking the PR's header opens the PR menu instead of
the browser's.

The page names a pull request by its **number** and nothing else: the pair is
resolved server-side, so no ref or sha a browser sends ever reaches git, and a
`GET` never calls the forge (the list is a server-side cache with one lane that
talks to `gh`). Review threads inside the diff, note collapse and the PR
details view are the next plan; until then a PR diff carries your own notes on
its head commit and refuses *copy link*.

## Saved comparisons absorb merge previews

`internal/savedcompare` is now the one store behind both saved comparisons and
saved merge previews. An entry is a **pair** of `gg://` links or a **set** (one
link — which is what a merge preview is: "everything `feat/x` would bring into
`main`"). Links are stored unresolved, which is what lets a saved preview keep
following its branches as they move.

**Your saved merge previews are CONVERTED, not discarded.** The design
originally called for deleting `previews.toml` after asking. Converting turned
out to be both cheaper and lossless: ids, labels and creation times are carried
across verbatim, so `gg preview <id>` keeps working, and preview notes need no
migration at all because they key on branch names. It also fixes a real hole —
the format marker is a git ref inside `.git` while the data is machine-local,
so one checkout opened from two environments (a Windows drive reached from WSL,
say) would have had one side's migration silently orphan the other side's file.
The conversion runs per machine, the first time gg opens that repository.

New CLI surface:

- `gg compare --save <label> <left> [<right>]` — run the comparison and keep
  it. Both sides are stored as links whatever you typed, so `bookmark:<id>`,
  `shelf:<id>`, `@staged`, `@worktree` and a bare commit-ish all become links.
  stdout is unchanged (still the changed-file list, still pipeable); the saved
  id is reported on stderr.
- `gg compare --saved <id|label>` — re-run a stored comparison; it prints
  exactly what the original invocation printed.
- `gg compare --list` — `<id>\t<label>\t<left>\t<right>` per row, empty right
  for a saved preview, nothing at all when none are stored.

Under it, a migration now names its own action: `engine.ApplyMigration` runs
the `MigrationAction` it was handed instead of hardcoding ref deletion, and
`preflight` gained a machine-local legacy-store probe. A `Migration` says
whether it is `Lossless`; the zero value asks for consent, so a migration that
forgets to declare falls toward the consent screen rather than past it.

## [Unreleased]

- **Pull-request review comments inside the PR diff — and any note box now
  collapses.** Open a pull request from the Pull requests tab and its review
  threads appear on their lines, drawn by the same note boxes local review
  notes use: `review · <author> · <age> · <path> R<line>` (`L<line>` for a
  comment on the old side, in the left pane; `· resolved` when its reviewers
  closed it), replies indented. A comment on a whole file sits at the top of
  that file. The file list wears the usual `◆N` badges, and `}` / `{`, the
  in-view search and **List notes…** (which marks them `review`) all include
  them. They are **read-only**: `E`, `R` and *Delete note* are not offered on
  a forge thread (the diff says "forge comments are read-only"), *Remove all
  notes…* never counts them, and the domain rejects a `forge:` id outright —
  gg still writes nothing to the forge. Your own notes on the same lines work
  as before. **Collapse** is generic: `o` folds the note at the cursor to one
  row (`▸ author: summary (2 replies)`), `O` folds or unfolds every note in the
  view, both also in the `.` menu; it is view state, nothing is stored, and a
  thread the forge marks resolved starts collapsed (once — a reload never
  re-folds what you opened). The comments are fetched *after* the diff opens
  (opening never waits on `gh`), re-read every `[refresh] prs` seconds while
  the PR diff is open (a tick of its own — the ordinary background refresh
  stands down under an open diff), and on `r` in the PR's diff or file list;
  the cursor, scroll and collapse state survive a reload. `i` in the PR's diff
  or file list opens the PR hub and `esc` returns. **Copy link** (`L`) on a PR
  diff yields `gg://…/<base>...refs/gg/pr/<n>`, which any checkout resolves
  after `gg pr fetch <n>`. Outdated threads stay in the hub.

- **Tests: a tui test no longer deletes its repo under a running git.** A test
  that only asserts "the op started" returned while `startOp`'s goroutine was
  still running git, and `t.TempDir`'s cleanup lost the race on a loaded CI
  box (`unlinkat …/.git: directory not empty`, first seen on
  `TestSKeyOnLocalBranchStillSmartSwitches`). Every real-git repo handle in
  the tui tests now comes from `testRepo`, whose runner refuses new git
  invocations and waits out the in-flight ones before the temp dir is removed.
  Test-only; no production change.

- **Pull requests in the TUI: a fifth left-top tab, a PR hub popup, and a
  poll of its own.** When a forge CLI can read the repository's pull requests
  (GitHub's `gh`, signed in — probed once at startup, off the UI thread), the
  top-left box grows a **Pull requests** tab beside Branches / Remotes /
  Worktrees / Previews (`PR` in the header; `ctrl+←/→` or a click reaches it).
  Without a usable `gh` there is no tab, no key, no notice and no further call.
  Rows read `#<n>  <status>  <title>  <author>  <source → target>` — the status
  leads (`✓` approved, `✗` changes requested, `…` review required, `draft`)
  because the narrow column cuts a row's tail. A PR gg already knows never
  disappears when it closes: it stays, dimmed, with `merged` / `closed` /
  `unavailable` as its status. `enter` fetches the PR head into the private
  `refs/gg/pr/<n>` (fork PRs too, through your own remote) and opens
  `base…head` on the merge-preview surface, titled `PR #<n> · <title>`, with
  everything that view has (diff, blame, history, notes, search). `i` opens the
  **PR hub**: title, state line, URL, the description as plain wrapped text,
  the conversation with review verdicts, and the *outdated* review threads with
  the tail of their hunk — `/` filters, `ctrl+t` maximizes, `s` saves, `y`
  copies the URL, `r` reloads, `esc` returns to the tab. `y` on a row copies the
  PR URL; `d` *forgets* a merged/closed/unavailable PR (drops the private ref
  and the row — nothing on the forge changes); all four are in the `.` menu,
  the footer and `?` help. The list is re-read by `r` and in the background
  every **`[refresh] prs`** seconds — default `300`, `0` = off, floored by
  `min_seconds`, and **independent of `[refresh] enabled`**: remote data has no
  file watcher, so the PR poll is its own switch (it is a row in Settings →
  Refresh rates). A failed re-read keeps the previous list and shows the
  failure in the tab header (`! github: …`); an empty tab shows it with
  `[r] retry`. `gh` now always runs with `GH_PROMPT_DISABLED=1` and
  `GH_NO_UPDATE_NOTIFIER=1`, and its calls appear in the operation log. Still
  read-only; inline comments as note boxes are the next cut.

- **Pull requests, read-only (`gg pr`) — the core of the forge integration.**
  gg can now read the current repository's pull requests through the forge's
  own CLI (GitHub's `gh` today), and never writes to the forge: nothing is
  posted, edited, resolved or submitted. `gg pr list` prints the open PRs,
  newest-updated first (`#<n> <state> <author>  <source> → <target> [draft]
  [<review state>]  <title>`, a fork head as `owner:branch`); `gg pr view <n>`
  adds the description, the conversation (general comments and review
  verdicts, oldest first) and the *outdated* inline threads with their
  original line and hunk tail; `gg pr comments <n>` prints the inline and
  file-level threads that still have a position (`a.go:10-12 (new) carol
  [resolved]: …`, replies indented). All three take `--json`.
  `gg pr fetch <n>` brings the PR head — fork PRs included — into the private
  ref `refs/gg/pr/<n>` (local only, never pushed, never decorated in the
  graph, a no-op when already current), fetching through whichever configured
  remote names the base repository so your own transport and credentials are
  used; read the change with `gg diff <target>...refs/gg/pr/<n>`.
  **A PR gg knows never disappears because it closed**: one that was listed
  open earlier in the session, or that you fetched (in any session — the ref
  is the record, there is no state file), stays listed marked `closed`,
  `merged` or `unavailable` until `gg pr forget <n>` drops it.
  Detection runs **once per session**: `gh` must be installed, logged in and
  able to read this repo's PRs, otherwise the feature is simply off (the CLI
  says why; the TUI will show nothing — the new *silent* preflight feature
  kind raises no notice). Comment reads are per PR and single-page: 100
  threads × 50 comments, 100 conversation comments, 100 reviews, with a
  visible "truncated" marker beyond. Everything above one `forge.Provider`
  interface is forge-neutral, so GitLab/Gitea are one more implementation.
  The TUI PRs tab, the PR hub popup and inline comments as read-only note
  boxes follow in the next two stages.

- **Fixed — web: clicking a shelved commit did nothing once the original
  commit was gone.** The browser opened the ORIGINAL commit by hash; after
  the rebase + gc that is the usual reason to shelve, that request 404'd
  into an unhandled rejection and the click was silent — while the TUI
  opened the entry's frozen files. The click (and a new **browse the frozen
  files** menu row) now opens the frozen members against the working tree,
  the TUI's `enter`; **show the original commit** stays in the menu.
- **A bookmark that points at nothing any more says so — in both frontends,
  for ten seconds.** A bookmark is a pointer: once its commit or blob is
  rebased away, the web did nothing and the TUI opened a view holding git's
  raw `bad object` / `cat-file … bad file`. One check, `domain.BookmarkProbe`
  (`GET /api/bookmarks/check` on the wire), now answers both with the same
  sentence — `commit 1f0726e is no longer available`. The web shows it as a
  new pop-up toast (bottom right, 10 s, hover holds it, click dismisses, git's
  own words as a dim detail line); the TUI stays on the bookmark switcher and
  shows it as a STICKY status notice that survives keypresses for 10 s
  instead of dying on the next key. Any commit opened by hash in the web
  (links, reflog, tags) reports a missing commit the same way.

- **Web: in-view text search in the `?` help popup.** The help overlay now
  takes the same `/` `@` `]` `[` search as the diff pane and blame: `/`
  opens a bar under the title, typing re-finds the help's rows (headings
  included) case-insensitively, tints every hit — inside bold and code
  markup too — brightens the current one and scrolls it into view;
  `enter` keeps the query, `]` / `[` step with wrap, `esc` clears a kept
  query before a second `esc` (or `?`) closes the help. A query never
  survives a close. The TUI's `/` in its help viewer, in the browser.

- **Web: an opened diff or blame takes the keyboard.** Opening a file's diff
  (by mouse or `enter`) or the blame overlay left the browser's focus on the
  file row or the button that opened it, so `↓`/`↑` moved the file cursor
  behind the diff and `PgUp`/`PgDn`/space scrolled nothing. The content now
  takes focus when it opens (and on a click inside it), and in the diff
  layout `↑`/`↓`, `PgUp`/`PgDn`, `Home`/`End` always scroll the diff — the
  TUI's `↑↓` there — wherever the mouse left the focus; `j`/`k` still walk
  the file list behind it. The blame overlay scrolls for the same keys.
  `enter` in the in-view search bar hands the keys back to the content, not
  the page.

- **Web: in-view text search in the diff and in blame (`/`, `@`, `]`, `[`).**
  The browser UI now has the TUI's in-view search: in an open diff, or in the
  blame overlay, `/` opens a search bar under the toolbar (`@` opens it
  searching backward) and every keystroke re-finds the visible text
  case-insensitively, tints every hit, brightens the current one and scrolls
  it into view — from where you were reading, not from the top. `enter`
  keeps the query and hands the keys back to the view, `]` / `[` step to the
  next / previous hit (wrapping; in scroll mode the side's pan follows the
  hit), `esc` while typing puts the view back where it was, and `esc` on a
  kept query clears it — only the next `esc` leaves the diff or closes
  blame. The bar counts `hit/total` (`0/0` for no match). As in the TUI it
  is an in-view search: in **changes only** mode the folded lines are not
  searched, and a row whose two sides carry the same text is counted once
  and painted in both columns. Toggling `f`, a resize or a notes refresh
  re-finds; stepping to another file starts with no search. The footer's
  `/` chip reads **/ find** while a diff is open (the commit filter it names
  elsewhere has no list to filter there), and the `?` help and the blame
  hint line document the keys.

- **Fix: a note jump shows the NOTE, not just its anchor line.** `}`/`{`
  land on the line a note hangs off, but a note's box renders *after* that
  line and the cursor move scrolls only far enough to put the **anchor** on
  screen — parking it on the bottom row with every row of the box below the
  fold. The jump was landing correctly and showing nothing, which reads as a
  jump to nowhere; most visible in a merge preview, whose new side is the
  whole file at the tip, so an agent's note can sit a hundred lines from any
  hunk. The jump now runs the same `revealCursorNotes` scroll the async notes
  load already used, so the box that was jumped to is on screen. Covers the
  in-file walk and the file step's landing alike.

- **Fix: `}`/`{` land ON the note in the next file.** Stepping to the next
  (previous) file that carries notes reopened that file and left the cursor
  wherever the loader parked it — the first change block — which in a merge
  preview, where the note may sit hundreds of lines away in an unchanged run,
  reads as a jump to nowhere near any note. Worse backwards: `{` landed above
  the previous file's notes, so the next `{` found nothing before the cursor
  and dead-ended on "no previous file with notes" instead of walking back
  through them. The step now parks its landing (the file and its notes both
  load asynchronously, so the line cannot be chosen at key time) and, when
  that file's notes arrive, puts the cursor on its **first** note for `}` and
  its **last** for `{`, expanding a fold that hides it exactly as `}` does
  inside one file. Any key the user presses in the meantime spends the parked
  landing, so a slow notes load can never yank a cursor they have since moved.

- **Fix: a handed-over terminal wraps again.** Since the 2026-09-16 wide-glyph
  fix ran the TUI with the terminal's automatic line wrap (DECAWM) off, every
  child gg suspended itself for — the editor, the ctrl+o subshell and its
  one-shot command, the external viewer, a terminal-mode conflict/commit tool
  — inherited a non-wrapping terminal: the subshell clipped long lines at the
  right edge, and Junie's full-screen renderer (26.9.7, which advances rows
  by letting the terminal wrap) painted its whole grid onto the top row, so
  "Junie (yolo)" for a conflict showed one line and nothing else. Every
  handover now rides one path that switches wrap on before the child starts
  and off again the moment it exits (also when it fails to start or exits
  non-zero), so the clip guard still holds for the rest of the session; a
  test forbids a raw `tea.ExecProcess` in the TUI package.

- **Blame: highlight lines by commit age (TUI + web).** In the blame view
  `d` asks for an age filter and tints every matching line across gutter and
  code, so the fresh — or the ancient — edits in a file stand out at a glance.
  `-7d` is younger than a week, `+30d` older than a month, `+1d -7d` the lines
  between (both bounds inclusive, order-free); a bare span means younger than,
  so `7d`, `1d 3h 5m`, `36h`, `90m` still work, a bare number is days and a
  bare unit is one of it (`+w`). Age is measured from now, not from the
  blamed revision; uncommitted lines are age 0, so they match a `-` bound and
  never a `+` one. `D` turns it off, `d` again edits; the highlight is OFF
  whenever blame opens, only the last text is remembered as the dialog's
  prefill (the first typed rune replaces it). The TUI shows the filter
  (`+1d -7d`) in the header beside the search badge; the web blame overlay
  takes the same keys and shows it in its title. Tint colour: the new theme
  role `blame_recent_bg` (dark and light defaults; under the
  inherit-everything `terminal` theme the lines go bold instead). Minutes are
  `m` here — the branch-filter age grammar, where `m` is months, is a
  different field and unchanged. New DAG leaf `internal/timespan` owns the
  grammar; the browser runs a port pinned to the Go conformance table.
- **`gg links`, and a link history behind it.** Every "copy gg link" action
  now records the link it copied, with the label the surface it came from
  gave it (`bookmark: <name>`, `commit: <short> <subject>`, `file: <path>`).
  `gg links [--json]` prints the ring newest-first, twenty rows, re-copying a
  link moving it to the top rather than adding a second row. The browser
  records through `POST /api/linkhist` and reads through `GET` — never
  browser storage, because `gg web` binds a random port every run and
  anything kept per-origin would be gone on the next start. The CLI and the
  web write the same per-repo ring, so `gg links` lists what you copied in
  the browser.

- **`gg open` on a link with no line opens the file.** `gg link <path>`
  prints exactly that shape, and opening it used to be refused — gg would not
  accept a link it had just printed.

- **Branch-tip and change-set links reach every verb that can honour them.**
  `@ref:<name>` and `@<a>..<b>` now navigate: `gg diff`, `gg open` and
  `gg session navigate` take both, in the TUI and in `gg web`. `gg show`,
  the `gg note` verbs and `gg session highlight` take a ref and refuse a
  change-set (exit 2): a change-set's only single commit is its newer end,
  and anchoring there would silently widen a bounded set of files into a
  whole tree.

- **`gg link resolve` tells a branch tip from a change-set.** It answers
  `ref <name>` or `pair <a>..<b>` (and carries `ref`/`pair_a`/`pair_b`/the
  hint in `--json`). Both shapes previously resolved to identical output —
  the one field that distinguishes them was the one you could not see.

- **The `?bookmark=`/`?shelf=` hint is honoured on navigate.** A link copied
  from a bookmark or shelf row lands where it always did and then reveals
  that row. A hint naming an entry that is gone still lands, and says so;
  only the address-less form (`gg://<repo>?shelf=<id>`, a shelved
  working-tree file whose bytes were never in git) is a hard error, because
  nothing else can supply the content. Bookmark and shelf rows in `gg web`
  now offer "copy gg link", so such a link can be made in the browser.

- **Three MCP tools for links:** `gg_link_resolve` (take a link apart),
  `gg_link_list` (the copied-link ring) and `gg_compare_links` (compare the
  two places two links name, in either order). `gg_compare_file` also accepts
  `{"source":"link","link":"gg://…"}` as either side. All of them resolve
  against the repository the server was started in.

- **Fixed: four mutating web routes ran without the write guard.** `POST` and
  `DELETE` on `/api/bookmarks` and `/api/shelf` skipped the JSON
  content-type and loopback-origin checks every other write has, so a page in
  your browser could reach them on whatever port `gg web` held. A test now
  fails for any mutating route registered without the guard.

- **Fixed: `gg://C:/…` was read as a repository NAMED `C:`.** On Windows the
  obvious way to build a link — the scheme plus the checkout path — yields two
  slashes, not three, because an absolute Windows path starts with a drive
  letter rather than `/`. `ParseLink` took that head as a remote repository
  name, returned no error, and every resolve then blamed the machine for it:
  `gg link names an unknown repository: C: is not in this machine's gg history`.
  A silent misread reported as a missing repository. A bare drive head is now
  accepted as the local form and canonicalises to the three-slash spelling gg's
  own producers emit, and a repository name containing `:` — which no remote
  URL can ever produce — is refused as a malformed link instead of being
  carried as far as the registry. This made the whole `gg://` link family's
  tests fail on Windows while passing on POSIX (`internal/cli`,
  `internal/domain`, `internal/linknav`, `internal/tui`); they build their
  links exactly that way, and they are right to.
- **Web: the file-history overlay goes fullscreen.** `m` (or the `»` chip in
  its title) folds the commit list away and the box takes the whole viewport,
  so the file's change at that commit gets every pixel — a diff that stacked
  in the narrow pane spreads side by side. `j`/`k` still walk the commits
  meanwhile and the title reads `n/N · sha subject` so the open commit stays
  named; `«` or `m` again brings the list back. Like the TUI's `ctrl+t`, every
  open starts two-pane (nothing is persisted).
- **Added: branch filters — five configurable slots on the Branches and Remotes
  lists (`alt+1…5`).** A slot is a named rule in `.gg.toml` (`[[branches.filter]]`,
  global or repo — a repo block replaces the global one for the same slot) that
  hides, or shows only, branches by tip age (`older_than`/`younger_than`: 90d 12w
  6m 1y) and name (prefix, suffix, contains, Go RE2 regex); set clauses AND
  together. One slot is active per list (the same key clears it), remembered per
  repo and shared by the TUI and `gg web`. HEAD, branches checked out in a
  worktree and the current branch's upstream are never hidden (a dim `∗` marks a
  row the rule would otherwise hide). The panel header reads `▽2 stale · 12
  hidden`; an active `/` filter stacks on top. Edit the slots from Settings `,` →
  *Branch filters…* or the web settings view; an invalid block is inert with
  its reason (never an error), and a duplicate slot number in one file is
  skipped with a warning (first wins). Web: a `▽` chip on each list
  header, `alt+1…5` (branches) / `alt+shift+1…5` (remotes); remotes are filtered
  before the 100-row cap. Not `ctrl+1…5`: terminals deliver ctrl+3 as ESC and
  browsers reserve ctrl+digit for tab switching.

- **`gg compare` takes `gg://` links on either side, and `gg link` can build
  the links it needs.** Either endpoint of `gg compare` may now be a link
  instead of a rev — `gg compare gg://repo@ref:main gg://repo@ref:v1.2` — and a
  link mixes freely with the old vocabulary (`gg compare gg://repo@a..b main`),
  because a link is a spelling, not a mode. `gg link` gained the flags that
  produce them: `--ref <branch|tag>` (the TIP, kept as a NAME so the link means
  "the branch", not whichever commit it sits on today; an unknown name is
  refused at the producer), `--pair <a>..<b>` (a CHANGE-SET, both halves
  resolved to full shas so the link travels), and `--bookmark <id>` /
  `--shelf <id>`, which attach a landing hint. `--cached`, `--rev`,
  `--preview`, `--ref` and `--pair` all name the target, so at most one may be
  given; `--bookmark` and `--shelf` are likewise mutually exclusive.

- **The `gg://` grammar gained `@ref:<name>`, `@<a>..<b>` and `?<hint>` — and
  `?` is no longer expressible inside a link.** A target may now be a branch or
  tag tip (`gg://repo@ref:main`, a POINT: the whole tree there) or git's two-dot
  change-set (`gg://repo@c1..c2`, BOUNDED: only what it changed, each half a
  sha or a refname). A trailing `?<kind>=<id>` names the UI surface a link was
  copied from (`bookmark`, `shelf` or `stash`); it is carried and parsed, and
  `gg compare` deliberately IGNORES it — a bookmarked commit and the same
  commit picked off the log are one endpoint. The exceptions are the two the
  design names, both cases where the shelved copy is the only place the bytes
  survive: a `?shelf=<id>` on a link with **no target at all**
  (`gg://repo?shelf=<id>`, a shelved working-tree file, which compares as a
  one-file set), and a `?shelf=<id>` on a **commit link whose sha has been
  gc'd**, which falls back to the frozen tar exactly as `gg compare
  shelf:<id>` does. While the sha still resolves the hint changes nothing.
  (The surfaces that will LAND on the hint are not wired yet.) Because the
  FIRST `?` is now the hint
  separator, a `?` can no longer appear in a link's path, in a checkout path
  (the local `gg:///abs/path` form), or in a branch or tag name carried by a
  link. `gg link` and the TUI refuse to print one rather than emit something
  that reparses as another place.


- **Links that name no single commit are refused with words that fit.** A
  branch-tip (`@ref:<name>`) or change-set (`@<a>..<b>`) link handed to a verb
  that needs an ADDRESS — `gg link resolve`, `gg diff`, `gg show`, the `gg
  note` verbs, `gg open`, `gg session navigate` — still exits 2, as it always
  did, but now says a branch-tip or change-set link cannot be navigated yet
  and points at `gg compare`, instead of claiming the link "names a commit
  without a sha" it never had.

- **Fixed: `gg link <path>` could print a link to a DIFFERENT file.** A path
  argument containing a `?` — legal on Linux and macOS — was not screened,
  and the grammar reads everything from the first `?` as the hint: `gg link
  'a?bookmark=x.txt'` printed, with exit 0, the link for the unrelated file
  `a`. `?` is now refused at the producer alongside `@` and `#`, as the
  documentation already promised, and the refusal names it. The browser's own
  link producer had the same three predicates out of step with the grammar
  (no `?`, and refusing `...` where git forbids `..`), so a `gg web`
  copy-link could be a string the CLI would then misread; they match again.
- **`gg compare` no longer refuses a "reversed" pair.** `gg compare @worktree
  main` used to be a usage error telling you to "order endpoints
  oldest→newest"; it now compares, with the statuses turned round (what reads
  `A` forward reads `D` reversed). That rule was git's own limitation showing
  through the CLI — git's diff only walks forward — not a statement about what
  a user may ask, so the comparison is asked forward and the answer inverted.
  The MCP `gg_compare_trees` tool gets the same totality: a reversed pair there
  used to answer `unsupported endpoint pair 1 → 3`, so the two compare
  frontends disagreed about what could be asked.

- **A frozen shelf entry can now be compared against the live index or working
  tree.** `gg compare shelf:<id> @staged` used to be refused with "a frozen
  shelf entry pairs only with a commit or another shelf entry". It answers the
  real question now — "is my shelved work already in my tree?" — scoped, as
  before, to the files the shelved commit changed. (Only a shelved commit whose
  sha has been gc'd is *frozen*; while the commit exists the entry still
  resolves to it and compares live.)

- **`gg compare --patch` says what it cannot render instead of rendering
  something else.** `--patch` walks two whole *endpoints* through git's own
  diff, so it cannot describe a comparison that was narrowed to a file set.
  Two shapes are refused (exit 2), each in gg's own words:

  - **A side whose file set `--patch` would silently drop** — any link with a
    `/<path>` (the spelling every "copy gg link" button emits) and any
    `@<a>..<b>` change-set. `gg compare --patch gg://repo/b.txt@<sha> HEAD`
    used to print the whole-tree diff of the two commits, so `--patch` and the
    default listing quietly described *different comparisons*: files the user
    never named appeared in the patch. The test is applied per SIDE, so either
    one is enough to refuse the whole comparison. The message points at
    dropping `--patch` for the changed-file list, which does answer the
    question asked. (Rendering the *projected* patch — which hunks of a file a
    projection contains — is a separate question and is not implemented.) A
    frozen shelf entry's own side is unaffected: `gg compare --patch
    shelf:<id> <commit>` renders per member as it always did, and that side is
    refused only if a `/<path>` narrows it — but a change-set *against* a
    shelf entry is refused, because the change-set side is the one that
    loses.
  - **A reversed live pair**, as before: git's diff has no reverse form. The
    message now names the two ways out — drop `--patch`, or order the
    endpoints oldest→newest — instead of only lecturing about ordering.

- **`gg compare`'s changed-file list is sorted by path.** It used to print
  git's own order with untracked files appended, so `gg compare main @worktree`
  could list `M z.txt` before `A a.txt` while the reverse direction of the same
  comparison came out sorted: one comparison, two orders. Every lane sorts now.
  The same applies to MCP's `gg_compare_trees`; the TUI's and browser's compare
  views still read git's order.

- **Fixed: a stale bookmark or version record could panic the whole TUI, and
  two Update-thread git reads could hang it.** Comparing a commit bookmark, and
  entering a Previous-versions row, fed a commit hash read straight back from a
  store — a bookmark's TOML record, or a version ref's trailer, which is split
  on whitespace without ever checking that a field is a sha — into a
  constructor that panics on anything else: one stale or hand-edited record
  took the process down. Both validate and decline with a status message now.
  Separately, resolving HEAD for the diff view and copying a
  commit's sha ran a synchronous git read on the Bubble Tea Update thread with
  no deadline — behind a queued write that is itself parked on a modal the
  frozen thread can no longer draw, that is a deadlock with no exit but killing
  gg. Both now run under a 300 ms deadline and decline (the sha copy falls back
  to the short hash it already had).

- **Web: long lines get the TUI's three display modes.** `w` (or the new
  toolbar chip beside *changes only*, or the footer chip) cycles
  **scroll** → **wrap** → **cutoff**, the TUI's `ctrl+w` order (a browser
  owns `ctrl+w` itself): scroll gives **each side its own horizontal
  scrollbar** at the pane's bottom edge (the two halves pan independently;
  shift+wheel over a side pans it; a single-column diff has one bar), wrap
  is the default the web always had, cutoff shows one line per row with a
  trailing `…`. In blame's scroll mode the gutter and line number stay put. One mode governs the diff pane, the
  file-history overlay and the blame overlay alike (`w` works inside both
  overlays), and it is remembered per machine (`text_mode` in
  `/api/uistate`).

- **Web: the file list folds to a strip, its back bar stays put, and every
  long-line viewer wraps.** The file list's top bar (`← back`) is now
  sticky, so a long list no longer scrolls the way out off the top, and it
  carries a **»** control that minimizes the list to a slim strip — the
  diff (or the commit list) takes the width, **«** on the strip brings the
  list back, esc and the footer's back chip keep working meanwhile, and the
  ☰ menu's UI group has the same switch as *toggle file list*. The choice
  is remembered per machine (`files_hidden` in `/api/uistate`). The blame
  overlay now wraps long lines (it drew `white-space: pre` and scrolled
  thousands of pixels sideways), its gutter yields on a narrow window, the
  history overlay's commit column does too, and the diff toolbar wraps
  under the title instead of scrolling the whole pane sideways on a narrow
  pane — which made the (already wrapping) diff read as unwrapped.

- **Fixed: the web diff's *changes only* switch and its fold rows disagreed.**
  Unfolding the last `⋯ N unchanged lines` row left the chip lit while the
  whole file was on screen; flipping the chip off and on again resumed the
  runs opened before instead of a fresh changes-only view. Now unfolding
  the last run flips the switch off (and the stored preference with it,
  exactly as a click on the chip would; the scroll position stays), and
  flipping it on starts with every run folded. The file-history overlay
  follows both rules.

- **Fixed: the web blame overlay showed the file uncoloured.** The TUI's
  blame overlay has had syntax colouring since the blame/preview wave, but
  `gg web`'s `/api/blame` never lexed the lines and the overlay painted
  plain text. Each blame line now carries a `tok` array in the same
  `[start, end, class]` shape as `/api/diff`'s `left_tok`/`right_tok`, the
  overlay paints it through the diff's `renderCell`, and the `.tk-*` colour
  rules (previously scoped to the diff table alone) apply inside the blame
  body too. The same `[ui] diff_syntax` switch governs it; a file with no
  lexer, one past the 1 MiB lexing cap, or one holding a bare `\r` stays
  plain, exactly as in the TUI. The lexing helper moved from the TUI into
  `domain.LexBlameLines` (with `domain.HasBareCR`) so both frontends share
  one rule.

- **Fixed: enter on a fieldless row of the Previous versions popup opened a
  files view that ↓ could not walk.** A version recorded by a one-branch op
  (amend, reset, undo-commit, delete-branch, restore — no frozen preview)
  opened its commit's files on the commit-list side, the default for a feed
  row. The version's commit is not a feed row, so ↓ walked the Commits feed
  instead and silently swapped the tree for the feed commit's files, while
  the Branches row's reveal painted over the tree. The view now opens on
  the tree, the same by-hash open the reflog, tag and goto-commit paths
  use; esc still returns to the popup on the same row. Frozen-preview rows
  (merge, rebase, pull) were unaffected.

- **`gg worktree add --branch <name>` takes a destination path.** The
  positional after `--branch` used to be refused as a start-point (the
  branch is the source), so checking an existing branch out somewhere the
  path template does not point — `.claude/worktrees/<name>`, say — still
  needed raw `git worktree add`. Now `gg worktree add --branch feat/x
  .claude/worktrees/feat-x` puts the worktree there: the path is taken
  relative to the current directory (as `git worktree add` and `gg worktree
  move` do), the path template is bypassed (no `<user:…>` prompt, no
  `<seq>` bump), and a second positional is a usage error (exit 2).

- **Fixed: the browser's commit list showed only ten rows after leaving a
  diff.** The commits pane is hidden (`display: none`) while a diff is open,
  and any redraw in that time — a live refresh, `r`, a review-note count —
  sized the virtual list for a zero-height pane. Stepping back with esc
  never redrew it, so the list stayed at ten rows until the first scroll.
  Returning from the diff stage now re-renders and rescrolls the list, the
  same way returning to the full-width list already did.

- **The browser's diff has the TUI's `f`: changed lines only ↔ full file.**
  `gg web` always drew the whole file in the diff pane; a one-line change
  deep in a long file meant scrolling past screens of context (the pane
  parked on the first change, but that was all). Now `f`, the diff
  toolbar's **changes only** button (a pressed accent chip while on) and the
  footer's `f changes only` chip fold the diff to each change plus three
  lines of context, every other equal run standing in as a `⋯ N unchanged
  lines` row — click one to unfold that run. The ‹/› change stepper keeps
  its place across the flip (the block count is the same in both modes),
  the file-history overlay follows the same setting (`f` works there too),
  and a row carrying a review note or a `gg session highlight` band never
  folds away. The choice is remembered per machine (`diff_view` in
  `/api/uistate`, the same store as the sidebar layout — the random port
  makes localStorage useless), defaulting to the full file like the TUI. A
  mode- or whitespace-only change says so instead of showing an empty table.
  The fold rule is a pure JS section pinned against `textdiff.Collapse` by a
  node-driven Go test.

- **Fixed: `C`/`I` in the conflict hunk picker left a one-sided region undecided,
  so `ctrl+s` refused to apply.** A region with nothing on the chosen side
  (all of its lines came from the other branch) has nothing to offer "take
  current"/"take incoming"; the master toggle used to leave it untouched, and
  with regions A, B decided and C still *undecided*, `ctrl+s` answered
  "1 region(s) left to resolve". The completing pass now marks such regions
  *skipped* (exactly what `s` would do), reports "all regions resolved" when
  nothing is left, and the second press — the clearing pass — resets them to
  *undecided* along with everything else it unpicks. Regions already decided
  by hand are never overwritten; per-region `c`/`i` on an empty side stays a
  no-op (use `s`).
- **The browser's switch-repo picker is a table again, and the path shows.**
  `gg web`'s *switch repo* (☰ → repositories, or the palette) listed each
  known repo as its name plus its path in a 560px box, and the path was cut
  from the **right** by CSS — losing the leaf that the name column had just
  shown, so both columns said the same thing and neither said where the
  checkout was. It is now the TUI `R` switcher's table with a branch column
  in front — **branch · name · slow-fs · path · last opened**, each in its own
  aligned column — and the box grows to fit the longest path (up to 95% of the
  viewport). When even that is too narrow, the path is cut from the **middle**
  by the elision the rest of gg uses (the leaf, its parent and the root
  survive, one `…` marks the dropped run; hover shows the full path), and the
  branch and name columns cede width first. The branch and slow-fs verdicts
  come from a second request (`GET /api/repos/details`) that reads each
  checkout's `HEAD` from disk without a git process and answers within a
  short deadline with the rest marked pending — a checkout on a hung network
  mount leaves its own cells blank instead of holding the list; re-polls join
  the running probe rather than starting another. Typing filters on branch,
  name and path. `GET /api/repos` now carries each entry's `last_opened`.

- **Closing a window opened from a popup returns to that popup.** *Previous
  versions… → enter* opened the version's file tree and threw the versions
  list away, so esc on the tree landed on the panels; the same happened to the
  bookmark switcher's compare, the entry-pair compare and the shelf switcher's
  shelved-commit files. The popup is now hidden while the window is open and
  comes back on esc/`l` with its own state (same branch, same row; a further
  esc still backs out to the branch list). A repo switch, a steer navigation
  or a too-narrow terminal still close everything. Popups that hand off to an
  operation (Reset branch, cherry-pick, identity apply) keep landing in the
  panels, since the op changes what they listed.
- **A scrambled screen after paging through a file is gone.** Terminals and
  gg do not always agree on a glyph's width (`☰` is one column to gg and two
  to tmux and every utf8proc-based terminal); a padded row carrying one
  overflowed by a cell, the terminal wrapped it, and Bubble Tea's line-diff
  renderer repainted the wrong rows from then on — the *View file* preview of
  a long CHANGELOG showed it after a few page-downs. The TUI now runs with the
  terminal's automatic wrap switched off (restored on exit, panics included),
  so such a row is clipped at the right edge instead. In the *View file*
  preview, `alt+↑`/`alt+↓` on a cursor that was scrolled out of the window
  re-enter it at the nearest edge — the top row when it was above, the bottom
  row when it was below — instead of dragging the viewport back to where the
  cursor was; a 5k-line file no longer needs 5k presses to reach its end.

- **Select lines and copy them, in all three readers.** The diff view, blame
  and the **View file** preview take tmux's copy-mode keys: `space` starts a
  line selection at the cursor, a second `space` freezes its end (the cursor
  is free afterwards; a third starts a new range), `enter` copies the range
  and clears it, `esc` just clears it. What lands on the clipboard is the
  file's own text — tabs intact, no gutter, no line numbers — joined with
  newlines and with no trailing one. The `.` menu of each reader carries the
  same actions (**Copy line** and **Copy selected lines (N)**), and `enter`
  runs that very row, so the key and the menu can never copy different things.
  Selected lines are painted with the new `selection_bg` theme role (dark
  `#264F78`, light `#ADD6FF`; `terminal` leaves it unset and inverts the line
  against its row instead) — on the text only, so the blame gutter and the
  diff's line numbers keep marking the extent.

- **The diff's line cursor sits on ONE side.** `alt+←`/`alt+→` move it between
  the two panes of the same row. Only that side's cell wears the marker —
  including a `·` gap cell, so the cursor is visible even where the side has
  no line — while the other cell renders as it would without a cursor. The
  header names the side (`old line N` on the left), a left click picks the
  pane it landed in, and the copy, the review note `c` adds, and the `gg://`
  link `L` copies all follow the side. A selection is locked to the side it
  started on: `alt+←/→` are refused with a bottom-left notice while one is
  live.

- **The View file preview has a line cursor.** It was a pager: `alt+↑`/`alt+↓`
  now move a cursor and scroll only as much as they must, while `↑`/`↓`, the
  wheel and the page keys keep scrolling the viewport alone. A search hit
  lands the cursor, so `]`/`[` step from where you are looking. The marker
  follows `[ui] diff_cursor`, which now governs the preview too (`number`
  falls back to the band — the preview has no gutter).

- The diff footer makes room for `[spc] mark` and `[alt↔] side` by shortening
  several labels and dropping `[z] align`, which has three `.` menu rows
  (**Align cursor line: top / center / bottom**) and a help row of its own.
  While a selection is live the whole footer switches to the selection keys in
  each of the three readers, so the way out is always on screen.
- **`model.Endpoint` is now always valid — the zero value is `EndpointInvalid` and every kind switch is exhaustive.** Endpoint's fields are unexported; the only way to construct one is through a validating constructor (`WorkTreeEndpoint`, `IndexEndpoint`, `CommitEndpoint`, `ShelfEndpoint`), so holding an Endpoint proves it is consistent. The zero value used to silently default to a valid working tree, which hid initialization errors; it is now `EndpointInvalid` and panics if you try to use it. Every switch on `EndpointKind` now has an explicit arm per kind plus a panicking default — previously `Display`, `FileRef` and `CacheTag` fell through to the commit case, so a kind they had not been taught about silently became a commit with an empty hash. A table test enumerates every kind, so a kind added without a row fails the build.

- **A commit-ish is resolved to a full sha before it becomes an Endpoint, so the diff cache is keyed on a sha that cannot move.** Endpoint.CacheTag() returns the sha verbatim, so it is the session diff-cache key; four call sites used to store a git rev-spec there instead — a branch name, `HEAD`, `HEAD~2`, or `<sha>^` — so a commit↔commit compare could serve a stale diff after the name moved. `branchTipHash` no longer falls back to returning the branch *name* when the name is unknown; it reports the miss and the compare is declined instead. `gg compare` with an unresolvable revision now exits 2 (a usage error) rather than letting it reach git. It cannot yet tell an unknown revision from a repository git failed to read, so a corrupt or locked repo also reports `unknown revision`.

- **A user-visible crash fixed, and every commit-ish resolver hardened.** Opening a WIP-vs-HEAD compare in a repo with no commits yet (`git init`, stage a file, select the Staged row, press enter) crashed the whole process; it now declines the compare with a notice. Separately — as hardening, not a fix to any shipped behaviour — Endpoint validation now requires a commit hash of 7..64 hex, which git's short-hash output cannot be relied on to satisfy: its width follows `core.abbrev`, legal down to 4. The compare resolvers were moved to full shas (`ResolveRev`) to match — `gg compare`, `gg web`'s branch↔branch compare and the MCP `gg_compare_trees` tool — while the TUI's branch compare declines the compare rather than opening one on a tip hash it cannot validate. A full sha also keys the session diff cache on something that cannot move.

- **`gg web`: the open commit's DESCRIPTION under its date, the full message
  behind a button, and a message window sized to its text.** The file-list
  header now draws the first three lines of the commit's description (the
  message minus its subject, git's own split) under the `date · author` line;
  when the three-line clamp hides more, a header-wide **show full message…**
  button opens the whole message in the reword prompt's window, read-only (no
  ok, `close`/esc only, ctrl+enter does nothing); its **edit…** swaps the
  viewer for "edit commit message…" over the same text, under the commit
  menu's gate (single-parent commits with a feed row). Right-clicking the
  button opens no menu. An elided title shows itself
  in full as a tooltip on hover — only when it actually had to be elided. The
  multi-line prompt (the viewer AND "edit commit message…") now takes the shape
  of its text: as wide as the longest line (560px…90vw) and as tall as its
  lines, wrapping counted, within what the viewport leaves; the one-line
  prompts keep their defaults. `/api/commit/{sha}` carries `message`, the same
  text `/api/commit-message` serves, so opening a commit stays one round trip.

- **`gg web`: the sidebar's **previews** section moved up, to right after
  **worktrees**.** A merge preview is something you steer with, like branches,
  remotes and worktrees — not a reference list to scroll past tags, stashes,
  the reflog, bookmarks and the shelf to reach. It still starts folded on a
  first run, and your own saved fold layout is untouched (the state is keyed by
  section name, not position).

- **The current search hit is visible on coloured code.** The in-view search's
  current hit no longer relies on a brighter foreground with an underline,
  which drowned in syntax colour: it now INVERTS against the row it sits on —
  reverse video over an ordinary row, and a hole (reverse off) over the
  reverse-video cursor row of blame and the hunk picker. The new theme role
  `search_current_bg` (dark `#6B5F11`, light `#FFE680`, unset for `terminal`)
  replaces the inversion with a background of its own, which also overrides
  the diff's cursor-row band. A hit on an UNCHANGED diff line now paints in
  BOTH columns — the two sides hold the same text, so both light up, while
  `]`/`[` still stop once per line. The diff footer also lists `[/] find`
  right after the scroll keys, so a terminal narrower than 140 columns keeps
  the search hint instead of truncating it away.

- **`gg web`: right-clicking a review note copies its gg link.** The ◆ note
  menu in the diff now carries **copy gg link to this note** beside Edit and
  Reply. A note has no address of its own — `gg://` names places, and a note
  id is machine-local — so the row copies the note's ANCHOR: the exact link
  the diff line under it yields (`gg://<repo>/<path>[@<rev>][:old:]<line>`, or
  the `@<target>...<source>` pair inside an open merge preview). A reply
  copies its thread's inherited anchor. The link is built from the open diff's
  own context, so the note menu and the line menu never disagree about the
  same row.

- **In-view text search in the four readers.** The diff view, blame, the
  View-file preview and the hunk picker share one search: `/` searches
  forward, `@` backward, both incrementally from the cursor as you type;
  `enter` keeps the query, `esc` cancels it (and a second `esc` closes the
  view); `]`/`[` step to the next/previous hit, wrapping around; `n`/`p` keep
  their change/region meaning. Hits paint like word differences with the
  current one inverted against its row, the header shows `/foo  3/12`, the cursor moves onto
  the hit and scroll mode pans to its column. One shared history ring for all
  four, recalled with `alt+↑`/`alt+↓` like every other gg search field.
  Case-insensitive substring only — no regex, no whole-word; the browser UI
  keeps its own find.

- **`gg open --web <link>` shows a link in the browser.** A live `gg web`
  page in the link's checkout is steered (the page alone — a TUI live beside
  it is left where it is, unlike plain `gg open`, which reaches both);
  otherwise `gg web` is started in that checkout with the browser opened,
  and the first page to finish its full load lands on the link — the web
  twin of the TUI's `--at`: the server hands the command out once over
  `GET /api/session/start-at`, so a reload or a second tab stays put. A
  bare repository link just serves the page there (or prints the live
  page's URL). A started server runs in the foreground until stopped, like
  a launched TUI; a presence whose server is gone falls back to a launch,
  a page that answers with an error does not. `$BROWSER`, when set, is the
  browser command plus arguments (`BROWSER=true` keeps it shut for scripted
  checks).
- **`gg web` copies merge-preview links.** Inside an open merge preview the
  browser's right-click menus now offer the preview link forms the TUI and
  `gg link --preview` already produce: a diff line copies
  `gg://<repo>/<path>@<target>...<source>:<line>` (new side only — a
  deletion row copies the file form; in the wide side-by-side layout a
  row's left cell copies its right half's new-side number, in the narrow
  layout every old-side row is a deletion), a file row copies the file form, and a
  Previews row copies the pair's own link `gg://<repo>@<target>...<source>`.
  The plain two-commit compare stays without a link (it has no address in
  the grammar). `links.js`'s producer is guarded against `model.Link.String()`
  under node, including the pair rule and `LinkRefOK`'s name refusals.
- **Paste a `gg://` link into the TUI.** The `#` prompt ("Go to commit or
  gg:// link", also the palette's **Open gg:// link…**) now takes a pasted
  link — commit, file:line, `#hunk` or merge-preview form — and lands on it
  through the same resolve + navigate pipeline `gg open` uses, without
  leaving the TUI. A link into ANOTHER checkout asks first (`[enter] switch
  there  [esc] stay`), then switches the repo and lands once it has loaded;
  a bare repository link switches (or notices that it names this checkout).
  `gg open <bare repository link>` now opens the TUI in that checkout instead
  of exiting 2 (`gg session navigate` still refuses it). The link→navigate
  builder moved to `internal/linknav`, shared by the CLI and the TUI. Skill
  using-gg v75.
- **Preview links, steering into a preview, and `gg open`.** The `gg://`
  grammar gains a merge-preview form spelled as git's three-dot pair —
  `gg://<repo>@<target>...<source>`, plus the file, line and `#hunk` forms
  inside it. Branch NAMES, never shas: they travel between machines, the
  machine-local preview id does not. Every link-taking verb treats a preview
  link exactly as `--preview` (`gg diff`, `gg note add|list|apply|clear`,
  `gg session navigate`, `gg session highlight add`, `gg link resolve`);
  `gg show` refuses one and points at `gg diff`, and `:old:` is refused at
  parse time because a preview's old side is the merge base. Producers:
  `gg link --preview P [<path>[:<line>]]`, the TUI's `L` / `.`-menu "Copy link"
  on the Previews panel and inside a preview's file list and diff, and the
  session snapshot's `cursor.link`. `gg session navigate <preview link>` steers
  a running TUI or `gg web` page INTO the preview (opening a show-once preview
  when none is saved) through a new `target.state = "preview"` wire value that
  carries the pair, not a sha. And **`gg open <link>`** shows a link to the
  user: it steers a live gg session in the link's checkout, or launches the TUI
  there positioned on the link (`--at`, consumed once every startup
  precondition has landed — snapshot, window size, ops idle, and for a
  preview link the previews read). Skills: using-gg v74, reviewing-with-gg v7.

- **A pull that did nothing no longer leaves a version ref behind.** Two
  fixes to the same complaint. An aborted pull now records nothing at all:
  the pre-op snapshot used to be written immediately after the fetch, before
  the diverged fork was even offered, so declining still left a ref. Each
  pull path now captures its endpoints after the fetch and writes the record
  only once it has actually moved the branch. And any snapshot that would
  repeat, field for field, what the branch's newest record already says is
  skipped — so a repo under periodic background auto-pull stops accumulating
  one ref per branch per poll. Expiry still runs on the skip path. Drift
  detection is unaffected: an identical record yields an identical
  comparison, and the false-alarm class it guards against is a *moved* tip
  left with an unmoved record, which by definition is not a duplicate.

- **A background fast-forward pull now costs one fetch, not two.** `gg pull`
  on a non-checked-out branch used to run a plain `git fetch <remote>` purely
  so the pre-op version snapshot could read a fresh `refs/remotes/<remote>/<branch>`
  as its "other" endpoint, and then `FastForwardRef` — itself a
  `git fetch <remote> <branch>:<branch>` — to land the update. Two network
  round-trips per branch, which on a ~100GB monorepo with background
  auto-pull is the expensive half of the operation. The order now inverts:
  the pre-op tip is captured locally (no network), the single fetch lands the
  fast-forward, and the snapshot is written afterwards against the moved
  branch — whose tip IS the upstream tip it landed on, so the remote-tracking
  ref was never needed. A new test pins the fetch count at exactly one.

- **Branch versions open as a frozen PR-style preview, and gg now tells you
  when a rebase/merge/pull rewrote what a branch actually contributes.** A
  version snapshot is a synthetic `commit-tree` object — its tree is the
  snapshotted tip's own tree (so `git log --all -p` shows no diff for it),
  its first parent is that tip, and, for a two-branch op, a second parent
  records the tip it landed on/against. Every field a preview needs rides
  one `Gg-Meta` trailer: **Ours** is the contribution frozen, **Other** is
  the tip it landed on, **Base** is their merge-base — recorded now because
  it can't be recomputed later (after a merge, `merge-base(target, source)`
  returns the source tip, not the fork point). Opening a version (Branches
  panel `.` → *Previous versions…*, `ctrl+p` → *Branch versions…*, `gg
  versions show`, or `gg web`'s versions tab) shows that frozen Base...Ours
  diff — the change set exactly as it stood at operation time — instead of
  comparing against the branch's current (possibly since-moved) tip. A
  one-branch op's record (amend, reset, undo-commit, delete-branch, restore)
  carries no endpoints by design and still opens as the plain commit view.
  After a successful rebase/merge/pull, gg diffs what the branch contributed
  before the op (`Base..Ours`) against what it contributes now
  (`Other..newTip`) and flags anything the op itself changed: a path that
  newly appears, or one whose status flipped (`M` → `A` is a **resurrected**
  file — the classic case is a modify/delete conflict resolved by keeping
  the file after upstream deleted it). A path that only *disappeared* from
  the branch's contribution is reported quietly underneath as absorbed
  upstream (an identical fix, a cherry-pick) — never alarmed. The CLI prints
  the summary after `gg rebase`/`gg merge`/`gg pull`; the TUI raises a
  notice on drift, or when the operation completed after pausing for
  conflicts; `gg web` gained `GET /api/version-preview` and `GET
  /api/drift`, surfaced through a `#drift-panel`. MCP is untouched — it has
  no versions surface today.
  **The versions store moves to format 2 for this.** Upgrading
  **discards every branch version recorded before this build**: a format-1
  ref carries no merge base, so it can never be converted into a preview,
  only thrown away — `gg migrate` (or the TUI's pre-launch Migrate/Skip/Quit
  prompt, or `gg web`'s preflight panel) lists exactly what it would discard
  before you consent, and changes nothing without `--yes`/an explicit
  accept. **Skipping the migration means no new versions are recorded at
  all** until it's run — the branch-version writer is gated on the same
  format check, so a repo stuck on format 1 runs every rebase/merge/pull
  with no safety net rather than silently mixing formats. **Every `gg pull`
  now writes a version ref**, the fast-forward lane included: drift is
  measured against a branch's NEWEST record, so a pull that recorded nothing
  left the next check comparing against an older rebase/merge and reporting
  the pull's own commits as drift. A fast-forward records `Base == Ours` and
  stays silent. The second endpoint is stored as a resolved sha rather than
  the ref name it was given, so a recorded `origin/<b>` (or a `gg rebase
  HEAD~3`) cannot slide forward afterwards. Skills: using-gg v73.

- **Notes inside merge previews.** A preview (`Previews` tab, `gg preview`)
  is now a review surface: its diff rows carry review notes, gathered along
  the whole branch (merge-base → source tip) rather than read off the tip
  alone, so a note survives the agent pushing more commits. A note whose
  lines a later commit changed stays listed and is marked **outdated** (`⊘`
  on the note box's title in the TUI, the `outdated` class in the web page);
  a note whose file the tip no longer has is hidden but still counted in the
  panel badge; one whose commit left the branch entirely (a rebase) is
  neither shown nor counted — it stays reachable in that commit's own view. A
  preview note is an ordinary committed note on the source tip — the same
  note shows on that commit's own view — and the old side (the merge base) is
  not addressable: `c` and `gg note add --old-line` are refused there. New CLI
  surface: `gg diff --preview`, `gg preview diff --hunks`, `gg note
  add|list|apply --preview`, `gg review --preview`; hunk numbers under
  `--preview` come from the preview's own patch. MCP's three note tools take
  a `preview` argument, and the web preview stage shows notes through `GET
  /api/preview/notes`; adds and replies post to the tip through the existing
  `/api/notes` endpoints — `GET /api/preview/notes` only reads.
- **Fixed: gg started from a subdirectory broke every file operation.** Open
  `gg` (TUI, `gg web`, `gg mcp`) anywhere below the worktree root and staging,
  discarding or diffing a file failed with `pathspec 'src/xxx.txt' did not
  match any files` — often with a puzzling `could not open directory
  'src/src/'`. Every gg surface reports **worktree-root-relative** paths
  (that is what `git status --porcelain` prints, whatever the cwd), but gg ran
  its git commands in the directory it was launched from, so the path gg had
  just printed was resolved against the wrong base and doubled. gg now
  resolves the worktree top level once at startup and runs every git
  invocation there, which also fixes the cwd-scoped verbs (`ls-files`,
  `grep`, `blame`) and the directory external tools are launched in. A
  directory that is not inside a worktree keeps its existing startup error.
  **CLI pathspecs are unchanged**: a path you type in a shell stays relative
  to *your* cwd, exactly as it is for git, so `gg add .` in `src/` still
  stages only `src/`. (`gg note --file` remains repo-relative as documented —
  a `gg://` link can retarget it to another checkout entirely.)

- **Web: the open commit's header copies everything it shows.** Right-clicking
  anywhere in the file-list header — the sha, the title, the date line —
  offers one list: **copy short commit id** (the same abbreviation the header
  displays), **copy commit id**, **copy commit title**, **copy date**, **copy
  author**. One list rather than a different menu per region: aiming at the
  date to get the date is a rule you can get wrong. Rows with nothing behind
  them are left out (a commit opened by hash may have no subject, and a date
  the server could not resolve draws no line). With text SELECTED in the
  header the menu collapses to a plain **copy** of that text. The header also
  takes the default arrow cursor instead of the text I-beam it showed over
  what is chrome, not a document.

- **Web: copy a line, land on the first change, absolute paths, and a refresh
  button that looks like a button.** Follow-ups to the copy/elide wave:
  - Right-clicking a diff line with **nothing selected** now offers **copy
    line** — the text of the cell under the pointer, so a side-by-side row
    gives you the side you clicked rather than both versions glued together
    (with a selection, *copy* still copies the selection).
  - **Opening a file diff parks the view on its first changed line** instead
    of the top of the file — the context above the first hunk can run for
    screens. `‹ change` / `change ›` continue from there. The jump happens
    only when a diff is opened, never on a window resize or a notes refresh.
  - The diff header's **path menu gained the absolute forms**, below a
    separator: **copy absolute file path**, **copy absolute parent dir**, and
    **copy repo absolute path** (the checkout root alone). A Windows checkout
    gets `\`-separated paths, since git hands the browser `/` whatever the
    platform.
  - The **↻ refresh button is styled with pull and push** — it was missing
    from their CSS rule and fell back to the browser's default button look.

- **Web: copy what's on screen, and stop cutting off file names.** Five
  changes to the browser UI:
  - The **file list middle-elides long paths** the way the TUI does — whole
    directory segments drop out around a `…` (the same `elidePath` the
    terminal uses, already ported to `core.js` and guarded against the Go
    original), so the file name and the head of the path survive a narrow
    pane instead of the name being cut off the end by the CSS ellipsis. The
    budget is measured from the list's real width, so dragging the pane
    divider or toggling the sidebar re-elides; every row's tooltip carries
    the path in full.
  - The **diff header's file path** is a copy target: click it to copy the
    path, right-click for *copy full path* / *copy file name* / *copy parent
    dir* (the last only when there is a parent).
  - **Right-clicking selected text in a diff** offers *copy* — previously the
    menu only ever offered *copy gg link to this line*, and it suppressed the
    browser's own menu, so there was no way to copy the selection.
  - The **file list's header copies the open commit's id**: right-click the
    short sha for *copy short commit id* / *copy commit id*, or the subject
    for the full id.
  - A **↻ refresh button** sits next to pull/push in the top bar, running the
    same reload as `r` and the ☰ menu (and disabled while an operation owns
    the repo).

- **Commits `.` menu: "Rename commit" is now "Edit commit message."** The row
  rewords the commit — subject and body, in a pre-filled popup — so the label
  says so. Same action, same popup; the `.` help line and all four language
  bundles follow. The web commit menu's "reword this commit…" row and its
  prompt title match ("edit commit message…").

- **Repository preflight + `gg migrate`.** Features now declare what they
  need — a data-format range for the store they own (`preflight.DataFormat`)
  and/or a minimum git version (`preflight.GitVersion`) — plus a criticality
  (`Required` gg cannot run without, `Optional` gg disables and moves on).
  `preflight.Resolve` checks each feature's requirements against a probe of
  the repository and reports `Satisfied`, `Repairable` (a migration exists
  and can fix it), or `Unsatisfiable` (nothing to do but disable it),
  taking the worst verdict across a feature's requirements. Store format is
  recorded in git itself: a marker ref `refs/gg/meta/<store>/<N>` points at
  the empty tree, so one `for-each-ref` reads every store's format in one
  shot; a store with data but no marker predates the marker era and is
  format 1 by definition, and a store with no data at all is trivially
  satisfied. Each store's writer stamps its own marker on first write —
  never at gg startup — so opening a repo costs no extra ref write and two
  `gg` processes starting at once can't race a compare-and-swap. `gg
  migrate` lists every pending migration and what it would discard, and
  changes nothing until you pass `--yes`; the TUI asks the same question as
  a pre-launch **Migrate / Skip / Quit** modal on every start (deliberately
  never suppressed, since a feature silently left disabled is exactly the
  failure this gate exists to catch), and `gg web` exposes the same consent
  through `GET /api/preflight` / `POST /api/preflight/migrate`. `engine.
  ApplyMigration` is the only write preflight ever performs, and only under
  the `RefWrite` lock and only after that explicit consent. The v1 registry
  has two features: `core` (Required — minimum git version) and `versions`
  (Optional — data format 1, no migration defined yet; format 2 and gg's
  first real migration are a follow-up). **Not yet wired: MCP.**
  `internal/mcp` has no versions tool today, so there was nothing to gate;
  when one is added it must call `domain.FeatureEnabled`/
  `ErrFeatureDisabled` itself — this was a deliberate scope cut, not an
  oversight, and must not be forgotten when that tool lands. A disabled
  feature is INERT rather than merely erroring: the branch-version WRITER is
  gated on preflight as well as on config (so answering **Skip** really does
  leave the old data alone — the next `gg pull` writes no version ref and
  stamps no marker over it), a store-format marker is never DOWNGRADED (an
  older gg stamping format 1 leaves a format-2 marker standing, matching the
  "data written by a newer gg is never rewritten" contract), and the TUI
  hides the versions menu row and palette entry instead of opening a popup
  that can only fail. The migration-consent prose and any feature-disabled
  message that reaches the TUI are translated like every other TUI string.

- **Every `gg note` verb takes a `gg://` link.** `gg note reply`, `rm`,
  `clear` and `apply` now accept a link as the first positional, as `add` and
  `list` already did. `reply` and `rm` take the REPOSITORY's link
  (`gg://<repo>`, no file part): a note id is per repository, so the link only
  picks the checkout whose store holds it — `gg note reply gg://test-1
  76038118 --summary "…"` works from any directory. `clear` takes a file link
  in place of `--file`/`--cached`/`--rev` or a repository link; `apply` takes a
  repository or `@staged`/`@<sha>` link in place of `--cached`/`--rev`, never
  one with a file. A bare id the current repository does not hold now says
  which store was searched and how to reach the right one, instead of
  `error: note: notes: not found`. Skills: using-gg v68, reviewing-with-gg v5.
- **Fix: `b` (blame) on a new file in the Files panel showed an error.** A
  file with no HEAD version — untracked, or staged as new — has nothing to
  blame (git fails with "no such path in HEAD", or would mark every line
  "Not Committed Yet"). Both render the `A` attribute; `b` is now inert on
  them, gated by `canBlameFile`.
- **gg links.** A `gg://` address names one place in one repository — a file, a
  line on one side of one diff, a hunk, or a commit — in a form you can copy
  out of gg, paste into a chat on another machine, and hand straight back to
  the CLI: `gg://gigagit/internal/tui/steer.go@eb759989:42`. The repo half is
  the repository name of the repo's remote (a repo with no remote uses its
  absolute checkout path, `gg:///mnt/t/others/test-1/…`), resolved through gg's
  machine-local repository history, so a link made on one checkout finds the
  right one here. **Copy one** with `L` in the diff view (the cursor line) or
  the `.` menu's **Copy link** in the Files, Staged and Commits panels and a
  commit's files view; in `gg web`, right-click a diff line, a file row or a
  commit row. **Print one** with `gg link
  [<path>[:<line>]] [--cached | --rev <c>]`, and ask where it points with `gg
  link resolve <link> [--json]`. **Hand one back** as the first positional to
  `gg diff`, `gg show`, `gg note add`, `gg note list`, `gg session navigate`
  and `gg session highlight add` — each runs against the checkout the link
  names even from another directory, and the three that steer (`gg note add`,
  `gg session navigate`, `gg session highlight add`) post into THAT worktree's
  session rather than the caller's. Mixing a link with the flags it replaces
  is a usage error rather than a silent override, and a link that matches two
  checkouts of one repo is refused with both listed instead of guessed. The
  session snapshot (and `gg session status`, and MCP's `gg_ui_state`) gained
  `cursor.link` — the address of whatever the user is looking at, so an agent
  can see it without being told. Quote a link carrying `#<hunk>`: an unquoted
  `#` starts a shell comment.
- **Conflict resolver and hunk staging are syntax-coloured.** The region/line
  picker (`x` → enter, `enter` on a conflicted Files row, and `H` on a Files or
  Staged row for hunk staging / unstaging) now colours code by file type, the same
  lexers and `[ui] diff_syntax` switch as the diff views. When a picker opens
  it assembles the two versions of the file its regions describe — the shared
  context plus each region's current-side lines, and the same context plus its
  incoming-side lines — and lexes each once, off the UI thread, so a large
  file never stalls the picker on the way in: it opens plain and the colour
  arrives a moment later. Both columns are coloured by their own side's
  grammar and the live output pane reuses the same runs. The
  cursor row stays plain reverse-video, and a file with no known lexer, a side
  past 1 MB, or `[ui] diff_syntax = "off"` renders exactly as before.
- **TUI themes.** `[ui] theme = "terminal" | "dark" | "light"` (default
  `terminal`, unchanged look). `dark` pins the Windows Terminal Campbell look
  everywhere; `light` is a neutral light grey — charcoal text on an off-white
  grey ground, with muted accents. The `,` Settings menu's new
  **Theme** row cycles them live and saves to the global config. Under a
  256-colour profile hex colours snap to the nearest cube entry; with only 16
  colours the theme is effectively off. Any theme's individual colours can be
  retuned from the config: a `[themes.<name>]` table overrides colour roles
  one key at a time (`bg`, `fg`, `dim`, … plus the `lanes` and `syntax`
  arrays), global and repo files layering per key like every other setting —
  including `[themes.terminal]`, which paints roles over the terminal's own
  scheme. `gg config populate` writes the full commented list of roles, each
  with the theme's current value and what it paints; an invalid value is
  ignored and named in the status bar instead of stopping anything.
- **Theme colour editor.** The `,` Settings menu's new **Theme colours…** row
  (right under Theme) edits any of the active theme's 50 colour roles — the 32
  scalars plus the 7 graph lanes and 11 syntax classes — without leaving gg.
  Every row carries a sample painted in the colour itself, the effective value,
  the built-in default and what the role paints; `/` filters, `enter` edits the
  value in place, `d` restores the default, `t` cycles the theme, `ctrl+t` goes
  fullscreen. Typing previews the colour across the WHOLE screen so it can be
  judged in place; `esc` reverts, `enter` writes one line to the global config's
  `[themes.<name>]` (the whole array line for a lane or a syntax class) and
  re-applies the theme. The writer preserves every other line and comment,
  uncommenting a `gg config populate` block's header and role line in place
  instead of appending a second table. Roles pinned by the repo `.gg.toml` are
  shown tagged `(repo)` and stay read-only, since the repo layer would shadow
  anything written here. The inline field accepts `#rrggbb`, bare `rrggbb`,
  the short forms `#rgb`/`rgb` (each digit doubled), or a `0`–`255` palette
  index as 1–4 digits, leading zeros allowed (`0208` → `208`); typed input is
  normalised before preview and save, the status line shows the normalised
  form when it differs from what was typed, and a two-line dim help block
  above the footer spells out the accepted forms while editing. The field is
  capped to 7 runes (the length of `#rrggbb`) so a paste or a fast keystroke
  burst can never over-type past what any valid colour needs, and an
  unchanged preview (every invalid keystroke after the first, most notably)
  no longer forces a full-screen repaint. A keystroke a terminal reports as
  a literal DEL/BS byte inside the input stream — rather than a proper
  Backspace event — is recognized and deletes too, instead of silently doing
  nothing; any other control byte is dropped rather than typed into the
  field. `D` (shift+d) resets the WHOLE theme: after a yes/no question naming
  the theme and how many roles it would take back, the global config's
  entire `[themes.<name>]` table is removed and the built-in palette paints
  again — roles the repo `.gg.toml` pins keep their value, and the status
  names them. A table that was a `gg config populate` example block goes
  back to being a commented example (minus the rows you had edited) rather
  than vanishing, and any comment of your own inside the table stays in it.
- **Delete erases at the end of every text field.** A keyboard whose erase
  key sends Delete (`^[[3~`) rather than Backspace could not remove the last
  character of a field: with nothing ahead of the cursor a forward-delete
  was a silent no-op. Delete at the end of the buffer now acts as Backspace
  in every gg text field — the commit title and description, every popup
  form, and the type-to-filter queries (`/`, `.`, the switchers, the pickers,
  the config explorer) — while anywhere else it still forward-deletes.
- `gg --record` and `tui-capture.sh` (dev tooling): a key with no name in
  the keyscript vocabulary — previously dropped to a `# unrecorded key:`
  comment for anything beyond mouse clicks and alt-modified keys — now
  records as a bracketed diagnostic token (e.g. `<f1>`) instead, so a
  recording never silently loses a keystroke; `Delete`/`Home`/`End`/`PageUp`/
  `PageDown` gained real named tokens (`delete home end pgup pgdown`) in both
  the recorder and `tui-capture.sh`'s replay.

### Live steering — an agent can put your window on the line it means

`gg session` posts a small command to whatever gg session is showing the
current worktree: a running TUI, an open `gg web` page, or both.

```bash
gg session status                                   # exit 1 when nothing is open
gg session navigate --file src/x.go --hunk 2        # land the cursor there
gg session navigate --rev <sha>                     # reveal a commit
gg session navigate --next-comment                  # step the open diff's notes
gg session reload [notes|status|all]
gg session focus commits
gg session highlight add --file src/x.go --start 40 --end 46 --tone warn
gg session highlight clear [--file src/x.go]
```

- The channel is a file inbox beside the session snapshot, one per WORKTREE, so
  a command run in worktree A reaches the window showing A. Liveness is a fresh
  presence mtime, not a pid probe.
- `navigate` waits up to 2s for the window's answer and prints it; `--no-wait`
  prints the command id and exits at once.
- The window refuses (exit 1, with a reason) rather than acting while an
  operation is running, a decision is waiting, the user is typing, or a picker,
  the conflict editor, the rebase editor or the repo switcher is open.
- `highlight` paints an attention band over a line range, in three new theme
  roles `attention_info_bg` / `attention_warn_bg` / `attention_error_bg`.
- **Live notes for free:** `gg note add|reply|apply|rm|clear`, `gg review
  --notes` and the mutating MCP note tools now post a `reload notes` on their
  own, so a note an agent just wrote appears in your open window without a
  manual refresh.
- Off with `[ui] agent_steering = "off"`; the frontends then write no presence
  and `gg session` reports no session.

### Review notes — the agent lane (phase 2)

- `gg diff --hunks [--json]` lists each file's numbered git `@@` hunks, over
  the same patch a note anchors to (a bare commit means that commit's own
  change).
- `gg note add | reply | list | rm | clear | apply --stdin` leave, thread, read
  and remove anchored review notes without a TUI. A note targets one diff: no
  flag = the unstaged working tree, `--cached` = the staged diff, `--rev
  <commit>` = that commit's own change (a range is refused). Anchor with
  `--hunk N`, `--new-line N` or `--old-line N`.
- `gg note apply --stdin` imports hunk's `agent-context.json` v1 and its
  `comment apply` batch shape; the whole batch is validated before the first
  write, so one bad item stores nothing.
- `gg review --notes` asks the configured review tool for anchored notes
  (`$GG_NOTES_FILE`, agent-context v1) and imports them, falling back to a
  report that is itself that JSON. The freeform report still prints and is
  still saved.
- MCP gains `gg_notes_list` (read-only) plus the gated `gg_note_add`,
  `gg_notes_apply` and `gg_note_rm`.
- A second embedded skill, `reviewing-with-gg`, teaches agents the lane;
  `gg init` installs both skills per agent and `gg skill path [review|using-gg]`
  prints a materialised copy. `agentskill.Version` → 63, `ReviewVersion` → 2.
- A commit note now stores the FULL sha, so a CLI note and a TUI note on the
  same commit share one target.
- **Final-review fix wave.** `gg diff --hunks <root-commit>` (and
  `gg note add --hunk N --rev <root-commit>`) now reads that root commit's
  own change against the empty tree, instead of erroring. `gg note list`/
  `gg note clear` and MCP `gg_notes_list` now reject `--cached`/`--rev`
  without `--file` (exit 2) instead of silently falling back to every
  address. MCP `gg_notes_list` rejects an unknown `type` instead of
  returning an empty list, and
  `gg_note_add`/`gg_notes_apply` honour `$GG_AGENT` for their author default
  like the CLI already did (shared in `domain.NoteAuthorDefault`).

### Merge previews (GitHub-PR-style diff of `source → target`)

- **What it is:** the diff `git diff target...source` — what merging `source`
  into `target` would bring in — instead of the tip-to-tip compare. Saved
  pairs store branch NAMES and recompute from the live tips.
- **TUI:** a fourth left tab **Previews** (ctrl+←/→, click) with live rows
  `label  source → target  N files ↑M` (or `merged` / `missing: x` / `no
  common base`); `enter` opens it in the compare view, `a` adds (branch-name
  completion, ctrl+s swaps), `e` renames, `d` removes, `s` saves the reversed
  pair. The Branches pair picker (`m`+`m`) gained **Merge preview A → B…**
  with show once / show and save / swap direction. An open preview re-opens
  itself when either tip moves and closes with a notice when the pair is
  merged or a side disappears.
- **CLI:** `gg preview list|add|rm|rename|show [--patch]|diff [--patch]`;
  `agentskill.Version` → 64.
- **Web:** a **previews** sidebar group (`+` to add, right-click for
  rename / reverse / remove), a **merge preview … → current** row on branch
  rows, `/api/preview*`; the open page follows moved tips over SSE.

- The diff view's `.` menu grows two WHOLE-FILE review-note rows, offered
  wherever the cursor sits (unlike Edit / Reply / Delete, which need a note
  next to it). **List notes…** is the file's inventory: one row per thread in
  anchor order — `◆ new:15  ada  summary  +2`, the ◆ in the thread's own
  colour and only the summary trimmed — with type-to-filter over summary and
  author, `enter` to close and land the cursor on a thread's anchor (a folded
  note expands the view, as `}` does) and `esc` to leave the cursor alone.
  **Remove all notes…** deletes every note and reply stored at the open diff's
  address — never the whole repository — behind a typed `remove all`
  confirmation; anything else keeps the popup open and says what was expected.
  New `domain.NotesClear(ctx, addr)` does the removal in a single store write
  and reports the count the notice quotes.

- `?` works inside the diff window and opens the help with that window's
  footer keys listed in full first (the footer truncates on a narrow
  terminal), then the Diff view section. The repo switcher (`R`) stays open
  under its foreign-filesystem confirmation: answering No returns to the list
  with its filter and selection intact instead of closing everything.
- **Review notes (phase 1).** Anchor a note to a diff line and it persists —
  per repo, machine-local, outside git. In the diff view `c` adds one at the
  cursor line (summary + optional rationale; on a line that exists in both
  versions the form's side field picks old or new, new by default — on the
  web the half of the row you click decides), `E` edits and `R` replies to the
  note next to the cursor (a chooser when several share the line), `a` hides or shows agent-written notes (your
  own always stay visible), `}`/`{` jump between annotated lines — expanding a
  fold when the note hides under one, and stepping to the next file that
  carries notes on a second press — and the `.` menu deletes one. Notes render
  as hunk-style boxes under their line, in the pane of the side they belong
  to (blue frame for a person's note, purple for an agent's, grey once the
  line they were written about has changed), the title in the top rule
  ("agent note · ada · path R204"), the summary bold and the rationale
  wrapped; the Files and Commits panels show a `◆N` badge. `gg web` mirrors
  all of it over `/api/notes` with live updates. Notes re-anchor by a
  fingerprint of the lines they were written on, so they follow the code as it
  moves; a background sweep at every gg start drops notes older than
  `[notes] max_age_days` (default 30, `-1` keeps forever) and notes whose
  anchor is gone, and `[notes] max_entries` (default 2000) caps the store.
  A note belongs to the diff that created it — the unstaged, staged,
  untracked or commit diff, whose two sides it is re-anchored against — so a
  note taken on the **staged** diff follows the index and survives further
  edits to the working file. A **two-sided comparison** (and any diff against
  a stored copy: a shelf entry, a bookmark) carries no notes at all, in the
  TUI and in `gg web` alike: its two sides belong to no single address, so a
  note there could not be re-anchored later.
- **Blame and file preview are syntax-coloured.** The blame view (`b`) and the
  files view's View file preview colour code by file type with the same lexers
  and `[ui] diff_syntax` switch as the diff views; the cursor line itself stays
  plain reverse video rather than mixing in per-token colours.
- **Diff cursor polish.** The ru/ko/zh footer hints use the same word for
  "align" as the `.` menu rows; an empty editor setting that falls back to
  the default editor still opens at the cursor line; more tests around the
  cursor's empty-view, fold and marker edge cases.
- **Diff view line cursor.** The full-screen diff now has a current line:
  `j`/`k` (or `alt+↑`/`alt+↓`) move it (the view scrolls only as needed), `↑`/`↓` and the wheel
  keep scrolling the viewport without moving it, `pgup`/`pgdn`, `home`/`end`
  and `n`/`p` move it too, and a left click places it. `z` cycles the line's
  position in the view (center → top → bottom; also `.`-menu rows). `e`
  opens the file in your editor at that line — live for a working-tree diff,
  a read-only copy of the revision for a commit diff — with the right goto
  syntax for vi-style editors, VS Code-style editors, helix, sublime and
  zed. The marker is `[ui] diff_cursor = "row"` (background), `"number"`
  (gutter only) or `"off"`; the `.` menu's **Cursor marker** row switches
  it for the session. The header names the cursor line. This is the anchor
  review notes will use.

- **Diff views colour code by file type.** The TUI side-by-side diff and the
  `gg web` diff table now colour keywords, types, function names, strings,
  numbers, comments and operators, chosen by file name through chroma's
  ~300 lexers. Each side is lexed whole (block comments and raw strings keep
  their state across lines) and the runs are cached with the diff, keyed by
  source line so the shared aligned rows stay untouched. Word-level emphasis
  still wins inside a changed row. A renamed file's old side is lexed with
  its old name's grammar. Sides over 1 MB or files with no known
  lexer render plain. `[ui] diff_syntax = "off"` disables it. New pure
  package `internal/syntax`.
- **Hunk picker: `enter` walks, `ctrl+s` applies.** In the conflict resolver
  `enter` used to be "apply" — with any region still undecided it refused,
  posted the count, and yanked the cursor to the first undecided region,
  which read as "you must pick something in every block before enter does
  anything". Now `enter` jumps to the next region still undecided (wrapping
  from the last to the first; with nothing left it says so and points at
  `ctrl+s`), and `ctrl+s` is the apply key — same gate as before: it refuses
  while regions are undecided, otherwise writes + stages the file and closes
  the picker (from the `x` process and from the Files-panel `enter` alike).
  The `H` stage/unstage pickers share the surface, so they take the same
  keys: `enter` = next hunk (wrapping), `ctrl+s` = apply. Hints now spell it
  out: `[n] next hunk  [p] prev hunk  [enter] next unresolved  [ctrl+s]
  apply` (`[enter] next hunk` in the staging pickers). `n`/`p` wrap around
  too. New `s` **skips** a region: resolved with no lines from either side
  (the state a pick-then-unpick used to leave) and on to the next undecided
  one; `s` again un-skips. In the staging pickers `s` resets the hunk to its
  default and steps on. The region label reads "— skipped" for that state.

- **`enter` on a conflicted Files-panel row opens its hunk picker.** A `U`
  row used to be a dead key on `enter` (the diff view refuses unmerged
  files); now it hands the file straight to the region/line conflict
  resolver — the same surface the `x` process's `enter` opens — without
  passing through the process: apply writes and stages the file, `esc`
  returns to the Files panel. A modify-delete conflict has no regions, so
  `enter` posts the "only for files modified on both sides" line instead
  (`x` keeps its keep/delete keys). The footer shows `[enter] resolve` on
  such a row and the `.` menu gains **Resolve conflicts…**. Under the hood
  the per-file pipeline is now plain functions shared by both entry points
  (`conflictPickable` → `loadConflictFileCmd` → `parseConflictDoc` →
  `newConflictPicker` → `ResolveConflictHunks`), replacing the inline
  parse/gate copies.

- **`gg web` tags show whether the remote has them.** The sidebar's tag
  rows now carry the TUI's ▲ after a tag the default remote is known to
  have, and a dim ▵ after one it is known NOT to have; a tag with no verdict
  yet shows nothing. The verdict is the last remote listing the server took
  — the first tags load starts one in the background, the interval
  `remote_tags` lane keeps it fresh (its answer was previously thrown away),
  the pre-push tag check refreshes it for free, and a successful push tag /
  delete-from-remote folds in at once. The tag menu's **delete … from
  remote** row is hidden for a tag the remote is known not to have.

- **Fixed: `gg web` push looked dead while it checked the remote for tip
  tags.** Pushing the current branch first asks the remote which tip tags it
  lacks (the TUI's `P` flow, bounded at 5s). The page showed nothing for that
  round trip — no status line, an enabled button, and every extra click
  fanning another `ls-remote` — so against a slow remote a push right after
  tagging read as "nothing happened" until a reload. The web now shows the
  TUI's `⟳ checking remote tags…` line, holds the push button for the check,
  drops a repeat press onto the running check, and, like the TUI, cancels
  with a notice when an operation or another dialog started meanwhile.

- **Tests: background git maintenance is off under the suite.** With git
  ≥ 2.46 `git commit` detaches its auto maintenance, so a fixture's last
  commit could return while a child still held
  `.git/objects/maintenance.lock`; the template copy then listed a lock that
  was gone by the time it opened it (`TestReflogEndpointPages` flake on CI).
  The pinned test git config now sets `maintenance.auto = false` and
  `gc.auto = 0`.

- **`f` finds the current row on the Branches and Worktrees tabs.** On a
  long branch list the checked-out branch is often off-screen; `f` now
  jumps the cursor to it (the list scrolls along), honoring the active sort
  and reporting instead of moving when a `/` filter hides it or HEAD is
  detached. On the Worktrees tab `f` jumps to the worktree gg is running
  in. Remotes keeps `f` = fetch. The footer advertises `[f]ind current`,
  the `.` menu carries the same row, and the help lists it. In `gg web`,
  the branches section header gained a ⌖ control that scrolls the
  checked-out row into view and flashes it (unfolding the section first);
  the palette and the ☰ Branches group offer it as **go to current branch**.

- **Stash window: `/` filters the list.** On the `S` stash window, `/`
  opens the same live filter the Commits panel has: every typed rune narrows
  the rows (ref + subject, case-insensitive), the cursor snaps to the nearest
  match at/after it, `enter` keeps the filter (shown in the title as
  `Stashes /query`), `esc` drops it, and `ctrl+r` clears a kept filter with
  the cursor staying on the same stash. `l`/`enter` and the `.` apply / pop /
  drop / copy-ref menu act on the visible row, and a background reload clamps
  the cursor against the filtered list. The footer strip and help window
  advertise the key.

- **Backlog fixes from the comment audit.** The web worktree post-create
  hook is now read from the *active* repo config (the machine-local private
  file when one exists), the same file the settings panel writes it to — a
  private-config repo used to show its hook and never run it. In the TUI, a
  two-sided compare diff no longer offers bookmark/shelf/compare rows that
  would have addressed a path like `a.go ↔ b.go` (the compare view is now
  structurally marked), the help text no longer claims ctrl+p opens the
  palette over the review viewer, and the external-tools settings test now
  actually asserts that opt-in conflict tools default unchecked and are
  written when checked. `TestSquashMarkedCommits` asserts the op's done
  verdict instead of masking an aborted rebase behind a misleading message.

- **`gg web` settings and confirms: fixes from a full wiring audit.** Every
  settings control, context-menu row, prompt, confirm and palette/☰ entry was
  traced statically and exercised in a headless browser; the wiring was
  sound, the defects were all in *effect*:
  - The settings **show graph** toggle now redraws the open commit list and
    brings the browser's own graph pref (what `g` writes to `/api/uistate`)
    in line, so a reload no longer silently undoes the click.
  - The settings **commit sort** switch re-fetches the feed the server just
    reset instead of leaving the old order on screen.
  - **Esc dismisses every confirm.** The modal used to map Esc only to a
    literal `abort` option and swallow every other key, so the fast-forward
    and reset confirms (`Yes`/`No`), the push-tags, search-deeper, repair,
    discard and go-to-worktree confirms could only be closed with the mouse.
    Esc now answers the non-committal option (`abort`, `cancel`, `no`,
    `stop`, `keep`, `skip`); a list with no safe reading stays modal. The
    fast-forward/reset confirms use the danger vocabulary (`reset` renders
    red) like every other destructive confirm.
  - The header stash button carries the paused-merge gate its sibling stash
    surfaces already had; the remote-tags refresh row is captioned (TUI) —
    the web has no ▲ markers — and the intervals note states the 10 s floor;
    the remotes list's "… more (capped at 100)" notice no longer looks
    clickable.

- **`gg web` refreshes itself.** The web server now runs the same refresh
  machinery as the TUI: a file watcher on `.git` (branches, remotes, reflog,
  worktrees — `[refresh] <source>_watch`) and an interval lane for the rest
  (status, tags, the commit feed, plus the background `fetch` and
  `remote_tags` lookups), all driven by the per-repo `[refresh]` settings
  the TUI already honors. Changes are pushed to every open tab over one
  persistent `GET /api/events` stream and the page re-fetches only the
  sources that changed (the commit feed reconciles in place — paged history,
  scroll and cursor survive). Pushes pause while an operation started from
  the web is running; a dropped stream reconnects and reloads in full. The
  settings panel gained a file-watch toggle on each eligible interval row
  (and reports when the filesystem — WSL2 9p — cannot watch), and its refresh
  section no longer says "(TUI)": the same numbers now apply to both. The
  four `*_watch` keys ride the settings wire as `refresh_watch`.

- **Soloed/scoped commit views color the ● dots by branch territory.** When
  the Commits feed is scoped (Solo this branch / Solo from this commit /
  Add to commit view), a linear history collapses to one lane and every dot
  used to share one color. The dot color now follows the commit's line of
  development: it changes below another branch's tip (so the commits branch A
  adds over its base B stand out, and B's over C below that) and on every
  merged-in line — through the whole loaded history, in list mode and on the
  graph's node dots. Boundaries are the merge-base fork points against every
  other local branch (queried async per scope, so they are found even when the
  base branch has moved on past the fork and left no decoration in the walk —
  the common case), plus any other tip decorated inside the walk (other local
  tips, other remote tips; the scoped branch's own tip and upstream never
  split their own segment; tags never do). Fork points re-query when branch
  tips move. Path/author/date-filtered walks keep plain lane colors
  (non-contiguous history has no honest first-parent chain). Unscoped views
  are unchanged. Known gap: a base that exists only as a remote-tracking
  branch (no local counterpart) contributes no merge-base fork point.
  The web UI has the same coloring: a soloed `/api/commits` feed carries a
  per-row `seg`, and the commit list's node dots (SVG graph and flat mode)
  take that color; unsoloed and filtered feeds omit it. The segment walker
  moved to `commitgraph.SegmentLayer` so both frontends share one engine.

- **The TUI file panels' `.` action menu offers "Stage all files".** On either
  file panel (Files or Staged), whenever anything is unstaged, the new row —
  placed right after "Stage file" — stages every working-tree change in one op
  (`git add`, untracked files and the unstaged half of a partially-staged file
  included), matching the web files menu's "stage all". Hidden while a
  conflict exists or a merge/rebase sits paused, same gate as "Unstage all":
  mass-staging then would mark conflicts resolved markers-and-all.

- **The TUI file panels' `.` action menu offers "Unstage all".** On either
  file panel (Files or Staged), whenever anything is staged, the new row
  pulls every staged file back out of the index in one op (`git restore
  --staged` — the staged half of a partially-staged file included), matching
  the web files menu's "unstage all". Hidden while a conflict exists or a
  merge/rebase sits paused (conflicts resolved, commit pending): unstaging
  the auto-merged results then would quietly hollow out the merge commit.

- **Branch pair menus offer fast-forward when one branch is strictly behind
  the other.** Marking two branches in the TUI (`m` + `m`) and dropping a
  branch onto another in the web sidebar both probe the pair first (new
  domain query `FastForwardPair`, web `GET /api/ff-pair`); when one tip is an
  ancestor of the other, a "Fast-forward <behind> to <ahead>" row appears
  alongside merge/rebase — direction auto-detected, no merge commit, nothing
  rewritten. The engine's `FastForward` op gained a `Branch` field: a named
  branch that is not checked out advances via a same-repo ff-only fetch
  (working trees untouched); the current branch keeps the `merge --ff-only`
  path; git's own refusal covers a branch checked out in another worktree.
  The web op reuses `op:"fast-forward"` with `onto` naming the tip to reach.

- **Gitignored files can now be staged (and committed) on request.** Staging
  a path that .gitignore excludes used to die with git's raw refusal
  ("The following paths are ignored by one of your .gitignore files…").
  The engine's `Stage` op now raises a `stage.ignored` decision offering
  `force-add` (retry with `git add -f`) or `abort`; the TUI shows it as a
  modal (esc aborts), and the CLI answers it with the new `gg add -f` flag —
  a non-interactive add of an ignored path without `-f` still fails with
  git's refusal, exactly as before. Anything else the same `git add` staged
  stays staged either way.

- **Rejected-push diagnosis now recognizes a conflicted rebase.** After
  rebasing over a moved trunk and resolving conflicts, pushing the branch
  wrongly led the rejection prompt with "rebase" again — the diagnosis
  compared patch-ids, which the conflict resolution had changed, so the
  rewrite looked like new remote work. The branch's own reflog is now
  consulted first: a remote tip the branch itself pointed at before is a
  local rewrite by definition, so the prompt leads with force-push and says
  the remote holds only the old copies of your commits. Patch-id comparison
  remains the fallback when the reflog is missing or expired.

- **Stale fetch mappings no longer brick every pull.** A per-branch fetch
  refspec (the kind the post-push "add a tracking mapping?" prompt writes)
  whose branch was later deleted on the remote makes **every** `git fetch`
  exit 128 (`fatal: couldn't find remote ref …`), blocking pulls of unrelated
  branches. SmartPull and fetch-all now detect that exact failure, verify via
  `ls-remote --heads` which mapped branches the remote really lost, and raise
  one `fetch_mapping.stale` fork covering all of them: **remove-and-retry**
  unsets each stale refspec value (`git config --unset --fixed-value`, sibling
  refspecs untouched), deletes the dangling `refs/remotes/<r>/<b>` tracking
  ref, and retries the fetch; **abort** keeps everything and surfaces the
  original error. An unanswerable decider (the background auto-refresh lane's
  empty `MapDecider`, piped CLI runs) skips the heal — config is never mutated
  unseen. CLI: `gg pull --on-stale-mapping remove|abort` pre-answers the fork;
  `gg remote fetch` now prompts interactively. New verbs: `ConfigUnsetValue`
  (fixed-value multivar unset), plus `ListRemoteHeads`/`ConfigGetRegexp`
  exposed to the engine.
- **TUI: the display-mode cycle is `ctrl+w` everywhere.** Every surface that
  cycled cutoff / wrap / scroll with `z` (panels, diff/history/blame/stash,
  files tree, and all list popups — repo switcher, bookmarks, shelf, finder,
  git-config, settings, conflict resolver, hunk picker, pair-op, notices,
  remote heads, help) now uses `ctrl+w`; the `.` menu's briefly-added
  `ctrl+z` follows suit. All `[z]`/`[ctrl+z]` footer and hint labels read
  `[ctrl+w]` (four bundles updated); the diff-view hint dropped its `lines:`
  prefix to stay within its width budget. `z` no longer does anything in
  those surfaces (in filter inputs it was already query text).
- **TUI: the `.` action menu is type-to-filter.** Typing any character now
  filters the rows directly (the old `/` prefix is gone), and no key runs an
  action anymore — `enter` on the highlighted row is the only trigger, so
  every letter, `j`/`k`/`q`/`z`/space included, is filter text. Labels lost
  their `[x]` key hints: the footer-registry rows now carry clean menu labels
  ("Switch to branch", "Stage file", "Filter commits…", …) while the footer
  keeps its hint style. `esc` clears an active filter first and closes on the
  next press (or immediately when nothing is typed); the display-mode cycle
  moved from `z` to `ctrl+w` (labels embedding long branch names still wrap).
  The redundant footer-label rows ("[i] message [I] in editor", the inert
  graph-keys row) dropped out — their dedicated direct-run rows remain.
- **`gg web`: ☰ menu regrouped.** Six labelled groups in a fixed authored
  order — Actions, Branches, Search, Repositories, UI, Config — replacing the
  old sorted git/repositories/ui split; rows that used to self-register from
  feature modules (git config, apply a patch, stash a selection, amend, find
  a file, feed filter, agent setup, browse remote branches) now sit in their
  groups in `palette.js`, with `extraRows("menu")` kept as the hook for rows
  it doesn't know about. On a Remotes row's context menu, **browse remote
  branches…** now sits second from the bottom, fenced by a separator from
  the delete row below it.

- **`gg web`: Browse remote branches.** The ☰ menu (and every Remotes-row
  context menu) gains **browse remote branches…** — the web twin of the TUI
  picker: branches that exist on the remote but were never fetched (hidden by
  a narrowed fetch refspec, so invisible in the Remotes section), listed via
  one `ls-remote` behind `GET /api/remote-heads` (remote chooser first when
  the repo has several remotes), type-to-filter; clicking a branch offers
  check out (stay) / check out and switch, starting the new
  `checkout-remote-head` wire op. Wire values are identifiers re-resolved
  server-side against fresh `RemoteNames`/`UnfetchedRemoteHeads` reads (the
  add-fetch-mappings allowlist pattern), so a stale picker refuses instead of
  double-mapping.

- **Browse remote branches — check out a branch your fetch refspec doesn't
  cover.** In a narrowed/single-branch monorepo clone, branches that exist on
  the remote but were never fetched are invisible to the Remotes panel. The
  command palette's **Browse remote branches** entry (`ctrl+p`) and the
  Remotes panel's `.`-menu row list them via one `git ls-remote --heads`
  (a network read; no objects move), filterable with `/`; `enter` offers
  **checkout** (create the local tracking branch, stay where you are) or
  **checkout and switch** (auto-stash, via the SmartCheckout/SmartSwitch
  path). Either writes a per-branch fetch mapping first — never the wildcard
  refspec, so the next `git fetch` stays narrow — then fetches exactly that
  branch (new engine op `CheckoutRemoteBranch`, new domain queries
  `UnfetchedRemoteHeads`/`RemoteNames`). Repos with several remotes get a
  remote chooser first.

- **Marking is gated to panels that use it; esc clears file marks.** `m` used
  to set a dead ◆ mark on the Worktrees, Remotes, Tags, and Reflog panels —
  nothing ever consumed it (pair operations exist only on Branches), so the
  key is now inert there. Marking keeps working where it means something:
  Branches (pair-op picker), Commits (◉ compare set), and the file panels
  (multi-select). On the file panels, esc now drops ALL m-marked files at
  once — mirroring the Commits esc behavior on the ◉ set — before falling
  through to the mark/highlight/filter peeling order.
- **Template-repo test fixtures.** The per-test `git init` + add + commit
  setup (4+ process spawns per test, ~4,000 tests) is replaced by copying a
  cached template repository built once per test process
  (`internal/gittest.TemplateRepo`/`BasicRepo`) — a pure file copy, no
  processes. On Windows, where process creation dominates the suite's wall
  clock, the tui package runs ~20% faster; helper signatures are unchanged.
- **The test suite runs green on Windows, and several real Windows bugs fell
  out of making it so.** Product fixes: worktree paths from git (worktree
  list, `--show-toplevel`, git dirs) are normalized to native notation, so
  `worktree remove/move` path matching, current-worktree markers, the repo
  switcher's same-repo detection, and web re-root work with `C:\` paths;
  shelved-commit tar members keep git's forward-slash notation (listing,
  member lookup, and export were broken on Windows); external-tool captures
  run their .bat with `@echo off` (cmd.exe used to echo the command line into
  the captured output — a generated commit message began with the prompt
  line) and generated messages normalize CRLF; the web restore-entry guard
  now rejects `/`-rooted destinations on Windows too; replacing the span sink
  closes the old one (an open log file was undeletable on Windows). State
  resolution change: an explicitly-set `XDG_STATE_HOME` now wins over
  `%LocalAppData%` on Windows (it is a deliberate override, and it is how
  tests keep off your real gg state — test fixtures used to leak into live
  profiles/prefixes/agent targets). Test infrastructure: a pinned git
  environment (identity, `autocrlf=false`, no signing) makes every test repo
  deterministic regardless of the machine's gitconfig — Git for Windows'
  `autocrlf=true` alone accounted for ~100 CRLF failures.

- **`./test.sh` streams progress.** Long stages used to sit silent for
  minutes and then dump everything at once; each package now prints one line
  the moment it finishes — `ok <package> <time> <N> tests` (or `(cached)`), a
  failing package dumps its full output inline under its `FAIL` line, and
  `-v` keeps go test's raw stream. Two more test files that read the global
  session-failure ring (`domain/failures_test.go`, `remote_tags_test.go`)
  went back to serial — a parallel neighbour's recorded failure could leak
  into their assertions.
- **Stash window under an open file tree: consistent enter / `.` / esc.**
  With the stash's file tree open and focus on the stash-list side, `enter`
  used to open the old Apply/Pop/Drop popup and `.` showed the commit-list
  menu. Now `enter` is inert there (it already drilled in), `.` shows the same
  four stash rows it shows without the tree (Copy stash ref + Apply / Pop /
  Drop), and the footer says so instead of advertising commit-list keys. esc
  peels one surface at a time: first the file tree (back to the stash list),
  then the stash window. The now-unreachable Apply/Pop/Drop popup was removed.
- **Stash window: tab cycles focus, enter drills into files, `.` holds the
  actions.** `tab`/`shift+tab` in the stash list now cycle focus into the left
  panels and back (the window stays open, like `←`/`→`). `enter` on a stash
  drills into its file tree with focus on the tree — the same gesture as
  `enter` on a commit (`l` still opens it focused on the list side; with the
  tree already open, `enter` on the list keeps opening the action popup). The
  Apply / Pop / Drop actions moved to the `.` context menu (alongside Copy
  stash ref); Drop still confirms first. Footer and `?` help updated.
- **Jumping to a commit while the stash window is open no longer mixes the two
  views.** With the stash list open and focus released to the left column (←),
  `ctrl+g` (solo + tip) or `enter` (go to tip) on Branches landed focus on the
  Commits panel *behind* the still-open stash list: keys fell into the stash
  view, the feed was silently re-scoped out of sight, and the hidden commit
  row's truncation tooltip drew as a stray yellow strip over the stash box (the
  same strip could appear from plain stash browsing whenever the covered commit
  row was truncated). Landing in the Commits feed — goto-tip, solo, tag solo,
  file-finder commit jump, eager search — now closes the stash window first, so
  the jump arrives somewhere visible; and the truncation tooltip is suppressed
  for the covered Commits panel while the stash list owns the right column
  (left-panel tooltips still work).
- **`push` lands on the branch it names, whatever your git push config says.**
  gg ran `git push <remote> <branch>` — a one-sided refspec, whose *destination*
  git resolves through `push.default` and any `remote.<name>.push` refspec. So
  on a repo with `push.default = upstream`, pushing a feature branch whose
  upstream is `origin/main` sent it **to main** (verified: `feature -> main`,
  reported by gg as a plain `✓ pushed`), and a `remote.origin.push =
  refs/heads/*:refs/heads/sandbox/*` mapping silently redirected it to
  `sandbox/<branch>` — while every gg surface said only "push `<branch>`".
  Nothing in the UI could express the real destination, and the rejected-push
  recovery then reasoned about the wrong ref. The verb now spells the
  destination out — `<branch>:refs/heads/<branch>` — so the push goes where the
  UI says and `-u` records that branch's own upstream. Tags (`refs/tags/…`) and
  remote-branch deletion were never affected; both were re-checked against both
  mappings. If you relied on `push.default = upstream` to push a branch onto a
  differently-named remote branch, gg no longer does that — use git directly.
- **A rejected push now tells the two reasons apart before offering to
  rebase.** Git reports one non-fast-forward rejection for two opposite
  situations: the remote gained commits you don't have, or you rewrote your
  own history (rebase/amend/squash) and the remote still holds the *old
  copies* of your commits. The recovery only ever considered the first, so
  after rebasing a feature branch onto `main` the offered `rebase` — a
  `git pull --rebase origin <branch>` — integrated your own stale commits back:
  git dropped the rebased copies as patch duplicates, restored the published
  ones, and replayed `main`'s commits on top of them. The branch came back
  looking like "main was rebased onto my work", and the local rebase was gone.
  A rejected push is now **diagnosed** first (`inspecting the remote`): one
  `git ls-remote` names the remote tip and, when that tip is an object we
  already hold — which is exactly the rewrite case — two `rev-list --count`s
  (one with `--cherry-pick`) say how many remote-only commits are patch twins
  of our own. Nothing is fetched. The fork then reads true: a **local rewrite**
  leads with `force` and says the remote holds only the old copies; a genuine
  **remote gain** is unchanged (`rebase` leads); a **mixed** remote — real new
  work *plus* stale copies — keeps `rebase` first but names both. A branch
  pushed **without being checked out** (the Branches-panel `Push <branch>`)
  still never offers rebase — that would rewrite HEAD's branch — but its prompt
  no longer claims new commits either. Every option
  stays on offer in every case, the option values are untouched (so
  `gg push --on-reject rebase|force|abort` and the MCP/web mappings keep
  working), and any classification failure falls back to the previous prompt.
- **Web: mashing `r` no longer stacks up overlapping reloads.** A reload
  answers to `r`, the footer chip and the palette alike, and every start used
  to fan the same ten requests at the server — which answers them one at a
  time under the per-repo gate. So four presses did not reload four times
  faster: they queued behind each other while the commit list churned under
  four `?reset=1` walks, each throwing away the pages the one before it had
  just walked. Measured on a 7.6k-commit repo: four presses turned a 3.4s
  `/api/status` into 3.4 → 5.5 → 7.6 → 9.9 seconds, and 12 requests into 48.
  Reloads now run under a **single-flight gate keyed by task type** — while
  one is in flight the next start is dropped rather than queued, which is
  honest because a reload is idempotent: the running one is already fetching
  what the second press wanted. The press is not swallowed silently, the
  `⏳ reloading…` notice is re-shown, so the key never reads as dead; and a
  generous timeout backstops a start whose promise never settles, so one lost
  task cannot wedge its type for the life of the page.
- **Web: the file list shows the commit's date too.** The browser's file-list
  header grows a second line under its title carrying the commit's author date
  and author — `2026-08-17 15:04 · gigagit` — the TUI's line, in the same
  format. `/api/commit/{sha}` now serves `time`/`author`/`subject` alongside the
  files (via `domain.CommitMeta`), which is the only source for a commit opened
  from a **sidebar tag**: that path has no feed row behind it to take a date
  from. The stamp is rendered in the **browser**, because only the viewer knows
  the viewer's timezone, so `files.js` carries a port of the Go formatter and a
  node-shelling guard test holds it to `model.CommitDateLayout` — the constant
  the TUI formats with. The working tree, a comparison and a stash open with no
  date line at all: each file-list stage starts without one, and only a commit
  open sets it.
- **The commit files view shows the commit's date.** Opening a commit's file
  tree (`l` on the Commits panel, `enter` from Tags/Reflog, `#` goto-SHA) now
  draws a line directly under the title with the commit's **author date and
  author** — `2026-08-17 15:04 · gigagit` — the same stamp the `i` message
  popup shows, from the same formatter. Answering "when was this?" no longer
  costs a popup. The line lives on its own row rather than in the title, so a
  long subject can never truncate the date out of view, and it keeps step as
  you walk the commit list with `j`/`k` under an open tree. A commit opened by
  **hash** — from Tags, the Reflog, or goto-SHA — carries no date on the row
  that opened it, so gg now resolves one (a new single-invocation `CommitMeta`
  read, on the load goroutine); that lookup also fills in the subject, so a
  goto-SHA view stops being hash-only, and it feeds the `i` popup, which used
  to print `Date: (unknown)` for exactly those commits. If the date cannot be
  resolved, no line is drawn at all — no `(unknown)` placeholder parked under
  the header — and the tree gets its row back. A **comparison** (two
  endpoints), a **stash** and a **shelved commit** have no single commit date
  behind them and keep their current headers unchanged.
- **Web: every list can be sorted, like the TUI's `o` key.** The sidebar's
  **branches**, **remotes**, **worktrees** and **tags** sections each carry a
  small chip in their header showing the current order; clicking it cycles
  **git** (git's own emission order) → **name↑** → **name↓** → **date↑** →
  **date↓**, exactly the TUI's five modes — case-insensitive names, stable
  ties, and an unknown date sorting last in both directions. Branches now open
  on **date↓**, so the branch you touched last is at the top (the TUI's
  Branches default). Tags have no date of their own — git does not record one
  per tag — so they offer the name orders only, as in the TUI. The working-tree
  file list has the same chip in its own header, plus the `o` key and an
  `o sort` footer chip; it orders files **within** the Changes / Untracked /
  Conflicts / Staged sections, never across them, and keeps its familiar
  name↑ arrangement as the starting mode. Because the remotes and tags
  payloads are capped at 100 rows, their order is applied **before** the cap —
  **date↓** on remotes means the 100 most recently updated, not the first
  hundred re-shuffled. Every list's order is remembered in gg's machine-local
  state (a random loopback port means the browser cannot remember it itself),
  and the worktrees payload now carries each HEAD's committer time so the date
  orders have something to sort on.
- **Web: ctrl+f means the same thing everywhere.** Typed inside the `\` filter
  bar's own fields it slipped past the page and opened the browser's find
  dialog — over the one screen whose own search is what you were reaching for.
  The bar answers it now, exactly as the `/` field already did.

- **Web: the sidebar toggle works again, and its key is now `t`.** Hiding the
  branches/tags/stashes column did nothing — from the key, from the ☰ menu's
  **toggle sidebar**, or from the footer chip. `toggleSidebar` asked for the
  state the sidebar was already in (`applySidebarHidden(!state.sidebar)`,
  where the argument means *hidden* and `state.sidebar` means *visible*), so
  the toggle had been idempotent since the layout moved into gg's state file.
  The key is `t` now rather than `b` — the column is the tabs, and `b` is
  worth keeping free. All three places that name it now say the same thing:
  the ☰ row, the footer chip (**t toggle sidebar**) and the `?` help row.
- **Web: two saved things, compared against each other.** The browser could
  already compare a commit or a file *against* a bookmark or shelf entry; the
  other direction — the one the TUI reaches from the bookmark and shelf popups
  themselves — was missing. Right-click an entry in either sidebar list and
  **compare with another entry…** puts two saved things side by side: two
  spikes, a bookmark against the frozen copy taken from it, or the same file
  shelved twice a week apart. The entry you start from is the older side, and
  the picker offers only entries of the *same kind*, so the TUI's "cannot
  compare a commit against a file" refusal has nothing left to refuse. Commit
  entries open the whole-tree comparison, file entries a single diff with both
  sides named. Each side resolves independently and hybrid, so a pair whose
  commits are both gone still compares — from the two frozen copies — and both
  fallbacks are named in the header. `GET /api/compare-entry` grew a
  `right_store`/`right_id` form alongside its `sha` one, and the sidebar's
  bookmark and shelf menus — the last two in the UI with no row registry —
  gained one, so a feature no longer has to reach them through the ☰.
- **Web: the browser can find a commit it has not loaded.** The `/` filter
  narrowed the pages already on screen, which on a 600k-commit repo is a
  rounding error — the commit you want is almost never in the first fifty.
  Four answers, all costing one page rather than one history: **`\` filters
  the feed itself** (path, author, message, since, until — git applies them
  during the walk, one control clears them, and the lane graph steps aside
  because lanes over a subset would connect commits that are not parent and
  child); **ctrl+f searches deeper**, paging unloaded history for the next
  match and digging PAST the hit on every repeat press, asking before it goes
  further; **`F` finds a file** by fuzzy match over every tracked path, ranked
  server-side and cached per HEAD, opening its history on enter; and
  **ctrl+click marks commits** — two marks compare, two or more squash into
  one (the plan is built server-side from a range gg reads itself, so a
  selection that is not on this branch or not adjacent is refused with the
  branch untouched). A commit's own menu can now **solo from this commit**,
  scoping the list to its ancestry with the same chip that clears it.

- **Web: git config, agent setup, an AI-written commit message, and amend.**
  Four settings-shaped gaps against the TUI, each behind its own surface.
  ☰ → **git config…** lists the keys gg documents with each one's effective
  value and where it comes from (this repo · global · git's own default), and
  edits it at the scope you pick — bools and enums get buttons, not a text
  field. The key is resolved server-side against `internal/gitconfdocs`: a key
  gg does not document is refused, never written, and keys set here outside
  that catalog are shown read-only, because a loopback page that could set
  `core.pager` or an alias would be running code the next time git ran.
  ☰ → **agent setup…** is `gg init` in the browser: the AI agents actually
  present on this machine, whether each carries gg's `using-gg` skill, and one
  button to install or refresh it. The commit box gained **generate** — a
  configured `commit_message` agent writes the message from the staged diff and
  fills the box for you to read and edit; it never commits, an unapproved
  command is shown in full first (the same approval the TUI remembers), and a
  run that hangs can be cancelled — and **amend…** (also in ☰), which rewrites
  the last commit's message after confirming that it is history editing and
  that a pushed commit then needs a forced push.
- **Web: whole-file conflict answers, a stash checklist, and comparing against
  a stored entry.** Three TUI-only shortcuts arrive in the browser. A
  conflicted file's menu now offers the **whole-file** resolutions — *keep
  current (ours)* / *keep incoming (theirs)* when both sides changed it, and
  *keep the modified file* / *delete the file* / *keep the base version* when
  one side deleted it, which the block picker cannot express at all — while
  **mark all N resolved (stage as-is)** sits in the conflict bar for when you
  already fixed everything in your editor (it stages the conflicted set
  exactly as it stands, markers included, and nothing else). **stash a
  selection…** (☰, or a file's own menu) opens a checklist of everything
  unstaged and untracked — space toggles, ticking all of it is the plain
  whole-tree stash. And a bookmark or shelf entry is now something you can
  diff *against*: **compare with a bookmark or shelf entry…** on a commit
  opens the whole-tree comparison, **compare with a stored copy…** on a file
  diffs it against a frozen one. A shelved commit still compares after the
  original commit is gone — the header says so when you are looking at the
  frozen copy rather than the commit itself. New endpoints
  `GET /api/compare-entry` and `GET /api/entry-diff` (both sides resolved
  server-side from an id and an allowlisted kind, and keyed for caching by
  resolved hash or entry id — never by a name that can be re-pointed), plus
  the `resolve-conflict`, `mark-all-resolved` and `stash-paths` operations.
- **Web: refresh says it is working, and starts the commit list clean.** The
  ☰ menu's **refresh** (and `r`, and the footer button) reloaded silently — on
  a repo where nothing had changed there was no way to tell it had run at all,
  which reads as a dead button. It now shows **⏳ reloading…** while it works
  and **reloaded** when it lands, the TUI's own status line. It is also a HARD
  reload now, as the TUI's `r` is: the reconciling reload keeps the pages you
  scrolled in, which is right after an operation and useless when the deep
  tail has gone stale because someone rewrote history — a manual refresh is
  that escape hatch. `GET /api/commits?reset=1` is the lane; the plain reload
  still reconciles.

- **Web: worktrees you can move, and git locks you can clear.** The browser
  could create a worktree and remove one, and nothing in between. The worktree
  menu now also offers **rename worktree…** (prefilled with the name only,
  resolved next to where it already lives) and **move worktree…** (prefilled
  with the whole path) — the same one operation the TUI's `e` runs, kept as two
  rows because renaming and relocating are different intentions. A *locked*
  worktree parks the engine's question in the modal (**unlock and move** /
  **abort**) instead of failing, and moving the worktree gg is standing in
  re-roots the server at its new path rather than leaving the page pointed at a
  directory that is gone. The commit menu gained the create-worktree **keep
  modes** — *worktree here, keeping the change staged / unstaged* — which cut
  the branch at the commit's parent with that commit's diff waiting in the new
  worktree; they are offered only where they can work, never on a root or merge
  commit. And when git dies hard and strands an `index.lock`, a bar names each
  lockfile with its age and clears them on one click, the recovery the TUI has
  had and the browser answered with a dead end. Presence is not proof of
  staleness, so gg reports the age and lets you decide; the delete is refused
  for anything that is not a lockfile inside this repository's git dir.

- **Web: a change can leave the browser as a patch, and come back.** `gg web`
  could do neither, so work that started there could only get out through git
  itself. A commit's right-click menu now offers **export as patch…** — `git
  format-patch -1 --binary`, downloaded as `<short>.patch` — and a file inside
  a commit offers **export this file's diff as a patch…** (`<short>-<file>.patch`).
  A merge commit is refused rather than exported: `format-patch -1` does not
  error on one, it silently emits a *different* commit's patch, so the download
  would look right and be wrong. Coming the other way, ☰ → **apply a patch…**
  takes the path of a `.patch` file and lands it; the engine detects the format
  itself, so a plain diff goes to the working tree and a format-patch mailbox
  parks its own *working-tree / commits / abort* question in the modal instead
  of the browser guessing. A missing file, a mailbox applied the wrong way and
  a conflicted apply each arrive as the engine's own sentence. The path is one
  the user types, not an upload: a browser never learns the path behind
  `<input type=file>`, and this server is loopback-only, so naming the file is
  the honest lane — the TUI's palette does the same. ☰ → **copy a bookmark or
  shelf entry to a directory…** completes the set, writing an entry's files to
  `<repo>.tmp/<name>` (the TUI's `t`), with the destination editable and an
  existing directory asking before it is overwritten. The per-entry row the TUI
  puts on the bookmark/shelf lists is not reachable from a feature module yet —
  the sidebar's two menus are the only ones that do not consult the row
  registry — so it lives in ☰ and names the entry in the picker.

- **Web: two commit-menu rows now behave as the TUI's do.** **Reset to here**
  asks *"Reset to `<sha>`? This moves the current branch ref."* before the
  engine's soft/mixed/hard picker — the browser went straight to the picker,
  asking *less* than the TUI before moving a branch ref. **Fast-forward to
  here** is hidden when the selected commit is conclusively not ahead of the
  current branch (the TUI's `feedDescendant` walk over the loaded feed, ported
  to the client; an inconclusive answer still offers the row and lets git
  judge), and it confirms with the TUI's *"Fast-forward to this commit?"*.
  Commit rows carry their parents' ids for the walk. Both come from a written
  behaviour audit of the web against the TUI — `docs/web-tui-behaviour-audit.md`
  — which lists what else still differs.

- **Web: pushing a branch offers its unpushed tip tags, like the TUI's `P`.**
  The browser pushed the branch and silently left the tags behind. It now runs
  the same 5-second-budgeted `git ls-remote --tags` check first and, when the
  branch tip carries tags the remote does not have, asks the TUI's question
  with the TUI's options — *Push branch + tags* / *Push branch only* /
  *Cancel* — then pushes the tags in one call **after** the branch push
  succeeds. A tip with no tags makes no network call at all, and a remote that
  does not answer within the budget is skipped rather than turning a push into
  a wait. Only the tip's tags are considered, and the names the client sends
  back are re-verified against what is actually at the tip before anything is
  pushed. `GET /api/push-tag-check` reports the offer; `POST /api/op`'s `push`
  takes the answer as `tags`.
- **Web: a notification centre — the browser can be told what's wrong.** On a
  single-branch or shallow clone the fetch refspec does not map every branch,
  so a push succeeds while its remote-tracking ref never moves: the ↓↑ tip
  markers and ahead/behind stay blind, with nothing on screen saying why. The
  TUI has offered to fix that behind `!` for a while; the browser had no way to
  hear about it at all. A red **! n notices** chip in the top bar (also `!`)
  now opens a centre listing every affected branch, each with its own repair,
  plus one **add mappings + fetch** for all of them. The repair writes a
  per-branch mapping and fetches only those branches — never the wildcard,
  which could turn the next fetch into a mass download on a monorepo remote —
  and the same finding adds an **add fetch mapping + fetch** row to that
  branch's own menu. Dismissals live in gg's machine-local prompt store, not
  the browser: `gg web` binds a random port, so every run is a new origin with
  an empty `localStorage`, and anything remembered there would come back. The
  refspec notice shares the TUI's notice id, so silencing it in one frontend
  silences both. `engine.Push`'s own post-push *"add a tracking mapping?"*
  question — which came back on every push of an unmapped branch with no way to
  stop it — can now be turned off per repo from the centre, where the finding
  and its repair stay listed, so turning the question off is not a way to lose
  the problem. Answering a suppressed question needs a decider that can speak
  with no client in the loop, and asking domain for the repo key from inside
  one deadlocks (the operation holds a write reservation while the query wants
  a read), so the key is cached by the handlers that resolve it outside an
  operation — a wedged push, caught in the browser, not by the Go tests.

- **Web: creating a tag is one dialog with both fields, like the TUI's.** It
  used to ask for the name, and only *then* spring a second prompt for an
  annotation — an option you could not see when you were deciding, prefilled
  with the commit's subject, with a **no message (lightweight)** button as the
  way out. **create tag here…** now opens a single box: the tag name, a message
  under it (**tab** moves between them), and the rule where you can read it —
  *leave empty for a lightweight tag*. The message starts empty, so annotated
  is a thing you choose rather than the silent default, and `enter` from the
  name creates either kind. The shared prompt grew the shape behind this
  (`body: {label, value, placeholder}`, a second multi-line field whose text
  reaches `onSubmit` as a second argument), so any other "one thing plus
  something optional about it" dialog can use it.

- **Web (internal): features register instead of editing shared files.** Adding
  anything to the browser frontend meant editing the same four places — one
  43-case operation switch, one route table, three menu builders and the static
  help overlay — so two people (or two agents) working at once collided on
  adjacent lines every time, in the files where a dropped menu row is hardest
  to notice. A feature now declares itself from its own file: `RegisterOp` for
  an operation (with the same builder shape the in-switch ones use, including
  the post-run cleanup hook), `RegisterRoutes` for endpoints, `registerRows`
  for context-menu rows in any of the eight menus, `registerHelp` for a row in
  the `?` overlay, and `mountOverlay` for a new full-screen surface. Nothing
  user-visible changes, and the existing 43 operations keep their switch — the
  registry is consulted first, then falls through.

- **Web: bookmarks and the shelf, stage 1.** gg's two own stores — the ones
  that are not git — had no browser surface at all: `internal/web` did not
  mention either. They are now two sidebar sections below the reflog (folded
  on a first run, and their folded state persists like every other section).
  A **bookmark** is a live reference to a commit (◆) or a file (▪); a **shelf**
  entry is a frozen copy — a file's bytes, or a commit's changed files — that
  outlives a rewrite, a gc, or deleting the source. Right-click a commit (the
  commit list or the reflog) for **bookmark this commit…** / **shelf this
  commit…**, which ask for a name prefilled with the subject, or a file (the
  files pane, a commit's file tree) for **bookmark this file** / **add to
  shelf**. Clicking a row opens what it points at — the commit, or that file's
  history — and its right-click menu copies or removes it.

  New endpoints: `GET/POST/DELETE /api/bookmarks`, `GET/POST/DELETE
  /api/shelf`, `GET /api/shelf/files`. The wire never carries a worktree or a
  branch: they are read from the served repo, so one POST cannot file an entry
  against another checkout, and the file-state name is an allowlist rather
  than a default.

- **Web: bookmarks and the shelf, stage 2 — putting an entry back.** A stored
  entry you cannot use is a museum piece. A shelved file now **restores to a
  path** (prefilled with its original one; the destination is repo-relative
  and an absolute one is refused rather than silently mirrored under the repo
  root), a shelved commit offers **restore a file…** — picked from a menu of
  the files it froze — and **cherry-pick this commit**, which re-applies it as
  a real `git cherry-pick` while the commit still exists and replays the
  format-patch mailbox frozen alongside the files once it does not. A
  bookmark's **copy its content to a path…** writes what it points at *today*,
  which is the difference between the two stores made concrete. Overwriting an
  existing, different file parks the engine's own confirm in the modal.
  `POST /api/op` gains `restore-entry` and `shelf-cherry-pick`. Still to come:
  comparing against a bookmark or shelf entry.

- **Web: cherry-pick, revert, reword, worktree-from-a-commit, review-a-commit,
  and undo last commit.** The browser could only move or drop a commit; the
  ops behind the rest already existed and simply had no wire or row. The
  commit menu gains **cherry-pick onto `<branch>`** and **revert this commit**
  (both confirm first; a conflict parks the engine's keep/abort decision in
  the modal), **reword this commit…**, **create worktree here…** (branch name,
  then path), and **review this commit (AI)…**, which scopes a review to
  `sha^..sha` — resolved server-side, root commits included. **undo last
  commit** joins the ☰ menu's git group and the palette.

  Reword needed somewhere to put a message: prompts gained a **multi-line**
  mode (a textarea, ctrl+enter or ctrl+s to confirm, since enter types a
  newline), and the row prefills it with the commit's whole current message
  from the new `GET /api/commit-message` — a body is lost the moment someone
  has to retype it. `POST /api/op` gains `cherry-pick`, `revert`, `reword` and
  `undo-last-commit`, `create-worktree` accepts a `sha` (new branch cut
  there), and the review endpoints accept `target=commit&sha=`.

- **Web: the commit menu can create an annotated tag, branch, fast-forward and
  reset.** Tagging from a commit produced a *lightweight* tag with no way to
  annotate it, so a tag made in the browser was awkward to push. **create tag
  here…** now asks for the name and then a message — prefilled with the
  commit's subject, so confirming produces an annotated tag object, ready for
  the Tags section's **push tag**; the prompt's **no message (lightweight)**
  button keeps the old kind (a prompt never submits empty, so the choice is a
  button rather than an empty enter). Three more rows join it: **create branch
  here…** (the shared create-branch dialog, prefix lane included, starting at
  the commit), **fast-forward `<branch>` to here** (hidden when the commit is
  already the tip; git refuses anything not strictly ahead), and **reset
  `<branch>` to here…**, which opens the same soft/mixed/hard picker the
  reflog's reset does. `POST /api/op` `fast-forward` now takes a `sha` as well
  as a `branch`, and the create-branch dialog moved from `sidebar.js` to
  `ops.js` so the commits panel can open it without an import cycle.

- **Web: right-click menus are grouped, and a destructive row is always fenced
  off.** The branch menu was one undivided run of seventeen rows, so *delete*
  sat flush against *copy commit id*. Every menu now separates its groups —
  the branch menu reads navigate · move commits · create · inspect · scope ·
  copy · **rename + delete**, with rename moved down beside delete (both
  change what the branch *is*, not where its commits are) — and every red row
  in every menu (delete, drop, discard, remove, reset-to-remote) is preceded
  by a separator. Menus write their separators unconditionally; `showCtxMenu`
  now trims the ones a conditional row leaves stranded (no leading, trailing
  or doubled lines), and a menu that authors none still gets one above its
  first red row.

- **Web: a menu opened near the bottom of the window is no longer cut off.**
  Placement reserved a fixed 120px below the pointer, so the taller menus —
  the reflog's, opened on one of the last rows — ran past the viewport floor
  with their last options unreachable. The menu is now measured after it
  renders and pulled back to fit on every edge; one taller than the window
  itself scrolls instead of overflowing.

- **Web: the reflog's "… more" row loads the next page.** It was a dead notice
  ("capped at 100") with no way to see the older entries. It now reads
  **… show 100 more** and fetches the next hundred; the expanded window is
  what later refreshes ask for, so a background refresh cannot fold the
  section back to the first page. `GET /api/reflog` takes a `limit`, and
  `truncated` now means "there is a next page" rather than "there was more".

- **Web: switching to a branch that lives in another worktree offers to go
  there.** git refuses to check out a branch a second worktree already holds,
  and the browser answered that with a bare error — a dead end. It now asks
  the TUI's question first (`<branch> is checked out in another worktree:
  <path>` → **go to worktree** / **cancel**), and going there re-roots the
  server at that worktree, carrying the same cross-environment repair offer
  the TUI's guarded switch does. Modal prompts keep their line breaks now, so
  the path lands on its own line (engine prompts gain the same).

- **Web: `repositories` is its own menu section.** Switching repository is
  neither a git operation nor a UI control, so the ☰ menu now reads
  **git** · **repositories** · **ui** · help, with *switch repo…* moved out of
  the UI group into the new one.

- **Web: the current worktree row is emphasised like the current branch row.**
  Both lists already used the same `✓` in the same colour at the same column;
  the worktree row was missing the bold that marks the branch row, which left
  the two looking unlike each other.

- **Web: the browser's layout is remembered by gg, not by the browser.** It
  never survived a restart, and the saving code was not at fault: `gg web`
  binds a RANDOM loopback port, so every run is a different origin and
  `localStorage` — where the layout lived — starts empty every time. The
  folded sections, both pane widths, the sidebar toggle and the graph mode now
  live in gg's machine-local state file (`prompts.toml`, beside the dismissed
  notices), read at boot from `GET /api/uistate` and written back through
  `PUT /api/uistate` (debounced; wire values allowlisted, widths bounded).
  Browser storage stays as a same-session cache. The state is machine-wide,
  not per repo — how you fold the sidebar is a habit, not a property of a
  repository — and a first run is still distinguishable from "I unfolded them
  all", so the defaults are never re-applied over your choice.

- **Web: sidebar sections fold on ONE click, and remember it.** Folding was
  double-click only, and two of the six lists ignored it entirely: `remotes`
  and `reflog` were missing from the CSS rule that hides a folded list, so
  their headers flipped to `▸` while the list stayed on screen — a toggle that
  looked broken. Now a single left click folds or unfolds any of the six, every
  header carries a chevron showing its state (`▾` open, `▸` folded) instead of
  only marking the folded ones, and a fresh install starts with **tags,
  stashes and reflog folded** so the sidebar opens on what you steer with. Your
  layout is saved per browser and restored on the next run; an explicitly
  emptied set ("I opened them all") is kept as such, not re-defaulted.

- **Web: a branch checked out in a worktree says where.** The browser Branches
  list showed no sign that a branch was open somewhere; it now carries the
  worktree's path after the name, the way the TUI's Branches panel does
  (`main /mnt/t/others/gigagit`). The path is shortened with the SAME algorithm
  the rest of gg uses — whole segments dropped from the middle around a single
  `…`, outermost parts surviving first — ported from `internal/tui/elide.go`
  into the web client and pinned to it by a test that runs both over one case
  table (skipped when `node` isn't installed). It re-fits live as the sidebar
  is dragged, and the Worktrees list shows the same elided path instead of a
  bare directory name. Hovering a row still gives the full path.

- **Web: one row shape for every sidebar list.** `remotes` had no styling at
  all — its rows sat flush against the pane edge and wrapped mid-name
  (`origin/feat/switch-dirty-` / `prompt`) while every other list was padded,
  nowrapped and ellipsized. All six lists (branches, remotes, worktrees, tags,
  stashes, reflog) now share the same row style and the same leading marker
  column, reserved even on rows with no marker, so names line up from the top
  of the sidebar to the bottom. The "this is the current one" glyph is `✓`
  everywhere — the Worktrees list's `●` is gone.

- **TUI: `pgup`/`pgdn` in the hunk picker.** A viewport page at a time —
  the line cursor in the selection grid (stepping across regions like the
  arrows), the scroll in the output pane; after an `alt+↑/↓` free-scroll
  the first page key snaps back and is consumed, like the plain arrows.

- **TUI: hunk-picker lag fixed and refresh no longer closes the editor.**
  Cursor movement in the conflict/stage/unstage picker was O(document) per
  keystroke: the grid styled every line of the file before windowing (35ms
  measured on a 5000-row doc; now windows first, 0.19ms), sanitization and
  the output pane re-ran per frame (now cached; the output reassembles only
  when picks change), and the whole main interface was re-rendered invisibly
  underneath every full-screen surface (now skipped — history/blame/diff get
  the same win). A background auto-refresh also reset the conflict editor to
  the file list, losing all picks; the picking session now survives
  refreshes while its file stays conflicted.

- **Web: finishing an operation no longer collapses the commit list.** The
  browser reloaded `/api/commits` after every state-changing op, and the server
  additionally dropped the whole feed (`resetFeed`), so a commit, merge or
  switch threw away everything you had scrolled in — a list scrolled to 850
  commits came back as 250. The reload now reconciles server-side (the same
  `CommitFeed.Refresh` the TUI uses), the feed is no longer dropped after an op
  (only a solo-scope change, a commit-sort change or a re-root rebuild it), and
  the client keeps its rows and scroll position while the reload is in flight
  and re-anchors the cursor to the same commit instead of snapping to the top.

- **An automatic commits refresh no longer throws away the loaded history.**
  Every refresh used to hard-reset the Commits panel to page 0, so a deep
  `ctrl+f` search or a long scroll was wiped on the next background tick,
  file-watch event, or completed operation — with a 30s refresh interval the
  list collapsed to 50 commits every 30 seconds. `CommitFeed.Refresh` now walks
  the same single page 0 and RECONCILES it into what is already loaded: it
  anchors on the first commit both walks share, prepends the new commits above
  it, trims a tip that vanished (amend/reset), and keeps every page below. If
  the fresh page can't be aligned — a rewrite, or more new commits than one page
  holds — it falls back to the old hard reset, so the list is never wrong.
  Manual `r`, a commit-sort/page-size change and the shell escape (`ctrl+o`)
  return still start clean; `LoadInitial` keeps its exact previous semantics.

- **Web: conflict picker parity with the TUI.** The browser conflict picker
  now has per-line checkboxes and tri-state side toggles (left, right, or
  both — pick order = result order), decided-empty regions, and a live
  assembled-output pane; `all ours`/`all theirs` are tri-state document
  toggles. The server regenerates the conflict text from index stages
  (`ConflictPickerFile`), so files whose content contains literal conflict
  markers now load in the web picker too, and picks ride a new tagged wire
  format (`ours`/`theirs`/ordered `lines`).

- **Web: picker layout + navigation polish.** While the picker is open the
  diff pane is a fixed split — the pick area scrolls in the top half and the
  live output pane is pinned to the bottom half, always visible — and the
  `‹ change`/`change ›` buttons step between conflict regions with the
  output pane following to each region's contribution (both flash).

- **TUI: the repo switcher (`R`) is fullscreen and table-aligned.** The
  picker now always opens at the maximized width/row budget (ctrl+t is gone
  from this popup) and lays its rows out as a table: repo name, the slow-fs
  marker, path, and age each start at one shared column, computed over all
  entries so the layout holds still while filtering and when the async
  slow-fs probe lands. In cutoff mode an over-long path is middle-elided so
  the age column survives; wrap/scroll modes keep the full path.

- **TUI: smarter path elision everywhere.** Wherever a path is shortened to
  fit (repo switcher paths, the header repo path, Files/Staged panel rows,
  commit-files directory headings), segments now survive by priority: the
  file/repo name first, then the directory just before it, then the path's
  first segment, then alternating right/left working inward — the dropped
  middle collapses into one `…` (`/mnt/…/deep/path/name`). If not even the
  name fits, the name itself is cut in the middle so its beginning and
  extension survive.

- **TUI: `H` on the Staged panel opens the unstage picker.** The same
  region/line picker surface now runs staged ↔ HEAD: taking the HEAD side of
  a region reverts that part of the index (`git reset -p` analog) while the
  working tree stays untouched; apply goes through the existing StageHunks
  op. A newly added file is refused with a hint (`space` unstages it whole).
  Also: the picker's touched-empty suffix now reads "empty" (own i18n key),
  and an output pane that cannot get its 3-line minimum hides instead of
  degrading.

- **TUI: `ctrl+t` zooms the focused hunk-picker half.** In the picker
  (conflict resolve / stage), `ctrl+t` gives the tab-focused half — the
  selection grid or the output pane — the whole body; `tab` swaps which half
  is zoomed (zoom follows focus), and `ctrl+t`/`esc` restores the split.
  `esc` restores before it cancels, including in the conflict process's
  picker; `o` drops the zoom and collapses the pane as usual.

- **TUI: wrap mode (`z`) in lists got a readable layout.** Wrapped
  continuation lines now hang-indent to the column where each row's own
  text starts — past the cursor, markers, and graph glyphs leading that
  row (computed per row, since a branch's `* ` or a commit's graph lanes
  shift the text start) — instead of restarting at column 0, so it is
  obvious where each entry starts. Applies to every list surface: the main panels
  (Branches/Commits/Files/Staged/Tags/Reflog/Remotes/Worktrees), the repo
  switcher, bookmarks/shelf switcher, action menu, fuzzy file finder,
  git-config explorer, conflict file list, notifications, and the commit
  files view. Popup height budgets count display lines, so short wrapped
  lists stay fully visible. Content viewers (file preview, commit message,
  blame) keep their dense prose wrap.

- **TUI: cherry-pick applies every ◉ marked commit.** The Commits-panel
  context menu's cherry-pick row now targets the space-marked (◉) selection
  whenever any mark exists — the label says so ("Cherry-pick N marked commits
  here" / "Cherry-pick the marked commit here") — and falls back to the
  highlighted commit with no marks. Marked commits replay oldest→newest as a
  single `git cherry-pick` sequencer run: aborting a mid-sequence conflict
  rewinds the whole batch (all-or-nothing), keep-conflicts leaves the paused
  sequence for the resume lane to finish, and a commit already on the branch
  is skipped (`--skip`) with the summary reporting the skip count. WIP rows
  and merge commits in the selection are refused with a clean message naming
  the offending commit. The engine op is now `CherryPick{Commits: []string}`;
  single-commit callers (CLI, MCP, shelf/bookmark lanes) behave exactly as
  before.

- **TUI: the repo switcher's slow-filesystem warning is centered on the popup.**
  The strip above the box was left-anchored at the box's content edge, which
  read as lopsided (user report). It is now horizontally centered on the box,
  still shifting on-screen when the sentence would run past a terminal edge.

- **TUI: the picker's output pane is now focusable and scrollable.** With
  a long assembled result only the window around the focused region was
  visible — nothing scrolled the output. `tab` now toggles focus between
  the selection grid and the output pane (a collapsed pane expands and
  takes focus in one press; the pane's rule shows `▶` while focused):
  under output focus `↑`/`↓` scroll the result end to end, the selection
  keys wait until `tab` returns to the grid, and `esc`/`enter`/`z`/
  `shift+←/→`/`alt+↑/↓` keep their meanings. Leaving the pane discards
  the manual scroll and resumes following the cursor. The hint row adapts
  to the focus so only live keys are advertised.

- **TUI: the repo switcher's slow-filesystem warning moved above the popup.**
  The tooltip strip used to be drawn one line beneath the selected row, where
  it covered the next entry in the list (user report: "having it under the
  line is very annoying"). It now sits one line above the popup box, over the
  backdrop, so no picker row is ever obscured — and it shows in wrap display
  mode too, which the under-row anchoring couldn't support.

- **TUI: switching branch now clears the commit-view solo/scope too.**
  The worktree/repo-switch fix below covered only `reRoot`; a plain
  same-worktree branch switch (`s`, SmartSwitch/SmartCheckout/Checkout)
  kept the ◉ solo marker and "solo:" title pointing at the old branch. A
  checkout-family op now arms a pending scope-clear in `startOp`; on a
  Changed success `opFinishedMsg` drops the scope + filter and re-points
  the feed before the post-op source reload, so the feed re-walks all
  branches. A failed or "already on branch" switch keeps the scope.

- **TUI: switching worktree/repo now clears the commit-view solo/scope.**
  A repo re-root builds a fresh, unscoped commit feed, but the old solo/multi
  branch scope (and any commit filter) stayed in the model — so the Branches
  panel kept the ◉ solo marker (and the Commits title its "solo:" label) on the
  previously soloed branch while the Commits panel actually showed all
  branches. `reRoot` now drops the scope, the filter, and the applied-scope
  signature alongside the other repo-scoped view state.

- **TUI: the hunk picker no longer corrupts the screen on CRLF files.**
  `ParseConflict` keeps each line's `\r` so the resolution round-trips the
  file's line endings — but the picker printed those lines raw, and a
  carriage return inside a padded cell makes the terminal jump to column 0
  and overwrite the line start, shredding the whole frame (stale panels
  bleeding through, fragments at odd offsets). Tabs likewise desynced cell
  widths. The picker's grid cells, literal rows, and output pane now route
  through the diff view's display sanitizer (strip trailing `\r`, expand
  tabs, dot control chars) — display only, the resolved content keeps its
  CRLF endings.
- **TUI: the conflict picker now opens on files whose content looks like
  conflict markers.** A conflict once committed with its markers unresolved
  (or any `=======` underline in the content) made the worktree marker text
  ambiguous, and the picker refused with `nested <<<<<<< marker` — parsing
  it anyway could silently split the sides at the wrong `=======` and
  mangle the resolution. The picker text is now REGENERATED from the index
  stages with `git merge-file --marker-size=N`, N sized past the longest
  marker-like run in the content, so the real markers are unambiguous by
  construction and old marker lines appear as what they are: content.
  Stages are materialized via `checkout-index` (checkout conversion
  applies, so CRLF files keep their endings), `merge.conflictStyle` is
  pinned to classic merge, and unreadable stages fall back to the previous
  worktree-text behavior. The web conflict lane still parses the worktree
  text; it adopts the same query in a `web-dev` pass.
- **TUI: hunk-picker sides are now toggles — keep left, right, or BOTH.**
  In the conflict resolver and the `H` staging picker, `c`/`i` no longer
  exclusively take one side: they toggle that side's lines on/off per
  region (tri-state — complete, else clear), `C`/`I` do the same across
  all regions, and `space` still toggles single lines. Everything is one
  ordered pick model, so toggle order = result order within a region, and
  a GitKraken-style checkbox hierarchy (`[x]`/`[~]`/`[ ]` at the
  side/region/line levels) shows the selection state at a glance. A region
  deliberately emptied resolves to nothing (drop both sides); untouched
  regions still gate enter. The inline `result:` preview is replaced by a
  bottom **output** pane with the live assembled result following the
  cursor (`o` collapses it). A side with no lines (e.g. a pure-insertion
  region's current side) is a toggle no-op and is skipped by `C`/`I` —
  decide such regions from the other side (toggle it on, or on-and-off to
  drop the region).

- **TUI: free view-scroll in the hunk picker.** In the conflict resolver
  (`x` → enter) and the hunk-staging picker (`H`), the viewport followed
  the line cursor and nothing else — with many differences on screen there
  was no way to look at the line-by-line `result:` preview without moving
  the selection. `alt+↑/↓` now scrolls the view freely without touching
  the cursor or the picks; the first plain `↑/↓` afterwards snaps the view
  back to the selected line (that keypress is consumed), and any pick/nav
  key re-anchors and acts as usual. The scroll is a clamped delta from the
  cursor-anchored window, so it survives wrap-mode toggles and never
  drifts past the content.
- **TUI: renaming a branch no longer drops its worktree marker.** Renaming
  a branch that a worktree has checked out left the Branches panel without
  the worktree annotation (and the Worktrees panel showing the old name)
  until a manual refresh: `git branch -m` follows the branch into the
  worktree, but the rename op only refreshed the branch list and feed, so
  the new name matched nothing in the stale cached worktree list. The op
  now also refreshes worktrees — and status, since renaming the current
  branch changes the header's "branch <name>" segment the same way.
- **Web: prefix use moves into the create-branch prompt** (TUI parity).
  ☰ → **branch prefixes…** now only DEFINES the templated skeletons
  (add/delete); creating from one lives where creating happens — the
  create-branch prompt (☰/palette **create branch…** and a branch's
  **create branch from here…**) gains a **use prefix…** button (the
  TUI popup's ctrl+p): pick a saved prefix in a select-only picker,
  fill any `<user:…>` labels, and the resolved name seeds the input,
  still editable; plain typing needs no prefix at all. The picked
  prefix's identity rides the submit so `<seq>` counters advance only
  when the create succeeds; canceling the picker restores the prompt
  with whatever was typed, and the from-here start point survives the
  whole lane. Underneath: the prompt layer gained an optional
  caller-owned `extra` action button.
- **Web: prompt cancel styling + conflict-bar hiding fix** (testing
  feedback + a Playwright sweep). The prompt's cancel button now
  shares ok's dark styling and sits grouped with it at the right edge
  (it floated unstyled mid-popup: `space-between` with three children
  plus no shared recipe). And the standalone conflict bar's
  continue/abort/AI buttons now actually disappear — the `hidden`
  class had no matching CSS rule for buttons inside the bar, a false
  pass in the class-asserting CDP check that a Playwright
  visibility-based sweep caught.
- **Web: conflicted stash apply has a way out** (testing feedback: no
  abort/discard options after `stash → apply → conflict`). Unmerged
  paths with NO paused sequencer op — a conflicted stash apply — now
  raise the conflict bar in a standalone mode: per-file resolution
  works as always (click the file), and a confirmed **discard
  conflicted changes** runs the new decision-free `AbortApply` engine
  op (`git reset --merge HEAD`): conflict markers are removed and
  conflicted files return to HEAD while unrelated local changes and
  the stash entry are kept, so the apply can be retried. The paused-op
  bar (continue · abort · AI resolve) is unchanged; continue/abort/AI
  hide in standalone mode (nothing is paused, and conflict_complete
  tools finish a paused op). The op refuses on a clean tree and when a
  paused op owns the conflicts.
- **Web: cross-environment worktree switch** (testing feedback: the raw
  `chdir … cannot find the path` crash). Switching to a worktree
  recorded under the other environment's path notation on a shared
  WSL/Windows disk now answers a structured refusal, and the client
  shows the TUI's repair/cancel modal ("linked for another environment —
  it will stop working there until repaired back"); confirming runs
  `git worktree repair` server-side and switches to the translated
  path. Underneath: the cross-env path logic moved from the TUI to
  `internal/worktree` (shared, still pure), and `engine.RepairWorktree`
  now normalizes the worktree's `.git` pointer first — a worktree
  CREATED by the other environment has both link records foreign, a
  state `git worktree repair` alone cannot heal (this also fixes the
  TUI's repair offer for that state). A foreign backslash record's
  reported path keeps a trailing `\.git` git cannot strip; the switch
  lane trims it.
- **Web: mouse-first polish + reflog restyle** (testing feedback). The
  text prompt (rename branch, create branch/worktree from here, goto
  commit, …) gains a **cancel** button and the versions / branch-
  versions overlays gain **close** buttons — a pointer-only user never
  needs a key to leave a dialog. The sidebar reflog is restyled into
  columns: `@{N}` selector (full `HEAD@{N}` kept for the menus), short
  sha, the action/subject (ellipsized), and a compact age (`13h`,
  hover for the full phrase).
- **Web: session errors viewer.** ☰ → **session errors…** (ui group;
  also in the palette): this server session's genuine failures, newest
  first — time, source, and the one-line detail — from the same observ
  failure ring the TUI's settings errors view reads (captured at the
  domain boundary; user aborts excluded). The panel names the durable
  `errors.log` path for history older than the session. Riding along:
  `gg web` now wires the always-on `errors.log` sink at startup, the
  same way the TUI does — previously a web session's failures were
  ring-only and the durable file depended on which frontend ran.
  Server: capped `GET /api/session-errors`.
- **Web: external tools view.** ☰ → **external tools…** (git group;
  also in the palette) is a read-only inventory of the configured
  `[[tools.command]]` blocks — every category and frontend, each row
  with category/mode/per-file/when-op/frontend badges, its full
  command text, this repo's approval state (the promptstate store the
  TUI and the web lanes share), and a problem line when a block fails
  the structural checks the run-time lanes apply — plus which catalog
  tools are detected on this machine and which of their templates are
  already configured (opt-in variants marked). Adding/editing stays in
  the TUI Settings wizard. Server: `GET /api/exttools`, with the
  detection probe behind a test seam so wire tests never touch the
  developer's machine.
- **Web: branch prefixes.** ☰ → **branch prefixes…** (git group; also
  in the palette) manages the templated branch-name skeletons — list
  with scope tags, add (validated: empty values, `<branch>`, and
  malformed tokens refuse), delete — and starts a branch from one:
  **new branch…** fills any `<user:…>` labels in a small form, resolves
  the value server-side against the live repo (`<parent-branch>`,
  `<repo>`, `<date>`, peeked `<seq:…>` counters) and opens the
  create-branch prompt prefilled with the result, still editable. The
  submit carries the picked prefix's identity, and its `<seq>` counters
  are consumed only when the create succeeds — a canceled prompt or
  failed create never burns a number (the TUI's pendingSeqBump
  contract, now enforced server-side). Server: `GET/POST
  /api/prefixes`, `POST /api/prefixes/remove`, `POST
  /api/prefixes/resolve`; new domain wrappers `ResolvePrefixValue` /
  `BumpPrefixSeqs` / `PrefixSeqNames` keep `internal/template` a
  layering detail.
- **Web: identity & profiles.** The TUI's identity view comes to the
  browser: ☰ → **identity & profiles…** (git group; also in the
  palette) opens an overlay showing the current git `user.name`/
  `user.email` per scope (global · repo · effective, with an
  inherits-global note), an edit-identity form, and the named identity
  presets — create, edit/rename, delete, and apply. Applying (a preset
  or an edited identity) picks the scope explicitly — **to this repo**
  or **globally** — and runs the engine's decision-free `SetIdentity`
  op through the normal op transport. Server side: `GET /api/identity`
  (identity + profiles in one payload), `POST /api/profiles` (create/
  rename with add-first semantics), `POST /api/profiles/remove`
  (fresh-read 404 on an unknown id), and a `set-identity` op case; all
  forms are explicit-save, and profile presets stay gg-local — only an
  apply touches git config.
- **Web: settings panel + grouped ☰ menu.** The ☰ menu is now two
  labelled groups — **git** (pull, push, fetch, prune, create branch,
  versions, review) and **ui** (refresh, switch repo, palette, sidebar,
  graph, **settings…**) — with help anchored last. The new settings
  panel (☰ or palette) carries the TUI Settings popup's config-value
  rows, grouped: **commits** (show graph, commit sort, commit-graph
  file write+keep-fresh), **refresh (TUI)** (auto-refresh master
  switch, auto remote-tag refresh, per-source intervals), **history &
  logs** (operations-history snapshots on/off + retention days,
  operation log), **repo** (active settings file display, worktree
  post-create hook editor). Every change saves immediately through
  `GET/POST /api/settings` with per-key file routing — per-repo keys to
  the repo's active settings file, machine keys to the global config —
  and `[versions]` writes now re-apply to the running server (which
  also honors the configured policy at startup and after a repo
  switch, previously a long-lived-server gap). The external-tools
  wizard, identity & profiles, branch prefixes and the display-language
  picker remain TUI-only for now.

- **Rename and move worktree directories.** The Worktrees panel's `e` key
  renames the selected worktree's directory (a popup prefilled with just the
  basename — the current worktree follows the rename), and the `.` menu adds
  **Move worktree…** for relocating it to any path (full path in the popup).
  Both wrap `git worktree move`; the main worktree is refused. If you rename
  or move the worktree gg's own process is standing in, gg leaves the tree
  first (required on Windows, which cannot rename a directory a process holds
  as cwd) and re-roots into the new location once the op finishes. A locked
  worktree (an interrupted `add` can leave one locked) forks a
  `move-worktree-locked` decision — *unlock and move* or *abort*. CLI:
  `gg worktree rename [--force] <worktree> <new-name>` / `gg worktree move
  [--force] <worktree> <new-path>` — `<worktree>` resolves by path or branch
  name like `worktree remove`, a relative `<new-path>` resolves against the
  invocation directory, `--force` pre-answers unlock-and-move, and moving the
  worktree your shell sits in updates the shell-init cwd handoff so `cd`
  follows.

- **Worktree popup (w/W): `E` edits the worktree path.** A confirmed edit is used
  verbatim (relative paths anchor at the main worktree root, absolute paths
  as-is) and sticks across later branch-name changes; confirming an empty
  field reverts to the template-derived path. Hand-edited paths do not bump
  the path template's `<seq>` counters.

- **TUI mouse: right-click opens the action menu, double-click acts as enter,
  middle-click acts as esc.**
  A right-click on a panel row (or a files-view row, or on the diff/history/
  blame views) selects the row under the cursor and opens its `.` action menu —
  a shortcut for `.`, never the only path. Two quick left-clicks on the same
  row act as enter on it: double-click a commit to drill into its files,
  double-click a branch to jump to its tip, double-click to run the selected
  action-menu row or a list popup's selected row (repo/bookmark/shelf
  switchers, command palette, pair-op picker; the help viewer closes). Both
  are synthesized key events, so they can never drift from what the keys do.
  A middle-click acts as esc where closing loses nothing: the diff/history/
  blame readers, list popups, the action menu, the files view, and the base
  layout. Text-entry popups, the rebase/conflict editors, and the decision
  modal stay mouse-inert — a stray double-click or wheel-press must never
  submit a form, discard typed input, or commit/abort a decision.

- **Web: solo a tag + check out a tag.** The tag menu gains **solo this
  tag** (narrows the commit list to the tag's history — `/api/solo` now
  accepts tag names alongside branches, resolved against a fresh read so
  the scope can always render; the top-bar chip exits as usual) and
  **check out** lanes: detached, or as a new branch created at the tag
  (prompt prefilled with the tag name), via a new `checkout-tag` op case
  addressed by server-resolved tag name.

- **Web: remotes sidebar section.** `GET /api/remotes` lists
  remote-tracking branches (capped at 100 like tags) in a new section
  under branches. Click shows the tip commit; right-click offers **check
  out as… / switch to as…** (materialize under a local name,
  fast-forward-safe), **merge into the current branch**, **rebase the
  current branch onto it**, **reset current to its tip** (offered and
  server-enforced only on the checked-out branch's own counterpart;
  explicitly confirmed — it discards local commits and uncommitted
  changes), copy name / commit id, and **delete from remote** (the
  engine's confirm parks in the modal). **prune remotes** joins fetch in
  the ☰ menu and palette.

- **Web: reflog sidebar section.** `GET /api/reflog` serves the HEAD
  reflog (capped at 100 rows); a new last sidebar section lists where
  HEAD has been — dangling commits included, since rows open by full
  sha. Right-click: show, copy sha, **check out here** (detached or as a
  new branch via prompt), **reset the current branch to the entry** —
  the engine's soft/mixed/hard picker (with cancel, plus the
  non-ancestor confirm) parks in the browser modal.

- **Web: tag operations.** Right-clicking a commit offers **create tag
  here…**; the tag menu gains **annotate…** (force-recreates as
  annotated at the tag's current target, which the server re-reads —
  a wire-supplied target is ignored), **push tag** and **delete from
  remote** (remote auto-picked when there is one, else the pick parks;
  deleting confirms via the parked modal), and **copy commit id**.

- **Web: branch pair-ops as plain menu rows.** A non-head branch row's
  menu now carries **merge it into the current branch**, **rebase the
  current branch onto it** (the drag-and-drop pair ops, now reachable
  without a drag) and **fast-forward the current branch to it** (ff-only
  advance; refused unless strictly ahead). The worktree menu gains
  **copy branch name**.

- **Web: history/blame rows only where git has history.** The status-file
  context menu no longer offers **file history** / **blame** on untracked
  files (never committed: empty history, blame errors) or staged NEW
  files (same file one step later); conflicted files keep both (blame
  works on unmerged paths). A staged rename's history row now queries the
  OLD path (`--follow` can only follow from a committed path).

- **Web status files: multi-select marks + batch actions.** `ctrl+click`
  (or `m` on the focused row, which advances like the TUI's mark) marks
  working-tree status files — accent-highlighted rows; conflict rows are
  not markable. Right-click then offers **stage / unstage / discard N
  marked** per the marked set's sections (marks survive a stage and flip
  to the unstage row; discard is confirmed and all-or-nothing — the
  `discard` op's new `paths` batch form resolves every member against a
  fresh status read and refuses the whole batch on any unknown (404) or
  conflicted (422) member, so a stale mark can never half-discard), plus
  **clear marks**. Marks prune themselves when files leave the status and
  clear when the tree goes clean.

- **Web file context menu: TUI-parity batch.** Right-clicking a
  working-tree status file now offers **copy absolute path** (anchored on
  the served worktree) and **copy file name** beside copy path (the
  commit/compare file menus get all three too); an untracked file gains
  **add to .gitignore** and **add *<ext> to .gitignore** (a new `ignore`
  op over `engine.Ignore` — the path must resolve to an untracked entry in
  a fresh status read: tracked 422, unknown 404); and a **discard all
  changes** danger row runs `engine.Discard{All}` via `discard` +
  `all:true` (refused with 422 while conflicts exist — the TUI's
  canDiscardAll rule — or when nothing is unstaged; the confirm names both
  halves: tracked edits reverted AND untracked files deleted).

- **Web client split into ES modules.** The web frontend's `app.js` (a
  ~3.9k-line monolith) is now 16 ES modules split along its own section
  comments — `core` (state + fetch/esc helpers), `layers` (layer stack,
  ctx menu, prompt), `status`, `ops` (op transport + modal), `sidebar`,
  `versions`, `rebase`, `filehist`, `review`, `resize`, `commits`, `files`
  (files/diff/hunks/conflict picker), `keys`, `bigrepo`, `palette`, with
  `app.js` reduced to the entry module that imports them in the original
  order and boots. The split is mechanical — every code line is unchanged
  and none were added or dropped (verified by line-multiset comparison);
  `index.html` still loads `/static/app.js`. Three functions moved to the
  module owning the state they touch (`reconcileStatusView`,
  `openStatusDiff` → files; `loadRepo` → ops) so every module-level `let`
  is written only by its own module — cross-module writes would break ES
  import bindings.
- **Repo switcher warns about slow filesystem mounts.** Rows whose repository
  sits on a foreign mount (WSL's `/mnt/<drive>` drvfs, network filesystems —
  cifs/smb, nfs, sshfs/fuse; UNC paths on Windows) are marked `(slow fs)`;
  selecting one shows "⚠ this repository is mounted on a foreign filesystem —
  switching may be very slow" as a tooltip strip beneath the row (an overlay,
  so the popup's height never changes as the cursor moves), and enter asks a
  Yes/No confirmation (default No; honors `[ui] disable_slow_op_confirm`)
  before committing to the switch — a whole-tree `git status` on such a mount
  can take a minute. Probes run async off-thread with a deadline, so a dead
  network mount can cost a row its marker but never freeze the picker.

- **Tags reads are served from a fingerprint-validated cache.** Listing tags
  newest-first forces git to read every tag object for the date sort (seconds
  per read on a huge pack — `--count` cannot help, the sort runs first). The
  domain layer now revalidates with a cheap `refname+objectname` probe (no
  object access, ~40ms on the linux repo) and re-runs the full read only when
  the tag set actually changed: tag objects are immutable, so an unchanged
  probe proves the cached rows and their order are still exact. First read per
  session still pays the full cost; every later web-sidebar refetch, TUI
  Tags-tab refresh, and startup-snapshot reuse is ~instant (measured 2.3s →
  0.04s on a 937-tag repo).

- **Palette file history/blame: fuzzy path suggestions.** A path that isn't
  an exact tracked file now opens an inline suggestion list (with an "open
  as typed" escape row) instead of dead-ending; typing refines the list live.

- **File-history list: two-line entries, capped at 60 columns.** Each commit
  in the file-history window (`h`) now renders as a meta line (date, author,
  short hash, status letter) with the commit subject on the line below,
  wrapped onto indented continuation lines when it exceeds the list width —
  long titles stay fully readable instead of being cut off. On wide
  terminals the list column is capped at 60 columns and the reclaimed width
  goes to the diff pane; a long author name is truncated in place so the
  hash never falls off the line.

- **Compare two commit entries (bookmarks / shelved commits).** The `g`/`G`
  switchers compare two commit entries as a whole-tree compare: `m`
  mark-two within a picker, `c` across pickers (commit bookmark ↔ shelved
  commit). Live sha-vs-sha while both commits exist; a gc'd shelved commit
  falls back to its frozen tar (labelled "frozen" in the compare title; the
  cross fallback scopes to the frozen side's members). `gg compare` gains
  `bookmark:<id>` / `shelf:<id>` specs and `--patch`; a frozen fallback is
  noted on stderr.

- **Dirty-tree branch switch asks before carrying changes.** The Branches
  panel's `s` on a branch with staged/unstaged/conflicted changes now forks
  a modal — *worktree* (opens the create-worktree popup for the branch, the
  dirty tree left untouched), *carry changes* (today's autostash switch), or
  *cancel* — instead of silently stashing. A clean tree keeps the existing
  confirm flow, and a branch already checked out in another worktree still
  gets the go-to-worktree jump prompt.

- **Popups fit the viewport: commit-message internal scroll + fixed-height
  External-tools wizard.** Two live-report fixes. (1) The commit popup (and
  the reword popup / interactive-rebase reword sub-mode, which share its
  field renderer) no longer grows past the terminal when the description is
  long (an AI-generated or squash-composed body): the description field now
  scrolls internally — the window follows the cursor and a dim
  `(from-to/total)` marker shows the position — so the fields and footer
  hints always stay on screen (`overlayCenter` silently drops rows past the
  terminal height, which used to cut them off with no way to see them).
  (2) The Settings → External tools wizard's detail block (destination line +
  command preview) now has a FIXED height computed from the tallest command
  across all rows, so moving the selection no longer makes the popup
  grow/shrink per tool; and the detail block is reserved *before* the tool
  list, so on a small terminal the list is what shrinks and scrolls — the
  command preview and footer stay visible instead of falling below the
  viewport. Follow-up from live testing: a commit message pasted from a web
  page can carry bare `\r` characters, which make the terminal jump to
  column 0 mid-line and overwrite the popup frame (invisible to width math —
  the `[E]` viewer's `sanitizeForDisplay` story). Line breaks are now
  normalized (CRLF / bare `\r` → newline) at the read-only content path
  (commit message view, file previews) and at the textfield boundary
  (prefill + paste), and the commit message view opens in wrap mode — a
  generated/pasted body is prose, unreadable as one truncated line.

- **Create a worktree from a commit — with its changes optionally kept
  staged/unstaged.** The Commits panel's `.` menu row (renamed **Create
  worktree from this commit**) prefills the branch name as
  `<current-branch>_<short-sha>` (`wt_<short-sha>` when detached) and gains
  an `[m]`-cycled start mode: *at this commit* (default) / *at parent,
  changes staged* / *at parent, changes unstaged* — locked to "at this
  commit" for a root or merge commit (the parent count comes from the
  already-loaded feed, no extra git call). The CLI gets the matching
  surface: `gg worktree add --from <commit> [--keep staged|unstaged]
  [<branch-name>]` creates a new branch at `<commit>` (default name
  `<current-branch>_<short-sha>`; a trailing positional overrides it, and
  `--from`/`--branch` are mutually exclusive since `--from` always makes a
  new branch). `--keep staged`/`--keep unstaged` instead land the new
  branch on the commit's **parent**, with the commit's own diff left
  staged (`git reset --soft`) or unstaged (`git reset --mixed`) in the
  freshly created worktree — handy for redoing a commit differently
  without touching the branch it came from. `--keep` requires `--from`
  (usage error otherwise) and refuses a root or merge commit **before**
  creating anything — `WorktreeKeepParentError`, since there is no single
  parent to keep the diff against.

## 2026-08-02 — web: open repo by path + repo-picker placeholder

- The command palette gains **open repo (path)…** — type any filesystem
  path (`~` expands server-side), like the TUI's Open repo entry.
  `/api/reroot` falls back to treating a non-allowlisted value as a path;
  the existing preflight still runs before the swap, so a bad path is an
  error line and the current repo keeps serving.
- The switch-repo picker's input placeholder now reads "type a repo name…"
  instead of the command-mode text.

## 2026-08-02 — web: big-repo boot no longer starves behind slow reads

- On a huge repository the web UI's first render waited for EVERY boot read
  in sequence — `git status` alone takes a minute on a 90k-file working
  tree, and listing hundreds of tags costs seconds — so the page sat as an
  empty wireframe, and refreshing alternated between stuck and loaded
  (an aborted load's read poisoned the next load's identical, coalesced
  request with its cancellation). Two fixes:
  - the client boots in parallel: commits render as soon as they load;
    status and the sidebar fill their own panels in whenever they land;
  - boot-critical read endpoints detach from the request's lifetime
    (`readCtx`), so an abandoned page load's read runs to completion and
    the reload joins it instead of inheriting `context canceled`.
  User-driven detail reads (a commit's files, diffs) keep request
  cancellation so abandoned views still free their git reads.

## 2026-08-02 — web: big-repo optimization suggestion

- `gg web` now detects a big repository (pack bytes ≥ 100 MB, the TUI's
  floor) and shows a dismissible banner after load suggesting the settings
  that make commit browsing fast: **turn graph off + plain sort** (writes
  `[ui] show_graph = "off"` + `commit_sort = "plain"` to the repo
  `.gg.toml` — shared with the TUI) and **write commit-graph + keep it
  fresh** (a new `op:"commit-graph"` chaining `git commit-graph write
  --reachable` with `fetch.writeCommitGraph=true`, the TUI notice's
  write+enable pair, run server-side).
- "Never for this repo" persists via the TUI-shared promptstate store; the
  commit-graph recommendation reuses the TUI's dismissal id, so dismissing
  it in either frontend silences both. "Not now" is session-only.
- The web now honors `[ui] show_graph` as its default graph mode when the
  browser has no local `g`-toggle override — a config-off repo renders the
  flat list on first load.
- New endpoints: `GET /api/health`, `POST /api/ui-config` (enum-allowlisted
  values only), `POST /api/notice-dismiss` (allowlisted ids only).

## 2026-08-01 — web: commits-panel parity (/ filter, goto-sha, file history/blame)

- `/` quick filter narrows the LOADED commit rows (subject/author substring,
  sha prefix); filtered rows render flat; a hint row states coverage and
  offers explicit deeper paging — never an automatic git walk.
- `#` / palette "goto commit…": `GET /api/resolve` (new, full-sha via the new
  `domain.ResolveRev`) then reveal-in-list with flash highlight, paging until
  the feed stops growing; a commit outside the current scope falls back to
  opening its detail.
- File history (`GET /api/filelog` over `domain.FileLog`) and blame
  (`GET /api/blame` over `domain.Blame`) as full-screen overlays; entry
  points: file-row right-click (commit/compare/status modes), palette path
  prompts, and history/blame buttons in the diff toolbar. The history diff
  reuses the /api/diff commit form; `diffHTML` extracted from `renderDiff`
  so both panes share one renderer.
- Filter follow-ups from live use: the commits pane is a flex column so the
  filter bar shrinks the scroll area instead of clipping its last row (the
  load-more hint sat hidden under the pane edge when matches filled the
  window), and ctrl+enter in the filter input pages deeper — the TUI's
  ctrl+f search-deeper analog (advertised in the hint row and help).

- Web: the global ☰ menu lists its entries alphabetically (sorted at render,
  so a future entry cannot land unsorted), with help pinned last below a
  separator.
- **Web: AI conflict resolution.** An "AI resolve…" button on the
  paused-operation banner runs a headless `conflict_complete` agent (chooser
  → one-time command approval shared with the TUI → background run with
  park/cancel); the agent resolves, stages, runs the matching `--continue`,
  and its overview opens in the report viewer. New `frontends` tag on
  `[[tools.command]]` blocks (`"tui"`/`"web"`/`"cli"`, empty = everywhere)
  keeps the TUI picker unchanged while new web-only headless catalog rows
  (Claude/Codex/Antigravity; Kimi's existing capture row is shared) power the
  web lane. Engine: new `CompleteConflict` capture op (LockMode Read — the
  agent mutates, gg only reads). The agent chooser always opens first — even
  with a single configured agent — so opening the dialog never starts a run;
  clicking an agent row is the confirmation.

- **Web: conflict resolution.** A paused merge/rebase/cherry-pick/revert now
  shows a banner in the browser — the op, what it's doing, and the
  conflicted-file count — with Continue (disabled until every file is
  resolved) and a red, confirm-gated Abort. The old dead-end "conflicted —
  resolve in the TUI" row is gone: a conflicted file now opens an in-diff-pane
  block picker showing each region side by side — ours left, theirs right —
  taking either per region (or all at once) with a full-coverage gate before
  resolving, plus a "mark resolved (stage as-is)" option for a file you've
  already fixed by hand. While an op is paused the commit box steps aside
  for a one-line pointer at Continue — finishing the op is Continue's job
  (git supplies the merge message), so no message needs typing; and an
  empty-message commit click now says "write a commit message first" on
  the status line instead of doing nothing. Emptiness is rendered visibly in
  the picker — side tags carry line counts, empty lines show as ¶, space/tab
  runs as ·/→, and a side that deletes the region says "(empty)" — so a
  conflict between blank-line runs no longer reads as nothing vs nothing.

- **Web: staged detail layout (the GitKraken flow).** Clicking a commit no
  longer jumps straight to a diff: the sidebar stays put, the commits pane
  shrinks beside it, and the changed-file list appears as a fixed column
  on the RIGHT, with
  nothing auto-opened — click other commits to browse their files in
  place. Clicking a file then opens its diff in the space the commits
  occupied, file list staying right; esc steps one stage back (diff →
  file list → full-width commit list). The same staged flow applies to
  the working-tree row, stash drill-ins, sidebar tags, and branch
  compare. The files/diff drag handle now resizes the right-hand file
  list column (width persisted as before).

- **Web: version ↔ tip compare and the all-branches versions picker.** The
  two pieces deliberately left out of the web's "previous versions…" popup.
  A version row's menu gains *compare against current tip* — the whole-tree
  compare of a recorded snapshot against the branch's live tip, in the
  existing compare view with readable labels (`<branch>@<short> ↔ <branch>
  (tip)`); absent for a deleted branch (restore it to compare, the TUI's
  rule). A new *branch versions…* entry (palette + ☰ menu) opens a picker
  over every branch with recorded snapshots — deleted branches tagged red —
  and drills into the versions popup, which is the deleted-branch recovery
  path: restore there recreates the ref. Transport: `/api/compare` gains an
  explicit rev form (`revs=1`, both sides plain hex ids, no branch-list
  resolution — the name allowlist's empty-vs-unknown ambiguity doesn't
  exist for hashes, which fail loudly), `/api/diff`'s `left`/`right` now
  enforce the hex-only contract their doc always promised, and
  `GET /api/version-branches` lists every branch with snapshots.

- **`ctrl+g` in the Commits panel solos from the selected commit.** The
  commit-window twin of the Branches panel's `ctrl+g` solo+tip: the Commits
  feed scopes to the history reachable from the commit under the cursor —
  the commit tree that starts there — and the cursor lands back on that
  commit once the reload finishes. Press `ctrl+g` again on the same commit
  to un-solo (back to all branches); the cursor stays on the commit in the
  expanded feed. Also available as a `.`-menu row, "Solo from this commit"
  (skipped on the ◇ Working tree / ◇ Staged pseudo-rows). The panel header
  shows the scope as `Commits (solo: <short-sha>)` — the scope itself stores
  the full sha so the git walk can never hit a short-sha ambiguity.

- **Resolve & complete: an AI agent can finish a paused merge/rebase for
  you.** The conflict window's `t` picker gains a second row group — a new
  `conflict_complete` tool category, alongside the existing `conflict`
  category — for agents that don't just resolve conflicts but also stage
  them and drive the operation to completion: the matching `--continue`
  (`git merge`/`rebase`/`cherry-pick`/`revert --continue`), repeated through
  further rebase rounds, and never `--abort`. On a clean exit the agent's
  overview (which files, how resolved, how many continue rounds, final
  state) — written to `$GG_MESSAGE_FILE` — opens straight in gg's report
  viewer; the conflict process closes first so the viewer isn't fighting it
  for keys. Every row is **yolo-only and unchecked by default** in the
  external-tools wizard (Claude, Junie, Codex, and Antigravity via their
  terminal-handover bypass-flag variant; Kimi via headless capture, since
  its `-p` mode has no bypass flag to opt into).
- **Tags panel: enter now searches history for the tag's commit.** Enter on a
  tag whose target is already in the loaded Commits page still jumps the cursor
  to it; a target that isn't loaded now falls back to the ctrl+f eager
  deep-search on the hash (paging history under the search budget, prompting
  before scanning deeper) — the same "go to" contract as enter on a branch.
  Previously the not-loaded case forked into the commit's changed-files view;
  that view is no longer the default and instead lives on as an opt-in
  "Show changed files" row in the Tags panel's `.` menu (it opens the commit
  by hash directly, no paging — the reflog pattern).

- **Automated releases via GoReleaser.** Pushing a `v*` tag now triggers
  `.github/workflows/release.yml`: tests run, GoReleaser builds `gg` for
  linux/darwin/windows × amd64/arm64 (same `buildinfo` ldflags as
  `build.sh`), publishes the GitHub Release with archives + checksums, and
  pushes an updated binary-install formula to `homeend/homebrew-tap` — so
  `brew install homeend/tap/gg` tracks releases with no manual formula
  bumps. Requires a `HOMEBREW_TAP_TOKEN` repo secret (a PAT with write
  access to the tap). GoReleaser is pinned to `~> v2.17` because the
  `brews` pipe is deprecated upstream in favor of macOS-only casks, and
  the formula must keep serving Linux brew users.

- **fix: dropping the newest commit failed with "interactive rebase … error:
  nothing to do".** "Drop commit" on the branch tip (and "Drop N selected
  commits" when the selection was the N newest) rebases a range that contains
  only dropped commits, and `rebaseplan.RewriteTodo` expressed a drop by
  omitting the todo line — leaving an empty todo, which git treats as abort.
  Drops are now written as explicit `drop <sha>` todo lines (a first-class
  todo command), so dropping the tip works; middle-commit drops are unchanged.

- **fix: gg stranded `.git/index.lock` files, breaking the repo until the user
  deleted them by hand.** Reported as: in a big repo, with a background fetch
  running, pressing keys (space to stage, `c` to commit) produced "another
  operation is already running" and a git lock that never went away. The cause
  was in `internal/gitexec`: every git subprocess is built with
  `exec.CommandContext` and no `cmd.Cancel`, so Go's default cancel action —
  **SIGKILL** — was used. Git releases its lockfiles from a signal handler
  (`sigchain`), which SIGKILL cannot run, so any git cancelled while holding a
  lock stranded it permanently. And gg cancels git constantly: `startOp`
  preempts the in-flight background refresh on *every* user action
  (`tui/op.go`), so a keypress landing inside a slow `git status`'s index
  writeback — likely on a 20 GB head, invisible on a small repo — left the lock
  behind and the *next* operation failed. Two layers now:
  - **Cancellation is graceful.** `ExecRunner.prepare` sets `cmd.Cancel` to send
    SIGTERM (`terminate`, platform-split), letting git remove its own locks;
    `cmd.WaitDelay` still escalates to a hard kill so a wedged git cannot hold
    the repo gate. Verified against a real git: a cancelled `git add` now leaves
    no `index.lock` and the next operation succeeds.
  - **Stale locks are detected and removable in-app.** Windows has no SIGTERM
    (`os.Process.Signal` only supports Kill), so locks can still leak there, and
    nothing helps with a lock left by another tool or a power loss. New:
    `git.LockFiles` (stat-level probe of a fixed candidate list over the
    worktree git dir + common dir), `git.IsLockError`, the
    `engine.RemoveGitLocks` op (exclusive reservation; refuses any path that is
    not a known lockfile name inside the repo's git dirs; validates the whole
    batch before removing anything), a `stale_git_lock` notification-center
    notice — raised on repo load AND reactively when an operation fails with a
    lock error, showing each lock's age — and `gg unlock [--yes]`. gg never
    decides a lock is stale on its own: it cannot see git processes it did not
    start, so it reports what it found and the human chooses.
- **fix: external tools ran with none of their flags on Windows.** Selecting
  *Claude (yolo)* for a conflict launched Claude in normal permission mode —
  `--dangerously-skip-permissions` never reached it. gg writes the configured
  command to a temp `.bat` and runs it through cmd.exe, which cannot express
  two things a POSIX shell accepts and gg's own templates use: a line ending
  in a backslash (POSIX continuation) and a double-quoted string spanning
  lines. cmd.exe ran the tool from the FIRST line — truncated prompt, no flags
  — and treated the rest as separate commands. Both shapes are now joined
  before the script is written; a genuine multi-line batch script (a worktree
  post-create hook) still runs line by line. Affects every Windows lane that
  runs a configured command: the conflict picker, `ctrl+g` commit-message
  generation, AI review (TUI, CLI and web) and the post-create hook. **No
  config change is needed** — existing `[[tools.command]]` blocks are repaired
  as they run. New blocks are also **written** single-line on Windows, so the
  config says what will actually run — it is what the approval popup shows
  before a command's first run, and gg should not execute text you were not
  shown.

- **fix: interactive rebase and reword failed on Windows.** git runs
  `GIT_SEQUENCE_EDITOR` and every rebase `exec` line through its own bundled
  POSIX sh — not cmd.exe — and gg passed the gg binary's path unquoted, so a
  Windows path's backslashes were eaten as escapes: `t:\others\…\gg.exe`
  reached the shell as `t:othersgg.exe` and git reported *"there was a problem
  with the editor"*. Both paths are now converted to forward slashes and
  single-quoted. The same defect broke any path containing a **space** on
  every platform, which is what the new regression test exercises. Affects the
  TUI's interactive rebase, reword and single-commit move/drop as well as the
  web editor.

- web: **an interactive-rebase plan editor.** Drag a branch onto another and
  pick *interactive rebase A onto B…*: every commit A has that B does not is
  listed newest-first, and each row can be **pick**, **reword** (the message
  editor opens straight away, prefilled with the real message, body included),
  **squash** (meld into the commit below it) or **drop**, with ↑/↓ to reorder.
  **Nothing runs until you press start** — cancel, esc and clicking outside all
  leave the branch exactly as it was. The oldest row cannot squash (there is
  nothing older to meld into) and a row moved into that slot stops being one.
  The browser may reorder and annotate the plan but never invent it: the server
  rebuilds it against a freshly read range and refuses (409, nothing run) a
  plan that names a commit outside the range, names one twice, or no longer
  covers the branch — which is also the staleness guard when a commit lands
  while the editor is open. A message likewise only comes off the wire for a
  row you marked as a reword.

- web: **right-clicking a commit now opens gg's own menu** — previously it
  fell through to the browser's. It carries *show this commit*, *copy commit
  id*, *copy subject*, and the single-commit history edits: **move up
  (newer)** / **move down (older)** swap the commit with its neighbour, and
  **drop this commit** removes it (confirmed first, and shown red). All three
  rewrite the checked-out branch from that commit up, through the same
  `engine.InteractiveRebase` the TUI's commit menu uses, so the previous tip
  is recorded and a branch's *previous versions…* can put it back. They are
  offered only on an ordinary commit — a merge and the root show the copy
  rows alone — and the branch is left untouched when the commit is not on it,
  when it has no neighbour in that direction, or when the range spans a
  merge, each refused with a message on the status line. The wire carries a
  commit id and one of three verbs; the rebase plan is built on the server
  from a range it reads itself.
- web: **clicking the "review running in the background" line now reopens the
  review** instead of doing nothing — and double-clicking it no longer makes
  it vanish. That line is the most visible mention of a backgrounded run, so
  it is what you click; the status strip's dismiss-on-double-click is only
  advertised in the header shown for *errors*, which made it invisible here.
  Every other status message keeps its old dismiss behaviour.
- web: the **"review running in the background" line now clears when the run
  ends** instead of being replaced by another line you had to dismiss by
  hand — the chip in the top bar is what announces the result. (A failure
  still says so: an error that vanished silently would be worse.) The line
  also expires normally while the run is going, rather than sitting there for
  the whole run.
- web: fixed **double-clicking the ready chip discarding the report**. The
  first click opened it and the second landed on the report's own backdrop,
  closing it again — with the chip already cleared, so there was nothing left
  to click. The report viewer no longer closes on a backdrop click at all: it
  is a document to read, not a picker, and closing stays the button or esc.
- web: an AI review can now be **put in the background**. *run in background*
  (or esc, or clicking outside the box) hides the waiting dialog and leaves
  the agent running; a chip appears in the top bar, and clicking it brings the
  run back so you can watch or cancel it. When the report is ready the chip
  fills and blinks, and the report **waits there** until you click it —
  finishing a run no longer interrupts what you were doing.

  Backgrounding never cancels: only the labelled *cancel the run* button does.
  While a run is live you can read the repo normally, but a second operation
  still waits for it — and now says so instead of doing nothing, which
  previously only worked because the dialog was on screen to explain itself.
- web: fixed **switch repo** offering the repository already open — picking it
  re-rooted onto the same repo. The list is filtered by the server now,
  because the two sides of "is this the one I'm serving?" were spelled
  differently: git reports a top-level with forward slashes even on Windows,
  while the recent-repos registry stores platform-cleaned paths, so on
  Windows the two never matched. Linux was unaffected, which is why it took a
  report to find.
- web: **review with an AI agent** — right-click a branch for *review … (AI)*,
  or reach *review working changes (AI)* from the ☰ menu and the command
  palette. gg runs a review agent you have configured (a `[[tools.command]]`
  block with `category = "review"`, the same ones `gg review` and the TUI
  use), then shows the report and saves it to a file.

  The browser names a **tool**, never a command: the command text comes from
  your own config, is resolved server-side, and is shown to you in full
  before its first run. Approving it is remembered per repository until you
  edit the command — and the memory is shared with the TUI, so approving in
  either covers both. A run holds the operation lane and can take minutes, so
  it can be **cancelled** at any point, including while it is starting.
- web: fixed the **previous versions** rows being dead to the mouse. A left
  click opened the row menu and the same click immediately closed it again;
  a right click fell through to the browser's own menu. Both buttons now open
  the row menu and it stays up. It was then still invisible, because the
  right-click menu (and the confirm dialog it raises) painted *underneath*
  the popup — both are now stacked above every panel overlay, so a menu or a
  confirmation opened from inside a popup is always on top of it.
- web: **force push** — a new row on a branch's right-click menu. It does not
  force anything on its own: it opens the same force-mode prompt an ordinary
  rejected push shows — *force-with-lease* (refuses if the remote moved since
  your last fetch), plain *force*, or abort, the two force options in red.
  The row's only effect is reaching that prompt without waiting for a
  rejection first; a silent force push is not expressible from the browser.
- web: **previous versions** — right-click a branch for the operations
  history: what it pointed at before each recent merge, rebase, amend, reset
  or delete, newest first with how long ago. Click one to restore the branch
  to it (asked for first), copy its commit id, or delete the snapshot.
  Restoring is itself recorded, so it can be undone the same way.
- web: **compare two branches** — drag one branch onto another and pick
  *compare A ↔ B* (the third row, below merge and rebase). The whole
  tip-to-tip changed-file list opens in the existing detail screen, and a bar
  above it filters by **origin**: all, or only the files one side changed
  since the two diverged (a file both sides touched stays in either view —
  the TUI's rule). Unrelated histories still list their differences; only the
  filter is unavailable, and says why.
- web: **create branch…** in the ☰ menu and the command palette. Every way to
  make a branch used to hang off right-clicking an existing one; this starts
  from the current HEAD.
- web: in the working-tree view, **Staged is now the last section** rather
  than the first. Staging a hunk used to move the file up to the top and push
  the remaining work down, so the list seemed to reorder itself under you
  mid-task. Order is Changes, Untracked, Conflicts, Staged.
- web: **rename a branch**, **create a branch from one**, and **create a
  worktree for one** — three new rows on a branch's right-click menu, each
  asking for the name or path in a shared one-line prompt (enter confirms,
  esc cancels). The worktree row appears only when the branch has no worktree
  yet, and its path is pre-filled with a sibling of the main worktree named
  `<repo>-<branch>`. A configured worktree post-create hook is honoured
  rather than skipped: the engine shows the script in the decision modal and
  runs it only if you say so.
- web: **solo a branch** — right-click a branch → *solo this branch* narrows
  the commit list to its history, with a `solo: <name> ✕` chip in the top bar
  to leave again. The scope lives on the server (there is one commit feed, so
  every tab shares it) and survives commits, merges and pulls until cleared;
  a branch that does not exist is refused rather than entered, since a scope
  that cannot render would take the exit affordance with it.
- web: **fetch all remotes** in the ☰ menu and command palette, and per-branch
  **pull** / **push** on a branch's right-click menu. Pulling a branch you are
  not standing on updates it in place and leaves you where you are — no
  checkout, so nothing to confirm; pulling the branch you *are* on keeps the
  existing confirm, since it can rewrite the working tree. `pull` and `push`
  now take an optional `branch` on the wire; omitting it means the current
  branch, exactly as before.
- web: a branch's right-click menu gains **copy branch name**, **copy commit
  id** (its tip), and **copy worktree absolute path** — the last only when
  some worktree has that branch checked out. A copy now reports what it
  copied on the status line; it used to report only failures, so a silent
  clipboard write was indistinguishable from nothing happening.
- web: the pane dividers are draggable — the sidebar in the commit list and
  the file list in a commit's detail. Double-click a divider to reset it.
  Each width persists (`gg.sidebar.width`, `gg.panes.files-width`) and is
  clamped to the window, so a stored width squeezes rather than pushing the
  neighbouring pane off-screen and comes back when the window widens again.
- web: drag a branch onto another in the sidebar to merge or rebase —
  the drop opens a menu offering "merge A into B" / "rebase A onto B",
  dispatching `engine.SmartMerge` / `engine.SmartRebase` over the existing
  op transport (conflicts park in the decision modal).
- web: the line-mode commit dot now aligns with the graph's leftmost
  lane; the working-tree row's dot aligns in both modes.

- tui: **the `[E]` message viewer reads as one block, on one margin.** The window
  used to indent its three kinds of line by three different amounts — the title
  and the key hints at the box padding, each message line two columns further
  in, and a *wrapped* message line all the way back at the padding — so a single
  wrapped error came out as a ragged staircase, with the hints running straight
  on from git's stderr. Now the message is a faint band: every line, wrap
  continuations included, starts in one column and keeps an equal margin on the
  right (the indent moved outside the window rather than into the row text,
  which is what carries it onto a continuation), the band covers the text
  columns only — no tinted gutter down either side — and a blank line below it
  sets what follows apart from the message. Only the background changes, so the
  text keeps the terminal's own foreground and stays readable inside the red
  danger frame. The `saved to …` note now sits between one blank line above and
  one below rather than two above and none. Fixed alongside it: a blank line in the
  message wrapped to *no* segments while still occupying a display line, so the
  window came up one row short per blank and clipped the tail off the very
  message the viewer exists to show — git separates its stderr paragraphs with
  blank lines, so the common `Please make sure you have the correct access
  rights / and the repository exists.` block lost its last line.

- tui: **`s` saves a popup's text to a temp file** and reports the path — in the
  notification dialog and in every `contentPopup`-backed window (the `[E]` full
  message viewer, help, …). Reading a fix instruction out of a popup and then
  getting it into a shell was a chore: a terminal multiplexer selects whole
  terminal-width *lines*, so a centred box comes with the panels either side of
  it, and the box's own wrapping breaks a long command across rows. The RAW
  lines are written, never the wrapped render, so a `sudo …` block comes back as
  one pasteable line. Deliberately a file rather than the clipboard: gg's
  clipboard path can silently no-op (a WSL `clip.exe` that can't exec, an OSC 52
  escape the terminal drops) while still reporting success — and the reason
  someone is reading a fix instruction out of a popup may be that copying is
  what broke.

- tui: `[E]` now reaches every status message the one-line bar had to cut, not
  just the seven prefixes `statusIsError` recognises. That predicate gated both
  the red styling *and* the capture into `lastError`, while the TUI sets ~40
  distinct error-prefixed messages — including the per-source refresh failures
  (`branches: <git stderr>`, `worktrees: …`), of which only `commits:` happened
  to be listed. A repo switch that failed while reloading branches truncated a
  paragraph of git stderr into one line with no way to read the rest. Capture is
  now structural (`statusNeedsFull`): anything too wide for the bar is kept,
  error or not, so a message added anywhere can never be missed again. The
  pointer renders for those too, and the viewer titles itself "Full message"
  with no red frame when the message is not a failure. `[E]` relabelled from
  "last error" to "full message".
- tui: a snapshot load that fails **after** the UI is up — a repo switch into an
  unreadable repo — no longer replaces the whole screen with a bare `error: …`
  line that has no status bar, no footer and nothing to press. Once one load has
  succeeded (`loadedOK`), a later failure is reported like any other, keeping
  the interface and making the full text readable via `[E]`. A first-load
  failure still shows the bare error: there is no interface to preserve, and an
  empty frame would read as a working UI onto a broken repo.

- clipboard: detect a WSL kernel that cannot execute Windows binaries, and stop
  handing copies to a `clip.exe` that will fail. `exec.LookPath` finds
  `clip.exe` whether or not WSL interop is registered, so gg used to choose it,
  fail at exec time with `exec format error`, fall through to the OSC 52 escape
  (whose write always "succeeds"), and report a green `Copied …` while the
  clipboard never changed. `nativeCopyCmd` now gates `clip.exe` on a
  `binfmt_misc` probe: with interop dead it falls through to `wl-copy` / `xclip`
  / `xsel`, which under WSLg reaches the Windows clipboard anyway. An
  unreadable `binfmt_misc` is treated as working, so a machine gg cannot
  inspect (WSL1, a sandboxed `/proc`) keeps its existing behavior. A new
  `wsl_interop_broken` notice fires in the `!` center — only when no fallback
  tool covers it, superseding the generic "install a clipboard tool" notice so
  one problem yields one notice — explaining why the green status lied and
  offering both remedies: a persistent `/etc/binfmt.d/WSLInterop.conf` or
  installing `wl-clipboard`. Dismiss-only, and it self-clears once either fix
  lands. New `debugging-clipboard-copy` project skill documents the whole
  triage.


- web: command palette (`ctrl+k` / `ctrl+p`) — pull/push/refresh, sidebar and
  graph toggles, help, and a **switch repo…** mode listing previously-opened
  repos (the MRU registry) that re-roots the server in place. A global ☰
  menu in the top bar offers the same actions by mouse.

- web: hunk staging, inline in the diff — an unstaged file's diff highlights
  its change blocks in place (full context and line numbers stay visible,
  TUI-style); click a block to select it and *stage selected* in the diff
  header stages just those hunks. The diff reloads after every round (picks
  are positional against a freshness hash; a concurrent edit surfaces as
  "file changed; refresh" and reloads the blocks).
- web: right-click a changed file → **discard changes** (untracked →
  **delete untracked file**), behind a red confirm. The op resolves the
  path server-side against a fresh status read; conflicted files are
  refused (resolve instead).

- Hunk staging no longer rewrites CRLF files to LF: `hunkpick` now re-applies
  the file's own line terminator on resolve, so the TUI `H` picker and the
  web hunk view round-trip pure-CRLF files byte-faithfully. The web guard
  narrows to refusing only mixed-EOL files.

- web: error messages in the status strip carry a header bar — "Problem"
  on the left, "(double-click anywhere to hide)" on the right — and
  double-clicking anywhere in the strip dismisses it immediately (the 30s
  auto-hide stays).

- Push now detects a narrowed fetch refspec (single-branch/`--depth` monorepo
  clones): after a successful push of a branch the refspec doesn't cover, gg
  offers to add a per-branch tracking mapping and fetch just that branch, so
  the Commits panel's ↓↑ tip markers and ahead/behind can follow it. A
  notification-center notice (`!`) fixes already-affected branches the same
  way, in one batch. New CLI flags: `gg push --map` / `--no-map`.

- TUI: press **[E]** to read the last failure in full. The status bar stays
  one line, but an error now leads with an `[E] full details` pointer (it
  leads so truncation, which cuts from the back, can never eat it), and E
  opens the whole message wrapped in a red box — `/` searches it, `z` cycles
  the display mode, `ctrl+t` maximizes, esc closes. git's line structure is
  preserved, and cursor-moving control bytes are stripped: ssh ends its lines
  with CRLF, and a surviving `\r` would send the terminal back to column 0
  mid-line and overwrite the box's own border. Every failure this session is
  still kept in Settings `,` → Session errors.

- tui: the stash drill-in now shows a -u stash's untracked files (the ^3
  third parent, previously invisible); their diff, preview, history/blame,
  and bookmarks resolve against that parent via a per-line sha override.

- web: hunk-staging backend — `GET /api/hunks?path=` lists a file's
  unstaged change blocks with a freshness hash; `POST /api/stage-hunks`
  stages a picked subset through the TUI's own hunkpick → StageHunks
  machinery (409 when the file changed under the client; untracked,
  binary, and CRLF files refused with clear messages). UI arrives with
  the diff-pane work.

- web: right-click a worktree → "switch here" re-points the running server
  at it (the page reloads into the new root). Served and switched-to repos
  are recorded in the MRU registry (`GET /api/repos` lists it), so
  re-rooting away is always reversible.

- web: overlay surfaces (decision modal, help, context menu) now share one
  layer stack with a single keyboard-routing rule — groundwork for the
  command palette and menus; behavior unchanged.

- TUI: an error too long for the status bar now temporarily (30s) takes the
  footer row too, ending with a pointer to the full text in Settings `,` →
  Session errors. A newer status message collapses it back to one line
  immediately.

- web: right-click on a working-tree status file offers stage / unstage
  (per its section), stage all / unstage all, and copy path.

- web: the Working-tree row is taller (30px, larger type) with breathing
  room around the dot and label; the virtualized list accounts for its
  extra height exactly.

- web: the status/error strip wraps long messages (git's own newlines
  preserved, scrollable past 30% of the screen) instead of cutting them
  off with an ellipsis.

- web: the status/error line moved into its own strip ABOVE the bottom bar
  (it no longer covers the key hints) and auto-hides after 30s (never while
  an operation is still running); the bottom-bar entries are now clickable
  chips that run their action (pull, push, refresh, stage/unstage, graph,
  sidebar, back, help).

- web: the flat list's gutter shows one dot per commit in its lane color
  (was monochrome white); `r` soft-reloads everything, and
  the working-tree status auto-refreshes when the tab regains focus — files
  edited while the page was in the background now surface without a manual
  reload.

- web: `?` opens a help overlay listing every implemented key and mouse
  action (grouped keys / mouse / notes; esc, `?`, or a backdrop click
  closes); the footer advertises it.

- web: `g` now toggles the commit graph on/off — off is a flat ●-gutter
  list with the lane column's space going to subjects (TUI show_graph
  parity), persisted across reloads. The near-identical text-glyph
  renderer (the old second `g` state) is gone.

- web: `POST /api/reroot` — the running server can switch to another
  worktree of the repo or a previously-opened repo (MRU registry);
  allowlist-resolved, preflighted before the swap, refused while an
  operation runs. No client UI yet.

- web: transport hardening — SSE-drop recovery (reconnecting hint; a lost
  op unlocks the UI and refreshes), `resolved` wire event closes answered
  decision modals on replay and in second tabs, destructive modal options
  render red, sidebar collapse/visibility persist across reloads, stash
  apply/pop/drop guard ref+sha (409 when the list changed), gen-guarded
  detail opens, diff arrows disable on notice panes.

- `gg web`: diff-pane navigation + stash untracked files. The diff header
  gains ‹/› arrows stepping between files and between change blocks within
  a diff. A stash's untracked files (stored in its `^3` parent, invisible
  to a first-parent diff — an untracked-only stash listed NO files) now
  appear in the stash drill-in, diffed as added content.

- `gg web`: stashes. A 4th sidebar section lists stash entries (left-click
  opens the stash's changes in the commit detail); right-click offers
  apply / pop / drop (drop confirms — the engine op is decision-free). A
  `stash` button beside commit stashes all working-tree changes incl.
  untracked, taking the message box's text as the optional stash message.
  Apply/pop/drop refs are resolved against the server's own stash list
  (allowlist); a pop/apply conflict surfaces in the status pane as usual.

- `gg web`: right-click context menus on all three sidebar sections. Branches
  gain **delete branch** (engine confirm + unmerged force fork in the modal;
  the tip is snapshotted to `refs/gg/versions` first, so it's recoverable via
  `gg versions`). Worktrees gain **copy path** and **remove worktree** (scope /
  locked / dirty forks in the modal; the served worktree's row is exempt).
  Tags gain **show commit**, **copy name**, and **delete tag** (client-side
  confirm — the engine op is decision-free). Destructive rows render red; the
  remove-worktree path is resolved against the server's own worktree list, so
  no client string reaches git argv.

- `gg web`: push. A `⇫ push` header button (`P`) pushes the current branch to
  origin (`engine.Push`, set-upstream). The engine's full rejection recovery
  rides the existing modal: a non-fast-forward rejection offers
  rebase / force / abort, and force chains a force-with-lease-first confirm.
  Force is never settable from the wire; detached HEAD is refused up front.

- `gg web` fails fast at startup (before binding a port or opening the
  browser) when the served directory isn't a usable repository — including
  a friendly hint for the WSL↔Windows case where a linked worktree's .git
  file points at the other environment's path notation. Previously the
  server started and every request 500ed with a raw rev-parse error.

- `gg web`: SmartPull — a `⟳ pull` header button (`p`) runs the hero op on
  the transport; a diverged branch parks the first live decision modal
  (rebase / merge / reset / abort). Conflicted pulls surface in the status
  pane.

- `gg web`: a `← back` button atop the detail screen (mouse alternative to
  esc), and sidebar section headers (branches/worktrees/tags) collapse on
  double-click — long lists no longer force constant sidebar scrolling.

- `gg web`: clicking a branch no longer switches — a left-click jumps the
  commit list to the branch tip (the TUI's enter-on-branch behavior) and
  mutations moved behind a right-click context menu (go to tip / switch).
  A stray click can no longer start an operation.

### Added
- `gg web`: commit from the working-tree screen — a message box + commit
  button (Ctrl+Enter) on the status pane, wired as the op transport's second
  operation (`op:"commit"` → `engine.Commit`; empty message → 400). Typing
  in form fields no longer triggers the j/k/s/u keyboard shortcuts.
- `gg web`: the sidebar grows worktrees and tags sections (read-only; tags
  capped at 100 with a truncation marker). Clicking a tag opens that
  commit's detail screen (`GET /api/worktrees`, `GET /api/tags`).
- `gg web` gains the op transport — the streaming spine for web write
  operations: `POST /api/op` starts an engine op (`switch` →
  `engine.SmartSwitch` first), `GET /api/op/{id}/events` streams its
  progress/decision/done events over SSE (stdlib, no WebSocket dep), and
  `POST /api/op/{id}/decide` answers forks parked on a channel-based web
  Decider (5-min timeout so an abandoned modal can't wedge the repo gate).
  The SPA adds a branches sidebar (click to switch, `b` toggles), a live op
  status line, and the decision modal (esc = abort, the TUI rule). A
  successful op resets the server's commit-feed cache so `/api/commits`
  reflects the new HEAD.
- `gg web` (probe) gains its first write pathway: a "● Working tree" row atop
  the commit list opens a sectioned status pane (Staged / Changes / Untracked /
  Conflicts) with whole-file stage/unstage (per-row `s`/`u` + bulk buttons) via
  `POST /api/stage` → `engine.Stage`, working-tree diffs (`/api/diff?wt=`,
  uncached), and `GET /api/status`. Mutating routes sit behind a CSRF write
  guard (JSON content type required, loopback-Origin check) on top of the
  existing Host guard.
- `gg web` (probe): read-only browser UI — a loopback-only embedded server
  serving commits + lane graph (text and SVG modes), commit files, and
  side-by-side diffs straight from the domain read-model; `--open` launches
  the system browser. Evaluation probe — may be removed after review.
- `gg --record <file>` — record a TUI session's keystrokes to a file in the
  `tui-capture.sh` keyscript format (one step per key, terminating quit
  excluded, a `#` header naming the repo), so a human can author a scenario
  for headless replay + screen capture.
- **Session-errors viewer sizes itself to its content.** Settings →
  "Session errors" already rendered wider than a standard popup, but long
  git stderr rows still truncated until a manual `ctrl+t`. Entering the
  viewer now opens it maximized automatically when its widest row wouldn't
  fit even the wide box (the pair-op popup's auto-maximize precedent,
  decided once at entry so it never fights a later `ctrl+t`), and `esc`
  back to the menu restores the normal size — unless the maximize was the
  user's own earlier `ctrl+t`, which is left alone.
- **Branch versions (operations history): pre-operation snapshots as hidden
  refs; list/compare/restore/delete via Branches `.` menu, command palette,
  Settings, and `gg versions`.** Before any operation that rewrites,
  replaces, or deletes a branch's history, gg now records the branch's
  current tip as a hidden, gg-owned git ref
  (`refs/gg/versions/<branch>/<unix-ts>-<op>`) — a full-history snapshot at
  zero storage cost that also pins the old commits against `git gc`.
  Triggers: `SmartMerge` (the branch merged INTO), `SmartRebase`,
  `InteractiveRebase` (squash/move/drop, snapshotted only after the plan
  passes full validation), `Commit --amend` (a plain commit is not a
  trigger), `UndoLastCommit`, `Reset` (any reset moving the branch ref,
  incl. reset-to-remote-tip), `DeleteBranch` (so a deleted branch's history
  is recoverable), and
  `SmartPull`'s rebase/merge/reset-to-remote lanes (its fast-forward and
  background checkout-pull lanes are untouched). Always-on for every branch;
  best-effort by contract — a snapshot failure never blocks the real
  operation. Retention is time-based (default 90 days, configurable via the
  new `[versions]` config section: `disabled` to turn recording off,
  `max_age_days` to change the window, `-1` to keep forever), pruned lazily
  on the branch's next snapshot. Two new engine ops back restore/delete:
  `RestoreBranchVersion` (current branch → hard reset with a
  proceed/cancel fork on a dirty tree; a branch checked out in another
  worktree is refused by name; any other branch — including a deleted one —
  is moved via `update-ref`; the pre-restore tip is snapshotted first, so a
  restore is itself undoable) and `DeleteBranchVersion` (removes one
  snapshot ref, refusing anything outside `refs/gg/versions/`). TUI: the
  Branches panel's `.` menu gains "Previous versions…" (opens a popup of
  that branch's recorded snapshots: `enter` whole-tree-compares a version
  against the branch's current tip, `r` restores — reset in place or start
  a new branch at that version — `d` deletes the snapshot, `y` copies its
  sha); the command palette gains "Branch versions…", a branch picker over
  every branch with recorded versions (deleted branches marked) — the
  recovery path for a deleted branch's history; Settings (`,`) → "Operations
  history" edits the retention window and toggles recording, writing the
  active repo `.gg.toml`. CLI: `gg versions [<branch>]` lists a branch's
  recorded versions (default: current branch), and `gg versions restore
  [--discard] <branch> <id|latest>` restores one (`--discard` pre-answers
  the dirty-tree prompt). The commit feed's `%D` decorations now exclude
  `refs/gg/*` so a merge's old tip doesn't show a version ref as a
  decoration. `agentskill.Version` 52 → 53; `gg init --update` refreshes
  installed copies.
- **Kimi Code joins the known-agent roster.** `gg init` now detects Kimi
  Code (project `.kimi-code/`, global `~/.kimi-code/`) and installs the
  using-gg skill as `skills/using-gg/SKILL.md` under either — Kimi discovers
  the same directory-form, frontmatter SKILL.md as Claude Code. The
  external-tools catalog (`internal/exttool`, Settings → "External tools…")
  gains a Kimi entry probed as `kimi` on PATH: `commit_message` and `review`
  capture defaults built on `kimi -p` that return through `$GG_MESSAGE_FILE`
  (print-mode stdout is a work report, never the clean answer), plus a
  `conflict` command of the same `kimi -p` shape under terminal handover
  (kimi has no interactive pre-seeded-prompt flag; print mode approves the
  conflict edits itself). All templates verified against a live kimi 0.27.0
  (2026-07-20), including an end-to-end headless conflict resolution.
- **Copy a worktree's absolute path from the `.` menu.** The Worktrees
  panel's context menu gains "Copy absolute path" (the selected worktree's
  root), and the Branches panel's copy rows gain "Copy worktree absolute
  path" whenever the selected branch is checked out in a worktree —
  including the current one.
- **`gg init --to <path>` — install the agent skill anywhere, for agents gg
  doesn't know.** The hardcoded registry covers the common agents; `--to`
  is the fallback for everything else: point it at a shared instruction
  FILE and the skill lands as the same marker-delimited managed block the
  AGENTS.md-style targets get (idempotent, version-stamped, surrounding
  content untouched, file created if missing), or at a DIRECTORY and it
  writes a Claude-style `<dir>/using-gg/SKILL.md`. The target is recorded
  in a machine-local registry (`agent-targets.toml` beside `repos.toml`),
  shows up in the `gg init` listing as a `Custom` row with the usual
  new/outdated/up-to-date status, and is refreshed by `gg init --update`
  like any supported agent — so an unsupported agent's copy never silently
  goes stale when the skill version bumps. `agentskill.Version` → 52.
- **The "using-gg" agent skill now teaches agents to register THEMSELVES as
  gg tools.** A new "Registering yourself as a gg tool" section documents
  the `[[tools.command]]` block (schema, config locations, the global+repo
  concatenation rule, inert-on-invalid loading, the `'''` restriction, the
  first-run approval gate) and the per-category contracts an agent must
  honor: `commit_message` (read `$GG_CONTEXT_FILE`/`$GG_STAGED_DIFF`, answer
  via stdout or `$GG_MESSAGE_FILE` — non-empty file wins), `review` (the
  `<range>` token, `$GG_REVIEW_DIFF`, free-form markdown report), and
  `conflict` (terminal handover, `GG_*` env, per_file mergetool tokens).
  A hardening pass makes self-registration reliably land: the
  active-repo-config rule (the private per-repo file, when it exists,
  replaces `.gg.toml` entirely — write the global config by default), one
  complete worked example block per category, the `GG_TASK` env and
  capture-run cwd, and a headless verification path (`gg review --tool
  <name> HEAD`; the CLI run is its own consent — the TUI approval popup
  still guards `ctrl+g`/`t`). using-gg also gains an **"Interacting over
  MCP"** section (the server, one-repo-per-cwd rule, the tool roster, and
  when to prefer MCP over the CLI) — MCP is an agent-facing interaction
  channel, so it belongs in the interaction skill. A new PROJECT skill,
  **`defining-agentic-tasks`**, owns the other side of the boundary: what
  an agent is expected to DO per task category (the conflict /
  commit_message / review contracts, the catalog prompts that encode them,
  detection gating which agents the wizard offers, and the using-gg sync
  rule), referring to `adding-external-tools` for process-running
  mechanics without duplicating them; `adding-features` 7b's trigger
  widened to the whole agent-facing surface. `agentskill.Version` 48 → 51;
  run `gg init --update` to refresh installed copies.
- **Worktree switch guard + cross-environment repair.** Every TUI switch —
  the Worktrees panel, the "go to worktree" branch prompt, the repo
  switcher and "Open repo" popups, and the chained post-operation switches
  — now verifies the target directory is reachable *before* tearing down
  the current session, and refuses an unreachable target with a status
  message instead of the raw `chdir` crash that used to follow a moved or
  deleted worktree. The two worktree-targeting switches — entering a
  worktree from the Worktrees panel, and the "go to worktree" prompt when
  switching to a branch checked out elsewhere — go one step
  further for the one case that's actually fixable: a linked worktree
  created on the other side of a WSL↔Windows path-notation boundary
  (`/mnt/t/…` vs `T:\…` on the same shared disk) — its admin gitdir file and
  `.git` back-link still point at the other environment's notation, so it
  stats as unreachable here even though the files are right there. Both
  routes now offer a repair/cancel modal; choosing repair runs
  `git worktree repair` on the translated path and, on success, switches
  straight into the repaired worktree. New: the `git.WorktreeRepair` verb
  (`git worktree repair <path>`) and the `engine.RepairWorktree{Path}` op
  that runs it (default `TreeWrite`; the confirm prompt is TUI-side, not
  the op's).
- `gg mcp` — an MCP (Model Context Protocol) stdio server exposing gg's
  non-git value to AI agents: `gg_ui_state` (the live TUI session snapshot —
  focus, cursor selections, ◉-marked commits, marked files, open diff/compare
  view, open bookmark/shelf switcher, filters, conflict/running-op state),
  bookmark tools (`gg_bookmarks_list`/`gg_bookmark_get`/`gg_bookmark_read`),
  shelf tools (`gg_shelf_buckets`/`gg_shelf_list`/`gg_shelf_commit_files`/
  `gg_shelf_read`), compare tools (`gg_compare_trees`/`gg_compare_file`), and
  `gg_export` (copy a bookmark/shelf entry into a local directory). Stage 1 is
  the safe surface only — no repo mutation. Register with
  `claude mcp add gg -- gg mcp` from the repo directory.
- The TUI now publishes a per-repo session snapshot
  (`<state>/gg/sessions/<repo-key>/ui-state.json`, atomic write-on-change from
  the 1s heartbeat, removed on exit/repo-switch) that backs `gg_ui_state`.
- `gg mcp` stage 2 — the first mutating MCP tools, each gated by the MCP
  client's destructive-tool consent prompt: `gg_cherry_pick` re-applies a
  shelved or bookmarked commit onto the current branch (live cherry-pick while
  the commit exists; a shelved commit's stored patch replays atomically via
  `git am --3way` after a gc, or with `mode:"patch"`; `on_conflict:"abort"`
  rolls back, `"keep"` leaves the conflicts and reports the conflicted files),
  and `gg_write_to_worktree` writes a shelf file entry, a shelved-commit
  member, or a file bookmark into the working tree as an unstaged change
  (destination defaults to the entry's own path; `overwrite` guard; identical
  content is a reported no-op). All 13 tools now carry read-only/destructive
  annotations.
- External-tools catalog: OpenAI Codex and Antigravity (`agy`) entries for
  conflict resolution, commit-message generation, and review — both shapes
  verified against the real binaries (codex-cli 0.144.6, agy 1.1.4). Codex
  captures via its native `--output-last-message` file channel;
  Antigravity delivers through `$GG_MESSAGE_FILE`. Antigravity's
  commit/review rows are **opt-in** (unchecked in the wizard): headless
  `agy -p` auto-denies every permission-gated tool, so those templates must
  carry `--dangerously-skip-permissions`. Consequently the catalog's OptIn
  rule generalized from "(yolo)"-named rows to "the command carries a
  permission-bypass flag". The wizard never overwrites existing
  `[[tools.command]]` blocks — already-configured categories pick up the
  new tools by checking their new rows.
- Agent-skills picker: detects Antigravity (`~/.gemini/antigravity-cli` —
  the agy home, not a bare `~/.gemini` left by gemini-cli) and installs the
  using-gg skill at `~/.gemini/config/skills/using-gg/SKILL.md`, agy's
  documented global customization root.
- External-tool detection now finds Kimi Code's standard install
  (`~/.kimi-code/bin/kimi`) even when the shell PATH export is missing
  (`ExtraProbes` gained `~/` expansion).

### Fixed
- **ssh host-key failures now explain themselves.** gg runs ssh in
  BatchMode (a prompt must never freeze the TUI), so first contact with a
  host missing from `~/.ssh/known_hosts` failed with the raw `Host key
  verification failed.` plus git's misleading "check your access rights"
  tail. The TUI status line now says ssh doesn't trust the host yet and
  points at the `ctrl+o` shell escape to run the push/pull once
  interactively and accept the key. A changed key (possible MITM —
  ssh's "REMOTE HOST IDENTIFICATION HAS CHANGED" warning) gets its own
  message that deliberately does *not* advise accepting; it says to verify
  with the host, then update known_hosts. Both are translated (ja/ko/zh/ru);
  CLI output stays raw English by design.
- **Running gg from a deleted directory now explains itself.** A shell
  sitting in a directory that was deleted (or deleted and recreated — the
  shell keeps the old inode) used to surface git's raw `fatal: Unable to
  read current working directory: No such file or directory`. gg now checks
  its working directory up front, before any repo-touching command or the
  TUI, and prints a friendly two-line message advising `cd "$PWD"` to
  re-enter the path (exit 1); `friendlyGitError` also recognizes the git
  message as a backstop. `gg version` and `gg shell-init` still work from a
  dead cwd.
- **File-stepping through a comparison no longer shows the wrong file's
  diff.** In a compare files view (marked commits, branch compare, full-tree
  mode, or the finder's HEAD ↔ working tree diff), stepping between files
  with N/P/Home/End could leave the diff view showing a *different* file's
  content under the new file's title — stepping then looked stuck ("no
  next/previous file" cues while the tree clearly had more, n/p walking the
  wrong change blocks). The compare loader mutated the live diff view from
  its async closure with no staleness gate, so a superseded load landing
  late (easy: already-viewed commit↔commit neighbors answer instantly from
  the diff cache while the abandoned load is still reading) overwrote the
  file the view had since stepped to. It now fills a private view applied
  only through the tag-gated result path, like every other diff loader.
- **Deleting a remote branch no longer triggers a needless network probe.**
  `DeleteRemoteBranch` was unmapped in the post-op refresh table, so it fell
  through to "reload all sources" — and the tags reload auto-fired the
  remote-tags `ls-remote` lookup (the ▲ pushed-state indicator) after every
  delete. It now refreshes only what changed: the Branches and Remotes
  panels and the commit feed's decorations.

### Changed
- **Default worktree branch template is now
  `<parent-branch>-<date:yyyy-MM-dd_HH-mm>`** (e.g. `main-2026-07-22_22-11`)
  instead of the day-one `b/from-<parent-branch>-<random-alpha:4>`
  placeholder. After the w/W popup fold below, the template only drives the
  CLI's `gg worktree add` no-argument lane; a minute-resolution timestamp
  names the branch after when it was cut rather than four random letters.
  Date tokens are lowercase `yyyy`/`MM`/`dd`/`HH`/`mm`/`ss`.
- **One worktree popup for `w` and `W` — the branch starts as the selected
  branch, and `W` switches to the new worktree.** `W` used to open the popup
  in new-templated-branch mode, so its directory carried the default branch
  template's `b/from-` prefix and random 4-letter suffix
  (`b/from-<parent-branch>-<random-alpha:4>`; the path template mirrored the
  templated name). Now both keys open the same popup on the selected branch
  (clean `<repo>.worktrees/<branch>` directory); `W` makes enter default to
  create & switch (`[w]` still creates without switching). The branch
  template is no longer applied at all: `e` edits the name (seeded with the
  selection — confirming a different name creates a NEW branch cut from it)
  and `p` seeds it from a saved branch prefix, so the new-branch flow lives
  inside the same popup instead of a separate mode.
- **Pull/push dialogs name the branch they act on.** The `p` slow-op confirm
  now reads "Pull main? This may rewrite the working tree." (or "Pull
  feat/x (stay here)?" for a Branches-panel background pull) instead of the
  branch-less "Pull?", and the `P` unpushed-tip-tags modal now leads with
  the branch being pushed ("Push main: branch tip has tag v1.2 not on the
  remote. Push too?"). A detached HEAD falls back to the old branch-less
  pull wording. New keys translated in all four bundles.
- **Multilanguage TUI (stage 5): operation status, progress, and prompts,
  localized.** The last English-only surface inside the TUI — the busy line
  while an operation runs, the after-op status summary, and the decision-
  modal prompt sentence — now renders in the active language (~200 new keys
  ×4 bundles: ja/ko/zh/ru, ~1,180 → ~1,385 keys each). The mechanism is a
  **dual-channel engine contract**: every operation still emits its English
  `Result.Summary` / `Progress.Detail` / `DecisionRequest.Prompt` byte-for-
  byte unchanged (so the CLI, `operations.log`, e2e scenarios, and agents
  are entirely unaffected), and additionally carries the unformatted
  `Msg{Format, Args}` pair — built only through the `WithSummary` /
  `AppendSummary` / `Progressf` / `PromptReq` helpers so the two channels
  cannot drift. A single TUI render seam (`internal/tui/i18n_engine.go`)
  translates the localizable channel and falls back to the English string
  when it is absent, so any un-migrated site degrades to English rather than
  breaking. Two AST gates enforce it: `engine_prose_test.go` requires every
  engine format/step literal to exist in all four bundles and forbids
  hand-built `Summary:`/`Prompt:` strings (helpers only), and the
  options-vocab gate learned the `PromptReq` pass-through. Engine error
  prose stays English (it renders inside the already-translated
  `friendlyOpError` frame); CLI/agent output stays English by design.
- **Multilanguage TUI (stage 4): the last remaining chrome, translated.**
  Closes the "declared stage-4 remainder" list from stage 3. Pair-op picker
  labels and footer (mark.go's Merge/Rebase/Interactive rebase/Compare
  closures, restructured from string concatenation to `i18n.T` format keys)
  are translated, plus browse/switcher chrome across the fuzzy file finder,
  files view, bookmark and shelf popups, the command palette, and the repo
  popup. The conflict process/picker and review-tool chooser are translated,
  alongside the prefix picker/settings, tool-approval, shell-escape,
  checkout-as, and commit eager-search popups. All 18 textfield-style popups
  (annotate tag, apply patch, commit filter, `ctrl+g` generate, export patch,
  goto-commit, interactive-rebase edit, reflog checkout, related-prompt,
  rename branch, repo path, reword, shelf actions, stash action/popup, tag
  checkout/popup, temp export) are translated too. Roughly 100 action-menu
  row labels across the package are wrapped, including commit scope, tags,
  remotes, and the rebase commit-move/drop rows. A new AST gate,
  `internal/tui/menu_labels_test.go` (`TestActionMenuLabelsTranslated`), sits
  alongside `options_vocab_test.go`: it walks every `actionRow` composite
  literal's `label:` field AND every call-site argument at a same-package
  function or method's `label string` parameter position (the positional
  blind spot a helper like `commitEditRow` can hide a raw literal behind),
  requiring every reached literal to route through `i18n.T` and every found
  key to exist in all four bundles. Running it for the first time caught two
  genuine untranslated panel titles outside any wave's file list
  (`stash_view.go`'s "Stashes" and `view.go`'s "Commits (%s)"), fixed in the
  same pass. Three related fixes round this out: notices are now
  rebuilt on a language switch instead of keeping titles baked in at
  construction time; the review lane's "working changes" status-bar argument
  is translated; and label-column pad widths (git-config explorer, identity
  & profiles, repo-config location) are now computed from the *translated*
  label set via a new `maxLabelWidth` helper in `i18n_display.go`, next to
  `padCell`, instead of a fixed English-length floor. Closed with four
  per-language QA passes (ja 8 fixes / ko 18 / zh 20 / ru 21 — terminology
  drift, genitive-count and particle/case fixes, and field-tag width
  alignment). With this wave, **the TUI is fully translated**; only
  engine/CLI prose stays English by design (the agent-facing, script-stable
  surface). ~405 new keys land in all four bundles, which now run just under
  1,200 lines each.
- **`/` search starts from the cursor, not from the top.** Engaging the `/`
  filter (in any panel, and on the files view's commit-list side) used to
  reset the cursor to row 0, and every typed character reset it again — with
  several pages of commits loaded and the cursor mid-list, each search
  restarted from the very beginning. Now the cursor stays put when `/` opens,
  each query edit re-seats it on the nearest match at or after it (wrapping
  to the top only when every match is above — the same rule the `@` highlight
  snap already followed), and leaving the filter (`esc`, `ctrl+r`, or
  switching to `@`) keeps the cursor on the same row in the full list instead
  of teleporting it to an unrelated display position.
- **Multilanguage TUI (stage 3): decision options, six popups, and the
  statusMsg tail.** Decision-modal option LABELS now translate at the
  single render site (`optionDisplayName` in the new
  `internal/tui/i18n_display.go`, which also now hosts `padCell`) — option
  VALUES (`Options` lists, decider/`onResolve` comparisons, the esc→`abort`
  mapping) stay English protocol, only the rendered label changes, and the
  modal footer is translated too. A new `internal/tui/options_vocab_test.go`
  AST scan enforces this going forward: every statically declared
  `Options: []string{…}` value across `engine`+`tui` must have an
  `optionDisplayName` case and exist in all four bundles (it caught a
  missing `"overwrite"` case on its first run). Six more popups are fully
  translated: identity & profiles (byte-width `%-9s`/`%-10s` column pads
  replaced by the shared, display-width-aware `padCell`), the git-config
  explorer (`configRowDecorator` rewritten to display-column math, with a
  new CJK regression test), the notification center, the repo-config
  location popup (`slotDisplay` gets the same `padCell` fix), the review
  viewer chrome (report *content* stays whatever the agent produced), and
  the worktree post-create hook editor. The `statusMsg` tail — roughly 110
  call sites across `model.go` and two dozen other files — is translated in
  three waves, including a handful missed by grep the first time round
  (`compareSelectionEndpoints` notices) and picked up in review. Red error
  styling survives all of this: a new `i18n.ActiveTranslations()` accessor
  lets `statusIsError` derive its error-prefix set from the active
  catalog's own translated, `%`-verb-bearing, error-prefixed keys (retroactive
  to stage-1/stage-2 keys too), guarded against a verb-less key sharing the
  same prefix (e.g. a footer label) and against a translation that reorders
  its topic word past the verb — either case just renders unstyled instead
  of mis-styled. Carried polish: `config.FileUILanguage` now delegates to
  the shared `decodeFile` helper, the Language-picker repo-override hint
  gained failure-path tests, and `toolConfiguredSuffixDecorator` moved to
  display-column math (`dimSpanRunes`) instead of byte slicing. Closed with
  a per-language QA delta pass across all four bundles (ja 6 fixes / ko 4 /
  zh 2 / ru 8 — terminology drift and punctuation-width cleanup) that also
  re-audited every error-prefixed key against the topic-head-leads-
  translation rule `statusIsError` depends on (zero violations found). With
  this, the TUI's decision modals, popups, and statusMsg tail are translated;
  engine/CLI prose stays English by design (the agent-facing surface), and a
  declared stage-4 remainder of chrome is still English: pair-op picker
  labels and footer, footer/hint strips in the fuzzy file finder, files view,
  bookmark/shelf popups, command palette, prefix picker/settings, tool
  approval, shell escape, checkout-as, the commit eager-search popup, and the
  conflict-process list box, plus the review tool chooser, conflict picker,
  and repo popup — roughly 220 new keys across all four bundles, which now
  run close to 790 lines each.
- **ctrl+f always digs deeper.** The Commits eager search (ctrl+f on a `/`
  filter or `@` highlight) used to stop for good once any match was in the
  loaded commits — pressing ctrl+f again jumped back to that match (or did
  nothing after a `/`-sourced jump cleared the filter) instead of loading
  more history. Now every ctrl+f press restarts the cycle past the
  already-loaded commits: it pages new batches, jumps to the next match when
  one appears, and re-asks with the "Search deeper?" prompt when the budgeted
  batches come up empty. The `/` filter now stays engaged through the search
  and the jump, exactly like the `@` highlight — the query no longer vanishes
  from the commit bar (only the Branches goto-tip fallback still clears a
  filter, since there the searched hash is unrelated to the filter text and a
  kept filter could hide the target). The query from the last eager search is
  also remembered, so ctrl+f keeps digging even after esc cleared the search
  (the repo switcher forgets it; a status line shows which query is searched).
  The default per-pass scan budget (`[ui] commit_search_max_pages`) is raised
  from 5 to 50 pages, so one pass covers ~15k commits before re-asking.
- **Multilanguage TUI (stage 2): fuller coverage + hardening.** The status
  line, the resume-paused-op prompt, the push-tip-tags prompt, every
  footer-override mode, and the conflict-process indicator are now
  translated, alongside the Settings sub-screens that were still English
  (operation log, commit-graph, external tools, agent skills, session
  errors, refresh-rates editor — ~40 more keys). Op/source names and
  decision values stay English (protocol); only display prose is localized,
  centralized in a new `internal/tui/i18n_display.go`
  (`opDisplayName`/`sourceDisplayName`/`describeConflict`/`conflictNotice`/
  `pausedNotice`). Multi-count messages (e.g. unpushed tip tags) now use a
  two-key singular/plural convention instead of baking a count into one
  string. `CheckVerbs` — the load-time guard that a translation's `%`-verbs
  match its English key — is stricter: a `*` width/precision now counts as
  its own consumed argument, and an explicit `%[n]` index is checked against
  the key's argument count; this also caught a help string ("a quarter of
  the viewport", previously worded as "25%" and misread as a `%o` verb,
  making it untranslatable). `SetLanguage` now surfaces an
  existing-but-unreadable custom bundle file (e.g. permission-denied) as a
  real error instead of silently falling back to English with no clue why —
  a genuinely missing file is unaffected. The Language picker shows a dim
  hint when the active repo config sets `[ui] language` itself, since that
  overrides the global choice you're about to pick. Rounded out with a
  per-language bundle review across all four bundles (terminology
  unification — e.g. distinct Chinese verbs for "fetch" vs "pull" —
  punctuation width, and particle/case grammar fixes) and lipgloss-width-aware
  column padding in the refresh-rates editor (was byte-width, misaligning
  wide-character translations).

### Added
- **Multilanguage TUI (stage 1).** New `[ui] language` setting: the TUI
  renders in Japanese (`ja`), Korean (`ko`), Chinese (`zh`), Russian (`ru`),
  or English (default). Pick it from Settings (`,`) → **Language** (persists
  to the global config) or set `[ui] language` directly. Custom languages:
  drop a `<code>.toml` into `$XDG_CONFIG_HOME/gg/lang/` — a new code adds a
  language, reusing a built-in code overlays it per-key (fix just the
  strings you disagree with); missing strings fall back to English. Covered
  so far: the footer, help, Settings, command palette, `.` menus, confirm
  prompts, the commit/create-branch/create-worktree popups, and status
  hints — CLI output, git output, and engine messages stay English by
  design (the agent-facing, script-stable surface). Fail-soft throughout: an
  unknown language code or a malformed bundle keeps English and shows a
  one-line notice, never a startup error.

### Changed
- **`gg version` now reports the real version for `go install` builds.**
  When the `-ldflags` values from `build.sh` are absent, `internal/buildinfo`
  falls back to Go's embedded build info (`runtime/debug.ReadBuildInfo`): a
  `go install github.com/homeend/gigagit/cmd/gg@latest` binary prints its
  module version (e.g. `gg v0.1.16 (none) windows/amd64`) instead of
  `gg dev (none)`, and a plain `go build` from a checkout prints the commit
  (`vcs.revision`, `-dirty` when the tree is modified). Explicit `-ldflags`
  values still win.
- **Shelf restore (`G` switcher, `p`) prefills the destination** with the
  entry's original path — enter puts the copy straight back in place (the
  existing overwrite/cancel confirm still guards a clobber); edit the path to
  restore elsewhere, and `ctrl+r` re-fills the original path after an edit.
  Previously the field started empty and the origin was shown only as a hint.

### Added
- `gg shelf cherry-pick [--patch] [--on-conflict=keep|abort] <entry-id>` — re-apply a
  shelved commit from the command line: a live `git cherry-pick` while the commit
  exists, or an atomic replay of the shelve-time patch snapshot (`git am --3way`)
  once it's gc'd; `--patch` forces the replay lane. Exit codes per `gg apply`
  (0 applied — or a clean `--on-conflict=abort` — 1 failure/conflicts, 2 usage);
  works under `gg batch`. The CLI twin
  of the `a` key in the TUI's `g`/`G` switchers.
- TUI hardening: async probe results (cherry-pick commit probe, pre-push tag check)
  no longer clobber an open dialog — they drop with a visible status notice; the
  `g`/`G` switchers invalidate an in-flight cherry-pick probe on every close path,
  not just esc.
- **Copy absolute file path** — every "Copy file path" surface now also offers
  copying the file's absolute filesystem path: the `.` action menu (Files,
  Staged, files view, history/blame/diff), the fuzzy file finder (`Copy
  absolute path`), and the `y` copy chooser in the `g`/`G` bookmark & shelf
  switchers. In the switchers the absolute path is anchored on the entry's own
  origin worktree. The existing repo-relative "Copy file path" is unchanged.
- Shell escape: `ctrl+o` anywhere in the TUI (even over a failed conflict
  resolve) suspends gg into an interactive `$SHELL` in the worktree — run
  whatever git needs (`git cherry-pick --skip`, …), `exit` returns to gg
  with a full reload. The `ctrl+p` palette gains **Open shell** and **Run
  shell command…** (one-off command with a press-enter-to-return pause and
  `alt+↓` history recall).
- Cherry-pick a bookmarked or shelved commit: `a` in the `g`/`G` switchers
  applies the highlighted commit entry onto the current branch (confirm
  modal). While the commit exists it is a true `git cherry-pick`; a shelved
  commit whose object was gc'd is re-applied from a patch snapshot
  (`git format-patch` mailbox) now stored alongside the tar at shelve time
  (`git am --3way`, atomic). A bookmark or a pre-patch/merge shelf entry
  whose commit is gone gets a clear notice instead of a git error.
- TUI: the footer no longer hard-truncates on narrow terminals — whole
  shortcut labels are dropped from the end, the line ends with a protected
  `… [?] help` tail, and the `?` help window lists the dropped keys in a
  leading "More keys (not shown in the footer)" section.
- **Branch-prefix editing niceties (Settings → Branch prefixes).** An invalid
  prefix no longer closes the add form and buries the error in the status
  bar: the form stays open with the typed value intact and the error shown
  inline, ready to fix. `ctrl+d` in the form opens a cheat sheet of every
  template token and the `<date:FMT>` format letters, with live examples.
  And a bare `<date>` token (no format) now defaults to `yyyy-MM-dd`
  everywhere templates resolve — prefixes and the worktree `path_template`.
- **Browse a shelved commit's files (`G` switcher, `enter`).** Enter on a
  shelved-commit entry now opens the files view populated with every file
  frozen in the entry (the commit's added/modified files at shelve time;
  deletions carry no content and aren't stored). Each row works like any
  files-view row: `enter` diffs the frozen version against the working tree,
  and the `.` menu offers **View file** / **Open in external editor** (both
  read the frozen bytes, durable even after `git gc`) and **Copy to working
  dir** — the restore path: it writes that one file back to its own
  repo-relative path as an unstaged change (overwrite-confirmed), so
  cherry-picking files out of a shelved commit is browse → diff → copy.
  Previously enter on a commit entry was refused with a notice. Under the
  hood, a shelf file-reference is now member-aware: a shelved commit's ref
  with a path resolves to that one file's bytes from the stored tar, which
  also makes **Compare against working dir / bookmark / shelf** and
  **Bookmark this file** work on the members.
- **Copy a file's path or name from the `g`/`G` switchers**: pressing `y` on a
  single-file bookmark or shelf entry opens a small chooser — *Copy file path*
  (the repo-relative path) / *Copy file name* (just the basename) / *Cancel* —
  and writes the pick to the system clipboard, matching the Files-panel
  `.`-menu copy rows. On a shelved commit or a commit bookmark `y` shows the
  usual "not available" notice instead.
- **Compare branches (Branches panel)**: mark a branch with `m`, `m` on a second —
  the pair-op picker now offers *Compare A ↔ B*: the full tip-to-tip diff in the
  compare files view (full branch names in the title). `f` cycles an origin
  filter — all differences / only files A changed / only files B changed —
  computed from the merge base (`no common ancestor` disables it). TUI-only;
  `gg compare A B` already covers the CLI.
- **Import/apply a patch.** `gg apply [--am | --working] <path>` and a TUI
  command-palette **"Apply patch…"** entry (`ctrl+p`) import a patch file —
  the inverse of `gg commit export-patch` / the `.`-menu "Export commit as
  patch", and round-trips them. Working-tree mode (the default) lands the
  diff as *unstaged* changes for you to review/stage/commit; a hunk that
  doesn't apply cleanly falls back to a 3-way merge, leaving standard
  conflict markers + unmerged entries in the tree for the existing conflict
  process (`x`) to resolve — no new machinery. Recreate-commits mode
  (`--am`) replays a `git format-patch` mailbox as real commits, preserving
  author/date/message, and is atomic: any failure rolls back completely
  (`git am --abort`), nothing half-applied; it refuses a plain diff
  (`--am` needs a mailbox, `ErrNotMailbox`). In the TUI, a mailbox patch
  forks a working-tree/recreate-commits choice; the CLI always takes an
  explicit mode and never forks. `gg apply` exits 0 on a clean apply, 1 on
  failure or applied-with-conflicts (conflicts left in the tree, the
  `gg merge --on-conflict=keep` convention), 2 on a usage error.
- **Command palette (`ctrl+p`) gains six commands.** File history and File
  blame prompt for a path (typed relative, absolute, or `./`-prefixed —
  normalized to repo-relative) and open the existing history/blame view;
  Find launches the fuzzy file finder; Open repo prompts for a path
  (`~` expands to home) and switches to it after validating it's a real repo,
  with an inline error on failure. Git config explorer and Set up agent
  skills (using-gg) both move out of the Settings (`,`) menu into the
  palette — the agent-skills picker still opens through Settings internally
  (so its screens are unchanged) but now returns straight to the palette on
  `esc` instead of the Settings menu.
- **Review a marked commit range (AI).** With two (or more) commits ◉-marked
  in the Commits panel, the `.` menu offers **"Review marked range (AI)"** —
  it reviews exactly the same changes **"Compare selection"** would show
  (`older..newer` for two marks, `oldest^..newest` for three or more), so
  marking-then-reviewing and marking-then-comparing scope identically. A
  working-tree / staged mark in the selection hides the row (a review needs a
  commit-to-commit range). Routes through the same review lane as the other
  `.`-menu review entries.
- **Human-friendly review labels + date-foldered reports.** The blinking
  status indicator, the report-viewer title, and the report filename now show
  a readable label — a **branch name** for a branch review, the **commit
  title** (`<short-sha> <subject>`) for a commit review, the **range** you
  typed for `gg review <A..B>`, or **"working changes"** — instead of the raw
  hex SHA range. (The SHA range is still what's fed to the tool's `<range>`
  token; only the *display* changed. The branch-name → hex-SHA resolution that
  closed the earlier `<range>` command-injection is unaffected — the name is
  display-only and never executed.) Reports are now filed under a per-day
  folder: `<state>/gg/reviews/<repo-key>/<YYYY-MM-DD>/<HH-MM>-<label>.md`,
  keeping the archive browsable.
- **External tools (stage 3: AI review).** Three `.`-menu entries run a
  configured `review` agent headless and open its report in a new full-screen
  viewer: Commits panel **"Review this commit"** (the focused commit's own
  change, `<sha>^..<sha>`; a root commit reviews just itself), Branches panel
  **"Review branch `<name>`"** (range `<base>..<tip>`, base = merge-base with
  `main`, falling back to the branch's `@{upstream}`, then the tip's own
  change when neither exists), and Files panel **"Review working changes"**.
  Runs share the stage-2 capture-lane machinery: a numbered chooser when more
  than one `review` command is configured, first-run approval of the resolved
  command (remembered per repo), and an animated spinner while the agent
  works; a failed or empty run surfaces the error in the status line instead
  of opening an empty viewer. The report viewer is read-only and scrollable
  (`↑↓`/`pgup`/`pgdn`/`home`/`end`), supports `/` search, **`e`** opens the
  same report file in `$EDITOR`, and `esc` closes. Every report is also
  written durably to `<state>/gg/reviews/<repo-key>/<YYYY-MM-DD>/<HH-MM>-<label>.md`
  so it survives past the session — reports accumulate; there's no
  history-browser UI yet, but the files are on disk and reopenable. A new
  scriptable **`gg review [--tool <name>] [--working] [<rev>|<A..B>]`** CLI
  verb runs the same pipeline non-interactively: it prints the report to
  stdout and persists it to the same path. Flags must precede the positional
  (like `gg log -n`); a single-commit positional reviews that commit's own
  change, an `A..B` positional reviews the range, `--working` reviews
  uncommitted changes, and no positional reviews the current branch's work
  (the same base-resolution as the Branches-panel entry). Exits 0 on a
  produced report, 1 on tool failure/empty report/no configured review tool,
  2 on a usage error; drivable under `gg batch`. Catalog defaults ship for
  Claude Code (`/code-review <range>`, verified headless under `-p`) and
  Junie — a task-agent whose report comes back through the
  `$GG_MESSAGE_FILE` channel introduced in stage 2, since its own `--review`
  flag can't take a range and is instead pointed at the diff via a new
  `$GG_REVIEW_DIFF` file.
- **"Install a clipboard tool" notice.** The notification center (`!`) now
  warns when a local X11/Wayland session is present but no clipboard helper is
  installed — the case where copy actions fall back to an OSC 52 terminal
  escape that many terminals (and tmux without extra config) don't honour, so
  copies silently do nothing. The notice names the exact package to install
  (`xclip` for X11, `wl-clipboard` for Wayland) with per-distro commands, and
  self-clears on the next load once a tool is present. A headless/SSH session
  (where OSC 52 is the expected path) never triggers it.

### Fixed
- **Deleting a remote branch no longer flashes a `git log … unknown revision`
  error.** `git push --delete` removes the local remote-tracking ref
  immediately, but the Commits feed's next re-walk still listed that ref in
  its applied scope (the remote-branches list refreshes concurrently, so the
  `feedUpstreams` filter ran against a stale snapshot) — `git log` failed
  with exit 128 and the error hit the status line and `errors.log`, even
  though the delete itself succeeded. The feed walk now passes
  `--ignore-missing`, so a scope ref that vanished between scope application
  and the walk is skipped instead of failing; the same protects any ref
  deleted externally (e.g. `fetch --prune`) mid-session.
- **A shelved commit no longer errors in the shelf switcher's per-file actions.**
  Pressing `enter` (diff vs working tree) on a `G`-switcher entry created by
  "Shelf this commit" tried to read the entry's empty origin path as a file —
  the diff opened onto `error: read <repo>: is a directory`. The per-file keys
  (`enter` diff, `p` restore, `e` editor, `m` mark/compare, `c` vs bookmark)
  now explain they don't apply to a shelved commit (a frozen tar of the
  commit's changed files) and point at `[t]`, which copies it to a temp dir;
  `[x]` remove still works. Mirrors the commit-bookmark guard in the `g`
  switcher.
- **The branch pair-op popup opens full-size when a branch name is too long to
  fit.** Marking one branch and picking merge/rebase/interactive-rebase against
  another opens a picker whose rows spell out *both* branch names
  (`Merge <a> into <b>`) — the essential content. It was capped at the default
  popup width, so long names truncated to `Merge fix/… into feat/…`. The popup
  now opens maximized whenever its rows would be clipped at the default width,
  showing the full names; `ctrl+t` still toggles it and `z` still cycles
  wrap/scroll. (Groundwork — `autoMaxForContent` — for extending the same
  "open full-size when content is clipped" default to other maximizable popups.)
- **Decision/confirm popups no longer clip long text.** Every confirm and
  decision dialog (merge/rebase/pull/switch/checkout confirms, the SmartPull
  worktree fork, delete-branch/tag prompts, "export path exists", the
  post-create-hook approval, …) renders through one modal. It was the only
  popup with no width bound, so a long branch name — the essential thing you
  need to read to know what you're confirming — made the box wider than the
  terminal and the terminal clipped the edges. The modal now wraps its prompt
  and options to the terminal width (hard-wrapping a single unbreakable token so
  even a space-free name stays visible); short dialogs are unchanged. Reported
  when merging a branch with a very long, multi-author name into `main`.
- **Clipboard copy now works on a Wayland session inside tmux.** tmux does not
  propagate `WAYLAND_DISPLAY` into its environment, so gg skipped `wl-copy`
  (its `WAYLAND_DISPLAY`-gated Wayland tool) and fell back to an OSC 52 escape
  that didn't reach the clipboard. gg now recovers the display by probing
  `$XDG_RUNTIME_DIR` for the live `wayland-N` socket and runs `wl-copy` with it
  injected — mirroring why WSL detection reads the kernel osrelease rather than
  the tmux-stripped `$WSL_DISTRO_NAME`. (On an X11 session the fix is to install
  `xclip`/`xsel`; the new notice above surfaces that.)
- **`/`-filter navigation on the Commits panel is now O(1) per keypress at
  any feed size.** The filtered display index is memoized
  (`commitFilterMemo`) and rebuilt incrementally — typing narrows the cached
  matches, paging scans only the appended tail. Previously every keypress
  rescanned the whole feed ~15×: ~5.6s per arrow key at 600k commits (linux
  repo), now sub-millisecond.

### Added
- **External tools (stage 2: AI-generated commit messages).** `ctrl+g` in the
  commit popup (`c`/`C`) drafts a commit message from the staged diff using a
  configured `commit_message` agent, run **headless** (no terminal handover):
  the staged diff is written to two per-run context files — a labeled
  summary (`$GG_CONTEXT_FILE`: files changed, recent-commit style) and the
  full `git diff --cached` (`$GG_STAGED_DIFF`, truncated past a size cap with
  a note) — the agent's captured stdout is parsed into a subject + body pair
  (format-agnostic: plain text, Claude's `--output-format json` `.result`, or
  its `--json-schema` envelope), and the result fills the popup's editable
  title/description fields. Nothing commits automatically — review and
  `ctrl+s` as usual. The same gates as the conflict lane apply: a numbered
  chooser when more than one `commit_message` tool is configured, first-run
  approval of the resolved command (remembered per repo until the config
  text changes), and a confirm-replace prompt when the fields already hold
  text; `esc` cancels an in-flight run. Catalog defaults ship for Claude Code
  and Junie (`mode = "capture"`). A tool may return the message either on
  stdout (Claude's `--output-format json` `.result`) or by writing it to the
  file at `$GG_MESSAGE_FILE` — non-empty file content wins. That file channel
  is what makes Junie work: it is a task-agent whose stdout is only a
  `### Summary / ### Changes / ### Verification` work report, never the
  message, so it writes the commit message to `$GG_MESSAGE_FILE` and gg reads
  it back as a clean subject + body.
- **Fullscreen popups (`ctrl+t`).** `ctrl+t` now toggles ANY popup to a
  near-fullscreen bordered box — every switcher, picker, list, viewer, table,
  wizard, editor, and prompt — via one central handler on the popup layer
  stack. `ctrl+t` also fullscreens the focused panel. `esc` still closes a popup. It uses `ctrl+t` rather than bare
  `T` so it never collides with typing a capital T into a branch name, commit
  message, filter, or tag text. (`ctrl+shift+t` is intentionally not used —
  most terminals send the same control byte for both and can't distinguish
  them.)
- **External tools (stage 1: conflicts).** Run a configured agent or
  mergetool on a paused merge/rebase/cherry-pick/revert from the conflict
  window (`t`): repo-level agents (Claude Code, Junie) get a per-run temp
  context file (op/source/target header plus the conflicted paths,
  C-quoted against control-byte forgery) exposed as `<context-file>` and
  `GG_CONTEXT_FILE`, plus ten more `GG_*` env vars, and hand over the
  terminal; per-file tools (Meld) get the LOCAL/BASE/REMOTE/MERGED quartet
  and an after-run mark-resolved offer. Commands live in
  `[[tools.command]]` config blocks (global+repo lists concatenate, repo
  wins name collisions); catalog defaults are built from generation-time
  `<env:NAME>` tokens (rendered `${NAME}`/`%NAME%` per OS) and the context
  file/env channels only — no default template substitutes a raw prose
  value. Settings → "External tools" detects installed tools and writes
  editable defaults to the global config; the first run of each command
  shows it for approval (remembered per repo until the text changes). Each
  agent also ships an opt-in yolo variant — Claude via
  `--dangerously-skip-permissions`, Junie via `--brave` — shown unchecked
  in the wizard by default (first-run approval still applies).
- **Relocatable per-repo settings.** Per-repo settings can now live in a private
  machine-local file (`~/.config/gg/projects/<encoded-repo-path>/config.toml`)
  instead of the committed `.gg.toml`, so personal preferences on a shared repo
  are never committed. gg reads ONE active per-repo file — the private file when
  it exists, else the committed `.gg.toml` — layered over global
  (`defaults → global → active repo file`); per-repo Settings writes target the
  same active file. Settings → **"Repo settings location"** copies or moves the
  whole config between the two locations.
- **Smart prompt when checking out the current branch's remote.** `c`/`s` on
  the remote counterpart of the checked-out branch no longer dead-ends with
  "use pull to update it": a state-aware prompt offers "pull now" (only when
  the branch is actually behind its upstream), "check out as different
  name…" (the checkout-as popup with a free `-2/-3` suggestion), or cancel.
  The CLI's diverged `--as` hint now also fires for the current-branch
  refusal.
- **Resume a paused rebase/merge after external conflict resolution.** When a
  merge/rebase/cherry-pick/revert is paused and its conflicts were resolved
  outside gg, the next status refresh (`r`, background, watcher, or startup)
  shows a one-shot prompt — Continue / Abort / Not now — backed by the
  existing continue/abort ops. A persistent `⏸ <op> paused` status segment
  stays visible while the op is paused, and `x` now opens the conflict
  process even with zero conflicted files (straight into its continue/abort
  state). Detection is a stat-level probe (cached git dir → pure file
  stats), so a clean repo still pays zero extra git invocations.
- **Check out a remote branch under a different local name.** The Remotes
  `.`-menu gains "Check out <remote> as…" and "Switch to <remote> as…" (a name
  popup pre-filled with the branch name), and `gg checkout` gains `--as
  <local>`. When a same-name checkout refuses because the local branch has
  diverged, the TUI now offers "check out as different name…" with a free
  `-2/-3` suggestion instead of a dead-end error; the CLI prints a `--as` hint.
- **Branches panel: `enter` jumps to the branch tip, `ctrl+g` solos + jumps.**
  `enter` on a selected branch runs "Go to tip in commits": the Commits cursor
  lands on the branch's tip and the panel focuses. A tip that isn't in the
  loaded page no longer dead-ends — it falls back to the `ctrl+f` deep search
  (clears the `/` filter, pages history under the search budget, asks before
  scanning deeper, reports "not found in full history" on exhaustion); the
  `.`-menu row gained the same fallback. `ctrl+g` runs "Solo this branch"
  first (toggle semantics preserved — a second press un-solos) and finishes
  the tip jump once the scope reload lands. Both keys advertised in the
  footer (`[enter] tip`, `[ctrl+g] solo+tip`) and `?` help.
- **Space-mark & compare on the Commits panel.** `space` toggles the selected
  commit (or ◇ Working tree / ◇ Staged row) in the ◉ compare selection — the
  same set as `m`, capped at two marks — and the moment the second mark lands
  the two-commit comparison opens. With two already marked, space refuses with
  a hint. `esc` on the focused Commits panel clears ALL marks in one press
  (before it falls through to clearing highlight/filter). The `.` menu now
  reads "Unmark commit" / "Unmark all commits (N)" / "Unmark the marked
  commit", and re-opening a comparison already on screen keeps it instead of
  reloading.
- **`gg batch [--keep-going]`.** Runs a script of `gg` commands from stdin
  against ONE shared process (one repo discovery for the whole script) —
  much cheaper than spawning `gg` once per command when an agent is chaining
  several calls. One command per line; blank lines and `#` comments are
  skipped; a leading `gg ` token is tolerated; single/double quotes group
  words (`commit -m "two words"`) but there are no pipes, env vars, globs, or
  redirection — a batch script is not a shell. Each command's output is
  framed with a header naming its outcome, e.g.:
  ```
  #1 ok add new.txt
  #2 ok commit -m "batch commit"
  #3 !2 bogus
  ! unknown command "bogus"
  #done 2 ok, 1 failed
  ```
  (`#<idx> ok <cmdline>` or `#<idx> !<exit> <cmdline>`, stdout verbatim,
  stderr lines prefixed `! `). Batch stops at the first failure unless
  `--keep-going`; the `#done` trailer notes `(stopped)` when the stop
  skipped later lines (not when the failure was the last line).
  Sub-commands read an empty stdin, so anything needing a decision fails
  loud with its options instead of hanging — same non-interactive contract
  as a single `gg` run. Exit codes: 0 all ok, 1 any command failed, 2
  script/usage error (nothing framed). New internal seams: `runOne`
  (extracted from `cli.Run`'s dispatch, shared by both single-command and
  batch execution) and `tokenizeBatchLine` (the quote-aware line splitter).
  The e2e harness's `[[run]]` gained an optional `stdin` field (multi-line
  TOML string fed to the command's stdin; empty = prior no-stdin behavior)
  to exercise it end to end (`s79_cli_batch.toml`).
- **TUI: `T` fullscreen.** `T` fullscreens the focused panel (any left-column
  panel or Commits) to fill the whole terminal; `t` still maximizes to the
  left column only. `esc` or `T` restores the prior layout; `t` (while
  fullscreen) drops back to column-maximized. Tab switching while fullscreen
  transfers the pin to the newly shown tab. Deliberate jump-to-Commits actions
  (solo tag, go-to-tip, commits-touching-file) also transfer an active
  fullscreen pin to Commits instead of stranding focus. New predicates:
  `canFullMaximize()`/`fullMaxActive()`, new Model fields `fullMax`/`fullMaxed`.
- **Agent-facing CLI verbs: `gg log`, `gg diff`, `gg show`, `gg add` /
  `gg unstage`, `gg branch current` / `gg branch ls`, `gg worktree prune`.**
  A batch of terse, scriptable read/write commands aimed at AI agents driving
  `gg` non-interactively. `gg log [-n N] [<rev>|<A..B>]` prints one
  `<short-sha> <subject>` line per commit, newest first (default `-n 10`, rev
  defaults to `HEAD`; a range like `main..HEAD` passes through unchanged).
  `gg diff [--stat|--name-only] [--cached] [<rev>|<A..B>] [-- <paths>...]`
  diffs the working tree (default), the index (`--cached`), or a commit/range;
  plain invocation prints the full patch, `--stat` prints `path +A -D` lines
  plus an `N files +A -D` trailer (`path bin` for binaries), `--name-only`
  prints bare paths; paths must follow a `--` separator so they're never
  confused with a rev, and an empty diff prints nothing. `gg show <commit>
  [--patch] [-- <file>...]` prints a `<short-sha> <subject>` header followed
  by the terse stat block (default) or the full patch (`--patch`). `gg add
  (-A | <path>...)` / `gg unstage <path>...` stage (including untracked files
  via `-A`) or unstage paths — closing the long-standing hole where `gg`
  had no way to stage a brand-new file before `gg commit`. `gg branch
  current` prints just the branch name (HEAD's short sha when detached); `gg
  branch ls` lists local branches, `* ` marking HEAD and `↑a ↓b` when an
  upstream exists. `gg worktree prune` drops stale worktree administrative
  entries (`git worktree prune`). `gg commit`'s summary now names the commit
  it made: `✓ committed <short-sha> <subject>` (`amended ...` for
  `--amend`). New engine primitives `engine.Stage{All}` and
  `engine.PruneWorktrees`; new git verbs `LogLines`, `CommitLine`,
  `DiffNumstat`, `DiffPatch`, `ShowNumstat`, `ShowPatch`, `StageAll`,
  `PruneWorktrees`; new e2e scenarios `s77` (log/show) and `s78`
  (add→commit).
- **Git config explorer.** Settings (`,`) → "Git config explorer" opens a
  searchable, full-height view of every config key git knows (`git help -c`,
  ~870 keys) with columns key | local | global | default — unset scopes say
  `(unset)` explicitly. ~64 curated keys (`internal/gitconfdocs`) show git's
  real default plus a one-line description and edit in place: `l` sets local,
  `g` sets global, `u` unsets (choosing among set scopes); bools/enums get an
  option picker, strings/ints a text field. Writes run through the same
  `engine.SetGitConfig` op as the notification center (now with `Unset`);
  non-curated keys are read-only. `/` filters as you type, `z` cycles display
  modes.
- **Notification center.** On repo load gg runs cheap health checks; findings
  show as a blinking red `! N notice` status segment and a **`!`** dialog.
  First check: a big repo (packs ≥ 100 MB) with no commit-graph file and
  `fetch.writeCommitGraph` unset gets "Commit browsing can be ~10× faster in
  this repo" with one-keystroke fixes — *Write commit-graph now + keep it
  fresh* (runs `git commit-graph write --reachable`, then sets
  `fetch.writeCommitGraph=true` locally), *Enable auto-refresh only*, *Not
  now* (asks again next load), or *Never for this repo* (persisted in
  `<state>/gg/prompts.toml`). Settings gains a **"Commit-graph"** row showing
  the same state with the same one-key fix. New engine ops
  `WriteCommitGraph` + `SetGitConfig` back it (the generic config write that
  stage 3's explorer will reuse).
- **Related-option prompts.** Flipping a Settings option can now ask one
  follow-up about a related option: turning "Show graph" off offers to set
  Commit sort to `plain` (ordering only matters for graph lanes — plain is
  much faster on big repos); turning it back on offers `date-order` back.
  Options are Yes / Not now / **No — don't ask again**; the last is persisted
  machine-globally in `<state>/gg/prompts.toml` (named in the popup; remove
  an id from its array — or delete the file — to bring prompts back). The
  registry is generic (`internal/tui/related_prompts.go`); the new
  `internal/promptstate` store also carries per-repo notice dismissals for
  the upcoming notification center.
- **`[ui] show_graph` — persistent Commits render mode.** A per-repo setting
  (Settings `,` → "Show graph") choosing how the Commits panel renders on
  startup: `on` (default when unset; the lane graph) or `off` (the flat
  `●`-gutter list, exactly what the `.` menu's "Show as list" shows). The
  Settings toggle applies immediately and persists the choice to the repo's
  `.gg.toml`; any explicitly set value is remembered. A string key (not a
  bool) on purpose: the overlay's zero-is-unset rule would make a bool's
  `false` unwritable over a global `true`, so `"off"`/`"on"` keep the repo
  layer able to override in both directions. The `.` menu toggle stays
  session-only. New `config.SetShowGraph` writer (eighth runtime writer).
- **Export a commit — or a single file's change within a commit — as a git
  patch.** The Commits panel `.` menu offers **"Export commit as patch"**
  (hidden for merge commits); drilling into a commit's file and opening its
  diff, the diff view's `.` menu offers **"Export this file's diff as
  patch"** (only for a commit-vs-parent diff — not working-tree or compare
  diffs). Both open an editable single-line full-path popup pre-filled with
  `<parent-of-repo>/<shortsha>.patch` (file: `<shortsha>-<basename>.patch`);
  `enter` writes, `esc` cancels. The patch is `git format-patch -1 --binary
  --stdout` output — mailbox format, `git am`-able, carrying the commit's
  author/date/message (`--binary` keeps binary changes appliable). **Merge
  commits are refused**: `git format-patch -1` on a merge doesn't error, it
  silently emits a *different* commit's patch, so gg checks the parent count
  up front and blocks it instead. The default destination is the parent
  directory of the repo root (e.g. `/a/x/repo` → `/a/x`), anchored on the
  main worktree even from a linked one. Also scriptable from the CLI: `gg
  commit export-patch <sha> [--out <path>] [--force] [-- <file>]` — omit
  `-- <file>` for the whole commit, add it to scope to one file; `--out`
  overrides the default path; `--force` overwrites an existing target
  (otherwise it refuses, exit 2). New engine primitive: `engine.ExportFile`
  — the file-grained sibling of `WriteFile`, and the second op (after
  `ExportToDir`) that writes outside the working tree.
- **`gg version`** (also `gg --version` / `gg -v`) prints the build identifier
  — version, commit, and platform — from `internal/buildinfo` and exits. It is
  intercepted in `cmd/gg` before any repo is opened, so it works from anywhere,
  including outside a git repository.

### Fixed
- **Wrap mode (`z`) made cursor movement O(feed) per keystroke.** With the
  Commits panel in wrap display mode on a deeply paged feed (a few thousand
  commits loaded), every frame rebuilt, decorated, and ANSI-wrapped *every*
  loaded row just to place the window — ≈47ms per keystroke at 5k commits,
  ≈84ms at 10k, so movement crawled and key-repeat built a backlog. The
  "wrap needs every row for exact windowing" assumption was false: every row
  occupies at least one display line, so an h-line window can never show rows
  more than h away from the anchor, and slicing to `[anchor-h, anchor+h]`
  before wrapping is output-identical (pinned by an equivalence test against
  the full layout for every anchor). All four wrap fallbacks — `renderWindow`,
  `renderPanel`, `commitBody`, `panelViewWindowed`, plus the files view's
  copy of the gate — now window before building, making wrap-mode frames
  ~flat in feed size (≈1.8ms at 10k commits, same as cutoff).
- **`gg status` printed a blank status pair for untracked files instead of
  git's `??`.** `ParseStatusV2` left `Staged`/`Unstaged` zero-valued for the
  untracked branch of the porcelain-v2 parse, which `cmdStatus`'s
  '.'-and-zero-are-blank rule then rendered as two spaces; the untracked
  branch now sets `?`/`?` so the CLI output matches `git status`. (The
  ignored branch stays zero-valued: `gg` never runs `git status --ignored`,
  and setting `!` there would double-count in `model.Counts()`.)
- **Solo view painted the previous scope's lane graph.** Soloing a branch
  (Branches `.` → "Solo this branch") reloaded the commit rows but could keep
  the lanes laid for the earlier all-branches walk, drawing phantom forks
  through what is actually linear history. The incremental graph fast path
  (built for paging appends) keys on the first commit's hash and the row
  count, so a scope switch that keeps the same newest commit — soloing the
  checked-out branch whose own tip is the newest commit — looked like a no-op.
  Every path that *replaces* the commit rows (scope reload, feed re-read, full
  load) now discards the incremental lane fold and re-lays from scratch;
  paging keeps the O(new commits) append.
  - **A paste/restore destination could escape the working tree.**
    `WriteWorktreeFile` (backing `gg bookmark paste`, `gg shelf restore`, and
    the TUI paste text fields) resolved its destination with `filepath.Join`,
    whose `Clean` collapses `../` upward instead of rejecting it — a crafted
    destination wrote (or read, via `ReadWorktreeFile`) outside the repo. Both
    now reject any path that resolves outside the working tree; a `../` that
    still lands inside stays legal.
  - **Three domain reads ran outside the repo gate.** `Conflict` (hit on every
    TUI status refresh) probed `MERGE_HEAD`/rebase state files that a
    concurrent tree-writing op actively mutates, and
    `BookmarkAdd`/`BookmarkBytes` resolved blobs unguarded. All three now run
    under the same Read reservation (+ singleflight + failure seam) as every
    other domain read; a clean status still skips the gate entirely. The
    layering is now also enforced by a new archtest table
    (`TestLayeringDAG`) covering the whole package DAG, not just the
    frontend→git edges.
  - **A cancelled CLI operation stayed wedged on an interactive decision
    prompt.** `cliDecider` ignored its context while blocking on stdin,
    holding the repo-gate reservation until the user typed; the prompt read
    now unblocks on ctx cancellation (mirroring the TUI decider).
  - **The initial TUI session duplicated `domain`'s runner wiring inline in
    `cmd/gg`.** It now goes through `domain.OpenTUIWithRing`, so the
    LimitRunner/ssh-BatchMode stack is built in exactly one place for both
    startup and the repo switcher's reRoot.
- **After switching repos (`R`), per-repo Settings writes landed in the
  previous repo's `.gg.toml`.** The repo switch reloads through the legacy
  load path, which updated the in-memory config but never rebound the
  Settings write target (`repoConfigPath`) — only app startup set it. Every
  per-repo write after a switch ("Show graph", "Commit sort", "Refresh
  rates", file-watch toggles, the worktree post-create hook editor) therefore
  edited the repo you came FROM. The load result now carries the new repo's
  `.gg.toml` path and rebinds the target alongside the config.
- **Holding `End` (or `PgDn` / `j`) on the Commits panel kept loading pages
  long after the key was released.** Root cause (profiled at 100k loaded
  commits): every keystroke's frame cost O(feed) — `commitIdentWidth` ran a
  `lipgloss.Width` scan over all loaded commits per frame, `displayIndices`
  refilled an n-int identity index per call, and each landed page re-laid the
  whole commit graph. A frame took ~160 ms at 100k, ~5× slower than terminal
  key auto-repeat, so held keys piled up in the tty and the backlog kept
  pulling pages after release. Fixed by making the whole paging cycle
  O(page)/O(visible): the commit-graph lane fold is now incremental
  (`commitgraph.Layer` preserves open-lane state so paging appends rows
  instead of re-laying history), and the ident width + identity display-index
  are cached at the `rebuildCommitGraph` chokepoint (same pattern as the
  Files-panel `filesIdx` fix), invalidated on branches/scope changes. A frame
  at 100k commits now renders in ~1.9 ms (was 160 ms) and stays flat as the
  feed grows, so loading tracks the held key and stops on release. The load
  dispatch also gained a synchronous `commitsLoading` guard closing the
  back-to-back double-dispatch race (End/PgDn/`j`/`k`, `ctrl+l`, mouse wheel).
- **The full-text reveal (the yellow highlight) for a truncated selected row is
  now sized and anchored to the text instead of running edge-to-edge with stray
  blank padding (the "odd effect").** `revealLine` (`internal/tui/tooltip.go`) was
  rewritten to a clear geometry: the strip is the text plus a small blank margin
  on each side (never flush against the text it overflows onto), floored at the
  panel's inner width so a short reveal still covers the selected-row highlight.
  It anchors where the original text sits — a right-hand Commits reveal pins its
  right edge where the text ends and grows left; a left-panel/files-tree reveal
  pins its left edge where the text starts and grows right — and never exceeds the
  viewport. Only a subject wider than the whole viewport is clipped: it then fills
  the full width and is marked with `…` at the edge (no margin, since nothing shows
  underneath).
- **Pressing `l` or `enter` on the "Working tree" or "Staged" pseudo-commit
  row (Commits panel) opened the files view with a "compare: DiffTreeFiles:
  unsupported endpoint pair" error, and the view then wedged — only `esc`
  could close it (`up`/`down`/`j`/`k` were silent no-ops on the 1-line
  error popup).** `wipEndpoints` (`internal/tui/wip_rows.go`) built the
  compare-endpoint pair backwards: `DiffTreeFiles` only implements the four
  *older → newer* pairs (documented left = older, right = newer), but every
  WIP-row branch returned *newer, older*, which matches none of them and
  always errors. Fixed by swapping the return order in all three branches;
  the pre-existing `wip_rows_diff_test.go` assertions had encoded the same
  reversed order (introduced together with the WIP-row `l`/`enter` routing
  in the same commit) and are corrected alongside the fix.
- **Creating a tag (or anything else typed/pasted into a text field) could
  crash with a cryptic `fork/exec ...git.exe: invalid argument` on Windows.**
  Pasting into a Windows console can synthesize a stray NUL (U+0000) key
  event at the end of the paste burst; nothing filtered it out of the field,
  so it survived into the tag name/message and reached `git tag`'s argv
  unfiltered (`internal/git/mutate.go`). Go's Windows exec layer rejects any
  argv item containing a NUL with `syscall.EINVAL`, which surfaces as that
  opaque error — reproduced via copy-pasting a (correctly-copied, post the
  clip.exe fix below) tag name into the create-tag popup. `textfield.insert`
  now drops NUL runes at the field's own input boundary; no legitimate
  keystroke or paste ever needs one.
- **Copying a short value (tag name, branch name) on WSL no longer pastes as
  CJK mojibake.** `clip.exe` guesses whether stdin is already UTF-16 using a
  length-sensitive heuristic, and misdetects short pure-ASCII payloads like a
  git tag name (`v0.1.9`) as UTF-16, storing them verbatim — pasted back, each
  ASCII byte pair reads as one CJK-range UTF-16 code unit. A 40-char SHA
  carries enough signal to be detected correctly, which is why only short
  copies showed the bug. `internal/clipboard` now encodes stdin to UTF-16LE
  explicitly for `clip.exe`/`clip`, removing the ambiguity the heuristic acts
  on; every other native command (`pbcopy`, `wl-copy`, `xclip`, `xsel`)
  is unaffected.
- **Scrolling / switching panels no longer lags for seconds on a repo with a
  huge untracked set.** Every keystroke rebuilt the Files/Staged panel's row
  strings and membership indices from scratch — several times over, since
  `displayIndices` (and everything through it: `panelLen`, the labels, the mark
  overlays, the mouse hit-test) rescanned all of `status.Files` on each call. On
  a 40k-file tree a single arrow key did millions of allocations. Now the
  Files/Staged membership split is derived **once when the status is written**
  (`withStatus`) and returned in O(1); the render builds and elides only the
  visible window's rows; and the per-frame `[]winRow` buffer is sized to the
  visible window instead of the full row count (it embeds a `lipgloss.Style`, so
  a full-length allocation zeroed megabytes per frame). CPU during a fast scroll
  of the 40k-file panel dropped ~3× and the row work is now O(visible).
- **The whole UI no longer burns CPU (and eventually freezes) on a repo with a
  huge untracked or commit set.** `renderWindow` — the shared list/panel window
  primitive behind every panel and popup — used to build a display line for
  **every** row on **every** frame before discarding all but the visible ~dozen.
  Combined with gg's perpetual 1-second heartbeat (which re-renders the whole UI
  even when idle), a 40k-file/36k-commit repo sat pegged at ~20 % CPU with heavy
  GC churn and locked up under any extra event traffic. In the single-line
  display modes (cutoff/scroll) each row is exactly one line, so the window is
  now sliced to the visible rows **before** any per-row work — O(visible) instead
  of O(total). Idle CPU on the TypeScript repo dropped ~20 % → ~6 %. Wrap mode
  (multi-line rows) keeps the full pass.
- **The Files/Staged panels no longer freeze the UI on a repo with a huge
  untracked set** (e.g. a 40k-file `graphify-out/` directory). The left-panel
  render only builds and elides the rows the window will actually show
  (`[start,end)` around the selection) instead of middle-eliding **every** file
  on **every** frame. Because each long path hit an `O(len²)` width-eliding
  loop, a 40k-file panel cost ~1.5 s per frame — and Bubble Tea re-renders on
  every message (startup source fan-out, spinner ticks, keystrokes), so the
  render queue never drained and the UI locked up. Post-fix the same panel
  renders in ~40 ms (a ~35× drop; per-row allocations fall 174 → ~1). Wrap mode
  still builds every row so its multi-line windowing stays exact.

### Changed
- **The Commits-panel tip markers are now arrows: `↓` for a local branch's tip
  and `↑` for its tracked-remote tip** (previously `■` and `▲`). A commit that is
  both shows `↓↑`. The Tags panel's separate `▲` "pushed to remote" indicator is
  unchanged. Both glyphs still occupy one terminal cell, so the fixed 3-cell
  marker layout is unchanged.

### Added
- **Name a commit when shelving or bookmarking it.** "Shelf this commit" and
  "Bookmark this commit" (on both the Commits and Reflog panels' `.` menu) now
  open a one-line name popup pre-filled with the commit's subject before
  creating the entry: edit the text, press `ctrl+s` to insert the commit's
  short sha at the cursor, `enter` to create with that name, or `esc` to
  cancel. An empty name falls back to the commit subject for a bookmark
  (matching the previous behavior); for a shelf entry it just leaves the label
  unset. The name is display-only — captured once at creation time, not part
  of the entry's identity, and not editable afterward. Named entries show
  ` — <name>` in `gg shelf list` and in the shelf (`G`) quick-switcher
  (mirroring how the bookmark switcher already showed its label). From the
  CLI: `gg shelf commit --name <name> <sha>`.
- **Shelf a commit, and copy shelf/bookmark items (including commits) to a
  temp dir outside the repo.** Two additions to the shelf:
  - **Shelf this commit** — the Commits and Reflog panels' `.` menu now offers
    **"Shelf this commit"** alongside "Bookmark this commit": it freezes the
    selected commit's **changed files** (content only, via `git archive`, no
    message/author) as one durable shelf entry (`ShelfKind = Commit`), capped
    at 200MiB. Because the content is stored (not just a commit reference),
    it survives `git gc` and history rewrites the same way a file shelf entry
    survives deletion of its source. `gg shelf commit <sha>` does the same
    from the CLI, printing the new entry's id.
  - **`[t]` Copy to temp dir** — the shelf (`G`) and bookmark (`g`)
    quick-switchers gain a `[t]` action that copies the highlighted entry's
    files to a fixed sibling directory next to the repo: `<repo>.tmp/` (e.g.
    `/a/x/repo` → `/a/x/repo.tmp`), anchored on the **main** worktree even
    when run from a linked one. Each entry type gets its own subdirectory
    name — `commit-<7-char-sha>` for a shelved or bookmarked commit, the
    entry's id for a shelf file, `bookmark-<label-or-id>` for a bookmarked
    file — and the destination is shown in an editable popup before writing
    (prefilled, but you can change it). Writing outside the worktree is new
    territory for gg's engine (`engine.ExportToDir`, the first op that writes
    outside the working tree); an existing target directory prompts
    overwrite/cancel. `[t]` works the same for a commit bookmark (exports its
    changed-files tree) as for a file bookmark. Also available from the CLI:
    `gg shelf export [--dir <path>] [--force] <entry-id>` (default target
    `<repo>.tmp/<name>` when `--dir` is omitted).
- **Commit sort order (`[ui] commit_sort`)**: choose how the Commits panel and its graph are ordered — `date-order` (the new default; `git --date-order`, a global topological sort so branch **forks always render correctly**) or `plain` (git's lazy newest-first order, much faster on very large repos but the graph can draw a disconnected lane stub when commit dates disagree with topology, e.g. right after a squash). Cycle it live from Settings (`,` → "Commit sort"); it re-walks the feed immediately and saves the choice **per-repo** to `.gg.toml` (so a huge monorepo can opt down to `plain`). Missing key ⇒ `date-order`. `GG_COMMIT_PAGER` still overrides. Fixes the case where a squashed branch's graph looked like it never forked from its base.
- **Reset a diverged branch to the remote tip, discarding local work.** When a
  pull of the current branch can't fast-forward, the divergence prompt now offers
  a **`reset`** choice alongside `rebase`/`merge`/`abort`: it hard-resets the
  branch to the fetched remote tip, throwing away local commits and uncommitted
  changes (the `--ff-only` pull leaves no in-progress merge, so no abort is
  needed first). The same is available non-interactively as
  `gg pull --on-conflict=reset`. Additionally, the Remotes-tab `.` menu now offers
  **"Reset current (<branch>) to <remote> tip"** when the selected remote branch
  is the counterpart of the checked-out branch — a one-step way to snap your local
  branch onto its origin tip. It **always asks for confirmation first**, even when
  slow-op confirms are disabled (`[ui] disable_slow_op_confirm`), since it is a
  one-click hard reset. (git `reset` only moves HEAD's branch, so the action is
  hidden when the remote's local branch isn't the one checked out.)
- **Post-worktree-create hook**: configure a per-repo shell script (`[worktree] post_create_hook`) that runs inside a newly created worktree — e.g. to copy gitignored files (`.env`, local config) from the main checkout. Available for both the TUI and `gg worktree add`. Edit it in Settings (`,` → "Worktree post-create hook", a wide multi-line editor). **The hook requires approval before it runs** — because `.gg.toml` travels on clone, gg never runs a clone-borne script silently. In the TUI a modal shows the script and asks run/skip; the `[h]` toggle in the create-worktree popup is a pre-skip that suppresses even the prompt. On the CLI: `--hook` runs without prompting, `--no-hook` skips, otherwise gg prompts interactively and skips when stdin is not a terminal. The script runs with `cwd` = the new worktree and env `GG_MAIN_WORKTREE` / `GG_WORKTREE_PATH` / `GG_BRANCH` / `GG_REPO`; output streams into the busy log, and a hook failure is reported without rolling back the worktree.
- **`N` / `P` step to the next / previous file from the diff boundary.** In the
  diff view (opened from the files tree, the Status panel, or the Staged panel),
  sitting on the **last** change now shows a proactive bottom-left cue
  `▸ nn → top · NN → next file`; pressing `N` twice steps to the next file in the
  list (the first press primes, mirroring the existing `n`/`p` wrap double-press).
  On the **first** change the cue reads `▸ pp → bottom · PP → prev file` and `PP`
  steps to the previous file. `N`/`P` are boundary-gated (inert on any other
  change) and share the same prime and arrival notice as `Home`/`End`
  file-stepping. A single-change file offers both steps; a picker/bookmark
  compare (no source list) advertises only the wrap.
- **`enter` on a commit drills into its files (and focuses the tree).** On the
  Commits panel, pressing `enter` on a commit now opens the changed-files view
  *and* moves focus to the file tree — `l` followed by switching to the tree, in
  one keystroke. `l` is unchanged (it opens the same view on the commit-list
  side, where ↑/↓ keeps reloading the tree as you move). A WIP pseudo-row
  (◇ Working tree / ◇ Staged) opens its node-vs-parent compare and likewise
  lands on the tree. With the files view already open on the commit-list side,
  `enter` drills the rest of the way in — it moves focus to the file tree.
- **`i` shows a commit's message even while its files view is open.** Pressing
  `i` with the files view open now opens the same scrollable commit-message
  popup as `i` on the Commits panel; the popup layers over the tree and `esc`
  returns to it. Only meaningful for a real commit files view — it is inert for
  a stash or compare view (no single commit behind them).
- **Clickable left-column tabs.** A left-click on a tab name in any left-column
  slot header now switches to that tab (and focuses it) — the same three slots
  `ctrl+←/→` cycles: the top **Branches / Remotes / Worktrees** slot (the
  single-letter `B`/`R`/`W` markers are clickable too), the middle **Files /
  Tags** box, and the bottom **Staged / Reflog** box. Mouse and keyboard share
  one activation path, so a maximized column re-pins to the clicked tab exactly
  as it does when cycled. Clicks off the tab names (a data row, the sort/filter
  decoration) keep their previous focus/select behaviour. The header string and
  the click hit-test derive from one shared tab-segment list, so they cannot
  drift.
- **`P` offers to push an unpushed branch-tip tag with the branch.** When the
  branch's tip commit has one or more local tags not on the remote, `P` first
  runs a fresh `git ls-remote --tags` with a **5-second timeout** to check
  which are missing; if the check times out or fails the tag check is skipped
  and the branch pushes immediately (P never hangs). If unpushed tip tags are
  found, a modal prompts: *Push branch + tags* (default) / *Push branch only* /
  *Cancel*. Choosing *Push branch + tags* pushes the branch first (keeping the
  existing rejected-push recovery — rebase/force/abort), then chains one
  `git push origin refs/tags/…` call for all the tags in a single invocation;
  on success the `▲` tag-pushed-state markers update immediately (optimistic).
  Only the **tip commit's** tags are considered; tags further back in history
  are unaffected.
- **Commits-panel ref decorations (tags + multi-tip group).** The Commits panel
  now renders a `git log --decorate`-style decoration group **before the subject**:
  extra local-branch tips appear in default foreground, and tags appear as
  `⊙<name>` in **yellow** (color 220), including on non-tip lineage rows where the
  tag actually lives. When ≥2 local branches tip a commit the `■` marker gains a
  **superscript count badge** (`■²`, `■³`, … `■⁺` for ≥10); the badge is dropped
  when both `■` and `▲` are shown (no room). When the full group would leave too
  little room for the subject it collapses to `(+N)` where N = extras + tags. Tags
  are now searchable via the Commits `/` filter and `@` highlight. The old
  after-subject `‹name›` pills are removed; all ref info is now in the
  before-subject group and the marker badge. *v1 note: remote-tracking refs still
  appear via `▲` only, not inside the group; in wrap mode the group still collapses
  by panel width.*
- **File-watch auto-refresh (Phase D):** worktrees, reflog, branches, and remotes
  panels refresh the moment their `.git` files change (fsnotify) instead of on a
  timer. Toggle per source with `w` in Settings → Refresh rates. Disabled
  automatically on WSL2 `/mnt` (9p) mounts, where the source falls back to
  interval polling. New `internal/gitwatch` package (recursive ref-tree watching
  for branches/remotes); new `[refresh] *_watch` keys. The Refresh-rates editor
  has a labelled **file-watch** column with a `[x]`/`[ ]` checkbox on watch-capable
  rows (toggle with `space` or `w`). A ref change refreshes its dependent panels,
  not just the watched one (`watchAffectedSources`): a branch/remote change also
  reloads the commit feed (Commits panel `%D` decorations + ■/▲ tip markers); a
  remote change also reloads branches (Upstream/Ahead/Behind); a worktree change
  also reloads branches (new branch + worktree-path) and the feed.
- **Auto remote-tag refresh on tag-list changes.** The `▲` tag-pushed-state
  indicator now auto-refreshes **by default** whenever the Tags panel's contents
  change: once on app load (when the tag list first populates) and again after any
  tag add, remove, push, or delete-from-remote (the operation reloads the tag
  list, which re-enqueues the remote lookup). The refresh uses the same silent
  single-lane background machinery as the opt-in `[refresh] remote_tags` timer.
  It is **independent of the `[refresh] enabled` master switch** — the auto-trigger
  is always active unless explicitly disabled. To disable:
  - **Settings (`,`) → "Auto remote-tag refresh"** — toggles live and persists to
    the global config; the label shows the current state.
  - `[refresh] disable_remote_tags_auto = true` in `.gg.toml` — raw config key;
    a repo can disable it independently of the global setting.
- **Tag pushed-state indicator (`▲`).** Tags that exist on the default remote
  (origin if configured, else the first configured remote) now show a trailing
  `▲` in the Tags panel, mirroring the Commits-panel convention (`■`/`▲` for
  local/remote branch tips). A tag that is local-only — **or that has not been
  checked yet this session** — renders no marker; the two are deliberately
  indistinguishable (no false "local-only" claim before a lookup runs). Two
  opt-in triggers share one lookup command (`git ls-remote --tags`):
  - **Tags `.`-menu action "Refresh remote status"** — a one-shot lookup that
    annotates every visible tag; manual network/auth errors surface on the
    status line.
  - **`[refresh] remote_tags`** (seconds, default `0` = off) — runs the same
    lookup silently in the existing single-lane background scheduler, exactly
    like `[refresh] fetch`; offline/auth failures are discarded silently and
    never written to `errors.log`.
  After a successful **Push tag** the tag immediately gains `▲`; after a
  successful **Delete tag from remote** it loses it (optimistic updates).
  Comparison is by tag name (v1; no hash-mismatch detection). No new CLI
  command.
- `gg config populate (--repo | --global)` — tops up an existing config file
  with every supported setting not yet present, added as commented `[populated]`
  lines; never touches existing overrides; idempotent. Complements
  `gg config init`.
- **Refresh rates editor (Phase C rework).** Background auto-refresh now runs on
  fixed, user-set per-source intervals (floored at `[refresh] min_seconds`,
  default 10) over the single-lane queue — the adaptive engine
  (`disable_adaptive`/`max_read_seconds`/`backoff_factor`) is removed. Settings →
  "Refresh rates" is now an inline editor: select a source, press enter, type the
  seconds (0 = off); it writes `[refresh] <source>` to the repo `.gg.toml`. Read
  durations are still measured and shown there as stats.
- **Background auto-refresh (Phase B).** The TUI can now silently refresh any
  data source in the background on a configurable per-source timer. Everything
  is **off by default** — opt in via the new `[refresh]` config section.
  `[refresh] enabled` (default `false`) is the master switch; each source has
  its own interval in seconds (`status`, `branches`, `remotes`, `worktrees`,
  `tags`, `reflog`, `feed`; all default 0 = that source stays manual-only).
  `[refresh] fetch` (default 0) runs a quiet `git fetch` in the background on
  its own timer, refreshing remote branches on success and silently swallowing
  any network/auth error. Background reads are fully **silent** — no spinner,
  no status-line change, no cursor/selection disturbance (selections survive via
  identity-based reconciliation from Phase A). Auto-refresh is **suppressed**
  while an operation is running, a popup/modal/overlay is open, or a
  filter/search is being typed. A **user operation preempts** any in-flight
  background read: `startOp` cancels the background context so the git
  concurrency slots are freed immediately (enabled by fixing `LimitRunner` to
  honour the context while acquiring the semaphore — bug #4). Background fetch
  runs off the foreground op slot so it cannot block an interactive op. The
  master switch can also be toggled live from **Settings (`,`)** — the choice
  is persisted to `[refresh] enabled` in the global config file so it survives
  restarts. Phase C (background-refresh config editor) followed.
- **Per-source async refresh (Phase A).** The TUI now reloads data
  source-by-source rather than all-at-once: status, branches, remote branches,
  tags, reflog, worktrees, commit feed, and identity each load independently
  via their existing `domain` query and emit a `dataAvailableMsg` when ready.
  After an action, only the sources that operation touched are re-fetched — a
  commit refreshes only status and the feed; a push refreshes only remote
  branches. Unmapped operations default to refreshing all sources (safe
  fallback; never a correctness regression). Manual `r` and startup fan out all
  sources in parallel with per-panel ⏳ spinners indicating which panels are
  still loading. Repo-switch (`reRoot`) and the conflict-process flow still use
  the previous monolithic load; porting those is future work. This is the
  foundation for Phase B (silent background auto-refresh on per-source timers)
  and Phase C (per-source interval config and stats editor).
- **Session error log.** Every git operation that fails (any operation or read
  query that returns an error to a frontend) is now recorded to an always-on
  `errors.log` in the gg state dir (beside `operations.log`), and a new
  **Settings (`,`) → "Session errors"** entry shows the current session's
  failures in a read-only viewer. Control-flow probes that exit non-zero by
  design (e.g. `git merge-base --is-ancestor`) and user cancellations are not
  recorded — only genuine failures.
- **Push a selected branch.** The `.` menu on the Branches panel now offers
  **Push \<branch\>**, which pushes the highlighted branch and sets its upstream
  (`git push -u origin <branch>`) — for any local branch, current or not,
  including one that was never pushed before, without first checking it out. The
  CLI gains the matching `gg push [<branch>]` positional. Previously the only
  push was the `P` key, which always pushed the checked-out branch, so a
  highlighted non-current branch could not be pushed. If the push is rejected
  because the remote moved ahead, a non-current branch offers only force-push or
  abort (rebasing would rewrite the wrong branch); the checked-out branch keeps
  the full rebase / force / abort recovery.
- **Branch prefixes.** A writable two-scope (global + per-repo) registry of
  reusable, templated branch-name skeletons. Press `ctrl+p` in the create-branch
  (`b`/`B`) popup, or `p` in the create-worktree popup, to pick one; interactive
  `<user:…>` labels are collected, the template is resolved, and the result seeds
  the branch name for you to complete. Prefixes accept the usual gg tokens
  (`<user:LABEL>`, `<seq:NAME:N>`, `<date:…>`, `<parent-branch>`, `<repo>`,
  `<random-*>`; `<branch>` is rejected). Manage them in Settings (`,`) → Branch
  prefixes, or via `gg prefix ls | add [--global] <value> | rm [--global] <value>`.
- **Copy to working dir.** The `.` menu on a focused non-working file (a stash
  file, an old commit's file, or a staged file) now offers **Copy to working
  dir**, which writes that file's content into the working tree at its own path
  (with an overwrite prompt if a differing working file already exists). It is
  the write-sibling of **Compare against working dir**.
- **Confirm slow operations.** The TUI now asks a yes/no confirmation (default
  **No**; `y`/`n`/`esc`) before slow working-tree operations — switch, remote
  checkout, pull, merge, rebase, fast-forward, and reset. On by default; opt out
  with `[ui] disable_slow_op_confirm = true`.
- **Smart push recovery.** When a plain push is rejected because the remote has
  moved ahead, gg no longer dead-ends on an error: from the single push action
  it offers **rebase onto the remote and push**, **force-push** (routing through
  the existing force-with-lease / force confirm), or **abort**. In the CLI,
  `gg push --on-reject=rebase|force|force-with-lease|abort` drives the same
  recovery; with the flag unset a rejected push fails fast (non-interactive) or
  prompts (interactive), so a script never silently no-ops.
- **Soft reload.** Pressing `r` no longer blanks the screen on large repos: the
  panels stay visible (showing the previous data) with a ⏳ in each panel title
  and a `reloading…` status line until the fresh data swaps in. Repo switches and
  initial startup keep the brief `loading…` screen. While a reload (or a repo
  switch) is already in flight, `r` is inert and its footer hint is hidden, so a
  second `r` can't restart the walk or flash the outgoing repo's stale panels.
- **Drop multiple selected commits at once.** With 2+ commits in the Commits
  panel's `◉` compare selection, the `.` menu now offers **Drop N selected
  commits** — deleting them all in a single interactive rebase. Unlike squash
  there is no adjacency requirement; non-contiguous commits can be dropped and
  the gaps are preserved. (The existing single-cursor **Drop commit** is
  unchanged.) Working-tree / staged rows and off-branch selections are refused;
  conflicts pause for `git rebase --continue`.
- **Busy line shows elapsed time.** While an operation runs, the status line's
  `⏳` indicator now counts up (`⏳ creating worktree… 2m14s`), driven by a
  once-a-second heartbeat. A long op on a huge repo — e.g. a 20GB `git worktree
  add` checkout that emits no progress — visibly advances instead of looking
  frozen.
- **Operation debug log.** Optional diagnostic log that mirrors every operation
  and git invocation (redacted) as JSON lines to `operations.log` in the gg
  state dir, leaving a trace of a hung or slow op. Toggle it live from the `,`
  Settings menu (which shows the on/off state and the log's full path); the
  choice persists to the global config's `[debug] log_operations`, so it also
  survives restarts. Off by default.
- **Files panel ignores line-ending-only changes.** A tracked file whose only
  unstaged difference is its line endings (CRLF↔LF) — common on Windows/WSL — no
  longer shows up as modified in the Files panel or its count badge. Detection
  uses `git diff --ignore-cr-at-eol` (one extra diff, only when there are
  modified files, scoped to just those paths); a file's staged change, if any,
  is preserved. Set `[ui] show_eol_only_changes = true` to surface them again
  (e.g. when you are deliberately renormalizing endings). The scriptable
  `gg status` is unaffected — it stays faithful to `git status`.

### Fixed
- **The Reflog panel no longer shows a literal `(%gr)` after every entry.** The
  reflog rows meant to end with a relative time (e.g. "2 minutes ago"), but the
  format used `%gr`, which git does not recognize and prints verbatim. The time
  is now read from the reflog selector under `--date=relative`, so each row shows
  its real relative time and the numeric `HEAD@{N}` selector is preserved.
- **A diverged/ahead `origin/main` (and other tracked remote tips) now shows in
  the Commits panel on startup, not only after a manual refresh.** The commit
  feed only walks in a branch's remote tip when its upstream is added to the
  scope, and that upstream is dropped until the *remote branches* source has
  loaded (a configured-but-unfetched ref would make `git log` error). The one
  place that re-walked the feed once the tracked upstreams became known fired on
  the *branches* and *feed* sources arriving but **not** on the *remotes* source
  — so whenever remotes was the last of the three to land during the parallel
  startup fan-out, the upstream re-walk never happened and the remote tip's
  ahead commits stayed hidden (looking "not loaded") until you pressed `r`. The
  remotes arrival now re-checks the same latch, so whichever of the three lands
  last triggers the walk.
- **A failed squash now unmarks the off-branch commits it complained about.**
  Squashing a ◉ selection that includes a commit not on the current branch
  (easy to do from the multi-branch commit feed) fails the membership check with
  `commit <sha> is not on the current branch`. Previously the stray marks stayed
  set, so retrying hit the same error until you hunted them down by hand. The
  off-branch commits are now cleared from the selection (the on-branch marks are
  kept), and the status line reports how many were unmarked.
- **The repository path in the top-right header now appears on startup**, not
  only after the first repo switch (`R`). The header renders the open worktree's
  full path, but only the legacy repo-switch load set the backing
  `currentWorktree` field; the app-start fan-out (the per-source refresh
  registry) never did, so the path stayed blank until you switched repos. The
  startup bootstrap now seeds it from the git working-tree root it already
  resolves, so the path shows from first paint.
- **The Commits panel didn't refresh after a push (or force push).** A push
  moves the remote-tracking ref, which changes the feed's `%D` ref decorations
  and the `■`/`▲` local/remote tip markers — but `engine.Push` mapped only to
  the Branches and Remotes panels, so the Commits feed went stale until the next
  manual `r`, watcher event, or interval refresh. `engine.Push` now also
  refreshes the feed (`srcFeed`). Tags are deliberately left out: pushing a
  branch doesn't push tags, and a tags reload would auto-fire a needless
  background `ls-remote` (the `▲` pushed-state lookup).
- **"Go to tip in commits" (and the `■` tip marker) failed for slash-named
  local branches.** The commit feed parsed `%D` decorations with a "name
  contains `/` ⇒ remote-tracking" heuristic, so a local branch like `feat/foo`
  was misclassified as a remote ref. The Branches-panel "Go to tip in commits"
  action — and `commitIdentOf`'s `■` local-tip marker — both key off ref kind,
  so any slash-named branch silently didn't work, even when two branches sharing
  one commit differed only by whether the name had a slash. The feed now runs
  `git log --decorate=full` and classifies refs by namespace
  (`refs/heads/` → local, `refs/remotes/` → remote, `refs/tags/` → tag), so a
  slashed branch name is unambiguous. Additionally, "Go to tip in commits" now
  matches the branch's tip **hash** rather than its decoration name, so it finds
  the tip regardless of how (or whether) git decorated that row.
- **Branch delete/rename triggered a needless remote-tag network lookup.**
  `engine.DeleteBranch` and `engine.RenameBranch` were not listed in
  `opAffectedSources`, so they fell through to the conservative "refresh all
  sources" default. That reloaded the Tags panel, whose arrival auto-enqueues a
  background `git ls-remote --tags` (the `▲` pushed-state lookup) — a network
  round-trip on every branch delete/rename even though neither can change tags.
  Both ops now map to `{branches, feed}` (the feed for the moved `%D` ref
  decorations and tip markers), so no tags reload and no `ls-remote` fire.
- **Flaky `git worktree add`/`remove` failures (`reading output: read |0: file
  already closed`).** `gitexec.Stream` read stdout with `StdoutPipe()` + a manual
  reader goroutine running concurrently with `cmd.Wait()`. On a clean exit `Wait()`
  closes the pipe's read end as part of its own cleanup; if the reader was still
  blocked (common for commands that emit little/no stdout, like `git worktree add`)
  it got `os.ErrClosed`, which was surfaced as a command failure — so worktree ops
  failed intermittently under load. `Stream` now streams stdout through a
  line-splitting `io.Writer` (`cmd.Stdout = lineWriter`); os/exec runs its own
  copier and `Wait()` blocks until it drains, so the read can never lose the race
  to `Wait`'s close. `WaitDelay`'s grandchild-held-pipe handling is preserved.
- **Space key now works in the TUI on Windows.** Staging/unstaging a file
  (`space`), and every other space action (picker toggles, the settings
  agent-skill checklist, file-finder selection), did nothing on Windows: Bubble
  Tea's Windows input driver delivers a space keypress as a rune rather than the
  `KeySpace` event that Unix produces and that gg's handlers keyed off. gg now
  normalizes a lone space rune to `KeySpace` at the top of key handling, so the
  space key behaves identically on Windows, Linux, and macOS.
- **Creating a worktree from inside another worktree no longer nests it.**
  `gg worktree add` (and the TUI popup) now anchor the new worktree on the
  repository's **main** worktree — both the `<repo>` template token and the
  relative `../` path base — instead of whichever (linked) worktree gg was
  invoked from. Previously, running it from a nested worktree produced a doubled
  `.worktrees` path such as
  `…/repo.worktrees/feature-x.worktrees/new-branch`; it now lands beside the
  main repo at `…/repo.worktrees/new-branch` regardless of where you run it.
  `gg worktree remove <relative-path>` resolves against the same main-worktree
  base so the two round-trip.
- **Worktree creation no longer hangs forever on huge repos.** On a large repo,
  `git worktree add` (and other streamed git commands) can spawn a long-lived
  background daemon — fsmonitor, `gc --auto`, `git maintenance` — that inherits
  the subprocess's stdout pipe and outlives it. The git process itself exited
  (the worktree was fully written to disk), but the reader looped on stdout until
  EOF, which the lingering daemon never delivered, so the operation blocked
  forever and the TUI sat in a permanent loading state. The git runner now sets
  `Cmd.WaitDelay` and reads stdout concurrently with `Wait`, so a clean exit
  completes even when a detached child still holds the pipe.
- **`space` now stages every marked file, not just the cursor row.** Marking
  files with `m` in the Files (or Staged) panel then pressing `space` stages
  (unstages) all of them in a single `git add` / `git restore --staged`,
  matching how `d` discards the marked set. The marks are cleared by the op, so
  the staged files no longer keep their `◆` marker after moving to the Staged
  panel. With no marks, `space` still acts on the cursor row.
- **A locked worktree can now be removed.** An interrupted `git worktree add`
  (e.g. quitting gg mid-checkout on a huge repo) leaves the worktree locked with
  reason "initializing", which git refuses to remove even with `--force`. Remove
  now detects the lock and offers an explicit **Unlock and remove** decision
  (TUI modal; `gg worktree remove --force` answers it non-interactively, also
  cleaning up a stale entry whose directory was already deleted). A new
  `git worktree unlock` verb backs it.
- **The commit `◉` selection count no longer over-counts stale rows.** After an
  operation rewrote history (e.g. a drop/squash rebase), keys for commits that
  no longer exist lingered in the selection and inflated the `.` menu labels
  ("Squash N commits" / "Compare range of N commits") — selecting 3 more after a
  4-commit selection could read "7". The labels and size gates now count only
  keys that still resolve to a live row.

- **A git command that fails to start now reports the real cause instead of a
  bare `exit -1`.** When git is killed by a signal or never starts (fork/exec
  under resource pressure on a huge repo, etc.) it produces no stderr and an
  exit code of -1; the error previously rendered as an empty `… failed (exit
  -1): ` with nothing actionable (seen as a transient "error -1" when creating a
  tag right after a push). The underlying OS error is now preserved in the
  message so the failure is diagnosable.

### Changed
- **Readable push-rejection messages.** A rejected push no longer dumps git's
  raw multi-line stderr into the one-line status bar. The common reasons are
  rewritten into a single actionable sentence: a **non-fast-forward** rejection
  → "the remote has commits you don't have; pull (or fetch + rebase) first, or
  force-push to overwrite"; a `--force-with-lease` **stale-info** refusal → "the
  remote moved since your last fetch; fetch & review, then retry" (so the lease
  safety net is explained rather than mistaken for a defect); a server-side
  **protected-branch / pre-receive hook** rejection gets its own message.
- **Module path is now `github.com/homeend/gigagit`** (was
  `github.com/gigagit/gg`). The repo is hosted at
  <https://github.com/homeend/gigagit>, so the tool installs with
  `go install github.com/homeend/gigagit/cmd/gg@latest` (binary `gg`). No CLI,
  config, or behaviour change — import paths only.

### Added
- **Deeper, on-demand commit loading.** The Commits panel now loads more history
  before you hit the bottom and lets you reach it directly. New `[ui]` settings
  set the counts: `commit_initial_count` (first paint, default 300, up from 50),
  `commit_batch_size` (per later page, default 300), and
  `commit_search_max_pages` (default 5). `ctrl+l` loads the next batch on demand;
  **Home**/**End** jump to the top/bottom of any list, and End on Commits also
  loads the next batch (press again to walk deeper). Applying then clearing a `\`
  commit filter now restores the commits you had already loaded instead of
  re-walking from the top. Eager search: when a `/` filter or `@` highlight query
  isn't among the loaded commits, `ctrl+f` pages history to find it and jumps to
  the first hit (asking before it scans deeper).
- **Remotes tab: tracked branches float to the top.** Remote branches whose
  short name matches a local branch (one present in the Branches tab) now sort
  ahead of the rest in the Remotes tab, so the branches you're actually working
  with sit at the top. Within each group git's original order is preserved.
- **Files panel keeps the filename when paths are too long.** In the Files panel
  (the middle window of the left column), a path wider than the column is now
  middle-elided (`internal/tu…/view.go`) instead of tail-truncated: the path's
  beginning and the filename — the parts you actually need — stay visible, and
  the directories nearest the file are dropped to fill the column. The leading
  status glyph is preserved. Applies in the default cutoff display mode (`w`
  still cycles to wrap/scroll for the full path); the Staged panel is unchanged.
- **Filtered commit log** — `\` on the Commits panel opens a filter popup (path,
  author, message, date range) that narrows the feed via `git log` flags; filters
  compose with branch scope. "Commits touching this" seeds a path filter from the
  fuzzy file finder and the files view. The commit-graph hides while a filter is
  active (the filtered feed is a non-contiguous subset). `ctrl+r` clears the
  focused window's filtering — its `/` filter, or on the Commits panel the `@`
  highlight and the `\` commit filter — leaving other windows' filters intact
  (the "Clear filter" `.`-menu row clears the commit filter alone).
- **Show any commit by SHA (`#`) + a command palette (`ctrl+p`).** Press `#` to open a small input, type a commit SHA (or any commit-ish ref — `HEAD~3`, a branch, a tag), and `enter` opens that commit's files in the files-view — no need to scroll the Commits feed to find it. An unknown ref shows an inline error and keeps the prompt open. `ctrl+p` opens a generic command palette (a launcher for global commands); for now it holds a single entry, **Show commit**, which runs the same flow.
- **Commits panel — local/remote tip markers.** Each commit that is the tip of a
  local branch shows `■`, and a commit that is the tip of that branch's tracked
  remote shows `▲`; when local and remote point at the same commit both markers
  appear together. Tracked-remote tips are walked into the feed so the marker
  shows even when the local branch is behind its upstream. No ahead/behind
  numbers; the divergence reads from the graph.
- **Repository path in the top bar.** The header's top-left title now shows the open repo/worktree's directory name (the path's final segment) instead of a fixed "gigagit" brand, with the branch beside it; the repository's full path is right-aligned on the right. When the path is too long for the space between them it is elided in the middle (`…`), always keeping the directory name visible. (The brand is still shown as a fallback before the first repo loads.)
- **Read a commit's full message.** On the Commits panel, `i` opens the selected commit's full message in a scrollable popup with a `git show`-style metadata header — full hash, author, date, ref decorations (branches/tags), and merge parents — above the subject + body, plus a compact author · date line in the footer. Handy for long descriptions, trailers, and multi-paragraph messages that the one-line subject hides. `I` opens the same message in your external editor (`$EDITOR`, read-only). Both are also in the commit `.` menu as **View message** / **Open message in editor**.
- **Solo this tag.** The Tags panel `.` menu now offers **Solo this tag** — it scopes the Commits panel to the tag's history (`git log <tag>`: the tag's commit on top, everything in that release below, lazily paged) and focuses the Commits panel, so you can browse a release's commits even on a huge repo where the tag's commit is far outside the loaded window. Clear it with **Show all branches** (or re-run Solo this tag). Same scoping mechanism as "Solo this branch".
- **Fuzzy file finder.** `F` opens a finder over every tracked file; fuzzy-type a
  path (`fvgo` → `files_view.go`) and `enter` opens a per-file menu: View content,
  Diff, History, Blame, Open in editor, Copy path. Built for tens of thousands of
  files in a monorepo.
- **Annotate an existing tag.** The Tags panel `.` menu now offers **Annotate `<tag>`** — a message dialog (prefilled with the tag's current subject) that turns a lightweight tag annotated, or updates an annotated tag's message, keeping its target commit. The CLI adds `gg tag annotate -m <message> <name>`.
- **Merge / rebase a local branch from the Branches menu.** The Branches panel
  `.` menu now offers **Merge `<branch>` into current** and **Rebase current onto
  `<branch>`** for the selected branch (hidden on the checked-out branch itself and
  on a detached HEAD) — the same one-click actions the Remotes and Tags panels
  already had. Conflicts/dirty trees resolve through the usual modal.
- **Delete a tag from a remote.** The Tags panel `.` menu now offers **Delete `<tag>` from remote** (with a confirm prompt), and the CLI extends `gg tag rm <tag> --remote [<remote>]` — `git push <remote> --delete refs/tags/<tag>`. The local `gg tag rm <tag>` is unchanged.
- **Force push.** After a rebase/amend/reword rewrites history, the current branch can now be force-pushed. On the Branches panel, the `.` menu offers **Force push `<branch>`** for the checked-out branch: a modal lets you pick **force-with-lease** (refuses if the remote moved under you) or **force** (overwrites the remote unconditionally), and `esc` aborts — the choice doubles as the confirmation for this history-overwriting push. The CLI adds `gg push --force` (plain `--force`, no lease) and `gg push --force-with-lease`; with no flag `gg push` stays a plain push. First gg capability to overwrite published remote history.
- **More Tags menu actions.** The Tags panel `.` menu now offers **Copy tag name**, **Copy commit id** / **Copy commit sha** (the tag's target commit, full SHA resolved on demand), plus one-click **Merge `<tag>` into current** and **Rebase current onto `<tag>`** (reusing SmartMerge/SmartRebase; merge/rebase hidden on a detached HEAD).
- **Delete a remote branch.** The Remotes panel `.` menu now offers **Delete `<remote>/<branch>`** (with a confirm prompt), and the CLI adds `gg remote rm <remote>/<branch>` — `git push <remote> --delete`. Destructive and outward-facing, so the TUI confirms; the CLI command is the confirmation.
- **More Remotes & Branches menu actions.** The `.` menu on the Branches and
  Remotes panels now offers **Copy commit id** (the short tip hash) and **Copy
  commit sha** (the full 40-char hash, resolved on demand). The Remotes menu
  additionally offers **Create worktree from** the remote branch, **Merge** it
  into the current branch, and **Rebase** the current branch onto it (reusing
  SmartMerge/SmartRebase; conflicts resolve through the usual modal). Merge and
  rebase are hidden on a detached HEAD.
- **`gg config init`.** Scaffolds a documented config file (`--repo` for
  `.gg.toml` at the repo root, `--global` for `~/.config/gg/config.toml`) with
  every setting commented-out alongside its default and a one-line description.
  Refuses to overwrite without `--force`.
- **Squash selected commits.** On the Commits panel, `m` now toggles a commit
  into a selection set (the `◉` markers); the `.` menu then offers **Compare**
  (unchanged) and **Squash N commits**. Squash combines the selected commits
  into one, concatenating their messages (reword afterward if you like). When the
  selected commits aren't adjacent, a prompt offers **Reorder & squash** — the
  skipped in-between commits move to just after the squashed commit. Off-branch
  selections are refused; conflicts pause for `git rebase --continue`. "Compare
  with marked" is removed from the Commits panel — the selection set replaces it.
- **Fast-forward the current branch to a commit.** When another branch is built
  on top of your current branch, the Commits panel `.` menu now offers
  **Fast-forward `<branch>` to here** on any commit ahead of your branch's tip —
  advancing the branch with no merge commit (`git merge --ff-only`). Also
  available as `gg fast-forward <commit>`. The menu action only appears when the
  selected commit is actually ahead (decided in-memory from the loaded commit
  graph, no extra git call), and the operation refuses with a clear message if
  the target is not a fast-forward.
- **Git identity & app profiles.** Settings (`,`) → **Identity & profiles**
  shows the current git identity with global, repo-local, and effective values
  kept distinct ("not set — inherits global" reads differently from a real
  local value), and a list of named **profiles** — `{name, email}` presets you
  define, scoped either **global** (every repo) or **this repo only**. `enter`
  on a profile (or `e` to edit the live identity) prompts **apply to this repo
  or globally**, then writes git's `user.name`/`user.email`; `n`/`r`/`d` create,
  rename, and delete profiles. Profiles live in a new writable side-store under
  the XDG state dir (this is gg's first feature to write git config). CLI
  (`gg identity` / `gg profile`) is not wired yet.
- **Reflog recovery actions.** The Reflog tab's `.` menu now offers
  **Reset to this entry** (soft/mixed/hard, with a confirm when the entry is off
  the current branch) and **Check out this entry…** (detached HEAD, or create a
  new branch at it and switch) — the "rescue lost work" half of the reflog,
  working even on dangling commits.
- **Reflog window.** The bottom-left panel is now a tab group: `ctrl+←/→`
  toggles **Staged ⇄ Reflog**. The Reflog tab lists the HEAD reflog (read-only,
  newest first, per-worktree, capped by `[ui] reflog_limit` — default 200);
  `enter`/`l` opens an entry's commit in the files view (works for dangling
  commits too), and the `.` menu offers *Copy SHA* and *Bookmark this commit*
  (compare via the `g` switcher).
- **Editable text fields now have a real cursor.** Every editable popup field —
  commit title/description, branch name, rename branch, tag name + message,
  tag-checkout name, stash name, shelf restore + bookmark paste destinations,
  and the create-worktree fields — shows a visible cursor and supports full in-place
  line editing: `←`/`→` to move, `Home`/`End`, insert and delete at the cursor
  (`Backspace`/`Delete`), word-jumps (`Alt`+`←`/`→` and `Ctrl`+`←`/`→`), and
  `Ctrl`+`W` to delete the previous word. The commit description edits as a
  multi-line buffer (`Enter` inserts a newline; `↑`/`↓` move between lines). The
  quick-switcher *search/filter* inputs are intentionally unchanged. All fields
  share one small `textfield` component.
- **`enter` in the file-history view opens the diff full-screen.** Instead of
  only the cramped right-pane preview, `enter` on the selected commit promotes
  its diff to the full diff surface — with the usual `n`/`p` change navigation,
  scrolling, and `h`/`b` to reopen history/blame. `esc` returns to whatever was
  beneath the history view.
- **Open any file in your external editor (read-only).** New *Open in external
  editor* action that materializes a file's content to a throwaway temp file and
  opens it in `$VISUAL`/`$EDITOR` (the temp keeps the real extension so syntax
  highlighting works, is marked read-only, and is deleted on exit — no
  working-tree status reload). Available wherever a file is addressable: the
  commit files view (`l`, tree side, `.`-menu — the file's content at that
  commit); the file-history (`e`) and blame (`e`) views — that commit's /
  revision's version; the bookmark (`g`) and shelf (`G`) quick-switchers (`e`);
  and the Staged panel `.`-menu (*Open staged version…* — the index blob, which
  differs from the working file). Working-tree files keep their existing live
  *Edit in editor*. Path-less commit bookmarks and staged deletions (no content)
  are skipped.
- **Step between files from inside the diff view.** In the full-screen diff,
  `home` jumps to the top of the current file and `end` to the bottom; at the
  edge the key *primes* a file step — a bottom-left cue appears (`▸ end again →
  next file` / `▸ home again → previous file`) and the next same-direction press
  moves to the previous/next file, announced by a bottom-left notice naming the
  newly shown file (so a silent file swap is never missed). Any other key cancels
  the primed step. At the first/last file a `▸ no previous/next file` notice
  shows instead. Works for diffs opened from the file tree (commit files /
  full-tree / compare) and from the Status / Staged panels; the tree/panel
  selection follows, so `esc` lands on the last-viewed file. Conflicted rows (no
  plain diff) are skipped.
- **Copy commit title.** The Commits panel `.`-menu now offers *Copy commit
  title* alongside *Copy commit id*, putting the selected commit's subject line
  on the system clipboard.
- **Wrap-around change navigation in the diff view.** When `n` (next change)
  reaches the last change — or `p` (previous) reaches the first — the press no
  longer just stops. A header cue (`↻ n again → top` / `↻ p again → bottom`)
  appears, and pressing the same key once more wraps to the other end. Any other
  key cancels the primed wrap, so a single overshoot never jumps you across the
  file. Also applies to the `ctrl+↓`/`ctrl+↑` aliases.
- **Pull another branch without leaving yours.** In the Branches panel, `p` on a
  non-current branch (or the `.`-menu *Pull <branch> (stay here)*) now pulls that
  branch in the background: it fast-forwards its ref when it can, pulls in the
  branch's own worktree if it has one, or otherwise stashes → switches → pulls →
  switches back — so you end up where you started. (This is SmartPull's
  background intent, previously only reachable via `gg pull <branch> --background`.)
  Also fixes a misleading "cannot fast-forward" prompt when the target branch
  lived in a worktree.
- **Mark two rows to compare them.** In the Commits panel, mark one row (`m`) and
  mark a second — gg opens their whole-tree compare directly (the GitKraken
  "select two, see the diff" gesture), instead of the old "no pair operations"
  dead-end. Works for any pair of a commit, the `◇ Working tree` row, or the
  `◇ Staged` row (ordered older→newer); the `.` menu *Compare with marked* still
  works too.
- **See every file at a commit, not just what it changed (`a`).** In the commit
  files view (`l`), pressing `a` toggles between the commit's *changed* files and
  the **full tree** — every file that would exist if you checked the commit out
  (`git ls-tree -r`, which walks tree objects and is cheap even on a huge repo).
  `a` again returns to the changed set; the mode sticks as you move between
  commits. In full-tree mode `enter` diffs the file's version at the commit
  against your working tree (so untouched files still show something useful), and
  the `.` menu's **View file** shows that file's content at the commit (no diff)
  in a right-pane preview while the tree stays on the left (`↑/↓` scroll, `z`
  display mode, `esc` closes the preview, `←` returns to the tree). **View file
  works in the changed-files view too** (any non-deleted file row), not just the
  full tree.
- **Search history.** Enter-confirmed searches are remembered per window — the
  panel `/` filter and the `@` highlight share one ring, while the bookmark (`g`)
  and shelf (`G`) switchers and the files-view tree search each keep their own.
  While typing a search, **alt+↓** opens a scrollable dropdown of past phrases
  (newest first, up to 10 rows with `↑N`/`↓N` scroll markers); **alt+↓/↑** move
  the highlight and preview it into the query, **enter** accepts, **esc** (or
  alt+↑ above the newest) restores your draft, and typing resumes live editing.
  History is stored per-repo; `[ui] search_history_size` sets the per-ring cap
  (default 20, hard max 1000).
- **Uncommitted work shows in the Commits graph (WIP rows).** When the tree is
  dirty, the Commits panel shows `◇ Working tree (N)` and/or `◇ Staged (N)` rows
  chained above HEAD. `l`/`enter` opens their whole-tree diff (working tree vs
  index, index vs HEAD); commit-only operations are unavailable on them. (Stage 3
  of the compare-trees arc.)
- **Compare a commit against your working copy via the WIP rows.** The
  `◇ Working tree` / `◇ Staged` rows now join the two-row compare flows: mark one
  (`m`) or add it to the `◉` selection, then *Compare with marked* / *Compare
  selection* diffs it against a commit (commit ↔ working tree, commit ↔ index, or
  staged ↔ working tree). A 3+ range stays commits-only. Also fixes marking a
  commit while the tree was dirty landing on the wrong row.
- **Instant Commits feed on huge repos (plain-order loading).** The feed now uses
  git's lazy newest-first order, which parses only the page on screen — on a
  1.4M-commit repo the commit walk drops from ~18 s to ~40 ms (`--date-order` was
  forcing a global topological sort of the whole history). First paint is now
  bounded by `git status` on the worktree (a separate cost), not the commit walk.
  Plain order is topologically correct for all practical viewing; only very deep,
  merge-heavy multi-branch history can show a rare cosmetic lane stub. Opt into a
  guaranteed-perfect (but slow on big repos) graph with
  `GG_COMMIT_PAGER=date-order`.
- **Highlight search in the Commits panel (`@`).** A second search that
  complements `/`: instead of filtering the feed, `@` keeps every commit visible,
  dims non-matching rows, and leaves the commit graph drawn. `ctrl+↑/↓` jump to
  the previous / next match (wrapping); `enter` keeps the highlight, `esc` clears
  it. `@` and `/` are mutually exclusive.
- **Bookmark a commit and compare against it.** The Commits panel `.` menu now
  has **Bookmark this commit**, storing a path-less pointer in the same `g`
  switcher as file bookmarks; the switcher row shows the commit's subject
  (e.g. `feat / a1b2c3d — Fix the parser crash`) so you can tell them apart, and
  you can filter by it. In the switcher, `enter` on a bookmarked commit opens a
  whole-tree compare of it (base) against the currently-selected Commits-panel
  commit (subject). File-only actions (paste / vs-shelf / mark) are not offered
  for a commit bookmark.
- **Commits panel shows a loading indicator (⏳) while the feed is loading.** On
  a large repo a scope change (Solo / Show all / selection) or paging in older
  commits can take a few seconds; the Commits title now shows ⏳ next to the
  count while that walk is in flight, so the panel no longer looks frozen.

### Changed
- **TUI: every `/` filter now lets you move the selection while you type**, so
  search feels the same everywhere — like the commit filter always has. In the
  file finder (`F`), bookmark (`g`) / shelf (`G`) switchers, the repo switcher
  (`R`), the file-tree filter, the content viewer, and the `.` action menu, plain
  `↑/↓` and `pgup/pgdn` move through the filtered rows without leaving the input or
  resetting the cursor; `enter` still locks the filter and a second `enter` opens;
  `j`/`k` stay query text. Backed by one shared `filterMotion` contract so the
  surfaces can't drift apart again. `pgup/pgdn` also now page in plain navigation
  mode in the switchers/menu. (Also fixes bookmark/shelf paging stopping short of
  the last row.)
- **TUI: the `R` repo switcher is now navigation-first too.** It opens showing the
  repo list; press `/` to filter (so `z` is a literal query character instead of
  cycling the display mode), `↑↓/jk`/`pgup/pgdn` to move, `enter` to switch — while
  filtering, the first `enter` locks the filter (same lock-then-act flow as the
  other switchers) and the next `enter` switches. Brings the last quick-switcher in
  line with the finder and bookmark/shelf popups.
- **TUI: the `F` fuzzy file finder is now navigation-first, like every other gg
  list.** It opens showing the file list; press `/` to start filtering and type a
  query (so `/` and `z` are literal query characters — fixing the bug where typing
  a query containing `z`, e.g. `zdata`, cycled the display mode and showed nothing,
  and the confusion around a literal `/` in the query). `esc` clears the filter and
  keeps the finder open; a second `esc` closes it. `pgup`/`pgdn` page the selection,
  and `alt+↑/↓` recalls previous file searches (shared with the file-tree filter).
- **TUI internals: the commit/compare/stash files view is now a small state
  machine.** A `filesMode` plus a set of transition methods (the single close
  chokepoint `closeFilesView`, plus `openChangedFiles`/`openCompareFiles`/
  `openStashFiles`/`toggleFullTree`/`openPreview`/`closePreview`/focus) are the
  only mutators of its state, so mode switches can no longer leave stale fields
  behind. No user-visible change — structurally prevents the class of "half-reset"
  bugs that the full-tree and file-preview features each hit during development.
- **TUI: the full-screen diff is now a member of the layer stack.** `esc` from a
  diff opened over history or a bookmark/shelf picker returns to that surface
  instead of the base layout; the diff's `.` menu and mouse wheel always target
  the diff. Retires the internal `clearLayers` workaround for diffs.
- **Editable popup fields now show their editable area.** Every text field in
  the popups (commit/amend title & description, reword, branch/tag/worktree
  names, paste/restore destinations, stash name, …) is drawn on a subtle
  background that fills to the box edge, so you can see the slot — and that it's
  empty — at a glance. The focus cursor is a light block that stays visible
  against it.

### Fixed
- **Closing a files view returns focus to the panel that opened it.** Opening a commit's files view (e.g. `enter` on a tag or a reflog entry) runs on the Commits column, but `esc`/`l` used to always leave you on the Commits panel — not the Tags (or Reflog) panel you came from. The view now remembers its source panel and restores focus to it on close.
- **`enter` on a tag now always opens its commit.** Previously it only moved the Commits cursor to the tag's target *if that commit was already in the loaded feed* — so on a large repo (e.g. babel: 922 tags pointing at old releases, ~50 commits loaded) it almost always dead-ended with "tag … target not in the loaded commits". Now, when the target isn't in the loaded feed, `enter` opens that commit's files view directly by hash (like `enter` on a reflog entry); when it *is* loaded, it still jumps the cursor in the graph.
- **SSH remotes no longer freeze the TUI on a host-key or passphrase prompt.** The earlier credential-prompt fix (`GIT_TERMINAL_PROMPT=0`) only covered HTTPS; an unknown ssh host key (`Are you sure you want to continue connecting?`) or a passphrase not held by an agent still read `/dev/tty` and hung the raw-mode UI. The TUI's git runner now also sets `GIT_SSH_COMMAND="ssh -o BatchMode=yes"` (preserving any custom `GIT_SSH_COMMAND` you already set), so ssh fails fast with a clear error (`Host key verification failed` / `Permission denied (publickey)`) instead of blocking. The scriptable CLI is unchanged — a real terminal can still service an ssh prompt.
- **Remotes menu actions no longer leak onto the Branches/Worktrees tabs.** The
  `.` menu offered remote-branch actions (Create worktree from / Merge / Rebase
  onto / Delete `<remote>/<branch>`) referencing the Remotes panel's stored
  selection even when another left tab was focused. The rows now require the
  Remotes tab to be active (matching the keyboard/footer gating).
- **Amend/commit description lines now align in one column.** The wrapped/extra
  lines of a multi-line commit description started two columns to the left of
  the first line; every value line now begins in the same column as the field's
  first line.
- **Opening a reflog entry's files now lands on the file tree.** `enter`/`l` on
  a Reflog row opened the files view on the commit-list side (the Commits feed,
  not the reflog), so `↑`/`↓` flipped unrelated feed commits instead of walking
  the entry's files, and the row-reveal tooltip was drawn over the tree. It now
  opens tree-focused with the commit-list side correctly bound to the Commits
  panel.
- **Push/pull no longer freezes when a remote needs credentials.** When a
  remote required authentication and no credential helper was configured, git
  fell back to an interactive terminal prompt (`Username for
  'https://github.com':`). Because the TUI owns the terminal in raw mode, that
  prompt blocked forever and gg appeared hung. Every git subprocess now runs
  with `GIT_TERMINAL_PROMPT=0`, so git fails fast instead of prompting, and the
  status bar shows *"remote needs credentials — configure a git credential
  helper"*. Credential helpers and ssh-agent are unaffected. (This also makes
  the scriptable `gg` CLI fail fast rather than hang; configure a credential
  helper for non-interactive auth.) Note: SSH remotes can still hang on a
  first-time host-key or passphrase prompt — keep the host known and the key
  loaded in an agent.
- **Diffing a file with a non-ASCII name no longer fails.** A committed file
  whose path contains a non-ASCII byte (e.g. an em-dash `—`) was listed with
  git's quoted, octal-escaped form (`"timing \342\200\224 kopia.log"`), so the
  follow-up `git show <rev>:<path>` failed with `fatal: path … does not exist`
  (exit 128) and the diff/preview never opened. Every path producer that feeds
  `git show` is fixed: commit-file listing (`CommitFiles`) and whole-tree
  comparison (`DiffTreeFiles`) now use `-z` (NUL-separated, unquoted), and the
  file-history view (`FileLog`) uses `core.quotepath=false` — so paths arrive as
  raw UTF-8 throughout, matching the rest of the codebase's path-safe verbs.
- **The history/blame/diff `.` menu no longer shows Commits-panel actions.** When
  the file-history, blame, or diff view was opened from the files view's
  commit-list side, the files view stayed live underneath and the whole Commits
  action set (cherry-pick / revert / reset / create worktree·branch·tag / the
  graph pan·widen controls — plus *View file* / *Open in external editor* on the
  tree side) leaked into its `.` menu, acting on the hidden files view rather than
  the file you were looking at. These surfaces now show only their own file
  actions: copy path/name, bookmark / shelf / compare (which already targeted the
  right file), and — for history/blame — *Open in external editor* (also making
  the editor action reachable from the menu, not just the `e` key).
- **Closing the file-content preview returns focus to the file tree.** In the
  full-tree *View file* preview, `esc` closed the preview but left focus on the
  commit-list side (the preview had taken focus on open) — so the cursor was no
  longer on the tree that launched the action. `esc` now restores tree focus.
- **Clipboard copy now works in tmux and WSL.** `.`-menu copy actions
  previously emitted only the tmux-passthrough-wrapped OSC 52 escape, which
  tmux silently drops unless `allow-passthrough on` is set — so nothing reached
  the clipboard under tmux (notably tmux on WSL). gg now prefers a native OS
  clipboard command — `clip.exe` on WSL/Windows, `pbcopy` on macOS,
  `wl-copy`/`xclip`/`xsel` on Linux — and falls back to the OSC 52 escape for
  remote/SSH sessions (where it correctly reaches the local terminal) or when no
  native command is available. WSL is detected via the kernel osrelease (immune
  to tmux env propagation) so `clip.exe` wins even when WSLg also exposes
  `wl-copy`.
- **File-content preview no longer leaks a stray commit tooltip.** While the
  full-tree *View file* preview owned the right column, the hidden Commits panel
  behind it still surfaced its selected row's reveal — for a file whose origin
  commit had a long subject, that wide tooltip shifted left and landed over the
  file tree. The reveal is now suppressed whenever the preview owns the right
  column (it's a content pager with no truncated-row reveal of its own).
- **Diff view: the `change X/N` counter now reaches the last change, and `n`/`p`
  wrap from it.** When the final change(s) sat in the last screenful — or the
  whole diff was shorter than the viewport — they couldn't be scrolled to the
  top, so the counter capped below `N/N` and `n`/`p` never registered the
  boundary (the wrap-around never armed). The focused change is now tracked
  explicitly instead of being inferred from the scroll position, so every change
  is reachable and counted regardless of where it falls; free-scrolling still
  resyncs the counter to the change under the viewport.
- **Comparing against the working tree now shows untracked (new) files.** A
  brand-new, never-added file was missing from *Compare against working tree*,
  the `◇ Working tree` diff, and any compare whose newer side is the working tree
  (also `gg compare … @worktree`), because `git diff` omits untracked files. They
  now appear as added (`A`) entries — paths with spaces or non-ASCII bytes
  included (listed via `ls-files -z`).
- **The file-content preview now scrolls like a pager.** In the full-tree
  *View file* preview, `↑/↓`/`pgup`/`pgdn` (and the mouse wheel) moved an
  invisible cursor that the viewport only followed once it reached the middle of
  the window — so the first half-screen of presses appeared to do nothing. The
  preview now scrolls the viewport on every press (the top line moves
  immediately), and wheeling over an open preview scrolls it instead of reloading
  a commit underneath it.
- **A whole-tree compare no longer gets discarded by an arrow key.** The compare
  files view (*Compare against working tree / staged*, *Compare with marked*, the
  WIP-row diff) opened with the commit list focused, so pressing up/down moved the
  commit selection and reloaded a plain commit view — throwing away the
  comparison. It now opens with the file tree focused and locks out the
  (meaningless) commit-list side, so up/down navigates the compared files.
- **The bookmark (`g`) and shelf (`G`) switchers no longer cut off file paths
  or hide the `[z] mode` hint.** The popups were fixed at 56 columns, so a long
  file path (which sits at the end of each row) was truncated, and the footer —
  including the `[z] mode` toggle that cycles cutoff/wrap/scroll — was itself
  cut off, leaving the long-text handling undiscoverable. The switchers now
  widen with the terminal (up to 96 columns) and wrap the footer hint onto
  multiple lines, so paths fit and every key (incl. `[z] mode`) stays visible at
  any width.
- **A file deleted in a commit no longer offers "Add to shelf" / "Bookmark this
  file" / compare actions in the commit files view.** A `D` (deleted) entry has
  no content at that commit, so those actions could only fail; they're now
  withheld for deleted files (the deletion is still viewable with `enter`).
- **Comparing a commit against the working tree (or staged) no longer leaves the
  file diff stuck on "(loading…)".** Opening a file from a *Compare against
  working tree* / *Compare against staged* view showed a correct header (the
  change counts and row range) but a body frozen on "(loading…)" forever. The
  compare path reuses the pre-built loading diff view, and nothing cleared its
  `loading` flag when the result landed (the plain commit-diff path only worked
  because it builds a fresh view). The diff-result handler now clears `loading`
  for every path — a result message means the load completed.
- **The commit files view (`l`) no longer hides the commit's context menu and
  graph keys.** Opening a commit's files with `l` left the commit still
  selected, but the `.` menu collapsed to copy-only and the commit-graph window
  keys (`<` / `>` / `=` / `shift+←/→`) stopped working. While focused on the
  commit-list side, the `.` menu now offers the full Commits-panel actions
  (cherry-pick, revert, reset, create branch/worktree/tag, compare, scope
  toggles, …) and the graph keys behave exactly as in the Commits panel. The
  file-tree side stays file-scoped (copy path/name, history, blame).
- **Creating a worktree now refreshes the Branches and Worktrees panels
  immediately.** After creating a worktree (and branch) the panels still showed
  the old lists until a manual reload (`r`), which on a huge repo took ages
  because it re-walked `git status` over the whole working tree and reloaded the
  commit feed — neither of which a worktree-create changes. The create now does
  a targeted refresh of just the branches and worktrees, so the new rows appear
  right away.
- **Commits panel navigation is no longer crippled on large repositories.** Each
  frame was rebuilding the entire loaded commit feed — styling every row and,
  worse, recomputing the identity-column width once per row inside the decorator
  loop, making rendering O(commits²) per keystroke (≈1.9 s/frame at 5 000 loaded
  commits, ≈28 s at 20 000). Holding an arrow or Page-Up then queued a backlog
  the UI ground through long after the key was released, and widening the graph
  made it worse. Rendering now styles only the rows actually visible
  (window-then-style), computes the column width once, and builds the
  tooltip/filter strings per row on demand instead of for the whole feed — the
  per-frame cost is ~1.5 ms at 5 000 commits and flat as the feed grows. The
  commit files view (`l`) also stops issuing a file-list read for every held
  `j`/`k`; it loads where navigation settles.
- **Switching to a branch whose name collides with a tag no longer fails.**
  After creating a worktree (and branch) at a tag, the branch and tag share a
  name, and git's `%(refname:short)` disambiguated the branch to
  `heads/<name>` — which is not a valid `git switch` argument and never matched
  the worktree, so pressing `s` skipped the "go to worktree?" prompt and died
  with `fatal: a branch is expected, got 'refs/heads/<name>'`. The branch,
  tag, and remote listings now use `%(refname:lstrip=2)`, which yields the bare
  unambiguous name regardless of collisions, restoring both the switch and the
  worktree prompt. A real-git test creates a branch and tag of the same name
  and asserts both listings report the bare name.
- **`gg remote` and `gg checkout` are recognized by the real binary again.**
  Both subcommands had working handlers and were dispatched correctly when
  invoked in-process, but were missing from the CLI command registry that
  `gg` uses to choose between running a command and launching the TUI — so the
  installed binary printed `unknown command "remote"` / `"checkout"`. They are
  now registered. A new guard test parses every `case` arm in the CLI
  dispatcher and asserts each is in the registry, so a future command can't
  drift out of it unnoticed (the in-process tests never exercised that gate).

### Added
- **Compare a commit against your working tree or staged changes.** In the
  Commits panel, the `.` menu now offers *Compare against working tree* and
  *Compare against staged*, opening the files view as a whole-tree diff
  (commit ↔ working copy / index); `enter` on a file diffs that path. First
  slice of GitKraken-style commit comparison; closes commit-ops backlog #2b.
- **Compare two commits.** Mark a commit with `m`, move to another, and the
  Commits `.` menu offers *Compare with marked commit* — a whole-tree diff
  between the two (ordered older→newer). Stage 2 of commit comparison.
- **Compare a selection of commits.** Toggle commits into a `◉` set (Commits
  `.` menu *Add to compare selection*, or `shift+↑/↓`) and pick *Compare
  selection*: two commits show the diff between them, three or more show the
  combined diff of the range (`oldest^..newest`). Stage 4 of commit comparison.
- **`gg compare <left> [<right>]` (CLI).** Print the files that changed between
  two endpoints — a commit-ish, `@staged`, or `@worktree` (right defaults to the
  working tree), one `<status>\t<path>` line each. Stage 5 (final) of commit
  comparison.
- **Maximize a left-column panel (`t`).** Pressing `t` while a small
  left-column panel is focused — the Branches/Remotes/Worktrees tab slot, the
  Files/Tags slot, or Staged — grows that panel to fill the whole left column
  height, hiding the other two, so more of its content is visible; `t` again
  restores the normal split. The pin is sticky (like `z`). While maximized,
  `tab`/`←`/`→` move only between the pinned panel and Commits, and `ctrl+←/→`
  still cycles within the pinned slot's own tab group, re-pinning the new tab.
  `t` on the Commits panel, on a narrow terminal, or while the files view is
  open is a no-op.
- **Move or drop a commit from the Commits panel.** The `.` action menu on a
  non-merge commit of the **checked-out** branch now offers **Move commit up**
  (one step newer), **Move commit down** (one step older), and **Drop commit** —
  each a one-step interactive rebase performed immediately (no editor). The
  rebase bases onto the commit's parent (`sha~1`) or grandparent (`sha~2`),
  reuses the existing dirty-worktree stash, and pauses on a conflict for
  `git rebase --continue`. `engine.InteractiveRebase` now also accepts a
  commit-ish (not just a branch) as its rebase base.
- **Rename or delete a branch from its tip commit.** When the selected
  Commits-panel commit is the tip of one or more local branches, the `.` action
  menu now offers **Rename branch ‹name›** (opens the rename dialog) and
  **Delete branch ‹name›** (with the usual confirm + force-delete prompt) for
  each — bringing branch rename/delete to the commit graph, not just the
  Branches panel. Delete is hidden for any branch that is checked out (the
  current branch or one in another worktree), since git refuses those.
- **Windowed commit graph for deep histories.** The Commits panel now renders a
  fixed-width horizontal *window* of the commit graph (default 8 lanes,
  configurable via `[ui] commit_graph_lanes`) instead of the full lane plane, so
  a repo with a deep merge history (e.g. the Linux kernel, ~300 concurrent
  lanes) no longer pushes the commit text off-screen. A `⋯` marker shows lanes
  beyond each edge of the window. Controls (Commits panel): `<`/`>` narrow/widen,
  `shift+←/→` pan, `=` snap to the selected commit's node — all also in the `.`
  menu. Tunables: `[ui] commit_graph_min_lanes`, `commit_graph_step`,
  `commit_graph_pan_step`, `commit_graph_max_lanes` (clamped to a 320-lane
  ceiling).
- **Edit a file in your editor from the Files panel.** The `.` action menu on a
  Files-panel file now offers **Edit in editor** — it suspends the TUI, opens
  the file in `$VISUAL`/`$EDITOR` (falling back to `vi` on unix / `notepad` on
  Windows), and refreshes the working-tree status when the editor exits. Works
  on any working-tree file (modified, untracked, or conflicted).
- **Add untracked files to `.gitignore` from the Files panel.** The `.` action
  menu on an untracked file now offers **Add to .gitignore** (ignores that exact
  file via an anchored, glob-escaped `/path` line) and **Add extension to
  .gitignore** (`*.ext`, offered only when the file has an extension). Both
  append to the repo-root `.gitignore`, skip a pattern that is already present,
  and leave the change unstaged; the now-ignored file drops out of the panel on
  refresh. The actions appear only on untracked files, since `.gitignore` has no
  effect on tracked ones.

### Changed
- **Friendly startup errors.** Launching `gg` outside a git repository (or with
  `git` missing from `PATH`, or a repo git refuses for "dubious ownership") now
  prints a short, human-readable message — e.g. "this folder is not a git
  repository. Run gg from inside a git repository, or create one here with `git
  init`." — instead of the raw `error: git status failed (exit 128): fatal: …`
  dump. A pre-flight check catches it before the TUI even launches; other git
  failures fall back to git's own message with the runner noise stripped.
- **Commits panel — the branch column fits the longest name now.** The
  branch-identity column sizes to the widest branch label currently loaded
  (capped at 16 chars) instead of a fixed 16, so a short common name like
  `master` no longer leaves a padding gap before the subject; subjects still
  align within the feed, and a longer name paging in grows the column up to the
  cap.
- **The Commits-row reveal shows just the text now.** The inline reveal for a
  truncated commit row drops the graph lanes and the fixed-width identity
  padding, showing only the readable `branch  subject` — the graph is positional,
  so revealing its glyphs in a horizontal strip was meaningless, and the padding
  left an ugly gap between a short branch name and the subject.
- **Truncated-row reveal now renders inline, on the row itself.** When a
  selected row is too long for its panel, the full-text reveal is drawn over
  that row's own line and overflows the panel border to use the whole screen
  width — spilling right, or **left over the adjacent panels** when the row sits
  in a right-hand panel with little room to its right — instead of floating as a
  strip above the row. Only a row wider than the entire screen clips with `…`.
  The reveal fills the whole selected row, so the row's highlight never peeks
  out beside it. The old strip covered the panel's title bar whenever the top
  row was selected, which hid the very context it sat in; the inline reveal
  never does.
- **The commit files tree reveals its truncated rows too.** A long directory
  heading or file row selected in the files tree (`l`) now reveals its full path
  inline, the same way the panels do — previously the tree had no reveal at all.
- **Commit files tree — directory headings elide from the left.** A nested
  directory heading (e.g. `…/api/v3/ApiObject/`) is shortened from the front, so
  the leaf directory stays visible instead of tail-truncating to look identical
  to its parent (`…/api/v3/`) and reading as a bogus duplicate row.
- **Commits panel — the left column shows the branch, not the commit id.** Each
  commit row leads with the branch it belongs to: **bright** when the commit is
  that branch's tip ("the last commit for a given branch"), **grayed** when the
  commit is only that branch's lineage. Long names trim with `…` (select the row
  to reveal the full name in a tooltip). The commit id moves to the **status
  bar** for the selected commit (`⎇ <branch> · # <id>`); copying the full id is
  still on the `.` menu. Filtering the list still matches the full commit id and
  the full branch name even though neither is shown verbatim in the row.
- Internal: unified the popup overlay stack and the full-screen surface stack
  into **one `layer` stack**. `overlay` + `surface` became one `layer` interface
  (`render(m, below)`), the two stacks merged into one push-ordered pile, and the
  three routing sites (dispatch / render / mouse) collapsed their
  `overlayTop`/`stackTop` pair into a single `topLayer()` check; `render` is now a
  bottom-up walk over the open diff (else the panels). No user-facing change. Only
  the decision modal, the conflict process, the action menu, and the full-screen
  diff remain off the stack.
- Internal: the last three centered pop-ups (the help / `?` cheat-sheet viewer,
  reword-commit, rename-branch) now live on the unified overlay stack like the
  rest; the special `?`-cheat-sheet routing collapsed into the one overlay path
  (the cheat-sheet is simply pushed over the switcher, and esc returns to it).
  No user-facing change. Only the decision modal and the action menu remain off
  the stack.
- **Action menu (`.`) wraps around.** Up-arrow on the first row jumps to the last,
  and down-arrow on the last jumps to the first.
- **Conflict resolution is now a process, not a pop-up.** While you resolve a
  merge/rebase, the interface is locked to the resolution flow: it shows the
  conflicted-file list, hands off to the full-screen line editor for both-modified
  files, runs each resolve/continue/abort with a progress indicator, and reports
  failures in place — every other command is inert (no stale key hints) so you
  can't half-do something mid-resolve. It **always** offers a clean exit: **esc**
  cancels the in-flight step, **L** leaves the whole flow (the repo is left as-is;
  resume from the **[x]** notice). The resolver is no longer a window that
  re-opens itself; it is started/resumed with `x` and survives relaunch into a
  half-finished rebase. (Internally: a new TUI `process` slot that owns input,
  drawing, and the jobs it runs — the first of a general mechanism.)

### Added
- **Push a tag.** The `.` menu on the **Tags** tab offers **Push tag** — it pushes
  the tag to a remote, choosing the only configured remote automatically or
  asking which one when there are several. Also on the CLI: `gg tag push <name>
  [<remote>]`. This completes tag support (view, create, delete, checkout, push).
- **Check out a tag.** The `.` menu on the **Tags** tab offers **Check out tag** —
  it asks whether to land on a **detached HEAD** at the tag's commit, create a
  **new branch** at the tag and switch to it, or create a **new worktree** at the
  tag. The branch name (and the worktree directory) are **prefilled from the tag
  name** — the directory is sanitized into a single, OS-safe path segment
  (slashes/reserved characters/Windows device names handled), so worktree paths
  are now safer cross-platform generally. Also on the CLI: `gg tag checkout
  [--branch <name>] <tag>` (the worktree option is TUI-only). Dirty-tree handling
  is git's native `switch` behavior (it carries non-conflicting changes, else
  refuses), not an autostash.
- **Delete a tag.** The `.` menu on the **Tags** tab offers **Delete tag** —
  behind a confirm modal (Cancel always available). Also on the CLI: `gg tag rm
  <name>` (alias `delete`).
- **Create a tag.** The `.` menu on a commit offers **Create tag here** — a popup
  takes a name and an optional message (`tab` between fields); an empty message
  makes a **lightweight** tag, a message makes it **annotated**. Also on the CLI:
  `gg tag create [-m <msg>] <name> [<commit>]` (commit defaults to HEAD).
- **Tags (read).** A read-only **Tags** view lives as a tab in the middle (Files)
  window: `ctrl+←/→` switches **Files ⇄ Tags** while that box is focused (the top
  Branches/Remotes/Worktrees slot still cycles when *it* is focused). Each row
  shows the tag (`●` annotated / `○` lightweight), its short target, and the
  subject; `enter` jumps the Commits cursor to the tag's target commit. New
  `gg tag ls` CLI command lists tags newest-first. First stage of staged tag
  support (create/delete/checkout/push to follow).
- **Reset to this commit (soft / mixed / hard).** The `.` menu on a commit
  offers **Reset to this commit** — moves the current branch to it. A modal asks
  the mode: **soft** keeps the changes since staged, **mixed** keeps them
  unstaged (the default), **hard** discards uncommitted tracked changes (untracked
  files survive; the commits you reset past stay recoverable via `git reflog`).
  Because the Commits panel spans all branches, resetting to a commit that is
  **not on the current branch** asks one more confirmation before moving the
  branch onto it. Also on the CLI: `gg reset [--soft|--mixed|--hard] [--force]
  <commit>`.
- **Revert a commit.** The `.` menu on a commit offers **Revert this commit** —
  creates a new commit on the current branch that undoes the selected one. A
  dirty working tree is autostashed and restored. A conflict drops into the
  existing conflict resolver (resolve, then continue or abort). Reverting a merge
  commit is refused (it needs `-m <parent>`, out of scope for v1). Also on the
  CLI: `gg revert [--on-conflict=keep|abort] <commit>`.
- **Cherry-pick a commit.** The `.` menu on a commit offers **Cherry-pick
  here** — applies that commit onto the current branch as a new commit. A dirty
  working tree is autostashed and restored. A conflict drops into the existing
  conflict resolver (resolve the files, then continue or abort), the same flow
  as a merge/rebase conflict. Also on the CLI: `gg cherry-pick
  [--on-conflict=keep|abort] <commit>`.
- **Create a worktree from a commit.** The `.` menu on a commit offers **Create
  worktree here** — opens the create-worktree dialog based at that commit; you
  type the new branch name (it is not templated) and a worktree is created on that
  branch rooted at the commit.
- **Create a branch from a commit.** The `.` menu on a commit offers **Create
  branch here** — opens the create-branch dialog with the selected commit as the
  start point. (`gg branch create <name> <start-point>` already does this on the
  CLI.)
- **Go to a branch's tip in the commit list.** The `.` menu on a Branches row
  offers **Go to tip in commits** — it moves the Commits cursor to that branch's
  tip commit and focuses the Commits panel.
- **Commits panel — branch in the status line.** When a commit is selected, the
  status line shows `⎇ <branch>` — which branch the commit is from (`git log
  --source`/`%S`, computed in the existing feed walk, no per-hover git call) —
  always visible without occluding any commit row.
- **Compare against working dir.** The `.` menu on any focused commit, staged, or
  shelf file offers **Compare against working dir** — a direct side-by-side diff of
  that version against the same path in the working tree (no second pick).
- **Branches panel — indicators moved to a dynamic left gutter.** The set/solo
  `◉` and head `*` markers now render in a left gutter (width adapts to how many
  indicator types are active) so the set marker is no longer truncated in a
  narrow panel.
- **Commits panel — lane color + list mode.** Each commit's `●` node is colored
  by its graph lane (recycled palette, the standard git-client convention). A new
  `.`-menu toggle **Show as list / Show as graph** renders the feed as a flat
  `●`-gutter list (no connectors) that keeps its per-commit lane color even when
  filtered or re-sorted (where the connected graph is suppressed).
- **Commits panel — multi-branch selected set.** The `.` menu on a Branches row
  now offers **Add to commit view** / **Remove from commit view** to scope the
  Commits feed to a custom set of branches (alongside one-tap Solo and Show all).
  Every branch in the set is marked `◉`.
- TUI: the Commits panel now draws a single-line **commit graph** (Unicode
  rounded box-drawing, monochrome) to the left of each commit — lane layout over
  the all-branches date-ordered feed, so forks and merges are visible. Shown only
  in natural feed order; hidden while the Commits panel is filtered (`/`) or
  re-sorted (`o`), where the topology would be incoherent. Backed by the new pure
  `internal/commitgraph` engine.
- TUI: the popup layer now has a stack (`overlayStack`, mirroring the full-screen
  `viewStack`). A child popup opened from the bookmark (`g`) / shelf (`G`)
  switcher — paste, restore, or the remove-confirm — returns to the switcher when
  closed or after the action succeeds, with the switcher's filter/selection
  intact. The "Paste bookmarked file to a new path" destination is now prefilled
  from the bookmark's path with a `_RESTORED` marker (`config.go` →
  `config_RESTORED.go`; `.gitignore` → `.gitignore_RESTORED`).
- TUI: pressing `?` while the bookmark (`g`) or shelf (`G`) quick-switcher is open
  now shows a **compact cheat sheet** of that switcher's keys, overlaid on the
  still-open switcher; `esc` closes it and returns you to the switcher with its
  filter/mark intact. (Other popups still pass `?` through unchanged.)
- TUI: **Compare against bookmark** — the `.` menu on any file reference (file
  tree, history row, blame, diff, stash files, the Files/Staged/Shelf panels)
  offers **Bookmark this file** and **Compare against bookmark**: pick a bookmark
  from the switcher and the focused file is diffed against it. Bookmarking in the
  history view now targets the **selected commit's** version of the file.
- **Context ops** — branch + commit. `gg branch rename <old> <new>` renames a
  local branch (`git branch -m`; the TUI Branches panel `.` menu offers **Rename
  branch** + **Copy branch name**, and the Remotes panel **Copy branch name**).
  `gg commit reword <commit> -m <msg>` changes a commit's message — HEAD is a
  cheap `git commit --amend`, an older commit replays its branch onto its own
  parent in place (later commits preserved), and the root / off-branch commits
  are refused; the TUI Commits panel `.` menu offers **Rename commit** (a popup
  pre-filled with the full message). Reword reuses the interactive-rebase engine.
- CLI/TUI: **fetch + prune** for remote-tracking refs. `gg remote fetch`
  (`git fetch --all`) updates every remote's tracking refs; `gg remote prune`
  drops tracking refs for branches deleted upstream. On the TUI Remotes tab, `f`
  fetches and the `.` menu offers **Prune**. Both refresh the Remotes list and
  the Branches `(↓N)` behind-counts. (The e2e harness gained a `stdout_excludes`
  assertion to prove a ref was pruned.)
- **Bookmarks** — a persistent registry of richly-addressed file references
  (the live-pointer counterpart to the Shelf's frozen copies). A bookmark stores
  the full **address** it was taken from (worktree/branch/commit/shelf-id/path +
  state — its identity *and* its human display) plus a **content determinator**:
  a blob SHA for permanent content (a committed file, a shelf entry → frozen), or
  live-by-address for a worktree's working/index file (re-read on access). The
  address is the identity, not the SHA — a checksum names content, not origin
  (every empty `.gitignore` collides). Backed by the new `internal/bookmark`
  store (a fixed `Store` interface over a `bookmarks.toml` record registry) and a
  `domain.BookmarkBytes` resolver; jump/compare/paste reuse the existing diff
  engine + `engine.WriteFile`.
  - TUI: a **quick-switcher popup** (`g`) — a type-to-filter list; `enter` diffs a
    bookmark against the current working-tree file, `m`+`m` compares two
    bookmarks, `p` pastes to a typed path, `x` removes (confirms). **Bookmark this
    file** is a `.`-menu action wherever a file is focused (Files → unstaged,
    Staged → index, a commit's file tree / history → committed, the Shelf tab →
    shelf entry).
  - CLI: `gg bookmark add [--rev <commit>] [--staged] [--worktree <path>] <path>...`,
    `gg bookmark list`, `gg bookmark rm <id>`, and
    `gg bookmark paste [--force] <id> <dest>` (`<dest>` required).
- CLI: `gg checkout <remote>/<branch> [-s]` checks out a remote-tracking branch
  as a local tracking branch — fast-forward-safe via the same `SmartCheckout`
  engine op as the TUI's Remotes-tab `c`/`s` (reuses an existing local branch
  only if it fast-forwards; refuses a diverged one); `-s` switches to it. `gg
  remote ls` lists remote-tracking branches. The e2e harness gained a
  `stdout_contains` assertion on `[[run]]` steps to cover command output.
- **Shelf** — a non-git, per-file content store of frozen, content-addressed
  copies that survive even permanent deletion of the source (unlike `git
  stash`). Entries persist per-repo under the machine-local state dir, organized
  into named buckets (the `default` bucket is implicit). Backed by the new
  `internal/shelf` store (a fixed `Store` interface over a content-addressed
  file store) and a shared `model.FileRef` ("a file located somewhere") that
  domain resolves to bytes — so comparing any two file versions and writing a
  copy anywhere as unstaged fall out of the existing diff engine plus the new
  `engine.WriteFile` op.
  - TUI: a fourth left-column tab **Shelf** (`B·R·W·S`, `ctrl+←/→` cycles it)
    lists the default bucket. **Add to shelf** is a `.`-menu action available
    wherever a file is focused (Files → unstaged, Staged → index, a commit's
    file tree / file history → that commit). On the tab, `enter` diffs a shelved
    copy against the current working-tree file; the `.` menu offers **Restore
    to…** (writes the copy to a path you type — a destination is mandatory, with
    an Overwrite/Cancel confirm) and **Remove from shelf**.
  - CLI: `gg shelf add [--staged|--rev <commit>] [--bucket <name>] <path>...`,
    `gg shelf list [--bucket]`, `gg shelf rm <entry>`, and
    `gg shelf restore [--force] <entry> <dest>` (`<dest>` required; `--force`
    overwrites an existing differing file, else it refuses).
- CLI: `gg discard [--yes] (--all | <path>...)` discards unstaged changes —
  reverting tracked edits (staged hunks kept) and deleting untracked files —
  through the same engine operation as the TUI's `d`/`D`. Requires `--yes` (or a
  y/N prompt on a terminal); `--all` refuses while the repo is conflicted, and a
  named path must appear in `gg status` (a conflicted path is rejected).
- TUI: new **Remotes** tab — a third tab in the shared left-column slot
  (`Branches · Remotes · Worktrees`) listing remote-tracking branches
  (`refs/remotes`, with the per-remote `HEAD` symref filtered out). `ctrl+←/→`
  now cycles all three tabs; the active tab is spelled out and bracketed in the
  slot header while the inactive tabs show as single-letter markers (`B`/`R`/`W`)
  so all three fit the narrow column. Local **Branches** rows now show a `(↓N)`
  indicator when the branch is behind its upstream. (Commit preview and
  fetch/prune land in follow-ups.)
- TUI: **checkout from the Remotes tab** — `c` materializes the selected
  remote-tracking branch as a local tracking branch (staying on the current
  branch); `s` does the same and switches to it. Both are fast-forward-safe: an
  existing local branch is reused only when it fast-forwards to the remote ref,
  and a diverged branch is refused (never clobbered). `s` autostashes like a
  normal switch.
- TUI: **discard unstaged changes** on the Files panel. `d` discards the marked
  files (or, with nothing marked, the cursor row) — reverting tracked edits
  (keeping any staged hunks) and deleting new untracked files; `D` discards
  **all** unstaged changes. Both prompt for confirmation first. Conflicted files
  are excluded from `d`, and `D` refuses while the repo is conflicted.
- TUI: pressing `s` on a branch that's already checked out in **another
  worktree** now opens a modal offering to **jump to that worktree** (re-root
  the UI and `cd` there on exit), instead of failing with git's "already checked
  out" error. Choosing *cancel* / `esc` does nothing; branches not checked out
  elsewhere still `SmartSwitch` as before.

### Fixed
- TUI: the `/`-search input now rides its **own line beneath the title** in the
  commit files view and in every list pop-up, instead of being appended after the
  title. A long commit subject used to push the search box off the right edge, so
  you couldn't see what you were typing; the query now stays visible regardless of
  title length.
- TUI: cross-store **compare** now stacks instead of vanishing. Pressing `c` in
  the bookmark switcher (compare against a shelf entry) — or `c` in the shelf
  switcher (compare against a bookmark) — opens the other switcher *on top of*
  the first, so `esc` in it returns you to the switcher you started from. It
  used to close the originating switcher before opening the picker, dropping you
  to nothing on `esc`.
- TUI: in the commit files view, `/` now searches the **focused** column. With
  the commit list focused it filters the commits (it used to always filter the
  file tree, regardless of focus); with the tree focused it filters the files as
  before. Committing a commit search (`enter`) reloads the tree for the now-
  selected commit, so "search commits → see its files" needs no extra keypress.
- TUI: the bookmark quick-switcher (`g`) is now truly **global** — it opens from
  every navigable window (the file tree, diff, history, blame, and stash views),
  not just the base panels. Previously each of those windows swallowed `g`
  before it reached the switcher. Once open, the popup is rendered and receives
  keys above whatever window it was launched from.
- TUI: the hunk picker (conflict resolve / `H` staging) now shows a **column
  header** labelling which side is `current`/`incoming` (or `index`/`working`),
  with the active side — the column the cursor edits — highlighted, so the two
  panes are no longer ambiguous. Its action hint also **wraps** across lines
  instead of being truncated at the screen edge, so no command is ever cut off.
- TUI: blaming a commit from a file's history (`b` in the history view) now
  blames the file under the name it had **at that commit**, following renames
  and copies. Previously it always passed the file's current name, so blaming a
  commit that predated a rename failed with `git blame` exit 128 (`fatal: no
  such path … in <sha>`).
- TUI: in the blame view the commit/author/age gutter is now a **frozen left
  column**: `z` wrap mode wraps only the code body (long lines no longer bleed
  across the author column), and scroll mode pans the content while the gutter
  stays put (it used to slide the whole row, sweeping the gutter off-screen).
- TUI: a status-bar message (notably an error like switching to a branch already
  checked out in another worktree) no longer lingers forever — it now clears on
  the next key interaction when idle, so it reflects the most recent action
  instead of persisting across navigation and reloads.

### Changed
- Internal: migrated the worktree, commit, repo, settings, branch, pair-op,
  stash, and stash-action popups onto the unified overlay stack (no
  user-facing change; commit/stash/stash-action popups now also swallow mouse
  like the other dialogs, and the async amend-prefill now stacks the commit
  popup on the overlay layer instead of relying on dispatch shadowing).
- TUI: the **Commits panel now shows all local branches by default**, in date
  order, with branch/HEAD labels on commits (‹*current›‹branch›). The `.` menu on
  the Branches panel offers **Solo this branch** (scope the feed to one branch;
  re-run to un-solo), and **Show all branches** (from the Branches *or* Commits
  menu, when scoped) clears it. The panel header shows the mode —
  `Commits (all)` / `Commits (solo: <branch>)`. The walk is `git log --branches
  --date-order` (paged), supersede-cancellable on giant repos; commits carry
  `%D` ref decorations.
- TUI: the **shelf is now a global `G` quick-switcher popup** (mirroring the
  bookmark `g` popup), replacing the Shelf left-column tab. In it: `enter` diffs
  the entry vs the working-tree file, `p` restores to a typed path, `m`+`m`
  compares two entries, `x` removes (confirms), `/` filters, `z` cycles display
  mode. New cross-store compares: the `.` menu on any file offers **Compare
  against shelf** (alongside Compare against bookmark), and `c` in either popup
  compares the highlighted item against one picked from the other popup
  (bookmark↔shelf). The diff handoff (`openPickerDiff`) clears the surface stack
  so the diff shows even when opened over a history/blame view.
- TUI: the Branches panel now shows each worktree-backed branch's **worktree
  path** in `()` (replacing the `◫` glyph), so you can see where a branch is
  checked out — including the current worktree.
- TUI: **Bookmark this file** / **Add to shelf** now work from a working-tree
  blame/history view (`b`/`h` on a working-tree file). `focusedBookmark` derives
  the worktree/branch from the Model for the `rev==""` case instead of bailing
  out — matching the working-tree diff-view capture.
- Shelf entries now read like bookmarks. Each entry stores a structured
  **origin** (the shared `model.FileAddress` — worktree/branch/commit/state)
  captured at shelve-time and renders `<container> / <state-or-commit> / <path>`
  in the TUI Shelf tab and `gg shelf list`, instead of the terse
  `[source] path #sha`. `gg shelf add` records the worktree/branch it was taken
  from. (`BookmarkState` is renamed `model.FileState`, now shared by both.)
- TUI: the bookmark switcher popup (`g`) now renders through the windowed list
  primitive like the repo switcher — `z` cycles cutoff/wrap/scroll, `shift+←/→`
  pans in scroll mode, the viewport scrolls to keep the selection in view, and
  long rows no longer wrap uncontrolled.
- TUI: the decision modal (e.g. "merge … hit conflicts") now renders centered
  over the interface instead of standalone in the top-left corner.
- TUI: in the conflict resolver (`x`), the whole-file conflict keys are now
  **`C`** keep current / **`i`** keep incoming (were `o`/`t`), matching the hunk
  picker's `current`/`incoming` mnemonic.

### Added
- TUI: the hunk picker (conflict resolve / `H` staging) now reads long lines —
  **`z`** cycles the display mode (**scroll** default → wrap → cutoff) and
  **shift+←/→** pans in scroll mode, matching the rest of the app's windows. The
  picker also scrolls vertically now, so large hunks no longer run off-screen.
- TUI: **hunk/line staging** — press `H` on a file in the Files panel to open a
  GitKraken-style staging picker (the same surface as the conflict resolver).
  Per hunk: stage the whole working-tree side (`i`), keep the index side (`c`),
  or `space` to stage individual lines (in pick order); `C`/`I` apply to all
  hunks; `enter` stages the selection — the working tree is never modified (only
  the index). `space` still stages the whole file.

#### TUI action menu (.)
- **`.`** opens an action menu listing every action available in the current
  context; press the action's key to run it, or `↑`/`↓` + `enter` (`/` filters,
  `z` cycles display mode). New `[ui] footer_actions` and `[ui] menu_actions`
  config lists (action ids; unset/empty = show all) choose which actions appear
  in the footer bar versus only in the menu.
- TUI `.` action menu: **Copy commit id** (Commits panel), **Copy file path** and **Copy file name** (Files/Staged panels) — written to the clipboard via OSC 52.
- The `.` action menu now lists only **context actions** (the selected row's actions first, then panel/window actions); whole-app actions are no longer included (they remain in the footer with their own hotkeys). The `[ui] menu_actions` allowlist now selects/orders among context actions only.
- The `.` action menu now opens **inside every navigable window** — the commit/stash file tree, the diff view, file history, and blame — not just the panel layout. In a window it offers that window's copy actions (Copy file path / file name, and Copy commit id where a commit is in view); the stash list adds **Copy stash ref**.

- TUI: **conflict hunk picker** — press `enter` on a both-modified file in the
  `x` conflict resolver to open a GitKraken-style region/line editor. Per
  conflict region: take the whole **current** or **incoming** side (`c`/`i`),
  or `space` to pick individual lines from either side (they land in the result
  in pick order); `C`/`I` take all regions one way; `←/→` switch side, `↑/↓`
  move the line cursor, `n`/`p` jump regions, `enter` applies once every region
  is resolved. The whole-file resolver's labels are now **current/incoming**
  (clearer than ours/theirs, which invert during a rebase).

#### TUI Files / Staged split
- The Status panel is now two panels: **Files** (working-tree changes —
  unstaged, untracked, and conflicts) and **Staged** (the index). `space` stages
  from Files and unstages from Staged; a partially-staged file shows in both.
  Each row shows a **single status letter for that panel's own side** (not git's
  two-byte code): Files shows the working-tree state (a new untracked file → `A`,
  a conflict → `U`, otherwise `M`/`D`), Staged shows the index state
  (`A`/`M`/`D`/…). So a partially-staged `MM` file reads `M` in Files and `M` in
  Staged — each letter describing only that window.
  `enter` on a Files row diffs index → working tree (the unstaged delta); on a
  Staged row it diffs HEAD → index (the staged delta), so the two panels show
  the unstaged and staged halves of a partially-staged file as disjoint diffs
  that match each row's status letter. Each panel header shows its file count. On
  a short terminal the Staged panel is dropped (Branches/Worktrees tab over
  Files).

#### TUI tabbed Branches/Worktrees
- The Branches and Worktrees panels are now one tabbed left-column slot —
  **`ctrl+←/→`** switches the active tab (and focuses it); each tab keeps its
  own selection, sort, and filter. The active tab is shown in the slot's header
  (`[Branches] Worktrees` / `Branches [Worktrees]`).

#### TUI window display modes
- Every list/tree/text window (panels, stash list, files tree, file history,
  blame) **and every list popup** (repo switcher, help, conflict resolver,
  settings, pair-op, stash actions) now shares one rendering primitive with
  three switchable text display modes — **cutoff** (default; long rows truncate
  to one line), **wrap** (rows wrap onto multiple lines), and **scroll** (rows
  stay full, panned horizontally). Press **`z`** to cycle the focused window's
  mode; in scroll mode **`shift+←/→`** pans. Each window remembers its own mode.
- The diff view's existing long-line cycle moved from `w` to **`z`** so one key
  means "display mode" everywhere. The two worktree-create keys (`w`
  existing-branch, `W` new-branch) are unchanged.

#### Interactive rebase (engine + scriptable CLI + TUI editor)
- `gg rebase -i --plan <file> <newbase>` drives an interactive rebase from a
  plan (pick/reword/squash/drop + reorder), executed via git's interactive
  rebase with gg acting as the sequence editor. Squash composes a combined
  message (target subject + each squashed commit's message line-by-line). The
  working tree is preserved across the rebase (stash-wrap); conflicts pause for
  `git rebase --continue` or `--on-conflict=abort`.
- TUI: mark two branches (`m`, `m`) on the Branches panel and choose
  **Interactive rebase {marked} onto {selected}** to open a GitKraken-style
  editor — per-row pick/reword/squash/drop, reorder with `ctrl+↑/↓`, `enter`
  starts, `R` resets, `esc` cancels. Reword opens an inline title+description
  editor; squash composes the combined message; the working tree is preserved.

- TUI: a conflicted repo shows a status-bar notice (`⚠ N conflict — press [x]
  to resolve`) that names the source of the conflict — `⚠ N conflict merging
  <branch> into <branch>` or `… rebasing <branch> onto <branch>` (the resolve
  popup shows the same phrase as a subtitle); a stash-pop or other untracked
  source shows the bare notice. `x` opens a resolution popup that resolves each
  unmerged file at the whole-file level — keep ours/theirs/base, keep-modified,
  delete, or mark-resolved (the offered keys adapt to the conflict type), plus
  `A` to mark all resolved and `c`/`a` to continue/abort an in-progress merge or
  rebase. The popup reopens after each action until the tree is clean. Partial
  (hunk/line) resolution is a later feature.
- TUI: `m` multi-marks files in the Status panel; `s` opens a stash-create popup
  (name defaults to `WIP on <branch>`, a checklist of unstaged/untracked files,
  `ctrl+s` stashes the checked ones).
- TUI: `S` opens a stash list window in the right column; `l` shows the selected
  stash's files in the tree (diff / history `h` / blame `b`, like commit files);
  `enter` opens an action popup to apply, pop, or drop the selected stash.
- CLI: `gg stash` gains `list`, `apply [<ref>]`, `pop [<ref>]`, `drop [<ref>]`
  subcommands, plus `-u` and `-- <paths>` on push. A conflicting apply/pop exits
  non-zero and keeps the stash. (agentskill v8)

### Fixed
- TUI: the repo switcher (`R`) no longer wraps long repository paths onto
  multiple lines — entries render as clean single lines (cutoff), with `z` to
  switch to wrap/scroll when you want the full path.
- Diff view: a working copy with CRLF line endings (e.g. a Windows checkout
  under `core.autocrlf`) no longer shows the whole file as changed. The diff
  compared `git show` (LF) against the raw on-disk bytes (CRLF), so every line
  differed by a non-printing carriage return while rendering identically; the
  line-alignment engine now treats a trailing `\r` as not part of line identity,
  matching `git diff` and how the rows are drawn.
- Status bar: failures (e.g. a stash apply that would overwrite local changes)
  now render as a bold white-on-red bar instead of the same plain text as the
  key hints, so an error is no longer easy to miss.
- Stash file tree: a stash's files are now listed once. A stash commit is a
  merge of its HEAD and index parents, and the old `diff-tree -m --first-parent`
  double-listed a file that differs from both parents; the commit-files query
  now takes the first-parent diff via `git log` (also covers any merge commit).
- Panel filter (`/`): `↑`/`↓` (and `pgup`/`pgdn`) now move the selection through
  the filtered rows while still typing the query — an incremental picker, like
  the repo switcher. Previously arrows were ignored until you pressed `enter`,
  so the cursor appeared stuck on the top match.
- Blame view: source rows are now tab/control-sanitized and padded to full
  width, fixing scroll artifacts (stale text and orphaned highlight bars left
  behind when moving up/down).

### Changed

#### Diff view change counter
- The diff view header now shows `change <n>/<total>` — which difference is
  currently displayed and how many there are in the file.

#### `q` quits only from the home screen
- Pressing **`q`** now quits the app **only on the base (home) layout**. In the
  diff, file-history, blame, and commit-files views `q` is inert — **`esc`** is
  the back key (it closes the surface and returns to the previous layout) and
  **`ctrl+c`** remains the universal quit. This prevents accidentally quitting
  the whole app while reading a diff or browsing history.

### Added

#### Commit & amend (`c` / `C`)
- `c` opens a commit popup with a **title** and a multi-line **description**,
  and commits the staged index. `tab` switches fields, `enter` moves title →
  description (and inserts newlines in the body), `ctrl+s` commits, `esc`
  cancels. Empty title is refused; `c` with nothing staged is a no-op.
- `C` **amends** the last commit: the same popup opens pre-filled with HEAD's
  message, so `ctrl+s` rewrites the message and folds in whatever is currently
  staged (stage with `space`, then `C`). No-op when there is no commit yet.
- CLI: `gg commit --amend` rewrites the last commit; with no `-m` it reuses the
  existing message.

#### Staging (`space` in the Status panel)
- `space` on a Status-panel file stages it (`git add`), or unstages it
  (`git restore --staged`) when it is already fully staged; conflicted files
  are skipped (resolution lands with the conflict feature). The Status panel
  refreshes on its own without a full reload.

#### Rebase (`gg rebase` + the TUI pair-op)
- `gg rebase [--branch <b>] [--on-conflict=keep|abort] <newbase>` and the TUI
  Branches mark-and-pair **"Rebase {marked} onto {selected}"** operation replay
  a branch's commits onto a new base. Worktree-aware: rebases in place, in the
  worktree that has the branch checked out (you stay put), or autostashes and
  switches to it. A conflict pauses the rebase — `keep` leaves it for
  `git rebase --continue` (exit 1), `abort` runs `git rebase --abort` (exit 0).

#### Diff view: long-line modes (scroll / wrap / truncate)
- The diff view now opens in **horizontal-scroll** mode by default: long lines
  pan with `←`/`→` (`0` resets; `‹`/`›` mark off-screen text), step from the new
  `[ui] hscroll_step` (default 8). `w` cycles scroll → wrap → truncate; the mode
  shows in the hint and is remembered for the session.

#### File blame view (`b`)
- Press `b` on a Status-panel file, a files-view tree row, or inside the diff
  view to open a **Blame** view: the file's content with each line tagged by the
  commit that last changed it. Consecutive lines from the same commit collapse
  into one gutter remark (short hash, author, compact age); uncommitted lines
  show `(uncommitted)`. `↑`/`↓` move the line cursor; `enter` opens that commit's
  file history; `esc`/`b` go back. From the History view, `b` blames the file at
  the selected commit — closing the history↔blame cross-link.
- The second consumer of the TUI **view stack** (after history).

#### File history view (`h`)
- Press `h` on a Status-panel file, a files-view tree row, or inside the diff
  view to open a **History** view: the commits that touched the file on the left
  (newest first), the file's diff at the selected commit on the right. `↑`/`↓`
  move between commits (the diff reloads); `esc`/`h` go back. Rename-following
  via `git log --follow`; history depth caps at 200 commits for large repos.
- Built on a new full-screen **view stack** — the first piece of the TUI layout
  layer. Surfaces pushed on the stack own the screen and input; `esc` pops one
  level, revealing the surface beneath. (Migrating the existing surfaces onto
  the stack is a follow-up.)

#### Diff view: partial mode + change navigation
- The full-screen diff view gains a **partial mode** (`f` toggles): show only
  changed lines plus 3 lines of context, collapsing long unchanged runs into a
  fold marker — GitHub's split-diff style. The choice is remembered for the
  session.
- `n` / `p` jump to the next / previous change (aliases of `ctrl+↓` / `ctrl+↑`).
- A diff now opens scrolled to the first change instead of the top.

#### Diff view: intraline emphasis + commit-diff cache
- Changed lines now show **GitHub-style intraline word emphasis** — the exact
  words that differ are highlighted within a changed line, not just the whole
  line.
- **Commit diffs are cached**: re-opening the same file in a commit issues no
  further `git show` and skips re-alignment — the diff for an immutable commit
  is computed once. Working-tree diffs still reflect live edits (never cached).
- New `internal/cache` package: a generic, injected, two-bound in-memory LRU
  cache factory (entry-count **and** byte-budget eviction, so it can't eat
  memory), reusable for future heavy reads. Wired today only for diffs.

#### Diff view: word-wrap toggle
- `w` in the diff view word-wraps long lines across multiple rows (the two
  panes stay aligned) instead of truncating them with `…`. Default off,
  remembered for the session, and the view re-wraps when the terminal resizes.

#### Domain layer & repo gate
- New `internal/domain` command layer: both frontends now run engine
  operations through `domain.Execute`, which serializes them per repository
  on a three-mode reservation gate (`internal/repogate`: Read / RefWrite /
  TreeWrite, writer-preferring FIFO, keyed by git common dir so linked
  worktrees share one gate). Reservations are held across user decisions —
  the exclusion unit is the whole operation, not one git call. Background
  pulls hold only a ref-write reservation and escalate at a safe boundary
  when the user chooses checkout-and-resolve. Queued reservations emit
  "gate wait" spans, and a TUI op's context is now cancelled when the
  program exits. Foundation for concurrent operations (workspace group
  sync, MCP); no behavior change for single operations.
- Stage 2: the TUI startup load and the CLI's status/worktree reads now run
  as **domain queries** (`Snapshot`, `Status`, `Worktrees`) under a Read
  reservation. `Snapshot` fetches the seven startup reads in parallel
  (collapsing sequential startup latency to the `git status` long pole) and
  coalesces concurrent identical reads with a singleflight group; a load
  generation counter drops a stale in-flight snapshot so a superseded load
  can't paint over a newer one.
- Stage 3: the Commits panel is backed by a domain `CommitFeed` read-model and
  loads history **on demand** — no more 50-commit cap. Scrolling toward the
  end pages in more (50 initial, 200 per page) through the gate; the panel
  label shows `Commits N+` until history is exhausted, then `Commits N`. The
  feed is the single source of truth for commits (`Snapshot` no longer reads
  them); `git log` gained a `--skip` offset.
- Stage 4: `engine.OpDeps.Repo` is now a `GitOps` interface (operations are
  decoratable and mockable). The TUI and CLI no longer import `internal/git` —
  the last raw reads (`ShowFile`, `CommitFiles`, `TopLevel`, `CurrentBranch`,
  `GitCommonDir`) go through gated domain queries, enforced by an import-guard
  test. Concurrent git subprocesses are bounded (process-global ceiling of 8).

#### Side-by-side diff view
- TUI: `enter` on a Status-panel file opens a full-screen dual-pane diff
  (old version left, new right, aligned and highlighted): HEAD → working
  tree. Untracked files render all-added; deleted files all-removed.
- `enter` on a file in the commit files view (tree side focused) shows that
  file's change in the viewed commit (first parent → commit; renames diff
  old path against new).
- `↑/↓` scroll, `pgup/pgdn` page, `ctrl+↑/↓` jump between change blocks,
  mouse wheel scrolls, `esc` closes back to where you were.
- New pure package `internal/textdiff` (Myers line alignment with size
  guards) — the comparison engine the M3 conflict editor will reuse.

#### Mouse focus & wheel
- TUI: left-click focuses the window under the cursor and selects the
  clicked row (files view included: a tree click moves the tree cursor, a
  commits click moves the commit selection through the follow-live reload).
  The mouse wheel scrolls the list under the cursor — focus untouched —
  stepping by the new `[ui] wheel_step` config entry (default 3,
  defaults→global→repo overlay). Mouse input is ignored under popups and
  the decision modal. New project skill `adding-config-entries` documents
  the config system.

#### Arrow-key window focus
- TUI: `←`/`→` switch focus horizontally — `→` from a left panel focuses
  Commits, `←` returns to the last-focused left panel. Inside the commit
  files view, `←`/`→`/`tab` switch between the file tree and the commit
  list; vertical movement follows the focused side and `ctrl+↑`/`ctrl+↓`
  always scroll the tree. Focus is visible: the border and row highlight
  follow it.

#### Commit files view
- TUI: `l` on the Commits panel shows the selected commit's changed files as
  a directory-grouped tree in the left column (replacing the three left
  panels while open). Follow-live: j/k keeps moving through commits and the
  tree reloads for each one. `/` searches file paths, ctrl+↑/↓ / pgup/pgdn /
  mouse wheel scroll, esc/`l` close. Merge commits show their first-parent
  diff; renames render as `R old → new`.

#### Contextual footer
- TUI: the footer now shows only the keys that work right now — panel/row
  specific actions first (`[s]witch` hides on the checked-out branch,
  `[enter] switch`/`[d]elete` hide on the current worktree, the `m` hint
  reads mark/unmark/pair to match the mark state), then the global tail.
  While an operation runs it collapses to `[tab] [?] [q]`; filter input
  shows its own line. Availability predicates are shared between the key
  dispatch and the footer, so a shown key always works — and `s`/`d` on the
  checked-out branch or `d` on the current worktree are now clean no-ops
  instead of operations git rejects.

#### Mark-and-pair operations + SmartMerge
- TUI: `m` marks a row; `m` on a second row of the same panel opens a
  pair-operation picker (generic per-panel registry). Branches offer
  **Merge** (worktree-aware SmartMerge: merges in place, in the worktree
  that has the target checked out, or autostash+switch+stay) and a
  disabled Rebase placeholder. `esc` clears the mark before the filter.
- CLI: `gg merge [--into <target>] [--on-conflict=keep|abort] <source>`.
  New `merge-conflict` decision (`keep-conflicts`/`abort`) shared across
  frontends. Embedded using-gg agent skill v5.

#### Help window
- **Help window**: `?` opens a searchable list of every key binding, grouped
  by context. `/` searches (panel-consistent); ↑/↓ or j/k, ctrl+↑/↓,
  pgup/pgdn, and the mouse wheel scroll; `q`/esc close. Built on a new generic read-only content popup (`contentPopup`)
  reusable for future viewers. Mouse reporting is now enabled while gg runs
  (shift+drag for native terminal text selection).

#### Performance log
- Global `--time-track <file>` flag (TUI + every CLI command): appends one
  redacted JSON span per process start, git subprocess, and engine operation.
  Same span schema as `gg inspect --trace` and the panic dump. Embedded
  using-gg agent skill v4.

#### Truncation tooltip
- TUI: when the focused panel's selected row is too wide and ellipsized, a
  floating strip directly above the row shows its full text (all four list
  panels; wraps up to 3 lines; suppressed under modals/popups).

#### Worktree for an existing branch
- `w` on the Branches panel now creates a worktree that checks out the
  **selected existing branch** (no new branch); `W` opens the previous
  template-driven popup (new branch + worktree). CLI:
  `gg worktree add --branch <name>`. Embedded using-gg agent skill v3.

#### Branch management
- Branch management: `b` (create-branch popup) / `B` (create and smart-switch)
  / `d` (delete with confirm + unmerged force fork) on the TUI Branches panel,
  and `gg branch create <name> [<start>]` / `gg branch delete [--force] <name>`
  in the CLI. The embedded using-gg agent skill is now v2.

#### E2E harness
- **E2E scenario harness** (`e2e/`): declarative TOML scenarios build real git
  repos (optionally served over real HTTP via `git http-backend`), run gg CLI
  commands in-process, and assert user-visible state — files, branches, stashes
  and their content, sync state, history shape. 17 scenarios cover SmartSwitch,
  SmartPull (ff/rebase/merge/abort/conflict/background/worktree), stash,
  commit+push, undo, and worktree add/remove. New agent skill:
  `.claude/skills/writing-e2e-scenarios/`.
- 8 more scenarios (s18–s25) covering `gg branch create/delete` (start points,
  guards, the unmerged fork with and without `--force`) and
  `gg worktree add --branch` (existing-branch checkout, guards, usage errors);
  the skill's contract table gained the three new command rows.
- **Fix** `gg worktree remove <relative-path>`: a repo-top-relative path now
  matches regardless of process cwd (found by the e2e corpus; matters for
  in-process frontends like the future MCP server).
- **Staged test runner** `./test.sh` / `test.cmd`: quality gates (vet+gofmt)
  → unit tests → e2e scenarios last; `race` target for the pre-merge gate,
  `unit`/`e2e` to run one stage.

#### Foundation & engine (M1)
- Frontend-agnostic core **engine**: the `Operation` contract with a streamed
  `Event` union (`Progress`/`GitLine`/`DecisionNeeded`/`Timing`/`Done`) and a
  `Decider` for mid-flight, option-list-only forks.
- Thin git verb layer (`internal/git`) over a `gitcmd` argv builder and a
  `gitexec` process runner (with a `FakeRunner` for tests).
- Smart operations: `SmartPull` (worktree-aware divergence decision tree),
  `SmartSwitch` (auto-stash/restore), `Commit`, `Push`, `Stash`, and a
  ref-only `UndoLastCommit`.
- Observability: span ring buffer, tracing, redaction, and a panic debug dump
  (`gg inspect`, `--debug-dump`, `--trace`).
- Interactive **TUI** (Bubble Tea): size-aware multi-panel layout, a modal
  Decider, and a panic-safe dump on crash.

#### CLI (M2)
- Scriptable commands: `gg status`, `commit`, `pull` (`--background`,
  `--on-conflict`), `push`, `switch`, `stash`, `undo`.
- Forks resolved by flags, an interactive stdin prompt, or a clear error when
  neither is available; unknown-subcommand guard.

#### Worktree management (M2)
- TOML config (`.gg.toml`) with field-level overlay and worktree branch/path
  **templates** (`<parent-branch>`, `<repo>`, `<date:…>`, `<seq:…>`, `<user:…>`);
  per-repo `<seq>` counters in `<git-common-dir>/gg/state.toml`.
- **Create**: TUI `w` create popup (live preview, editable name) and `W`
  create-and-switch; `gg worktree add [<start-point>]`; shared resolution in
  `internal/worktree`.
- **Switch**: `enter` on the Worktrees panel re-roots the TUI into the selected
  worktree; `gg shell-init [bash|zsh|fish]` follows the switch with a real `cd`
  via `--cwd-file`.
- **Delete**: TUI `d` on the Worktrees panel and
  `gg worktree remove [--with-branch] [--force] <path>`. Reactive-force model —
  choose worktree-only vs. worktree+branch up front, then force is offered only
  when git refuses (dirty tree or unmerged branch). Engine guards refuse
  removing the current or primary worktree.

#### TUI list UX
- `shift+tab` cycles panel focus backwards; `pgup`/`pgdn` move the selection by
  25% of the focused panel's viewport.
- `o` cycles a panel's sort order (`default → name ↑/↓ → date ↑/↓`) — each
  panel defines its own name/date semantics (branches: committer date;
  worktrees: HEAD commit date; status files: mtime; commits: commit time).
  Branches default to newest-first.
- `/` filters any list panel by case-insensitive substring (`enter` keeps the
  filter, `esc` clears it); selection, paging, and all action keys operate on
  the filtered, sorted view.

#### Repo switcher
- gg auto-records every repository it opens in a machine-local MRU registry
  (`~/.local/state/gg/repos.toml`); dead paths are pruned automatically.
- TUI: `R` opens a switcher popup — filter as you type, `enter` re-roots into
  the chosen repo (the shell follows via `--cwd-file`), `ctrl+d` forgets an
  entry.
- CLI: `gg repo list` and `gg repo switch <query>` (unique substring match
  prints the path and writes `--cwd-file` so a wrapped shell `cd`s there).

#### Agent init
- `gg init` detects installed AI coding agents (Claude Code, Junie, Codex,
  OpenCode, Cursor, AGENTS.md, …) and installs an embedded "using-gg" skill
  teaching them to drive git through the gg CLI. Already-installed targets are
  checked by default (applying refreshes them); new agents are explicit
  opt-in. `--all`, `--update`, `--agents <ids>`, `--list` for scripting.
- TUI: `,` opens a Settings popup with the same agent-skill picker.
- The skill ships inside the gg binary (version-marked); installed copies
  change only when a newer binary's init runs.

#### Developer tooling
- Project skills in `.claude/skills/`: `adding-features` (engine→TUI→CLI wiring
  checklist for new operations/commands) and `adding-tui-windows` (panel vs
  popup vs modal taxonomy and wiring), both validated against baseline runs.

[Unreleased]: https://github.com/gigagit/gg
