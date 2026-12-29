# Repository Relink Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.
>
> **This repo's rule (CLAUDE.md):** no implementer subagents. The session that wrote this plan executes it, in order. One read-only review subagent at the end.

**Goal:** A renamed or moved repository can be found again from its "(missing)" row or a `!` warning, and everything gg saved under the old path moves to the new one.

**Architecture:** A leaf package `repoid` keeps an ID file in each repository's common git dir and a machine-local map from ID to path. `domain` finds candidates by that ID and runs the relink; each store package gets one `Adopt` function that merges another directory of its own format into itself, rewriting paths. The TUI and gg web only start it, show the question and the result, and then move their live state.

**Tech Stack:** Go 1.26, Bubble Tea, go-toml/v2, `internal/filelock`, vanilla JS for gg web.

**Spec:** `docs/superpowers/specs/2026-12-29-repo-relink-design.md`

## Global Constraints

- ID file: `<common git dir>/gg/repo-id`. Registry: `repo-ids.toml` beside `repos.toml`, `format = 1`.
- Nothing is searched, moved or changed until the user asks; only writing the ID file is automatic. Failing to write it is silent.
- Search: the folders directly beside the old path plus the repositories gg knows. No git process. At most 2000 folders. `esc` cancels.
- Old data is removed only after its new copy is written; a store removes only its own files, and a directory only when empty.
- Same record in both places: the new path's wins. Records keep their IDs.
- The ID registry is updated last.
- State files: write by temp file + `filelock.Rename`, read by `filelock.ReadFile` (archtest guard).
- TUI text through `i18n.T` with keys in all four bundles; domain errors are typed so each frontend words them.
- New tests call `t.Parallel()` unless they touch process-global state. `./test.sh race` must say "all green" before merge.

## Review Focus

1. **Relinking twice, or after a crash between stores** → the second run finishes the rest and duplicates nothing. (Task 4, `TestRelinkResumesAfterFailure`.)
2. **A sibling whose path only starts with the old name** (`/a/app` moved, `/a/app-docs` exists) → its data and worktrees are untouched. (Task 1, `TestMovePathIsSegmentWise`.)
3. **The renamed repository was the one on screen, with an agent running in it** → the view goes to the new path and the agent stays alive in its row. (Task 7, `TestRelinkLiveRepoKeepsSession`.)
4. **Case-only rename on Windows or macOS** (`App` → `app`) → the old path still resolves, so the repository is not missing and nothing is offered. (Task 2, `TestCaseOnlyRenameIsSamePath`.)
5. **The user opens a plain copy (`cp -r`) while the original still exists** → no warning; the copy gets its own ID and none of the original's data. (Task 2, `TestCopyGetsNewID`.)

## File structure

| Path | Responsibility |
|------|----------------|
| `internal/repoid/{repoid,registry,move}.go` | ID file, ID → path registry, `Move` path rewriting. Leaf: stdlib + go-toml + filelock + model |
| `internal/<store>/adopt.go` | `Adopt` for bookmark, shelf, notes, savedcompare, linkhist, searchhist, prefix, profile, texttmpl; `MoveRepo` for promptstate, agenthist, taskhist, agentinit, repos, workspace |
| `internal/domain/repoident.go` | `EnsureRepoID`, `AcceptRepoPath`: the table in the spec |
| `internal/domain/relink_find.go` | `FindMovedRepo`, `CheckRelinkTarget` |
| `internal/domain/relink.go` | the store table, `RelinkRepository`, report |
| `internal/tui/relink_popup.go` | search → pick → question → result window |
| `internal/tui/relink_notice.go` | the two warnings, the check for the repository on screen |
| `internal/tui/relink_apply.go` | moving the live Model to the new path |
| `internal/web/relink.go`, `static/relink.js` | the same for gg web |

---

### Task 1: `internal/repoid`

