package sim

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

func lootBundle(t *testing.T) bind.Bundle {
	t.Helper()
	b := formalBundle(t)
	for _, p := range []bind.Package{bind.Loot, bind.Item, bind.Soul} {
		if err := b.Err(p); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
	}
	return b
}

// P0-D12 测试先行 3 (00 §11 "150 杀手算", "普通掉落期望"): on the formal
// configuration the 150-kill table equals the A line's hand check
// (rules/loot/testdata/death.json).
func TestHand150FormalConfig(t *testing.T) {
	var fx struct {
		HandCheck []struct {
			Node        int     `json:"node"`
			Cultivation float64 `json:"cultivation"`
			Equipment   float64 `json:"equipment"`
			Material    float64 `json:"material"`
			Stone       float64 `json:"stone"`
			Cap600r     float64 `json:"cap_600r"`
		} `json:"hand_check"`
	}
	src, err := os.ReadFile(filepath.Join("..", "rules", "loot", "testdata", "death.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(src, &fx); err != nil {
		t.Fatal(err)
	}
	b := lootBundle(t)
	sec, err := Hand150(b.Loot.Params, b.Econ.Params)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range fx.HandCheck {
		row := strconv.Itoa(h.Node)
		for col, want := range map[string]float64{"cultivation": h.Cultivation, "equipment": h.Equipment, "material": h.Material, "spirit_stone": h.Stone} {
			got, err := strconv.ParseFloat(cell(t, sec, row, col), 64)
			if err != nil || got != want {
				t.Errorf("node %d %s = %s, want %v", h.Node, col, cell(t, sec, row, col), want)
			}
		}
		if cell(t, sec, row, "within_600r") != "true" {
			t.Errorf("node %d above 600r", h.Node)
		}
	}
}

// combatHungry draws extra combat randomness before every loot or
// generation stream it hands out.
type combatHungry struct {
	extra int
	base  contract.PlatformStreams
}

func (c combatHungry) burn(eventID uint64) {
	s := c.base.Combat(eventID, 1, "hit")
	for range c.extra {
		s.Uint64()
	}
}
func (c combatHungry) Combat(eventID, seq uint64, tag string) rng.Stream {
	return c.base.Combat(eventID, seq, tag)
}
func (c combatHungry) Loot(eventID, seq uint64) rng.Stream {
	c.burn(eventID)
	return c.base.Loot(eventID, seq)
}
func (c combatHungry) Gen(eventID, seq uint64) rng.Stream {
	c.burn(eventID)
	return c.base.Gen(eventID, seq)
}

// P0-D12 测试先行 4 (TC-RNG-001 完整版): the same death event replayed after
// the combat stream consumed 10 more draws yields the same loot and the same
// generated equipment and soul instances.
func TestReplayAfterExtraCombatDraws(t *testing.T) {
	b := lootBundle(t)
	ev := loot.DeathEvent{EventID: 4242, MonsterID: "", Tier: "RAID_BOSS", Node: 17, Eligible: 1, FieldEvent: true}
	if len(b.Loot.Params.Regions) > 0 {
		ev.Region = b.Loot.Params.Regions[0].Region
	}
	for k := range uint64(16) {
		ev.GenEventIDs = append(ev.GenEventIDs, 900_000+k)
	}
	a, err := ResolveWithInstances(b, ev, contract.PlatformStreams{})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Equipment) == 0 {
		t.Fatal("raid boss dropped no equipment; pick another event")
	}
	c, err := ResolveWithInstances(b, ev, combatHungry{extra: 10})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, c) {
		t.Fatalf("replay differs:\n%+v\n%+v", a, c)
	}
}

// The loot report on a small sample: every regular-pool metric's
// theoretical value lies inside its 99% interval, tail pools reach 1000
// expected hits, generation has no illegal result and reachability has no
// unreachable or illegally reachable target.
func TestLootReportSmall(t *testing.T) {
	b := lootBundle(t)
	rep, err := Loot(LootInput{Bundle: b, Seed: 7, Samples: 20_000, GenSamples: 20_000, SoulSamples: 100_000})
	if err != nil {
		t.Fatal(err)
	}
	sum := sectionByTitle(t, rep, "区间判定汇总")
	if v := sum.Rows[0][len(sum.Rows[0])-1]; v != ciConsistent {
		t.Errorf("interval summary %v", sum.Rows)
	}
	legal := sectionByTitle(t, rep, "生成合法性")
	for _, r := range legal.Rows {
		if r[2] != "0" || r[3] != "0" {
			t.Errorf("legality %v", r)
		}
	}
	for _, title := range []string{"常规池：实测值、理论值与 99% 置信区间", "尾部池：品阶抽取", "生成合法性", "来源可达性", "150 杀手算（普通怪，每有效小时）"} {
		sectionByTitle(t, rep, title)
	}
	reach := sectionByTitle(t, rep, "来源可达性")
	for _, kind := range []string{"unique", "set", "equipment_grade", "soul_grade", "soul_species"} {
		if cell(t, reach, kind, "unreachable") != "0" || cell(t, reach, kind, "illegal") != "0" {
			t.Errorf("%s reachability %v", kind, reach)
		}
	}
	if cell(t, reach, "unique", "reachable") != "8" || cell(t, reach, "set", "reachable") != "7" ||
		cell(t, reach, "equipment_grade", "reachable") != "5" || cell(t, reach, "soul_grade", "reachable") != "5" ||
		cell(t, reach, "soul_species", "reachable") != "6" {
		t.Errorf("reachable counts %v", reach.Rows)
	}
	_ = build.Node(0)
}

// The fragment model (P0-G08 待核项“兽魂碎片的供需”): with a zero death rate
// the only demand left is washing; without soul drops supply is 0.
func TestFragmentModelEdges(t *testing.T) {
	b := lootBundle(t)
	in := DefaultFragmentInput(b)
	in.DeathsPerHour = 0
	rows, err := FragmentFlows(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Repair != 0 || r.Demand != r.Wash {
			t.Errorf("%s with no deaths: repair %v wash %v demand %v", r.Scene, r.Repair, r.Wash, r.Demand)
		}
		if r.Wash <= 0 && r.TopDropsPerHour > 0 {
			t.Errorf("%s: top souls drop but wash demand %v", r.Scene, r.Wash)
		}
	}
	in = DefaultFragmentInput(b)
	in.SoulDropScale = 0
	rows, err = FragmentFlows(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Supply != 0 {
			t.Errorf("%s with no soul drops: supply %v", r.Scene, r.Supply)
		}
	}
}
