# Rendered view: marks by default, `h`, and `N` / `P` between files

Date: 2026-12-04. Asked for by the user in three messages; the calls below
that the user did not make are marked "my call".

## 1. Two columns mark the changes from the start

One column always tinted old rows red and new rows green; two columns opened
plain until a key was pressed. Now both mark from the start (user's ask).

- The toggle stays, and its choice is remembered.
- Stored inverted (`no_marks` in `tui_md_diff`, `md_no_marks` for gg web,
  wire `md_plain`): a bool that is on by default cannot be told from "never
  set". The old `marks` / `md_marks` keys are not read, so everyone starts
  with the marks on (my call: no migration for a one-key preference).

## 2. The key is `h`, labelled "highlight"

`M` opens and leaves the view, so `m` for its marks was confusing (user).
`h` = highlight (my call on the key; the label `[h] highlight` is the
user's). `m` does nothing in the view now. The TUI key line names it — it
did not before — and so does gg web's hint line.

The TUI key line no longer fits 100 columns with every entry. It is not
shortened: on a terminal too narrow for it, whole entries are dropped in a
fixed order (`mdHintDrop`: diagrams first, then go-to-line, note, …), never
cut mid-word, and `[/]`, `[v]`, `[esc]` always stay (my call). Every key is
in the `?` help.

## 3. `N` / `P`: the next / previous file that can be rendered

With several files on screen (a stacked diff) the only way to choose which
one to read rendered was to leave the view, move the cursor and press `M`
again. Now, inside the rendered view, `N` / `P` open the next / previous
file that can be rendered, already rendered (user's ask).

My calls:

- **Which files:** `mddiff.KindOf` says yes (markdown, HTML, diagram files).
  Files in between are passed over.
- **Which list:** the one the view was opened from — the list beside a
  single-file diff (Files / Staged panel, a commit's files), a stacked
  diff's files, an overview split's stacked files. A file viewer, a preview
  and blame hold one file: the key says so.
- **One press, no wrap.** The source diff arms `N` with a first press at the
  last change; here there is no change boundary to arm against. At the end
  of the list the header says there is no further file.
- **The view closes before the step.** Its notes, copy and go-to-line belong
  to the file it was opened on; while the next diff loads the reader sees
  that diff loading, then its rendered view.
- **A file that cannot be rendered after all** (binary, too large, a
  conflict, no text; folded or unread in an overview's stream) stays as the
  source, on that file, with the reason — never skipped silently.
- **A step the reader walked away from** (another diff opened, something
  over it) is dropped.
- The per-file "draw this diagram?" question is unchanged, so stepping onto
  a file with a diagram asks it (answer "always" / "never" to stop it).

Implementation: TUI `internal/tui/md_step.go` (`stepFile`, `mdStepWant` for a
single diff's load, `diffStack.mdWant` for a stack file's, `stepDiffFileBy`
walks the selection without sending for the files in between); gg web: each
opener hands the view a `step(dir)` (`files.js` `stepRendered`, `viewer.js`
`renderStackFile`), `mddiff.js` takes `N` / `P` in every mode so the page's
own `P` (push) never sees them.

Review (read-only, one pass) — fixed: in gg web a second `P` typed while the
view stepped reached the page's push (the key router now drops `N` / `P`
while a step is pending; extra presses are lost, not queued); a step is owed
to the VIEW that was stepped, so esc on the loading diff and a new open of
that file is not rendered unasked (web: forgotten after 8 s); a search typed
on the loading diff keeps the keys; a conflicted file says why at once (TUI
stack) or is passed over (gg web's list, like the TUI's); a stack rebuilt
meanwhile drops the step.

Not done: wrap-around; stepping in a file viewer over the F list; a real-TUI
probe of the overview's stacked files (unit test only — gg web's was probed).
