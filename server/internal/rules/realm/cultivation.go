package realm

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// CultivationSource is cultivation_sources.source_id (06_data/04 §5.5).
type CultivationSource string

// Cultivation sources.
const (
	SourceKill       CultivationSource = "KILL"
	SourceQuest      CultivationSource = "QUEST"
	SourceTrial      CultivationSource = "TRIAL"
	SourceMeditation CultivationSource = "MEDITATION"
	SourceOffline    CultivationSource = "OFFLINE"
	SourceAuto       CultivationSource = "AUTO"
	SourceHelper     CultivationSource = "HELPER"
)

// Time units used by the cultivation formulas.
const (
	msPerHour         = 3_600_000
	milliHoursPerHour = 1000
)

// ErrBadInput marks an input a cultivation formula refuses.
var ErrBadInput = errors.New("realm: bad input")

// Entry is an amount booked to one account.
type Entry struct {
	Account AccountID
	Amount  int64
}

func (p Params) validateCultivation() error {
	c := p.Cultivation
	if c.KillsPerStdHour <= 0 || !c.NormalKillShare.IsProbability() || !c.Rounding.Valid() {
		return invalid("cultivation kills %d share %d rounding %v", c.KillsPerStdHour, c.NormalKillShare, c.Rounding)
	}
	for _, r := range p.Realms {
		if r.StdCultivationPerHour <= 0 || r.NormalKillCultivation <= 0 {
			return invalid("realm %s non-positive cultivation", r.Realm)
		}
		if r.NormalKillCultivation*c.KillsPerStdHour*num.BPSScale != r.StdCultivationPerHour*int64(c.NormalKillShare) {
			return invalid("realm %s: %d normal kills are not the normal share of the standard speed", r.Realm, c.KillsPerStdHour)
		}
	}
	if c.Catchup.PerNode < 0 || c.Catchup.Cap < 0 || c.Catchup.MinNodeDiff < 1 || c.PassMultiplier < num.RatioOne {
		return invalid("catchup or pass multiplier out of range")
	}
	o := c.Offline
	if !o.Rate.IsProbability() || o.DailyCapStd < 0 || o.PassDailyCapStd < o.DailyCapStd {
		return invalid("offline rate %d caps %d/%d", o.Rate, o.DailyCapStd, o.PassDailyCapStd)
	}
	a := c.Auto
	if a.Tick <= 0 || a.DailyBudget < 0 || !a.Cultivation.IsProbability() || !a.StoneMaterial.IsProbability() || !a.EquipDraw.IsProbability() {
		return invalid("auto battle parameters out of range")
	}
	s := c.Switch
	if s.StdStonePerHour < 0 || s.Minutes < 0 || s.Cooldown < 0 || !s.Rounding.Valid() {
		return invalid("switch parameters out of range")
	}
	ac := c.Accounts
	if ac.Kill == "" || ac.Quest == "" || ac.Catchup == "" || ac.Pass == "" || ac.Offline == "" || ac.Auto == "" {
		return invalid("cultivation account ID missing")
	}
	return nil
}

// StdMilliHoursToNext returns the standard hours (in thousandths) needed to
// go from node to the next node at the standard speed of node's realm
// (02_requirements/06 §6).
func StdMilliHoursToNext(p Params, node build.Node) (int64, error) {
	n, err := p.node(node)
	if err != nil {
		return 0, err
	}
	if n.CultivationRequired == 0 {
		return 0, fmt.Errorf("%w: node %d has no next node", ErrBadInput, node)
	}
	r, err := p.realm(n.Realm)
	if err != nil {
		return 0, err
	}
	return num.MulDiv(n.CultivationRequired, milliHoursPerHour, r.StdCultivationPerHour, num.Floor)
}

