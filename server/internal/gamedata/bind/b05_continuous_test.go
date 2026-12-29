package bind

import (
	"maps"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// P2-F01 (ISS-182, controller's interim lines 2026-12-30): the continuous
// CBT-B05 thresholds bind from COMBAT-MATRIX-V1 b05.continuous.*: winner's
// remaining HP 10%–60% and kill-time ratio 0.85–1.15, in basis points.

// paramOverride is a Source with some COMBAT-MATRIX-V1 params replaced (a
// nil value removes the key).
type paramOverride struct {
	Source
	set map[string]any
}

func (o paramOverride) ParamSet(id string) (gamedata.ParamSet, bool) {
	ps, ok := o.Source.ParamSet(id)
	if !ok || id != matrixSet {
		return ps, ok
	}
	ps.Params = maps.Clone(ps.Params)
	for k, v := range o.set {
		if v == nil {
			delete(ps.Params, k)
			continue
		}
		ps.Params[k] = gamedata.Param{Type: "_bps", Value: v}
	}
	return ps, true
}

func TestB05ContinuousLinesFromFormalConfig(t *testing.T) {
	r, err := MatrixRuler(formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	want := B05Continuous{WinnerHPMin: 1000, WinnerHPMax: 6000, KillRatioMin: 8500, KillRatioMax: 11500}
	if r.B05.Continuous != want {
		t.Errorf("continuous lines %+v, want %+v", r.B05.Continuous, want)
	}
}

func TestB05ContinuousLinesRejected(t *testing.T) {
	src := formalSnapshot(t)
	cases := []struct {
		name string
		set  map[string]any
		want string
	}{
		{"missing", map[string]any{"b05.continuous.winner_hp_min_bps": nil}, "b05.continuous.winner_hp_min_bps"},
		{"min above max", map[string]any{"b05.continuous.kill_time_ratio_min_bps": int64(12000)}, "kill_time_ratio range 12000–11500"},
		{"negative", map[string]any{"b05.continuous.winner_hp_min_bps": int64(-1)}, "winner_hp range -1–6000"},
		{"hp above 100%", map[string]any{"b05.continuous.winner_hp_max_bps": int64(10001)}, "winner_hp range 1000–10001"},
	}
	for _, c := range cases {
		_, err := MatrixRuler(paramOverride{Source: src, set: c.set})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err %v, want one naming %s", c.name, err, c.want)
		}
	}
	// Equal bounds are a valid (zero-width) range.
	if _, err := MatrixRuler(paramOverride{Source: src, set: map[string]any{"b05.continuous.winner_hp_min_bps": int64(6000)}}); err != nil {
		t.Errorf("min equal to max: %v", err)
	}
}
