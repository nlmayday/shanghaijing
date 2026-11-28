package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// The combat subcommands run from the formal configuration; the header
// carries the config hash, seed and coverage, and the same seed gives the
// same bytes (P0-D11 测试先行第 3 条, combat commands).
func TestCombatCommandsRun(t *testing.T) {
	a, code := run(t, "rotation", "-seed", "4", "-seeds", "1")
	if code != 0 {
		t.Fatalf("rotation exit %d: %s", code, a)
	}
	b, _ := run(t, "rotation", "-seed", "4", "-seeds", "1")
	if sim.StripGenerated(a) != sim.StripGenerated(b) {
		t.Fatal("two rotation runs differ")
	}
	for _, want := range []string{"# shj-sim rotation", "配置哈希：", "种子：4", "覆盖项：", "60 秒木桩"} {
		if !strings.Contains(a, want) {
			t.Fatalf("rotation report lacks %q:\n%s", want, a)
		}
	}
	if strings.Contains(a, "配置哈希：\n") {
		t.Fatal("empty config hash")
	}
}

// Every reported replay ID reproduces its run: shj-sim replay <ID> prints
// the same event stream twice (P0-D11 测试先行第 4 条).
func TestMatrixReplayIDs(t *testing.T) {
	dir := t.TempDir()
	js := filepath.Join(dir, "matrix.json")
	if out, code := run(t, "matrix", "-seed", "2", "-seeds", "1", "-json", js, "-out", filepath.Join(dir, "matrix.md")); code != 0 {
		t.Fatalf("matrix exit %d: %s", code, out)
	}
	raw, err := os.ReadFile(js)
	if err != nil {
		t.Fatal(err)
	}
	var rep sim.Report
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatal(err)
	}
	cells := rep.Sections[0]
	id := cells.Rows[0][len(cells.Rows[0])-1]
	if !strings.HasPrefix(id, "matrix:") {
		t.Fatalf("replay column %q", id)
	}
	x, code := run(t, "replay", id)
	if code != 0 {
		t.Fatalf("replay exit %d: %s", code, x)
	}
	y, _ := run(t, "replay", id)
	if sim.StripGenerated(x) != sim.StripGenerated(y) || !strings.Contains(x, "事件哈希：") {
		t.Fatalf("replay not reproducible:\n%s", x)
	}
	if _, code := run(t, "replay"); code != exitUsage {
		t.Fatalf("replay without ID exit %d", code)
	}
}