// CatchupBonus returns clamp((median − node) × per-node bonus, 0, cap), or 0
// when the difference is below the minimum (02_requirements/06 §10).
func CatchupBonus(p Params, median, node build.Node) num.BPS {
	c := p.Cultivation.Catchup
	diff := int(median - node)
	if diff < c.MinNodeDiff {
		return 0
	}
	return min(num.BPS(diff)*c.PerNode, c.Cap)
}

// KillInput is one kill or quest cultivation grant.
type KillInput struct {
	Source     CultivationSource // SourceKill or SourceQuest only
	Base       int64             // base cultivation before multiplier zones
	Catchup    num.BPS           // from CatchupBonus
	PassActive bool              // monthly pass valid at grant time
}

// KillResult is the grant split into its independently booked zones.
type KillResult struct {
	FormulaVersion string
	Total          int64
	Entries        []Entry // base account, then CULT-CATCHUP and CULT-PASS when non-zero
}

// KillCultivation returns base × (1 + catchup) × pass, booking the base, the
// catchup increment and the pass increment to separate accounts
// (02_requirements/00 §3.3; DEC-2026-015, DEC-2026-016). Catchup and the
// pass never apply to meditation, offline or auto battle.
func KillCultivation(p Params, in KillInput) (KillResult, error) {
	c := p.Cultivation
	var base AccountID
	switch in.Source {
	case SourceKill:
		base = c.Accounts.Kill
	case SourceQuest:
		base = c.Accounts.Quest
	default:
		return KillResult{}, fmt.Errorf("%w: multiplier zones do not apply to source %q", ErrBadInput, in.Source)
	}
	if in.Base < 0 || in.Catchup < 0 || in.Catchup > c.Catchup.Cap {
		return KillResult{}, fmt.Errorf("%w: base %d catchup %d", ErrBadInput, in.Base, in.Catchup)
	}
	catchup, err := in.Catchup.Apply(in.Base, c.Rounding)
	if err != nil {
		return KillResult{}, fmt.Errorf("realm: catchup zone: %w", err)
	}
	var pass int64
	if in.PassActive {
		pass, err = num.MulDiv(in.Base+catchup, int64(c.PassMultiplier-num.RatioOne), num.RatioScale, c.Rounding)
		if err != nil {
			return KillResult{}, fmt.Errorf("realm: pass zone: %w", err)
		}
	}
	res := KillResult{FormulaVersion: p.FormulaVersion, Total: in.Base + catchup + pass,
		Entries: []Entry{{Account: base, Amount: in.Base}}}
	if catchup > 0 {
		res.Entries = append(res.Entries, Entry{Account: c.Accounts.Catchup, Amount: catchup})
	}
	if pass > 0 {
		res.Entries = append(res.Entries, Entry{Account: c.Accounts.Pass, Amount: pass})
	}
	return res, nil
}

// DailyPlan is a daily play pattern in standard hours.
type DailyPlan struct {
	OnlineMilliHours int64 // standard online hours per day, in thousandths
	Offline          bool  // offline meditation fills its daily cap
	Pass             bool  // monthly pass active
}

// DaysToReach returns the days a plan needs to accumulate targetMilliHours
// standard hours: online × pass multiplier plus the offline cap per day
// (02_requirements/06 §6 second table).
func DaysToReach(p Params, plan DailyPlan, targetMilliHours int64) (int, error) {
	c := p.Cultivation
	online := plan.OnlineMilliHours
	offlineCap := c.Offline.DailyCapStd
	if plan.Pass {
		var err error
		if online, err = c.PassMultiplier.Apply(online, num.Floor); err != nil {
			return 0, err
		}
		offlineCap = c.Offline.PassDailyCapStd
	}
	daily := online
	if plan.Offline {
		daily += int64(offlineCap) * milliHoursPerHour / msPerHour
	}
	if daily <= 0 || targetMilliHours < 0 {
		return 0, fmt.Errorf("%w: daily %d target %d", ErrBadInput, daily, targetMilliHours)
	}
	days, err := num.DivCeil(targetMilliHours, daily)
	return int(days), err
}
