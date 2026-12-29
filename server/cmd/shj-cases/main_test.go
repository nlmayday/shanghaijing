package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const qmjCase = "server/internal/content/skill/qingming/testdata/qmj_a3_dummy.testcase.yaml"

func repoRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..")
}

// caseRoot is a temporary repository root holding one copy of the
// committed swordsman case, with old replaced by repl.
func caseRoot(t *testing.T, old, repl string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(), qmjCase))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte(old)) {
		t.Fatalf("%q not in the case", old)
	}
	root := t.TempDir()
	dir := filepath.Join(root, "content", "x", "testdata")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "x.testcase.yaml"), bytes.Replace(b, []byte(old), []byte(repl), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestRepoCasesPass(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"-root", repoRoot()}, &out); code != exitOK {
		t.Fatalf("exit %d:\n%s", code, out.String())
	}
	// PASS, or WARN when only the config hash drifted since the case was
	// written (any data commit does that); a failed case already fails the
	// exit code above.
	if !strings.Contains(out.String(), "PASS qingming.qmj_a3_dummy") &&
		!strings.Contains(out.String(), "WARN qingming.qmj_a3_dummy") {
		t.Fatalf("committed case not reported:\n%s", out.String())
	}
}

func TestFailingCaseIsNamed(t *testing.T) {
	root := caseRoot(t, "min: 27, max: 41", "min: 1000, max: 2000")
	var out bytes.Buffer
	code := run([]string{"-root", root, "-config", filepath.Join(repoRoot(), "data", "config")}, &out)
	if code != exitFail {
		t.Fatalf("exit %d, want %d:\n%s", code, exitFail, out.String())
	}
	s := out.String()
	if !strings.Contains(s, "FAIL qingming.qmj_a3_dummy") || !strings.Contains(s, "x.testcase.yaml") || !strings.Contains(s, "dps") {
		t.Fatalf("failure does not name the case:\n%s", s)
	}
}

func TestMismatchIsWarnedNotFailed(t *testing.T) {
	root := caseRoot(t, "dc508331", "ffffffff")
	var out bytes.Buffer
	code := run([]string{"-root", root, "-config", filepath.Join(repoRoot(), "data", "config")}, &out)
	if code != exitOK || !strings.Contains(out.String(), "WARN qingming.qmj_a3_dummy") {
		t.Fatalf("exit %d:\n%s", code, out.String())
	}
}

func TestEmptyRootFails(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"-root", t.TempDir()}, &out); code != exitUsage {
		t.Fatalf("no cases: exit %d, want %d", code, exitUsage)
	}
}
