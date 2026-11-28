package loot

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

type poolsFile struct {
	Grades       []string `json:"grades"`
	PoolTotal    uint64   `json:"pool_total"`
	QualityPools []struct {
		ID      string   `json:"id"`
		Weights []uint64 `json:"weights"`
	} `json:"quality_pools"`
	PoolSelect []struct {
		Cave string `json:"cave"`
		Tier string `json:"tier"`
		Pool string `json:"pool"`
	} `json:"pool_select"`
	TopGrades     []string `json:"top_grades"`
	TopGradeTiers []string `json:"top_grade_tiers"`
	Luck          struct {
		PerPointBPS int64    `json:"per_point_bps"`
		CapBPS      int64    `json:"cap_bps"`
		MaxLuck     int64    `json:"max_luck"`
		Boosted     string   `json:"boosted"`
		Donor       string   `json:"donor"`
		Tiers       []string `json:"tiers"`
	} `json:"luck"`
	LevelsPerNode int      `json:"levels_per_node"`
	LevelWeights  []uint64 `json:"level_weights"`
	Slots         []struct {
		Slot   string `json:"slot"`
		Weight uint64 `json:"weight"`
	} `json:"slots"`
	WeaponSlot string   `json:"weapon_slot"`
	Classes    []string `json:"classes"`
	Templates  []struct {
		ID    string `json:"id"`
		Realm string `json:"realm"`
		Slot  string `json:"slot"`
		Class string `json:"class"`
	} `json:"templates"`
	Replace struct {
		SetChanceBPS    int64    `json:"set_chance_bps"`
		UniqueChanceBPS int64    `json:"unique_chance_bps"`
		SetLevelMin     int      `json:"set_level_min"`
		UniqueLevelMin  int      `json:"unique_level_min"`
		MinGrade        string   `json:"min_grade"`
		Tiers           []string `json:"tiers"`
	} `json:"replace"`
	Sets []struct {
		ID    string   `json:"id"`
		Class string   `json:"class"`
		Slots []string `json:"slots"`
	} `json:"sets"`
	Uniques []struct {
		ID    string `json:"id"`
		Slot  string `json:"slot"`
		Class string `json:"class"`
	} `json:"uniques"`
	SetSources []struct {
		Source string   `json:"source"`
		Sets   []string `json:"sets"`
	} `json:"set_sources"`
	UniqueSources []struct {
		Source  string   `json:"source"`
		Uniques []string `json:"uniques"`
	} `json:"unique_sources"`
	NormalTable struct {
		Kills       int64   `json:"kills"`
		Equipment   float64 `json:"equipment"`
		Fan         float64 `json:"fan"`
		Ling        float64 `json:"ling"`
		Bao         float64 `json:"bao"`
		AnySlot     float64 `json:"any_slot"`
		ClassWeapon float64 `json:"class_weapon"`
	} `json:"normal_table"`
}

func tiers(ss []string) []Tier {
	var out []Tier
	for _, s := range ss {
		out = append(out, Tier(s))
	}
	return out
}

func grades(ss []string) []build.Grade {
	var out []build.Grade
	for _, s := range ss {
		out = append(out, build.Grade(s))
	}
	return out
}

func slotIDs(ss []string) []build.SlotID {
	var out []build.SlotID
	for _, s := range ss {
		out = append(out, build.SlotID(s))
	}
	return out
}

// extendParams fills the grade, template and replacement pools (P0-A10).
func extendParams(t testing.TB, p *Params) {
	t.Helper()
	var f poolsFile
	loadJSON(t, "testdata/pools.json", &f)
	p.Grades = grades(f.Grades)
	p.PoolTotal = f.PoolTotal
	for _, q := range f.QualityPools {
		p.QualityPools = append(p.QualityPools, QualityPool{ID: q.ID, Weights: q.Weights})
	}
	for _, r := range f.PoolSelect {
		p.PoolSelect = append(p.PoolSelect, PoolRule{CaveTier: r.Cave, Tier: Tier(r.Tier), Pool: r.Pool})
	}
	p.TopGrades = grades(f.TopGrades)
	p.TopGradeTiers = tiers(f.TopGradeTiers)
	l := f.Luck
	p.Luck = LuckRule{PerPoint: num.BPS(l.PerPointBPS), Cap: num.BPS(l.CapBPS), MaxLuck: l.MaxLuck, Boosted: build.Grade(l.Boosted), Donor: build.Grade(l.Donor), Tiers: tiers(l.Tiers)}
	p.LevelsPerNode = f.LevelsPerNode
	p.LevelWeights = f.LevelWeights
	for _, s := range f.Slots {
		p.Slots = append(p.Slots, SlotWeight{Slot: build.SlotID(s.Slot), Weight: s.Weight})
	}
	p.WeaponSlot = build.SlotID(f.WeaponSlot)
	for _, c := range f.Classes {
		p.Classes = append(p.Classes, build.ClassID(c))
	}
	for _, x := range f.Templates {
		p.Templates = append(p.Templates, TemplateDef{ID: build.TemplateID(x.ID), Realm: build.RealmID(x.Realm), Slot: build.SlotID(x.Slot), Class: build.ClassID(x.Class)})
	}
	r := f.Replace
	p.Replace = ReplaceRule{SetChance: num.BPS(r.SetChanceBPS), UniqueChance: num.BPS(r.UniqueChanceBPS), SetLevelMin: r.SetLevelMin, UniqueLevelMin: r.UniqueLevelMin, MinGrade: build.Grade(r.MinGrade), Tiers: tiers(r.Tiers)}
	for _, s := range f.Sets {
		p.Sets = append(p.Sets, SetDef{ID: build.SetID(s.ID), Class: build.ClassID(s.Class), Slots: slotIDs(s.Slots)})
	}
	for _, u := range f.Uniques {
		p.Uniques = append(p.Uniques, UniqueDef{ID: build.UniqueID(u.ID), Slot: build.SlotID(u.Slot), Class: build.ClassID(u.Class)})
	}
	for _, s := range f.SetSources {
		src := SetSource{Source: s.Source}
		for _, id := range s.Sets {
			src.Sets = append(src.Sets, build.SetID(id))
		}
		p.SetSources = append(p.SetSources, src)
	}
	for _, s := range f.UniqueSources {
		src := UniqueSource{Source: s.Source}
		for _, id := range s.Uniques {
			src.Uniques = append(src.Uniques, build.UniqueID(id))
		}
		p.UniqueSources = append(p.UniqueSources, src)
	}
	extendSouls(t, p)
}

func testPools(t testing.TB) (Params, poolsFile) {
	t.Helper()
	p, _ := testParams(t)
	var f poolsFile
	loadJSON(t, "testdata/pools.json", &f)
	return p, f
}
