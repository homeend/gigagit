package exttool

import (
	"encoding/json"
	"path"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// How gg follows and reopens an agent's conversations (spec
// 2026-12-23-agent-session-history). Everything works on the user's command
// text and refuses (ok=false) any shape it does not understand: the caller
// then runs the command as it is.

// HookSpec is what a hook needs: gg's own absolute path, the directory its
// generated hook files live in and, on Windows, the short (8.3) spelling of
// Exe ("" = none).
type HookSpec struct{ Exe, Dir, Short string }

type agentHistory struct {
	yolo      []string // spellings of the skip-approvals flag; the first is the one gg writes
	resumable bool
	reports   bool // names its conversation to the terminal itself (OSC 7577): no hook
	elsewhere bool // resumes in another folder than its own
}

var histories = map[string]agentHistory{
	"claude":      {yolo: []string{"--dangerously-skip-permissions", "--permission-mode bypassPermissions", "--permission-mode=bypassPermissions"}, resumable: true, elsewhere: true},
	"junie":       {yolo: []string{"--brave"}, resumable: true}, // refuses once its folder is gone
	"codex":       {yolo: []string{"--dangerously-bypass-approvals-and-sandbox", "--yolo"}, resumable: true, elsewhere: true},
	"antigravity": {yolo: []string{"--dangerously-skip-permissions"}},
	"kimi":        {yolo: []string{"--yolo", "-y"}},
	"pi":          {resumable: true, reports: true, elsewhere: true}, // asks there whether to fork; never asks before a command, so no yolo mode
}

// AddsHook reports an agent gg follows by a hook it adds to the command.
func AddsHook(agentID string) bool {
	h := histories[agentID]
	return h.resumable && !h.reports
}

// SwitchesYolo reports an agent that runs in two modes, with and without its
// own approvals.
func SwitchesYolo(agentID string) bool { return len(histories[agentID].yolo) > 0 }

// CanResume reports an agent whose conversation ids gg can learn.
func CanResume(agentID string) bool { return histories[agentID].resumable }

// ResumesElsewhere reports an agent that reopens a conversation in another
// folder than the one it was held in.
func ResumesElsewhere(agentID string) bool { return histories[agentID].elsewhere }

func flagRe(flag string) *regexp.Regexp {
	return regexp.MustCompile(`(\s+)` + strings.ReplaceAll(regexp.QuoteMeta(flag), " ", `\s+`) + `(\s|$)`)
}

func hasFlag(command string, flags ...string) bool {
	return slices.ContainsFunc(flags, func(f string) bool { return flagRe(f).MatchString(command) })
}

// HasYolo reports a command that skips the agent's own approvals.
func HasYolo(agentID, command string) bool { return hasFlag(command, histories[agentID].yolo...) }

// HasYoloArgs is HasYolo over a running program's arguments.
func HasYoloArgs(agentID string, args []string) bool {
	for _, f := range histories[agentID].yolo {
		words := strings.Fields(f)
		for i := 1; i+len(words) <= len(args); i++ {
			if slices.Equal(args[i:i+len(words)], words) {
				return true
			}
		}
	}
	return false
}

// SetYolo is the command in the asked mode: the flag added after the
// program, or every spelling of it removed. An agent without such a flag (Pi
// never asks) keeps its command.
func SetYolo(agentID, command string, on bool) string {
	if HasYolo(agentID, command) == on || !SwitchesYolo(agentID) {
		return command
	}
	if on {
		out, _ := afterProgram(agentID, command, histories[agentID].yolo[0])
		return out
	}
	for _, f := range histories[agentID].yolo {
		command = flagRe(f).ReplaceAllString(command, "$2")
	}
	return command
}

// afterProgram inserts arg behind the program word, which must be the
// agent's own binary; ok=false leaves the command as it is.
func afterProgram(agentID, command, arg string) (string, bool) {
	lead := len(command) - len(strings.TrimLeft(command, " \t"))
	rest := command[lead:]
	end, prog := strings.IndexAny(rest, " \t\r\n"), ""
	if strings.HasPrefix(rest, `"`) {
		q := strings.Index(rest[1:], `"`)
		if q < 0 {
			return command, false
		}
		end, prog = q+2, rest[1:q+1]
	} else {
		if end < 0 {
			end = len(rest)
		}
		prog = rest[:end]
	}
	base := strings.TrimSuffix(strings.ToLower(path.Base(strings.ReplaceAll(prog, `\`, "/"))), ".exe")
	for _, tl := range Builtins() {
		if tl.ID == agentID && slices.Contains(tl.Bins, base) {
			return command[:lead+end] + " " + arg + command[lead+end:], true
		}
	}
	return command, false
}

// Instrument adds the argument that makes the agent report its conversations
// to `gg __session-hook`. files are the hook files it needs in h.Dir, by
// name. ok=false returns the command unchanged.
func Instrument(agentID, command string, h HookSpec) (out string, files map[string]string, ok bool) {
	return instrumentFor(agentID, command, h, runtime.GOOS)
}

func instrumentFor(agentID, command string, h HookSpec, goos string) (string, map[string]string, bool) {
	quote := func(s string) string {
		if goos == "windows" {
			return `"` + s + `"`
		}
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	sep := "/"
	if goos == "windows" {
		sep = `\`
	}
	file := agentID + "-hooks.json"
	arg := ""
	switch agentID {
	case "claude":
		if strings.Contains(command, "--settings") {
			return command, nil, false // claude takes one
		}
		arg = "--settings " + quote(h.Dir+sep+file)
	case "junie":
		if strings.Contains(command, "--config-location") {
			return command, nil, false // the user's own settings
		}
		arg = "--config-location=" + quote(h.Dir+sep+file)
	case "codex":
		if strings.Contains(command, "notify") || strings.Contains(h.Exe, "'") {
			return command, nil, false
		}
		out, ok := afterProgram(agentID, command, "-c "+quote("notify=['"+h.Exe+"','__session-hook','codex']"))
		return out, nil, ok
	default:
		return command, nil, false
	}
	out, ok := afterProgram(agentID, command, arg)
	if !ok {
		return command, nil, false
	}
	exe := quote(h.Exe)
	if goos == "windows" {
		exe = windowsHookExe(h)
	}
	type cmd struct {
		Type    string `json:"type"`
		Command string `json:"command"`
		Timeout int    `json:"timeout"`
	}
	entry := []map[string][]cmd{{"hooks": {{Type: "command", Command: exe + " __session-hook " + agentID, Timeout: 5}}}}
	data, err := json.MarshalIndent(map[string]any{"hooks": map[string]any{"SessionStart": entry, "UserPromptSubmit": entry}}, "", "  ")
	if err != nil {
		return command, nil, false
	}
	return out, map[string]string{file: string(data) + "\n"}, true
}

// bareExe is a Windows path every shell reads as one word without quotes.
var bareExe = regexp.MustCompile(`^[\pL\pN_.:/~-]+$`)

// windowsHookExe is gg's path as the first word of a hook line. The agent
// picks the shell: Claude takes Git Bash, or PowerShell where it finds none.
// Backslashes break in the first, and in the second a quoted path is a text
// and not a program, so the path goes bare — the short spelling when the long
// one holds a space. Only a path with no bare spelling is quoted (Git Bash
// and cmd run that, PowerShell does not).
func windowsHookExe(h HookSpec) string {
	long := strings.ReplaceAll(h.Exe, `\`, "/")
	for _, p := range []string{long, strings.ReplaceAll(h.Short, `\`, "/")} {
		if bareExe.MatchString(p) {
			return p
		}
	}
	return `"` + long + `"`
}

// promptSlot is the prompt's place, with the quotes a hand-edited command may
// have around it.
var promptSlot = regexp.MustCompile(`\s*(?:"<prompt(?::[^<>]*)?>"|'<prompt(?::[^<>]*)?>'|<prompt(?::[^<>]*)?>)`)

// wordStart reports that a new shell word can begin at i: behind a blank and
// outside quotes. loc[0] of a promptSlot match stands before its blanks.
func wordStart(command string, i int) bool {
	var quote, last rune
	for _, r := range command[:i] {
		escaped := last == '\\' && quote != '\''
		last = r
		switch {
		case escaped && r == '"': // part of the word
		case quote == 0 && (r == '"' || r == '\''):
			quote = r
		case r == quote:
			quote = 0
		}
	}
	return quote == 0 && strings.ContainsAny(command[i:i+1], " \t\r\n")
}

// Resume turns a session command into the one that reopens conversation id:
// no prompt, the user's other flags kept. The caller has validated id.
func Resume(agentID, command, id string) (string, bool) {
	if !CanResume(agentID) || hasFlag(command, "--continue", "-c", "--resume", "-r", "resume", "--session-id") && agentID != "codex" {
		return command, false
	}
	if agentID == "pi" && hasFlag(command, "--session", "--fork", "--no-session") {
		return command, false // another conversation, or none
	}
	bare := promptSlot.ReplaceAllString(command, "")
	switch agentID {
	case "claude":
		return afterProgram(agentID, bare, "--resume "+id)
	case "junie":
		return afterProgram(agentID, bare, "--resume --session-id="+id)
	case "pi": // --session-id would start an empty one where it is gone
		return afterProgram(agentID, bare, "--session "+id)
	}
	// codex: a subcommand, so where the prompt stood, or at the end of a
	// plain line. It goes back to the folder it was last used in unless told.
	if _, ok := afterProgram(agentID, command, ""); !ok || hasFlag(command, "resume", "fork", "exec") {
		return command, false
	}
	const sub = " -C . resume "
	if loc := promptSlot.FindStringIndex(command); loc != nil {
		if !wordStart(command, loc[0]) {
			return command, false // inside another argument
		}
		return bare[:loc[0]] + sub + id + bare[loc[0]:], true
	}
	if strings.ContainsAny(command, "|&;<>\n") {
		return command, false
	}
	return strings.TrimRight(command, " \t") + sub + id, true
}

// PlainCommand is the catalog's own session command for an agent, without
// the yolo flag ("" = none).
func PlainCommand(agentID string) string {
	for _, tl := range Builtins() {
		if tl.ID != agentID {
			continue
		}
		for _, ct := range tl.Commands {
			if ct.Category == CatSession && !ct.OptIn {
				return strings.ReplaceAll(ct.Command, "<bin>", tl.Bins[0])
			}
		}
	}
	return ""
}
