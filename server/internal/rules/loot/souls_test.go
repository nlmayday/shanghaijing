package loot

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

type soulsFile struct {
	SoulPoolTotal    uint64 `json:"soul_pool_total"`
	SoulQualityPools []struct {
		ID      string   `json:"id"`
		Weights []uint64 `json:"weights"`
	} `json:"soul_quality_pools"`
	SoulPoolSelect []struct {
		Cave string `json:"cave"`
		Pool string `json:"pool"`
	} `json:"soul_pool_select"`
	Regions []struct {
		Region string   `json:"region"`
		Common []string `json:"common"`
		Rare   []string `json:"rare"`
	} `json:"regions"`
	RareSpeciesTiers    []string `json:"rare_species_tiers"`
	InstanceNoSoulTiers []string `json:"instance_no_soul_tiers"`
	Monsters            []struct {
		ID         string `json:"id"`
		Tier       string `json:"tier"`
		Region     string `json:"region"`
		Cave       string `json:"cave"`
		Map        string `json:"map"`
		NodeMin    int    `json:"node_min"`
		NodeMax    int    `json:"node_max"`
		FieldEvent bool   `json:"field_event"`
		Species    []struct {
			Species string `json:"species"`
			Weight  uint64 `json:"weight"`
		} `json:"species"`
	} `json:"monsters"`
	EcoB08 struct {
		Kills   int    `json:"kills"`
		Node    int    `json:"node"`
		Monster string `json:"monster"`
	} `json:"eco_b08"`
}

func speciesIDs(ss []string) []build.SpeciesID {
	var out []build.SpeciesID
	for _, s := range ss {
		out = append(out, build.SpeciesID(s))
	}
	return out
}

// extendSouls fills the soul pools, regions and monster table (P0-A11).
func extendSouls(t testing.TB, p *Params) soulsFile {
	t.Helper()
	var f soulsFile
	loadJSON(t, "testdata/souls.json", &f)
	p.SoulPoolTotal = f.SoulPoolTotal
	for _, q := range f.SoulQualityPools {
		p.SoulQualityPools = append(p.SoulQualityPools, QualityPool{ID: q.ID, Weights: q.Weights})
	}
	for _, r := range f.SoulPoolSelect {
		p.SoulPoolSelect = append(p.SoulPoolSelect, PoolRule{CaveTier: r.Cave, Pool: r.Pool})
	}
	for _, r := range f.Regions {
		p.Regions = append(p.Regions, RegionSpecies{Region: r.Region, Common: speciesIDs(r.Common), Rare: speciesIDs(r.Rare)})
	}
	p.RareSpeciesTiers = tiers(f.RareSpeciesTiers)
	p.InstanceNoSoulTiers = tiers(f.InstanceNoSoulTiers)
	for _, m := range f.Monsters {
		d := MonsterDef{ID: m.ID, Tier: Tier(m.Tier), Region: m.Region, CaveTier: m.Cave, MapID: m.Map,
			NodeMin: build.Node(m.NodeMin), NodeMax: build.Node(m.NodeMax), FieldEvent: m.FieldEvent}
		for _, s := range m.Species {
			d.Species = append(d.Species, SpeciesWeight{Species: build.SpeciesID(s.Species), Weight: s.Weight})
		}
		p.Monsters = append(p.Monsters, d)
	}
	return f
}

func soulParams(t testing.TB) (Params, soulsFile) {
	t.Helper()
	p, _ := testParams(t)
	var f soulsFile
	loadJSON(t, "testdata/souls.json", &f)
	return p, f
}

// monsterEvent builds a death of a fixture monster at a node.
func monsterEvent(t testing.TB, p Params, id string, node int) DeathEvent {
	t.Helper()
	for _, m := range p.Monsters {
		if m.ID == id {
			ev := death(string(m.Tier), node)
			ev.MonsterID, ev.Region, ev.CaveTier, ev.MapID, ev.FieldEvent = m.ID, m.Region, m.CaveTier, m.MapID, m.FieldEvent
			return ev
		}
	}
	t.Fatalf("no monster %s", id)
	return DeathEvent{}
}

