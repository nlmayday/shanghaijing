package combattest

import (
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// lastEntered is the latest appearance of id any connection received.
func (f *fixture) lastEntered(id api.EntityID) *pb.EntityAppearance {
	var last *pb.EntityAppearance
	for _, a := range f.entered {
		if a.GetRef().GetEntityId() == uint64(id) {
			last = a
		}
	}
	return last
}

// P2-S07g (前端 P2-C15): a phased boss's appearance carries the phase
// thresholds (boss_phase.enter_hp_bps: 70%, 35%) and its current phase from
// 1, kept current for a viewer coming into view later (phase 2 after the
// boss crossed 70%); a monster without phases carries neither.
func TestBossAppearancePhases(t *testing.T) {
	f, me, boss := bossFight(t, "m108", 10000)
	plain := f.Monster("m101", api.Vec2{X: -1500})
	f.Advance(200)
	visible := map[uint64]*pb.EntityAppearance{}
	for _, v := range f.sc.Snapshot(f.ent(me), pb.SnapshotReason_SNAPSHOT_REASON_ENTER).GetVisible() {
		visible[v.GetRef().GetEntityId()] = v
	}
	a := visible[uint64(boss)]
	if a == nil || !slices.Equal(a.GetPhaseThresholdsBps(), []uint32{7000, 3500}) || a.GetPhaseIndex() != 1 {
		t.Fatalf("boss appearance phases %v / %d", a.GetPhaseThresholdsBps(), a.GetPhaseIndex())
	}
	if p := visible[uint64(plain)]; p == nil || len(p.GetPhaseThresholdsBps()) != 0 || p.GetPhaseIndex() != 0 {
		t.Fatalf("plain monster appearance phases %v", p)
	}
	b := f.ent(boss)
	b.Combat.HP = statOf(b, attr.StatHPMax)*7000/num.BPSScale + 1
	hitBoss(f, me, boss)
	if len(f.phases) != 1 || f.phases[0].GetPhaseIndex() != 2 {
		t.Fatalf("phase events %v", f.phases)
	}
	late := f.Caster(CasterSpec{Class: "qmj", Node: 20, At: api.Vec2{X: 500_000}})
	f.Advance(100)
	f.entered = nil
	f.ent(late).Move.Place(geom.Pt{X: 0, Y: 3000})
	f.Advance(200)
	if a := f.lastEntered(boss); a == nil || a.GetPhaseIndex() != 2 || len(a.GetPhaseThresholdsBps()) != 2 {
		t.Fatalf("late viewer sees %v", a)
	}
}
