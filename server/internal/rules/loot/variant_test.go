package loot

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// variantParams models set/sources as configured (06_data/04 §6.5): the
// raid boss T03 has one monster row and two source rows, the instance
// version listed first, the field-event version holding UNI-SWORD-SOUL.
func variantParams(t *testing.T) Params {
	t.Helper()
	p, _ := testParams(t)
	var sets []SetSource
	for _, s := range p.SetSources {
		if s.Source != "T03" && s.Source != "T03-FIELD" {
			sets = append(sets, s)
		}
	}
	trio := []build.SetID{"SET-QM", "SET-BC", "SET-TR"}
	p.SetSources = append(sets,
		SetSource{Source: "T03", Variant: VariantInstance, Sets: trio},
		SetSource{Source: "T03", Variant: VariantFieldEvent, Sets: trio})
	var uniq []UniqueSource
	for _, s := range p.UniqueSources {
		if s.Source != "T03" && s.Source != "T03-FIELD" {
			uniq = append(uniq, s)
		}
	}
	p.UniqueSources = append(uniq,
		UniqueSource{Source: "T03", Variant: VariantInstance, Uniques: []build.UniqueID{"UNI-SWORD-VOID"}},
		UniqueSource{Source: "T03", Variant: VariantFieldEvent, Uniques: []build.UniqueID{"UNI-SWORD-SOUL", "UNI-SWORD-VOID"}})
	var mons []MonsterDef
	for _, m := range p.Monsters {
		if m.ID != "T03-FIELD" {
			mons = append(mons, m)
		}
	}
	p.Monsters = mons
	return p
}

// ISS-116, 21 §7: the death's FieldEvent picks the source row, so the
// field-event version can yield its own unique and the instance cannot.
func TestSourceVariantByFieldEvent(t *testing.T) {
	p := variantParams(t)
	pick0 := script(0, 0, 0, miss, 0, 0, 0, 9000) // sword weapon, unique roll hits, first candidate
	field := elite("T03", 19)
	field.FieldEvent = true
	if r := resolve(t, p, field, pick0).Equipment[0]; r.UniqueID != "UNI-SWORD-SOUL" {
		t.Fatalf("field-event version: %+v, want UNI-SWORD-SOUL", r)
	}
	inst := elite("T03", 19)
	for pick := range uint64(2) {
		if r := resolve(t, p, inst, script(0, 0, 0, miss, 0, 0, pick, 9000)).Equipment[0]; r.UniqueID != "UNI-SWORD-VOID" {
			t.Fatalf("instance version pick %d: %+v, want UNI-SWORD-VOID", pick, r)
		}
	}
}

// ISS-116, CFG-CHK-003: reachability enumerates both versions of a monster
// whose source rows carry variants.
func TestEnumerateSourcesBothVariants(t *testing.T) {
	p := variantParams(t)
	var soul, fieldOrigin bool
	for _, r := range routes(t, p) {
		if r.UniqueID != "UNI-SWORD-SOUL" {
			continue
		}
		soul = true
		for _, o := range r.Origins {
			if o.Monster == "T03" && o.FieldEvent {
				fieldOrigin = true
			}
		}
	}
	if !soul || !fieldOrigin {
		t.Fatalf("UNI-SWORD-SOUL reachable %v, from T03 field event %v", soul, fieldOrigin)
	}
}

// DEC-2026-085 (ISS-116): every matching source row counts, so a unique
// listed only on a monster's second row is reachable.
func TestUniqueOnSecondSourceRowReachable(t *testing.T) {
	p, _ := testParams(t)
	p.UniqueSources = append(append([]UniqueSource(nil), p.UniqueSources...),
		UniqueSource{Source: "M508", Uniques: []build.UniqueID{"UNI-JADE-HEART"}})
	found := false
	for _, r := range routes(t, p) {
		if r.UniqueID != "UNI-JADE-HEART" {
			continue
		}
		for _, o := range r.Origins {
			found = found || o.Monster == "M508"
		}
	}
	if !found {
		t.Fatal("UNI-JADE-HEART from M508's second source row unreachable")
	}
}
