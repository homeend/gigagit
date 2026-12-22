# Repository tag on workspace confirmations — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. (This repo: executed by the main session only — no implementer subagents.)

**Goal:** While a workspace is open, every confirmation/decision popup about a repository's git state starts with `[<member label>] `, in the TUI and in gg web.

**Architecture:** The tag is a frontend-only decoration added where the modal is drawn. TUI: `decisionState` gains a `repo` field, drawn before the first prompt line; op decisions take the tag recorded at `startOp`. Web: a pure `repoTagFor` helper; `startOp` records the tag on `state.op`, decision events and repository confirms prepend it.

**Tech Stack:** Go (Bubble Tea TUI), vanilla JS (gg web), e2e TOML scenarios.

**Spec:** `docs/superpowers/specs/2026-12-22-workspace-repo-tag-design.md`

## Global Constraints

- Tag text: `"[" + label + "] "`, label = the member's workspace heading label (TUI `headingLabel(m.ws.members, m.ws.live)`; web member `.label`). Outside a workspace: no tag, prompts byte-identical to today.
- Prompt texts, i18n bundles, engine prose, `DecisionRequest.Prompt`/`PromptMsg`, and option values do not change. CLI/MCP output unchanged.
- Status-line messages, notifications and `.`-menu row labels are not tagged.
- An op's engine decisions carry the tag of the member the op STARTED in.
- Work in `/work/gigagit/.claude/worktrees/ws-repo-tag` (branch `feat/ws-repo-tag`); `./test.sh race` green before asking to merge.

## Review Focus

- Engine decision arriving after the user switched member → still the starting member's tag (Task 1 test `TestOpDecisionKeepsStartingTag`).
- A long tag + long prompt in a narrow terminal → the tag wraps with the first line, never overflows the box (Task 1 test `TestModalRepoTagWrapsNarrow`).
- recycle.dirty / pull.dirty file rows keep their elided-row layout with a tag (Task 1 test `TestPullDirtyRowsUnchangedWithTag`).
- gg web: a decision built from `ev.html` (GitHub send) is not given a text tag (Task 2: `handleOpEvent` leaves `ev.html` untouched; probe step checks a plain decision only).
- A new TUI modal added later silently untagged → the AST guard `TestEveryModalDecidesRepoTag` forces an explicit `repo:` choice (Task 1).

---

### Task 1: TUI — tag on the decision modal

**Files:**
- Create: `internal/tui/repo_tag.go`, `internal/tui/repo_tag_test.go`
- Modify: `internal/tui/op.go` (`decisionState`, `startOp`), `internal/tui/model.go` (`mustConfirmOp` ~5665, `opDecisionMsg` case ~3763, ad-hoc modals listed below), `internal/tui/view.go` (`modalLines` ~1933), the ad-hoc modal files listed below.

**Interfaces:**
- Produces: `func (m Model) repoTag() string` — the live member's heading label, `""` outside a workspace (no brackets). `decisionState.repo string` — the label to draw, `""` = none. `Model.opRepoTag string` — `repoTag()` recorded by `startOp`.

