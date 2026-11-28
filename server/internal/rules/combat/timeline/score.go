package timeline

import (
	"fmt"
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// RoleWeights is one role_weight_profile row (02_requirements/23 §4.2).
type RoleWeights struct {
	Role                                  string
	DPS, EHP, Recovery, Control, Mobility num.BPS
}

// ScoreParams are the display-score and comparator parameters of
// power_formula_version (23 §4.2, §4.3).
type ScoreParams struct {
	Roles          []RoleWeights
	DisplayMin     num.RatioFP // single-item display clamp
	DisplayMax     num.RatioFP
	Scale          int64   // score = round_half_up(Scale × Σ weight × display)
	UpgradeMaxDrop num.BPS // other core metrics may drop at most this for a clear upgrade
}

// Validate checks that each role's weights total 100% and the clamp is sane.
func (s ScoreParams) Validate() error {
	if s.DisplayMin <= 0 || s.DisplayMax < s.DisplayMin || s.Scale <= 0 || !s.UpgradeMaxDrop.IsProbability() {
		return fmt.Errorf("%w: score clamp, scale or upgrade drop", ErrInvalid)
	}
	for _, r := range s.Roles {
		if r.DPS+r.EHP+r.Recovery+r.Control+r.Mobility != num.BPSScale {
			return fmt.Errorf("%w: role %s weights do not total 100%%", ErrInvalid, r.Role)
		}
	}
	return nil
}

// Ratios are the five weighted indicators relative to the baseline.
type Ratios struct {
	DPS, EHP, Recovery, Control, Mobility float64
}

// Score is a display score with its raw and displayed ratios.
type Score struct {
	Role    string
	Raw     Ratios // metric ÷ same-node same-role G1 baseline, unclamped
	Display Ratios // clamped to the display range
	Score   int64
}

func ratio(v, base float64) float64 {
	if base == 0 {
		if v == 0 {
			return 1
		}
		return math.Inf(1)
	}
	return v / base
}

// DisplayScore normalises a metric set by the G1 baseline of the same node
// and role, clamps each item for display and weights it by the role (23
// §4.2). The input has no grade field: grade colour cannot raise a score.
func DisplayScore(s ScoreParams, m, baseline build.MetricSet, role string) (Score, error) {
	var w RoleWeights
	found := false
	for _, r := range s.Roles {
		if r.Role == role {
			w, found = r, true
		}
	}
	if !found {
		return Score{}, fmt.Errorf("%w: unknown role %q", ErrInvalid, role)
	}
	raw := Ratios{
		DPS:      ratio(m.DPS60, baseline.DPS60),
		EHP:      ratio(float64(m.EHP), float64(baseline.EHP)),
		Recovery: ratio(float64(m.Recovery5), float64(baseline.Recovery5)),
		Control:  ratio(float64(m.Control60), float64(baseline.Control60)),
		Mobility: ratio(float64(m.Mobility60), float64(baseline.Mobility60)),
	}
	lo, hi := s.DisplayMin.Float64(), s.DisplayMax.Float64()
	clamp := func(x float64) float64 { return min(max(x, lo), hi) }
	disp := Ratios{clamp(raw.DPS), clamp(raw.EHP), clamp(raw.Recovery), clamp(raw.Control), clamp(raw.Mobility)}
	sum := num.MulF(w.DPS.Float64(), disp.DPS) + num.MulF(w.EHP.Float64(), disp.EHP) + num.MulF(w.Recovery.Float64(), disp.Recovery) +
		num.MulF(w.Control.Float64(), disp.Control) + num.MulF(w.Mobility.Float64(), disp.Mobility)
	score, err := num.RoundHalfUpFloat(num.MulF(float64(s.Scale), sum))
	if err != nil {
		return Score{}, err
	}
	return Score{Role: role, Raw: raw, Display: disp, Score: score}, nil
}

// Comparator verdicts (23 §4.3).
const (
	VerdictClear       = "CLEAR_UPGRADE"
	VerdictSituational = "SITUATIONAL_UPGRADE"
	VerdictUndecidable = "UNDECIDABLE"
)

// CompareFlags mark changes the comparator cannot judge from metrics.
type CompareFlags struct {
	NewSetThreshold bool // a set threshold is gained or lost
	UniqueTrigger   bool // a unique trigger is involved
	MechanismChange bool // control or displacement mechanics or the skill cycle change
}

// Comparison is a comparator verdict with its reason.
type Comparison struct {
	Verdict string
	Reason  string
}

type sceneDelta struct{ up, down, bigDown bool }

func delta(s ScoreParams, a, b build.MetricSet) sceneDelta {
	var d sceneDelta
	pairs := [][2]float64{
		{a.DPS60, b.DPS60}, {float64(a.Burst3), float64(b.Burst3)}, {float64(a.EHP), float64(b.EHP)},
		{float64(a.Recovery5), float64(b.Recovery5)}, {float64(a.Control60), float64(b.Control60)}, {float64(a.Mobility60), float64(b.Mobility60)},
	}
	limit := 1 - s.UpgradeMaxDrop.Float64()
	for _, p := range pairs {
		switch {
		case p[1] > p[0]:
			d.up = true
		case p[1] < p[0]:
			d.down = true
			if p[0] > 0 && p[1]/p[0] < limit {
				d.bigDown = true
			}
		}
	}
	return d
}

// Compare judges replacing a build's metrics before → after (23 §4.3): a
// clear upgrade when some core indicator rises and no other falls by more
// than UpgradeMaxDrop in both scenes; situational when the scenes (or the
// indicators) disagree; undecidable when the change involves set thresholds,
// unique triggers or mechanics, or nothing rises. Grade is not an input.
func Compare(s ScoreParams, before, after build.MetricVector, f CompareFlags) Comparison {
	if f.NewSetThreshold || f.UniqueTrigger || f.MechanismChange {
		return Comparison{Verdict: VerdictUndecidable, Reason: "MECHANISM_CHANGE"}
	}
	pve, pvp := delta(s, before.PVE, after.PVE), delta(s, before.PVP, after.PVP)
	clear := func(d sceneDelta) bool { return d.up && !d.bigDown }
	switch {
	case !pve.up && !pvp.up:
		return Comparison{Verdict: VerdictUndecidable, Reason: "NO_GAIN"}
	case clear(pve) && clear(pvp), clear(pve) && !pvp.down, clear(pvp) && !pve.down:
		return Comparison{Verdict: VerdictClear, Reason: "CORE_GAIN"}
	}
	return Comparison{Verdict: VerdictSituational, Reason: "MIXED"}
}
