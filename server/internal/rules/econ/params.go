package econ

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ErrInvalidParams marks a parameter set that fails Validate.
var ErrInvalidParams = errors.New("econ: invalid params")

// ErrUnknown marks a realm, budget or sub-account missing from Params.
var ErrUnknown = errors.New("econ: unknown id")

// ErrBadInput marks an input a formula refuses.
var ErrBadInput = errors.New("econ: bad input")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidParams, fmt.Sprintf(format, a...))
}

// Identifiers of the reward ledger (02_requirements/00 §3.2–§3.4).
type (
	AccountID   string // cultivation account, e.g. CULT-QUEST
	BudgetID    string // reward_bundles.budget_id, e.g. BUD-QUEST/CULT-QUEST
	SubBudgetID string // reward_bundles.quest_sub_budget_id
)

// SubNone is quest_sub_budget_id=NONE of entitlement-only bundles (06_data/04 §9.2).
const SubNone SubBudgetID = "NONE"

// RealmRow is what the ledger needs of a major realm.
type RealmRow struct {
	Realm                 build.RealmID
	Radicand              num.RealmRadicand // r = sqrt(radicand)
	StdCultivationPerHour int64             // S
	StayMilliHours        int64             // expected stay, amortizes one-time content (00 §3.4)
	FirstNode, LastNode   build.Node
}

// StoneSource is one hourly spirit-stone source of 00 §3, in r units.
type StoneSource struct {
	ID        string
	CapR      int64
	ExpectedR int64
}

// CultAccount is one cultivation account of 00 §3.3. Independent accounts
// (catchup, offline, pass) are multiplier zones or daily quotas outside the
// 25% non-normal share; their Cap is not a share of S.
type CultAccount struct {
	ID          AccountID
	Cap         num.BPS // share of S per effective hour
	Expected    num.BPS
	Independent bool
}

// BudgetAccount is one cross-system budget account of 00 §3.2.
type BudgetAccount struct {
	ID                BudgetID
	StoneCapR         int64
	CultAccount       AccountID
	MaterialCapMilli  int64 // per effective hour; quest uses its tiers instead
	InMaterialPool    bool  // shares the quest/activity/social material pool
	EquipmentCapMilli int64
}

// QuestSub is one quest sub-account row of 00 §3.4.
type QuestSub struct {
	ID            SubBudgetID
	StoneR        int64
	Cult          num.BPS
	MaterialMilli int64
	Reserve       bool // never booked
}

// QuestTier is the set of quest sub-accounts for a node range.
type QuestTier struct {
	FromNode, ToNode build.Node
	Subs             []QuestSub
}

// RVectorParams defines R_i, the 10-minute standard normal-grinding vector
// (00 §3.1).
type RVectorParams struct {
	CultivationShare num.BPS // 0.75 of S come from normal kills
	Minutes          int64   // vector length in minutes
	StoneR           int64   // spirit stone in r units
	MaterialMilli    int64
	EquipmentMilli   int64
}

// Params are the economy parameters: the reward ledger (P0-B13) and the
// taxes, valuation, vendor and baseline parameters (P0-B14).
type Params struct {
	FormulaVersion         string
	Realms                 []RealmRow
	StoneSources           []StoneSource
	NormalCultivationShare num.BPS
	CultAccounts           []CultAccount
	Budgets                []BudgetAccount
	MaterialPoolCapMilli   int64
	QuestBudget            BudgetID
	QuestTiers             []QuestTier
	RVector                RVectorParams
	// QuestPackages are the main-quest packages as shares of R_i
	// (02_requirements/25 §1).
	QuestPackages []QuestPackage
	Trade         TradeParams
	Cycle         CycleParams
}

func (p Params) realm(id build.RealmID) (RealmRow, error) {
	for _, r := range p.Realms {
		if r.Realm == id {
			return r, nil
		}
	}
	return RealmRow{}, fmt.Errorf("%w: realm %q", ErrUnknown, id)
}

func (p Params) cultAccount(id AccountID) (CultAccount, error) {
	for _, a := range p.CultAccounts {
		if a.ID == id {
			return a, nil
		}
	}
	return CultAccount{}, fmt.Errorf("%w: cultivation account %q", ErrUnknown, id)
}

