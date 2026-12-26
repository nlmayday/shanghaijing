package attr

import "testing"

// Attribution (UI-CHAR-002, 02_requirements/05 §10.5; ISS-323 ruling C,
// 2026-12-26): with Context.Attribute every source shows its original
// contribution in stat units (fixed: raw; ratio: accumulated base × ratio;
// independent multiplier: value entering the zone × (factor − 1)), rounded
// by largest remainder to the floored pre-cap value. The cap cut is one
// row of its own (StatValue.Overflow), never spread over the sources; the
// floor and the attack interval are the Adjustment. Sources − Overflow +
// Adjustment add up to the effective value.

// lcg is a fixed-seed generator for the property test (no math/rand in rules).
type lcg struct{ x uint64 }

func (g *lcg) Int64N(n int64) int64 {
	g.x = g.x*6364136223846793005 + 1442695040888963407
	return int64((g.x >> 33) % uint64(n))
}

func (g *lcg) IntN(n int) int { return int(g.Int64N(int64(n))) }

func attrParams(caps ...StatCap) Params {
	return Params{FormulaVersion: "f1", CapVersion: "c1", Caps: caps}
}

func ratioSrc(id string, stat StatID, layer Layer, bps int64) Source {
	return Source{ID: SourceID(id), Group: "pct", Stat: stat, Kind: KindRatio, Layer: layer, Raw: bps}
}

func shareSum(v StatValue) int64 {
	var share int64
	for _, d := range v.Sources {
		share += d.Share
	}
	return share
}

func checkSums(t *testing.T, panel Panel) {
	t.Helper()
	for _, id := range AllStats() {
		v := panel.Stats[id]
		share := shareSum(v)
		if share-v.Overflow+v.Adjustment != v.Effective {
			t.Errorf("%s: shares %d - cap cut %d + adjustment %d != value %d", id, share, v.Overflow, v.Adjustment, v.Effective)
		}
		if v.Overflow < 0 {
			t.Errorf("%s: negative cap cut %d", id, v.Overflow)
		}
		for _, d := range v.Sources {
			if d.Contribution != d.Share {
				t.Errorf("%s/%s: contribution %d share %d: a source row carries no cut", id, d.SourceID, d.Contribution, d.Share)
			}
		}
	}
}

// wantRows checks the stat's source rows (contribution = share), cap cut,
// adjustment and value.
func wantRows(t *testing.T, v StatValue, rows map[SourceID]int64, cut, adjust, value int64) {
	t.Helper()
	if len(v.Sources) != len(rows) {
		t.Errorf("%s: %d source rows, want %d", v.Stat, len(v.Sources), len(rows))
	}
	for _, d := range v.Sources {
		if w, ok := rows[d.SourceID]; !ok || d.Contribution != w || d.Share != w {
			t.Errorf("%s/%s: contribution %d share %d, want %d", v.Stat, d.SourceID, d.Contribution, d.Share, w)
		}
	}
	if v.Overflow != cut || v.Adjustment != adjust || v.Effective != value {
		t.Errorf("%s: cap cut %d adjustment %d value %d, want %d %d %d", v.Stat, v.Overflow, v.Adjustment, v.Effective, cut, adjust, value)
	}
}

func multSrc(id string, stat StatID, layer Layer, group Group, bps int64) Source {
	return Source{ID: SourceID(id), Group: group, Stat: stat, Kind: KindIndependentMultiplier, Layer: layer, Raw: bps}
}

func attribute(t *testing.T, p Params, layer Layer, in []Source) Panel {
	t.Helper()
	got, err := Aggregate(p, layer, in, Context{Attribute: true})
	if err != nil {
		t.Fatal(err)
	}
	checkSums(t, got.Panel)
	return got.Panel
}

// ISS-323 worked example: base 100, weapon +40, +20%, ×1.10, cap 180.
// Uncapped 140 × 1.2 × 1.1 = 184.8 → 184; rows 100 / 40 / 28 / 16 and the
// cap row −4: 180.
func TestAttributionISS323WorkedExample(t *testing.T) {
	p := attrParams(StatCap{Stat: StatHPMax, Basis: CapAbsolute, Permanent: 180, Combat: 180})
	p.AuthorisedMultipliers = []Group{"m1"}
	in := []Source{
		src("base", StatHPMax, LayerPermanent, 100),
		src("weapon", StatHPMax, LayerPermanent, 40),
		ratioSrc("pct", StatHPMax, LayerPermanent, 2000),
		multSrc("zone", StatHPMax, LayerPermanent, "m1", 1000),
	}
	rows := map[SourceID]int64{"base": 100, "weapon": 40, "pct": 28, "zone": 16}
	for _, layer := range []Layer{LayerPermanent, LayerCombat} {
		wantRows(t, attribute(t, p, layer, in).Stats[StatHPMax], rows, 4, 0, 180)
	}
	// No cut, no cap row: the same rows add up to 184.
	noCap := attrParams()
	noCap.AuthorisedMultipliers = p.AuthorisedMultipliers
	wantRows(t, attribute(t, noCap, LayerCombat, in).Stats[StatHPMax], rows, 0, 0, 184)
}

