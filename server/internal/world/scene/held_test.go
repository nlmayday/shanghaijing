package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ISS-273②（总指挥 2026-12-08）：放进 Held 的较弱实例还没生效，不发
// combat.effect.applied；强者到期、它接上时才发，到期时间是它自己的。
func TestHeldSlowIsAppliedWhenItTakesOver(t *testing.T) {
	r := keepRig(t)
	r.apply(t, r.pl, r.pl, "wly_f1_slow") // 30% for 4 s: the strong one
	weakEnd := r.at() + 60_000
	if err := r.sc.ApplyStatus(r.now(), r.peer, r.pl, "slow", 1, 60_000); err != nil {
		t.Fatal(err) // magnitude 0 from another source: held
	}
	if n := countApplied(r, "slow"); n != 0 {
		t.Fatalf("held slow sent %d combat.effect.applied", n)
	}
	r.ticks(4000/50 + 1)
	if n := countApplied(r, "slow"); n != 1 {
		t.Fatalf("taking over sent %d combat.effect.applied, want 1", n)
	}
	fx := r.pl.Combat.Effects
	if len(fx) != 1 || fx[0].Effect != "slow" || fx[0].ExpiresAt != weakEnd || len(r.pl.Combat.Held) != 0 {
		t.Fatalf("effective %+v held %+v, want the weak slow expiring at %d", fx, r.pl.Combat.Held, weakEnd)
	}
	// duration_ms is what is left of the weak slow's own time when it takes
	// over (its expiry stays; nothing restarts).
	for _, ev := range r.ev.named("combat.effect.applied") {
		if d := num.Millis(intField(ev, "duration_ms")); field(ev, "effect_id").Str == "slow" && (d <= 0 || d > 60_000-4000) {
			t.Fatalf("duration_ms %d, want the weak slow's remaining time", d)
		}
	}
}

func countApplied(r *castRig, effect string) int {
	n := 0
	for _, ev := range r.ev.named("combat.effect.applied") {
		if field(ev, "effect_id").Str == effect {
			n++
		}
	}
	return n
}
