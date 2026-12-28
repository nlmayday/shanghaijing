package sync_test

import (
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
)

// ISS-366 (ISS-365⑤): an observer is never told the ID of an entity it
// cannot see. Every ID of another entity in a broadcast reads 0 to an
// observer outside that entity's view, the real ID to one inside it, and
// the caster (the event's actor) always gets the real IDs.

// redactWorld is three players and a monster: lo sees only the monster,
// hi sees the monster and the target, tgt is the target, and nobody but
// hi sees tgt. lo is added first so a shared message patched in place
// would show up in hi's frame.
type redactWorld struct {
	*world
	lo, mob, tgt, hi *entity.Entity
}

func newRedactWorld(t *testing.T) *redactWorld {
	t.Helper()
	w := newWorld(t, testBudget)
	r := &redactWorld{world: w}
	r.lo = w.add(entity.Player, 1, 100_000, 100_000)
	r.mob = w.add(entity.Monster, 0, 101_000, 100_000)
	r.tgt = w.add(entity.Player, 3, 150_000, 100_000)
	r.hi = w.add(entity.Player, 4, 120_000, 100_000)
	w.v[aoi.ID(r.lo.ID)] = ids(r.mob)
	w.v[aoi.ID(r.hi.ID)] = ids(r.mob, r.tgt)
	w.v[aoi.ID(r.tgt.ID)] = ids(r.mob, r.hi)
	w.v[aoi.ID(r.mob.ID)] = ids(r.lo, r.tgt, r.hi)
	return r
}

// ids is a sorted view list.
func ids(es ...*entity.Entity) []aoi.ID {
	out := make([]aoi.ID, 0, len(es))
	for _, e := range es {
		out = append(out, aoi.ID(e.ID))
	}
	slices.Sort(out)
	return out
}

// drain takes everyone's frames.
func (r *redactWorld) drain() {
	for _, e := range []*entity.Entity{r.lo, r.tgt, r.hi} {
		r.dl.take(e.Conn)
	}
}

// events is the events of player e's single tick update.
func (r *redactWorld) events(t *testing.T, e *entity.Entity) []*pb.WorldEvent {
	t.Helper()
	fr := r.dl.take(e.Conn)
	if len(fr) != 1 {
		t.Fatalf("player %d: %d frames, want 1", e.ID, len(fr))
	}
	return update(t, fr[0]).GetEvents()
}

func (r *redactWorld) casting(target entity.ID) {
	r.mob.Cast = entity.Casting{Active: true, Skill: "sk_mob", Root: 9, Target: target,
		Warning: &pb.WarningShape{Kind: pb.ShapeKind_SHAPE_KIND_CIRCLE, TargetEntityId: uint64(target)}}
}

func TestCastStartedTargetPerObserver(t *testing.T) {
	r := newRedactWorld(t)
	r.step(nil, nil, nil)
	r.drain()
	r.casting(r.tgt.ID)
	ev := &pb.WorldEvent{Event: &pb.WorldEvent_CastStarted{CastStarted: wsync.CastStarted(r.mob, r.at, false)}}
	r.step(nil, nil, []wsync.Event{{Subject: r.mob.ID, Msg: ev}})
	lo := r.events(t, r.lo)[0].GetCastStarted()
	if lo.GetTargetEntityId() != 0 || lo.GetWarning().GetTargetEntityId() != 0 {
		t.Fatalf("observer that cannot see the target got target %d, warning target %d",
			lo.GetTargetEntityId(), lo.GetWarning().GetTargetEntityId())
	}
	if lo.GetCasterEntityId() != uint64(r.mob.ID) || lo.GetWarning().GetKind() != pb.ShapeKind_SHAPE_KIND_CIRCLE {
		t.Fatalf("redacted copy lost its other fields: %v", lo)
	}
	hi := r.events(t, r.hi)[0].GetCastStarted()
	if hi.GetTargetEntityId() != uint64(r.tgt.ID) || hi.GetWarning().GetTargetEntityId() != uint64(r.tgt.ID) {
		t.Fatalf("observer that sees the target got %d / %d, want %d", hi.GetTargetEntityId(),
			hi.GetWarning().GetTargetEntityId(), r.tgt.ID)
	}
	if me := r.events(t, r.tgt)[0].GetCastStarted(); me.GetTargetEntityId() != uint64(r.tgt.ID) {
		t.Fatalf("the target itself got target %d", me.GetTargetEntityId())
	}
	if r.mob.Cast.Warning.GetTargetEntityId() != uint64(r.tgt.ID) {
		t.Fatal("the cast's shared warning was modified")
	}
}

