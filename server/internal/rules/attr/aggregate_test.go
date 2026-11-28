package attr

import (
	"math/bits"
	"reflect"
	"testing"
)

type aggregateFile struct {
	Params jsonParams `json:"params"`
	Cases  []struct {
		Name       string           `json:"name"`
		Sources    []jsonSource     `json:"sources"`
		Conditions []string         `json:"conditions"`
		Want       map[string]int64 `json:"want"`
		Error      string           `json:"error"`
	} `json:"cases"`
}

func testParams(t testing.TB) Params {
	t.Helper()
	var f aggregateFile
	loadJSON(t, "testdata/aggregate.json", &f)
	return f.Params.params(t)
}

// 02_requirements/05 §3.1: floor((base + fixed) × (1 + same-group ratios) ×
// authorised multipliers); unauthorised independent multipliers are errors.
func TestAggregateFormulaCases(t *testing.T) {
	var f aggregateFile
	loadJSON(t, "testdata/aggregate.json", &f)
	p := f.Params.params(t)
	if err := p.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	for _, c := range f.Cases {
		t.Run(c.Name, func(t *testing.T) {
			ctx := Context{PanelVersion: 9}
			for _, cond := range c.Conditions {
				ctx.Conditions = append(ctx.Conditions, ConditionTag(cond))
			}
			got, err := Aggregate(p, LayerPermanent, sources(t, c.Sources), ctx)
			if c.Error != "" {
				wantError(t, c.Error, err)
				return
			}
			if err != nil {
				t.Fatalf("Aggregate: %v", err)
			}
			for stat, want := range c.Want {
				if v := statValue(t, got, StatID(stat)); v != want {
					t.Errorf("%s = %d, want %d", stat, v, want)
				}
			}
			if got.Panel.Version != 9 || got.Snapshot.PanelVersion != 9 {
				t.Errorf("panel version not stamped: %d/%d", got.Panel.Version, got.Snapshot.PanelVersion)
			}
			if got.Panel.FormulaVersion != p.FormulaVersion || got.Panel.CapVersion != p.CapVersion {
				t.Errorf("versions not carried: %+v", got.Panel)
			}
		})
	}
}

// §3.1: same-name ordinary ratios add in one group; they do not multiply.
func TestSameGroupRatiosAddNotMultiply(t *testing.T) {
	p := testParams(t)
	src := []Source{
		{ID: "base", Group: "base", Stat: StatHPMax, Kind: KindFixed, Layer: LayerPermanent, Raw: 10000},
		{ID: "a", Group: "hp_pct", Stat: StatHPMax, Kind: KindRatio, Layer: LayerPermanent, Raw: 1000},
		{ID: "b", Group: "hp_pct", Stat: StatHPMax, Kind: KindRatio, Layer: LayerPermanent, Raw: 1000},
	}
	got, err := Aggregate(p, LayerPermanent, src, Context{})
	if err != nil {
		t.Fatal(err)
	}
	if v := statValue(t, got, StatHPMax); v != 12000 {
		t.Fatalf("HP_MAX = %d, want 12000 (additive), not 12100", v)
	}
}

// TC-HP-001: max HP 40000 → 30000 → 40000 with current 35000 gives 30000 then
// 30000; max MP follows the same rule (§3.1).
func TestFollowMaxTCHP001(t *testing.T) {
	cur := int64(35000)
	cur = FollowMax(cur, 30000)
	if cur != 30000 {
		t.Fatalf("after drop: %d, want 30000", cur)
	}
	cur = FollowMax(cur, 40000)
	if cur != 30000 {
		t.Fatalf("after recovery: %d, want 30000 (no free heal)", cur)
	}
	if got := FollowMax(-5, 100); got != 0 {
		t.Fatalf("negative current: %d, want 0", got)
	}
	mp := FollowMax(FollowMax(200, 150), 200)
	if mp != 150 {
		t.Fatalf("MP: %d, want 150", mp)
	}
}

