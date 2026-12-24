# Agent state from the agent itself (OSC 7501) — findings and design

Date: 2026-12-24 · Branch: `feat/osc7501-status` · Follows
`2026-10-04-agent-title-state-design.md`. Status: **implemented** by
`docs/superpowers/plans/2026-12-24-agent-program-status.md`, which lists where
the build departs from §5.

## 1. Summary

Since October there is a standard way for a program to tell its terminal what
it is doing: **OSC 7501, the Program Status Protocol**. Five of the six agents
installed here implement it, Herdr has merged it as its top source, and gg does
not read it. gg should:

1. answer the agents' support question and read their reports (§5);
2. show what the reports add: why an agent is blocked, that a turn failed, and
   state for agents gg has no rules for (§6);
3. fix four small gaps in the fallback screen rules (§4).

gg's present detection still works for Claude and Codex: a live turn of each,
run through `agentsession` and `agentstate`, read working and idle correctly.
This is about new information and less guessing, not a repair.

## 2. What changed outside gg

### OSC 7501

Published 2026-10-06 by Mitchell Hashimoto; current revision 0.4 (2026-10-10).
Spec: <https://www.superlogical.com/rex/docs/build/program-status>.

- Report: `ESC ] 7501 ; key=value[:key=value…] ST`.
- `state`: `idle` · `working` · `blocked` · `done` · `error` · `clear`.
- `kind`, with `blocked`: `permission` · `question` · `auth`.
- `app` (stable program id), `msg` and `title` (base64 text), `progress` 0–100.
- `id`: a path. No id is the root record (the program itself); others are child
  records such as background tasks. Each report replaces its record whole;
  `clear` removes a record and everything below it.
- Support question: the program sends `ESC ] 7501 ; ? ST` then `CSI c` (DA1). The
  terminal must answer the first **before** the second.
- No heartbeat: a record stands until replaced, cleared, or the process exits.

### Herdr since our baseline (`5da0a01e`, 2026-10-03 → `fc0f99a5`, 2026-12-05)

| Change | Commit | Meaning for gg |
|---|---|---|
| Honours OSC 7501. In the 2026-12-05 preview, **not** in release v0.9.5 | `3e31b84e` | Adopt |
| Once a root report exists it beats hooks and screen until cleared or the process exits | `3e31b84e`, `275f864a` | Adopt with exceptions, §5.3 |
| `idle`, `done` and `error` all become idle; child records are ignored | `3e31b84e` | Do better: Codex's trust dialog is a child record |
| Unknown programs get a state and an identity from `app` | `275f864a` | Adopt, §5.5 |
| Codex turn-status hooks dropped | `287da807` | Confirms gg's choice not to use hooks for state |
| Claude: blocked form in a *named* session | `9c38bbc6` | gg should read it by its numbered cursor row (inferred, not tested) |
| Codex: new startup update picker | `6d697e1e` | gg should read it by its numbered cursor row (inferred); needs a fixture |
| Antigravity: dialogs read from the footer; background tasks no longer count as working; the slash menu is idle | `fabcab10` | Check gg's `↑/↓ Navigate` rule against the slash menu |

### erbrus, the origin of gg's screen rules

At `0324e0d` (2026-10-05). One screen change since the port: Claude's working rule
keys on the spinner glyph, which gg already has. It reads no title and no OSC
report, so there is nothing to take over.

### Other open-source approaches

| Approach | Used by | Verdict |
|---|---|---|
| OSC 7501 | Herdr, cmux, Orca, kitty, iTerm2, zellij and others | **Use** |
| Agent hooks | gentle-agent-state, Herdr (some agents) | Reserve. gg already injects hooks per launch without touching the user's config (`exttool.Instrument`), so more events are possible; but a turn ended with Esc fires no Stop hook (cmux works around that) and each event starts a process. Worth it only if Claude on Windows reads badly |
| Agents' own files: `~/.claude/sessions/<pid>.json` (`status: busy/idle`), `claude agents --json`, Codex sqlite | agent-viewer | Not now: per agent, and I saw no blocked reason. Possible later for agents running outside gg |
| Screen and title rules | Herdr, gg | Keep as the fallback |

## 3. Live evidence (this machine, 2026-12-24)

Each agent ran in a PTY that answered, or withheld, the support question.

