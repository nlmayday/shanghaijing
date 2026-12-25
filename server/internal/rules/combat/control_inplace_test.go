package combat

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// P2-A02: the world loop keeps one ControlState per entity and applies
// controls to it in place. ApplyControlTo gives the same results as
// ApplyControl (TC-CC-001 sequence included) and, once an entity's group
// is known, allocates nothing.
func TestApplyControlToMatchesApplyControl(t *testing.T) {
	p := testParams(t)
	var pure, held ControlState
	at := num.Millis(0)
	for i, id := range []string{"STUN", "ROOT", "DAZE", "KNOCKBACK", "KNOCKUP", "ROOT", "FEAR", "KNOCKBACK"} {
		in := ControlInput{StatusID: id, Base: 1200, Tenacity: 2000, At: at}
		want, next, err := ApplyControl(p, in, pure)
		if err != nil {
			t.Fatal(err)
		}
		pure = next
		got, err := ApplyControlTo(p, in, &held)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("control %d %s: in place %+v, pure %+v", i, id, got, want)
		}
		at += 300
	}
	if held.LastKnockback != pure.LastKnockback || len(held.Groups) != len(pure.Groups) {
		t.Fatalf("state in place %+v, pure %+v", held, pure)
	}
}

func TestApplyControlToAllocatesNothing(t *testing.T) {
	p := testParams(t)
	var st ControlState
	if _, err := ApplyControlTo(p, ControlInput{StatusID: "STUN", Base: 1200}, &st); err != nil {
		t.Fatal(err)
	}
	at := num.Millis(0)
	n := testing.AllocsPerRun(100, func() {
		at += 20_000 // past the reset: every landing is a fresh 1.2 s stun
		if _, err := ApplyControlTo(p, ControlInput{StatusID: "STUN", Base: 1200, At: at}, &st); err != nil {
			t.Fatal(err)
		}
	})
	if n != 0 {
		t.Fatalf("ApplyControlTo allocates %.1f times per landing", n)
	}
}

func BenchmarkApplyControlTo(b *testing.B) {
	p := testParams(b)
	var st ControlState
	at := num.Millis(0)
	b.ReportAllocs()
	for b.Loop() {
		at += 500
		if _, err := ApplyControlTo(p, ControlInput{StatusID: "STUN", Base: 1200, Tenacity: 2000, At: at}, &st); err != nil {
			b.Fatal(err)
		}
	}
}

// §7.0.1 KNOCKBACK: the target is pushed straight away from the source by
// the distance; a source standing on the target pushes along its facing.
func TestKnockbackGoal(t *testing.T) {
	src, tgt := geom.Pt{X: 0, Y: 0}, geom.Pt{X: 3000, Y: 4000}
	if g := KnockbackGoal(src, tgt, 0, 1500); g != (geom.Pt{X: 3900, Y: 5200}) {
		t.Fatalf("away from the source: %v", g)
	}
	if g := KnockbackGoal(tgt, tgt, 90_000, 1500); g != (geom.Pt{X: 3000, Y: 5500}) {
		t.Fatalf("source on the target, facing +y: %v", g)
	}
}
