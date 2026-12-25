package scene

import (
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Phantom decoys (P2-A11; 02_requirements/10 §5 W01 phase 2 “2个无伤幻影，
// 4秒”): an effects row with handler_id phantom_decoys (cast.HandlerPhantoms,
// a kernel primitive like normal_cleanse) puts flat_value phantoms of its
// caster on the map for duration_ms. A phantom is an entity of kind Phantom
// copying its source's look (template, art, rank, HP), pointing at it
// (PhantomOf): it enters and leaves views like any entity, stands still,
// casts nothing and deals no damage, and is nobody's target (hit.Hostile).
// It leaves (DESPAWNED) when it expires, or when its source dies or gives
// up its fight. Placement is not designed (ISS-337): the phantoms stand
// evenly spaced on the edge of the cast's self telegraph circle
// (telegraph.self_radius_m), starting a quarter turn from the caster's
// facing; a point that cannot be stood on falls back to the caster's.

// fullTurnMdeg is a full turn in millidegrees (a unit, not a tunable).
const fullTurnMdeg = 360_000

// phantom is a living phantom decoy and when it expires.
type phantom struct {
	id, source entity.ID
	until      num.Millis
}

// spawnPhantoms applies phantom row d cast by src.
func (s *Scene) spawnPhantoms(t zone.Tick, src *entity.Entity, d *cast.EffectDef, fr *frame) error {
	if d.Flat < 1 || d.Duration <= 0 {
		return fmt.Errorf("scene: phantoms %s: %d for %d ms", d.ID, d.Flat, d.Duration)
	}
	var radius int64
	if fr != nil && fr.entry != nil {
		radius = int64(fr.entry.SelfRadius)
	}
	at, facing := src.Move.Pos(), src.Move.Facing()
	for i := range d.Flat {
		angle := (int64(facing) + fullTurnMdeg/4 + i*fullTurnMdeg/d.Flat) % fullTurnMdeg
		p := at
		if radius > 0 {
			p = combat.Along(at, uint32(angle), radius)
		}
		if !s.terrain.Standable(p) {
			p = at
		}
		e := entity.Entity{Kind: entity.Phantom, Alive: true, Template: src.Template, PhantomOf: src.ID,
			Move: move.NewMover(p, facing, t.At), Profile: src.Profile}
		if i, ok := attr.StatHPMax.Index(); ok {
			e.Stats.Values[i] = src.Stats.Values[i]
		}
		e.Combat.HP = src.Combat.HP
		added, err := s.ents.Add(e)
		if err != nil {
			return fmt.Errorf("scene: phantom of %d: %w", src.ID, err)
		}
		s.boss.phantoms = append(s.boss.phantoms, phantom{id: added.ID, source: src.ID, until: t.At + d.Duration})
	}
	return nil
}

// phantomsExpire removes the phantoms whose time is up (death phase).
func (s *Scene) phantomsExpire(t zone.Tick) {
	kept := s.boss.phantoms[:0]
	for _, p := range s.boss.phantoms {
		src, ok := s.ents.Get(p.source)
		if t.At < p.until && ok && src.Alive && !src.Returning() {
			kept = append(kept, p)
			continue
		}
		s.despawn(p.id)
	}
	s.boss.phantoms = kept
}

// phantomsGone removes src's phantoms at once (it gave up its fight).
func (s *Scene) phantomsGone(src *entity.Entity) {
	kept := s.boss.phantoms[:0]
	for _, p := range s.boss.phantoms {
		if p.source == src.ID {
			s.despawn(p.id)
			continue
		}
		kept = append(kept, p)
	}
	s.boss.phantoms = kept
}

// despawn takes an entity off the map; viewers see it leave DESPAWNED.
func (s *Scene) despawn(id entity.ID) {
	if _, ok := s.ents.Get(id); !ok {
		return
	}
	s.ents.Remove(id)
	s.gone = append(s.gone, wsync.Gone{ID: id, Reason: pb.LeaveReason_LEAVE_REASON_DESPAWNED})
}
