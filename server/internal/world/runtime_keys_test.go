package world

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/ai"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

// The formal wiring reads the spawn placement, the downlink budget and the
// monster AI parameters from WORLD-RUNTIME-V1 (DEC-2026-135①, 136①), not
// from code constants.
func TestRuntimeReadsWorldRuntimeKeys(t *testing.T) {
	rt := formalRuntime(t, Options{})
	// Safe-zone margin 18 m (ISS-304, 03_content/10§7 item 7).
	if rt.place != (spawn.Placement{Clearance: 1000, SafeMargin: 18_000, Attempts: 32}) {
		t.Errorf("placement %+v", rt.place)
	}
	// The test environment takes the dev downlink budget (P1-S07,
	// DEC-2026-148③); formal environments the formal one.
	if rt.budget != 4096 {
		t.Errorf("dev downlink budget %d, want 4096", rt.budget)
	}
	for _, env := range []string{"staging", "production"} {
		if f := formalRuntime(t, Options{Environment: env}); f.budget != 2048 {
			t.Errorf("%s downlink budget %d, want 2048", env, f.budget)
		}
	}
	if rt.inputBuffer != 150 {
		t.Errorf("cast input buffer %d, want 150", rt.inputBuffer)
	}
	want := ai.Rules{Threat: combat.ThreatParams{DecayBPS: 200, DecayInterval: 1000, SwitchBPS: 1000, HealBPS: 5000, TakenBPS: 2500}, // threat weights 10 §4 (P2-A06)
		OutOfZone: 3000, Stuck: 3000, Repath: 500, Budget: 64,
		Spread: ai.Spread{Slots: 8, Ring: 8000, Min: 1000}, Contact: 1000,
		Phases: [ai.MaxPhaseThresholds]num.BPS{7000, 3500}} // 10 §5 boss phases (ISS-316)
	if rt.aiRules != want {
		t.Errorf("ai rules %+v, want %+v", rt.aiRules, want)
	}
	// Spawn pools take the active templates (m101–m103 active since
	// DEC-2026-135②) and respawn points carry their name keys (A15).
	if _, ok := rt.tpls["m101"]; !ok {
		t.Error("active m101 template missing")
	}
	if rp := rt.maps["w01"].in.Map.RespawnPoints(); len(rp) == 0 || rp[0].NameKey != "loc.world.respawn.respawn_qh" {
		t.Errorf("respawn points %+v", rp)
	}
}
