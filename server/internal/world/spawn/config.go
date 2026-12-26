package spawn

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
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
	// Node is node_lo, the strength node the monster is born at unless its
	// pool sets a spawn node (10 §2; At).
	Node build.Node
	// NodeHi is node_hi: a pool's spawn node lies in [Node, NodeHi].
	NodeHi build.Node
	// MoveSpeed is move_speed_mm_s.
	MoveSpeed int64
	// Aggro and Leash are aggro_m and leash_m (P1-A14).
	Aggro, Leash num.Millimetres
	// Skills are skill_ids in configuration order: the monster's attacks
	// (10 §4), every one of which the AI may cast (ISS-316). Shared by the
	// template's monsters, read only.
	Skills []build.SkillID
	// ArtID is art_id, the codex art resource ID (EntityAppearance.art_id);
	// empty when the row has none.
	ArtID string
	// HPOverride is hp_fp_override: the template's own HP coefficient (× the
	// node attack anchor) in place of its rank's; 0 = the rank's.
	HPOverride num.RatioFP
}

// TemplatesFrom parses monster_templates rows. The caller chooses the row
// set (ActiveRows at runtime; m101–m103 are still draft, see P1-A13).
func TemplatesFrom(rows []map[string]any) (map[string]Template, error) {
	out := make(map[string]Template, len(rows))
	for _, r := range rows {
		id, _ := r["id"].(string)
		rank, _ := r["rank"].(string)
		node, _ := r["node_lo"].(int64)
		hi, _ := r["node_hi"].(int64)
		if id == "" || rank == "" || node <= 0 {
			return nil, fmt.Errorf("%w: %s row %q: id, rank and node_lo required", ErrConfig, templatesTable, id)
		}
		speed, _ := r["move_speed_mm_s"].(int64)
		name, _ := r["display_name_key"].(string)
		art, _ := r["art_id"].(string)
		aggro, _ := r["aggro_m"].(int64)
		leash, _ := r["leash_m"].(int64)
		hpFP, _ := r["hp_fp_override"].(int64)
		skills, err := skillIDs(r["skill_ids"])
		if err != nil {
			return nil, fmt.Errorf("%w: %s row %q: %w", ErrConfig, templatesTable, id, err)
		}
		out[id] = Template{ID: id, NameKey: name, Rank: rank, Node: build.Node(node), NodeHi: build.Node(hi), MoveSpeed: speed,
			Aggro: num.Millimetres(aggro * 1000), Leash: num.Millimetres(leash * 1000), Skills: skills, ArtID: art, HPOverride: num.RatioFP(hpFP)}
	}
	return out, nil
}

// At is the template as a pool with spawn node n builds it: born at n, or
// at node_lo when n is 0 (bind.ResolveSpawnNode). The receiver is a copy;
// the shared template is not modified.
func (t Template) At(n build.Node) Template {
	t.Node = bind.ResolveSpawnNode(n, t.Node)
	return t
}

// skillIDs reads skill_ids; nil when there are none.
func skillIDs(v any) ([]build.SkillID, error) {
	ids, _ := v.([]any)
	if len(ids) == 0 {
		return nil, nil
	}
	out := make([]build.SkillID, 0, len(ids))
	for _, x := range ids {
		s, _ := x.(string)
		if s == "" {
			return nil, fmt.Errorf("skill_ids entry %v is not a skill ID", x)
		}
		out = append(out, build.SkillID(s))
	}
	return out, nil
}

