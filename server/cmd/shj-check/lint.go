package main

import (
	"bufio"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/platform/forbidcheck"
	"github.com/nlmayday/shanghaijing/server/internal/platform/importcheck"
)

// edgePackages are the entry layers nobody else may import (AGENTS.md §5:
// "谁也不依赖 gateway、api、gmapi"). Only cmd and the package itself may.
var edgePackages = []string{"internal/gateway", "internal/api", "internal/gmapi"}

// domainForbidden are the packages no domain package may import (AGENTS.md
// §5: world and domain are siblings over rules/asset/gamedata, a domain
// package reaches the world only through an interface it defines itself;
// P2-S04 完成标准). Test files are exempt: the database tests wire the
// real stores to the world's types.
var domainForbidden = []string{"internal/world"}

// assetForbidden: asset is the kernel world and domain both build on, so it
// never imports world either (AGENTS.md §5; P2-S04 完成标准). Test files are
// exempt for the same reason as above.
var assetForbidden = []string{"internal/world"}

// runImports checks the import direction: the formula library rules and
// the content rules (platform/importcheck, P0-S04 and P1-S06) plus the
// edge-layer rule above.
func runImports(args []string, out io.Writer) int {
	root, ok := parseRoot("imports", args, out)
	if !ok {
		return exitUsage
	}
	modPath, err := modulePath(root)
	if err != nil {
		fmt.Fprintf(out, "imports: %v\n", err)
		return exitUsage
	}
	vs, err := importcheck.CheckTree(root, importcheck.DefaultConfig(modPath))
	if err != nil {
		fmt.Fprintf(out, "imports: %v\n", err)
		return exitUsage
	}
	lines := make([]string, 0, len(vs))
	for _, v := range vs {
		lines = append(lines, v.String())
	}
	cvs, err := importcheck.CheckContentTree(root, importcheck.DefaultContentConfig(modPath))
	if err != nil {
		fmt.Fprintf(out, "imports: %v\n", err)
		return exitUsage
	}
	for _, v := range cvs {
		lines = append(lines, v.String())
	}
	layer, err := checkEdgeImports(root, modPath)
	if err != nil {
		fmt.Fprintf(out, "imports: %v\n", err)
		return exitUsage
	}
	return report(out, "imports", append(lines, layer...))
}

// runForbid checks that gameplay code takes time and randomness only through
// platform (AGENTS.md §4).
func runForbid(args []string, out io.Writer) int {
	root, ok := parseRoot("forbid", args, out)
	if !ok {
		return exitUsage
	}
	vs, err := forbidcheck.CheckDirs(root, forbidcheck.DefaultDirs)
	if err != nil {
		fmt.Fprintf(out, "forbid: %v\n", err)
		return exitUsage
	}
	lines := make([]string, 0, len(vs))
	for _, v := range vs {
		lines = append(lines, v.String())
	}
	return report(out, "forbid", lines)
}

func parseRoot(name string, args []string, out io.Writer) (string, bool) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(out)
	root := fs.String("root", ".", "Go module root (the directory holding go.mod)")
	if err := fs.Parse(args); err != nil {
		return "", false
	}
	return *root, true
}

func report(out io.Writer, name string, violations []string) int {
	for _, v := range violations {
		fmt.Fprintln(out, v)
	}
	if len(violations) > 0 {
		fmt.Fprintf(out, "%s: %d violation(s)\n", name, len(violations))
		return exitFail
	}
	return exitOK
}

// modulePath reads the module line of root/go.mod.
func modulePath(root string) (string, error) {
	f, err := os.Open(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", fmt.Errorf("read go.mod: %w", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "module "); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`), nil
		}
	}
	return "", fmt.Errorf("no module line in %s/go.mod", root)
}

// checkEdgeImports scans root/internal for imports of an edge package from
// outside that package.
func checkEdgeImports(root, modPath string) ([]string, error) {
	base := filepath.Join(root, "internal")
	var found []string
	err := filepath.WalkDir(base, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			if p != base && (e.Name() == "testdata" || strings.HasPrefix(e.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		vs, err := edgeViolations(root, modPath, p)
		found = append(found, vs...)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("scan %s: %w", base, err)
	}
	return found, nil
}

func edgeViolations(root, modPath, file string) ([]string, error) {
	rel, err := filepath.Rel(root, filepath.Dir(file))
	if err != nil {
		return nil, err
	}
	own := filepath.ToSlash(rel)
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, nil, parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}
	var vs []string
	for _, imp := range f.Imports {
		ip, _ := strconv.Unquote(imp.Path.Value)
		target, ok := strings.CutPrefix(ip, modPath+"/")
		if !ok {
			continue
		}
		for _, r := range []struct {
			layer, rule string
			forbidden   []string
		}{{"internal/domain", "domain-import", domainForbidden}, {"internal/asset", "asset-import", assetForbidden}} {
			if !underPath(own, r.layer) || strings.HasSuffix(file, "_test.go") {
				continue
			}
			for _, bad := range r.forbidden {
				if underPath(target, bad) {
					pos := fset.Position(imp.Pos())
					vs = append(vs, fmt.Sprintf("%s:%d:%d: %s: %s: %s must not import %s", file, pos.Line, pos.Column,
						r.rule, ip, r.layer, bad))
				}
			}
		}
		for _, edge := range edgePackages {
			if underPath(target, edge) && !underPath(own, edge) {
				pos := fset.Position(imp.Pos())
				vs = append(vs, fmt.Sprintf("%s:%d:%d: edge-import: %s: only cmd may import %s", file, pos.Line, pos.Column, ip, edge))
			}
		}
	}
	return vs, nil
}

func underPath(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, dir+"/")
}
