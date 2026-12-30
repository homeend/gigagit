# CLAUDE.md — gigagit (`gg`)

Guidance for Claude Code (and humans) working in this repo.

## What this is

**gigagit** (`gg`) is a Go terminal git client aimed at very large monorepos
(~100GB, ~20GB head). It blends GitKraken's one-key smart operations with
lazygit's fast keyboard TUI, runs cross-platform (Linux/macOS/Windows), and
shells out to the system `git` binary rather than reimplementing git.

Module: `github.com/homeend/gigagit` · Go 1.26.

## Workflow

**NO IMPLEMENTER SUB AGENTS.** Do every implementation task in the main
session yourself — no parallel implementer fan-out, no "dispatch to a
subagent" step for writing code. Plans are executed sequentially by the one
session that wrote them. **Exception: REVIEW subagents are fine** — the
final whole-branch review (and any other read-only review pass) may run as a
fresh subagent on the most capable model; it must stay read-only (no edits,
no commits, no test runs that write into the worktree).

**Always develop features in a worktree.** Create a dedicated worktree with a
feature branch (`gg branch create <feat/...>` + `gg worktree add --branch
<feat/...>`), commit the work there, then `gg merge` it back into `main` and
remove the worktree. Never build feature work up uncommitted (or commit it
directly) in the main checkout.

## Architecture

A **frontend-agnostic core engine** drives the frontends over thin git verbs:

```
   TUI (Bubble Tea)   CLI (scriptable)   MCP (stdio)   Web (loopback)
                \            |            /       /
                 \           |           /       /
                  internal/domain  ← commands run via Execute under a
                                     per-repo reservation (repogate)
                             |
                   internal/engine  ← operations emit Events,
                                       resolve forks via a Decider
                             |
     internal/git (verbs) → internal/gitcmd (argv builder)
                             → internal/gitexec (process Runner + Fake)
```

The keystone contract: an **`Operation`** (`Operation.Run(ctx, OpDeps) (Result, error)`)
streams a tagged-union **`Event`** (`Progress`/`GitLine`/`DecisionNeeded`/`Timing`/`Done`)
and resolves mid-flight forks through a **`Decider`** that only ever picks from an
**option list**. This is designed for the non-blocking MCP case, so the TUI (a
modal), CLI (a flag-driven policy), and web (a parking SSE modal) fall out of
the same contract. The hero feature is a worktree-aware **SmartPull** decision
tree.

**Deep per-package/per-feature detail lives in `docs/CLAUDE-details.md`**
(the archived long-form package map: every op's semantics, decision ids,
gotchas, and design rationale). Consult it before changing an existing
feature; keep THIS file's map to one line per package.

### Package map (`internal/`)

