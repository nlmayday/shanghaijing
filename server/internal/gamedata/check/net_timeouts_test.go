package check

import "testing"

// DEC-2026-116: net.request_timeout_ms must be below net.disconnect_timeout_ms;
// data-check rejects equal or larger values.

func netFixture(t *testing.T, requestMs, disconnectMs int64) *fixture {
	f := newFixture(t)
	f.paramSet("world", "WORLD-NET-V1", map[string]any{
		"net.heartbeat_interval_ms":          p("_ms", int64(5000)),
		"net.disconnect_timeout_ms":          p("_ms", disconnectMs),
		"net.request_timeout_ms":             p("_ms", requestMs),
		"net.ws_max_frame_bytes":             p("_bytes", int64(16384)),
		"net.reconnect_base_delay_ms":        p("_ms", int64(1000)),
		"net.reconnect_max_delay_ms":         p("_ms", int64(15000)),
		"net.reconnect_max_attempts":         p("_count", int64(6)),
		"net.reconnect_jitter_bps":           p("_bps", int64(5000)),
		"net.reconnect_handshake_timeout_ms": p("_ms", int64(10000)),
		"net.ws_max_msgs_per_s":              p("_per_s", int64(60)),
	})
	return f
}

func TestDEC116RequestTimeoutBelowDisconnect(t *testing.T) {
	mustPass(t, netFixture(t, 10000, 15000).run(ExtraNetTimeouts))
}

func TestDEC116RequestTimeoutRejected(t *testing.T) {
	for name, ms := range map[string]int64{"equal": 15000, "larger": 20000} {
		t.Run(name, func(t *testing.T) {
			f := netFixture(t, ms, 15000)
			mustFail(t, f.run(ExtraNetTimeouts), ExtraNetTimeouts, "net.request_timeout_ms", "net.disconnect_timeout_ms")
			if rep := f.report(); !rep.Blocking() {
				t.Error("full registry did not block")
			}
		})
	}
}

func TestDEC116NoNetSetPasses(t *testing.T) {
	mustPass(t, newFixture(t).run(ExtraNetTimeouts))
}
