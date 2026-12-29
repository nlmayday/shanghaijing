package scene

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/hit"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// kctx is the kernel's api.Context (P1-S06, P1-A17): one per hook call,
// taken from the scene's stack. It hands content only api types; every
// action goes through the same kernel paths the generic behaviour uses
// (the damage pipeline, ResolveShield, the effect container, the
// movement checks).
type kctx struct {
	s    *Scene
	t    zone.Tick
	self *entity.Entity
	fr   *frame // the cast of a skill hook; nil for effect handlers outside one
}

var _ api.Context = (*kctx)(nil)

// Errors a module gets back from the kernel.
var (
	errNoEntity  = errors.New("scene: no such living entity")
	errNoRow     = errors.New("scene: unknown configuration row")
	errNoCast    = errors.New("scene: no cast in progress")
	errNotHostle = errors.New("scene: target is not hostile")
)

// settling refuses a settling call inside an OnExpire(DEATH / MAP_CHANGE)
// (ISS-271③).
func (c *kctx) settling() error {
	if c.s.fight.cleaning > 0 {
		return api.ErrCleanupOnly
	}
	return nil
}

func vec(p geom.Pt) api.Vec2 { return api.Vec2{X: num.Millimetres(p.X), Y: num.Millimetres(p.Y)} }

func (c *kctx) Now() num.Millis    { return c.t.At }
func (c *kctx) Self() api.EntityID { return api.EntityID(c.self.ID) }

func (c *kctx) ent(id api.EntityID) (*entity.Entity, bool) { return c.s.ents.Get(entity.ID(id)) }

func (c *kctx) living(id api.EntityID) (*entity.Entity, error) {
	e, ok := c.ent(id)
	if !ok || !e.Alive {
		return nil, fmt.Errorf("%w: %d", errNoEntity, id)
	}
	return e, nil
}

func (c *kctx) Position(id api.EntityID) (api.Vec2, bool) {
	e, ok := c.ent(id)
	if !ok {
		return api.Vec2{}, false
	}
	return vec(e.Move.Pos()), true
}

func (c *kctx) Alive(id api.EntityID) bool {
	e, ok := c.ent(id)
	return ok && e.Alive
}

func (c *kctx) Stacks(id api.EntityID, s api.StatusID) int {
	e, ok := c.ent(id)
	if !ok {
		return 0
	}
	return e.StacksOf(string(s), 0)
}

func (c *kctx) HasTag(id api.EntityID, t api.Tag) bool {
	e, ok := c.ent(id)
	return ok && c.s.HasTag(e, string(t))
}

func (c *kctx) Skill(id api.SkillID) (api.SkillDef, bool) {
	if c.s.cfg.Skills == nil {
		return api.SkillDef{}, false
	}
	en, ok := c.s.cfg.Skills.Book().Entry(id)
	if !ok {
		return api.SkillDef{}, false
	}
	k := en.Contract
	d := api.SkillDef{ID: id, Behavior: api.BehaviorID(en.Behavior), CastType: k.CastType, TargetRule: k.TargetRule, Range: k.Range,
		Shape:      api.Shape{Kind: api.ShapeKind(k.Shape), Radius: k.Radius, Length: k.Length, Width: k.Width, AngleMdeg: uint32(k.AngleDeg) * 1000},
		MaxTargets: k.MaxTargets, LineOfSight: k.LineOfSight, Movement: en.Movement, Displacement: k.Displacement, HitCount: 1,
		FxKeys: api.FxKeys{Telegraph: en.Telegraph}}
	for _, e := range en.Effects {
		d.ApplyEffects = append(d.ApplyEffects, api.EffectID(e))
	}
	return d, true
}

func (c *kctx) Effect(id api.EffectID) (api.EffectDef, bool) {
	if c.s.cfg.Skills == nil {
		return api.EffectDef{}, false
	}
	d, ok := c.s.cfg.Skills.Book().Effect(string(id))
	if !ok {
		return api.EffectDef{}, false
	}
	return api.EffectDef{ID: id, Kind: d.Kind, Status: api.StatusID(d.Status), Handler: api.HandlerID(d.Handler), Duration: d.Duration,
		TickInterval: d.Interval, Coefficient: d.Coef, Flat: d.Flat, CanCrit: d.CanCrit}, true
}

