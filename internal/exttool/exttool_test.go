package exttool

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/template"
)

// fakeLook simulates exec.LookPath over a fixed set of installed binaries.
func fakeLook(installed map[string]string) func(string) (string, error) {
	return func(name string) (string, error) {
		if p, ok := installed[name]; ok {
			return p, nil
		}
		return "", errors.New("not found")
	}
}

// fakeStat simulates os.Stat over a fixed set of existing paths.
func fakeStat(existing map[string]bool) func(string) (os.FileInfo, error) {
	return func(path string) (os.FileInfo, error) {
		if existing[path] {
			return nil, nil // callers only check the error
		}
		return nil, os.ErrNotExist
	}
}

func TestDetectFindsBinsOnPath(t *testing.T) {
	dets := Detect(fakeLook(map[string]string{"claude": "/usr/bin/claude", "meld": "/usr/bin/meld"}), fakeStat(nil), "")
	got := map[string]string{}
	for _, d := range dets {
		got[d.Tool.ID] = d.Bin
	}
	if got["claude"] != "claude" {
		t.Errorf("claude Bin = %q, want bare name %q (PATH hit)", got["claude"], "claude")
	}
	if got["meld"] != "meld" {
		t.Errorf("meld Bin = %q, want %q", got["meld"], "meld")
	}
	if _, ok := got["junie"]; ok {
		t.Errorf("junie detected but not installed")
	}
}

func TestDetectExtraProbeYieldsAbsolutePath(t *testing.T) {
	// Meld's Windows install dir is off PATH; an ExtraProbes hit must return
	// the absolute path so the generated command can run it.
	var meld Tool
	for _, tl := range Builtins() {
		if tl.ID == "meld" {
			meld = tl
		}
	}
	if len(meld.ExtraProbes) == 0 {
		t.Fatal("meld has no ExtraProbes; expected the Windows install path")
	}
	probe := meld.ExtraProbes[0]
	dets := Detect(fakeLook(nil), fakeStat(map[string]bool{probe: true}), "")
	if len(dets) != 1 || dets[0].Tool.ID != "meld" || dets[0].Bin != probe {
		t.Fatalf("dets = %+v, want one meld detection with Bin=%q", dets, probe)
	}
}

func TestDetectTildeProbeExpandsAgainstHome(t *testing.T) {
	tool := Tool{ID: "fake", Label: "Fake", Bins: []string{"fakebin"},
		ExtraProbes: []string{"~/.fake/bin/fake"},
		Commands:    []CommandTemplate{{Category: CatConflict, Name: "Fake", Mode: ModeTerminal, Command: "<bin>"}}}

	// ~/ probe expands against home; the expanded absolute path is the Bin.
	want := filepath.Join("/home/u", ".fake", "bin", "fake")
	dets := detectIn([]Tool{tool}, fakeLook(nil), fakeStat(map[string]bool{want: true}), "/home/u")
	if len(dets) != 1 || dets[0].Bin != want {
		t.Fatalf("dets = %+v, want one detection with Bin=%q", dets, want)
	}

	// Empty home skips ~/ probes entirely (hermeticity — tests must never
	// resolve against the developer's real home).
	dets = detectIn([]Tool{tool}, fakeLook(nil), fakeStat(map[string]bool{want: true}), "")
	if len(dets) != 0 {
		t.Fatalf("empty home must skip ~/ probes, got %+v", dets)
	}

	// A PATH hit still wins over the probe and keeps the bare name.
	dets = detectIn([]Tool{tool}, fakeLook(map[string]string{"fakebin": "/usr/bin/fakebin"}), fakeStat(nil), "/home/u")
	if len(dets) != 1 || dets[0].Bin != "fakebin" {
		t.Fatalf("PATH hit must win with bare name, got %+v", dets)
	}
}

func TestBuiltinsCatalogInvariants(t *testing.T) {
	seen := map[string]bool{}
	for _, tl := range Builtins() {
		if tl.ID == "" || tl.Label == "" || len(tl.Bins) == 0 {
			t.Errorf("tool %+v: ID/Label/Bins must be set", tl)
		}
		for _, ct := range tl.Commands {
			switch ct.Category {
			case CatConflict, CatConflictComplete, CatCommitMessage, CatReview, CatSession:
			default:
				t.Errorf("%s/%s: bad category %q", tl.ID, ct.Name, ct.Category)
			}
			switch ct.Mode {
			case ModeTerminal, ModeCapture, ModeSession, ModeInteractive:
			default:
				t.Errorf("%s/%s: bad mode %q", tl.ID, ct.Name, ct.Mode)
			}
			if (ct.Category == CatSession) != (ct.Mode == ModeSession) {
				t.Errorf("%s/%s: the session category and mode go together", tl.ID, ct.Name)
			}
			switch ct.WhenOp {
			case "", "merge", "rebase", "cherry-pick", "revert":
			default:
				t.Errorf("%s/%s: bad when_op %q", tl.ID, ct.Name, ct.WhenOp)
			}
			if ct.PerFile && ct.Category != CatConflict {
				t.Errorf("%s/%s: per_file outside conflict", tl.ID, ct.Name)
			}
			if !strings.Contains(ct.Command, "<bin>") {
				t.Errorf("%s/%s: command must start from <bin>", tl.ID, ct.Name)
			}
			// Injection posture: a default must never substitute a raw prose
			// value into shell text — only <bin>/<env:...>/path/enum tokens.
			for _, badTok := range []string{"<op>", "<source>", "<target>", "<conflicted-files>"} {
				if strings.Contains(ct.Command, badTok) {
					t.Errorf("%s/%s: raw prose token %s in a default command", tl.ID, ct.Name, badTok)
				}
			}
			key := string(ct.Category) + "\x00" + ct.Name
			if seen[key] {
				t.Errorf("duplicate (category,name): %s/%s", ct.Category, ct.Name)
			}
			seen[key] = true
		}
	}
}