func baseSources() []Source {
	return []Source{
		{ID: "realm.hp", Group: "base", Stat: StatHPMax, Kind: KindFixed, Layer: LayerPermanent, Raw: 1200},
		{ID: "realm.atk", Group: "base", Stat: StatAtkAverage, Kind: KindFixed, Layer: LayerPermanent, Raw: 60},
		{ID: "realm.def", Group: "base", Stat: StatDef, Kind: KindFixed, Layer: LayerPermanent, Raw: 30},
		{ID: "realm.crit", Group: "base", Stat: StatCritChance, Kind: KindFixed, Layer: LayerPermanent, Raw: 500},
	}
}

func armorSources() []Source {
	return []Source{
		{ID: "armor.hp", Group: "equip", Stat: StatHPMax, Kind: KindFixed, Layer: LayerPermanent, Raw: 333},
		{ID: "armor.hp_pct", Group: "hp_pct", Stat: StatHPMax, Kind: KindRatio, Layer: LayerPermanent, Raw: 777},
		{ID: "armor.def", Group: "equip", Stat: StatDef, Kind: KindFixed, Layer: LayerPermanent, Raw: 17},
	}
}

// §3.1 and architecture rule A1: wear then remove re-aggregates; the result
// equals never having worn the item, field by field.
func TestWearThenRemoveEqualsNeverWorn(t *testing.T) {
	p := testParams(t)
	before, err := Aggregate(p, LayerPermanent, baseSources(), Context{PanelVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	worn, err := Aggregate(p, LayerPermanent, append(baseSources(), armorSources()...), Context{PanelVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	if statValue(t, worn, StatHPMax) == statValue(t, before, StatHPMax) {
		t.Fatal("armor had no effect")
	}
	after, err := Aggregate(p, LayerPermanent, baseSources(), Context{PanelVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("panel after removal differs:\n%+v\n%+v", before, after)
	}
}

// Architecture §3: shuffling the source list does not change the result.
func TestSourceOrderDoesNotMatter(t *testing.T) {
	p := testParams(t)
	src := append(baseSources(), armorSources()...)
	a, err := Aggregate(p, LayerPermanent, src, Context{})
	if err != nil {
		t.Fatal(err)
	}
	rev := make([]Source, len(src))
	for i := range src {
		rev[len(src)-1-i] = src[i]
	}
	b, err := Aggregate(p, LayerPermanent, rev, Context{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("result depends on source order")
	}
}

// §2.4 and architecture rule A4: an unmet condition contributes 0 and the
// panel detail names the condition; ApplyConditions folds it in later.
func TestConditionalSourceContributesZeroAndIsShown(t *testing.T) {
	p := testParams(t)
	src := []Source{
		{ID: "affix.elite", Group: "vs_elite", Stat: StatDamageBonus, Kind: KindFixed, Layer: LayerPermanent, Conditions: []ConditionTag{"VS_ELITE"}, Raw: 1000},
		{ID: "affix.dmg", Group: "dmg", Stat: StatDamageBonus, Kind: KindFixed, Layer: LayerPermanent, Raw: 300},
	}
	got, err := Aggregate(p, LayerPermanent, src, Context{PanelVersion: 4})
	if err != nil {
		t.Fatal(err)
	}
	if v := statValue(t, got, StatDamageBonus); v != 300 {
		t.Fatalf("DAMAGE_BONUS = %d, want 300 with condition unmet", v)
	}
	var found bool
	for _, d := range got.Panel.Stats[StatDamageBonus].Sources {
		if d.SourceID == "affix.elite" {
			found = true
			if d.Active || d.Effective != 0 || len(d.Conditions) != 1 || d.Conditions[0] != "VS_ELITE" {
				t.Fatalf("conditional detail = %+v", d)
			}
		}
	}
	if !found {
		t.Fatal("conditional source missing from panel detail")
	}
	if len(got.Snapshot.Conditional) != 1 {
		t.Fatalf("snapshot keeps %d conditional sources, want 1", len(got.Snapshot.Conditional))
	}
	held, err := ApplyConditions(p, got.Snapshot, Context{Conditions: []ConditionTag{"VS_ELITE"}})
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := held.Get(StatDamageBonus); v != 1300 {
		t.Fatalf("with VS_ELITE: %d, want 1300", v)
	}
	if held.PanelVersion != 4 {
		t.Fatalf("ApplyConditions lost the panel version: %d", held.PanelVersion)
	}
	same, err := ApplyConditions(p, got.Snapshot, Context{})
	if err != nil || !reflect.DeepEqual(same.Values, got.Snapshot.Values) {
		t.Fatalf("unmet ApplyConditions changed values: %v", err)
	}
	met, err := Aggregate(p, LayerPermanent, src, Context{Conditions: []ConditionTag{"VS_ELITE"}})
	if err != nil {
		t.Fatal(err)
	}
	if v := statValue(t, met, StatDamageBonus); v != 1300 {
		t.Fatalf("aggregated with VS_ELITE held: %d, want 1300", v)
	}
}

// §3.2: A = ATK_MIN + (ATK_MAX − ATK_MIN) × U lies in [min, max]; the panel
// keeps ATK_MAX ≥ ATK_MIN ≥ 0 for any input.
func TestSampleAttackWithinRange(t *testing.T) {
	p := testParams(t)
	var snap Snapshot
	iMin, _ := StatAtkMin.Index()
	iMax, _ := StatAtkMax.Index()
	snap.Values[iMin], snap.Values[iMax] = 90, 110
	for _, u := range []float64{0, 0.5, 1 - 0x1p-53} {
		s := &fixedStream{f: u}
		a, err := SampleAttack(p, snap, s)
		if err != nil {
			t.Fatal(err)
		}
		if a < 90 || a > 110 {
			t.Fatalf("U=%v gave %v outside [90,110]", u, a)
		}
		if u == 0 && a != 90 {
			t.Fatalf("U=0 gave %v, want 90", a)
		}
		if s.draws != 1 {
			t.Fatalf("SampleAttack drew %d values, want 1", s.draws)
		}
	}
	snap.Values[iMin], snap.Values[iMax] = 120, 110
	if _, err := SampleAttack(p, snap, &fixedStream{}); err == nil {
		t.Fatal("inverted range must be rejected")
	}
}

func TestAttackRangeInvariantForAnyInput(t *testing.T) {
	p := testParams(t)
	raws := []int64{-500, -1, 0, 1, 7, 99, 3500, 1 << 40}
	for _, a := range raws {
		for _, b := range raws {
			src := []Source{
				{ID: "min", Stat: StatAtkMin, Kind: KindFixed, Layer: LayerPermanent, Raw: a},
				{ID: "max", Stat: StatAtkMax, Kind: KindFixed, Layer: LayerPermanent, Raw: b},
			}
			got, err := Aggregate(p, LayerPermanent, src, Context{})
			if err != nil {
				t.Fatalf("min %d max %d: %v", a, b, err)
			}
			lo, hi := statValue(t, got, StatAtkMin), statValue(t, got, StatAtkMax)
			if lo < 0 || hi < lo {
				t.Fatalf("min %d max %d gave [%d,%d]", a, b, lo, hi)
			}
		}
	}
}

func TestSourceValidation(t *testing.T) {
	p := testParams(t)
	bad := []Source{
		{ID: "x", Stat: "NOPE", Kind: KindFixed, Layer: LayerPermanent, Raw: 1},
		{ID: "x", Stat: StatHPMax, Kind: 0, Layer: LayerPermanent, Raw: 1},
		{ID: "x", Stat: StatHPMax, Kind: KindFixed, Layer: 0, Raw: 1},
		{ID: "", Stat: StatHPMax, Kind: KindFixed, Layer: LayerPermanent, Raw: 1},
	}
	for _, s := range bad {
		if _, err := Aggregate(p, LayerPermanent, []Source{s}, Context{}); err == nil {
			t.Errorf("source %+v accepted", s)
		} else {
			wantError(t, "invalid_source", err)
		}
	}
	if _, err := Aggregate(p, 0, nil, Context{}); err == nil {
		t.Error("invalid layer accepted")
	}
}

func TestParamsValidate(t *testing.T) {
	good := testParams(t)
	cases := map[string]func(p *Params){
		"no formula version": func(p *Params) { p.FormulaVersion = "" },
		"no cap version":     func(p *Params) { p.CapVersion = "" },
		"spread negative":    func(p *Params) { p.AttackSpread = -1 },
		"spread 100%":        func(p *Params) { p.AttackSpread = 10000 },
	}
	for name, mut := range cases {
		p := good
		mut(&p)
		if err := p.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := Aggregate(Params{}, LayerPermanent, nil, Context{}); err == nil {
		t.Error("Aggregate accepted invalid params")
	}
}

type sliceProvider struct {
	key ProviderKey
	src []Source
}

func (s sliceProvider) ProviderKey() ProviderKey { return s.key }
func (s sliceProvider) AppendSources(dst []Source) ([]Source, error) {
	return append(dst, s.src...), nil
}

// Architecture §3: Collect gathers provider sources in key order, so the
// registration order does not matter.
func TestCollectStableOrder(t *testing.T) {
	a := sliceProvider{ProviderKey{ProviderRealm, "r"}, baseSources()}
	b := sliceProvider{ProviderKey{ProviderEquipment, "chest"}, armorSources()}
	c := sliceProvider{ProviderKey{ProviderEquipment, "boots"}, []Source{{ID: "boots.def", Stat: StatDef, Kind: KindFixed, Layer: LayerPermanent, Raw: 3}}}
	x, err := Collect([]SourceProvider{a, b, c})
	if err != nil {
		t.Fatal(err)
	}
	y, err := Collect([]SourceProvider{c, a, b})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(x, y) || len(x) != len(baseSources())+len(armorSources())+1 {
		t.Fatalf("Collect not stable: %v vs %v", x, y)
	}
}

// BenchmarkAggregate: eight equipment pieces, three souls and ten temporary
// states, with the full cap table; P0-A01 budget is 20 µs per call.
func BenchmarkAggregate(b *testing.B) {
	p, anchors, _ := capFixture(b)
	src := benchSources()
	ctx := Context{PanelVersion: 1, Anchors: anchors}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Aggregate(p, LayerCombat, src, ctx); err != nil {
			b.Fatal(err)
		}
	}
}

func benchSources() []Source {
	src := baseSources()
	stats := []StatID{StatHPMax, StatDef, StatCritChance, StatDamageBonus, StatFlatPen, StatAttackSpeed}
	for i := range 8 {
		src = append(src,
			Source{ID: SourceID("equip.base." + string(rune('a'+i))), Group: "equip", Stat: StatAtkAverage, Kind: KindFixed, Layer: LayerPermanent, Raw: 8},
			Source{ID: SourceID("equip.a1." + string(rune('a'+i))), Group: "equip", Stat: stats[i%len(stats)], Kind: KindFixed, Layer: LayerPermanent, Raw: 40},
			Source{ID: SourceID("equip.a2." + string(rune('a'+i))), Group: "pct", Stat: stats[(i+1)%len(stats)], Kind: KindRatio, Layer: LayerPermanent, Raw: 200},
		)
	}
	for i := range 3 {
		src = append(src, Source{ID: SourceID("soul." + string(rune('a'+i))), Group: "soul", Stat: stats[i], Kind: KindRatio, Layer: LayerPermanent, Raw: 300})
	}
	for i := range 10 {
		src = append(src, Source{ID: SourceID("buff." + string(rune('a'+i))), Group: "buff", Stat: stats[bits.OnesCount(uint(i))%len(stats)], Kind: KindFixed, Layer: LayerCombat, Raw: 50})
	}
	return src
}
