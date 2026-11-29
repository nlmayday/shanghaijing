package formal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// ISS-154: the new-character spawn is a map and a player spawn point of that
// map, by ID only (DEC-2026-107); data-check resolves them (CFG-X-MAP-REFS).
func TestISS154NewCharacterSpawnFormal(t *testing.T) {
	got := paramSetOf(t, "NEW-CHARACTER-SPAWN-V1")
	want := map[string]string{"new_character_spawn.map_id": "w01", "new_character_spawn.spawn_point_id": "spawn_qh"}
	if len(got) != len(want) {
		t.Errorf("%d keys, want %d: %v", len(got), len(want), got)
	}
	for k, v := range want {
		if s, ok := got[k].(string); !ok || s != v {
			t.Errorf("%s = %v, want %s", k, got[k], v)
		}
	}
}

// ISS-150: account name and password lengths and the Argon2id parameters.
func TestISS150PasswordFormal(t *testing.T) {
	got := paramSetOf(t, "ACCOUNT-PASSWORD-V1")
	want := map[string]int64{
		"account_name.chars_min_count": 4, "account_name.chars_max_count": 20,
		"password.chars_min_count": 8, "password.chars_max_count": 64,
		"argon2.memory_bytes": 19922944, "argon2.time_count": 2, "argon2.threads_count": 1,
		"argon2.salt_bytes": 16, "argon2.key_bytes": 32,
	}
	if len(got) != len(want) {
		t.Errorf("%d keys, want %d", len(got), len(want))
	}
	for k, v := range want {
		if n, ok := got[k].(int64); !ok || n != v {
			t.Errorf("%s = %v, want %d", k, got[k], v)
		}
	}
}

// ISS-151②: web/src/world/predict/predict-config.json holds a temporary copy
// of anti_cheat_rules.client_correction_m; remove this test with the copy once
// the handshake delivers the threshold.
func TestISS151PredictCorrectionThresholdMatches(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "web", "src", "world", "predict", "predict-config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var p map[string]any
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	want := milli(t, antiCheatRow(t)["client_correction_m"])
	f, ok := p["correctionThresholdMm"].(float64)
	if !ok || int64(f) != want {
		t.Errorf("predict-config.json correctionThresholdMm = %v, anti_cheat_rules.client_correction_m = %d mm", p["correctionThresholdMm"], want)
	}
}

// DEC-2026-108: session, connection-ticket and takeover lifetimes.
func TestDEC108SessionFormal(t *testing.T) {
	ps, ok := snap(t).ParamSet("ACCOUNT-SESSION-V1")
	if !ok {
		t.Fatal("ACCOUNT-SESSION-V1 not in data/config/account/params")
	}
	want := map[string]int64{
		"session.ttl_ms": 7 * 24 * 60 * 60 * 1000, "ticket.ttl_ms": 60 * 1000, "takeover.ttl_ms": 120 * 1000,
	}
	if len(ps.Params) != len(want) {
		t.Errorf("%d parameters, want %d", len(ps.Params), len(want))
	}
	for k, v := range want {
		got, ok := ps.Params[k].Value.(int64)
		if !ok || got != v {
			t.Errorf("%s = %v, want %d", k, ps.Params[k].Value, v)
		}
	}
}

// P1-S02: the formal login rate-limit parameter row (DEC-2026-106②).
func TestP1S02AuthRateFormal(t *testing.T) {
	ps, ok := snap(t).ParamSet("ACCOUNT-AUTH-RATE-V1")
	if !ok {
		t.Fatal("ACCOUNT-AUTH-RATE-V1 not in data/config/account/params")
	}
	if ps.Status != "active" {
		t.Errorf("status %q, want active", ps.Status)
	}
	want := map[string]int64{
		"account.fail_window_ms": 15 * 60 * 1000, "account.fail_count": 5, "account.lockout_ms": 15 * 60 * 1000,
		"device.rate_window_ms": 60 * 1000, "device.rate_count": 10, "device.burst_count": 10,
		"ip.rate_window_ms": 60 * 1000, "ip.rate_count": 30, "ip.burst_count": 30,
		"ip.register_window_ms": 60 * 60 * 1000, "ip.register_count": 10,
	}
	if len(ps.Params) != len(want) {
		t.Errorf("%d parameters, want %d (no penalty keys)", len(ps.Params), len(want))
	}
	for k, v := range want {
		got, ok := ps.Params[k].Value.(int64)
		if !ok || got != v {
			t.Errorf("%s = %v, want %d", k, ps.Params[k].Value, v)
		}
	}
}
