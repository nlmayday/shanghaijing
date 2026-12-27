package world

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/personal"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

// personalMarkerType is the map marker type of personal unit triggers
// (quest/personal_units.trigger_marker_id, x-map-ref markers/EVENT).
const personalMarkerType = "EVENT"

// bindPersonal reads the personal quest units (P2-A20) and resolves those
// of the run maps: the monster is a quest_personal template the spawner
// knows, no spawn pool draws a quest_personal template, and the trigger is
// one of the map's EVENT markers. Units of maps not run here are skipped.
func (r *Runtime) bindPersonal(src bind.Source, opt Options) error {
	set, err := personal.SetFrom(src.ActiveRows(personal.Table))
	if err != nil {
		return fmt.Errorf("world: %w", err)
	}
	tagged := map[string]bool{}
	for _, row := range spawn.RowsInScope(src.ActiveRows(monsterTemplates), opt.environment()) {
		if id, _ := row["id"].(string); personal.Tagged(row) {
			tagged[id] = true
		}
	}
	r.personal = map[port.MapID][]scene.PersonalUnit{}
	for _, id := range r.order {
		mr := r.maps[id]
		if err := mr.noPersonalInPools(tagged); err != nil {
			return err
		}
		for _, d := range set.ForMap(string(id)) {
			u, err := mr.personalUnit(d, r.tpls, tagged)
			if err != nil {
				return err
			}
			r.personal[id] = append(r.personal[id], u)
		}
	}
	return nil
}

// noPersonalInPools refuses a spawn pool of mr drawing a quest_personal
// template: personal units never take a pool's place or budget.
func (mr *mapRuntime) noPersonalInPools(tagged map[string]bool) error {
	for _, p := range mr.pools {
		if i := slices.IndexFunc(p.Monsters, func(m string) bool { return tagged[m] }); i >= 0 {
			return fmt.Errorf("world: %w: spawn pool %s draws quest_personal template %s", personal.ErrConfig, p.ID, p.Monsters[i])
		}
	}
	return nil
}

// personalUnit resolves d on mr.
func (mr *mapRuntime) personalUnit(d personal.Def, tpls map[string]spawn.Template, tagged map[string]bool) (scene.PersonalUnit, error) {
	tpl, ok := tpls[d.Monster]
	if !ok || !tagged[d.Monster] {
		return scene.PersonalUnit{}, fmt.Errorf("world: %w: personal unit %s monster %s is not an active %s template",
			personal.ErrConfig, d.ID, d.Monster, personal.Tag)
	}
	mk, ok := mr.in.Map.Marker(d.Trigger)
	if !ok || mk.Type != personalMarkerType {
		return scene.PersonalUnit{}, fmt.Errorf("world: %w: personal unit %s trigger %s is not an %s marker of %s",
			personal.ErrConfig, d.ID, d.Trigger, personalMarkerType, d.Map)
	}
	return scene.PersonalUnit{Def: d, Center: geom.Pt(mk.Center), Template: tpl}, nil
}
