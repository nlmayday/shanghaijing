package formal

import (
	"slices"
	"testing"
)

// Zone telegraph keys come from default-fx.ts TELEGRAPH_ZONES, separate from
// the SHAPES list; a missing zones list contributes no keys.
func TestTelegraphKeysReadShapesAndZones(t *testing.T) {
	src := `const SHAPES: readonly FxTelegraphShape[] = ["circle", "sector"];
const TELEGRAPH_ZONES: readonly TelegraphZone[] = ["poison", "fire", "heal"];`
	got, err := telegraphKeys(src)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"fx_telegraph_circle", "fx_telegraph_sector",
		"fx_telegraph_zone_poison", "fx_telegraph_zone_fire", "fx_telegraph_zone_heal"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestTelegraphKeysWithoutZonesList(t *testing.T) {
	got, err := telegraphKeys(`const SHAPES: readonly FxTelegraphShape[] = ["line"];`)
	if err != nil || !slices.Equal(got, []string{"fx_telegraph_line"}) {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := telegraphKeys(`nothing`); err == nil {
		t.Fatal("missing SHAPES list must fail")
	}
}
