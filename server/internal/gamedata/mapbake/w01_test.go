package mapbake

import (
	"bytes"
	"container/heap"
	"encoding/json"
	"math"
	"path/filepath"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
)

// P1-D03: the Qingqiu outskirts white-box map w01 bakes with the distance
// rules on, holds the objects the white-box sheet names (03_content/10§3.1)
// and satisfies the walking-time limits of 02_requirements/09§3.1.

var w01Dir = filepath.Join("..", "..", "..", "..", "data", "maps", "w01")

const (
	// 02_requirements/09§3.1: camp to the first spawn belt within 35 s, the
	// farthest spawn point to the nearest extraction point within 55 s.
	campToPoolSeconds   = 35
	poolToExtractSecond = 55
	// CLASS-BASE-STATS-V1 base_move_speed_mm_s.
	walkSpeedMMPerSecond = 4500
)

type bakedCircle struct {
	ID      string `json:"id"`
	X       int64  `json:"x_mm"`
	Y       int64  `json:"y_mm"`
	R       int64  `json:"radius_mm"`
	Enabled bool   `json:"enabled"`
	Type    string `json:"marker_type"`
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
	Zoom          float64       `json:"camera_zoom"`
	Blockers      []bakedID     `json:"blockers"`
	SafeZones     []bakedID     `json:"safe_zones"`
	SpawnPoints   []bakedCircle `json:"spawn_points"`
	RespawnPoints []bakedCircle `json:"respawn_points"`
	SpawnCircles  []bakedCircle `json:"spawn_circles"`
	Markers       []bakedCircle `json:"markers"`
	Routes        []bakedID     `json:"routes"`
	ContentHash   string        `json:"content_hash"`
}

func bakeW01(t *testing.T) baked {
	t.Helper()
	src := readFile(t, filepath.Join(w01Dir, "map.yaml"))
	res, err := Bake(src, formalRules(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Bake(src, formalRules(t), nil)
	if err != nil || !bytes.Equal(res.Bake, again.Bake) {
		t.Fatalf("w01 does not bake reproducibly: %v", err)
	}
	var b baked
	if err := json.Unmarshal(res.Bake, &b); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestW01BakesWithDistanceRules(t *testing.T) {
	b := bakeW01(t)
	if b.MapID != "w01" || b.Navmesh != 1 {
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
	for _, id := range []string{"safe_qh", "spawn_qh", "respawn_qh", "sp_qh_a", "sp_qh_b", "sp_qh_c",
		"blk_qh_1", "blk_qh_2", "blk_qh_3", "blk_qh_4", "blk_qh_5",
		"loop_qh_grass", "loop_qh_fox", "loop_qh_shrine", "gate_qh_city", "gate_qh_bs",
		"el_qh_1", "el_qh_2", "rare_qh_m106", "boss_qh", "cave_qh_moon", "ex_qh_1", "ex_qh_2", "ex_qh_3", "dj_qh"} {
		if !have[id] {
			t.Errorf("object %s missing from w01", id)
		}
	}
	if len(b.Blockers) != 5 || len(b.SpawnCircles) != 3 {
		t.Errorf("%d blockers, %d spawn circles, want 5 and 3", len(b.Blockers), len(b.SpawnCircles))
	}
	for _, sc := range b.SpawnCircles {
		if !sc.Enabled {
			t.Errorf("normal pool %s is not enabled", sc.ID)
		}
	}
	for _, m := range b.Markers {
		if m.Enabled {
			t.Errorf("marker %s (%s) is enabled; P1 only records its position", m.ID, m.Type)
		}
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
	if limit := int64(campToPoolSeconds * walkSpeedMMPerSecond); nearest > limit {
		t.Errorf("camp to nearest pool: %d mm walk, limit %d mm (%d s)", nearest, limit, campToPoolSeconds)
	}
	for _, pool := range b.SpawnCircles {
		pd := g.distances(pool.X, pool.Y)
		best := int64(math.MaxInt64)
		for _, m := range b.Markers {
			if m.Type == "EXTRACTION" {
				if v := g.at(pd, m.X, m.Y); v < best {
					best = v
				}
			}
		}
		if limit := int64(poolToExtractSecond * walkSpeedMMPerSecond); best > limit {
			t.Errorf("pool %s to nearest extraction point: %d mm, limit %d mm (%d s)", pool.ID, best, limit, poolToExtractSecond)
		}
	}
}

func TestW01PoolsKeepFromTheCamp(t *testing.T) {
	b := bakeW01(t)
	// safe_qh is a circle at (28, 28) m, radius 18 m (03_content/10§3.1); every
	// pool edge stays 18 m clear of its edge (03_content/10§6).
	const cx, cy, cr, gap = 28000, 28000, 18000, 18000
	for _, p := range b.SpawnCircles {
		d := math.Hypot(float64(p.X-cx), float64(p.Y-cy)) - float64(p.R) - cr
		if d < gap {
			t.Errorf("%s edge is %.0f mm from the camp edge, need %d", p.ID, d, gap)
		}
	}
}

func TestW01ConfigRowsResolve(t *testing.T) {
	reg, err := schema.Load(repoSchema)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := (&gamedata.Loader{Schemas: reg}).Load(repoConfig)
	if err != nil {
		t.Fatal(err)
	}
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

type node struct {
	i int
	d int64
}
type nodeHeap []node

func (p nodeHeap) Len() int           { return len(p) }
func (p nodeHeap) Less(a, b int) bool { return p[a].d < p[b].d }
func (p nodeHeap) Swap(a, b int)      { p[a], p[b] = p[b], p[a] }
func (p *nodeHeap) Push(x any)        { *p = append(*p, x.(node)) }
func (p *nodeHeap) Pop() any {
	o := *p
	x := o[len(o)-1]
	*p = o[:len(o)-1]
	return x
}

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
	h := &nodeHeap{{start, 0}}
	for h.Len() > 0 {
		cur := heap.Pop(h).(node)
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
					heap.Push(h, node{nr*g.cols + nc, nd})
				}
			}
		}
	}
	return d
}