// 10 §10.2: the five soul grade pools each sum to 100%.
func TestSoulPoolsSumTo100(t *testing.T) {
	p, _ := soulParams(t)
	if len(p.SoulQualityPools) != 5 {
		t.Fatalf("%d soul pools", len(p.SoulQualityPools))
	}
	bad := p
	bad.SoulQualityPools = append([]QualityPool(nil), p.SoulQualityPools...)
	bad.SoulQualityPools[0] = QualityPool{ID: "FIELD", Weights: []uint64{8500, 1499, 0, 0, 0}}
	if bad.Validate() == nil {
		t.Fatal("soul pool not summing to 100% accepted")
	}
}

func speciesOf(t *testing.T, p Params, ev DeathEvent) []build.SpeciesID {
	t.Helper()
	ws, err := SpeciesPool(p, ev)
	if err != nil {
		t.Fatal(err)
	}
	var out []build.SpeciesID
	for _, w := range ws {
		if w.Weight > 0 {
			out = append(out, w.Species)
		}
	}
	slices.Sort(out)
	return out
}

// 08 §11.2: normal monsters, elites and cave bosses only yield the region's
// common species; rare monsters, region bosses and region events also the
// rare ones; nothing outside the region.
func TestSpeciesBySource(t *testing.T) {
	p, _ := soulParams(t)
	sorted := func(ss ...build.SpeciesID) []build.SpeciesID { slices.Sort(ss); return ss }
	cases := []struct {
		monster string
		node    int
		want    []build.SpeciesID
	}{
		{"M101", 1, sorted("jiuwei", "qiongqi")},
		{"M104", 4, sorted("jiuwei", "qiongqi")},
		{"M106", 2, sorted("jiuwei", "qiongqi", "yinglong")},
		{"M108", 4, sorted("jiuwei", "qiongqi", "yinglong")},
		{"M208", 8, sorted("taotie", "xuanwu", "jiuwei")},
		{"CAVE-BOSS-04", 11, sorted("qiongqi", "kuiniu")},
		{"M508", 20, sorted("qiongqi", "taotie", "jiuwei", "kuiniu", "yinglong", "xuanwu")},
		{"M501", 17, sorted("yinglong", "xuanwu")},
	}
	for _, c := range cases {
		if got := speciesOf(t, p, monsterEvent(t, p, c.monster, c.node)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.monster, got, c.want)
		}
	}
	ws, _ := SpeciesPool(p, monsterEvent(t, p, "T01-FIELD", 19))
	if len(ws) != 2 || ws[0] != (SpeciesWeight{"xuanwu", 70}) || ws[1] != (SpeciesWeight{"taotie", 30}) {
		t.Fatalf("raid field pool %v", ws)
	}
}

// 10 §10.2, §3.7: the instance version of a raid boss yields no natural
// soul; the public field event version can.
func TestRaidInstanceNoSouls(t *testing.T) {
	p, _ := soulParams(t)
	inst := resolve(t, p, monsterEvent(t, p, "T01", 19), fakeStreams{})
	if len(inst.Souls) != 0 || len(inst.Equipment) != 4 {
		t.Fatalf("instance raid: souls %d equipment %d", len(inst.Souls), len(inst.Equipment))
	}
	field := resolve(t, p, monsterEvent(t, p, "T01-FIELD", 19), fakeStreams{})
	if len(field.Souls) != 1 || field.Souls[0].Species != "xuanwu" {
		t.Fatalf("field event raid souls %+v", field.Souls)
	}
}

