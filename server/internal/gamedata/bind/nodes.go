package bind

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Manual nodes the kernel expresses since DEC-2026-089: mana returns,
// shields, interrupt refunds and node buffs (02_requirements/04 §5.3–§8.3).
// Quantities sit in flat_value, coefficient_fp, max_hp_ratio_bps and the
// trigger ICD by handler_id (ISS-101 ③); nodes acting on a skill read
// SKILL-MANUALS-V1 node.<effect>.skill_ids and are skipped while it is
// missing.
func init() {
	for _, h := range []string{"qmj_qing_jindan", "bcd_du_yuanying", "wly_qi_huashen", "zyw_xue_yuanying"} {
		nodeHandlers[h] = manaOnConsume
	}
	nodeHandlers["qmj_sha_yuanying"] = interruptRefund
	nodeHandlers["qmj_qing_yuanying"] = shieldOnTargets
	nodeHandlers["zyw_jin_lianqi"] = steadfastOnHeavyHit
	nodeHandlers["zyw_jin_zhuji"] = shieldAfterGuard
	nodeHandlers["zyw_xue_huashen"] = buffOnHit
	nodeHandlers["bcd_du_zhuji"] = antiHealOnDot
	nodeHandlers["bcd_du_lianqi"] = dotOnHit // P2-F03: the node row names its handler; the timeline reads it as before
}

// nodeSkill returns the node's first target skill, or skips the node.
func nodeSkill(b *mechBuilder, x mechCtx, e effect) (build.SkillID, bool) {
	s := x.node(e.ID)
	if len(s) == 0 {
		b.skip(e, "缺 param:"+manualSet+"/node."+e.ID+".skill_ids（节点作用的技能）")
		return "", false
	}
	return s[0], true
}

// manaOnConsume: consuming the status at its full layers (the dictionary's
// max stacks: 3 剑气, 3 毒蚀, 3 协同, 1 反击) restores flat_value bps of max
// MP, at most once per trigger ICD.
func manaOnConsume(b *mechBuilder, _ mechCtx, e effect) error {
	n := 1
	if d := b.statuses[e.Status]; d.Stack == combat.StackLayers {
		n = d.MaxStacks
	}
	b.m.ManaRefunds = append(b.m.ManaRefunds, timeline.ManaRefundRule{Status: e.Status, MinStacks: n, MaxMP: num.BPS(e.Flat), ICD: e.ICD})
	return nil
}

// interruptRefund: the skill interrupted costs no mana and enters
// coefficient_fp bps of its base cooldown (断岳元婴).
func interruptRefund(b *mechBuilder, x mechCtx, e effect) error {
	if s, ok := nodeSkill(b, x, e); ok {
		b.m.Interrupts = append(b.m.Interrupts, timeline.InterruptRule{Skill: s, MPCost: 0, Cooldown: num.BPS(e.Coef)})
	}
	return nil
}

// shieldOnTargets: the skill hitting at least flat_value targets grants the
// shield (剑气回环元婴).
func shieldOnTargets(b *mechBuilder, x mechCtx, e effect) error {
	if s, ok := nodeSkill(b, x, e); ok {
		b.m.Shields = append(b.m.Shields, timeline.ShieldRule{Skill: s, MinTargets: int(e.Flat), MaxHP: num.BPS(e.MaxHP), Duration: e.Duration, ICD: e.ICD})
	}
	return nil
}

// guardOf is the skill's own BUFF_STAT buff (金身诀's damage reduction).
func guardOf(b *mechBuilder, s build.SkillID) string {
	i := slices.IndexFunc(b.m.Buffs, func(d timeline.BuffDef) bool {
		return d.Skill == s && !d.OnTarget && b.statuses[d.Status].Category == combat.CategoryBuffStat
	})
	if i < 0 {
		return ""
	}
	return b.m.Buffs[i].ID
}

// steadfastOnHeavyHit: a hit of more than max_hp_ratio_bps of max HP while
// the skill's buff lasts adds a layer of the status (金刚炼气 坚守).
func steadfastOnHeavyHit(b *mechBuilder, x mechCtx, e effect) error {
	s, ok := nodeSkill(b, x, e)
	if !ok {
		return nil
	}
	b.place(e.Status, false, e.Duration)
	b.gain(e.Status, timeline.GainRule{WhileBuff: guardOf(b, s), MinDamage: num.BPS(e.MaxHP)})
	return nil
}

// shieldAfterGuard: when the skill's buff ends while the owner holds the
// status its WhileBuff gain builds, that status is consumed for the shield
// (金刚筑基).
func shieldAfterGuard(b *mechBuilder, x mechCtx, e effect) error {
	s, ok := nodeSkill(b, x, e)
	if !ok {
		return nil
	}
	g := guardOf(b, s)
	for _, r := range b.m.Resources {
		if slices.ContainsFunc(r.Gains, func(x timeline.GainRule) bool { return x.WhileBuff == g }) {
			b.m.Shields = append(b.m.Shields, timeline.ShieldRule{AfterBuff: g, Consume: r.Status, MaxHP: num.BPS(e.MaxHP), Duration: e.Duration})
			return nil
		}
	}
	b.skip(e, "没有对应的坚守节点")
	return nil
}

// buffOnHit: the skill's hit grants the caster the node's STAT buff once
// per cast (血煞化神).
func buffOnHit(b *mechBuilder, x mechCtx, e effect) error {
	if s, ok := nodeSkill(b, x, e); ok {
		d := statBuff(b, s, e)
		d.OnHit = true
		b.m.Buffs = append(b.m.Buffs, d)
	}
	return nil
}

// antiHealOnDot: the skill's anti-heal is raised by flat_value on targets
// carrying the manual's DOT (毒经筑基); HIGHEST keeps the larger one.
func antiHealOnDot(b *mechBuilder, x mechCtx, e effect) error {
	s, ok := nodeSkill(b, x, e)
	if !ok {
		return nil
	}
	i := slices.IndexFunc(b.m.Buffs, func(d timeline.BuffDef) bool { return d.Skill == s && d.Status == e.Status })
	k := slices.IndexFunc(b.m.Resources, func(r timeline.ResourceDef) bool { return b.statuses[r.Status].Category == combat.CategoryDOT })
	if i < 0 || k < 0 {
		b.skip(e, "节点技能没有禁疗效果或功法没有持续伤害")
		return nil
	}
	d := b.m.Buffs[i]
	d.ID, d.Value, d.RequireTarget = e.ID, d.Value+e.Flat, b.m.Resources[k].Status
	b.m.Buffs = append(b.m.Buffs, d)
	return nil
}
