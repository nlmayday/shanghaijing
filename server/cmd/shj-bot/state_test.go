package main

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

func v2(x, y int32) *pb.Vec2 { return &pb.Vec2{XMm: x, YMm: y} }

func monster(id uint64, x, y int32, hp int64) *pb.EntityAppearance {
	return &pb.EntityAppearance{Ref: &pb.EntityRef{EntityId: id, Kind: pb.EntityKind_ENTITY_KIND_MONSTER},
		Move: &pb.EntityMove{EntityId: id, Position: v2(x, y)}, Hp: hp, HpMax: 100,
		LifeState: pb.LifeState_LIFE_STATE_ALIVE}
}

func snapshotFixture() *pb.WorldSnapshot {
	return &pb.WorldSnapshot{
		Reason: pb.SnapshotReason_SNAPSHOT_REASON_ENTER, MapId: "w01", MapContentHash: "h1", TickHz: 20,
		Self: &pb.SelfState{EntityId: 7, Position: v2(24000, 25000), Hp: 500, HpMax: 500,
			LifeState: pb.LifeState_LIFE_STATE_ALIVE, BasicAttackSkillId: "qmj_basic",
			Stats:  []*pb.StatEntry{{StatId: "MOVE_SPEED", Value: 5000}},
			Skills: []*pb.SkillDisplay{{SkillId: "qmj_basic", RangeMm: 2500, AimKind: pb.SkillAimKind_SKILL_AIM_KIND_TARGET}}},
		Visible: []*pb.EntityAppearance{monster(20, 60000, 60000, 100), monster(21, 30000, 25000, 100),
			{Ref: &pb.EntityRef{EntityId: 30, Kind: pb.EntityKind_ENTITY_KIND_PLAYER}, Move: &pb.EntityMove{Position: v2(24500, 25000)}}},
	}
}

// The snapshot replaces the bot's view: own entity, position, speed (from
// MOVE_SPEED), basic attack and its range, and the visible entities.
func TestStateSnapshot(t *testing.T) {
	var s worldState
	s.applySnapshot(snapshotFixture(), 100)
	if s.self != 7 || s.pos != (geom.Pt{X: 24000, Y: 25000}) || s.speed != 5000 || !s.alive() {
		t.Fatalf("self = %d %v speed %d alive %v", s.self, s.pos, s.speed, s.alive())
	}
	if s.basicSkill != "qmj_basic" || s.basicRange != 2500 || s.tick != 100 {
		t.Fatalf("basic %q range %d tick %d", s.basicSkill, s.basicRange, s.tick)
	}
	if len(s.entities) != 3 {
		t.Fatalf("entities = %d, want 3", len(s.entities))
	}
	id, ok := s.nearestMonster()
	if !ok || id != 21 {
		t.Fatalf("nearest monster = %d,%v want 21", id, ok)
	}
}

// Tick updates: entered and left entities, moves of others, death of a
// monster removes it from targets, own death and respawn, corrections.
func TestStateTickUpdate(t *testing.T) {
	var s worldState
	s.applySnapshot(snapshotFixture(), 100)
	s.applyTick(&pb.WorldTickUpdate{
		Entered: []*pb.EntityAppearance{monster(22, 25000, 25000, 100)},
		Left:    []*pb.EntityLeft{{EntityId: 20}},
		Moves:   []*pb.EntityMove{{EntityId: 21, Position: v2(90000, 90000)}},
	}, 101)
	if _, ok := s.entities[20]; ok {
		t.Fatal("entity 20 left but is still tracked")
	}
	if id, _ := s.nearestMonster(); id != 22 {
		t.Fatalf("nearest after moves = %d, want 22", id)
	}
	s.applyTick(&pb.WorldTickUpdate{Events: []*pb.WorldEvent{
		{Event: &pb.WorldEvent_DamageDealt{DamageDealt: &pb.DamageDealt{TargetEntityId: 22, TargetHpAfter: 0, Lethal: true}}},
		{Event: &pb.WorldEvent_EntityDied{EntityDied: &pb.EntityDied{EntityId: 22}}},
	}}, 102)
	if id, _ := s.nearestMonster(); id != 21 {
		t.Fatalf("dead monster still a target: nearest = %d", id)
	}
	s.applyTick(&pb.WorldTickUpdate{Events: []*pb.WorldEvent{
		{Event: &pb.WorldEvent_EntityDied{EntityDied: &pb.EntityDied{EntityId: 7, RespawnableAtUnixMs: 5000}}},
	}}, 103)
	if s.alive() || s.respawnableAt != 5000 {
		t.Fatalf("own death: alive %v respawnableAt %d", s.alive(), s.respawnableAt)
	}
	s.applyRespawn(&pb.RespawnResult{Position: v2(31000, 27000), Hp: 300, HpMax: 500, LifeState: pb.LifeState_LIFE_STATE_ALIVE})
	if !s.alive() || s.pos != (geom.Pt{X: 31000, Y: 27000}) {
		t.Fatalf("after respawn alive %v pos %v", s.alive(), s.pos)
	}
	c := s.applyTick(&pb.WorldTickUpdate{Correction: &pb.PositionCorrection{Position: v2(31500, 27000),
		Reason: pb.CorrectionReason_CORRECTION_REASON_BUDGET, LastAcceptedSeq: 4}}, 104)
	if c == nil || c.GetReason() != pb.CorrectionReason_CORRECTION_REASON_BUDGET || s.pos != (geom.Pt{X: 31500, Y: 27000}) {
		t.Fatalf("correction %v pos %v", c, s.pos)
	}
}

// Rejections are the correction reasons that count as violations; LAG,
// DRIFT and server placements do not (SEC-004, A04/A05).
func TestIsRejection(t *testing.T) {
	for r, want := range map[pb.CorrectionReason]bool{
		pb.CorrectionReason_CORRECTION_REASON_BUDGET:        true,
		pb.CorrectionReason_CORRECTION_REASON_JUMP:          true,
		pb.CorrectionReason_CORRECTION_REASON_BLOCKED:       true,
		pb.CorrectionReason_CORRECTION_REASON_OUT_OF_BOUNDS: true,
		pb.CorrectionReason_CORRECTION_REASON_LAG:           false,
		pb.CorrectionReason_CORRECTION_REASON_DRIFT:         false,
		pb.CorrectionReason_CORRECTION_REASON_TELEPORT:      false,
		pb.CorrectionReason_CORRECTION_REASON_ACTION_LOCKED: false,
		pb.CorrectionReason_CORRECTION_REASON_DISPLACEMENT:  false,
		pb.CorrectionReason_CORRECTION_REASON_DEAD:          false,
	} {
		if got := isRejection(r); got != want {
			t.Errorf("isRejection(%v) = %v, want %v", r, got, want)
		}
	}
}
