package gateway

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/coder/websocket"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

var _ account.ConnectionEnder = (*Gateway)(nil)

// EndOlderSessions ends this node's connections of an account whose
// session version is below version (P1-B10 takeover, account.Service):
// each gets SessionTakenOver{reason, at} as its last frame and is closed;
// nothing it sends afterwards is processed. It returns once every one of
// them has left its map (final save) and released its lease, also those
// already closing when it was called, or with an error after
// net.request_timeout_ms. Connections on other nodes are not reached: P1
// runs one game server; their leases lapse within net.disconnect_timeout_ms.
//
// The 60-second combat lingering of 02_requirements/15 §2.2 step 4 is P4:
// in P1 the old character leaves at once.
func (g *Gateway) EndOlderSessions(ctx context.Context, accountID, version int64, reason pb.TakeoverReason) error {
	ctx, cancel := context.WithTimeout(ctx, g.requestTimeout())
	defer cancel()
	at := g.clk.Now().UnixMilli()
	ended := g.accountConns(accountID, func(ci ConnInfo) bool { return ci.SessionVersion < version })
	for _, c := range ended {
		c.takenOver(reason, at)
	}
	if err := waitLeft(ctx, ended); err != nil {
		return fmt.Errorf("gateway: end sessions of account %d below version %d: %w", accountID, version, err)
	}
	return nil
}

// accountConns lists the open and still-leaving connections of an account
// that match.
func (g *Gateway) accountConns(accountID int64, match func(ConnInfo) bool) []*conn {
	var out []*conn
	seen := map[*conn]bool{}
	each := func(_, v any) bool {
		c := v.(*conn)
		if ci := c.identity(); ci.AccountID == accountID && match(ci) && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
		return true
	}
	g.conns.Range(each)
	g.leaving.Range(each)
	return out
}

// waitLeft waits until every connection has finished leaving the world.
func waitLeft(ctx context.Context, conns []*conn) error {
	for _, c := range conns {
		select {
		case <-c.left:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// takenOver revokes the connection: from now on nothing it sends is
// processed; SessionTakenOver goes out as the last frame, then it closes
// and its character leaves with reason TAKEOVER (or REVOKED).
func (c *conn) takenOver(reason pb.TakeoverReason, atMs int64) {
	lr := port.LeaveTakeover
	if reason == pb.TakeoverReason_TAKEOVER_REASON_SESSION_REVOKED {
		lr = port.LeaveRevoked
	}
	c.leaveReason.Store(uint32(lr))
	c.revoked.Store(true)
	c.g.log.Info(c.ctx(), "session taken over", append(c.attrs(), slog.String("reason", reason.String()))...)
	c.send(&pb.Envelope{Payload: &pb.Envelope_SessionTakenOver{SessionTakenOver: &pb.SessionTakenOver{
		Reason: reason, AtUnixMs: atMs}}})
	c.close(reasonTakeover, websocket.StatusPolicyViolation)
}
