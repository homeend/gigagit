# Agent Session History Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.
>
> **This repo's rule (CLAUDE.md):** no implementer subagents. The session that wrote this plan executes it in order. A read-only review subagent at the end is allowed.

**Goal:** gg remembers every agent conversation the user started in it, and alt+r opens a searchable window that resumes any of them.

**Architecture:** A DAG-leaf store (`internal/agenthist`) holds launches and conversations. `domain` records: Start agent launches carry a per-agent hook that calls a hidden `gg __session-hook`; agents typed into a gg terminal are found by watching that terminal's programs. `domain` also builds the grouped, searched tree, so the TUI window and the gg web window draw the same thing.

**Tech Stack:** Go 1.26, Bubble Tea, go-toml/v2, `internal/filelock`, `internal/fuzzy`, the e2e TOML harness, plain ES modules for the page.

**Spec:** `docs/superpowers/specs/2026-12-23-agent-session-history-design.md`

## Global Constraints

- Recorded: Start agent (TUI, gg web) and agents typed into a gg terminal. Nothing else. Recording is an explicit opt-in at the call; the zero value records nothing.
- One row = one conversation, keyed by (agent, conversation id). Stored only after its first prompt.
- A normal session never comes back as yolo. The first prompt is never sent again.
- The history must never make an agent start fail, slow down or show an error. Every history error is swallowed after a log line.
- `gg __session-hook` prints nothing, exits 0 always, limit 5 s.
- Conversation id accepted only if it matches `^[A-Za-z0-9_-]{1,128}$` and does not start with `-`.
- Store: `agent-sessions.toml` in the gg XDG state directory, mode 0600, `format = 1`, temp + rename under `filelock`, newest 500 conversations, titles cut at 120 runes with control characters removed.
- The user's agent configuration and `[[tools.command]]` blocks are never changed.
- Yolo flags: claude and antigravity `--dangerously-skip-permissions`, junie `--brave`, codex `--dangerously-bypass-approvals-and-sandbox`, kimi `--yolo`.
- `internal/tui` and `internal/web` never import `internal/agenthist`.
- TUI strings go through `i18n.T` with keys in all four bundles; new keys are in `?` help and the footer; paths cut with `elidePath`.
- Destructive or surprising questions open on Cancel.
- TDD; `t.Parallel()` unless process-global state is touched; commit after each task; `./test.sh race` says "all green" before asking to merge.

## Review Focus

1. **gg quits while an agent runs, then starts again** → the row is `○` and resumes; it is not stuck on "running". (Task 8, `TestRowNotRunningAfterOwnerDied`.)
2. **The user's command is wrapped** (`cd x && claude`, an install path with spaces, `env FOO=1 claude`) → it starts exactly as before; if gg cannot find the program to add its argument to, it adds nothing. (Task 3, `TestInstrumentLeavesUnknownShapesAlone`.)
3. **A first prompt that is pages long, has line breaks, escape codes or wide characters** → one clean cut line; the window never breaks. (Task 2, `TestTitleIsOneCleanLine`.)
4. **enter pressed twice, or a second gg resuming the same row** → one agent, never two on one conversation. (Task 10, `TestResumeTwiceStartsOnce`.)
5. **The store is unreadable or written by a newer gg** → the window says so and nothing is overwritten; agents still start. (Task 2, `TestNewerFormatIsReadOnly`.)

## File structure

| Path | Responsibility |
|---|---|
| `internal/agenthist/{agenthist,file_store}.go` | records, limits, store |
| `internal/exttool/history.go` | per agent: hook argument, resume argument, yolo flag |
| `internal/domain/sessionlog.go` | recording, rows with liveness, forget |
| `internal/domain/sessionlog_hook.go` | parse an agent's hook JSON, apply it |
| `internal/domain/sessionlog_tree.go` | search + grouping, shared by both frontends |
| `internal/domain/sessionlog_typed.go` | the terminal watcher and per-agent readers |
| `internal/termprocs/{termprocs,procs_linux,procs_other}.go` | programs running in a terminal |
| `internal/tui/session_log_popup.go` | the window |
| `internal/tui/session_resume.go` | open / switch + start / questions |
| `internal/web/sessionlog_http.go`, `static/sessionlog.js` | the page's window |

