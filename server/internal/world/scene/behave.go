package scene

import (
	"context"
	"fmt"
	"log/slog"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	wcombat "github.com/nlmayday/shanghaijing/server/internal/world/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// reasonBehaviorFailed is the interrupt_reason of a cast whose behaviour
// failed (error or panic): it resolves as aborted (P1-A17).
const reasonBehaviorFailed = "BEHAVIOR_FAILED"

// frame is one cast as the kernel settles it: the cast (the active one or
// the copy the outcome carries), its book entry, the target being hit and
// the counter of extra settlements a behaviour asks for.
type frame struct {
	cast  *entity.Casting
	entry *cast.Entry
	// hitTarget and hitSeq are the target of the OnHit call in progress
	// and its hit sequence.
	hitTarget entity.ID
	hitSeq    uint64
	// base and extra number module-initiated settlements: hit sequence
	// extraSeqBase | base<<8 | extra (base is the projectile's hit sequence,
	// 0 at the commit), so they never meet a selected hit or a DOT tick.
	base, extra uint64
}

// extraSeqBase starts the hit sequences of module-initiated settlements.
const extraSeqBase = 1 << 15

// nextSeq is the hit sequence of the next module-initiated settlement.
func (f *frame) nextSeq() uint64 {
	f.extra++
	return extraSeqBase | f.base<<8 | f.extra
}

// seqOf is target's hit sequence in this cast: the OnHit target's, its
// selection order among the cast's hits, or a fresh extra one.
func (f *frame) seqOf(target entity.ID) uint64 {
	if f.hitTarget == target && f.hitSeq != 0 {
		return f.hitSeq
	}
	for i, id := range f.cast.Hits {
		if id == target {
			return uint64(i + 1)
		}
	}
	return f.nextSeq()
}

// apiCast is the cast as content sees it.
func (f *frame) apiCast(caster entity.ID) api.Cast {
	c := f.cast
	return api.Cast{Skill: c.Skill, Caster: api.EntityID(caster), Target: api.EntityID(c.Target),
		Aim: vec(c.Point), Facing: api.Facing(c.Facing), Seq: c.Root, StartedAt: c.State.StartedAt, CommitAt: c.CommitAt(),
		Selected: len(c.Hits)}
}

// behaviorOf is the registered module of a skill entry, nil for the
// generic behaviour (empty or unregistered behavior_id: the configuration
// check reports the latter).
func (s *Scene) behaviorOf(en *cast.Entry) api.SkillBehavior {
	if en == nil || en.Behavior == "" || s.cfg.Behaviors == nil {
		return nil
	}
	b, ok := s.cfg.Behaviors.Skill(api.BehaviorID(en.Behavior))
	if !ok {
		return nil
	}
	return b
}

// BehaviorFailures is the number of behaviour and handler hooks that
// failed (error or panic) and were isolated by the kernel.
func (s *Scene) BehaviorFailures() uint64 { return s.fight.behaviorFails }

// failed records an isolated hook failure: it is counted and logged with
// the entity and the module key; the loop goes on.
func (s *Scene) failed(hook, key string, e entity.ID, err error) {
	s.fight.behaviorFails++
	if s.cfg.Log == nil {
		return
	}
	s.cfg.Log.Error(context.Background(), "combat: behaviour failed", slog.String("hook", hook), slog.String("module", key),
		slog.Uint64("entity", uint64(e)), slog.String("map_id", s.cfg.MapID), slog.String("error", err.Error()))
}

// recoverHook turns a panic of the hook it is deferred in into its error.
func recoverHook(err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("panic: %v", r)
	}
}

func callValidate(b api.SkillBehavior, ctx api.Context, c api.Cast) (err error) {
	defer recoverHook(&err)
	return b.Validate(ctx, c)
}

func callCommit(b api.SkillBehavior, ctx api.Context, c api.Cast) (err error) {
	defer recoverHook(&err)
	return b.OnCommit(ctx, c)
}

func callHit(b api.SkillBehavior, ctx api.Context, c api.Cast, t api.EntityID) (err error) {
	defer recoverHook(&err)
	return b.OnHit(ctx, c, t)
}

func callEnd(b api.SkillBehavior, ctx api.Context, c api.Cast, o api.CastOutcome) (err error) {
	defer recoverHook(&err)
	b.OnEnd(ctx, c, o)
	return nil
}

var _ cast.Gate = (*Scene)(nil)

// Validate implements cast.Gate: a skill with a behaviour module runs its
// Validate after every kernel check. A *api.Rejection refuses the cast
// with its SKILL_* code; any other error or a panic is a failure (logged,
// counted) and refuses it with INTERNAL.
func (s *Scene) Validate(e *entity.Entity, en *cast.Entry, r cast.Request, target entity.ID, root uint64, now num.Millis) pb.ErrorCode {
	b := s.behaviorOf(en)
	if b == nil {
		return 0
	}
	c := entity.Casting{Active: true, Skill: en.Contract.SkillID, Seq: r.Seq, Root: root, Contract: en.Contract,
		Target: target, Point: r.Point, Facing: r.Facing}
	c.State.StartedAt = now
	fr := frame{cast: &c, entry: en}
	ctx := s.acquire(zone.Tick{Seq: s.tick, At: now}, e, &fr)
	err := callValidate(b, ctx, fr.apiCast(e.ID))
	s.release()
	if err == nil {
		return 0
	}
	if rej, ok := api.RejectionOf(err); ok {
		return wcombat.RejectCode(rej.Reason)
	}
	s.failed("Validate", en.Behavior, e.ID, err)
	return pb.ErrorCode_ERROR_CODE_INTERNAL
}

