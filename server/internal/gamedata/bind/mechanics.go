package bind

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// effect is one skill/effects row as the timeline binding reads it
// (06_data/04 §5.8). Node quantities without a field live in flat_value and
// coefficient_fp and are read by handler_id (ISS-101 ③).
type effect struct {
	ID, Kind, Status, Handler string
	Duration, Tick            num.Millis
	Coef, Flat, MaxHP         int64
	Event, Condition          string
	ICD                       num.Millis
	Stat                      string // stat_id of a STAT effect
	PVPSelf                   bool   // pvp_self_effect_scale_ref set (05 §6.5, 04 §6.2)
}

func effectsByID(src Source) map[string]effect {
	out := map[string]effect{}
	for _, r := range src.ActiveRows("skill/effects") {
		tr := asMap(r["trigger"])
		e := effect{ID: asString(r["effect_id"]), Kind: asString(r["effect_kind"]), Status: asString(r["status_id"]),
			Handler: asString(r["handler_id"]), Duration: num.Millis(intOf(r, "duration_ms")), Tick: num.Millis(intOf(r, "tick_interval_ms")),
			Coef: intOf(r, "coefficient_fp"), Flat: intOf(r, "flat_value"), MaxHP: intOf(r, "max_hp_ratio_bps"),
			Event: asString(tr["event"]), Condition: asString(tr["condition"]), ICD: num.Millis(intOf(tr, "icd_ms")),
			Stat: asString(r["stat_id"]), PVPSelf: asString(r["pvp_self_effect_scale_ref"]) != ""}
		out[e.ID] = e
	}
	return out
}

// conditionStatus maps the trigger condition codes that test a target status
// (effects.trigger.condition has no design machine codes, ISS-112) to the
// status dictionary ID they test.
var conditionStatus = map[string]string{
	"TARGET_HAS_FLAW": "flaw", "TARGET_HAS_MARK": "mark", "TARGET_IN_POISON_FIELD": "in_poison_field",
}

// mechCtx is what a handler reads besides the effect row: the manual's
// skills, its basic attack, the node target skills of SKILL-MANUALS-V1 and
// the owning skill of a skill-level effect.
type mechCtx struct {
	skills    []build.SkillID // basic attack, class core skills and the manual's skills
	basic     build.SkillID
	owner     build.SkillID // skill-level effects: the skill that carries it
	ownerCoef num.RatioFP
	node      func(effectID string) []build.SkillID
	metres    func(key string) (num.Millimetres, error)
	window    func(id build.SkillID) num.Millis // longest effect duration of a skill
}

// mechBuilder accumulates one manual's mechanics.
type mechBuilder struct {
	m        timeline.Mechanics
	statuses map[string]combat.StatusDef
	skipped  []string
}

// res returns the index of status's resource, adding it with the default
// placement (marks and DOTs on the target, the rest on the owner).
func (b *mechBuilder) res(status string) int {
	if i := slices.IndexFunc(b.m.Resources, func(r timeline.ResourceDef) bool { return r.Status == status }); i >= 0 {
		return i
	}
	cat := b.statuses[status].Category
	b.m.Resources = append(b.m.Resources, timeline.ResourceDef{Status: status, OnTarget: cat == combat.CategoryMark || cat == combat.CategoryDOT})
	return len(b.m.Resources) - 1
}

// place fixes a resource's placement and duration as its node defines them.
func (b *mechBuilder) place(status string, onTarget bool, d num.Millis) int {
	i := b.res(status)
	b.m.Resources[i].OnTarget = onTarget
	if d > 0 {
		b.m.Resources[i].Duration = d
	}
	return i
}

func (b *mechBuilder) gain(status string, g timeline.GainRule) {
	i := b.res(status)
	b.m.Resources[i].Gains = append(b.m.Resources[i].Gains, g)
}

func (b *mechBuilder) consume(status string, c timeline.ConsumeRule) {
	i := b.res(status)
	b.m.Resources[i].Consumes = append(b.m.Resources[i].Consumes, c)
}

func (b *mechBuilder) skip(e effect, why string) {
	b.skipped = append(b.skipped, fmt.Sprintf("%s（%s）：%s", e.ID, e.Handler, why))
}

// markStatus is the manual's first on-target MARK resource (兽印).
func (b *mechBuilder) markStatus() string {
	for _, r := range b.m.Resources {
		if r.OnTarget && b.statuses[r.Status].Category == combat.CategoryMark {
			return r.Status
		}
	}
	return ""
}