---

### Task 1: Settle the untested agent behaviour

**Files:** Modify the spec's "Not tested yet" list and tables.

Run in a scratch repository, in own named tmux sessions (`claude-<task>`), one per agent, in parallel. Read the screen before every key; answer Codex's update question with Skip.

- [x] **Step 1:** Junie: run one prompt to completion, then `junie --resume --session-id=<id>`. Record whether the earlier conversation is on screen. Repeat from another folder.
- [ ] **Step 2:** Codex: `codex resume <id>` interactively; same check. Then a prompt that spawns a subagent: does `notify` fire with another `thread-id`, and what in the JSON tells it apart?
- [ ] **Step 3:** Codex: `/new` in a running session: does the next `notify` carry the new id?
- [ ] **Step 4:** Junie `--task`: what its process file holds, and whether its flag is visible in the process arguments.
- [ ] **Step 5:** Save each captured JSON (ids and paths replaced) under `internal/domain/testdata/sessionlog/`. Move the answers into the spec's tables. If Junie cannot resume from another folder, its removed-worktree question offers Cancel only, with the reason.
- [ ] **Step 6:** Commit: `docs: session history: agent behaviour verified`.

### Task 2: `internal/agenthist` store

**Files:** Create `internal/agenthist/agenthist.go`, `file_store.go`, `file_store_test.go`. Modify `internal/archtest/import_guard_test.go` (frontend ban + leaf budget: stdlib, `filelock`, go-toml, `golang.org/x/sys` not needed).

**Interfaces — Produces:**

```go
type Place struct{ RepoPath, RepoName, Worktree, Branch string } // RepoPath = main checkout

type Launch struct { // one start; alive while its session is
	ID      string // minted before the start; the child's GG_LAUNCH_ID
	Session string // full session id, set once the start returned
	Agent   string
	Label   string // "Claude (yolo)"
	Name    string
	Command string // the [[tools.command]] template as launched; "" = typed in a terminal
	Yolo    bool
	Typed   bool
	Place
	Started time.Time
	Conv    string // the conversation it shows now ("" = none yet)
}

type Conversation struct {
	Agent, ID, Title, Label, Name, Command string
	Yolo, Typed bool
	Place
	Created, LastUsed time.Time
	Launch     string // the launch it last ran under
	NoResume   string // reason code: "" | "agent" | "ambiguous"
}
func (c Conversation) Key() string // Agent + "/" + ID, or "launch/" + Launch when ID is ""

type Event struct{ Conv, Prompt, Title string; At time.Time }

type Store interface {
	Load() (launches []Launch, convs []Conversation, err error) // convs newest LastUsed first
	PutLaunch(Launch) error
	Apply(launchID string, e Event) error // ErrNoLaunch when unknown
	DropLaunches(dead func(Launch) bool) error
	Forget(key string) error
}
func NewFileStore(root string) *FileStore
func ValidConvID(id string) bool
func CleanTitle(s string) string
var ErrNoLaunch, ErrNewerFormat error
const MaxConversations, MaxTitle, Format = 500, 120, 1
```

`Apply` rules: a valid `Conv` becomes the launch's `Conv`. The conversation row is created when `Prompt` or `Title` is set, copying the launch's fields; an existing row gets the launch's `Name` (if set), `Command`, `Yolo`, `Place`, `LastUsed`. `Prompt` fills `Title` only while it is empty; `Title` always replaces it.

- [ ] **Step 1:** Failing tests: `TestStartWithoutPromptStoresNoConversation`; `TestClearMakesSecondConversation` (two `Conv` values under one launch → two rows, launch shows the second); `TestResumeUpdatesSameRow` (new launch, same id, `Yolo` changed → one row, new mode); `TestPromptTitleThenAgentTitle` (`"why red"` then Title `"Race gate"` → `"Race gate"`, a later prompt keeps it); `TestTitleIsOneCleanLine` (`"\x1b[31mfix\nthe  gate" + 200×"界"` → starts `"fix the gate"`, no control rune, ≤120 runes); `TestCapKeepsNewest500`; `TestConcurrentWriters` (two stores on one root, 20 goroutines each → 40 rows); `TestCorruptFileIsSetAside` (renamed `*.corrupt-*`, load empty); `TestNewerFormatIsReadOnly` (`format = 2` → `ErrNewerFormat` from Load and every write, bytes unchanged); `TestFileMode0600` (skip on Windows); `TestValidConvID` (accepts the three captured ids; refuses `""`, `"-x"`, `"a b"`, `"$(x)"`, 129 characters).
- [ ] **Step 2:** `go test ./internal/agenthist/` → FAIL (undefined).
- [ ] **Step 3:** Implement on the pattern of `internal/linkhist/file_store.go`.
- [ ] **Step 4:** `go test ./internal/agenthist/ ./internal/archtest/` → ok.
- [ ] **Step 5:** Commit: `feat: agenthist: store of agent launches and conversations`.

