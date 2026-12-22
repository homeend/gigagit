package tui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/engine"
)

// Enter is never destructive in a popup the TUI builds itself: the option its
// cursor opens on (sel, 0 when unset) must not delete or discard.
func TestDestructivePopupsOpenOnCancel(t *testing.T) {
	t.Parallel()
	destructive := []string{"Delete", "Drop", "Discard", "Remove", "Kill", "Release"}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	seen := 0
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
			sel, opts := 0, []string(nil)
			for _, e := range cl.Elts {
				kv, ok := e.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				switch k, _ := kv.Key.(*ast.Ident); k.Name {
				case "sel":
					if lit, ok := kv.Value.(*ast.BasicLit); ok {
						sel, _ = strconv.Atoi(lit.Value)
					}
				case "req":
					ast.Inspect(kv.Value, func(n ast.Node) bool {
						if o, ok := n.(*ast.KeyValueExpr); ok {
							if k, ok := o.Key.(*ast.Ident); ok && k.Name == "Options" {
								if l, ok := o.Value.(*ast.CompositeLit); ok {
									for _, e := range l.Elts {
										s := ""
										if lit, ok := e.(*ast.BasicLit); ok {
											s, _ = strconv.Unquote(lit.Value)
										}
										opts = append(opts, s)
									}
								}
							}
						}
						return true
					})
				}
			}
			if sel < len(opts) {
				seen++
				if slices.Contains(destructive, opts[sel]) {
					t.Errorf("%s: %q opens on %q; set sel to the way out", fset.Position(cl.Pos()), opts, opts[sel])
				}
			}
			return true
		})
	}
	if seen < 20 {
		t.Fatalf("only %d popups found: the scan is broken", seen)
	}
}

// Enter and esc on the branch-delete question both answer abort.
func TestDeleteBranchEnterAndEscAbort(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"enter", "esc"} {
		m := New(nil)
		m.width, m.height = 80, 24
		reply := make(chan engine.DecisionResponse, 1)
		req := engine.PromptReq("delete-branch", "Delete branch %s?", []string{"abort", "delete"}, "x")
		nm, _ := m.Update(opDecisionMsg{req: req, reply: reply})
		nm.(Model).Update(keyMsg(key))
		if got := (<-reply).Option; got != "abort" {
			t.Errorf("%s answered %q, want abort", key, got)
		}
	}
}

// Enter must not replace a message being typed when a generated one arrives:
// the offer stays up and waits for y or esc.
func TestCommitOfferEnterReplacesNothing(t *testing.T) {
	t.Parallel()
	p := &commitPopup{title: newTextField("mine"), offer: "feat: new", offerFrom: "claude"}
	m := New(nil)
	m.width, m.height = 80, 24
	m, _ = p.updateOffer(m, keyMsg("enter"))
	if p.title.Value() != "mine" || p.offer == "" {
		t.Fatalf("enter: title %q offer %q", p.title.Value(), p.offer)
	}
	if box := p.offerBox(m); strings.Contains(box, "[enter]") {
		t.Fatalf("the hint still offers enter:\n%s", box)
	}
}

// Enter on the overwrite question cancels it; nothing runs.
func TestRepoConfigOverwriteEnterCancels(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	from, to := filepath.Join(dir, "private.toml"), filepath.Join(dir, "committed.toml")
	for f, s := range map[string]string{from: "new", to: "old"} {
		if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := &repoConfigPopup{privatePath: from, committedPath: to}
	p.refresh()
	p.confirm, p.pending = true, p.actions[0]
	p.update(New(nil), keyMsg("enter"))
	a, _ := os.ReadFile(from)
	b, _ := os.ReadFile(to)
	if p.confirm || string(a) != "new" || string(b) != "old" {
		t.Fatalf("confirm %v, files %q %q", p.confirm, a, b)
	}
}
