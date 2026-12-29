// Package reward is quest reward granting and the reward stash (P2-B14;
// 05_technology/02 §9–§10, 02_requirements/25 §1, 15 §9).
//
// QUEST_SUBMIT moves a COMPLETABLE quest instance through REWARDING to
// COMPLETED in one asset transaction: the reward entitlement (one per quest
// instance and bundle, reward_entitlements) is created first and consumed
// once, and the bundle is expanded in the same transaction — cultivation
// through the realm credit path, spirit stone into the wallet, the
// chapter's refining material by its fractional credit, stacks and the
// QR-E tutorial gear into the bag. Everything but spirit stone is
// character-bound, source class QUEST. What does not fit goes to the
// reward stash (pending_claims, items at PENDING_CLAIM): nothing drops to
// the ground and nothing is lost. A stash at capacity queues new entries
// as DELIVERING; they move up in order as entries are claimed. Rewards of
// systems that ship later (本命魂、图鉴、外观、称号) are recorded as
// AWAITING_SYSTEM entitlements only. Quests without a submit NPC are
// delivered on completion by the Deliverer through the same command.
//
// Stash expiry (entries returned through system mail after 30 days, 15
// §9.1) is implemented in P5 with mail; in this phase entries do not
// expire (expires_at stays NULL).
package reward

import (
	"context"
	"errors"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	"github.com/nlmayday/shanghaijing/server/internal/domain/reward/grantkey"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/progressdb"
)

// Names fixed by the design and the schema.
const (
	// SourceQuest is the source class of everything a quest reward makes.
	SourceQuest = "QUEST"
	// sourceType is the entitlement source_type of a quest reward.
	sourceType = "QUEST"
	// businessType is the business_type of the reward's ledger rows.
	businessType = "QUEST_REWARD"
	// EventClaimed is emitted once per consumed quest reward entitlement.
	EventClaimed = "quest.reward.claimed"
	// EventVersionFallback audits a reward granted by the current bundle
	// version because the version frozen at accept is gone.
	EventVersionFallback = "quest.reward.version_fallback"
	// cultivationKey is the display key of a cultivation grant line; the
	// map loop finds the line by it to push CultivationChanged.
	cultivationKey = grantkey.Cultivation
)

// Quest instance states the submit reads and writes (05_technology/02 §10).
const (
	stateCompletable = "COMPLETABLE"
	stateRewarding   = "REWARDING"
	stateCompleted   = "COMPLETED"
)

// Quests is the quest configuration the submit needs.
type Quests interface {
	// SubmitNPC is the quest's submit_npc_id ("" = delivered on
	// completion) and whether it is configured.
	SubmitNPC(questID string) (string, bool)
}

// Cultivator posts quest cultivation (domain/realm.Rules).
type Cultivator interface {
	Credit(ctx context.Context, q progressdb.Querier, e realm.Entry) (realm.Posted, error)
}

// TestAccounts reads an account's is_test mark.
type TestAccounts interface {
	IsTestAccount(ctx context.Context, accountID int64) (bool, error)
}

// Deps are the handlers' collaborators.
type Deps struct {
	Rules      func() Rules
	Quests     Quests
	Ledger     *wallet.Ledger
	Cultivator Cultivator
	Tests      TestAccounts
}

var submitCodes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_QUEST_NOT_COMPLETABLE, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND}

var takeCodes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_BAG_FULL, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND}

// Register adds QUEST_SUBMIT and PENDING_CLAIM_TAKE to reg. Both run
// under the character lock, so two commands of one character never
// interleave.
func Register(reg *tx.Registry, d Deps) error {
	if d.Rules == nil || d.Quests == nil || d.Ledger == nil || d.Cultivator == nil || d.Tests == nil {
		return errors.New("reward: Register needs rules, quests, ledger, cultivator and test accounts")
	}
	h := handler{d: d}
	lock := func(c tx.Command) ([]tx.LockKey, error) {
		return []tx.LockKey{{Type: tx.ResCharacter, ID: c.Actor}}, nil
	}
	for _, x := range []tx.Handler{
		{Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_SUBMIT, Run: h.submit, Codes: submitCodes,
			Events: []string{EventClaimed, EventVersionFallback, instance.EventCreated, instance.EventMergedIn, wallet.EventEntryPosted,
				realm.EventCultivationChanged, realm.EventNodeReached}},
		{Operation: pb.AssetOperation_ASSET_OPERATION_PENDING_CLAIM_TAKE, Run: h.take, Codes: takeCodes,
			Events: []string{instance.EventMoved}},
	} {
		x.Scope, x.Locks = tx.ScopeCharacter, lock
		if err := reg.Register(x); err != nil {
			return err
		}
	}
	return nil
}

type handler struct{ d Deps }
