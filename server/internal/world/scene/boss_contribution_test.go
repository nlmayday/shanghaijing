package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// P2-A11 (02_requirements/10 §7): a boss fight keeps a contribution ledger
// in the loop and tells each participant its own share (ContributionHint,
// private); everyone leaving makes the boss give up, which clears the
// contribution and tells the participants so.

// bossRig is the loot rig with the dummy as the region boss m108 (its
// contribution rule bound from data/config).
func bossRig(t *testing.T) *lootRig {
	t.Helper()
	r := newLootRig(t)
	r.dummy.Template = "m108"
	r.dummy.Profile.Rank = "REGION_BOSS"
	r.dummy.Combat.HP = 1_000_000
	return r
}

// hints are the ContributionHint events each connection received since
// the last call (all frames are dropped).
func hints(r *lootRig) map[port.ConnID][]*pb.ContributionHint {
	out := map[port.ConnID][]*pb.ContributionHint{}
	conns := r.fr.conns
	for i, env := range r.fr.take() {
		for _, ev := range env.GetWorldTickUpdate().GetEvents() {
			if h := ev.GetContributionHint(); h != nil {
				out[conns[i]] = append(out[conns[i]], h)
			}
		}
	}
	return out
}

func TestBossContributionHintAndLeashReset(t *testing.T) {
	r := bossRig(t)
	r.tick(r.submit("qmj_a0", r.dummy.ID))
	for range 20 {
		r.tick()
	}
	all := hints(r)
	hs := all["c9"]
	if len(hs) == 0 {
		t.Fatal("the attacker got no contribution hint")
	}
	h := hs[0]
	if h.GetMonsterEntityId() != uint64(r.dummy.ID) || !h.GetEligible() || h.GetContributionBps() != 10000 || h.GetThresholdBps() != 300 {
		t.Fatalf("hint %+v, want eligible 100%% of threshold 3%%", h)
	}
	if peer := all["c8"]; len(peer) != 0 {
		t.Fatalf("the bystander got hints %+v", peer)
	}
	// Everyone out of reach: the AI gives up (leash reset); HP back to full
	// is the AI's (ai.goHome), the contribution is the ledger's.
	r.sc.GaveUp(r.dummy)
	r.tick()
	hs = hints(r)["c9"]
	if len(hs) != 1 || hs[0].GetEligible() || hs[0].GetContributionBps() != 0 {
		t.Fatalf("hints after the leash reset %+v, want one zero hint", hs)
	}
	if _, parts := r.book.Fights().Freeze(uint64(r.dummy.ID), int64(r.at()), 0); len(parts) != 0 {
		t.Fatalf("contribution after the reset %+v", parts)
	}
}

// A normal (first-hit) monster sends no contribution hints.
func TestFirstHitMonsterNoContributionHint(t *testing.T) {
	r := newLootRig(t)
	r.dummy.Combat.HP = 1_000_000
	r.tick(r.submit("qmj_a0", r.dummy.ID))
	for range 20 {
		r.tick()
	}
	if hs := hints(r)["c9"]; len(hs) != 0 {
		t.Fatalf("first-hit monster hints %+v", hs)
	}
}

// Healing a fight participant counts as the healer's healing part.
func TestBossLedgerHealingAndTanking(t *testing.T) {
	r := bossRig(t)
	r.tick(r.submit("qmj_a0", r.dummy.ID))
	for range 20 {
		r.tick()
	}
	r.sc.RecordHealForTest(r.peer, r.pl, 50)
	_, parts := r.book.Fights().Freeze(uint64(r.dummy.ID), int64(r.at()), 0)
	var healer int64
	for _, p := range parts {
		if p.CharacterID == int64(r.peer.Character) {
			healer = p.Healing
		}
	}
	if healer != 50 {
		t.Fatalf("participants %+v, want the peer's 50 healing", parts)
	}
}
