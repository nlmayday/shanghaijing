package scene

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/hit"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Context capabilities added for P2-F04 (御兽): node checks, mark refresh,
// cooldown reduction and repeated strikes.

// HasEffect reports whether e carries an instance of effects row effect
// (a mounted node passive among them).
func (c *kctx) HasEffect(id api.EntityID, effect api.EffectID) bool {
	e, ok := c.ent(id)
	if !ok {
		return false
	}
	return slices.ContainsFunc(e.Combat.Effects, func(x entity.Effect) bool { return x.Effect == string(effect) })
}

// RefreshStatus restarts Self's timed instances of status st on id from
// their own rows' duration_ms; the change reaches observers through the
// effect downlink (the expiry is part of the instance's mark).
func (c *kctx) RefreshStatus(id api.EntityID, st api.StatusID) (bool, error) {
	if err := c.settling(); err != nil {
		return false, err
	}
	e, err := c.living(id)
	if err != nil {
		return false, err
	}
	if err := c.s.derivedOK(c.t, c.self); err != nil {
		return false, err
	}
	refreshed := false
	for i := range e.Combat.Effects {
		x := &e.Combat.Effects[i]
		if x.Status != string(st) || x.Source != c.self.ID || x.ExpiresAt == 0 {
			continue
		}
		d, ok := c.s.cfg.Skills.Book().Effect(x.Effect)
		if !ok || d.Duration <= 0 {
			continue
		}
		x.ExpiresAt = c.t.At + d.Duration
		refreshed = true
	}
	return refreshed, nil
}

// ReduceCooldown brings Self's running cooldown of skill forward by d,
// never before now, and sends the player the new one.
func (c *kctx) ReduceCooldown(skill api.SkillID, d num.Millis) (num.Millis, error) {
	if d < 0 {
		return 0, fmt.Errorf("scene: negative cooldown reduction %d of %s", d, skill)
	}
	if err := c.s.derivedOK(c.t, c.self); err != nil {
		return 0, err
	}
	cd, ok := c.self.Combat.CooldownOf(string(skill))
	if !ok || cd.ReadyAt <= c.t.At {
		return 0, nil
	}
	cd.ReadyAt = max(cd.ReadyAt-d, c.t.At)
	c.self.Combat.SetCooldown(cd)
	c.s.cooldownSync(c.t, c.self, skill)
	if cd.ReadyAt == c.t.At {
		return 0, nil
	}
	return cd.ReadyAt, nil
}

// FollowUp queues one more generic settlement of the current cast on
// target, delay from now, with a hit sequence of its own (flights lands
// it).
func (c *kctx) FollowUp(target api.EntityID, delay num.Millis) error {
	if c.fr == nil || c.fr.cast == nil {
		return errNoCast
	}
	if delay < 0 {
		return fmt.Errorf("scene: negative follow-up delay %d", delay)
	}
	tgt, err := c.living(target)
	if err != nil {
		return err
	}
	k := *c.fr.cast
	k.NWatched, k.Hits = 0, nil
	c.s.fight.shots = append(c.s.fight.shots, shot{seq: c.fr.nextSeq(), attacker: c.self.ID, target: tgt.ID,
		from: tgt.Move.Pos(), land: c.t.At + delay, cast: k, follow: true})
	return nil
}

// landFollowUp settles a due follow-up hit: the generic settlement of its
// cast on the target, unless the caster or the target is dead or gone,
// the target walks home or is no longer hostile, or a player caster no
// longer sees it (总指挥裁定 ISS-374: 失去目标, the strike is cancelled).
func (s *Scene) landFollowUp(t zone.Tick, sh *shot) {
	e, okA := s.ents.Get(sh.attacker)
	tgt, okT := s.ents.Get(sh.target)
	if !okA || !okT || !e.Alive || !tgt.Alive || tgt.Returning() || !hit.Hostile(e, tgt) || !s.sees(e, tgt) {
		return
	}
	fr := frame{cast: &sh.cast, entry: s.entry(&sh.cast.Contract), hitTarget: tgt.ID, hitSeq: sh.seq, base: sh.seq}
	s.settleDefault(t, e, &fr, tgt, nil)
}

// sees reports whether a player e has tgt in view; entities without views
// (monsters, a scene without view tracking) see everything on the map.
func (s *Scene) sees(e, tgt *entity.Entity) bool {
	if s.views == nil || e.Kind != entity.Player {
		return true
	}
	return slices.Contains(s.Visible(e), aoi.ID(tgt.ID))
}
