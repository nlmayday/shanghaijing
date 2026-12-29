package resolve_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// A shared hit (P2-A06): the protected target's settlement with its
// transfer step, then the transferred hit on the protector, allocate
// nothing with non-allocating streams; the protected Detail survives the
// transfer (the transfer has buffers of its own).
func TestSharedHitAllocs(t *testing.T) {
	hs := &heldStreams{s: [3]*rng.Source{rng.NewCombat(1, 1, "a"), rng.NewCombat(1, 1, "b"), rng.NewCombat(1, 1, "c")}}
	r := newResolver(t, hs)
	in, guard := sharedInput()
	step := func() {
		in.Target.Combat.HP, guard.Combat.HP = 100_000, 100_000
		d, err := r.Resolve(in)
		if err != nil {
			t.Fatal(err)
		}
		final := d.Hit.Steps[len(d.Hit.Steps)-1]
		g, err := r.Transfer(resolve.TransferInput{EventID: d.EventID, HitSeq: d.HitSeq, Attacker: d.Attacker, Target: guard,
			Scene: combat.ScenePVE, Amount: d.Applied.Transferred})
		if err != nil {
			t.Fatal(err)
		}
		if d.Applied.Transferred == 0 || g.Applied.HPDamage != d.Applied.Transferred || d.Hit.Steps[len(d.Hit.Steps)-1] != final ||
			!g.Transfer || g.Hit.Blocked || g.Applied.Transferred != 0 {
			t.Fatalf("shared hit %+v, transfer %+v", d.Applied, g)
		}
	}
	step()
	if a := testing.AllocsPerRun(200, step); a != 0 {
		t.Fatalf("%v allocations per shared hit, want 0", a)
	}
}

func sharedInput() (resolve.Input, *entity.Entity) {
	in := resolve.Input{EventID: 1, HitSeq: 1, Attacker: tcAttacker(map[attr.StatID]int64{attr.StatCritChance: 2000}),
		Target: ent(2, 100, map[attr.StatID]int64{attr.StatDef: 60}), Contract: &tcSkill, Scene: combat.ScenePVE, TransferBPS: 2500}
	return in, ent(3, 100, map[attr.StatID]int64{attr.StatDef: 60})
}

func BenchmarkResolveSharedHit(b *testing.B) {
	r := newResolver(b, nil)
	in, guard := sharedInput()
	b.ReportAllocs()
	for b.Loop() {
		in.EventID++
		in.Target.Combat.HP, guard.Combat.HP = 100_000, 100_000
		d, err := r.Resolve(in)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := r.Transfer(resolve.TransferInput{EventID: d.EventID, HitSeq: d.HitSeq, Attacker: d.Attacker, Target: guard,
			Scene: combat.ScenePVE, Amount: d.Applied.Transferred}); err != nil {
			b.Fatal(err)
		}
	}
}
