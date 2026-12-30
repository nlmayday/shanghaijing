package realm

import (
	"context"
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/progressdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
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
// character, the account and the nodes from and to. The bag and the
// character warehouse follow the target node and a lowering resets the
// manual state where it no longer applies (ISS-408, gmnode_reset.go).
// Nothing else moves: no arrival record, no cultivation entry, no wallet,
// item or ledger row, no domain event (the GM call's ops.action.executed
// is the audit event).

// gmNodeCodes are the refusals of GM_SET_REALM_NODE.
var gmNodeCodes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT,
	pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
	pb.ErrorCode_ERROR_CODE_BAG_FULL, pb.ErrorCode_ERROR_CODE_WAREHOUSE_FULL}

// GMNodeDeps are the GM node handler's collaborators.
type GMNodeDeps struct {
	Rules Rules
	Tests TestAccounts
	// Capacities are the free capacity of a container kind at a node and
	// its total limit with paid extension (domain/inventory Rules).
	Capacities GMCapacities
	// Skill is the bound skill table; Manuals the class manuals
	// (domain/loadout Rules).
	Skill   skill.Params
	Manuals Manuals
}

// GMCapacities is what the GM node set reads of the container capacities.
type GMCapacities interface {
	Capacity(kind string, node int) int
	Limit(kind string) int
}

// Manuals names a class's first manual (a character without a choice).
type Manuals interface {
	DefaultManual(class build.ClassID) (build.ManualID, bool)
}

// RegisterGMNode adds GM_SET_REALM_NODE to reg.
func RegisterGMNode(reg *tx.Registry, d GMNodeDeps) error {
	if d.Tests == nil || d.Capacities == nil || d.Manuals == nil || len(d.Rules.Params.Nodes) == 0 ||
		len(d.Skill.Skills) == 0 {
		return errors.New("realm: RegisterGMNode needs the rules, the test accounts, the capacities, the skills and the manuals")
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
	to := int(p.GetNode())
	changes, code, err := h.planCapacities(ctx, w, row.Node, to)
	if code != 0 || err != nil {
		return tx.Reject(code), err
	}
	if _, err := progressdb.Save(ctx, w.Tx, w.Cmd.Actor, to, 0, w.Now); err != nil {
		return tx.Outcome{}, err
	}
	if err := applyCapacities(ctx, w, changes, to); err != nil {
		return tx.Outcome{}, err
	}
	if err := h.resetLoadout(ctx, w, row.Node, to); err != nil {
		return tx.Outcome{}, err
	}
	if err := progressdb.InsertGMNodeSet(ctx, w.Tx, progressdb.GMNodeSet{CharacterID: w.Cmd.Actor,
		RequestID: w.Cmd.RequestID, AccountID: w.Cmd.Account, Operator: p.GetOperator(), From: row.Node,
		To: to, ConfigHash: w.ConfigHash, At: w.Now}); err != nil {
		return tx.Outcome{}, err
	}
	return tx.Success(nil), nil
}
