package mapbake

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
)

// P1-D03: the Qingqiu outskirts white-box map w01 bakes with the distance
// rules on, holds the objects the white-box sheet names (03_content/10§3.1)
// and satisfies the walking-time limits of 02_requirements/09§3.1.

var w01Dir = filepath.Join("..", "..", "..", "..", "data", "maps", "w01")

// walkLimits are the walking-time limits of 02_requirements/09§3.1 and the
// walking speed they are measured at, all read from configuration.
type walkLimits struct {
	campToPoolMS, poolToExtractMS, speedMMPerS int64
}

func paramInt(t *testing.T, snap *gamedata.Snapshot, set, key string) int64 {
	t.Helper()
	ps, ok := snap.ParamSet(set)
	if !ok {
		t.Fatalf("parameter set %s missing", set)
	}
	p, ok := ps.Params[key]
	if !ok {
		t.Fatalf("%s: parameter %s missing", set, key)
	}
	v, ok := p.Value.(int64)
	if !ok || v <= 0 {
		t.Fatalf("%s: parameter %s = %v, want a positive integer", set, key, p.Value)
	}
	return v
}

// repoSnap caches the repository configuration snapshot (read only).
var repoSnap struct {
	once sync.Once
	snap *gamedata.Snapshot
	err  error
}

func repoSnapshot(t testing.TB) *gamedata.Snapshot {
	t.Helper()
	repoSnap.once.Do(func() {
		reg, err := schema.Load(repoSchema)
		if err != nil {
			repoSnap.err = err
			return
		}
		repoSnap.snap, repoSnap.err = (&gamedata.Loader{Schemas: reg}).Load(repoConfig)
	})
	if repoSnap.err != nil {
		t.Fatal(repoSnap.err)
	}
	return repoSnap.snap
}

func readWalkLimits(t *testing.T, snap *gamedata.Snapshot) walkLimits {
	t.Helper()
	return walkLimits{
		campToPoolMS:    paramInt(t, snap, RulesParamSet, "map_rules.camp_to_pool_walk_max_ms"),
		poolToExtractMS: paramInt(t, snap, RulesParamSet, "map_rules.pool_to_extraction_walk_max_ms"),
		speedMMPerS:     paramInt(t, snap, "CLASS-BASE-STATS-V1", "base_move_speed_mm_s"),
	}
}

type bakedCircle struct {
	ID      string `json:"id"`
	X       int64  `json:"x_mm"`
	Y       int64  `json:"y_mm"`
	R       int64  `json:"radius_mm"`
	Enabled bool   `json:"enabled"`
	Type    string `json:"marker_type"`
	NameKey string `json:"name_key"`
	ArtID   string `json:"art_id"`
}

type bakedID struct {
	ID string `json:"id"`
}

type baked struct {
	MapID   string `json:"map_id"`
	Navmesh int64  `json:"navmesh_version"`
	SizeMM  struct {
		X int64 `json:"x_mm"`
		Y int64 `json:"y_mm"`
	} `json:"size_mm"`
	Grid struct {
		CellMM   int64    `json:"cell_mm"`
		Cols     int      `json:"cols"`
		Rows     int      `json:"rows"`
		Walkable []string `json:"walkable"`
	} `json:"grid"`
	Zoom          float64           `json:"camera_zoom"`
	Blockers      []bakedID         `json:"blockers"`
	SafeZones     []bakedID         `json:"safe_zones"`
	SpawnPoints   []bakedCircle     `json:"spawn_points"`
	RespawnPoints []bakedCircle     `json:"respawn_points"`
	SpawnCircles  []bakedCircle     `json:"spawn_circles"`
	Markers       []bakedCircle     `json:"markers"`
	Routes        []bakedID         `json:"routes"`
	Props         []json.RawMessage `json:"props"`
	ContentHash   string            `json:"content_hash"`
}

// bakeW01 is the shared w01 bake (bakeRepoMap).
func bakeW01(t *testing.T) baked {
	t.Helper()
	return bakeRepoMap(t, "w01")
}

func TestW01BakesWithDistanceRules(t *testing.T) {
	b := bakeW01(t)
	if b.MapID != "w01" || b.Navmesh != 3 { // layout v2 geometry (DEC-173), prop blockers (P2-D18)
		t.Fatalf("map_id %q navmesh %d", b.MapID, b.Navmesh)
	}
	if b.SizeMM.X != 220000 || b.SizeMM.Y != 220000 || b.Grid.Cols != 440 || b.Grid.Rows != 440 {
		t.Fatalf("size %+v grid %dx%d, want 220 m square on a 440x440 grid", b.SizeMM, b.Grid.Cols, b.Grid.Rows)
	}
	if b.Zoom != 1 {
		t.Fatalf("camera_zoom %v, want 1 (no big arena in the white box)", b.Zoom)
	}
	t.Logf("w01 content_hash %s", b.ContentHash)
}