// findTemplate returns the catalog template with the given (category, name),
// failing the test when it is missing.
func findTemplate(t *testing.T, cat Category, name string) CommandTemplate {
	t.Helper()
	for _, tl := range Builtins() {
		for _, ct := range tl.Commands {
			if ct.Category == cat && ct.Name == name {
				return ct
			}
		}
	}
	t.Fatalf("template %s/%s not in catalog", cat, name)
	return CommandTemplate{}
}

// TestClaudeYoloTemplate pins the opt-in yolo variant's contract: OptIn set,
// --dangerously-skip-permissions present, NO allow/disallow flags (bypass
// mode skips permission evaluation entirely, listing them would be dead
// weight), and — the argv-order live bug — the double-quoted prompt as the
// FIRST argument after <bin>, before any flag.
func TestClaudeYoloTemplate(t *testing.T) {
	ct := findTemplate(t, CatConflict, "Claude (yolo)")
	if !ct.OptIn {
		t.Error("Claude (yolo) must be OptIn (wizard-unchecked by default)")
	}
	if ct.Mode != ModeTerminal {
		t.Errorf("mode = %q, want %q", ct.Mode, ModeTerminal)
	}
	if !strings.Contains(ct.Command, "--dangerously-skip-permissions") {
		t.Error("yolo command must carry --dangerously-skip-permissions")
	}
	for _, flag := range []string{"--allowedTools", "--disallowedTools", "--permission-mode"} {
		if strings.Contains(ct.Command, flag) {
			t.Errorf("yolo command must not carry %s (bypass mode ignores permission rules)", flag)
		}
	}
	// The prompt (a double-quoted string opening right after <bin>) precedes
	// every flag — a flag before the prompt would eat it (the variadic-flag
	// live bug documented on claudeConflictCommand).
	if !strings.HasPrefix(ct.Command, `<bin> "`) {
		t.Errorf("prompt must be the first argument after <bin>: %q", ct.Command)
	}
	if strings.Index(ct.Command, "--dangerously-skip-permissions") < strings.Index(ct.Command, `"A git`) {
		t.Errorf("flag precedes the prompt: %q", ct.Command)
	}
	// The prompt keeps its do-NOT-commit clause as guidance.
	if !strings.Contains(ct.Command, "Do NOT run git commit") {
		t.Error("yolo prompt must keep the do-NOT-commit guidance clause")
	}
	// Both Claude templates share the exact same prompt text.
	base := findTemplate(t, CatConflict, "Claude")
	if !strings.HasPrefix(base.Command, `<bin> `+claudeConflictPrompt) || !strings.HasPrefix(ct.Command, `<bin> `+claudeConflictPrompt) {
		t.Error("Claude and Claude (yolo) must share claudeConflictPrompt verbatim")
	}
	// The generated command validates on both OS renderings (also covered by
	// the blanket TestBuiltinTemplateTokensValidate; asserted here so this
	// test pins the yolo contract end to end on its own).
	for _, goos := range []string{"linux", "windows"} {
		gen := GenerateCommandFor(ct, "claude", goos)
		if err := template.ValidateCommandTokens(gen, ct.PerFile); err != nil {
			t.Errorf("GenerateCommandFor(%s): %v", goos, err)
		}
	}
}

// TestJunieYoloTemplates pins the Junie opt-in variant: --brave appended to
// the same --prompt invocation, no when_op filter (Junie has no --merge/
// --rebase to gate on real installs — see Builtins' doc comment).
// (--brave verified against a live Junie CLI on 2026-07-05: "Turns on Brave
// Mode (interactive only)" — gg's terminal handover IS Junie's interactive
// mode.)
func TestJunieYoloTemplates(t *testing.T) {
	ct := findTemplate(t, CatConflict, "Junie (yolo)")
	if !ct.OptIn {
		t.Error("Junie (yolo) must be OptIn (wizard-unchecked by default)")
	}
	if ct.WhenOp != "" {
		t.Errorf("Junie (yolo) WhenOp = %q, want \"\" (any paused op)", ct.WhenOp)
	}
	if !strings.HasSuffix(ct.Command, " --brave") {
		t.Errorf("Junie (yolo) Command = %q, want it to end with --brave", ct.Command)
	}
	base := findTemplate(t, CatConflict, "Junie")
	if want := base.Command + " --brave"; ct.Command != want {
		t.Errorf("Junie (yolo) Command = %q, want %q", ct.Command, want)
	}
	if !strings.Contains(ct.Command, "--prompt") {
		t.Errorf("Junie (yolo) Command = %q, want it to use --prompt", ct.Command)
	}
}

