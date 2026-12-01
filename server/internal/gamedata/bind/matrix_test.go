package bind

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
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
	if p.Duels.FarStart != 10000 { // duels.far_start_m 10 m (DEC-2026-106⑦)
		t.Errorf("far start %d mm, want 10000", p.Duels.FarStart)
	}
	if p.Short != (matrix.DurationLine{ObserveMin: 15000, ObserveMax: 40000, BlockMin: 12000, BlockMax: 45000}) || p.Long.BlockMin != 0 || p.Long.BlockMax != 120000 {
		t.Errorf("duration lines %+v %+v", p.Short, p.Long)
	}
	roles := map[build.ManualID]string{}
	for _, m := range p.Manuals {
		roles[m.Manual] = m.Role
	}
	if roles["qmj_sha"] != "DPS" || roles["zyw_jin"] != "TANK" || roles["bcd_hui"] != "HEAL" || roles["wly_feng"] != "CONTROL" {
		t.Errorf("roles %v", roles)
	}
	if !slices.Equal(p.Cells.Scenes, []combat.SceneType{"PVE", "PVP"}) || len(matrix.Cells(p)) != 128 {
		t.Errorf("scenes %v, %d cells", p.Cells.Scenes, len(matrix.Cells(p)))
	}
	if !slices.Equal(p.Duels.Bands, []build.Band{"G1", "G2", "G3"}) || !slices.Equal(p.Duels.Ends, []matrix.BandEnd{"ATTACK", "MID", "DEFENSE"}) || len(matrix.DuelPairs(p)) != 576 {
		t.Errorf("duel bands %v ends %v", p.Duels.Bands, p.Duels.Ends)
	}
	if len(gaps) != 0 {
		t.Errorf("gaps %v", gaps)
	}
}

// The ruler bodies of 23 §6 and the matrix setup without an A-line field
// bind from COMBAT-MATRIX-V1 and band_attribute_range (ISS-115).
func TestMatrixRulerBindsFromFormalConfig(t *testing.T) {
	r, err := MatrixRuler(formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	if r.Node != 17 || r.PVESingleTier != "ELITE" || r.PVEGroupTier != "NORMAL_MELEE" || r.CritBase != 500 || r.CritMult != 15000 {
		t.Errorf("ruler %+v", r)
	}
	if r.Equip["G2"] != [3]num.RatioFP{15400, 15400, 15100} || r.Equip["G3"] != [3]num.RatioFP{20000, 20000, 19800} || len(r.Equip) != 3 {
		t.Errorf("equipment coefficients %v", r.Equip)
	}
	lo, hi, ok := r.Range("G1", "DPS", "HP")
	if !ok || lo != 9200 || hi != 10600 {
		t.Errorf("G1 DPS HP range %d–%d %v", lo, hi, ok)
	}
	if lo, hi, ok := r.Range("G0", "TANK", "ATK"); !ok || lo != 8200 || hi != 10000 {
		t.Errorf("G0 ATK range (any role) %d–%d %v", lo, hi, ok)
	}
	want := []RatioLimit{{Metric: "PVE_DPS", Num: "G3", Den: "G1", Observe: 16000, Block: 18000, Floor: 12000},
		{Metric: "PVP_EHP", Num: "G3", Den: "G1", Observe: 16500, Block: 18500, Floor: 12000}}
	if !slices.Equal(r.RatioLimits, want) {
		t.Errorf("ratio limits %+v", r.RatioLimits)
	}
	rt := r.Rotation
	if rt.Reference != "qmj_sha" || rt.Static["qmj_sha"] != 18983 || rt.Static["bcd_hui"] != 10000 || len(rt.Static) != 8 ||
		rt.Targets["wly_qi"] != [2]num.BPS{7200, 8000} || rt.Targets["wly_feng"] != [2]num.BPS{6500, 7500} || rt.ThreeAxisOutput != 8000 || rt.ThreeAxisControlRank != 2 {
		t.Errorf("rotation %+v", rt)
	}
	// P1-D18 placeholder terrain of the duel matrix (04 §10.3; ISS-175) and
	// the far-start sensitivity distances (DEC-2026-106⑦).
	wantT := TerrainParams{FieldHalf: 15_000, ObstacleHalfX: 500, ObstacleHalfY: 1500, ObjectiveRadius: 2000}
	if r.Terrain != wantT || !slices.Equal(r.FarStartSensitivity, []num.Millimetres{6000, 10_000, 14_000}) {
		t.Errorf("terrain %+v sensitivity %v", r.Terrain, r.FarStartSensitivity)
	}
	// CBT-B05 lines: DEC-2026-105 (35%–65%, hard 25%–75%, at most 2 soft
	// counters per manual) and the 23 §9.2 cross-tier references (75%, 85%).
	wantB := B05Lines{TargetMin: 3500, TargetMax: 6500, HardMin: 2500, HardMax: 7500, MaxSoft: 2, CrossMax: map[build.Band]num.BPS{"G2": 7500, "G3": 8500}}
	if b := r.B05; b.TargetMin != wantB.TargetMin || b.TargetMax != wantB.TargetMax || b.HardMin != wantB.HardMin || b.HardMax != wantB.HardMax ||
		b.MaxSoft != wantB.MaxSoft || len(b.CrossMax) != 2 || b.CrossMax["G2"] != 7500 || b.CrossMax["G3"] != 8500 ||
		b.TeamFirstKillMin != 12_000 || b.TeamWipeMax != 180_000 { // 5v5 proposed lines (DEC-2026-106⑧)
		t.Errorf("B05 lines %+v", r.B05)
	}
}