// Pool is one spawn_groups row placed on a map.
type Pool struct {
	ID       string
	Monsters []string // monster_pool, template IDs
	// Node is spawn_node: the strength node the pool's monsters are born
	// at, within each one's [node_lo, node_hi]; 0 = each template's node_lo
	// (10 §2; 总指挥 2026-12-26).
	Node    build.Node
	Circles []mapdata.Circle
	// AliveLimit is alive_limit: the pool tops up to it, never above.
	AliveLimit int
	// ReturnRadius is return_radius_m (P1-A14 leash home).
	ReturnRadius num.Millimetres
	// Window is respawn_window_ref: a dead monster's replacement spawns
	// at death + a uniform draw in [Lo, Hi]. A reference to a single value
	// is a fixed delay, Lo = Hi (the tutorial pool's
	// QUEST-TUTORIAL-V1/target_respawn_ms, ISS-330).
	Window struct{ Lo, Hi num.Millis }
	// SafeMargin is safe_zone_margin_ref: this pool's distance from a safe
	// zone, replacing the placement's global margin; 0 = the global one.
	// Only the tutorial pool sets it (ISS-330, controller 2026-12-25:
	// 14§7.2 puts the tutorial fox near the start).
	SafeMargin num.Millimetres
	// Budget is budget.cap_ref: spawns per clock hour per line; when it is
	// used up spawns are deferred to the next hour (on_exhausted DEFER),
	// whatever the population (scale_with_population false).
	Budget int64
	// Dummies and DummyHP are training_dummies (dev training spot): that
	// many still training dummies with that HP are placed in the pool's
	// circles on the first step; they revive in place after death and are
	// never replaced.
	Dummies int
	DummyHP int64
	// MinSpacing is min_spacing_m (ISS-305④ density plan 2): a new monster
	// keeps this far from the pool's own living monsters; 0 = no rule.
	// Other pools' monsters and players only keep the global clearance.
	MinSpacing num.Millimetres
	// OnePerPoint is one_per_point (ISS-305④ density plan 1, 03_content/10
	// §5.1 "随机取合法空点"): each circle is a fixed spawn point holding at
	// most one living monster of the pool; a monster keeps its point until
	// it dies, wherever it wanders.
	OnePerPoint bool
	// DevOnly marks a dev_only pool (the dev training spot); it keeps the
	// safe-zone margin like every pool (ISS-304).
	DevOnly bool
	// Route is a patrol pool's route (patrol_route_id, P2-A10; 03_content
	// /10 §5.1 稀有巡游): its monsters spawn on a route vertex (Circles are
	// the vertices, RoutePoints), patrol it and leash to ReturnRadius off
	// it. Shared with the map, read only.
	Route []geom.Pt
}

// DummyBuilder builds the training dummies of pools with Dummies.
type DummyBuilder interface {
	TrainingDummy(at geom.Pt, hp int64) (entity.Entity, error)
}

// Circles answers a pool point ID with its map circle and a route ID with
// its enabled polyline (mapdata.Map).
type Circles interface {
	SpawnCircle(id string) (mapdata.Circle, bool)
	Route(id string) ([]geom.Pt, bool)
}

// RoutePoints are the spawn points of a patrol route: one zero-radius
// circle per vertex, ID "<route>#<index>".
func RoutePoints(routeID string, pts []geom.Pt) []mapdata.Circle {
	out := make([]mapdata.Circle, len(pts))
	for i, p := range pts {
		out[i] = mapdata.Circle{ID: fmt.Sprintf("%s#%d", routeID, i), Center: p, Enabled: true}
	}
	return out
}

