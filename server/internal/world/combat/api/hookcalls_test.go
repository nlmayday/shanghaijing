package api_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// P2-A05 (05 §8.1): content modules reach one another only through the
// kernel. No behaviour or effect handler under content/ calls a hook
// timing (OnHit, OnTakeHit, OnKill, OnApply, OnTick, OnExpire) itself:
// a node passive's trigger effect is called by the kernel, through the
// trigger source registry and its caps, never by another module.
func TestContentNeverCallsHooksDirectly(t *testing.T) {
	hooks := map[string]bool{"OnHit": true, "OnTakeHit": true, "OnKill": true, "OnApply": true, "OnTick": true, "OnExpire": true, "OnHealed": true}
	root := filepath.Join("..", "..", "..", "content")
	files := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		files++
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && hooks[sel.Sel.Name] {
				t.Errorf("%s calls %s directly", path, sel.Sel.Name)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files == 0 {
		t.Fatal("no content source found")
	}
}
