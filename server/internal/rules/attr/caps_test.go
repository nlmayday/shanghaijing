package attr

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

type jsonAnchors struct {
	Node    int   `json:"node"`
	Attack  int64 `json:"attack"`
	HP      int64 `json:"hp"`
	Defense int64 `json:"defense"`
	K       int64 `json:"k"`
}

func (j jsonAnchors) anchors() NodeAnchors {
	return NodeAnchors{Node: build.Node(j.Node), Attack: j.Attack, HP: j.HP, Defense: j.Defense, K: j.K}
}

type capsFile struct {
	Params        jsonParams  `json:"params"`
	Anchors       jsonAnchors `json:"anchors"`
	AnchorsNode17 jsonAnchors `json:"anchors_node17"`
}

func capFixture(t testing.TB) (Params, NodeAnchors, NodeAnchors) {
	t.Helper()
	var f capsFile
	loadJSON(t, "testdata/caps.json", &f)
	p := f.Params.params(t)
	if err := p.Validate(); err != nil {
		t.Fatalf("caps fixture invalid: %v", err)
	}
	return p, f.Anchors.anchors(), f.AnchorsNode17.anchors()
}

func src(id string, stat StatID, layer Layer, raw int64) Source {
	return Source{ID: SourceID(id), Group: Group(id), Stat: stat, Kind: KindFixed, Layer: layer, Raw: raw}
}

func detailOf(t testing.TB, a Aggregated, stat StatID, id SourceID) SourceDetail {
	t.Helper()
	for _, d := range a.Panel.Stats[stat].Sources {
		if d.SourceID == id {
			return d
		}
	}
	t.Fatalf("%s: no detail for %s", stat, id)
	return SourceDetail{}
}

// TC-STAT-001: node 20, average attack 3500, A = 1615: the permanent panel is
// capped at 3230 and the 270 overflow is attributed to its source (§10.1, §10.5).
func TestCapTCSTAT001(t *testing.T) {
	p, anchors, _ := capFixture(t)
	got, err := Aggregate(p, LayerPermanent, []Source{src("weapon", StatAtkAverage, LayerPermanent, 3500)}, Context{Anchors: anchors})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []StatID{StatAtkMin, StatAtkMax} {
		if v := statValue(t, got, s); v != 3230 {
			t.Errorf("%s = %d, want 3230", s, v)
		}
		sv := got.Panel.Stats[s]
		if sv.Overflow != 270 || !sv.HasCap || sv.Cap != 3230 {
			t.Errorf("%s: overflow %d cap %d/%v, want 270, 3230", s, sv.Overflow, sv.Cap, sv.HasCap)
		}
		d := detailOf(t, got, s, "weapon")
		if d.Raw != 3500 || d.Effective != 3230 || d.Overflow != 270 || d.CapVersion != "caps-test-v1" {
			t.Errorf("%s detail = %+v", s, d)
		}
	}
}

// TC-CAP-002: permanent reduction 30% plus temporary 30%: permanent panel 25%,
// combat 50%, overflow 10%.
func TestCapTCCAP002(t *testing.T) {
	p, anchors, _ := capFixture(t)
	in := []Source{src("perm", StatDamageReduction, LayerPermanent, 3000), src("temp", StatDamageReduction, LayerCombat, 3000)}
	perm, err := Aggregate(p, LayerPermanent, in, Context{Anchors: anchors})
	if err != nil {
		t.Fatal(err)
	}
	if v := statValue(t, perm, StatDamageReduction); v != 2500 {
		t.Fatalf("permanent = %d, want 2500", v)
	}
	comb, err := Aggregate(p, LayerCombat, in, Context{Anchors: anchors})
	if err != nil {
		t.Fatal(err)
	}
	if v := statValue(t, comb, StatDamageReduction); v != 5000 {
		t.Fatalf("combat = %d, want 5000", v)
	}
	if o := comb.Panel.Stats[StatDamageReduction].Overflow; o != 1000 {
		t.Fatalf("combat overflow = %d, want 1000", o)
	}
	if d := detailOf(t, comb, StatDamageReduction, "perm"); d.Effective != 2500 || d.Overflow != 500 {
		t.Fatalf("permanent source detail %+v", d)
	}
	if d := detailOf(t, comb, StatDamageReduction, "temp"); d.Effective != 2500 || d.Overflow != 500 {
		t.Fatalf("temporary source detail %+v", d)
	}
}

// TC-CAP-005 (attribute part): permanent crit 58% plus temporary 10% is
// capped to 50% first, then 60%, not 68%. TC-CAP-001's 58% + 25% gives 75%.
func TestCapTCCAP005PermanentFirst(t *testing.T) {
	p, anchors, _ := capFixture(t)
	for _, c := range []struct{ temp, want int64 }{{1000, 6000}, {2500, 7500}} {
		in := []Source{src("perm", StatCritChance, LayerPermanent, 5800), src("temp", StatCritChance, LayerCombat, c.temp)}
		got, err := Aggregate(p, LayerCombat, in, Context{Anchors: anchors})
		if err != nil {
			t.Fatal(err)
		}
		if v := statValue(t, got, StatCritChance); v != c.want {
			t.Errorf("58%% + %d bps = %d, want %d", c.temp, v, c.want)
		}
	}
}

