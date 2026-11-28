package realm

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// AccountID is a cultivation budget account (02_requirements/00 §3.3), the
// budget_id of cultivation_sources (06_data/04 §5.5).
type AccountID string

// Accounts names the account each cultivation function books to.
type Accounts struct {
	Kill    AccountID // normal kills (the 75% share)
	Quest   AccountID // CULT-QUEST
	Catchup AccountID // CULT-CATCHUP
	Pass    AccountID // CULT-PASS
	Offline AccountID // CULT-OFFLINE
	Auto    AccountID // auto battle
}

// CatchupParams is the catchup rule (catchup.formula_ref, 02_requirements/06 §10).
type CatchupParams struct {
	PerNode     num.BPS // bonus per node behind the median
	Cap         num.BPS // upper clamp
	MinNodeDiff int     // smallest node difference that applies
}

// OfflineParams is offline_meditation (06_data/04 §5.5; 02_requirements/06 §7).
type OfflineParams struct {
	Rate            num.BPS    // share of the standard speed accrued while offline
	DailyCapStd     num.Millis // account cap per business day, in standard time
	PassDailyCapStd num.Millis // the cap while the monthly pass is active
}

// AutoBattleParams is AUTO-BATTLE-V1 (02_requirements/06 §7.1).
type AutoBattleParams struct {
	DailyBudget   num.Millis // account budget per business day
	Tick          num.Millis // budget is charged one tick at a time
	Cultivation   num.BPS    // cultivation versus manual
	StoneMaterial num.BPS    // spirit stone and materials versus manual
	EquipDraw     num.BPS    // equipment draw count versus manual
}

// SwitchParams is the manual switch fee and cooldown (02_requirements/06 §11).
type SwitchParams struct {
	StdStonePerHour int64        // standard normal-grinding spirit stone per hour at r = 1
	Minutes         int64        // the fee equals this many minutes of it
	Cooldown        num.Millis   // before the next switch
	Rounding        num.Rounding // rounding of the fee after × r
}

// CultivationParams are the cultivation parameters (cultivation_sources,
// catchup, AUTO-BATTLE-V1, monthly_pass cultivation multiplier).
type CultivationParams struct {
	KillsPerStdHour int64        // normal kills in a standard hour
	NormalKillShare num.BPS      // share of the standard speed from those kills
	Rounding        num.Rounding // rounding of each multiplier zone (ISS-065)
	Catchup         CatchupParams
	PassMultiplier  num.RatioFP // monthly pass cultivation multiplier
	Offline         OfflineParams
	Auto            AutoBattleParams
	Switch          SwitchParams
	Accounts        Accounts
}
