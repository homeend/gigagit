# Agent session history — Design Spec

**Date:** 2026-12-23
**Status:** Approved (2026-12-23)
**Scope:** gg remembers every agent conversation started from it. A window on
a global key lists them, searches them and resumes one. TUI first, gg web second.

---

## Intent

gg starts agents (Claude, Junie, Codex, …) in consoles. When gg closes, its
list of sessions is gone. The conversations still exist, but only inside each
agent, by id and per directory. The user wants to start gg, press one key, find
any session ever started from gg by searching, and be back in it.

## What the user sees

**alt+r** opens **Agent sessions** from anywhere, also from inside a bound
console. The cursor is in the search box at once.

By day (the first view):

```
╭ Agent sessions ─ by day · all repositories ──────────────────────────────╮
│ > _                                                                      │
│ Today                                                                    │
│   [gigagit]                                                              │
│     feat/session-history  …/worktrees/session-history                    │
│       └ ● Claude (yolo) [spec]  Agent session history     yolo  idle 3m  │
│     main  /work/gigagit                                                  │
│       └ ○ Codex  why does the race gate time out                 09:12   │
│   [gg-notes]                                                             │
│     main  /work/gg-notes                                                 │
│       └ ○ Junie  add the anchors page                            08:40   │
│ Yesterday                                                                │
│   [gigagit]                                                              │
│     fix/workspace-filter  (worktree removed)                             │
│       └ ○ Claude  Branch filters per repository                  23:51   │
│ enter resume · ctrl+y other mode · tab by repository · ctrl+s scope · …  │
╰──────────────────────────────────────────────────────────────────────────╯
```

By repository (after **tab**): the same rows, repository first, then day.

```
│ [gigagit]                                                                │
│   Today                                                                  │
│     feat/session-history  …/worktrees/session-history                    │
│       └ ● Claude (yolo) [spec]  Agent session history     yolo  idle 3m  │
│   Yesterday                                                              │
│     fix/workspace-filter  (worktree removed)                             │
│       └ ○ Claude  Branch filters per repository                  23:51   │
│ [gg-notes]                                                               │
│   Today                                                                  │
```

- Only session rows can be selected. Branch and session rows look like the
  Branches tab: `└ ●` running, `└ ○` not running.
- The day is the day the session was **last used**, in local time: Today,
  Yesterday, then the date. Newest first at every level.
- The chosen view (day or repository) is remembered.

### Search

- Typing filters at once. The match covers title, session name, agent, branch,
  repository, worktree path and the word `yolo`, with the search syntax of the
  file finder (`fuzzy`: space = and, `'exact`, `!not`).
- Groups stay. Groups without a match disappear.
- The cursor moves to the best match, so "type, enter" resumes it.
- With an empty search the cursor is on the newest session.

### Keys

| Key | Does |
|---|---|
| typing | search |
| up / down, pgup / pgdn | move between sessions |
| enter | open the session if it runs, else resume it in the mode it had |
| ctrl+y | resume in the other mode (normal ↔ yolo); the record keeps the new mode |
| tab | by day ↔ by repository |
| ctrl+s | all repositories ↔ only the open workspace (or repository) |
| ctrl+x | forget the row; asks first, "Cancel" is the default. The agent keeps its conversation |
| ctrl+t | maximize |
| esc | clear the search, then close |

### Workspaces

- The window opens on **all repositories**, whether or not a workspace is open.
- With a workspace open, its members come first in the by-repository view and
  within each day.
- Resuming a session of a member stays in the workspace and moves to that
  member. Resuming one of another repository switches to it and leaves the
  workspace, exactly as ctrl+\ does today.

## What a row is

**One row is one conversation, not one launch.**

- `/clear` in Claude starts a new conversation in the same console: the old row
  becomes `○`, the new one is `●`.
- Resuming updates the same row; it never adds a second one.
- A conversation is stored after its first prompt. A console opened and closed
  without a prompt leaves nothing: there is nothing to resume.

| Started from | Listed |
|---|---|
| **Start agent**, in the TUI or gg web | yes |
| An agent the user types into a gg **terminal** (Open terminal) | yes, see below |
| The terminal itself, with no agent in it | no |
| Commit messages, reviews, conflict and rebase agents, headless or interactive | no |
| A worker started by another agent (`agent_start`) | no |
| A one-shot run (`claude -p`, `codex exec`, `junie --task`), typed or from a script | no |
| An agent started outside gg | no |

The rule is an allow-list: only the first two are recorded, so a new kind of
background agent stays out unless someone adds it.

**Title**, first that exists: the agent's own title, else the first line of the
first prompt (cut at 120 characters). A name given at start is shown in
brackets, as today.

**Mode**: yolo when the launched command contains the agent's known flag
(`--dangerously-skip-permissions`, `--brave`,
`--dangerously-bypass-approvals-and-sandbox`, `--yolo`), never judged by the
command's name. It says how the session was *started*; a change made later
inside the agent is not tracked.

### Agents typed into a gg terminal

The user opens a terminal in gg and types `claude`, `junie` or `codex`. gg does
not build that command line, so it cannot add its hook. It watches instead:
while a gg terminal runs, gg looks every 2 seconds at the programs in it.

