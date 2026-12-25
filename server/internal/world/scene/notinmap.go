package scene

import (
	"context"
	"log/slog"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// notInMap answers a command whose character has no entity on this map
// (it left, or is between maps) with WORLD_NOT_IN_MAP on the sending
// connection, so a query such as NpcServiceOpen is never left unanswered.
// Move intents are dropped like any stale move, and a command without a
// request_id has nothing to answer.
func (s *Scene) notInMap(t zone.Tick, cmd *port.Command) {
	env := cmd.Envelope
	if env == nil || env.GetRequestId() == "" || cmd.Conn == "" || s.cfg.Downlink == nil || unansweredQuery(env) {
		return
	}
	switch env.GetPayload().(type) {
	case *pb.Envelope_MoveIntent, *pb.Envelope_MoveStop:
		return
	}
	s.sendLogged(cmd.Character, cmd.Conn, env.GetRequestId(), "not-in-map reply not sent",
		&pb.Envelope{RequestId: env.GetRequestId(), ServerTick: t.Seq,
			Payload: &pb.Envelope_Error{Error: &pb.ErrorReply{Code: pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP}}})
}

// sendLogged sends env to conn; a refused frame is logged with the
// character and the request (the downlink never blocks the loop).
func (s *Scene) sendLogged(c port.CharacterID, conn port.ConnID, requestID, msg string, env *pb.Envelope) {
	err := s.cfg.Downlink.Send(conn, port.Outbound{Envelope: env})
	if err == nil || s.cfg.Log == nil {
		return
	}
	s.cfg.Log.Warn(context.Background(), msg, slog.Int64("character_id", int64(c)), slog.String("request_id", requestID),
		slog.String("conn_id", string(conn)), slog.String("map_id", s.cfg.MapID), slog.String("error", err.Error()))
}