// DEC-2026-131②: the Qingqiu respawn point carries a name key, and the client
// text table has it.
func TestW01RespawnPointNameKey(t *testing.T) {
	b := bakeW01(t)
	var key string
	for _, p := range b.RespawnPoints {
		if p.ID == "respawn_qh" {
			key = p.NameKey
		}
	}
	if key == "" {
		t.Fatal("respawn_qh has no name_key in the bake")
	}
	text := clientCopy(t)
	if !bytes.Contains(text, []byte(`"`+key+`":`)) {
		t.Errorf("client copy tables have no text for %s", key)
	}
}

// DEC-2026-149: w01 records a ground layer: stone under the camp, a 3 m dirt
// track along the main loop routes, grass elsewhere, no water.
func TestW01HasGroundLayer(t *testing.T) {
	var p groundProduct
	if err := json.Unmarshal(bakeRepoMapJSON(t, "w01"), &p); err != nil {
		t.Fatal(err)
	}
	if p.Ground == nil || p.Ground.Default != "grass" {
		t.Fatalf("w01 ground %+v, want default grass", p.Ground)
	}
	stone := 0
	for _, a := range p.Ground.Areas {
		switch a.Material {
		case "stone":
			stone++
		default:
			t.Errorf("unexpected area material %s", a.Material)
		}
	}
	if stone == 0 {
		t.Error("w01 has no stone area for the camp")
	}
	if len(p.Ground.Paths) != 3 {
		t.Fatalf("%d ground paths, want one per main loop route (3)", len(p.Ground.Paths))
	}
	for _, pa := range p.Ground.Paths {
		if pa.Material != "dirt" || pa.Width != 3000 {
			t.Errorf("path %+v, want dirt 3000 mm", pa)
		}
	}
}

func TestW01HasTheWhiteBoxObjects(t *testing.T) {
	b := bakeW01(t)
	have := map[string]bool{}
	for _, list := range [][]bakedID{b.Blockers, b.SafeZones, b.Routes} {
		for _, x := range list {
			have[x.ID] = true
		}
	}
	for _, list := range [][]bakedCircle{b.SpawnPoints, b.RespawnPoints, b.SpawnCircles, b.Markers} {
		for _, x := range list {
			have[x.ID] = true
		}
	}
	for _, id := range []string{"safe_qh", "spawn_qh", "qh_arr_sh", "respawn_qh", "sp_qh_a", "sp_qh_b", "sp_qh_c",
		"blk_qh_1", "blk_qh_2", "blk_qh_3", "blk_qh_4", "blk_qh_5",
		"loop_qh_grass", "loop_qh_fox", "loop_qh_shrine", "gate_qh_city", "gate_qh_bs",
		"el_qh_1", "el_qh_2", "rare_qh_m106", "boss_qh", "cave_qh_moon", "ex_qh_1", "ex_qh_2", "ex_qh_3", "dj_qh"} {
		if !have[id] {
			t.Errorf("object %s missing from w01", id)
		}
	}
	// Three normal band outlines and their 3×18 fixed points (ISS-305④
	// plan 1), plus the dev-only training spot (sp_qh_train) and the
	// dev-only high-damage monster's circle (sp_qh_brute), plus the three
	// fixed points of elite spot EL-QH-1 (controller 2026-12-16), plus the
	// tutorial fox circle (sp_qh_tut_fox, ISS-330), plus the three region
	// boss points in arena boss_qh (sc_boss_qh_a/b/c, P2-A11).
	const elitePoints, tutorialPoints, bossPoints = 6, 1, 3 // EL-QH-1 and EL-QH-2 (P2-D04), three fixed points each
	src := len(b.Blockers) - len(propBlockerIDs(b.Blockers))
	if want := 3 + 3*bandPoints + 2 + elitePoints + tutorialPoints + bossPoints; src != 5+len(w01CampFillIDs) || len(b.SpawnCircles) != want {
		t.Errorf("%d source blockers, %d spawn circles, want %d and %d", src, len(b.SpawnCircles), 5+len(w01CampFillIDs), want)
	}
	for _, sc := range b.SpawnCircles {
		if !sc.Enabled {
			t.Errorf("normal pool %s is not enabled", sc.ID)
		}
	}
	// Only landmarks with delivered art (drawn) and NPC stand markers (an NPC
	// whose stand marker is disabled is not spawned; controller ruling
	// 2026-12-08, P2-A17), the region exits that lead to W02 and TOWN-01 and
	// the M104 elite spot (DEC-173, controller 2026-12-16), the six
	// chapter-1 interaction points (P2-S07e) and the tutorial fox point's
	// highlight marker (ISS-330; the tutorial resolves only enabled markers)
	// are enabled; every other marker only records its position.
	// The region boss arena boss_qh is enabled since ISS-337⑥ (an area
	// marker around the boss spawn circles, no footprint).
	opened := map[string]bool{"gate_qh_city": true, "gate_qh_bs": true, "el_qh_1": true, "el_qh_2": true, "lm_qh_tut_fox": true, "lm_qh_yi_rest": true,
		"boss_qh": true}
	for id := range w01Interacts {
		opened[id] = true
	}
	// P2-D17: the eight side-quest interaction points of SQ103 and SQ104.
	for id := range w01SideInteracts {
		opened[id] = true
	}
	// P2-D18: the side-quest interaction points of SQ102 and SQ107.
	for id := range w01SideInteracts2 {
		opened[id] = true
	}
	// P2-D19: SQ105/SQ106 interaction points and the two personal unit triggers.
	for id := range w01SideInteracts3 {
		opened[id] = true
	}
	opened["ev_qh_sq105_echo"], opened["ev_qh_sq106_guard"] = true, true
	for _, m := range b.Markers {
		landmarkWithArt := m.Type == "LANDMARK" && m.ArtID != ""
		if m.Enabled && !landmarkWithArt && m.Type != "NPC" && !opened[m.ID] {
			t.Errorf("marker %s (%s) is enabled; only landmarks with art, NPC stand markers and the opened exits and elite spot are", m.ID, m.Type)
		}
	}
}

