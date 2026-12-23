// Package e2e runs gigagit's declarative end-to-end scenarios: each
// scenarios/*.toml builds a real git repository, runs gg CLI commands against
// it in-process, and asserts the user-visible outcome (files, branches,
// stashes, sync state, history shape) — never git internals.
package e2e

import (
	"bytes"
	"fmt"
	"github.com/homeend/gigagit/internal/agentdocs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Scenario is one declarative e2e test.
type Scenario struct {
	Name   string `toml:"name"`
	Input  Input  `toml:"input"`
	Runs   []Run  `toml:"run"`
	TUI    *TUI   `toml:"tui"`
	Expect Expect `toml:"expect"`
	// fileStem is the scenario file's base name without .toml (the TUI
	// scenarios' fixed sandbox root and golden directory derive from it).
	fileStem string
}

// TUI drives the real TUI (tui.Headless) after the [[run]]s and checks the
// rendered screens: every named step is a checkpoint compared with
// <scenario>.screens/NN-<name>.txt (docs/superpowers/specs/2026-10-01-tui-e2e-golden-screens-design.md).
type TUI struct {
	Size  string    `toml:"size"` // "COLSxROWS"; "" = 160x40
	Steps []TUIStep `toml:"step"`
	// Workspaces is the text of workspaces.toml, written beside the TUI's
	// state registry before it starts; {{root}} expands to the sandbox root
	// (git slash form). Workspace is `gg --workspace <name>`.
	Workspaces string `toml:"workspaces"`
	Workspace  string `toml:"workspace"`
	// SessionLog is the text of agent-sessions.toml, the history alt+r
	// shows; {{root}} expands as above.
	SessionLog string `toml:"session_log"`
	// WebActive starts with the web UI active: the terminal shows its block.
	WebActive bool `toml:"web_active"`
}

// TUIStep presses keys (each followed by a settle), optionally fires the
// parked timers (wait), then checks the screen.
type TUIStep struct {
	// Doc writes a session document by hand into the worktree's docs
	// directory before the keys (spec 2026-10-18-gg-session-docs: an agent
	// without any gg verb), RemoveDoc deletes one; the TUI reads the
	// directory again after either.
	Doc            *TUIDoc  `toml:"doc"`
	RemoveDoc      string   `toml:"remove_doc"`
	Name           string   `toml:"name"`
	Keys           []string `toml:"keys"`
	Wait           bool     `toml:"wait"`
	ScreenContains []string `toml:"screen_contains"`
	ScreenExcludes []string `toml:"screen_excludes"`
}

// TUIDoc is a session document written whole: its file name (<id>.md or
// <id>.toml) and content.
type TUIDoc struct {
	Name    string `toml:"name"`
	Content string `toml:"content"`
}

var (
	tuiSizeRe = regexp.MustCompile(`^[1-9][0-9]*x[1-9][0-9]*$`)
	tuiNameRe = regexp.MustCompile(`^[a-z0-9-]+$`)
)

// validate checks the [tui] block's shape.
func (u *TUI) validate() error {
	if u.Size != "" && !tuiSizeRe.MatchString(u.Size) {
		return fmt.Errorf("tui.size %q: want COLSxROWS, e.g. 160x40", u.Size)
	}
	if len(u.Steps) == 0 {
		return fmt.Errorf("[tui] needs at least one [[tui.step]]")
	}
	seen := map[string]bool{}
	for i, st := range u.Steps {
		if st.Doc != nil && st.RemoveDoc != "" {
			return fmt.Errorf("tui.step[%d] %q: doc and remove_doc in one step", i, st.Name)
		}
		for _, name := range []string{st.RemoveDoc, docName(st.Doc)} {
			if _, _, ok := agentdocs.DocName(name); name != "" && !ok {
				return fmt.Errorf("tui.step[%d] %q: %q is not a document name (<id>.md or <id>.toml)", i, st.Name, name)
			}
		}
		if len(st.Keys) == 0 && !st.Wait && st.Doc == nil && st.RemoveDoc == "" {
			return fmt.Errorf("tui.step[%d] %q: needs keys, wait = true, doc or remove_doc", i, st.Name)
		}
		if st.Name == "" {
			continue
		}
		if !tuiNameRe.MatchString(st.Name) {
			return fmt.Errorf("tui.step[%d] name %q: want [a-z0-9-]+", i, st.Name)
		}
		if seen[st.Name] {
			return fmt.Errorf("tui.step[%d] name %q: names must be unique", i, st.Name)
		}
		seen[st.Name] = true
	}
	return nil
}

// docName is d's file name ("" for no document).
func docName(d *TUIDoc) string {
	if d == nil {
		return ""
	}
	return d.Name
}

// Input declares the repository state a scenario starts from.
type Input struct {
	Steps  []Step  `toml:"steps"`
	Origin *Origin `toml:"origin"`
	Web    bool    `toml:"web"` // serve local with an in-process gg web (live steering presence) before the runs
	// Extra are sibling repositories under the sandbox root (a workspace's
	// other members), each built from its own steps like local.
	Extra []ExtraRepo `toml:"extra"`
}

// ExtraRepo is one sibling repository: Name is its sandbox-root-relative
// path ("b", "shop/api"); Steps build it (≥ 1 commit).
type ExtraRepo struct {
	Name  string `toml:"name"`
	Steps []Step `toml:"steps"`
}

// Origin declares upstream history for clone/pull/push scenarios.
type Origin struct {
	Transport string `toml:"transport"` // "" or "http" (default) | "path"
	Steps     []Step `toml:"steps"`     // upstream history before the clone
	After     []Step `toml:"after"`     // upstream changes after the clone
}

// Step is one repo-building action; exactly one action field is set.
// Cwd retargets the step to another directory (sandbox-root-relative).
type Step struct {
	Write   string `toml:"write"`
	Content string `toml:"content"`
	Rm      string `toml:"rm"`
	Commit  string `toml:"commit"`
	Branch  string `toml:"branch"`
	Switch  string `toml:"switch"`
	// Detach is a rev; the step runs `git switch --detach <rev>` (a
	// worktree on a detached HEAD: pair it with cwd).
	Detach string `toml:"detach"`
	// Stash is the stash message; the step runs `git stash push -u -m <msg>`.
	Stash        string `toml:"stash"`
	Worktree     string `toml:"worktree"`      // sandbox-root-relative path; Branch holds the branch
	BranchDelete string `toml:"branch_delete"` // `git branch -D <name>` (used to delete an origin branch)
	Tag          string `toml:"tag"`           // tag name; lightweight, or annotated when TagMessage is set
	TagMessage   string `toml:"tag_message"`   // when set, the tag is annotated (`git tag -a -m`)
	Cwd          string `toml:"cwd"`
	GitConfig    string `toml:"git_config"` // config key; Value holds the value (`git config <key> <value>`)
	Ref          string `toml:"ref"`        // a ref name; Value holds the rev it points at (`git update-ref`)
	Value        string `toml:"value"`
	// Doc is a session document's file name (agentdocs.DocName); Content
	// holds it. Written into the LOCAL repo's docs directory before the
	// page starts — web scenarios only (the TUI harness has [[tui.step]] doc).
	Doc string `toml:"doc"`
}

// kind returns the step's single action name, or an error when the step is
// ambiguous or empty.
func (s Step) kind() (string, error) {
	var kinds []string
	if s.Write != "" {
		kinds = append(kinds, "write")
	}
	if s.Rm != "" {
		kinds = append(kinds, "rm")
	}
	if s.Commit != "" {
		kinds = append(kinds, "commit")
	}
	if s.Switch != "" {
		kinds = append(kinds, "switch")
	}
	if s.Detach != "" {
		kinds = append(kinds, "detach")
	}
	if s.Stash != "" {
		kinds = append(kinds, "stash")
	}
	if s.Worktree != "" {
		kinds = append(kinds, "worktree")
	} else if s.Branch != "" {
		kinds = append(kinds, "branch") // bare branch creation
	}
	if s.BranchDelete != "" {
		kinds = append(kinds, "branch_delete")
	}
	if s.Tag != "" {
		kinds = append(kinds, "tag")
	}
	if s.GitConfig != "" {
		kinds = append(kinds, "git_config")
	}
	if s.Ref != "" {
		kinds = append(kinds, "ref")
	}
	if s.Doc != "" {
		kinds = append(kinds, "doc")
	}
	if len(kinds) != 1 {
		return "", fmt.Errorf("step %+v: want exactly one action, got %v", s, kinds)
	}
	k := kinds[0]
	if s.Worktree != "" && s.Branch == "" {
		return "", fmt.Errorf("step %+v: worktree requires branch", s)
	}
	if s.Content != "" && k != "write" && k != "doc" {
		return "", fmt.Errorf("step %+v: content is only valid with write or doc", s)
	}
	if k == "doc" {
		if _, _, ok := agentdocs.DocName(s.Doc); !ok {
			return "", fmt.Errorf("step %+v: %q is not a document name", s, s.Doc)
		}
	}
	if s.TagMessage != "" && k != "tag" {
		return "", fmt.Errorf("step %+v: tag_message is only valid with tag", s)
	}
	if s.Value != "" && k != "git_config" && k != "ref" {
		return "", fmt.Errorf("step %+v: value is only valid with git_config or ref", s)
	}
	return k, nil
}

// Run is one gg CLI invocation and its required exit code.
type Run struct {
	Cmd            []string `toml:"cmd"`
	Cwd            string   `toml:"cwd"`   // sandbox-root-relative; default "local"
	Stdin          string   `toml:"stdin"` // fed to the command's stdin; "" = empty reader
	Exit           *int     `toml:"exit"`
	StdoutContains []string `toml:"stdout_contains"` // substrings the run's stdout must contain
	StdoutExcludes []string `toml:"stdout_excludes"` // substrings the run's stdout must NOT contain
	StderrContains []string `toml:"stderr_contains"` // substrings the run's stderr must contain
}

// MissingStderr returns the StderrContains substrings absent from errOut.
func (r Run) MissingStderr(errOut string) []string {
	var miss []string
	for _, want := range r.StderrContains {
		if !strings.Contains(errOut, want) {
			miss = append(miss, want)
		}
	}
	return miss
}

// MissingStdout returns the StdoutContains substrings absent from out.
func (r Run) MissingStdout(out string) []string {
	var miss []string
	for _, want := range r.StdoutContains {
		if !strings.Contains(out, want) {
			miss = append(miss, want)
		}
	}
	return miss
}

// PresentExcluded returns the StdoutExcludes substrings that wrongly appear in out.
func (r Run) PresentExcluded(out string) []string {
	var present []string
	for _, bad := range r.StdoutExcludes {
		if strings.Contains(out, bad) {
			present = append(present, bad)
		}
	}
	return present
}

// FileExpect is the normalized form of one file expectation.
type FileExpect struct {
	Content    string // literal content (when HasContent)
	HasContent bool
	SHA256     string
	Unchanged  bool
	Absent     bool
}

// StatusExpect asserts exact sets per index state; a nil slice = not asserted.
type StatusExpect struct {
	Staged     []string `toml:"staged"`
	Unstaged   []string `toml:"unstaged"`
	Untracked  []string `toml:"untracked"`
	Conflicted []string `toml:"conflicted"`
}

// StashExpect asserts one stash entry's content (entry N = [[expect.stash]] N,
// newest first). Names and dates are deliberately not assertable.
type StashExpect struct {
	Contains map[string]string `toml:"contains"`
}

// SubjectMatcher matches one commit subject: literal or regexp.
type SubjectMatcher struct {
	Literal string
	Pattern *regexp.Regexp
}

func (m SubjectMatcher) match(s string) bool {
	if m.Pattern != nil {
		return m.Pattern.MatchString(s)
	}
	return m.Literal == s
}

func (m SubjectMatcher) String() string {
	if m.Pattern != nil {
		return "matches(" + m.Pattern.String() + ")"
	}
	return fmt.Sprintf("%q", m.Literal)
}

// LogExpect asserts the full subject list of a branch, newest first.
type LogExpect struct {
	Branch   string `toml:"branch"` // default: current branch (HEAD)
	Subjects []any  `toml:"subjects"`

	SubjectsN []SubjectMatcher `toml:"-"`
}

// ScopedExpect carries files/status assertions for a linked worktree.
type ScopedExpect struct {
	Files  map[string]any `toml:"files"`
	Status *StatusExpect  `toml:"status"`

	FilesN map[string]FileExpect `toml:"-"`
}

// OriginExpect asserts origin-side refs (never origin's working tree).
type OriginExpect struct {
	Branches []string    `toml:"branches"`
	Tags     []string    `toml:"tags"`
	Log      []LogExpect `toml:"log"`
}

// Expect is the scenario's final-state contract.
type Expect struct {
	Branch     string                   `toml:"branch"`
	Branches   []string                 `toml:"branches"`
	Clean      *bool                    `toml:"clean"`
	Ahead      *int                     `toml:"ahead"`
	Behind     *int                     `toml:"behind"`
	InProgress string                   `toml:"in_progress"` // none|rebase|merge|cherry-pick|revert
	Stashes    *int                     `toml:"stashes"`
	Worktrees  []string                 `toml:"worktrees"` // sandbox-root-relative
	Files      map[string]any           `toml:"files"`
	Status     *StatusExpect            `toml:"status"`
	Stash      []StashExpect            `toml:"stash"`
	Log        []LogExpect              `toml:"log"`
	Worktree   map[string]*ScopedExpect `toml:"worktree"`
	Origin     *OriginExpect            `toml:"origin"`

	FilesN map[string]FileExpect `toml:"-"`
}

// LoadScenario parses and validates one scenario file. The loader is strict:
// unknown keys, unknown step kinds, or malformed values are errors — an
// agent's typo must never silently assert nothing.
func LoadScenario(path string) (*Scenario, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseScenario(data, path)
}

// parseScenario decodes and validates one scenario file's bytes; path names
// it in errors and gives it its file stem.
func parseScenario(data []byte, path string) (*Scenario, error) {
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var s Scenario
	if err := dec.Decode(&s); err != nil {
		// StrictMissingError.Error() omits key names; use String() which includes them.
		if se, ok := err.(*toml.StrictMissingError); ok {
			return nil, fmt.Errorf("%s: strict mode: unknown fields: %s", path, se.String())
		}
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := s.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	s.fileStem = strings.TrimSuffix(filepath.Base(path), ".toml")
	return &s, nil
}

func (s *Scenario) validate() error {
	if s.Name == "" {
		return fmt.Errorf("name is required")
	}
	hasCommitIn := func(steps []Step) (bool, error) {
		found := false
		for _, st := range steps {
			k, err := st.kind()
			if err != nil {
				return false, err
			}
			if k == "commit" {
				found = true
			}
		}
		return found, nil
	}
	inputHasCommit, err := hasCommitIn(s.Input.Steps)
	if err != nil {
		return err
	}
	for _, x := range s.Input.Extra {
		if x.Name == "" || x.Name == "local" || x.Name == "origin" || x.Name == "state" {
			return fmt.Errorf("extra repository name %q: a sandbox-root-relative path other than local/origin/state", x.Name)
		}
		ok, err := hasCommitIn(x.Steps)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("extra repository %s needs at least one commit step", x.Name)
		}
	}
	for _, st := range s.Input.Steps {
		if st.Doc != "" && !s.Input.Web {
			return fmt.Errorf("doc steps need web = true (the page reads the docs directory)")
		}
	}
	if o := s.Input.Origin; o != nil {
		if o.Transport != "" && o.Transport != "http" && o.Transport != "path" {
			return fmt.Errorf("origin.transport %q: want http or path", o.Transport)
		}
		originHasCommit, err := hasCommitIn(o.Steps)
		if err != nil {
			return err
		}
		if _, err := hasCommitIn(o.After); err != nil {
			return err
		}
		if !originHasCommit {
			return fmt.Errorf("origin.steps needs at least one commit step (the clone needs history)")
		}
	} else {
		if !inputHasCommit {
			return fmt.Errorf("input.steps needs at least one commit step (the harness-injected .gg.toml must be committed)")
		}
	}
	if s.TUI != nil {
		if err := s.TUI.validate(); err != nil {
			return err
		}
	}
	if len(s.Runs) == 0 && s.TUI == nil {
		return fmt.Errorf("at least one [[run]] (or a [tui] block) is required")
	}
	for i, r := range s.Runs {
		if len(r.Cmd) == 0 {
			return fmt.Errorf("run[%d]: cmd is required", i)
		}
		if r.Exit == nil {
			return fmt.Errorf("run[%d] %v: exit is required", i, r.Cmd)
		}
	}
	return s.Expect.normalize(s.Input.Origin != nil)
}

func (e *Expect) normalize(hasOrigin bool) error {
	switch e.InProgress {
	case "", "none", "rebase", "merge", "cherry-pick", "revert":
	default:
		return fmt.Errorf("in_progress %q: want none, rebase, merge, cherry-pick or revert", e.InProgress)
	}
	if (e.Ahead != nil || e.Behind != nil) && !hasOrigin {
		return fmt.Errorf("ahead/behind require [input.origin]")
	}
	if e.Origin != nil && !hasOrigin {
		return fmt.Errorf("[expect.origin] requires [input.origin]")
	}
	if e.Clean != nil && *e.Clean && e.Status != nil {
		return fmt.Errorf("clean = true and [expect.status] are mutually exclusive")
	}
	var err error
	if e.FilesN, err = normalizeFiles(e.Files); err != nil {
		return err
	}
	for path, se := range e.Worktree {
		if se == nil {
			continue
		}
		if se.FilesN, err = normalizeFiles(se.Files); err != nil {
			return fmt.Errorf("worktree %q: %w", path, err)
		}
	}
	for i := range e.Log {
		if err := e.Log[i].normalize(); err != nil {
			return err
		}
	}
	if e.Origin != nil {
		for i := range e.Origin.Log {
			if err := e.Origin.Log[i].normalize(); err != nil {
				return err
			}
		}
	}
	return nil
}

func (l *LogExpect) normalize() error {
	for _, v := range l.Subjects {
		switch sv := v.(type) {
		case string:
			l.SubjectsN = append(l.SubjectsN, SubjectMatcher{Literal: sv})
		case map[string]any:
			pat, ok := sv["matches"].(string)
			if !ok || len(sv) != 1 {
				return fmt.Errorf("log subject %v: want a string or { matches = \"re\" }", v)
			}
			re, err := regexp.Compile(pat)
			if err != nil {
				return fmt.Errorf("log subject pattern %q: %w", pat, err)
			}
			l.SubjectsN = append(l.SubjectsN, SubjectMatcher{Pattern: re})
		default:
			return fmt.Errorf("log subject %v: want a string or { matches = \"re\" }", v)
		}
	}
	return nil
}

func normalizeFiles(raw map[string]any) (map[string]FileExpect, error) {
	if raw == nil {
		return nil, nil
	}
	out := make(map[string]FileExpect, len(raw))
	for path, v := range raw {
		switch fv := v.(type) {
		case string:
			out[path] = FileExpect{Content: fv, HasContent: true}
		case map[string]any:
			fe := FileExpect{}
			for k, kv := range fv {
				switch k {
				case "sha256":
					s, ok := kv.(string)
					if !ok || s == "" {
						return nil, fmt.Errorf("file %q: sha256 must be a non-empty string", path)
					}
					fe.SHA256 = s
				case "unchanged":
					b, ok := kv.(bool)
					if !ok || !b {
						return nil, fmt.Errorf("file %q: unchanged must be true", path)
					}
					fe.Unchanged = true
				case "absent":
					b, ok := kv.(bool)
					if !ok || !b {
						return nil, fmt.Errorf("file %q: absent must be true", path)
					}
					fe.Absent = true
				default:
					return nil, fmt.Errorf("file %q: unknown key %q", path, k)
				}
			}
			n := 0
			if fe.SHA256 != "" {
				n++
			}
			if fe.Unchanged {
				n++
			}
			if fe.Absent {
				n++
			}
			if n != 1 {
				return nil, fmt.Errorf("file %q: want exactly one of sha256/unchanged/absent", path)
			}
			out[path] = fe
		default:
			return nil, fmt.Errorf("file %q: want a string or a table", path)
		}
	}
	return out, nil
}
