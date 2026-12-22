package engine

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
)

// destructiveOptions delete, discard or force past a guard. A question that
// offers one next to a way out must not offer it first: every frontend opens
// on the first option, so enter would act.
var destructiveOptions = []string{
	"delete", "force-delete", "force", "unlock-and-remove", "worktree-only",
	"recycle anyway", "proceed", "overwrite", "discard", "reset", "hard",
}

// Enter is never destructive: no engine option list that has a way out starts
// with a destructive option.
func TestDestructiveDefaultsAreSafe(t *testing.T) {
	t.Parallel()
	// Push questions offer force first on purpose: the user just rewrote the
	// commits, or asked for a force push.
	exempt := map[string]bool{"ops_basic.go": true}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	consts := map[string]string{}
	var parsed []*ast.File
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
		parsed = append(parsed, file)
		ast.Inspect(file, func(n ast.Node) bool {
			if vs, ok := n.(*ast.ValueSpec); ok {
				for i, v := range vs.Values {
					if lit, ok := v.(*ast.BasicLit); ok && lit.Kind == token.STRING && i < len(vs.Names) {
						consts[vs.Names[i].Name], _ = strconv.Unquote(lit.Value)
					}
				}
			}
			return true
		})
	}
	seen := 0
	for _, file := range parsed {
		ast.Inspect(file, func(n ast.Node) bool {
			cl, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			at, ok := cl.Type.(*ast.ArrayType)
			if !ok || len(cl.Elts) < 2 {
				return true
			}
			if id, ok := at.Elt.(*ast.Ident); !ok || id.Name != "string" {
				return true
			}
			var opts []string
			for _, e := range cl.Elts {
				switch e := e.(type) {
				case *ast.BasicLit:
					s, _ := strconv.Unquote(e.Value)
					opts = append(opts, s)
				case *ast.Ident:
					opts = append(opts, consts[e.Name])
				default:
					opts = append(opts, "")
				}
			}
			if !slices.ContainsFunc(opts, func(o string) bool { return o == "abort" || o == "cancel" || o == "keep" }) {
				return true
			}
			seen++
			pos := fset.Position(cl.Pos())
			if !exempt[pos.Filename] && slices.Contains(destructiveOptions, opts[0]) {
				t.Errorf("%s: options %q open on a destructive one; put the way out first", pos, opts)
			}
			return true
		})
	}
	if seen < 25 {
		t.Fatalf("only %d option lists found: the scan is broken", seen)
	}
}
