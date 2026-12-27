package entity

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// RecastWindow is an open second-stage window of a two-stage skill
// (P2-F04, ISS-353; SkillRecastWindow): the first stage's commit opened
// it at the recorded Point; it ends at the absolute ExpiresAt or at the
// second stage, whichever comes first, and only then does the skill's
// cooldown of length Cooldown (fixed at the first stage's commit, 05
// §10.4) start (总指挥 2026-12-26).
type RecastWindow struct {
	Skill     string
	ExpiresAt num.Millis
	Point     geom.Pt
	Cooldown  num.Millis
}

// RecastOf returns the open window of skill id.
func (c *Combat) RecastOf(id string) (RecastWindow, bool) {
	for _, w := range c.Recasts {
		if w.Skill == id {
			return w, true
		}
	}
	return RecastWindow{}, false
}

// OpenRecast records w, replacing the skill's previous window.
func (c *Combat) OpenRecast(w RecastWindow) {
	for i := range c.Recasts {
		if c.Recasts[i].Skill == w.Skill {
			c.Recasts[i] = w
			return
		}
	}
	c.Recasts = append(c.Recasts, w)
}

// CloseRecast ends the window of skill id and starts its cooldown at at;
// false when none was open.
func (c *Combat) CloseRecast(id string, at num.Millis) (RecastWindow, bool) {
	for i, w := range c.Recasts {
		if w.Skill != id {
			continue
		}
		c.Recasts = append(c.Recasts[:i:i], c.Recasts[i+1:]...)
		c.SetCooldown(Cooldown{Skill: id, ReadyAt: at + w.Cooldown, Total: w.Cooldown})
		return w, true
	}
	return RecastWindow{}, false
}
