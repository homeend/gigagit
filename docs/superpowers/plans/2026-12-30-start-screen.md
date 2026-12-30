# Start Screen Implementation Plan

> **For agentic workers:** execute in THIS session with superpowers:executing-plans (project rule: no implementer subagents). Steps use checkbox (`- [ ]`) syntax.

**Goal:** `gg` outside a repository opens a menu (recent, path, explore, quit) instead of exiting with an error.

**Architecture:** A self-contained Bubble Tea model `startScreen` in `internal/tui`, run by `tui.RunStart` before the main program. `cmd/gg` decides whether it applies, then runs the unchanged `launchTUI` on the chosen folder. Filesystem and git reads run in commands, off the UI thread, and a result from an abandoned request is dropped.

**Tech Stack:** Go 1.26, Bubble Tea v1, lipgloss, go-isatty (already a dependency).

**Spec:** docs/superpowers/specs/2026-12-30-start-screen-design.md

## Global Constraints

- `internal/tui` never imports `internal/git`; repository checks go through `domain.OpenTUI(path).TopLevel`.
- Every visible string is `i18n.T("literal")`, present in ja, ko, zh and ru.
- Paths are cut with `elidePath`; nothing drawn is wider than the terminal.
- The first menu never says the folder is not a repository, and never lists repositories.
- New tests call `t.Parallel()` unless they touch process-global state.

## Review Focus

1. A name with a tab, newline or escape byte: drawn safely (`sanitizeForDisplay`), but opened by its real name. Task 2.
2. Hundreds of folders, or a short terminal: the cursor row stays visible and the footer stays on screen. Task 2.
3. esc while a slow folder or repository check is running: the late result changes nothing. Tasks 1 and 2.
4. A broken linked worktree: git's own message, not the menu. Task 3.
5. A remembered folder that is no longer a repository: error on the recent screen, list intact. Task 1.

---

### Task 1: Menu, Open recent, Open a path

**Files:**
- Create: `internal/tui/start_screen.go`, `internal/tui/start_screen_test.go`
- Modify: `internal/i18n/lang/{ja,ko,zh,ru}.toml`

**Interfaces:**
- Produces:
  - `type StartOptions struct { Dir, StatePath string }` (Dir absolute)
  - `func RunStart(opts StartOptions) (dir string, err error)`: `""` = quit
  - `func newStartScreen(opts StartOptions) startScreen`: a value-receiver `tea.Model`; fields `page startPage` (`startMenu`, `startRecent`, `startPath`, `startExplore`), `chosen string`, `errText string`, `gen int`
  - `func (s startScreen) resolveCmd(path string) tea.Cmd` → `startResolvedMsg{gen int; path, top string; err error}`
  - `type startList struct { sel int; query string; typing bool }` with `handleKey(msg tea.KeyMsg, n int) (handled bool)`: movement and filter keys, shared by recent and explore