func (p Params) budget(id BudgetID) (BudgetAccount, error) {
	for _, b := range p.Budgets {
		if b.ID == id {
			return b, nil
		}
	}
	return BudgetAccount{}, fmt.Errorf("%w: budget %q", ErrUnknown, id)
}

// questTier returns the tier covering every node of a realm.
func (p Params) questTier(r RealmRow) (QuestTier, error) {
	for _, t := range p.QuestTiers {
		if r.FirstNode >= t.FromNode && r.LastNode <= t.ToNode {
			return t, nil
		}
	}
	return QuestTier{}, fmt.Errorf("%w: no quest tier covers realm %s", ErrUnknown, r.Realm)
}

func (t QuestTier) sub(id SubBudgetID) (QuestSub, error) {
	for _, s := range t.Subs {
		if s.ID == id {
			return s, nil
		}
	}
	return QuestSub{}, fmt.Errorf("%w: quest sub-account %q", ErrUnknown, id)
}

// Validate checks the parameters: realms, the 25% cultivation split, and
// that every quest tier's sub-accounts plus reserve add to the quest caps.
func (p Params) Validate() error {
	if p.FormulaVersion == "" || len(p.Realms) == 0 || len(p.StoneSources) == 0 {
		return invalid("formula version, realms or stone sources missing")
	}
	if err := p.validateRealms(); err != nil {
		return err
	}
	if err := p.validateAccounts(); err != nil {
		return err
	}
	if err := p.validateQuestTiers(); err != nil {
		return err
	}
	return p.validateTrade()
}

func (p Params) validateRealms() error {
	next := build.Node(1)
	for _, r := range p.Realms {
		if !r.Radicand.Valid() || r.StdCultivationPerHour <= 0 || r.StayMilliHours <= 0 || r.FirstNode != next || r.LastNode < r.FirstNode {
			return invalid("realm %s row out of range", r.Realm)
		}
		next = r.LastNode + 1
	}
	rv := p.RVector
	if rv.Minutes <= 0 || !rv.CultivationShare.IsProbability() || rv.StoneR < 0 || rv.MaterialMilli < 0 || rv.EquipmentMilli < 0 {
		return invalid("reward vector parameters out of range")
	}
	return nil
}

func (p Params) validateAccounts() error {
	for _, s := range p.StoneSources {
		if s.CapR < 0 || s.ExpectedR < 0 || s.ExpectedR > s.CapR {
			return invalid("stone source %s cap %d expected %d", s.ID, s.CapR, s.ExpectedR)
		}
	}
	share := p.NormalCultivationShare
	for _, a := range p.CultAccounts {
		if a.Expected > a.Cap || a.Cap < 0 {
			return invalid("cultivation account %s", a.ID)
		}
		if !a.Independent {
			share += a.Cap
		}
	}
	if share != num.BPSScale {
		return invalid("normal share plus non-independent cultivation accounts = %d", share)
	}
	for _, b := range p.Budgets {
		if _, err := p.cultAccount(b.CultAccount); err != nil {
			return invalid("budget %s: %v", b.ID, err)
		}
	}
	if _, err := p.budget(p.QuestBudget); err != nil {
		return invalid("quest budget: %v", err)
	}
	return nil
}

func (p Params) validateQuestTiers() error {
	qb, _ := p.budget(p.QuestBudget)
	qc, _ := p.cultAccount(qb.CultAccount)
	for _, r := range p.Realms {
		if _, err := p.questTier(r); err != nil {
			return invalid("%v", err)
		}
	}
	for _, t := range p.QuestTiers {
		var stone int64
		var cult num.BPS
		for _, s := range t.Subs {
			stone += s.StoneR
			cult += s.Cult
		}
		if stone != qb.StoneCapR || cult != qc.Cap {
			return invalid("quest tier %d–%d adds to %dr / %d bps, caps are %dr / %d bps", t.FromNode, t.ToNode, stone, cult, qb.StoneCapR, qc.Cap)
		}
	}
	return nil
}
