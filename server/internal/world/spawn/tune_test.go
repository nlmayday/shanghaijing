package spawn_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

// kill marks every n-th living monster dead (n = 1: all).
func kill(ents *entity.Table, n int) {
	for i, e := range monsters(ents) {
		if i%n == 0 {
			e.Alive = false
		}
	}
}

func alive(ents *entity.Table) int {
	n := 0
	for _, e := range monsters(ents) {
		if e.Alive {
			n++
		}
	}
	return n
}

// SetSpawnTuning (P1-S07): a raised alive limit fills at once, a lowered
// one removes nobody but refills only up to it, and the respawn scale
// stretches or shortens the respawn window.
func TestTuneAliveLimitAndRespawnScale(t *testing.T) {
	s := newSpawner(t, testPool())
	ents := entity.NewTable()
	s.Step(0, ents)
	got, ok := s.Tune("pool_a", 30, 0)
	if !ok || got != (spawn.Tuning{AliveLimit: 30, RespawnScale: num.RatioScale}) {
		t.Fatalf("tune to 30: %+v %v", got, ok)
	}
	for at := num.Millis(50); at <= 1000; at += 50 {
		s.Step(at, ents)
	}
	if n := alive(ents); n != 30 {
		t.Fatalf("raised to 30: %d alive", n)
	}
	if _, ok := s.Tune("pool_a", 10, 0); !ok {
		t.Fatal("tune to 10 refused")
	}
	s.Step(1050, ents)
	if n := alive(ents); n != 30 {
		t.Fatalf("lowered to 10: %d alive right away, want the 30 kept", n)
	}
	kill(ents, 1)
	for at := num.Millis(1100); at <= 20_000; at += 50 {
		s.Step(at, ents)
	}
	if n := alive(ents); n != 10 {
		t.Fatalf("after all died under limit 10: %d alive", n)
	}
	// Half the respawn window: replacements within [4 s, 6 s].
	if got, _ := s.Tune("pool_a", 0, 5000); got != (spawn.Tuning{AliveLimit: 10, RespawnScale: 5000}) {
		t.Fatalf("scale: %+v", got)
	}
	kill(ents, 1)
	for at := num.Millis(20_050); at < 24_050; at += 50 {
		s.Step(at, ents)
	}
	if n := alive(ents); n != 0 {
		t.Fatalf("%d respawned before 4 s at half scale", n)
	}
	for at := num.Millis(24_050); at <= 26_050; at += 50 {
		s.Step(at, ents)
	}
	if n := alive(ents); n != 10 {
		t.Fatalf("%d respawned by 6 s at half scale, want 10", n)
	}
	if _, ok := s.Tune("nope", 5, 0); ok {
		t.Error("unknown pool tuned")
	}
}
