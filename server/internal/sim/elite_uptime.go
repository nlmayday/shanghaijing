package sim

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// FightMode is how EliteFights stands the player (ISS-375).
type FightMode string

// Fight modes.
const (
	// FightStanding is the P0 kernel without positions: the player casts
	// the whole fight (no movement counted).
	FightStanding FightMode = "standing"
	// FightNear is the positional kernel from a near start (bodies
	// touching) without a pause: the control for FightUptime.
	FightNear FightMode = "near"
	// FightUptime is FightNear with the 10 §2.1 hit utilisation of the
	// monster's tier (COMBAT-MATRIX-V1 monster.<tier>.util_bps) as a
	// periodic pause: in each period of the monster's longest skill
	// cooldown the player casts for util × period, then holds casts and
	// stands for the rest.
	FightUptime FightMode = "uptime"
)

// downtime is a periodic pause: in every Period the last Off milliseconds
// start no cast.
type downtime struct {
	Period, Off num.Millis
}

// newDowntime cuts util of every period into casting time and pauses the
// rest. Period and pause must fall on the kernel step, so the pause is
// exact rather than rounded.
func newDowntime(util num.BPS, period, step num.Millis) (downtime, error) {
	if util <= 0 || util > num.BPSScale || period <= 0 || step <= 0 || period%step != 0 {
		return downtime{}, fmt.Errorf("sim: downtime util %d bps, period %d ms, step %d ms", util, period, step)
	}
	off := int64(period) * int64(num.BPSScale-util)
	if off%int64(num.BPSScale) != 0 || num.Millis(off/int64(num.BPSScale))%step != 0 {
		return downtime{}, fmt.Errorf("sim: downtime %d bps of %d ms is off the %d ms step", util, period, step)
	}
	return downtime{Period: period, Off: num.Millis(off / int64(num.BPSScale))}, nil
}

// Paused reports a time in a pause window.
func (d downtime) Paused(at num.Millis) bool {
	return d.Off > 0 && at%d.Period >= d.Period-d.Off
}

// intent is the player's movement policy: stand and hold casts in a pause,
// else approach the target as the kernel does by default.
func (d downtime) intent(v timeline.View) timeline.MoveIntent {
	if d.Paused(v.At) {
		return timeline.MoveIntent{Kind: timeline.MoveStop, HoldCasts: true}
	}
	return timeline.MoveIntent{Kind: timeline.MoveApproach}
}

// longestCooldown is the longest cooldown_ms among the skills.
func (e *CombatEnv) longestCooldown(ids []string) (num.Millis, error) {
	var out num.Millis
	for _, id := range ids {
		found := false
		for _, c := range e.Bundle.Skill.Params.Skills {
			if c.SkillID == build.SkillID(id) {
				out, found = max(out, c.Cooldown), true
			}
		}
		if !found {
			return 0, fmt.Errorf("sim: unknown skill %s", id)
		}
	}
	return out, nil
}

// fightDowntime is the pause of a monster's fights in mode.
func (e *CombatEnv) fightDowntime(m ttkMonster, mode FightMode) (downtime, error) {
	if mode != FightUptime {
		return downtime{}, nil
	}
	i := slices.IndexFunc(e.Matrix.Monsters, func(t matrix.MonsterTier) bool { return t.Tier == m.Rank })
	if i < 0 {
		return downtime{}, fmt.Errorf("sim: no monster tier %s", m.Rank)
	}
	period, err := e.longestCooldown(m.Skills)
	if err != nil {
		return downtime{}, err
	}
	return newDowntime(e.Matrix.Monsters[i].Utilization, period, e.Kit.Params.Step)
}

// place puts a run into mode: the positional field from a near start and
// the player's (cs[0]) pause policy.
func (e *CombatEnv) place(sc *timeline.Scenario, cs []timeline.Combatant, mode FightMode, d downtime) {
	if mode == FightStanding {
		return
	}
	h := int64(e.Ruler.Terrain.FieldHalf)
	sc.Space = &timeline.Space{Start: 2 * e.BodyRadius, BodyRadius: e.BodyRadius,
		Bounds: timeline.Box{Min: geom.Pt{X: -h, Y: -h}, Max: geom.Pt{X: h, Y: h}}}
	cs[0].Policy.Move = d.intent
}
