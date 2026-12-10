package loot

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strconv"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

func realmOf(t testing.TB, r Rules, node int) rloot.RealmProfile {
	t.Helper()
	for _, rp := range r.Loot.Realms {
		if build.Node(node) >= rp.NodeMin && build.Node(node) <= rp.NodeMax {
			return rp
		}
	}
	t.Fatalf("node %d in no realm", node)
	return rloot.RealmProfile{}
}

// stoneBase is the drawn spirit stone base recorded in the plan's audit.
func stoneBase(t testing.TB, p lootplan.Plan) int64 {
	t.Helper()
	rs := rollsOf(p, lootplan.RollSpiritStone)
	if len(rs) != 1 || rs[0].DrawSeq != rloot.SeqSpiritStone {
		t.Fatalf("death %d: stone rolls %+v", p.DeathEvent, rs)
	}
	b, err := strconv.ParseInt(rs[0].Roll.Path[0].Result, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func ownerGrant(t testing.TB, p lootplan.Plan) lootplan.Grant {
	t.Helper()
	if len(p.Grants) != 1 || p.Grants[0].CharacterID != ownerChar {
		t.Fatalf("death %d: grants %+v, want one for the owner", p.DeathEvent, p.Grants)
	}
	return p.Grants[0]
}

// Spirit stone: the base is drawn in its range, then × the realm
// multiplier of the monster's node × the tier coefficient, floored, at
// least the minimum (11 §4). A normal kill that yields equipment loses the
// vendor discount from the base first (00 §3 note; rules/loot applies it).
func TestSpiritStoneAndVendorDiscount(t *testing.T) {
	_, r := repoConfig(t)
	cases := []struct {
		profile string
		node    int
	}{{"normal", 1}, {"normal", 9}, {"rare", 1}, {"elite", 5}}
	sawDiscount := false
	for _, c := range cases {
		tp, rp := tierOfProfile(t, r, c.profile), realmOf(t, r, c.node)
		for death := uint64(1); death <= 3000; death++ {
			p := plan(t, r, engagement(death, c.profile, c.node))
			base := stoneBase(t, p)
			if base < r.Loot.StoneBaseMin || base > r.Loot.StoneBaseMax {
				t.Fatalf("base %d outside [%d,%d]", base, r.Loot.StoneBaseMin, r.Loot.StoneBaseMax)
			}
			equipped := len(dropsOf(p, lootplan.RollEquipment)) > 0
			if equipped {
				base -= tp.VendorDiscount
				sawDiscount = sawDiscount || tp.VendorDiscount > 0
			}
			v, err := rp.Radicand.Scale(max(base, 0)*tp.Multiplier, num.Floor)
			if err != nil {
				t.Fatal(err)
			}
			want := max(v, r.Loot.StoneMin)
			g := ownerGrant(t, p)
			if g.SpiritStone != want || g.SpiritStone < 1 || g.CurrencyID != r.Currency {
				t.Fatalf("%s node %d death %d: stone %d %q, want %d", c.profile, c.node, death, g.SpiritStone, g.CurrencyID, want)
			}
		}
	}
	if !sawDiscount {
		t.Fatal("no normal kill with equipment in the sample: the vendor discount went untested")
	}
	if tierOfProfile(t, r, "normal").VendorDiscount != 1 || tierOfProfile(t, r, "rare").VendorDiscount != 0 {
		t.Fatal("vendor discount is 1 for normal monsters only (configuration)")
	}
}

// Cultivation: the realm's normal kill cultivation × the tier coefficient
// (the multiplier zones are all 1 in this phase).
func TestCultivation(t *testing.T) {
	_, r := repoConfig(t)
	for _, profile := range []string{"normal", "rare", "elite"} {
		for _, node := range []int{1, 9} {
			want := realmOf(t, r, node).NormalCultivation * tierOfProfile(t, r, profile).Multiplier
			if got := ownerGrant(t, plan(t, r, engagement(1, profile, node))).Cultivation; got != want || got <= 0 {
				t.Fatalf("%s node %d: cultivation %d, want %d", profile, node, got, want)
			}
		}
	}
}

// FIRST_HIT: everything belongs to the effective first attacker; the
// participant who dealt more damage gets nothing. Drops are protected for
// the configured time from the kill and expire by category.
func TestFirstHitOwnsTheDeath(t *testing.T) {
	_, r := repoConfig(t)
	var drops int
	for death := uint64(1); death <= 60; death++ {
		p := plan(t, r, engagement(death, "rare", 1))
		if p.Attribution.Rule != lootplan.RuleFirstHit || p.Attribution.Owner != owner(ownerChar) {
			t.Fatalf("attribution %+v", p.Attribution)
		}
		ownerGrant(t, p)
		for _, d := range p.Drops {
			drops++
			ttl := r.GroundTTL.MaterialMs
			if d.Kind == lootplan.RollEquipment {
				ttl = r.GroundTTL.EquipmentMs
			}
			if d.Owner != owner(ownerChar) || d.ProtectedUntilUnixMs != killedAt+r.Profiles["rare"].ProtectionMs ||
				d.ExpiresAtUnixMs != killedAt+ttl {
				t.Fatalf("drop %+v", d)
			}
			if d.Item.Source.Class != string(build.SourceClassNatural) || d.Item.Place != instance.AtRef(instance.LocGround, d.DropID, 0) ||
				d.PosXMM != 1200 || d.PosYMM != 3400 {
				t.Fatalf("drop item %+v", d.Item)
			}
		}
	}
	if drops == 0 {
		t.Fatal("no drops in the sample")
	}
}

// Released or never taken: nobody is eligible, so only the death is
// recorded: no draw, no grant, no drop.
func TestNoOwnerIsAnEmptyPlan(t *testing.T) {
	_, r := repoConfig(t)
	e := engagement(3, "elite", 1)
	e.FirstHit = noOwner
	p := plan(t, r, e)
	if len(p.Rolls) != 0 || len(p.Grants) != 0 || len(p.Drops) != 0 || p.Attribution.Owner != noOwner {
		t.Fatalf("plan %+v", p)
	}
}

// The soul draws take their reserved sequence numbers but create no
// instance; skipping them leaves the equipment and material results as
// they were (CONTRACT.md §2).
func TestSoulPlaceholderLeavesOtherDrawsAlone(t *testing.T) {
	_, r := repoConfig(t)
	noSoul := r
	noSoul.Loot.Tiers = append([]rloot.TierProfile(nil), r.Loot.Tiers...)
	for i := range noSoul.Loot.Tiers {
		noSoul.Loot.Tiers[i].SoulRolls = 0
	}
	soulWins := 0
	for death := uint64(1); death <= 400; death++ {
		with, without := plan(t, r, engagement(death, "elite", 1)), plan(t, noSoul, engagement(death, "elite", 1))
		if len(dropsOf(with, lootplan.RollSoul)) != 0 {
			t.Fatalf("death %d: soul drop in a P2 plan", death)
		}
		for _, s := range rollsOf(with, lootplan.RollSoul) {
			if s.DrawSeq < rloot.SeqSoul || s.DrawSeq >= rloot.SeqMaterial || s.ResultItemID != 0 || s.DropID != 0 {
				t.Fatalf("death %d: soul audit %+v", death, s)
			}
			if s.Roll.Path[0].Result != "" {
				soulWins++
			}
		}
		if !reflect.DeepEqual(with.Drops, without.Drops) || !reflect.DeepEqual(with.Grants, without.Grants) {
			t.Fatalf("death %d: the soul step changed equipment, material or grants", death)
		}
	}
	if soulWins == 0 {
		t.Fatal("no successful soul draw in the sample")
	}
}

// The same death replayed 100 times gives byte-identical plans (10 §13.2;
// CONTRACT.md §1); the plan hash is filled and the plan validates.
func TestReplayIsByteIdentical(t *testing.T) {
	_, r := repoConfig(t)
	d := freeze(t, r, engagement(4242, "rare", 2))
	pl := NewPlanner(r)
	first, err := pl.Plan(d)
	if err != nil {
		t.Fatal(err)
	}
	if h, _ := first.Hash(); first.PlanHash == "" || first.PlanHash != h {
		t.Fatalf("plan hash %q, want %q", first.PlanHash, h)
	}
	if err := first.Validate(); err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(first)
	for i := range 100 {
		p, err := pl.Plan(d)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := json.Marshal(p)
		if !bytes.Equal(got, want) {
			t.Fatalf("replay %d differs", i)
		}
	}
}
