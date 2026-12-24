package exttool

import (
	"encoding/json"
	"strings"
	"testing"
)

var hook = HookSpec{Exe: "/opt/my gg/gg", Dir: "/state/hooks"}

const convID = "5a7032d6-b45c-4341-8997-79b6f5d4102a"

// sessionTemplates is every catalog session row with <bin> filled in.
func sessionTemplates() (out []struct {
	Agent, Name, Command string
	OptIn                bool
}) {
	for _, tl := range Builtins() {
		for _, ct := range tl.Commands {
			if ct.Category == CatSession {
				out = append(out, struct {
					Agent, Name, Command string
					OptIn                bool
				}{tl.ID, ct.Name, strings.ReplaceAll(ct.Command, "<bin>", tl.Bins[0]), ct.OptIn})
			}
		}
	}
	return out
}

func TestInstrument(t *testing.T) {
	t.Parallel()
	want := map[string]string{
		"claude": `claude --settings '/state/hooks/claude-hooks.json'`,
		"junie":  `junie --config-location='/state/hooks/junie-hooks.json'`,
		"codex":  `codex -c 'notify=['\''/opt/my gg/gg'\'','\''__session-hook'\'','\''codex'\'']'`,
	}
	for _, st := range sessionTemplates() {
		out, files, ok := instrumentFor(st.Agent, st.Command, hook, "linux")
		prefix, hooked := want[st.Agent]
		if ok != hooked || AddsHook(st.Agent) != hooked {
			t.Errorf("%s: ok=%v", st.Name, ok)
			continue
		}
		if !ok {
			if out != st.Command {
				t.Errorf("%s changed: %q", st.Name, out)
			}
			continue
		}
		if rest := strings.TrimPrefix(st.Command, st.Agent); out != prefix+rest {
			t.Errorf("%s:\n got %q\nwant %q", st.Name, out, prefix+rest)
		}
		if st.Agent == "codex" {
			if len(files) != 0 {
				t.Errorf("codex wrote %v", files)
			}
			continue
		}
		var got struct {
			Hooks map[string][]struct {
				Hooks []struct {
					Type, Command string
					Timeout       int
				}
			}
		}
		if err := json.Unmarshal([]byte(files[st.Agent+"-hooks.json"]), &got); err != nil {
			t.Fatal(err)
		}
		for _, ev := range []string{"SessionStart", "UserPromptSubmit"} {
			if len(got.Hooks[ev]) != 1 || len(got.Hooks[ev][0].Hooks) != 1 {
				t.Fatalf("%s %s: %+v", st.Agent, ev, got)
			}
			h := got.Hooks[ev][0].Hooks[0]
			if h.Type != "command" || h.Timeout != 5 || h.Command != "'/opt/my gg/gg' __session-hook "+st.Agent {
				t.Errorf("%s %s: %+v", st.Agent, ev, h)
			}
		}
	}
}

func TestInstrumentLeavesUnknownShapesAlone(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]string{
		{"claude", "cd x && claude"}, {"claude", "env A=1 claude"}, {"claude", "my-wrapper"}, {"claude", ""},
		{"claude", "claude --settings x"}, {"claude", "claude --settings=x"}, {"junie", "junie --config-location=/my/cfg"}, {"junie", "junie --config-location /my/cfg"}, {"codex", `codex -c 'notify=["x"]'`},
		{"", "claude"}, {"kimi", "kimi"},
	} {
		if out, files, ok := instrumentFor(c[0], c[1], hook, "linux"); ok || out != c[1] || files != nil {
			t.Errorf("%q → %q %v", c[1], out, ok)
		}
	}
	if _, _, ok := instrumentFor("codex", "codex", HookSpec{Exe: "/it's/gg"}, "linux"); ok {
		t.Error("a quote in gg's path cannot go into the codex setting")
	}
}

func TestQuotedWindowsPath(t *testing.T) {
	t.Parallel()
	h := HookSpec{Exe: `C:\gg\gg.exe`, Dir: `C:\st`}
	out, files, ok := instrumentFor("claude", `"C:\Program Files\x\claude.exe" <prompt>`, h, "windows")
	if !ok || out != `"C:\Program Files\x\claude.exe" --settings "C:\st\claude-hooks.json" <prompt>` {
		t.Errorf("%q", out)
	}
	if !strings.Contains(files["claude-hooks.json"], `"command": "C:/gg/gg.exe __session-hook claude"`) {
		t.Errorf("%s", files["claude-hooks.json"])
	}
	if out, _, _ := instrumentFor("codex", `codex.exe`, h, "windows"); out != `codex.exe -c "notify=['C:\gg\gg.exe','__session-hook','codex']"` {
		t.Errorf("%q", out)
	}
}

// The agent may run the hook in Git Bash, cmd or PowerShell, and PowerShell
// takes a quoted path at the start of a line for a text.
func TestWindowsHookExe(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ exe, short, want string }{
		{`T:\others\gigagit\gg.exe`, "", `T:/others/gigagit/gg.exe`},
		{`C:\Users\Zoë\go-bin\gg.exe`, "", `C:/Users/Zoë/go-bin/gg.exe`},
		{`C:\Program Files\gg\gg.exe`, `C:\PROGRA~1\gg\gg.exe`, `C:/PROGRA~1/gg/gg.exe`},
		{`D:\a dir\gg.exe`, `D:\a dir\gg.exe`, `"D:/a dir/gg.exe"`}, // no short names on this volume
		{`C:\a&b\gg.exe`, "", `"C:/a&b/gg.exe"`},
		{`C:\a$b\gg.exe`, "", `"C:/a$b/gg.exe"`},
	} {
		if got := windowsHookExe(HookSpec{Exe: c.exe, Short: c.short}); got != c.want {
			t.Errorf("%s (short %s): got %s, want %s", c.exe, c.short, got, c.want)
		}
	}
}