// The rounding residue goes to the largest remainders: 10 × (1 + 15% +
// 17% + 18%) = 15 from 10 / 1.5 / 1.7 / 1.8 → 10 / 1 / 2 / 2.
func TestAttributionLargestRemainder(t *testing.T) {
	in := []Source{
		src("a", StatHPMax, LayerPermanent, 10),
		ratioSrc("b", StatHPMax, LayerPermanent, 1500),
		ratioSrc("c", StatHPMax, LayerPermanent, 1700),
		ratioSrc("d", StatHPMax, LayerPermanent, 1800),
	}
	wantRows(t, attribute(t, attrParams(), LayerCombat, in).Stats[StatHPMax],
		map[SourceID]int64{"a": 10, "b": 1, "c": 2, "d": 2}, 0, 0, 15)
}

// Negative sources keep their negative contribution; the cap cut is still
// one row: (200 − 50) × (1 + 10% − 20%) = 135, capped at 120.
func TestAttributionNegativeSources(t *testing.T) {
	p := attrParams(StatCap{Stat: StatDef, Basis: CapAbsolute, Permanent: 120, Combat: 120})
	in := []Source{
		src("body", StatDef, LayerPermanent, 200),
		src("curse", StatDef, LayerPermanent, -50),
		ratioSrc("up", StatDef, LayerPermanent, 1000),
		ratioSrc("down", StatDef, LayerPermanent, -2000),
	}
	wantRows(t, attribute(t, p, LayerCombat, in).Stats[StatDef],
		map[SourceID]int64{"body": 200, "curse": -50, "up": 15, "down": -30}, 15, 0, 120)
	// A ratio sum below −100% clamps the factor at zero: the ratio row
	// takes exactly the base away.
	clamp := []Source{src("body", StatDef, LayerPermanent, 100), ratioSrc("down", StatDef, LayerPermanent, -15000)}
	wantRows(t, attribute(t, attrParams(), LayerCombat, clamp).Stats[StatDef],
		map[SourceID]int64{"body": 100, "down": -100}, 0, 0, 0)
}

// Independent multipliers chain in group order: each zone shows the value
// entering it × (factor − 1). 100 × 1.5 × 1.2 = 180: 100 / 50 / 30.
func TestAttributionMultiplierZones(t *testing.T) {
	p := attrParams()
	p.AuthorisedMultipliers = []Group{"m1", "m2"}
	in := []Source{
		src("a", StatHPMax, LayerPermanent, 100),
		multSrc("x", StatHPMax, LayerPermanent, "m1", 5000),
		multSrc("y", StatHPMax, LayerCombat, "m2", 2000),
	}
	wantRows(t, attribute(t, p, LayerCombat, in).Stats[StatHPMax], map[SourceID]int64{"a": 100, "x": 50, "y": 30}, 0, 0, 180)
}

// A permanent ratio also applies to combat fixed sources in the combat
// layer: (1000 + 500) × (1 + 10% + 20%) = 1950 from 1000 / 150 / 500 / 300.
func TestAttributionRatioAcrossLayers(t *testing.T) {
	in := []Source{
		src("a", StatHPMax, LayerPermanent, 1000),
		ratioSrc("b", StatHPMax, LayerPermanent, 1000),
		src("c", StatHPMax, LayerCombat, 500),
		ratioSrc("d", StatHPMax, LayerCombat, 2000),
	}
	wantRows(t, attribute(t, attrParams(), LayerCombat, in).Stats[StatHPMax],
		map[SourceID]int64{"a": 1000, "b": 150, "c": 500, "d": 300}, 0, 0, 1950)
	// The permanent layer leaves combat sources out: 1100.
	wantRows(t, attribute(t, attrParams(), LayerPermanent, in).Stats[StatHPMax],
		map[SourceID]int64{"a": 1000, "b": 100}, 0, 0, 1100)
}

