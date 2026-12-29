package scene

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Healing (P2-A03; 02_requirements/05 §6): every heal, lifesteal and
// timed recovery goes through rules/combat (ResolveHeal, ResolveLifesteal,
// SpendRecovery, the Potion* functions) and spends the target's one
// rolling five-second recovery window (entity.Combat.Recovery).

const eventHeal = "combat.heal.applied"

// errTimedHeal: a heal over time without a share of a maximum is a heal
// area row (bcd_h1_field): it is spawned as an area (SpawnArea), never
// applied to one target.
var errTimedHeal = fmt.Errorf("scene: heal over time by coefficient: %w", errors.ErrUnsupported)

func stat(e *entity.Entity, id attr.StatID) int64 {
	v, _ := e.Stats.Get(id)
	return v
}

func inPVP(e *entity.Entity) bool { return e.Combat.State.Active && e.Combat.State.PVP }

// healScene is the scene row a recovery on tgt uses: the map's combat
// scene, otherwise PVP while tgt is in player combat state, PVE outside
// it (healing an ally is not a fight between the two).
func (s *Scene) healScene(tgt *entity.Entity) combat.SceneType {
	switch {
	case s.cfg.CombatScene != "":
		return s.cfg.CombatScene
	case inPVP(tgt):
		return combat.ScenePVP
	}
	return combat.ScenePVE
}

// areaSeq is src's order among the casters whose area heals reached tgt
// within the falloff window (1 for the first); src's heal is recorded.
func (s *Scene) areaSeq(p *combat.Params, src, tgt *entity.Entity, at num.Millis) int {
	kept := tgt.Combat.AreaHealers[:0]
	seq := 0
	for _, h := range tgt.Combat.AreaHealers {
		if h.At <= at-p.Heal.AreaFalloffWindow {
			continue
		}
		if h.Source == src.ID {
			h.At = at
			seq = len(kept) + 1
		}
		kept = append(kept, h)
	}
	if seq == 0 {
		kept = append(kept, entity.AreaHealer{Source: src.ID, At: at})
		seq = len(kept)
	}
	tgt.Combat.AreaHealers = kept
	return seq
}

// heal settles instant HEAL row d from src on tgt (§6.1, §6.4, §6.5):
// base = flat_value + floor(max HP × max_hp_ratio_bps), then ResolveHeal
// with the scene's heal coefficient, area falloff when area is set, the
// missing HP and the five-second budget. Heals never crit; overhealing is
// lost (no shield, no credit). Then the healer's post-heal timing
// (healHooks, P2-F03b).
func (s *Scene) heal(t zone.Tick, fr *frame, src, tgt *entity.Entity, d *cast.EffectDef, area bool) (combat.HealResult, error) {
	_, _, marked := s.rootOf(fr)
	res, err := s.healAs(t, src, src.Stats, tgt, d, area, marked)
	if err != nil {
		return res, err
	}
	s.healHooks(t, fr, src, tgt, d.ID, &res)
	return res, nil
}

// healAs is heal with the caster's panel given: a heal area's tick heals
// with its owner's panel locked when the area spawned (05 §8).
func (s *Scene) healAs(t zone.Tick, src *entity.Entity, caster attr.Snapshot, tgt *entity.Entity, d *cast.EffectDef, area,
	marked bool) (combat.HealResult, error) {
	if d == nil || d.Kind != kindHeal {
		return combat.HealResult{}, fmt.Errorf("%w: heal effect", errNoRow)
	}
	if !tgt.Alive {
		return combat.HealResult{}, fmt.Errorf("scene: heal %s on dead entity %d", d.ID, tgt.ID)
	}
	p := s.statusParams()
	maxHP := stat(tgt, attr.StatHPMax)
	share, err := d.MaxHPRatio.Apply(maxHP, num.Floor)
	if err != nil {
		return combat.HealResult{}, fmt.Errorf("scene: heal %s: %w", d.ID, err)
	}
	in := combat.HealInput{Caster: caster, Target: tgt.Stats, Scene: s.healScene(tgt), Base: d.Flat + share,
		Coefficient: d.Coef, Missing: maxHP - tgt.Combat.HP, SelfCast: src == tgt, Area: area, At: t.At,
		CasterInPVPCombat: inPVP(src), TargetInPVPCombat: inPVP(tgt)}
	if area {
		in.SourceSeq = s.areaSeq(&p, src, tgt, t.At)
	}
	res, w, err := combat.ResolveHeal(p, in, tgt.Combat.Recovery)
	if err != nil {
		return combat.HealResult{}, fmt.Errorf("scene: heal %s: %w", d.ID, err)
	}
	tgt.Combat.Recovery = w
	tgt.Combat.HP += res.Effective
	s.healed(t, src, tgt, d.ID, &res, marked)
	return res, nil
}

