package loot

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// P2-A12b: the region boss's shared pool (02_requirements/10 §7, §8, §9,
// §10.1; 11 §4). Draw counts and success rates are the region_boss row's;
// the pool goes to the contribution-qualified only and never grows with
// them.

// bossPlanner is the planner as the game server assembles it: the default
// strategies plus CONTRIBUTION.
func bossPlanner(r Rules) Planner {
	return NewPlanner(r).WithAttributors(DefaultAttributors().With(ContributionAttributor{}))
}

// fighter is one boss participant's parts.
type fighter struct {
	char                               int64
	damage, healing, tanking, mechanic int64
	mark                               bool
}

// bossEngagement is a W01 boss (m108) death with the contribution frozen as
// Book.Died freezes it (FreezeContribution with the formal rule).
func bossEngagement(t testing.TB, death uint64, fs ...fighter) Engagement {
	t.Helper()
	_, r := repoConfig(t)
	cp, ok := r.ContributionOf("m108")
	if !ok {
		t.Fatal("m108 has no contribution rule")
	}
	parts := make([]lootplan.Participant, 0, len(fs))
	for _, f := range fs {
		parts = append(parts, lootplan.Participant{CharacterID: f.char, FirstActionUnixMs: killedAt - 60_000,
			LastActionUnixMs: killedAt, Damage: f.damage, Healing: f.healing, Tanking: f.tanking, Mechanic: f.mechanic,
			MechanicMark: f.mark})
	}
	slices.SortFunc(parts, func(a, b lootplan.Participant) int { return int(a.CharacterID - b.CharacterID) })
	return Engagement{Death: lootplan.DeathEventID(death),
		Source: lootplan.Source{MapID: "w01", MapInstance: "w01#1", Region: "qingqiu", MonsterTemplateID: "m108",
			MonsterEntityID: 70, LootProfileID: "region_boss", Node: 1, PosXMM: 1200, PosYMM: 3400},
		KilledAtUnixMs: killedAt, FirstHit: noOwner, Participants: FreezeContribution(cp, parts)}
}

func bossPlan(t testing.TB, e Engagement) lootplan.Plan {
	t.Helper()
	_, r := repoConfig(t)
	p, err := bossPlanner(r).Plan(freeze(t, r, e))
	if err != nil {
		t.Fatalf("death %d: %v", e.Death, err)
	}
	return p
}

// grantOf is c's grant, false without one.
func grantOf(p lootplan.Plan, c int64) (lootplan.Grant, bool) {
	for _, g := range p.Grants {
		if g.CharacterID == c {
			return g, true
		}
	}
	return lootplan.Grant{}, false
}

func grantTotals(p lootplan.Plan) (stone, cult int64) {
	for _, g := range p.Grants {
		stone += g.SpiritStone
		cult += g.Cultivation
	}
	return stone, cult
}

// bossStoneBase is the death's spirit stone base draw.
func bossStoneBase(t testing.TB, p lootplan.Plan) int64 {
	t.Helper()
	rs := rollsOf(p, lootplan.RollSpiritStone)
	if len(rs) != 1 {
		t.Fatalf("death %d: %d stone draws", p.DeathEvent, len(rs))
	}
	return int64(rs[0].Roll.RollValue)
}

