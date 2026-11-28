package calc

import (
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// staticEstimate fills the 04 §3.1 static estimate of a duel when the cell
// has complete estimator inputs in configuration (COMBAT-MATRIX-V1
// estimate.*); otherwise it marks the response "no static estimate"
// (ISS-102).
func staticEstimate(ce *sim.CombatEnv, resp *pb.CalcMatchDurationResponse, d matrix.Duel) error {
	cell, ok := estimateCell(ce, d)
	if !ok {
		resp.StaticEstimateUnavailable = true
		return nil
	}
	r, err := matrix.EstimateDuel(ce.Matrix, cell.Input)
	if err != nil {
		return err
	}
	resp.StaticEstimateMs = int64(math.Round(r.Seconds * 1000))
	resp.StaticTerms = []*pb.FactorStep{
		{Name: "damage_per_coefficient", Factor: 1, ValueAfter: r.DamagePerCoef},
		{Name: "effective_dps", Factor: cell.Input.Mitigation.Float64(), ValueAfter: r.DPS},
		{Name: "shield_total_hp", Factor: 1, ValueAfter: r.ShieldTotal},
		{Name: "kill_seconds", Factor: 1, ValueAfter: r.Seconds},
	}
	return nil
}

func estimateCell(ce *sim.CombatEnv, d matrix.Duel) (bind.DuelEstimateCell, bool) {
	for _, c := range ce.Ruler.Estimates {
		if c.Attacker == d.A && c.Defender == d.B && c.Band == d.Band && c.End == d.End {
			return c, true
		}
	}
	return bind.DuelEstimateCell{}, false
}
