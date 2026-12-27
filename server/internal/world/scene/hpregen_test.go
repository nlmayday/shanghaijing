package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// testHPRegen is DEC-2026-169 as entered (placeholders): 5 s after the last
// combat event, 2% of HP_MAX a second, 5% in a camp safe zone, applied in
// one-second pulses, the first one when the 5 s run out (ISS-258).
var testHPRegen = scene.HPRegen{Delay: 5000, Interval: 1000, Field: 200, SafeZone: 500}

// newHPRegenRig is a cast rig on safeFlat (safe zone west of safeEdge) with
// the combat state and the HP recovery; the swordsman stands outside the
// safe zone with half of its 1 000 000 HP.
func newHPRegenRig(t *testing.T) *castRig {
	t.Helper()
	rules, regen := testSession, testHPRegen
	r := newCastRigOn(t, safeFlat{}, cast.Config{}, scene.Config{MapID: "w01", Session: &rules, HPRegen: &regen})
	r.pl.Combat.HP = 500_000
	r.tick() // the observers hear the hurt HP
	r.fr.take()
	return r
}

// hpSyncs takes the frames and returns the HP of entity id carried by the
// ResourceSyncs sent to connection c, in send order.
func (r *castRig) hpSyncs(c port.ConnID, id entity.ID) []int64 {
	var out []int64
	for i, env := range r.fr.list {
		if r.fr.conns[i] != c {
			continue
		}
		for _, rs := range resourceSyncs([]*pb.Envelope{env}) {
			if rs.GetEntityId() == uint64(id) && rs.GetHp() != 0 {
				out = append(out, rs.GetHp())
			}
		}
	}
	r.fr.take()
	return out
}

// DEC-2026-169: nothing comes back while the player is in combat or in the
// 5 s after its last combat event; then 2% of HP_MAX a second outside a
// safe zone, each pulse heard by the player and by whoever sees it.
func TestHPRegenAfterOutOfCombatDelay(t *testing.T) {
	r := newHPRegenRig(t)
	r.sc.Engaged(r.dummy, r.pl) // a combat event at the current tick
	r.fr.take()
	r.ticks(99) // 4.95 s after the event
	if r.pl.Combat.HP != 500_000 {
		t.Fatalf("HP %d before the delay passed, want 500000", r.pl.Combat.HP)
	}
	if got := r.hpSyncs("c9", r.pl.ID); len(got) != 0 {
		t.Fatalf("HP syncs before any regeneration: %v", got)
	}
	r.tick() // 5 s: the delay ends and the first pulse lands (ISS-258)
	if r.pl.Combat.HP != 520_000 {
		t.Fatalf("HP %d when the 5 s delay ends, want 520000 (first 2%% pulse)", r.pl.Combat.HP)
	}
	r.fr.take()
	r.ticks(20)
	if r.pl.Combat.HP != 540_000 {
		t.Fatalf("HP %d one second later, want 540000", r.pl.Combat.HP)
	}
}

// The own connection and an onlooker hear each rise once, as a
// ResourceSync with the new HP (b697a2b's non-hit HP sync).
func TestHPRegenIsHeardByPlayerAndOnlookers(t *testing.T) {
	r := newHPRegenRig(t)
	r.ticks(120) // 6 s since the scene started, never in combat: pulses at 5 s and 6 s
	frames := append([]*pb.Envelope(nil), r.fr.list...)
	conns := append([]port.ConnID(nil), r.fr.conns...)
	own := r.hpSyncs("c9", r.pl.ID)
	r.fr.list, r.fr.conns = frames, conns
	seen := r.hpSyncs("c8", r.pl.ID)
	if len(own) != 2 || own[0] != 520_000 || own[1] != 540_000 {
		t.Fatalf("own connection heard HP %v, want [520000 540000]", own)
	}
	if len(seen) != 2 || seen[1] != 540_000 {
		t.Fatalf("onlooker heard HP %v, want [520000 540000]", seen)
	}
}

// In a camp safe zone the rate is 5% a second.
func TestHPRegenFasterInSafeZone(t *testing.T) {
	r := newHPRegenRig(t)
	r.sc.Place(r.pl, geom.Pt{X: safeEdge - 1000, Y: start})
	r.ticks(120)
	if r.pl.Combat.HP != 600_000 {
		t.Fatalf("HP %d after 6 s in the safe zone (2 pulses), want 600000 (5%% a second)", r.pl.Combat.HP)
	}
}

// Entering combat stops the recovery at once; it resumes only 5 s after
// the last combat event.
func TestHPRegenStopsInCombat(t *testing.T) {
	r := newHPRegenRig(t)
	r.ticks(100) // 5 s: one pulse
	if r.pl.Combat.HP != 520_000 {
		t.Fatalf("setup: HP %d, want 520000", r.pl.Combat.HP)
	}
	r.ticks(10) // half way to the next pulse
	r.sc.Engaged(r.dummy, r.pl)
	r.ticks(99)
	if r.pl.Combat.HP != 520_000 {
		t.Fatalf("HP %d rose within 5 s of a combat event, want 520000", r.pl.Combat.HP)
	}
	r.tick()
	if r.pl.Combat.HP != 540_000 {
		t.Fatalf("HP %d when the delay ends, want 540000", r.pl.Combat.HP)
	}
}

