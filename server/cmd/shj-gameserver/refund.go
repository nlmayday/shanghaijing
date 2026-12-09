package main

import (
	"context"
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// refundAccounts resolves a character's account (persist/itemdb).
type refundAccounts interface {
	AccountOf(ctx context.Context, character int64) (int64, error)
}

// channelledRefunder is domain/inventory.Refunder.
type channelledRefunder interface {
	RefundChannelledUse(ctx context.Context, character, account int64, useRequestID string,
		reason pb.RefundReason) (*pb.AssetCommandResult, error)
}

// talismanRefunds adapts the B line's refund of a channelled use to the
// world's port.TalismanRefunder (ISS-275①): it looks the account up and
// submits the refund. A failed lookup leaves the outcome unknown (a plain
// error: the world resends); the refunder's error is a malformed request,
// a definite failure.
type talismanRefunds struct {
	accounts refundAccounts
	refunder channelledRefunder
}

var _ port.TalismanRefunder = talismanRefunds{}

// RefundTalisman implements port.TalismanRefunder.
func (r talismanRefunds) RefundTalisman(ctx context.Context, c port.CharacterID, use string) (*pb.AssetCommandResult, error) {
	acct, err := r.accounts.AccountOf(ctx, int64(c))
	if err != nil {
		return nil, fmt.Errorf("talisman refund: account of character %d: %w", c, err)
	}
	// The world calls this only after a failed position transaction today;
	// the other reasons arrive with the A line's port change (ISS-275① 补充).
	res, err := r.refunder.RefundChannelledUse(ctx, int64(c), acct, use, pb.RefundReason_REFUND_REASON_RELOCATE_FAILED)
	if err != nil {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_INTERNAL, "talisman refund: %v", err)
	}
	return res, nil
}
