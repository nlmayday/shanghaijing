package mapbake

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
)

// W03 赤炎山白盒（03_content/10§3.3，总指挥 2026-12-25 审过 v1）：用正式距离规则烘焙；录有白盒表的对象，
// 三个普通带各 18 个固定点（§5.1）；营地 NPC 一律朝 225；出生、复活与落点在赤炎关安全区内；
// 营地铸棚、摊棚、货箱、帐篷、火盆与夔骨台烘焙成 prop:* 实体阻挡，离出生点、复活点与落点圆心至少 2.5 米，
// 离 NPC 站位至少 1.5 米；熔岩桥、矿脉、洞天入口、城门、复活地印不挡路。
// 熔隙在服务端伤害区接上前只铺冷凝熔壳（总指挥 2026-12-25 Q1）：地表里没有 rift。

const (
	w03SolidSpawnGapM = 2.5
	w03SolidNPCGapM   = 1.5
)

func w03Source(t *testing.T) *Map {
	t.Helper()
	return mustParse(t, string(readFile(t, filepath.Join(mapsRoot, "w03", "map.yaml"))))
}

func TestW03BakesWithDistanceRules(t *testing.T) {
	b := bakeRepoMap(t, "w03")
	if b.MapID != "w03" || b.Navmesh != 1 {
		t.Errorf("w03: map_id %q navmesh %d, want w03 / 1", b.MapID, b.Navmesh)
	}
	if b.SizeMM.X != 220_000 || b.SizeMM.Y != 220_000 {
		t.Errorf("w03: size %+v, want 220 m square", b.SizeMM)
	}
	t.Logf("w03 content_hash %s", b.ContentHash)
}

func TestW03HasTheWhiteBoxObjects(t *testing.T) {
	b := bakeRepoMap(t, "w03")
	hasIDs(t, "w03", b, "safe_cy", "spawn_cy", "cy_arr_city", "respawn_cy",
		"blk_cy_1", "blk_cy_2", "blk_cy_3", "blk_cy_4",
		"loop_cy_pass", "loop_cy_mine", "loop_cy_furnace", "rare_cy_m306", "sp_cy_a", "sp_cy_b", "sp_cy_c",
		"el_cy_1", "el_cy_2", "boss_cy", "cave_cy_rift", "cave_cy_kuilei", "gate_cy_city", "gate_cy_sj",
		"ex_cy_1", "ex_cy_2", "ex_cy_3", "dj_cy", "lm_cy_kuigutai", "lm_cy_chijing", "lm_cy_huoyachao",
		"lm_cy_rongyanqiao", "lm_cy_jiuzhulu", "lm_cy_dujietai", "lm_cy_waystone", "vp_cy", "np_cy_1", "np_cy_2",
		"npc_cy_01_stand", "npc_cy_02_stand", "npc_cy_05_stand", "npc_cy_06_stand", "npc_cy_07_stand",
		"npc_kl_02_cy_stand", "npc_cx_01_stand")
	bands := map[string]int{}
	for _, c := range b.SpawnCircles {
		if c.R == 1000 && len(c.ID) > 8 {
			bands[c.ID[:7]]++
		}
	}
	for _, band := range []string{"sp_cy_a", "sp_cy_b", "sp_cy_c"} {
		if bands[band] != 18 {
			t.Errorf("%s has %d fixed points, want 18", band, bands[band])
		}
	}
	on := map[string]bool{}
	for _, m := range b.Markers {
		on[m.ID] = m.Enabled
	}
	if !on["gate_cy_city"] || on["gate_cy_sj"] {
		t.Errorf("gate_cy_city enabled %v (want true), gate_cy_sj enabled %v (want false: W04 not built)", on["gate_cy_city"], on["gate_cy_sj"])
	}
	if on["lm_cy_chijing"] {
		t.Error("lm_cy_chijing sits on the SP-CY-B band centre; it stays disabled (ISSUES)")
	}
}

func TestW03CampNPCsFace225(t *testing.T) {
	n := 0
	for _, mk := range w03Source(t).Markers {
		if mk.Type != "NPC" {
			continue
		}
		n++
		if mk.FacingDeg == nil || *mk.FacingDeg != 225 {
			t.Errorf("%s facing %v, want 225", mk.ID, mk.FacingDeg)
		}
	}
	if n == 0 {
		t.Fatal("no NPC stands on w03")
	}
}

