package scene

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Effect container codes (06_data/04 §5.6, §5.8; architecture §6).
const (
	eventEffectApplied = "combat.effect.applied"
	// tagSuperArmor and tagInCombat are kernel tags; a status category or
	// status ID is a tag too.
	tagSuperArmor = "SUPER_ARMOR"
	tagInCombat   = "IN_COMBAT"
	// conditionTargetHas prefixes the condition tag that holds while the
	// target carries a status (TARGET_HAS_FLAW; rule A4).
	conditionTargetHas = "TARGET_HAS_"

	kindDamage = "DAMAGE"
	kindShield = "SHIELD"
	kindHeal   = "HEAL"
)

func upper(s string) string { return strings.ToUpper(s) }

// statusDef is the dictionary row of a status.
func (s *Scene) statusDef(id string) (combat.StatusDef, bool) {
	if s.cfg.Skills == nil || id == "" {
		return combat.StatusDef{}, false
	}
	d, err := combat.LookupStatus(s.cfg.Skills.Book().Combat(), id)
	return d, err == nil
}

func isControl(c combat.StatusCategory) bool {
	switch c {
	case combat.CategoryHardCC, combat.CategoryRoot, combat.CategoryKnockback, combat.CategoryBehaviorLimit:
		return true
	}
	return false
}

// isZone: a timed damage or heal effect without a status is a ground area
// at the cast's area (qmj_q2_field, bcd_h1_field; zones.go); a timed heal
// by share of a maximum is a potion's regen instead.
func isZone(d *cast.EffectDef) bool {
	return d.Interval > 0 && d.Status == "" && (d.Kind == kindDamage || d.Kind == kindHeal && !isRegen(d))
}

// onTarget says where the generic behaviour puts an applied effect: on
// each hit target (damage over time with a status, marks, controls, 禁疗,
// handler effects without a status) or on the caster at the commit
// (shields, super armour, buffs, school resources: the same placement the
// timeline binding uses).
func (s *Scene) onTarget(d *cast.EffectDef) bool {
	switch {
	case isZone(d) || d.Kind == kindShield || d.Handler == cast.HandlerPhantoms:
		return false
	case d.Kind == kindDamage:
		return true
	case d.Status == "":
		return d.Handler != ""
	}
	sd, _ := s.statusDef(d.Status)
	return sd.Category == combat.CategoryMark || sd.Category == combat.CategoryDOT || sd.Category == combat.CategoryStatDebuff || sd.Category == combat.CategoryAntiHeal ||
		isControl(sd.Category)
}

// handlerOf is the registered handler of an effect, nil for the generic
// handling.
func (s *Scene) handlerOf(d *cast.EffectDef) api.EffectHandler {
	if d.Handler == "" || s.cfg.Behaviors == nil {
		return nil
	}
	h, _ := s.cfg.Behaviors.Effect(api.HandlerID(d.Handler))
	return h
}

// generic reports an effect the generic behaviour applies: a registered
// handler, or a kind the kernel handles by itself. Unregistered handler
// keys are mechanics the configuration check reports (F02 registers them).
// A handler declaring its rows read only (api.ReadOnlyRow) is the skill
// module's to read: the generic behaviour does not apply its rows.
func (s *Scene) generic(d *cast.EffectDef) bool {
	if d.Handler == cast.HandlerPhantoms {
		return true
	}
	if d.Handler != "" {
		h := s.handlerOf(d)
		if ro, ok := h.(api.ReadOnlyRow); ok && ro.ReadOnlyRow() {
			return false
		}
		return h != nil
	}
	return d.Kind == kindShield || d.Kind == kindDamage || d.Status != "" || isZone(d)
}

