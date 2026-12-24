package agentstate

import (
	"strings"
	"testing"
)

// Captured 2026-10-03 from gg's own emulator (Session.Text(): trailing
// blanks trimmed, a wide glyph's right half is a space) — Antigravity CLI
// 1.2.15 and codex 0.160.0, started in a fresh scratch repository.
const (
	agyIdle = `

      ▄▀▀▄        Antigravity CLI 1.2.15
     ▀▀▀▀▀▀       homeendsleep@gmail.com (Antigravity Starter Quota)
    ▀▀▀▀▀▀▀▀      Gemini 3.8 Flash (High)
   ▄▀▀    ▀▀▄     /tmp/TestZZLiveAgentsagy3070203655/001
  ▄▀▀      ▀▀▄

────────────────────────────────────────────────────────────────────────────────────────────────────
>
────────────────────────────────────────────────────────────────────────────────────────────────────
? for shortcuts                                                              Gemini 3.8 Flash · high
`
	agyWork = `

      ▄▀▀▄        Antigravity CLI 1.2.15
     ▀▀▀▀▀▀       homeendsleep@gmail.com (Antigravity Starter Quota)
    ▀▀▀▀▀▀▀▀      Gemini 3.8 Flash (High)
   ▄▀▀    ▀▀▄     /tmp/TestZZLiveAgentsagy3070203655/001
  ▄▀▀      ▀▀▄

────────────────────────────────────────────────────────────
> Using your shell tool run exactly: sleep 25; echo DONE-42 — then tell me the output.
⢿  Generating...
────────────────────────────────────────────────────────────────────────────────────────────────────
>
────────────────────────────────────────────────────────────────────────────────────────────────────
esc to cancel                                                                Gemini 3.8 Flash · high
`
	agyRun = `

      ▄▀▀▄        Antigravity CLI 1.2.15
     ▀▀▀▀▀▀       homeendsleep@gmail.com (Antigravity Starter Quota)
    ▀▀▀▀▀▀▀▀      Gemini 3.8 Flash (High)
   ▄▀▀    ▀▀▄     /tmp/TestZZLiveAgentsagy3070203655/001
  ▄▀▀      ▀▀▄

────────────────────────────────────────────────────────────
> Using your shell tool run exactly: sleep 25; echo DONE-42 — then tell me the output.

▸ Thought for 2s, 367 tokens
  The command requires a 25-second execution, exceeding the asynchronous wait time. Setting the...

● Bash(sleep 25; echo DONE-42) (ctrl+o to expand)
⡿  Running command...
└ Tip: Use /diff to view uncommitted changes in your workspace.
────────────────────────────────────────────────────────────────────────────────────────────────────
>
────────────────────────────────────────────────────────────────────────────────────────────────────
esc to cancel                                                                Gemini 3.8 Flash · high
`
	agyPerm = `

      ▄▀▀▄        Antigravity CLI 1.2.11
     ▀▀▀▀▀▀       homeendsleep@gmail.com (Antigravity Starter Quota)
    ▀▀▀▀▀▀▀▀      Gemini 3.8 Flash (High)
   ▄▀▀    ▀▀▄     /tmp/TestZZLiveAgentsagy1169563258/001
  ▄▀▀      ▀▀▄

────────────────────────────────────────────────────────────
> Using your shell tool run exactly: sleep 25; echo DONE-42 — then tell me the output.

▸ Thought for 3s, 311 tokens
  The working directory is valid. The command ` + "`" + `sleep 25; echo DONE-42` + "`" + ` will be executed within t...

● Bash(sleep 25; echo DONE-42) (ctrl+o to expand)

Command
────────────────────────────────────────────────────────────────────────────────────────────────────

Requesting permission for:
   sleep 25; echo DONE-42

Run this command?
> 1. Yes, run command
  2. Yes, and always allow in this conversation for commands that start with 'sleep'
  3. Yes, and always allow for commands that start with 'sleep' (Persist to settings.json)
  4. No, cancel

  ↑/↓ Navigate · tab Amend · ctrl+g edit/expand command
esc to cancel                                                                Gemini 3.8 Flash · high
`
	agyTrustLive = `Accessing workspace:

/tmp/TestZZLiveAgentsagy1169563258/001

Do you trust the contents of this project?

Antigravity CLI requires permission to read, edit, and execute files here.

> Yes, I trust this folder
  No, exit

  ↑/↓ Navigate · enter Confirm
                                                                             Gemini 3.8 Flash · high
`
	agyDone = `

      ▄▀▀▄        Antigravity CLI 1.2.15
     ▀▀▀▀▀▀       homeendsleep@gmail.com (Antigravity Starter Quota)
    ▀▀▀▀▀▀▀▀      Gemini 3.8 Flash (High)
   ▄▀▀    ▀▀▄     /tmp/TestZZLiveAgentsagy3070203655/001
  ▄▀▀      ▀▀▄

────────────────────────────────────────────────────────────
> Using your shell tool run exactly: sleep 25; echo DONE-42 — then tell me the output.

▸ Thought for 2s, 367 tokens
  The command requires a 25-second execution, exceeding the asynchronous wait time. Setting the...

● Bash(sleep 25; echo DONE-42) (ctrl+o to expand)

  I have launched the command (sleep 25; echo DONE-42) in the background. I will provide the
  output as soon as it finishes.

  The command has completed. The output is:

    DONE-42

────────────────────────────────────────────────────────────────────────────────────────────────────
>
────────────────────────────────────────────────────────────────────────────────────────────────────
? for shortcuts                                                              Gemini 3.8 Flash · high
`

	codexStart = `
  >_ OpenAI Codex (v0.160.0)
     /tmp/TestZZLiveAgentscodex1482821410/001

  Your move, teammate.





















› Ask Codex to do anything


  ? for shortcuts
`
	codexTrust = `
  Folder access
  /tmp/TestZZLiveAgentscodex1482821410/001

  Trust this folder? Codex can read, edit, and run files here, subject to your permission
  settings. Folder settings can run code automatically, even without a model request. Continue
  only if you trust these files. Your trust decision will be saved.

› 1. Trust and continue
  2. Back to Agent Command Center

  enter continue · esc back
`
)