// The caster's own copy always names its target, even out of its view;
// its onlookers who cannot see the target get 0.
func TestCasterAlwaysGetsRealIDs(t *testing.T) {
	r := newRedactWorld(t)
	r.w().v[aoi.ID(r.lo.ID)] = ids(r.mob, r.hi)
	r.w().v[aoi.ID(r.hi.ID)] = ids(r.lo, r.mob, r.tgt)
	r.step(nil, nil, nil)
	r.drain()
	caster := r.lo
	far := r.tgt.ID // lo cannot see tgt
	mine := &pb.WorldEvent{Event: &pb.WorldEvent_CastStarted{CastStarted: &pb.CastStarted{CasterEntityId: uint64(caster.ID),
		TargetEntityId: uint64(far), CastSeq: 3, Warning: &pb.WarningShape{TargetEntityId: uint64(far)}}}}
	done := &pb.WorldEvent{Event: &pb.WorldEvent_SkillResolved{SkillResolved: &pb.SkillResolved{CasterEntityId: uint64(caster.ID),
		HitEntityIds: []uint64{uint64(r.mob.ID), uint64(far)}}}}
	r.step(nil, nil, []wsync.Event{{Subject: caster.ID, Private: true, Msg: mine}, {Subject: caster.ID, Private: true, Msg: done}})
	evs := r.events(t, caster)
	if c := evs[0].GetCastStarted(); c.GetTargetEntityId() != uint64(far) || c.GetWarning().GetTargetEntityId() != uint64(far) {
		t.Fatalf("caster got target %d / %d, want %d", c.GetTargetEntityId(), c.GetWarning().GetTargetEntityId(), far)
	}
	if h := evs[1].GetSkillResolved().GetHitEntityIds(); len(h) != 2 {
		t.Fatalf("caster got hits %v, want both", h)
	}
}

// SkillResolved.hit_entity_ids lists only the hits the observer sees (and
// itself); the caster sees them all.
func TestSkillResolvedHitsPerObserver(t *testing.T) {
	r := newRedactWorld(t)
	r.step(nil, nil, nil)
	r.drain()
	all := []uint64{uint64(r.lo.ID), uint64(r.tgt.ID), uint64(r.hi.ID)}
	ev := &pb.WorldEvent{Event: &pb.WorldEvent_SkillResolved{SkillResolved: &pb.SkillResolved{
		CasterEntityId: uint64(r.mob.ID), SkillId: "sk_mob", HitEntityIds: all}}}
	r.step(nil, nil, []wsync.Event{{Subject: r.mob.ID, Msg: ev}})
	if h := r.events(t, r.lo)[0].GetSkillResolved().GetHitEntityIds(); !slices.Equal(h, []uint64{uint64(r.lo.ID)}) {
		t.Fatalf("lo (sees only the monster) got hits %v, want just itself", h)
	}
	if h := r.events(t, r.hi)[0].GetSkillResolved().GetHitEntityIds(); !slices.Equal(h, []uint64{uint64(r.tgt.ID), uint64(r.hi.ID)}) {
		t.Fatalf("hi got hits %v, want tgt and itself", h)
	}
	if h := r.events(t, r.tgt)[0].GetSkillResolved().GetHitEntityIds(); !slices.Equal(h, []uint64{uint64(r.tgt.ID), uint64(r.hi.ID)}) {
		t.Fatalf("tgt got hits %v", h)
	}
	if len(ev.GetSkillResolved().GetHitEntityIds()) != 3 {
		t.Fatal("the shared hit list was modified")
	}
}

// A monster casting when it enters an observer's view (snapshot or
// entered) follows the same rule.
func TestEnterViewCastingPerObserver(t *testing.T) {
	r := newRedactWorld(t)
	r.casting(r.tgt.ID)
	r.step(nil, nil, nil) // first frames are snapshots
	snapCast := func(e *entity.Entity) *pb.CastStarted {
		t.Helper()
		fr := r.dl.take(e.Conn)
		if len(fr) != 1 || fr[0].GetWorldSnapshot() == nil {
			t.Fatalf("player %d: frames %v, want a snapshot", e.ID, fr)
		}
		return appearanceOf(fr[0].GetWorldSnapshot().GetVisible(), r.mob.ID).GetCasting()
	}
	if c := snapCast(r.lo); c == nil || c.GetTargetEntityId() != 0 || c.GetWarning().GetTargetEntityId() != 0 {
		t.Fatalf("lo's snapshot casting %v, want target 0", c)
	}
	if c := snapCast(r.hi); c.GetTargetEntityId() != uint64(r.tgt.ID) || c.GetWarning().GetTargetEntityId() != uint64(r.tgt.ID) {
		t.Fatalf("hi's snapshot casting %v, want target %d", c, r.tgt.ID)
	}
	r.drain()
	// The monster leaves both views and comes back while still casting.
	r.w().v[aoi.ID(r.lo.ID)], r.w().v[aoi.ID(r.hi.ID)] = nil, ids(r.tgt)
	r.step([]aoi.Event{{Observer: aoi.ID(r.lo.ID), Target: aoi.ID(r.mob.ID)},
		{Observer: aoi.ID(r.hi.ID), Target: aoi.ID(r.mob.ID)}}, nil, nil)
	r.drain()
	r.w().v[aoi.ID(r.lo.ID)], r.w().v[aoi.ID(r.hi.ID)] = ids(r.mob), ids(r.mob, r.tgt)
	r.step([]aoi.Event{{Observer: aoi.ID(r.lo.ID), Target: aoi.ID(r.mob.ID), Enter: true},
		{Observer: aoi.ID(r.hi.ID), Target: aoi.ID(r.mob.ID), Enter: true}}, nil, nil)
	enterCast := func(e *entity.Entity) *pb.CastStarted {
		t.Helper()
		fr := r.dl.take(e.Conn)
		if len(fr) != 1 {
			t.Fatalf("player %d: %d frames", e.ID, len(fr))
		}
		return appearanceOf(update(t, fr[0]).GetEntered(), r.mob.ID).GetCasting()
	}
	if c := enterCast(r.lo); c == nil || c.GetTargetEntityId() != 0 || c.GetWarning().GetTargetEntityId() != 0 {
		t.Fatalf("lo's entered casting %v, want target 0", c)
	}
	if c := enterCast(r.hi); c.GetTargetEntityId() != uint64(r.tgt.ID) {
		t.Fatalf("hi's entered casting %v, want target %d", c, r.tgt.ID)
	}
}