// commitEffects applies a cast's caster-side effects and spawns its ground
// areas at the commit point (generic behaviour; P1-A17, P2-A04): a damage
// or heal area row spawns its area on the cast's warning shape; when the
// cast spawns one, its rows whose status ends by LEAVE_AREA (wly_f1_slow,
// e02_slow) become slow areas on the same shape instead of landing on the
// caster.
func (s *Scene) commitEffects(t zone.Tick, e *entity.Entity, fr *frame) {
	if fr.entry == nil {
		return
	}
	if cast.AimsAlly(fr.cast.Contract.TargetRule) {
		s.allyEffects(t, e, fr)
		return
	}
	area := s.spawnsArea(fr)
	for _, id := range fr.entry.Effects {
		d, _ := s.cfg.Skills.Book().Effect(id)
		switch {
		case !s.generic(d):
		case area && (isZone(d) || s.isAura(d)) && d.Handler == "":
			if _, err := s.spawnZone(t, e, d, "", shapeOfWarning(fr.cast.Warning), fr, fr.nextSeq()); err != nil {
				s.fight.errs++
			}
		case s.onTarget(d) || isZone(d):
		default:
			s.tryApply(t, e, e, d, fr, 0)
		}
	}
}

// allyEffects applies an ally-target cast's effects to its resolved target
// (the caster for ALLY_OR_SELF aimed at itself or at 0; ISS-352): the
// heals, shields and buffs the generic placement would put on the caster
// and the target-side rows alike, an instant heal row (bcd_a2_heal) too.
// Such a cast hits no one, so nothing
// lands through a hit; a target gone or dead by the commit gets nothing.
func (s *Scene) allyEffects(t zone.Tick, e *entity.Entity, fr *frame) {
	tgt, ok := s.ents.Get(fr.cast.Target)
	if !ok || !tgt.Alive {
		return
	}
	for _, id := range fr.entry.Effects {
		if d, _ := s.cfg.Skills.Book().Effect(id); (s.generic(d) || d.Kind == kindHeal) && !isZone(d) {
			s.tryApply(t, e, tgt, d, fr, 0)
		}
	}
}

// spawnsArea reports a cast with a warning shape whose rows spawn a damage
// or heal area.
func (s *Scene) spawnsArea(fr *frame) bool {
	if fr.cast.Warning == nil {
		return false
	}
	for _, id := range fr.entry.Effects {
		if d, ok := s.cfg.Skills.Book().Effect(id); ok && isZone(d) && d.Handler == "" {
			return true
		}
	}
	return false
}

// targetEffects applies a cast's target-side effects to tgt after its hit
// seq (generic settlement).
func (s *Scene) targetEffects(t zone.Tick, e, tgt *entity.Entity, fr *frame, seq uint64) {
	for _, id := range fr.entry.Effects {
		d, _ := s.cfg.Skills.Book().Effect(id)
		if s.generic(d) && s.onTarget(d) {
			s.tryApply(t, e, tgt, d, fr, seq)
		}
	}
}

// tryApply applies an effect for the generic behaviour; what the kernel
// cannot apply yet is counted, not fatal.
func (s *Scene) tryApply(t zone.Tick, src, tgt *entity.Entity, d *cast.EffectDef, fr *frame, seq uint64) {
	if err := s.applyEffect(t, src, tgt, d, fr, seq); err != nil {
		s.fight.errs++
	}
}

