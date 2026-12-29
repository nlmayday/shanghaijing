package formal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// P1-D01: runtime parameter data (05_technology/01§4.1, §8.1, §8.2;
// 02_requirements/12§10, 15§2.2, §3.1; DEC-2026-106、107、108).

func paramSetOf(t *testing.T, id string) map[string]any {
	t.Helper()
	ps, ok := snap(t).ParamSet(id)
	if !ok {
		t.Fatalf("%s is not in data/config", id)
	}
	if ps.Status != "active" {
		t.Errorf("%s status %q, want active", id, ps.Status)
	}
	out := map[string]any{}
	for k, p := range ps.Params {
		out[k] = p.Value
	}
	return out
}

func TestP1D01WorldRuntimeKeys(t *testing.T) {
	got := paramSetOf(t, "WORLD-RUNTIME-V1")
	if len(got) != 35 { // + body radii x2 (DEC-2026-141③), feel and dev tuning x6 (P1-S07), mob spread x2 (ISS-173), HP regen x4 (DEC-2026-169), claim resend x2, low realm HP regen x2 (ISS-360), threat weights x2 (P2-A06)
		t.Errorf("%d keys, want 35: %v", len(got), got)
	}
	// ISS-360 (总指挥 2026-12-27): realm nodes 1–4 add 3% a second to the
	// field out-of-combat HP recovery; from node 5 the bonus is 0.
	for k, v := range map[string]int64{"world_runtime.hp_regen_low_realm_bonus_per_s_bps": 250, "world_runtime.hp_regen_low_realm_max_node": 4} {
		if n, ok := got[k].(int64); !ok || n != v {
			t.Errorf("%s = %v, want %d", k, got[k], v)
		}
	}
	// Arrival-claim resend (network engineering placeholders): resend the
	// position after 5 dropped intents or 1 s, whichever comes first.
	for k, v := range map[string]int64{"world_runtime.claim_resync_drops": 5, "world_runtime.claim_resync_ms": 1000} {
		if n, ok := got[k].(int64); !ok || n != v {
			t.Errorf("%s = %v, want %d", k, got[k], v)
		}
	}
	// Out-of-combat HP recovery (DEC-2026-169), all placeholders: 5 s after
	// the last combat event, 2% a second, 5% in a camp safe zone, one-second
	// pulses.
	for k, v := range map[string]int64{"world_runtime.hp_regen_delay_ms": 5000, "world_runtime.hp_regen_per_s_bps": 200,
		"world_runtime.hp_regen_safe_zone_per_s_bps": 500, "world_runtime.hp_regen_interval_ms": 1000} {
		if n, ok := got[k].(int64); !ok || n != v {
			t.Errorf("%s = %v, want %d", k, got[k], v)
		}
	}
	// Monster AI (DEC-2026-136①): the first three are design values (10§4:
	// aggro decay 2% per second, switch hysteresis 10%, leash return after 3 s);
	// stuck detection, repath interval and the per-tick decision budget are
	// placeholders, design gives no value.
	for k, v := range map[string]int64{"world_runtime.aggro_decay_per_s_bps": 200, "world_runtime.aggro_hysteresis_bps": 1000,
		"world_runtime.leash_return_ms": 3000, "world_runtime.stuck_detect_ms": 3000, "world_runtime.repath_interval_ms": 500,
		"world_runtime.ai_decision_budget_per_tick": 64, "world_runtime.mob_spread_slots": 8, "world_runtime.mob_spread_ring_bps": 8000} {
		if n, ok := got[k].(int64); !ok || n != v {
			t.Errorf("%s = %v, want %d", k, got[k], v)
		}
	}
	// The last four keys are placeholders, design gives no value: the A13
	// spawn placement constants (DEC-2026-135) and the downlink budget (P1-A07).
	ints := map[string]int64{"world_runtime.tick_hz": 20, "world_runtime.snapshot_interval_ms": 60000,
		"world_runtime.zone_queue_cap": 1024, "world_runtime.spawn_max_attempts": 32,
		"world_runtime.downlink_tick_budget_bytes": 2048}
	for k, v := range ints {
		if n, ok := got[k].(int64); !ok || n != v {
			t.Errorf("%s = %v, want %d", k, got[k], v)
		}
	}
	metres := map[string]int64{"world_runtime.aoi_enter_radius_m": 40000, "world_runtime.aoi_leave_radius_m": 44000,
		"world_runtime.spawn_clearance_m": 1000, "world_runtime.spawn_safe_zone_margin_m": 18000} // 18 m: 03_content/10§7 item 7 (ISS-304)
	for k, v := range metres {
		if got[k] == nil || milli(t, got[k]) != v {
			t.Errorf("%s = %v, want %d mm", k, got[k], v)
		}
	}
}

