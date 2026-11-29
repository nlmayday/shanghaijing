package importcheck

// Content import direction (P1-S06; docs/architecture/combat-and-items.md
// §10; AGENTS.md §5):
//
//   - Files under internal/content import only the standard library,
//     internal/world/combat/api, internal/rules/**, internal/platform/** and
//     other content packages. Test files may also import the combattest
//     fixture (internal/world/combat/combattest).
//   - No package under internal/ outside content imports content: the world
//     reaches behaviour modules only through the api registry, and modules
//     are wired in cmd (cmd/shj-gameserver), which this check does not scan.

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

// Rule names for the content checks.
const (
	RuleContentImport = "content-import" // content importing outside its allowed set
	RuleContentUser   = "content-user"   // internal package importing content
)

// ContentConfig locates the content tree and its allowed imports.
type ContentConfig struct {
	ModulePath  string
	InternalDir string   // scanned root, relative to the module root
	ContentDir  string   // content root
	Allowed     []string // directories content may import (and their subtrees)
	TestAllowed []string // additionally allowed in _test.go files
}

// DefaultContentConfig returns the repository layout for modulePath.
func DefaultContentConfig(modulePath string) ContentConfig {
	return ContentConfig{
		ModulePath:  modulePath,
		InternalDir: "internal",
		ContentDir:  "internal/content",
		Allowed:     []string{"internal/world/combat/api", "internal/rules", "internal/platform"},
		TestAllowed: []string{"internal/world/combat/combattest"},
	}
}

// CheckContentSource checks one file. dir is the file's directory relative
// to the module root, slash-separated (e.g. "internal/content/skill/qingming").
func CheckContentSource(cfg ContentConfig, dir, filename string, src []byte) ([]Violation, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("importcheck: parse %s: %w", filename, err)
	}
	inContent := underDir(dir, cfg.ContentDir)
	isTest := strings.HasSuffix(filename, "_test.go")
	var vs []Violation
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue // the parser already validated the literal
		}
		rule, detail := cfg.classifyContent(inContent, isTest, path)
		if rule == "" {
			continue
		}
		p := fset.Position(imp.Pos())
		vs = append(vs, Violation{File: filename, Line: p.Line, Column: p.Column, Rule: rule, Import: path, Detail: detail})
	}
	return vs, nil
}

func (cfg ContentConfig) classifyContent(inContent, isTest bool, path string) (rule, detail string) {
	rel, inModule := strings.CutPrefix(path, cfg.ModulePath+"/")
	if !inContent {
		if inModule && underDir(rel, cfg.ContentDir) {
			return RuleContentUser, "only cmd may import " + cfg.ContentDir + "; the world uses content through the api registry"
		}
		return "", ""
	}
	if !inModule {
		if path != cfg.ModulePath && isStd(path) {
			return "", ""
		}
		return RuleContentImport, "content uses no third-party packages"
	}
	allowed := append([]string{cfg.ContentDir}, cfg.Allowed...)
	if isTest {
		allowed = append(allowed, cfg.TestAllowed...)
	}
	for _, d := range allowed {
		if underDir(rel, d) {
			return "", ""
		}
	}
	return RuleContentImport, "content may import only " + strings.Join(cfg.Allowed, ", ") +
		" (tests also " + strings.Join(cfg.TestAllowed, ", ") + ")"
}

// CheckContentTree scans every .go file under root/cfg.InternalDir. A
// missing content directory is an error so a rename cannot silently disable
// the check.
func CheckContentTree(root string, cfg ContentConfig) ([]Violation, error) {
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(cfg.ContentDir))); err != nil {
		return nil, fmt.Errorf("importcheck: content dir: %w", err)
	}
	base := filepath.Join(root, filepath.FromSlash(cfg.InternalDir))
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
		vs, err := checkContentFile(cfg, root, path)
		all = append(all, vs...)
		return err
	})
	if err != nil {
		return nil, err
	}
	return all, nil
}

func checkContentFile(cfg ContentConfig, root, path string) ([]Violation, error) {
	rel, err := filepath.Rel(root, filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("importcheck: %s: %w", path, err)
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("importcheck: read %s: %w", path, err)
	}
	return CheckContentSource(cfg, filepath.ToSlash(rel), path, src)
}
