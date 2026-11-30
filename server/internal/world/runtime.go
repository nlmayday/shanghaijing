package world

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/ai"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/death"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata/nav"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Configuration names the runtime reads directly.
const (
	newCharacterSpawnSet = "NEW-CHARACTER-SPAWN-V1"
	monsterTemplates     = "monster/monster_templates"
	classesTable         = "class/classes"
	realmNodesTable      = "realm/realm_nodes"
)

// MapInput is one map the runtime runs: its loaded bake and the bake's
// content hash (WorldSnapshot.map_content_hash).
type MapInput struct {
	Map         *mapdata.Map
	ContentHash string
}

// Options are the assembly choices that are not configuration.
type Options struct {
	Maps []MapInput
	// TemplateRows are the monster_templates rows spawn pools may use; nil
	// takes the active rows (DEC-2026-135②: the spawner reads no drafts;
	// tests may pass draft rows explicitly).
	TemplateRows []map[string]any
	// DebugUnlock allows GM debug unlocks (formal builds: false,
	// DEC-2026-106①).
	DebugUnlock bool
	// Placement overrides the spawn point placeholders (zero: the
	// spawn.DefaultPlacement placeholders until WORLD-RUNTIME-V1 has keys).
	Placement spawn.Placement
	// DownlinkBudget overrides the per-tick downlink budget (0: the
	// sync placeholder until WORLD-RUNTIME-V1 has the key).
	DownlinkBudget int
}

// Runtime is the formally wired world: every map's scene configuration
// from the configuration snapshot (P1-A16 assembly of A08–A15).
type Runtime struct {
	rt       bind.WorldRuntime
	hash     string
	bundle   bind.Bundle
	book     *cast.Book
	base     attrs.Base
	debug    bool
	node     build.Node
	manuals  map[build.ClassID]build.ManualID
	guard    move.GuardRules
	session  session.Rules
	respawn  death.Rules
	factory  spawn.Factory
	tpls     map[string]spawn.Template
	place    spawn.Placement
	budget   int
	spawnMap port.MapID
	spawnPt  string
	maps     map[port.MapID]*mapRuntime
	order    []port.MapID
}

// mapRuntime is one map's static part, shared by its instances.
type mapRuntime struct {
	in    MapInput
	mesh  *nav.Mesh
	pools []spawn.Pool
}

// Assemble wires the runtime from the configuration.
func Assemble(src bind.Source, opt Options) (*Runtime, error) {
	r := &Runtime{hash: src.Hash(), debug: opt.DebugUnlock, place: opt.Placement, budget: opt.DownlinkBudget,
		maps: map[port.MapID]*mapRuntime{}}
	steps := []func(bind.Source, Options) error{r.bindRules, r.bindCombat, r.bindCharacters, r.bindSpawns}
	for _, step := range steps {
		if err := step(src, opt); err != nil {
			return nil, fmt.Errorf("world: assemble: %w", err)
		}
	}
	if _, ok := r.maps[r.spawnMap]; !ok {
		return nil, fmt.Errorf("world: assemble: new character map %s is not run", r.spawnMap)
	}
	if _, ok := r.maps[r.spawnMap].in.Map.SpawnPoint(r.spawnPt); !ok {
		return nil, fmt.Errorf("world: assemble: spawn point %s not on %s", r.spawnPt, r.spawnMap)
	}
	return r, nil
}

func (r *Runtime) bindRules(src bind.Source, _ Options) error {
	var err error
	if r.rt, err = bind.BindWorldRuntime(src); err != nil {
		return err
	}
	ac, err := bind.BindAntiCheat(src)
	if err != nil {
		return err
	}
	if r.guard, err = move.GuardRulesFrom(ac, r.rt.TickHz); err != nil {
		return err
	}
	if r.session, err = session.RulesFrom(src); err != nil {
		return err
	}
	r.respawn, err = death.RulesFrom(src)
	return err
}

func (r *Runtime) bindCombat(src bind.Source, _ Options) error {
	r.bundle = bind.Bind(src)
	kit, _, err := bind.Timeline(src, r.bundle)
	if err != nil {
		return err
	}
	if r.base, err = attrs.BaseFrom(src, r.bundle); err != nil {
		return err
	}
	if r.book, err = cast.NewBook(src, r.bundle, kit); err != nil {
		return err
	}
	mx, _, err := bind.Matrix(src, r.bundle.Attr.Params)
	if err != nil {
		return err
	}
	r.factory = spawn.Factory{Matrix: mx, Realm: r.bundle.Realm.Params}
	return nil
}

