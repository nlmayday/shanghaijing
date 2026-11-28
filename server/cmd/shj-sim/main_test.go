package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

var data = filepath.Join("..", "..", "..", "data")

func run(t *testing.T, args ...string) (string, int) {
	t.Helper()
	var out bytes.Buffer
	base := []string{"-config", filepath.Join(data, "config"), "-schema", filepath.Join(data, "schema")}
	code := runMain(append(args[:1:1], append(base, args[1:]...)...), &out, &out)
	return out.String(), code
}

// Same command, same seed: byte-identical reports apart from the
// generated-at line (P0-D11 测试先行第 3 条).
func TestSameCommandSameReport(t *testing.T) {
	a, code := run(t, "cost", "-seed", "9")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, a)
	}
	b, _ := run(t, "cost", "-seed", "9")
	if sim.StripGenerated(a) != sim.StripGenerated(b) {
		t.Fatal("two runs differ")
	}
	if !strings.Contains(a, "| 20 | 1147 | 13764 | 55056 |") || !strings.Contains(a, "种子：9") {
		t.Fatalf("report:\n%s", a)
	}
}

// --override only affects its own run and the header lists it (P0-D11 测试先行
// 第 5 条); data/config is untouched.
func TestOverrideOnlyThisRun(t *testing.T) {
	file := filepath.Join(data, "config", "prod", "params", "PROD-ENHANCE-LEVELS-V1.yaml")
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	base, _ := run(t, "cost", "-seed", "1")
	ov, code := run(t, "cost", "-seed", "1", "-override", "param:PROD-ENHANCE-LEVELS-V1/node_ref_attack=800")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, ov)
	}
	if !strings.Contains(ov, "`param:PROD-ENHANCE-LEVELS-V1/node_ref_attack=800`") || strings.Contains(ov, "| 20 | 1147 | 13764 | 55056 |") {
		t.Fatalf("override report:\n%s", ov)
	}
	again, _ := run(t, "cost", "-seed", "1")
	if sim.StripGenerated(again) != sim.StripGenerated(base) {
		t.Fatal("override leaked into the next run")
	}
	after, _ := os.ReadFile(file)
	if !bytes.Equal(before, after) {
		t.Fatal("data/config changed")
	}
}

func TestJSONOutputAndBlockedCommands(t *testing.T) {
	dir := t.TempDir()
	if out, code := run(t, "cost", "-json", filepath.Join(dir, "cost.json")); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "cost.json")); err != nil || !bytes.Contains(b, []byte(`"command": "cost"`)) {
		t.Fatalf("json %s %v", b, err)
	}
	out, code := run(t, "arbitrage")
	if code != exitBlocked || !strings.Contains(out, "等数据") {
		t.Fatalf("arbitrage: exit %d %s", code, out)
	}
	if _, code := run(t, "nope"); code != exitUsage {
		t.Fatalf("unknown command exit %d", code)
	}
}
