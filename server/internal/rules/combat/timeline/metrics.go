package timeline

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// MetricParams are the windows of the six indicators (02_requirements/23
// §4.1; power_formula_version.metrics[].window_ms). A zero Window disables
// metric extraction.
type MetricParams struct {
	Window         num.Millis // DPS_60, Control_60, Mobility_60
	BurstWindow    num.Millis // Burst_3
	RecoveryWindow num.Millis // Recovery_5
}

func (m MetricParams) validate() error {
	if m.Window < 0 || (m.Window > 0 && (m.BurstWindow <= 0 || m.RecoveryWindow <= 0)) {
		return fmt.Errorf("%w: metric windows", ErrInvalid)
	}
	return nil
}

// metrics extracts a unit's MetricSet from the run (23 §4.1): effective
// damage only, effective heal, lifesteal and new shield only (overheal and
// overwritten shields count nothing), applied hard control only (immune
// applications count nothing), committed displacement plus the move-speed
// gain over the window.
func (r *runState) metrics(u *unit) build.MetricSet {
	mp := r.p.Metrics
	if mp.Window <= 0 {
		return build.MetricSet{}
	}
	var dmg []Event
	var rec []timed
	var out build.MetricSet
	var total int64
	for _, e := range r.events {
		if e.Source != u.c.ID {
			continue
		}
		switch e.Kind {
		case EventHit:
			if e.At <= mp.Window {
				total += e.Damage.HPDamage
			}
			dmg = append(dmg, e)
		case EventHeal:
			rec = append(rec, timed{e.At, e.Heal.Effective})
		case EventShield:
			rec = append(rec, timed{e.At, e.Shield.Effective})
		case EventControl:
			if e.At <= mp.Window && e.Control.Applied {
				out.Control60 += e.Control.Duration
			}
		case EventCommit:
			if e.At <= mp.Window {
				out.Mobility60 += u.displacement(e.Skill)
			}
		}
	}
	out.DPS60 = float64(total) / (float64(mp.Window) / num.MillisPerSecond)
	hits := make([]timed, 0, len(dmg))
	for _, e := range dmg {
		hits = append(hits, timed{e.At, e.Damage.HPDamage})
	}
	out.Burst3 = maxWindow(hits, mp.BurstWindow)
	out.Recovery5 = maxWindow(rec, mp.RecoveryWindow)
	gain, _ := num.MulDiv(stat(&u.snap, attr.StatMoveSpeed)*stat(&u.snap, attr.StatMoveSpeedBonus), int64(mp.Window), num.BPSScale*num.MillisPerSecond, num.Floor)
	out.Mobility60 = max(out.Mobility60+num.Millimetres(gain), 0) // a slow (negative bonus) never makes it negative
	out.EHP = r.ehp(u)
	return out
}

type timed struct {
	at num.Millis
	v  int64
}

// maxWindow is the largest sum over any window [t, t + w) starting at an entry.
func maxWindow(xs []timed, w num.Millis) int64 {
	var best, sum int64
	j := 0
	for i := range xs {
		for j < len(xs) && xs[j].at < xs[i].at+w {
			sum += xs[j].v
			j++
		}
		best = max(best, sum)
		sum -= xs[i].v
	}
	return best
}

// ehp is HP × (K + effective DEF) / K against the first enemy's penetration,
// with K from the unit's node (23 §4.1), floored.
func (r *runState) ehp(u *unit) int64 {
	k := u.c.Anchors.K
	if k <= 0 {
		return 0
	}
	enemy := attr.Snapshot{}
	for _, o := range r.units {
		if o.c.Side != u.c.Side {
			enemy = o.snap
			break
		}
	}
	d2 := combat.EffectiveDefense(enemy, u.snap)
	v, _ := num.FloorFloat(num.MulF(float64(stat(&u.snap, attr.StatHPMax)), (float64(k)+d2)/float64(k)))
	return v
}

func (u *unit) displacement(id build.SkillID) num.Millimetres {
	all := append(slices.Clone(u.c.SkillBar), u.c.SoulAbilities...)
	if i := slices.IndexFunc(all, func(c skill.Contract) bool { return c.SkillID == id }); i >= 0 {
		return all[i].Displacement
	}
	return 0
}

// Metrics composes a combatant's MetricVector from its PVE and PVP runs
// (P0-A15; 23 §4.1: every indicator in both scene versions).
func Metrics(p Params, pve, pvp Result, combatantID string) (build.MetricVector, error) {
	find := func(r Result) (build.MetricSet, bool) {
		for _, b := range r.Breakdown {
			if b.CombatantID == combatantID {
				return b.Metrics, true
			}
		}
		return build.MetricSet{}, false
	}
	a, ok1 := find(pve)
	b, ok2 := find(pvp)
	if !ok1 || !ok2 {
		return build.MetricVector{}, fmt.Errorf("%w: combatant %q missing from a run", ErrInvalid, combatantID)
	}
	return build.MetricVector{PVE: a, PVP: b}, nil
}
