package gmgrant

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	"github.com/nlmayday/shanghaijing/server/internal/domain/reward/grantkey"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
)

// grantBusiness is the wallet business type of GM-granted currency: a
// literal so the wallet reason scan resolves it.
const grantBusiness = "GM_GRANT"

// Currencies and cultivation of a grant (P2-D09). Both are credits through
// their ledgers, never a balance setter (TX-015): every currency line is one
// wallet entry and the cultivation one cultivation entry, each with source
// class TEST and business type GM_GRANT, in the grant's transaction.

// checkMoney refuses non-positive currency amounts, a negative cultivation
// and lines the assembly cannot post, before anything is written.
func (h handler) checkMoney(req *pb.GrantTestItemsRequest) *tx.Outcome {
	refuse := func(code pb.ErrorCode) *tx.Outcome {
		out := tx.Reject(code)
		return &out
	}
	for _, c := range req.GetCurrencies() {
		if c.GetCurrencyId() == "" || c.GetAmount() <= 0 {
			return refuse(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
		}
	}
	switch {
	case req.GetCultivation() < 0:
		return refuse(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
	case len(req.GetCurrencies()) > 0 && h.d.Ledger == nil, req.GetCultivation() > 0 && h.d.Cultivator == nil:
		out := tx.FailFinal(pb.ErrorCode_ERROR_CODE_UNAVAILABLE)
		return &out
	}
	return nil
}

// money posts the currency lines and the cultivation; out is a refusal
// (the transaction rolls back), err an internal failure.
func (c *grantCtx) money(ctx context.Context, d Deps, req *pb.GrantTestItemsRequest) (*tx.Outcome, error) {
	for _, cur := range req.GetCurrencies() {
		if out, err := c.credit(ctx, d.Ledger, cur); out != nil || err != nil {
			return out, err
		}
	}
	if req.GetCultivation() > 0 {
		return nil, c.cultivate(ctx, d.Cultivator, req.GetCultivation())
	}
	return nil, nil
}

func (c *grantCtx) leg(purpose string) string {
	return "char:" + strconv.FormatInt(c.w.Cmd.Actor, 10) + ":gm:" + purpose
}

// credit posts one currency line into the character's wallet. The owner is
// a test account (checked first), so the TEST credit is allowed.
func (c *grantCtx) credit(ctx context.Context, l *wallet.Ledger, cur *pb.GrantCurrencySpec) (*tx.Outcome, error) {
	wtx := walletdb.WithTx(c.w.Tx)
	wl, err := l.OpenCharacterWallet(ctx, wtx, c.w.Cmd.Actor, cur.GetCurrencyId())
	switch {
	case errors.Is(err, wallet.ErrUnknownCurrency):
		out := tx.Reject(pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN)
		return &out, nil
	case errors.Is(err, wallet.ErrScopeMismatch):
		out := tx.Reject(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE)
		return &out, nil
	case err != nil:
		return nil, err
	}
	ps, err := l.PostIn(ctx, wtx, wallet.TestMarks{wl.ID: true}, wallet.Posting{WalletID: wl.ID, Direction: wallet.Credit,
		Amount: cur.GetAmount(), BusinessType: grantBusiness, BusinessID: c.w.Cmd.RequestID,
		Leg: c.leg(cur.GetCurrencyId()), Source: wallet.SourceTest, RequestID: c.w.Cmd.RequestID,
		RootEventID: c.root, ConfigHash: c.w.ConfigHash})
	if err != nil {
		return nil, fmt.Errorf("gmgrant: credit %s: %w", cur.GetCurrencyId(), err)
	}
	c.posted, c.ledger = append(c.posted, ps...), l
	c.lines = append(c.lines, l.Grants(ps)...)
	return nil, nil
}

// cultivate posts the cultivation through the realm credit path; the grant
// line carries what reached the character and whether a boundary cut it.
func (c *grantCtx) cultivate(ctx context.Context, cult Cultivator, amount int64) error {
	p, err := cult.CreditTest(ctx, c.w.Tx, realm.Entry{EntryID: int64(c.w.IDs.Next()), CharacterID: c.w.Cmd.Actor,
		Amount: amount, BaseAmount: amount, Multipliers: []byte("{}"), BusinessType: c.op.BusinessType,
		BusinessID: c.w.Cmd.RequestID, Leg: c.leg("cultivation"), SourceClass: sourceClass,
		RequestID: c.w.Cmd.RequestID, RootEventID: c.root, ConfigHash: c.w.ConfigHash, CreatedAt: c.w.Now})
	if err != nil {
		return fmt.Errorf("gmgrant: cultivation of %d: %w", c.w.Cmd.Actor, err)
	}
	for _, ev := range p.Events {
		ev.Account, ev.TestMarked = c.w.Cmd.Account, true
		c.others = append(c.others, ev)
	}
	c.lines = append(c.lines, &pb.RewardGrant{NameKey: grantkey.Cultivation, Amount: p.Amount, Bound: true,
		Capped: p.Amount < p.Offered})
	return nil
}
