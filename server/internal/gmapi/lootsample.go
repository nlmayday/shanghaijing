package gmapi

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// SampleLoot (P2-D09): repeated loot draws for one monster over a range of
// death event seeds, computed by the game server's kill settlement plan
// (world/loot Freeze and Planner over rules/loot) and never stored: the
// sampler holds no database handle, so nothing reaches instances, ledgers,
// wallets or ground drops.

// Engineering bounds of one sample call (abuse guards, not gameplay
// values): deaths per call, the highest first seed, and the IDs reserved
// per death for the plan's drops and generation events.
const (
	maxSampleDeaths = 200_000
	maxSampleSeed   = 1 << 40
	sampleIDs       = 64
)

// Sample fixtures: the virtual killer and the kill's fixed time and place.
const (
	sampleKiller   = int64(1)
	sampleKilledAt = int64(1_800_000_000_000)
	samplePosMM    = 1000
)

// Distribution dimensions of SampleLootResponse.cells.
const (
	dimRoll     = "ROLL"
	dimRollHit  = "ROLL_HIT"
	dimGrade    = "GRADE"
	dimSlot     = "SLOT"
	dimAptitude = "APTITUDE"
	dimTemplate = "TEMPLATE"
)

// LootSampler plans kill settlements without a database.
type LootSampler struct {
	rules   loot.Rules
	planner loot.Planner
	regions map[string]string     // region → its first map (by ID)
	nodes   map[string]build.Node // monster → node it dies at by default
}

// NewLootSampler binds the loot rules as the game server binds them
// (world.bindLoot: loot.RulesFrom) and its planner (sampler planner, kept
// identical to world/lootbind.go lootPlanner by a test).
func NewLootSampler(src bind.Source) (*LootSampler, error) {
	rules, err := loot.RulesFrom(src)
	if err != nil {
		return nil, fmt.Errorf("gmapi: loot rules: %w", err)
	}
	s := &LootSampler{rules: rules, planner: samplerPlanner(rules), regions: map[string]string{},
		nodes: map[string]build.Node{}}
	for _, row := range src.ActiveRows("world/maps") {
		m, _ := row["map_id"].(string)
		r, _ := row["region_id"].(string)
		if old, ok := s.regions[r]; r != "" && m != "" && (!ok || m < old) {
			s.regions[r] = m
		}
	}
	for _, m := range rules.Loot.Monsters {
		s.nodes[m.ID] = m.NodeMin
		if ats := bind.SpawnNodesOf(src, m.ID, m.NodeMin); len(ats) > 0 {
			s.nodes[m.ID] = ats[0].Node
		}
	}
	return s, nil
}

// samplerPlanner is the game server's kill settlement planner (the body of
// world/lootbind.go lootPlanner; TestD09SamplerPlannerMatchesGameServer).
func samplerPlanner(rules loot.Rules) loot.Planner {
	return loot.NewPlanner(rules).WithAttributors(loot.DefaultAttributors().With(loot.ContributionAttributor{}))
}

func checkSampleLoot(r *pb.SampleLootRequest) (string, error) {
	t := "monster:" + r.GetMonsterId()
	switch {
	case !idText(r.GetMonsterId()):
		return "-", invalid("monster_id is required")
	case r.GetCount() == 0 || r.GetCount() > maxSampleDeaths:
		return t, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, "count 1..%d", maxSampleDeaths)
	case r.GetSeedFrom() == 0 || r.GetSeedFrom() > maxSampleSeed:
		return t, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, "seed_from 1..%d", uint64(maxSampleSeed))
	}
	return t + " seeds:" + strconv.FormatUint(r.GetSeedFrom(), 10) + "+" + strconv.FormatUint(uint64(r.GetCount()), 10), nil
}

// sampleCase is one resolved sample request.
type sampleCase struct {
	monster, profile, mapID, region string
	rule                            lootplan.AttributionRule
	node                            int
}

func (s *LootSampler) resolve(r *pb.SampleLootRequest) (sampleCase, error) {
	i := slices.IndexFunc(s.rules.Loot.Monsters, func(m rloot.MonsterDef) bool { return m.ID == r.GetMonsterId() })
	if i < 0 {
		return sampleCase{}, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN, "monster %q has no loot", r.GetMonsterId())
	}
	m := s.rules.Loot.Monsters[i]
	prof, ok := s.rules.Profiles[s.rules.Monsters[m.ID]]
	if !ok {
		return sampleCase{}, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN, "monster %q has no loot profile", m.ID)
	}
	c := sampleCase{monster: m.ID, profile: prof.ID, rule: prof.Rule, region: m.Region, mapID: s.regions[m.Region],
		node: int(s.nodes[m.ID])}
	if r.Node != nil {
		c.node = int(r.GetNode())
	}
	return c, nil
}

