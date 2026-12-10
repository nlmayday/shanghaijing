package gateway

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// LeaseStore holds characters' online leases (persist/README.md §6.2;
// authredis.Store). Errors mean Redis is unavailable.
type LeaseStore interface {
	// AcquireLease takes the lease (SET NX PX); false when another holds it.
	AcquireLease(ctx context.Context, characterID, accountID int64, holder string, ttl time.Duration) (bool, error)
	// RenewLease extends it, retaking a lost lease under the same holder;
	// false when another holds it.
	RenewLease(ctx context.Context, characterID, accountID int64, holder string, ttl time.Duration) (bool, error)
	// ReleaseLease deletes it only when holder has it.
	ReleaseLease(ctx context.Context, characterID, accountID int64, holder string) error
}

// CharacterReader reads character rows (accountdb.Store). A missing row is
// account.ErrNotFound; other errors mean the database is unavailable.
type CharacterReader interface {
	CharacterByID(ctx context.Context, id int64) (account.Character, error)
	// RecordLogin stamps the character's last login (the select card's
	// "最近登录") in one transaction; called once per successful new entry.
	RecordLogin(ctx context.Context, characterID int64, at time.Time) error
}

// enterWorld runs the enter-world orchestration for an EnterWorldRequest
// (15 §4; P1-B09): the connection is already authenticated by its ticket;
// then take the online lease, read the character profile, join the map
// (the world loads the saved state inside Join, P1-S04) and send the
// initial snapshot with the request's request_id. Any failure releases the
// lease and answers the step's error code; the connection stays open on
// the character-select side.
func (c *conn) enterWorld(env *pb.Envelope) {
	if c.entered.Load() {
		c.reply(env, pb.ErrorCode_ERROR_CODE_WORLD_ALREADY_ENTERED)
		return
	}
	ci := c.identity()
	// One connection per account in the world: older connections of this
	// session (a drop not yet detected) and of superseded sessions are
	// closed and their characters leave with a final save first (P1-B11).
	if err := c.g.replaceConns(ci, func(ConnInfo) bool { return true }); err != nil {
		c.g.log.Warn(c.ctx(), "enter world: older connection still leaving", append(c.attrs(), slog.String("error", err.Error()))...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), c.g.requestTimeout())
	defer cancel()
	ok, err := c.g.d.Leases.AcquireLease(ctx, ci.CharacterID, ci.AccountID, c.holder(), c.g.leaseTTL())
	if err != nil || !ok {
		code := pb.ErrorCode_ERROR_CODE_CHARACTER_LEASE_HELD
		if err != nil {
			code = pb.ErrorCode_ERROR_CODE_UNAVAILABLE
			c.g.log.Warn(ctx, "enter world: lease store unavailable", append(c.attrs(), slog.String("error", err.Error()))...)
		}
		c.reply(env, code)
		return
	}
	// The world pushes tick updates as soon as the character is joined, maybe
	// before join returns: hold them until the snapshot is queued.
	c.holdWorldPushes()
	res, code := c.join(ctx, env, ci)
	if code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		c.releaseWorldPushes(false)
		c.releaseLease()
		c.reply(env, code)
		return
	}
	c.leased.Store(true)
	c.entered.Store(true)
	// The snapshot goes out first: once joined the world already pushes tick
	// updates, so nothing slow (the stamp below is a database write) may sit
	// between the join and the snapshot, or an update overtakes it.
	c.send(&pb.Envelope{RequestId: env.GetRequestId(), Payload: &pb.Envelope_WorldSnapshot{WorldSnapshot: res.Snapshot}})
	c.releaseWorldPushes(true)
	// A new entry stamps the last login; a resume (reconnect) is the same
	// play session and leaves it alone. A failed stamp only costs the select
	// card's cosmetic field, so the entry goes on.
	if c.resumeStartMs == 0 {
		if err := c.g.d.Characters.RecordLogin(ctx, ci.CharacterID, c.g.clk.Now()); err != nil {
			c.g.log.Warn(ctx, "enter world: record last login failed", append(c.attrs(), slog.String("error", err.Error()))...)
		}
	}
	c.g.log.Info(ctx, "entered world", append(c.attrs(), slog.String("instance", string(res.Instance)))...)
}

