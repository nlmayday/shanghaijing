// Package gmgrant is the GM test grant (P2-S06; 05_technology/02 §14): the
// asset command ASSET_OPERATION_GM_GRANT that puts stacks and equipment
// into a test character's bag, and the service the GM debug interface calls.
//
// The grant is a formal asset command: one transaction through the asset
// executor, idempotent by (character_id, request_id), every instance written
// with the CREATED ledger row and asset.instance.created. Its source class is
// TEST, so items.test_marked is set (migration 00010) and the instances can
// never be sold to an NPC, listed, traded or used as crafting input. It never
// goes through the kill settlement: grants are not dressed up as drops. Only
// characters of test accounts (accounts.is_test, P2-B17) receive grants.
package gmgrant

import (
	"context"
	"errors"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/progressdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

// TestAccounts reads the account-level test mark (P2-B17; implemented by
// persist/accountdb.Store.IsTestAccount).
type TestAccounts interface {
	IsTestAccount(ctx context.Context, accountID int64) (bool, error)
}

// Cultivator posts a GM test cultivation entry through the realm credit
// path (domain/realm.Rules.CreditTest, P2-D09).
type Cultivator interface {
	CreditTest(ctx context.Context, q progressdb.Querier, e realm.Entry) (realm.Posted, error)
}

// Deps are the handler's collaborators.
type Deps struct {
	Templates Templates
	// Item are the bound item parameters; nil when the item package did not
	// bind, then equipment grants fail with UNAVAILABLE (stacks still work).
	Item  *item.Params
	Tests TestAccounts
	// Ledger posts the currency lines (P2-D09); nil: currency lines are
	// UNAVAILABLE.
	Ledger *wallet.Ledger
	// Cultivator posts the cultivation (P2-D09); nil: a cultivation grant
	// is UNAVAILABLE.
	Cultivator Cultivator
}

// sourceClass is the grant's source_class (06_data/03 §2): TEST marks the
// instances as test assets.
const sourceClass = "TEST"

// Register adds the GM_GRANT handler to reg.
func Register(reg *tx.Registry, d Deps) error {
	if d.Tests == nil {
		return errors.New("gmgrant: Register needs Tests")
	}
	h := handler{d: d}
	return reg.Register(tx.Handler{Operation: pb.AssetOperation_ASSET_OPERATION_GM_GRANT, Scope: tx.ScopeCharacter,
		ServerOnly: true, Events: []string{instance.EventCreated, wallet.EventEntryPosted, realm.EventNodeReached},
		Codes: codes, Locks: locks, Run: h.run})
}

// codes are the refusals the grant may answer with.
var codes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT, pb.ErrorCode_ERROR_CODE_BAG_FULL,
	pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID, pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN,
	pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
	pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND, pb.ErrorCode_ERROR_CODE_UNAVAILABLE}

// locks: the character, which every bag command of the character takes, so
// the free slots read inside the transaction stay free until the commit.
func locks(c tx.Command) ([]tx.LockKey, error) {
	return []tx.LockKey{{Type: tx.ResCharacter, ID: c.Actor}}, nil
}

type handler struct{ d Deps }