// A full player stops, and no HP sync goes out for it; dead players and
// monsters do not regenerate.
func TestHPRegenStopsAtFullAndSkipsDeadAndMonsters(t *testing.T) {
	r := newHPRegenRig(t)
	r.pl.Combat.HP = 990_000
	r.peer.Combat.HP, r.peer.Alive = 300_000, false
	r.dummy.Combat.HP = 300_000
	r.ticks(119)
	if r.pl.Combat.HP != 1_000_000 {
		t.Fatalf("HP %d, want capped at 1000000", r.pl.Combat.HP)
	}
	r.fr.take()
	r.ticks(40)
	if got := r.hpSyncs("c9", r.pl.ID); len(got) != 0 {
		t.Fatalf("HP syncs at full HP: %v", got)
	}
	if r.peer.Combat.HP != 300_000 || r.dummy.Combat.HP != 300_000 {
		t.Fatalf("dead player HP %d, monster HP %d, want both 300000", r.peer.Combat.HP, r.dummy.Combat.HP)
	}
}

// newLowRealmRegenRig is newHPRegenRig with the ISS-360 low realm bonus
// (总指挥 2026-12-27) at bonus bps for nodes 1–4, the player moved to
// node.
func newLowRealmRegenRig(t *testing.T, node build.Node, bonus int64) *castRig {
	t.Helper()
	rules, regen := testSession, testHPRegen
	regen.LowRealmBonus, regen.LowRealmMaxNode = num.BPS(bonus), 4
	r := newCastRigOn(t, safeFlat{}, cast.Config{}, scene.Config{MapID: "w01", Session: &rules, HPRegen: &regen})
	r.pl.Skills.Node = node
	r.pl.Combat.HP = 500_000
	r.tick()
	r.fr.take()
	return r
}

// ISS-360: nodes 1–4 regenerate field 2% + bonus 3% = 5% a second out of
// combat, still only after the 5 s delay.
func TestHPRegenLowRealmBonus(t *testing.T) {
	for _, node := range []build.Node{1, 4} {
		r := newLowRealmRegenRig(t, node, 300)
		r.ticks(120) // pulses at 5 s and 6 s
		if r.pl.Combat.HP != 600_000 {
			t.Errorf("node %d: HP %d after two field pulses, want 600000 (2%% + 3%% a second)", node, r.pl.Combat.HP)
		}
	}
}

// ISS-360: from node 5 the bonus is 0.
func TestHPRegenNoBonusFromNodeFive(t *testing.T) {
	r := newLowRealmRegenRig(t, 5, 300)
	r.ticks(120)
	if r.pl.Combat.HP != 540_000 {
		t.Fatalf("node 5: HP %d after two field pulses, want 540000 (2%% a second, no bonus)", r.pl.Combat.HP)
	}
}

// ISS-360: the bonus never applies in combat or within the delay.
func TestHPRegenLowRealmBonusNotInCombat(t *testing.T) {
	r := newLowRealmRegenRig(t, 2, 300)
	r.sc.Engaged(r.dummy, r.pl)
	r.fr.take()
	r.ticks(99)
	if r.pl.Combat.HP != 500_000 {
		t.Fatalf("node 2: HP %d within 5 s of a combat event, want 500000", r.pl.Combat.HP)
	}
	r.tick()
	if r.pl.Combat.HP != 550_000 {
		t.Fatalf("node 2: HP %d when the delay ends, want 550000 (one 5%% pulse)", r.pl.Combat.HP)
	}
}

// ISS-360: in a camp safe zone the rate is the larger of the safe zone
// rate and the boosted field rate (no design source).
func TestHPRegenLowRealmBonusInSafeZoneTakesLarger(t *testing.T) {
	cases := []struct {
		node  build.Node
		bonus int64
		want  int64
	}{
		{3, 450, 630_000}, // max(5%, 2% + 4.5%) = 6.5%
		{3, 300, 600_000}, // max(5%, 5%)
		{5, 450, 600_000}, // no bonus: 5%
	}
	for _, c := range cases {
		r := newLowRealmRegenRig(t, c.node, c.bonus)
		r.sc.Place(r.pl, geom.Pt{X: safeEdge - 1000, Y: start})
		r.ticks(120)
		if r.pl.Combat.HP != c.want {
			t.Errorf("node %d bonus %d in the safe zone: HP %d after two pulses, want %d", c.node, c.bonus, r.pl.Combat.HP, c.want)
		}
	}
}