- [ ] **Step 1: Write the failing tests** (`press(t, s, keys...)` feeds keys and runs the returned commands to completion)
  - `TestStartMenuRows`: the view has `Open recent`, `Open a path`, `Explore folders`, `Quit` in that order; it has neither `not a git repository` nor a remembered repository's name.
  - `TestStartMenuQuits`: each of `q`, esc, ctrl+c, and enter on Quit returns `tea.Quit` with `chosen == ""`.
  - `TestStartRecentListsNewestFirst`: two entries through `repos.Touch`, plus one whose folder was removed; two rows, newest first; enter gives `chosen ==` the newest's top level.
  - `TestStartRecentEmpty`: shows `No known repositories yet`; enter does nothing; esc returns to the menu with the cursor on Open recent.
  - `TestStartRecentFilter`: `/`, text, enter leaves `chosen == ""`; a second enter opens the match; after `/` and text, the first esc clears and the second goes back.
  - `TestStartRecentNoLongerRepository`: `.git` removed from an entry; enter shows `not a git repository: <path>`, stays on the page, rows intact.
  - `TestStartPathOpens`: a subfolder of a repository, a relative path from `Dir`, and a path with a space each give the top level. (`~` is `expandHome`'s, already used by the path popup.)
  - `TestStartPathError`: a missing folder shows `no such folder: <path>`, a plain one `not a git repository: <path>`; the field keeps its text; typing clears the error.
  - `TestStartLateResolveIgnored`: enter, esc, then deliver the result: page is the menu, `chosen == ""`.
- [ ] **Step 2: Run** `go test ./internal/tui -run TestStart`. Expected: build failure, `newStartScreen` undefined.
- [ ] **Step 3: Implement.** Rows and names reuse `repos.Load`, `(&repoPopup{entries: …}).name` and `ageString`; lists draw through `renderWindow`; the field is `textfield` + `viewField` + `expandHome`. Every page change and every new request raises `gen`; a message with another `gen` is dropped. Errors other than the two above show git's own message. `RunStart` loads `config.Load(config.DefaultGlobalPath(), "")` (defaults on error), applies its theme as `prepareModelWith` does and its language as `applyConfig` does, then runs with `tea.WithAltScreen()` inside `autowrapOff`. `View` paints through `paintFrame` like the main screen.
- [ ] **Step 4: Add the new keys to the four bundles** (skill `adding-translations`). Until Task 2, Explore folders shows its empty page.
- [ ] **Step 5: Run** `go test ./internal/tui ./internal/i18n`. Expected: ok.
- [ ] **Step 6: Commit** `feat: start screen with recent repositories and a path`

### Task 2: Explore folders

**Files:**
- Create: `internal/tui/start_explore.go`, `internal/tui/start_explore_test.go`
- Modify: `internal/tui/start_screen.go`, the four bundles

**Interfaces:**
- Consumes: `startScreen`, `startList`, `resolveCmd`, `gen`.
- Produces:
  - `type startDir struct { name, path string; repo bool }`
  - `func readStartDirs(dir string) ([]startDir, error)`: folders and links to folders, sorted by name ignoring case; `repo` = `<path>/.git` exists (file or folder); hidden ones included, the view filters them
  - `func startParent(goos, dir string) (parent string, ok bool)`: `ok` false at the root; on `windows` a drive root gives `("", true)`, and `""` is the drives list
  - `func startDrives() []startDir`

- [ ] **Step 1: Write the failing tests**
  - `TestReadStartDirs`: files left out; a link to a folder in, a broken link out; `.git` as a folder and as a file both mark `repo`.
  - `TestStartParent`: `/a/b`→`/a`; `/`→not ok; windows `C:\`→`("", true)`; windows `""`→not ok. Windows cases use string handling, not `filepath`, so they run on Linux.
  - `TestStartExploreWalk`: enter on `sub/` lists it and the title has its path; `←`, backspace, and enter on `..` each go up with the cursor on `sub/`.
  - `TestStartExploreOpensRepository`: enter on a marked row gives `chosen`.
  - `TestStartExploreHidden`: `.cfg` absent, present after `.`, absent after another; with the filter open, `.` is text.
  - `TestStartExploreFilterClearsOnEnter`: filter, lock, enter the folder: `query == ""`.
  - `TestStartExploreUnreadable`: folder removed after listing; enter shows `cannot open folder: …`, and path and rows are unchanged.
  - `TestStartExploreLateListingIgnored`: a listing delivered after esc changes nothing.
  - `TestStartExploreOddNames`: a folder named `a\tb\x1b[31m` draws with no tab or raw escape from the name, and enter opens it (skipped on Windows).
  - `TestStartExploreFitsTerminal`: 300 folders at 60×12, `sel` on the last: 12 lines at most, each ≤ 60 cells, the last folder and `[esc] back` visible; the same at 30×8.
- [ ] **Step 2: Run** `go test ./internal/tui -run 'Start'`. Expected: build failure, `readStartDirs` undefined.
- [ ] **Step 3: Implement**, reading folders in a command tagged with `gen`; the page changes only when a listing succeeds. Add the bundle keys.
- [ ] **Step 4: Run** `go test ./internal/tui ./internal/i18n`. Expected: ok.
- [ ] **Step 5: Commit** `feat: explore folders from the start screen`

### Task 3: Launch wiring and documentation

**Files:**
- Create: `cmd/gg/start.go`, `cmd/gg/start_test.go`
- Modify: `cmd/gg/main.go`, `README.md`, `CHANGELOG.md`, `docs/CLAUDE-details.md`

**Interfaces:**
- Consumes: `tui.RunStart`, `tui.StartOptions`.
- Produces:
  - `func outsideRepository(err error) bool`: true only for git's "not a git repository (or any …" forms
  - `func pickStart(wsName string, tty bool, top func() error, run func() (string, error)) (dir string, quit bool, err error)`: `("", false, nil)` = start as before
  - `launchTUI` gains a last parameter `shellDir string`: written to the cwd file when the session itself switched nowhere; `gg open` passes `""`

- [ ] **Step 1: Write the failing tests**
  - `TestOutsideRepository`: true for `(or any of the parent directories): .git` and `(or any parent up to mount point /)`; false for `not a git repository: /x/.git/worktrees/y`, dubious ownership, git missing, nil.
  - `TestPickStart`: `run` is called only with a terminal, no workspace name and an outside error; a returned folder passes through; `""` gives `quit`; an error from `run` is returned.
- [ ] **Step 2: Run** `go test ./cmd/gg`. Expected: build failure.
- [ ] **Step 3: Implement** and call `pickStart` in `main` before the final `launchTUI`; quit exits 0. `tty` = stdin and stdout are both terminals (`isatty.IsTerminal` or `IsCygwinTerminal`).
- [ ] **Step 4: Run** `go test ./cmd/gg`. Expected: ok.
- [ ] **Step 5: Watch it for real:** build `bin/gg`; in my own tmux session (`claude-start-screen`), with a wrapper exporting fresh `XDG_STATE_HOME` and `XDG_CONFIG_HOME`, start it in an empty folder. Capture the menu and each page at 120×40 and 60×15; open a repository from each page; check the cwd file holds it after quitting. Then check that `gg` in a repository shows no menu, and `gg </dev/null` in the empty folder prints today's message and exits 1.
- [ ] **Step 6: Document:** a README paragraph, a CHANGELOG entry, a CLAUDE-details section.
- [ ] **Step 7: Commit** `feat: gg outside a repository opens the start screen`

### Task 4: Merge-ready

- [ ] Merge `main` into the branch if it moved.
- [ ] `./test.sh race > <log> 2>&1`; the log must say "all green".
- [ ] One read-only review subagent over `main...HEAD`; fix what it finds and run the gate again.
- [ ] Rebuild `bin/gg`, give its absolute path, ask before merging.