// Landmark art (world-projection.md §4): the Qingqiu landmarks with
// delivered art name it in art_id. The moon shrine and the hunters' camp
// are enabled; broken tail, foxfire wood and the Blackwater fissure got
// their art on 2026-12-17 (DEC-173); broken tail is discovered since
// P2-S07e (MQ103's landmark); foxfire wood since P2-D18 and the fissure
// since P2-D05 (all five landmarks of 09§4.1 enabled); the tribulation
// terrace has no art. P2-D05: the camp waystone lm_qh_waystone draws the
// camp transit stone that used to be the prop qh_transit. The tutorial fox point's highlight marker (ISS-330)
// is an enabled LANDMARK without art: nothing is drawn.
func TestW01LandmarkArt(t *testing.T) {
	b := bakeW01(t)
	type want struct {
		art     string
		enabled bool
	}
	wants := map[string]want{
		"lm_qh_guci":      {"ENV_W01MOONSHRINE_DEFAULT_LANDMARK_V001", true},
		"lm_qh_lieying":   {"ENV_W01HUNTERCAMP_DEFAULT_LANDMARK_V001", true},
		"lm_qh_duanwei":   {"ENV_LMQHDUANWEI_DEFAULT_LANDMARK_V001", true},
		"lm_qh_huohuolin": {"ENV_LMQHHUOHUOLIN_DEFAULT_LANDMARK_V002", true}, // P2-D18 (ISS-364): SQ104's prerequisite
		"lm_qh_liexi":     {"ENV_LMQHLIEXI_DEFAULT_LANDMARK_V001", true},     // P2-D05
		"lm_qh_waystone":  {"ENV_FIELD_CAMPTRANSIT_LANDMARK_V001", true},     // P2-D05
		"lm_qh_dujietai":  {"", false},
		"lm_qh_tut_fox":   {"", true},
		"lm_qh_yi_rest":   {"", true},
	}
	seen := 0
	for _, m := range b.Markers {
		if m.Type != "LANDMARK" {
			continue
		}
		seen++
		w := wants[m.ID]
		if m.ArtID != w.art || m.Enabled != w.enabled {
			t.Errorf("landmark %s: art_id %q enabled %v, want %q %v", m.ID, m.ArtID, m.Enabled, w.art, w.enabled)
		}
	}
	if seen != len(wants) {
		t.Errorf("%d landmarks, want %d", seen, len(wants))
	}
}

