# Repository tag on confirmations in a workspace — design

## Why

In a workspace several repositories usually share branch names (`main` in
each). A confirmation such as "Pull main?" or "Delete branch main?" does not
say which repository it acts on, so the user cannot tell what they are about
to change.

## What

While a workspace is open (TUI: `m.inWorkspace()`; gg web: `state.ws` set),
every popup that asks the user to confirm or choose something about the
repository's own state starts with the repository's tag:

```
[gigagit] Pull main (stay here)?
[api (work)] Delete branch main?
```

The tag is the member's workspace heading label (`workspace.HeadingLabels`:
the directory name, plus the parent directory when two members share a
name) in square brackets — the same name the workspace headings show. It
goes once, at the start of the prompt's first line. Outside a workspace
nothing changes.

## Approaches (picked: A)

- **A — one tag per popup, added where the popup is drawn.** The decision
  modal (TUI) and the confirm/decision modal (web) carry a repository tag and
  draw it before the prompt. Covers every engine question (delete branch(es),
  force-delete, remote delete, pull over dirt, diverged, conflicts, worktree
  remove, …) without touching their texts, translations or the engine.
  **Picked by the user.**
- B — the tag beside every branch name (`gigagit:main`). ~40 prompt texts in
  four bundles, and the engine would need to learn which repository it runs
  in. Rejected: large, and `repo/main` would read as a remote branch.

## Which popups

Tagged (they act on the active member's refs, tree, index or worktrees):

- TUI: every `confirmOp`/`mustConfirmOp` confirm; every engine decision
  (`opDecisionMsg`); and the TUI-built modals about the repository: stash
  drop, tag delete, tag/reflog "Check out …:", branch "checked out in another
  worktree", "uncommitted changes. Switch to …?", discard prompts, stage an
  ignored path, squash reorder, cherry-pick onto, re-apply shelved commit,
  version restore/delete, merge-preview chooser, worktree claim release,
  worktree repair.
- gg web: every engine decision (`showModal` for an op's `decision` event)
  and the `showLocalConfirm` calls with the same kinds of question (pull,
  push, checked out elsewhere, stash, drop, tag delete, reset, fast-forward,
  cherry-pick/apply onto, conflicts, versions, discard/delete files, claim
  release).

Not tagged (not about one repository's git state, or the repository is
already the subject): notes, overviews, reviews, bookmarks, shelf removal,
saved previews removal, agent console kill, quit, TUI/web UI switch,
clipboard copy, PlantUML install, repository switcher prompts, link "another
checkout" prompt.

Builder's call: a TUI-built or web prompt not listed above follows the same
rule — tag it when it names something of the active repository.

## Which repository

The repository the action runs in. A cross-member action already switches
to that member before it runs (switch-first), so the active member at
dispatch is the right one. An engine decision arrives later: the TUI records
the tag when the op starts (`startOp`) and uses that, not whatever member is
active when the question arrives; gg web likewise records it with the op.

## Constraints

- Prompt texts, translations, engine prose and decision option values do not
  change (the CLI, MCP and agents see nothing new). The tag is drawn by the
  frontend only.
- The tag is not translated text (brackets around a directory name).
- The tag must not break the modal's layout: it is part of the first prompt
  line, wraps with it, and the recycle/pull-dirty overview rows stay as they
  are.
- Status-line messages, notifications and `.`-menu row labels are out of
  scope.

## Tests

- TUI unit: in a two-member workspace, the pull confirm, a confirmOp merge,
  an engine decision (delete branch) and a stash-drop modal render with the
  member tag; outside a workspace they render unchanged; an engine decision
  arriving after a member switch keeps the starting member's tag.
- gg web: a pure-JS test for the tag helper; a browser probe in a
  two-project workspace (pull + delete-branch decision show the tag; a
  single repository shows none).
- An e2e golden screen of one tagged confirm in a workspace.
