package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/ai"
)

// Trial-play reports on build a3ae9dbe (A-line follow-up of P1-A14/A15).

// formalAIRules are the monster rules as the formal WORLD-RUNTIME-V1 binds
// them: the body floor (0.5 m + 0.5 m) and chase spreading on.
var formalAIRules = ai.Rules{
	Threat:    combat.ThreatParams{DecayBPS: 200, DecayInterval: 1000, SwitchBPS: 1000},
	OutOfZone: 3000, Stuck: 3000, Repath: 500, Budget: 64,
	Contact: 1000,
	Spread:  ai.Spread{Slots: 8, Ring: 8000, Min: 1000},
}

// Trial play: a fox stood 0.7 m from the player (body floor 1 m). A
// single monster that walks up to a standing player stops no closer than
// the two body radii, at every tick.
func TestLoneMonsterStopsOutsideBodiesTrialPlay(t *testing.T) {
	rules := formalAIRules
	r := newAIRig(t, aiOpts{rules: &rules})
	r.place(r.pl, -7000, 0)
	near := int64(1 << 62)
	for range 80 {
		r.tick()
		near = min(near, isqrt(geom.Dist2(r.mob.Move.Pos(), r.pl.Move.Pos())))
	}
	if len(r.damageBy(r.mob.ID, 0)) == 0 {
		t.Fatal("the monster never reached the player")
	}
	if near < int64(rules.Contact) {
		t.Fatalf("monster stopped %d mm from a standing player, floor %d", near, rules.Contact)
	}
}

// Trial play, the measured scene: the player walks off with WASD and
// stops, again and again, while the monster chases (the player never walks
// towards it). Only the monster closes in, so it never comes closer than
// the two body radii.
func TestChasingMonsterKeepsBodiesApartTrialPlay(t *testing.T) {
	for _, angle := range []uint32{180_000, 90_000, 135_000} { // straight away, sideways, diagonal
		rules := formalAIRules
		r := newAIRig(t, aiOpts{rules: &rules})
		setStat(r.pl, attr.StatMoveSpeed, 2000) // slower than the 3 m/s fox
		r.place(r.pl, -5000, 0)
		r.ticks(40) // the monster closes in and bites the standing player
		start := r.pl.Move.Pos()
		near := int64(1 << 62)
		var seq uint32 = 100
		for i := range 200 {
			var cmds []*pb.Envelope
			switch i % 40 {
			case 0:
				seq++
				cmds = append(cmds, &pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: dir(seq, angle)}})
			case 20:
				seq++
				cmds = append(cmds, &pb.Envelope{Payload: &pb.Envelope_MoveStop{MoveStop: &pb.MoveStop{Seq: seq}}})
			}
			r.tick(cmds...)
			near = min(near, isqrt(geom.Dist2(r.mob.Move.Pos(), r.pl.Move.Pos())))
		}
		if geom.Dist2(start, r.pl.Move.Pos()) < 4000*4000 || len(r.damageBy(r.mob.ID, 0)) < 2 {
			t.Fatalf("angle %d: not the reported scene (player walked from %v to %v, bites %d)",
				angle, start, r.pl.Move.Pos(), len(r.damageBy(r.mob.ID, 0)))
		}
		if near < int64(rules.Contact) {
			t.Errorf("angle %d: chasing monster came %d mm close to a player walking off, floor %d", angle, near, rules.Contact)
		}
	}
}

// isqrt is ⌊√v⌋ for the test's distances.
func isqrt(v int64) int64 {
	if v <= 0 {
		return 0
	}
	x := int64(1)
	for x*x <= v {
		x <<= 1
	}
	lo, hi := x>>1, x
	for lo+1 < hi {
		m := (lo + hi) / 2
		if m*m <= v {
			lo = m
		} else {
			hi = m
		}
	}
	return lo
}