// applyEffect applies one effects row from src to tgt: a registered
// handler gets an instance and its OnApply; otherwise the kernel handles
// the kind (shield through ResolveShield, damage over time with a locked
// snapshot, a direct damage hit, a status stacked by its dictionary rule).
// seq is the hit sequence of the hit that applied it (0: a fresh one).
func (s *Scene) applyEffect(t zone.Tick, src, tgt *entity.Entity, d *cast.EffectDef, fr *frame, seq uint64) error {
	if !tgt.Alive {
		return fmt.Errorf("scene: effect %s on dead entity %d", d.ID, tgt.ID)
	}
	if tgt.Returning() && src != tgt { // nothing from outside lands on a monster walking home (10 §4)
		return nil
	}
	if d.Handler == cast.HandlerNormalCleanse { // a kernel primitive (cleanse.go)
		return s.cleanse(t, tgt, d)
	}
	if d.Handler == cast.HandlerPhantoms { // a kernel primitive (phantom.go)
		return s.spawnPhantoms(t, src, d, fr)
	}
	switch {
	case seq != 0:
	case fr != nil:
		seq = fr.nextSeq()
	default:
		seq = s.derivedSeq()
	}
	root, skill, marked := s.rootOf(fr)
	inst := entity.Effect{Effect: d.ID, Status: d.Status, Source: src.ID, Skill: skill, Stacks: 1, Value: magnitude(d), AppliedAt: t.At,
		Interval: d.Interval, Root: root, Seq: seq, Depth: uint8(s.fight.trigDepth)}
	if d.Duration > 0 {
		inst.ExpiresAt = t.At + d.Duration
	}
	inst.SelfScaled = s.selfScaled(src, tgt, d)
	if d.Kind == kindDamage && d.Interval > 0 {
		return s.applyDot(t, src, tgt, d, inst, marked)
	}
	if h := s.handlerOf(d); h != nil {
		inst.Handler = d.Handler
		return s.applyHandler(t, src, tgt, d, h, inst, fr, marked)
	}
	switch {
	case d.Kind == kindShield:
		res, err := s.resolveShield(t, fr, src, tgt, d)
		if err == nil {
			s.emitApplied(t, src, tgt, d.ID, d.Status, d.Duration, 0, int(min(res.Effective, 1)), marked)
		}
		return err
	case d.Kind == kindHeal:
		return s.applyHeal(t, fr, src, tgt, d, inst, marked)
	case d.Kind == kindDamage:
		c := s.effectContract(fr, d)
		s.strike(t, src, tgt, &c, api.SettleRef{Effect: api.EffectID(d.ID)}, nil, root, seq, marked, !d.CanCrit)
		return nil
	case d.Status == "":
		return nil
	}
	if sd, ok := s.statusDef(d.Status); ok && isControl(sd.Category) {
		return s.applyControl(t, src, tgt, sd, inst, d.Duration, marked) // control.go (P2-A02)
	}
	before, after, err := s.addInstance(tgt, inst)
	if err != nil {
		return err
	}
	if !s.justHeld(tgt) { // held: reported when it takes over (held.go)
		s.emitApplied(t, src, tgt, d.ID, d.Status, d.Duration, before, after, marked)
	}
	return nil
}

// applyDot lands DAMAGE row d with ticks on tgt as a damage over time
// with src's snapshot locked now, stacked by its status (rule D1: its
// ticks go through the pipeline). A row with a handler is a node passive
// whose trigger part lives on its holder's mounted instance (毒经炼气
// applies its own row): what lands on tgt is still the plain damage over
// time, and the row's flat_value is the handler's quantity (ISS-101 ③,
// the layer cap), never flat damage.
func (s *Scene) applyDot(t zone.Tick, src, tgt *entity.Entity, d *cast.EffectDef, inst entity.Effect, marked bool) error {
	flat := d.Flat
	if d.Handler != "" {
		flat = 0
	}
	inst.Periodic = true
	inst.Dot = combat.NewDot(strconv.FormatUint(uint64(src.ID), 10), d.Status, src.Stats, d.Coef, flat, t.At, d.Duration, d.Interval)
	before, after, err := s.addInstance(tgt, inst)
	if err != nil {
		return err
	}
	if !s.justHeld(tgt) {
		s.emitApplied(t, src, tgt, d.ID, d.Status, d.Duration, before, after, marked)
	}
	return nil
}

// applyHandler puts a handler effect's instance in the container and runs
// its OnApply; an instant handler effect (no duration, no ticks) runs
// OnApply and is not kept.
func (s *Scene) applyHandler(t zone.Tick, src, tgt *entity.Entity, d *cast.EffectDef, h api.EffectHandler,
	inst entity.Effect, fr *frame, marked bool) error {
	before, after := 0, 1
	instant := d.Duration == 0 && d.Interval == 0
	if !instant {
		var err error
		if before, after, err = s.addInstance(tgt, inst); err != nil {
			return err
		}
	}
	s.emitApplied(t, src, tgt, d.ID, d.Status, d.Duration, before, after, marked)
	ctx := s.acquire(t, tgt, fr)
	err := callApply(h, ctx, s.apiInstance(tgt, &inst))
	s.release()
	if err != nil {
		s.failed("OnApply", d.Handler, tgt.ID, err)
	}
	return nil
}

