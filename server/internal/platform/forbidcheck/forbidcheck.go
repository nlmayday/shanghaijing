// Package forbidcheck finds gameplay code that reads wall-clock time or uses
// math/rand directly instead of going through platform/clock and platform/rng
// (AGENTS.md section 4). It parses Go source with go/parser; the scan of the
// real tree runs as a test of this package, so `go test ./...` enforces it.
//
// Scope: non-test .go files. Test files may use the wall clock (benchmarks,
// timeouts); they still get fixed seeds through platform/rng by convention.
package forbidcheck

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Rule names reported in Violation.Rule.
const (
	RuleTimeNow       = "time-now"        // time.Now, time.Since, time.Until
	RuleTimeDotImport = "time-dot-import" // import . "time" hides time.Now
	RuleMathRand      = "math-rand"       // import of math/rand or math/rand/v2
)

// DefaultDirs are the gameplay directories, relative to the server module root.
var DefaultDirs = []string{"internal/rules", "internal/world", "internal/domain", "internal/content"}

// wallClockFuncs are the time package functions that read the current time.
var wallClockFuncs = map[string]bool{"Now": true, "Since": true, "Until": true}

// randPackages are import paths gameplay code must not use.
var randPackages = map[string]bool{"math/rand": true, "math/rand/v2": true}

// Violation is one forbidden use.
type Violation struct {
	File   string
	Line   int
	Column int
	Rule   string
	Detail string
}

// String formats the violation as file:line:col: rule: detail.
func (v Violation) String() string {
	return fmt.Sprintf("%s:%d:%d: %s: %s", v.File, v.Line, v.Column, v.Rule, v.Detail)
}

// CheckSource checks one Go file. filename is used for positions only.
func CheckSource(filename string, src []byte) ([]Violation, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("forbidcheck: parse %s: %w", filename, err)
	}
	report := func(pos token.Pos, rule, detail string) Violation {
		p := fset.Position(pos)
		return Violation{File: filename, Line: p.Line, Column: p.Column, Rule: rule, Detail: detail}
	}
	vs, timeNames := checkImports(f, report)
	if len(timeNames) > 0 {
		vs = append(vs, checkTimeCalls(f, timeNames, report)...)
	}
	return vs, nil
}

type reporter func(pos token.Pos, rule, detail string) Violation

// checkImports reports math/rand imports and dot imports of time, and returns
// the local names under which package time is visible.
func checkImports(f *ast.File, report reporter) ([]Violation, map[string]bool) {
	var vs []Violation
	timeNames := map[string]bool{}
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue // the parser already validated the literal
		}
		if randPackages[path] {
			vs = append(vs, report(imp.Pos(), RuleMathRand, "import of "+path+"; use platform/rng"))
			continue
		}
		if path != "time" {
			continue
		}
		switch name := localName(imp); name {
		case "_":
		case ".":
			vs = append(vs, report(imp.Pos(), RuleTimeDotImport, `dot import of "time"; use platform/clock`))
		default:
			timeNames[name] = true
		}
	}
	return vs, timeNames
}

func localName(imp *ast.ImportSpec) string {
	if imp.Name != nil {
		return imp.Name.Name
	}
	return "time"
}

// checkTimeCalls reports every reference X.Now/Since/Until where X is a name
// bound to package time. References, not just calls, are caught (f := time.Now).
func checkTimeCalls(f *ast.File, timeNames map[string]bool, report reporter) []Violation {
	var vs []Violation
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || !wallClockFuncs[sel.Sel.Name] {
			return true
		}
		if x, ok := sel.X.(*ast.Ident); ok && timeNames[x.Name] {
			detail := x.Name + "." + sel.Sel.Name + " reads the wall clock; use platform/clock"
			vs = append(vs, report(sel.Pos(), RuleTimeNow, detail))
		}
		return true
	})
	return vs
}

// CheckDirs walks each of dirs (relative to root) recursively and checks every
// non-test .go file, skipping testdata and hidden directories. A missing
// directory is an error so a rename cannot silently disable the check.
func CheckDirs(root string, dirs []string) ([]Violation, error) {
	var all []Violation
	for _, d := range dirs {
		base := filepath.Join(root, filepath.FromSlash(d))
		if _, err := os.Stat(base); err != nil {
			return nil, fmt.Errorf("forbidcheck: scan dir: %w", err)
		}
		err := filepath.WalkDir(base, func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e.IsDir() {
				return skipDir(path, base, e.Name())
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			vs, err := checkFile(path)
			all = append(all, vs...)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return all, nil
}

func skipDir(path, base, name string) error {
	if path != base && (name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
		return filepath.SkipDir
	}
	return nil
}

func checkFile(path string) ([]Violation, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("forbidcheck: read %s: %w", path, err)
	}
	return CheckSource(path, src)
}