// §10.1: ATK_MIN and ATK_MAX aggregate separately; when their average exceeds
// the cap both scale by the same ratio, so the radius scales with it.
func TestCapAttackIntervalScalesRadius(t *testing.T) {
	p, anchors, _ := capFixture(t)
	in := []Source{src("min", StatAtkMin, LayerPermanent, 3000), src("max", StatAtkMax, LayerPermanent, 4000)}
	got, err := Aggregate(p, LayerPermanent, in, Context{Anchors: anchors})
	if err != nil {
		t.Fatal(err)
	}
	lo, hi := statValue(t, got, StatAtkMin), statValue(t, got, StatAtkMax)
	if lo != 2768 || hi != 3691 { // ×3230/3500, floor
		t.Fatalf("interval [%d,%d], want [2768,3691]", lo, hi)
	}
	if lo+hi > 2*3230 {
		t.Fatal("average above cap")
	}
}

// §10.3: the flat penetration and armor-break caps follow the node's
// defense anchor (floor of D × cap).
func TestCapFlatPenFollowsDefenseAnchor(t *testing.T) {
	p, n20, n17 := capFixture(t)
	for _, c := range []struct {
		a    NodeAnchors
		want int64
	}{{n20, 282}, {n17, 168}} {
		for _, stat := range []StatID{StatFlatPen, StatFlatArmorBreak} {
			got, err := Aggregate(p, LayerPermanent, []Source{src("x", stat, LayerPermanent, 400)}, Context{Anchors: c.a})
			if err != nil {
				t.Fatal(err)
			}
			if v := statValue(t, got, stat); v != c.want {
				t.Errorf("node %d %s = %d, want %d", c.a.Node, stat, v, c.want)
			}
		}
	}
}

// §10.2: block chance, block reduction, vulnerability and anti-heal have no
// permanent source; a permanent source on them is an error.
func TestCapNoPermanentSource(t *testing.T) {
	p, anchors, _ := capFixture(t)
	for _, stat := range []StatID{StatBlockChance, StatBlockReduction, StatVulnerability, StatAntiHeal} {
		_, err := Aggregate(p, LayerPermanent, []Source{src("x", stat, LayerPermanent, 1)}, Context{Anchors: anchors})
		if !errors.Is(err, ErrNoPermanentSource) {
			t.Errorf("%s permanent: got %v", stat, err)
		}
		if _, err := Aggregate(p, LayerCombat, []Source{src("x", stat, LayerCombat, 1)}, Context{Anchors: anchors}); err != nil {
			t.Errorf("%s combat: %v", stat, err)
		}
	}
}

// §10.5: when the temporary state ends the panel is re-aggregated and the
// legal permanent value returns; overflow never turns into another stat.
func TestCapTemporaryEndRestoresPermanent(t *testing.T) {
	p, anchors, _ := capFixture(t)
	perm := []Source{src("perm", StatCritChance, LayerPermanent, 4000)}
	base, err := Aggregate(p, LayerCombat, perm, Context{Anchors: anchors})
	if err != nil {
		t.Fatal(err)
	}
	buffed, err := Aggregate(p, LayerCombat, append(perm, src("buff", StatCritChance, LayerCombat, 9000)), Context{Anchors: anchors})
	if err != nil {
		t.Fatal(err)
	}
	if v := statValue(t, buffed, StatCritChance); v != 7500 {
		t.Fatalf("buffed = %d, want 7500", v)
	}
	for i := range buffed.Snapshot.Values {
		if StatIndex(i).ID() != StatCritChance && buffed.Snapshot.Values[i] != base.Snapshot.Values[i] {
			t.Fatalf("overflow leaked into %s", StatIndex(i).ID())
		}
	}
	after, err := Aggregate(p, LayerCombat, perm, Context{Anchors: anchors})
	if err != nil {
		t.Fatal(err)
	}
	if statValue(t, after, StatCritChance) != 4000 {
		t.Fatal("permanent value not restored")
	}
}

// CBT-B08 / §10.1: values or intermediates above the 64-bit safety threshold
// are blocking errors.
func TestCapSafetyThreshold(t *testing.T) {
	p, anchors, _ := capFixture(t)
	cases := [][]Source{
		{src("huge", StatHPMax, LayerPermanent, num.SafeMagnitude+1)},
		{src("a", StatDef, LayerPermanent, num.SafeMagnitude/2+1), src("b", StatDef, LayerPermanent, num.SafeMagnitude/2+1)},
		{src("a", StatDef, LayerPermanent, num.SafeMagnitude-10), {ID: "pct", Stat: StatDef, Kind: KindRatio, Layer: LayerPermanent, Raw: 5000}},
	}
	for i, in := range cases {
		if _, err := Aggregate(p, LayerCombat, in, Context{Anchors: anchors}); !errors.Is(err, num.ErrUnsafeMagnitude) && !errors.Is(err, num.ErrOverflow) {
			t.Errorf("case %d: got %v, want unsafe magnitude", i, err)
		}
	}
}