| Package      | Responsibility |
|--------------|----------------|
| `engine`     | Operations + the `Event`/`Decider`/`Result` contract. Smart ops (`SmartPull`, `SmartSwitch`, `SmartMerge`, `SmartRebase`), `Commit`, `Push`, `Stash`, worktree/patch/export/config ops, AI capture ops (`GenerateMessage`, `ReviewChanges`, `CompleteConflict`, `ConflictAgent`) as `CaptureTask`s (`Prepare`/`Collect`; `Run` = prepare → capture → collect), branch-version snapshots, `SendToForge` (one confirm, then the forge writes in a fixed order over a domain-built plan and ledger), `ApplyMigration` (which runs the `MigrationAction` it is handed — `DiscardRefs` or a domain-supplied converter — and only then stamps the format marker). Ops act on a `GitOps` interface; seams: `HookRunner`, `CaptureRunner`, `RepoAt` (a `git -C <dir>` view of another worktree, behind `RecycleWorktree`), `ShelveStaged` (domain stores another worktree's index as one shelf set). English event prose + localizable `Msg{Format,Args}` channel via `msg.go` helpers only. |
| `preflight`  | Pure feature-requirement registry + resolver: features declare data-format ranges, a superseded machine-local store (`LegacyStore`), a machine-local store a newer gg wrote (`NewerLocal`), a minimum git version, a usable forge CLI and a criticality (a `Silent` feature never raises a notice); a `Migration` names its action and says whether it is `Lossless` (the zero value asks for consent). `Resolve` maps probe results to Satisfied/Repairable/Unsatisfiable. DAG leaf; `domain` runs the probes and owns the migration op. |
| `domain`     | Frontend-facing command + query layer: `Execute` under the repo-gate reservation; singleflight-coalesced reads (`Snapshot`/`Status`/`CommitFeed`/…); the cached `Differ`; conflict/paused-op detection; review + conflict-complete report wrappers; branch-version and repo-health queries; once-per-session forge detection + pull-request queries (`PullRequests`/`PRComments`/`PRFetchOp`/`PRPair`) and sends (`PRSendOp`, the send ledger + settle pass; agents never send); `FetchUnattended`/`FetchOnStart` — the one way to fetch unasked (any non-read `Execute` cancels it; once per repository per process); the process-global AI-task scheduler `Tasks()` (per-key FIFO, `[tasks] max_parallel` cap, headless via `Execute`, interactive via a session + `$GG_MESSAGE_FILE` watcher); the process-global session-state watcher `SessionStates()` (`observe` is THE entry: `agentstate` profile → per-session `sessionTracker` (holds, grace, stalls) → `SessionActivity` with `ReadyAt` for `agent_wait`; a numbered notice ring, per-frontend subscriptions); the agent report store and `AgentWait`, a parent's long-poll on its workers; agent tours (`AgentTour`: a brief / latest report composed as an overview). Permanent overviews (`SaveOverview`/`Overviews`: a commit note tagged `overview`, checked whole against the commit, shown only as itself). Owns the **compare algebra**: `EvalEndpoint`/`EvalLink` turn an endpoint or a `gg://` link into a `FileSet` (bounded = a key set, unbounded = a whole tree) and `CompareSets` is total over the 2×2 — no frontend screens a pair. |
| `repogate`   | Per-repo reservation gate (Read/RefWrite/TreeWrite, writer-preferring FIFO, escalation; `AcquireLong` marks a minutes-long hold — an incompatible acquire is refused at once with `BusyError`, never queued), process-global registry keyed by git common dir. |
| `git`        | Thin git verbs on `*git.Repo` — one verb ≈ one git invocation. `InDir(dir)` = the same verbs against another worktree (`-C <dir>` runner wrapper). Worktree file I/O rejects paths escaping the tree; stat-level probes (`PausedOpIn`, `LockFiles`) avoid git invocations; version-ref naming/parsing shared with engine/domain. |
| `rebaseplan` | Pure interactive-rebase plan model + todo/message rendering. Quoting targets **git's own POSIX sh** (even on Windows): single-quote dance + backslash→slash conversion. |
| `gitcmd`     | Fluent argv builder (`New("sub").Arg(...).ArgIf(cond, ...).ToArgv()`). |
| `gitexec`    | `Runner` interface (`Run`/`Stream`), real `ExecRunner`, `FakeRunner` for tests. Cancellation sends SIGTERM (not SIGKILL) so git releases its lockfiles; `WaitDelay` bounds the grace; `LimitRunner` caps concurrent git subprocesses; `InFlight`/`Slots` list running gits for the TUI's alt+U state dump (`domain.WriteProcessState`). |
| `gitwatch`   | Pure fsnotify wrapper + `.git`-layout path→source map + debounced `Watcher`; backs event-driven auto-refresh. No git/TUI/domain imports. |
| `filewatch` | Pure fsnotify watcher over a SET of files (dir watches, exact-path filter, per-path debounce) behind open-file reloads; the TUI's stat poll stays the source of truth. DAG leaf. |
| `linknav`    | The one `gg://` link → navigate builder (`Resolve`, `Command`, `HunkLine`, `AtLink`, `RepoOnly`) shared by the CLI (`gg open`, `gg session navigate`) and the TUI's `#` paste prompt; carries the `?<kind>=<id>` landing hint and treats a hint as a place, so a hint-only link navigates; domain + steer + model, never a frontend. |
| `linkhist`   | Per-repo 20-entry MRU of copied `gg://` links (records only, TOML + the shared file lock under XDG state); dedup-to-top on the link text. Owned by `domain`; frontends never import it. |
| `sessionreg` | Machine-wide registry of live agent sessions: each TUI publishes `<proc>.json` (sessions + its worktree) under XDG state, mtime liveness + sweep (the steer presence precedent), `ProcAlive` per OS. DAG leaf (stdlib + x/sys). |
| `wtclaim`    | An agent's claim on a worktree: one O_EXCL TOML file (`gg-claim`) in the worktree's git dir + a claim lock; liveness is the caller's question. DAG leaf. |
| `wtguard`    | "May this worktree be taken?": the `Guard` interface + `Run` (cheap guards first, facts + blockers); domain providers implement it per source, `domain.WorktreeGuardSet` composes them for the inventory, claims and the recycle op (`OpDeps.Guards`). DAG leaf. |
| `agentlink`  | The one client of a TUI's agent channel (bearer header, lazy connect, re-dial a dead session, never repeats a call) behind the `gg mcp` forwarder and `gg agent`. DAG leaf (stdlib + go-sdk). |
| `taskhist`   | Machine-local history of AI tasks: the last 50 records across all repos + one result and one output-tail file each (TOML + the shared file lock under XDG state). Owned by `domain` (`Tasks()`); frontends never import it. |
| `filelock`   | The one cross-process `O_EXCL` lock file (owner token, stale-lock breaker, Windows `ErrPermission` retry) behind the per-repo state files, plus `Rename`/`ReadFile`: the one way to replace and read a state file (Windows refuses both while another handle has it open; they wait up to 1 s, once per file that stays blocked). Stdlib-only DAG leaf, open to every other leaf. |
| `steer`      | Live-steering protocol leaf: a per-worktree file inbox (presence with mtime liveness, temp+rename command/reply files, an fsnotify wake) that `gg session` uses to drive a running TUI or `gg web` page. Targets name the working tree, the index, a commit, or a MERGE PREVIEW (a branch pair; the consumer resolves the tip). `DocsDir(inbox)` + `WatchFilter` serve the session-docs store; `RetiredVerb` names the note/overview verbs every consumer refuses; `AskMemdoc` + `MemdocsPresence` reach a gg holding memory documents without changing how any other verb routes. stdlib + fsnotify + filelock only; `tui`/`cli`/`web`/`mcp` import it directly. |
| `agentdocs`  | Store of what an agent shows beside the code (temporary notes on open working-tree files, overview documents with anchors): memory for an unattached root, and — `Attach(root, worktree, docsDir)` — a cache of the worktree's session-docs DIRECTORY (`<inbox>/docs/`: `<id>.md` overviews with TOML front matter, `<id>.toml` notes carrying their anchor lines; spec 2026-10-18-gg-session-docs) that it loads, watches (fsnotify + poll) and writes through (temp + rename, writer-minted ids). Ids, alignment (`Align`; cold placement from `lines`, then exact-line re-anchoring), the anchor grammar + `ParseOverview`, limits, reply prose, a change signal; keyed tours (`FileTour`: fixed file names on an attached root); backing per overview (`AddMemoryOverview`: no file, survives attach/detach; `AnswerMemdoc` answers the `memdoc_*` verbs), plain text. `Shared()` is the one per process the TUI and the page it hosts share; a standalone gg web keeps its own. DAG leaf (markdown, steer, textdiff, notemeta, clock, go-toml); TUI and web import it directly. |
| `fuzzy`      | Query → ranked candidates for every fuzzy filter (F window, path popup, branch suggestions, web finder): fzf's own matcher imported in-process (`fzf/src/algo`, path scheme, smart case) behind a parser for fzf's syntax (`'exact ^prefix suffix$ !not`, space = AND); bounded top-N heap. DAG leaf. |
| `termimg`    | Pure image → terminal cells: `Decode` (stdlib PNG/JPEG/GIF, pixel cap), `Shrink` (bounded working copy), `Cells` (half-block ▀ cells, box-averaged, aspect-true, never upscaled), `Ramp` (luminance glyphs for a colourless terminal). The TUI paints the cells with a row decorator. DAG leaf. |
| `gitconfdocs`| Pure curated git-config catalog (~64 keys with defaults/kinds) behind the config explorer; staleness-tested against `git help -c`. DAG leaf. |
| `i18n`       | TUI translation layer: English-text-as-key TOML bundles (embedded ja/ko/zh/ru + user overlays). AST-gate tests in `internal/tui` enforce literal keys, full four-bundle coverage, and verb agreement. Engine/CLI prose and decision option VALUES stay English (agent-facing protocol); only rendering is localized. |
| `model`      | Shared plain data types (`Status`, `Branch`, `Worktree`, `Commit`, `FileAddress`, `Endpoint`, `GitLock`, …) and `CheckoutKey` (`KeyOf`/`SamePath`: a checkout path's identity — cleaned, slash form, case-folded on Windows/macOS — the ONE rule every path comparison and slot/registry key uses; never for I/O or display). Also the `gg://` `Link` grammar (`ParseLink`/`String`/`Address`; targets: a sha, `@staged`, `@ref:<name>`, `@<a>..<b>`, `<target>...<source>`, a line may be a range `:<a>-<b>`; an uncommitted line may end `:<line>~<fp>` — a line fingerprint the resolver re-finds, a range's block fingerprint is only checked (changed = stale); plus a trailing `?<kind>=<id>` hint — `?` is a separator, so no path, checkout path or refname may hold one). |
| `tui`        | Bubble Tea Elm-style UI (value-receiver `Model`, panels, layer stack, modal Decider, async ops). Per-source refresh registry + background auto-refresh lane + file-watch; command palette; popups embed `popupMax` for ctrl+t maximize; agent consoles (`console.go`) over the Commits column with Worktrees/Branches session sub-rows and a `tea.WithFilter` quit guard; per-worktree view slots (`worktree_view.go`: a shown console views its worktree, an in-repo switch swaps the slot and adopts gg's identity, other repos `reRoot`); workspaces (`repo_view.go`: a repository slot per member above the worktree slots, `switchRepo` a look / `guardedReRoot` an adopt, never `reRoot`; `workspace_rows.go`: grouped tabs + one `worktreeRing()`; `member_watch.go`: a watcher per sleeping member; `workspace_open.go`/`workspace_popup.go`/`workspace_launch_popup.go`); AI-task launch dialog, Headless tab and ◆ rows over `domain.Tasks()`; serves the gg web page in-process through the `WebHost` seam (`webhost.go`; `[web]`, `gg --web`, repo switches follow both ways, quit closes; `webhost_workspace.go`: owner of the page's open workspace); one interface is active at a time (`ui_switch.go`: Switch to web UI, the blocked screen). Every forge send goes through `forgeSendCmd` (plan off-thread, a TUI-worded confirm). New ops must be mapped in `opAffectedSources`. `Headless` (quiet mode, virtual timers, op waiter as a descriptor) drives the Model for the e2e golden screens. |
| `cli`        | Scriptable frontend; `cliDecider` answers forks from flags or stdin. Agent-facing terse verbs (`log`/`diff`/`show`/`add`/…), `gg batch`, `gg review` (+ `show`), `gg apply`, `gg versions`, `gg unlock`, `gg compare` (incl. `--save`/`--saved`/`--list`/`--remove`/`--rename`), `gg note`, `gg session note|overview|docs` (file operations on the session-docs directory, then one `file_focus`; `--memory` goes to the live gg instead), `gg links`, `gg pr` (read + send/reply/resolve/notes), `gg skill path`, `gg agent` (twins of the agent tools), `gg init --mcp`. |
| `mcp`        | MCP stdio frontend (`gg mcp`): read surface (UI state, bookmarks/shelves, compare, export, `gg://` link resolve/list/compare, stored review show) + gated mutations (cherry-pick, write-to-worktree). Domain-only frontend. Also hosts the TUI's agent channel (`AgentHost`: loopback streamable HTTP, bearer verified per request, eight `agent_*` tools) and, inside a gg console, forwards those tools from `gg mcp`. |
| `web`        | Loopback-only browser frontend: embedded SPA over domain queries + an op transport (SSE events, parking web Decider), AI actions as `domain.Tasks()` submissions through the launch dialog (`tasklaunch.go`, `static/launch.js`) + the AI tasks tab and ◆ rows (`tasks_http.go`), GitHub sends from a PR view (`/api/pr/send`). `Host` is the reusable core — standalone `gg web` (`Serve`) and the TUI (in-process, `hosted`: the page follows the terminal's repo; its own switch asks the terminal to switch; blocked while the terminal is active, `uiactive.go`) both run it. Workspaces: an owner behind the page's seams (`workspace.go`), the TUI when hosted, `workspace_owner.go` when standalone. Domain-only frontend; loopback + Host/Origin guards, allowlist resolution for wire values. The embedded page is the package `web/static` (shared with `overviewhtml`). |
| `prcache`    | On-disk per-repo pull-request cache: the PR list, the base repo and one JSON entry per recently opened PR (forge data, comments, derived git data keyed by merge base + head); 50 entries by last open, `Fresh` = read-time expiry; temp+rename under the shared file lock, corrupt files quarantined. Owned by `domain`; frontends never import it. DAG leaf. |
| `forge`      | Forge (pull-request) seam: the read-only `Provider` + the optional `Writer` (GraphQL mutations through `gh api graphql --input`, reached only through `engine.SendToForge`), the `gh` implementation (parsers, `RepoSlug`), the send marker, the neutral `Comment` + per-provider `Renderer` (`GitHubRenderer`, `RendererFor`: domain hands parts, the forge writes the markup); PR/comment types live in `model`. Owned by `domain`; frontends never import it. |
| `worktree`   | Shared worktree template resolution used by the TUI popup and the CLI. |
| `repos`      | Machine-local MRU registry of opened repositories (XDG state) behind the repo switcher. Entries carry the remote repository NAME (computed by the caller — this package stays a DAG leaf) so `domain.ResolveLink` can find a `gg://` link's checkout. |
| `repoid`     | A repository's own identity: the ID file `<common dir>/gg/repo-id` (never creates the git dir), the machine-local registry of the path each ID was last seen at (`repo-ids.toml`), and `Move`, the segment-wise old path → new path rewrite. DAG leaf; `domain/relink*.go` finds a renamed repository and moves what every store kept for it — only when asked. |
| `storemove`  | What the per-repository stores share when a repository moved: each store's `Adopt` merges the one kept under the old path into its own, reading strictly (an unreadable file is an error, never an empty store), the source removed only once the merged copy is written. DAG leaf. |
| `workspace`  | Machine-local registry of WORKSPACES: named, ordered sets of ≤10 repositories (main checkout paths, `model.KeyOf`) in `workspaces.toml` beside `repos.toml`; `Load`/`Save` under the shared file lock, `Containing`, pure `Add`/`Remove`/`Move` edits, `settings_repo`. The TUI imports it as it imports `repos`; `domain.RepoMainPath` is the member identity. DAG leaf. |
| `agentskill` | Embedded skills ("using-gg", "reviewing-with-gg", "gg-delegate" — overseer playbook + worker protocol, "gg-review", "gg-cross-review", "gg-overview" — present a result as notes + an overview) behind a Skill value type (go:embed + per-skill version marker); `Retired()` names whose installed copies init removes. |
| `agentinit`  | Hardcoded agent registry + detect/status/install behind `gg init` and the TUI Settings popup. |
| `exttool`    | Catalog of external tools/AI agents gg can run per task category (`conflict`, `commit_message`, `review`, `conflict_complete`, `session`) and modes (`terminal`, `capture`, `interactive`, `session`); template generation + detection; `$GG_MESSAGE_FILE`-wins-over-stdout capture contract; template families (`Version` + agent-version `Range` variants, `Pick`/`Variant`) behind a golden version-bump guard. |
| `agentstate`  | Pure agent-state detection: an `Observation` (screen tail, window title, OSC 9;4 progress) → `Detector` parts (`Screen` rules, `Title`, `ProgressReport`) composed per gg agent id by `First` in ONE table (`agents.go`: `ForAgent`, `Known`, `WithScreen` for `screen_*` lists) → `Profile.Read` → `Reading` (verdict + dialog `Options`/`CursorOptions`/`DialogOptions`, step timer, stall key); `Tail`. Stdlib-only DAG leaf, reached through `domain.SessionStates()`. |
| `progstatus`  | Pure Program Status Protocol (OSC 7501): `Parse` one report, `Records` keeps a terminal's current picture, `Reply` answers the support question. `agentsession` feeds it; `domain`'s `reportArbiter` weighs it against the screen. Stdlib-only DAG leaf. |
| `progresume`  | Pure Program Resume Protocol (OSC 7577): `Parse` one signed report (pid, argv, folder; the MAC checked against the session's token). `agentsession` feeds it; `domain` reads a Pi conversation's id from it, and nothing ever runs the reported command. Stdlib-only DAG leaf. |
| `agentsession` | Interactive programs (AI agents) in PTYs (`x/xpty`: creack/pty, ConPTY) with an in-memory `x/vt` emulator: `Manager` (Start/List/Kill/Remove/KillAll), `Session` (SendKey/Paste/Resize/Screen, `LastOutput`/`LastInput`, `Signals` = last OSC 0/2 title + OSC 9;4 state + OSC 7501 records + the last OSC 7577 command, raw `Tap`, `Input` mouse/alt-screen modes + `SendMouse`/`ScrollKey` (neither counts as input), `Clipboard` = last OSC 52 write, `History` = frozen scrollback+screen snapshot, `Extent` for its "new output"), a `Broadcaster` behind `Manager.Subscribe`/`Session.Subscribe` (per-subscriber coalescing wakeups — never a shared channel), process-group / job-object kill, 10k-line scrollback. DAG leaf; the one process-global manager is `domain.Sessions()` (survives `reRoot`). |
| `agenthist`  | Machine-local history of agent sessions behind alt+r (`agent-sessions.toml`, TOML + the shared file lock under XDG state): `Launch`es (a start on its way) and `Conversation`s (what an agent keeps), `Apply` for hook events, `ClaimResume` (one session per conversation). Records only. Owned by `domain` (`SessionLog`, `PlanResume`, `ResumeSession`); frontends never import it. DAG leaf. |
| `termprocs`  | The processes under a terminal's shell with their command lines, per OS: how `domain` sees an agent typed into a gg terminal. DAG leaf. |
| `config`     | TOML config (`.gg.toml`), field-level overlay (defaults→global→repo), `<seq>` counters, `[[tools.command]]` (with a template stamp + normalised fingerprint; `ReplaceToolCommand` rewrites one block) and `[[branches.filter]]` blocks, scoped line-edit writers. Repo config may live committed or machine-private (one active file). |
| `template`   | Pure token resolver for branch/path templates and external-tool commands (per-token-kind quoting; validation makes bad templates inert); `FlattenForCmd` cmd.exe repair; shared conflict-context doc rendering. |
| `textdiff`   | Pure line-alignment engine (Myers + guards) behind the side-by-side diff; optional word-level intraline spans. |
| `overviewhtml` | Pure overview → ONE self-contained HTML page (the export): the data shape (gg web's file/diff wire rows), `Render` inlines `web/static`'s style.css + markdown.js + splitdiff.js (as block-scoped classic scripts) + its own split-view script and the JSON blob; 30 MB cap. DAG leaf (markdown, syntax, textdiff, web/static); `domain.ExportOverviewHTML` fills it. |
| `mddiff`     | Pure rendered comparison of two versions of a markdown, HTML or diagram (`.mmd`, `.puml`) file: `KindOf(path)` (the ONE rule for which files get the rendered view) + `Parse(kind, text)` (the seam both frontends read a file through), and for gg web `UnitsOf` (flatten into the leaves a reader sees — paragraph, heading, code line, table row — each with its containers and source lines), `CompareAs` (units paired by text, a restyled pair is a change, word marks per changed stretch as `mark` inline nodes), `Texts`/`Join` (the one rule both frontends rebuild a side's text by). DAG leaf: markdown + htmldoc + textdiff. The TUI compares its own wrapped rows (`tui/md_diff.go`). |
| `htmldoc`    | Pure HTML → `markdown.Doc`: the TEXT a browser would show (headings, paragraphs, lists, quotes, `pre`, tables) with each block's source lines (`Block.RowLines` for `pre` lines and table rows); head, scripts, styles and hidden elements show nothing, nothing is run or fetched. Tokenizer of `golang.org/x/net/html` only (line-exact); total, bounded, fuzzed. DAG leaf: markdown. Reached through `mddiff.Parse`. |
| `diagram`    | Draws a markdown doc's diagram fences: `Kind(lang)` (the ONE rule: Mermaid, PlantUML), `Draw` / `Lookup` (a process-wide cache of drawings), `Fences`, `Replace` (a drawn fence becomes a code block with `Block.Diagram`), `InstallCommand`. Mermaid as text by a self-limiting child (`gg __mermaid`; `mermaid-ascii`, bounded, fuzzed); PlantUML an external program, run sandboxed only, an old version refused. Leaf: markdown + os/exec; the TUI and web import it directly, `mddiff` takes it through a hook. |
| `markdown`   | Pure parser for the GitHub markdown subset forge text is written in: `Parse` → a bounded JSON block tree (the web's wire shape) with chroma token runs on fenced code, `Summary` (the review-thread summary/rationale split), http(s)-only link destinations. DAG leaf: stdlib + `syntax`. The web paints the tree (`static/markdown.js`) and the TUI lays it out in rows (`tui/md_render.go`); neither parses. |
| `syntax`     | Pure chroma wrapper: `Detect(path)` → lexer, `Lex(lang, src)` → per-source-line token runs (`Tok{Start,End,Class}`, rune offsets, coarse `Class` enum). DAG leaf; `domain.Differ` attaches runs to `Diff.OldTok/NewTok`. |
| `theme`      | Pure colour-role catalogue (`Terminal` zero-value = inherit, `Dark` Campbell, `Light` neutral grey/charcoal) behind `[ui] theme`, plus `Override`/`Overlay`/`Merge`/`RoleDocs` over one `roleFields` table for the config's `[themes.<name>]` per-role overrides; the TUI builds lipgloss styles from it (`styles.go`) and paints the frame (`paint.go`). DAG leaf. |
| `commitgraph`| Pure single-line commit-graph lane engine; no git/TUI/lipgloss imports. |
| `changeset`  | Pure before/after change-set comparison (`Compare`) behind drift detection: a status flip like M→A is a resurrection and alarms (`Added`), a path only in the before set is absorbed upstream and stays quiet (`Removed`). DAG leaf: stdlib only, no git. |
| `branchfilter`| Pure five-slot branch-filter model: `Slot` (TOML shape), `Compile` (RE2 + age parse, inert-with-reason), `Apply` (hide / show-only + exempt rows) — the ONE matcher the TUI and web share. DAG leaf. |
| `cache`      | Generic injected in-memory LRU cache factory (entry-count + byte budget); first consumer is the commit-diff cache. |
| `fsprobe`    | Pure per-OS probe classifying paths on slow "foreign" filesystem mounts (9p/WSL drvfs, cifs/smb, nfs, fuse; UNC on Windows) behind the repo-switcher slow-fs warning; fail-open, callers probe off-thread. DAG leaf. |
| `clipboard`  | System-clipboard writer: native OS command first (WSL-interop-gated `clip.exe`, Wayland-socket-resolved `wl-copy`, …), OSC 52 fallback; `Probe()` backs the clipboard notices. |
| `shelf`      | Non-git per-file/per-commit content store (blobs + TOML index under XDG state); shelved commits keep a tar + best-effort format-patch snapshot; shelved file SETS (several marked working files) keep a tar only. Owned by `domain`; frontends never import it. |
| `bookmark`   | Persistent registry of richly-addressed file/commit references (records only, no blobs). Owned by `domain`. |
| `notes`      | Machine-local review-note store split in PARTS (`commits.toml`, `previews.toml`, `shelf.toml`, `worktrees/<key>.toml`; `PartOf` routes, a reply follows its root): `Load(part)`/`LoadAll`, per-part O_EXCL lock + cap + quarantine, lossless `ConvertLegacy` of the old `notes.toml`; `format = 3` in each file (meta/display/added on notes; older files convert on read, a newer one is read-only); records only. Owned by `domain`; frontends never import it. |
| `notebatch`  | Pure parser for the two agent JSON note-batch shapes (hunk agent-context v1, comment apply) and the review document, each carrying `meta` + `display`; shared by CLI, MCP and the review importer. DAG leaf (+ `notemeta`). |
| `notemeta`   | Pure note meta: free key/values + the author's display declaration (places badge/frame/count/line, fixed colours, safe glyphs, styles; semantics `level`/`audience` that consumers read instead of key names), `ParseDisplay`, `Effective` (inheritance), `Resolve` → what to show, `Count`; meta never triggers anything. Stdlib-only DAG leaf. |
| `savedcompare`| Machine-local registry of saved comparisons: an entry is a PAIR of `gg://` links or a SET (one link — a saved merge preview). Records only, TOML + the shared file lock under XDG state; absorbed the former `preview` store, converting it losslessly on first run. Owned by `domain`; frontends never import it. |
| `profile`    | Named git-identity presets, global + per-repo scoped. Owned by `domain`. |
| `promptstate`| Machine-local UX memory: suppressed prompts, dismissed notices, approved external-tool command hashes (`CommandHash` shared by TUI and web), the active branch-filter slot per repo per list. |
| `prefix`     | Templated branch-name prefix registry, global + per-repo scoped. Owned by `domain`. |
| `texttmpl`   | Writable two-scope registry of text templates (titled multi-line texts with the prefix token grammar; records only, TOML under XDG state). Owned by `domain`; frontends never import it. |
| `shellinit`  | `gg shell-init [bash|zsh|fish]` wrappers (cd-on-switch via `--cwd-file`). |
| `observ`     | Observability: span ring buffer + sink (operation log), redaction, panic dump, session failure ring + `errors.log`; `WeeklyLog` (weekly rollover, 4 archived weeks, cross-process safe) behind both state-dir logs. |
| `clock`      | One freezable "now" for STORED and DRAWN times (ages, dates, creation stamps); timing code keeps `time.Now`. Frozen by the e2e harness. Stdlib-only DAG leaf. |
| `buildinfo`  | Version/commit via `-ldflags`, falling back to `runtime/debug.ReadBuildInfo`. |
| `app`        | Wires layers into runnable surfaces (`inspect`, panic `DumpRepo`). |
| `e2e` (top-level) | Declarative e2e harness: `scenarios/*.toml` → real repo → in-process CLI runs → semantic state assertions; `[tui]` steps drive `tui.Headless` and compare golden screens (`-update`). |

Entry point: `cmd/gg/main.go` — routes `shell-init`/`inspect`/CLI subcommands, else launches the TUI.

## Conventions

- **A git verb is one invocation.** Build argv with `gitcmd`, run via `r.Runner.Run`/`.Stream`. Don't shell out directly.
- **Operations never block on a human.** They `emit` events and `decide` via the `Decider`; the channel send selects on `ctx.Done`.
- **Frontends run operations via `domain.Execute`**, never by assembling
  `OpDeps` directly. Ops needing less than exclusive access declare
  `LockMode()`; escalation happens only at boundaries with no partial state.
  Frontend reads likewise go through domain queries, not direct `internal/git`
  verb calls.
- **Decisions are option-lists only** (no free text mid-flight). Frontends map
  them: TUI modal, CLI policy/stdin, MCP `MapDecider`, web parking modal.
  Include an explicit `abort` option when cancel must be expressible (the TUI
  maps esc to it). In a destructive decision the first option is the safer
  one — the default cursor is never destructive.
- **Every terminal handover rides `handover()`** (`internal/tui/autowrap.go`), never a raw `tea.ExecProcess`: the TUI runs with terminal autowrap off and the child needs it on (an AST-free grep test enforces this).
- **TUI `Model` is a value receiver** with pointer fields (`modal`, `popup`) for state that must persist across the value copy.
- **A window opened from a popup returns to that popup when closed.** The
  popup is hidden while the window is open, never destroyed. Layer-stack
  windows get this from `pushLayer`/`popLayer`; a popup handing off to the
  files view (not a layer) goes through `handOffToFilesView`, which parks the
  stack for the view's esc/`l` to restore. `clearLayers` is only for a popup
  handing off to an *operation* (details: `docs/CLAUDE-details.md`).
- **`internal/tui` and `internal/cli` never import `internal/git`** — they reach git through `internal/domain` (guarded by `internal/archtest`; `mcp` and `web` are domain-only too). `cmd/gg` and `internal/app` are the composition root and may construct concrete git types.
- **Every user-visible TUI string is translated**: route it through `i18n.T`
  with a literal key present in all four bundles — AST-gate tests
  (`i18n_scan_test.go`, `options_vocab_test.go`, `menu_labels_test.go`,
  `engine_prose_test.go`) fail otherwise. Engine/CLI prose stays English.
- **Every new key is advertised in BOTH the `?` help (`help.go`) and the footer** (`footer.go` registries or the view's own hint).
- **Paths that don't fit are cut in the middle** with `elidePath`/`elideFilePath` (file name kept), never end-cut. New TUI glyphs must be East-Asian-width neutral (`runewidth.IsAmbiguousWidth`).
- **A new CLI command needs both a `Run` switch case and a `commands` map entry** in `internal/cli/cli.go` (else the binary launches the TUI while in-process e2e still passes); flags go before positionals.
- **A new config field needs a `settingDocs` entry** (`internal/config/template.go`); a new section joins its order list. The bool overlay is OR-only, so a default-on behaviour needs an inverted `disable_*` key.
- **gg web binds a random port**, so `localStorage` is empty every run: persist preferences via `/api/uistate`. There is no global `.hidden` CSS rule — every hideable element needs its own `#id.hidden`.
- **Dependencies must be permissive** (MIT/BSD/Apache; no copyleft incl. LGPL); run `./build.sh notices` after `go.mod` changes.
- **Tests use a real `git`** in a `t.TempDir()` (see `newRepo`/`newTestRepo` helpers) or the `FakeRunner` for argv assertions. Follow TDD. New tests call `t.Parallel()` unless they touch process-global state (Setenv/Chdir, i18n language, lipgloss colour profile, package-var stubs); every `TestMain` that can reach config/state pins `XDG_CONFIG_HOME`/`XDG_STATE_HOME`.
- **`main` is the trunk** (not `master`, which is stale). Branch features off `main`; the human merges them.

## Build / test

```bash
go build ./cmd/gg            # or ./build.sh [linux|windows|all]
./build.sh install           # into GOBIN, version-stamped (safe while a gg mcp server runs)
./test.sh                    # staged: vet+gofmt → unit tests → e2e last
./test.sh race               # the same with -race — run before merging; green ONLY when the log says "all green"
./test.sh unit | e2e         # one stage only (test.cmd mirrors on Windows)
```

To read the TUI headlessly (no terminal/VM), `./tui-capture.sh "<keyscript>"`
drives the real `gg` under a tmux PTY and writes a plain-text snapshot per
screen (see the `driving-tui-headless` skill). `gg --record <file>` dumps a
live session's keystrokes in the same keyscript format for replay.

## Development workflow

Features follow: **brainstorm → spec → plan → execution by THIS session (never
subagents) → human merges** (superpowers skills). Specs live in `docs/superpowers/specs/`, plans in
`docs/superpowers/plans/`, one feature branch off `main` per feature, with a
final review before merge.

**Project skills** (in `.claude/skills/`): `adding-features` (engine→TUI→CLI
wiring checklist), `adding-tui-windows`, `writing-e2e-scenarios`,
`adding-external-tools`, `defining-agentic-tasks`, `adding-translations`,
`adding-config-entries`, `adding-notifications`,
`adding-related-option-prompts`, `updating-git-config-options`,
`debugging-clipboard-copy`, `handling-git-locks`, `driving-tui-headless`,
`using-gg`. Use the matching skill whenever adding a feature, TUI surface,
e2e scenario, external tool, config entry, notification, or agentic task —
or when triaging a copy/paste or git-lock failure.

**After each completed stage/feature, update the project docs:**
`CHANGELOG.md` (always), `README.md` (if user-facing surface changed), and —
when the CLI surface changed — `internal/agentskill/using-gg.md` (bump
`agentskill.Version`, then `gg init --update`). Update THIS file only when
the architecture, package responsibilities, or conventions changed — and keep
map rows to one line: per-feature detail, decision ids, and gotchas go to
`docs/CLAUDE-details.md` (or CHANGELOG/memory), never into this file.

## Status

See `CHANGELOG.md` for what's shipped. All four frontends are live: TUI, CLI,
MCP (read surface + gated mutations), and the web probe (`gg web`, grown
through several waves). MCP exposes gg's non-git value (UI state,
bookmarks, shelves, compare, links), not the normal git operations. The
hunk-parity roadmap (review notes, the agent lane, live steering via `gg
session`, syntax highlighting, in-view search) is shipped except phase 5
(viewer extras).

<!-- rtk-instructions v2 -->
# RTK (Rust Token Killer) - Token-Optimized Commands

## Golden Rule

**Always prefix commands with `rtk`**. If RTK has a dedicated filter, it uses it. If not, it passes through unchanged. This means RTK is always safe to use.

**Important**: Even in command chains with `&&`, use `rtk`:
```bash
# ❌ Wrong
git add . && git commit -m "msg" && git push

# ✅ Correct
rtk git add . && rtk git commit -m "msg" && rtk git push
```

## RTK Commands by Workflow

### Build & Compile (80-90% savings)
```bash
rtk cargo build         # Cargo build output
rtk cargo check         # Cargo check output
rtk cargo clippy        # Clippy warnings grouped by file (80%)
rtk tsc                 # TypeScript errors grouped by file/code (83%)
rtk lint                # ESLint/Biome violations grouped (84%)
rtk prettier --check    # Files needing format only (70%)
rtk next build          # Next.js build with route metrics (87%)
```

### Test (60-99% savings)
```bash
rtk cargo test          # Cargo test failures only (90%)
rtk go test             # Go test failures only (90%)
rtk jest                # Jest failures only (99.5%)
rtk vitest              # Vitest failures only (99.5%)
rtk playwright test     # Playwright failures only (94%)
rtk pytest              # Python test failures only (90%)
rtk rake test           # Ruby test failures only (90%)
rtk rspec               # RSpec test failures only (60%)
rtk test <cmd>          # Generic test wrapper - failures only
```

### Git (59-80% savings)
```bash
rtk git status          # Compact status
rtk git log             # Compact log (works with all git flags)
rtk git diff            # Compact diff (80%)
rtk git show            # Compact show (80%)
rtk git add             # Ultra-compact confirmations (59%)
rtk git commit          # Ultra-compact confirmations (59%)
rtk git push            # Ultra-compact confirmations
rtk git pull            # Ultra-compact confirmations
rtk git branch          # Compact branch list
rtk git fetch           # Compact fetch
rtk git stash           # Compact stash
rtk git worktree        # Compact worktree
```

Note: Git passthrough works for ALL subcommands, even those not explicitly listed.

### GitHub (26-87% savings)
```bash
rtk gh pr view <num>    # Compact PR view (87%)
rtk gh pr checks        # Compact PR checks (79%)
rtk gh run list         # Compact workflow runs (82%)
rtk gh issue list       # Compact issue list (80%)
rtk gh api              # Compact API responses (26%)
```

### JavaScript/TypeScript Tooling (70-90% savings)
```bash
rtk pnpm list           # Compact dependency tree (70%)
rtk pnpm outdated       # Compact outdated packages (80%)
rtk pnpm install        # Compact install output (90%)
rtk npm run <script>    # Compact npm script output
rtk npx <cmd>           # Compact npx command output
rtk prisma              # Prisma without ASCII art (88%)
rtk uv run <cmd>        # Compact uv project command output
```

### Files & Search (60-75% savings)
```bash
rtk ls <path>           # Tree format, compact (65%)
rtk read <file>         # Code reading with filtering (60%)
rtk grep <pattern>      # Search grouped by file (75%). Format flags (-c, -l, -L, -o, -Z) run raw.
rtk find <pattern>      # Find grouped by directory (70%)
```

### Analysis & Debug (70-90% savings)
```bash
rtk err <cmd>           # Filter errors only from any command
rtk log <file>          # Deduplicated logs with counts
rtk json <file>         # JSON structure without values
rtk deps                # Dependency overview
rtk env                 # Environment variables compact
rtk summary <cmd>       # Smart summary of command output
rtk diff                # Ultra-compact diffs
```

### Infrastructure (85% savings)
```bash
rtk docker ps           # Compact container list
rtk docker images       # Compact image list
rtk docker logs <c>     # Deduplicated logs
rtk kubectl get         # Compact resource list
rtk kubectl logs        # Deduplicated pod logs
```

### Network (65-70% savings)
```bash
rtk curl <url>          # Compact HTTP responses (70%)
rtk wget <url>          # Compact download output (65%)
```

### Meta Commands
```bash
rtk gain                # View token savings statistics
rtk gain --history      # View command history with savings
rtk discover            # Analyze Claude Code sessions for missed RTK usage
rtk proxy <cmd>         # Run command without filtering (for debugging)
rtk init                # Add RTK instructions to CLAUDE.md
rtk init --global       # Add RTK to ~/.claude/CLAUDE.md
```

## Token Savings Overview

| Category | Commands | Typical Savings |
|----------|----------|-----------------|
| Tests | vitest, playwright, cargo test | 90-99% |
| Build | next, tsc, lint, prettier | 70-87% |
| Git | status, log, diff, add, commit | 59-80% |
| GitHub | gh pr, gh run, gh issue | 26-87% |
| Package Managers | pnpm, npm, npx | 70-90% |
| Files | ls, read, grep, find | 60-75% |
| Infrastructure | docker, kubectl | 85% |
| Network | curl, wget | 65-70% |

Overall average: **60-90% token reduction** on common development operations.
<!-- /rtk-instructions -->