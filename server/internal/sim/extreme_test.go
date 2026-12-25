package sim

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// testManuals is the manual subset the extreme tests scan: all eight
// without -race, the first extremeTestManuals under -race.
func testManuals(e *CombatEnv) []build.ManualID {
	ms := e.manualOrder()
	return ms[:min(len(ms), extremeTestManuals)]
}

func extremeFixture(t *testing.T) (*CombatEnv, []extremeBuild) {
	t.Helper()
	e := formalCombat(t)
	bs, err := e.extremeBuilds(CombatOptions{Seed: 1, Seeds: 2}, testManuals(e))
	if err != nil {
		t.Fatal(err)
	}
	return e, bs
}

// CBT-B03: every generated piece passes the rules/item checks (grade,
// aptitude band, affix pool, count, tier, exclusions, values, set and
// unique slots, budget recheck), every soul the rules/soul checks, and
// every build the G3 structure of build_band.
func TestExtremeBuildsAreLegal(t *testing.T) {
	skipLongInShort(t)
	e, bs := extremeFixture(t)
	want := len(testManuals(e)) * len(extremeCeilings) * len(extremeKinds)
	if len(bs) != want || want == 0 {
		t.Fatalf("%d builds, want %d", len(bs), want)
	}
	for _, b := range bs {
		if len(b.Loadout.Equipment) != len(e.Bundle.Item.Params.Slots) {
			t.Fatalf("%s: %d pieces", b.Spec.Key(), len(b.Loadout.Equipment))
		}
		for _, p := range b.Loadout.Equipment {
			if err := e.checkPiece(b.Loadout.Class, p); err != nil {
				t.Errorf("%s %s: %v", b.Spec.Key(), p.Slot, err)
			}
		}
		for _, s := range b.Loadout.Souls {
			if err := e.checkSoul(s); err != nil {
				t.Errorf("%s soul %s: %v", b.Spec.Key(), s.SpeciesID, err)
			}
		}
		if err := e.checkG3(b.Loadout); err != nil {
			t.Errorf("%s: %v", b.Spec.Key(), err)
		}
	}
}

// The checks reject every kind of illegal piece, soul and build: one
// tampered field at a time on a generated build.
func TestExtremeChecksRejectIllegal(t *testing.T) {
	skipLongInShort(t)
	e, bs := extremeFixture(t)
	if len(bs) == 0 || len(bs[0].Loadout.Equipment) == 0 || len(bs[0].Loadout.Souls) == 0 {
		t.Fatal("no generated build to tamper with")
	}
	b := bs[0]
	ip := e.Bundle.Item.Params
	weapon := b.Loadout.Equipment[0]
	top := ip.AptitudeBands[len(ip.AptitudeBands)-1].Max
	pieces := map[string]func(p *build.EquipmentInstance){
		"aptitude above the top band": func(p *build.EquipmentInstance) { p.Aptitude = top + 1 },
		"family outside the slot pool": func(p *build.EquipmentInstance) {
			p.Affixes = append(p.Affixes[:0:0], build.Affix{AffixID: "aff_hp", Tier: 1, Value: 1})
		},
		"duplicate family": func(p *build.EquipmentInstance) { p.Affixes = append(slices.Clone(p.Affixes), p.Affixes[0]) },
		"tier above the grade": func(p *build.EquipmentInstance) {
			p.Affixes = slices.Clone(p.Affixes)
			p.Affixes[0].Tier = 99
		},
		"value not from the tier": func(p *build.EquipmentInstance) {
			p.Affixes = slices.Clone(p.Affixes)
			p.Affixes[0].Value++
		},
		"too many affixes": func(p *build.EquipmentInstance) {
			for _, id := range ip.Roll.Pools[p.Slot] {
				p.Affixes = append(slices.Clone(p.Affixes), build.Affix{AffixID: id, Tier: 1, Value: 0})
			}
		},
		"set on a non-member slot":    func(p *build.EquipmentInstance) { p.Slot, p.SetID = "ring", ip.Sets[0].Set },
		"enhance above the top level": func(p *build.EquipmentInstance) { p.EnhanceLevel = 99 },
		"unknown grade":               func(p *build.EquipmentInstance) { p.Grade = "nope" },
	}
	for name, tamper := range pieces {
		p := weapon
		tamper(&p)
		if err := e.checkPiece(b.Loadout.Class, p); err == nil {
			t.Errorf("piece check accepts %s", name)
		}
	}
	natal := b.Loadout.Souls[0]
	souls := map[string]func(s *build.SoulInstance){
		"aptitude outside every band": func(s *build.SoulInstance) { s.Aptitude = 1 },
		"passive not on the species":  func(s *build.SoulInstance) { s.PassiveAffix = "nope" },
		"natal above its grade cap":   func(s *build.SoulInstance) { s.Grade = "shen" },
	}
	for name, tamper := range souls {
		s := natal
		tamper(&s)
		if err := e.checkSoul(s); err == nil {
			t.Errorf("soul check accepts %s", name)
		}
	}
}