**Files:** create the three files above with tests; modify `internal/archtest/import_guard_test.go` (leaf rule; `tui`/`cli`/`web`/`mcp` may not import it except `Move` through domain's alias).

**Interfaces — produces:**

```go
func Read(commonDir string) (id string, err error)            // "" when there is none
func Ensure(commonDir string) (id string, err error)          // O_EXCL create; 16 random bytes, hex
func Renew(commonDir string) (id string, err error)           // a copy's new ID
func CommonDirOf(checkout string) (dir string, linked bool)   // no git: .git dir, .git file, or a bare dir

type Record struct{ ID, Path, Common string }
func Load(path string) ([]Record, error)
func Put(path string, r Record) error                         // by ID, under the lock
func ByPath(rs []Record, main string) (Record, bool)          // model.KeyOf
func ByID(rs []Record, id string) (Record, bool)

type Move struct{ OldMain, NewMain, OldCommon, NewCommon string }
func (m Move) Path(p string) (string, bool)                   // whole path segments; keeps p's slash style
```

- [ ] **Step 1: Tests.** `TestEnsureIsStable` (two calls, same ID), `TestEnsureConcurrent` (8 goroutines, one ID), `TestReadBadFile` (junk content reads as ""), `TestRegistryNewerFormatRefused`, `TestCommonDirOf` (normal, linked worktree → `linked`, bare), and:

```go
func TestMovePathIsSegmentWise(t *testing.T) {
	m := Move{OldMain: "/a/app", NewMain: "/a/new", OldCommon: "/a/app/.git", NewCommon: "/a/new/.git"}
	for in, want := range map[string]string{
		"/a/app": "/a/new", "/a/app/.claude/worktrees/x": "/a/new/.claude/worktrees/x",
		"/a/app/.git": "/a/new/.git", "/a/app-docs": "", "/a": "",
	} {
		got, ok := m.Path(in)
		if ok != (want != "") || (ok && got != want) {
			t.Errorf("%s = %q %v, want %q", in, got, ok, want)
		}
	}
}
```

- [ ] **Step 2:** `go test ./internal/repoid` fails to build. **Step 3:** implement. **Step 4:** it passes, and so does `go test ./internal/archtest`.
- [ ] **Step 5:** commit `feat: repoid, a repository's own ID and where gg last saw it`.

### Task 2: Recording the ID when a repository opens

**Files:** create `internal/domain/repoident.go` + test; modify `internal/domain/repohealth.go`, `internal/model` (`RepoHealth.MovedFrom string`, `RepoHealth.OldPathTaken bool`), `internal/tui/workspace_open.go` (`memberLoadCmd`), `internal/web/workspace_owner.go` (member open).

**Interfaces — produces:**

```go
type RepoIdent struct {
	ID        string
	MovedFrom string // the recorded path, gone now; "" = nothing to say
	Taken     bool   // the recorded path now holds a different repository
}
func (s *Service) EnsureRepoID(ctx context.Context) RepoIdent // never an error: silent by spec
func (s *Service) AcceptRepoPath(ctx context.Context) error   // "Never for this repo"
func RepoIDsPath(reposStatePath string) string                // like WorkspacesPath
```

`RepoHealth` calls `EnsureRepoID`, which covers both frontends; the member loads call it directly.

- [ ] **Step 1: Tests on real repositories**, one per row of the spec's table: `TestFirstOpenRecords`, `TestSamePathIsQuiet`, `TestCopyGetsNewID` (`cp` the folder: IDs differ, `MovedFrom == ""`, the original's record is unchanged), `TestRenamedReportsOldPath` (and the record still names the old path after a second open), `TestOldPathTakenByAnother`, `TestAcceptRepoPath`; plus `TestReadOnlyGitDirIsSilent` (skipped on Windows and as root), `TestCaseOnlyRenameIsSamePath` (runs where `model.KeyOf` folds case), `TestLinkedWorktreeRecordsMain`.
- [ ] **Step 2:** fail. **Step 3:** implement. **Step 4:** `go test ./internal/domain -run 'ID|Renamed|Path|Copy'` passes.
- [ ] **Step 5:** commit `feat: gg records a repository's ID when it opens one`.

### Task 3: `Adopt` in every store

**Files:** create `adopt.go` + `adopt_test.go` in `bookmark`, `shelf`, `notes`, `savedcompare`, `linkhist`, `searchhist`, `prefix`, `profile`, `texttmpl`; add `MoveRepo` to `promptstate`, `agenthist`, `taskhist`, `agentinit` (custom targets), `repos`, `workspace`.