// 10 §8 step 3, 08 §11.1: a successful soul draw picks the species on
// RNG_LOOT and the grade from the scene's soul pool on RNG_GEN, and fills
// the soul generation request.
func TestSoulRequestFilled(t *testing.T) {
	p, _ := soulParams(t)
	r := resolve(t, p, monsterEvent(t, p, "M101", 2), fakeStreams{})
	if len(r.Souls) != 1 {
		t.Fatalf("souls %d", len(r.Souls))
	}
	s := r.Souls[0]
	if s.Species != "jiuwei" || s.Grade != "fan" || s.SoulRealm != "lianqi" || s.GenEventID == 0 || len(s.Prior) < 3 {
		t.Fatalf("soul request %+v", s)
	}
	cave := resolve(t, p, monsterEvent(t, p, "CAVE-BOSS-08", 20), fakeStreams{high: true})
	if len(cave.Souls) != 0 {
		t.Fatal("12% soul chance succeeded on a failing stream")
	}
	tian := resolve(t, p, monsterEvent(t, p, "CAVE-BOSS-08", 20), fakeStreams{})
	if tian.Souls[0].Grade != "bao" || tian.Souls[0].Species != "xuanwu" {
		t.Fatalf("TIAN cave soul %+v", tian.Souls[0])
	}
	_ = soul.GenStepGrade
}

// ECO-B08: thirty thousand Qi-refining normal kills give about 30 souls,
// split by the field pool; the fixed-seed counts fall in the 99% intervals.
func TestSoulYieldECOB08(t *testing.T) {
	p, f := soulParams(t)
	s := fastStreams{rng.NewLoot(808, 0)}
	ev := monsterEvent(t, p, f.EcoB08.Monster, f.EcoB08.Node)
	souls, fan := 0, 0
	for k := range f.EcoB08.Kills {
		ev.EventID = uint64(k)
		for _, x := range resolve(t, p, ev, s).Souls {
			souls++
			if x.Grade == "fan" {
				fan++
			}
		}
	}
	within99(t, "souls", souls, f.EcoB08.Kills, 0.001)
	within99(t, "common-grade souls", fan, souls, 0.85)
	e, _ := ExpectedYield(p, "NORMAL", 1, int64(f.EcoB08.Kills))
	if e.Souls != 30 {
		t.Fatalf("expected souls %v, want 30", e.Souls)
	}
}

func routes(t *testing.T, p Params) []SourceRoute {
	t.Helper()
	rs, err := EnumerateSources(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) == 0 {
		t.Fatal("no routes")
	}
	return rs
}

func (p Params) templateRealm(id build.TemplateID) build.RealmID {
	for _, x := range p.Templates {
		if x.ID == id {
			return x.Realm
		}
	}
	return ""
}

func (p Params) templateSlot(id build.TemplateID) build.SlotID {
	for _, x := range p.Templates {
		if x.ID == id {
			return x.Slot
		}
	}
	return ""
}

// 07_qa/02 §6 and 00 §11 "G2、G3 来源可达": every unique has a legal source;
// each set's 4-piece effect is reachable in Golden Core or Nascent Soul and
// the class sets' 6-piece effect at Spirit Transformation; immortal and
// divine equipment come only from elites and above; immortal and divine
// souls only from XUAN, DI and TIAN caves.
func TestSourceReachability(t *testing.T) {
	p, _ := soulParams(t)
	rs := routes(t, p)
	uniques := map[build.UniqueID]bool{}
	setSlots := map[build.SetID]map[build.RealmID]map[build.SlotID]bool{}
	soulGrades := map[build.Grade]bool{}
	for _, r := range rs {
		if r.UniqueID != "" {
			uniques[r.UniqueID] = true
		}
		if r.SetID != "" {
			realm := p.templateRealm(r.Template)
			if setSlots[r.SetID] == nil {
				setSlots[r.SetID] = map[build.RealmID]map[build.SlotID]bool{}
			}
			if setSlots[r.SetID][realm] == nil {
				setSlots[r.SetID][realm] = map[build.SlotID]bool{}
			}
			setSlots[r.SetID][realm][p.templateSlot(r.Template)] = true
		}
		if r.Kind == RouteSoul {
			soulGrades[r.Grade] = true
		}
	}
	for _, u := range p.Uniques {
		if !uniques[u.ID] {
			t.Errorf("unique %s unreachable", u.ID)
		}
	}
	for _, s := range p.Sets {
		mid := max(len(setSlots[s.ID]["jindan"]), len(setSlots[s.ID]["yuanying"]))
		if mid < 4 {
			t.Errorf("set %s: only %d slots reachable in jindan or yuanying", s.ID, mid)
		}
		if s.Class != "" && len(setSlots[s.ID]["huashen"]) != len(s.Slots) {
			t.Errorf("class set %s: %d of %d slots reachable in huashen", s.ID, len(setSlots[s.ID]["huashen"]), len(s.Slots))
		}
	}
	for _, g := range p.Grades {
		if !soulGrades[g] {
			t.Errorf("soul grade %s unreachable", g)
		}
	}
}