### Task 3: Per-agent launch, resume and mode rules

**Files:** Create `internal/exttool/history.go`, `history_test.go`.

**Interfaces — Produces:**

```go
type HookSpec struct{ Exe, Dir string } // absolute gg path; directory for generated hook files

func CanResume(agentID string) bool                    // claude, junie, codex
func HasYolo(agentID, command string) bool
func SetYolo(agentID, command string, on bool) string  // adds after the program / removes the flag
// Instrument adds the agent's hook argument after the program. ok=false returns command unchanged.
func Instrument(agentID, command string, h HookSpec) (out string, files map[string]string, ok bool)
// Resume turns a launch template into the one that reopens id: prompt slot gone, resume argument in.
func Resume(agentID, command, id, dir string) (string, bool)
func ResumesElsewhere(agentID string) bool // claude, codex; junie needs its original folder
func PlainCommand(agentID string) string               // the catalog's safe session template
```

- Program position: the first word (or double-quoted first word), as `domain.SessionProgram`, and only when its base name is one of the agent's `Bins`. Any other shape: `ok=false`.
- `Instrument` is refused when the command already has `--settings` (claude), `--config-location` (junie) or `notify` (codex). The codex config's own `notify` is checked by the caller in Task 5.
- Claude and Junie: `files` holds `claude-hooks.json` / `junie-hooks.json`, the events `SessionStart` and `UserPromptSubmit`, `"timeout": 5`, command `<quoted exe> __session-hook <agent>`. Codex: `-c 'notify=["<exe>","__session-hook","codex"]'`. Quote with `template.QuoteArg`.
- Resume: claude `--resume <id>` and junie `--resume --session-id=<id>` after the program; codex ` -C <dir> resume <id>` at the end, where the prompt slot was (`Resume` takes the folder too).

- [ ] **Step 1:** Failing table tests over **every** `CatSession` template in `Builtins()` for the three agents: `TestInstrument`, `TestResume` (result contains the id once and no `<prompt`), `TestSetYoloRoundTrip` (on then off = the normal template), `TestYoloFlagsMatchCatalog` (`HasYolo` == `OptIn` for each session row, so a new flag cannot be forgotten), `TestInstrumentLeavesUnknownShapesAlone` (`cd x && claude`, `env A=1 claude`, `my-wrapper`, `claude --settings x` → unchanged, false), `TestQuotedWindowsPath` (`"C:\Program Files\x\claude.exe" <prompt>`), `TestExtraFlagsKept` (`claude --model opus <prompt>` → resume keeps `--model opus`).
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement. **Step 4:** `go test ./internal/exttool/` → ok, `catalog_versions.golden` untouched.
- [ ] **Step 5:** Commit: `feat: exttool: hook, resume and mode rules per agent`.

### Task 4: `gg __session-hook`

**Files:** Create `internal/domain/sessionlog_hook.go`, `sessionlog_hook_test.go`. Modify `cmd/gg/main.go` (beside `__mermaid`), `internal/agentsession/session.go` (`childEnv` also drops `GG_LAUNCH_ID`).

**Interfaces — Produces:**

```go
func ParseHook(agentID string, data []byte) (agenthist.Event, bool)
func SessionHook(args []string, stdin io.Reader, getenv func(string) string) int // always 0
```

Claude: `session_id`, `prompt`. Junie: `session_id`, `prompt` (its `cwd` is ignored). Codex: JSON in the last argument, `thread-id`, first of `input-messages`; dropped unless `~/.codex/sessions/**/rollout-*-<id>.jsonl` exists and its first line's `thread_source` is not `subagent`; `Title` from `session_index.jsonl`.

