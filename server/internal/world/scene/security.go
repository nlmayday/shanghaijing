package scene

import (
	"strconv"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Security event names (06_data/03 §11).
const (
	eventMovementRejected = "security.movement.rejected"
	eventCheatSignal      = "security.cheat.signal"
)

// disconnectDetail goes with the speed-window disconnect (detail is for
// logs; the player sees the code's text).
const disconnectDetail = "movement speed window"

// check runs the player's reported position through its guard and turns
// rejections into security events and, at the windows' counts, a signal
// and a disconnect request (P1-A04). The accepted path allocates nothing.
func (s *Scene) check(t zone.Tick, cmd *port.Command, e *entity.Entity, rep geom.Pt, turns bool) move.Verdict {
	rules := s.cfg.Guard
	if rules == nil || e.Kind != entity.Player {
		return move.Verdict{}
	}
	if !e.Guard.Ready() {
		e.Guard.Init(rules, e.Move.Pos(), t.At, e.Speed())
	}
	v := e.Guard.Check(rules, t.At, e.Speed(), e.Move.Pos(), rep, turns, s.terrain)
	if !v.Rejected {
		return v
	}
	s.emit(t, e, eventMovementRejected,
		telemetry.String("reason", eventReason(v.Reason)),
		telemetry.String("from_pos", posText(v.From)),
		telemetry.String("to_pos", posText(v.To)),
		telemetry.String("allowed_m", metresText(v.Allowed)),
		telemetry.String("actual_m", metresText(v.Actual)),
		telemetry.Int("dt_ms", int64(v.SinceAccept)),
		telemetry.String("map_id", s.cfg.MapID))
	if v.Signal {
		s.signal(t, e, "OBSERVE")
	}
	if v.Disconnect {
		s.signal(t, e, "DISCONNECT")
		if s.cfg.Downlink != nil {
			s.cfg.Downlink.Disconnect(cmd.Conn, pb.ErrorCode_ERROR_CODE_RATE_ABUSE_DISCONNECTED, disconnectDetail)
		}
	}
	return v
}

func (s *Scene) signal(t zone.Tick, e *entity.Entity, action string) {
	s.emit(t, e, eventCheatSignal,
		telemetry.String("signal_types", "SPEED"),
		telemetry.Int("model_version", s.cfg.Guard.SignalModel),
		telemetry.String("action", action),
		telemetry.String("map_id", s.cfg.MapID))
}

// lagCompensated records one use of the lag compensation (DEC-2026-130①):
// signal_types LAG_COMP with the rewound milliseconds, action OBSERVE, no
// window count and no disconnect. The cap stays lag_threshold_ms.
func (s *Scene) lagCompensated(t zone.Tick, e *entity.Entity, rewind num.Millis) {
	s.emit(t, e, eventCheatSignal,
		telemetry.String("signal_types", "LAG_COMP"),
		telemetry.Int("rewind_ms", int64(rewind)),
		telemetry.Int("model_version", s.cfg.Guard.SignalModel),
		telemetry.String("action", "OBSERVE"),
		telemetry.String("map_id", s.cfg.MapID))
}

// emit hands one security event to telemetry. A refused event is not the
// loop's to retry (Emit never blocks; the sink counts its drops).
func (s *Scene) emit(t zone.Tick, e *entity.Entity, name string, fields ...telemetry.Field) {
	_ = s.cfg.Telemetry.Emit(telemetry.Event{Name: name, Class: telemetry.ClassAudit,
		OccurredUnixMs: int64(t.At), ServerTick: t.Seq, Character: int64(e.Character), TestMarked: e.Profile.TestAccount,
		Fields: fields})
}

// eventReason maps a correction reason to the event's reason enumeration
// (06_data/03 §11: SPEED/BLOCKED/JUMP/LAG): BUDGET is SPEED, OUT_OF_BOUNDS
// is BLOCKED.
func eventReason(r pb.CorrectionReason) string {
	switch r {
	case pb.CorrectionReason_CORRECTION_REASON_BUDGET:
		return "SPEED"
	case pb.CorrectionReason_CORRECTION_REASON_JUMP:
		return "JUMP"
	case pb.CorrectionReason_CORRECTION_REASON_LAG:
		return "LAG"
	default:
		return "BLOCKED"
	}
}

// posText is "x,y" in millimetres.
func posText(p geom.Pt) string {
	return strconv.FormatInt(p.X, 10) + "," + strconv.FormatInt(p.Y, 10)
}

// metresText is millimetres as decimal metres with three places.
func metresText(mm int64) string {
	frac := mm % 1000
	if frac < 0 {
		frac = -frac
	}
	f := strconv.FormatInt(1000+frac, 10)[1:]
	return strconv.FormatInt(mm/1000, 10) + "." + f
}