// Targets selects with the kernel's own selection (hit.Select: distance,
// then entity ID) over the side's legal candidates.
func (c *kctx) Targets(q api.TargetQuery, buf []api.EntityID) []api.EntityID {
	s := c.s
	from := c.self.Move.Pos()
	s.fight.cands = s.fight.cands[:0]
	for _, o := range s.ents.All() {
		if o.ID == entity.ID(q.Exclude) || !c.onSide(o, q.Side) {
			continue
		}
		if q.LineOfSight && o != c.self && s.terrain.SegmentBlocked(from, o.Move.Pos()) {
			continue
		}
		s.fight.cands = append(s.fight.cands, hit.Cand{ID: o.ID, Pos: o.Move.Pos()})
	}
	sh := shapeOf(q.Shape)
	if sh.Kind == combat.ShapeSingle {
		sh.Kind = combat.ShapeCircle // a query has no aimed target: the area within the radius
	}
	s.fight.picks = hit.Select(sh, 0, s.fight.cands, q.Max, s.fight.picks)
	for _, p := range s.fight.picks {
		buf = append(buf, api.EntityID(p.ID))
	}
	return buf
}

func (c *kctx) onSide(o *entity.Entity, side api.Side) bool {
	switch side {
	case api.SideSelf:
		return o == c.self
	case api.SideAlly:
		return o != c.self && o.Alive && o.Kind == c.self.Kind && !hit.Hostile(c.self, o)
	}
	return hit.Hostile(c.self, o) && !o.Returning() && !c.s.InSafeZone(o.Move.Pos())
}

func (c *kctx) SettleDefault(target api.EntityID, mods ...api.HitMod) (api.DamageReport, error) {
	if err := c.settling(); err != nil {
		return api.DamageReport{}, err
	}
	if c.fr == nil {
		return api.DamageReport{}, errNoCast
	}
	tgt, err := c.living(target)
	if err != nil {
		return api.DamageReport{}, err
	}
	steps, err := c.s.hitMods(mods, c.self, tgt)
	if err != nil {
		return api.DamageReport{}, err
	}
	d, _ := c.s.settleDefault(c.t, c.self, c.fr, tgt, steps)
	return report(target, d), nil
}

// report is the content copy of a settlement's detail (rule D2).
func report(target api.EntityID, d resolve.Detail) api.DamageReport {
	d = d.Clone()
	return api.DamageReport{Target: target, Hit: d.Hit, Applied: d.Applied, BaseCoefficient: d.BaseCoefficient, Mods: d.Mods}
}

// hitMods reads the single-hit modifiers' values from their effects rows
// (rule D6: the module names rows and uses, never numbers); a ModStacks
// modifier reads the layers of its row's status that src put on tgt
// (other sources' do not count), capped at the row's flat_value when set
// (P2-F03 合同变更). The slice is the scene's scratch buffer, valid until
// the next call.
func (s *Scene) hitMods(mods []api.HitMod, src, tgt *entity.Entity) ([]api.HitModStep, error) {
	if len(mods) == 0 {
		return nil, nil
	}
	out := s.fight.modBuf[:0]
	for _, m := range mods {
		d, ok := s.cfg.Skills.Book().Effect(string(m.Effect))
		if !ok {
			return nil, fmt.Errorf("%w: hit modifier effect %s", errNoRow, m.Effect)
		}
		step := api.HitModStep{Effect: m.Effect, Use: m.Use, Coefficient: d.Coef}
		switch m.Use {
		case api.ModFactor, api.ModDamageBonus:
		case api.ModStacks:
			if d.Status == "" {
				return nil, fmt.Errorf("scene: stacks modifier effect %s names no status", m.Effect)
			}
			n := tgt.StacksOf(d.Status, src.ID)
			if d.Flat > 0 {
				n = min(n, int(d.Flat))
			}
			step.Stacks, step.Coefficient = n, num.RatioFP(n)*num.RatioOne
		default:
			return nil, fmt.Errorf("%w: %d (effect %s)", resolve.ErrBadMod, m.Use, m.Effect)
		}
		out = append(out, step)
	}
	s.fight.modBuf = out
	return out, nil
}

