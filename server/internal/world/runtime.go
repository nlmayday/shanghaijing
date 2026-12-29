package world

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/affix"
	"github.com/nlmayday/shanghaijing/server/internal/world/ai"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/assets"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/death"
	"github.com/nlmayday/shanghaijing/server/internal/world/escort"
	"github.com/nlmayday/shanghaijing/server/internal/world/igroup"
	"github.com/nlmayday/shanghaijing/server/internal/world/itemuse"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata/nav"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapview"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/npc"
	"github.com/nlmayday/shanghaijing/server/internal/world/observe"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/travel"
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
	// DebugUnlock allows GM debug unlocks (formal builds: false,
	// DEC-2026-106①).
	DebugUnlock bool
	// RangeIdle closes a private test range after this long without a GM
	// command on it or a command of a character in it (P1-A19); zero is
	// DefaultRangeIdle until WORLD-RUNTIME-V1 has its key (D line).
	RangeIdle time.Duration
	// Environment is the deployment environment (dev, test, staging,
	// production): spawn pools whose environment_scope leaves it out are
	// not loaded (the dev training spot). Empty is test.
	Environment string
	// ExitBlocks is the registry of the exits' blocked states (ISS-273①):
	// each system registers its state on it before assembly. Nil is
	// scene.DefaultExitBlocks.
	ExitBlocks *scene.ExitBlocks
}

// envTest is the environment of a runtime assembled without one (tests).
const envTest = "test"

// newMesh builds a map's navigation mesh at assembly. A mesh is a pure,
// read-only function of its map; the package's tests swap in a cache keyed
// by map (mesh_cache_test.go), since their harnesses assemble the same
// baked maps hundreds of times.
var newMesh = nav.NewMesh

func (o Options) environment() string {
	if o.Environment == "" {
		return envTest
	}
	return o.Environment
}

// Runtime is the formally wired world: every map's scene configuration
// from the configuration snapshot (P1-A16 assembly of A08–A15).
type Runtime struct {
	rt     bind.WorldRuntime
	hash   string
	bundle bind.Bundle
	book   *cast.Book
	base   attrs.Base
	debug  bool
	// rangeIdle is the test range idle time (P1-A19).
	rangeIdle time.Duration
	node      build.Node
	// unlocks are realm_nodes.unlock_ids by class and node (P2-B09,
	// growthbind.go).
	unlocks map[build.ClassID]map[build.Node][]string
	manuals map[build.ClassID]build.ManualID
	// switchPre is the manuals' switch_rule.precondition (P2-A09).
	switchPre switchPrecondition
	guard     move.GuardRules
	session   session.Rules
	respawn   death.Rules
	factory   spawn.Factory
	tpls      map[string]spawn.Template
	// affixes is the variant affix table rares draw from at spawn (P2-A10).
	affixes *affix.Set
	place   spawn.Placement
	budget  int
	// inputBuffer is world_runtime.cast_input_buffer_ms (P1-S07).
	inputBuffer num.Millis
	aiRules     ai.Rules
	spawnMap    port.MapID
	spawnPt     string
	// defaultMaps are discovered by every character from the start: the
	// start map and NEW-CHARACTER-SPAWN-V1's hub_map_id (ISS-321), sorted;
	// only maps with a region.
	defaultMaps []port.MapID
	hubMap      port.MapID
	maps        map[port.MapID]*mapRuntime
	order       []port.MapID
	// rangeMaps are the test range fields (map_type TEST_RANGE, P1-D15
	// follow-up): private test ranges open on them; they run no open line
	// and are in no player-visible list (maps, map views, teleports).
	rangeMaps map[port.MapID]*mapRuntime
	// items are the consumable use rules (P2-A16).
	items itemuse.Rules
	// equipInCombat is pk/scene_rules equip_change_in_combat by scene type
	// (P2-B07, DEC-2026-054).
	equipInCombat map[string]bool
	// exits are the region exits by source map, hazards the slow zone
	// hazards, handoffWait the bound of a handoff's wait for asset commands
	// in flight (P2-A14).
	exits       map[port.MapID][]scene.Exit
	hazards     map[string]scene.Hazard
	handoffWait num.Millis
	// relocRetries and relocBackoff bound the resends of a position
	// transaction whose outcome is unknown (relocate_retry.go).
	relocRetries int
	relocBackoff num.Millis
	// outcomeWait is how long a map loop waits for an outcome it handed
	// out before it hands the work out again (ISS-394).
	outcomeWait num.Millis
	// handoffRun bounds one handoff run (ISS-395 补充; handoff_bound.go).
	handoffRun num.Millis
	// recall, waystones and teleports are the recall rules, each map's camp
	// waystones and the teleport landings by origin map and route (P2-A15).
	recall    travel.Rules
	waystones map[port.MapID][]scene.Waystone
	// interacts are each map's interaction points (P2-S07e).
	interacts map[port.MapID][]scene.Interact
	// igroups are the ordered interaction groups (P2-A19).
	igroups *igroup.Set
	// escorts are each run map's escorts (P2-A18).
	escorts map[port.MapID][]escort.Route
	// personal are each run map's personal quest units (P2-A20).
	personal map[port.MapID][]scene.PersonalUnit
	// observations are the hold-to-observe interactions (P2-A21).
	observations *observe.Set
	teleports    map[port.MapID]map[string]scene.Destination
	// camps are each run map's recall landing (ISS-274①); recallBlocks
	// the recall rules' blocked states resolved against the exit block
	// registry.
	camps        map[port.MapID]camp
	recallBlocks map[travel.Kind][]scene.ExitBlock
	// loot is the kill settlement configuration (P2-A12a), nil without
	// loot profiles; regions are the run maps' region_id.
	loot    *loot.Rules
	regions map[port.MapID]string
	// ground is the ground drop rules (P2-A13), nil without loot rules.
	ground *scene.GroundRules
	// atlas and mapSites are the map view configuration and each run
	// map's sites (P2-S07h, mapviewbind.go).
	atlas    *mapview.Atlas
	mapSites map[port.MapID][]mapview.Site
}