- [ ] **Step 1: Write the failing tests** in `repo_tag_test.go` (`t.Parallel()`; helpers `loadedModel` from `nav_test.go`, `openTwo` from `member_watch_test.go`):
  - `TestRepoTagEmptyOutsideWorkspace`: `loadedModel(t).repoTag() == ""`.
  - `TestRepoTagIsLiveHeading`: after `openTwo`, `m.repoTag() == headingLabel(m.ws.members, m.ws.live)` and non-empty.
  - `TestConfirmShowsRepoTag`: in a workspace, `nm, _ := m.mustConfirmOp(engine.SmartPull{Branch: "main", Intent: engine.PullInBackground}, "Pull main (stay here)?")`; `nm.(Model).renderModal()` contains `"[" + m.repoTag() + "] Pull main (stay here)?"`.
  - `TestConfirmNoTagOutsideWorkspace`: same on `loadedModel`; render contains `"Pull main (stay here)?"` and not `"] Pull"`.
  - `TestStartOpRecordsTag`: in a workspace, after `m.startOp(engine.Fetch{})`, `m.opRepoTag == m.repoTag()` (drain/cancel as other startOp tests do).
  - `TestOpDecisionKeepsStartingTag`: workspace model with `m.opRepoTag = "elsewhere"`; `Update(opDecisionMsg{req: engine.PromptReq("delete-branch", "Delete branch %s?", []string{"delete", "abort"}, "main"), reply: make(chan engine.DecisionResponse, 1)})` → `m.modal.repo == "elsewhere"` and render contains `"[elsewhere] Delete branch main?"`.
  - `TestModalRepoTagWrapsNarrow`: width 40, tag `"a-very-long-repository-name (parent)"`, prompt of 60 chars → every line of `modalLines()` prompt ≤ maxW cells; first line starts with `"[a-very-long"`.
  - `TestPullDirtyRowsUnchangedWithTag`: a `PullDirtyDecisionID` req with overview rows, `repo: "x"` → the file rows equal those rendered with `repo: ""`; only the first line differs.
  - `TestEveryModalDecidesRepoTag`: parse every non-test `internal/tui/*.go` with `go/parser`; every `decisionState{...}` composite literal with keyed fields has a `repo` key. Failure message names file:line.

- [ ] **Step 2: Run** `go test ./internal/tui -run 'RepoTag|ConfirmShows|ConfirmNoTag|StartOpRecords|OpDecisionKeeps|PullDirtyRowsUnchanged|EveryModalDecides'` — expect build failure (no `repoTag`/`repo`/`opRepoTag`).

- [ ] **Step 3: Implement.**
  - `repoTag()` in `repo_tag.go`: `""` if `!m.inWorkspace()` or `m.ws.live` out of range, else `headingLabel(m.ws.members, m.ws.live)`.
  - `decisionState.repo` in `op.go`; `Model.opRepoTag` beside `opName`; `startOp` sets `m.opRepoTag = m.repoTag()` next to `m.opName`.
  - `modalLines`: when `m.modal.repo != ""`, the FIRST physical line of `renderPrompt(m.modal.req)` becomes `"[" + repo + "] " + line` before wrapping (the bracket glue has no words: not an i18n key).
  - `mustConfirmOp`: `repo: m.repoTag()`. `opDecisionMsg` case: `repo: m.opRepoTag`.
  - Ad-hoc modals — `repo: m.repoTag()`: `stash_action.go` (Drop), `tags_actions.go` (Check out, Delete tag), `reflog_view.go` (Check out), `model.go` (checked out in another worktree ~2994, uncommitted changes switch ~3015, discard ~3213/~3243, prompt ~4013 if it names repo state, gitignore stage ~4421, squash reorder ~4584), `pick_commit.go` (both), `versions_popup.go` (both), `preview_actions.go` ("Preview merging", ~181), `worktree_marks.go` (claim release), `switch_guard.go` (repair), `md_diff_diagrams.go` ~164 only if it names repo state.
  - Every other `decisionState{}` literal: `repo: ""` with a trailing `// not repository state` comment (notes, overviews, reviews, bookmark, shelf, preview removal, agent kill, quit/UI switch, clipboard, PlantUML, repository switcher).

- [ ] **Step 4: Run** the Step 2 command, then `go test ./internal/tui` — all PASS (i18n AST gates included).

- [ ] **Step 5: Commit** `feat(tui): repository tag on confirmations in a workspace`.

### Task 2: gg web — tag on decisions and repository confirms

**Files:**
- Modify: `internal/web/static/workspace.js` (pure section + wrapper), `internal/web/static/ops.js` (`startOp` ~123, `handleOpEvent` ~629, `showLocalConfirm` ~865), call sites listed below
- Test: `internal/web/workspacejs_test.go`

