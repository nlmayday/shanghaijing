package scene

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// HasEffect reports whether e carries an instance of effects row effect.
func (c *kctx) HasEffect(id api.EntityID, effect api.EffectID) bool {
	return false
}

// RefreshStatus restarts Self's timed instances of status st on id.
func (c *kctx) RefreshStatus(id api.EntityID, st api.StatusID) (bool, error) {
	return false, nil
}

// ReduceCooldown brings Self's cooldown of skill forward by d.
func (c *kctx) ReduceCooldown(skill api.SkillID, d num.Millis) (num.Millis, error) {
	return 0, nil
}
