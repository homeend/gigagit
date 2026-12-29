package tui

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/model"
)

// Outside a workspace there is no repository tag.
func TestRepoTagEmptyOutsideWorkspace(t *testing.T) {
	if tag := loadedModel(t).repoTag(); tag != "" {
		t.Fatalf("repoTag outside a workspace = %q, want empty", tag)
	}
}

// In a workspace the tag is the live member's heading label.
func TestRepoTagIsLiveHeading(t *testing.T) {
	m, _ := openTwo(t, loadedModel(t))
	want := headingLabel(m.ws.members, m.ws.live)
	if got := m.repoTag(); got == "" || got != want {
		t.Fatalf("repoTag = %q, want %q", got, want)
	}
}

// A confirm in a workspace starts with the member's tag.
func TestConfirmShowsRepoTag(t *testing.T) {
	m, _ := openTwo(t, loadedModel(t))
	nm, _ := m.mustConfirmOp(engine.SmartPull{Branch: "main", Intent: engine.PullInBackground}, "Pull main (stay here)?")
	out := ansi.Strip(nm.(Model).renderModal())
	if want := "[" + m.repoTag() + "] Pull main (stay here)?"; !strings.Contains(out, want) {
		t.Fatalf("confirm lacks %q:\n%s", want, out)
	}
}

// Outside a workspace the confirm is unchanged.
func TestConfirmNoTagOutsideWorkspace(t *testing.T) {
	m := loadedModel(t)
	nm, _ := m.mustConfirmOp(engine.SmartPull{Branch: "main", Intent: engine.PullInBackground}, "Pull main (stay here)?")
	out := ansi.Strip(nm.(Model).renderModal())
	if !strings.Contains(out, "Pull main (stay here)?") || strings.Contains(out, "] Pull") {
		t.Fatalf("confirm outside a workspace changed:\n%s", out)
	}
}

// startOp records the tag of the member the op runs in.
func TestStartOpRecordsTag(t *testing.T) {
	m, _ := openTwo(t, loadedModel(t))
	m2, _ := m.startOp(blockingOp{})
	defer m2.opCancel()
	if m2.opRepoTag == "" || m2.opRepoTag != m.repoTag() {
		t.Fatalf("opRepoTag = %q, want %q", m2.opRepoTag, m.repoTag())
	}
}

// An engine question carries the tag the op started with, not the member
// live when the question arrives.
func TestOpDecisionKeepsStartingTag(t *testing.T) {
	m, _ := openTwo(t, loadedModel(t))
	m.opRepoTag = "elsewhere"
	req := engine.PromptReq("delete-branch", "Delete branch %s?", []string{"delete", "abort"}, "main")
	nm, _ := m.Update(opDecisionMsg{req: req, reply: make(chan engine.DecisionResponse, 1)})
	m = nm.(Model)
	if m.modal == nil || m.modal.repo != "elsewhere" {
		t.Fatalf("decision modal repo = %+v, want elsewhere", m.modal)
	}
	if out := ansi.Strip(m.renderModal()); !strings.Contains(out, "[elsewhere] Delete branch main?") {
		t.Fatalf("decision lacks the starting tag:\n%s", out)
	}
}

// A long tag wraps with the first prompt line and never widens the box.
func TestModalRepoTagWrapsNarrow(t *testing.T) {
	t.Parallel()
	m := New(nil)
	m.width, m.height = 40, 30
	m.modal = &decisionState{repo: "a-very-long-repository-name (parent)",
		req: engine.DecisionRequest{Prompt: strings.Repeat("word ", 12), Options: []string{"Yes", "No"}}}
	prompt, _ := m.modalLines()
	if !strings.HasPrefix(prompt[0], "[a-very-long") {
		t.Fatalf("first line %q does not start with the tag", prompt[0])
	}
	for _, l := range prompt {
		if ansi.StringWidth(l) > 32 {
			t.Fatalf("line %q wider than the box cap", l)
		}
	}
}

// The pull.dirty file rows are laid out the same with a tag; only the first
// line differs.
func TestPullDirtyRowsUnchangedWithTag(t *testing.T) {
	t.Parallel()
	long := "a-very-long-directory-name/with-another-long-directory/and-one-more-level-of-nesting/file.txt"
	req := engine.PromptReq(engine.PullDirtyDecisionID,
		"Pulling %s would overwrite local changes in %s:\n\n%s", []string{"shelve", "discard", "abort"},
		"main", "/w", "?? "+long+"\n M b.txt")
	lines := func(repo string) []string {
		m := New(nil)
		m.width, m.height = 60, 30
		m.modal = &decisionState{req: req, repo: repo}
		p, _ := m.modalLines()
		return p
	}
	plain, tagged := lines(""), lines("x")
	if !strings.HasPrefix(tagged[0], "[x] ") {
		t.Fatalf("first line %q lacks the tag", tagged[0])
	}
	// The tag may wrap the first sentence; the file rows after the blank
	// line must be identical.
	rows := func(p []string) []string {
		for i, l := range p {
			if l == "" {
				return p[i:]
			}
		}
		return nil
	}
	if a, b := rows(plain), rows(tagged); len(a) < 3 || strings.Join(a, "\n") != strings.Join(b, "\n") {
		t.Fatalf("file rows changed:\n%q\n%q", a, b)
	}
}

// Every decision modal decides about the repository tag: a decisionState
// literal without a repo field is a modal nobody asked about.
func TestEveryModalDecidesRepoTag(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(fset, f, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			cl, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			if id, ok := cl.Type.(*ast.Ident); !ok || id.Name != "decisionState" {
				return true
			}
			for _, e := range cl.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok {
					if k, ok := kv.Key.(*ast.Ident); ok && k.Name == "repo" {
						return true
					}
				}
			}
			t.Errorf("%s: decisionState without a repo field (set repo: m.repoTag(), or repo: \"\" with why)", fset.Position(cl.Pos()))
			return true
		})
	}
}