// TestOptInMarksExactlyThePermissionBypassVariants: OptIn's meaning is "this
// template bypasses the agent's own permission prompts" — the wizard shows
// such rows unchecked. That is exactly the set of templates carrying a
// bypass flag: --dangerously-* (claude, codex, antigravity), --yolo (kimi),
// --brave (junie). Name-based "(yolo)" matching stopped being the rule when
// antigravity's capture lanes (which NEED the bypass to work headless at
// all) joined as OptIn rows without the suffix.
func TestOptInMarksExactlyThePermissionBypassVariants(t *testing.T) {
	bypass := func(cmd string) bool {
		return strings.Contains(cmd, "--dangerously-") ||
			strings.Contains(cmd, "--yolo") ||
			strings.Contains(cmd, "--brave")
	}
	for _, tl := range Builtins() {
		for _, ct := range tl.Commands {
			if want := bypass(ct.Command); ct.OptIn != want {
				t.Errorf("%s/%s: OptIn = %v, want %v (OptIn ⇔ a permission-bypass flag)", tl.ID, ct.Name, ct.OptIn, want)
			}
			if strings.Contains(ct.Name, "(yolo)") && !ct.OptIn {
				t.Errorf("%s/%s: a (yolo)-named variant must be OptIn", tl.ID, ct.Name)
			}
		}
	}
}

func TestGenerateCommand(t *testing.T) {
	ct := CommandTemplate{Command: "<bin> --auto-merge <local>"}
	if got := GenerateCommand(ct, "meld"); got != "meld --auto-merge <local>" {
		t.Errorf("bare bin: got %q", got)
	}
	if got := GenerateCommand(ct, `C:\Program Files\Meld\Meld.exe`); got != `"C:\Program Files\Meld\Meld.exe" --auto-merge <local>` {
		t.Errorf("spaced bin must be double-quoted: got %q", got)
	}
}

func TestGenerateCommandForEnvToken(t *testing.T) {
	ct := CommandTemplate{Command: "<bin> --merge <env:GG_SOURCE>"}
	if got := GenerateCommandFor(ct, "junie", "linux"); got != `junie --merge ${GG_SOURCE}` {
		t.Errorf("linux: got %q", got)
	}
	if got := GenerateCommandFor(ct, "junie", "windows"); got != `junie --merge %GG_SOURCE%` {
		t.Errorf("windows: got %q", got)
	}
	// <bin> substitution still happens alongside <env:...> rendering.
	if got := GenerateCommandFor(ct, "junie", "darwin"); got != `junie --merge ${GG_SOURCE}` {
		t.Errorf("non-windows treated as POSIX: got %q", got)
	}
}

