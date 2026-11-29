package importcheck

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

var contentCases = []struct {
	name string
	dir  string
	file string
	imps []string
	want []string // rule per violation, in source order
}{
	{"content std api rules platform", "internal/content/skill/qingming", "a.go",
		[]string{"fmt", fixtureModule + "/internal/world/combat/api", fixtureModule + "/internal/rules/combat", fixtureModule + "/internal/rules/num", fixtureModule + "/internal/platform/rng"}, nil},
	{"content imports content", "internal/content/equip/sets", "a.go", []string{fixtureModule + "/internal/content/skill/common"}, nil},
	{"content imports world internals", "internal/content/skill", "a.go", []string{fixtureModule + "/internal/world/zone"}, []string{RuleContentImport}},
	{"content imports combat kernel", "internal/content/skill", "a.go", []string{fixtureModule + "/internal/world/combat"}, []string{RuleContentImport}},
	{"api prefix is not a subtree", "internal/content/skill", "a.go", []string{fixtureModule + "/internal/world/combat/apix"}, []string{RuleContentImport}},
	{"content imports gamedata", "internal/content/soul", "a.go", []string{fixtureModule + "/internal/gamedata"}, []string{RuleContentImport}},
	{"content imports protocol", "internal/content/soul", "a.go", []string{fixtureModule + "/internal/gen/pb/shj/v1"}, []string{RuleContentImport}},
	{"content imports third party", "internal/content/soul", "a.go", []string{"github.com/x/y"}, []string{RuleContentImport}},
	{"content non-test imports combattest", "internal/content/skill", "a.go", []string{fixtureModule + "/internal/world/combat/combattest"}, []string{RuleContentImport}},
	{"content test imports combattest", "internal/content/skill", "a_test.go", []string{fixtureModule + "/internal/world/combat/combattest"}, nil},
	{"content test imports world", "internal/content/skill", "a_test.go", []string{fixtureModule + "/internal/world/zone"}, []string{RuleContentImport}},
	{"world imports content", "internal/world/combat", "a.go", []string{fixtureModule + "/internal/content/skill/qingming"}, []string{RuleContentUser}},
	{"world test imports content", "internal/world/combat", "a_test.go", []string{fixtureModule + "/internal/content/skill"}, []string{RuleContentUser}},
	{"domain imports content root", "internal/domain", "a.go", []string{fixtureModule + "/internal/content"}, []string{RuleContentUser}},
	{"content prefix is not content", "internal/world", "a.go", []string{fixtureModule + "/internal/contentx"}, nil},
	{"world imports api", "internal/world/zone", "a.go", []string{fixtureModule + "/internal/world/combat/api"}, nil},
	{"two violations", "internal/content/skill", "a.go", []string{fixtureModule + "/internal/gamedata", "golang.org/x/exp/slices"}, []string{RuleContentImport, RuleContentImport}},
}

func TestCheckContentSourceCases(t *testing.T) {
	cfg := DefaultContentConfig(fixtureModule)
	for _, tc := range contentCases {
		t.Run(tc.name, func(t *testing.T) {
			vs, err := CheckContentSource(cfg, tc.dir, tc.file, src(tc.imps...))
			if err != nil {
				t.Fatalf("CheckContentSource: %v", err)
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

func TestCheckContentSourceParseError(t *testing.T) {
	if _, err := CheckContentSource(DefaultContentConfig(fixtureModule), "internal/content", "bad.go", []byte("package p\nimport (")); err == nil {
		t.Fatal("want parse error")
	}
}

// The fixture proves the tree scan covers content source and test files,
// non-content users of content, skips testdata, and accepts legal imports.
func TestCheckContentTreeFixture(t *testing.T) {
	root := filepath.Join("testdata", "contenttree")
	vs, err := CheckContentTree(root, DefaultContentConfig(fixtureModule))
	if err != nil {
		t.Fatalf("CheckContentTree: %v", err)
	}
	var got []string
	for _, v := range vs {
		rel, err := filepath.Rel(root, v.File)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, filepath.ToSlash(rel)+":"+v.Rule+":"+v.Import)
	}
	sort.Strings(got)
	want := []string{
		"internal/content/equip/third.go:" + RuleContentImport + ":github.com/x/y",
		"internal/content/skill/bad/bad.go:" + RuleContentImport + ":" + fixtureModule + "/internal/world/zone",
		"internal/content/soul/soul.go:" + RuleContentImport + ":" + fixtureModule + "/internal/world/combat/combattest",
		"internal/content/soul/soul_test.go:" + RuleContentImport + ":" + fixtureModule + "/internal/gamedata",
		"internal/domain/domain.go:" + RuleContentUser + ":" + fixtureModule + "/internal/content",
		"internal/world/combat/kernel.go:" + RuleContentUser + ":" + fixtureModule + "/internal/content/skill/ok",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestCheckContentTreeMissingContentDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "internal", "world"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckContentTree(dir, DefaultContentConfig(fixtureModule)); err == nil {
		t.Fatal("missing content dir: want error")
	}
}

// contentLineDirs are the F-line directories P1-S06 creates; the real-tree
// scan fails if one disappears so the check cannot silently cover less.
var contentLineDirs = []string{"skill", "equip", "soul"}

// TestRealTreeContentDirection is the enforcement run on the real tree; it
// is part of `go test ./...`, which `make check` runs.
func TestRealTreeContentDirection(t *testing.T) {
	root := moduleRoot(t)
	cfg := DefaultContentConfig(modulePath(t, root))
	for _, d := range contentLineDirs {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(cfg.ContentDir), d)); err != nil {
			t.Errorf("content directory %s: %v", d, err)
		}
	}
	vs, err := CheckContentTree(root, cfg)
	if err != nil {
		t.Fatalf("CheckContentTree(%s): %v", root, err)
	}
	for _, v := range vs {
		t.Errorf("content import direction: %s", v)
	}
}