**Interfaces — produces** (`mv` is `repoid.Move.Path`, passed as a func so the stores stay leaves):

```go
type MovePath = func(string) (string, bool)
func (fs *FileStore) Adopt(from string, mv func(string) (string, bool)) (n int, err error) // the nine stores
func (fs *FileStore) MoveRepo(oldKey, newKey string) error                      // promptstate: common dirs
func (s *FileStore) MoveRepo(mv MovePath, stays func(agent string) bool) (int, error) // agenthist
func (fs *FileStore) MoveRepo(mv MovePath) (int, error)                         // taskhist
func MoveRepo(statePath string, mv MovePath) error                              // repos, workspace, agentinit
```

Decisions:
- `Adopt` reads `from` strictly: corrupt or newer-format → error, nothing written, nothing removed. Then it writes the merged file under the destination's lock, and removes the source files it read. `n` counts records that were not already there.
- Rings (search, links): the new path's entries first, then the old ones, cut to the store's cap. Prefixes, profiles, templates: by ID.
- Shelf: blobs are copied before the index is written. Buckets are united by name.
- Notes: per part; a `wt-` part is re-keyed with `WorktreePart(newPath)` and its notes' `Address.Worktree` rewritten; `Link` fields with a local repository are rewritten; `ThreadResolution`s travel. The write-time cap does not drop notes during `Adopt`.
- `promptstate`: dismissed notices and approved tools are united; the branch-filter slot moves only when the new key has none.
- `agenthist`: `Place` paths and `RepoName` are rewritten. For an agent where `stays` is true, the place is left alone and `NoResume` becomes the new constant `NoResumeMoved = "moved"`.
- `workspace`: the entry is replaced in position; if both paths are members they become one at the old position; `SettingsRepo` follows. `repos`: the new path keeps the later `LastOpened`.

- [ ] **Step 1: Tests per store.** `TestAdoptIntoEmpty`, `TestAdoptMergesNewWins`, `TestAdoptTwiceIsNoop`, `TestAdoptCorruptSourceKept`. Extra: shelf blob readable after; notes on a moved inside-worktree load from the new part with the same ID; a bookmark keeps its ID and gets the new `Worktree`; `TestMoveRepoBothMembers` for workspace.
- [ ] **Step 2:** fail. **Step 3:** implement one package at a time. **Step 4:** the packages pass. **Step 5:** one commit per group: record stores, rings and presets, machine-wide files.

### Task 4: `domain.RelinkRepository`

**Files:** create `internal/domain/relink.go` + test; modify `internal/config/config.go` (`MovePrivateConfig(oldMain, newMain string, shared bool) (left string, err error)`).

**Interfaces — produces:**

```go
type RelinkRequest struct{ OldMain, NewMain string }
type RelinkLeft struct{ What, Path string; Reason RelinkReason } // config-kept, config-shared, unreadable, newer-gg, submodules, worktree-repair
type RelinkReport struct {
	Move   repoid.Move
	Counts map[string]int // store kind → records
	Left   []RelinkLeft
}
var ErrRelinkOpenElsewhere, ErrRelinkOldPathTaken, ErrRelinkBusy, ErrRelinkNotRepo error
func RelinkSummary(ctx context.Context, oldMain string) (map[string]int, error) // what the question lists; read-only
func RelinkRepository(ctx context.Context, req RelinkRequest, progress func(kind string)) (RelinkReport, error)
```

Order: take the lock (`relink.lock` in the state folder, its mtime renewed every 10 s until release) → re-check both paths → refuse if another process has a live TUI or web presence under `sessions/<old common>/steer/*` → the store table → `promptstate`, private config, session documents (`steer/<worktree>/docs`) → `agenthist`, `taskhist`, `agentinit` → `engine.RepairWorktree` through `Execute` for each linked worktree at its moved path → `workspace`, `repos` → the ID record. One store failing is reported in `Left` and the rest continue; then the ID record is **not** updated, so the warning stays and a re-run finishes. With no recorded common dir it is `<OldMain>/.git`.

