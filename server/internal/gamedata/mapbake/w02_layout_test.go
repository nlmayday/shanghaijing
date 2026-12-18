package mapbake

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// W02 黑水泽正式摆位（总指挥 2026-12-18 审过 v1.1）：深泽减速区随烘焙带出（ISS-224③），
// 吊脚木棚、摊棚、火盆与玄蛇碑烘焙成 prop:* 实体阻挡，栈桥、断堤、芦荡带等不挡路；
// 实体件离出生点、复活点与落点圆心至少 2.5 米，离 NPC 站位至少 1.5 米；旧的 deco_* 标记全部改成 props。

const (
	w02SolidSpawnGapM = 2.5
	w02SolidNPCGapM   = 1.5
)

func TestW02BakesDeepMarshSlowZones(t *testing.T) {
	src := readFile(t, filepath.Join(mapsRoot, "w02", "map.yaml"))
	res, err := Bake(src, formalRules(t))
	if err != nil {
		t.Fatal(err)
	}
	var b struct {
		Navmesh   int64 `json:"navmesh_version"`
		SlowZones []struct {
			ID       string `json:"id"`
			HazardID string `json:"hazard_id"`
		} `json:"slow_zones"`
	}
	if err := json.Unmarshal(res.Bake, &b); err != nil {
		t.Fatal(err)
	}
	if b.Navmesh != 2 {
		t.Errorf("navmesh_version %d, want 2", b.Navmesh)
	}
	got := map[string]string{}
	for _, z := range b.SlowZones {
		got[z.ID] = z.HazardID
	}
	for _, id := range []string{"dz_bs_1", "dz_bs_2", "dz_bs_3"} {
		if got[id] != "hz_bs_deep_marsh" {
			t.Errorf("slow zone %s hazard %q, want hz_bs_deep_marsh", id, got[id])
		}
	}
	if len(b.SlowZones) != 3 {
		t.Errorf("%d slow zones, want 3", len(b.SlowZones))
	}
}

func TestW02SolidPropsBlockAndKeepClear(t *testing.T) {
	m := mustParse(t, string(readFile(t, filepath.Join(mapsRoot, "w02", "map.yaml"))))
	for _, mk := range m.Markers {
		if strings.HasPrefix(mk.ID, "deco_") {
			t.Errorf("marker %s: decorations are props now", mk.ID)
		}
	}
	if err := addPropBlockers(m, repoFootprints(t)); err != nil {
		t.Fatal(err)
	}
	solid := map[string][]Pt{}
	for _, b := range m.Blockers {
		if strings.HasPrefix(b.ID, propBlockerPrefix) {
			solid[strings.TrimPrefix(b.ID, propBlockerPrefix)] = b.Polygon
		}
	}
	for _, id := range []string{"bs_shed_cang", "bs_shed_forge", "bs_stall_yao", "bs_brazier_1", "bs_brazier_2", "lm_bs_xuanshebei"} {
		if _, ok := solid[id]; !ok {
			t.Errorf("%s does not block", id)
		}
	}
	for id := range solid {
		for _, open := range []string{"bs_pier", "bs_levee", "bs_reedbank", "bs_fence", "bs_gate", "bs_respawn_seal", "bs_reed", "bs_sluice"} {
			if strings.HasPrefix(id, open) {
				t.Errorf("%s blocks; it is open ground", id)
			}
		}
	}
	type pt struct {
		id  string
		c   Pt
		gap float64
	}
	var keep []pt
	for _, s := range append(append([]Spot(nil), m.SpawnPoints...), m.RespawnPoints...) {
		keep = append(keep, pt{s.ID, s.Circle.C, w02SolidSpawnGapM})
	}
	for _, mk := range m.Markers {
		if mk.Type == "NPC" && mk.Enabled {
			keep = append(keep, pt{mk.ID, mk.Circle.C, w02SolidNPCGapM})
		}
	}
	for id, poly := range solid {
		pm := metrePoly(poly)
		for _, k := range keep {
			if polyNear(pm, [2]float64{metres(k.c.X), metres(k.c.Y)}, k.gap) {
				t.Errorf("solid prop %s within %.1f m of %s", id, k.gap, k.id)
			}
		}
	}
}
