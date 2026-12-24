# Agent Program Status (OSC 7501) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.
>
> **This repo's rule (CLAUDE.md):** no implementer subagents. The session that wrote this plan executes it in order. A read-only review subagent at the end is allowed.

**Goal:** gg reads what an agent says about itself (OSC 7501) and shows it: why it is blocked, that a turn failed, work still running, and a state for agents gg has no rules for.

**Architecture:** A pure leaf `internal/progstatus` parses reports and keeps the records. `agentsession` feeds it from the raw output stream and answers the support question. `domain` reduces the records to plain fields on `agentstate.Observation`; a new `reportArbiter` in `domain` weighs them against the screen reading over time, before `sessionTracker` folds the result in.

**Tech Stack:** Go 1.26, `x/vt`, Bubble Tea, the page's ES modules.

**Spec:** `docs/superpowers/specs/2026-12-24-agent-program-status-design.md`

## Corrections to the spec, found while planning

- §5.3 "a `Detector` that goes first" cannot work: `First` stops at the first verdict, and all three exceptions need the report AND the screen reading. The profile keeps reading the screen and title as today; the arbiter combines them.
- §5.3 "a moving working line" is measured by the spinner's own timer growing (`StepFor`), not `StallKey`, which removes the timer on purpose.
- §5.1 "reports queue" is met by applying each report to the records as it is parsed, in stream order.
- `agentstate` must stay stdlib-only (archtest), so it never imports `progstatus`.

## Global Constraints

- Protocol limits, verbatim: whole sequence 4096 bytes; key 16; `msg` 2732 encoded / 2048 decoded; `title` 256 / 192; `app` 32; `id` 128, 32 a segment, 8 levels; 256 records, the least recently updated one makes room. A report that breaks a limit, does not decode, or holds a control character is discarded whole. An unknown `state` or a malformed `id` discards the report; an unknown `kind`, `app` or `progress` counts as absent.
- Reply: `ESC ] 7501 ; ? : states=idle,working,done,blocked,error : kinds=permission,question,auth ST` (no spaces), before the DA1 reply.
- The reply, the reading of reports and the glyph-less Claude title land in ONE commit.
- Without a report, every agent reads exactly as today.
- Doubt time 5 s; reported idle holds 700 ms (`titleSettle`); start grace 30 s applies to idle and to screen-read questions, not to a reported `blocked`.
- `msg` is untrusted: one line, at most 120 runes, direction overrides removed, never markup.
- Protocol values stay `working` / `idle` / `question`; new facts are new fields.
- TUI strings go through `i18n.T` with keys in all four bundles.
- TDD, `t.Parallel()` unless process-global state is touched, a commit per task, `./test.sh race` "all green" before asking to merge.

## Review Focus

1. **The user types into the prompt while a background task runs** → the row stays idle; no second "finished" notice. (Task 3, `TestArbiterBackgroundIdleSurvivesTyping`.)
2. **Two dialogs in a row** (permission, then another permission) → the second is announced and `agent_wait` returns it. (Task 3, `TestTrackerSecondReportedDialogIsNew`.)
3. **An agent is killed in a terminal** and never clears its report → the terminal stops showing a state once its shell is back. (Task 4, `TestTerminalRecordsGoWithTheProgram`.)
4. **A hostile or broken report** (huge, bad base64, escape codes, right-to-left override) → ignored or shown as one clean line. (Task 1 fuzz; Task 3, `TestCleanStatusMessage`.)
5. **The user already set `PI_PROGRAM_STATUS` or `AGY_CLI_OSC7501`** → their value wins. (Task 2, `TestStatusEnvKeepsTheUsersValue`.)

## Files

