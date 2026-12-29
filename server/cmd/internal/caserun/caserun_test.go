package caserun_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/caserun"
)

// qmjCase is the committed swordsman case of P1-D17: its band expectation
// catches a wrong coefficient, its formula expectation survives tuning.
const qmjCase = "server/internal/content/skill/qingming/testdata/qmj_a3_dummy.testcase.yaml"

// qmjCaseID is the id written in qmjCase.
const qmjCaseID = "qingming.qmj_a3_dummy"

// qmjSkill is the skill the case casts; its row is edited below.
const qmjSkill = "qmj_a3"

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..")
}

func TestDiscoverFindsCommittedCases(t *testing.T) {
	paths, err := caserun.Discover(repoRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range paths {
		rel, _ := filepath.Rel(repoRoot(t), p)
		s := filepath.ToSlash(rel)
		if s == qmjCase {
			found = true
		}
		if strings.Contains(s, "node_modules/") || strings.HasPrefix(s, ".") || strings.Contains(s, "/.") {
			t.Errorf("scanned a skipped directory: %s", p)
		}
	}
	if !found {
		t.Fatalf("%s not discovered in %v", qmjCase, paths)
	}
}

func TestEveryRepoCasePasses(t *testing.T) {
	paths, err := caserun.Discover(repoRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	reg := registry(t)
	for _, p := range paths {
		if r := caserun.Run(p, caserun.Options{Registry: reg}); r.Err != "" {
			t.Errorf("%s (%s): %s", r.ID, p, r.Err)
		}
	}
}

func TestConfigHashMismatchWarnsAndStillRuns(t *testing.T) {
	doc := readCase(t, filepath.Join(repoRoot(t), qmjCase))
	other := strings.Repeat("ab", 32)
	cfg := doc["config"].(map[string]any)
	cfg["config_hash"], cfg["on_mismatch"] = other, "warn"
	r := caserun.Run(writeCase(t, doc), caserun.Options{Registry: registry(t)})
	if r.Err != "" {
		t.Fatalf("a mismatch must still execute and pass: %s", r.Err)
	}
	if !strings.Contains(strings.Join(r.Warnings, "\n"), other) {
		t.Fatalf("no mismatch warning: %q", r.Warnings)
	}
	cfg["on_mismatch"] = "fail"
	if r := caserun.Run(writeCase(t, doc), caserun.Options{Registry: registry(t)}); r.Err == "" {
		t.Fatalf("on_mismatch fail passed")
	}
}

// TestFormulaCaseSurvivesCoefficientChange changes the skill's coefficient
// in a copy of data/config: the case with only "equals the formula
// library" expectations passes unchanged, the committed case, whose band
// pins the observed damage per second, fails and is named.
func TestFormulaCaseSurvivesCoefficientChange(t *testing.T) {
	root := repoRoot(t)
	cfg := retunedConfig(t, root, qmjSkill)
	reg := registry(t)

	doc := readCase(t, filepath.Join(root, qmjCase))
	all := doc["expect"].([]any)
	var formulaOnly []any
	for _, e := range all {
		if _, ok := e.(map[string]any)["equals_formula"]; ok {
			formulaOnly = append(formulaOnly, e)
		}
	}
	if len(formulaOnly) == 0 || len(formulaOnly) == len(all) {
		t.Fatalf("the committed case needs formula and band expectations, has %v", all)
	}
	doc["expect"] = formulaOnly
	p := writeCase(t, doc)
	if r := caserun.Run(p, caserun.Options{Registry: reg}); r.Err != "" {
		t.Fatalf("formula-only case on the current config: %s", r.Err)
	}
	if r := caserun.Run(p, caserun.Options{Registry: reg, ConfigDir: cfg}); r.Err != "" {
		t.Fatalf("formula-only case after changing %s: %s", qmjSkill, r.Err)
	}

	r := caserun.Run(filepath.Join(root, qmjCase), caserun.Options{Registry: reg, ConfigDir: cfg})
	if r.Err == "" || r.ID != qmjCaseID {
		t.Fatalf("the committed case passed with a wrong %s coefficient: %+v", qmjSkill, r)
	}
	if !strings.Contains(r.Err, "dps") {
		t.Fatalf("the failure does not name the band: %s", r.Err)
	}
}

func readCase(t *testing.T, p string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func writeCase(t *testing.T, doc map[string]any) string {
	t.Helper()
	b, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "case.testcase.yaml")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}