// DEC-2026-111: every spawn and respawn point reaches every other.
func TestW01SpawnAndRespawnPointsReachEachOther(t *testing.T) {
	b := bakeW01(t)
	g := newWalkGrid(b)
	pts := append(append([]bakedCircle(nil), b.SpawnPoints...), b.RespawnPoints...)
	if len(pts) < 2 {
		t.Fatal("need at least a spawn and a respawn point")
	}
	for i := range pts {
		d := g.distances(pts[i].X, pts[i].Y)
		for j := range pts {
			if g.at(d, pts[j].X, pts[j].Y) == math.MaxInt64 {
				t.Errorf("%s cannot reach %s", pts[i].ID, pts[j].ID)
			}
		}
	}
}

func TestW01WalkingTimeLimits(t *testing.T) {
	lim := readWalkLimits(t, repoSnapshot(t))
	b := bakeW01(t)
	g := newWalkGrid(b)
	sp := b.SpawnPoints[0]
	d := g.distances(sp.X, sp.Y)
	nearest := int64(math.MaxInt64)
	for _, p := range b.SpawnCircles {
		v := g.at(d, p.X, p.Y)
		if v == math.MaxInt64 {
			t.Errorf("pool %s unreachable from the spawn point", p.ID)
		}
		if v < nearest {
			nearest = v
		}
	}
	if limit := lim.campToPoolMS * lim.speedMMPerS / 1000; nearest > limit {
		t.Errorf("camp to nearest pool: %d mm walk, limit %d mm (%d ms)", nearest, limit, lim.campToPoolMS)
	}
	// The grid walk is symmetric (equal step costs both ways, a diagonal step
	// needs the same two orthogonal cells either way), so each pool's walk to
	// an extraction point is read off one search per extraction point rather
	// than one search per pool (some 70 pools; under -race each search costs
	// seconds).
	var fromExtract [][]int64
	for _, m := range b.Markers {
		if m.Type == "EXTRACTION" {
			fromExtract = append(fromExtract, g.distances(m.X, m.Y))
		}
	}
	for _, pool := range b.SpawnCircles {
		best := int64(math.MaxInt64)
		for _, ed := range fromExtract {
			if v := g.at(ed, pool.X, pool.Y); v < best {
				best = v
			}
		}
		if limit := lim.poolToExtractMS * lim.speedMMPerS / 1000; best > limit {
			t.Errorf("pool %s to nearest extraction point: %d mm, limit %d mm (%d ms)", pool.ID, best, limit, lim.poolToExtractMS)
		}
	}
}

// Every pool edge keeps the WORLD-MAP-RULES-V1 gap from the camp edge
// (03_content/10§6). The camp is the safe zone holding the spawn point
// (DEC-2026-111③); its circle is read from the w01 source. The tutorial
// fox circle keeps the tutorial gap instead (ISS-330).
func TestW01PoolsKeepFromTheCamp(t *testing.T) {
	rules := formalRules(t)
	m := mustParse(t, string(readFile(t, filepath.Join(w01Dir, "map.yaml"))))
	var camp *Circle
	for _, z := range m.SafeZones {
		if z.Shape.Circle != nil && len(m.SpawnPoints) > 0 && shapeContains(z.Shape, m.SpawnPoints[0].Circle.C) {
			camp = z.Shape.Circle
		}
	}
	if camp == nil {
		t.Fatal("w01 has no circular camp safe zone holding its spawn point")
	}
	for _, p := range m.SpawnCircles {
		if p.Band { // ISS-371c: a band circle is drawn only; its points keep the gap
			continue
		}
		// ISS-304: the dev training spot keeps the gap too (no exemption).
		gap := rules.SpawnSafeGapMM
		if p.Tutorial {
			gap = rules.TutorialSpawnSafeGapMM
		}
		d := math.Hypot(float64(p.Circle.C.X-camp.C.X), float64(p.Circle.C.Y-camp.C.Y)) - float64(p.Circle.R) - float64(camp.R)
		if d < float64(gap) {
			t.Errorf("%s edge is %.0f mm from the camp edge, need %d", p.ID, d, gap)
		}
	}
}