- [ ] **Step 1:** Failing tests on the `testdata/sessionlog` fixtures: `TestParseHook` (table, exact id and prompt), `TestSessionHookIsSilent` (bad JSON, bad id, no `GG_LAUNCH_ID`, unknown launch, lock held → returns 0, nothing on stdout or stderr), `TestSessionHookReturnsWithin5s` (stdin that never closes).
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement. **Step 4:** Run → ok; `go build ./cmd/gg && echo x | ./gg __session-hook claude; echo $?` → only `0`.
- [ ] **Step 5:** Commit: `feat: hidden __session-hook command records conversations`.

### Task 5: Record Start agent launches

**Files:** Create `internal/domain/sessionlog.go`, `sessionlog_test.go`. Modify `internal/domain/agentspawn.go` (`SpawnRecord.Record bool`), `sessions.go`, `internal/config/{config,template}.go`, and the callers `tui/agent_start_popup.go`, `tui/websession.go`, `web/session_lifecycle.go` (set `Record: true`). `agentverbs.go` stays as it is.

**Interfaces — Produces:**

```go
type SessionLogOptions struct{ Disabled bool; Exe, Dir string; Store agenthist.Store } // test seam; nil = defaults
func SetSessionLog(o SessionLogOptions)
// config
ConsoleConfig.HistoryKey string           `toml:"history_key"`             // default "alt+r"
ConsoleConfig.DisableSessionHistory bool  `toml:"disable_session_history"`
```

`StartAgentSession` with `rec.Record`: mint the launch id, `PutLaunch`, `Instrument` the template, write the hook files if their content differs, add `GG_LAUNCH_ID` to the environment, start, then set `Session`. The launch exists before the program starts, so an early hook finds it. Any failure on the way: start the original command. Codex: no `notify` when `$CODEX_HOME/config.toml` (default `~/.codex`) sets one; the reader of Task 7 finds the id instead. Agents that cannot resume (kimi, antigravity, custom) get a conversation at once with `ID ""`, `NoResume "agent"`.

Title: the session-state watcher already reads the terminal title. For claude and junie, when it changes, strip the leading glyph and space and `Apply` it as `Title`; ignore `Claude Code`, `Junie` and an empty one.

- [ ] **Step 1:** Failing tests with a stub agent named `claude` (an `sh` script on a temp `PATH` that reads its `--settings` file and runs the hook): `TestStartAgentIsRecorded`; `TestStartSurvivesBrokenStore` (state directory read-only → session runs, original command); `TestOriginalCommandWhenDisabled` (argv has no `--settings`); `TestDefaultTitleIgnored`; and `TestOnlyStartAgentIsRecorded`, a table over worker (`agent_start`), commit message, review, conflict, conflict-complete, interactive task, `StartToolSession`, plain terminal → store empty.
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement, with `settingDocs` entries. The approval box (TUI and page) gains the line `gg adds a hook that records this session for alt+r`.
- [ ] **Step 4:** `go test ./internal/domain/ ./internal/config/ ./internal/tui/ ./internal/web/` as four parallel runs → ok.
- [ ] **Step 5:** Commit: `feat: record sessions started with Start agent`.

### Task 6: `internal/termprocs`

**Files:** Create `termprocs.go`, `procs_linux.go`, `procs_other.go`, `procs_linux_test.go`. Modify `internal/agentsession/session.go` (`func (s *Session) PID() int`), `archtest` (leaf: stdlib).

**Interfaces — Produces:**

```go
type Proc struct{ PID, PPID int; Args []string; Cwd string; Started time.Time; Foreground bool }
var ErrUnsupported error
func List(root int) ([]Proc, error) // descendants of root on root's terminal, parents first
```

Linux: `/proc/<pid>/stat` (ppid, tty, pgrp, tpgid, start), `cmdline`, `cwd`. Other systems: `ErrUnsupported`; typed agents are then not listed.

