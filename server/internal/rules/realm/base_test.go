package realm

import (
	"reflect"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
)

// CharacterSources is the bare body plus the three base stats every
// character carries; the world provider and the simulator both call it, so
// the two cannot drift apart again (P1-A08 合同变更③).
func TestCharacterSourcesAreBareBodyPlusBase(t *testing.T) {
	p := loadParams(t)
	base := BaseStats{CritRate: 500, CritMult: 15000, MPRegen: 150}
	got, err := CharacterSources(p, 1, "sword", base)
	if err != nil {
		t.Fatal(err)
	}
	bare, err := NakedSources(p, 1, "sword")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(bare)+3 {
		t.Fatalf("%d sources, want %d", len(got), len(bare)+3)
	}
	for i := range bare {
		if !reflect.DeepEqual(got[i], bare[i]) {
			t.Errorf("source %d = %+v, want %+v", i, got[i], bare[i])
		}
	}
	want := []attr.Source{
		{ID: "base.crit", Stat: attr.StatCritChance, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: 500},
		{ID: "base.crit_mult", Stat: attr.StatCritMult, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: 15000},
		{ID: "base.mp_regen", Stat: attr.StatMPRegen, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: 150},
	}
	for i, w := range want {
		if g := got[len(bare)+i]; !reflect.DeepEqual(g, w) {
			t.Errorf("base source %d = %+v, want %+v", i, g, w)
		}
	}
	if _, err := CharacterSources(p, 1, "nope", base); err == nil {
		t.Error("unknown class accepted")
	}
}