type mechHandler func(b *mechBuilder, x mechCtx, e effect) error

// skillHandlers interpret skill-level effects (skills.apply_effect_ids).
var skillHandlers = map[string]mechHandler{
	"single_target_factor": func(b *mechBuilder, x mechCtx, e effect) error {
		b.m.Skills = append(b.m.Skills, timeline.SkillMod{Skill: x.owner, SingleTarget: num.RatioFP(e.Coef)})
		return nil
	},
	"consume_target_status_bonus": func(b *mechBuilder, x mechCtx, e effect) error {
		b.consume(e.Status, timeline.ConsumeRule{Skill: x.owner, Mode: timeline.ConsumeAll, Group: num.BPS(e.Coef)})
		return nil
	},
	"require_target_status": func(b *mechBuilder, x mechCtx, e effect) error {
		b.consume(e.Status, timeline.ConsumeRule{Skill: x.owner, Mode: timeline.ConsumeKeep, Require: true})
		return nil
	},
	"without_status_factor": func(b *mechBuilder, x mechCtx, e effect) error {
		b.consume(e.Status, timeline.ConsumeRule{Skill: x.owner, Mode: timeline.ConsumeAll, MinStacks: 1, Without: num.RatioFP(e.Coef)})
		return nil
	},
	"consume_layers_per_layer": func(b *mechBuilder, x mechCtx, e effect) error {
		b.consume(e.Status, timeline.ConsumeRule{Skill: x.owner, Mode: timeline.ConsumeAll, MinStacks: int(e.Flat), CoefPerStack: x.ownerCoef, Require: true})
		return nil
	},
	// 血战印: the next take-hit within the effect's duration forms the
	// status, consumed by the next basic attack at the effect's coefficient.
	"counter_ready": func(b *mechBuilder, x mechCtx, e effect) error {
		b.gain(e.Status, timeline.GainRule{OnTakeHitAfter: []build.SkillID{x.owner}, Window: e.Duration})
		b.consume(e.Status, timeline.ConsumeRule{Skill: x.basic, Mode: timeline.ConsumeAll, MinStacks: 1, CoefOverride: num.RatioFP(e.Coef)})
		return nil
	},
	"repeat_strikes_on_status": func(b *mechBuilder, x mechCtx, e effect) error {
		b.m.Skills = append(b.m.Skills, timeline.SkillMod{Skill: x.owner, Hits: int(e.Flat)})
		return nil
	},
}

// nodeHandlers interpret the manual node effects (manuals.passive_nodes,
// 02_requirements/04 §5.3–§8.3) whose quantities sit in flat_value and
// coefficient_fp by handler_id (ISS-101 ③); their target skills are
// SKILL-MANUALS-V1 node.<effect>.skill_ids.
var nodeHandlers = map[string]mechHandler{
	"qmj_sha_lianqi":  targetStatusEveryHits,
	"wly_qi_lianqi":   targetStatusEveryHits,
	"qmj_sha_zhuji":   consumeGroup,
	"qmj_sha_jindan":  cooldownOnHit,
	"wly_feng_zhuji":  cooldownOnHit,
	"qmj_qing_lianqi": selfStackOnHit,
	"qmj_qing_zhuji": func(b *mechBuilder, x mechCtx, e effect) error {
		for _, s := range x.node(e.ID) {
			b.consume(e.Status, timeline.ConsumeRule{Skill: s, Mode: timeline.ConsumeAll, GroupPerStack: num.BPS(e.Coef)})
		}
		return nil
	},
	"zyw_xue_lianqi": func(b *mechBuilder, x mechCtx, e effect) error {
		b.place(e.Status, false, e.Duration)
		for _, s := range x.node(e.ID) {
			b.gain(e.Status, timeline.GainRule{OnTakeHitAfter: []build.SkillID{s}, Window: x.window(s)})
		}
		return nil
	},
	"zyw_xue_zhuji": func(b *mechBuilder, x mechCtx, e effect) error {
		for _, s := range x.node(e.ID) {
			addGroup(b, e.Status, s, num.BPS(e.Coef))
		}
		return nil
	},
	"wly_qi_zhuji": func(b *mechBuilder, x mechCtx, e effect) error {
		for _, s := range x.node(e.ID) {
			b.consume(e.Status, timeline.ConsumeRule{Skill: s, Mode: timeline.ConsumeKeep, Group: num.BPS(e.Coef)})
			b.gain(e.Status, timeline.GainRule{Skills: []build.SkillID{s}, RequireTarget: e.Status})
		}
		return nil
	},
	"wly_qi_jindan": func(b *mechBuilder, x mechCtx, e effect) error {
		b.place(e.Status, false, 0)
		b.gain(e.Status, timeline.GainRule{Skills: x.node(e.ID), RequireTarget: b.markStatus()})
		b.consume(e.Status, timeline.ConsumeRule{Skill: x.basic, Mode: timeline.ConsumeAll, MinStacks: int(e.Flat), Group: num.BPS(e.Coef)})
		return nil
	},
	"wly_feng_jindan": func(b *mechBuilder, x mechCtx, e effect) error {
		lo, err := x.metres("node." + e.ID + ".min_m")
		if err != nil {
			return err
		}
		hi, err := x.metres("node." + e.ID + ".max_m")
		if err != nil {
			return err
		}
		b.m.Distance = append(b.m.Distance, timeline.DistanceBand{Min: lo, Max: hi, Factor: num.RatioOne + num.RatioFP(e.Flat)})
		return nil
	},
}

