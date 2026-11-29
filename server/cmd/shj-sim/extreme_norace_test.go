//go:build !race

package main

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// shj-sim extreme covers the eight manuals, is byte-stable for a seed and
// its replay IDs reproduce (P1-D19). Not under -race: 96 builds with their
// selection runs are too slow for the race detector; the sim package's
// extreme tests run one manual there.
func TestExtremeCommand(t *testing.T) {
	a, code := run(t, "extreme", "-seed", "3", "-seeds", "1")
	if code != 0 {
		t.Fatalf("extreme exit %d: %s", code, a)
	}
	b, _ := run(t, "extreme", "-seed", "3", "-seeds", "1")
	if sim.StripGenerated(a) != sim.StripGenerated(b) {
		t.Fatal("two extreme runs differ")
	}
	for _, want := range []string{"# shj-sim extreme", "种子：3", "覆盖项：", "各功法汇总", "越过硬上限", "合法性核对", "未覆盖："} {
		if !strings.Contains(a, want) {
			t.Fatalf("extreme report lacks %q", want)
		}
	}
	i := strings.Index(a, "extreme:")
	if i < 0 {
		t.Fatal("no replay ID")
	}
	id := strings.Fields(strings.ReplaceAll(a[i:], "|", " "))[0]
	x, code := run(t, "replay", id)
	if code != 0 || !strings.Contains(x, "事件哈希：") {
		t.Fatalf("replay %s exit %d: %s", id, code, x)
	}
}
