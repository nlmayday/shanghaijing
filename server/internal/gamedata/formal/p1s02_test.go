package formal

import "testing"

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