- [ ] **Step 1:** Failing tests in a real PTY: `TestListSeesForegroundChild` (`sh` running `sleep 30`: args, cwd, `Foreground`), `TestBackgroundChildIsNotForeground`, `TestOtherTerminalExcluded` (a child in its own PTY is not listed), `TestGoneRoot` (error, no panic).
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement. **Step 4:** Run → ok; `GOOS=windows go vet ./internal/termprocs && GOOS=darwin go vet ./internal/termprocs` → clean.
- [ ] **Step 5:** Commit: `feat: termprocs: programs running in a terminal`.

### Task 7: Agents typed into a gg terminal

**Files:** Create `internal/domain/sessionlog_typed.go`, `sessionlog_typed_test.go`. Modify `sessions.go` (`StartTerminal` starts the watcher; `StartToolSession` does not).

**Interfaces — Produces:**

```go
type typedState struct{ Conv, Title string; Prompted, OneShot, Ambiguous bool }
func readTyped(agentID, home string, p termprocs.Proc) (typedState, bool)
func typedAgent(ps []termprocs.Proc) (agentID string, p termprocs.Proc, ok bool)
```

- Every 2 s while the terminal runs. `typedAgent`: the first foreground program whose base name is an agent's `Bins`, looking through a `sh`/`bash`/`node` script (Junie's launcher); refused when an ancestor below the terminal's shell is `gg`.
- Claude: `~/.claude/sessions/<pid>.json`; `entrypoint` other than `cli` = one-shot; `name` only when `promptedAt` is set. Junie: `~/.junie/processes/<pid>-*.json` + `taskName`; `--task` = one-shot. Codex: session files of the start day and the next whose first line has the same `cwd`, `originator` `codex-tui` and a time not before the start; exactly one = the id, kept for that program's life; more = `NoResume "ambiguous"`; title from `session_index.jsonl`. `codex exec` = one-shot.
- Place from the program's folder: worktree root, branch and main checkout through a `domain` service opened there; not a repository = not stored. Mode from the program's arguments.
- The launch is `Typed`, `Command ""`, `Session` = the terminal's; it ends when the program does.

- [ ] **Step 1:** Failing tests with a temp home built from fixtures: `TestReadTyped` (table for the three agents, one-shot for each, truncated JSON → not ok), `TestTypedClearMakesSecondRow`, `TestStaleClaudeNameAfterClear`, `TestTwoCodexInOneFolderIsAmbiguous`, `TestAgentStartedByGgIgnored`, `TestTypedOutsideRepoNotStored`, `TestTypedUsesProgramsFolder` (shell did `cd` into another worktree), `TestToolSessionNotWatched`.
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement. **Step 4:** `go test ./internal/domain/` → ok.
- [ ] **Step 5:** Verify live in a real gg terminal with `claude`, `junie`, `codex` and one `claude -p`: three rows, the right modes. Commit: `feat: record agents typed into a gg terminal`.

### Task 8: Rows, search and grouping

**Files:** Extend `sessionlog.go`; create `sessionlog_tree.go`, `sessionlog_tree_test.go`.

**Interfaces — Produces:**

```go
type SessionRun int // SessionNotRunning | SessionHere | SessionElsewhere
type SessionLogRow struct {
	Key, Agent, Title, Label, Name, NoResume string
	Yolo, Typed bool
	Repo, RepoPath, Worktree, Branch string
	LastUsed time.Time
	Run  SessionRun
	Live SessionID // the console or terminal to open when Run == SessionHere
}
func SessionLog(ctx context.Context) ([]SessionLogRow, error)
func ForgetSession(key string) error

type SessionLogView int // SessionLogByDay | SessionLogByRepo
type SessionLogQuery struct{ View SessionLogView; Text string; Only, First []string; Now time.Time } // repo paths
type SessionLogLine struct{ Depth int; Kind SessionLogKind; Day time.Time; Text, Path string; Row *SessionLogRow }
// Kind: LineDay | LineRepo | LineBranch | LineSession
func SessionLogTree(rows []SessionLogRow, q SessionLogQuery) (lines []SessionLogLine, best int)
```

`best` is the index of the session line to put the cursor on: highest `fuzzy` score, newest on a tie or with no text, -1 when empty. Repositories with one name are told apart as `workspace.HeadingLabels` does. Days are local calendar days of `LastUsed`; order is newest first, `First` repositories before others.

