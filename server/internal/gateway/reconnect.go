package gateway

import (
	"context"
	"log/slog"
	"sync"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Reconnect (P1-B11; 02_requirements/15 §4): the client trades its session
// token for a new ticket (account.SelectCharacter) and opens a new
// connection whose HandshakeRequest names the previous connection
// (resume_connection_id). The recovery runs in the order of 15 §4:
// authentication (the ticket), the character lease (the previous
// connection, if still open, is closed and its character leaves with a
// final save before anything else), whether the scene still exists and
// the authoritative snapshot (EnterWorldRequest → WorldSessions.Join, the
// world loads the latest save; combat state is never restored, ISS-139),
// then the client's ResumeAck. P1 has no pending asset transactions, so
// the "unfinished transaction query" step is empty.
//
// Commands sent before the drop and never answered are judged by upstream
// seq: the handshake response carries the last seq the previous connection
// handled (resume_last_seq, resume_seq_known); and a command it delivered
// to the world within net.request_timeout_ms before closing is dropped,
// not executed again, when the new connection resends it with the same
// request_id.

// resumeRecord is what a closed connection leaves for its successor.
type resumeRecord struct {
	accountID, characterID, sessionVersion int64
	lastSeq                                uint64
	requestIDs                             map[string]struct{}
	expiresMs                              int64
}

// resumeBook keeps the records of recently closed connections for
// net.disconnect_timeout_ms (single node; nothing here is an asset fact).
type resumeBook struct {
	mu   sync.Mutex
	byID map[string]resumeRecord
}

func (b *resumeBook) put(id string, r resumeRecord, nowMs int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.byID == nil {
		b.byID = map[string]resumeRecord{}
	}
	for k, v := range b.byID {
		if v.expiresMs <= nowMs {
			delete(b.byID, k)
		}
	}
	b.byID[id] = r
}

func (b *resumeBook) get(id string, nowMs int64) (resumeRecord, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	r, ok := b.byID[id]
	return r, ok && r.expiresMs > nowMs
}

// sentCommand is a command delivered to the world, kept for duplicate
// detection after a reconnect.
type sentCommand struct {
	requestID string
	atMs      int64
}

// noteDelivered remembers a delivered command with a request_id (read
// loop only).
func (c *conn) noteDelivered(env *pb.Envelope, class pb.PayloadClass, nowMs int64) {
	if env.GetRequestId() == "" || class == pb.PayloadClass_PAYLOAD_CLASS_MOVE {
		return
	}
	window := int64(c.g.cfg.Net.RequestTimeout)
	keep := c.sent[:0]
	for _, s := range c.sent {
		if s.atMs > nowMs-window {
			keep = append(keep, s)
		}
	}
	c.sent = append(keep, sentCommand{requestID: env.GetRequestId(), atMs: nowMs})
}

// recordForResume stores the closed connection's last handled seq and
// recent request IDs; it runs after the read loop returned.
func (c *conn) recordForResume() {
	ci := c.identity()
	now := c.g.clk.Now().UnixMilli()
	ids := make(map[string]struct{}, len(c.sent))
	for _, s := range c.sent {
		if s.atMs > now-int64(c.g.cfg.Net.RequestTimeout) {
			ids[s.requestID] = struct{}{}
		}
	}
	c.g.resume.put(ci.ConnID, resumeRecord{accountID: ci.AccountID, characterID: ci.CharacterID,
		sessionVersion: ci.SessionVersion, lastSeq: c.lastSeq.Load(), requestIDs: ids,
		expiresMs: now + int64(c.g.cfg.Net.DisconnectTimeout)}, now)
}

// resumeFrom handles resume_connection_id at the handshake: an open
// previous connection of the same account and character is replaced first
// (its character leaves and saves), then its record is read. It returns
// the last seq that connection handled and whether it is known.
func (c *conn) resumeFrom(previous string) (uint64, bool) {
	ci := c.identity()
	c.resumeStartMs = c.g.clk.Now().UnixMilli()
	c.g.stats.Reconnects.Add(1)
	same := func(o ConnInfo) bool {
		return o.ConnID == previous && o.CharacterID == ci.CharacterID && o.SessionVersion <= ci.SessionVersion
	}
	if err := c.g.replaceConns(ci, same); err != nil {
		c.g.log.Warn(c.ctx(), "reconnect: previous connection still leaving", append(c.attrs(), slog.String("error", err.Error()))...)
	}
	r, ok := c.g.resume.get(previous, c.g.clk.Now().UnixMilli())
	if !ok || r.accountID != ci.AccountID || r.characterID != ci.CharacterID {
		c.g.log.Info(c.ctx(), "reconnect handshake: previous connection unknown", append(c.attrs(),
			slog.String("previous_conn_id", previous))...)
		return 0, false
	}
	c.dupes = r.requestIDs
	c.g.log.Info(c.ctx(), "reconnect handshake", append(c.attrs(), slog.String("previous_conn_id", previous),
		slog.Uint64("resume_last_seq", r.lastSeq))...)
	return r.lastSeq, true
}

// replaceConns closes the other connections of ci's account that match:
// a superseded session's get SessionTakenOver, this session's own get
// DisconnectNotice{CHARACTER_LEASE_HELD} (replaced by a newer connection);
// it waits until they have left the world, at most net.request_timeout_ms.
func (g *Gateway) replaceConns(ci ConnInfo, match func(ConnInfo) bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), g.requestTimeout())
	defer cancel()
	at := g.clk.Now().UnixMilli()
	old := g.accountConns(ci.AccountID, func(o ConnInfo) bool {
		return o.ConnID != ci.ConnID && o.SessionVersion <= ci.SessionVersion && match(o)
	})
	for _, o := range old {
		if o.identity().SessionVersion < ci.SessionVersion {
			o.takenOver(pb.TakeoverReason_TAKEOVER_REASON_OTHER_DEVICE, at)
			continue
		}
		o.revoked.Store(true)
		o.disconnect(pb.ErrorCode_ERROR_CODE_CHARACTER_LEASE_HELD, reasonReplaced, "replaced by a newer connection of this session")
	}
	return waitLeft(ctx, old)
}

// resumeAck completes a reconnect (the client applied the snapshot): it is
// recorded and logged, never delivered to the world.
func (c *conn) resumeAck(env *pb.Envelope, nowMs int64) {
	if c.resumeStartMs == 0 {
		return
	}
	d := nowMs - c.resumeStartMs
	c.resumeStartMs = 0
	c.g.stats.ReconnectsCompleted.Add(1)
	c.g.stats.ReconnectMsTotal.Add(d)
	c.g.log.Info(c.ctx(), "reconnect completed", append(c.attrs(), slog.Int64("duration_ms", d),
		slog.Uint64("snapshot_tick", env.GetResumeAck().GetSnapshotTick()))...)
}

// reconnectRefused counts and logs a reconnect handshake that failed.
func (c *conn) reconnectRefused(code pb.ErrorCode) {
	c.g.stats.Reconnects.Add(1)
	c.g.stats.reconnectFailed(code.String())
	c.g.log.Info(c.ctx(), "reconnect refused", slog.String("conn_id", c.identity().ConnID), slog.String("code", code.String()))
}
