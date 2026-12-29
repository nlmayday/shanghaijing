package check

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// P1-S02 completion: the full check registry (what make data-check runs)
// passes on empty data and on a minimal sample of the P1 runtime tables and
// parameter sets, and rejects a wrong unit or a missing key.

func p1s02Params(f *fixture) {
	f.paramSet("world", "WORLD-RUNTIME-V1", map[string]any{
		"world_runtime.tick_hz":                                    p("_hz", int64(20)),
		"world_runtime.snapshot_interval_ms":                       p("_ms", int64(60000)),
		"world_runtime.aoi_enter_radius_m":                         p("_m", int64(40)),
		"world_runtime.aoi_leave_radius_m":                         p("_m", int64(44)),
		"world_runtime.zone_queue_cap":                             p("_count", int64(1024)),
		"world_runtime.spawn_clearance_m":                          p("_m", int64(1)),
		"world_runtime.spawn_safe_zone_margin_m":                   p("_m", int64(5)),
		"world_runtime.spawn_max_attempts":                         p("_count", int64(32)),
		"world_runtime.downlink_tick_budget_bytes":                 p("_bytes", int64(2048)),
		"world_runtime.aggro_decay_per_s_bps":                      p("_bps", int64(200)),
		"world_runtime.aggro_hysteresis_bps":                       p("_bps", int64(1000)),
		"world_runtime.threat_heal_bps":                            p("_bps", int64(5000)),
		"world_runtime.threat_damage_taken_bps":                    p("_bps", int64(2500)),
		"world_runtime.leash_return_ms":                            p("_ms", int64(3000)),
		"world_runtime.stuck_detect_ms":                            p("_ms", int64(3000)),
		"world_runtime.repath_interval_ms":                         p("_ms", int64(500)),
		"world_runtime.ai_decision_budget_per_tick":                p("_count", int64(64)),
		"world_runtime.mob_spread_slots":                           p("_count", int64(8)),
		"world_runtime.mob_spread_ring_bps":                        p("_bps", int64(8000)),
		"world_runtime.body_radius_m":                              p("_m", yamlx.Decimal("0.5")),
		"world_runtime.body_radius_monster_m":                      p("_m", yamlx.Decimal("0.5")),
		"world_runtime.cast_input_buffer_ms":                       p("_ms", int64(150)),
		"world_runtime.dev_downlink_tick_budget_bytes":             p("_bytes", int64(4096)),
		"world_runtime.gm_spawn_max_count":                         p("_count", int64(50)),
		"world_runtime.gm_spawn_tuning_alive_max":                  p("_count", int64(60)),
		"world_runtime.gm_spawn_tuning_respawn_scale_min_ratio_fp": p("_ratio_fp", int64(500)),
		"world_runtime.gm_spawn_tuning_respawn_scale_max_ratio_fp": p("_ratio_fp", int64(100000)),
		"world_runtime.hp_regen_delay_ms":                          p("_ms", int64(5000)),
		"world_runtime.hp_regen_per_s_bps":                         p("_bps", int64(200)),
		"world_runtime.hp_regen_safe_zone_per_s_bps":               p("_bps", int64(500)),
		"world_runtime.hp_regen_interval_ms":                       p("_ms", int64(1000)),
		"world_runtime.hp_regen_low_realm_bonus_per_s_bps":         p("_bps", int64(300)),
		"world_runtime.hp_regen_low_realm_max_node":                p("_count", int64(4)),
		"world_runtime.claim_resync_drops":                         p("_count", int64(5)),
		"world_runtime.claim_resync_ms":                            p("_ms", int64(1000)),
	})
	f.paramSet("account", "ACCOUNT-AUTH-RATE-V1", map[string]any{
		"account.fail_window_ms": p("_ms", int64(900000)), "account.fail_count": p("_count", int64(5)),
		"account.lockout_ms":    p("_ms", int64(900000)),
		"device.rate_window_ms": p("_ms", int64(60000)), "device.rate_count": p("_count", int64(10)),
		"device.burst_count": p("_count", int64(10)),
		"ip.rate_window_ms":  p("_ms", int64(60000)), "ip.rate_count": p("_count", int64(30)),
		"ip.burst_count":        p("_count", int64(30)),
		"ip.register_window_ms": p("_ms", int64(3600000)), "ip.register_count": p("_count", int64(10)),
	})
	f.paramSet("govern", "GOVERN-ANTI-CHEAT-RULES-V1", map[string]any{"move_speed_source": p("_mm_s", int64(8000))})
	f.use("govern/anti_cheat_rules")
}

func p(typ string, v any) map[string]any { return map[string]any{"type": typ, "value": v} }

func blockingText(rep Report) string {
	var b strings.Builder
	for _, r := range rep.Results {
		if r.Failed() {
			b.WriteString(r.ID + ": " + findingsText(r.Findings))
		}
	}
	return b.String()
}

func TestP1S02EmptyDataPasses(t *testing.T) {
	if rep := newFixture(t).report(); rep.Blocking() {
		t.Fatalf("empty data/config blocked:\n%s", blockingText(rep))
	}
}

func TestP1S02MinimalSamplePasses(t *testing.T) {
	f := newFixture(t)
	p1s02Params(f)
	rep := f.report()
	if rep.Blocking() {
		t.Fatalf("minimal P1-S02 sample blocked:\n%s", blockingText(rep))
	}
	snap, _ := f.build()
	if _, ok := snap.ParamSet("WORLD-RUNTIME-V1"); !ok {
		t.Fatal("WORLD-RUNTIME-V1 not in the snapshot")
	}
}

func TestP1S02WrongUnitRejected(t *testing.T) {
	cases := map[string]func(f *fixture){
		"_s type on a _ms key": func(f *fixture) {
			f.params["account/params/ACCOUNT-AUTH-RATE-V1.yaml"]["params"].(map[string]any)["account.lockout_ms"] = p("_s", int64(900))
		},
		"missing ip dimension key": func(f *fixture) {
			delete(f.params["account/params/ACCOUNT-AUTH-RATE-V1.yaml"]["params"].(map[string]any), "ip.burst_count")
		},
		"aoi radius off grid": func(f *fixture) {
			f.params["world/params/WORLD-RUNTIME-V1.yaml"]["params"].(map[string]any)["world_runtime.aoi_enter_radius_m"] = p("_m", yamlx.Decimal("40.2"))
		},
		"runtime set filed under account": func(f *fixture) {
			f.params["account/params/WORLD-RUNTIME-V1.yaml"] = f.params["world/params/WORLD-RUNTIME-V1.yaml"]
			delete(f.params, "world/params/WORLD-RUNTIME-V1.yaml")
		},
		"anti-cheat without speed windows": func(f *fixture) {
			delete(f.row("govern/anti_cheat_rules", 0), "speed_windows")
		},
	}
	for name, mutate := range cases {
		f := newFixture(t)
		p1s02Params(f)
		mutate(f)
		if rep := f.report(); !rep.Blocking() {
			t.Errorf("%s: not rejected", name)
		}
	}
}
