package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// testResend is the resend threshold of the combat state tests.
const testResend = 1000

func newSelfCombatRig(t *testing.T) *castRig {
	t.Helper()
	_, b, _ := combatKit(t)
	res, err := resolve.New(resolve.Config{Combat: b.Combat.Params, Attr: b.Attr.Params})
	if err != nil {
		t.Fatal(err)
	}
	rules := session.Rules{PVE: 5000, PVP: 10000, Resend: testResend}
	r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01", Resolver: res, Session: &rules})
	setStat(r.pl, attr.StatAtkMin, 100)
	setStat(r.pl, attr.StatAtkMax, 100)
	setStat(r.dummy, attr.StatDef, 60)
	r.dummy.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
	return r
}

func combatStates(list []*pb.Envelope) []*pb.SelfCombatState {
	var out []*pb.SelfCombatState
	for _, u := range updates(list) {
		for _, e := range u.GetEvents() {
			if c := e.GetSelfCombatState(); c != nil {
				out = append(out, c)
			}
		}
	}
	return out
}

// P2-S07f: entering combat sends SelfCombatState once to the player only
// (in_combat, absolute leave moment); an extension under the threshold
// sends nothing; one past it resends; leaving sends in_combat false.
func TestSelfCombatStateEvents(t *testing.T) {
	r := newSelfCombatRig(t)
	t0 := r.at() + 50
	r.tick(r.submit("qmj_a0", r.dummy.ID)) // the cast submit engages at t0
	got := combatStates(r.fr.takeFor("c9"))
	if len(got) != 1 || !got[0].GetInCombat() || got[0].GetLeavesCombatAtUnixMs() != int64(t0)+5000 {
		t.Fatalf("enter: %v, want one in_combat leaving at %d", got, int64(t0)+5000)
	}
	// The hit lands 100 ms later: the leave moment moves 100 ms (< 1000), no event.
	r.ticks(2)
	if r.pl.Combat.State.Until != t0+100+5000 {
		t.Fatalf("until %d after the hit, want %d", r.pl.Combat.State.Until, t0+100+5000)
	}
	if got := combatStates(r.fr.take()); len(got) != 0 {
		t.Fatalf("extension under the threshold sent %v", got)
	}
	// Two seconds later a second attack moves it ≥ 1000 ms: one resend.
	for r.at() < t0+2000-50 {
		r.tick()
	}
	r.fr.take()
	t1 := r.at() + 50
	r.tick(r.submit("qmj_a0", r.dummy.ID))
	frames := r.fr.list
	conns := r.fr.conns
	r.fr.take()
	var mine, peers []*pb.Envelope
	for i, env := range frames {
		switch conns[i] {
		case "c9":
			mine = append(mine, env)
		case "c8":
			peers = append(peers, env)
		}
	}
	got = combatStates(mine)
	if len(got) != 1 || !got[0].GetInCombat() || got[0].GetLeavesCombatAtUnixMs() != int64(t1)+5000 {
		t.Fatalf("extension past the threshold: %v, want one leaving at %d", got, int64(t1)+5000)
	}
	if p := combatStates(peers); len(p) != 0 {
		t.Fatalf("onlooker got the private combat state %v", p)
	}
	// Run out the window: exactly one leave event, in_combat false.
	var left []*pb.SelfCombatState
	for range 200 {
		r.tick()
		left = append(left, combatStates(r.fr.takeFor("c9"))...)
	}
	if r.sc.InCombat(r.pl) {
		t.Fatal("still in combat")
	}
	inCount, outCount := 0, 0
	for _, c := range left {
		if c.GetInCombat() {
			inCount++
		} else {
			outCount++
			if c.GetLeavesCombatAtUnixMs() != 0 {
				t.Errorf("leave event carries leaves_at %d, want 0", c.GetLeavesCombatAtUnixMs())
			}
		}
	}
	// The second attack's hit (100 ms after t1) is under the threshold.
	if inCount != 0 || outCount != 1 {
		t.Fatalf("after the last attack: %d in, %d out events, want 0 and 1", inCount, outCount)
	}
}

// The effect phase with a player in combat and nothing changing sends no
// combat state and allocates nothing (AGENTS.md §5 hot path).
func TestSelfCombatStateIdleAllocs(t *testing.T) {
	r := newSelfCombatRig(t)
	r.tick(r.submit("qmj_a0", r.dummy.ID))
	r.ticks(2)
	r.fr.take()
	r.pl.Combat.State.Until = 1 << 50 // never expires during the run
	r.pl.Combat.State.Last = 1<<50 - 5000
	seq := r.n
	allocs := testing.AllocsPerRun(100, func() {
		seq++
		r.sc.Phase(zone.Tick{Seq: seq, At: num.Millis(seq * 50)}, zone.PhaseEffects)
	})
	if allocs != 0 {
		t.Fatalf("effect phase in combat: %.1f allocs", allocs)
	}
}

// BenchmarkEffectsInCombat is the effect phase of one tick with a player
// in combat whose leave moment does not change.
func BenchmarkEffectsInCombat(b *testing.B) {
	r := newSelfCombatRigB(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.sc.Phase(zone.Tick{Seq: uint64(i) + r.n + 1, At: num.Millis(uint64(i)+r.n+1) * 50}, zone.PhaseEffects)
	}
}

func newSelfCombatRigB(b *testing.B) *castRig {
	b.Helper()
	_, kit, _ := combatKit(b)
	res, err := resolve.New(resolve.Config{Combat: kit.Combat.Params, Attr: kit.Attr.Params})
	if err != nil {
		b.Fatal(err)
	}
	rules := session.Rules{PVE: 5000, PVP: 10000, Resend: testResend}
	r := newCastRigOn(b, flat{}, cast.Config{}, scene.Config{MapID: "w01", Resolver: res, Session: &rules})
	r.pl.Combat.State.Active, r.pl.Combat.State.Last, r.pl.Combat.State.Until = true, 1<<50-5000, 1<<50
	return r
}