// The region boss row: equipment 2 draws × 100%, soul 1 × 30%, material
// 1 × 100% for 8 shares, cultivation and stone coefficient 40 (10 §9);
// every draw's success equals the configured chance, roll by roll under
// fixed seeds; equipment grades come from the region boss pool (10 §10.1).
func TestRegionBossDrawsMatchConfig(t *testing.T) {
	_, r := repoConfig(t)
	tp := tierOfProfile(t, r, "region_boss")
	if tp.EquipRolls != 2 || tp.EquipChance != 10000 || tp.SoulRolls != 1 || tp.SoulChance != 3000 ||
		tp.MaterialRolls != 1 || tp.MaterialChance != 10000 || tp.MaterialQty != 8 || tp.Multiplier != 40 {
		t.Fatalf("region boss row %+v", tp)
	}
	dist, err := rloot.GradePool(r.Loot, rloot.DeathEvent{Tier: tp.Tier, Node: 1, MonsterID: "m108"})
	if err != nil {
		t.Fatal(err)
	}
	souls := 0
	for death := uint64(1); death <= 300; death++ {
		p := bossPlan(t, bossEngagement(t, death, fighter{char: ownerChar, damage: 6000}, fighter{char: otherChar, damage: 4000}))
		eq, sr, mats := rollsOf(p, lootplan.RollEquipment), rollsOf(p, lootplan.RollSoul), rollsOf(p, lootplan.RollMaterial)
		if len(eq) != tp.EquipRolls || len(sr) != tp.SoulRolls || len(mats) != tp.MaterialRolls {
			t.Fatalf("death %d: rolls equip %d soul %d material %d", death, len(eq), len(sr), len(mats))
		}
		won := 0
		for k, roll := range eq {
			seq := rloot.SeqEquipment + uint64(k)*rloot.SeqStride
			if roll.DrawSeq != seq {
				t.Fatalf("death %d: equipment draw %d at %d", death, k, roll.DrawSeq)
			}
			if success(death, seq, tp.EquipChance) {
				won++
			}
		}
		drops := dropsOf(p, lootplan.RollEquipment)
		if len(drops) != won {
			t.Fatalf("death %d: %d equipment drops, %d successful draws", death, len(drops), won)
		}
		for _, d := range drops {
			g := slices.Index(r.Loot.Grades, build.Grade(d.Equipment.QualityID))
			if g < 0 || dist.Base[g] == 0 {
				t.Fatalf("death %d: grade %s outside the region boss pool", death, d.Equipment.QualityID)
			}
		}
		if success(death, rloot.SeqSoul, tp.SoulChance) {
			souls++
		}
		if len(dropsOf(p, lootplan.RollSoul)) != 0 {
			t.Fatalf("death %d: soul instance in P2", death)
		}
		mat := dropsOf(p, lootplan.RollMaterial)
		if len(mat) != 1 || mat[0].Item.Amount != tp.MaterialQty || mat[0].DrawSeq != rloot.SeqMaterial {
			t.Fatalf("death %d: material %+v", death, mat)
		}
		stone, cult := grantTotals(p)
		if want := bossStoneBase(t, p) * tp.Multiplier; stone != want { // node 1: r = 1
			t.Fatalf("death %d: stone pool %d, want %d", death, stone, want)
		}
		if want := r.Loot.Realms[0].NormalCultivation * tp.Multiplier; cult != want {
			t.Fatalf("death %d: cultivation pool %d, want %d", death, cult, want)
		}
	}
	if souls < 60 || souls > 120 { // 30% of 300
		t.Fatalf("%d soul successes in 300 deaths", souls)
	}
}

// The shared pool does not multiply with the qualified: the same death
// with 1, 2, 5 or 10 qualified players draws the same equipment, the same
// material and the same stone and cultivation totals (10 §9 "不能按参与人数复制").
func TestRegionBossPoolNotMultiplied(t *testing.T) {
	for death := uint64(1); death <= 100; death++ {
		var ref lootplan.Plan
		for _, n := range []int{1, 2, 5, 10} {
			fs := make([]fighter, n)
			for i := range fs {
				fs[i] = fighter{char: int64(100 + i), damage: int64(1000 + i)}
			}
			p := bossPlan(t, bossEngagement(t, death, fs...))
			if len(p.Attribution.Eligible) != n {
				t.Fatalf("death %d: %d eligible of %d", death, len(p.Attribution.Eligible), n)
			}
			if n == 1 {
				ref = p
				continue
			}
			if !slices.EqualFunc(dropsOf(p, lootplan.RollEquipment), dropsOf(ref, lootplan.RollEquipment), sameTemplate) {
				t.Fatalf("death %d: equipment differs with %d qualified", death, n)
			}
			if a, b := dropsOf(p, lootplan.RollMaterial), dropsOf(ref, lootplan.RollMaterial); len(a) != len(b) || a[0].Item.Amount != b[0].Item.Amount {
				t.Fatalf("death %d: material differs with %d qualified", death, n)
			}
			s, c := grantTotals(p)
			rs, rc := grantTotals(ref)
			if s != rs || c != rc || len(p.Grants) != n {
				t.Fatalf("death %d, %d qualified: totals %d/%d vs %d/%d in %d grants", death, n, s, c, rs, rc, len(p.Grants))
			}
		}
	}
}

func sameTemplate(a, b lootplan.Drop) bool {
	return a.Item.TemplateID == b.Item.TemplateID && a.Equipment.QualityID == b.Equipment.QualityID &&
		a.Equipment.ItemLevel == b.Equipment.ItemLevel && a.DrawSeq == b.DrawSeq
}

