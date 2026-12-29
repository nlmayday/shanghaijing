package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// The source loop's side of a cross-map handoff in progress (ISS-273④):
//
//   - starting one stops the player where it stands and turns auto attack
//     off; until it ends, move intents, skill submissions and turning auto
//     attack on are refused with WORLD_BUSY (a recall waiting for its
//     position transaction is locked the same way);
//   - damage taken from another entity or a combat event (05 §2.2) cancels
//     it: the player is told WORLD_IN_COMBAT, the handoff stays marked (and
//     locked) until the world ends it with EndHandoff, after rolling back a
//     position it already committed (ISS-273③);
//   - HandoffCheck is the world's look at the handoff from the loop: still
//     this handoff, alive and not cancelled, and the exit's blocked states
//     again (after the asset results came back and right before leaving).

// beginHandoff marks e's cross-map handoff and returns its ID.
func (s *Scene) beginHandoff(t zone.Tick, e *entity.Entity) uint64 {
	s.handoffSeq++
	e.Handoff, e.HandoffID, e.HandoffCancelled = true, s.handoffSeq, false
	s.stopAuto(t, e, pb.AutoAttackStopReason_AUTO_ATTACK_STOP_REASON_CANCELLED)
	if e.Move.Moving() {
		p := e.Move.Pos()
		s.Place(e, p)
		s.gmCorr = append(s.gmCorr, wsync.Correction{Entity: e.ID, Msg: &pb.PositionCorrection{
			Position: &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)}, Facing: &pb.Direction{AngleMdeg: e.Move.Facing()},
			Reason: pb.CorrectionReason_CORRECTION_REASON_ACTION_LOCKED, LastAcceptedSeq: e.Move.LastAccepted(), ServerTick: t.Seq}})
	}
	return s.handoffSeq
}

// handoffRefused refuses cmd with WORLD_BUSY when it is an action a
// handoff in progress locks; it reports whether it did.
func (s *Scene) handoffRefused(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	if !e.Handoff {
		return false
	}
	switch p := cmd.Envelope.GetPayload().(type) {
	case *pb.Envelope_MoveIntent: // the correction puts the client back where the server holds it
		res := e.Move.Refuse(p.MoveIntent.GetSeq(), pb.ErrorCode_ERROR_CODE_WORLD_BUSY)
		if res.Outcome == move.Rejected {
			res.Reason = pb.CorrectionReason_CORRECTION_REASON_ACTION_LOCKED
		}
		s.reports = append(s.reports, MoveReport{Character: cmd.Character, Entity: e.ID, Result: res})
	case *pb.Envelope_SkillSubmit:
	case *pb.Envelope_AutoAttack:
		if !p.AutoAttack.GetOn() {
			return false
		}
	default:
		return false
	}
	s.reply(t, cmd, e, pb.ErrorCode_ERROR_CODE_WORLD_BUSY)
	return true
}

// cancelHandoff cancels e's cross-map handoff in progress (damage taken or
// a combat event) and tells the player.
func (s *Scene) cancelHandoff(t zone.Tick, e *entity.Entity) {
	if !e.Handoff || e.HandoffID == 0 || e.HandoffCancelled {
		return
	}
	e.HandoffCancelled = true
	s.replyID(t, e, "", pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT)
}

// handoffOnHit is the damage hook: tgt took amount (HP and shield) from
// another entity atk.
func (s *Scene) handoffOnHit(t zone.Tick, atk, tgt *entity.Entity, amount int64) {
	if tgt == nil || amount <= 0 || atk != nil && atk.ID == tgt.ID {
		return
	}
	s.cancelHandoff(t, tgt)
}

// HandoffCheck looks at handoff r on the loop: live is false when its
// player is gone or dead, the handoff was cancelled or another one runs;
// otherwise code is the first of the exit's blocked states the player is
// in now (0: none).
func (s *Scene) HandoffCheck(r ExitRequest) (live bool, code pb.ErrorCode) {
	e, ok := s.ents.ByCharacter(r.Character)
	if !ok || !e.Alive || !e.Handoff || e.HandoffID != r.ID || e.HandoffCancelled {
		return false, 0
	}
	return true, s.exitBlocked(e, &r.Exit)
}

// EndHandoff ends character c's handoff id that failed (another handoff's
// ID changes nothing): it stays, and with a non-zero code the player is
// told why. ID 0 only tells a player with no cross-map handoff running
// (one put back on the map after a failed join).
func (s *Scene) EndHandoff(t zone.Tick, c port.CharacterID, id uint64, code pb.ErrorCode) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(c)
	if !ok || e.HandoffID != id {
		return
	}
	if id != 0 {
		e.Handoff, e.HandoffID, e.HandoffCancelled = false, 0, false
		delete(s.handoffs, c)
	}
	if code != 0 {
		s.replyID(t, e, "", code)
	}
}
