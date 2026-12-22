# Text templates: fixed window height + default values — design

## Intent

Walking or searching the text templates window (`alt+x`) must not make it jump.
A template's variable can carry a default text, so that a value which is usually
the same ("as before") need not be typed each time.

## Part 1: one height for the whole list

The browse step's height comes from the WHOLE list, never from the selected or
the filtered rows:

- list pane: the rows of the full list (at most 8), also while a search narrows
  it and on "(no match)";
- text pane: the tallest template's wrapped text, at most 12 rows (TUI) / 38vh
  (web); a longer text scrolls as today;
- variables: the most "Variables:" + "Automatic:" lines any template needs;
  a template with fewer gets blank lines;
- key hints (TUI): the most lines any of the browse hints wraps to;
- search row (web): its space is kept while the search is closed.

The height changes only with the terminal/browser size, maximize, or a changed
list (add, edit, delete). On a short terminal the list gives up rows first, as
today. Fill, rendered, form and delete steps keep their own heights.

## Part 2: `<user:LABEL=default>`

- Everything after the first `=` is the default: literal text, on one line,
  without `<` or `>`. Tokens inside it are not resolved. Spaces around the label
  and the default are trimmed.
- An empty value gives the default, in all frontends (also `--set URL=`). So an
  empty value cannot be chosen for a variable that has a non-empty default.
- `<user:LABEL=>` has an empty default: the variable is optional.
- One label used several times is one variable. The first non-empty default
  applies to every use, also to a plain `<user:LABEL>`.
- `<user:=text>` (no label) is refused on save, like `<user:>`.
- gg remembers no earlier value; the default is only text in the template.

Where it shows:

- TUI and web fill step: the default is dim text in the empty field. enter
  accepts it, typing or pasting replaces it, clearing the field brings it back.
- "Variables:" line (TUI, web) and `gg template show`: `URL (as before)`.
- `gg template render`: `--set` is needed only for variables without a default.
- Token help and hints (TUI, web, CLI, using-gg skill) name the new form.

Text templates only. Branch prefixes, worktree templates and external tool
commands keep their own `<user:…>` rule.

Compatibility: an existing text template whose label contains `=` changes
meaning. Such a label could never be filled by the CLI (`--set` splits at the
first `=`), so this is accepted.

## Approaches

- Default as dim text (picked) or as real, editable text: the second allows an
  empty value but must be deleted before a paste.
- `=` (picked) or a second `:`: labels with `:` work today and would change.
- Defaults applied in `template.ResolveText` (my call) or in each frontend: one
  rule in one place, so the frontends cannot disagree.

## Tests

- `template`: parsing, trimming, repeated labels, empty default, refused forms.
- TUI: equal window height for every selection and search, including no match,
  normal, maximized and short terminal; dim default shown, accepted, replaced.
- CLI: render with and without `--set`; `show` output.
- Web: pure functions under node, then a real browser: box height while walking
  and searching, and the fill flow with a default.
- One e2e golden for the fill step with a default.