// Only the qualified share (10 §7): below the 3% threshold a character gets
// no grant, owns no drop and receives no draw; a key mechanic mark
// qualifies on its own. Spirit stone and cultivation are split equally,
// the remainder to the highest contributions. Every drop is protected for
// its recipient.
func TestRegionBossOnlyQualifiedShare(t *testing.T) {
	const a, low, mech = int64(501), int64(502), int64(503)
	seen := map[int64]int{}
	for death := uint64(1); death <= 200; death++ {
		e := bossEngagement(t, death, fighter{char: a, damage: 9800}, fighter{char: low, damage: 200},
			fighter{char: mech, mechanic: 1, mark: true})
		p := bossPlan(t, e)
		if !slices.Equal(p.Attribution.Eligible, []int64{a, mech}) || p.Attribution.Owner != noOwner ||
			p.Attribution.Rule != lootplan.RuleContribution {
			t.Fatalf("death %d: attribution %+v", death, p.Attribution)
		}
		if _, ok := grantOf(p, low); ok || len(p.Grants) != 2 {
			t.Fatalf("death %d: grants %+v", death, p.Grants)
		}
		ga, _ := grantOf(p, a)
		gm, _ := grantOf(p, mech)
		stone, cult := grantTotals(p)
		if ga.SpiritStone != stone-stone/2 || gm.SpiritStone != stone/2 || ga.Cultivation != cult-cult/2 || gm.Cultivation != cult/2 {
			t.Fatalf("death %d: split %+v %+v of %d/%d", death, ga, gm, stone, cult)
		}
		for _, d := range p.Drops {
			own := d.Owner.CharacterID
			if d.Owner.Kind != lootplan.OwnerCharacter || (own != a && own != mech) ||
				d.ProtectedUntilUnixMs != killedAt+rulesOf(t).Profiles["region_boss"].ProtectionMs {
				t.Fatalf("death %d: drop %d owner %+v protected %d", death, d.DropID, d.Owner, d.ProtectedUntilUnixMs)
			}
			seen[own]++
		}
		for _, roll := range p.Rolls {
			if roll.RecipientCharacterID == low {
				t.Fatalf("death %d: draw %d to the unqualified", death, roll.DrawSeq)
			}
		}
	}
	if seen[a] == 0 || seen[mech] == 0 || seen[a] < seen[mech] {
		t.Fatalf("drops by recipient %v", seen)
	}
}

func rulesOf(t testing.TB) Rules {
	t.Helper()
	_, rules := repoConfig(t)
	return rules
}

// A pure last hit is below the threshold: nothing from the rare shared
// pool (A11 completion standard, 10 §7).
func TestRegionBossLastHitGetsNothing(t *testing.T) {
	const fighterC, sniper = int64(601), int64(602)
	for death := uint64(1); death <= 50; death++ {
		p := bossPlan(t, bossEngagement(t, death, fighter{char: fighterC, damage: 9950, tanking: 400},
			fighter{char: sniper, damage: 50}))
		if !slices.Equal(p.Attribution.Eligible, []int64{fighterC}) {
			t.Fatalf("death %d: eligible %v", death, p.Attribution.Eligible)
		}
		if _, ok := grantOf(p, sniper); ok {
			t.Fatalf("death %d: the last hitter got a grant", death)
		}
		for _, d := range p.Drops {
			if d.Owner.CharacterID != fighterC || d.Item.BoundOwnerID == sniper {
				t.Fatalf("death %d: drop %+v", death, d.Owner)
			}
		}
	}
}

// Each drop's recipient is the RNG_LOOT pick at its recipient seed,
// weighted by contribution, and recorded as a step of its draw; the
// frequencies follow the contributions.
func TestRegionBossRecipientsWeighted(t *testing.T) {
	const a, b = int64(701), int64(702)
	var got [2]int
	s := contract.PlatformStreams{}
	for death := uint64(1); death <= 1000; death++ {
		p := bossPlan(t, bossEngagement(t, death, fighter{char: a, damage: 7500}, fighter{char: b, damage: 2500}))
		w := []num.BPS{7500, 2500}
		for _, roll := range p.Rolls {
			var seq uint64
			switch {
			case roll.Kind == lootplan.RollEquipment && roll.DropID != 0:
				seq = roll.DrawSeq + rloot.SeqRecipientStep
			case roll.Kind == lootplan.RollMaterial && roll.DropID != 0:
				seq = rloot.SeqMaterialRecipient
			default:
				continue
			}
			i, step, err := rloot.PickRecipient(s, death, seq, w)
			if err != nil {
				t.Fatal(err)
			}
			want := []int64{a, b}[i]
			last := roll.Roll.Path[len(roll.Roll.Path)-1]
			if roll.RecipientCharacterID != want || last != step || dropOwner(p, roll.DropID) != want {
				t.Fatalf("death %d seq %d: recipient %d, path %+v, want %d", death, roll.DrawSeq, roll.RecipientCharacterID, last, want)
			}
			got[i]++
		}
	}
	if share := float64(got[0]) / float64(got[0]+got[1]); share < 0.72 || share > 0.78 {
		t.Fatalf("75%% contributor received %.3f of the drops (%v)", share, got)
	}
}

func dropOwner(p lootplan.Plan, drop int64) int64 {
	for _, d := range p.Drops {
		if d.DropID == drop {
			return d.Owner.CharacterID
		}
	}
	return 0
}

