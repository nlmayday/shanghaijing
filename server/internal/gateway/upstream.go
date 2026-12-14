package gateway

import (
	"log/slog"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Telemetry events of the gateway (06_data/03 §11; 05_technology/01 §8.3).
const (
	evRateLimited = "security.rate.limited"
	evCheatSignal = "security.cheat.signal"
)

// upstream handles one decoded envelope after the handshake (P1-B08), in
// this order: the connection's total rate (net.ws_max_msgs_per_s), the
// upstream seq, control payloads, the command-class bucket, delivery to
// the character's map loop. It reports whether the read loop continues.
func (c *conn) upstream(env *pb.Envelope) bool {
	if c.revoked.Load() || c.closing() {
		// Taken over or closing: nothing more is processed (P1-B10).
		return false
	}
	now := c.g.clk.Now().UnixMilli()
	if !c.limits.total.allow(now) {
		c.g.log.Warn(c.ctx(), "security: upstream total rate exceeded", c.attrs()...)
		c.disconnect(pb.ErrorCode_ERROR_CODE_RATE_ABUSE_DISCONNECTED, reasonRateTotal, "net.ws_max_msgs_per_s exceeded")
		return false
	}
	if env.GetSeq() <= c.lastSeq.Load() {
		c.g.stats.SeqDropped.Add(1)
		return true
	}
	c.lastSeq.Store(env.GetSeq())
	if handled, alive := c.session(env, now); handled {
		return alive
	}
	class := payloadClassOf(env)
	switch class {
	case pb.PayloadClass_PAYLOAD_CLASS_MOVE, pb.PayloadClass_PAYLOAD_CLASS_SKILL, pb.PayloadClass_PAYLOAD_CLASS_WORLD_COMMAND,
		pb.PayloadClass_PAYLOAD_CLASS_PICKUP, pb.PayloadClass_PAYLOAD_CLASS_ASSET_COMMAND:
		// Asset commands go to the character's map loop like world commands
		// (05_technology/02 §1.1 command delivery, P2-B04).
	default:
		c.g.log.Warn(c.ctx(), "security: payload not accepted upstream", append(c.attrs(), slog.String("class", class.String()))...)
		c.disconnect(pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION, reasonProtocol, "payload not accepted upstream")
		return false
	}
	if _, dup := c.dupes[env.GetRequestId()]; dup && env.GetRequestId() != "" && !idempotentClass(class) && !readOnlyQuery(env) {
		// Already delivered by the previous connection (P1-B11). Asset
		// commands and pickups are delivered again: the asset kernel answers
		// a repeated request_id with its stored result (05_technology/02 §2),
		// and a dropped resend would never be answered. Read-only map
		// queries are delivered again too: their reply went to the old
		// connection, and answering twice changes nothing.
		c.g.stats.ResumeDuplicates.Add(1)
		return true
	}
	if bucket, ok := bucketOf(env, class); ok {
		if admitted, alive := c.admitClass(bucket, env, now); !admitted {
			return alive
		}
	}
	c.deliver(env, class, now)
	return true
}

// idempotentClass reports the payload classes the asset kernel answers
// idempotently by request_id.
func idempotentClass(class pb.PayloadClass) bool {
	return class == pb.PayloadClass_PAYLOAD_CLASS_ASSET_COMMAND || class == pb.PayloadClass_PAYLOAD_CLASS_PICKUP
}

// readOnlyQuery reports the world commands that only read map state and
// answer the sender, with no side effect, so a resend after a reconnect is
// delivered again rather than dropped:
//
//   - NpcServiceOpen (P2-A17): the NPC's service menu;
//   - AttributeDetailRequest (P2-S07c): the attribute breakdown;
//   - TutorialHelpRequest (P2-S07): the help list.
//
// Moves, skills, respawns, recalls and tutorial skips change state and keep
// the P1-B11 rule. The read-only asset-class queries (AssetViewRequest,
// ShopViewRequest, TeleportDestinationsRequest, …) are already delivered
// again by idempotentClass.
func readOnlyQuery(env *pb.Envelope) bool {
	switch env.GetPayload().(type) {
	case *pb.Envelope_NpcServiceOpen, *pb.Envelope_AttributeDetailRequest, *pb.Envelope_TutorialHelpRequest:
		return true
	}
	return false
}

// admitClass applies the bucket, except to a repeated request_id of an
// asset class: the asset kernel answers it with the stored result, so it
// takes no token and is never limited (05_technology/01 §8.2, SEC-005).
func (c *conn) admitClass(bucket string, env *pb.Envelope, now int64) (admitted, alive bool) {
	seen := c.limits.seen[bucket]
	if seen != nil && seen.has(env.GetRequestId()) {
		return true, true
	}
	admitted, alive = c.admit(bucket, env, now)
	if admitted && seen != nil {
		seen.add(env.GetRequestId())
	}
	return admitted, alive
}

// session handles the payloads the gateway itself answers: heartbeats,
// world entry and the reconnect acknowledgement. handled is false for
// anything else.
func (c *conn) session(env *pb.Envelope, now int64) (handled, alive bool) {
	switch p := env.GetPayload().(type) {
	case *pb.Envelope_Heartbeat:
		c.send(&pb.Envelope{Payload: &pb.Envelope_HeartbeatAck{HeartbeatAck: &pb.HeartbeatAck{
			ClientTimeUnixMs: p.Heartbeat.GetClientTimeUnixMs(), ServerTimeUnixMs: now}}})
		return true, c.renewLease()
	case *pb.Envelope_ResumeAck:
		// The client applied the snapshot: the last step of a reconnect
		// (15 §4), recorded here, not a world command (P1-B11).
		c.resumeAck(env, now)
		return true, true
	case *pb.Envelope_EnterWorldRequest:
		// Enter-world orchestration runs here, not in the map loop (P1-B09).
		c.enterWorld(env)
		return true, !c.closing()
	}
	return false, true
}

// admit takes a token from the command-class bucket. Over the limit it
// emits security.rate.limited, counts the hit in the violation window and
// drops (DROP) or rejects (REJECT) the command; reaching the window's count
// emits security.cheat.signal(RATE) and disconnects, nothing more (SEC-005:
// rate limiting only, no penalty).
func (c *conn) admit(bucket string, env *pb.Envelope, now int64) (admitted, alive bool) {
	if c.limits.buckets[bucket].allow(now) {
		return true, true
	}
	spec := c.limits.specs[bucket]
	c.g.stats.RateLimited.Add(1)
	inWindow, tripped := c.limits.violation.hit(now)
	c.emit(evRateLimited, env, now, telemetry.String("command_class", bucket), telemetry.Int("window_count", inWindow),
		telemetry.Int("limit", spec.burst), telemetry.String("action", spec.action))
	if tripped {
		c.emit(evCheatSignal, env, now, telemetry.String("signal_types", "RATE"),
			telemetry.Int("model_version", c.g.cfg.AntiCheat.SignalModelVersion), telemetry.String("action", "DISCONNECT"))
		c.g.log.Warn(c.ctx(), "security: rate violation window reached", append(c.attrs(), slog.Int64("hits", inWindow))...)
		c.disconnect(pb.ErrorCode_ERROR_CODE_RATE_ABUSE_DISCONNECTED, reasonRateAbuse, "rate violation window reached")
		return false, false
	}
	if spec.action == actionReject {
		c.reply(env, pb.ErrorCode_ERROR_CODE_RATE_LIMITED)
	}
	return false, true
}

// deliver hands the command to the character's map loop through the
// CommandRouter, which never blocks. A refusal (WORLD_NOT_IN_MAP,
// WORLD_BUSY) is answered with the request_id, except for move intents,
// which are dropped like any stale move.
func (c *conn) deliver(env *pb.Envelope, class pb.PayloadClass, now int64) {
	ci := c.identity()
	err := c.g.d.Router.Deliver(port.Command{Character: port.CharacterID(ci.CharacterID), Conn: port.ConnID(ci.ConnID),
		SessionVersion: ci.SessionVersion, Envelope: env, ReceivedUnixMs: now})
	if err == nil {
		c.noteDelivered(env, class, now)
		return
	}
	c.g.stats.Undeliverable.Add(1)
	if class != pb.PayloadClass_PAYLOAD_CLASS_MOVE {
		c.reply(env, port.CodeOf(err))
	}
}

// reply answers an upstream envelope with an ErrorReply carrying its
// request_id.
func (c *conn) reply(env *pb.Envelope, code pb.ErrorCode) {
	c.send(&pb.Envelope{RequestId: env.GetRequestId(), Payload: &pb.Envelope_Error{Error: &pb.ErrorReply{Code: code}}})
}

// emit sends a security event about this connection's character. The
// emitter never blocks; a refused event is logged, never fatal.
func (c *conn) emit(name string, env *pb.Envelope, now int64, fields ...telemetry.Field) {
	ci := c.identity()
	ev := telemetry.Event{Name: name, Class: telemetry.ClassAudit, OccurredUnixMs: now, Character: ci.CharacterID,
		Account: ci.AccountID, RequestID: env.GetRequestId(), Fields: fields}
	if err := c.g.d.Telemetry.Emit(ev); err != nil {
		c.g.log.Warn(c.ctx(), "telemetry: event refused", append(c.attrs(), slog.String("event", name), slog.String("error", err.Error()))...)
	}
}