// rootOf is the root event, skill and test mark of the frame (zero
// without one).
func (s *Scene) rootOf(fr *frame) (uint64, api.SkillID, bool) {
	if fr == nil { // a hit hook's or a ticking effect's settlement: its root (P2-A05)
		return s.fight.chain.root, "", s.fight.chain.marked
	}
	return fr.cast.Root, fr.cast.Skill, fr.cast.TestMarked
}

// addInstance puts inst in holder's status container, stacked by its
// status's dictionary rule (status.Container.Add, 05 §7.0.1), and returns
// the layers of that status from that source before and after.
func (s *Scene) addInstance(holder *entity.Entity, inst entity.Effect) (before, after int, err error) {
	s.fight.effectSeq++
	inst.Created = s.fight.effectSeq
	before, after, err = holder.Combat.Add(s.statusParams(), inst, &s.fight.stack)
	if err != nil {
		return 0, 0, fmt.Errorf("scene: %w", err)
	}
	s.effectsChanged(holder)
	s.channelOnStatus(s.now(), holder, inst.Status)
	return before, after, nil
}

// statusParams is the combat parameters holding the status dictionary
// (zero without a skill book: every status is then unknown).
func (s *Scene) statusParams() combat.Params {
	if s.cfg.Skills == nil {
		return combat.Params{}
	}
	return s.cfg.Skills.Book().Combat()
}

// apiInstance is the content view of an instance on holder.
func (s *Scene) apiInstance(holder *entity.Entity, x *entity.Effect) api.EffectInstance {
	return api.EffectInstance{Effect: api.EffectID(x.Effect), Status: api.StatusID(x.Status), Holder: api.EntityID(holder.ID),
		Source: api.EntityID(x.Source), SourceSkill: x.Skill, Stacks: x.Stacks, AppliedAt: x.AppliedAt, ExpiresAt: x.ExpiresAt}
}

// resolveShield grants d's shield from src to tgt through
// combat.ResolveShield (§6.2: single-shield cap, same kind keeps the
// higher, total capacity).
func (s *Scene) resolveShield(t zone.Tick, fr *frame, src, tgt *entity.Entity, d *cast.EffectDef) (combat.ShieldResult, error) {
	var exp = t.At + d.Duration
	if d.Duration == 0 {
		exp = 0
	}
	in := combat.ShieldInput{Caster: src.Stats, Target: tgt.Stats, Scene: s.combatScene(src, tgt), Coefficient: d.Coef,
		Flat: d.Flat, MaxHPRatio: d.MaxHPRatio, Kind: d.ID, ID: d.ID + "#" + strconv.FormatUint(uint64(src.ID), 10),
		ExpiresAt: exp, SelfCast: src == tgt, CasterInPVPCombat: src.Combat.State.Active && src.Combat.State.PVP}
	res, st, err := combat.ResolveShield(s.cfg.Skills.Book().Combat(), in, combat.TargetState{HP: tgt.Combat.HP, Shields: tgt.Combat.Shields})
	if err != nil {
		return combat.ShieldResult{}, fmt.Errorf("scene: shield %s: %w", d.ID, err)
	}
	tgt.Combat.Shields = append(tgt.Combat.Shields[:0], st.Shields...)
	s.logShield(t, fr, src, tgt, d.ID, &in, &res)
	return res, nil
}

// emitApplied records combat.effect.applied and the event stream entry.
func (s *Scene) emitApplied(t zone.Tick, src, tgt *entity.Entity, effect, status string, dur num.Millis, before, after int, marked bool) {
	s.emitAppliedFrom(t, src.ID, tgt, effect, status, dur, before, after, marked || src.Profile.TestAccount)
}