- [ ] **Step 1: Tests**, all with a private `XDG_STATE_HOME`/`XDG_CONFIG_HOME`:
  - `TestRelinkCarriesEverything`: the spec's fixture (notes on a commit and in both worktrees, bookmark, shelf, saved comparison, private config, one worktree inside and one outside); rename; relink; every item reads back through a fresh `Service` at the new path, and `git status` succeeds in both worktrees.
  - `TestRelinkMergesWithNewData`, `TestRelinkBothPrivateConfigs` (new kept, old in `Left`), `TestRelinkSharedConfigName` (`/a/b-c` and `/a/b/c`), `TestRelinkOldPathTaken`, `TestRelinkOpenElsewhere` (a presence file with another PID), `TestRelinkConcurrent` (one wins, the other gets `ErrRelinkBusy`), `TestRelinkResumesAfterFailure` (one store corrupt, then repaired; second run completes; counts show no duplicates).
  - `TestEveryRepoStoreIsRelinked`: parses `internal/domain` for `stateBaseDir("<kind>")` literals and fails unless each kind is in the store table or in a named list of machine-wide kinds (`tasks`, `task-results`, `session-hooks`, `sessions`, `prcache`).
- [ ] **Step 2:** fail. **Step 3:** implement. **Step 4:** pass, also with `-race`. **Step 5:** commit `feat: RelinkRepository moves what gg saved to a repository's new path`.

`prcache`: moved as a directory when the new path has none, else left to age out.

### Task 5: Finding it

**Files:** create `internal/domain/relink_find.go` + test.

**Interfaces — produces:**

```go
type RelinkCandidate struct {
	Main, Common string
	Certain      bool // its ID is the recorded one
	ParentGone   bool // the old path's parent folder is gone too: maybe an unmounted drive
}
type RelinkSearch struct {
	NoID       bool // the old path was never recorded
	Candidates []RelinkCandidate
	Truncated  bool // over 2000 folders
}
func FindMovedRepo(ctx context.Context, reposStatePath, oldMain string) (RelinkSearch, error)
func CheckRelinkTarget(ctx context.Context, reposStatePath, oldMain, chosen string) (RelinkCandidate, error) // ErrRelinkNotRepo
```

A linked worktree beside the old path is skipped: it carries its main repository's ID.

- [ ] **Step 1: Tests.** `TestFindSibling`, `TestFindInKnownRepos` (moved to another parent, present in `repos.toml`), `TestFindSeveral` (renamed + copied before gg opened either), `TestFindSkipsLinkedWorktree`, `TestFindNone`, `TestFindNoID`, `TestFindCancelled`, `TestCheckTargetOtherID` (`Certain == false`), `TestCheckTargetParentGone`.
- [ ] **Steps 2–5:** fail, implement, pass, commit `feat: find a renamed repository by its ID`.

### Task 6: The TUI window, menu and warnings

**Files:** create `relink_popup.go`, `relink_notice.go` + tests; modify `workspace_rows.go`, `action_menu.go`, `notify.go`, `repo_view.go`, `workspace_open.go`, `help.go`, `footer.go`, `i18n/lang/*.toml`. Follow the `adding-tui-windows`, `adding-notifications` and `adding-translations` skills.

**Interfaces — produces:**

```go
func (m Model) openRelink(oldMain string) (Model, tea.Cmd)       // starts the search
func (m Model) openRelinkChoose(oldMain string) (Model, tea.Cmd) // the folder prompt (repoPathPopup.onResolved, bare: true)
type relinkDoneMsg struct{ report domain.RelinkReport; err error } // handled in Task 7
```

Decisions:
- The cursor may rest on a **missing** member's heading: `skipHeading` and `cursorIntoHeadingGroup` treat only headings of present members as skippable. `.` there lists exactly the three rows in the spec. `enter` keeps today's "(missing)" message, with "press . for options" added.
- Window states: searching (esc cancels) → list (several) / question (one) / "not found" with **Choose its folder...** → running (esc does nothing and the hint says why) → result list, shown only when `Left` is not empty.
- Question order: **Reconnect** first when `Certain && !ParentGone`; otherwise **Cancel** first, with the extra warning line.
- Notice IDs: `repo_missing_<hash of old common dir>` and `repo_moved_from`. A missing member's dismissal key is its old common dir. "Never" on `repo_moved_from` calls `AcceptRepoPath`. The old-path-taken message is a notice with one **OK** action that also calls `AcceptRepoPath`.
- The repository on screen: after a failed read, a background stat of its main path decides; gone → the notice, panels unchanged; back → the notice goes.
- Refused while `m.running`, with the existing "an operation is running" message.

