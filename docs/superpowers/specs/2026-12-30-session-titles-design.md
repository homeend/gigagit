# Session titles on the rows, groups in alt+r

Approved in conversation 2026-12-30.

**Why.** The alt+r list runs its days together, and a session row in Branches /
Worktrees says which agent runs but not what the session is about.

**alt+r window**
- An empty line before every main group but the first (days; repositories in the
  other view). It is drawn, not a line of `SessionLogTree`: it is never
  selectable and the cursor index does not change.
- Main groups start in the title's column. The `> ` cursor stands in the session
  row's own indent, so the two-column gutter goes.
- gg web already starts at the title's column; it gets the gap only.

**Session rows (Branches, Worktrees; TUI and gg web)**
- `└ ● Claude (yolo)  idle 9h10m  <title>`: label, state, title. The state stays
  readable in a narrow panel; the title is cut first. The existing tooltip (TUI)
  and the row's `title` (web) show it whole.
- The title is the one alt+r shows: it is read from the session history, so
  with the history switched off there is none.
- No title: the row is as before. Terminals never get one.
- An exited row keeps its last title; after `/clear` the old one goes.

**Approaches.** (1) title last in the row — picked. (2) title first: a long one
pushes "needs input" out of view. (3) tooltip only: each session must be
selected to be told apart.

**Source.** `StateWatcher` keeps `topics` (session → title) in memory. Each
`observe` stats the history file and, when it changed, reads it on a goroutine
(on Windows a read can wait) and wakes the subscribers when a title changed.
Hooks of other processes are seen this way too. `SessionTopic(id)` is the
memory-only getter; `SetTopic` the test seam.

**Not touched:** ctrl+\ popup, console title.
