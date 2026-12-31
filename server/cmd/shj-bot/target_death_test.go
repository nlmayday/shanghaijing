package main

import (
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func targetFixture() *worldState {
	var s worldState
	s.applySnapshot(snapshotFixture(), 100)
	return &s
}

// A damage event that leaves the target at 0 HP (or marks it lethal) ends
// that target at once, even before the EntityDied event arrives.
func TestTargetDeadAtZeroHP(t *testing.T) {
	for name, dd := range map[string]*pb.DamageDealt{
		"hp0":    {TargetEntityId: 21, TargetHpAfter: 0},
		"lethal": {TargetEntityId: 21, TargetHpAfter: 5, Lethal: true},
	} {
		s := targetFixture()
		s.applyTick(&pb.WorldTickUpdate{Events: []*pb.WorldEvent{{Event: &pb.WorldEvent_DamageDealt{DamageDealt: dd}}}}, 101)
		if id, ok := s.nearestMonster(); !ok || id != 20 {
			t.Errorf("%s: nearest = %d,%v, want the other live monster 20", name, id, ok)
		}
	}
}

// A monster that shows up with 0 HP is not a target.
func TestTargetEnteredDead(t *testing.T) {
	s := targetFixture()
	s.applyTick(&pb.WorldTickUpdate{Entered: []*pb.EntityAppearance{monster(22, 24500, 25000, 0)}}, 101)
	if id, _ := s.nearestMonster(); id != 21 {
		t.Fatalf("nearest = %d, want 21 (22 has 0 HP)", id)
	}
}

// SKILL_INVALID_TARGET for a cast drops that target at once; the bot picks
// another one instead of retrying.
func TestInvalidTargetReplyDropsTarget(t *testing.T) {
	s := &session{st: *targetFixture(), stats: newStats(), pendingCast: map[uint32]time.Time{}, castReq: map[string]uint32{}}
	s.noteCast("r1", castCtx{target: 21, path: castPathActor})
	s.handleError(&pb.ErrorReply{Code: pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET},
		inbound{env: &pb.Envelope{RequestId: "r1"}, at: time.Now()})
	if id, ok := s.st.nearestMonster(); !ok || id != 20 {
		t.Fatalf("nearest after invalid target = %d,%v, want 20", id, ok)
	}
}

// A target that is gone or dead from the bot's view gets no cast.
func TestAttackSkipsDeadTarget(t *testing.T) {
	st := targetFixture()
	st.entities[21].alive = false
	a := &actor{br: &brain{target: 21}, s: &session{st: *st, pendingCast: map[uint32]time.Time{}, castReq: map[string]uint32{}, stats: newStats()}}
	a.attack(21, time.Now()) // would panic on the nil connection if it cast
	a.attack(99, time.Now()) // unknown entity
	if len(a.s.pendingCast) != 0 {
		t.Fatalf("pending casts = %d, want 0", len(a.s.pendingCast))
	}
}
