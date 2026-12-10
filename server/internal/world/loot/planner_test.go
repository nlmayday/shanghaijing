package loot

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

const (
	killedAt  = int64(1_000_000)
	ownerChar = int64(9001)
	otherChar = int64(9002)
)

// engagement is a death of a monster of profile at node, first-hit owned
// by ownerChar, with otherChar also hitting.
func engagement(death uint64, profile string, node int) Engagement {
	return Engagement{
		Death: lootplan.DeathEventID(death),
		Source: lootplan.Source{MapID: "w01", MapInstance: "w01#1", Region: "qingqiu", MonsterTemplateID: "m101",
			MonsterEntityID: 77, LootProfileID: profile, Node: node, PosXMM: 1200, PosYMM: 3400},
		KilledAtUnixMs: killedAt,
		FirstHit:       owner(ownerChar),
		Participants: []lootplan.Participant{
			{CharacterID: ownerChar, FirstActionUnixMs: killedAt - 5000, LastActionUnixMs: killedAt, Damage: 100},
			{CharacterID: otherChar, FirstActionUnixMs: killedAt - 3000, LastActionUnixMs: killedAt - 1000, Damage: 900},
		},
	}
}

func freeze(t testing.TB, r Rules, e Engagement) Death {
	t.Helper()
	d, err := Freeze(r, e, id.NewSequence(int64(e.Death)*1000+1))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func plan(t testing.TB, r Rules, e Engagement) lootplan.Plan {
	t.Helper()
	p, err := NewPlanner(r).Plan(freeze(t, r, e))
	if err != nil {
		t.Fatalf("death %d: %v", e.Death, err)
	}
	return p
}

func tierOfProfile(t testing.TB, r Rules, profile string) rloot.TierProfile {
	t.Helper()
	for _, tp := range r.Loot.Tiers {
		if tp.Tier == r.Profiles[profile].Tier {
			return tp
		}
	}
	t.Fatalf("no tier for %s", profile)
	return rloot.TierProfile{}
}

func rollsOf(p lootplan.Plan, k lootplan.RollKind) []lootplan.RollAudit {
	var out []lootplan.RollAudit
	for _, r := range p.Rolls {
		if r.Kind == k {
			out = append(out, r)
		}
	}
	return out
}

func dropsOf(p lootplan.Plan, k lootplan.RollKind) []lootplan.Drop {
	var out []lootplan.Drop
	for _, d := range p.Drops {
		if d.Kind == k {
			out = append(out, d)
		}
	}
	return out
}

// success replays the RNG_LOOT success draw of one sequence number.
func success(death, seq uint64, c num.BPS) bool {
	return rng.NewLoot(death, seq).Uint64N(num.BPSScale) < uint64(c)
}

// Freeze takes every ID the plan can need at the death: one generation
// event per equipment and soul draw, one drop and one item per equipment
// draw plus the merged material drop. All distinct.
func TestFreezeTakesIDs(t *testing.T) {
	_, r := repoConfig(t)
	tp := tierOfProfile(t, r, "elite")
	d := freeze(t, r, engagement(5, "elite", 1))
	if len(d.GenEventIDs) != tp.EquipRolls+tp.SoulRolls || len(d.DropIDs) != tp.EquipRolls+1 || len(d.ItemIDs) != tp.EquipRolls+1 {
		t.Fatalf("ids: gen %d drop %d item %d", len(d.GenEventIDs), len(d.DropIDs), len(d.ItemIDs))
	}
	seen := map[uint64]bool{}
	for _, v := range append(append(slices.Clone(d.GenEventIDs), i64s(d.DropIDs)...), i64s(d.ItemIDs)...) {
		if v == 0 || seen[v] {
			t.Fatalf("id %d zero or repeated", v)
		}
		seen[v] = true
	}
}

func i64s(v []int64) []uint64 {
	out := make([]uint64, len(v))
	for i, x := range v {
		out[i] = uint64(x)
	}
	return out
}

// Normal, rare and elite: the equipment, soul and material draw counts and
// every draw's success equal the configuration under fixed seeds (A12a
// test 2, without the region boss).
func TestDrawCountsAndSuccessMatchConfig(t *testing.T) {
	_, r := repoConfig(t)
	for _, profile := range []string{"normal", "rare", "elite"} {
		tp := tierOfProfile(t, r, profile)
		equips := 0
		for death := uint64(1); death <= 300; death++ {
			p := plan(t, r, engagement(death, profile, 1))
			eq, souls, mats := rollsOf(p, lootplan.RollEquipment), rollsOf(p, lootplan.RollSoul), rollsOf(p, lootplan.RollMaterial)
			if len(eq) != tp.EquipRolls || len(souls) != tp.SoulRolls || len(mats) != tp.MaterialRolls {
				t.Fatalf("%s death %d: rolls equip %d soul %d material %d", profile, death, len(eq), len(souls), len(mats))
			}
			won := 0
			for k, roll := range eq {
				seq := rloot.SeqEquipment + uint64(k)*rloot.SeqStride
				if roll.DrawSeq != seq {
					t.Fatalf("%s death %d: equipment draw %d at seq %d", profile, death, k, roll.DrawSeq)
				}
				if success(death, seq, tp.EquipChance) {
					won++
				}
			}
			if got := len(dropsOf(p, lootplan.RollEquipment)); got != won {
				t.Fatalf("%s death %d: %d equipment drops, %d successful draws", profile, death, got, won)
			}
			equips += won
			wantMat := int64(0)
			for k := range mats {
				if success(death, rloot.SeqMaterial+uint64(k), tp.MaterialChance) {
					wantMat += tp.MaterialQty
				}
			}
			assertMaterial(t, p, wantMat)
		}
		if equips == 0 && profile != "normal" {
			t.Errorf("%s: no equipment in 300 deaths", profile)
		}
	}
}

func assertMaterial(t *testing.T, p lootplan.Plan, want int64) {
	t.Helper()
	m := dropsOf(p, lootplan.RollMaterial)
	switch {
	case want == 0 && len(m) != 0:
		t.Fatalf("death %d: material drop without a success", p.DeathEvent)
	case want > 0 && (len(m) != 1 || m[0].Item.Amount != want || m[0].DrawSeq != rloot.SeqMaterial):
		t.Fatalf("death %d: material %+v, want one stack of %d at %d", p.DeathEvent, m, want, rloot.SeqMaterial)
	}
}

// A successful draw without a legal candidate yields nothing: no other
// asset type stands in and nothing is redrawn (10 §8 last paragraph).
func TestNoCandidateIsEmpty(t *testing.T) {
	_, r := repoConfig(t)
	bare := r
	bare.Loot.Templates = nil
	for death := uint64(1); death <= 200; death++ {
		full, empty := plan(t, r, engagement(death, "rare", 1)), plan(t, bare, engagement(death, "rare", 1))
		if len(dropsOf(empty, lootplan.RollEquipment)) != 0 {
			t.Fatalf("death %d: equipment without a template", death)
		}
		if len(empty.Rolls) != len(full.Rolls) || len(rollsOf(empty, lootplan.RollMaterial)) != len(rollsOf(full, lootplan.RollMaterial)) {
			t.Fatalf("death %d: draws changed: %d vs %d", death, len(empty.Rolls), len(full.Rolls))
		}
		fm, em := dropsOf(full, lootplan.RollMaterial), dropsOf(empty, lootplan.RollMaterial)
		if len(fm) != len(em) || (len(fm) == 1 && fm[0].Item.Amount != em[0].Item.Amount) {
			t.Fatalf("death %d: material changed", death)
		}
	}
}

// Grades read the source's pool; grades the source may not yield are
// removed and the rest renormalised (10 §8 step 6): a normal monster
// never drops a top grade, and the filtered pool still sums to the total.
func TestGradePoolFilteredAndRenormalised(t *testing.T) {
	_, r := repoConfig(t)
	dist, err := rloot.GradePool(r.Loot, rloot.DeathEvent{Tier: r.Profiles["normal"].Tier, Node: 1})
	if err != nil {
		t.Fatal(err)
	}
	var sum uint64
	for i, w := range dist.Weights {
		sum += w
		if slices.Contains(r.Loot.TopGrades, r.Loot.Grades[i]) && w != 0 {
			t.Fatalf("normal pool keeps top grade %s", r.Loot.Grades[i])
		}
	}
	if sum != r.Loot.PoolTotal {
		t.Fatalf("filtered pool sums to %d, want %d", sum, r.Loot.PoolTotal)
	}
	for death := uint64(1); death <= 3000; death++ {
		for _, d := range dropsOf(plan(t, r, engagement(death, "normal", 1)), lootplan.RollEquipment) {
			if slices.Contains(r.Loot.TopGrades, build.Grade(d.Equipment.QualityID)) {
				t.Fatalf("death %d: normal monster dropped %s", death, d.Equipment.QualityID)
			}
		}
	}
}

// Item levels fall in the monster node's five-level band; slots are equally
// weighted and weapons pick one of four classes with equal weight
// (10 §10.3): every slot and every class shows up.
func TestLevelBandSlotsAndClasses(t *testing.T) {
	_, r := repoConfig(t)
	if len(r.Loot.Classes) != 4 {
		t.Fatalf("%d weapon classes, want 4", len(r.Loot.Classes))
	}
	for _, s := range r.Loot.Slots {
		if s.Weight != r.Loot.Slots[0].Weight {
			t.Fatalf("slot %s weight %d differs", s.Slot, s.Weight)
		}
	}
	const node = 3
	lo, hi := (node-1)*r.Loot.LevelsPerNode+1, node*r.Loot.LevelsPerNode
	slots, classes := map[string]bool{}, map[string]bool{}
	for death := uint64(1); death <= 1500; death++ {
		p := plan(t, r, engagement(death, "elite", node))
		for _, d := range dropsOf(p, lootplan.RollEquipment) {
			if d.Equipment.ItemLevel < lo || d.Equipment.ItemLevel > hi {
				t.Fatalf("death %d: item level %d outside [%d,%d]", death, d.Equipment.ItemLevel, lo, hi)
			}
			slots[d.Equipment.SlotID] = true
		}
		for _, roll := range rollsOf(p, lootplan.RollEquipment) {
			for _, st := range roll.Roll.Path {
				if st.Step == rloot.StepClass {
					classes[st.Result] = true
				}
			}
		}
	}
	if len(slots) != len(r.Loot.Slots) || len(classes) != len(r.Loot.Classes) {
		t.Fatalf("slots seen %v, classes seen %v", slots, classes)
	}
}
