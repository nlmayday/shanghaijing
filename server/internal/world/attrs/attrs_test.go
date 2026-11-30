package attrs_test

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// formal is the formal configuration bound once for the package.
var formal struct {
	once   sync.Once
	bundle bind.Bundle
	matrix matrix.Params
	base   attrs.Base
	err    error
}

func load(t *testing.T) {
	t.Helper()
	formal.once.Do(func() {
		data := filepath.Join("..", "..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			formal.err = err
			return
		}
		snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))}).Load(filepath.Join(data, "config"))
		if err != nil {
			formal.err = err
			return
		}
		formal.bundle = bind.Bind(snap)
		for _, p := range []bind.Package{bind.Attr, bind.Realm, bind.Skill} {
			if formal.err = formal.bundle.Err(p); formal.err != nil {
				return
			}
		}
		if formal.matrix, _, formal.err = bind.Matrix(snap, formal.bundle.Attr.Params); formal.err != nil {
			return
		}
		formal.base, formal.err = attrs.BaseFrom(snap, formal.bundle)
	})
	if formal.err != nil {
		t.Fatal(formal.err)
	}
}

func get(t *testing.T, s attr.Snapshot, id attr.StatID) int64 {
	t.Helper()
	v, ok := s.Get(id)
	if !ok {
		t.Fatalf("no stat %s", id)
	}
	return v
}

const swordsman = build.ClassID("qmj")

// P1-A08: the node-1 swordsman's bare panel equals what the formula
// library gives for the growth split (02_requirements/06 §4, §4.1) — the
// expectation is computed by rules/attr and rules/realm, not written down.
func TestSwordsmanNode1Bare(t *testing.T) {
	load(t)
	rp := formal.bundle.Realm.Params
	an, err := realm.Anchors(rp, 1)
	if err != nil {
		t.Fatal(err)
	}
	ag, err := attrs.New(formal.bundle.Attr.Params)
	if err != nil {
		t.Fatal(err)
	}
	e := &entity.Entity{Kind: entity.Player, Alive: true}
	e.Attrs.SetAnchors(an)
	e.Attrs.Put(attrs.Realm{Params: rp, Node: 1, Class: swordsman, Base: formal.base})
	if ok, err := ag.Refresh(e); !ok || err != nil {
		t.Fatalf("refresh %v %v", ok, err)
	}
	naked, err := realm.NakedSources(rp, 1, swordsman)
	if err != nil {
		t.Fatal(err)
	}
	src := append(naked,
		attr.Source{ID: "base.crit", Stat: attr.StatCritChance, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: int64(formal.base.CritRate)},
		attr.Source{ID: "base.crit_mult", Stat: attr.StatCritMult, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: int64(formal.base.CritMult)},
		attr.Source{ID: "base.mp_regen", Stat: attr.StatMPRegen, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: int64(formal.base.MPRegen)})
	want, err := attr.Aggregate(formal.bundle.Attr.Params, attr.LayerCombat, src, attr.Context{Anchors: an})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []attr.StatID{attr.StatAtkMin, attr.StatAtkMax, attr.StatHPMax, attr.StatDef, attr.StatMPMax, attr.StatMoveSpeed, attr.StatMPRegen} {
		if got, w := get(t, e.Stats, id), get(t, want.Snapshot, id); got != w || w <= 0 {
			t.Errorf("%s = %d, formula library %d", id, got, w)
		}
	}
	// The bare body is under every cap: HP, DEF, MP and move speed are the
	// growth split's own values.
	for _, s := range naked {
		if s.Stat == attr.StatAtkAverage {
			continue
		}
		if got := get(t, e.Stats, s.Stat); got != s.Raw {
			t.Errorf("%s = %d, bare source %d", s.Stat, got, s.Raw)
		}
	}
	if e.Attrs.Panel.Layer != attr.LayerPermanent || e.Stats.PanelVersion != 1 {
		t.Fatalf("panel layer %d version %d", e.Attrs.Panel.Layer, e.Stats.PanelVersion)
	}
}

// P1-A08: a monster's HP, DEF, attack and basic attack interval come from
// the monster model at its node and tier (02_requirements/10 §2).
func TestMonsterModel(t *testing.T) {
	load(t)
	an, err := realm.Anchors(formal.bundle.Realm.Params, 3)
	if err != nil {
		t.Fatal(err)
	}
	for _, tier := range []string{"NORMAL_MELEE", "ELITE"} {
		want, err := matrix.MonsterPanel(formal.matrix, tier, an)
		if err != nil {
			t.Fatal(err)
		}
		base, interval, err := attrs.Monster(formal.matrix, tier, an)
		if err != nil {
			t.Fatal(err)
		}
		ag, _ := attrs.New(formal.bundle.Attr.Params)
		e := &entity.Entity{Kind: entity.Monster, Alive: true}
		e.Attrs.SetBase(base)
		if ok, err := ag.Refresh(e); !ok || err != nil {
			t.Fatalf("refresh %v %v", ok, err)
		}
		attrs.Fill(e)
		if get(t, e.Stats, attr.StatHPMax) != want.HP || get(t, e.Stats, attr.StatDef) != want.DEF ||
			get(t, e.Stats, attr.StatAtkMin) != want.AttackMin || get(t, e.Stats, attr.StatAtkMax) != want.AttackMax ||
			interval != want.Interval || e.Combat.HP != want.HP || get(t, e.Stats, attr.StatCritChance) != 0 {
			t.Fatalf("%s: stats %v interval %d, model %+v", tier, e.Stats.Values, interval, want)
		}
	}
}