// emitAppliedFrom is emitApplied by source entity ID (a held instance
// taking over: its source may have left the map).
func (s *Scene) emitAppliedFrom(t zone.Tick, src entity.ID, tgt *entity.Entity, effect, status string, dur num.Millis, before, after int, marked bool) {
	_ = s.cfg.Telemetry.Emit(telemetry.Event{Name: eventEffectApplied, Class: telemetry.ClassDomain, OccurredUnixMs: int64(t.At),
		ServerTick: t.Seq, TestMarked: marked || s.cfg.TestRange || tgt.Profile.TestAccount, Fields: []telemetry.Field{
			telemetry.String("effect_id", effect), telemetry.Int("source", int64(src)), telemetry.Int("target", int64(tgt.ID)),
			telemetry.Int("duration_ms", int64(dur)), telemetry.Int("stack_before", int64(before)), telemetry.Int("stack_after", int64(after))}})
	s.event(t, api.Event{Name: eventEffectApplied, Subject: api.EntityID(tgt.ID), Ref: api.SettleRef{Effect: api.EffectID(effect)},
		Status: api.StatusID(status), Stacks: after})
}

// ApplyStatus puts stacks layers of status on tgt from src for dur (0: no
// expiry), stacked by the dictionary rule: the test range's status tool
// (TR-09) and combattest. Control statuses go through the control
// pipeline with dur as their base duration (P2-A02).
func (s *Scene) ApplyStatus(t zone.Tick, src, tgt *entity.Entity, status string, stacks int, dur num.Millis) error {
	s.begin(t)
	sd, ok := s.statusDef(status)
	if !ok {
		return fmt.Errorf("scene: unknown status %q", status)
	}
	inst := entity.Effect{Effect: status, Status: status, Source: src.ID, Stacks: max(stacks, 1), AppliedAt: t.At}
	if isControl(sd.Category) {
		return s.applyControl(t, src, tgt, sd, inst, dur, true)
	}
	if dur > 0 {
		inst.ExpiresAt = t.At + dur
	}
	before, after, err := s.addInstance(tgt, inst)
	if err != nil {
		return err
	}
	if !s.justHeld(tgt) {
		s.emitApplied(t, src, tgt, status, status, dur, before, after, true)
	}
	return nil
}

// event hands one entry to the combat event stream.
func (s *Scene) event(t zone.Tick, ev api.Event) {
	if s.cfg.Events != nil {
		s.cfg.Events(t.At, ev)
	}
}

// HasTag reports a kernel tag on e: IN_COMBAT, or a status category
// (SUPER_ARMOR, MARK, ...) or status ID e carries.
func (s *Scene) HasTag(e *entity.Entity, tag string) bool {
	if tag == tagInCombat {
		return s.InCombat(e)
	}
	for i := range e.Combat.Effects {
		st := e.Combat.Effects[i].Status
		if st == "" {
			continue
		}
		if st == tag {
			return true
		}
		if d, ok := s.statusDef(st); ok && string(d.Category) == tag {
			return true
		}
	}
	return false
}

// removeStatus removes every instance of status from e (any source; only
// from when non-zero) and reports whether one was there; handlers get
// OnExpire with reason.
func (s *Scene) removeStatus(t zone.Tick, e *entity.Entity, status string, from entity.ID, reason api.EndReason) bool {
	return s.removeWhere(t, e, func(x *entity.Effect) bool {
		return x.Status == status && (from == 0 || x.Source == from)
	}, reason)
}

// leftCombat ends the statuses whose end_rules hold OUT_OF_COMBAT (the
// school resources, 05 §7.0.1) when player e's combat session just ended
// (P1-A17 follow-up ③): every one e holds and every one e put on another
// entity (破绽 on its targets), in entity then container order; handler
// instances get OnExpire OUT_OF_COMBAT.
func (s *Scene) leftCombat(t zone.Tick, e *entity.Entity) {
	e.ForgetHitCounts(0) // the holder's hit counts end with its combat (S06 HitCount)
	p := s.statusParams()
	for _, h := range s.ents.All() {
		from := e.ID
		if h == e {
			from = 0
		}
		s.ended(t, h, h.Combat.EndBy(p, combat.EndOutOfCombat, from, s.fight.ended[:0]), api.EndOutOfCombat)
	}
}