// mapRuntime is one map's static part, shared by its instances.
type mapRuntime struct {
	in    MapInput
	mesh  *nav.Mesh
	pools []spawn.Pool
	// npcs are the map's service NPCs at their stands (P2-A17).
	npcs []npc.Stand
}

// Assemble wires the runtime from the configuration.
func Assemble(src bind.Source, opt Options) (*Runtime, error) {
	r := &Runtime{hash: src.Hash(), debug: opt.DebugUnlock, rangeIdle: opt.RangeIdle, maps: map[port.MapID]*mapRuntime{},
		rangeMaps: map[port.MapID]*mapRuntime{}}
	if r.rangeIdle <= 0 {
		r.rangeIdle = DefaultRangeIdle
	}
	steps := []func(bind.Source, Options) error{r.bindRules, r.bindCombat, r.bindCharacters, r.bindSpawns, r.bindExits, r.bindTravel, r.bindRegions, r.bindLoot,
		r.bindGround, r.bindEscorts, r.bindPersonal, r.bindObservations, r.bindMapView}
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

// devEnvs are the environments that take the dev downlink budget
// (world_runtime.dev_downlink_tick_budget_bytes, P1-S07).
var devEnvs = map[string]bool{"dev": true, envTest: true}

func (r *Runtime) bindRules(src bind.Source, opt Options) error {
	var err error
	if r.rt, err = bind.BindWorldRuntime(src); err != nil {
		return err
	}
	r.place, r.budget, r.inputBuffer = spawn.PlacementFrom(r.rt), int(r.rt.DownlinkTickBudgetBytes), r.rt.CastInputBuffer
	if devEnvs[opt.environment()] {
		r.budget = int(r.rt.DevDownlinkTickBudgetBytes)
	}
	if r.aiRules, err = ai.RulesFromSource(src, r.rt); err != nil {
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
	if r.items, err = itemuse.Bind(src); err != nil {
		return err
	}
	r.equipInCombat = equipInCombatFrom(src)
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
	// Optional: the main city every character knows from the start (ISS-321).
	if h, err := res.Value("param:" + newCharacterSpawnSet + "/new_character_spawn.hub_map_id"); err == nil {
		hs, _ := h.(string)
		r.hubMap = port.MapID(hs)
	}
	for _, row := range src.ActiveRows(realmNodesTable) {
		n, ok := intOf(row["node_id"])
		if ok && (r.node == 0 || build.Node(n) < r.node) {
			r.node = build.Node(n)
		}
	}
	r.unlocks = bindUnlocks(src)
	r.manuals = map[build.ClassID]build.ManualID{}
	for _, row := range src.ActiveRows(classesTable) {
		id, _ := row["class_id"].(string)
		if list, ok := row["manual_ids"].([]any); ok && len(list) > 0 {
			first, _ := list[0].(string)
			r.manuals[build.ClassID(id)] = build.ManualID(first)
		}
	}
	r.switchPre = bindSwitchPrecondition(src)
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
	// Active rows only: the spawner reads no drafts (DEC-2026-135②).
	var err error
	r.factory.DummyNode = r.node
	if r.affixes, err = affix.SetFrom(src.ActiveRows(affix.Table)); err != nil {
		return fmt.Errorf("world: %w", err)
	}
	if r.tpls, err = spawn.TemplatesFrom(spawn.RowsInScope(src.ActiveRows(monsterTemplates), opt.environment())); err != nil {
		return err
	}
	npcs, err := npc.CatalogFrom(spawn.RowsInScope(src.ActiveRows(npc.DefinitionTable), opt.environment()),
		spawn.RowsInScope(src.ActiveRows(npc.ServiceTable), opt.environment()))
	if err != nil {
		return err
	}
	for _, in := range opt.Maps {
		if in.Map == nil {
			return errors.New("nil map")
		}
		id := port.MapID(in.Map.ID())
		if in.Map.IsTestRange() { // a test range field: no pools, no NPCs, no open line
			r.rangeMaps[id] = &mapRuntime{in: in, mesh: newMesh(in.Map)}
			continue
		}
		pools, err := spawn.PoolsFrom(src, string(id), in.Map, opt.environment())
		if err != nil {
			return err
		}
		stands, err := npcs.Stands(string(id), in.Map)
		if err != nil {
			return err
		}
		r.maps[id] = &mapRuntime{in: in, mesh: newMesh(in.Map), pools: pools, npcs: stands}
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
	sp, err := spawn.New(spawn.Config{Pools: mr.pools, Templates: r.tpls, Space: mr.in.Map, Builder: r.factory,
		Placement: r.place, Seed: seed, Affixes: r.affixes})
	if err != nil {
		return nil, err
	}
	return r.buildScene(sceneSpec{mapID: id, instance: instanceID(id), terrain: mr.in.Map, pather: mr.finder(),
		hash: mr.in.ContentHash, spawner: sp, npcs: mr.npcs, exits: r.exits[id], hazards: r.hazards,
		waystones: r.waystones[id], interacts: r.interacts[id], teleports: r.teleports[id], recall: &r.recall, camp: r.camps[id],
		recallBlocks: r.recallBlocks, sceneType: mr.in.Map.SceneType(), marker: mapMarker(mr), escorts: r.escorts[id],
		personal: r.personal[id],
		mapView:  r.atlas, mapSites: r.mapSites[id]}, out)
}

// finder paths monsters on the map's navmesh.
func (mr *mapRuntime) finder() ai.Pather { return nav.NewFinder(mr.mesh) }

// sceneSpec is what differs between an open map's scene and a test
// range's (P1-A19).
type sceneSpec struct {
	mapID    port.MapID
	instance port.MapInstanceID
	terrain  move.Terrain
	pather   ai.Pather
	hash     string
	spawner  *spawn.Spawner
	// npcs are the service NPCs to place (open maps; a test range has none).
	npcs []npc.Stand
	// exits and hazards are the map's region exits and slow zone hazards
	// (open maps, P2-A14; a test range has none).
	exits   []scene.Exit
	hazards map[string]scene.Hazard
	// recall, waystones and teleports are the travel rules of an open map
	// (P2-A15); a test range has none (recall refused).
	recall    *travel.Rules
	waystones []scene.Waystone
	interacts []scene.Interact
	teleports map[string]scene.Destination
	camp      camp
	// mapView and mapSites: the map view configuration and the map's
	// sites (open maps, P2-S07h); a test range has none.
	mapView  *mapview.Atlas
	mapSites []mapview.Site
	// escorts are the map's escorts (open maps, P2-A18).
	escorts []escort.Route
	// personal are the map's personal quest units (open maps, P2-A20).
	personal []scene.PersonalUnit
	// recallBlocks: the resolved recall blocked states (open maps).
	recallBlocks map[travel.Kind][]scene.ExitBlock
	// testRange: test marks, dummies reset, deaths cost nothing, gear
	// changes in combat allowed (P2-B07).
	testRange bool
	// sceneType is the map's pk/scene_rules scene type (open maps).
	sceneType string
	// marker resolves the map's markers (open maps; the tutorial's world
	// markers, P2-B15).
	marker func(string) (geom.Pt, bool)
}

// mapMarker resolves an enabled marker of the map to its centre.
func mapMarker(mr *mapRuntime) func(string) (geom.Pt, bool) {
	return func(id string) (geom.Pt, bool) {
		mk, ok := mr.in.Map.Marker(id)
		return mk.Center, ok && mk.Enabled
	}
}

// tutorialConfig is out's tutorial wiring with the map's markers; none on
// a test range.
func tutorialConfig(sp sceneSpec, out sceneOutputs) *scene.TutorialConfig {
	if out.tutorials == nil || sp.testRange || sp.marker == nil {
		return nil
	}
	c := *out.tutorials
	c.Marker = sp.marker
	return &c
}

func (r *Runtime) buildScene(sp sceneSpec, out sceneOutputs) (*scene.Scene, error) {
	res, err := resolve.New(resolve.Config{Combat: r.bundle.Combat.Params, Attr: r.bundle.Attr.Params})
	if err != nil {
		return nil, err
	}
	brain, err := ai.New(r.aiRules, sp.terrain, sp.pather)
	if err != nil {
		return nil, err
	}
	guard, sess, respawn, attrP := r.guard, r.session, r.respawn, r.bundle.Attr.Params
	hpRegen := scene.HPRegen{Delay: r.rt.HPRegenDelay, Interval: r.rt.HPRegenInterval, Field: r.rt.HPRegenField,
		SafeZone: r.rt.HPRegenSafeZone, LowRealmBonus: r.rt.HPRegenLowRealmBonus, LowRealmMaxNode: build.Node(r.rt.HPRegenLowRealmMaxNode)}
	size := geom.Pt(sp.terrain.Size())
	var gate *assets.Gate
	if out.assets != nil && !sp.testRange {
		if gate, err = assets.New(assets.Config{Kernel: out.assets, Downlink: out.downlink}); err != nil {
			return nil, err
		}
	}
	var book *loot.Book
	var gnd *scene.GroundRules
	if !sp.testRange {
		book = r.lootBook(out.lootIDs)
		gnd = r.ground
	}
	return scene.New(sp.terrain, scene.Config{
		Region: r.regions[sp.mapID], Loot: book, SettleKill: out.settleKill,
		Ground: gnd, Pickup: out.pickup, ExpireDrop: out.expireDrop, LoadDrops: out.loadDrops,
		MapID: string(sp.mapID), Guard: &guard, BodyRadius: int64(r.rt.BodyRadius),
		ClaimResync: scene.ClaimResync{Drops: r.rt.ClaimResyncDrops, After: r.rt.ClaimResyncAfter}, Telemetry: out.telemetry, Downlink: out.downlink,
		AOI: aoi.Config{Enter: int64(r.rt.AOIEnterRadius), Leave: int64(r.rt.AOILeaveRadius), Size: size},
		Sync: wsync.Config{MapID: string(sp.mapID), Instance: string(sp.instance), ContentHash: sp.hash, TickHz: uint32(r.rt.TickHz),
			BudgetBytes: r.budget},
		Attr: &attrP, Skills: cast.New(r.book, cast.Config{DebugUnlock: r.debug}),
		Resolver: res, Session: &sess, HPRegen: &hpRegen, CombatScene: combat.ScenePVE, CombatLog: out.combatLog, ShieldLog: out.shieldLog, Events: out.events,
		Spawner: sp.spawner, AI: brain, Respawn: &respawn, TestRange: sp.testRange, ResetDummies: sp.testRange,
		SnapshotInterval: r.rt.SnapshotInterval, Snapshots: out.snapshots,
		Behaviors: out.behaviors, Log: out.log, InputBuffer: r.inputBuffer, Assets: gate, NPCs: sp.npcs, Items: r.items,
		Exits: slices.Clone(sp.exits), ExitTo: out.exitTo, Hazards: sp.hazards,
		Recall: sp.recall, RecallBlocks: sp.recallBlocks, RecallTo: out.recallTo, HandoffWait: int64(r.outcomeWait), HandoffStale: out.handoffStale, Waystones: slices.Clone(sp.waystones), Discover: out.discover,
		MapView: sp.mapView, MapSites: sp.mapSites, Interacts: slices.Clone(sp.interacts), InteractGroups: r.igroups,
		Observations: r.observations,
		Escorts:      sp.escorts, Pather: sp.pather, PersonalUnits: sp.personal, Monsters: r.factory,
		Teleports: sp.teleports, ListTeleports: out.listTeleports, ViewShop: out.viewShop, PreviewSale: out.previewSale, RefundTalisman: out.refundTalisman, Camp: sp.camp.at, Town: sp.camp.town, RecallForbidden: sp.camp.forbidden,
		Gear: &scene.GearConfig{Items: r.bundle.Item.Params, EquipInCombat: sp.testRange || r.equipInCombat[sp.sceneType],
			Reload: out.reloadGear, Compare: out.compareItem},
		Growth: &scene.GrowthConfig{Realm: r.bundle.Realm.Params, Base: r.base, Unlocks: r.unlocks,
			Reload: out.reloadProgress},
		Loadout:   r.loadoutConfig(out.reloadLoadout),
		Quests:    &scene.QuestConfig{Reload: out.reloadQuests, Interact: out.interact, Record: out.questFact},
		Tutorials: tutorialConfig(sp, out),
	})
}

// zoneConfig is the loop configuration (WORLD-RUNTIME-V1).
func (r *Runtime) zoneConfig() zone.Config { return zone.ConfigFrom(r.rt) }
