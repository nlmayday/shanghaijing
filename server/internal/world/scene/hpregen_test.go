package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// testHPRegen is DEC-2026-169 as entered (placeholders): 5 s after the last
// combat event, 2% of HP_MAX a second, 5% in a camp safe zone, applied in
// one-second pulses.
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
	r.ticks(119) // 5.95 s after the event
	if r.pl.Combat.HP != 500_000 {
		t.Fatalf("HP %d before the delay plus one second passed, want 500000", r.pl.Combat.HP)
	}
	if got := r.hpSyncs("c9", r.pl.ID); len(got) != 0 {
		t.Fatalf("HP syncs before any regeneration: %v", got)
	}
	r.tick() // 6 s: the first full second out of combat
	if r.pl.Combat.HP != 520_000 {
		t.Fatalf("HP %d after the first second out of combat, want 520000 (2%%)", r.pl.Combat.HP)
	}
	r.fr.take()
	r.ticks(20)
	if r.pl.Combat.HP != 540_000 {
		t.Fatalf("HP %d after two seconds out of combat, want 540000", r.pl.Combat.HP)
	}
}

// The own connection and an onlooker hear each rise once, as a
// ResourceSync with the new HP (6a37cde's non-hit HP sync).
func TestHPRegenIsHeardByPlayerAndOnlookers(t *testing.T) {
	r := newHPRegenRig(t)
	r.ticks(140) // 7 s since the scene started, never in combat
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
	r.ticks(140)
	if r.pl.Combat.HP != 600_000 {
		t.Fatalf("HP %d after 7 s in the safe zone (2 pulses), want 600000 (5%% a second)", r.pl.Combat.HP)
	}
}

// Entering combat stops the recovery at once; it resumes only 5 s after
// the last combat event.
func TestHPRegenStopsInCombat(t *testing.T) {
	r := newHPRegenRig(t)
	r.ticks(120) // 6 s: one pulse
	if r.pl.Combat.HP != 520_000 {
		t.Fatalf("setup: HP %d, want 520000", r.pl.Combat.HP)
	}
	r.ticks(10) // half way to the next pulse
	r.sc.Engaged(r.dummy, r.pl)
	r.ticks(119)
	if r.pl.Combat.HP != 520_000 {
		t.Fatalf("HP %d rose within 6 s of a combat event, want 520000", r.pl.Combat.HP)
	}
	r.tick()
	if r.pl.Combat.HP != 540_000 {
		t.Fatalf("HP %d one second after the delay, want 540000", r.pl.Combat.HP)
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
