package scene

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// PersonalStepForBench runs the personal unit phase alone (P2-A20) and
// returns the units in play.
func (s *Scene) PersonalStepForBench(t zone.Tick) int {
	s.personalStep(t)
	return len(s.personals)
}

// ChannelsForBench runs the channel timeline step alone (P2-A21) and
// reports whether e still channels.
func (s *Scene) ChannelsForBench(t zone.Tick, e *entity.Entity) bool {
	s.channels(t)
	return e.Channel.Active()
}

// RecordHealForTest records an effective heal of amount from src on tgt in
// the kill settlement ledger, as a settled heal does.
func (s *Scene) RecordHealForTest(src, tgt *entity.Entity, amount int64) {
	s.lootOnHeal(zone.Tick{}, src, tgt, amount)
}

// DamageForTest publishes a settled hit of amount HP from src on tgt, as
// the damage pipeline does after a settlement.
func (s *Scene) DamageForTest(t zone.Tick, src, tgt *entity.Entity, amount int64) {
	s.begin(t)
	tgt.Combat.HP -= amount
	d := resolve.Detail{Attacker: src.ID, Target: tgt.ID, HPAfter: tgt.Combat.HP}
	d.Applied.HPDamage, d.Applied.Lethal = amount, tgt.Combat.HP <= 0
	s.damaged(t, 0, false, &d)
}

// LandStatusForTest puts one instance of status from src on tgt for dur
// the way every effect path does (addInstance), so a control status lands
// although the control pipeline is not built (ISS-274④).
func (s *Scene) LandStatusForTest(t zone.Tick, src, tgt *entity.Entity, status string, dur num.Millis) error {
	s.begin(t)
	_, _, err := s.addInstance(tgt, entity.Effect{Effect: status, Status: status, Source: src.ID, Stacks: 1, AppliedAt: t.At,
		ExpiresAt: t.At + dur})
	return err
}

// HealForTest settles effects row effect as a heal from src on tgt, as an
// area heal when area is set (the caster's skill shape decides it in a
// cast).
func (s *Scene) HealForTest(t zone.Tick, src, tgt *entity.Entity, effect string, area bool) (combat.HealResult, error) {
	s.begin(t)
	d, _ := s.cfg.Skills.Book().Effect(effect)
	return s.heal(t, nil, src, tgt, d, area)
}

// AreaTickForBench lands one tick of the first ground area (its first
// tick again each call) and reports the targets it selected.
func (s *Scene) AreaTickForBench(t zone.Tick) int {
	s.begin(t)
	z := s.fight.zones[0]
	z.ticked = 1
	s.zoneTick(t, &z)
	return len(s.fight.areaPicks)
}

// AffixAurasForBench runs the AI phase's same-affix aura refresh once.
func (s *Scene) AffixAurasForBench() { s.affixAuras() }

// EffectSyncForTest runs the effect downlink pass of the sync phase
// (effect_sync.go) alone.
func (s *Scene) EffectSyncForTest(t zone.Tick) {
	s.begin(t)
	s.effectSyncAll(t)
}

// AreaTargetsForBench selects the first ground area's targets only.
func (s *Scene) AreaTargetsForBench() int {
	z := &s.fight.zones[0]
	return len(s.areaTargets(z, s.ownerOf(z)))
}

// AreaSyncForTest runs the ground area view sync alone (P2-C12 benchmark).
func (s *Scene) AreaSyncForTest(t zone.Tick) {
	s.begin(t)
	s.areaSync(t)
}

// HitHooksForBench runs the hit hooks of one settled hit of atk on tgt
// under root (P2-A05 benchmark).
func (s *Scene) HitHooksForBench(t zone.Tick, atk, tgt *entity.Entity, root uint64) {
	var d resolve.Detail
	s.hitHooks(t, atk, tgt, &d, api.SettleRef{Skill: "qmj_a0"}, root, 1, false, 0)
}

// HealHooksForBench runs the post-heal timing of one settled heal of src
// on tgt outside a cast (P2-F03b benchmark).
func (s *Scene) HealHooksForBench(t zone.Tick, src, tgt *entity.Entity) {
	s.healHooks(t, nil, src, tgt, "bcd_a2_heal", &combat.HealResult{Raw: 100, Effective: 80, Overheal: 20})
}

// HitModsForBench reads src's single-hit modifiers on tgt (P2-F03 benchmark).
func (s *Scene) HitModsForBench(mods []api.HitMod, src, tgt *entity.Entity) ([]api.HitModStep, error) {
	return s.hitMods(mods, src, tgt)
}

// PoisonForBench puts three layers of 毒蚀 from src on tgt (P2-F03
// benchmark).
func PoisonForBench(src, tgt *entity.Entity) { f03Poisoned(src, tgt) }

// SettleDotsForBench settles tgt's instances of DoT row effect early at
// ratio (P2-F03 benchmark).
func (s *Scene) SettleDotsForBench(t zone.Tick, src, tgt *entity.Entity, effect string, ratio num.RatioFP) (int, error) {
	d, _ := s.cfg.Skills.Book().Effect(effect)
	return s.settleDots(t, src.ID, tgt, d, ratio, false)
}

// DotTickForBench lands one tick of tgt's first instance (P2-F03 baseline
// for BenchmarkSettleDotPipeline).
func (s *Scene) DotTickForBench(t zone.Tick, tgt *entity.Entity) {
	s.dotTick(t, tgt, &tgt.Combat.Effects[0])
}

// HandoffsOverdueForBench runs the waiting handoffs' scan alone (ISS-395)
// and returns how many handoffs wait.
func (s *Scene) HandoffsOverdueForBench(now int64) int {
	s.handoffsOverdue(now)
	return len(s.handoffs)
}