// The G3 structure check rejects a build missing any G3 condition.
func TestExtremeG3CheckRejectsIllegal(t *testing.T) {
	skipLongInShort(t)
	e, bs := extremeFixture(t)
	if len(bs) == 0 {
		t.Fatal("no generated build to tamper with")
	}
	b := bs[0]
	loadouts := map[string]func(lo *build.Loadout){
		"seven pieces":       func(lo *build.Loadout) { lo.Equipment = lo.Equipment[1:] },
		"enhance below G3":   func(lo *build.Loadout) { lo.Equipment = withEnhance(lo.Equipment, 0) },
		"no set pieces":      func(lo *build.Loadout) { lo.Equipment = withoutSets(lo.Equipment) },
		"two souls":          func(lo *build.Loadout) { lo.Souls = lo.Souls[:2] },
		"no qualified affix": func(lo *build.Loadout) { lo.Equipment = withoutAffixes(lo.Equipment) },
	}
	for name, tamper := range loadouts {
		lo := b.Loadout
		tamper(&lo)
		if err := e.checkG3(lo); err == nil {
			t.Errorf("G3 check accepts %s", name)
		}
	}
}

func withEnhance(eq []build.EquipmentInstance, lvl int) []build.EquipmentInstance {
	out := slices.Clone(eq)
	for i := range out {
		out[i].EnhanceLevel = lvl
	}
	return out
}

func withoutSets(eq []build.EquipmentInstance) []build.EquipmentInstance {
	out := slices.Clone(eq)
	for i := range out {
		out[i].SetID = ""
	}
	return out
}

func withoutAffixes(eq []build.EquipmentInstance) []build.EquipmentInstance {
	out := slices.Clone(eq)
	for i := range out {
		out[i].Affixes = nil
	}
	return out
}

// Every manual has the four extremes on every ceiling, and the same seed
// gives the same builds (replayable).
func TestExtremeKindsAndDeterminism(t *testing.T) {
	skipLongInShort(t)
	e, bs := extremeFixture(t)
	kinds := map[build.ManualID]map[extremeKind]bool{}
	for _, b := range bs {
		if kinds[b.Spec.Manual] == nil {
			kinds[b.Spec.Manual] = map[extremeKind]bool{}
		}
		kinds[b.Spec.Manual][b.Spec.Kind] = true
	}
	for _, m := range testManuals(e) {
		if len(kinds[m]) < 4 {
			t.Errorf("%s: %d extreme kinds", m, len(kinds[m]))
		}
	}
	again, err := e.extremeBuilds(CombatOptions{Seed: 1, Seeds: 2}, testManuals(e))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(bs, again) {
		t.Fatal("same seed, different builds")
	}
	for _, b := range bs {
		spec, err := parseExtremeKey(b.Spec.Key())
		if err != nil || spec.Key() != b.Spec.Key() {
			t.Fatalf("key %q round trip: %v", b.Spec.Key(), err)
		}
		lo, err := e.extremeLoadout(spec)
		if err != nil || !reflect.DeepEqual(lo, b.Loadout) {
			t.Fatalf("key %q does not rebuild its loadout: %v", b.Spec.Key(), err)
		}
	}
}