func TestClassifyAntigravityLive(t *testing.T) {
	r := ForAgent("antigravity")
	cases := map[string]State{agyIdle: Waiting, agyDone: Waiting, agyWork: Working, agyRun: Working, agyPerm: Question, agyTrustLive: Question}
	for in, want := range cases {
		if got := read(r, Tail(in, 15)); got != want {
			t.Errorf("%q…: got %q want %q", in[:min(len(in), 40)], got, want)
		}
	}
	opts := DialogOptions(agyPerm, Tail(agyPerm, 15))
	if len(opts) != 4 || opts[0].Key != "1" || opts[3].Label != "No, cancel" {
		t.Fatalf("permission options = %+v", opts)
	}
	opts = DialogOptions(agyTrustLive, Tail(agyTrustLive, 15))
	if len(opts) != 2 || opts[0].Label != "Yes, I trust this folder" || !opts[0].Current {
		t.Fatalf("trust options = %+v", opts)
	}
}

func TestClassifyCodexLive(t *testing.T) {
	r := ForAgent("codex")
	if got := read(r, Tail(codexStart, 15)); got != Waiting {
		t.Errorf("startup idle: %q", got)
	}
	lines := Tail(codexTrust, 15)
	if got := read(r, lines); got != Question {
		t.Errorf("trust: %q", got)
	}
	if opts := Options(lines); len(opts) < 2 || opts[0].Label != "Trust and continue" {
		t.Errorf("trust options = %+v", opts)
	}
}

// A numbered list in the transcript right above the dialog must not supply
// the dialog's labels: the options are the numbered run around the cursor
// line (review finding, 2026-10-03).
func TestOptionsAnchorOnTheCursorLine(t *testing.T) {
	screen := "⏺ Two things to do:\n  1. Delete the old file\n  2. Rewrite the test\n\n Do you want to proceed?\n ❯ 1. Yes\n   2. No, and tell Claude what to do differently\n Esc to cancel\n"
	lines := Tail(screen, 15)
	if got := read(ForAgent("claude"), lines); got != Question {
		t.Fatalf("state = %q", got)
	}
	opts := Options(lines)
	if len(opts) != 2 || opts[0].Label != "Yes" || opts[1].Key != "2" || opts[1].Label != "No, and tell Claude what to do differently" {
		t.Fatalf("options = %+v", opts)
	}
	// Without a cursor line the LAST numbered run is the dialog.
	plain := "  1. old\n  2. older\nPick one:\n  1. Yes\n  2. No\n"
	if opts := Options(Tail(plain, 15)); len(opts) != 2 || opts[0].Label != "Yes" {
		t.Fatalf("last run = %+v", opts)
	}
}