// 07_qa/02 §6: zero illegal reach — every enumerated route obeys the source
// rules, checked independently of the generator.
func TestNoIllegalRoutes(t *testing.T) {
	p, _ := soulParams(t)
	monsters := map[string]MonsterDef{}
	for _, m := range p.Monsters {
		monsters[m.ID] = m
	}
	elitePlus := map[Tier]bool{"ELITE": true, "CAVE_BOSS": true, "REGION_BOSS": true, "RAID_BOSS": true}
	topCave := map[string]bool{"XUAN": true, "DI": true, "TIAN": true}
	for _, r := range routes(t, p) {
		for _, src := range r.Origins {
			m, ok := monsters[src.Monster]
			if !ok {
				t.Fatalf("route source %+v not a monster", src)
			}
			if src.Node < m.NodeMin || src.Node > m.NodeMax {
				t.Errorf("%s at node %d outside its range", m.ID, src.Node)
			}
			switch r.Kind {
			case RouteEquipment:
				rp, _ := p.realm(src.Node)
				if p.templateRealm(r.Template) != rp.Realm {
					t.Errorf("%s node %d yields %s of another series", m.ID, src.Node, r.Template)
				}
				if (r.Grade == "xian" || r.Grade == "shen") && !elitePlus[m.Tier] {
					t.Errorf("%s (%s) yields %s equipment", m.ID, m.Tier, r.Grade)
				}
				maxLevel := int(src.Node) * p.LevelsPerNode
				if r.SetID != "" && (!elitePlus[m.Tier] || maxLevel < p.Replace.SetLevelMin || p.gradeIndex(r.Grade) < p.gradeIndex("bao") || !slices.Contains(p.sourceSets(DeathEvent{MonsterID: m.ID, MapID: m.MapID}), r.SetID)) {
					t.Errorf("illegal set route %s from %s node %d grade %s", r.SetID, m.ID, src.Node, r.Grade)
				}
				if r.UniqueID != "" && (!elitePlus[m.Tier] || maxLevel < p.Replace.UniqueLevelMin || !slices.Contains(p.sourceUniques(DeathEvent{MonsterID: m.ID, MapID: m.MapID}), r.UniqueID)) {
					t.Errorf("illegal unique route %s from %s node %d", r.UniqueID, m.ID, src.Node)
				}
			case RouteSoul:
				if (r.Grade == "xian" || r.Grade == "shen") && !topCave[m.CaveTier] {
					t.Errorf("%s yields a %s soul outside XUAN/DI/TIAN caves", m.ID, r.Grade)
				}
				if m.Tier == "RAID_BOSS" && !m.FieldEvent {
					t.Errorf("raid instance %s yields souls", m.ID)
				}
				rs := p.region(m.Region)
				allowed := slices.Clone(rs.Common)
				if m.FieldEvent || slices.Contains(p.RareSpeciesTiers, m.Tier) {
					allowed = append(allowed, rs.Rare...)
				}
				if !slices.Contains(allowed, r.Species) {
					t.Errorf("%s yields species %s outside its region rule", m.ID, r.Species)
				}
			}
		}
	}
}