// A confirmOp merge in a workspace names the member (spec: Tests).
func TestMergeConfirmShowsRepoTag(t *testing.T) {
	m, _ := openTwo(t, loadedModel(t))
	nm, _ := m.confirmOp(engine.SmartMerge{Source: "feature"}, "Merge feature into current branch?")
	out := ansi.Strip(nm.(Model).renderModal())
	if want := "[" + m.repoTag() + "] Merge feature into current branch?"; !strings.Contains(out, want) {
		t.Fatalf("merge confirm lacks %q:\n%s", want, out)
	}
}

// The stash-drop modal, built by the TUI itself, names the member too.
func TestStashDropShowsRepoTag(t *testing.T) {
	m, _ := openTwo(t, loadedModel(t))
	m.focus = panelFiles
	mm, _ := m.Update(keyMsg("S"))
	m = mm.(Model)
	m.stashView.loading = false
	m.stashView.entries = []model.StashEntry{{Ref: "stash@{0}", Subject: "WIP on main"}}
	for _, r := range m.stashActionRows() {
		if r.id != "stash-drop" {
			continue
		}
		nm, _ := r.run(m)
		out := ansi.Strip(nm.(Model).renderModal())
		if want := "[" + m.repoTag() + "] Drop stash@{0}?"; !strings.Contains(out, want) {
			t.Fatalf("stash drop lacks %q:\n%s", want, out)
		}
		return
	}
	t.Fatal("no stash-drop row")
}

// The tag stays on one line at every width it fits: it starts the prompt, so
// only a tag wider than the popup is broken.
func TestModalKeepsRepoTagWhole(t *testing.T) {
	t.Parallel()
	const tag = "[api (billing)]"
	for w := 20; w < 100; w++ {
		m := New(nil)
		m.width, m.height = w, 30
		m.modal = &decisionState{repo: "api (billing)",
			req: engine.DecisionRequest{Prompt: "Delete branch feature/some-long-branch-name?", Options: []string{"abort", "delete"}}}
		if prompt, _ := m.modalLines(); !strings.HasPrefix(prompt[0], tag) {
			t.Fatalf("width %d breaks the tag: %q", w, prompt)
		}
	}
}

// The status line names the member an operation runs in, from its first
// word to its result: with main in every member "pushing: origin main" says
// nothing about which repository is being pushed.
func TestOpStatusLineNamesRepo(t *testing.T) {
	m, _ := openTwo(t, loadedModel(t))
	want := "[" + m.repoTag() + "] "
	run, _ := m.startOp(blockingOp{})
	defer run.opCancel()
	if !strings.HasPrefix(run.statusMsg, want) {
		t.Fatalf("start = %q, want prefix %q", run.statusMsg, want)
	}
	step := func(msg tea.Msg, text string) {
		t.Helper()
		nm, _ := run.Update(msg)
		if got := nm.(Model).statusMsg; got != want+text {
			t.Errorf("%T: status = %q, want %q", msg, got, want+text)
		}
	}
	step(opEventMsg{event: engine.Progress{Step: "pushing", Detail: "origin main"}}, "pushing: origin main")
	step(opEventMsg{event: engine.Done{Result: engine.Result{Summary: "pushed"}}}, "pushed")
	step(opFinishedMsg{res: engine.Result{Summary: "pushed"}}, "pushed")
	step(opFinishedMsg{err: errors.New("no upstream")}, "error: no upstream")
	nm, _ := run.Update(opEventMsg{event: engine.Progress{Step: "pushing", Detail: "origin main"}})
	m2 := nm.(Model)
	m2.width, m2.height = 160, 40
	if out := ansi.Strip(m2.View()); !strings.Contains(out, "⏳ "+want+"pushing: origin main") {
		t.Fatalf("the drawn line lacks the repository:\n%s", out)
	}
}

// The tag is the member the operation STARTED in, as its questions' is.
func TestOpStatusLineKeepsStartingTag(t *testing.T) {
	m, _ := openTwo(t, loadedModel(t))
	m.opRepoTag = "elsewhere"
	nm, _ := m.Update(opFinishedMsg{res: engine.Result{Summary: "pushed"}})
	if got := nm.(Model).statusMsg; got != "[elsewhere] pushed" {
		t.Fatalf("status = %q", got)
	}
}

// One repository: the line is as it always was.
func TestOpStatusLineNoTagOutsideWorkspace(t *testing.T) {
	m, _ := loadedModel(t).startOp(blockingOp{})
	defer m.opCancel()
	if m.statusMsg != "working…" {
		t.Fatalf("start = %q", m.statusMsg)
	}
	nm, _ := m.Update(opEventMsg{event: engine.Progress{Step: "pushing", Detail: "origin main"}})
	if got := nm.(Model).statusMsg; got != "pushing: origin main" {
		t.Fatalf("progress = %q", got)
	}
	nm, _ = m.Update(opFinishedMsg{res: engine.Result{Summary: "pushed"}})
	if got := nm.(Model).statusMsg; got != "pushed" {
		t.Fatalf("result = %q", got)
	}
}

// The wait before a push of a tagged tip names the member too.
func TestPushTagCheckNamesRepo(t *testing.T) {
	m, _ := openTwo(t, loadedModel(t))
	m.tags = []model.Tag{{Name: "v1", Target: m.currentBranchTipHash()}}
	nm, _ := m.startPush()
	if got, want := nm.(Model).statusMsg, "["+m.repoTag()+"] checking remote tags…"; got != want {
		t.Fatalf("status = %q, want %q", got, want)
	}
}
