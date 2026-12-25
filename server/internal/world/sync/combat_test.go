package sync_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// P2-S07f: a reconnect snapshot carries the combat state and the absolute
// leave-combat moment, so the client resumes the countdown; out of combat
// (or with the window already passed) both are empty.
func TestSnapshotCombatState(t *testing.T) {
	w := newWorld(t, testBudget)
	pl := w.add(entity.Player, 1, 100_000, 100_000)
	idle := w.add(entity.Player, 2, 300_000, 300_000)
	pl.Combat.State = entity.CombatState{Active: true, Session: 4, Since: 999_000, Last: 999_500, Until: 1_004_500}
	idle.Combat.State = entity.CombatState{Active: true, Session: 5, Until: 10} // window already passed
	w.step(nil, nil, nil)
	fr := w.dl.take("c1")
	if len(fr) == 0 {
		t.Fatal("no snapshot")
	}
	self := fr[0].GetWorldSnapshot().GetSelf()
	if !self.GetInCombat() || self.GetLeavesCombatAtUnixMs() != 1_004_500 {
		t.Fatalf("in combat %v leaves at %d, want true 1004500", self.GetInCombat(), self.GetLeavesCombatAtUnixMs())
	}
	fr = w.dl.take("c2")
	if len(fr) == 0 {
		t.Fatal("no snapshot for the idle player")
	}
	if s := fr[0].GetWorldSnapshot().GetSelf(); s.GetInCombat() || s.GetLeavesCombatAtUnixMs() != 0 {
		t.Fatalf("expired window: in combat %v leaves at %d", s.GetInCombat(), s.GetLeavesCombatAtUnixMs())
	}
}
