package loot

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/lootdb"
)

// BusinessExpire is the business_type of a ground expiry's ledger row.
const BusinessExpire = "LOOT_EXPIRE"

// Expire destroys a drop whose ground expiry passed (port.GroundLoot),
// in one transaction keyed by the drop ID. It locks the drop row, so it
// and a pickup never both close it: a closed drop answers its terminal
// state (EXPIRED, or PICKED when the pickup won); a drop whose expiry is
// still ahead at the commit time answers its live state (PUBLIC once the
// protection passed) and changes nothing; otherwise the instance goes to
// DESTROYED and the drop to EXPIRED. An unknown drop is a *Refusal
// LOOT_NOT_FOUND; any other error leaves the outcome unknown. An
// owner-only drop (the tutorial weapon) is claimed for its owner instead
// (claim.go, ISS-331).
func (s *Service) Expire(ctx context.Context, r lootplan.ExpireRequest) (lootplan.ExpireResult, error) {
	d, found, err := lootdb.GetDrop(ctx, s.d.Pool, r.DropID)
	if err != nil {
		return lootplan.ExpireResult{}, err
	}
	if found && d.OwnerOnly() {
		return s.claimOwnerOnly(ctx, d)
	}
	var res lootplan.ExpireResult
	var op *instance.Op
	err = s.inTx(ctx, func(ctx context.Context, q pgx.Tx) error {
		var err error
		res, op, err = s.expireIn(ctx, q, r.DropID)
		return err
	})
	if err != nil {
		return lootplan.ExpireResult{}, err
	}
	if op != nil {
		for _, ev := range op.Events() {
			s.emit(ev)
		}
	}
	return res, nil
}

func (s *Service) expireIn(ctx context.Context, q pgx.Tx, dropID int64) (lootplan.ExpireResult, *instance.Op, error) {
	d, found, err := lootdb.LockDrop(ctx, q, dropID)
	if err != nil {
		return lootplan.ExpireResult{}, nil, err
	}
	if !found {
		return lootplan.ExpireResult{}, nil, refuse(pb.ErrorCode_ERROR_CODE_LOOT_NOT_FOUND, "expire drop %d", dropID)
	}
	res := lootplan.ExpireResult{DropID: dropID, State: d.State}
	now := s.d.Clock.Now()
	switch {
	case !d.Live():
		res.ClosedAtUnixMs = closedMs(d.ClosedAt)
		return res, nil, nil
	case now.Before(d.ExpiresAt):
		if d.State == lootplan.StateProtected && !now.Before(d.ProtectedUntil) {
			res.State = lootplan.StatePublic
		}
		return res, nil, nil
	}
	// The configuration of the settlement the drop and its expiry come from.
	cfg, err := lootdb.ConfigHash(ctx, q, d.DeathEvent)
	if err != nil {
		return res, nil, err
	}
	key := "expire:" + strconv.FormatInt(dropID, 10)
	op := &instance.Op{RequestID: key, RootEventID: key, BusinessType: BusinessExpire,
		BusinessID: strconv.FormatInt(dropID, 10), ConfigHash: cfg, Now: now, IDs: s.d.IDs}
	st := itemdb.New(q)
	got, err := st.Lock(ctx, d.ItemID)
	if err != nil {
		return res, nil, fmt.Errorf("loot: expire item %d: %w", d.ItemID, err)
	}
	if _, err := instance.Destroy(ctx, st, op, d.ItemID, got[d.ItemID].Version, instance.LocDestroyed); err != nil {
		return res, nil, fmt.Errorf("loot: expire drop %d: %w", dropID, err)
	}
	if err := lootdb.Close(ctx, q, dropID, lootplan.StateExpired, 0, "", now); err != nil {
		return res, nil, err
	}
	res.State, res.ClosedAtUnixMs = lootplan.StateExpired, now.UnixMilli()
	return res, op, nil
}

func closedMs(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

// LiveDrops lists the drops of a map instance that are not closed
// (port.GroundLoot), expired ones included: the loop expires them.
func (s *Service) LiveDrops(ctx context.Context, mapInstance string) ([]lootplan.GroundDropRecord, error) {
	return lootdb.LiveDrops(ctx, s.d.Pool, mapInstance)
}
