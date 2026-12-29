package main

import (
	"strings"
	"testing"
)

// shj-sim b05-continuous (P2-F01, ISS-182): the continuous CBT-B05 report
// over a grid narrowed by -bands, -ends and -manuals. Values out of the
// configured ranges are reported, never an error exit.
func TestB05ContinuousCommand(t *testing.T) {
	out, code := run(t, "b05-continuous", "-seeds", "2", "-bands", "G1", "-ends", "MID", "-manuals", "qmj_sha,bcd_du")
	if code != 0 {
		t.Fatalf("b05-continuous exit %d: %s", code, out)
	}
	for _, want := range []string{"# shj-sim b05-continuous", "胜方剩余生命比例", "击杀用时比", "b05.continuous", "G1 | MID | bcd_du | qmj_sha"} {
		if !strings.Contains(out, want) {
			t.Fatalf("report lacks %q:\n%s", want, out)
		}
	}
	if o, code := run(t, "b05-continuous", "-seeds", "1", "-manuals", "qmj_sha"); code != exitUsage {
		t.Errorf("one manual: exit %d (%s), want usage", code, o)
	}
}
