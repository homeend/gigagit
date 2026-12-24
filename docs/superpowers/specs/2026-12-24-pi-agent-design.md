# Pi as an agent — design

Approved 2026-12-24. Pi (`pi`, `@earendil-works/pi-coding-agent`) joins the
agents gg can start and run tasks with.

## Approaches

1. **A catalogue entry, like Claude/Junie/Kimi (picked).** Everyone gets it;
   the wizard, the approval, `gg review --model` and the state marks follow.
2. Hand-written `[[tools.command]]` blocks: works today, for one user, and gg
   cannot read Pi's state.
3. Pi's RPC/JSON mode: a second way to run agents, for nothing the first lacks.

## What the user gets

| Where | Rows |
|---|---|
| Start agent | `Pi`, with a prompt slot |
| Commit message, Review | `Pi` (capture), `Pi (interactive)` |
| Conflict | `Pi` (terminal), `Pi (headless)` |
| Resolve & complete | `Pi — resolve & complete` (terminal, TUI), `… (headless)` (TUI + web) |

- **No yolo rows.** Pi never asks before a tool call and has no flag for it, so
  no row is opt-in. README says so.
- **State** from Pi's screen: working, idle, question. Its menus (`/model`,
  `/settings`, `/tree`) keep the state the session had.
- **Skills:** `gg init` knows `~/.pi/agent/skills` and `.pi/skills`.
- **Model:** `--model `.
- An existing config gets the rows from Settings → External tools, as always.

## Facts, probed 2026-12-24 (pi 1.11.0, a local stub model)

- `pi -p "<prompt>"` with stdin closed: tools run unasked (read outside the
  repository, `git add`, `git merge --continue`, write `$GG_MESSAGE_FILE`),
  stdout is the final message only, exit 0; not logged in: exit 1.
- `pi "<prompt>"` submits the prompt and stays open.
- Options after the prompt still count; after `--` they would be text, so the
  templates carry no `--`. A prompt starting with `-` or `@` is not a prompt;
  gg's all start with a word.
- `-p` saves a conversation, and `pi --continue` would reopen it. The commit and
  review runs therefore use `--no-session`; conflict runs keep theirs.
- Tail of the screen: rule, input, rule, folder, usage. The spinner stands IN
  the upper rule (`── ⠙ Working ───`), also for retries and compaction. A
  dialog replaces the input (`↑↓ navigate  enter select
  escape…`), spinner included; a several-line one has a box of its own, with
  the hint `enter submit …`. An extension's loader stands there too, its
  spinner the first line under the rule. The last line is the usage, so the `Own` rules
  (last line only) cannot serve Pi.
- Pi asks "Trust project folder?" where `.pi/skills` exists; headless runs skip
  the project copy. With a global copy too it prints a collision warning.
- It reports OSC 7501 as `app=pi`, which gg looks up by the id `pi`. Seen in
  gg's console: working, idle, needs permission (an extension's confirm),
  failed (a refused request).

## Not in scope

Resuming Pi conversations from alt+r (the user's decision): listed, not
resumable, like Kimi's. Not verified: how a real model follows the prompts.
