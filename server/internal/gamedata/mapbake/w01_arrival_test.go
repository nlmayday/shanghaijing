package mapbake

import (
	"math"
	"testing"
)

// ISS-313（总指挥 2026-12-17）：山海城 → 青丘外围（portal_sh_qh）要有自己的落点 qh_arr_sh，
// 不再落新角色出生点 spawn_qh。落点在西北驿路口 gate_qh_city 的营地一侧（木栅内、安全区内），
// 离出口圈边 ≥1 米（不马上再触发出口），离任何阻挡（含 P2-D18 摆件阻挡 prop:*）≥ 身体半径，
// 不在 NPC 交互距离内（npc/shops distance 3 米，15§8），不在服务 NPC 与驿棚门前的 6×6 空地里，
// 面朝营地（朝安全区中心，偏差 ≤45°）。

const (
	cityArrivalID    = "qh_arr_sh"
	cityGateID       = "gate_qh_city"
	campSafeID       = "safe_qh"
	gateGapM         = 1.0 // landing keeps this far outside the gate circle
	npcTalkM         = 3.0 // npc/shops distance (15§8 default interaction range)
	facingToleranceD = 45.0
)

func spotByID(spots []Spot, id string) (Spot, bool) {
	for _, s := range spots {
		if s.ID == id {
			return s, true
		}
	}
	return Spot{}, false
}

func TestW01CityArrivalPoint(t *testing.T) {
	m := solidMap(t, "w01")
	s, ok := spotByID(m.SpawnPoints, cityArrivalID)
	if !ok {
		t.Fatalf("w01 has no spawn point %s", cityArrivalID)
	}
	p := mpt(s.Circle.C)
	byID := markerByID(m)
	gate, ok := byID[cityGateID]
	if !ok {
		t.Fatalf("w01 has no %s", cityGateID)
	}
	if d := math.Sqrt(dist2(p, mpt(gate.Circle.C))) - metres(gate.Circle.R); d < gateGapM {
		t.Errorf("%s is %.2f m outside the %s circle, want ≥ %.1f", cityArrivalID, d, cityGateID, gateGapM)
	}
	body := metres(bodyRadiusMM(t))
	nearest, nearestID := math.Inf(1), ""
	for _, b := range m.Blockers {
		pm := metrePoly(b.Polygon)
		if polyNear(pm, p, body) {
			t.Errorf("%s is within the body radius %.2f m of blocker %s", cityArrivalID, body, b.ID)
		}
		for i := range pm {
			if d := segPointDist(pm[i], pm[(i+1)%len(pm)], p); d < nearest {
				nearest, nearestID = d, b.ID
			}
		}
	}
	t.Logf("%s: nearest blocker %s at %.2f m", cityArrivalID, nearestID, nearest)
	for _, mk := range m.Markers {
		if mk.Type == "NPC" && math.Sqrt(dist2(p, mpt(mk.Circle.C))) < npcTalkM {
			t.Errorf("%s is inside the talk range of %s", cityArrivalID, mk.ID)
		}
	}
	for id, sq := range w01ClearSquares(t, m) {
		if sq.dist(p) == 0 {
			t.Errorf("%s stands in the clear square in front of %s", cityArrivalID, id)
		}
	}
	checkCampSide(t, m, s)
}

// checkCampSide: the landing is inside the camp safe zone and faces its
// centre.
func checkCampSide(t *testing.T, m *Map, s Spot) {
	t.Helper()
	p := mpt(s.Circle.C)
	for _, z := range m.SafeZones {
		if z.ID != campSafeID || z.Shape.Circle == nil {
			continue
		}
		c := mpt(z.Shape.Circle.C)
		if math.Sqrt(dist2(p, c)) > metres(z.Shape.Circle.R) {
			t.Errorf("%s at %v is outside %s", s.ID, p, campSafeID)
		}
		want := math.Atan2(c[1]-p[1], c[0]-p[0]) * 180 / math.Pi
		diff := math.Abs(math.Mod(float64(s.RotationDeg)-want+540, 360) - 180)
		if diff > facingToleranceD {
			t.Errorf("%s faces %d°, the camp centre is at %.0f°", s.ID, s.RotationDeg, want)
		}
		return
	}
	t.Fatalf("w01 has no circular safe zone %s", campSafeID)
}
