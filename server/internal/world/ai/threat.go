package ai

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// The threat sources besides a player's hits (02_requirements/10 §4,
// P2-A06): H = 有效生命伤害 + 0.5×有效治疗 + 0.25×有效承伤 + 技能固定仇恨.
// The amounts are rules/combat's; the weights are Rules.Threat.

// Taken adds the threat of effective damage taken: monster m hit player
// victim for taken (effective HP damage); victim's row on m's table gains
// Threat.TakenBPS of it. Only a victim already on the table gains it: a
// monster's own strike never pulls anyone into its fight.
func (b *Brain) Taken(_ Host, m, victim *entity.Entity, taken int64, _ num.Millis) {
	if taken <= 0 || !b.gathers(m, victim) {
		return
	}
	for i := range m.Mob.Threat {
		if m.Mob.Threat[i].Source == victim.ID {
			m.Mob.Threat[i].Threat += combat.ThreatOfTaken(b.rules.Threat, taken)
			return
		}
	}
}

// Healed adds the threat of an effective heal of healer on target: every
// monster whose threat table holds target (the fights the heal sustains)
// puts healer in its table with Threat.HealBPS of the heal. Overhealing is
// not effective and gives nothing (the caller passes the effective
// amount).
func (b *Brain) Healed(h Host, healer, target *entity.Entity, effective int64, now num.Millis) {
	if effective <= 0 || healer.Kind != entity.Player {
		return
	}
	amount := combat.ThreatOfHeal(b.rules.Threat, effective)
	for _, m := range h.All() {
		if m.Kind == entity.Monster && b.gathers(m, healer) && onTable(m, target.ID) {
			b.add(h, m, healer, amount, now)
		}
	}
}

// AddFixed adds a skill's fixed threat of source on monster m: coef of
// m's current highest threat (镇岳击 20%, 04 §6.1), not multiplied by any
// class factor. It returns the threat added (ThreatScale units).
func (b *Brain) AddFixed(h Host, m, source *entity.Entity, coef num.RatioFP, now num.Millis) int64 {
	if !b.gathers(m, source) {
		return 0
	}
	amount := combat.FixedThreat(Top(m), coef)
	b.add(h, m, source, amount, now)
	return amount
}

// Add adds amount threat points (not ThreatScale units) of source on m,
// with no factor (api.Context AddThreat).
func (b *Brain) Add(h Host, m, source *entity.Entity, amount int64, now num.Millis) {
	if amount <= 0 || !b.gathers(m, source) {
		return
	}
	b.add(h, m, source, combat.ThreatOfDamage(amount), now)
}

// Top is m's highest threat (ThreatScale units; 0 with an empty table).
func Top(m *entity.Entity) int64 {
	var top int64
	for _, t := range m.Mob.Threat {
		top = max(top, t.Threat)
	}
	return top
}

// Threat is source's threat on m (ThreatScale units; 0 off the table).
func Threat(m *entity.Entity, source entity.ID) int64 {
	for _, t := range m.Mob.Threat {
		if t.Source == source {
			return t.Threat
		}
	}
	return 0
}

// gathers reports whether monster m takes threat from player p now.
func (b *Brain) gathers(m, p *entity.Entity) bool {
	return thinks(m) && !m.Returning() && p.Kind == entity.Player && !entity.Apart(m, p)
}

func onTable(m *entity.Entity, id entity.ID) bool {
	for _, t := range m.Mob.Threat {
		if t.Source == id {
			return true
		}
	}
	return false
}

// add enters p in m's table and adds amount, engaging an idle monster.
func (b *Brain) add(h Host, m, p *entity.Entity, amount int64, now num.Millis) {
	i := b.enter(h, m, p)
	m.Mob.Threat[i].Threat += amount
	if m.Mob.State == entity.MobIdle {
		b.engage(m, now)
	}
}
