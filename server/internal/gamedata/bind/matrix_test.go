package bind

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
)

// COMBAT-MATRIX-V1 binds the A line's matrix parameters
// (rules/combat/matrix/testdata/matrix.json; ISS-115).
func TestMatrixBindsFromFormalConfig(t *testing.T) {
	p, gaps, err := Matrix(formalSnapshot(t), attr.Params{})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Monsters) != 8 || p.MonsterSpread != 2000 || p.TableTolerance != 100 || p.Static.KOverA != 8333 {
		t.Errorf("monsters %d spread %d tolerance %d static %+v", len(p.Monsters), p.MonsterSpread, p.TableTolerance, p.Static)
	}
	raid := matrix.MonsterTier{Tier: "RAID_BOSS", HP: 6000000, DEF: 6000, Attack: 12000, Interval: 2000, Utilization: 6500, Players: 4}
	found := false
	for _, m := range p.Monsters {
		found = found || m == raid
	}
	if !found {
		t.Errorf("raid boss tier missing: %+v", p.Monsters)
	}
	long := 0
	for _, m := range p.Manuals {
		if m.LongDuel {
			long++
		}
	}
	if len(p.Manuals) != 8 || long != 3 || len(p.Cells.Bands) != 4 || p.Cells.GroupTargets != 5 || p.Duels.Limit != 120000 {
		t.Errorf("manuals %+v cells %+v duels %+v", p.Manuals, p.Cells, p.Duels)
	}
	if p.Short != (matrix.DurationLine{ObserveMin: 15000, ObserveMax: 40000, BlockMin: 12000, BlockMax: 45000}) || p.Long.BlockMin != 0 || p.Long.BlockMax != 120000 {
		t.Errorf("duration lines %+v %+v", p.Short, p.Long)
	}
	if len(gaps) == 0 {
		t.Error("roles, duel bands and scenes gap not reported")
	}
}