func TestP1D01WorldNetKeys(t *testing.T) {
	got := paramSetOf(t, "WORLD-NET-V1")
	want := map[string]int64{
		"net.heartbeat_interval_ms": 5000, "net.disconnect_timeout_ms": 15000, "net.ws_max_frame_bytes": 16384,
		"net.reconnect_base_delay_ms": 1000, "net.reconnect_max_delay_ms": 15000, "net.reconnect_max_attempts": 6,
		"net.reconnect_jitter_bps": 5000, "net.reconnect_handshake_timeout_ms": 10000, "net.ws_max_msgs_per_s": 60,
		"net.request_timeout_ms": 10000, // DEC-2026-116
	}
	if len(got) != len(want) {
		t.Errorf("%d keys, want %d: %v", len(got), len(want), got)
	}
	for k, v := range want {
		if n, ok := got[k].(int64); !ok || n != v {
			t.Errorf("%s = %v, want %d", k, got[k], v)
		}
	}
	if _, old := got["net.reconnect_jitter_ratio"]; old {
		t.Error("net.reconnect_jitter_ratio still present (DEC-2026-107 renamed it to _bps)")
	}
}

func antiCheatRow(t *testing.T) map[string]any {
	t.Helper()
	rows := table(t, "govern/anti_cheat_rules")
	if len(rows) != 1 {
		t.Fatalf("anti_cheat_rules has %d rows, want 1", len(rows))
	}
	if str(rows[0]["status"]) != "active" {
		t.Errorf("anti_cheat_rules status %v, want active", rows[0]["status"])
	}
	return rows[0]
}

func TestP1D01AntiCheatRules(t *testing.T) {
	r := antiCheatRow(t)
	if r["auto_punish"] != false {
		t.Error("auto_punish must be false (CFG-CHK-019)")
	}
	if ival(t, r["move_tolerance_ratio_fp"]) != 11000 || ival(t, r["move_bucket_window_ms"]) != 1000 ||
		milli(t, r["move_bucket_slack_m"]) != 500 || ival(t, r["lag_threshold_ms"]) != 1000 {
		t.Errorf("movement budget bucket: %v", r)
	}
	if ival(t, r["path_max_points"]) != 32 {
		t.Errorf("path_max_points %v, want 32 (DEC-2026-129 placeholder)", r["path_max_points"])
	}
	if milli(t, r["dash_slack_m"]) != 500 || milli(t, r["client_correction_m"]) != 1000 {
		t.Errorf("dash slack %v correction %v", r["dash_slack_m"], r["client_correction_m"])
	}
	pc := obj(r["path_check"])
	if milli(t, pc["grid_m"]) != 500 || pc["cross_layer_via_links_only"] != true {
		t.Errorf("path_check %v", pc)
	}
	type win struct {
		ms, n  int64
		action string
	}
	var ws []win
	for _, w := range list(r["speed_windows"]) {
		m := obj(w)
		ws = append(ws, win{ival(t, m["window_ms"]), ival(t, m["reject_count"]), str(m["action"])})
	}
	wantWs := []win{{10000, 3, "SIGNAL"}, {60000, 10, "DISCONNECT"}}
	if !reflect.DeepEqual(ws, wantWs) {
		t.Errorf("speed_windows %v, want %v", ws, wantWs)
	}
	v := obj(r["rate_violation_window"])
	if ival(t, v["window_ms"]) != 60000 || ival(t, v["count"]) != 100 || str(v["action"]) == "" {
		t.Errorf("rate_violation_window %v", v)
	}
	if ival(t, r["signal_model_version"]) < 1 {
		t.Error("signal_model_version missing")
	}
	if !strings.HasPrefix(str(r["move_speed_source_ref"]), "param:") {
		t.Errorf("move_speed_source_ref %v", r["move_speed_source_ref"])
	}
	_ = paramNum(t, r["move_speed_source_ref"])
}

