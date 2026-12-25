package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUsage(t *testing.T) {
	t.Setenv("SHJ_DATABASE_URL", "")
	var out, errb bytes.Buffer
	if code := runMain(nil, &out, &errb); code != exitUsage {
		t.Fatalf("no command: %d", code)
	}
	if code := runMain([]string{"nope"}, &out, &errb); code != exitUsage {
		t.Fatalf("unknown command: %d", code)
	}
	if code := runMain([]string{"db", "-config", filepath.Join("..", "..", "..", "data", "config")}, &out, &errb); code != exitBlocked {
		t.Fatalf("db without a URL: %d (%s)", code, errb.String())
	}
}

// The offline command writes the Markdown report and exits 0 when the
// report says 与基线一致.
func TestOfflineCommand(t *testing.T) {
	out := filepath.Join(t.TempDir(), "loot-check.md")
	var stdout, stderr bytes.Buffer
	code := runMain([]string{"offline", "-config", filepath.Join("..", "..", "..", "data", "config"),
		"-deaths", fmt.Sprint(smallRun()), "-tail-cap", fmt.Sprint(smallRun()), "-out", out}, &stdout, &stderr)
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if code != exitOK || !strings.Contains(string(b), VerdictConsistent) {
		t.Fatalf("exit %d, stderr %s\n%s", code, stderr.String(), b)
	}
}
