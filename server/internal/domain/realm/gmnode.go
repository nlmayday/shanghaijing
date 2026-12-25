package realm

import (
	"context"
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/progressdb"
)

// The GM realm node command (GM_SET_REALM_NODE, P2-S06b, 总指挥
// 2026-12-25): a test account's character is put at a configured node so
// the node gates of chapter 1 can be smoke-tested on the dev host without
// grinding. It is a server-only asset command (payload GmRealmNodeSet,
// built by the GM debug interface), idempotent by (character, request_id)
// through the executor, assembled only in dev and test.
//
// Under the character lock, in one transaction: the node becomes the
// target (raising or lowering), the cultivation inside the node becomes 0,
// the progress version rises (so the world applies the new snapshot), and
// one gm_realm_node_sets row records the operator, the time, the
// character, the account and the nodes from and to. Nothing else moves:
// no breakthrough capacity, no arrival record, no cultivation entry, no
// wallet, bag or ledger row, no domain event (the GM call's
// ops.action.executed is the audit event).

// gmNodeCodes are the refusals of GM_SET_REALM_NODE.
var gmNodeCodes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT,
	pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT}

// GMNodeDeps are the GM node handler's collaborators.
type GMNodeDeps struct {
	Rules Rules
	Tests TestAccounts
}

// RegisterGMNode adds GM_SET_REALM_NODE to reg.
func RegisterGMNode(reg *tx.Registry, d GMNodeDeps) error {
	if d.Tests == nil || len(d.Rules.Params.Nodes) == 0 {
		return errors.New("realm: RegisterGMNode needs the rules and the test accounts")
	}
	h := gmNodeHandler{d: d}
	return reg.Register(tx.Handler{Operation: pb.AssetOperation_ASSET_OPERATION_GM_SET_REALM_NODE,
		Scope: tx.ScopeCharacter, ServerOnly: true, Locks: characterLock, NoEvents: true, Codes: gmNodeCodes, Run: h.run})
}

type gmNodeHandler struct{ d GMNodeDeps }

// inRange reports whether node is a configured node (1..the last row of
// realm/realm_nodes).
func (h gmNodeHandler) inRange(node uint32) bool {
	return node >= 1 && int(node) <= len(h.d.Rules.Params.Nodes)
}

func (h gmNodeHandler) run(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	p, ok := w.Cmd.Payload.(*pb.GmRealmNodeSet)
	if !ok || p.GetOperator() == "" {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	test, err := h.d.Tests.IsTestAccount(ctx, w.Cmd.Account)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("realm: test mark of account %d: %w", w.Cmd.Account, err)
	}
	if !test {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT), nil
	}
	if !h.inRange(p.GetNode()) {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE), nil
	}
	row, err := progressdb.Lock(ctx, w.Tx, w.Cmd.Actor, w.Now)
	if err != nil {
		return tx.Outcome{}, err
	}
	if _, err := progressdb.Save(ctx, w.Tx, w.Cmd.Actor, int(p.GetNode()), 0, w.Now); err != nil {
		return tx.Outcome{}, err
	}
	if err := progressdb.InsertGMNodeSet(ctx, w.Tx, progressdb.GMNodeSet{CharacterID: w.Cmd.Actor,
		RequestID: w.Cmd.RequestID, AccountID: w.Cmd.Account, Operator: p.GetOperator(), From: row.Node,
		To: int(p.GetNode()), ConfigHash: w.ConfigHash, At: w.Now}); err != nil {
		return tx.Outcome{}, err
	}
	return tx.Success(nil), nil
}