// bindCharacters reads what a joining character is built from: the new
// character spawn (NEW-CHARACTER-SPAWN-V1, B09 note: read by the world),
// the initial realm node (lowest node, DEC-2026-108) and each class's first
// manual (P1 saves no manual).
func (r *Runtime) bindCharacters(src bind.Source, _ Options) error {
	res := bind.Resolver{Src: src}
	m, err := res.Value("param:" + newCharacterSpawnSet + "/new_character_spawn.map_id")
	if err != nil {
		return err
	}
	p, err := res.Value("param:" + newCharacterSpawnSet + "/new_character_spawn.spawn_point_id")
	if err != nil {
		return err
	}
	ms, _ := m.(string)
	ps, _ := p.(string)
	r.spawnMap, r.spawnPt = port.MapID(ms), ps
	for _, row := range src.ActiveRows(realmNodesTable) {
		n, ok := intOf(row["node_id"])
		if ok && (r.node == 0 || build.Node(n) < r.node) {
			r.node = build.Node(n)
		}
	}
	r.manuals = map[build.ClassID]build.ManualID{}
	for _, row := range src.ActiveRows(classesTable) {
		id, _ := row["class_id"].(string)
		if list, ok := row["manual_ids"].([]any); ok && len(list) > 0 {
			first, _ := list[0].(string)
			r.manuals[build.ClassID(id)] = build.ManualID(first)
		}
	}
	if r.spawnMap == "" || r.spawnPt == "" || r.node < 1 || len(r.manuals) == 0 {
		return errors.New("character rules incomplete (spawn, initial node or manuals)")
	}
	return nil
}

func intOf(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int64:
		return x, true
	case float64:
		return int64(x), x == float64(int64(x))
	case string:
		n, err := strconv.ParseInt(x, 10, 64)
		return n, err == nil
	}
	return 0, false
}

func (r *Runtime) bindSpawns(src bind.Source, opt Options) error {
	rows := opt.TemplateRows
	if rows == nil {
		rows = src.ActiveRows(monsterTemplates)
	}
	var err error
	if r.tpls, err = spawn.TemplatesFrom(rows); err != nil {
		return err
	}
	for _, in := range opt.Maps {
		if in.Map == nil {
			return errors.New("nil map")
		}
		id := port.MapID(in.Map.ID())
		pools, err := spawn.PoolsFrom(src, string(id), in.Map)
		if err != nil {
			return err
		}
		r.maps[id] = &mapRuntime{in: in, mesh: nav.NewMesh(in.Map), pools: pools}
		r.order = append(r.order, id)
	}
	return nil
}

// SnapshotInterval is world_runtime.snapshot_interval_ms.
func (r *Runtime) SnapshotInterval() int64 { return int64(r.rt.SnapshotInterval) }

// instanceID names a map's open-world line (P1: one line per map).
func instanceID(m port.MapID) port.MapInstanceID { return port.MapInstanceID(string(m) + "#1") }

// newScene builds one instance's scene: the cast machine, the resolver,
// the combat state, the monster AI on the map's navmesh, the spawner, the
// respawn rules, the movement checks, views and sync.
func (r *Runtime) newScene(id port.MapID, seed uint64, out sceneOutputs) (*scene.Scene, error) {
	mr := r.maps[id]
	m := mr.in.Map
	res, err := resolve.New(resolve.Config{Combat: r.bundle.Combat.Params, Attr: r.bundle.Attr.Params})
	if err != nil {
		return nil, err
	}
	brain, err := ai.New(ai.DefaultRules, m, nav.NewFinder(mr.mesh))
	if err != nil {
		return nil, err
	}
	sp, err := spawn.New(spawn.Config{Pools: mr.pools, Templates: r.tpls, Space: m, Builder: r.factory,
		Placement: r.place, Seed: seed})
	if err != nil {
		return nil, err
	}
	guard, sess, respawn, attrP := r.guard, r.session, r.respawn, r.bundle.Attr.Params
	size := geom.Pt(m.Size())
	return scene.New(m, scene.Config{
		MapID: string(id), Guard: &guard, Telemetry: out.telemetry, Downlink: out.downlink,
		AOI:  aoi.Config{Enter: int64(r.rt.AOIEnterRadius), Leave: int64(r.rt.AOILeaveRadius), Size: size},
		Sync: wsync.Config{MapID: string(id), Instance: string(instanceID(id)), ContentHash: mr.in.ContentHash, TickHz: uint32(r.rt.TickHz), BudgetBytes: r.budget},
		Attr: &attrP, Skills: cast.New(r.book, cast.Config{DebugUnlock: r.debug}),
		Resolver: res, Session: &sess, CombatScene: combat.ScenePVE, DamageLog: out.damageLog,
		Spawner: sp, AI: brain, Respawn: &respawn,
		SnapshotInterval: r.rt.SnapshotInterval, Snapshots: out.snapshots,
	})
}

// zoneConfig is the loop configuration (WORLD-RUNTIME-V1).
func (r *Runtime) zoneConfig() zone.Config { return zone.ConfigFrom(r.rt) }
