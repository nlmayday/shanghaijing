// Package importcheck enforces the import direction of the formula library
// (AGENTS.md §5; docs/tasks/P0/README.md P0-S04). It parses Go source with
// go/parser; the scan of the real tree runs as a test of this package, so
// `go test ./...` (and therefore `make check`) enforces it.
//
// Rules, for every .go file under internal/rules (test files included,
// testdata and hidden directories skipped):
//
//   - Imports outside the module must be standard library (first path
//     element without a dot).
//   - Imports inside the module must be under internal/platform or
//     internal/rules. Everything else (gamedata, world, domain, persist,
//     asset, gateway, api, gmapi, account, telemetry, cmd, ...) is rejected.
//   - Base packages (num, build, contract) sit below every formula package:
//     they may import only the standard library, platform and other base
//     packages. This keeps shared vocabulary free of formula code and rules
//     out cycles through it.
package importcheck

import (
	"fmt"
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
	RuleNonStd             = "non-std-import"       // third-party import
	RuleForbiddenInternal  = "forbidden-internal"   // module package outside platform/ and rules/
	RuleBaseImportsFormula = "base-imports-formula" // num/build/contract importing a formula package
)

// Config locates the formula tree inside a module.
type Config struct {
	ModulePath   string   // module path from go.mod
	RulesDir     string   // formula root relative to the module root, slash-separated
	PlatformDir  string   // shared platform root relative to the module root
	BasePackages []string // top-level directories under RulesDir that form the base layer
}

// DefaultConfig returns the repository layout for modulePath.
func DefaultConfig(modulePath string) Config {
	return Config{
		ModulePath:   modulePath,
		RulesDir:     "internal/rules",
		PlatformDir:  "internal/platform",
		BasePackages: []string{"num", "build", "contract"},
	}
}

// Violation is one illegal import.
type Violation struct {
	File   string
	Line   int
	Column int
	Rule   string
	Import string
	Detail string
}

// String formats the violation as file:line:col: rule: import: detail.
func (v Violation) String() string {
	return fmt.Sprintf("%s:%d:%d: %s: %s: %s", v.File, v.Line, v.Column, v.Rule, v.Import, v.Detail)
}

// CheckSource checks the imports of one file. pkg is the file's directory
// relative to cfg.RulesDir, slash-separated (e.g. "loot", "item/band").
func CheckSource(cfg Config, pkg, filename string, src []byte) ([]Violation, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("importcheck: parse %s: %w", filename, err)
	}
	var vs []Violation
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue // the parser already validated the literal
		}
		rule, detail := cfg.classify(pkg, path)
		if rule == "" {
			continue
		}
		p := fset.Position(imp.Pos())
		vs = append(vs, Violation{File: filename, Line: p.Line, Column: p.Column, Rule: rule, Import: path, Detail: detail})
	}
	return vs, nil
}

// classify returns the violated rule and a detail message, or "" if path is
// a legal import for a file in pkg.
func (cfg Config) classify(pkg, path string) (rule, detail string) {
	rel, inModule := cfg.moduleRel(path)
	if !inModule {
		if isStd(path) {
			return "", ""
		}
		return RuleNonStd, "formula packages use the standard library only"
	}
	if underDir(rel, cfg.PlatformDir) {
		return "", ""
	}
	target, ok := cutDir(rel, cfg.RulesDir)
	if !ok {
		return RuleForbiddenInternal, "formula packages must not import " + rel
	}
	if cfg.isBase(pkg) && !cfg.isBase(target) {
		return RuleBaseImportsFormula, "base package " + pkg + " must not import formula package " + target
	}
	return "", ""
}

func (cfg Config) moduleRel(path string) (string, bool) {
	if path == cfg.ModulePath {
		return "", true
	}
	return strings.CutPrefix(path, cfg.ModulePath+"/")
}

func (cfg Config) isBase(pkg string) bool {
	top, _, _ := strings.Cut(pkg, "/")
	for _, b := range cfg.BasePackages {
		if top == b {
			return true
		}
	}
	return false
}

func isStd(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}

func underDir(rel, dir string) bool {
	_, ok := cutDir(rel, dir)
	return ok
}

// cutDir returns rel relative to dir when rel is dir or below it.
func cutDir(rel, dir string) (string, bool) {
	if rel == dir {
		return "", true
	}
	return strings.CutPrefix(rel, dir+"/")
}

// CheckTree scans every .go file under root/cfg.RulesDir. A missing rules
// directory is an error so a rename cannot silently disable the check.
func CheckTree(root string, cfg Config) ([]Violation, error) {
	base := filepath.Join(root, filepath.FromSlash(cfg.RulesDir))
	if _, err := os.Stat(base); err != nil {
		return nil, fmt.Errorf("importcheck: rules dir: %w", err)
	}
	var all []Violation
	err := filepath.WalkDir(base, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			return skipDir(path, base, e.Name())
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		vs, err := checkFile(cfg, base, path)
		all = append(all, vs...)
		return err
	})
	if err != nil {
		return nil, err
	}
	return all, nil
}

func skipDir(path, base, name string) error {
	if path != base && (name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
		return filepath.SkipDir
	}
	return nil
}

func checkFile(cfg Config, base, path string) ([]Violation, error) {
	rel, err := filepath.Rel(base, filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("importcheck: %s: %w", path, err)
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("importcheck: read %s: %w", path, err)
	}
	return CheckSource(cfg, filepath.ToSlash(rel), path, src)
}
