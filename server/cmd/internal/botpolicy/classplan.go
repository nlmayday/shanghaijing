package botpolicy

import (
	"cmp"
	"fmt"
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// The four classes' basic cast policies (P2-D11): which equipped skills a
// bot casts and in which order. Every number a policy compares (cost,
// cooldown, range, damage) is the server's, read from the snapshot's
// SkillDisplay; the policies only rank. They are a player's habits, not
// game rules.

// HealBelowPct is the own HP share (percent) under which a healer heals
// itself before attacking (a bot habit, not a gameplay value).
const HealBelowPct = 50

// SkillInfo is what a policy reads of one skill.
type SkillInfo struct {
	ID         string
	Cost       int64
	CooldownMs uint32
	RangeMm    uint32
	DamageMax  int64
	Finisher   bool
	Target     pb.SkillTargetRule
	Movement   pb.SkillMovement
}

// SkillInfoOf takes a skill from the server's SkillDisplay.
func SkillInfoOf(d *pb.SkillDisplay) SkillInfo {
	return SkillInfo{ID: d.GetSkillId(), Cost: d.GetCost(), CooldownMs: d.GetCooldownMs(), RangeMm: d.GetRangeMm(),
		DamageMax: d.GetDamageMax(), Finisher: d.GetIsFinisher(), Target: d.GetTargetRule(), Movement: d.GetMovement()}
}

// Plan is a class's cast order over the equipped skills: heals (cast on
// self under HealBelowPct), buffs (cast on self whenever ready), attacks
// (cast on the target in this order); the basic attack fills the gaps.
type Plan struct {
	Class   string
	Heals   []string
	Buffs   []string
	Attacks []string
}

type ranker func(a, b SkillInfo) int

// classRules: how each class ranks its attacks and which support skills
// it uses (healer: ally heals apart; summoner: every support skill is a
// buff; the others only self buffs).
var classRules = map[string]struct {
	attacks ranker
	style   supportStyle
}{
	// 剑修: gap closer first, then the hardest hitter, finishers last.
	"qmj": {attacks: byGapThenDamage, style: selfBuffsOnly},
	// 镇岳卫: long cooldowns first (open with the burst), then the short ones.
	"zyw": {attacks: byCooldownDesc, style: selfBuffsOnly},
	// 百草: heals apart; short cooldowns first to keep the pressure up.
	"bcd": {attacks: byCooldownAsc, style: healer},
	// 万灵: keep every support skill up, then the hardest hitter.
	"wly": {attacks: byDamageDesc, style: allSupportBuffs},
}

type supportStyle uint8

const (
	selfBuffsOnly supportStyle = iota
	healer
	allSupportBuffs
)

// ClassPlan is class's plan over the equipped skills (empty slots and the
// basic attack left out); an unknown class is an error.
func ClassPlan(class string, skills []SkillInfo, equipped []string, basic string) (Plan, error) {
	rule, ok := classRules[class]
	if !ok {
		return Plan{}, fmt.Errorf("门派 %q 没有出手策略", class)
	}
	p := Plan{Class: class}
	var attacks, buffs []SkillInfo
	for _, s := range skills {
		if s.ID == basic || !slices.Contains(equipped, s.ID) {
			continue
		}
		switch {
		case !support(s):
			attacks = append(attacks, s)
		case rule.style == healer && allyTarget(s.Target):
			p.Heals = append(p.Heals, s.ID)
		case rule.style == allSupportBuffs || selfTarget(s.Target):
			buffs = append(buffs, s)
		}
	}
	slices.SortStableFunc(attacks, tieByID(rule.attacks))
	slices.SortStableFunc(buffs, tieByID(byCooldownDesc))
	p.Attacks, p.Buffs = ids(attacks), ids(buffs)
	slices.Sort(p.Heals)
	return p, nil
}

func support(s SkillInfo) bool {
	return s.DamageMax == 0 && (selfTarget(s.Target) || allyTarget(s.Target))
}

func selfTarget(t pb.SkillTargetRule) bool {
	return t == pb.SkillTargetRule_SKILL_TARGET_RULE_SELF || t == pb.SkillTargetRule_SKILL_TARGET_RULE_SELF_AREA
}

func allyTarget(t pb.SkillTargetRule) bool {
	return t == pb.SkillTargetRule_SKILL_TARGET_RULE_ALLY || t == pb.SkillTargetRule_SKILL_TARGET_RULE_ALLY_OR_SELF
}

func gapCloser(s SkillInfo) bool {
	return s.Movement == pb.SkillMovement_SKILL_MOVEMENT_DASH_TO_TARGET
}

func byGapThenDamage(a, b SkillInfo) int {
	if gapCloser(a) != gapCloser(b) {
		return boolFirst(gapCloser(a))
	}
	if a.Finisher != b.Finisher {
		return -boolFirst(a.Finisher)
	}
	return cmp.Compare(b.DamageMax, a.DamageMax)
}

func byCooldownDesc(a, b SkillInfo) int { return cmp.Compare(b.CooldownMs, a.CooldownMs) }
func byCooldownAsc(a, b SkillInfo) int  { return cmp.Compare(a.CooldownMs, b.CooldownMs) }
func byDamageDesc(a, b SkillInfo) int   { return cmp.Compare(b.DamageMax, a.DamageMax) }

func boolFirst(a bool) int {
	if a {
		return -1
	}
	return 1
}

func tieByID(r ranker) func(a, b SkillInfo) int {
	return func(a, b SkillInfo) int {
		if c := r(a, b); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	}
}

func ids(ss []SkillInfo) []string {
	out := make([]string, 0, len(ss))
	for _, s := range ss {
		out = append(out, s.ID)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// CastState is what the bot knows when it picks a cast: the world clock,
// cooldown ends and refusal hold-backs (server ms), its MP, HP share,
// distance to the target, and the skills' server data.
type CastState struct {
	Now       int64
	ReadyAt   map[string]int64
	HeldUntil map[string]int64
	MP        int64
	HPPct     int64
	DistMm    int64
	Skills    map[string]SkillInfo
}

// Next is the skill to cast now and whether it goes on self; "" means the
// basic attack. A skill is castable when its cooldown has ended, it is
// not held back, the MP covers its cost and, for attacks with a range,
// the target is within it.
func (p Plan) Next(st CastState) (skill string, onSelf bool) {
	if st.HPPct < HealBelowPct {
		if s := p.first(p.Heals, st, false); s != "" {
			return s, true
		}
	}
	if s := p.first(p.Buffs, st, false); s != "" {
		return s, true
	}
	return p.first(p.Attacks, st, true), false
}

func (p Plan) first(list []string, st CastState, ranged bool) string {
	for _, id := range list {
		info := st.Skills[id]
		if st.ReadyAt[id] > st.Now || st.HeldUntil[id] > st.Now || info.Cost > st.MP {
			continue
		}
		if ranged && info.RangeMm > 0 && st.DistMm > int64(info.RangeMm) {
			continue
		}
		return id
	}
	return ""
}