// The G1 side is the ruler body of make sim-combat's G3/G1 scan: same
// sustain runs, same numbers.
func TestExtremeSameChainAsG3G1(t *testing.T) {
	e := formalCombat(t)
	o := CombatOptions{Seed: 1, Seeds: 2}
	ms := testManuals(e)[:1]
	r, err := extremeReport(e, o, ms)
	if err != nil {
		t.Fatal(err)
	}
	s := section(t, r, "极端构筑 G3/G1")
	dps, _, err := e.sustain(ms[0], e.ratioLimit("PVE_DPS").Den, o)
	if err != nil {
		t.Fatal(err)
	}
	want := f1(dps)
	if len(s.Rows) == 0 {
		t.Fatal("no rows")
	}
	for _, row := range s.Rows {
		if got := row[col(t, s, "pve_dps_g1")]; got != want {
			t.Fatalf("%s G1 DPS %s, g3g1 chain %s", row[0], got, want)
		}
	}
}

// Builds over the hard limit are listed with their full assembly and
// replay IDs, and the replay reproduces the run.
func TestExtremeReportListsBreaches(t *testing.T) {
	e := formalCombat(t)
	tight := *e
	tight.Ruler.RatioLimits = slices.Clone(e.Ruler.RatioLimits)
	for i := range tight.Ruler.RatioLimits {
		tight.Ruler.RatioLimits[i].Block = num.RatioFP(num.RatioScale) // 1.00: every build breaches
	}
	o := CombatOptions{Seed: 1, Seeds: 2}
	ms := testManuals(e)[:1]
	r, err := extremeReport(&tight, o, ms)
	if err != nil {
		t.Fatal(err)
	}
	main := section(t, r, "极端构筑 G3/G1")
	br := section(t, r, "越过硬上限")
	if len(br.Rows) < len(main.Rows) || len(main.Rows) != len(extremeCeilings)*len(extremeKinds) {
		t.Fatalf("%d breach rows for %d builds", len(br.Rows), len(main.Rows))
	}
	if len(r.Review) == 0 {
		t.Fatal("breaches not in the review list")
	}
	for _, row := range br.Rows {
		lo, rep := row[col(t, br, "loadout")], row[col(t, br, "replay")]
		if !strings.Contains(lo, "weapon") || !strings.Contains(lo, "soul") {
			t.Fatalf("loadout %q is not the full assembly", lo)
		}
		if !strings.HasPrefix(rep, kindExtreme+":") {
			t.Fatalf("replay %q", rep)
		}
	}
	rep := br.Rows[0][col(t, br, "replay")]
	a, err := Replay(e, rep)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Replay(e, rep)
	if err != nil || !reflect.DeepEqual(a.Notes, b.Notes) {
		t.Fatalf("replay %s not reproducible: %v", rep, err)
	}
}

// The limits are read from band_ratio_limit.
func TestExtremeLimitsFromConfig(t *testing.T) {
	e := formalCombat(t)
	for _, m := range []string{"PVE_DPS", "PVP_EHP"} {
		l := e.ratioLimit(m)
		if l.Block == 0 || l.Num == "" || l.Den == "" {
			t.Fatalf("%s limit %+v", m, l)
		}
	}
	var _ bind.RatioLimit = e.ratioLimit("PVE_DPS")
	if _, err := strconv.ParseFloat(f4(e.ratioLimit("PVE_DPS").Block.Float64()), 64); err != nil {
		t.Fatal(err)
	}
}

// The aptitude sweep re-measures the high_max output and survival builds
// at every aptitude-band floor above 1.00 and the top, all legal, so the
// report shows where the ratio crosses the limit; the panel reports the
// average attack.
func TestExtremeAptitudeSweep(t *testing.T) {
	e := formalCombat(t)
	ms := testManuals(e)[:1]
	r, err := extremeReport(e, CombatOptions{Seed: 1, Seeds: 2}, ms)
	if err != nil {
		t.Fatal(err)
	}
	s := section(t, r, "资质扫描")
	if want := len(ms) * 2 * len(e.sweepPoints()); len(s.Rows) != want || want == 0 {
		t.Fatalf("%d sweep rows, want %d", len(s.Rows), want)
	}
	for _, row := range s.Rows {
		if _, err := strconv.ParseFloat(row[col(t, s, "pve_dps_ratio")], 64); err != nil {
			t.Fatalf("row %v: %v", row, err)
		}
	}
	p := section(t, r, "面板")
	for _, row := range p.Rows {
		if v, _ := strconv.ParseFloat(row[col(t, p, "atk_rel")], 64); v <= 0 {
			t.Fatalf("%s atk_rel %s", row[0], row[col(t, p, "atk_rel")])
		}
	}
}
