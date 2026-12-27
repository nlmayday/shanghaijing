package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Two-stage skills (P2-F04, ISS-353; the machine keeps the windows in
// entity.Combat.Recasts). The player hears SkillRecastWindow (private) in
// the tick its window opens (the first stage's commit, expires_at the
// absolute expiry) and in the tick it closes (expires_at 0), together with
// the CooldownSync of the cooldown that starts then: at the second stage's
// submission or at the expiry, whichever comes first (总指挥 2026-12-26).

// recastWindow tells player e its window of skill opened (expires > 0) or
// closed (expires 0).
func (s *Scene) recastWindow(t zone.Tick, e *entity.Entity, skill string, expires num.Millis) {
	if e.Kind != entity.Player {
		return
	}
	s.Emit(t, wsync.Event{Subject: e.ID, Private: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_SkillRecastWindow{
		SkillRecastWindow: &pb.SkillRecastWindow{SkillId: skill, ExpiresAtUnixMs: int64(expires)}}}})
}

// recastClosed announces a window of skill that ended (its cooldown runs).
func (s *Scene) recastClosed(t zone.Tick, e *entity.Entity, skill string) {
	s.recastWindow(t, e, skill, 0)
	s.cooldownSync(t, e, build.SkillID(skill))
}

// expireRecasts ends every window that reached its expiry by the tick:
// the cooldown runs from the expiry itself.
func (s *Scene) expireRecasts(t zone.Tick) {
	for _, e := range s.ents.All() {
		for i := 0; i < len(e.Combat.Recasts); {
			w := e.Combat.Recasts[i]
			if t.At < w.ExpiresAt {
				i++
				continue
			}
			e.Combat.CloseRecast(w.Skill, w.ExpiresAt)
			s.recastClosed(t, e, w.Skill)
		}
	}
}

// closeRecastsOnLeave ends e's windows as it leaves the map (跨地图返回
// 失败, 02_requirements/04 §8.2 WLY-F2): the cooldowns start now and go
// into the exported state.
func closeRecastsOnLeave(e *entity.Entity, now num.Millis) {
	for len(e.Combat.Recasts) > 0 {
		e.Combat.CloseRecast(e.Combat.Recasts[0].Skill, now)
	}
}

// closeRecastsOnDeath ends e's windows as it dies (总指挥 2026-12-27,
// ISS-353④: no doomed second-stage button after the respawn): like leaving
// the map, the cooldowns start at the death, and the player hears each
// window close with its cooldown.
func (s *Scene) closeRecastsOnDeath(t zone.Tick, e *entity.Entity) {
	for len(e.Combat.Recasts) > 0 {
		w := e.Combat.Recasts[0]
		e.Combat.CloseRecast(w.Skill, t.At)
		s.recastClosed(t, e, w.Skill)
	}
}

// recastOnCommit announces what a commit did to a two-stage skill and
// reports whether the commit's cooldown is announced here (a first stage
// opened its window: no cooldown yet; a second stage's cooldown went out
// at its submission).
func (s *Scene) recastOnCommit(t zone.Tick, e *entity.Entity, c *entity.Casting, opened bool) bool {
	if opened {
		if w, ok := e.Combat.RecastOf(string(c.Skill)); ok {
			s.recastWindow(t, e, w.Skill, w.ExpiresAt)
		}
		return true
	}
	return c.Stage2
}