| File | Job |
|---|---|
| `internal/progstatus/progstatus.go` (new) | `Parse`, `Records`, `Set`, `Reply` |
| `internal/agentsession/oscfilter.go`, `session.go`, `types.go` | capture, answer, environment, `Signals.Status` |
| `internal/agentstate/detector.go` | `Program` on `Observation` and `Reading` |
| `internal/domain/session_report.go` (new) | records → `agentstate.Program`; `reportArbiter`; message cleaning |
| `internal/domain/session_tracker.go`, `session_states.go`, `sessionlog.go` | hold, grace, new fields, titles, unknown programs |
| `internal/domain/agentwait.go`, `agentverbs.go`; `internal/cli/agent.go`; `internal/mcp` | new fields for agents |
| `internal/tui/session_activity.go`; `internal/web/sessions_http.go`; `static/core.js` | wording |

---

### Task 1: `internal/progstatus`

**Interfaces — produces:**

```go
type Report struct {
	ID, State, Kind, App, Title, Msg string
	Progress int // -1 = none
}
func Parse(payload string) (Report, bool)   // the bytes after "7501;"
type Records struct{ /* zero value ready */ }
func (r *Records) Apply(Report)
func (r *Records) Prompt()                  // a shell prompt: every record goes
func (r *Records) Reset()                   // RIS
func (r *Records) Set() Set                 // a copy
type Set struct {
	Root     Report   // State "" = no root record
	Children []Report // in the order they were last updated
	RootSeq  uint64   // counts reports for the root, a clear included
	Any      bool     // a record exists
}
const Query = "?"
const Reply = "\x1b]7501;?:states=idle,working,done,blocked,error:kinds=permission,question,auth\x1b\\"
```

- [ ] Tests: `TestParse` (table: every captured report from spec §3; unknown state, bad id, bad base64, control character, over-long msg/title/key → refused; unknown kind/app/progress → absent; missing padding, repeated key, malformed pair → accepted), `TestRecordsReplaceAndClear` (`clear` with `id=build` drops `build/test` but not `builder`; root `clear` drops all), `TestRecordsCap` (257th evicts the oldest), `FuzzParse` (no panic; accepted text has no control character).
- [ ] Watch them fail, implement, pass, add the package to `import_guard_test.go` as a stdlib-only leaf, commit.

### Task 2: capture and answer (`agentsession`)

**Interfaces — produces:** `Signals.Status progstatus.Set`; `(*Session).DropStatus()`.

- [ ] Tests: `TestOSCFilterStatus` (split at every byte; BEL and ST; `ESC c` empties; `133;A` empties; a 5000-byte report ignored), `TestStatusAnswerPrecedesDA1` (a real session running `printf '\033]7501;?\033\\\033[c'` and echoing its input through `cat -v`: `7501;?` comes before `[?`), `TestStatusEnvKeepsTheUsersValue`.
- [ ] Implement `statusEnv(env []string) []string` (adds each switch only when absent), the filter kinds, the emulator handler. Do not commit alone: Task 3 completes it.

### Task 3: decide (`agentstate`, `domain`)

**Interfaces — produces:**

```go
// agentstate
type Program struct {
	Root       string // "", idle, working, done, blocked, error
	RootSeq    uint64
	Blocked    bool   // any record
	Kind, Msg  string // of the blocked record; else Msg is the root's
	Background int    // children working
	App        string
	Any        bool
}
// Observation.Program, Reading.Program; Reading.Options also when Program.Blocked

// domain
// As built: one struct, embedded in both (and in AgentWaitResult, AgentEntry, AgentScreenResult).
type AgentSaid struct { Asks, Message string; Failed bool; Background int }
type reportArbiter struct{ /* per session, in sessionTracker */ }
func (a *reportArbiter) decide(rd agentstate.Reading, now time.Time) decision
type decision struct {
	agentstate.Reading
	reported   bool // the state comes from a report: idle holds 700 ms, a question skips the grace
	kind, msg  string
	failed     bool
	background int
}
func agentTitle(agent, raw string, reported bool) string
```

Rules, first match wins:

