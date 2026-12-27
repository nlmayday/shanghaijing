package world

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/world/observe"
)

// bindObservations reads the hold-to-observe interactions (P2-A21): every
// listed monster must be a monster template the spawner knows (a personal
// unit's quest_personal template or a wild one).
func (r *Runtime) bindObservations(src bind.Source, _ Options) error {
	set, err := observe.SetFrom(src.ActiveRows(observe.Table))
	if err != nil {
		return fmt.Errorf("world: %w", err)
	}
	for _, d := range set.Defs() {
		for _, m := range d.Monsters {
			if _, ok := r.tpls[m]; !ok {
				return fmt.Errorf("world: %w: observation %s monster %s is not an active monster template",
					observe.ErrConfig, d.ID, m)
			}
		}
	}
	r.observations = set
	return nil
}
