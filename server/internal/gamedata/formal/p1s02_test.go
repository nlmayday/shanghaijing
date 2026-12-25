package formal

import "testing"

// ISS-151② / DEC-2026-120②: the predict-config.json copy of
// anti_cheat_rules.client_correction_m is gone; the gateway sends the bound
// value in the handshake (gateway TestHandshakeBindsCharacter), and
// TestP1D01AntiCheatRules still pins client_correction_m to 1000 mm.

// ISS-154: the new-character spawn is a map and a player spawn point of that
// map, by ID only (DEC-2026-107); data-check resolves them (CFG-X-MAP-REFS).
func TestISS154NewCharacterSpawnFormal(t *testing.T) {
	got := paramSetOf(t, "NEW-CHARACTER-SPAWN-V1")
	// ISS-321 (总指挥 2026-12-25): hub_map_id, the main city every character
	// has discovered from the start.
	want := map[string]string{"new_character_spawn.map_id": "w01", "new_character_spawn.spawn_point_id": "spawn_qh",
		"new_character_spawn.hub_map_id": "town01"}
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

// DEC-2026-108: session, connection-ticket and takeover lifetimes; P2-B16
// adds the delete re-verification token's lifetime (placeholder, ISS-310).
func TestDEC108SessionFormal(t *testing.T) {
	ps, ok := snap(t).ParamSet("ACCOUNT-SESSION-V1")
	if !ok {
		t.Fatal("ACCOUNT-SESSION-V1 not in data/config/account/params")
	}
	want := map[string]int64{
		"session.ttl_ms": 7 * 24 * 60 * 60 * 1000, "ticket.ttl_ms": 60 * 1000, "takeover.ttl_ms": 120 * 1000,
		"reverify.ttl_ms": 120 * 1000,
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
