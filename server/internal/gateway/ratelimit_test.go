package gateway

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
)

// A bucket starts full, gives burst tokens at one instant, then refills at
// rate per second linearly per millisecond, never above burst; time going
// backwards adds nothing.
func TestTokenBucket(t *testing.T) {
	b := newTokenBucket(20, 30)
	n := drain(&b, 1000)
	if n != 30 {
		t.Fatalf("burst %d, want 30", n)
	}
	if b.allow(1049) { // 49 ms × 20/s = 0.98 token
		t.Error("token before 50 ms")
	}
	if !b.allow(1050) || b.allow(1050) {
		t.Error("50 ms should give exactly one token")
	}
	if b.allow(900) {
		t.Error("backwards time refilled")
	}
	n = drain(&b, 100000)
	if n != 30 {
		t.Errorf("refill capped at %d, want 30", n)
	}
}

// The violation window trips when count hits fall inside window_ms, not
// when they are spread wider.
func TestViolationWindow(t *testing.T) {
	v := newViolationWindow(bind.SpeedWindow{Window: 60000, RejectCount: 3})
	if c, trip := v.hit(0); c != 1 || trip {
		t.Fatalf("first hit %d %v", c, trip)
	}
	v.hit(30000)
	if c, trip := v.hit(60000); c != 2 || trip { // the hit at 0 left the window
		t.Errorf("spread hits %d %v", c, trip)
	}
	if c, trip := v.hit(60001); c != 3 || !trip {
		t.Errorf("three within 60 s: %d %v", c, trip)
	}
}

// The MOVE and CAST buckets are required and actions must be DROP or REJECT.
func TestRateRulesValidation(t *testing.T) {
	if _, err := newRateRules(testAntiCheat); err != nil {
		t.Fatalf("formal rules refused: %v", err)
	}
	noCast := testAntiCheat
	noCast.RateBuckets = testAntiCheat.RateBuckets[:1]
	badAction := testAntiCheat
	badAction.RateBuckets = append([]bind.RateBucket{{CommandClass: "MOVE", RatePerSec: 20, Burst: 30, Action: "BAN"}},
		testAntiCheat.RateBuckets[1:]...)
	noWindow := testAntiCheat
	noWindow.RateViolation = bind.SpeedWindow{}
	for name, ac := range map[string]bind.AntiCheat{"no CAST": noCast, "bad action": badAction, "no window": noWindow} {
		if _, err := newRateRules(ac); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// BenchmarkRateLimit is one bucket check on the upstream path (P1-B08
// completion standard: at most 200 ns).
func BenchmarkRateLimit(b *testing.B) {
	l := newConnLimits(mustRules(b), 60)
	bucket := l.buckets[classMove]
	now := int64(0)
	b.ReportAllocs()
	for b.Loop() {
		now += 50
		bucket.allow(now)
	}
}

// drain takes tokens at nowMs until refused (at most 1000).
func drain(b *tokenBucket, nowMs int64) int {
	n := 0
	for n < 1000 && b.allow(nowMs) {
		n++
	}
	return n
}

func mustRules(b *testing.B) rateRules {
	r, err := newRateRules(testAntiCheat)
	if err != nil {
		b.Fatal(err)
	}
	return r
}