// ended finishes instances an event took out of e's container: the
// attribute sources are rebuilt and handler instances get OnExpire with
// reason. ended may be s.fight.ended; it is copied before any hook runs.
func (s *Scene) ended(t zone.Tick, e *entity.Entity, ended []entity.Effect, reason api.EndReason) {
	s.fight.ended = ended[:0]
	if len(ended) == 0 {
		return
	}
	for i := range ended {
		s.noteRemoved(e, &ended[i], reason)
	}
	s.effectsChanged(e)
	s.emitPromoted(t, e)
	var hs []entity.Effect
	for i := range ended {
		if ended[i].Handler != "" {
			hs = append(hs, ended[i])
		}
	}
	for i := range hs {
		s.handlerEnd(t, e, &hs[i], reason)
	}
}

// forgetTarget drops every hit count kept on target (it died or left the
// map; S06 HitCount).
func (s *Scene) forgetTarget(target entity.ID) {
	for _, h := range s.ents.All() {
		h.ForgetHitCounts(target)
	}
}

// removeWhere removes e's instances matching pred and reports whether one
// was there; handler instances get OnExpire with reason.
func (s *Scene) removeWhere(t zone.Tick, e *entity.Entity, pred func(*entity.Effect) bool, reason api.EndReason) bool {
	var ended []entity.Effect
	kept := e.Combat.Effects[:0]
	for i := range e.Combat.Effects {
		x := e.Combat.Effects[i]
		if pred(&x) {
			s.noteRemoved(e, &x, reason)
			if x.Handler != "" {
				ended = append(ended, x)
			}
			continue
		}
		kept = append(kept, x)
	}
	gone := len(kept) != len(e.Combat.Effects)
	clear(e.Combat.Effects[len(kept):])
	e.Combat.Effects = kept
	if e.Combat.Unhold(pred) { // held sources go too; the next one takes over (ISS-273②)
		gone = true
	}
	if gone {
		s.effectsChanged(e)
		s.emitPromoted(t, e)
	}
	for i := range ended {
		s.handlerEnd(t, e, &ended[i], reason)
	}
	return gone
}

// handlerEnd runs a handler instance's OnExpire. With DEATH or MAP_CHANGE
// it only cleans up: settling calls are refused meanwhile (ISS-271③).
func (s *Scene) handlerEnd(t zone.Tick, e *entity.Entity, x *entity.Effect, reason api.EndReason) {
	if s.cfg.Behaviors == nil {
		return
	}
	h, ok := s.cfg.Behaviors.Effect(api.HandlerID(x.Handler))
	if !ok {
		return
	}
	cleanup := reason == api.EndDeath || reason == api.EndMapChange
	if cleanup {
		s.fight.cleaning++
	}
	saved := s.periodicChain(x, 0)
	ctx := s.acquire(t, e, nil)
	err := callExpire(h, ctx, s.apiInstance(e, x), reason)
	s.release()
	s.fight.chain = saved
	if cleanup {
		s.fight.cleaning--
	}
	if err != nil {
		s.failed("OnExpire", x.Handler, e.ID, err)
	}
}

func callApply(h api.EffectHandler, ctx api.Context, x api.EffectInstance) (err error) {
	defer recoverHook(&err)
	return h.OnApply(ctx, x)
}

func callTick(h api.EffectHandler, ctx api.Context, x api.EffectInstance, k int) (err error) {
	defer recoverHook(&err)
	return h.OnTick(ctx, x, k)
}

func callExpire(h api.EffectHandler, ctx api.Context, x api.EffectInstance, r api.EndReason) (err error) {
	defer recoverHook(&err)
	return h.OnExpire(ctx, x, r)
}

// effectSources is the attribute provider of e's handler effects (rule
// D3 way 1): the sources their Sources returned when the container last
// changed. It is replaced whole, never adjusted (rule A1).
type effectSources struct{ src []attr.Source }

var effectSourcesKey = attr.ProviderKey{Kind: attr.ProviderEffect, ID: "effects"}

func (effectSources) ProviderKey() attr.ProviderKey { return effectSourcesKey }

func (p effectSources) AppendSources(dst []attr.Source) ([]attr.Source, error) {
	return append(dst, p.src...), nil
}

