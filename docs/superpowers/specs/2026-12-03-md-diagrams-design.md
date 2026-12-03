# Diagrams in the rendered view (Mermaid, PlantUML)

Date: 2026-12-03 · Branch: `feat/md-diagrams` · Follows
`2026-12-03-html-rendered-diff-design.md`.

## What the user asked

In the rendered view of a markdown file (`M` in a diff), a fenced block
written in Mermaid or PlantUML should be shown as the DIAGRAM, not as its
source. Ask first whether to draw them. When the tool that draws them is
missing, offer to install it with whatever the system has (brew, scoop, …).

## Goals

- TUI and gg web, the same view, the same rule for which blocks are diagrams.
- Asking comes first; a "no" looks exactly like today.
- Nothing in a repository's file can make gg read another file, fetch a URL
  or run a script.
- A diagram that cannot be drawn shows its source and says why.

## Not in this step

- Diagrams outside the rendered diff (file view, blame, Files tab): they come
  with step 3 (rendered files outside a diff).
- `.mmd` / `.puml` FILES and `<pre class="mermaid">` in HTML: later.
- A real Mermaid PICTURE in gg web (see "Approaches").

## Research (2026-12-03, all tried on this machine)

| Fact | Result |
|---|---|
| `mermaid-ascii` (Go, MIT) as a library | `pkg/render.RenderDiagram(src, cfg)` is importable; flowchart (`graph`/`flowchart`), `sequenceDiagram`, `erDiagram`; other types return an error. It adds orderedmap, gookit/color, logrus, terminfo; no module gg already uses moves. A 300-node graph: 1.1 s, 64 KB. |
| `mermaid-ascii` in Homebrew | no formula — an external binary could not be offered there. |
| `mmdc` (mermaid-cli) | needs a headless Chromium; this machine (WSL) lacks its system libraries, so it would install and then fail. |
| PlantUML text output (`-tutxt`) | sequence diagrams only: a class diagram crashes without Graphviz, an activity diagram comes out as scattered words. |
| PlantUML SVG (`-tsvg`) | works for sequence, class and activity without Graphviz; no `<script>`, no `foreignObject`. |
| PlantUML default profile | `!include /abs/file.puml` READS the file (shown in the picture). |
| `PLANTUML_SECURITY_PROFILE=SANDBOX` | the file include and `!includeurl` (a listener of mine saw no request) are both refused. |
| PlantUML errors | exit code 200 and `ERROR` on stderr. |
| Install names | `brew info plantuml` ✓ (1.2026.10). Debian/Ubuntu `plantuml` exists but this machine's candidate is 1.2020.2. |

## Approaches

1. **External programs for everything** (`mermaid-ascii`, `mmdc`, `plantuml`):
   what the request literally says. Mermaid would need an install that has no
   brew formula (text) or that breaks on WSL (picture).
2. **Mermaid in-process, PlantUML external** — chosen. Mermaid draws with no
   install at all; the install offer is left for the one tool that really is
   a separate program (PlantUML is Java).
3. **mermaid.js inside gg web's page** for a real picture: +3 MB in the
   binary, a sandboxed frame, third-party notices by hand. Left for later; the
   wire shape below already carries either text or SVG, so it slots in.

## Design

### `internal/diagram` (new leaf: markdown + the mermaid library + os/exec)

- `Kind(lang)`: `mermaid`, `mmd` → Mermaid; `plantuml`, `puml` → PlantUML
  (case-insensitive). The ONE rule both frontends use.
- `Fences(doc)`: every diagram fence in a `markdown.Doc` (nested ones too),
  with its language, source and source lines.
- `Draw(ctx, kind, src, Options{Format, Width})` → `Drawn{Text | SVG, Why}`.
  Formats: `Text` (the TUI) and `Picture` (gg web: SVG when the tool has one,
  else text). Results are cached per (kind, format, width, source).
- `Replace(doc, drawn)`: the doc with each drawn fence turned into a diagram
  block (`Block.Diagram` = kind; text lines, every line carrying the fence's
  source span).
