package spawn

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// Configuration tables the pools come from.
const (
	templatesTable = "monster/monster_templates"
	groupsTable    = "world/spawn_groups"
	// onExhaustedDefer is budget.on_exhausted DEFER (09 §6 第 4 条).
	onExhaustedDefer = "DEFER"
	// unitPerHour is budget.unit PER_HOUR_PER_LINE.
	unitPerHour = "PER_HOUR_PER_LINE"
)

// ErrConfig: a template or pool row the spawner cannot use.
var ErrConfig = errors.New("spawn: invalid configuration")

// Template is what spawning reads of a monster_templates row.
type Template struct {
	ID      string
	NameKey string
	// Rank is the tier of the monster model (10 §2) and EntityAppearance.rank.
	Rank string
	// Node is the strength node the monster is born at (node_lo; 10 §2).
	Node build.Node
	// MoveSpeed is move_speed_mm_s.
	MoveSpeed int64
	// Aggro and Leash are aggro_m and leash_m (P1-A14).
	Aggro, Leash num.Millimetres
	// Skill is the first of skill_ids, the monster's attack (10 §4).
	Skill build.SkillID
}

// TemplatesFrom parses monster_templates rows. The caller chooses the row
// set (ActiveRows at runtime; m101–m103 are still draft, see P1-A13).
func TemplatesFrom(rows []map[string]any) (map[string]Template, error) {
	out := make(map[string]Template, len(rows))
	for _, r := range rows {
		id, _ := r["id"].(string)
		rank, _ := r["rank"].(string)
		node, _ := r["node_lo"].(int64)
		if id == "" || rank == "" || node <= 0 {
			return nil, fmt.Errorf("%w: %s row %q: id, rank and node_lo required", ErrConfig, templatesTable, id)
		}
		speed, _ := r["move_speed_mm_s"].(int64)
		name, _ := r["display_name_key"].(string)
		aggro, _ := r["aggro_m"].(int64)
		leash, _ := r["leash_m"].(int64)
		var skill build.SkillID
		if ids, _ := r["skill_ids"].([]any); len(ids) > 0 {
			s, _ := ids[0].(string)
			skill = build.SkillID(s)
		}
		out[id] = Template{ID: id, NameKey: name, Rank: rank, Node: build.Node(node), MoveSpeed: speed,
			Aggro: num.Millimetres(aggro * 1000), Leash: num.Millimetres(leash * 1000), Skill: skill}
	}
	return out, nil
}

// Pool is one spawn_groups row placed on a map.
type Pool struct {
	ID       string
	Monsters []string // monster_pool, template IDs
	Circles  []mapdata.Circle
	// AliveLimit is alive_limit: the pool tops up to it, never above.
	AliveLimit int
	// ReturnRadius is return_radius_m (P1-A14 leash home).
	ReturnRadius num.Millimetres
	// Window is respawn_window_ref: a dead monster's replacement spawns
	// at death + a uniform draw in [Lo, Hi].
	Window struct{ Lo, Hi num.Millis }
	// Budget is budget.cap_ref: spawns per clock hour per line; when it is
	// used up spawns are deferred to the next hour (on_exhausted DEFER),
	// whatever the population (scale_with_population false).
	Budget int64
}

// Circles answers a pool point ID with its map circle (mapdata.Map).
type Circles interface {
	SpawnCircle(id string) (mapdata.Circle, bool)
}

// PoolsFrom reads the spawn_groups rows of mapID with their circles.
func PoolsFrom(src bind.Source, mapID string, m Circles) ([]Pool, error) {
	res := bind.Resolver{Src: src}
	var out []Pool
	for _, r := range src.ActiveRows(groupsTable) {
		if r["map_id"] != mapID {
			continue
		}
		p, err := poolFrom(res, r, m)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func poolFrom(res bind.Resolver, r map[string]any, m Circles) (Pool, error) {
	id, _ := r["id"].(string)
	p := Pool{ID: id}
	limit, _ := r["alive_limit"].(int64)
	radius, _ := r["return_radius_m"].(int64)
	p.AliveLimit, p.ReturnRadius = int(limit), num.Millimetres(radius*1000)
	p.Monsters = anyList(r["monster_pool"])
	for _, pt := range anyList(r["points"]) {
		c, ok := m.SpawnCircle(pt)
		if !ok {
			return Pool{}, fmt.Errorf("%w: pool %s point %s not on the map", ErrConfig, id, pt)
		}
		p.Circles = append(p.Circles, c)
	}
	ref, _ := r["respawn_window_ref"].(string)
	w, err := res.Ints(ref)
	if err != nil || len(w) != 2 || w[0] < 0 || w[1] < w[0] {
		return Pool{}, fmt.Errorf("%w: pool %s respawn window %v: %v", ErrConfig, id, w, err)
	}
	p.Window.Lo, p.Window.Hi = num.Millis(w[0]), num.Millis(w[1])
	b, _ := r["budget"].(map[string]any)
	if b["on_exhausted"] != onExhaustedDefer || b["unit"] != unitPerHour || b["scale_with_population"] != false {
		return Pool{}, fmt.Errorf("%w: pool %s budget %v: only DEFER, PER_HOUR_PER_LINE, not scaled", ErrConfig, id, b)
	}
	capRef, _ := b["cap_ref"].(string)
	if p.Budget, err = res.Int(capRef); err != nil {
		return Pool{}, fmt.Errorf("%w: pool %s budget: %w", ErrConfig, id, err)
	}
	return p, p.validate()
}

func (p Pool) validate() error {
	if p.ID == "" || p.AliveLimit <= 0 || len(p.Monsters) == 0 || len(p.Circles) == 0 || p.Budget <= 0 {
		return fmt.Errorf("%w: pool %q needs an alive limit, monsters, points and a budget", ErrConfig, p.ID)
	}
	return nil
}

func anyList(v any) []string {
	items, _ := v.([]any)
	out := make([]string, 0, len(items))
	for _, it := range items {
		if s, ok := it.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
