package scene

import (
	"errors"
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

// errControlLater: control statuses (hard control, root, knockback,
// behaviour limits) need the control pipeline (combat.ApplyControl with
// diminishing returns and action locks), which no P1 skill uses.
var errControlLater = errors.New("scene: control statuses are not applied before the control pipeline (P2)")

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

// isZone: a damage-over-time effect without a status is a ground zone at
// the cast's area (qmj_q2_field).
func isZone(d *cast.EffectDef) bool { return d.Kind == kindDamage && d.Interval > 0 && d.Status == "" }

// onTarget says where the generic behaviour puts an applied effect: on
// each hit target (damage over time with a status, marks, controls,
// handler effects without a status) or on the caster at the commit
// (shields, super armour, buffs, school resources: the same placement the
// timeline binding uses).
func (s *Scene) onTarget(d *cast.EffectDef) bool {
	switch {
	case isZone(d) || d.Kind == kindShield:
		return false
	case d.Kind == kindDamage:
		return true
	case d.Status == "":
		return d.Handler != ""
	}
	sd, _ := s.statusDef(d.Status)
	return sd.Category == combat.CategoryMark || sd.Category == combat.CategoryDOT || isControl(sd.Category)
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
	if d.Handler != "" {
		h := s.handlerOf(d)
		if ro, ok := h.(api.ReadOnlyRow); ok && ro.ReadOnlyRow() {
			return false
		}
		return h != nil
	}
	return d.Kind == kindShield || d.Kind == kindDamage || d.Status != ""
}

// commitEffects applies a cast's caster-side effects and spawns its ground
// zones at the commit point (generic behaviour; P1-A17).
func (s *Scene) commitEffects(t zone.Tick, e *entity.Entity, fr *frame) {
	if fr.entry == nil {
		return
	}
	for _, id := range fr.entry.Effects {
		d, _ := s.cfg.Skills.Book().Effect(id)
		switch {
		case !s.generic(d) || s.onTarget(d):
		case isZone(d) && d.Handler == "":
			if fr.cast.Warning != nil {
				s.spawnZone(t, e, d, shapeOfWarning(fr.cast.Warning), fr, fr.nextSeq())
			}
		default:
			s.tryApply(t, e, e, d, fr, 0)
		}
	}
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
	if seq == 0 && fr != nil {
		seq = fr.nextSeq()
	}
	root, skill, marked := s.rootOf(fr)
	inst := entity.Effect{Effect: d.ID, Status: d.Status, Source: src.ID, Skill: skill, Stacks: 1, AppliedAt: t.At, Root: root, Seq: seq}
	if d.Duration > 0 {
		inst.ExpiresAt = t.At + d.Duration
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
		return fmt.Errorf("scene: effect %s: %w", d.ID, errors.ErrUnsupported)
	case d.Kind == kindDamage && d.Interval > 0:
		inst.Periodic = true
		inst.Dot = combat.NewDot(strconv.FormatUint(uint64(src.ID), 10), d.Status, src.Stats, d.Coef, d.Flat, t.At, d.Duration, d.Interval)
	case d.Kind == kindDamage:
		c := s.effectContract(fr, d)
		s.strike(t, src, tgt, &c, api.SettleRef{Effect: api.EffectID(d.ID)}, nil, root, seq, marked, !d.CanCrit)
		return nil
	case d.Status == "":
		return nil
	}
	if sd, ok := s.statusDef(d.Status); ok && isControl(sd.Category) {
		return errControlLater
	}
	before, after, err := s.addInstance(tgt, inst)
	if err != nil {
		return err
	}
	s.emitApplied(t, src, tgt, d.ID, d.Status, d.Duration, before, after, marked)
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
	if fr == nil {
		return 0, "", false
	}
	return fr.cast.Root, fr.cast.Skill, fr.cast.TestMarked
}

// addInstance stacks inst on holder by its status's dictionary rule
// (combat.StackStatus, 05 §7.0.1) and returns the layers of that status
// from that source before and after. An instance without a status is
// added as it is.
func (s *Scene) addInstance(holder *entity.Entity, inst entity.Effect) (before, after int, err error) {
	s.fight.effectSeq++
	inst.Created = s.fight.effectSeq
	if inst.Status == "" {
		holder.Combat.Effects = append(holder.Combat.Effects, inst)
		s.effectsChanged(holder)
		return 0, 1, nil
	}
	before = holder.StacksOf(inst.Status, inst.Source)
	cur, idx := s.fight.statusBuf[:0], s.fight.statusIdx[:0]
	for i := range holder.Combat.Effects {
		x := &holder.Combat.Effects[i]
		if x.Status != "" {
			cur, idx = append(cur, activeOf(x)), append(idx, i)
		}
	}
	s.fight.statusBuf, s.fight.statusIdx = cur, idx
	out, err := combat.StackStatus(s.cfg.Skills.Book().Combat(), cur, activeOf(&inst))
	if err != nil {
		return 0, 0, fmt.Errorf("scene: effect %s: %w", inst.Effect, err)
	}
	if len(out) > len(cur) {
		inst.Stacks = out[len(out)-1].Stacks
		holder.Combat.Effects = append(holder.Combat.Effects, inst)
	}
	for k := range cur {
		if out[k] == cur[k] {
			continue
		}
		x := &holder.Combat.Effects[idx[k]]
		old := *x
		inst.Stacks = out[k].Stacks
		*x = inst
		x.Counts = old.Counts // a refreshed instance goes on: its hit counts stay
		if old.Periodic && inst.Periodic {
			// Same-source refresh: the expiry moves, the schedule and the
			// ticks landed stay (05 §8: no extra tick).
			if d, err := combat.RefreshDot(old.Dot, inst.Dot); err == nil {
				x.Dot, x.Ticked, x.Root, x.Seq, x.AppliedAt = d, old.Ticked, old.Root, old.Seq, old.AppliedAt
			}
		}
	}
	s.effectsChanged(holder)
	return before, holder.StacksOf(inst.Status, inst.Source), nil
}

func activeOf(x *entity.Effect) combat.ActiveStatus {
	return combat.ActiveStatus{StatusID: x.Status, Effect: x.Effect, Source: strconv.FormatUint(uint64(x.Source), 10),
		Stacks: max(x.Stacks, 1), ExpiresAt: x.ExpiresAt, CreatedEvent: x.Created}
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
	_ = s.cfg.Telemetry.Emit(telemetry.Event{Name: eventEffectApplied, Class: telemetry.ClassDomain, OccurredUnixMs: int64(t.At),
		ServerTick: t.Seq, TestMarked: marked || s.cfg.TestRange, Fields: []telemetry.Field{
			telemetry.String("effect_id", effect), telemetry.Int("source", int64(src.ID)), telemetry.Int("target", int64(tgt.ID)),
			telemetry.Int("duration_ms", int64(dur)), telemetry.Int("stack_before", int64(before)), telemetry.Int("stack_after", int64(after))}})
	s.event(t, api.Event{Name: eventEffectApplied, Subject: api.EntityID(tgt.ID), Ref: api.SettleRef{Effect: api.EffectID(effect)},
		Status: api.StatusID(status), Stacks: after})
}

// ApplyStatus puts stacks layers of status on tgt from src for dur (0: no
// expiry), stacked by the dictionary rule: the test range's status tool
// (TR-09) and combattest. Control statuses are refused like everywhere in
// P1.
func (s *Scene) ApplyStatus(t zone.Tick, src, tgt *entity.Entity, status string, stacks int, dur num.Millis) error {
	s.begin(t)
	sd, ok := s.statusDef(status)
	if !ok {
		return fmt.Errorf("scene: unknown status %q", status)
	}
	if isControl(sd.Category) {
		return errControlLater
	}
	inst := entity.Effect{Effect: status, Status: status, Source: src.ID, Stacks: max(stacks, 1), AppliedAt: t.At}
	if dur > 0 {
		inst.ExpiresAt = t.At + dur
	}
	before, after, err := s.addInstance(tgt, inst)
	if err != nil {
		return err
	}
	s.emitApplied(t, src, tgt, status, status, dur, before, after, true)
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

// leftCombat ends the school resources of player e whose combat session
// just ended (P1-A17 follow-up ③; status end_rules OUT_OF_COMBAT): every
// SCHOOL_RESOURCE instance e holds and every one e put on another entity
// (破绽 on its targets), in entity then container order; handler
// instances get OnExpire OUT_OF_COMBAT.
func (s *Scene) leftCombat(t zone.Tick, e *entity.Entity) {
	e.ForgetHitCounts(0) // the holder's hit counts end with its combat (S06 HitCount)
	for _, h := range s.ents.All() {
		s.removeWhere(t, h, func(x *entity.Effect) bool {
			if x.Status == "" || (h != e && x.Source != e.ID) {
				return false
			}
			d, ok := s.statusDef(x.Status)
			return ok && d.Category == combat.CategorySchoolResource
		}, api.EndOutOfCombat)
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
	if gone {
		s.effectsChanged(e)
	}
	for i := range ended {
		s.handlerEnd(t, e, &ended[i], reason)
	}
	return gone
}

// handlerEnd runs a handler instance's OnExpire.
func (s *Scene) handlerEnd(t zone.Tick, e *entity.Entity, x *entity.Effect, reason api.EndReason) {
	h, ok := s.cfg.Behaviors.Effect(api.HandlerID(x.Handler))
	if !ok {
		return
	}
	ctx := s.acquire(t, e, nil)
	err := callExpire(h, ctx, s.apiInstance(e, x), reason)
	s.release()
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
// instances when their sources changed; the panel is then recomputed at
// the next movement phase (P1-A08 ①).
func (s *Scene) effectsChanged(e *entity.Entity) {
	if s.cfg.Behaviors == nil {
		return
	}
	buf := s.fight.srcBuf[:0]
	for i := range e.Combat.Effects {
		x := &e.Combat.Effects[i]
		if x.Handler == "" {
			continue
		}
		if h, ok := s.cfg.Behaviors.Effect(api.HandlerID(x.Handler)); ok {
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

// effectTicks is the effect phase's container work: damage over time
// lands every tick due by now (05 §8: the first one interval after
// application, floor(duration ÷ interval) in all), handler effects tick,
// expired instances and shields end, ground zones tick.
func (s *Scene) effectTicks(t zone.Tick) {
	for _, e := range s.ents.All() {
		if len(e.Combat.Shields) > 0 {
			st := combat.ExpireShields(combat.TargetState{HP: e.Combat.HP, Shields: e.Combat.Shields}, t.At)
			e.Combat.Shields = st.Shields
		}
		if len(e.Combat.Effects) > 0 && e.Alive {
			s.entityEffects(t, e)
		}
	}
	s.zoneTicks(t)
}

// due is a handler tick or end deferred until the container is compacted.
type due struct {
	x    entity.Effect
	tick int
}

func (s *Scene) entityEffects(t zone.Tick, e *entity.Entity) {
	var ticks, ended []due
	kept := e.Combat.Effects[:0]
	changed := false
	for i := range e.Combat.Effects {
		x := e.Combat.Effects[i]
		if x.Periodic {
			for e.Alive && x.Ticked < x.Dot.TicksUntil(t.At) {
				x.Ticked++
				s.dotTick(t, e, &x)
			}
			if x.Ticked < x.Dot.TotalTicks() && e.Alive {
				kept = append(kept, x)
			} else {
				changed = true
			}
			continue
		}
		if x.Handler != "" {
			for k := s.handlerTicksDue(&x, t); x.Ticked < k; {
				x.Ticked++
				ticks = append(ticks, due{x, int(x.Ticked)})
			}
		}
		if x.ExpiresAt > 0 && x.ExpiresAt <= t.At {
			changed = true
			if x.Handler != "" {
				ended = append(ended, due{x: x})
			}
			continue
		}
		kept = append(kept, x)
	}
	clear(e.Combat.Effects[len(kept):])
	e.Combat.Effects = kept
	if changed {
		s.effectsChanged(e)
	}
	for i := range ticks {
		s.handlerTick(t, e, &ticks[i].x, ticks[i].tick)
	}
	for i := range ended {
		s.handlerEnd(t, e, &ended[i].x, api.EndExpire)
	}
}

// handlerTicksDue is how many ticks a timed handler effect has due by now.
func (s *Scene) handlerTicksDue(x *entity.Effect, t zone.Tick) int64 {
	d, ok := s.cfg.Skills.Book().Effect(x.Effect)
	if !ok || d.Interval <= 0 {
		return 0
	}
	end := t.At
	if x.ExpiresAt > 0 {
		end = min(end, x.ExpiresAt)
	}
	return int64(end-x.AppliedAt) / int64(d.Interval)
}

func (s *Scene) handlerTick(t zone.Tick, e *entity.Entity, x *entity.Effect, k int) {
	h, ok := s.cfg.Behaviors.Effect(api.HandlerID(x.Handler))
	if !ok {
		return
	}
	ctx := s.acquire(t, e, nil)
	err := callTick(h, ctx, s.apiInstance(e, x), k)
	s.release()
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
	det, err := s.cfg.Resolver.Tick(resolve.TickInput{EventID: x.Root, HitSeq: x.Seq<<dotSeqBase + uint64(x.Ticked), Dot: &x.Dot,
		Attacker: x.Source, Skill: x.Skill, Target: e, Scene: s.combatScene(src, e)})
	if err != nil {
		s.fight.errs++
		return
	}
	s.damaged(t, x.Root, false, &det)
}