func (c *kctx) Damage(spec api.DamageSpec) (api.DamageReport, error) {
	if err := c.settling(); err != nil {
		return api.DamageReport{}, err
	}
	tgt, err := c.living(spec.Target)
	if err != nil {
		return api.DamageReport{}, err
	}
	if !hit.Hostile(c.self, tgt) {
		return api.DamageReport{}, fmt.Errorf("%w: %d", errNotHostle, spec.Target)
	}
	steps, err := c.s.hitMods(spec.Mods, c.self, tgt)
	if err != nil {
		return api.DamageReport{}, err
	}
	fr := c.frame()
	var k skill.Contract
	noCrit := false
	switch {
	case spec.From.Skill != "":
		en, ok := c.s.cfg.Skills.Book().Entry(spec.From.Skill)
		if !ok {
			return api.DamageReport{}, fmt.Errorf("%w: skill %s", errNoRow, spec.From.Skill)
		}
		k = en.Contract
	case spec.From.Effect != "":
		ed, ok := c.s.cfg.Skills.Book().Effect(string(spec.From.Effect))
		if !ok {
			return api.DamageReport{}, fmt.Errorf("%w: effect %s", errNoRow, spec.From.Effect)
		}
		k, noCrit = c.s.effectContract(fr, ed), !ed.CanCrit
	default:
		return api.DamageReport{}, fmt.Errorf("%w: empty settle reference", errNoRow)
	}
	if err := c.s.derivedOK(c.t, c.self); err != nil {
		return api.DamageReport{}, err
	}
	root, _, marked := c.s.rootOf(fr)
	var seq uint64
	if fr != nil {
		seq = fr.nextSeq()
	} else {
		seq = c.s.derivedSeq()
	}
	d, _ := c.s.strike(c.t, c.self, tgt, &k, spec.From, steps, root, seq, marked, noCrit)
	return report(spec.Target, d), nil
}

// frame is the hook's cast, or an empty one for handler hooks outside a
// cast (their settlements take root 0).
func (c *kctx) frame() *frame { return c.fr }

func (c *kctx) Shield(spec api.ShieldSpec) (api.ShieldReport, error) {
	if err := c.settling(); err != nil {
		return api.ShieldReport{}, err
	}
	tgt, err := c.living(spec.Target)
	if err != nil {
		return api.ShieldReport{}, err
	}
	d, ok := c.s.cfg.Skills.Book().Effect(string(spec.From.Effect))
	if !ok || d.Kind != kindShield {
		return api.ShieldReport{}, fmt.Errorf("%w: shield effect %q", errNoRow, spec.From.Effect)
	}
	if err := c.s.derivedOK(c.t, c.self); err != nil {
		return api.ShieldReport{}, err
	}
	res, err := c.s.resolveShield(c.t, c.fr, c.self, tgt, d)
	if err != nil {
		return api.ShieldReport{}, err
	}
	_, _, marked := c.s.rootOf(c.fr)
	c.s.emitApplied(c.t, c.self, tgt, d.ID, d.Status, d.Duration, 0, min(int(res.Effective), 1), marked)
	res.Steps = slices.Clone(res.Steps)
	return api.ShieldReport{Target: spec.Target, Result: res}, nil
}

// Heal settles instant HEAL row spec.From.Effect from Self on spec.Target
// through the healing pipeline and the five-second budget (P2-A03). A
// timed heal row goes through ApplyEffect.
func (c *kctx) Heal(spec api.HealSpec) (api.HealReport, error) {
	if err := c.settling(); err != nil {
		return api.HealReport{}, err
	}
	tgt, err := c.living(spec.Target)
	if err != nil {
		return api.HealReport{}, err
	}
	d, ok := c.s.cfg.Skills.Book().Effect(string(spec.From.Effect))
	if !ok || d.Kind != kindHeal {
		return api.HealReport{}, fmt.Errorf("%w: heal effect %q", errNoRow, spec.From.Effect)
	}
	if d.Interval > 0 {
		return api.HealReport{}, fmt.Errorf("scene: heal effect %s is timed: use ApplyEffect", d.ID)
	}
	if err := c.s.derivedOK(c.t, c.self); err != nil {
		return api.HealReport{}, err
	}
	res, err := c.s.heal(c.t, c.fr, c.self, tgt, d, false)
	if err != nil {
		return api.HealReport{}, err
	}
	res.Steps = slices.Clone(res.Steps)
	return api.HealReport{Target: spec.Target, Result: res}, nil
}

