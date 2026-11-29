package forbidcheck

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// sourceCases: each want entry is "line:rule".
var sourceCases = []struct {
	name string
	src  string
	want []string
}{
	{"plain time.Now call", `package p
import "time"
func f() { _ = time.Now() }
`, []string{"3:" + RuleTimeNow}},
	{"aliased time import", `package p
import t "time"
func f() { _ = t.Now() }
`, []string{"3:" + RuleTimeNow}},
	{"time.Now as value", `package p
import "time"
var now = time.Now
`, []string{"3:" + RuleTimeNow}},
	{"since and until", `package p
import "time"
func f(x time.Time) {
	_ = time.Since(x)
	_ = time.Until(x)
}
`, []string{"4:" + RuleTimeNow, "5:" + RuleTimeNow}},
	{"dot import of time", `package p
import . "time"
func f() { _ = Now() }
`, []string{"2:" + RuleTimeDotImport}},
	{"math/rand", `package p
import "math/rand"
func f() int { return rand.Int() }
`, []string{"2:" + RuleMathRand}},
	{"math/rand/v2 aliased", `package p
import r "math/rand/v2"
func f() int { return r.Int() }
`, []string{"2:" + RuleMathRand}},
	{"blank math/rand", `package p
import _ "math/rand"
`, []string{"2:" + RuleMathRand}},
	{"allowed time use", `package p
import "time"
func f(d time.Duration) time.Time { return time.Unix(0, 0).Add(d) }
`, nil},
	{"Now on another identifier", `package p
type c struct{}
func (c) Now() int { return 0 }
var time c
var x = time.Now()
`, nil},
	{"crypto/rand is fine", `package p
import "crypto/rand"
var _ = rand.Reader
`, nil},
}

func TestCheckSourceCases(t *testing.T) {
	for _, tc := range sourceCases {
		t.Run(tc.name, func(t *testing.T) {
			vs, err := CheckSource("x.go", []byte(tc.src))
			if err != nil {
				t.Fatalf("CheckSource: %v", err)
			}
			got := make([]string, 0, len(vs))
			for _, v := range vs {
				got = append(got, strconv.Itoa(v.Line)+":"+v.Rule)
			}
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCheckSourceParseError(t *testing.T) {
	if _, err := CheckSource("bad.go", []byte("package p\nfunc {")); err == nil {
		t.Fatal("want parse error")
	}
}

func TestViolationString(t *testing.T) {
	v := Violation{File: "a/b.go", Line: 3, Column: 7, Rule: RuleTimeNow, Detail: "time.Now"}
	if got, want := v.String(), "a/b.go:3:7: time-now: time.Now"; got != want {
		t.Fatalf("String()=%q, want %q", got, want)
	}
}

// The fixture tree mirrors the server layout. Only gameplay dirs are scanned,
// test files and testdata are skipped.
func TestCheckDirsFixtureTree(t *testing.T) {
	root := filepath.Join("testdata", "tree")
	vs, err := CheckDirs(root, DefaultDirs)
	if err != nil {
		t.Fatalf("CheckDirs: %v", err)
	}
	var got []string
	for _, v := range vs {
		rel, err := filepath.Rel(root, v.File)
		if err != nil {
			t.Fatalf("Rel: %v", err)
		}
		got = append(got, filepath.ToSlash(rel)+":"+v.Rule)
	}
	sort.Strings(got)
	want := []string{
		"internal/content/skill/now.go:" + RuleTimeNow,
		"internal/domain/market/since.go:" + RuleTimeNow,
		"internal/rules/combat/rand.go:" + RuleMathRand,
		"internal/world/alias.go:" + RuleTimeNow,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestCheckDirsErrors(t *testing.T) {
	if _, err := CheckDirs(filepath.Join("testdata", "tree"), []string{"internal/nope"}); err == nil {
		t.Fatal("missing dir: want error")
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "internal", "rules"), 0o755); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "internal", "rules", "broken.go")
	if err := os.WriteFile(bad, []byte("package x\nfunc {"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckDirs(dir, []string{"internal/rules"}); err == nil {
		t.Fatal("unparsable file: want error")
	}
}

// TestRealTreeHasNoForbiddenCalls is the enforcement run. It is part of
// `go test ./...`, which `make check` already runs.
func TestRealTreeHasNoForbiddenCalls(t *testing.T) {
	root := moduleRoot(t)
	vs, err := CheckDirs(root, DefaultDirs)
	if err != nil {
		t.Fatalf("CheckDirs(%s): %v", root, err)
	}
	for _, v := range vs {
		t.Errorf("forbidden call: %s", v)
	}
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
