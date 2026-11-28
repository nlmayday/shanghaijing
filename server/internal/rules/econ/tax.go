package econ

import (
	"fmt"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// TradeOutcome is how a market order ended.
type TradeOutcome string

// Outcomes; only a filled trade is taxed (tax_rules.no_tax_on).
const (
	OutcomeFilled TradeOutcome = "FILLED"
	OutcomeCancel TradeOutcome = "CANCEL"
	OutcomeExpire TradeOutcome = "EXPIRE"
	OutcomeFailed TradeOutcome = "FAILED_TRADE"
	OutcomeRefund TradeOutcome = "REFUND_TO_OWNER"
)

// rateTax is floor(base × rate), at least min.
func rateTax(base int64, rate num.BPS, min int64) (int64, error) {
	t, err := rate.Apply(base, num.Floor)
	if err != nil {
		return 0, err
	}
	return max(t, min), nil
}

// TradeTax is the seller's base trade tax: floor(amount × rate), at least
// the minimum; cancelled, expired, failed or refunded orders pay nothing
// (02_requirements/11 §7.4).
func TradeTax(p Params, amount int64, outcome TradeOutcome) (int64, error) {
	if amount <= 0 {
		return 0, fmt.Errorf("%w: trade amount %d", ErrBadInput, amount)
	}
	if outcome != OutcomeFilled {
		return 0, nil
	}
	return rateTax(amount, p.Trade.Tax.TradeRate, p.Trade.Tax.TradeMin)
}

// VeinRight is an instance's vein tax right as snapshotted at production
// (DEC-2026-022).
type VeinRight struct {
	Granted         bool      // produced by a monster death in an occupied vein region
	ProducedAt      time.Time // right expires RegionRightValid later
	Consumed        bool      // already triggered by a market trade or direct trade
	OccupationCount int       // occupations by the snapshot guild in the last four cycles, 1..4
	GuildDissolved  bool      // the snapshot guild no longer exists at trade time
}

// RegionTaxInput is one taxable transfer of an instance.
type RegionTaxInput struct {
	Amount    int64 // trade amount; for a direct trade the valuation
	SystemMin int64
	Right     VeinRight
	At        time.Time
}

// RegionTaxResult splits the region tax into the guild share and the sink.
type RegionTaxResult struct {
	Applies    bool
	Base       int64
	Tax        int64
	GuildShare int64
	Sink       int64
}

// RegionTax charges the region tax of an instance with a live vein right:
// base max(amount, system minimum), floor(base × rate) at least the minimum;
// the snapshot guild receives floor(base × share by occupation count) and
// the rest is recovered (02_requirements/11 §7.4; DEC-2026-022).
func RegionTax(p Params, in RegionTaxInput) (RegionTaxResult, error) {
	tx := p.Trade.Tax
	r := in.Right
	if in.Amount < 0 || in.SystemMin < 0 {
		return RegionTaxResult{}, fmt.Errorf("%w: region tax amount %d minimum %d", ErrBadInput, in.Amount, in.SystemMin)
	}
	expires := r.ProducedAt.Add(time.Duration(tx.RegionRightValid) * time.Millisecond)
	if !r.Granted || r.Consumed || !in.At.Before(expires) {
		return RegionTaxResult{}, nil
	}
	if r.OccupationCount < 1 || r.OccupationCount > len(tx.GuildShareByCount) {
		return RegionTaxResult{}, fmt.Errorf("%w: occupation count %d", ErrBadInput, r.OccupationCount)
	}
	res := RegionTaxResult{Applies: true, Base: max(in.Amount, in.SystemMin)}
	var err error
	if res.Tax, err = rateTax(res.Base, tx.RegionRate, tx.RegionMin); err != nil {
		return RegionTaxResult{}, err
	}
	if !r.GuildDissolved {
		share, err := tx.GuildShareByCount[r.OccupationCount-1].Apply(res.Base, num.Floor)
		if err != nil {
			return RegionTaxResult{}, err
		}
		res.GuildShare = min(share, res.Tax)
	}
	res.Sink = res.Tax - res.GuildShare
	return res, nil
}

// SellerProceeds is amount − base trade tax − region tax.
func SellerProceeds(amount, tradeTax int64, region RegionTaxResult) int64 {
	return amount - tradeTax - region.Tax
}

// TransferUse is what a valuation-based transfer tax is charged for
// (tax_rules.transfer_tax.applies_to).
type TransferUse string

// Transfer uses.
const (
	UseDirectTrade               TransferUse = "DIRECT_TRADE"
	UseGuildWithdrawNonDepositor TransferUse = "GUILD_WAREHOUSE_WITHDRAW_BY_NON_DEPOSITOR"
	UseBountySettlement          TransferUse = "BOUNTY_SETTLEMENT"
)

// TransferResult is a transfer tax or a refusal.
type TransferResult struct {
	Tax    int64
	Denied bool
	Reason string
}

// RejectOffTable is the refusal for assets without a system minimum valuation.
const RejectOffTable = "OFF_TABLE"

// TransferTax charges floor(valuation × rate), at least the minimum. Direct
// trades and non-depositor warehouse withdrawals of off-table assets are
// refused (02_requirements/11 §7.5, §7.6). A bounty settlement passes the
// settlement amount as an on-table value.
func TransferTax(p Params, v Valued, use TransferUse) (TransferResult, error) {
	switch use {
	case UseDirectTrade, UseGuildWithdrawNonDepositor:
		if !v.OnTable {
			return TransferResult{Denied: true, Reason: RejectOffTable}, nil
		}
	case UseBountySettlement:
	default:
		return TransferResult{}, fmt.Errorf("%w: transfer use %q", ErrBadInput, use)
	}
	if v.Value <= 0 {
		return TransferResult{}, fmt.Errorf("%w: transfer value %d", ErrBadInput, v.Value)
	}
	tax, err := rateTax(v.Value, p.Trade.Tax.TransferRate, p.Trade.Tax.TransferMin)
	return TransferResult{Tax: tax}, err
}
