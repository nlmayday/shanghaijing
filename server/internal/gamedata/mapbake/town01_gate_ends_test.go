package mapbake

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// wallEndEastID is the east-headed end post: pier at the east end, joint at
// the west end; mirrored, the pier is at the north end (总指挥 2026-12-29).
const wallEndEastID = "ENV_TOWN01WALL_ENDE_LANDMARK_V001"

// 总指挥 2026-12-29：town01 门洞两侧的城墙端头。端墩图 ENV_TOWN01WALL_END 长 2 米，墩头在西端、接头在东端
// （BATCH.md：终段东端接头相对锚点 (+1, 0)）；水平镜像后沿南北走向，墩头在南端、接头在北端。
// 墩头必须落在墙的断口上、朝门洞（接头指向墙身）；图里没有朝东、朝北的墩头，这样的断口不摆端墩，
// 直段直接顶到断口。端墩接头与直段之间、直段与断口之间的空隙都不超过 5 毫米。

const (
	wallEndHalfM  = 1.0
	wallEndGapTol = 0.005
)

// town01WallBreaks are the wall centre-line ends at the gate openings and
// the direction the wall runs from there.
var town01WallBreaks = []struct {
	at  [2]float64
	run [2]float64
}{
	{[2]float64{14, 18}, [2]float64{1, 0}},     // 赤炎门东侧
	{[2]float64{146, 18}, [2]float64{-1, 0}},   // 青丘门西侧
	{[2]float64{156, 80}, [2]float64{0, -1}},   // 黑水门南侧
	{[2]float64{156, 88}, [2]float64{0, 1}},    // 黑水门北侧
	{[2]float64{86, 156.5}, [2]float64{1, 0}},  // 昆仑主门东侧
	{[2]float64{74, 156.5}, [2]float64{-1, 0}}, // 昆仑主门西侧
}

// wallEndPierJoint: the pier (terminal) end and the joint end of an end post.
func wallEndPierJoint(p Prop) (pier, joint [2]float64) {
	c := mpt(p.At)
	if p.ArtID == wallEndEastID {
		if p.Mirror {
			return [2]float64{c[0], c[1] + wallEndHalfM}, [2]float64{c[0], c[1] - wallEndHalfM}
		}
		return [2]float64{c[0] + wallEndHalfM, c[1]}, [2]float64{c[0] - wallEndHalfM, c[1]}
	}
	if p.Mirror {
		return [2]float64{c[0], c[1] - wallEndHalfM}, [2]float64{c[0], c[1] + wallEndHalfM}
	}
	return [2]float64{c[0] - wallEndHalfM, c[1]}, [2]float64{c[0] + wallEndHalfM, c[1]}
}

func near(a, b [2]float64, tol float64) bool { return math.Hypot(a[0]-b[0], a[1]-b[1]) <= tol }

func straightEndAt(m *Map, at [2]float64) bool {
	for _, p := range m.Props {
		if p.ArtID != artWallStraight {
			continue
		}
		for _, e := range wallPieceEnds(p) {
			if near(e, at, wallEndGapTol) {
				return true
			}
		}
	}
	return false
}

func TestTown01GateEndPostsFaceTheOpening(t *testing.T) {
	m := town01Map(t)
	for _, p := range m.Props {
		if p.ArtID != wallEndPostID && p.ArtID != wallEndEastID {
			continue
		}
		pier, joint := wallEndPierJoint(p)
		ok := false
		for _, b := range town01WallBreaks {
			dir := [2]float64{(joint[0] - pier[0]) / 2, (joint[1] - pier[1]) / 2}
			if near(pier, b.at, wallEndGapTol) && near(dir, b.run, 1e-9) {
				ok = true
			}
		}
		if !ok {
			t.Errorf("%s: pier end (%g,%g) is not on a gate break facing the opening", p.ID, pier[0], pier[1])
		}
	}
}

func TestTown01GateBreaksCloseWithin5mm(t *testing.T) {
	m := town01Map(t)
	for _, b := range town01WallBreaks {
		closed := false
		for _, p := range m.Props {
			if p.ArtID != wallEndPostID && p.ArtID != wallEndEastID {
				continue
			}
			pier, joint := wallEndPierJoint(p)
			dir := [2]float64{(joint[0] - pier[0]) / 2, (joint[1] - pier[1]) / 2}
			if !near(pier, b.at, wallEndGapTol) || !near(dir, b.run, 1e-9) {
				continue
			}
			if !straightEndAt(m, joint) {
				t.Errorf("%s: no straight wall piece within 5 mm of its joint (%g,%g)", p.ID, joint[0], joint[1])
			}
			closed = true
		}
		if !closed {
			t.Errorf("gate break (%g,%g): no end post with its pier head on the break facing the opening", b.at[0], b.at[1])
		}
	}
}

// ENDE is registered by ID with END's anchor row and footprint, and is in the stage scope.
func TestTown01WallEndEastRegistered(t *testing.T) {
	fits, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "data", "assets", "landmark_fits.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	want := wallEndEastID + ": { anchor_px: [768, 892], shadow_radii_m: [1.15, 0.7] }"
	if !strings.Contains(string(fits), want) {
		t.Errorf("landmark_fits.yaml lacks %q", want)
	}
	scope, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "data", "schema", "_common", "stage_scope.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(scope), "- "+wallEndEastID) {
		t.Errorf("stage_scope.yaml does not list %s", wallEndEastID)
	}
	if a, ok := town01Art[wallEndEastID]; !ok || a != town01Art[wallEndPostID] {
		t.Errorf("town01Art footprint for %s = %v, want the same as END (%v)", wallEndEastID, a, town01Art[wallEndPostID])
	}
}
