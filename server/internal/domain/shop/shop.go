// Package shop is the NPC shop (P2-B10; 02_requirements/24 §2, §3, §8.1,
// §9, §11; 05_technology/02 §8; 02_requirements/15 §8; FR-NPC-001): the
// SHOP_BUY and SHOP_BUY_UNDO asset commands and the shop view.
//
// One SHOP_BUY is one asset transaction: the offer version and price check
// (the client's expected total against econ.ShopUnitPrice × quantity), the
// purchase limit and stock counters (per business day or week, 05:00), the
// wallet debit, the delivery into the bag (merged into an existing stack
// of the same template, binding and source through instance.MergeIn
// (ISS-278), else new stacks), the counters' increments and the order row
// commit together or not at all. A retry with the same request_id is the
// stored result (the executor's idempotency). npc.store.purchase.completed
// (with the limit before and after) is emitted after the commit.
//
// SHOP_BUY_UNDO reverses one purchase within the shop's undo window when
// the delivered instances are untouched (not used, split, merged,
// transferred or locked) and the purchase did not merge into an existing
// stack: the instances are destroyed, the debit is reversed by a paired
// entry, the counters are given back and the order is marked UNDONE.
//
// The world checks the NPC, its distance and the service's state before
// submitting (P2-A17, WORLD_NPC_OUT_OF_RANGE 1060); the kernel decides the
// offer, its tier, version and price, the limits, the balance and the bag.
package shop

import (
	"context"
	"errors"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// Catalog is the bound shop configuration (bind.Shops).
type Catalog interface {
	Shop(id string) (bind.Shop, bool)
	Offer(id string) (bind.ShopOffer, bool)
	Offers(shopID string) []bind.ShopOffer
	MapTier(mapID string) int
}

// TestAccounts reads the account test mark (persist/accountdb), for the
// wallet entries' events.
type TestAccounts interface {
	IsTestAccount(ctx context.Context, accountID int64) (bool, error)
}

// Deps are the handlers' and the viewer's collaborators.
type Deps struct {
	// Catalog returns the configuration in force; a command reads it once.
	Catalog  func() Catalog
	Ledger   *wallet.Ledger
	Tests    TestAccounts
	Calendar clock.Calendar // business days (05:00) for limit periods
}

func (d Deps) check() error {
	if d.Catalog == nil || d.Ledger == nil || d.Tests == nil || d.Calendar.Location() == nil {
		return errors.New("shop: needs Catalog, Ledger, Tests and a Calendar")
	}
	return nil
}

// EventPurchaseCompleted is emitted after a purchase commits
// (06_data/03 §6; internal/telemetry/events.yaml).
const EventPurchaseCompleted = "npc.store.purchase.completed"

// Business types of the ledgers (wallet entries and instance events).
const (
	businessBuy  = "SHOP_BUY"
	businessUndo = "SHOP_BUY_UNDO"
	// rootKind is the generating root event kind of a shop delivery
	// (instance.ValidRootEvent); the ref is the order ID.
	rootKind = "shop:"
	// storeSource is the source class of delivered stacks (06_data/03 §2
	// STORE); the undo's refund is a SINK reversal, not STORE (ISS-300①).
	storeSource = "STORE"
	bagKind     = "BAG"
)

var buyCodes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, pb.ErrorCode_ERROR_CODE_SHOP_OFFER_NOT_FOUND,
	pb.ErrorCode_ERROR_CODE_SHOP_OFFER_CHANGED, pb.ErrorCode_ERROR_CODE_SHOP_PRICE_CHANGED,
	pb.ErrorCode_ERROR_CODE_SHOP_LIMIT_REACHED, pb.ErrorCode_ERROR_CODE_SHOP_STOCK_EXHAUSTED,
	pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT,
	pb.ErrorCode_ERROR_CODE_BAG_FULL, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND, pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION,
	pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID}

var undoCodes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, pb.ErrorCode_ERROR_CODE_SHOP_UNDO_EXPIRED,
	pb.ErrorCode_ERROR_CODE_SHOP_UNDO_NOT_ELIGIBLE, pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION}

// Register adds the SHOP_BUY and SHOP_BUY_UNDO handlers to reg.
func Register(reg *tx.Registry, d Deps) error {
	if err := d.check(); err != nil {
		return err
	}
	h := handler{d: d}
	for _, x := range []tx.Handler{
		{Operation: pb.AssetOperation_ASSET_OPERATION_SHOP_BUY, Locks: h.buyLocks, Codes: buyCodes, Run: h.buy,
			Events: []string{instance.EventCreated, instance.EventMergedIn, wallet.EventEntryPosted, EventPurchaseCompleted}},
		{Operation: pb.AssetOperation_ASSET_OPERATION_SHOP_BUY_UNDO, Locks: characterLock, Codes: undoCodes, Run: h.undo,
			Events: []string{instance.EventDestroyed, wallet.EventEntryPosted}},
	} {
		x.Scope = tx.ScopeCharacter
		if err := reg.Register(x); err != nil {
			return err
		}
	}
	return nil
}

type handler struct{ d Deps }

func characterLock(c tx.Command) ([]tx.LockKey, error) {
	return []tx.LockKey{{Type: tx.ResCharacter, ID: c.Actor}}, nil
}

// buyLocks: the character, and the account for an account-wide limit (the
// account lock serialises the account's characters on that counter).
func (h handler) buyLocks(c tx.Command) ([]tx.LockKey, error) {
	keys, _ := characterLock(c)
	if o, ok := h.d.Catalog().Offer(c.Body.GetShopBuy().GetOfferId()); ok && o.HasLimit && o.LimitScope == "ACCOUNT" {
		keys = append(keys, tx.LockKey{Type: tx.ResAccount, ID: c.Account})
	}
	return keys, nil
}

func reject(code pb.ErrorCode) (tx.Outcome, error) { return tx.Reject(code), nil }

func invalid() (tx.Outcome, error) {
	return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
}