// join reads the profile and joins the map; it returns the failing step's
// code, UNSPECIFIED on success.
func (c *conn) join(ctx context.Context, env *pb.Envelope, ci ConnInfo) (port.JoinResult, pb.ErrorCode) {
	ch, err := c.g.d.Characters.CharacterByID(ctx, ci.CharacterID)
	if err == nil && (ch.AccountID != ci.AccountID || ch.Lifecycle != account.LifecycleActive) {
		err = account.ErrNotFound
	}
	// The account-level test mark (P2-B17): a missing account is refused like
	// a missing character, never let in as a formal one.
	isTest := false
	if err == nil {
		isTest, err = c.g.d.TestAccounts.IsTestAccount(ctx, ch.AccountID)
	}
	if err != nil {
		if errors.Is(err, account.ErrNotFound) {
			return port.JoinResult{}, pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND
		}
		c.g.log.Warn(ctx, "enter world: character or test mark read failed", append(c.attrs(), slog.String("error", err.Error()))...)
		return port.JoinResult{}, pb.ErrorCode_ERROR_CODE_UNAVAILABLE
	}
	res, err := c.g.d.Sessions.Join(ctx, port.JoinRequest{Character: port.CharacterID(ci.CharacterID),
		Conn: port.ConnID(ci.ConnID), SessionVersion: ci.SessionVersion, RequestID: env.GetRequestId(),
		Profile: port.Profile{Account: port.AccountID(ch.AccountID), Name: ch.DisplayName, ClassID: ch.ClassID,
			AppearanceID: ch.Appearance["preset_id"], IsTest: isTest}})
	if err != nil {
		c.g.log.Info(ctx, "enter world: join refused", append(c.attrs(), slog.String("error", err.Error()))...)
		return port.JoinResult{}, port.CodeOf(err)
	}
	if res.Snapshot == nil {
		return port.JoinResult{}, pb.ErrorCode_ERROR_CODE_INTERNAL
	}
	return res, pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

// holder is this connection's lease value "<node>:<conn>:<session_version>".
func (c *conn) holder() string {
	ci := c.identity()
	return account.Lease{Node: c.g.cfg.NodeID, Conn: ci.ConnID, SessionVersion: ci.SessionVersion}.String()
}

// renewLease extends the lease on a heartbeat. Another holder having it
// ends this connection (the character then leaves its map); a Redis error
// is logged and the lease simply runs on until the next heartbeat.
func (c *conn) renewLease() bool {
	if !c.leased.Load() {
		return true
	}
	ci := c.identity()
	ctx, cancel := context.WithTimeout(context.Background(), c.g.requestTimeout())
	defer cancel()
	held, err := c.g.d.Leases.RenewLease(ctx, ci.CharacterID, ci.AccountID, c.holder(), c.g.leaseTTL())
	if err != nil {
		c.g.log.Warn(ctx, "lease renew failed", append(c.attrs(), slog.String("error", err.Error()))...)
		return true
	}
	if !held {
		c.leased.Store(false) // someone else's lease now: never release it
		c.g.log.Warn(ctx, "lease taken by another connection", c.attrs()...)
		c.disconnect(pb.ErrorCode_ERROR_CODE_CHARACTER_LEASE_HELD, reasonLeaseLost, "online lease held elsewhere")
		return false
	}
	return true
}

// releaseLease deletes this connection's lease (compare-and-delete).
func (c *conn) releaseLease() {
	ci := c.identity()
	ctx, cancel := context.WithTimeout(context.Background(), c.g.requestTimeout())
	defer cancel()
	if err := c.g.d.Leases.ReleaseLease(ctx, ci.CharacterID, ci.AccountID, c.holder()); err != nil {
		c.g.log.Warn(ctx, "lease release failed", append(c.attrs(), slog.String("error", err.Error()))...)
	}
}

// closing reports whether the connection has been closed.
func (c *conn) closing() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

// leaseTTL is net.disconnect_timeout_ms (DEC-2026-108⑤).
func (g *Gateway) leaseTTL() time.Duration {
	return time.Duration(g.cfg.Net.DisconnectTimeout) * time.Millisecond
}

// requestTimeout bounds one store call (net.request_timeout_ms).
func (g *Gateway) requestTimeout() time.Duration {
	return time.Duration(g.cfg.Net.RequestTimeout) * time.Millisecond
}