// healed records combat.heal.applied (06_data/03 §4) and the event stream
// entry.
func (s *Scene) healed(t zone.Tick, src, tgt *entity.Entity, effect string, r *combat.HealResult, marked bool) {
	_ = s.cfg.Telemetry.Emit(telemetry.Event{Name: eventHeal, Class: telemetry.ClassDomain, OccurredUnixMs: int64(t.At),
		ServerTick: t.Seq, TestMarked: marked || s.cfg.TestRange || gmMarked(src) || gmMarked(tgt), Fields: []telemetry.Field{
			telemetry.String("effect_id", effect), telemetry.Int("source_entity", int64(src.ID)),
			telemetry.Int("target_entity", int64(tgt.ID)), telemetry.Int("raw", r.Raw), telemetry.Int("effective", r.Effective),
			telemetry.Int("overheal", r.Overheal), telemetry.Int("budget_clipped", r.BudgetClipped),
			telemetry.String("map_id", s.cfg.MapID)}})
	s.event(t, api.Event{Name: eventHeal, Subject: api.EntityID(tgt.ID), Ref: api.SettleRef{Effect: api.EffectID(effect)}})
	s.lootOnHeal(t, src, tgt, r.Effective)
	s.healThreat(src, tgt, r.Effective)
}

// isRegen: a timed HEAL row healing a share of max HP or MP a tick (归血散,
// 回灵散).
func isRegen(d *cast.EffectDef) bool {
	return d.Kind == kindHeal && d.Interval > 0 && (d.MaxHPRatio > 0 || d.MaxMPRatio > 0)
}

// applyHeal applies HEAL row d: an instant heal settles at once, a timed
// heal by share of a maximum goes into tgt's container as a regen
// instance whose ticks the effect phase lands.
func (s *Scene) applyHeal(t zone.Tick, fr *frame, src, tgt *entity.Entity, d *cast.EffectDef, inst entity.Effect, marked bool) error {
	return s.applyHealFrom(t, fr, src, tgt, d, inst, marked, 0)
}

// applyHealFrom is applyHeal with the realm multiplier of the item the
// heal comes from (0: none, the holder's own).
func (s *Scene) applyHealFrom(t zone.Tick, fr *frame, src, tgt *entity.Entity, d *cast.EffectDef, inst entity.Effect, marked bool,
	item num.RealmRadicand) error {
	switch {
	case d.Interval == 0:
		_, err := s.heal(t, fr, src, tgt, d, false)
		return err
	case !isRegen(d):
		return fmt.Errorf("scene: effect %s: %w", d.ID, errTimedHeal)
	}
	rg, err := s.regenOf(tgt, d, item)
	if err != nil {
		return err
	}
	inst.Regen = rg
	if _, _, err := s.addInstance(tgt, inst); err != nil {
		return err
	}
	s.emitApplied(t, src, tgt, d.ID, d.Status, d.Duration, 0, 1, marked)
	return nil
}

// regenOf fixes a timed heal's whole amount when applied (ISS-266 step 1):
// max × ratio × floor(duration ÷ interval) × min(1, r_item ÷ r_holder) ×
// (1 + POTION_BONUS). item is the used item's realm multiplier (P2-A16);
// 0 counts as the holder's own (factor 1).
func (s *Scene) regenOf(tgt *entity.Entity, d *cast.EffectDef, item num.RealmRadicand) (entity.Regen, error) {
	holder := s.holderRealm(tgt)
	if item == 0 {
		item = holder
	}
	mp := d.MaxHPRatio == 0
	maxV, ratio := stat(tgt, attr.StatHPMax), d.MaxHPRatio
	if mp {
		maxV, ratio = stat(tgt, attr.StatMPMax), d.MaxMPRatio
	}
	ticks := int(d.Duration / d.Interval)
	bonus := num.BPS(min(max(stat(tgt, attr.StatPotionBonus), 0), num.BPSScale))
	total, err := combat.PotionTotal(combat.PotionDose{Max: maxV, Ratio: ratio, Ticks: ticks, ItemRealm: item, HolderRealm: holder, Bonus: bonus})
	if err != nil {
		return entity.Regen{}, fmt.Errorf("scene: timed heal %s: %w", d.ID, err)
	}
	return entity.Regen{On: true, MP: mp, Total: total, Ticks: ticks}, nil
}