// effectsChanged rebuilds e's effect source provider from its handler
// instances and its generic slows (genericSource) when their sources changed;
// the panel is then recomputed at the next movement phase (P1-A08 ①).
func (s *Scene) effectsChanged(e *entity.Entity) {
	s.controlLocks(e)
	buf := s.fight.srcBuf[:0]
	for i := range e.Combat.Effects {
		x := &e.Combat.Effects[i]
		if x.Handler == "" {
			buf = s.genericSource(x, buf)
			continue
		}
		if s.cfg.Behaviors == nil {
			continue
		}
		if h, ok := s.cfg.Behaviors.Effect(api.HandlerID(x.Handler)); ok {
			buf = s.handlerStatSource(x, buf)
			buf = h.Sources(s.apiInstance(e, x), buf)
		}
	}
	s.fight.srcBuf = buf
	var cur []attr.Source
	for _, p := range e.Attrs.Providers() {
		if es, ok := p.(effectSources); ok {
			cur = es.src
		}
	}
	if sameSources(cur, buf) {
		return
	}
	if len(buf) == 0 {
		e.Attrs.Drop(effectSourcesKey)
		return
	}
	e.Attrs.Put(effectSources{src: cloneSources(buf)})
}

func sameSources(a, b []attr.Source) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.ID != y.ID || x.Group != y.Group || x.Stat != y.Stat || x.Kind != y.Kind || x.Layer != y.Layer || x.Raw != y.Raw ||
			strings.Join(condStrings(x.Conditions), ",") != strings.Join(condStrings(y.Conditions), ",") {
			return false
		}
	}
	return true
}

func condStrings(c []attr.ConditionTag) []string {
	out := make([]string, len(c))
	for i, x := range c {
		out[i] = string(x)
	}
	return out
}

func cloneSources(src []attr.Source) []attr.Source {
	out := make([]attr.Source, len(src))
	for i, x := range src {
		x.Conditions = append([]attr.ConditionTag(nil), x.Conditions...)
		out[i] = x
	}
	return out
}

func (s *Scene) handlerTick(t zone.Tick, e *entity.Entity, x *entity.Effect, k int) {
	h, ok := s.cfg.Behaviors.Effect(api.HandlerID(x.Handler))
	if !ok {
		return
	}
	saved := s.periodicChain(x, uint64(k))
	ctx := s.acquire(t, e, nil)
	err := callTick(h, ctx, s.apiInstance(e, x), k)
	s.release()
	s.fight.chain = saved
	if err != nil {
		s.failed("OnTick", x.Handler, e.ID, err)
	}
}

// dotTick lands one tick of a damage-over-time instance on e through the
// damage pipeline (combat.DotTick, rule D1).
func (s *Scene) dotTick(t zone.Tick, e *entity.Entity, x *entity.Effect) {
	if s.cfg.Resolver == nil || e.Returning() { // a monster walking home takes no damage (10 §4)
		return
	}
	src := e
	if a, ok := s.ents.Get(x.Source); ok {
		src = a
	}
	share, guard := s.sharing(t, e)
	det, err := s.cfg.Resolver.Tick(resolve.TickInput{EventID: x.Root, HitSeq: x.Seq<<dotSeqBase + uint64(x.Ticked), Dot: &x.Dot,
		Attacker: x.Source, Skill: x.Skill, Target: e, Scene: s.combatScene(src, e), TransferBPS: share})
	if err != nil {
		s.fight.errs++
		return
	}
	s.damaged(t, x.Root, false, &det)
	s.shareOut(t, src, guard, &det, x.Skill, false)
	s.threat(src, e, det.Applied.HPDamage, num.RatioOne) // 10 §4: every effective HP damage (P2-A06)
}

// periodicChain puts the settlements a ticking or ending instance x makes
// (tick k; 0 at its end) under x's root event as non-root events: they
// call no hit hooks (05 §8.1: periodic and derived damage are never root
// events) and roll on hit sequences of their own. It returns the chain to
// restore after the call.
func (s *Scene) periodicChain(x *entity.Effect, k uint64) chainState {
	saved := s.fight.chain
	s.fight.chain = chainState{root: x.Root, base: x.Seq<<dotSeqBase + k, nonRoot: true}
	return saved
}