func TestP1D01RateBuckets(t *testing.T) {
	r := antiCheatRow(t)
	type bucket struct {
		rate, burst int64
		action      string
	}
	got := map[string]bucket{}
	var sum int64
	for _, b := range list(r["rate_buckets"]) {
		m := obj(b)
		got[str(m["command_class"])] = bucket{ival(t, m["rate_per_s"]), ival(t, m["burst"]), str(m["action"])}
		sum += ival(t, m["rate_per_s"])
	}
	want := map[string]bucket{
		"MOVE": {20, 30, "DROP"}, "CAST": {10, 15, "REJECT"}, "PICKUP": {10, 20, "REJECT"},
		"INVENTORY": {10, 20, "REJECT"}, "MARKET_SEARCH": {2, 5, "REJECT"}, "TRADE": {2, 5, "REJECT"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rate_buckets %v, want %v", got, want)
	}
	net := paramSetOf(t, "WORLD-NET-V1")
	rt := paramSetOf(t, "WORLD-RUNTIME-V1")
	if got["MOVE"].rate > rt["world_runtime.tick_hz"].(int64) {
		t.Error("MOVE rate exceeds world_runtime.tick_hz (§8.2)")
	}
	if net["net.ws_max_msgs_per_s"].(int64) < sum {
		t.Errorf("net.ws_max_msgs_per_s %v below the sum of bucket rates %d (§4.1)", net["net.ws_max_msgs_per_s"], sum)
	}
	if net["net.disconnect_timeout_ms"].(int64) != 3*net["net.heartbeat_interval_ms"].(int64) {
		t.Error("disconnect timeout is not 3 heartbeat intervals (§4.1)")
	}
	if milli(t, rt["world_runtime.aoi_leave_radius_m"])-milli(t, rt["world_runtime.aoi_enter_radius_m"]) != 4000 {
		t.Error("AOI hysteresis is not 4 m (§4.1)")
	}
}

func TestP1D01AuthRateShape(t *testing.T) {
	got := paramSetOf(t, "ACCOUNT-AUTH-RATE-V1")
	for _, dim := range []string{"account.", "device.", "ip."} {
		n := 0
		for k := range got {
			if strings.HasPrefix(k, dim) {
				n++
			}
		}
		if n < 3 {
			t.Errorf("dimension %s has %d keys, want window, count and burst or lockout", dim, n)
		}
	}
	for k := range got {
		if strings.Contains(k, "ban") || strings.Contains(k, "punish") || strings.Contains(k, "freeze") {
			t.Errorf("penalty key %s (DEC-2026-106②: limit only)", k)
		}
	}
}

func TestP1D01RespawnRules(t *testing.T) {
	rows := table(t, "pk/respawn_rules")
	if len(rows) != 1 {
		t.Fatalf("%d rows, want 1", len(rows))
	}
	r := rows[0]
	if str(r["respawn_point_rule"]) != "NEAREST_ACTIVE_CAMP" {
		t.Errorf("respawn_point_rule %v", r["respawn_point_rule"])
	}
	if paramNum(t, r["restore_bps_ref"]) != 5000 || paramNum(t, r["protection_ms_ref"]) != 8000 {
		t.Error("restore must be 50% and protection 8000 ms (12§10)")
	}
	got := strs(r["protection_break_actions"])
	want := []string{"ATTACK", "CAST", "PICKUP", "ENTER_RISK_ZONE", "CANCEL"}
	if !slices.Equal(got, want) {
		t.Errorf("protection_break_actions %v, want %v", got, want)
	}
	ah := obj(r["anti_harassment"])
	if paramNum(t, ah["window_ms_ref"]) != 30*60*1000 || paramNum(t, ah["kill_count_ref"]) != 3 || str(ah["relief"]) == "" {
		t.Errorf("anti_harassment %v", ah)
	}
	// every scene rule points at a real row now (CFG-CHK-001 warning cleared)
	for _, s := range table(t, "pk/scene_rules") {
		if str(s["respawn_rule_id"]) != str(r["id"]) {
			t.Errorf("scene %v respawn_rule_id %v, want %v", s["id"], s["respawn_rule_id"], r["id"])
		}
	}
}

func TestP1D01AccountNamesAndSlots(t *testing.T) {
	names := table(t, "account/names")
	if len(names) != 1 {
		t.Fatalf("names has %d rows", len(names))
	}
	n := names[0]
	if ival(t, n["name_min_chars"]) != 2 || ival(t, n["name_max_chars"]) != 8 {
		t.Errorf("name length %v..%v, want 2..8 (15§3.1)", n["name_min_chars"], n["name_max_chars"])
	}
	words := strs(n["impersonation_words"])
	if len(words) == 0 || len(words) > 20 {
		t.Errorf("minimal word list has %d entries; the full list is injected by the environment (DEC-2026-106③)", len(words))
	}
	for _, w := range []string{"官方", "客服", "管理员", "系统", "GM"} {
		if !slices.Contains(words, w) {
			t.Errorf("impersonation word %q missing", w)
		}
	}
	classes := strs(n["forbidden_char_classes"])
	if len(classes) == 0 {
		t.Error("no forbidden character classes")
	}
	if str(n["full_wordlist_source"]) != "ENVIRONMENT" {
		t.Errorf("full_wordlist_source %v", n["full_wordlist_source"])
	}
	for k := range n {
		if strings.Contains(k, "sensitive") || strings.Contains(k, "blocklist") {
			t.Errorf("field %s: the full sensitive-word list must not be in the repository", k)
		}
	}
	slots := table(t, "account/slots")
	if len(slots) != 1 || ival(t, slots[0]["default_slots_count"]) != 4 || ival(t, slots[0]["max_slots_count"]) != 8 {
		t.Errorf("slots %v, want default 4 max 8 (15§3.1)", slots)
	}
}

// web/src/net/reconnect-policy.json is checked against WORLD-NET-V1.
func TestP1D01ReconnectPolicyMatchesWorldNet(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "web", "src", "net", "reconnect-policy.json"))
	if err != nil {
		t.Fatal(err)
	}
	var p map[string]any
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	net := paramSetOf(t, "WORLD-NET-V1")
	want := map[string]string{
		"baseDelayMs": "net.reconnect_base_delay_ms", "maxDelayMs": "net.reconnect_max_delay_ms",
		"maxAttempts": "net.reconnect_max_attempts", "jitterBps": "net.reconnect_jitter_bps",
		"handshakeTimeoutMs": "net.reconnect_handshake_timeout_ms",
	}
	for field, key := range want {
		f, ok := p[field].(float64)
		if !ok || int64(f) != net[key].(int64) {
			t.Errorf("reconnect-policy.json %s = %v, WORLD-NET-V1 %s = %v", field, p[field], key, net[key])
		}
	}
	if _, old := p["jitterRatio"]; old {
		t.Error("reconnect-policy.json still has jitterRatio")
	}
}
