# Safe Defaults Implementation Plan

> Executed by the session that wrote it (project rule: no implementer subagents).

**Goal:** Enter never deletes or discards by default; close the four repository-tag gaps.

**Architecture:** Engine option lists and gg web option arrays are reordered; TUI popups open on Cancel. Source-scan tests in each package guard the rule. Tag and label fixes reuse `modalLines`, `sendConfirmTextFit` and `workspace.HeadingLabels`.

**Tech Stack:** Go, Bubble Tea, vanilla ES modules, TOML e2e scenarios.

**Spec:** docs/superpowers/specs/2026-12-22-safe-defaults-design.md

## Global Constraints

- Option names are unchanged (CLI flags, MCP and web answers depend on them); the one rename is the page-only "keep mine" → "keep".
- Push questions keep their order.
- `gg repo` output is unchanged.

## Review Focus

- Esc on a "cancel" question answers cancel, now that it is first.
- A handler that treats "not cancel" as yes must still be right after the swap.
- A tag wider than the popup; CJK or multi-space repository names.
- A repository label from the server containing markup in the send confirm (escaped).
- Same name AND same parent: the path column is what tells them apart.

### Task 1: Engine questions safe first

**Files:** `internal/engine/{delete_branch,delete_remote_branch,delete_remote_tag,remove_worktree,recycle_worktree,reset,restore_branch_version,writefile,export_file,export_to_dir,send_forge}.go`; `internal/tui/model.go` (`abortOption`); test `internal/engine/safe_default_test.go`, `internal/tui/modal_scroll_test.go`; golden `tui_workspace_repo_tag`.

- [ ] `TestDestructiveDefaultsAreSafe`: AST-scan every `[]string{…}` whose elements resolve to strings and which holds a safe word (abort, cancel, keep); fail if element 0 is destructive. Exceptions: `ops_basic.go` push questions.
- [ ] Extend the `abortOption` table: `cancel, proceed` → cancel; `cancel, overwrite` → cancel.
- [ ] Run, see both fail; reorder; run engine, cli, mcp, web, e2e; commit.

### Task 2: TUI popups open on Cancel

**Files:** `tags_actions.go`, `stash_action.go`, `model.go` (discard ×2), `versions_popup.go`, `shelf_popup.go`, `bookmark_popup.go`; test `internal/tui/safe_default_test.go`.

- [ ] `TestDestructivePopupsOpenOnCancel`: AST-scan `decisionState` literals; one whose option at `sel` (0 when absent) is destructive fails.
- [ ] See it fail on seven popups; add `sel: 1`; commit.

### Task 3: gg web safe first + tag guard

**Files:** the static modules the spec names; test `internal/web/safe_default_test.go`.

- [ ] `TestWebDestructiveConfirmsSafeFirst`: every option array passed to `showRepoConfirm`/`showLocalConfirm` starts with a non-destructive word.
- [ ] `TestEveryLocalConfirmDecidesRepoTag`: direct `showLocalConfirm(` calls equal an allowlist of file → count, each with a reason.
- [ ] See them fail; reorder; commit.

### Task 4: Send confirm tag, unbroken tag

**Files:** `internal/tui/{view,forge_send,model}.go`, `static/{sendplan,ops}.js`; tests in `repo_tag_test.go`, `forge_send_test.go`, `sendplanjs_test.go`.

**Produces:** `wrapTagged(tag, line string, w int) []string`; `sendConfirmTextFit(p, tag string, w, maxRows int) string`; `sendDecision(ev, plan, esc, tag = "")`.

- [ ] Tests: `[api (billing)]` whole on line 1 at every width that fits it; prompt rows ≤ budget with a long tag; web HTML starts with the escaped tag.
- [ ] See fail, implement, commit.

### Task 5: Same-named repositories

**Files:** `internal/tui/repo_popup.go`, `internal/web/repos.go`; tests in `repo_popup_test.go`, web repos test.

- [ ] Tests: two `api` entries show `api (shop)` / `api (billing)`, keep the label while filtered, filter matches the label; `/api/repos` `name` carries it.
- [ ] See fail, implement with `workspace.HeadingLabels`, commit.

### Task 6: Docs, review, gate

- [ ] CHANGELOG, README, details doc; browser check in Chromium and Firefox; whole-branch review; sync main; `./test.sh race` says "all green"; ask to merge.