- Mermaid: drawn by a child process (see "Review" below; originally in-process, under `recover`, on its own goroutine with a 3 s limit
  (the library cannot be cancelled; a late result is dropped), its logger
  silenced, colour codes stripped. `Width` is handed to the library's own
  max-width fit.
- PlantUML: `plantuml -pipe -charset UTF-8 -tutxt|-tsvg`, source on stdin,
  `PLANTUML_SECURITY_PROFILE=SANDBOX`, headless, an empty temp working
  directory, 20 s limit, 2 MB output cap. A version older than the floor
  (the oldest release where the sandbox test passes — pinned by a constant)
  is refused: it would ignore the profile.
- Limits: source ≤ 64 KB, ≤ 24 diagrams per side, text ≤ 400 rows × 400
  columns. Past a limit the fence stays source, with the reason.
- `PlantUML()` → installed?, version, and `Install()` → the command for this
  system, or none: `brew install plantuml` (macOS, Linux with brew),
  `sudo apt-get install plantuml` only when apt's candidate is at or above
  the floor, `scoop install plantuml` on Windows only. Never scoop under WSL
  (it is the Windows one, seen through `/mnt/c`).

### Comparing

A diagram is ONE thing: it pairs with the other side's diagram and is either
the same picture or a changed one (old picture and new picture, whole). Rows
of text-art are never diffed line by line or word by word — one renamed box
moves every line. "Same" means the same drawn result, so an edit that draws
the same picture (a comment) is no change.

### TUI

- Opening the rendered view on a file with diagram fences, with no saved
  answer: a question — *"This file has N diagrams. Draw them?"* — `Draw`,
  `Not now`, `Always draw`, `Never draw`. Esc = not now. The last two are
  remembered (`promptstate.MdDiff.Diagrams`: `""` ask, `on`, `off`).
- `g` in the view switches diagrams on/off at any time and is remembered
  like `tab` and `f` (it is how "never" is undone); help and the footer
  hint list it (the hint was reworded to fit 100 columns: `[g] charts`).
- Drawing runs off the UI thread; the view shows the source until the
  pictures arrive, then lays out again keeping the cursor's source line.
- The cursor on a diagram row names the fence's lines; `:` lands on it; notes
  on any fence line show under the diagram; search and copy read the drawn
  text; `f` folds an unchanged diagram like any other rows.
- A diagram wider than the column is cut at the column edge (rows are
  preformatted), with *"diagram cut: wider than the column"* in the reasons.
- Reasons (not drawn: unsupported type, PlantUML missing, too large, error)
  are one notice line in the view's header: the first reason and a count.
- PlantUML missing and an install command known: a second question —
  *"PlantUML is not installed. Install it now?"* with the exact command under
  it — `Install`, `Not now`, `Do not ask again`. `Install` runs the command
  in the terminal through `handover()`; back in gg the tool is looked up
  again and the diagrams drawn. No command known: the reason line says what
  to install.
- In a terminal PlantUML can only draw sequence diagrams; any other type
  stays source with *"PlantUML draws only sequence diagrams as text"*.

### gg web

- `POST /api/mddiff` takes `diagrams: true`; the answer's units then hold
  `diagram` units (`{lang, text | svg, line, end}`) and `diagramNotes`
  (reasons) and `plantuml: {installed, install}`.
- The page paints text in a `<pre>` and SVG as `<img src="data:image/svg+xml;base64,…">`
  — an image cannot run a script or fetch anything, and the SVG never enters
  the page's DOM.
- The same question on open (the page's own dialog), a **diagrams** button and
  `g` in the view; the answer is saved through `/api/uistate`.
- Install: the page shows the command with a copy button and **check again**.
  It does not run installers — there is no terminal for a password prompt.

## My calls (parity work — not asked)

1. Mermaid is drawn in-process; no tool to install for it.
2. Mermaid in gg web is the same text drawing in this step, not a picture.
3. PlantUML always runs sandboxed; a version that cannot be sandboxed is
   refused rather than run.
4. gg web shows the install command but does not run it.
5. A diagram compares as one unit by its drawn result.
6. The answer to "draw?" is stored with the view's other choices, not in
   `.gg.toml`.
7. HTML files: no diagrams in this step.

## Left for later

- A real Mermaid picture in gg web (approach 3).
- Mermaid types the library lacks (class, state, gantt, …).
- PlantUML non-sequence diagrams in the TUI.
- Horizontal scroll for a diagram wider than the column.

## Review (2026-12-03) — what it found and what changed

A read-only review of the first commit found, and this branch fixes:

1. **A small hostile Mermaid block could take gg down.** A 14 KB graph of
   1000 crossing edges kept the in-process drawer running half a minute past
   its "limit" and reached 34 GB (reproduced). Mermaid is now drawn in a
   CHILD PROCESS — gg itself, `gg __mermaid` — that exits on its own past
   512 MB of heap or 3 s, and is killed by the parent at the limit; at most
   two run at once; a Mermaid source is capped at 16 KB. Only a host that
   cannot start a child (a test binary) draws in-process. This replaces the
   design's "Mermaid: in-process" line and call 1's wording: still nothing
   to install, but not in gg's own process.
2. **PlantUML runs could pile up** (every resize step, re-open or "check
   again" started its own JVMs). Now: at most two JVMs at once, callers
   asking for the same drawing share one run, the TUI cancels its pass when
   a newer one starts or the view closes, gg web runs one pass at a time.
3. **A full cache was emptied in the middle of a pass**, which left the TUI
   on "drawing…" for ever. The cache is now least-recently-used with a byte
   budget (32 MB), a pass keeps its own results, and a fence a finished
   pass did not draw is shown as source.
4. **"Busy now" was remembered as the diagram's result.** Not any more.
5. **The install question could open over another window.** Only when the
   rendered view is on top.
6. Smaller: PlantUML gets a minimal environment and the sandbox profile
   twice (variable and system property); a timeout kills the wrapper's whole
   process group; a component diagram (`[A] --> [B]`) is no longer taken for
   a sequence diagram; switching diagrams on again (`g`) looks for PlantUML
   again; gg web's answer to the question is kept when the diff under the
   view reloads meanwhile.

Left as it is: a diagram inside a list or a quote that is cut at the column
gets no "diagram cut" note; a file's drawings appear together when the pass
ends, not one by one.

## Found while building

- The Mermaid library was fuzzed for 1.6 million inputs (≤ 2000 bytes) with
  no crash and no input past the 3 s limit, so it stays in-process. It still
  cannot be cancelled: a hostile diagram that did hang would hold one
  goroutine until gg exits. At most four run at once; past that a Mermaid
  drawing is refused as "took too long" instead of started.
- PlantUML is in scoop's `extras` bucket, not `main`: the offer on Windows
  is `scoop install extras/plantuml`, and only when that bucket is added.
- PlantUML releases a MIT-licensed jar too; it is still a Java program, so
  it stays external.
