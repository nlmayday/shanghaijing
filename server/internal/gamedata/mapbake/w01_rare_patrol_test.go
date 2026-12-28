package mapbake

import "testing"

// ISS-371 ruling ③ (总指挥 2026-12-28): the M106 patrol route rare_qh_m106
// moved off the MQ102, SQ104 and SQ107 points (CFG-X-QUEST-AGGRO keeps it
// there) but still roams: at least as many vertices as before (8), at
// least 150 m long (the old route was about 185 m), every vertex and every
// metre along its legs standable (a straight walk, no detour round a
// blocker).
const (
	rarePatrolMinVertices = 8
	rarePatrolMinLengthMM = 150_000
)

func TestW01RarePatrolStillRoams(t *testing.T) {
	m := w01Map(t)
	var pts []Pt
	for _, r := range m.Routes {
		if r.ID == "rare_qh_m106" {
			pts = r.Points
		}
	}
	if len(pts) < rarePatrolMinVertices {
		t.Fatalf("rare_qh_m106 has %d vertices, want ≥ %d", len(pts), rarePatrolMinVertices)
	}
	var length int64
	for i := 1; i < len(pts); i++ {
		length += ptDist(pts[i-1], pts[i])
	}
	if length < rarePatrolMinLengthMM {
		t.Errorf("rare_qh_m106 is %d mm long, want ≥ %d", length, rarePatrolMinLengthMM)
	}
	g := newGeom(m)
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		steps := ptDist(a, b)/1000 + 1
		for k := int64(0); k <= steps; k++ {
			q := Pt{X: a.X + (b.X-a.X)*k/steps, Y: a.Y + (b.Y-a.Y)*k/steps}
			if !g.standable(q) {
				t.Errorf("leg %d-%d: %v is not standable", i-1, i, q)
				break
			}
		}
	}
}