// targetStatusEveryHits: N consecutive hits (flat_value) on the same target
// apply the status for duration_ms; the hits are the node's target skills,
// or every skill of the manual when the node names none (破绽, 兽印).
func targetStatusEveryHits(b *mechBuilder, x mechCtx, e effect) error {
	b.place(e.Status, true, e.Duration)
	skills := x.node(e.ID)
	if len(skills) == 0 {
		skills = x.skills
	}
	b.gain(e.Status, timeline.GainRule{Skills: skills, HitsPerStack: int(e.Flat)})
	return nil
}

// selfStackOnHit: a hit of a target skill adds one layer of the owner's
// status (剑气); the layer cap is the status dictionary's max_stacks.
func selfStackOnHit(b *mechBuilder, x mechCtx, e effect) error {
	b.place(e.Status, false, e.Duration)
	b.gain(e.Status, timeline.GainRule{Skills: x.node(e.ID)})
	return nil
}

// consumeGroup: a target skill consumes every layer for an output group
// bonus (破绽 → 破军斩).
func consumeGroup(b *mechBuilder, x mechCtx, e effect) error {
	for _, s := range x.node(e.ID) {
		b.consume(e.Status, timeline.ConsumeRule{Skill: s, Mode: timeline.ConsumeAll, Group: num.BPS(e.Coef)})
	}
	return nil
}

// cooldownOnHit: a hit of the first target skill (on a target carrying the
// condition's status) reduces the second's remaining cooldown by flat_value
// ms, at most once per trigger ICD.
func cooldownOnHit(b *mechBuilder, x mechCtx, e effect) error {
	s := x.node(e.ID)
	if len(s) != 2 {
		return fmt.Errorf("param:%s/node.%s.skill_ids: want [hit skill, reduced skill], got %v", manualSet, e.ID, s)
	}
	b.m.Cooldowns = append(b.m.Cooldowns, timeline.CooldownRule{OnHit: s[0], RequireTarget: conditionStatus[e.Condition], Reduce: s[1],
		Amount: num.Millis(e.Flat), ICD: e.ICD})
	return nil
}

// addGroup raises the output group of skill's consumption of status.
func addGroup(b *mechBuilder, status string, skill build.SkillID, g num.BPS) {
	i := b.res(status)
	cs := b.m.Resources[i].Consumes
	if j := slices.IndexFunc(cs, func(c timeline.ConsumeRule) bool { return c.Skill == skill }); j >= 0 {
		cs[j].Group += g
		return
	}
	b.consume(status, timeline.ConsumeRule{Skill: skill, Mode: timeline.ConsumeAll, MinStacks: 1, Group: g})
}

// dotOnHit is the generic DAMAGE node with a DOT status and a HIT trigger
// (毒蚀): the first target skill applies a layer, on targets carrying the
// condition's status; the second target skill is the field that carries
// that status for its field effect's duration.
func dotOnHit(b *mechBuilder, x mechCtx, e effect) error {
	i := b.place(e.Status, true, e.Duration)
	b.m.Resources[i].TickInterval, b.m.Resources[i].TickCoef = e.Tick, num.RatioFP(e.Coef)
	s := x.node(e.ID)
	if len(s) == 0 {
		return fmt.Errorf("param:%s/node.%s.skill_ids missing", manualSet, e.ID)
	}
	req := conditionStatus[e.Condition]
	b.gain(e.Status, timeline.GainRule{Skills: s[:1], RequireTarget: req})
	if req != "" && len(s) > 1 {
		b.place(req, true, x.window(s[1]))
		b.gain(req, timeline.GainRule{Skills: s[1:2]})
	}
	return nil
}

