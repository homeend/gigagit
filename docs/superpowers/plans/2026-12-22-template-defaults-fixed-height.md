# Text template defaults + fixed window height — implementation plan

> Executed task by task in this session (CLAUDE.md: no implementer subagents).

**Goal:** the alt+x window keeps one height while walking and searching, and a
template variable can carry a default (`<user:URL=as before>`).

**Architecture:** the default is parsed and applied in `internal/template`
(`ResolveText` / `TextTokens`) only; domain hands frontends `TextVar`s; frontends
draw the default as dim text. Heights are computed from the whole list.

**Spec:** `docs/superpowers/specs/2026-12-22-template-defaults-fixed-height-design.md`

## Global constraints

- Branch prefixes, worktree templates and tool commands keep their `<user:…>` rule.
- TUI strings through `i18n.T`, literal keys, four bundles.
- An empty value means the default everywhere, also `--set URL=`.

## Review focus (each pinned in the owning task)

1. `<user:URL=<branch>>`: would silently stay as literal text; save refuses it (T1).
2. A default wider than the field (or wide CJK runes): one cut line, no wrap (T2).
3. Search narrowing to one row / no match: same height (T2, T3).
4. Pasting into a field that shows a default: only the pasted text remains (T2, T3).
5. Terminal/browser resized with the window open: heights follow (T2, T3).

### Task 1: grammar, domain, CLI

Files: `internal/template/text.go`, `internal/domain/texttemplates.go`,
`internal/cli/template.go` + their tests.

Produces: `template.TextVar{Label, Default string; Optional bool}` (Optional =
some use has `=`), `TextVar.String()` = `URL (as before)` or `URL`;
`TextTokenSet.UserVars []TextVar` replacing `UserLabels`;
`domain.TextTemplateVar = template.TextVar`;
`domain.TextTemplateTokens(body) ([]TextTemplateVar, []string)`.

- [ ] Tests: `<user:URL=as before>` with no input / empty input → `as before`,
  with input → the input; `<user: URL = a = b >` → label `URL`, default `a = b`;
  `<user:a> <user:a=x> <user:a=y>` all → `x`; `<user:a=>` → "" without input;
  `<user:a:b>` stays label `a:b`; `<user:=x>` and `<user: =x>` error;
  a default naming a token kind (`date`) stays text; validation refuses
  `<user:URL=<branch>>`; CLI render without `--set`, with it, with `--set URL=`;
  missing list names only variables without `=`; `show` prints `URL (as before)`.
- [ ] Watch them fail, implement, pass, commit.

### Task 2: TUI

Files: `internal/tui/text_templates.go`, `template_fill.go`, `field_style.go`,
`popup_help.go`, four bundles, e2e scenario + golden.

- `newTemplateFillVars(vars []domain.TextTemplateVar)`; `templateFill.defaults`.
- `placeholderLine(text string, focused bool, width int) string` in `field_style.go`:
  cursor cell (focused) then dim text on the field background, cut to one line.
- `geometry`: `listH` from `len(items)`, `varH`/hint height/`bodyH` as maxima over
  all items and all three hint texts; computed only in browse mode.
- [ ] Tests: `TestTextTemplatesHeightIsFixed` (select every row, each search
  state, no match; sizes 100x40, 80x24, 60x20; normal + maximized; one distinct
  line count each); short templates give a box smaller than the cap; dim default
  shown focused and unfocused, enter accepts, typing replaces, clearing restores;
  long default is one line; token sheet names the form.
- [ ] Watch them fail, implement, pass, regenerate the golden and read it, commit.

### Task 3: gg web

Files: `internal/web/texttemplates.go`, `static/texttemplates.js`, `style.css`,
`tokenhelp.js`, `index.html` + tests.

- Wire: `user_defaults` (label → default, only non-empty ones) beside `user_labels`.
- `ttVarsText(t)` pure; `placeholder` attribute on fill inputs.
- **Built differently:** every template's text lies in one CSS grid cell
  (`.ttstack`), so no measuring code; a closed search row keeps its space hidden.
- Original idea: `fixHeights()` after a browse render and on window resize: list = min(8, rows)
  rows, text and variables = the tallest over all templates, measured in hidden
  clones and cached per list + width + window height. The search row is always
  shown; no match keeps the layout with disabled buttons; one constant footer.
- [ ] Tests: wire row, `ttVarsText` under node; then real Firefox and Chromium:
  box height for every row, search, no match, resize; fill flow with the default.
- [ ] Commit.

### Task 4: docs, skill, gate

CHANGELOG, README, `docs/CLAUDE-details.md`, `using-gg.md` + `Version`, dogfood
copy, then a read-only review subagent, `./test.sh race`, `bin/gg`.