func TestResume(t *testing.T) {
	t.Parallel()
	want := map[string]string{
		"Claude": "claude --resume " + convID, "Claude (yolo)": "claude --resume " + convID + " --dangerously-skip-permissions",
		"Junie": "junie --resume --session-id=" + convID, "Junie (yolo)": "junie --resume --session-id=" + convID + " --brave",
		"Pi":    "pi --session " + convID,
		"Codex": "codex -C . resume " + convID, "Codex (yolo)": "codex --dangerously-bypass-approvals-and-sandbox -C . resume " + convID,
	}
	for _, st := range sessionTemplates() {
		out, ok := Resume(st.Agent, st.Command, convID)
		if w, can := want[st.Name]; ok != can || (can && out != w) {
			t.Errorf("%s: %v\n got %q\nwant %q", st.Name, ok, out, w)
		}
	}
}

func TestResumeKeepsFlagsAndRefusesDoubt(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ agent, in, want string }{
		{"claude", "claude --model opus <prompt>", "claude --resume " + convID + " --model opus"},
		{"codex", "codex <prompt> -m x", "codex -C . resume " + convID + " -m x"},
		{"codex", "codex -m x", "codex -m x -C . resume " + convID},
		{"codex", "codex | tee log", ""},
		{"codex", `codex "<prompt>"`, "codex -C . resume " + convID},
		{"codex", `codex -m x '<prompt>'`, "codex -m x -C . resume " + convID},
		{"claude", `claude "<prompt:--prompt>"`, "claude --resume " + convID},
		{"codex", `codex "fix this: <prompt>"`, ""}, {"codex", "codex --task=<prompt>", ""}, // a subcommand cannot stand there
		{"codex", `codex "a\" <prompt>"`, ""}, {"codex", `codex 'a\' <prompt>`, "codex 'a\\' -C . resume " + convID},
		{"pi", "pi --model x <prompt>", "pi --session " + convID + " --model x"},
		{"pi", "pi --session y", ""}, {"pi", "pi --fork y", ""}, {"pi", "pi --no-session", ""}, {"pi", "pi -c", ""}, {"pi", "pi --session-dir /s <prompt>", "pi --session " + convID + " --session-dir /s"},
		{"claude", "claude --continue", ""}, {"claude", "claude -r x", ""},
		{"claude", "cd x && claude", ""},
	} {
		got, ok := Resume(c.agent, c.in, convID)
		if ok != (c.want != "") || (ok && got != c.want) {
			t.Errorf("%q → %q %v", c.in, got, ok)
		}
	}
}

func TestYoloFlagsMatchCatalog(t *testing.T) {
	t.Parallel()
	for _, st := range sessionTemplates() {
		if HasYolo(st.Agent, st.Command) != st.OptIn {
			t.Errorf("%s: HasYolo=%v, the catalog says OptIn=%v", st.Name, !st.OptIn, st.OptIn)
		}
	}
	if HasYolo("claude", "claude --dangerously-skip-permissions-not") || HasYolo("", "x --yolo") {
		t.Error("matched part of a word, or an unknown agent")
	}
	if !HasYoloArgs("codex", []string{"codex", "--yolo"}) || HasYoloArgs("claude", []string{"claude", "explain --dangerously-skip-permissions"}) {
		t.Error("arguments")
	}
	if !HasYoloArgs("claude", []string{"claude", "--permission-mode", "bypassPermissions"}) {
		t.Error("claude's long spelling")
	}
}

func TestSetYoloRoundTrip(t *testing.T) {
	t.Parallel()
	byName := map[string]string{}
	for _, st := range sessionTemplates() {
		byName[st.Name] = st.Command
	}
	for _, st := range sessionTemplates() {
		if st.OptIn {
			continue
		}
		if _, has := byName[st.Name+" (yolo)"]; !has { // an agent without approvals
			if got := SetYolo(st.Agent, st.Command, true); got != st.Command {
				t.Errorf("%s has no yolo mode, yet: %q", st.Name, got)
			}
			continue
		}
		on := SetYolo(st.Agent, st.Command, true)
		if on != byName[st.Name+" (yolo)"] {
			t.Errorf("%s on: %q", st.Name, on)
		}
		if again := SetYolo(st.Agent, on, true); again != on {
			t.Errorf("%s twice: %q", st.Name, again)
		}
		if off := SetYolo(st.Agent, on, false); off != st.Command {
			t.Errorf("%s off: %q", st.Name, off)
		}
	}
	if got := SetYolo("claude", "claude --permission-mode bypassPermissions --model x", false); got != "claude --model x" {
		t.Errorf("%q", got)
	}
}

func TestPlainCommand(t *testing.T) {
	t.Parallel()
	if got := PlainCommand("claude"); got != "claude <prompt>" {
		t.Errorf("%q", got)
	}
	if ResumesElsewhere("junie") || !ResumesElsewhere("codex") || !ResumesElsewhere("claude") {
		t.Error("ResumesElsewhere")
	}
}

func TestSwitchesYolo(t *testing.T) {
	t.Parallel()
	if SwitchesYolo("pi") || !SwitchesYolo("claude") {
		t.Error("Pi has no yolo mode, Claude has")
	}
	if !AddsHook("claude") || AddsHook("pi") || AddsHook("kimi") {
		t.Error("only Claude, Junie and Codex get a hook")
	}
}