func (c *kctx) ApplyEffect(spec api.EffectSpec) error {
	if err := c.settling(); err != nil {
		return err
	}
	tgt, err := c.living(spec.Target)
	if err != nil {
		return err
	}
	d, ok := c.s.cfg.Skills.Book().Effect(string(spec.Effect))
	if !ok {
		return fmt.Errorf("%w: effect %s", errNoRow, spec.Effect)
	}
	if isZone(d) {
		return fmt.Errorf("scene: effect %s is a ground zone: use SpawnZone", d.ID)
	}
	if err := c.s.derivedOK(c.t, c.self); err != nil {
		return err
	}
	return c.s.applyEffect(c.t, c.self, tgt, d, c.fr, 0)
}

func (c *kctx) RemoveStatus(id api.EntityID, st api.StatusID) (bool, error) {
	e, ok := c.ent(id)
	if !ok {
		return false, fmt.Errorf("%w: %d", errNoEntity, id)
	}
	return c.s.removeStatus(c.t, e, string(st), 0, api.EndRemoved), nil
}

// RemoveOwnStatus removes Self's instances of st from e, ended as consumed,
// and returns the layers removed (P2-F03 合同变更).
func (c *kctx) RemoveOwnStatus(id api.EntityID, st api.StatusID) (int, error) {
	e, ok := c.ent(id)
	if !ok {
		return 0, fmt.Errorf("%w: %d", errNoEntity, id)
	}
	n := e.StacksOf(string(st), c.self.ID)
	if n == 0 {
		return 0, nil
	}
	c.s.removeStatus(c.t, e, string(st), c.self.ID, api.EndConsumed)
	return n, nil
}

// AddSchoolResource changes the layers of a SCHOOL_RESOURCE status that
// Self owns on e, within max_stacks; at 0 the instance is consumed. The
// instance has no expiry: it ends when consumed, on death or out of
// combat.
func (c *kctx) AddSchoolResource(id api.EntityID, st api.StatusID, delta int) (int, error) {
	e, err := c.living(id)
	if err != nil {
		return 0, err
	}
	sd, ok := c.s.statusDef(string(st))
	if !ok || sd.Category != combat.CategorySchoolResource {
		return 0, fmt.Errorf("scene: %s is not a school resource", st)
	}
	before := e.StacksOf(string(st), c.self.ID)
	n := min(max(before+delta, 0), sd.MaxStacks)
	if n == before {
		return n, nil
	}
	if err := c.s.derivedOK(c.t, c.self); err != nil {
		return before, err
	}
	_, _, marked := c.s.rootOf(c.fr)
	if n == 0 {
		c.s.removeStatus(c.t, e, string(st), c.self.ID, api.EndConsumed)
		return 0, nil
	}
	i := slices.IndexFunc(e.Combat.Effects, func(x entity.Effect) bool { return x.Status == string(st) && x.Source == c.self.ID })
	if i >= 0 {
		e.Combat.Effects[i].Stacks = n
		c.s.effectsChanged(e)
	} else {
		root, sk, _ := c.s.rootOf(c.fr)
		c.s.fight.effectSeq++
		e.Combat.Effects = append(e.Combat.Effects, entity.Effect{Effect: string(st), Status: string(st), Source: c.self.ID, Skill: sk,
			Stacks: n, AppliedAt: c.t.At, Created: c.s.fight.effectSeq, Root: root})
		c.s.effectsChanged(e)
	}
	c.s.emitApplied(c.t, c.self, e, string(st), string(st), 0, before, n, marked)
	return n, nil
}

// HitCount is the count on target of Self's instance of effect (S06
// addition; entity.Effect.Counts).
func (c *kctx) HitCount(effect api.EffectID, target api.EntityID) int {
	return c.self.HitCount(string(effect), entity.ID(target))
}

// IncHitCount counts one more hit on target for Self's instance of effect.
//
// A counting trigger source's count stops at its cap, the row's flat_value
// (ISS-380): while the payoff is held back by the interval further hits
// leave the count there; the payoff resets it.
func (c *kctx) IncHitCount(effect api.EffectID, target api.EntityID) (int, error) {
	if d, ok := c.s.cfg.Skills.Book().Effect(string(effect)); ok && d.Trigger.Counting && d.Flat > 0 {
		if n := c.self.HitCount(string(effect), entity.ID(target)); int64(n) >= d.Flat {
			return n, nil
		}
	}
	n, ok := c.self.IncHitCount(string(effect), entity.ID(target))
	if !ok {
		return 0, fmt.Errorf("scene: entity %d holds no instance of effect %s", c.self.ID, effect)
	}
	return n, nil
}

