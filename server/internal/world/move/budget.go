package move

import "github.com/nlmayday/shanghaijing/server/internal/rules/num"

// BudgetRules are the displacement budget bucket parameters of
// anti_cheat_rules (05_technology/01 §8.1 “位移预算”).
type BudgetRules struct {
	// Tolerance is move_tolerance_ratio_fp (11000 = × 1.10).
	Tolerance num.RatioFP
	// Window is move_bucket_window_ms.
	Window num.Millis
	// Slack is move_bucket_slack_m in millimetres, counted once in the cap.
	Slack int64
}

// refillDen turns speed (mm/s) × tolerance (ratio fp) × time (ms) into
// millimetres.
const refillDen = int64(num.RatioScale) * 1000

// maxRefillSpan bounds the time credited in one refill so the product
// cannot overflow; by then any bucket is full.
const maxRefillSpan = 3_600_000

// Cap is the bucket capacity at speed (mm/s): speed × tolerance × window,
// floored to whole millimetres, plus the slack once (0.5 m “只计入桶上限一
// 次，不按段叠加”).
func (r BudgetRules) Cap(speed int64) int64 {
	return max(speed, 0)*int64(r.Tolerance)*int64(r.Window)/refillDen + r.Slack
}

// Budget is one entity's displacement budget bucket (05_technology/01 §8.1):
// refilled by server time at the authoritative speed × tolerance, capped,
// and spent by accepted client-submitted segments. The zero value is empty;
// Reset fills it.
type Budget struct {
	bal int64      // mm
	rem int64      // refill numerator below one millimetre, carried
	at  num.Millis // server time of the last refill
}

// Reset fills the bucket to its cap at speed and sets its clock to now.
func (b *Budget) Reset(r BudgetRules, now num.Millis, speed int64) {
	*b = Budget{bal: r.Cap(speed), at: now}
}

// Refill credits speed × tolerance for the server time since the last
// refill, floored to whole millimetres (DEC-2026-107①; the sub-millimetre
// remainder is carried to the next refill, so flooring per call loses
// nothing over time), never above the cap. Time going backwards credits
// nothing.
func (b *Budget) Refill(r BudgetRules, now num.Millis, speed int64) {
	dt := int64(now - b.at)
	if dt <= 0 {
		return
	}
	b.at = now
	limit := r.Cap(speed)
	if b.bal >= limit {
		b.bal, b.rem = limit, 0
		return
	}
	b.rem += max(speed, 0) * int64(r.Tolerance) * min(dt, maxRefillSpan)
	b.bal += b.rem / refillDen
	b.rem %= refillDen
	if b.bal >= limit {
		b.bal, b.rem = limit, 0
	}
}

// Balance is the current balance in millimetres.
func (b *Budget) Balance() int64 { return b.bal }

// TrySpend deducts mm when the balance covers it and reports whether it
// did; a segment the balance does not cover is rejected whole.
func (b *Budget) TrySpend(mm int64) bool {
	if mm > b.bal {
		return false
	}
	b.bal -= mm
	return true
}
