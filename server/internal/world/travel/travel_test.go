package travel_test

import (
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/travel"
)

func formal(t *testing.T) *gamedata.Snapshot {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	data := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "data")
	reg, err := schema.Load(filepath.Join(data, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))}).Load(filepath.Join(data, "config"))
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// P2-A15：回城读条规则读 npc/recall_rules：回城键读条 10 秒、被打断冷却 30 秒（09§7）、没有成功冷却
// （ISS-196 待设计）；移动、施法、受击、Esc、再按回城键都打断（09§7、ISS-197）。
func TestFormalRecallRules(t *testing.T) {
	r, err := travel.Bind(formal(t))
	if err != nil {
		t.Fatal(err)
	}
	hk, ok := r.Of(travel.Hotkey)
	if !ok || hk.Channel != 10_000 || hk.InterruptCooldown != 30_000 || hk.SuccessCooldown != 0 || hk.Item != "" {
		t.Fatalf("hotkey %+v %v", hk, ok)
	}
	for _, on := range []travel.Interrupt{travel.OnMove, travel.OnCast, travel.OnHit, travel.OnEscape, travel.OnRecallAgain} {
		if !hk.On[on] {
			t.Errorf("hotkey not interrupted by %s", on)
		}
	}
	if len(hk.Blocked) == 0 || hk.Blocked[0] != "IN_COMBAT" { // resolved by the world's exit block registry
		t.Errorf("hotkey blocked %v", hk.Blocked)
	}
}

// P2-A16：归营符一行：消耗 item_return_talisman，读条读 NPC-RECALL-V1/talisman_channel_ms（10 秒，24§3.1），
// 受攻击、移动、施法打断；按物品模板能查到。
func TestFormalTalismanRule(t *testing.T) {
	r, err := travel.Bind(formal(t))
	if err != nil {
		t.Fatal(err)
	}
	tl, ok := r.ByItem("item_return_talisman")
	if !ok || tl.Kind != travel.Talisman || tl.Channel != 10_000 || tl.Item != "item_return_talisman" {
		t.Fatalf("talisman %+v %v", tl, ok)
	}
	for _, on := range []travel.Interrupt{travel.OnMove, travel.OnCast, travel.OnHit} {
		if !tl.On[on] {
			t.Errorf("talisman not interrupted by %s", on)
		}
	}
	if _, ok := r.ByItem("item_hp_potion_t1"); ok {
		t.Error("a potion has a recall rule")
	}
}

// 传送路线按行 ID 读出发地图、目的地图与落点（npc/transport.spawn_id）。
func TestRoutesFromRows(t *testing.T) {
	rows := []map[string]any{
		{"id": "route_a", "origin": "m1", "destination": "m2", "spawn_id": "sp2"},
		{"id": "route_b", "origin": "m2", "destination": "m2", "spawn_id": "sp_home"},
	}
	rt, err := travel.RoutesFrom(rows)
	if err != nil {
		t.Fatal(err)
	}
	a, ok := rt.Route("route_a")
	if !ok || a.Origin != "m1" || a.Destination != "m2" || a.Spawn != "sp2" {
		t.Fatalf("route_a %+v %v", a, ok)
	}
	if _, ok := rt.Route("nope"); ok {
		t.Error("unknown route found")
	}
	if _, err := travel.RoutesFrom([]map[string]any{{"id": "x", "origin": "m1"}}); err == nil {
		t.Error("route without destination accepted")
	}
	if !a.Open {
		t.Error("route_a without open is closed; open defaults to true")
	}
	shut, err := travel.RoutesFrom([]map[string]any{{"id": "s", "origin": "m1", "destination": "m2", "spawn_id": "sp2", "open": false}})
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := shut.Route("s"); s.Open {
		t.Error("route with open: false is open")
	}
}
