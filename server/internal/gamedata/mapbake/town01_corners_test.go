package mapbake

import (
	"math"
	"testing"
)

// 2026-12-29 E 线他方请求 5 交付：town01 每个城角用朝向对的转角图（东+北 CORNER，东+南 CORNERES，
// 西+南 CORNERWS，西+北 CORNERWN），不再用端墩顶替。转角图的锚点是 3×3 米占地的中心，
// 两条墙中线交点在锚点 + (−0.9sx, −0.9sy)，臂端在交点沿各臂 2.4 米（BATCH.md：臂端相对锚点
// (1.5sx, −0.9sy)、(−0.9sx, 1.5sy)；sx、sy 为臂朝东、朝北的符号）。直段要正好接在臂端上。

const (
	cornerInsetM  = 0.9 // wall centre-line crossing to the anchor, per axis
	cornerArmM    = 2.4 // wall centre-line crossing to an arm end
	wallHalfLenM  = 2.0 // half of a 4 m straight piece
	wallJoinTolM  = 0.01
	wallEndPostID = "ENV_TOWN01WALL_END_LANDMARK_V001"
)

var town01CornerArt = map[[2]int]string{
	{1, 1}: "ENV_TOWN01WALL_CORNER_LANDMARK_V001", {1, -1}: "ENV_TOWN01WALL_CORNERES_LANDMARK_V001",
	{-1, -1}: "ENV_TOWN01WALL_CORNERWS_LANDMARK_V001", {-1, 1}: "ENV_TOWN01WALL_CORNERWN_LANDMARK_V001",
}

// town01Corners are the wall centre-line corners and the directions of
// their two arms (sx east +1 / west −1, sy north +1 / south −1).
var town01Corners = []struct {
	x, y   float64
	sx, sy int
}{
	{4, 18, 1, 1}, {36, 4, 1, 1}, {36, 18, -1, -1}, {124, 4, -1, 1},
	{124, 18, 1, -1}, {156, 18, -1, 1}, {156, 156.5, -1, -1}, {4, 156.5, 1, -1},
}

// wallPieceEnds are the two centre-line ends of a 4 m straight wall piece
// (an east-west piece, or north-south when mirrored).
func wallPieceEnds(p Prop) [2][2]float64 {
	c := mpt(p.At)
	if p.Mirror {
		return [2][2]float64{{c[0], c[1] - wallHalfLenM}, {c[0], c[1] + wallHalfLenM}}
	}
	return [2][2]float64{{c[0] - wallHalfLenM, c[1]}, {c[0] + wallHalfLenM, c[1]}}
}

func TestTown01WallCornersFaceTheirArms(t *testing.T) {
	m := town01Map(t)
	for _, c := range town01Corners {
		want := town01CornerArt[[2]int{c.sx, c.sy}]
		anchor := [2]float64{c.x + cornerInsetM*float64(c.sx), c.y + cornerInsetM*float64(c.sy)}
		found := false
		for _, p := range m.Props {
			at := mpt(p.At)
			if p.ArtID == wallEndPostID && math.Hypot(at[0]-c.x, at[1]-c.y) < 2 {
				t.Errorf("corner (%g,%g): end post %s stands in for a corner", c.x, c.y, p.ID)
			}
			if p.ArtID == want && !p.Mirror && math.Hypot(at[0]-anchor[0], at[1]-anchor[1]) < wallJoinTolM {
				found = true
			}
		}
		if !found {
			t.Errorf("corner (%g,%g): want %s anchored at (%g,%g)", c.x, c.y, want, anchor[0], anchor[1])
		}
	}
}

func TestTown01WallStraightsMeetCornerArms(t *testing.T) {
	m := town01Map(t)
	for _, c := range town01Corners {
		arms := [2][2]float64{
			{c.x + cornerArmM*float64(c.sx), c.y},
			{c.x, c.y + cornerArmM*float64(c.sy)},
		}
		for _, end := range arms {
			met := false
			for _, p := range m.Props {
				if p.ArtID != artWallStraight {
					continue
				}
				for _, e := range wallPieceEnds(p) {
					if math.Hypot(e[0]-end[0], e[1]-end[1]) < wallJoinTolM {
						met = true
					}
				}
			}
			if !met && !town01ArmIntoGate(end) {
				t.Errorf("corner (%g,%g): no straight wall piece ends at the arm end (%g,%g)", c.x, c.y, end[0], end[1])
			}
		}
	}
}

// town01ArmIntoGate: the arms that run into a gate opening (the corner next
// to the Chiyan and Qingqiu gates) have no straight piece after them.
func town01ArmIntoGate(end [2]float64) bool {
	for _, g := range [][2]float64{{6.4, 18}, {153.6, 18}} {
		if math.Hypot(end[0]-g[0], end[1]-g[1]) < wallJoinTolM {
			return true
		}
	}
	return false
}
