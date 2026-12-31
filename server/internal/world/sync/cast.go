package sync

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// CastStarted is e's cast in progress as seen at time at (P1-A09), nil
// without one: the contract's windup, commit and recovery, the windup left
// at that time and the warning. The caster's own copy carries its
// cast_seq, others get 0.
func CastStarted(e *entity.Entity, at num.Millis, self bool) *pb.CastStarted {
	c := &e.Cast
	if !c.Active {
		return nil
	}
	k := c.Contract
	warning := c.Warning
	if warning == nil {
		warning = c.Marker // drawn only, never judged
	}
	msg := &pb.CastStarted{
		RootEventId: c.Root, CasterEntityId: uint64(e.ID), SkillId: string(c.Skill), TargetEntityId: uint64(c.Target),
		WindupMs: uint32(k.Windup), CommitAtMs: uint32(k.CommitAt), RecoveryMs: uint32(k.Recovery),
		WindupRemainingMs: uint32(max(c.State.StartedAt+k.Windup-at, 0)), Interruptible: c.Interruptible,
		Warning:        warning,
		CommitAtUnixMs: int64(c.CommitAt()), RecoveryEndUnixMs: int64(c.EndAt()), Heavy: c.Heavy,
		Anim: c.Anim,
	}
	if self {
		msg.CastSeq = c.Seq
	}
	return msg
}

// LockReasons lists the move lock bits as MoveLockReason values, in enum
// order (DEC-2026-120①).
func LockReasons(l uint8) []pb.MoveLockReason {
	var out []pb.MoveLockReason
	for _, r := range []struct {
		bit uint8
		v   pb.MoveLockReason
	}{
		{entity.LockCasting, pb.MoveLockReason_MOVE_LOCK_REASON_CASTING},
		{entity.LockNotAlive, pb.MoveLockReason_MOVE_LOCK_REASON_NOT_ALIVE},
		{entity.LockHardControl, pb.MoveLockReason_MOVE_LOCK_REASON_HARD_CONTROL},
	} {
		if l&r.bit != 0 {
			out = append(out, r.v)
		}
	}
	return out
}

// rankOf maps monster_templates.rank to MonsterRank; unknown or empty
// (players, dummies) is UNSPECIFIED.
func rankOf(rank string) pb.MonsterRank {
	if rank == "" {
		return pb.MonsterRank_MONSTER_RANK_UNSPECIFIED
	}
	return pb.MonsterRank(pb.MonsterRank_value["MONSTER_RANK_"+rank])
}