- **Counts:** a known agent running in the foreground of that terminal, started
  by the user. Not one started by gg itself, which can happen when gg runs
  inside the terminal and hands a conflict over to an agent.
- **Mode:** read from the flags of the running program, so an alias that adds
  the yolo flag is seen correctly.
- **Place:** the folder the agent runs in, not where the terminal was opened:
  the user may have changed folder. Outside a git repository nothing is stored.
- **While it runs,** the row is `●` and enter opens that terminal.
- **Resumed later,** it opens as a normal agent console, with the configured
  Start agent command of that agent and mode, or the plain program if there is
  none. Other flags the user typed are not kept.
- **Not seen:** an agent inside tmux in that terminal, over ssh or in a
  container, and one that ends within 2 seconds.

## Resuming

1. **Runs in this gg:** enter opens its console, switching repository if needed.
2. **Runs in another gg on this machine:** refused, saying so. Two agents must
   not write one conversation.
3. **Not running:** gg goes to the session's repository and worktree, starts
   the agent there with its resume argument, and opens the console.
   - It uses the command as it was at launch, with the user's own flags, but
     never sends the first prompt again.
   - Yolo is passed only if the row (or ctrl+y) says yolo.
   - The usual command approval applies. ctrl+y to yolo runs a different
     command, so it asks the first time.
   - If the worktree is on another branch now, the status line says so.
4. **Worktree removed:** gg asks "Cancel" (default) or "Resume in the main
   checkout". Junie cannot do that; gg says so instead. This will be common, as worktrees are removed after a merge.
5. **Repository gone or unreachable:** refused with the path.
6. **The agent no longer has the conversation:** the agent says so in the
   console and exits. The row stays until the user forgets it.

## Agents: what was tested

Tested on this machine on 2026-12-23, in a scratch repository.

| | Claude 2.1.356 | Junie 26.11.1 / 26.12.2 | Codex 0.166.0 |
|---|---|---|---|
| How gg gets the id | `--settings <file>` with hooks | `--config-location=<file>` with hooks | `-c notify=[…]` |
| When | start, `/clear`, each prompt | start, each prompt | after each finished turn |
| Needs the user's config changed | no | no | no |
| `GG_SESSION_ID` reaches it | yes | yes | yes |
| Agent's own title | terminal title (`✳ Binary search tree`) | terminal title, after the first prompt | `thread_name` in `~/.codex/session_index.jsonl` |
| First prompt | in the hook | in the hook | in the notification |
| Resume | `--resume <id>` | `--resume --session-id=<id>` | `resume <id>` |
| Conversation on screen after a resume | yes | yes | yes |
| Resume when its folder was deleted | works | **refused by Junie** | works |
| Folder it works in after a resume | where it is started | always its original one | its last one, unless `-C <folder>` |

For agents typed into a terminal, gg reads what the agent itself publishes.
Tested by typing each agent into a plain zsh:

| | Claude | Junie | Codex |
|---|---|---|---|
| Id | `~/.claude/sessions/<pid>.json`, follows `/clear` | `~/.junie/processes/<pid>-<id>-….json` | first line of the session file: same folder, created after the program started |
| Title | same file (`name`) | `taskName` in `~/.junie/sessions/index.jsonl` | `thread_name` in `~/.codex/session_index.jsonl` |
| One-shot run told apart by | `entrypoint` is `sdk-cli` | its `--task` flag | `originator` is `codex_exec` |

- These files are **not documented** and may change with an agent update. Then
  typed sessions stop being resumable; sessions from Start agent keep working,
  because they use the hooks. This is why both ways exist.
- **Codex is a match, not a fact.** If two sessions fit (two started in one
  folder at the same moment), gg stores neither id and never guesses.
- Claude's `name` still shows the old title right after `/clear`: read it only
  once `promptedAt` is set.
