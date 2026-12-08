package check

import (
	"strings"
	"testing"
)

// landingCtx puts a portal fx_square → fx_square landing on spawn_main
// (3.5 m, 3.5 m) whose own gate is the counterpart exit back (the same
// map both ways), the GATE marker gate given in map source syntax.
func landingCtx(t *testing.T, gate string) []Finding {
	f := newFixture(t).use("world/portals")
	p := f.row("world/portals", 0)
	p["map_id"], p["destination_map_id"], p["arrival_point_id"] = "fx_square", "fx_square", "spawn_main"
	p["gate_marker_id"] = "gate_back"
	ctx := f.context()
	ctx.Maps = mapSet(t, func(s string) string {
		return strings.Replace(s, "markers:\n", "markers:\n  - "+gate+"\n", 1)
	})
	c, _ := Default().Get(ExtraPortal)
	return c.Run(ctx)
}

// ISS-273⑤：落点与对端出口触发圈的距离必须大于 0（落点在触发圈外；
// 圈的边界算圈内，同 scene.exitAt）。
func TestPortalLandingOutsideTheCounterpartExitCircle(t *testing.T) {
	mustPass(t, landingCtx(t, "{id: gate_back, marker_type: GATE, x_m: 10, y_m: 10, radius_m: 2}"))
	mustFail(t, landingCtx(t, "{id: gate_back, marker_type: GATE, x_m: 4, y_m: 4, radius_m: 2}"),
		ExtraPortal, "portal_qq_to_city", "spawn_main", "gate_back")
	// Exactly on the circle's edge: distance 0, refused.
	mustFail(t, landingCtx(t, "{id: gate_back, marker_type: GATE, x_m: 3.5, y_m: 5.5, radius_m: 2}"),
		ExtraPortal, "portal_qq_to_city", "spawn_main", "gate_back")
}

// anyExitCtx: portal_qq_to_city comes from test_s05_square to fx_square
// (no exit leads back) and lands on spawn_main; fx_square has another
// exit portal_other on gate_other (to itself, landing on spawn_far).
func anyExitCtx(t *testing.T, gate string) []Finding {
	f := newFixture(t).use("world/portals")
	p := f.row("world/portals", 0)
	p["map_id"], p["destination_map_id"], p["arrival_point_id"] = "test_s05_square", "fx_square", "spawn_main"
	q := deep(p).(map[string]any)
	q["id"], q["portal_id"], q["map_id"], q["destination_map_id"] = "portal_other", "portal_other", "fx_square", "fx_square"
	q["gate_marker_id"], q["arrival_point_id"] = "gate_other", "spawn_far"
	f.setRows("world/portals", append(f.rows("world/portals"), q))
	ctx := f.context()
	ctx.Maps = mapSet(t, func(s string) string {
		s = strings.Replace(s, "spawn_points:\n", "spawn_points:\n  - {id: spawn_far, x_m: 15, y_m: 15, radius_m: 1, rotation_deg: 0}\n", 1)
		return strings.Replace(s, "markers:\n", "markers:\n  - "+gate+"\n", 1)
	})
	c, _ := Default().Get(ExtraPortal)
	return c.Run(ctx)
}

// ISS-273⑤ 扩大（总指挥裁决 2026-12-08）：落点不能在目的图任何出口的
// 触发圈里，不只对端出口；圈边算圈内。
func TestPortalLandingOutsideEveryExitOfTheDestination(t *testing.T) {
	mustPass(t, anyExitCtx(t, "{id: gate_other, marker_type: GATE, x_m: 10, y_m: 10, radius_m: 2}"))
	mustFail(t, anyExitCtx(t, "{id: gate_other, marker_type: GATE, x_m: 4, y_m: 4, radius_m: 2}"),
		ExtraPortal, "portal_qq_to_city", "spawn_main", "portal_other", "gate_other")
	mustFail(t, anyExitCtx(t, "{id: gate_other, marker_type: GATE, x_m: 3.5, y_m: 5.5, radius_m: 2}"),
		ExtraPortal, "portal_qq_to_city", "spawn_main", "portal_other", "gate_other")
}
