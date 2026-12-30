package inventory

import (
	"context"
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

// The GM equip (GM_EQUIP_ITEM, P2-D09 workshop equipment part): the GM puts
// a piece from a test account character's bag on. It is a server-only
// asset command (payload GmEquipItem, built by the GM debug interface with
// the piece as its one target), idempotent by (character, request_id),
// assembled only in dev and test. After the test-account check it runs
// ITEM_EQUIP's own handler (equipPiece): the same bag-only rule, slot
// choice, swap and refusals, the same events, every one test-marked
// (tx.Work.MarkTest). The combat-state refusal is the map loop's precheck
// and does not apply: the GM command enters no loop.

// gmEquipCodes are ITEM_EQUIP's refusals plus the test-account one.
var gmEquipCodes = append([]pb.ErrorCode{pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT,
	pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT}, equipCodes...)

// RegisterGMEquip adds GM_EQUIP_ITEM to reg (dev and test assemblies).
// d.Tests reads the account test mark; items are the item parameters, as
// for RegisterEquip.
func RegisterGMEquip(reg *tx.Registry, d Deps, items item.Params) error {
	if d.Tests == nil || len(items.Slots) == 0 || len(items.Templates) == 0 {
		return errors.New("inventory: RegisterGMEquip needs test accounts and the item slots and templates")
	}
	if d.Store == nil {
		d.Store = dbStore
	}
	if d.Views == nil {
		d.Views = dbViews
	}
	h := equipHandlers{handlers: handlers{d: d}, items: items}
	return reg.Register(tx.Handler{Operation: pb.AssetOperation_ASSET_OPERATION_GM_EQUIP_ITEM, Scope: tx.ScopeCharacter,
		ServerOnly: true, Codes: gmEquipCodes, Events: []string{instance.EventMoved, EventEquipped}, Locks: bagLocks,
		Run: h.gmEquip})
}

func (h equipHandlers) gmEquip(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	p, ok := w.Cmd.Payload.(*pb.GmEquipItem)
	if !ok || p.GetOperator() == "" || p.GetInstanceId() == "" {
		return invalid()
	}
	test, err := h.d.Tests.IsTestAccount(ctx, w.Cmd.Account)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("inventory: test mark of account %d: %w", w.Cmd.Account, err)
	}
	if !test {
		return reject(pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT)
	}
	w.MarkTest()
	return h.equipPiece(ctx, w, p.GetInstanceId(), p.GetEquipSlot())
}