- [ ] **Step 1:** Failing tests: `TestTreeByDay` and `TestTreeByRepo` (the spec's sample as input, exact kinds, depths and texts), `TestSearchKeepsGroups`, `TestSearchYoloAndNegation` (`yolo !codex`), `TestBestMatchGetsCursor`, `TestMembersFirst`, `TestOnlyScope`, `TestDayBoundaryLocal` (23:59 / 00:01 with a fixed zone), `TestSameNamedRepos`, `TestRowNotRunningAfterOwnerDied` (launch whose gg process is gone), `TestRowElsewhere` (session in another live registry), `TestOldConversationOfRunningConsoleIsIdle` (after `/clear`).
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement; `SessionLog` also calls `DropLaunches` for dead ones. **Step 4:** Run → ok.
- [ ] **Step 5:** Commit: `feat: session log rows, search and grouping`.

### Task 9: The TUI window

**Files:** Create `internal/tui/session_log_popup.go`, `_test.go`, `internal/promptstate/sessionlog.go` (`SessionLogByRepo() bool`, `SetSessionLogByRepo(bool) error`). Modify `model.go`, `console.go` (both passthrough maps, bound-console interception), `command_palette.go`, `footer.go`, `help.go`, `sessions_popup.go` (hint to alt+r when empty), the four bundles.

**Interfaces — Consumes:** Task 8. **Produces:** `func (m Model) openSessionLog() (Model, tea.Cmd)`, `func (m Model) historyKey() string`, `type sessionLogPopup`.

- Loaded off the UI thread; "Loading…" until then. `os.Stat` of each worktree runs in the same command and marks `(worktree removed)`. While open it reloads when the session list changes and every 2 s.
- Keys exactly as in the spec's table. alt+r again closes it. Blocked by a modal, a running process, or text being typed elsewhere, like alt+w.
- Session rows reuse `sessionActivityText`; branch rows the Branches tab's styles. Dim rows give their reason: `cannot be resumed: gg does not know this agent's session id` / `cannot be resumed: two Codex sessions started here at the same moment`.
- Empty: `No sessions yet. Agents you start here will be listed.`

- [ ] **Step 1:** Failing tests: `TestAltROpensFromPanelsAndBoundConsole` (the key does not reach the agent), `TestTypingFiltersAndMovesCursor`, `TestTabSwitchesViewAndIsRemembered`, `TestCtrlSScopesToWorkspace`, `TestCursorSkipsHeadings`, `TestEscClearsThenCloses`, `TestCtrlXAsksCancelFirst`, `TestRowsFitWidth` (sizes 60x20 and 200x50, wide-character title).
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement. **Step 4:** `go test ./internal/tui/ ./internal/i18n/ ./internal/promptstate/` → ok.
- [ ] **Step 5:** Look at both views with `./tui-capture.sh` and compare with the spec's sketches. Commit: `feat: alt+r lists and searches every agent session`.

### Task 10: Resume

**Files:** Create `internal/tui/session_resume.go`, `_test.go`; `internal/domain` `ResumeCommand`. Modify `console_scope.go` (`consoleSwitch.start *resumeStart`, run by `settleConsole`), `agent_start_popup.go` (share its start command and approval box).

**Interfaces — Produces:**

```go
// domain: the command for a row in a mode, with approval text that has no id in it
func ResumeCommand(cfg config.Config, key string, yolo bool) (tc config.ToolCommand, approve string, err error)
// StartAgentSession: SpawnRecord.Resume string (conversation key)
// tui
func (m Model) resumeSession(row domain.SessionLogRow, yolo bool) (Model, tea.Cmd)
```

- The template is the saved one; for a typed row the first configured session command of that agent and mode, else `exttool.PlainCommand`. `SetYolo` to the asked mode, then `Resume`, then `Instrument`.
- Approval is keyed on the template before the id is added, so each mode is asked once per repository.
- Order: here → `openSessionAnywhere`; elsewhere → refuse; worktree there → same repository starts at once, a member adopts then starts, another repository goes through `guardedReRoot` and starts when its snapshot lands; worktree gone → modal `cancel` / `resume in main checkout` (refused with the reason unless `ResumesElsewhere`); repository gone → refuse with the path.
- Liveness is read again right before the start, under the store lock, and the new launch written with `Conv` set: the second of two resumes sees it and is refused.

- [ ] **Step 1:** Failing tests: `TestResumeKeepsMode`, `TestCtrlYSwitchesModeAndAsksApproval`, `TestResumeNeverSendsPrompt` (argv of the stub), `TestResumeInMemberStaysInWorkspace`, `TestResumeElsewhereSwitchesThenStarts`, `TestSwitchRefusedStartsNothing`, `TestRemovedWorktreeOpensOnCancel`, `TestResumeRunningOpensConsole`, `TestTypedRunningOpensTerminal`, `TestResumeTwiceStartsOnce`, `TestBranchChangedIsSaid`.
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement. **Step 4:** `go test ./internal/tui/ ./internal/domain/` → ok.
- [ ] **Step 5:** Commit: `feat: resume an agent session from the session window`.

### Task 11: End-to-end scenarios

**Files:** Create `e2e/scenarios/tui_session_log.toml`, `tui_session_log_workspace.toml` + goldens. Modify `e2e/scenario.go`, `tui.go`: `[tui] session_log = """<agent-sessions.toml>"""`, `{{root}}` expanded, clock frozen by the harness.

- [ ] **Step 1:** `tui_session_log`: by day, by repository, search `yolo`, forget (Cancel), removed worktree question.
- [ ] **Step 2:** `tui_session_log_workspace`: members first, ctrl+s.
- [ ] **Step 3:** `go test ./e2e/ -run SessionLog -update`, read every golden against the spec, run again without `-update` → ok. Commit: `test: e2e scenarios for the session window`.

### Task 12: gg web, server side

**Files:** Create `internal/web/sessionlog_http.go`, `_test.go`. Modify `session_lifecycle.go`, `internal/tui/websession.go`; `domain.SessionStartRequest` gains `Resume string; Yolo bool`.

**Interfaces — Produces:** `GET /api/session-log?view=day|repo&q=&scope=all|open` → `{lines, best, view}`; `POST /api/session-resume {key, yolo, main_checkout, approve, cols, rows}` → `{id, worktree}`, 403 `needs_approval`, 409 with a reason `elsewhere` / `worktree_gone` / `repo_gone`; `POST /api/session-forget {key}`.

The key is looked up in the store; no path or command is taken from the page. Hosted: the terminal starts it, as with Start agent.

- [ ] **Step 1:** Failing tests: `TestSessionLogWire`, `TestResumeUnknownKey` (404), `TestResumeNeedsApproval`, `TestResumeRefusals`, `TestHostedResumeGoesToTerminal`, `TestWritesNeedGuard`.
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement. **Step 4:** `go test ./internal/web/ ./internal/tui/` → ok. **Step 5:** Commit: `feat: web endpoints for the session log`.

### Task 13: gg web, the window

**Files:** Create `internal/web/static/sessionlog.js`. Modify `index.html`, `polish.css`, `keys.js`, `console.js` (alt+r by `e.code === "KeyR"`, also from a focused console), `palette.js`, the help overlay.

- [ ] **Step 1:** The same rows, keys and wording as the TUI; plus click = select, double click = resume, and buttons for both modes, view and scope. Cancel is the focused button in both questions. A resume of another repository follows the existing repository switch.
- [ ] **Step 2:** Check in Chromium and Firefox, standalone and hosted, with a two-repository workspace: real clicks and keys through open, search, resume, other mode, forget, removed worktree. Compare screenshots with the TUI capture. `ctrl+s`, `ctrl+x` and `ctrl+y` must not reach the browser while the window is open.
- [ ] **Step 3:** `go test ./internal/web/...` → ok. Commit: `feat: gg web: the agent sessions window`.

### Task 14: Docs, gate, review

- [ ] **Step 1:** `CHANGELOG.md`, `README.md`, `docs/CLAUDE-details.md`; one row each for `agenthist` and `termprocs` in `CLAUDE.md`. No agent-facing CLI change, so no skill bump.
- [ ] **Step 2:** `git merge main` into the branch if it moved. `./test.sh race` to a log file; read the verdict in a separate call: "all green".
- [ ] **Step 3:** One read-only review subagent over the whole branch, with the spec and this plan. Fix what it finds; run the gate again.
- [ ] **Step 4:** Build `bin/gg` in the worktree, give its absolute path, and ask before merging.
