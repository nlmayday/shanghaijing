package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-F03 合同变更 capabilities on the hot path: reading layers for a
// ModStacks modifier, and an early settlement with its pipeline pass.

var f03Mods = []api.HitMod{{Effect: "bcd_d1_detonate", Use: api.ModStacks}}

func BenchmarkModStacksRead(b *testing.B) {
	r := newBehaveRig(b, behaveOpts{})
	scene.PoisonForBench(r.pl, r.dummy)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := r.sc.HitModsForBench(f03Mods, r.pl, r.dummy); err != nil {
			b.Fatal(err)
		}
	}
}

func TestModStacksReadAllocs(t *testing.T) {
	r := newBehaveRig(t, behaveOpts{})
	scene.PoisonForBench(r.pl, r.dummy)
	var steps []api.HitModStep
	read := func() { steps, _ = r.sc.HitModsForBench(f03Mods, r.pl, r.dummy) }
	read()
	if a := testing.AllocsPerRun(200, read); a != 0 {
		t.Fatalf("ModStacks read allocates %v times", a)
	}
	if len(steps) != 1 || steps[0].Stacks != 3 || r.dummy.StacksOf("poison_dot", 0) != 3 {
		t.Fatalf("steps %+v, layers left %d", steps, r.dummy.StacksOf("poison_dot", 0))
	}
}

// The whole early settlement with the damage pipeline pass (resolver,
// combat log of the test rig included).
func BenchmarkSettleDotPipeline(b *testing.B) {
	r := newBehaveRig(b, behaveOpts{})
	r.dummy.Combat.HP = 1 << 40
	b.ReportAllocs()
	for b.Loop() {
		scene.PoisonForBench(r.pl, r.dummy)
		if _, err := r.sc.SettleDotsForBench(zone.Tick{At: 100}, r.pl, r.dummy, "bcd_du_lianqi", 5000); err != nil {
			b.Fatal(err)
		}
		*r.log = (*r.log)[:0]
	}
}

// The baseline: one ordinary tick of the same damage over time through
// the same rig.
func BenchmarkDotTickPipeline(b *testing.B) {
	r := newBehaveRig(b, behaveOpts{})
	r.dummy.Combat.HP = 1 << 40
	scene.PoisonForBench(r.pl, r.dummy)
	b.ReportAllocs()
	for b.Loop() {
		r.sc.DotTickForBench(zone.Tick{At: 100}, r.dummy)
		*r.log = (*r.log)[:0]
	}
}