// codex on Windows: the status line names a drive, not a slash root.
func TestCodexIdleOnWindowsPaths(t *testing.T) {
	r := ForAgent("codex")
	if got := read(r, Tail("› Ask Codex to do anything\n  gpt-5 low · C:\\work\\repo\n", 15)); got != Waiting {
		t.Fatalf("windows idle: %q", got)
	}
	if got := read(r, Tail("› Ask Codex to do anything\n  gpt-5 low · /work/repo\n", 15)); got != Waiting {
		t.Fatalf("posix idle: %q", got)
	}
}

// Captured 2026-12-24 from gg's emulator: Claude Code 2.1.357, codex 0.180.0.
const (
	claudeAsk = `❯ Use the AskUserQuestion tool to ask me: red or blue? Do nothing else.
────────────────────────────────────────────────────────────
  Ask · Color
  Red or blue?
  ❯ 1. Red
       Choose red
    2. Blue
       Choose blue
    3. Type something else
  ↑/↓ to navigate · enter to select · esc to cancel
`
	claudeModel = `▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔
  Select model
  Your pick is the default for new sessions. For other models, use --model.
    1.  Default (recommended)  Opus 5.6 · For complex work and everyday tasks
  ❯ 2.  Opus 5.6 ✔             For complex work and everyday tasks
    3.  Fable 5.2              For your toughest challenges
    ▸   More models
  ◐ Medium effort (default) ←/→ to adjust
  ↑/↓ to navigate · s to use this session only · enter to save · esc to cancel
`
	claudeMCP = `▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔
  MCP servers
  ❯ ✔ gg                                 26 tools
  ↑/↓ to navigate · enter to view · esc to close
`
	codexRuled = `────────────────────────────────────────────────────────────
› Ask Codex to do anything
────────────────────────────────────────────────────────────
`
)

func labels(os []Option) string {
	out := ""
	for _, o := range os {
		out += o.Key + "=" + o.Label + "|"
	}
	return out
}

func TestLateClaudeAndCodexScreens(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		agent, screen string
		want          State
	}{
		{"claude", claudeAsk, Question},
		{"claude", claudeModel, Unknown}, // the user's own menu: the session keeps its state
		{"claude", claudeMCP, Unknown},
		{"claude", "  Theme    Dark mode ›\n  ↓ to navigate · ↑ to switch tabs · esc to go back\n", Unknown},
		{"claude", "  Add this folder?\n  enter to confirm · esc to cancel\n", Question},
		{"codex", codexRuled, Waiting},
	} {
		if got := read(ForAgent(c.agent), Tail(c.screen, 15)); got != c.want {
			t.Errorf("%.40q: %q, want %q", c.screen, got, c.want)
		}
	}
}

