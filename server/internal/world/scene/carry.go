package scene

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/status"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// What a map change carries (ISS-271①, P2-A14): the statuses whose
// dictionary row is on_map_change KEEP go whole with absolute expiries —
// plain statuses, damage over time with its locked snapshot, schedule and
// ticks landed, and the shields' remaining amounts when every SHIELD row
// keeps them; the remaining time is never reset. A handler instance goes
// only when its handler implements api.Carrier and agrees (and its status,
// if it has one, keeps); every other instance ends with MAP_CHANGE. Entity
// IDs are map-local, so a source other than the holder itself is not kept.

// carrierOf is x's handler as an api.Carrier when x is a handler instance
// a map change carries.
func (s *Scene) carrierOf(x *entity.Effect) (api.Carrier, bool) {
	if x.Handler == "" || x.Passive || s.cfg.Behaviors == nil {
		return nil, false
	}
	if x.Status != "" && !status.KeepsOnMapChange(s.statusParams(), x.Status) {
		return nil, false
	}
	h, ok := s.cfg.Behaviors.Effect(api.HandlerID(x.Handler))
	if !ok {
		return nil, false
	}
	c, ok := h.(api.Carrier)
	return c, ok
}

// savedStatuses are the statuses of e a map change or leaving the world
// keeps, unexpired at now, with absolute expiries; nil without any.
func (s *Scene) savedStatuses(e *entity.Entity, now num.Millis) []port.Status {
	var out []port.Status
	for _, x := range e.Combat.Export(s.statusParams(), e.ID, nil) {
		if x.Dot == nil && x.ExpiresAt > 0 && x.ExpiresAt <= now {
			continue
		}
		out = append(out, portStatus(x))
	}
	for i := range e.Combat.Effects {
		x := &e.Combat.Effects[i]
		c, ok := s.carrierOf(x)
		if !ok || (x.ExpiresAt > 0 && x.ExpiresAt <= now) {
			continue
		}
		state, ok := c.ExportCarry(s.apiInstance(e, x))
		if !ok {
			continue
		}
		ps := portStatus(status.Saved{Status: x.Status, Effect: x.Effect, Skill: x.Skill, Stacks: x.Stacks, Value: x.Value,
			AppliedAt: x.AppliedAt, ExpiresAt: x.ExpiresAt, FromSelf: x.Source == e.ID, Ticked: x.Ticked, Interval: x.Interval,
			Handler: x.Handler})
		ps.HandlerState = state
		out = append(out, ps)
	}
	return out
}

func portStatus(x status.Saved) port.Status {
	return port.Status{Status: x.Status, Effect: x.Effect, Skill: string(x.Skill), Stacks: x.Stacks, Value: x.Value,
		AppliedUnixMs: int64(x.AppliedAt), ExpiresUnixMs: int64(x.ExpiresAt), FromSelf: x.FromSelf, Dot: x.Dot,
		Ticked: x.Ticked, IntervalMs: int64(x.Interval), Handler: x.Handler}
}

// dropCarried takes out of e, without OnExpire, the handler instances a
// map change carries (savedStatuses exported them just before).
func (s *Scene) dropCarried(e *entity.Entity) {
	kept := e.Combat.Effects[:0]
	for i := range e.Combat.Effects {
		x := e.Combat.Effects[i]
		if c, ok := s.carrierOf(&x); ok {
			if _, carry := c.ExportCarry(s.apiInstance(e, &x)); carry {
				continue
			}
		}
		kept = append(kept, x)
	}
	if len(kept) != len(e.Combat.Effects) {
		clear(e.Combat.Effects[len(kept):])
		e.Combat.Effects = kept
		s.effectsChanged(e)
	}
}

// restoreStatuses puts e's saved statuses back at t: expired ones are
// dropped, the others keep their absolute expiry; a carried handler
// instance is handed to its handler's ImportCarry (refused: dropped).
func (s *Scene) restoreStatuses(t zone.Tick, e *entity.Entity, saved []port.Status) {
	if len(saved) == 0 {
		return
	}
	in := make([]status.Saved, 0, len(saved))
	for _, x := range saved {
		in = append(in, status.Saved{Status: x.Status, Effect: x.Effect, Skill: build.SkillID(x.Skill), Stacks: x.Stacks,
			Value: x.Value, AppliedAt: num.Millis(x.AppliedUnixMs), ExpiresAt: num.Millis(x.ExpiresUnixMs), FromSelf: x.FromSelf,
			Dot: x.Dot, Ticked: x.Ticked, Interval: num.Millis(x.IntervalMs), Handler: x.Handler})
	}
	first := len(e.Combat.Effects)
	s.fight.effectSeq = e.Combat.Restore(in, t.At, e.ID, s.fight.effectSeq)
	s.importCarried(e, first, saved)
	s.effectsChanged(e)
}

// importCarried hands the handler instances restored from index first on
// to their handlers' ImportCarry; a refused or unknown one is removed.
func (s *Scene) importCarried(e *entity.Entity, first int, saved []port.Status) {
	state := make(map[string][]byte, len(saved))
	for _, x := range saved {
		if x.Handler != "" {
			state[x.Effect] = x.HandlerState
		}
	}
	kept := e.Combat.Effects[:first]
	for _, x := range e.Combat.Effects[first:] {
		if x.Handler == "" {
			kept = append(kept, x)
			continue
		}
		if err := s.importOne(e, &x, state[x.Effect]); err != nil {
			s.failed("ImportCarry", x.Handler, e.ID, err)
			continue
		}
		kept = append(kept, x)
	}
	clear(e.Combat.Effects[len(kept):])
	e.Combat.Effects = kept
}

func (s *Scene) importOne(e *entity.Entity, x *entity.Effect, state []byte) error {
	if s.cfg.Behaviors == nil {
		return fmt.Errorf("no content modules for handler %s", x.Handler)
	}
	h, ok := s.cfg.Behaviors.Effect(api.HandlerID(x.Handler))
	if !ok {
		return fmt.Errorf("handler %s not registered", x.Handler)
	}
	c, ok := h.(api.Carrier)
	if !ok {
		return fmt.Errorf("handler %s cannot import", x.Handler)
	}
	return c.ImportCarry(s.apiInstance(e, x), state)
}

// savedShields are the carried shields still running at now.
func savedShields(in []combat.Shield, now num.Millis) []port.Shield {
	var out []port.Shield
	for _, sh := range in {
		if sh.ExpiresAt > 0 && sh.ExpiresAt <= now {
			continue
		}
		out = append(out, port.Shield{ID: sh.ID, Kind: sh.Kind, Remaining: sh.Remaining, ExpiresUnixMs: int64(sh.ExpiresAt)})
	}
	return out
}

// restoredShields converts saved shields back.
func restoredShields(in []port.Shield) []combat.Shield {
	out := make([]combat.Shield, 0, len(in))
	for _, sh := range in {
		out = append(out, combat.Shield{ID: sh.ID, Kind: sh.Kind, Remaining: sh.Remaining, ExpiresAt: num.Millis(sh.ExpiresUnixMs)})
	}
	return out
}
