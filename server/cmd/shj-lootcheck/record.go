package main

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
)

// Draw kinds, as kill_loot_audit.roll_kind and lootplan.RollKind.
const (
	KindEquipment = "EQUIPMENT"
	KindSoul      = "SOUL"
	KindMaterial  = "MATERIAL"
	KindStone     = "SPIRIT_STONE"
)

// drawKinds are the kinds counted per death, in report order.
var drawKinds = []string{KindEquipment, KindSoul, KindMaterial, KindStone}

// classNatural is the only source class the check counts (07_qa/02 §6 第 6
// 条：测试、GM、补偿、任务、打造和自然掉落严格分源).
const classNatural = "NATURAL"

// Death is one settled death as the check reads it, from the database
// (kill_settlements, kill_loot_audit and the rows they reference) or from
// an offline plan. It holds no computed probability: the baseline is
// applied when judging.
type Death struct {
	Event      string // death event ID, decimal
	Monster    string
	Node       int
	MapID      string
	ConfigHash string
	// Classes are the distinct source classes of the settlement's
	// instances and ledger entries, ascending.
	Classes []string
	// Eligible are the qualified characters; Weights their frozen
	// contribution (basis points) under CONTRIBUTION, nil under FIRST_HIT.
	Eligible []int64
	Weights  map[int64]int64
	Rolls    []Roll
	// Receivers are the characters given a grant or owning a drop (offline
	// plans; the database mode checks the audit recipients only).
	Receivers []int64
	// Stone and Cultivation are the settlement's totals over every
	// recipient.
	Stone, Cultivation int64
	// PoolChecked: the same death was also planned with one qualified
	// player; PoolMismatch: the totals or the drops differed (10 §9
	// 不能按参与人数复制). Offline only.
	PoolChecked, PoolMismatch bool
}

// Roll is one audited draw.
type Roll struct {
	Kind      string
	Hit       bool   // the success step succeeded (roll_path first step has a result)
	Equipment *Equip // the generated equipment instance, if any
	Recipient int64  // recipient_character_id, 0 without one
}

// Equip is the part of an equipment instance the check counts.
type Equip struct{ Grade, Slot, Aptitude string }

// Env is the configuration the check judges against: the game server's
// loot rules and planner, and the region of every map.
type Env struct {
	Rules     loot.Rules
	Planner   loot.Planner
	Version   string
	MapRegion map[string]string // world/maps map_id → region_id
	// SpawnNodes is the node each loot monster dies at in the offline
	// mode: the node its first spawn pool gives it, else node_lo, as
	// world/spawn resolves it (bind.SpawnNodesOf; 总指挥 2026-12-26).
	SpawnNodes map[string]build.Node
}

// mapsTable is the world map table (region of each map).
const mapsTable = "world/maps"

// LoadEnv loads and validates the configuration and binds the loot rules as
// the game server binds them (world.bindLoot: loot.RulesFrom).
func LoadEnv(configDir, schemaDir string) (Env, error) {
	if schemaDir == "" {
		schemaDir = filepath.Join(filepath.Dir(configDir), "schema")
	}
	reg, err := schema.Load(schemaDir)
	if err != nil {
		return Env{}, fmt.Errorf("lootcheck: schema: %w", err)
	}
	snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.System{}}).Load(configDir)
	if err != nil {
		return Env{}, fmt.Errorf("lootcheck: config: %w", err)
	}
	rules, err := loot.RulesFrom(snap)
	if err != nil {
		return Env{}, fmt.Errorf("lootcheck: loot rules: %w", err)
	}
	env := Env{Rules: rules, Planner: gameServerPlanner(rules), Version: snap.Identity().ConfigVersion,
		MapRegion: map[string]string{}, SpawnNodes: map[string]build.Node{}}
	for _, m := range rules.Loot.Monsters {
		env.SpawnNodes[m.ID] = m.NodeMin
		if ats := bind.SpawnNodesOf(snap, m.ID, m.NodeMin); len(ats) > 0 {
			env.SpawnNodes[m.ID] = ats[0].Node
		}
	}
	for _, row := range snap.ActiveRows(mapsTable) {
		id, _ := row["map_id"].(string)
		region, _ := row["region_id"].(string)
		env.MapRegion[id] = region
	}
	return env, nil
}

// mapOf is the first map (by ID) of a region, "" without one.
func (e Env) mapOf(region string) string {
	var ids []string
	for id, r := range e.MapRegion {
		if r == region {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return ""
	}
	slices.Sort(ids)
	return ids[0]
}

// spawnNode is the node monster dies at offline: Env.SpawnNodes, else
// node_lo (an Env built without it).
func (e Env) spawnNode(monster string, nodeLo build.Node) build.Node {
	if n, ok := e.SpawnNodes[monster]; ok {
		return n
	}
	return nodeLo
}