// commitCast runs the commit of a cast that crossed its commit point: the
// configured caster-side effects and ground zones, the behaviour's
// OnCommit, then each selected hit through OnHit (the generic one is
// SettleDefault) in selection order. It reports whether a hook failed.
func (s *Scene) commitCast(t zone.Tick, e *entity.Entity, o *entity.Casting) bool {
	en := s.entry(&o.Contract)
	fr := frame{cast: o, entry: en}
	s.commitEffects(t, e, &fr)
	b := s.behaviorOf(en)
	if b != nil {
		ctx := s.acquire(t, e, &fr)
		err := callCommit(b, ctx, fr.apiCast(e.ID))
		s.release()
		if err != nil {
			s.failed("OnCommit", en.Behavior, e.ID, err)
			return true
		}
	}
	var speed int64
	if en != nil {
		speed = en.ProjectileSpeed
	}
	for i, id := range o.Hits {
		tgt, ok := s.ents.Get(id)
		if !ok || !tgt.Alive || tgt.Returning() {
			continue // a monster walking home takes no damage (10 §4)
		}
		if speed > 0 {
			s.launch(e, tgt, o, uint64(i+1), speed)
			continue
		}
		fr.hitTarget, fr.hitSeq = id, uint64(i+1)
		if !s.hitTarget(t, e, &fr, b, tgt) {
			return true
		}
	}
	return false
}

// hitTarget runs one target's hit timing: the behaviour's OnHit, or the
// generic settlement. It reports false when the hook failed.
func (s *Scene) hitTarget(t zone.Tick, e *entity.Entity, fr *frame, b api.SkillBehavior, tgt *entity.Entity) bool {
	if b == nil {
		s.settleDefault(t, e, fr, tgt, nil)
		return true
	}
	ctx := s.acquire(t, e, fr)
	err := callHit(b, ctx, fr.apiCast(e.ID), api.EntityID(tgt.ID))
	s.release()
	if err != nil {
		s.failed("OnHit", fr.entry.Behavior, e.ID, err)
		return false
	}
	return true
}

// castEnded runs the behaviour's OnEnd for a finished cast.
func (s *Scene) castEnded(t zone.Tick, e *entity.Entity, o *cast.Outcome) {
	en := s.entry(&o.Cast.Contract)
	b := s.behaviorOf(en)
	if b == nil {
		return
	}
	fr := frame{cast: &o.Cast, entry: en}
	ctx := s.acquire(t, e, &fr)
	err := callEnd(b, ctx, fr.apiCast(e.ID), outcomeOf(o))
	s.release()
	if err != nil {
		s.failed("OnEnd", en.Behavior, e.ID, err)
	}
}

// outcomeOf maps a cast's wire outcome to the content outcome.
func outcomeOf(o *cast.Outcome) api.CastOutcome {
	switch {
	case o.Reason == reasonBehaviorFailed:
		return api.CastFailed
	case o.Result == pb.CastOutcome_CAST_OUTCOME_COMMITTED:
		return api.CastCompleted
	case o.Result == pb.CastOutcome_CAST_OUTCOME_CANCELLED:
		return api.CastCancelled
	}
	return api.CastInterrupted // interrupted, or aborted by death or leaving
}

// failCast ends a cast whose behaviour failed: an active cast is aborted,
// one that ended in this step resolves as aborted instead of committed.
func (s *Scene) failCast(e *entity.Entity, o *cast.Outcome) {
	if !o.End {
		if ab, ok := s.cfg.Skills.Abort(e); ok {
			*o = ab
		}
	}
	o.End, o.Result, o.Reason = true, pb.CastOutcome_CAST_OUTCOME_ABORTED, reasonBehaviorFailed
}

// acquire hands out the kernel context for a hook call on the loop;
// release returns it. Nested calls (a behaviour applying an effect whose
// handler runs) take the next one, so dispatch allocates nothing once the
// stack is warm.
func (s *Scene) acquire(t zone.Tick, self *entity.Entity, fr *frame) *kctx {
	if s.fight.depth == len(s.fight.ctxs) {
		s.fight.ctxs = append(s.fight.ctxs, &kctx{})
	}
	c := s.fight.ctxs[s.fight.depth]
	s.fight.depth++
	*c = kctx{s: s, t: t, self: self, fr: fr}
	return c
}

func (s *Scene) release() {
	s.fight.depth--
	s.fight.ctxs[s.fight.depth].fr = nil
}