// fixed is a test provider with fixed sources.
type fixed struct {
	id  string
	src []attr.Source
}

func (f fixed) ProviderKey() attr.ProviderKey {
	return attr.ProviderKey{Kind: attr.ProviderEquipment, ID: f.id}
}
func (f fixed) AppendSources(dst []attr.Source) ([]attr.Source, error) {
	return append(dst, f.src...), nil
}

func hp(id string, v int64) fixed {
	return fixed{id: id, src: []attr.Source{{ID: attr.SourceID(id), Stat: attr.StatHPMax, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: v}}}
}

var plain = attr.Params{FormulaVersion: "t", CapVersion: "t"}

// TC-HP-001 on the runtime path: max HP 40000 → 30000 → 40000 with 35000
// current gives 30000 → 30000; nothing is restored for free.
func TestHPFollowsMax(t *testing.T) {
	ag, err := attrs.New(plain)
	if err != nil {
		t.Fatal(err)
	}
	e := &entity.Entity{Kind: entity.Player, Alive: true}
	e.Attrs.Put(hp("body", 30_000))
	e.Attrs.Put(hp("armour", 10_000))
	if _, err := ag.Refresh(e); err != nil {
		t.Fatal(err)
	}
	e.Combat.HP = 35_000
	e.Attrs.Drop(attr.ProviderKey{Kind: attr.ProviderEquipment, ID: "armour"})
	if _, err := ag.Refresh(e); err != nil || e.Combat.HP != 30_000 {
		t.Fatalf("after max 30000: hp %d err %v", e.Combat.HP, err)
	}
	e.Attrs.Put(hp("armour", 10_000))
	if _, err := ag.Refresh(e); err != nil || e.Combat.HP != 30_000 || get(t, e.Stats, attr.StatHPMax) != 40_000 {
		t.Fatalf("after max 40000: hp %d max %d err %v", e.Combat.HP, get(t, e.Stats, attr.StatHPMax), err)
	}
}

// P1-A08: a GM attribute change re-aggregates from all sources; clearing
// it gives back the original panel exactly, not by a reverse operation.
func TestGMReaggregates(t *testing.T) {
	load(t)
	ag, _ := attrs.New(formal.bundle.Attr.Params)
	rp := formal.bundle.Realm.Params
	an, _ := realm.Anchors(rp, 1)
	e := &entity.Entity{Kind: entity.Player, Alive: true}
	e.Attrs.SetAnchors(an)
	e.Attrs.Put(attrs.Realm{Params: rp, Node: 1, Class: swordsman, Base: formal.base})
	if _, err := ag.Refresh(e); err != nil {
		t.Fatal(err)
	}
	before := e.Stats.Values
	def := get(t, e.Stats, attr.StatDef)
	e.Attrs.Put(attrs.GM{Sources: []attr.Source{{ID: "gm.def", Stat: attr.StatDef, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: 7}}})
	if _, err := ag.Refresh(e); err != nil || get(t, e.Stats, attr.StatDef) != def+7 {
		t.Fatalf("gm def %d, want %d (%v)", get(t, e.Stats, attr.StatDef), def+7, err)
	}
	calls := ag.Calls()
	e.Attrs.Drop(attrs.GMKey)
	if _, err := ag.Refresh(e); err != nil || e.Stats.Values != before || ag.Calls() <= calls {
		t.Fatalf("after clearing: %v want %v (calls %d → %d, %v)", e.Stats.Values, before, calls, ag.Calls(), err)
	}
	if e.Stats.PanelVersion != 3 {
		t.Fatalf("panel version %d after three recomputations", e.Stats.PanelVersion)
	}
}

// Unchanged sources never aggregate.
func TestNoRefreshWithoutChange(t *testing.T) {
	ag, _ := attrs.New(plain)
	e := &entity.Entity{Kind: entity.Player, Alive: true}
	e.Attrs.Put(hp("body", 100))
	if _, err := ag.Refresh(e); err != nil {
		t.Fatal(err)
	}
	n := ag.Calls()
	for i := 0; i < 100; i++ {
		if ok, err := ag.Refresh(e); ok || err != nil {
			t.Fatalf("refresh without change: %v %v", ok, err)
		}
	}
	if ag.Calls() != n {
		t.Fatalf("calls %d → %d", n, ag.Calls())
	}
}
