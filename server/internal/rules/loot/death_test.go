package loot

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

type deathFile struct {
	Params struct {
		FormulaVersion string `json:"formula_version"`
		StoneBaseMin   int64  `json:"stone_base_min"`
		StoneBaseMax   int64  `json:"stone_base_max"`
		StoneMin       int64  `json:"stone_min"`
		Tiers          []struct {
			Tier           string `json:"tier"`
			EquipRolls     int    `json:"equip_rolls"`
			EquipBPS       int64  `json:"equip_bps"`
			SoulRolls      int    `json:"soul_rolls"`
			SoulBPS        int64  `json:"soul_bps"`
			MaterialRolls  int    `json:"material_rolls"`
			MaterialBPS    int64  `json:"material_bps"`
			MaterialQty    int64  `json:"material_qty"`
			Multiplier     int64  `json:"multiplier"`
			EssenceBPS     int64  `json:"essence_bps"`
			EssenceQty     int64  `json:"essence_qty"`
			VendorDiscount int64  `json:"vendor_discount"`
			SharedPool     bool   `json:"shared_pool"`
		} `json:"tiers"`
		Realms []struct {
			Realm             string `json:"realm"`
			NodeMin           int    `json:"node_min"`
			NodeMax           int    `json:"node_max"`
			Radicand          int64  `json:"radicand"`
			NormalCultivation int64  `json:"normal_cultivation"`
			Material          string `json:"material"`
		} `json:"realms"`
	} `json:"params"`
	HandCheck []struct {
		Node        int     `json:"node"`
		Cultivation float64 `json:"cultivation"`
		Equipment   float64 `json:"equipment"`
		Material    float64 `json:"material"`
		Stone       float64 `json:"stone"`
		Cap600r     float64 `json:"cap_600r"`
	} `json:"hand_check"`
}

