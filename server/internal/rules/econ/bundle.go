package econ

import (
	"fmt"
	"maps"
	"math/big"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Bundle is the budget-relevant part of a reward_bundles row
// (06_data/04 §9.2; 00 §3.2).
type Bundle struct {
	ID                       string
	BudgetID                 BudgetID
	QuestSub                 SubBudgetID   // quest bundles only; SubNone for entitlement-only bundles
	Realm                    build.RealmID // realm whose r, S and stay apply (a trial pack uses the next realm)
	Vector                   RewardVector  // one claim, in thousandths
	PerHourMilli             int64         // repeat content: worst-case claims per hour ×1000; 0 = one-time
	ExpectedEligibleAccounts int64
	ExpectedClaimRate        num.BPS
	EntitlementOnly          bool // progression_entitlement only: every component must be 0
}

// View is a summing perspective of the publication check.
type View string

// The two views of 00 §3.2.
const (
	ViewAccount View = "ACCOUNT_HOUR" // per account effective hour
	ViewServer  View = "SERVER"       // whole server over its effective account-hours
)

// Violation is one component over its cap in one view.
type Violation struct {
	View      View
	Account   string
	Component Component
}

type ledgerKey struct {
	realm   build.RealmID
	account BudgetID
	sub     SubBudgetID
}

// LedgerState is what has been booked so far. It is immutable: CheckBundle
// returns a new state when it accepts a bundle.
type LedgerState struct {
	account     map[ledgerKey]rates        // per-hour rates
	server      map[ledgerKey]rates        // issued totals
	pool        map[build.RealmID]*big.Rat // material per hour in the shared pool
	serverHours map[build.RealmID]int64    // server effective account-hours ×1000
}

// NewLedgerState starts an empty ledger with each realm's server effective
// account-hours (×1000) for the publication period.
func NewLedgerState(serverMilliHours map[build.RealmID]int64) LedgerState {
	return LedgerState{account: map[ledgerKey]rates{}, server: map[ledgerKey]rates{},
		pool: map[build.RealmID]*big.Rat{}, serverHours: maps.Clone(serverMilliHours)}
}

// CheckResult is the outcome of a publication check.
type CheckResult struct {
	FormulaVersion string
	Accepted       bool
	Violations     []Violation
	PerHour        RateView // the bundle's own per-hour rate
	State          LedgerState
}

// CheckBundle checks one bundle against the budget ledger: every component
// is checked on its own against its cap, in the account-hour view and in the
// server view; spare room in one component never offsets another
// (00 §3.2, §3.4; 06_data/04 §9.2; CFG-CHK-015).
func CheckBundle(p Params, b Bundle, l LedgerState) (CheckResult, error) {
	r, err := p.checkBundleInput(b)
	if err != nil {
		return CheckResult{}, err
	}
	key, c, reserve, err := p.bundleCaps(r, b)
	if err != nil {
		return CheckResult{}, err
	}
	rate := perHour(r, b.Vector, b.PerHourMilli)
	res := CheckResult{FormulaVersion: p.FormulaVersion, PerHour: rate.view(r), State: l}
	acc := l.account[key].add(rate)
	for _, comp := range acc.over(c, r.Radicand) {
		res.Violations = append(res.Violations, Violation{ViewAccount, string(b.BudgetID) + "/" + string(b.QuestSub), comp})
	}
	if reserve {
		res.Violations = append(res.Violations, Violation{ViewAccount, string(b.QuestSub), ComponentSpiritStone})
	}
	pool, poolOver, err := p.poolCheck(r, b, l, rate)
	if err != nil {
		return CheckResult{}, err
	}
	if poolOver {
		res.Violations = append(res.Violations, Violation{ViewAccount, "MATERIAL_POOL", ComponentMaterial})
	}
	srv, srvOver, err := serverCheck(r, b, l, key, c)
	if err != nil {
		return CheckResult{}, err
	}
	for _, comp := range srvOver {
		res.Violations = append(res.Violations, Violation{ViewServer, string(b.BudgetID) + "/" + string(b.QuestSub), comp})
	}
	if len(res.Violations) > 0 {
		return res, nil
	}
	res.Accepted = true
	res.State = l.with(key, acc, srv, r.Realm, pool)
	return res, nil
}

func (p Params) checkBundleInput(b Bundle) (RealmRow, error) {
	if b.ID == "" || b.ExpectedEligibleAccounts <= 0 || !b.ExpectedClaimRate.IsProbability() {
		return RealmRow{}, fmt.Errorf("%w: bundle %q needs id, expected eligible accounts and claim rate", ErrBadInput, b.ID)
	}
	if b.Vector.negative() || b.PerHourMilli < 0 {
		return RealmRow{}, fmt.Errorf("%w: bundle %q negative values", ErrBadInput, b.ID)
	}
	if _, err := p.budget(b.BudgetID); err != nil {
		return RealmRow{}, err
	}
	return p.realm(b.Realm)
}

// bundleCaps returns the ledger key and per-hour caps a bundle books to, and
// whether it targets the never-booked reserve.
func (p Params) bundleCaps(r RealmRow, b Bundle) (ledgerKey, caps, bool, error) {
	key := ledgerKey{realm: r.Realm, account: b.BudgetID, sub: b.QuestSub}
	zero := caps{cult: new(big.Rat), material: new(big.Rat), equipment: new(big.Rat)}
	isQuest := b.BudgetID == p.QuestBudget
	switch {
	case b.EntitlementOnly:
		if isQuest && b.QuestSub != SubNone {
			return key, caps{}, false, fmt.Errorf("%w: entitlement bundle %q must use sub-budget NONE", ErrBadInput, b.ID)
		}
		return key, zero, false, nil
	case isQuest:
		tier, err := p.questTier(r)
		if err != nil {
			return key, caps{}, false, err
		}
		s, err := tier.sub(b.QuestSub)
		if err != nil {
			return key, caps{}, false, fmt.Errorf("%w: quest bundle %q: %v", ErrBadInput, b.ID, err)
		}
		return key, questCaps(r, s), s.Reserve, nil
	case b.QuestSub != "":
		return key, caps{}, false, fmt.Errorf("%w: non-quest bundle %q has a quest sub-budget", ErrBadInput, b.ID)
	}
	bud, _ := p.budget(b.BudgetID)
	c, err := p.budgetCaps(r, bud)
	return key, c, false, err
}

// poolCheck adds a bundle's material to the shared quest/activity/social pool.
func (p Params) poolCheck(r RealmRow, b Bundle, l LedgerState, rate rates) (*big.Rat, bool, error) {
	bud, err := p.budget(b.BudgetID)
	if err != nil || !bud.InMaterialPool {
		return nil, false, err
	}
	cur := l.pool[r.Realm]
	if cur == nil {
		cur = new(big.Rat)
	}
	next := new(big.Rat).Add(cur, rate.material)
	return next, next.Cmp(new(big.Rat).SetFrac64(p.MaterialPoolCapMilli, milli)) > 0, nil
}

// serverCheck adds the bundle's expected issue (claim × eligible accounts ×
// claim rate) to the server total and compares the total per server
// effective account-hour with the same caps.
func serverCheck(r RealmRow, b Bundle, l LedgerState, key ledgerKey, c caps) (rates, []Component, error) {
	hours := l.serverHours[r.Realm]
	if hours <= 0 {
		return rates{}, nil, fmt.Errorf("%w: no server effective hours for realm %s", ErrBadInput, r.Realm)
	}
	issued := vectorRates(b.Vector, b.ExpectedEligibleAccounts*int64(b.ExpectedClaimRate), num.BPSScale)
	total := l.server[key].add(issued)
	perHour := total.scale(big.NewRat(milli, hours))
	return total, perHour.over(c, r.Radicand), nil
}

func (l LedgerState) with(key ledgerKey, acc, srv rates, realm build.RealmID, pool *big.Rat) LedgerState {
	n := LedgerState{account: maps.Clone(l.account), server: maps.Clone(l.server), pool: maps.Clone(l.pool), serverHours: l.serverHours}
	n.account[key] = acc
	n.server[key] = srv
	if pool != nil {
		n.pool[realm] = pool
	}
	return n
}