// applySkillEffect interprets one skill-level effect into mechanics.
func applySkillEffect(b *mechBuilder, x mechCtx, e effect) error {
	if h, ok := skillHandlers[e.Handler]; ok {
		return h(b, x, e)
	}
	switch {
	case e.Handler == "" && e.Kind == "TAG" && e.Status != "" && b.statuses[e.Status].Category == combat.CategoryMark:
		b.gain(e.Status, timeline.GainRule{Skills: []build.SkillID{x.owner}}) // the skill applies the mark
	case e.Handler == "" && e.Kind == "HEAL":
		b.m.Skills = append(b.m.Skills, timeline.SkillMod{Skill: x.owner, HealCoefficient: num.RatioFP(e.Coef * ticks(e)), HealMaxHP: num.BPS(e.MaxHP)})
	case e.Handler == "" && (e.Kind == "SHIELD" || e.Kind == "DAMAGE" || isControl(b.statuses[e.Status])):
		// self shields, field damage and controls go into the contract
	case e.Handler == "" && e.Kind == "STAT" && e.Stat != "" && isBuffStatus(b.statuses[e.Status]):
		b.m.Buffs = append(b.m.Buffs, statBuff(b, x.owner, e))
	case e.Kind == "TAG" && e.Handler == "" && b.statuses[e.Status].Category == combat.CategorySuperArmor:
		b.m.Buffs = append(b.m.Buffs, timeline.BuffDef{ID: e.ID, Skill: x.owner, Status: e.Status, Duration: e.Duration})
	default:
		b.skip(e, "内核没有对应机制")
	}
	return nil
}

// applyNodeEffect interprets one manual node effect into mechanics.
func applyNodeEffect(b *mechBuilder, x mechCtx, e effect) error {
	if h, ok := nodeHandlers[e.Handler]; ok {
		return h(b, x, e)
	}
	if e.Handler == "" && e.Kind == "DAMAGE" && b.statuses[e.Status].Category == combat.CategoryDOT && e.Event == "HIT" {
		return dotOnHit(b, x, e)
	}
	b.skip(e, "功法节点的队友减伤、承山护分担护盾、盾破减伤、前摇缩短、乘风返影等内核没有对应机制")
	return nil
}

// isBuffStatus: the statuses whose STAT effect is an attribute source of
// its holder (05 §7.0.1 BUFF_STAT, ANTI_HEAL, SLOW; DEC-2026-089).
func isBuffStatus(d combat.StatusDef) bool {
	switch d.Category {
	case combat.CategoryBuffStat, combat.CategoryAntiHeal, combat.CategorySlow:
		return true
	}
	return false
}

// statBuff turns a STAT effect into a buff of the owning skill: anti-heal
// and slows land on the target, buffs on the caster. A slow's row stores
// its magnitude as a positive MOVE_SPEED_BONUS; the buff lowers MOVE_SPEED
// by that share instead (MOVE_SPEED_BONUS cannot go below zero).
func statBuff(b *mechBuilder, owner build.SkillID, e effect) timeline.BuffDef {
	cat := b.statuses[e.Status].Category
	d := timeline.BuffDef{ID: e.ID, Skill: owner, Status: e.Status, Stat: attr.StatID(e.Stat), Value: e.Flat, Duration: e.Duration,
		OnTarget: cat == combat.CategoryAntiHeal || cat == combat.CategorySlow, PVPSelfScale: e.PVPSelf}
	if cat == combat.CategorySlow {
		d.Stat, d.Kind, d.Value = attr.StatMoveSpeed, attr.KindRatio, -e.Flat
	}
	return d
}

// ticks is the tick count of a periodic effect, floor(duration / interval)
// (tick_count_rounding FLOOR, 05 §8); 1 for an instant effect.
func ticks(e effect) int64 {
	if e.Tick <= 0 || e.Duration <= 0 {
		return 1
	}
	n, _ := num.DivFloor(int64(e.Duration), int64(e.Tick))
	return n
}

// isControl: a status that enters a diminishing-returns group (05 §7.1).
func isControl(d combat.StatusDef) bool { return d.DRGroup != "" }
