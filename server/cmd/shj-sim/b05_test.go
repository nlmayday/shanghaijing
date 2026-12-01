package main

import (
	"strings"
	"testing"
)

// shj-sim duel -b05 (P1-D18): the CBT-B05 report over a grid narrowed by
// -bands, -ends, -manuals, -opening, -terrain and -policy; bad variant
// values are usage errors.
func TestDuelB05Flags(t *testing.T) {
	out, code := run(t, "duel", "-b05", "-seeds", "1", "-bands", "G1", "-ends", "MID", "-manuals", "qmj_sha,bcd_du",
		"-opening", "far", "-terrain", "obstacle", "-policy", "fixed,high", "-parts", "same")
	if code != 0 {
		t.Fatalf("duel -b05 exit %d: %s", code, out)
	}
	for _, want := range []string{"# shj-sim duel -b05", "同档对局", "例外判定", "far | obstacle | high"} {
		if !strings.Contains(out, want) {
			t.Fatalf("B05 report lacks %q:\n%s", want, out)
		}
	}
	for _, bad := range [][]string{{"-opening", "middle"}, {"-terrain", "lava"}, {"-policy", "smart"}, {"-parts", "everything"}} {
		if o, code := run(t, append([]string{"duel", "-b05", "-seeds", "1"}, bad...)...); code != exitUsage {
			t.Errorf("%v: exit %d (%s), want usage", bad, code, o)
		}
	}
}