// Cap first, then the floor: a floor above the cap (a config the cap table
// does not forbid) shows both rows, the cut and then the raise.
func TestAttributionCapThenFloor(t *testing.T) {
	p := attrParams(StatCap{Stat: StatCritMult, Basis: CapAbsolute, Permanent: 15000, Combat: 15000, Min: 20000})
	wantRows(t, attribute(t, p, LayerCombat, []Source{src("w", StatCritMult, LayerPermanent, 18000)}).Stats[StatCritMult],
		map[SourceID]int64{"w": 18000}, 3000, 5000, 20000)
}

// The attack interval capped by its average (§10.1) and then shaped from
// it (§3.2): 200 / 200 capped to 150 / 150, shaped to 135 / 165.
func TestAttributionAttackCapAndSpread(t *testing.T) {
	p := attrParams(StatCap{Stat: StatAtkAverage, Basis: CapAbsolute, Permanent: 150, Combat: 150})
	p.AttackSpread = 1000
	panel := attribute(t, p, LayerCombat, []Source{src("w", StatAtkAverage, LayerPermanent, 200)})
	wantRows(t, panel.Stats[StatAtkMin], map[SourceID]int64{"w": 200}, 50, -15, 135)
	wantRows(t, panel.Stats[StatAtkMax], map[SourceID]int64{"w": 200}, 50, 15, 165)
}

// CollectOwned gives the same sources as Collect and the provider of each.
func TestCollectOwned(t *testing.T) {
	a := sliceProvider{ProviderKey{ProviderRealm, "r"}, baseSources()}
	c := sliceProvider{ProviderKey{ProviderEquipment, "boots"}, []Source{{ID: "boots.def", Stat: StatDef, Kind: KindFixed, Layer: LayerPermanent, Raw: 3}}}
	plain, _ := Collect([]SourceProvider{c, a})
	got, owners, err := CollectOwned([]SourceProvider{c, a})
	if err != nil || len(got) != len(plain) || len(owners) != len(got) {
		t.Fatalf("sources %d owners %d plain %d err %v", len(got), len(owners), len(plain), err)
	}
	for i, s := range got {
		want := a.key
		if s.ID == "boots.def" {
			want = c.key
		}
		if owners[i].ProviderKey() != want || s.ID != plain[i].ID {
			t.Fatalf("source %s owned by %v", s.ID, owners[i].ProviderKey())
		}
	}
}

// The cut of both scopes is one cap row (Overflow), never spread over
// the sources: 3000 + 4000 capped at 5000, + 4000 capped at 7500.
func TestAttributionCutIsOneRow(t *testing.T) {
	p := attrParams(StatCap{Stat: StatCritChance, Basis: CapAbsolute, Permanent: 5000, Combat: 7500})
	in := []Source{
		src("a", StatCritChance, LayerPermanent, 3000),
		src("b", StatCritChance, LayerPermanent, 4000),
		src("c", StatCritChance, LayerCombat, 4000),
	}
	v := attribute(t, p, LayerCombat, in).Stats[StatCritChance]
	wantRows(t, v, map[SourceID]int64{"a": 3000, "b": 4000, "c": 4000}, 3500, 0, 7500)
	if !v.HasPermanentCap || v.PermanentCap != 5000 || !v.HasCombatCap || v.CombatCap != 7500 {
		t.Fatalf("caps %+v", v)
	}
}

// Ratio sources are worth their share of the accumulated base, in stat units;
// a combat ratio's part includes what it adds to permanent fixed sources.
func TestAttributionRatioInStatUnits(t *testing.T) {
	in := []Source{
		src("a", StatHPMax, LayerPermanent, 1000),
		ratioSrc("b", StatHPMax, LayerPermanent, 1000),
		ratioSrc("c", StatHPMax, LayerCombat, 2000),
	}
	got, err := Aggregate(attrParams(), LayerCombat, in, Context{Attribute: true})
	if err != nil {
		t.Fatal(err)
	}
	v := got.Panel.Stats[StatHPMax]
	want := map[SourceID]int64{"a": 1000, "b": 100, "c": 200}
	for _, d := range v.Sources {
		if d.Contribution != want[d.SourceID] || d.Share != want[d.SourceID] {
			t.Errorf("%s: contribution %d share %d, want %d", d.SourceID, d.Contribution, d.Share, want[d.SourceID])
		}
	}
	if v.Effective != 1300 || v.Adjustment != 0 {
		t.Fatalf("value %d adjustment %d", v.Effective, v.Adjustment)
	}
	checkSums(t, got.Panel)
}