// PoolsFrom reads the spawn_groups rows of mapID with their circles that
// apply to the deployment environment env.
func PoolsFrom(src bind.Source, mapID string, m Circles, env string) ([]Pool, error) {
	res := bind.Resolver{Src: src}
	var out []Pool
	for _, r := range src.ActiveRows(groupsTable) {
		if r["map_id"] != mapID || !inScope(r, env) {
			continue
		}
		if devOnly(r) && !devEnvs[env] {
			return nil, fmt.Errorf("%w: dev_only pool %v would load in %s", ErrConfig, r["id"], env)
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
	p := Pool{ID: id, Node: bind.GroupSpawnNode(r)}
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
	if rid, _ := r["patrol_route_id"].(string); rid != "" {
		pts, ok := m.Route(rid)
		if !ok || len(pts) < 2 {
			return Pool{}, fmt.Errorf("%w: pool %s patrol route %s not an enabled route of the map", ErrConfig, id, rid)
		}
		p.Route = pts
		p.Circles = append(p.Circles, RoutePoints(rid, pts)...)
	}
	w, err := window(res, r)
	if err != nil || len(w) != 2 || w[0] < 0 || w[1] < w[0] {
		return Pool{}, fmt.Errorf("%w: pool %s respawn window %v: %v", ErrConfig, id, w, err)
	}
	p.Window.Lo, p.Window.Hi = num.Millis(w[0]), num.Millis(w[1])
	if ref, _ := r["safe_zone_margin_ref"].(string); ref != "" {
		mm, err := res.Metres(ref)
		if err != nil || mm <= 0 {
			return Pool{}, fmt.Errorf("%w: pool %s safe zone margin %d: %v", ErrConfig, id, mm, err)
		}
		p.SafeMargin = num.Millimetres(mm)
	}
	b, _ := r["budget"].(map[string]any)
	if b["on_exhausted"] != onExhaustedDefer || b["unit"] != unitPerHour || b["scale_with_population"] != false {
		return Pool{}, fmt.Errorf("%w: pool %s budget %v: only DEFER, PER_HOUR_PER_LINE, not scaled", ErrConfig, id, b)
	}
	capRef, _ := b["cap_ref"].(string)
	if p.Budget, err = res.Int(capRef); err != nil {
		return Pool{}, fmt.Errorf("%w: pool %s budget: %w", ErrConfig, id, err)
	}
	if d, ok := r["training_dummies"].(map[string]any); ok {
		count, _ := d["count"].(int64)
		hp, _ := d["hp_max"].(int64)
		p.Dummies, p.DummyHP = int(count), hp
	}
	spacing, _ := r["min_spacing_m"].(int64)
	p.MinSpacing, p.DevOnly = num.Millimetres(spacing*1000), devOnly(r)
	p.OnePerPoint, _ = r["one_per_point"].(bool)
	return p, p.validate()
}

// window reads respawn_window_ref as [Lo, Hi]: a two-value parameter, or a
// single value meaning a fixed delay.
func window(res bind.Resolver, r map[string]any) ([]int64, error) {
	ref, _ := r["respawn_window_ref"].(string)
	if v, err := res.Value(ref); err == nil {
		if _, list := v.([]any); !list {
			n, err := res.Int(ref)
			return []int64{n, n}, err
		}
	}
	return res.Ints(ref)
}

// devEnvs are the environments dev_only pools may load in.
var devEnvs = map[string]bool{"dev": true, "test": true}

// devOnly reports a row tagged dev_only (the dev training spot).
func devOnly(r map[string]any) bool {
	for _, t := range anyList(r["tags"]) {
		if t == "dev_only" {
			return true
		}
	}
	return false
}

// inScope reports whether a row's environment_scope lists env (a row
// without the field applies everywhere).
func inScope(r map[string]any, env string) bool {
	scope, ok := r["environment_scope"]
	if !ok {
		return true
	}
	for _, e := range anyList(scope) {
		if e == env {
			return true
		}
	}
	return false
}

// RowsInScope keeps the rows that apply to the deployment environment env:
// those whose environment_scope lists it, and never a dev_only row outside
// dev and test whatever its scope says (a monster template of the dev
// training spot must not exist in staging or production; CFG-CHK-025
// reports the misconfiguration at data-check time). The input is not
// modified.
func RowsInScope(rows []map[string]any, env string) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		if inScope(r, env) && (devEnvs[env] || !devOnly(r)) {
			out = append(out, r)
		}
	}
	return out
}

func (p Pool) validate() error {
	if p.ID == "" || p.AliveLimit <= 0 || len(p.Monsters) == 0 || len(p.Circles) == 0 || p.Budget <= 0 {
		return fmt.Errorf("%w: pool %q needs an alive limit, monsters, points and a budget", ErrConfig, p.ID)
	}
	if p.Node < 0 {
		return fmt.Errorf("%w: pool %q spawn node %d", ErrConfig, p.ID, p.Node)
	}
	if p.MinSpacing < 0 || p.SafeMargin < 0 {
		return fmt.Errorf("%w: pool %q min spacing %d", ErrConfig, p.ID, p.MinSpacing)
	}
	if p.OnePerPoint && p.AliveLimit > len(p.Circles) {
		return fmt.Errorf("%w: pool %q alive limit %d exceeds its %d points (one monster per point)", ErrConfig, p.ID, p.AliveLimit, len(p.Circles))
	}
	if p.Dummies < 0 || (p.Dummies > 0 && p.DummyHP <= 0) {
		return fmt.Errorf("%w: pool %q training dummies %d need a positive HP", ErrConfig, p.ID, p.Dummies)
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