// Sample plans count deaths of the monster with death event IDs seed_from,
// seed_from+1, ... and returns their distribution.
func (s *LootSampler) Sample(r *pb.SampleLootRequest) (*pb.SampleLootResponse, error) {
	c, err := s.resolve(r)
	if err != nil {
		return nil, err
	}
	t := newSampleTally()
	for i := range uint64(r.GetCount()) {
		p, err := s.plan(c, lootplan.DeathEventID(r.GetSeedFrom()+i))
		if errors.Is(err, rloot.ErrInvalidEvent) || errors.Is(err, rloot.ErrInvalidParams) {
			return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, "%v", err)
		}
		if err != nil {
			return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_INTERNAL, "%v", err)
		}
		t.add(p)
	}
	return t.response(c, s.rules.ConfigHash), nil
}

// plan freezes and plans one death as the map loop does: the virtual
// killer holds the first hit, or is the only qualified contributor of a
// CONTRIBUTION monster.
func (s *LootSampler) plan(c sampleCase, death lootplan.DeathEventID) (lootplan.Plan, error) {
	e := loot.Engagement{Death: death, KilledAtUnixMs: sampleKilledAt,
		Source: lootplan.Source{MapID: c.mapID, MapInstance: c.mapID + "#gm", Region: c.region, MonsterTemplateID: c.monster,
			MonsterEntityID: 1, LootProfileID: c.profile, Node: c.node, PosXMM: samplePosMM, PosYMM: samplePosMM}}
	part := []lootplan.Participant{{CharacterID: sampleKiller, FirstActionUnixMs: sampleKilledAt - 1,
		LastActionUnixMs: sampleKilledAt, Damage: 1}}
	if c.rule == lootplan.RuleContribution {
		cp, ok := s.rules.ContributionOf(c.monster)
		if !ok {
			return lootplan.Plan{}, fmt.Errorf("gmapi: %s has no contribution rule", c.monster)
		}
		e.FirstHit, e.Participants = lootplan.Owner{Kind: lootplan.OwnerNone}, loot.FreezeContribution(cp, part)
	} else {
		e.FirstHit, e.Participants = lootplan.Owner{Kind: lootplan.OwnerCharacter, CharacterID: sampleKiller}, part
	}
	d, err := loot.Freeze(s.rules, e, id.NewSequence(int64(death)*sampleIDs+1))
	if err != nil {
		return lootplan.Plan{}, err
	}
	return s.planner.Plan(d)
}

// sampleTally counts a sample's plans.
type sampleTally struct {
	deaths           uint32
	cells            map[[2]string]int64
	stone, cult      int64
	stoneMin, maxOne int64
}

func newSampleTally() *sampleTally {
	return &sampleTally{cells: map[[2]string]int64{}, stoneMin: math.MaxInt64}
}

func (t *sampleTally) add(p lootplan.Plan) {
	t.deaths++
	var stone int64
	for _, g := range p.Grants {
		stone += g.SpiritStone
		t.cult += g.Cultivation
	}
	t.stone += stone
	t.stoneMin, t.maxOne = min(t.stoneMin, stone), max(t.maxOne, stone)
	for _, r := range p.Rolls {
		t.cells[[2]string{dimRoll, string(r.Kind)}]++
		if len(r.Roll.Path) > 0 && r.Roll.Path[0].Result != "" {
			t.cells[[2]string{dimRollHit, string(r.Kind)}]++
		}
	}
	for _, d := range p.Drops {
		t.cells[[2]string{dimTemplate, d.Item.TemplateID}] += d.Item.Amount
		if e := d.Equipment; e != nil {
			t.cells[[2]string{dimGrade, e.QualityID}]++
			t.cells[[2]string{dimSlot, e.SlotID}]++
			t.cells[[2]string{dimAptitude, e.AptitudeBandID}]++
		}
	}
}

func (t *sampleTally) response(c sampleCase, hash string) *pb.SampleLootResponse {
	out := &pb.SampleLootResponse{MonsterId: c.monster, Node: uint32(c.node), Deaths: t.deaths, SpiritStoneTotal: t.stone,
		SpiritStoneMin: t.stoneMin, SpiritStoneMax: t.maxOne, CultivationTotal: t.cult, ConfigHash: hash}
	keys := make([][2]string, 0, len(t.cells))
	for k := range t.cells {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b [2]string) int {
		if a[0] != b[0] {
			return compare(a[0], b[0])
		}
		return compare(a[1], b[1])
	})
	for _, k := range keys {
		out.Cells = append(out.Cells, &pb.LootSampleCell{Dimension: k[0], Key: k[1], Count: t.cells[k]})
	}
	return out
}

func compare(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
