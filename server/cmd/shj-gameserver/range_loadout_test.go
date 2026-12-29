//go:build shjrange

package main

import (
	"context"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// The range character's node, manual and bar come from SHJ_RANGE_NODE,
// SHJ_RANGE_MANUAL and SHJ_RANGE_BAR (tool settings for rechecks: the
// range has no asset kernel to commit a realm node or a loadout); unset,
// the world keeps its defaults (nil readers).
func TestRangeProgressionFromEnv(t *testing.T) {
	g, l, err := rangeProgression(getenvOf(map[string]string{}))
	if err != nil || g != nil || l != nil {
		t.Fatalf("unset: %v %v %v, want nil readers", g, l, err)
	}
	g, l, err = rangeProgression(getenvOf(map[string]string{envRangeNode: "2", envRangeManual: "qmj_sha",
		envRangeBar: "qmj_a1, qmj_s1"}))
	if err != nil || g == nil || l == nil {
		t.Fatalf("set: %v %v %v", g, l, err)
	}
	p, _ := g.Progress(context.Background(), 7)
	if p.Node != 2 || p.Version == 0 {
		t.Errorf("progress %+v, want node 2 with a version", p)
	}
	s, _ := l.Loadout(context.Background(), 7)
	if !s.Found || s.Version == 0 || s.Manual != "qmj_sha" || !slices.Equal(s.Bar, []build.SkillID{"qmj_a1", "qmj_s1"}) {
		t.Errorf("loadout %+v", s)
	}
	for _, bad := range []map[string]string{{envRangeNode: "x"}, {envRangeNode: "0"}, {envRangeBar: "qmj_a1"}} {
		if _, _, err := rangeProgression(getenvOf(bad)); err == nil {
			t.Errorf("%v: want an error", bad)
		}
	}
}
