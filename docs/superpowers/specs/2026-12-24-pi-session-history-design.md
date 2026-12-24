# Pi in the agent sessions window (alt+r) — design and plan

Approved 2026-12-24. Follows `2026-12-24-pi-agent-design.md`, which left this
out, and `2026-12-23-agent-session-history-design.md`.

## Goal

A Pi conversation is listed, searched and resumed like a Claude, Codex or Junie
one: started with Start agent or typed into a gg terminal, in the TUI and in gg
web.

## Approaches

1. **Pi's resume reports (OSC 7577) — chosen.** Pi (1.11) tells its terminal the
   command that reopens its conversation: `pi --session <id>`, at the first
   message, after `/new`, `/resume` and `/fork`. One source for started and
   typed Pis, exact ids, nothing added to the command line.
2. `--session-id <minted>` at the start. Loses track at `/new` or `/fork`, and
   says nothing about a typed Pi.
3. A gg extension (`-e file`) that calls `gg __session-hook`. Exact, but shows in
   Pi's start screen and again misses a typed Pi.

## Facts (Pi 1.11.0, probed 2026-12-24)

- `ESC ] 7577 ; pid=…:time=…:argv=<b64>,…:cwd=<b64>:mac=<hex> ST`; `clear=1`
  instead of `argv` at `/new` and at quit. `mac` = SHA-256 of
  `<body before :mac>:<token>`, the token from `$OSC7577_TOKEN`. Pi reports only
  when that is set and takes it out of its children's environment.
- `argv` names `--agent-dir` / `--session-dir` when they are not the default.
- Print mode (`-p`) reports nothing: a one-shot run is never listed.
- The conversation is `<agent dir>/sessions/--<cwd, separators as ->--/<time>_<id>.jsonl`:
  `session_info` lines hold the name (`/name`), user messages the prompts.
- `--session <id>`: reopens it in its own folder; from another folder it asks
  whether to fork it there; an unknown id exits with 1. `--session-id` would
  create an empty one, so gg does not use it.
- Pi's process is called `pi`, its arguments are gone; the reported `pid` is its.

## Design

- `internal/progresume` (stdlib leaf): `Parse(body, token) (Command, ok)`, strict
  as the protocol asks, the mac checked.
- `agentsession`: a random token per session in the child's `OSC7577_TOKEN` (the
  host terminal's own is dropped); the last command reported is
  `Signals.Resume`. A `clear` does not drop it (which conversation ran last is
  what the history needs), it ends the row's "running" (`ResumeGone`). **gg never runs a reported command**: it reads the id
  (`agenthist.ValidConvID`) and the folders from it, so the protocol's trust
  question does not arise.
- `domain`: Pi is followed as a Codex with its own `notify` is (`typedWatch`,
  started and typed). `piState` takes the id — for a typed one only from the
  process on screen — and reads title and last prompt from the conversation's
  file, only what was added since the last look. The row's place, down to the folder in the worktree, is the
  reported one: Pi reopens a conversation only in its own folder.
- `exttool`: Pi is resumable, elsewhere too (Pi asks about the fork):
  `pi --session <id>` + the user's flags; refused when the command has
  `--session`, `--fork` or `--no-session`.
- Both frontends: the approval no longer speaks of a hook for Pi, and asking for
  the other mode (`ctrl+y`) says that Pi has no yolo mode.

## Left out

- A Pi older than 1.7 does not report: not listed. Probed with 1.11 only.
- A Pi whose command it cannot report (long or several-line flags): listed, not
  resumable. `--no-session`: not listed. An id with a dot (`--session-id a.b`):
  not resumable.
- A typed Pi with its own `PI_CODING_AGENT_DIR` or `--session-dir` is listed, but
  its resume runs the configured command and Pi may not find it.
- Typed agents are seen on Linux only, as before.

## Steps

1. `progresume` with tests; archtest pins.
2. `agentsession`: token, filter, `Signals.Resume`.
3. `exttool`: `pi` in `histories`, `Resume`, `SwitchesYolo`.
4. `domain`: `piState`, the file reader, launch and resume follow.
5. TUI and web texts; docs; live check in both; race suite; review.
