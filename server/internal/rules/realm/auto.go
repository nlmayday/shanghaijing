package realm

import (
	"fmt"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// AutoBattleState is an account's auto-battle record for one business day.
type AutoBattleState struct {
	Day        clock.BusinessDay
	Used       num.Millis // budget charged today
	EquipCarry int64      // fractional equipment draws accumulated today, in basis points of a draw
}

func (p Params) autoState(cal clock.Calendar, st AutoBattleState, at time.Time) AutoBattleState {
	if day := cal.Day(at); st.Day != day {
		return AutoBattleState{Day: day}
	}
	return st
}

// AutoBattleTick charges one tick of auto-battle budget at time at. It
// returns false when today's budget cannot cover a full tick; unused budget
// does not carry over to the next business day (02_requirements/06 §7.1).
func AutoBattleTick(p Params, cal clock.Calendar, st AutoBattleState, at time.Time) (AutoBattleState, bool, error) {
	a := p.Cultivation.Auto
	if a.Tick <= 0 {
		return st, false, fmt.Errorf("%w: auto tick %d", ErrInvalidParams, a.Tick)
	}
	st = p.autoState(cal, st, at)
	if st.Used+a.Tick > a.DailyBudget {
		return st, false, nil
	}
	st.Used += a.Tick
	return st, true, nil
}

// ManualYield is what the same kills would give a manual player.
type ManualYield struct {
	Cultivation int64
	SpiritStone int64
	Materials   int64
	EquipDraws  int64
}

// AutoYield is the auto-battle conversion of a ManualYield.
type AutoYield struct {
	FormulaVersion string
	Account        AccountID // cultivation account
	Cultivation    int64
	SpiritStone    int64
	Materials      int64
	EquipDraws     int64 // whole draws granted now
	State          AutoBattleState
}

// AutoBattleYield converts manual yield with the AUTO-BATTLE-V1 ratios:
// cultivation, spirit stone and materials, and equipment draw count. Partial
// equipment draws accumulate per account per business day and are dropped at
// the day change (02_requirements/06 §7.1).
func AutoBattleYield(p Params, cal clock.Calendar, st AutoBattleState, at time.Time, m ManualYield) (AutoYield, error) {
	c := p.Cultivation
	if m.Cultivation < 0 || m.SpiritStone < 0 || m.Materials < 0 || m.EquipDraws < 0 {
		return AutoYield{}, fmt.Errorf("%w: negative manual yield %+v", ErrBadInput, m)
	}
	st = p.autoState(cal, st, at)
	y := AutoYield{FormulaVersion: p.FormulaVersion, Account: c.Accounts.Auto}
	var err error
	if y.Cultivation, err = c.Auto.Cultivation.Apply(m.Cultivation, c.Rounding); err != nil {
		return AutoYield{}, err
	}
	if y.SpiritStone, err = c.Auto.StoneMaterial.Apply(m.SpiritStone, c.Rounding); err != nil {
		return AutoYield{}, err
	}
	if y.Materials, err = c.Auto.StoneMaterial.Apply(m.Materials, c.Rounding); err != nil {
		return AutoYield{}, err
	}
	carry, err := num.SafeAdd(st.EquipCarry, m.EquipDraws*int64(c.Auto.EquipDraw))
	if err != nil {
		return AutoYield{}, err
	}
	y.EquipDraws = carry / num.BPSScale
	st.EquipCarry = carry % num.BPSScale
	y.State = st
	return y, nil
}

// SwitchState is a character's manual-switch record.
type SwitchState struct {
	TrialUsed     bool          // the free first trial has been used
	FreeUsedRealm build.RealmID // realm whose free post-breakthrough switch has been used
	CooldownUntil time.Time     // absolute end of the cooldown
}

// SwitchResult is a switch request's outcome.
type SwitchResult struct {
	FormulaVersion string
	Cost           int64
	Free           bool
	RejectReason   string // non-empty when refused; State is unchanged
	State          SwitchState
}

// Switch reject reasons.
const RejectSwitchCooldown = "SWITCH_COOLDOWN"

// ManualSwitchCost prices a manual switch at node and time at: the spirit
// stone of the standard normal grinding of the configured minutes in the
// current realm; the first trial and the first switch after each major
// breakthrough are free; every switch starts the cooldown
// (02_requirements/06 §11).
func ManualSwitchCost(p Params, st SwitchState, node build.Node, at time.Time) (SwitchResult, error) {
	s := p.Cultivation.Switch
	n, err := p.node(node)
	if err != nil {
		return SwitchResult{}, err
	}
	r, err := p.realm(n.Realm)
	if err != nil {
		return SwitchResult{}, err
	}
	res := SwitchResult{FormulaVersion: p.FormulaVersion, State: st}
	if at.Before(st.CooldownUntil) {
		res.RejectReason = RejectSwitchCooldown
		return res, nil
	}
	res.Free = !st.TrialUsed || st.FreeUsedRealm != n.Realm
	if !res.Free {
		base, err := num.SafeMul(s.StdStonePerHour, s.Minutes)
		if err != nil {
			return SwitchResult{}, err
		}
		if res.Cost, err = num.MulSqrtRatio(base, minutesPerHour, int64(r.Radicand), 1, s.Rounding); err != nil {
			return SwitchResult{}, fmt.Errorf("realm: switch cost: %w", err)
		}
	}
	res.State = SwitchState{TrialUsed: true, FreeUsedRealm: n.Realm,
		CooldownUntil: at.Add(time.Duration(s.Cooldown) * time.Millisecond)}
	return res, nil
}

const minutesPerHour = 60
