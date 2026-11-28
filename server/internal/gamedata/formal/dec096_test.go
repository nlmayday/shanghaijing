package formal

import (
	"slices"
	"testing"
)

// DEC-2026-096 (ISS-124): ruler_loadout carries the affix tier of each AFFIX
// row (23 §6: G1=1, G2=2, G3=3) and the passive of every standard soul
// (08 §8): picked by the build's role from the passives the species may roll.

var rulerAffixTier = map[string]int64{"G1": 1, "G2": 2, "G3": 3}

func TestDEC096RulerAffixTier(t *testing.T) {
	for _, r := range rulerRows(t, "AFFIX") {
		band := str(r["band_id"])
		want, ok := rulerAffixTier[band]
		if !ok {
			t.Errorf("%s: unknown band %s", str(r["id"]), band)
			continue
		}
		if r["affix_tier"] == nil {
			t.Errorf("%s: no affix_tier, want %d (23 §6, DEC-2026-096)", str(r["id"]), want)
			continue
		}
		if got := ival(t, r["affix_tier"]); got != want {
			t.Errorf("%s: affix_tier = %d, want %d", str(r["id"]), got, want)
		}
	}
}

// rolePassives are the passives a role prefers, in order; a soul whose species
// may roll none of them takes a pinned nearest one (rolePassiveFallback).
var rolePassives = map[string][]string{
	"DPS":     {"SOUL_ATK"},
	"TANK":    {"SOUL_HP", "SOUL_DEF"},
	"HEAL":    {"SOUL_HEAL"},
	"CONTROL": {"SOUL_TENACITY"},
}

// rolePassiveFallback pins the souls with no role passive in the species pool:
// manual|soul index (0 natal, 1 second active, 2 passive slot).
var rolePassiveFallback = map[string]string{"bcd_du|2": "SOUL_MP", "wly_feng|1": "SOUL_MP"}

func TestDEC096SoulPassives(t *testing.T) {
	allowed := map[string][]string{}
	for _, p := range list(table(t, "soul/soul_quality_rules")[0]["passive_affixes"]) {
		p := obj(p)
		allowed[str(p["passive_id"])] = strs(p["allowed_species_ids"])
	}
	type plan struct {
		role    string
		species []string
	}
	plans := map[string]plan{}
	for _, b := range table(t, "combat/builds/build_recommendation") {
		sp := obj(b["soul_plan"])
		plans[str(b["manual_id"])] = plan{str(b["role_id"]),
			[]string{strs(sp["natal_species_ids"])[0], str(sp["second_active_species_id"]), str(sp["third_passive_species_id"])}}
	}
	for _, r := range rulerRows(t, "SOUL") {
		id := str(r["id"])
		souls := 1 + len(strs(r["build_slot_quality_ids"]))
		seen := map[string]bool{}
		for _, e := range list(r["passives"]) {
			e := obj(e)
			m := str(e["manual_id"])
			seen[m] = true
			pl, ok := plans[m]
			if !ok {
				t.Errorf("%s: unknown manual %s", id, m)
				continue
			}
			ids := strs(e["slot_passives"])
			if len(ids) != souls {
				t.Errorf("%s %s: %d slot_passives, want %d (one per soul)", id, m, len(ids), souls)
				continue
			}
			for i, p := range ids {
				if !slices.Contains(allowed[p], pl.species[i]) {
					t.Errorf("%s %s soul %d (%s): %s is not in its species pool (08 §8)", id, m, i, pl.species[i], p)
					continue
				}
				want := rolePassives[pl.role]
				if fb, ok := rolePassiveFallback[m+"|"+string(rune('0'+i))]; ok {
					want = []string{fb}
				} else {
					for _, w := range want {
						if slices.Contains(allowed[w], pl.species[i]) {
							want = []string{w}
							break
						}
					}
				}
				if !slices.Contains(want, p) {
					t.Errorf("%s %s soul %d (%s, role %s): passive %s, want one of %v", id, m, i, pl.species[i], pl.role, p, want)
				}
			}
		}
		for m := range plans {
			if !seen[m] {
				t.Errorf("%s: no passives for manual %s", id, m)
			}
		}
	}
}