- Changing `PATH` or adding shell functions was rejected: shell start-up files
  put their own folders first (the user's `.zshrc` does), and it would mean
  editing how the user's shell works.

Findings that bind the implementation:

- **Junie's `cwd` is wrong** (`~/.junie`). Use `project_path`.
- **Codex hooks are not usable**: an untrusted hook is skipped without a word.
  `notify` needs no trust.
- **Codex `notify` also fires for its own helpers**: a thread that writes the
  title, before the real one, and every subagent. An event counts only if a
  session file for its id exists and that file's `thread_source` is not
  `subagent`.
- **Codex goes back to the folder the conversation was last used in**, so a
  resume always passes `-C <folder>`.
- **Junie cannot be resumed once its folder is gone**; `--project` does not
  help. For Junie the removed-worktree case is refused, with that reason.
- **`notify` replaces the user's own.** If the Codex config or the command
  already sets one, gg does not add its own and finds the id the way it does
  for a terminal.
- **Claude's title resets to `Claude Code`** on start and after `/clear`. That
  default is never stored, nor is Junie's `Junie`. The title is saved whenever it changes, not at exit.
- **Whatever a Claude hook prints goes to the model.** gg's hook prints nothing.
- An unknown id makes Claude print "No conversation found" and exit 1.

**Kimi and Antigravity are listed but not resumable in this version.** Kimi's
hooks can only be set in the user's global config. Antigravity refuses hooks in
`--settings`, and no other route was tested. Their rows are dim, with the
reason. Custom agents gg does not know behave the same. For these the row is
the launch, because gg never sees a conversation id or a prompt.

Not tested yet; the plan must test these before relying on them:

- Everything on Windows, above all quoting of the hook command, and seeing the
  programs in a terminal on Windows and macOS (tested on Linux only). Where that
  is not possible, typed agents are not listed and nothing else changes.

## How it is built

- **`internal/agenthist`** (new, DAG leaf): the store. `agent-sessions.toml` in
  the XDG state directory, mode 0600, under the shared `filelock`, temp +
  rename, a corrupt file set aside. The newest 500 conversations are kept.
  Record: agent, conversation id, title, name, command template, yolo, main
  checkout path, repository name, worktree, branch, created, last used, and the
  launch it last ran under.
- **`domain`** owns it; frontends never import the store. Recording hangs on
  `StartAgentSession`, used by the TUI, the hosted page and standalone gg web.
  `agent_start` uses it too, so the call says whether to record; the default is
  no. AI tasks go through `startLine` and never reach it.
- **Terminal watcher:** a per-OS list of a terminal's programs (parent, command
  line, folder, foreground) in a DAG leaf, and one reader per agent beside its
  `exttool` entry. It watches sessions made by `StartTerminal` only:
  `StartToolSession` (a conflict tool in gg web) also sets `Terminal`, and must
  not count.
- **`gg __session-hook <agent>`** (hidden, routed like `__mermaid`): reads the
  agent's JSON from stdin (Codex: the last argument), finds the launch by
  `GG_LAUNCH_ID`, updates the record. gg makes that id and stores the launch
  *before* the program starts; `GG_SESSION_ID` is only known afterwards, too
  late for a hook that fires early. It prints nothing, always exits 0, has a
  5 second limit, and ignores launches gg did not record. An id is accepted
  only if it matches `[A-Za-z0-9_-]{1,128}`, since it later goes on a command line.
- **Launch argument:** gg inserts its argument after the agent's program when
  it builds the final line. The user's `[[tools.command]]` blocks are not
  changed, so no template update and no new approval is needed. The approval
  box gains one line naming what gg adds.
- **`exttool`**: per agent, how to add the hook, how to resume, the yolo flag.
- **Liveness** is never stored: it comes from the live session list and
  `sessionreg` for other gg processes, so a crash cannot leave a row "running".
- **TUI:** a layer-stack popup. alt+r goes in both console passthrough lists,
  the bound-console interception, `?` help, the footer and the command palette.
  Resuming elsewhere is "switch, then start", which `openSessionAnywhere` lacks.
- **Config:** `[console] history_key = "alt+r"` and
  `[console] disable_session_history` (nothing recorded, nothing added to launches).

## Approaches

| | For | Against |
|---|---|---|
| **A. Argument added per launch (chosen)** | the user's agent config is untouched; only gg's sessions are seen; a nested `claude -p` is not recorded by mistake | one small rule per agent |
| B. Install hooks in each agent's global config | would also see sessions started outside gg, and Kimi | edits files the user owns; runs on every session; Codex needs a trust step |
| C. Read each agent's own session files | no hooks; includes old sessions | undocumented formats that change; cannot tell which sessions gg started, or their mode |

The window is separate from ctrl+\, which stays the list of what runs now.

## Non-goals

- Importing sessions from before this feature, or started outside gg.
- Showing or searching the conversation text itself.
- Deleting conversations from an agent.
- A CLI or MCP surface.

## Anti-goals (a failure even if it works)

- A normal session coming back as yolo.
- Resuming a conversation into the wrong repository without asking.
- An agent start that fails, slows down visibly or shows an error because of
  the history.
- Any change to the user's agent configuration.

## Steps

1. Store, hook command, recording for Claude, Junie and Codex.
2. The TUI window, resume, workspaces.
3. Agents typed into a gg terminal.
4. gg web: the same window on alt+r, hosted and standalone.

## Tests

- Store: concurrent writers, cap, corrupt file.
- Hook: each agent's captured JSON as a fixture; bad id, unknown launch and a
  locked store all exit 0 with no output.
- Command building, as tables: insertion and resume for every session template
  with and without yolo; no first prompt on resume; user flags kept.
- A stub agent (`sh`) in the e2e harness: start, `/clear`, quit gg, reopen,
  search, resume. Golden screens for both views, a search, and a workspace.
- Terminal watcher: the captured files of each agent as fixtures; `/clear`; two
  Codex in one folder gives no id; an unreadable or changed file is ignored.
- What must stay out: a table over every start path (commit message, review,
  conflict, rebase, worker, one-shot, conflict tool in gg web) stores nothing.
- Guards: ctrl+x and the removed-worktree question open on Cancel.

## Calls made without asking

All reversible in review: the key alt+r; day = last used; opening on all
repositories; 500 conversations kept; the by-day view first.