| Agent | Reports? | Without an answer | Verified |
|---|---|---|---|
| Claude Code 2.1.357 | yes | silent | full turns |
| Codex 0.180.0 | yes | **reports anyway** | full turns |
| Antigravity 1.5.18 | yes | silent; reports with `AGY_CLI_OSC7501=on` | start only (signed out) |
| Kimi 2.4.1 | yes | silent; reports with `PI_PROGRAM_STATUS=1` | start only |
| Junie 26.12.2 | yes | silent | start only |
| Gemini 0.74.0 | no | — | start only |

Per <https://areweosc7501yet.com> these also ship it: OpenCode 2, Copilot CLI,
Pi, Amp, Goose, Droid, Crush, Grok Build, Kiro, Qwen Code. Not checked here.

What the turns reported:

| Moment | Claude | Codex |
|---|---|---|
| Folder trust at start | `blocked kind=permission` | `blocked kind=permission id=startup/trust` (a **child** record) |
| Turn running | `working`, then `msg` = the step | `working` |
| Permission dialog | `blocked kind=permission msg="approve Bash: touch …"` | `blocked kind=permission` |
| Question dialog | `blocked kind=question msg="answer: Red or blue? (Red · Blue)"` | not tried |
| Esc | `idle` within 0.1 s | `idle` within 0.1 s |
| Turn end | `done`, again 1.5 s later with a summary `msg` | `done`; `idle` when the user types |
| Turn over, background shell running | root **stays `working`** plus a `working` child; on exit it works again, then `done` | not tried |
| Turn over, background subagent running | the same; the child carries only an id and a title | not tried |

`error` was never observed. The Windows statements in this document come from
issue reports, not from a test here.

### The probe answer changes Claude's title

| | Working | Idle |
|---|---|---|
| gg today (no answer) | `◐ topic` / `◑ topic` | `✳ topic` |
| once answered | `topic` | `topic` |

So answering without reading the reports would make gg **worse**. In a live story
turn the screen rules alone said idle for 2.8 s while Claude was still writing,
longer than gg's 2 s hold; only the title spinner kept the row on working.
Conversation names in alt+r also need the glyph (`claudeTitleRe`). All three
must change in the same commit.

## 4. Gaps in today's screen rules

Seen live through `agentsession` with Claude 2.1.357.

1. **Dialog choices with a description line are cut.** A "Red / Blue" question
   offers only `Red`, because `Options` stops at the first line without a number:

   ```
   ❯ 1. Red
   Choose red
   2. Blue
   Choose blue
   3. Type something else
   ↑/↓ to navigate · enter to select · esc to cancel
   ```
2. **Claude's `/model` picker reads as a question**, because of its `❯ 5.` row.
   Claude itself reports `idle` there.
3. **Claude's footers are lower case now** (`esc to cancel`, `esc to close`,
   `esc to go back`); gg's patterns want `Esc`, so those rules are dead. Harmless
   so far: dialogs match by their numbered row, menus read Unknown as intended.
4. **Codex's prompt has a second layout.** In a terminal that does not answer the
   background-colour question (OSC 11), Codex 0.180 draws rules around the `›`
   box, and `codexScreen.Waiting` misses it. gg's emulator does answer, so gg is
   not affected; a one-line pattern makes it safe.

## 5. Design: read the reports

### 5.1 Capture — new leaf `internal/progstatus`, fed by `agentsession`

- `progstatus` is pure: `Parse(payload)` and `Records` (`Apply`, `Root`,
  `Children`, `Reset`) with the spec's limits: 4096 bytes a sequence, 256
  records, control characters refused. About 150 lines, fuzzed.
  `buildkite/osc7501` (Apache-2.0) was the alternative; `oscFilter` already
  splits the stream, so only parsing is missing.
- `oscFilter` gains the kind `oscStatus`. **Reports queue; they do not
  overwrite**: one read can carry `blocked` and a child's `clear` together.
- `Session.Signals()` also returns the current records. RIS and process exit
  drop them.

### 5.2 Answer the question

Register an OSC 7501 handler on the emulator that writes
`ESC ] 7501 ; ? : states=… : kinds=… ST` to its input pipe. DA1 is answered by
the same emulator, in stream order, so the order is right by construction
(checked with x/vt, both terminators).

