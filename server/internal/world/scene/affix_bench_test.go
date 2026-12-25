package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/affix"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// The AI phase's affix tick (P2-A10) on a crowded map: 200 monsters, 20
// of them with the symbiosis affix. Once the bonuses settled it
// allocates nothing.
func BenchmarkAffixAuraTick200(b *testing.B) {
	r := newCastRigOn(b, flat{}, cast.Config{}, scene.Config{})
	set, err := affix.SetFrom([]map[string]any{{"affix_id": "symbiosis", "extra_loot_rolls": int64(0), "modifiers": []any{
		map[string]any{"kind": "SAME_AFFIX_AURA", "stat_id": "DAMAGE_REDUCTION", "radius_m": int64(10), "per_unit_bps": int64(1000),
			"cap_bps": int64(2000)}}}})
	if err != nil {
		b.Fatal(err)
	}
	sym, _ := set.Get("symbiosis")
	for i := range 200 {
		m, err := r.sc.Entities().Add(entity.Entity{Kind: entity.Monster, Template: "M101", Alive: true})
		if err != nil {
			b.Fatal(err)
		}
		m.Move.Place(geom.Pt{X: start + int64(i%20)*3000, Y: start + int64(i/20)*3000})
		if i%10 == 0 {
			m.Mob.Affix = sym
		}
	}
	r.sc.AffixAurasForBench()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		r.sc.AffixAurasForBench()
	}
}
