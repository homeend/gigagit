# Fetch on start

## Problem

The `(↓N)` behind count on a branch row is computed against the local copy of
the remote branch. gg never contacts the remote on its own (`[refresh] fetch`
defaults to 0), so the count is stale until something fetches — a pull, an
agent, `f` on the Remotes panel. A user opening gg does not see that `main`
is behind `origin/main`.

## Behaviour

- When gg's TUI opens a repository, it fetches all remotes once, in the
  background. On by default.
- The fetch starts only after the first load has landed, so start-up is never
  slower. Nothing waits for it: no modal, no "running" state.
- It is done once per repository per session. Opening another repository
  (`R`) fetches that one once; coming back does not fetch again. Switching
  worktrees inside a repository does not fetch again (worktrees share refs).
- In a workspace every loaded member is fetched once, one after another, the
  repository on screen first.
- While the fetch for the repository on screen runs, the status line shows
  the existing "fetch" marker.
- When it finishes, the Branches / Remotes / commit lists are re-read, so the
  behind counts move.
- A failure (offline, no credentials) is silent and logged, and is not
  retried. A fetch cancelled because an operation started is retried once the
  app is idle again. A fetch restarts from nothing, so it completes in the
  first quiet stretch as long as the fetch itself.
- Independent of `[refresh] enabled` and of the `[refresh] fetch` interval
  (the `disable_remote_tags_auto` precedent).

## Never blocking

An unattended fetch holds a ref-write reservation on the repository. Reads
overlap it; a writing operation would queue behind it. So:

- **Any operation that needs more than a read cancels a running unattended
  fetch of the same repository before it reserves** — in `domain.Execute`, so
  it holds for every frontend (TUI keys, the hosted page, MCP, AI tasks, PR
  fetches), not only for TUI key presses.
- The fetch never queues for the repository (a queued writer stalls later
  reads): it is granted at once or refused and retried.
- It cancels itself as soon as anything waits behind it — an operation that
  needs the tree only mid-run (`Escalate`) never passes the `Execute` check.
- Cancelling terminates git and its helper processes as one process group, so
  the repository frees at once, not after git's 2 s cancel grace (unix;
  Windows has only the hard kill).
- It gives up after 10 minutes; retries pause 5 s doubling to 2 min, per
  repository.
- The start fetch runs outside the TUI's single background refresh lane, so
  file-watch and timer refreshes of the panels keep running during a long
  fetch.
- The interval fetch and the workspace member fetches (already existing) use
  the same yielding fetch.

## Unattended fetch = no surprises

Every fetch gg starts on its own (start, interval, workspace members, the
standalone web owner loop) runs with:

- `maintenance.auto=false`, `gc.auto=0` — it can never start a repack. A fetch
  or pull the user starts keeps git's normal maintenance.
- `credential.interactive=false` — a credential helper must not open a window
  (in addition to the existing `GIT_TERMINAL_PROMPT=0` and ssh batch mode).

## Config

`[refresh] disable_fetch_on_start` (bool, default false = fetch on start).
Inverted because a bool overlay can only switch on. Toggled from the TUI
Settings popup and the gg web Settings ("Fetch on start").

## Design

- `engine.Fetch{Unattended bool}` → `GitOps.FetchAllUnattended` (the same
  `fetch --all --no-write-fetch-head` with the three `-c` settings). The
  stale-mapping heal retry uses the same verb.
- `domain.Service.FetchUnattended(ctx) error`: registers a cancel per repo
  gate, runs the op, returns `ErrFetchYielded` when an operation took the
  repository, `ErrFetchRunning` when one is already running for that repo.
  `Execute` (mode ≠ Read) cancels the registered fetch first.
- TUI `start_fetch.go`: a pointer-held `startFetches` (done set keyed by the
  repository's gate identity via the service, the one in flight). Driven from
  the heartbeat after the `quiet` return: when not running/loading and none
  in flight, pick the live repository if not done, else the next loaded
  member. Own message type; never touches the lane's `bgBusy`/`bgFetchGen`.
- gg web: the page's live hub (`liveHub.fetchOnStart`, from `tickOnce` before
  the master switch, on its own goroutine) gives the repository the page
  shows its fetch — standalone, and hosted while the terminal is blocked (a
  blocked terminal leaves the repository on screen to the page). The domain
  keeps it to once per repository whichever frontend asked first. The web
  owner's member loop and the hub's interval fetch use `FetchUnattended`.
- `domain.Service.FetchOnStart(ctx) (ran bool, err error)`: once per
  repository per process (a set keyed by the repo gate); a fetch that did not
  really run (`FetchMayRetry`) leaves it unmarked.

## Out of scope

- A "fetch all remotes" palette entry or a new key.
- Changing the `[refresh] fetch` interval default (stays off).

## Tests

- git: `FetchAllUnattended` argv; real-git proof that no maintenance runs.
- domain: a writing `Execute` cancels a running unattended fetch (slow `ext::`
  remote) and proceeds; a read does not; a second unattended fetch is refused.
- config: default / global / repo layers + template doc.
- TUI: tick launches once after load; not while running/loading; disabled by
  config; cancelled → retried; failed → not retried; done → lists re-enqueued;
  workspace members in order; the lane is untouched.
