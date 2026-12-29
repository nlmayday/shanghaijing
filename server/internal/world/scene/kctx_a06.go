package scene

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// HP implements api.Context: e's current HP and its combat panel's max HP
// (P2-A06).
func (c *kctx) HP(id api.EntityID) (hp, maxHP int64, ok bool) {
	e, found := c.ent(id)
	if !found {
		return 0, 0, false
	}
	return e.Combat.HP, stat(e, attr.StatHPMax), true
}
