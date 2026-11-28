package band

import (
	"math"
	"reflect"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

func TestParamsValidate(t *testing.T) {
	if err := loadParams(t).Validate(); err != nil {
		t.Fatal(err)
	}
}

func ruler(t *testing.T, p Params, m build.ManualID, b build.Band, node build.Node) build.Loadout {
	t.Helper()
	lo, err := RulerLoadout(p, m, b, node)
	if err != nil {
		t.Fatalf("RulerLoadout(%s, %s, %d): %v", m, b, node, err)
	}
	return lo
}

func judge(t *testing.T, p Params, lo build.Loadout) Result {
	t.Helper()
	r, err := Judge(p, lo)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func unmet(r Result, b build.Band) []string {
	var out []string
	for _, c := range r.Conditions {
		if c.Band == b && !c.Met {
			out = append(out, c.ID+": "+c.Detail)
		}
	}
	return out
}

// BG-01: eight ling slots, aptitude 1.00, all +3 → G1, every condition
// reported.
func TestBG01G1Ruler(t *testing.T) {
	p := loadParams(t)
	lo := ruler(t, p, "sword_shafa", build.BandG1, 5)
	r := judge(t, p, lo)
	if r.Band != build.BandG1 || !r.Legal {
		t.Fatalf("band %s legal %v; unmet G1 %v", r.Band, r.Legal, unmet(r, build.BandG1))
	}
	if len(r.Conditions) == 0 || r.FormulaVersion == "" {
		t.Error("conditions or version missing")
	}
	again := judge(t, p, lo)
	if !reflect.DeepEqual(r, again) {
		t.Error("judgement not reproducible")
	}
}

// BG-02: seven shen pieces with a wrong-sect weapon → not above G0, illegal.
func TestBG02WrongWeapon(t *testing.T) {
	p := loadParams(t)
	lo := ruler(t, p, "sword_shafa", build.BandG3, 20)
	for i := range lo.Equipment {
		lo.Equipment[i].Grade = "shen"
		if lo.Equipment[i].Slot == "weapon" {
			lo.Equipment[i].TemplateID = "eq-hs-wpn-zy"
		}
	}
	r := judge(t, p, lo)
	if r.Band != build.BandG0 || r.Legal {
		t.Errorf("band %s legal %v", r.Band, r.Legal)
	}
}

// BG-03: high grade but zero qualified affixes is not G2 or G3.
func TestBG03NoQualifiedAffixes(t *testing.T) {
	p := loadParams(t)
	lo := ruler(t, p, "sword_shafa", build.BandG3, 20)
	for i := range lo.Equipment {
		lo.Equipment[i].Grade = "shen"
		lo.Equipment[i].Affixes = []build.Affix{{AffixID: "aff_potion", Tier: 3, Value: 400}}
	}
	r := judge(t, p, lo)
	if r.Band == build.BandG2 || r.Band == build.BandG3 || r.Band == build.BandG1 {
		t.Errorf("band %s from colour alone", r.Band)
	}
}

// BG-09: G3 without any natural-limit aptitude still graduates.
func TestBG09G3WithoutNaturalLimit(t *testing.T) {
	p := loadParams(t)
	lo := ruler(t, p, "sword_shafa", build.BandG3, 20)
	for _, e := range lo.Equipment {
		if e.Aptitude >= 16000 {
			t.Fatalf("ruler uses a natural-limit aptitude %d", e.Aptitude)
		}
	}
	if r := judge(t, p, lo); r.Band != build.BandG3 {
		t.Errorf("band %s; unmet G3 %v", r.Band, unmet(r, build.BandG3))
	}
}

// BG-13: eight same-layer slots, 3 ling + 5 fan (two tutorial pieces), all
// +3, three qualified affixes → G1; two ling slots or two qualified → G0.
func TestBG13ThreeLingFiveFan(t *testing.T) {
	p := loadParams(t)
	lo := ruler(t, p, "sword_shafa", build.BandG1, 5)
	lingSlots := map[build.SlotID]bool{"weapon": true, "robe": true, "ring": true}
	tutorial := 0
	for i := range lo.Equipment {
		e := &lo.Equipment[i]
		if !lingSlots[e.Slot] {
			e.Grade = "fan"
			e.Aptitude = 9000
			if tutorial < 2 {
				e.ProgressionEntitlement = "qr_e_tutorial"
				tutorial++
			}
		}
	}
	// Move the three qualified affixes onto the ling pieces.
	affixes := []build.Affix{}
	for i := range lo.Equipment {
		affixes = append(affixes, lo.Equipment[i].Affixes...)
		lo.Equipment[i].Affixes = nil
	}
	if len(affixes) != 3 {
		t.Fatalf("G1 ruler has %d affixes", len(affixes))
	}
	k := 0
	for i := range lo.Equipment {
		if lingSlots[lo.Equipment[i].Slot] {
			lo.Equipment[i].Affixes = []build.Affix{{AffixID: "aff_crit", Tier: 1, Value: 80}}
			k++
		}
	}
	if r := judge(t, p, lo); r.Band != build.BandG1 {
		t.Fatalf("3 ling 5 fan: band %s; unmet %v", r.Band, unmet(r, build.BandG1))
	}
	two := cloneLoadout(lo)
	for i := range two.Equipment {
		if two.Equipment[i].Slot == "ring" {
			two.Equipment[i].Grade = "fan"
		}
	}
	if r := judge(t, p, two); r.Band != build.BandG0 {
		t.Errorf("2 ling: band %s", r.Band)
	}
	fewer := cloneLoadout(lo)
	for i := range fewer.Equipment {
		if fewer.Equipment[i].Slot == "ring" {
			fewer.Equipment[i].Affixes = nil
		}
	}
	if r := judge(t, p, fewer); r.Band != build.BandG0 {
		t.Errorf("2 qualified affixes: band %s", r.Band)
	}
}

func cloneLoadout(lo build.Loadout) build.Loadout {
	lo.Equipment = append([]build.EquipmentInstance(nil), lo.Equipment...)
	lo.Souls = append([]build.SoulInstance(nil), lo.Souls...)
	return lo
}

// G2 is judged on jindan-layer equipment: a yuanying character in the
// jindan G2 ruler is G2.
func TestG2JindanGearOnYuanying(t *testing.T) {
	p := loadParams(t)
	lo := ruler(t, p, "sword_shafa", build.BandG2, 12)
	if r := judge(t, p, lo); r.Band != build.BandG2 {
		t.Fatalf("jindan character: band %s; unmet %v", r.Band, unmet(r, build.BandG2))
	}
	lo.Node = 14
	if r := judge(t, p, lo); r.Band != build.BandG2 {
		t.Errorf("yuanying character in jindan gear: band %s; unmet %v", r.Band, unmet(r, build.BandG2))
	}
}

// The key-slot aptitude floor applies to G3 only (DEC-2026-095: G2 has no
// aptitude condition).
func TestKeyAptitudeOnlyForG3(t *testing.T) {
	p := loadParams(t)
	g1 := ruler(t, p, "sword_shafa", build.BandG1, 5)
	for i := range g1.Equipment {
		g1.Equipment[i].Aptitude = 9000
	}
	if r := judge(t, p, g1); r.Band != build.BandG1 {
		t.Errorf("G1 with aptitude 0.90: %s", r.Band)
	}
	g3 := ruler(t, p, "sword_shafa", build.BandG3, 20)
	g3.Equipment[pieceAt(t, g3, "pendant")].Aptitude = 11900 // loose key slot
	if r := judge(t, p, g3); r.Band == build.BandG3 {
		t.Error("G3 with a loose key slot below 1.20 accepted")
	}
}

// Qualified affixes are read per manual; 青冥·杀伐 matches 23 §3 per slot.
func TestQualifiedFamilies(t *testing.T) {
	p := loadParams(t)
	want := map[build.SlotID][2]int{"weapon": {10, 10}, "bracer": {6, 6}, "necklace": {8, 11}, "ring": {8, 8},
		"robe": {7, 7}, "crown": {6, 7}, "boots": {5, 5}, "pendant": {8, 11}}
	for slot, w := range want {
		q, n := QualifiedInSlot(p, "sword_shafa", slot)
		if q != w[0] || n != w[1] {
			t.Errorf("%s: %d/%d qualified, want %d/%d", slot, q, n, w[0], w[1])
		}
	}
}

// Ruler equipment coefficients: G1/G2/G3 attack and HP 1.06/1.54/2.00,
// defense 1.06/1.51/1.98; aptitude weighted by slot base EPU.
func TestRulerCoefficients(t *testing.T) {
	p := loadParams(t)
	want := map[build.Band][3]float64{build.BandG1: {1.06, 1.06, 1.06}, build.BandG2: {1.54, 1.54, 1.51}, build.BandG3: {2.00, 2.00, 1.98}}
	nodes := map[build.Band]build.Node{build.BandG1: 5, build.BandG2: 12, build.BandG3: 20}
	for b, w := range want {
		for _, m := range []build.ManualID{"sword_shafa", "guard_jingang", "beast_yufeng"} {
			lo := ruler(t, p, m, b, nodes[b])
			c, err := EquipmentCoefficients(p, lo)
			if err != nil {
				t.Fatal(err)
			}
			got := [3]float64{c.Attack.Float64(), c.HP.Float64(), c.Defense.Float64()}
			for i := range got {
				if math.Abs(got[i]-w[i]) > 0.006 {
					t.Errorf("%s %s axis %d coefficient %.4f, want %.2f", m, b, i, got[i], w[i])
				}
			}
		}
	}
}

// Ruler builds are deterministic and judge as their own band.
func TestRulerDeterministicAndSelfConsistent(t *testing.T) {
	p := loadParams(t)
	nodes := map[build.Band]build.Node{build.BandG1: 5, build.BandG2: 12, build.BandG3: 20}
	for _, m := range []build.ManualID{"sword_shafa", "guard_jingang", "beast_yufeng"} {
		for b, node := range nodes {
			a := ruler(t, p, m, b, node)
			c := ruler(t, p, m, b, node)
			if !reflect.DeepEqual(a, c) {
				t.Errorf("%s %s not deterministic", m, b)
			}
			if r := judge(t, p, a); r.Band != b || !r.Legal {
				t.Errorf("%s %s ruler judged %s; unmet %v", m, b, r.Band, unmet(r, b))
			}
			// The ruler is a numeric yardstick: its pieces keep the nominal base
			// share even where three T3 affixes on a set member exceed the
			// natural budget (ISS-076), so no budget recheck here.
		}
	}
	if _, err := RulerLoadout(p, "nope", build.BandG1, 5); err == nil {
		t.Error("unknown manual accepted")
	}
	if _, err := RulerLoadout(p, "sword_shafa", build.BandG0, 5); err == nil {
		t.Error("G0 has no ruler")
	}
}

// Ruler souls carry their source category, and the judgement reads the
// instance field before the source_type mapping.
func TestSoulCategoryFromInstance(t *testing.T) {
	p := loadParams(t)
	lo := ruler(t, p, "sword_shafa", build.BandG1, 5)
	if lo.Souls[0].SourceCategory != build.SoulCategoryNatal || lo.Souls[1].SourceCategory != build.SoulCategoryWild {
		t.Errorf("ruler soul categories %q %q", lo.Souls[0].SourceCategory, lo.Souls[1].SourceCategory)
	}
	for i := range lo.Souls {
		lo.Souls[i].SourceType = "SHOP" // unmapped: only the instance field tells natal from wild
	}
	if r := judge(t, p, lo); r.Band != build.BandG1 {
		t.Errorf("band %s; unmet %v", r.Band, unmet(r, build.BandG1))
	}
	lo.Souls[0].SourceCategory = build.SoulCategoryGuild
	if r := judge(t, p, lo); r.Band != build.BandG0 || unmet(r, build.BandG0) == nil {
		t.Errorf("a guild soul counted as natal: band %s", r.Band)
	}
}

// Judge never reads numeric rulers (CBT-B09): stripping all base stats by
// lowering the base share does not change the band.
func TestJudgeIgnoresNumbers(t *testing.T) {
	p := loadParams(t)
	lo := ruler(t, p, "sword_shafa", build.BandG3, 20)
	for i := range lo.Equipment {
		lo.Equipment[i].BaseShare = num.BPS(1)
	}
	if r := judge(t, p, lo); r.Band != build.BandG3 {
		t.Errorf("band %s", r.Band)
	}
}
