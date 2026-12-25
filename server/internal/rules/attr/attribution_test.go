package attr

import "testing"

// Attribution (UI-CHAR-002, 02_requirements/05 §10.5): with
// Context.Attribute the aggregation also splits each stat's value over its
// sources in stat units, so the shares add up to the effective value and the
// cut parts add up to the overflow, from the same accumulation as the value.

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

func shareSum(v StatValue) (share, cut int64) {
	for _, d := range v.Sources {
		share += d.Share
		cut += d.Contribution - d.Share
	}
	return share, cut
}

func checkSums(t *testing.T, panel Panel) {
	t.Helper()
	for _, id := range AllStats() {
		v := panel.Stats[id]
		share, cut := shareSum(v)
		if share+v.Adjustment != v.Effective {
			t.Errorf("%s: shares %d + adjustment %d != value %d", id, share, v.Adjustment, v.Effective)
		}
		if cut != v.Overflow {
			t.Errorf("%s: cut parts %d != overflow %d", id, cut, v.Overflow)
		}
		for _, d := range v.Sources {
			if d.Contribution-d.Share < 0 {
				t.Errorf("%s/%s: negative overflow %d", id, d.SourceID, d.Contribution-d.Share)
			}
		}
	}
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

// Permanent sources share the permanent cut, combat sources the cut of the
// combat increment, in proportion, by largest remainder.
func TestAttributionSplitsCutsByLayer(t *testing.T) {
	p := attrParams(StatCap{Stat: StatCritChance, Basis: CapAbsolute, Permanent: 5000, Combat: 7500})
	in := []Source{
		src("a", StatCritChance, LayerPermanent, 3000),
		src("b", StatCritChance, LayerPermanent, 4000),
		src("c", StatCritChance, LayerCombat, 4000),
	}
	got, err := Aggregate(p, LayerCombat, in, Context{Attribute: true})
	if err != nil {
		t.Fatal(err)
	}
	v := got.Panel.Stats[StatCritChance]
	if v.Effective != 7500 || v.Overflow != 3500 {
		t.Fatalf("value %d overflow %d", v.Effective, v.Overflow)
	}
	want := map[SourceID][2]int64{"a": {3000, 2143}, "b": {4000, 2857}, "c": {4000, 2500}}
	for _, d := range v.Sources {
		if w := want[d.SourceID]; d.Contribution != w[0] || d.Share != w[1] {
			t.Errorf("%s: contribution %d share %d, want %v", d.SourceID, d.Contribution, d.Share, w)
		}
	}
	if !v.HasPermanentCap || v.PermanentCap != 5000 || !v.HasCombatCap || v.CombatCap != 7500 {
		t.Fatalf("caps %+v", v)
	}
	checkSums(t, got.Panel)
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