// TestGenerateCommandForEnvTokenNestsInDoubleQuotedPrompt is the hardening
// regression: ${NAME} must survive as ONE word inside a template's own
// double-quoted prompt string, even when the underlying value contains a
// space — the reason the spec mandates ${NAME} over "$NAME" (which would
// close the prompt's quote early and re-open a second one, splitting the
// value into two argv words at the space).
func TestGenerateCommandForEnvTokenNestsInDoubleQuotedPrompt(t *testing.T) {
	ct := CommandTemplate{Command: `<bin> "Read the file at <env:GG_CONTEXT_FILE> and summarize it."`}
	got := GenerateCommandFor(ct, "claude", "linux")
	want := `claude "Read the file at ${GG_CONTEXT_FILE} and summarize it."`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestBuiltinsCommitMessageTemplates pins the stage-2 commit_message catalog
// rows (Claude, Junie): capture mode, no yolo variant, and the argv-order
// contract that bit Stage 1 — the prompt is the first argument after <bin>
// (here after `<bin> -p`), with Claude's variadic --allowedTools coming LAST.
func TestBuiltinsCommitMessageTemplates(t *testing.T) {
	var claude, junie *CommandTemplate
	for _, tl := range Builtins() {
		for i := range tl.Commands {
			c := &tl.Commands[i]
			if c.Category != CatCommitMessage || c.Mode == ModeInteractive {
				continue // interactive rows are the task path's (plan 2), not the headless lane
			}
			if c.Mode != ModeCapture {
				t.Fatalf("%s: commit_message must be capture", c.Name)
			}
			switch tl.ID {
			case "claude":
				claude = c
			case "junie":
				junie = c
			}
		}
	}
	if claude == nil || junie == nil {
		t.Fatal("want claude + junie commit_message templates")
	}

	// Prompt is the FIRST arg after <bin> (-p/--task); env tokens render per-OS.
	gen := GenerateCommandFor(*claude, "claude", "linux")
	if !strings.HasPrefix(gen, `claude -p "`) {
		t.Fatalf("claude prompt not first: %q", gen)
	}
	if !strings.Contains(gen, "${GG_CONTEXT_FILE}") || !strings.Contains(gen, "${GG_STAGED_DIFF}") {
		t.Fatalf("claude missing env refs: %q", gen)
	}
	// Variadic --allowedTools must come AFTER the prompt.
	if strings.Index(gen, "--allowedTools") < strings.Index(gen, `"`) {
		t.Fatal("allowedTools before prompt")
	}

	// Junie is a task-agent: it returns the message by WRITING it to
	// $GG_MESSAGE_FILE (the engine reads that file and prefers it over stdout),
	// not by printing it, so its template must reference GG_MESSAGE_FILE. The
	// prompt is the first arg after `--task`, with the input context files too.
	gj := GenerateCommandFor(*junie, "junie", "linux")
	if !strings.HasPrefix(gj, `junie --task "`) {
		t.Fatalf("junie prompt not first after --task: %q", gj)
	}
	if !strings.Contains(gj, "${GG_MESSAGE_FILE}") {
		t.Fatalf("junie commit template must write to GG_MESSAGE_FILE: %q", gj)
	}
	if !strings.Contains(gj, "${GG_CONTEXT_FILE}") || !strings.Contains(gj, "${GG_STAGED_DIFF}") {
		t.Fatalf("junie missing input env refs: %q", gj)
	}
}

func TestBuiltinsReviewTemplates(t *testing.T) {
	var claude, junie *CommandTemplate
	for _, tl := range Builtins() {
		for i := range tl.Commands {
			c := &tl.Commands[i]
			if c.Category != CatReview || c.Mode == ModeInteractive {
				continue // interactive rows are the task path's (plan 2), not the headless lane
			}
			if c.Mode != ModeCapture {
				t.Fatalf("%s: review must be capture (verified 2026-07-07)", c.Name)
			}
			switch tl.ID {
			case "claude":
				claude = c
			case "junie":
				junie = c
			}
		}
	}
	if claude == nil || junie == nil {
		t.Fatal("want claude + junie review templates")
	}
	gc := GenerateCommandFor(*claude, "claude", "linux")
	if !strings.HasPrefix(gc, `claude -p "`) || !strings.Contains(gc, "range <range>") || !strings.Contains(gc, `"Write"`) {
		t.Fatalf("claude review must take the review-document prompt over <range> and may Write: %q", gc)
	}
	gj := GenerateCommandFor(*junie, "junie", "linux")
	if !strings.Contains(gj, "${GG_MESSAGE_FILE}") || !strings.Contains(gj, "${GG_REVIEW_DIFF}") {
		t.Fatalf("junie review must write GG_MESSAGE_FILE and read GG_REVIEW_DIFF: %q", gj)
	}
	if !strings.HasPrefix(gj, `junie --task "`) {
		t.Fatalf("junie prompt must be first after --task: %q", gj)
	}
}

// TestKimiTemplates pins the Kimi Code catalog rows (verified against a live
// kimi 0.27.0 on 2026-07-20): commit_message and review are capture-mode
// `-p` runs that return through $GG_MESSAGE_FILE (print-mode stdout is a
// report, never the answer); the conflict row is the same `-p` shape in the
// background capture lane — `kimi -p` draws no terminal UI until its final
// response, so a handover would leave the user staring at a dead screen.
// kimi rejects `-y`/`--auto` with `-p`, and print mode approves the edits
// itself (live probe: resolved a real paused merge, edit + `git add`, exit 0).
func TestKimiTemplates(t *testing.T) {
	cm := findTemplate(t, CatCommitMessage, "Kimi")
	gc := GenerateCommandFor(cm, "kimi", "linux")
	if !strings.HasPrefix(gc, `kimi -p "`) {
		t.Fatalf("kimi commit prompt not first after -p: %q", gc)
	}
	for _, ref := range []string{"${GG_MESSAGE_FILE}", "${GG_CONTEXT_FILE}", "${GG_STAGED_DIFF}"} {
		if !strings.Contains(gc, ref) {
			t.Fatalf("kimi commit template missing %s: %q", ref, gc)
		}
	}

	rv := findTemplate(t, CatReview, "Kimi")
	gr := GenerateCommandFor(rv, "kimi", "linux")
	if !strings.Contains(gr, "${GG_MESSAGE_FILE}") || !strings.Contains(gr, "${GG_REVIEW_DIFF}") {
		t.Fatalf("kimi review must write GG_MESSAGE_FILE and read GG_REVIEW_DIFF: %q", gr)
	}
	if !strings.Contains(gr, "<range>") {
		t.Fatalf("kimi review must carry the <range> token: %q", gr)
	}

	cf := findTemplate(t, CatConflict, "Kimi")
	if cf.OptIn || cf.Mode != ModeCapture {
		t.Fatalf("kimi conflict must be a plain background-capture entry (no yolo variant exists): %+v", cf)
	}
	if !strings.HasPrefix(cf.Command, `<bin> -p "`) {
		t.Fatalf("kimi conflict command = %q, want `<bin> -p \"…\"", cf.Command)
	}
	if !strings.Contains(cf.Command, "Do NOT run git commit") {
		t.Fatal("kimi conflict prompt must keep the sequencer-boundary clause")
	}
	for _, goos := range []string{"linux", "windows"} {
		for _, ct := range []CommandTemplate{cm, rv, cf} {
			gen := GenerateCommandFor(ct, "kimi", goos)
			if err := template.ValidateCommandTokens(gen, ct.PerFile); err != nil {
				t.Errorf("GenerateCommandFor(%s) %s: %v", goos, ct.Name, err)
			}
		}
	}
}

// TestPiTemplates pins the rows probed against pi 1.11.0 (2026-12-24): -p for
// the headless ones, a plain message for those that stay open, no yolo variant
// (Pi has no approvals), no `--` (an appended --model would become a message),
// and one-shot commit/review runs that leave no conversation behind.
func TestPiTemplates(t *testing.T) {
	want := map[string]string{ // "category/name" → what stands before the prompt
		"conflict/Pi":            `<bin> "`,
		"conflict/Pi (headless)": `<bin> -p "`,
		"conflict_complete/Pi — resolve & complete":            `<bin> "`,
		"conflict_complete/Pi — resolve & complete (headless)": `<bin> -p "`,
		"commit_message/Pi":               `<bin> --no-session -p "`,
		"review/Pi":                       `<bin> --no-session -p "`,
		"commit_message/Pi (interactive)": `<bin> "`,
		"review/Pi (interactive)":         `<bin> "`,
		"session/Pi":                      `<bin> <prompt>`,
	}
	for _, tl := range Builtins() {
		if tl.ID != "pi" {
			continue
		}
		for _, ct := range tl.Commands {
			key := string(ct.Category) + "/" + ct.Name
			prefix, ok := want[key]
			delete(want, key)
			if !ok || !strings.HasPrefix(ct.Command, prefix) || ct.OptIn {
				t.Errorf("%s: OptIn=%v command %.40q, want prefix %q", key, ct.OptIn, ct.Command, prefix)
			}
			if strings.Contains(ct.Command, " -- ") {
				t.Errorf("%s: `--` would turn an appended flag into a message", key)
			}
			if ct.Category == CatConflict && !strings.Contains(ct.Command, "Do NOT run git commit") {
				t.Errorf("%s: the sequencer boundary is gone", key)
			}
			for _, goos := range []string{"linux", "windows"} {
				if err := template.ValidateCommandTokens(GenerateCommandFor(ct, "pi", goos), ct.PerFile); err != nil {
					t.Errorf("%s on %s: %v", key, goos, err)
				}
			}
		}
	}
	if len(want) != 0 {
		t.Errorf("missing rows: %v", want)
	}
}

// TestCodexTemplates pins the verified codex shapes (codex-cli 0.144.6,
// probed 2026-07-20): exec is the capture lane, the final message arrives
// via --output-last-message (the native GG_MESSAGE_FILE channel), and the
// file argument is double-quoted in the template so a temp path with spaces
// cannot word-split — the first standalone <env:> use in the catalog.
func TestCodexTemplates(t *testing.T) {
	var codex Tool
	for _, tl := range Builtins() {
		if tl.ID == "codex" {
			codex = tl
		}
	}
	if codex.ID == "" {
		t.Fatal("codex not in catalog")
	}
	byName := map[string]CommandTemplate{}
	for _, ct := range codex.Commands {
		byName[string(ct.Category)+"/"+ct.Name] = ct
	}

	commit := byName["commit_message/Codex"]
	gen := GenerateCommandFor(commit, "codex", "linux")
	if !strings.HasPrefix(gen, `codex exec "`) {
		t.Fatalf("codex commit prompt not first after exec: %q", gen)
	}
	if !strings.Contains(gen, `--output-last-message "${GG_MESSAGE_FILE}"`) {
		t.Fatalf("codex commit must write the quoted message file: %q", gen)
	}
	if !strings.Contains(gen, "--sandbox read-only") {
		t.Fatalf("codex capture lanes must be read-only sandboxed: %q", gen)
	}

	review := byName["review/Codex"]
	gr := GenerateCommandFor(review, "codex", "linux")
	if !strings.Contains(gr, "${GG_REVIEW_DIFF}") || !strings.Contains(gr, "<range>") {
		t.Fatalf("codex review must read GG_REVIEW_DIFF and label <range>: %q", gr)
	}
	if !strings.Contains(gr, `--output-last-message "${GG_MESSAGE_FILE}"`) {
		t.Fatalf("codex review must write the quoted message file: %q", gr)
	}

	yolo := byName["conflict/Codex (yolo)"]
	if !yolo.OptIn {
		t.Fatal("codex yolo conflict must be OptIn")
	}
	if !strings.Contains(yolo.Command, "--dangerously-bypass-approvals-and-sandbox") {
		t.Fatalf("codex yolo must bypass approvals: %q", yolo.Command)
	}
	if def := byName["conflict/Codex"]; def.OptIn || strings.Contains(def.Command, "--dangerously-") {
		t.Fatalf("default codex conflict must not bypass approvals: %+v", def)
	}
}

// TestAntigravityTemplates pins the verified agy shapes (agy 1.1.4, probed
// 2026-07-20). Headless -p AUTO-DENIES every permission-gated tool (even
// read_file on gg's context files, which live outside the workspace);
// --mode accept-edits does not lift it and agy has no CLI allowlist flag.
// The only per-run remedy is --dangerously-skip-permissions, so BOTH
// capture templates carry it and are OptIn — the pairing is the safety
// property. The conflict default runs interactively (TTY) where agy
// prompts normally, so it carries no bypass flag.
func TestAntigravityTemplates(t *testing.T) {
	var agy Tool
	for _, tl := range Builtins() {
		if tl.ID == "antigravity" {
			agy = tl
		}
	}
	if agy.ID == "" {
		t.Fatal("antigravity not in catalog")
	}
	if len(agy.Bins) != 1 || agy.Bins[0] != "agy" {
		t.Fatalf("antigravity Bins = %v, want [agy]", agy.Bins)
	}
	for _, ct := range agy.Commands {
		if ct.Mode == ModeCapture {
			if !ct.OptIn || !strings.Contains(ct.Command, "--dangerously-skip-permissions") {
				t.Errorf("%s/%s: capture lane must pair OptIn with --dangerously-skip-permissions: OptIn=%v cmd=%q",
					ct.Category, ct.Name, ct.OptIn, ct.Command)
			}
			if !strings.Contains(ct.Command, "${GG_MESSAGE_FILE}") && !strings.Contains(ct.Command, "<env:GG_MESSAGE_FILE>") {
				t.Errorf("%s/%s: capture lane must use the GG_MESSAGE_FILE channel: %q", ct.Category, ct.Name, ct.Command)
			}
		}
	}
	byName := map[string]CommandTemplate{}
	for _, ct := range agy.Commands {
		byName[string(ct.Category)+"/"+ct.Name] = ct
	}
	def := byName["conflict/Antigravity"]
	if def.OptIn || strings.Contains(def.Command, "--dangerously-") {
		t.Fatalf("default conflict lane must not bypass permissions: %+v", def)
	}
	if !strings.Contains(def.Command, "--prompt-interactive") {
		t.Fatalf("conflict lane must pre-submit the prompt interactively: %q", def.Command)
	}
	gen := GenerateCommandFor(byName["commit_message/Antigravity"], "agy", "linux")
	if !strings.HasPrefix(gen, `agy -p "`) {
		t.Fatalf("agy commit prompt not first after -p: %q", gen)
	}
	if !strings.Contains(gen, "${GG_CONTEXT_FILE}") || !strings.Contains(gen, "${GG_STAGED_DIFF}") {
		t.Fatalf("agy commit missing input env refs: %q", gen)
	}
	gr := GenerateCommandFor(byName["review/Antigravity"], "agy", "linux")
	if !strings.Contains(gr, "${GG_REVIEW_DIFF}") || !strings.Contains(gr, "<range>") {
		t.Fatalf("agy review must read GG_REVIEW_DIFF and label <range>: %q", gr)
	}
}

// A Windows config must be materialized as a SINGLE line: cmd.exe cannot run
// a quoted string that spans lines or a POSIX continuation, and the generated
// text is what the approval popup shows before the first run — gg must not
// execute something the user did not see.
func TestGenerateCommandForWindowsIsSingleLine(t *testing.T) {
	for _, tc := range []struct{ name, mustEnd string }{
		{"Claude (yolo)", "--dangerously-skip-permissions"},
		{"Claude", `"Bash(git push *)"`},
	} {
		tmpl, ok := conflictTemplate(t, "claude", tc.name)
		if !ok {
			t.Fatalf("no %q conflict template in the catalog", tc.name)
		}
		got := GenerateCommandFor(tmpl, "claude", "windows")
		if strings.Contains(got, "\n") {
			t.Errorf("%s: still spans lines:\n%s", tc.name, got)
		}
		if !strings.HasSuffix(strings.TrimSpace(got), tc.mustEnd) {
			t.Errorf("%s: does not end with %s:\n%s", tc.name, tc.mustEnd, got)
		}
		if strings.Contains(got, `\`+"\n") || strings.HasSuffix(strings.TrimSpace(got), `\`) {
			t.Errorf("%s: a continuation backslash survived:\n%s", tc.name, got)
		}
		// POSIX keeps the readable multi-line form — its shell accepts it.
		if posix := GenerateCommandFor(tmpl, "claude", "linux"); !strings.Contains(posix, "\n") {
			t.Errorf("%s: the POSIX form should be unchanged (multi-line)", tc.name)
		}
	}
}

func conflictTemplate(t *testing.T, toolID, name string) (CommandTemplate, bool) {
	t.Helper()
	for _, tool := range Builtins() {
		if tool.ID != toolID {
			continue
		}
		for _, c := range tool.Commands {
			if c.Category == CatConflict && c.Name == name {
				return c, true
			}
		}
	}
	return CommandTemplate{}, false
}

// TestConflictCompleteTemplates pins the resolve-and-complete category's
// contract. Terminal-agent tools (claude/junie/codex/antigravity) get
// exactly ONE ModeTerminal row (yolo-only — no cautious variant), the
// permission-bypass flag present (Junie's is --brave). Web needs a headless
// counterpart because a browser has no terminal to hand over: claude/codex/
// antigravity additionally get exactly ONE ModeCapture row (same bypass-flag
// posture); Junie's is a plain `--task` run (its non-interactive mode
// approves its own edits and git commands — no flag needed, so not OptIn;
// live-verified 2026-09-29). Kimi has no interactive-with-prompt
// mode at all, so it is ModeCapture-only (its existing single row, no bypass
// flag — print mode approves its own edits). Every row's prompt must (a)
// instruct the matching --continue command, (b) forbid --abort, and (c)
// route the overview through GG_MESSAGE_FILE. Meld is a mergetool, not an
// agent: no row of either mode.
func TestConflictCompleteTemplates(t *testing.T) {
	wantTerminal := map[string]struct {
		optIn bool
		flag  string // required bypass-flag substring; "" = none allowed
	}{
		"claude":      {true, "--dangerously-skip-permissions"},
		"junie":       {true, "--brave"},
		"codex":       {true, "--dangerously-bypass-approvals-and-sandbox"},
		"antigravity": {true, "--dangerously-skip-permissions"},
		"pi":          {false, ""}, // never asks, so there is nothing to bypass
	}
	wantCapture := map[string]struct {
		optIn bool
		flag  string
	}{
		"claude":      {true, "--dangerously-skip-permissions"},
		"junie":       {false, "--task"},
		"codex":       {true, "--dangerously-bypass-approvals-and-sandbox"},
		"antigravity": {true, "--dangerously-skip-permissions"},
		"kimi":        {false, ""},
		"pi":          {false, ""},
	}
	checkCompleteRow := func(t *testing.T, id, kind string, ct CommandTemplate, spec struct {
		optIn bool
		flag  string
	}) {
		t.Helper()
		if ct.OptIn != spec.optIn {
			t.Errorf("%s: %s OptIn = %v, want %v", id, kind, ct.OptIn, spec.optIn)
		}
		if spec.flag != "" && !strings.Contains(ct.Command, spec.flag) {
			t.Errorf("%s: %s command missing bypass flag %s", id, kind, spec.flag)
		}
		if ct.PerFile {
			t.Errorf("%s: %s conflict_complete must not be per-file", id, kind)
		}
		for _, must := range []string{"--continue", "<env:GG_MESSAGE_FILE>", "--abort", "<env:GG_CONTEXT_FILE>"} {
			if !strings.Contains(ct.Command, must) {
				t.Errorf("%s: %s prompt must mention %s", id, kind, must)
			}
		}
	}
	for _, tl := range Builtins() {
		var terminalRows, captureRows []CommandTemplate
		for _, ct := range tl.Commands {
			if ct.Category != CatConflictComplete {
				continue
			}
			switch ct.Mode {
			case ModeTerminal:
				terminalRows = append(terminalRows, ct)
			case ModeCapture:
				captureRows = append(captureRows, ct)
			}
		}

		if spec, ok := wantTerminal[tl.ID]; ok {
			if len(terminalRows) != 1 {
				t.Fatalf("%s: want exactly one ModeTerminal conflict_complete row, got %d", tl.ID, len(terminalRows))
			}
			checkCompleteRow(t, tl.ID, "terminal", terminalRows[0], spec)
		} else if len(terminalRows) != 0 {
			t.Errorf("%s: unexpected ModeTerminal conflict_complete rows: %v", tl.ID, terminalRows)
		}

		if spec, ok := wantCapture[tl.ID]; ok {
			if len(captureRows) != 1 {
				t.Fatalf("%s: want exactly one ModeCapture conflict_complete row, got %d", tl.ID, len(captureRows))
			}
			checkCompleteRow(t, tl.ID, "capture", captureRows[0], spec)
		} else if len(captureRows) != 0 {
			t.Errorf("%s: unexpected ModeCapture conflict_complete rows: %v", tl.ID, captureRows)
		}
	}
}

// TestConflictCompleteFrontendTags asserts every conflict_complete row's
// Frontends tag matches its role: a ModeTerminal row is TUI-only (a browser
// has no terminal to hand over to), and a ModeCapture row must be visible in
// web (that is precisely why it exists — the headless counterpart for a
// frontend with no terminal handover).
func TestConflictCompleteFrontendTags(t *testing.T) {
	for _, tl := range Builtins() {
		for _, ct := range tl.Commands {
			if ct.Category != CatConflictComplete {
				continue
			}
			switch ct.Mode {
			case ModeTerminal:
				if len(ct.Frontends) != 1 || ct.Frontends[0] != "tui" {
					t.Errorf("%s/%s: terminal conflict_complete row must be tagged [tui], got %v", tl.ID, ct.Name, ct.Frontends)
				}
			case ModeCapture:
				hasWeb := false
				for _, f := range ct.Frontends {
					if f == "web" {
						hasWeb = true
					}
				}
				if !hasWeb {
					t.Errorf("%s/%s: capture conflict_complete row must be visible in web, got %v", tl.ID, ct.Name, ct.Frontends)
				}
			}
		}
	}
}

// TestHeadlessCompleteRows pins which tools get a web-visible (ModeCapture)
// conflict_complete row: claude/junie/codex/antigravity/kimi all have a
// headless posture that can honestly attempt the task. Claude's, Junie's and
// Kimi's are offered in the TUI too (headless resolve in the TUI, user ask
// 2026-09-29); codex/antigravity stay web-only until live-verified there.
func TestHeadlessCompleteRows(t *testing.T) {
	want := map[string]bool{ // tool ID -> the capture complete row is offered in the TUI
		"claude": true, "junie": true, "kimi": true, "pi": true,
		"codex": false, "antigravity": false,
	}
	for _, tl := range Builtins() {
		inTUI, tracked := want[tl.ID]
		if !tracked {
			continue
		}
		var rows []CommandTemplate
		for _, ct := range tl.Commands {
			if ct.Category == CatConflictComplete && ct.Mode == ModeCapture {
				rows = append(rows, ct)
			}
		}
		if len(rows) != 1 {
			t.Fatalf("%s: want exactly one capture conflict_complete row, got %d", tl.ID, len(rows))
		}
		if got := slices.Contains(rows[0].Frontends, "tui"); got != inTUI {
			t.Errorf("%s/%s: offered in the TUI = %v, want %v (frontends %v)", tl.ID, rows[0].Name, got, inTUI, rows[0].Frontends)
		}
	}
}

// TestHeadlessConflictRows pins the headless resolve-only (conflict, capture)
// rows for Claude and Junie, live-verified 2026-09-29 against a paused
// multi-hunk merge (resolved, staged, operation left paused):
//   - Claude needs the bypass flag headless: the permission-gated
//     acceptEdits/allowedTools shape edited the markers out but every git
//     command was auto-denied, so nothing got staged. Prompt first (the
//     variadic-flag ordering contract), OptIn.
//   - Junie's --task mode approves its own edits and git commands with no
//     flag, so the row is not OptIn and carries no --brave (interactive only).
//
// Both keep the sequencer boundary: stage only, never commit or --continue.
func TestHeadlessConflictRows(t *testing.T) {
	cl := findTemplate(t, CatConflict, "Claude (yolo, headless)")
	if cl.Mode != ModeCapture || !cl.OptIn || cl.PerFile || len(cl.Frontends) != 0 {
		t.Errorf("Claude (yolo, headless) = %+v, want an OptIn capture row offered everywhere", cl)
	}
	if want := `<bin> -p ` + claudeConflictPrompt + ` --dangerously-skip-permissions`; cl.Command != want {
		t.Errorf("Claude (yolo, headless) command = %q, want %q", cl.Command, want)
	}

	ju := findTemplate(t, CatConflict, "Junie (headless)")
	if ju.Mode != ModeCapture || ju.OptIn || ju.PerFile || len(ju.Frontends) != 0 {
		t.Errorf("Junie (headless) = %+v, want a plain capture row offered everywhere", ju)
	}
	if want := `<bin> --task ` + junieConflictPrompt + ` --skip-update-check`; ju.Command != want {
		t.Errorf("Junie (headless) command = %q, want %q", ju.Command, want)
	}

	for _, ct := range []CommandTemplate{cl, ju} {
		if !strings.Contains(ct.Command, "Do NOT run git commit") {
			t.Errorf("%s: prompt must keep the sequencer-boundary clause", ct.Name)
		}
		for _, goos := range []string{"linux", "windows"} {
			if err := template.ValidateCommandTokens(GenerateCommandFor(ct, "agent", goos), ct.PerFile); err != nil {
				t.Errorf("%s GenerateCommandFor(%s): %v", ct.Name, goos, err)
			}
		}
	}
}

func TestSessionBuiltins(t *testing.T) {
	want := map[string][]string{ // tool id → session command names
		"claude":      {"Claude", "Claude (yolo)"},
		"codex":       {"Codex", "Codex (yolo)"},
		"junie":       {"Junie", "Junie (yolo)"},
		"antigravity": {"Antigravity", "Antigravity (yolo)"},
		"kimi":        {"Kimi", "Kimi (yolo)"},
		"pi":          {"Pi"},
	}
	for _, tl := range Builtins() {
		var got []string
		for _, c := range tl.Commands {
			if c.Category != CatSession {
				continue
			}
			if c.Mode != ModeSession {
				t.Errorf("%s/%s: mode %q, want session", tl.ID, c.Name, c.Mode)
			}
			if strings.HasSuffix(c.Name, "(yolo)") != c.OptIn {
				t.Errorf("%s/%s: OptIn=%v must match the (yolo) suffix", tl.ID, c.Name, c.OptIn)
			}
			if !strings.HasPrefix(c.Command, "<bin>") {
				t.Errorf("%s/%s: command %q must start with <bin>", tl.ID, c.Name, c.Command)
			}
			got = append(got, c.Name)
		}
		if w, ok := want[tl.ID]; ok && strings.Join(got, "|") != strings.Join(w, "|") {
			t.Errorf("%s session commands = %v, want %v", tl.ID, got, w)
		}
	}
}

func TestSessionRowsHavePromptSlot(t *testing.T) {
	want := map[string]bool{"claude": true, "junie": true, "codex": true, "antigravity": true, "kimi": false, "pi": true}
	for _, tl := range Builtins() {
		w, ok := want[tl.ID]
		if !ok {
			continue
		}
		for _, ct := range tl.Commands {
			if ct.Category != CatSession {
				continue
			}
			if got := template.HasPromptSlot(ct.Command); got != w {
				t.Errorf("%s / %s: prompt slot = %t, want %t (%q)", tl.ID, ct.Name, got, w, ct.Command)
			}
		}
	}
}