func TestW03CampPointsInTheSafeZone(t *testing.T) {
	m := w03Source(t)
	var safe *Circle
	for _, z := range m.SafeZones {
		if z.ID == "safe_cy" {
			safe = z.Shape.Circle
		}
	}
	if safe == nil {
		t.Fatal("safe_cy is not a circle")
	}
	in := func(c Pt) bool {
		dx, dy := float64(c.X-safe.C.X), float64(c.Y-safe.C.Y)
		return math.Hypot(dx, dy) <= float64(safe.R)
	}
	for _, s := range append(append([]Spot(nil), m.SpawnPoints...), m.RespawnPoints...) {
		if !in(s.Circle.C) {
			t.Errorf("%s at %v outside safe_cy", s.ID, s.Circle.C)
		}
	}
	for _, mk := range m.Markers {
		if mk.Type == "NPC" && mk.Enabled && !in(mk.Circle.C) {
			t.Errorf("camp NPC %s at %v outside safe_cy", mk.ID, mk.Circle.C)
		}
	}
	// The city arrival lands outside the gate circle it pairs with.
	var gate, arr Circle
	for _, mk := range m.Markers {
		if mk.ID == "gate_cy_city" {
			gate = mk.Circle
		}
	}
	for _, s := range m.SpawnPoints {
		if s.ID == "cy_arr_city" {
			arr = s.Circle
		}
	}
	if math.Hypot(float64(arr.C.X-gate.C.X), float64(arr.C.Y-gate.C.Y)) <= float64(gate.R+arr.R) {
		t.Errorf("cy_arr_city %v inside gate_cy_city %v", arr, gate)
	}
}

func TestW03FissuresAreNotLavaYet(t *testing.T) {
	m := w03Source(t)
	if m.Ground == nil || m.Ground.Default != "ash" {
		t.Fatalf("w03 ground default %+v, want ash", m.Ground)
	}
	for _, a := range m.Ground.Areas {
		if a.Material == "rift" {
			t.Error("rift painted before the damage zone exists (总指挥 2026-12-25 Q1)")
		}
	}
	for _, p := range m.Ground.Paths {
		if p.Material == "rift" || p.Material == "magma" {
			t.Errorf("path painted %s", p.Material)
		}
	}
}

func TestW03SolidPropsBlockAndKeepClear(t *testing.T) {
	m := w03Source(t)
	if err := addPropBlockers(m, repoFootprints(t)); err != nil {
		t.Fatal(err)
	}
	solid := map[string][]Pt{}
	for _, b := range m.Blockers {
		if strings.HasPrefix(b.ID, propBlockerPrefix) {
			solid[strings.TrimPrefix(b.ID, propBlockerPrefix)] = b.Polygon
		}
	}
	for _, id := range []string{"cy_shed_forge", "cy_stall_han", "cy_supplies_chi", "cy_tent_ye", "cy_brazier_1", "cy_brazier_2", "lm_cy_kuigutai"} {
		if _, ok := solid[id]; !ok {
			t.Errorf("%s does not block", id)
		}
	}
	for id := range solid {
		for _, open := range []string{"cy_lavabridge", "cy_crystalvein", "cy_cave", "cy_gate", "cy_respawn_seal", "lm_cy_huoyachao", "lm_cy_jiuzhulu", "lm_cy_dujietai", "lm_cy_waystone"} {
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
		keep = append(keep, pt{s.ID, s.Circle.C, w03SolidSpawnGapM})
	}
	for _, mk := range m.Markers {
		if mk.Type == "NPC" && mk.Enabled {
			keep = append(keep, pt{mk.ID, mk.Circle.C, w03SolidNPCGapM})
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

// §7 第 9 条：出生、复活、落点与启用的出口从营地出生点可达。
func TestW03PointsAndGatesReachable(t *testing.T) {
	b := bakeRepoMap(t, "w03")
	g := newWalkGrid(b)
	pts := append(append([]bakedCircle(nil), b.SpawnPoints...), b.RespawnPoints...)
	for _, m := range b.Markers {
		if (m.Type == "GATE" || m.Type == "NPC") && m.Enabled {
			pts = append(pts, m)
		}
	}
	from := b.SpawnPoints[0]
	d := g.distances(from.X, from.Y)
	for _, p := range pts {
		if g.at(d, p.X, p.Y) == math.MaxInt64 {
			t.Errorf("w03: %s cannot be reached from %s", p.ID, from.ID)
		}
	}
}

// 山海城西南门 gate_sh_cy 通赤炎山（§2.1）：启用；落点 town_arr_cy 在出口圈外、全图安全区内。
func TestTown01ChiyanGateOpens(t *testing.T) {
	b := bakeRepoMap(t, "town01")
	var gate, arr *bakedCircle
	for i := range b.Markers {
		if b.Markers[i].ID == "gate_sh_cy" {
			gate = &b.Markers[i]
		}
	}
	for i := range b.SpawnPoints {
		if b.SpawnPoints[i].ID == "town_arr_cy" {
			arr = &b.SpawnPoints[i]
		}
	}
	if gate == nil || !gate.Enabled {
		t.Fatalf("gate_sh_cy %+v, want an enabled gate", gate)
	}
	if arr == nil {
		t.Fatal("town01 has no town_arr_cy")
	}
	if math.Hypot(float64(arr.X-gate.X), float64(arr.Y-gate.Y)) <= float64(gate.R+arr.R) {
		t.Errorf("town_arr_cy %+v inside gate_sh_cy %+v", arr, gate)
	}
}
