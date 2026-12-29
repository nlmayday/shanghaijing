package formal

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/check"
)

// DEC-2026-153②: CFG-CHK-011 checks fx_ keys against data/schema/_common/
// fx_keys.yaml. That list must equal what the client registers: the school
// loaders under web/src/world/fx/content, the telegraph entries default-fx.ts
// draws, the default impact key in fx-config.json, and the ground-area styles
// in render-config.json groundAreas.byCue.

var (
	loaderKeyRE    = regexp.MustCompile(`(?m)^\s+(fx_[a-z0-9_]+):\s*load\(`)
	telegraphSetRE = regexp.MustCompile(`SHAPES: readonly FxTelegraphShape\[\] = \[([^\]]*)\]`)
	// Zone types (poison, fire, heal) are a separate list: fx_telegraph_zone_<type>.
	telegraphZoneRE = regexp.MustCompile(`TELEGRAPH_ZONES: readonly TelegraphZone\[\] = \[([^\]]*)\]`)
	quotedRE        = regexp.MustCompile(`"([a-z]+)"`)
)

// telegraphKeys reads the telegraph keys default-fx.ts draws: one per shape,
// plus one per zone type when the TELEGRAPH_ZONES list exists.
func telegraphKeys(src string) ([]string, error) {
	m := telegraphSetRE.FindStringSubmatch(src)
	if m == nil {
		return nil, errors.New("default-fx.ts: telegraph SHAPES list not found")
	}
	var keys []string
	for _, s := range quotedRE.FindAllStringSubmatch(m[1], -1) {
		keys = append(keys, "fx_telegraph_"+s[1])
	}
	if z := telegraphZoneRE.FindStringSubmatch(src); z != nil {
		for _, s := range quotedRE.FindAllStringSubmatch(z[1], -1) {
			keys = append(keys, "fx_telegraph_zone_"+s[1])
		}
	}
	return keys, nil
}

func clientFxKeys(t *testing.T) []string {
	t.Helper()
	fxDir := filepath.Join("..", "..", "..", "..", "web", "src", "world", "fx")
	var keys []string
	indexes, err := filepath.Glob(filepath.Join(fxDir, "content", "*", "index.ts"))
	if err != nil || len(indexes) == 0 {
		t.Fatalf("no school registries under %s: %v", fxDir, err)
	}
	for _, p := range indexes {
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range loaderKeyRE.FindAllStringSubmatch(string(src), -1) {
			keys = append(keys, m[1])
		}
	}
	src, err := os.ReadFile(filepath.Join(fxDir, "default-fx.ts"))
	if err != nil {
		t.Fatal(err)
	}
	tk, err := telegraphKeys(string(src))
	if err != nil {
		t.Fatal(err)
	}
	keys = append(keys, tk...)
	raw, err := os.ReadFile(filepath.Join(fxDir, "fx-config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		DefaultImpactKey string `json:"defaultImpactKey"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil || cfg.DefaultImpactKey == "" {
		t.Fatalf("fx-config.json defaultImpactKey: %v", err)
	}
	keys = append(keys, cfg.DefaultImpactKey)
	keys = append(keys, groundAreaCueKeys(t, fxDir)...)
	slices.Sort(keys)
	return slices.Compact(keys)
}

// groundAreaCueKeys are the cue keys the client styles ground areas by
// (render-config.json groundAreas.byCue, e.g. fx_zone_poison_field).
func groundAreaCueKeys(t *testing.T, fxDir string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(fxDir, "..", "render-config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rc struct {
		GroundAreas struct {
			ByCue map[string]json.RawMessage `json:"byCue"`
		} `json:"groundAreas"`
	}
	if err := json.Unmarshal(raw, &rc); err != nil {
		t.Fatalf("render-config.json groundAreas.byCue: %v", err)
	}
	keys := make([]string, 0, len(rc.GroundAreas.ByCue))
	for k := range rc.GroundAreas.ByCue {
		keys = append(keys, k)
	}
	return keys
}

func TestFxKeysMatchClientRegistry(t *testing.T) {
	reg, err := check.LoadFxRegistry(filepath.Join("..", "..", "..", "..", "data", "schema", check.FxKeysFile))
	if err != nil {
		t.Fatal(err)
	}
	var have []string
	for k := range reg {
		have = append(have, k)
	}
	slices.Sort(have)
	want := clientFxKeys(t)
	if !slices.Equal(have, want) {
		t.Errorf("fx_keys.yaml differs from the client registry\n  yaml:   %v\n  client: %v", have, want)
	}
}
