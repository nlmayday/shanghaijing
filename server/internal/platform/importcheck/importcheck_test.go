package importcheck

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const fixtureModule = "example.com/m"

func src(imports ...string) []byte {
	var b strings.Builder
	b.WriteString("package p\n\nimport (\n")
	for _, imp := range imports {
		b.WriteString("\t\"" + imp + "\"\n")
	}
	b.WriteString(")\n")
	return []byte(b.String())
}

// Every package named in AGENTS.md §5 / P0-S04 as off-limits for formula
// code is rejected, from a formula package and from a base package alike.
func TestForbiddenInternalPackages(t *testing.T) {
	cfg := DefaultConfig(fixtureModule)
	for _, name := range []string{"gamedata", "world", "domain", "persist", "asset", "gateway", "api", "gmapi", "account", "telemetry"} {
		for _, pkg := range []string{"loot", "item/band", "build"} {
			imp := fixtureModule + "/internal/" + name + "/sub"
			vs, err := CheckSource(cfg, pkg, "x.go", src(imp))
			if err != nil {
				t.Fatalf("CheckSource: %v", err)
			}
			if len(vs) != 1 || vs[0].Rule != RuleForbiddenInternal || vs[0].Import != imp {
				t.Fatalf("%s importing %s: got %v", pkg, imp, vs)
			}
		}
	}
}

var sourceCases = []struct {
	name    string
	pkg     string
	imports []string
	want    []string // rule per violation, in source order
}{
	{"std and platform", "combat", []string{"fmt", "math/bits", fixtureModule + "/internal/platform/rng"}, nil},
	{"formula imports formula", "loot", []string{fixtureModule + "/internal/rules/item", fixtureModule + "/internal/rules/soul"}, nil},
	{"formula imports base", "item", []string{fixtureModule + "/internal/rules/num", fixtureModule + "/internal/rules/build", fixtureModule + "/internal/rules/contract"}, nil},
	{"nested formula package", "item/band", []string{fixtureModule + "/internal/rules/forge"}, nil},
	{"base imports base", "build", []string{fixtureModule + "/internal/rules/num", fixtureModule + "/internal/rules/contract"}, nil},
	{"base imports itself (external test)", "contract", []string{fixtureModule + "/internal/rules/contract"}, nil},
	{"base imports formula", "build", []string{fixtureModule + "/internal/rules/item"}, []string{RuleBaseImportsFormula}},
	{"num imports formula", "num", []string{fixtureModule + "/internal/rules/attr/x"}, []string{RuleBaseImportsFormula}},
	{"third party", "pk", []string{"github.com/foo/bar"}, []string{RuleNonStd}},
	{"module root", "pk", []string{fixtureModule}, []string{RuleForbiddenInternal}},
	{"cmd package", "pk", []string{fixtureModule + "/cmd/shj-sim"}, []string{RuleForbiddenInternal}},
	{"two violations", "loot", []string{fixtureModule + "/internal/gamedata", "golang.org/x/exp/slices"}, []string{RuleForbiddenInternal, RuleNonStd}},
}

func TestCheckSourceCases(t *testing.T) {
	cfg := DefaultConfig(fixtureModule)
	for _, tc := range sourceCases {
		t.Run(tc.name, func(t *testing.T) {
			vs, err := CheckSource(cfg, tc.pkg, "x.go", src(tc.imports...))
			if err != nil {
				t.Fatalf("CheckSource: %v", err)
			}
			got := make([]string, 0, len(vs))
			for _, v := range vs {
				got = append(got, v.Rule)
			}
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("got %v, want %v", vs, tc.want)
			}
		})
	}
}

func TestCheckSourceParseError(t *testing.T) {
	if _, err := CheckSource(DefaultConfig(fixtureModule), "loot", "bad.go", []byte("package p\nimport (")); err == nil {
		t.Fatal("want parse error")
	}
}

func TestViolationString(t *testing.T) {
	v := Violation{File: "a/b.go", Line: 3, Column: 2, Rule: RuleNonStd, Import: "x.org/y", Detail: "d"}
	if got, want := v.String(), "a/b.go:3:2: non-std-import: x.org/y: d"; got != want {
		t.Fatalf("String()=%q, want %q", got, want)
	}
}

// The fixture proves the tree scan catches violations in source and test
// files, skips testdata, and accepts legal imports.
func TestCheckTreeFixture(t *testing.T) {
	root := filepath.Join("testdata", "tree")
	vs, err := CheckTree(root, DefaultConfig(fixtureModule))
	if err != nil {
		t.Fatalf("CheckTree: %v", err)
	}
	var got []string
	for _, v := range vs {
		rel, err := filepath.Rel(root, v.File)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, filepath.ToSlash(rel)+":"+v.Rule)
	}
	sort.Strings(got)
	want := []string{
		"internal/rules/build/build.go:" + RuleBaseImportsFormula,
		"internal/rules/item/band/band.go:" + RuleForbiddenInternal,
		"internal/rules/loot/loot.go:" + RuleForbiddenInternal,
		"internal/rules/loot/loot_test.go:" + RuleForbiddenInternal,
		"internal/rules/pk/third.go:" + RuleNonStd,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestCheckTreeErrors(t *testing.T) {
	if _, err := CheckTree(t.TempDir(), DefaultConfig(fixtureModule)); err == nil {
		t.Fatal("missing rules dir: want error")
	}
	dir := t.TempDir()
	rules := filepath.Join(dir, "internal", "rules", "loot")
	if err := os.MkdirAll(rules, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rules, "broken.go"), []byte("package x\nimport ("), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckTree(dir, DefaultConfig(fixtureModule)); err == nil {
		t.Fatal("unparsable file: want error")
	}
}

// contractPackages are the packages P0-S04 creates; the scan fails if one is
// renamed or missing so the check cannot silently cover less.
var contractPackages = []string{
	"attr", "combat", "combat/timeline", "skill", "loot", "pk",
	"realm", "item", "item/band", "forge", "soul", "econ",
	"num", "build", "contract",
}

// TestRealTreeImportDirection is the enforcement run on the real tree; it is
// part of `go test ./...`, which `make check` runs.
func TestRealTreeImportDirection(t *testing.T) {
	root := moduleRoot(t)
	cfg := DefaultConfig(modulePath(t, root))
	for _, pkg := range contractPackages {
		dir := filepath.Join(root, filepath.FromSlash(cfg.RulesDir), filepath.FromSlash(pkg))
		if !hasSource(t, dir) {
			t.Errorf("contract package %s has no non-test .go file", pkg)
		}
	}
	vs, err := CheckTree(root, cfg)
	if err != nil {
		t.Fatalf("CheckTree(%s): %v", root, err)
	}
	for _, v := range vs {
		t.Errorf("import direction: %s", v)
	}
}

func hasSource(t *testing.T, dir string) bool {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range matches {
		if !strings.HasSuffix(m, "_test.go") {
			return true
		}
	}
	return false
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above test directory")
		}
		dir = parent
	}
}

func modulePath(t *testing.T, root string) string {
	t.Helper()
	f, err := os.Open(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "module "); ok {
			return strings.TrimSpace(rest)
		}
	}
	t.Fatal("module line not found in go.mod")
	return ""
}