// The attack interval shaped from its average (§3.2) and a stat raised to
// its floor leave an adjustment: the value minus the capped sum.
func TestAttributionAdjustment(t *testing.T) {
	p := attrParams(StatCap{Stat: StatCritMult, Basis: CapAbsolute, Permanent: 20000, Combat: 25000, Min: 10000})
	p.AttackSpread = 1000
	got, err := Aggregate(p, LayerCombat, []Source{src("w", StatAtkAverage, LayerPermanent, 100)}, Context{Attribute: true})
	if err != nil {
		t.Fatal(err)
	}
	lo, hi := got.Panel.Stats[StatAtkMin], got.Panel.Stats[StatAtkMax]
	if lo.Effective != 90 || lo.Adjustment != -10 || hi.Effective != 110 || hi.Adjustment != 10 {
		t.Fatalf("attack min %+v max %+v", lo, hi)
	}
	if cm := got.Panel.Stats[StatCritMult]; cm.Effective != 10000 || cm.Adjustment != 10000 || len(cm.Sources) != 0 {
		t.Fatalf("crit mult %+v", cm)
	}
	checkSums(t, got.Panel)
}

// A stat without permanent sources has no permanent cap; a stat without a
// cap row has neither.
func TestAttributionCapScopes(t *testing.T) {
	p := attrParams(StatCap{Stat: StatBlockChance, Basis: CapAbsolute, Combat: 4000, NoPermanentSource: true})
	got, err := Aggregate(p, LayerCombat, []Source{src("wall", StatBlockChance, LayerCombat, 3000)}, Context{})
	if err != nil {
		t.Fatal(err)
	}
	if b := got.Panel.Stats[StatBlockChance]; b.HasPermanentCap || !b.HasCombatCap || b.CombatCap != 4000 {
		t.Fatalf("block %+v", b)
	}
	if h := got.Panel.Stats[StatHPMax]; h.HasPermanentCap || h.HasCombatCap {
		t.Fatalf("hp %+v", h)
	}
	if d := got.Panel.Stats[StatBlockChance].Sources[0]; d.Contribution != 0 || d.Share != 0 {
		t.Fatalf("attribution without Context.Attribute: %+v", d)
	}
}

// Any mix of kinds, layers and signs under caps keeps the sums exact and
// the shares the same in any source order.
func TestAttributionSumsProperty(t *testing.T) {
	p := attrParams(
		StatCap{Stat: StatCritChance, Basis: CapAbsolute, Permanent: 5000, Combat: 7500},
		StatCap{Stat: StatHPMax, Basis: CapAbsolute, Permanent: 20000, Combat: 26000},
		StatCap{Stat: StatDef, Basis: CapAbsolute, Permanent: 900, Combat: 1200},
	)
	p.AuthorisedMultipliers = []Group{"m1", "m2"}
	stats := []StatID{StatCritChance, StatHPMax, StatDef}
	r := &lcg{x: 7}
	for round := range 300 {
		var in []Source
		for k := range 1 + r.IntN(7) {
			s := Source{ID: SourceID(string(rune('a' + k))), Stat: stats[r.IntN(len(stats))], Layer: Layer(1 + r.IntN(2))}
			switch r.IntN(4) {
			case 0:
				s.Kind, s.Group, s.Raw = KindRatio, "pct", r.Int64N(4000)-1000
			case 1:
				s.Kind, s.Group, s.Raw = KindIndependentMultiplier, Group([]string{"m1", "m2"}[r.IntN(2)]), r.Int64N(3000)
			default:
				s.Kind, s.Group, s.Raw = KindFixed, "flat", r.Int64N(12000)-2000
			}
			in = append(in, s)
		}
		got, err := Aggregate(p, LayerCombat, in, Context{Attribute: true})
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		checkSums(t, got.Panel)
		for _, id := range stats {
			// No floor above zero here: a positive value needs no
			// adjustment, so the rounding never gave up.
			if v := got.Panel.Stats[id]; v.Effective > 0 && v.Adjustment != 0 {
				t.Errorf("%s: adjustment %d on value %d", id, v.Adjustment, v.Effective)
			}
		}
		rev := make([]Source, len(in))
		for i, s := range in {
			rev[len(in)-1-i] = s
		}
		again, err := Aggregate(p, LayerCombat, rev, Context{Attribute: true})
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range stats {
			a, b := got.Panel.Stats[id].Sources, again.Panel.Stats[id].Sources
			for i := range a {
				if a[i].Share != b[i].Share || a[i].Contribution != b[i].Contribution {
					t.Fatalf("round %d %s: order changed the attribution", round, id)
				}
			}
		}
		if t.Failed() {
			t.Fatalf("round %d sources %+v", round, in)
		}
	}
}