func loadJSON(t testing.TB, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func testParams(t testing.TB) (Params, deathFile) {
	t.Helper()
	var f deathFile
	loadJSON(t, "testdata/death.json", &f)
	j := f.Params
	p := Params{FormulaVersion: j.FormulaVersion, StoneBaseMin: j.StoneBaseMin, StoneBaseMax: j.StoneBaseMax, StoneMin: j.StoneMin}
	for _, x := range j.Tiers {
		p.Tiers = append(p.Tiers, TierProfile{
			Tier: Tier(x.Tier), EquipRolls: x.EquipRolls, EquipChance: num.BPS(x.EquipBPS),
			SoulRolls: x.SoulRolls, SoulChance: num.BPS(x.SoulBPS),
			MaterialRolls: x.MaterialRolls, MaterialChance: num.BPS(x.MaterialBPS), MaterialQty: x.MaterialQty,
			Multiplier: x.Multiplier, EssenceChance: num.BPS(x.EssenceBPS), EssenceQty: x.EssenceQty,
			VendorDiscount: x.VendorDiscount, SharedPool: x.SharedPool,
		})
	}
	for _, r := range j.Realms {
		p.Realms = append(p.Realms, RealmProfile{
			Realm: build.RealmID(r.Realm), NodeMin: build.Node(r.NodeMin), NodeMax: build.Node(r.NodeMax),
			Radicand: num.RealmRadicand(r.Radicand), NormalCultivation: r.NormalCultivation, Material: build.MaterialID(r.Material),
		})
	}
	extendParams(t, &p)
	if err := p.Validate(); err != nil {
		t.Fatalf("params invalid: %v", err)
	}
	return p, f
}

// fakeStream: low succeeds every chance with a positive numerator and draws
// the minimum; high fails every chance below certainty and draws the maximum.
type fakeStream struct {
	high  bool
	audit rng.Audit
}

func (s *fakeStream) Uint64() uint64 { s.audit.Draws++; return 0 }
func (s *fakeStream) Uint64N(n uint64) uint64 {
	s.audit.Draws++
	if s.high {
		return n - 1
	}
	return 0
}
func (s *fakeStream) IntN(n int) int          { return int(s.Uint64N(uint64(n))) }
func (s *fakeStream) Float64() float64        { s.audit.Draws++; return 0 }
func (s *fakeStream) Chance(n, d uint64) bool { return s.Uint64N(d) < n }
func (s *fakeStream) WeightedPick(w []uint64) (int, error) {
	var total uint64
	for _, x := range w {
		total += x
	}
	if total == 0 {
		return 0, rng.ErrNoWeights
	}
	x := s.Uint64N(total)
	for i, v := range w {
		if x < v {
			return i, nil
		}
		x -= v
	}
	return 0, nil
}
func (s *fakeStream) Audit() rng.Audit { return s.audit }

type fakeStreams struct{ high bool }

func (f fakeStreams) Combat(e, q uint64, tag string) rng.Stream {
	return &fakeStream{high: f.high, audit: rng.Audit{Purpose: rng.Combat, EventID: e, Seq: q, Tag: tag}}
}
func (f fakeStreams) Loot(e, q uint64) rng.Stream {
	return &fakeStream{high: f.high, audit: rng.Audit{Purpose: rng.Loot, EventID: e, Seq: q}}
}
func (f fakeStreams) Gen(e, q uint64) rng.Stream {
	return &fakeStream{high: f.high, audit: rng.Audit{Purpose: rng.Gen, EventID: e, Seq: q}}
}

func death(tier string, node int) DeathEvent {
	return DeathEvent{EventID: 77, MonsterID: "m", Tier: Tier(tier), Node: build.Node(node), Region: "QINGQIU", Eligible: 1, GenEventIDs: []uint64{1001, 1002, 1003, 1004, 1005, 1006, 1007, 1008}}
}

func resolve(t *testing.T, p Params, ev DeathEvent, s contract.Streams) DeathResult {
	t.Helper()
	r, err := ResolveDeath(p, ev, s)
	if err != nil {
		t.Fatalf("ResolveDeath: %v", err)
	}
	return r
}

// 00 §11 "150 杀手算": 150 normal kills per realm give cultivation 150×base,
// 3 equipment, 30 materials and the exact spirit-stone formula value, never
// above 600r (DEC-2026-042).
func TestExpectedYield150Kills(t *testing.T) {
	p, f := testParams(t)
	for _, h := range f.HandCheck {
		e, err := ExpectedYield(p, "NORMAL", build.Node(h.Node), 150)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(e.Cultivation-h.Cultivation) > 1e-9 || math.Abs(e.Equipment-h.Equipment) > 1e-9 || math.Abs(e.Material-h.Material) > 1e-9 {
			t.Errorf("node %d: %+v", h.Node, e)
		}
		if math.Abs(e.SpiritStone-h.Stone) > 1e-6 || e.SpiritStone > h.Cap600r {
			t.Errorf("node %d: stone %.4f, want %.0f (≤ %.3f)", h.Node, e.SpiritStone, h.Stone, h.Cap600r)
		}
	}
}

// 11 §4: stone = max(1, floor(base × r × tier multiplier)) with r from the
// monster's node; the normal kill that yields equipment has its base cut by 1.
func TestSpiritStoneFormula(t *testing.T) {
	p, _ := testParams(t)
	noEquip := resolve(t, p, death("NORMAL", 1), fakeStreams{high: true}) // base 5, no equipment
	if noEquip.SpiritStone != 5 || len(noEquip.Equipment) != 0 {
		t.Fatalf("node 1 high: stone %d, equipment %d", noEquip.SpiritStone, len(noEquip.Equipment))
	}
	withEquip := resolve(t, p, death("NORMAL", 1), fakeStreams{}) // base 3, equipment, base − 1
	if withEquip.SpiritStone != 2 || len(withEquip.Equipment) != 1 {
		t.Fatalf("node 1 low: stone %d, equipment %d", withEquip.SpiritStone, len(withEquip.Equipment))
	}
	n5 := resolve(t, p, death("NORMAL", 5), fakeStreams{high: true})
	if n5.SpiritStone != 7 { // floor(5 × √2)
		t.Fatalf("node 5: %d, want 7", n5.SpiritStone)
	}
	elite := resolve(t, p, death("ELITE", 4), fakeStreams{high: true}) // 5 × 1 × 8, no vendor discount
	if elite.SpiritStone != 40 {
		t.Fatalf("elite node 4: %d, want 40", elite.SpiritStone)
	}
	eliteLow := resolve(t, p, death("ELITE", 4), fakeStreams{})
	if eliteLow.SpiritStone != 24 { // 3 × 8: the discount applies to normal kills only
		t.Fatalf("elite with equipment: %d, want 24", eliteLow.SpiritStone)
	}
	tiny := p
	tiny.StoneBaseMin, tiny.StoneBaseMax = 1, 1
	if r := resolve(t, tiny, death("NORMAL", 1), fakeStreams{}); r.SpiritStone != 1 {
		t.Fatalf("minimum stone: %d, want 1", r.SpiritStone)
	}
}

// 10 §9: draw counts and success rates of the six tiers.
func TestTierDrawCounts(t *testing.T) {
	p, _ := testParams(t)
	for _, tp := range p.Tiers {
		all := resolve(t, p, death(string(tp.Tier), 1), fakeStreams{})
		wantSouls := tp.SoulRolls
		if slices.Contains(p.InstanceNoSoulTiers, tp.Tier) {
			wantSouls = 0 // instance version (10 §10.2); the field event version is in souls_test.go
		}
		if len(all.Equipment) != tp.EquipRolls || len(all.Souls) != wantSouls {
			t.Errorf("%s all succeed: equipment %d souls %d", tp.Tier, len(all.Equipment), len(all.Souls))
		}
		if len(all.Materials) != 1 || all.Materials[0].Qty != tp.MaterialQty*int64(tp.MaterialRolls) {
			t.Errorf("%s materials %+v", tp.Tier, all.Materials)
		}
		if all.Cultivation != 10*tp.Multiplier {
			t.Errorf("%s cultivation %d", tp.Tier, all.Cultivation)
		}
		none := resolve(t, p, death(string(tp.Tier), 1), fakeStreams{high: true})
		wantEquip := 0
		if tp.EquipChance == num.BPSScale {
			wantEquip = tp.EquipRolls
		}
		if len(none.Equipment) != wantEquip || len(none.Souls) != 0 {
			t.Errorf("%s all fail: equipment %d souls %d", tp.Tier, len(none.Equipment), len(none.Souls))
		}
		wantMat := tp.MaterialChance == num.BPSScale
		if (len(none.Materials) == 1) != wantMat {
			t.Errorf("%s all fail: materials %+v", tp.Tier, none.Materials)
		}
	}
}

// 10 §8: a step without a legal candidate leaves that draw empty and does
// not switch to another asset type.
func TestEmptyDrawDoesNotSwitchAsset(t *testing.T) {
	p, _ := testParams(t)
	p.Realms[0].Material = ""
	r := resolve(t, p, death("NORMAL", 1), fakeStreams{})
	if len(r.Materials) != 0 || len(r.Equipment) != 1 || len(r.Souls) != 1 {
		t.Fatalf("empty material draw changed other assets: %+v", r)
	}
}

// 10 §9: boss equipment draws belong to a shared pool: more eligible
// participants do not add draws. No eligible participant yields nothing.
func TestBossSharedPool(t *testing.T) {
	p, _ := testParams(t)
	ev := death("RAID_BOSS", 17)
	one := resolve(t, p, ev, fakeStreams{})
	ev.Eligible = 20
	many := resolve(t, p, ev, fakeStreams{})
	if len(one.Equipment) != 4 || len(many.Equipment) != 4 || one.SpiritStone != many.SpiritStone {
		t.Fatalf("shared pool grew: %d vs %d", len(one.Equipment), len(many.Equipment))
	}
	ev.Eligible = 0
	if r := resolve(t, p, ev, fakeStreams{}); len(r.Equipment) != 0 || r.SpiritStone != 0 || r.Cultivation != 0 {
		t.Fatalf("no eligible participant still rewarded: %+v", r)
	}
}

// 11 §4: cave essence by tier, unaffected by luck and auto battle; only in
// qualifying caves.
func TestCaveEssence(t *testing.T) {
	p, _ := testParams(t)
	for _, tp := range p.Tiers {
		ev := death(string(tp.Tier), 9)
		ev.EssenceEligible = true
		a := resolve(t, p, ev, fakeStreams{})
		ev.Luck, ev.AutoBattle = 40, true
		b := resolve(t, p, ev, fakeStreams{})
		if a.Essence != tp.EssenceQty || b.Essence != a.Essence {
			t.Errorf("%s essence %d / %d, want %d", tp.Tier, a.Essence, b.Essence, tp.EssenceQty)
		}
		ev.EssenceEligible = false
		if r := resolve(t, p, ev, fakeStreams{}); r.Essence != 0 {
			t.Errorf("%s essence outside a cave", tp.Tier)
		}
	}
}

// Replaying one death event 100 times gives the same result; TC-RNG-001: a
// combat stream consuming 10 more draws does not change the drop.
func TestReplayDeterministic(t *testing.T) {
	p, _ := testParams(t)
	ev := death("REGION_BOSS", 9)
	ev.EssenceEligible = true
	first := resolve(t, p, ev, contract.PlatformStreams{})
	for range 100 {
		if again := resolve(t, p, ev, contract.PlatformStreams{}); !reflect.DeepEqual(first, again) {
			t.Fatal("replay differs")
		}
	}
	c := rng.NewCombat(ev.EventID, 1, "atk")
	for range 10 {
		c.Uint64()
	}
	if after := resolve(t, p, ev, contract.PlatformStreams{}); !reflect.DeepEqual(first, after) {
		t.Fatal("combat draws changed the drop (TC-RNG-001)")
	}
	if len(first.Rolls) == 0 || len(first.Rolls[0].Path) == 0 || first.Rolls[0].Path[0].Stream.Purpose != rng.Loot {
		t.Fatalf("roll path missing: %+v", first.Rolls)
	}
	if first.DeathEventID != ev.EventID || first.FormulaVersion != p.FormulaVersion {
		t.Fatalf("audit fields: %+v", first)
	}
}

func TestResolveDeathRejectsBadInput(t *testing.T) {
	p, _ := testParams(t)
	if _, err := ResolveDeath(p, death("NOPE", 1), fakeStreams{}); err == nil {
		t.Error("unknown tier accepted")
	}
	if _, err := ResolveDeath(p, death("NORMAL", 21), fakeStreams{}); err == nil {
		t.Error("node outside every realm accepted")
	}
	ev := death("RAID_BOSS", 1)
	ev.GenEventIDs = ev.GenEventIDs[:2]
	if _, err := ResolveDeath(p, ev, fakeStreams{}); err == nil {
		t.Error("too few generation event IDs accepted")
	}
	bad := p
	bad.Tiers = append([]TierProfile(nil), p.Tiers...)
	bad.Tiers[0].EquipChance = 20000
	if bad.Validate() == nil {
		t.Error("chance above 100% accepted")
	}
}