// §10.2: crit multiplier never drops below 100%; out-of-combat move speed
// uses its own cap row.
func TestCapMinimumAndConditionalRow(t *testing.T) {
	p, anchors, _ := capFixture(t)
	got, err := Aggregate(p, LayerPermanent, []Source{src("low", StatCritMult, LayerPermanent, 8000)}, Context{Anchors: anchors})
	if err != nil {
		t.Fatal(err)
	}
	if v := statValue(t, got, StatCritMult); v != 10000 {
		t.Fatalf("crit multiplier = %d, want floor 10000", v)
	}
	in := []Source{src("boots", StatMoveSpeedBonus, LayerPermanent, 4000)}
	fight, _ := Aggregate(p, LayerPermanent, in, Context{Anchors: anchors})
	idle, _ := Aggregate(p, LayerPermanent, in, Context{Anchors: anchors, Conditions: []ConditionTag{"OUT_OF_COMBAT"}})
	if statValue(t, fight, StatMoveSpeedBonus) != 2000 || statValue(t, idle, StatMoveSpeedBonus) != 3500 {
		t.Fatalf("move speed caps: combat %d, out of combat %d", statValue(t, fight, StatMoveSpeedBonus), statValue(t, idle, StatMoveSpeedBonus))
	}
}

func TestCapAnchorsRequired(t *testing.T) {
	p, _, _ := capFixture(t)
	if _, err := Aggregate(p, LayerPermanent, nil, Context{}); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("missing anchors: got %v", err)
	}
}

func TestCapParamsValidate(t *testing.T) {
	good, _, _ := capFixture(t)
	cases := map[string]StatCap{
		"unknown stat":         {Stat: "NOPE", Basis: CapAbsolute, Permanent: 1, Combat: 1},
		"min/max not capped":   {Stat: StatAtkMin, Basis: CapAbsolute, Permanent: 1, Combat: 1},
		"bad basis":            {Stat: StatTenacity, Basis: 0, Permanent: 1, Combat: 1},
		"combat below perm":    {Stat: StatTenacity, Basis: CapAbsolute, Permanent: 2, Combat: 1},
		"duplicate row":        {Stat: StatHPMax, Basis: CapHPAnchor, Permanent: 1, Combat: 1},
		"no-permanent nonzero": {Stat: StatPotionBonus, Basis: CapAbsolute, Permanent: 1, Combat: 1, NoPermanentSource: true, Condition: "X"},
		"negative cap":         {Stat: StatPotionBonus, Basis: CapAbsolute, Permanent: -1, Combat: 1, Condition: "Y"},
	}
	for name, c := range cases {
		p := good
		p.Caps = append(append([]StatCap(nil), good.Caps...), c)
		if name == "min/max not capped" || name == "unknown stat" || name == "bad basis" || name == "combat below perm" {
			p.Caps = append([]StatCap(nil), c)
		}
		if err := p.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// P0-A02 completion: every capped stat of §10.1–§10.3 has an "exactly at the
// cap" and an "above the cap" case, in both layers.
func TestCapEveryStatAtAndAboveCap(t *testing.T) {
	p, anchors, _ := capFixture(t)
	ctx := Context{Anchors: anchors}
	for _, c := range p.Caps {
		if c.Condition != "" {
			continue
		}
		stat := c.Stat
		read := stat
		if stat == StatAtkAverage {
			read = StatAtkMin
		}
		pc, cc := resolveForTest(c, anchors)
		t.Run(string(stat), func(t *testing.T) {
			check := func(layer Layer, in []Source, want, overflow int64) {
				t.Helper()
				got, err := Aggregate(p, layer, in, ctx)
				if err != nil {
					t.Fatal(err)
				}
				v := statValue(t, got, read)
				if v != want || got.Panel.Stats[read].Overflow != overflow {
					t.Errorf("layer %d: value %d overflow %d, want %d, %d", layer, v, got.Panel.Stats[read].Overflow, want, overflow)
				}
			}
			if !c.NoPermanentSource {
				check(LayerPermanent, []Source{src("p", stat, LayerPermanent, pc)}, pc, 0)
				check(LayerPermanent, []Source{src("p", stat, LayerPermanent, pc+1)}, pc, 1)
			}
			var perm []Source
			if !c.NoPermanentSource {
				perm = []Source{src("p", stat, LayerPermanent, pc)}
			}
			check(LayerCombat, append(perm, src("c", stat, LayerCombat, cc-pc)), cc, 0)
			check(LayerCombat, append(perm, src("c", stat, LayerCombat, cc-pc+1)), cc, 1)
		})
	}
}

func resolveForTest(c StatCap, a NodeAnchors) (int64, int64) {
	anchor := map[CapBasis]int64{CapAbsolute: num.BPSScale, CapAttackAnchor: a.Attack, CapHPAnchor: a.HP, CapDefenseAnchor: a.Defense}[c.Basis]
	pc, _ := num.MulDiv(c.Permanent, anchor, num.BPSScale, num.Floor)
	cc, _ := num.MulDiv(c.Combat, anchor, num.BPSScale, num.Floor)
	return pc, cc
}