// The audit: the other events naming another entity follow the same rule
// (the named entity reads 0 to an observer that cannot see it).
func TestOtherEventsHideUnseenEntities(t *testing.T) {
	r := newRedactWorld(t)
	r.step(nil, nil, nil)
	r.drain()
	tg, mob := uint64(r.tgt.ID), uint64(r.mob.ID)
	evs := []wsync.Event{
		{Subject: r.mob.ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_DamageDealt{DamageDealt: &pb.DamageDealt{
			SourceEntityId: tg, TargetEntityId: mob}}}},
		{Subject: r.mob.ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_HealDone{HealDone: &pb.HealDone{
			SourceEntityId: tg, TargetEntityId: mob}}}},
		{Subject: r.mob.ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_EffectApplied{EffectApplied: &pb.EffectApplied{
			Effect: &pb.EffectState{TargetEntityId: mob, SourceEntityId: tg}}}}},
		{Subject: r.mob.ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_ControlResisted{ControlResisted: &pb.ControlResisted{
			TargetEntityId: mob, SourceEntityId: tg}}}},
		{Subject: r.mob.ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_ChannelStarted{ChannelStarted: &pb.ChannelStarted{
			EntityId: mob, TargetEntityId: tg}}}},
		{Subject: r.mob.ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_EntityDied{EntityDied: &pb.EntityDied{
			EntityId: mob, KillerEntityId: tg}}}},
		{Subject: r.lo.ID, Private: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_GroundWarning{GroundWarning: &pb.GroundWarning{
			WarningId: 5, SourceEntityId: tg}}}},
		{Subject: r.lo.ID, Private: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_GroundAreaUpsert{GroundAreaUpsert: &pb.GroundArea{
			AreaId: 6, CasterEntityId: tg}}}},
	}
	r.step(nil, nil, evs)
	got := r.events(t, r.lo)
	if len(got) != len(evs) {
		t.Fatalf("lo got %d events, want %d", len(got), len(evs))
	}
	named := []uint64{
		got[0].GetDamageDealt().GetSourceEntityId(), got[1].GetHealDone().GetSourceEntityId(),
		got[2].GetEffectApplied().GetEffect().GetSourceEntityId(), got[3].GetControlResisted().GetSourceEntityId(),
		got[4].GetChannelStarted().GetTargetEntityId(), got[5].GetEntityDied().GetKillerEntityId(),
		got[6].GetGroundWarning().GetSourceEntityId(), got[7].GetGroundAreaUpsert().GetCasterEntityId(),
	}
	for i, id := range named {
		if id != 0 {
			t.Errorf("event %d (%T) names unseen entity %d to lo", i, got[i].GetEvent(), id)
		}
	}
	if got[0].GetDamageDealt().GetTargetEntityId() != mob {
		t.Errorf("damage target %d, want the seen monster", got[0].GetDamageDealt().GetTargetEntityId())
	}
	for i, e := range r.events(t, r.hi) {
		if e.GetDamageDealt() != nil && e.GetDamageDealt().GetSourceEntityId() != tg {
			t.Errorf("hi event %d lost the seen source", i)
		}
	}
}

// An entity that left the observer's view this tick was seen: its ID
// stays (the observer was just told it left).
func TestJustLeftTargetKeepsID(t *testing.T) {
	r := newRedactWorld(t)
	r.step(nil, nil, nil)
	r.drain()
	r.casting(r.tgt.ID)
	r.w().v[aoi.ID(r.hi.ID)] = ids(r.mob)
	ev := &pb.WorldEvent{Event: &pb.WorldEvent_CastStarted{CastStarted: wsync.CastStarted(r.mob, r.at, false)}}
	r.step([]aoi.Event{{Observer: aoi.ID(r.hi.ID), Target: aoi.ID(r.tgt.ID)}}, nil, []wsync.Event{{Subject: r.mob.ID, Msg: ev}})
	if c := r.events(t, r.hi)[0].GetCastStarted(); c.GetTargetEntityId() != uint64(r.tgt.ID) {
		t.Fatalf("target that just left: got %d", c.GetTargetEntityId())
	}
}

func (r *redactWorld) w() *world { return r.world }