Also set `PI_PROGRAM_STATUS=1` and `AGY_CLI_OSC7501=on` in the child environment
unless the user has set them. This matters on Windows: per Claude issue #105534
the built-in ConPTY answers DA1 itself, so agents that wait for the answer never
report. Claude has no such switch that I found; there it keeps its title glyphs
and gg keeps using them.

### 5.3 Decide — `agentstate`

A new `Detector`, `ProgramReport`, goes first in every profile and says nothing
until the session has a record. So older agents, Gemini, Claude on Windows and a
Claude that missed its 2 s probe window (#110826) behave as today.

| Records | gg state |
|---|---|
| any record `blocked`, root or child | question; choices still come from the screen |
| root `working` | working |
| root `idle`, `done` or `error` | idle, held 0.7 s instead of 2 s |
| a child `working` alone | nothing: a dev server keeps one all session (#110589) |
| none, or cleared | the title and screen rules, as today |

Three exceptions where the report is known to be wrong or unhelpful:

- **Background work after the turn.** Root `working`, a child `working`, the
  screen shows the idle prompt, and the tail (`StallKey`) has not changed for
  5 s → idle with a background count. All four are needed, because streaming
  text also reads as the idle prompt. Without this a finished worker shows
  working for hours, then a false "stalled".
- **A dialog the agent forgot to report** (`--add-dir` trust in Claude, #111941).
  Root `working`, the screen shows a question, tail unchanged for 5 s →
  question. Never over a reported `idle`; that also fixes the `/model` picker.
- **Reports that stopped** (Claude reopened from its agent view, #106605). Root
  `idle` or `done`, but the screen has shown a *moving* working line for 5 s →
  working, until the next report.

### 5.4 Over time — `sessionTracker`

- `done` twice, or `done` then `idle`, is one transition and one notice.
- A reported `blocked` posts its notice at once; the 30 s start-up grace exists
  because start-up *screens* mislead. Idle keeps the grace.
- The stall rules stay: a hung call still reports `working`.
- `agentTitle` accepts a Claude title without a glyph once the session reports.

### 5.5 Agents gg does not know

Any session that reports gets a state, including a custom command and an agent
typed into a gg terminal, neither of which has one today. `app` maps to gg's
agent id where known (`claude-code`, `codex`, `antigravity`, `junie`,
`kimi-code`). In a terminal, records are dropped when `termprocs` no longer sees
the program, or at a new shell prompt (OSC 133 A).

## 6. What the user sees

| Today | With reports |
|---|---|
| `question` | `permission`, `question` or `sign-in`, with the agent's own line ("approve Bash: touch …") in the notice |
| `idle` after a failed turn | `failed` |
| `idle` with work still running | `idle · 1 in background` |
| nothing for OpenCode, Pi, Copilot, typed agents | the same states as every other agent |

`agent_wait` keeps its events. Its result and `gg agent list` gain `asks`,
`message`, `failed` and `background`, so an overseer can tell a permission prompt
from a question without reading the screen. Messages are untrusted: one line,
direction overrides stripped, never markup. TUI first, then gg web.

## 7. Order of work

| Step | Content | Size |
|---|---|---|
| 1 | §5.1–5.4: capture, answer, decide, names | the core |
| 2 | §5.5: terminals and custom commands | small |
| 3 | §4: screen-rule gaps, with fixtures | small, independent |
| 4 | §6: wording, notices, agent tools, both frontends, four languages, using-gg skill | medium |

Tests: `progstatus` fuzz; an `agentsession` test that the answer precedes DA1; the
§3 sequences as tracker tables, including the background case; and a live check
per signed-in agent in a real gg console.

## 8. Defaults built, easy to turn round

1. **A finished agent with a background task shows `idle · 1 in background`.**
   The alternative is the agents' own view, working until the task ends. The
   default matches what gg shows today for a background shell and lets `agent_wait`
   return. Its cost: a report does not say whether the task is a forgotten dev
   server or a subagent doing the real work, so an overseer may get an idle with
   `background: 1` first and the real end later.
2. **A failed turn shows `failed`** and posts the idle notice worded as a failure.
   The alternative is plain idle, as Herdr does.

## 9. Left out

- gg reporting its own sessions outward, so the terminal around gg can show "2
  agents need you". Useful, separate feature.
- OSC 7577, the sibling protocol for resuming programs. Relevant to alt+r; it has
  a trust model that needs its own design.
- Remote rule updates as Herdr does: with reports, screen rules matter less.