// The same boss death planned 100 times gives byte-identical plans.
func TestRegionBossReplay100(t *testing.T) {
	e := bossEngagement(t, 4242, fighter{char: 801, damage: 5000, healing: 300}, fighter{char: 802, damage: 3000, tanking: 900},
		fighter{char: 803, healing: 2000, mechanic: 3})
	first := bossPlan(t, e)
	want, _ := json.Marshal(first)
	for i := range 100 {
		p := bossPlan(t, e)
		b, _ := json.Marshal(p)
		if !bytes.Equal(b, want) || p.PlanHash != first.PlanHash {
			t.Fatalf("replay %d differs", i)
		}
	}
}

// Nobody qualified (forty characters at 2.5% each): only the death is
// recorded — no grant, no drop.
func TestRegionBossNobodyQualified(t *testing.T) {
	fs := make([]fighter, 40)
	for i := range fs {
		fs[i] = fighter{char: int64(900 + i), damage: 100}
	}
	p := bossPlan(t, bossEngagement(t, 9, fs...))
	if len(p.Attribution.Eligible) != 0 || len(p.Grants) != 0 || len(p.Drops) != 0 {
		t.Fatalf("plan %+v %+v %d drops", p.Attribution.Eligible, p.Grants, len(p.Drops))
	}
}

// The roll events of a boss settlement name each drop's recipient.
func TestRegionBossRollEvents(t *testing.T) {
	p := bossPlan(t, bossEngagement(t, 77, fighter{char: 701, damage: 7500}, fighter{char: 702, damage: 2500}))
	evs := RollEvents(Settled{Plan: p}, 1, killedAt)
	if len(evs) != 2*len(p.Rolls) {
		t.Fatalf("%d events for %d draws", len(evs), len(p.Rolls))
	}
	for i, roll := range p.Rolls {
		if evs[2*i].Character != roll.RecipientCharacterID || evs[2*i].Name != EventRollStarted || evs[2*i+1].Name != EventRollResolved {
			t.Fatalf("draw %d events %+v", roll.DrawSeq, evs[2*i])
		}
	}
}

// A boss settlement is test-marked when a qualified recipient is a test
// account, whoever hit first (P2-B17; ISS-288); while the outcome is
// unknown the same plan (same death event ID) is resubmitted.
func TestBookBossTestMarkAndRetry(t *testing.T) {
	_, rules := repoConfig(t)
	b := NewBook(bossPlanner(rules), id.NewSequence(1), 1000)
	b.Fights().Damaged(bossID, 200, 0, 50, 1000, 0) // first hit, below the threshold
	b.Fights().Damaged(bossID, 100, 0, 9950, 2000, 0)
	if !b.Died(Corpse{MonsterEntityID: bossID, Template: "m108", MapID: "w01", MapInstance: "w01#1", Region: "qingqiu", Node: 1, KilledAtUnixMs: 2000}) {
		t.Fatal("boss death not booked")
	}
	plans, errs := b.Step(3000, env{test: map[int64]bool{100: true}})
	if len(errs) != 0 || len(plans) != 1 {
		t.Fatalf("plans %d, errors %v", len(plans), errs)
	}
	p := plans[0]
	if !slices.Equal(p.Attribution.Eligible, []int64{100}) {
		t.Fatalf("eligible %v", p.Attribution.Eligible)
	}
	if _, done := b.Settled(p.DeathEvent, lootplan.SettleResult{}, errUnknownOutcome{}); done {
		t.Fatal("an unknown outcome closed the plan")
	}
	again, _ := b.Step(3100, env{})
	if len(again) != 1 || again[0].PlanHash != p.PlanHash || again[0].DeathEvent != p.DeathEvent {
		t.Fatalf("resubmitted %+v", again)
	}
	s, done := b.Settled(p.DeathEvent, lootplan.SettleResult{DeathEvent: p.DeathEvent}, nil)
	if !done || !s.TestMarked || !s.Committed() {
		t.Fatalf("settled %+v %v", s, done)
	}
}

type errUnknownOutcome struct{}

func (errUnknownOutcome) Error() string { return "outcome unknown" }

// Attributors.With adds a strategy to a copy: the defaults stay FIRST_HIT
// only (CONTRACT.md §6).
func TestAttributorsWith(t *testing.T) {
	d := DefaultAttributors()
	all := d.With(ContributionAttributor{})
	if _, err := d.For(lootplan.RuleContribution); err == nil {
		t.Fatal("With changed the receiver")
	}
	if _, err := all.For(lootplan.RuleContribution); err != nil {
		t.Fatal(err)
	}
	if _, err := all.For(lootplan.RuleFirstHit); err != nil {
		t.Fatal(err)
	}
}
