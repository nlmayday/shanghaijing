package num

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// P0-S03 completion criterion: the package has no division whose rounding
// mode is unstated. Integer and float division (/, /=, %, %=) may appear only
// inside the functions listed here, each of which documents its rounding.
var divisionAllowed = map[string]bool{
	"divMagnitude": true, // integer quotient + remainder, rounded by roundMagnitude
	"Float64":      true, // BPS/RatioFP to float64: IEEE-754 round-to-nearest-even
}

// The package sits at the bottom of the rules tree: standard library only.
func TestStdlibOnlyAndNamedDivisions(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		checkImports(t, name, f)
		checkDivisions(t, fset, f)
	}
}

func checkImports(t *testing.T, name string, f *ast.File) {
	t.Helper()
	for _, imp := range f.Imports {
		path, _ := strconv.Unquote(imp.Path.Value)
		if strings.Contains(strings.SplitN(path, "/", 2)[0], ".") {
			t.Errorf("%s imports non-stdlib package %q", name, path)
		}
	}
}

func checkDivisions(t *testing.T, fset *token.FileSet, f *ast.File) {
	t.Helper()
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || divisionAllowed[fn.Name.Name] {
			continue
		}
		ast.Inspect(fn, func(n ast.Node) bool {
			switch e := n.(type) {
			case *ast.BinaryExpr:
				if e.Op == token.QUO || e.Op == token.REM {
					t.Errorf("%s: bare division in %s", fset.Position(e.Pos()), fn.Name.Name)
				}
			case *ast.AssignStmt:
				if e.Tok == token.QUO_ASSIGN || e.Tok == token.REM_ASSIGN {
					t.Errorf("%s: bare division in %s", fset.Position(e.Pos()), fn.Name.Name)
				}
			}
			return true
		})
	}
}
