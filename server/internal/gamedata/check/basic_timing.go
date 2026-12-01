package check

import (
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

const (
	monsterTemplateSet = "MONSTER-MONSTER-TEMPLATES-V1"
	combatRulesSet     = "COMBAT-COMBAT-RULES-V1"
	actionFloorKey     = "action_floor"
	basicFloorField    = "basic_interval"
	basicAttackCast    = "BASIC_ATTACK"
)

// checkBasicTiming is CFG-X-BASIC-TIMING (P1-S07, DEC-2026-148②): a basic
// attack's commit point plus recovery fits in its attack interval, so the
// windup changes when a strike lands but never the rhythm. A class basic
// attack (cast_type BASIC_ATTACK) is held to the basic interval floor
// (action_floor.basic_interval: attack speed can bring the interval there);
// every skill of a monster template to its rank's attack_interval_ms (the
// monster strikes once per interval, ISS-148). Missing parameters are the
// Schema's and the reference check's findings, not this one's.
func checkBasicTiming(c *Context) []Finding {
	skills := map[string]gamedata.Row{}
	for _, r := range c.rows("skill/skills") {
		skills[rowID(r)] = r
	}
	var out []Finding
	if floor, ok := basicFloor(c); ok {
		for _, r := range skills {
			if str(r.Data, "cast_type") == basicAttackCast && str(r.Data, "class_owner") != "" {
				out = append(out, overInterval(r, floor, "action_floor.basic_interval")...)
			}
		}
	}
	ps, ok := c.Snap.ParamSet(monsterTemplateSet)
	if !ok {
		return out
	}
	for _, m := range c.rows("monster/monster_templates") {
		key := "rank." + strings.ToLower(str(m.Data, "rank")) + ".attack_interval_ms"
		interval, ok := paramInt(ps, key)
		if !ok {
			continue
		}
		for _, id := range list(m.Data, "skill_ids") {
			s, _ := id.(string)
			if r, ok := skills[s]; ok {
				out = append(out, overInterval(r, interval, rowID(m)+" "+key)...)
			}
		}
	}
	return out
}

func basicFloor(c *Context) (int64, bool) {
	ps, ok := c.Snap.ParamSet(combatRulesSet)
	if !ok {
		return 0, false
	}
	m, _ := ps.Params[actionFloorKey].Value.(map[string]any)
	v, ok := m[basicFloorField].(int64)
	return v, ok
}

// overInterval is the finding of skill row r when commit_at_ms plus
// recovery_ms (null as 0) exceeds interval.
func overInterval(r gamedata.Row, interval int64, what string) []Finding {
	commit, _ := r.Data["commit_at_ms"].(int64)
	recovery, _ := r.Data["recovery_ms"].(int64)
	if commit+recovery <= interval {
		return nil
	}
	return []Finding{fail(ExtraBasicTiming, r, "/recovery_ms",
		"skill %s: commit %d ms + recovery %d ms exceeds the attack interval %d ms (%s)", rowID(r), commit, recovery, interval, what)}
}