// regenTick lands tick k of a timed heal on e (ISS-266 steps 2–3): its
// exact share, clipped to the missing amount; an HP tick then spends the
// five-second budget, an MP tick does not.
func (s *Scene) regenTick(t zone.Tick, e *entity.Entity, x *entity.Effect, k int) {
	if !e.Alive {
		return
	}
	tick, err := combat.PotionTickAt(x.Regen.Total, k, x.Regen.Ticks)
	if err != nil {
		s.fight.errs++
		return
	}
	if x.Regen.MP {
		if g, err := combat.PotionGrant(tick, e.Combat.MP, max(stat(e, attr.StatMPMax), e.Combat.MP)); err == nil {
			e.Combat.MP += g
		}
		return
	}
	maxHP := max(stat(e, attr.StatHPMax), e.Combat.HP)
	g, err := combat.PotionGrant(tick, e.Combat.HP, maxHP)
	if err != nil {
		s.fight.errs++
		return
	}
	granted, clipped, w, err := combat.SpendRecovery(s.statusParams(), combat.RecoveryInput{Scene: s.healScene(e),
		TargetInPVPCombat: inPVP(e), MaxHP: maxHP, Amount: g, At: t.At}, e.Combat.Recovery)
	if err != nil {
		s.fight.errs++
		return
	}
	e.Combat.Recovery = w
	e.Combat.HP += granted
	src := e
	if a, ok := s.ents.Get(x.Source); ok {
		src = a
	}
	res := combat.HealResult{Raw: tick, Effective: granted, Overheal: tick - g, BudgetClipped: clipped}
	s.healed(t, src, e, x.Effect, &res, false)
}

// lifesteal heals attacker e from a hit that took hp HP from its target
// (§6.3): basic attacks use BASIC_LIFESTEAL; skill lifesteal needs a skill
// whose row sets lifesteal_authorized (ISS-272③); monster skills and
// monster basic attacks draw none; derived settlements draw none; the
// shield-absorbed part never counts.
func (s *Scene) lifesteal(t zone.Tick, e, tgt *entity.Entity, c *skill.Contract, hp int64, seq uint64, marked bool) {
	basic := c.Route == skill.RouteBasic
	rate := attr.StatSkillLifesteal
	if basic {
		rate = attr.StatBasicLifesteal
	}
	if e.Kind == entity.Monster || hp <= 0 || !e.Alive || stat(e, rate) <= 0 {
		return
	}
	ord := 0
	if seq != 1 {
		ord = 1
	}
	res, w, err := combat.ResolveLifesteal(s.statusParams(), combat.LifestealInput{Attacker: e.Stats,
		Scene: s.combatScene(e, tgt), HPLoss: hp, Basic: basic, Authorised: c.LifestealAuthorized, Excluded: s.fight.trigDepth > 0, TargetOrdinal: ord,
		Missing: stat(e, attr.StatHPMax) - e.Combat.HP, AttackerInPVP: inPVP(e), At: t.At}, e.Combat.Recovery)
	if err != nil {
		s.fight.errs++
		return
	}
	e.Combat.Recovery = w
	e.Combat.HP += res.Effective
	if res.Raw > 0 {
		s.healed(t, e, e, "", &res, marked)
	}
}

// ApplyEffect applies effects row effect from src to tgt outside a cast
// (the item use of P2-A16, the test range).
func (s *Scene) ApplyEffect(t zone.Tick, src, tgt *entity.Entity, effect string) error {
	s.begin(t)
	d, ok := s.cfg.Skills.Book().Effect(effect)
	if !ok {
		return fmt.Errorf("%w: effect %s", errNoRow, effect)
	}
	return s.applyEffect(t, src, tgt, d, nil, 0)
}

// applyItemEffect applies effects row effect of a used item on e (its own
// source), a timed heal scaled by the item's realm multiplier item.
func (s *Scene) applyItemEffect(t zone.Tick, e *entity.Entity, effect string, item num.RealmRadicand) error {
	d, ok := s.cfg.Skills.Book().Effect(effect)
	if !ok {
		return fmt.Errorf("%w: effect %s", errNoRow, effect)
	}
	if d.Kind != kindHeal {
		return s.applyEffect(t, e, e, d, nil, 0)
	}
	inst := entity.Effect{Effect: d.ID, Status: d.Status, Source: e.ID, Stacks: 1, AppliedAt: t.At, Interval: d.Interval}
	if d.Duration > 0 {
		inst.ExpiresAt = t.At + d.Duration
	}
	return s.applyHealFrom(t, nil, e, e, d, inst, false, item)
}

// EndEffect ends holder's instances of effect from source (0: any) with
// reason, the remaining ticks of a timed heal included (an interrupted
// potion, P2-A16), and reports whether one was there.
func (s *Scene) EndEffect(t zone.Tick, holder *entity.Entity, effect string, source entity.ID, reason api.EndReason) bool {
	s.begin(t)
	return s.removeWhere(t, holder, func(x *entity.Effect) bool {
		return x.Effect == effect && (source == 0 || x.Source == source)
	}, reason)
}