// ResetHitCount sets target's count of Self's instance of effect to 0.
func (c *kctx) ResetHitCount(effect api.EffectID, target api.EntityID) {
	c.self.ResetHitCount(string(effect), entity.ID(target))
}

// CountComplete lets a count's payoff through, the count reset, unless a
// counting source's interval holds it back (count kept; ISS-380).
func (c *kctx) CountComplete(effect api.EffectID, target api.EntityID) bool {
	if !c.s.countComplete(c.t, c.self, string(effect)) {
		return false
	}
	c.self.ResetHitCount(string(effect), entity.ID(target))
	return true
}

// Displace moves the mover for a module whose skill has no kernel
// displacement (no movement_rule; DEC-2026-141②: skills with one are
// displaced by the kernel at the commit point, and a module displacing on
// such a skill fails the registry check): toward spec.Target (one body
// radius in front of it) or spec.Toward, at most the skill's
// displacement_m within the single displacement limit (05 §10.3). The end
// follows SEC-003 as DEC-2026-141② restates it (cast.Land); only when
// nothing is standable does it fail with ErrDestinationBlocked and leave
// the mover in place.
func (c *kctx) Displace(spec api.DisplaceSpec) (api.DisplaceResult, error) {
	if c.fr == nil || c.fr.entry == nil {
		return api.DisplaceResult{}, errNoCast
	}
	mover, err := c.living(spec.Mover)
	if err != nil {
		return api.DisplaceResult{}, err
	}
	from := mover.Move.Pos()
	goal := pt(spec.Toward)
	if spec.Target != 0 {
		t, err := c.living(spec.Target)
		if err != nil {
			return api.DisplaceResult{}, err
		}
		goal = toward(t.Move.Pos(), from, c.s.cfg.Skills.Book().BodyRadius(t))
	}
	to := cast.Land(c.s, from, toward(from, goal, c.s.cfg.Skills.DashLimit(c.fr.cast.Contract)))
	if to == from && goal != from {
		return api.DisplaceResult{}, api.ErrDestinationBlocked
	}
	c.s.Place(mover, to)
	return api.DisplaceResult{From: vec(from), To: vec(to), Distance: num.Millimetres(isqrt(geom.Dist2(from, to)))}, nil
}

// toward is the point at most limit from a toward b (b itself when
// nearer), rounded toward a.
func toward(a, b geom.Pt, limit int64) geom.Pt {
	d2 := geom.Dist2(a, b)
	if d2 <= limit*limit {
		return b
	}
	n := isqrt(d2)
	dx, dy := b.X-a.X, b.Y-a.Y
	return geom.Pt{X: a.X + dx*limit/n, Y: a.Y + dy*limit/n}
}

// isqrt is floor(sqrt(v)) for v ≥ 0.
func isqrt(v int64) int64 {
	r := int64(math.Sqrt(float64(v)))
	for r*r > v {
		r--
	}
	for (r+1)*(r+1) <= v {
		r++
	}
	return r
}

func (c *kctx) SpawnZone(spec api.ZoneSpec) (api.ZoneID, error) {
	if err := c.settling(); err != nil {
		return 0, err
	}
	d, ok := c.s.cfg.Skills.Book().Effect(string(spec.Effect))
	if !ok {
		return 0, fmt.Errorf("%w: zone effect %q", errNoRow, spec.Effect)
	}
	if err := c.s.derivedOK(c.t, c.self); err != nil {
		return 0, err
	}
	var seq uint64
	if c.fr != nil {
		seq = c.fr.nextSeq()
	} else {
		seq = c.s.derivedSeq()
	}
	id, err := c.s.spawnZone(c.t, c.self, d, string(spec.Apply), shapeOf(spec.Shape), c.fr, seq)
	return api.ZoneID(id), err
}

func (c *kctx) AddThreat(holder, source api.EntityID, amount int64) {
	h, okH := c.ent(holder)
	src, okS := c.ent(source)
	if okH && okS {
		c.s.addThreat(src, h, amount)
	}
}

func (c *kctx) Emit(ev api.Event) {
	if ev.Name == eventEffectApplied {
		if tgt, ok := c.ent(ev.Subject); ok {
			_, _, marked := c.s.rootOf(c.fr)
			c.s.emitApplied(c.t, c.self, tgt, string(ev.Ref.Effect), string(ev.Status), 0, 0, ev.Stacks, marked)
			return
		}
	}
	c.s.event(c.t, ev)
}