func TestOptionsWithDescriptions(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ screen, want string }{
		"described":                        {claudeAsk, "1=Red|2=Blue|3=Type something else|"},
		"cursor on the last":               {strings.Replace(strings.Replace(claudeAsk, "❯ 1", "  1", 1), "  3.", "❯ 3.", 1), "1=Red|2=Blue|3=Type something else|"},
		"a list right above":               {"1. Delete the file\n2. Rewrite the test\n❯ 1. Yes\n2. No\n", "1=Yes|2=No|"},
		"a list right above, cursor below": {"1. Delete the file\n2. Rewrite the test\n1. Yes\n❯ 2. No\n", "1=Yes|2=No|"},
		"a list right below":               {"❯ 1. Yes\n2. No\n1. Notes\n", "1=Yes|2=No|"},
		"far apart":                        {"1. In the text\na\nb\nc\nd\n❯ 2. Lonely\n", "2=Lonely|"},
		"none":                             {"text\n", ""},
	} {
		if got := labels(Options(Tail(c.screen, 15))); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

// Captured 2026-12-24 from gg's emulator, 46 columns wide: pi 1.11.0. The
// input, a dialog and Pi's own menus all stand between the same two rules, so
// only what is between them tells a finished turn from a question.
const (
	piRule   = "──────────────────────────────────────────────\n"
	piFooter = piRule + "/tmp/claude-1000/-work-gigagit/5e2602c1-4b6...\n0.0%/128k (auto)                    stub-model\n"
	piDialog = piRule + "\n Dangerous!\n Allow rm -rf?\n\n → Yes\n   No\n\n" +
		" ↑↓ navigate  enter select  escape/ctrl+c\n cancel\n\n"
	// The first start in a folder with .pi/skills: no footer yet.
	piTrust = piRule + "\n Trust project folder?\n /tmp/w\n\n This allows pi to load .pi settings and\n resources.\n\n" +
		" → Trust\n   Trust parent folder (/tmp)\n   Trust (this session only)\n   Do not trust\n   Do not trust (this session only)\n\n" +
		" ↑↓ navigate  enter select  escape/ctrl+c cancel\n\n" + piRule
	// ctx.ui.editor: a box of its own inside the dialog's rules.
	piEditor = piRule + "\n Edit the plan\n\n" + piRule + "one\ntwo\n" + piRule +
		"\n enter submit  shift+enter/ctrl+j newline\n escape/ctrl+c cancel  ctrl+g external editor\n\n"
	piModel = piRule + "\nOnly showing models from configured providers.\n\n>\n\n→ ✓ stub-model [stub] · default\n\n" +
		"  Model Name: stub-model\n\n  Enter to select · Ctrl+S to set as default · Escape/Ctrl+C to cancel\n"
	piSettings = piRule + "\n>\n\n→ Auto-compact                      true\n  Auto-resize images                true\n  (1/33)\n\n" +
		"  Automatically compact context when it gets too large\n\n  Type to search · enter/space to change · escape/ctrl+c to cancel\n"
)

func TestPiScreens(t *testing.T) {
	t.Parallel()
	const said = " do it\n\n Report done.\n\n"
	for _, c := range []struct {
		name, screen string
		want         State
	}{
		{"idle", said + piRule + "\n" + piFooter, Waiting},
		{"idle, a message typed", said + piRule + "do it\n" + piFooter, Waiting},
		{"idle at home", said + piRule + "\n" + piRule + "~ (main)\n0.0%/128k\n", Waiting},
		{"idle on Windows", said + piRule + "\n" + piRule + "C:\\w (main)\n0.0%/128k\n", Waiting},
		{"working", " do it\n\n── ⠇ Working ─────────────────────────────────\n\n" + piFooter, Working},
		{"working, a message typed", "── ⠇ Working ─────────\nmore\n" + piFooter, Working},
		{"retrying", "── ⠹ Retrying (1/3) in 2s... (escape to cancel) ──\n\n" + piFooter, Working},
		{"dialog", said + piDialog + piFooter, Question},
		{"dialog under a rule of the answer", said + piRule + piDialog + piFooter, Question},
		{"text dialog", said + piRule + "\n Name?\n\n>\n\n enter submit  escape/ctrl+c cancel\n\n" + piFooter, Question},
		{"trust at the start", piTrust, Question},
		{"the hint quoted in an answer", " ↑↓ navigate  enter select  escape\n" + piRule + "\n" + piFooter, Waiting},
		{"a spinner quoted in an answer", "── ⠇ Working ───\nlike this\n" + piRule + "\n" + piFooter, Waiting},
		{"idle in a Windows network folder", said + piRule + "\n" + piRule + "\\\\srv\\share\\w (main)\n0.0%/128k\n", Waiting},
		{"working, a completion list open", "── ⠇ Working ─────────\n/mo\n" + piRule + "→ model   Select model\n/tmp/w\n0.0%/128k\n", Working},
		{"dialog of several lines", said + piEditor + piFooter, Question},
		{"dialog of several lines, wide", said + piRule + "\n Edit the plan\n\n" + piRule + "one\ntwo\n" + piRule +
			"\n enter submit  shift+enter/ctrl+j newline  escape/ctrl+c cancel  ctrl+g\n external editor\n\n" + piFooter, Question},
		{"an extension's loader", said + piRule + "\n ⠙ Fetching things...\n\n escape/ctrl+c cancel\n\n" + piFooter, Working},
		{"/model", said + piModel + piFooter, Unknown}, // the user's own menus: the session keeps its state
		{"/settings", said + piSettings + piFooter, Unknown},
	} {
		if got := read(ForAgent("pi"), Tail(c.screen, 15)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestPiDialogOptions(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ screen, first, last string }{
		{piDialog + piFooter, "Yes", "No"},
		{piTrust, "Trust", "Do not trust (this session only)"},
	} {
		r := ForAgent("pi").Read(Observation{Text: c.screen, Lines: Tail(c.screen, 15), Progress: -1})
		n := len(r.Options)
		if n < 2 || r.Options[0].Label != c.first || !r.Options[0].Current || r.Options[n-1].Label != c.last {
			t.Errorf("options = %+v, want %s … %s", r.Options, c.first, c.last)
		}
	}
}

// Pi reports itself as "pi" (OSC 7501, captured 2026-12-24): one typed into a
// gg terminal gets its rules by that name.
func TestPiIsKnownByTheNameItReports(t *testing.T) {
	t.Parallel()
	if !ForApp("pi").Dedicated {
		t.Error("no rules for the app name pi")
	}
}