**Interfaces:**
- Produces: `repoTagFor(members, livePath) -> string` (pure, inside `// --- workspace model (pure; guarded against Go) ---`): `"[" + m.label + "] "` for the member whose `path` `samePath`-matches `livePath`, else `""`. `repoTag() -> string` (outside the pure section): `repoTagFor(wsMembers(), liveMemberPath())`. `showRepoConfirm(prompt, options, cb)` in `ops.js` = `showLocalConfirm(repoTag() + prompt, options, cb)`. `state.op.repoTag`.

- [ ] **Step 1: Write the failing test** `TestRepoTagFor` (`runPureJS` with `wsPureStart`/`wsPureEnd`): members `[{path:"/a",label:"a"},{path:"/b",label:"api (work)"}]` → `repoTagFor(members,"/b") === "[api (work)] "`, `repoTagFor(members,"/x") === ""`, `repoTagFor([], "/a") === ""`. Expected output `"[api (work)] ||"` when joined with `|`.

- [ ] **Step 2: Run** `go test ./internal/web -run TestRepoTagFor` — FAIL (`repoTagFor is not defined`).

- [ ] **Step 3: Implement.**
  - `repoTagFor` in the pure section, `repoTag` + `showRepoConfirm` as above.
  - `startOp`: record `repoTag: repoTag()` on the `state.op` object it creates.
  - `handleOpEvent` decision: when `!ev.html`, `showModal({ ...ev, prompt: ((state.op && state.op.repoTag) || "") + ev.prompt })`; the send-plan branch unchanged.
  - Replace `showLocalConfirm` with `showRepoConfirm` at the call sites that name repository state: `ops.js` 192, 215, 302, 550, 620, 967, 976; `commits.js` 412, 1182, 1208, 1233, 1253, 1433, 1467, 1477, 1506, 1553; `conflicts.js` 136, 182; `sidebar.js` 1522, 1964, 2004, 2413, 2419; `versions.js` 152, 172; `files.js` 6500, 6677, 6686, 6700; `sessions.js` 269; `review.js` 156; `previews.js` 426 (merge-preview chooser only). Read each: a site that turns out not to be about repository state stays `showLocalConfirm`. Leave notes/overviews/reviews/bookmarks/shelf/console kill/quit/UI switch/link/tasks/launch/mddiff confirms alone.

- [ ] **Step 4: Run** `go test ./internal/web` — PASS.

- [ ] **Step 5: Browser probe** (recipe in memory `web.md`; `feedback-test-the-flow`): `gg web` on a two-project workspace, both with `main`. Real clicks: Pull on the other member's `main` → modal reads `[<label>] Pull main? …`; delete a branch → engine decision reads `[<label>] Delete branch <b>?`, answer abort, `git branch` shows it kept; single-repository page shows no `[`. Chromium + Firefox.

- [ ] **Step 6: Commit** `feat(web): repository tag on confirmations in a workspace`.

### Task 3: e2e golden + docs

**Files:**
- Create: `e2e/scenarios/tui_workspace_repo_tag.toml` (+ generated `.screens`)
- Modify: `CHANGELOG.md`, `README.md` (workspace section, one line)

- [ ] **Step 1: Write the scenario** (copy `tui_workspace_tabs.toml`'s `[input]`/`[tui]` setup): move to `feature/d` under `[api (billing)]`, open the delete-branch action, step `screen_contains = ["[api (billing)] Delete branch feature/d?"]`, then `esc`; a final step asserts `feature/d` still listed.

- [ ] **Step 2: Run** `go test ./e2e -run 'TestScenarios/tui_workspace_repo_tag' -update`, inspect the `.screens` file, then run without `-update` — PASS.

- [ ] **Step 3: Docs** — CHANGELOG entry (TUI + gg web), README workspace line. Commit `docs: repository tag on workspace confirmations`.

- [ ] **Step 4: Gate** `./test.sh race 2>&1 > /tmp/claude-1000/s/009340176648/scratchpad/race.log`; read the verdict in a separate call — must say "all green". Build `bin/gg` in the worktree; read-only whole-branch review subagent; then ask the user to merge.
