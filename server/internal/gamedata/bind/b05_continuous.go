package bind

import (
	"fmt"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// B05Continuous are the continuous CBT-B05 thresholds (COMBAT-MATRIX-V1
// b05.continuous.*; ISS-182, DEC-2026-154②, controller's interim lines of
// 2026-12-30 until the design gives its own): the per-pair median of the
// duel winner's remaining HP share and each class's kill-time ratio on the
// ruler monster, both inclusive ranges in basis points. Out of range is
// reported only; whether it blocks is decided at the P2 gate.
type B05Continuous struct {
	WinnerHPMin, WinnerHPMax   num.BPS
	KillRatioMin, KillRatioMax num.BPS
}

// bindB05Lines reads b05.* (missing keys are recorded on r).
func bindB05Lines(r *setReader) B05Lines {
	l := B05Lines{TargetMin: num.BPS(r.int("b05.target_min_bps")), TargetMax: num.BPS(r.int("b05.target_max_bps")),
		HardMin: num.BPS(r.int("b05.hard_min_bps")), HardMax: num.BPS(r.int("b05.hard_max_bps")), MaxSoft: int(r.int("b05.max_soft_exceptions")),
		CrossMax: map[build.Band]num.BPS{}, TeamFirstKillMin: num.Millis(r.int("b05.team.first_kill_p50_min_ms")),
		TeamWipeMax: num.Millis(r.int("b05.team.wipe_p90_max_ms"))}
	for _, b := range r.names("b05.cross.", "_max_bps") {
		l.CrossMax[build.Band(strings.ToUpper(b))] = num.BPS(r.int("b05.cross." + b + "_max_bps"))
	}
	l.Continuous = bindB05Continuous(r)
	return l
}

const b05ContinuousPrefix = "b05.continuous."

// bindB05Continuous reads b05.continuous.* (missing keys are recorded on r).
func bindB05Continuous(r *setReader) B05Continuous {
	k := func(s string) num.BPS { return num.BPS(r.int(b05ContinuousPrefix + s)) }
	return B05Continuous{WinnerHPMin: k("winner_hp_min_bps"), WinnerHPMax: k("winner_hp_max_bps"),
		KillRatioMin: k("kill_time_ratio_min_bps"), KillRatioMax: k("kill_time_ratio_max_bps")}
}

// validate checks each range is ordered and non-negative, and the HP share
// within 0–100%.
func (c B05Continuous) validate() error {
	switch {
	case c.WinnerHPMin < 0 || c.WinnerHPMin > c.WinnerHPMax || c.WinnerHPMax > num.BPS(num.BPSScale):
		return fmt.Errorf("%s: winner_hp range %d–%d bps, want 0 ≤ min ≤ max ≤ %d", matrixSet+" "+b05ContinuousPrefix, c.WinnerHPMin, c.WinnerHPMax, num.BPS(num.BPSScale))
	case c.KillRatioMin < 0 || c.KillRatioMin > c.KillRatioMax:
		return fmt.Errorf("%s: kill_time_ratio range %d–%d bps, want 0 ≤ min ≤ max", matrixSet+" "+b05ContinuousPrefix, c.KillRatioMin, c.KillRatioMax)
	}
	return nil
}