// The dev training spot's aggro reach (circle radius + the group's 8 m aggro
// range) must clear every dirt road by at least 5 m so pulled monsters never
// reach the main loop (controller 2026-12-26). Margin = centre-to-centreline
// distance - road half width - circle radius - aggro range.
func TestW01TrainingSpotAggroClearsRoads(t *testing.T) {
	const aggroMM, marginMM = 8000, 5000
	m := mustParse(t, string(readFile(t, filepath.Join(w01Dir, "map.yaml"))))
	if m.Ground == nil {
		t.Fatal("w01 has no ground layer")
	}
	for _, sc := range m.SpawnCircles {
		if sc.ID != "sp_qh_train" {
			continue
		}
		for i, pa := range m.Ground.Paths {
			for j := 0; j+1 < len(pa.Points); j++ {
				a, b := pa.Points[j], pa.Points[j+1]
				d := segDist(sc.Circle.C, a, b)
				margin := float64(d) - float64(pa.Width)/2 - float64(sc.Circle.R) - aggroMM
				if margin < marginMM {
					t.Errorf("sp_qh_train aggro reach is %.0f mm from path %d segment %d edge, need %d", margin, i, j, marginMM)
				}
			}
		}
		return
	}
	t.Fatal("w01 has no sp_qh_train")
}

func TestW01ConfigRowsResolve(t *testing.T) {
	snap := repoSnapshot(t)
	var row map[string]any
	for _, r := range snap.Rows("world/maps") {
		if r["map_id"] == "w01" {
			row = r
		}
	}
	if row == nil {
		t.Fatal("world/maps has no row for w01")
	}
	if row["region_id"] != "qingqiu" || row["scene_type"] != "FIELD" {
		t.Errorf("w01 region %v scene %v", row["region_id"], row["scene_type"])
	}
	found := false
	for _, r := range snap.Rows("world/regions") {
		if r["id"] == "qingqiu" {
			found = true
		}
	}
	if !found {
		t.Error("world/regions has no qingqiu row")
	}
}

// walkGrid is a test-side Dijkstra over the baked 0.5 m grid: eight
// neighbours, no corner cutting (a diagonal step needs both orthogonal cells).
type walkGrid struct {
	cols, rows int
	cell       int64
	walk       []bool
}

func newWalkGrid(b baked) *walkGrid {
	g := &walkGrid{cols: b.Grid.Cols, rows: b.Grid.Rows, cell: b.Grid.CellMM, walk: make([]bool, b.Grid.Cols*b.Grid.Rows)}
	for r, line := range b.Grid.Walkable {
		for c := 0; c < len(line); c++ {
			g.walk[r*g.cols+c] = line[c] == '.'
		}
	}
	return g
}

func (g *walkGrid) index(x, y int64) int { return int(y/g.cell)*g.cols + int(x/g.cell) }

func (g *walkGrid) at(d []int64, x, y int64) int64 { return d[g.index(x, y)] }

// distances returns the walking distance in mm from the cell holding (x, y)
// to every cell, math.MaxInt64 when unreachable.
func (g *walkGrid) distances(x, y int64) []int64 {
	d := make([]int64, len(g.walk))
	for i := range d {
		d[i] = math.MaxInt64
	}
	start := g.index(x, y)
	if !g.walk[start] {
		return d
	}
	d[start] = 0
	h := walkHeap{{start, 0}}
	for len(h) > 0 {
		cur := h.pop()
		if cur.d > d[cur.i] {
			continue
		}
		c, r := cur.i%g.cols, cur.i/g.cols
		for dc := -1; dc <= 1; dc++ {
			for dr := -1; dr <= 1; dr++ {
				nc, nr := c+dc, r+dr
				if (dc == 0 && dr == 0) || nc < 0 || nr < 0 || nc >= g.cols || nr >= g.rows || !g.walk[nr*g.cols+nc] {
					continue
				}
				step := g.cell
				if dc != 0 && dr != 0 {
					if !g.walk[r*g.cols+nc] || !g.walk[nr*g.cols+c] {
						continue
					}
					step = g.cell * 1414 / 1000
				}
				if nd := cur.d + step; nd < d[nr*g.cols+nc] {
					d[nr*g.cols+nc] = nd
					h.push(walkNode{nr*g.cols + nc, nd})
				}
			}
		}
	}
	return d
}

// clientCopy is the client copy table: zh-CN.ts and the per-scene tables
// split off it (c4e116cb), without the sample page's table.
func clientCopy(t *testing.T) []byte {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "..", "web", "src", "i18n", "locales", "zh-CN*.ts"))
	if err != nil || len(files) == 0 {
		t.Fatalf("client copy tables: %v (%d files)", err, len(files))
	}
	var all []byte
	for _, f := range files {
		if strings.HasSuffix(f, "zh-CN-gallery.ts") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, raw...)
	}
	return all
}
