package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-A12b with the P2-A11 completion standard ("两人打九尾狐王：补刀者看不到稀有共享池奖励"):
// two players fight the W01 region boss m108 in the loop; one fights it
// down, the other lands only the killing blow. The settlement's shared
// pool goes to the fighter alone.

// bossLootRig is the loot rig with the dummy as m108 on its region_boss
// profile and the game server's strategies (CONTRIBUTION registered).
func bossLootRig(t *testing.T) *lootRig {
	t.Helper()
	r := newLootRigWith(t, map[string]string{"m108": "region_boss"}, func(rules loot.Rules) loot.Planner {
		return loot.NewPlanner(rules).WithAttributors(loot.DefaultAttributors().With(loot.ContributionAttributor{}))
	})
	r.dummy.Template = "m108"
	r.dummy.Profile.Rank = "REGION_BOSS"
	r.dummy.Combat.HP = 1_000_000
	return r
}

// peerTick runs one tick with cmds sent by the peer (character 8).
func (r *lootRig) peerTick(cmds ...*pb.Envelope) {
	r.n++
	tk := zone.Tick{Seq: r.n, At: r.at()}
	for _, env := range cmds {
		r.sc.Command(tk, &port.Command{Character: 8, Conn: "c8", Envelope: env})
	}
	for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
		r.sc.Phase(tk, p)
	}
}

func TestTwoPlayersW01BossLastHitterGetsNoSharedPool(t *testing.T) {
	r := bossLootRig(t)
	const fighter, sniper = int64(9), int64(8)
	for range 5 { // the fighter wears the boss down
		r.tick(r.submit("qmj_a0", r.dummy.ID))
		for range 20 {
			r.tick()
		}
	}
	if !r.dummy.Alive {
		t.Fatal("the boss died to the fighter")
	}
	// The sniper walks up and lands only the killing blow.
	r.sc.SetLoadout(r.peer, entity.Loadout{Class: "qmj", Manual: "qmj_sha", Node: 3, Basic: "qmj_a0", Bar: []build.SkillID{"qmj_a1"}})
	boss := r.dummy.Move.Pos()
	r.peer.Move.Place(geom.Pt{X: boss.X, Y: boss.Y + 1000})
	r.dummy.Combat.HP = 1
	r.peerTick(r.submit("qmj_a0", r.dummy.ID))
	for range 20 {
		r.tick()
	}
	if r.dummy.Alive {
		t.Fatal("the boss survived the killing blow")
	}
	if len(r.plans) != 1 {
		t.Fatalf("%d plans", len(r.plans))
	}
	p := r.plans[0]
	if p.Attribution.Rule != lootplan.RuleContribution || len(p.Attribution.Eligible) != 1 || p.Attribution.Eligible[0] != fighter {
		t.Fatalf("attribution %+v", p.Attribution)
	}
	var sawSniper bool
	for _, q := range p.Attribution.Participants {
		if q.CharacterID == sniper {
			sawSniper = true
			if q.Qualified || q.Damage == 0 {
				t.Fatalf("sniper %+v", q)
			}
		}
	}
	if !sawSniper {
		t.Fatalf("the sniper is not a participant: %+v", p.Attribution.Participants)
	}
	if len(p.Grants) != 1 || p.Grants[0].CharacterID != fighter || len(p.Drops) == 0 {
		t.Fatalf("grants %+v, %d drops", p.Grants, len(p.Drops))
	}
	for _, d := range p.Drops {
		if d.Owner != (lootplan.Owner{Kind: lootplan.OwnerCharacter, CharacterID: fighter}) {
			t.Fatalf("drop %d owner %+v", d.DropID, d.Owner)
		}
	}

	// Unknown outcome: the same plan again; committed: the roll events and
	// the hook carry no reward for the sniper.
	tk := zone.Tick{Seq: 999, At: r.at()}
	r.sc.KillSettled(tk, p.DeathEvent, lootplan.SettleResult{}, errUnknown{})
	r.tick()
	if len(r.plans) != 2 || r.plans[1].PlanHash != p.PlanHash || r.plans[1].DeathEvent != p.DeathEvent {
		t.Fatalf("resubmitted %d plans", len(r.plans))
	}
	r.sc.KillSettled(tk, p.DeathEvent, lootplan.SettleResult{DeathEvent: p.DeathEvent}, nil)
	if len(r.settled) != 1 || !r.settled[0].Committed() {
		t.Fatalf("settled %+v", r.settled)
	}
	for _, ev := range r.ev.named(loot.EventRollStarted) {
		if ev.Character == sniper {
			t.Fatalf("roll event to the sniper %+v", ev)
		}
	}
}
