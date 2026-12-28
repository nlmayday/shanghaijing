package sync

import (
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// refsOf appends to buf pointers to the IDs of entities m names (ISS-366
// audit, in a fixed order per message) and returns its actor, the entity
// that always gets them unredacted (0: none). Messages naming no other
// entity add nothing: the subject-only events (EffectRemoved,
// ChannelInterrupted, ChannelCompleted, EntityRespawned, BossPhaseChanged,
// EntityFlagsChanged, ShieldChanged) and the private ones about the
// receiver's own actions (AutoAttackStopped, ContributionHint).
func refsOf(m proto.Message, buf []*uint64) (uint64, []*uint64) {
	switch x := m.(type) {
	case *pb.WorldEvent:
		return eventRefs(x, buf)
	case *pb.EntityAppearance:
		return appearanceRefs(x, buf)
	case *pb.GroundArea:
		return x.CasterEntityId, append(buf, &x.CasterEntityId)
	case *pb.EffectState:
		return x.SourceEntityId, append(buf, &x.SourceEntityId, &x.TargetEntityId)
	}
	return 0, buf
}

// eventRefs is refsOf for a world event.
func eventRefs(ev *pb.WorldEvent, buf []*uint64) (uint64, []*uint64) {
	switch x := ev.GetEvent().(type) {
	case *pb.WorldEvent_CastStarted:
		return castRefs(x.CastStarted, buf)
	case *pb.WorldEvent_SkillResolved:
		r := x.SkillResolved
		for i := range r.HitEntityIds {
			buf = append(buf, &r.HitEntityIds[i])
		}
		return r.CasterEntityId, buf
	case *pb.WorldEvent_DamageDealt:
		d := x.DamageDealt
		return d.SourceEntityId, append(buf, &d.SourceEntityId, &d.TargetEntityId)
	case *pb.WorldEvent_HealDone:
		h := x.HealDone
		return h.SourceEntityId, append(buf, &h.SourceEntityId, &h.TargetEntityId)
	case *pb.WorldEvent_EffectApplied:
		if e := x.EffectApplied.GetEffect(); e != nil {
			return refsOf(e, buf)
		}
	case *pb.WorldEvent_ControlResisted:
		c := x.ControlResisted
		return c.SourceEntityId, append(buf, &c.SourceEntityId, &c.TargetEntityId)
	case *pb.WorldEvent_ChannelStarted:
		c := x.ChannelStarted
		return c.EntityId, append(buf, &c.TargetEntityId)
	case *pb.WorldEvent_EntityDied:
		return 0, append(buf, &x.EntityDied.KillerEntityId)
	case *pb.WorldEvent_GroundWarning:
		return 0, append(buf, &x.GroundWarning.SourceEntityId)
	case *pb.WorldEvent_GroundAreaUpsert:
		return refsOf(x.GroundAreaUpsert, buf)
	}
	return 0, buf
}

// castRefs is a cast's target and its warning's target.
func castRefs(c *pb.CastStarted, buf []*uint64) (uint64, []*uint64) {
	if c == nil {
		return 0, buf
	}
	buf = append(buf, &c.TargetEntityId)
	if c.Warning != nil {
		buf = append(buf, &c.Warning.TargetEntityId)
	}
	return c.CasterEntityId, buf
}

// appearanceRefs is an appearance's cast in progress, phantom source and
// the sources of its statuses; its actor is the entity itself.
func appearanceRefs(a *pb.EntityAppearance, buf []*uint64) (uint64, []*uint64) {
	_, buf = castRefs(a.Casting, buf)
	buf = append(buf, &a.PhantomSourceEntityId)
	for _, e := range a.Effects {
		buf = append(buf, &e.SourceEntityId)
	}
	return a.GetRef().GetEntityId(), buf
}

// asSkillResolved is m's SkillResolved, nil for anything else.
func asSkillResolved(m proto.Message) *pb.SkillResolved {
	if ev, ok := m.(*pb.WorldEvent); ok {
		return ev.GetSkillResolved()
	}
	return nil
}