- [ ] **Step 1: Tests.** Cursor stops on a missing heading and still skips the others; the menu's three rows; the notice appears once per missing member, blinks once, goes when the folder returns, and stays dismissed after "Never"; each window state by key presses, asserting the landed state; default action for certain and uncertain candidates; live repository gone → notice, branches still listed.
- [ ] **Steps 2–4:** fail, implement, pass, including the i18n gates. **Step 5:** commit `feat: find a missing repository from its row or the ! warning`.

### Task 7: Moving the live TUI to the new path

**Files:** create `relink_apply.go` + test; modify `internal/agentsession/manager.go`.

**Interfaces — produces:**

```go
func (m Model) applyRelinked(r domain.RelinkReport) (Model, tea.Cmd)
func (mgr *Manager) MoveDirs(mv func(string) (string, bool)) // Info.Dir and Repo of every session; signals subscribers
```

Order: `MoveDirs` first, so dropping the old member finds no sessions to ask about → in a workspace, `reopenWorkspace` with the updated entry, then `switchRepo` to the new member if the old one was on screen → without one, `guardedReRoot` to the moved viewed worktree → notices rebuilt → status "%s is now %s" → the hosted page is told through the existing workspace publish.

- [ ] **Step 1: Tests.** `TestRelinkSleepingMember` (rows return under the new heading, position kept), `TestRelinkLiveRepoKeepsSession` (serial: a real session keeps its PID, and its row is under the new worktree), `TestRelinkOutsideWorkspace`, `TestRelinkMergedMembers`, `TestRelinkMovedFromReadd` (notes appear without a restart: cached stores of the new path's services are dropped).
- [ ] **Steps 2–4:** fail, implement, pass.
- [ ] **Step 5:** build `bin/gg` and run the real flow with `./tui-capture.sh` in a two-repository workspace on a copied state folder: rename while open, `.` → Reconnect, notes still there. Repeat with a repository under `/mnt/t`. Commit `feat: a reconnected repository takes over its view, windows and agents`.

### Task 8: gg web

**Files:** create `internal/web/relink.go`, `static/relink.js` + tests; modify `notice_builders.go`, `notifications.js`, `sidebar.js` (menu on a missing heading), `workspace.go`, `workspace_owner.go`, `internal/tui/webhost_workspace.go`, `internal/domain` (`WorkspaceRequest` verb `relink`).

**Interfaces — produces:** `POST /api/relink/find {old}`, `POST /api/relink/check {old, path}`, `POST /api/relink/run {old, new}`, all behind `writeGuard`. `old` must be a missing member, the served repository's own path, or its `MovedFrom`; `new` must be a candidate returned for that `old`. Anything else is 400.

Hosted: `run` goes to the terminal as the `relink` request, which runs Task 7's path. Standalone: the server calls `RelinkRepository`, then the workspace owner swaps the member, or the server re-roots.

- [ ] **Step 1: Go tests.** Allowlist refusals, find → run in a standalone workspace, a hosted run reaching the actor, the notice's appearance and its going.
- [ ] **Step 2–4:** fail, implement, pass.
- [ ] **Step 5:** browser run with real clicks, standalone and hosted, two repositories: heading menu, the `!` entry, choose a folder, result; compare the wording with the TUI. Commit `feat: gg web reconnects a renamed repository`.

### Task 9: Docs, review, gate

- [ ] `CHANGELOG.md`, `README.md`, `docs/CLAUDE-details.md`, the `repoid` row in `CLAUDE.md`'s package map.
- [ ] One read-only review subagent over the whole branch; fix what it finds.
- [ ] Merge `main` in if it moved; `gofmt -l internal cmd e2e` prints nothing; `./test.sh race > <log>` and the log says "all green".
- [ ] Commit, give the path of `bin/gg`, and ask before merging.
