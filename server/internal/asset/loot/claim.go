package loot

import (
	"context"
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/lootdb"
)

// The expiry of an owner-only drop (the tutorial weapon, ISS-331; 总指挥
// 2026-12-25): it is not destroyed but claimed for its owner, through the
// same PICKUP command a player's pickup uses, as the owner, under the
// character lock and with the fixed request ID ClaimRequestID: the bag,
// or the reward stash when the bag is full (Overflow). The drop row lock
// inside PICKUP serialises it with the owner's own pickup, so exactly one
// of them moves the instance; a retry, a second timer or a reconnect
// replays the stored result.

// ClaimRequestID is the request ID of the claim of an owner-only drop at
// its expiry (sub key the drop ID): the same for every trigger.
func ClaimRequestID(dropID int64) string { return "tutorial-claim:" + strconv.FormatInt(dropID, 10) }

// claimOwnerOnly answers the expiry of owner-only drop d: its terminal
// state once closed, its live state while its expiry is ahead, else the
// outcome of the claim. A refusal other than "already picked" (the owner
// picked it first) leaves it unanswered: the loop asks again later.
func (s *Service) claimOwnerOnly(ctx context.Context, d lootdb.Drop) (lootplan.ExpireResult, error) {
	res := lootplan.ExpireResult{DropID: d.DropID, State: d.State}
	switch {
	case !d.Live():
		res.ClosedAtUnixMs = closedMs(d.ClosedAt)
		return res, nil
	case s.d.Clock.Now().Before(d.ExpiresAt):
		return res, nil
	}
	owner := d.Owner.CharacterID
	acct, err := s.d.Accounts.AccountOf(ctx, owner)
	if err != nil {
		return res, fmt.Errorf("loot: claim drop %d: account of %d: %w", d.DropID, owner, err)
	}
	if acct == 0 {
		return res, fmt.Errorf("loot: claim drop %d: owner %d has no account", d.DropID, owner)
	}
	cmd, err := NewPickupCommand(lootplan.PickupRequest{CharacterID: owner, RequestID: ClaimRequestID(d.DropID),
		DropID: d.DropID}, acct, s.d.Clock.Now())
	if err != nil {
		return res, fmt.Errorf("loot: claim drop %d: %w", d.DropID, err)
	}
	out := s.d.Exec.Execute(ctx, cmd).Result
	switch {
	case out.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS:
		res.State, res.ClaimedBy, res.ClosedAtUnixMs = lootplan.StatePicked, owner, s.d.Clock.Now().UnixMilli()
		return res, nil
	case out.GetErrorCode() == pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED:
		after, _, err := lootdb.GetDrop(ctx, s.d.Pool, d.DropID)
		if err != nil {
			return res, err
		}
		res.State, res.ClosedAtUnixMs = after.State, closedMs(after.ClosedAt)
		return res, nil
	}
	return res, fmt.Errorf("loot: claim drop %d: %s %s", d.DropID, out.GetResult(), out.GetErrorCode())
}