| Report | Screen and title | Result |
|---|---|---|
| none, or cleared | any | as today |
| reports found dead (below), until the next root report | any | as today |
| any record blocked | any | question |
| root working, a child working | idle, tail unchanged 5 s — then latched until the screen stops reading idle, the root changes state or the children end | idle |
| root working | question, tail unchanged 5 s — latched while it stays a question | question |
| root working | any | working |
| root idle/done/error | working, its timer grew by 3 s or more over 5 s | reports are dead |
| root idle/done/error | any | idle; `failed` on error |

- [ ] Tests, `session_report_test.go`: `TestArbiterFollowsTheCaptures` (tables from spec §3: Claude permission, question, reply, background shell, subagent; Codex trust as a child record, turn, permission), `TestArbiterBackgroundIdleSurvivesTyping`, `TestArbiterUnreportedDialog`, `TestArbiterNeverAsksOverReportedIdle` (the `/model` picker), `TestArbiterDeadReports`, `TestArbiterWithoutReportsChangesNothing`, `TestCleanStatusMessage`.
- [ ] Tests, tracker: `TestTrackerReportedQuestionSkipsTheGrace`, `TestTrackerDoneTwiceIsOneNotice`, `TestTrackerSecondReportedDialogIsNew`, `TestTrackerFailedTurn`; `TestAgentTitleWithoutAGlyph` ("Claude Code" is still no name).
- [ ] Implement, run `agentstate`, `agentsession`, `domain`, `archtest`. Commit Tasks 2 and 3 together.
- [ ] Live check: a real Claude and a real Codex turn through `agentsession` + the watcher, by a throwaway test removed afterwards.

### Task 4: programs gg has no profile for

- [ ] Tests: `TestUnknownProgramGetsAState` (a terminal and a custom command that report), `TestSilentTerminalStaysUnclassified`, `TestTerminalRecordsGoWithTheProgram`, `TestKnownAppUsesItsAgentsRules` (`claude-code`, `codex`, `antigravity`, `junie`, `kimi-code`).
- [ ] Implement: `stateSource` gains `Reports(id) bool` (cheap: no screen read); the tick, off the watcher's lock, asks `termprocs` for terminals that hold records and calls `DropStatus` when two looks in a row find no foreground program. Unsupported system: only `clear` and the shell prompt drop them. A dropped session leaves `states`. Commit.

### Task 5: gaps in the screen rules

- [ ] Fixtures from the live screens (paths scrubbed). Tests: `TestOptionsWithDescriptions` (Red, Blue, Type something else; a transcript list above still does not leak in), `TestClaudeLowerCaseFooters`, `TestCodexRuledPrompt`.
- [ ] Implement: `Options` walks from the cursor's row to the next number up and down, crossing at most 3 unnumbered lines; Claude footers match either case; one more Codex waiting pattern. Commit.

### Task 6: what the user and other agents see

Words (TUI and page the same):

| Activity | Row | Notice |
|---|---|---|
| question, permission | `needs permission` | `… needs your permission: <message>` |
| question, auth | `needs sign-in` | `… needs you to sign in` |
| question, other | `needs input` | `… needs your input: <message>`, without the colon part when there is no message |
| idle, failed | `failed 3m`, attention colour | `… : its turn failed` |
| idle, background n | `idle 3m · n in background` | as today |

- [ ] Tests first: TUI `TestActivityText` / `TestActivityNoticeText` rows; page `activityjs_test.go` guard against Go; `sessions_http` wire (`kind`, `message`, `failed`, `background`); `agent_wait`, `agent_list` and `gg agent list` fields.
- [ ] Implement; four bundles; using-gg and gg-delegate skills (version bump + dogfood copies); MCP tool descriptions. Commit TUI, then agents, then page.

### Task 7: finish

- [ ] CHANGELOG, README where it names the states, `docs/CLAUDE-details.md`, one `progstatus` row in CLAUDE.md, spec status line.
- [ ] Merge `main` in if it moved; `gofmt -l`; `./test.sh race` to a log; `bin/gg`.
- [ ] Read-only whole-branch review by a fresh subagent; fix; gate again if code changed. Then ask to merge.
