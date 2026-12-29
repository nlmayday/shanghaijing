package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// ISS-394: an outcome handed back to the loop can be lost (zone.Exec
// refuses it when the task queue is full). The loop then asks again after
// asset_tx.loop_outcome_timeout_ms with the same idempotency key, and the
// first outcome that comes back is applied once.

// outcomeWait is the fixture for asset_tx.loop_outcome_timeout_ms (20 ticks).
const outcomeWait = 1000

func withOutcomeWait(cfg *scene.Config) {
	cfg.Ground.OutcomeWait = outcomeWait
	cfg.Loot.WithOutcomeWait(outcomeWait)
}

// ticksPast runs ticks until the rig clock is at or after at.
func (g *groundRig) ticksPast(at int64) {
	for int64(g.at()) < at {
		g.tick()
	}
}

// A kill settlement whose outcome never came back is resubmitted (same
// plan, same death event ID) after the outcome wait, not before; two late
// outcomes of the same plan spawn its drops once.
func TestLostKillOutcomeResubmitted(t *testing.T) {
	g := newGroundRig(t, withOutcomeWait)
	g.killDummy(t)
	if len(g.plans) != 1 {
		t.Fatalf("%d plans", len(g.plans))
	}
	p := g.plans[0]
	sent := p.KilledAtUnixMs // the plan was submitted in its death tick
	g.ticksPast(sent + outcomeWait - 100)
	if len(g.plans) != 1 {
		t.Fatalf("resubmitted before the outcome wait: %d plans", len(g.plans))
	}
	g.ticksPast(sent + 2*outcomeWait - 100)
	if len(g.plans) != 2 || g.plans[1].DeathEvent != p.DeathEvent || g.plans[1].PlanHash != p.PlanHash {
		t.Fatalf("lost outcome not resubmitted once: %d plans", len(g.plans))
	}
	g.fr.take()
	for range 2 {
		g.sc.KillSettled(zone.Tick{Seq: g.n, At: g.at()}, p.DeathEvent, lootplan.SettleResult{DeathEvent: p.DeathEvent}, nil)
	}
	g.tick()
	if got := len(g.ev.named("loot.instance.spawned")); got != len(p.Drops) {
		t.Fatalf("%d spawned events for %d drops", got, len(p.Drops))
	}
	if up := groundUpserts(g.fr.takeFor("c9")); len(up) != len(p.Drops) {
		t.Fatalf("%d upserts for %d drops", len(up), len(p.Drops))
	}
	g.ticksPast(int64(g.at()) + 3*outcomeWait)
	if len(g.plans) != 2 || g.sc.GroundDrops() != len(p.Drops) {
		t.Fatalf("settled plan resubmitted (%d plans) or drops changed (%d)", len(g.plans), g.sc.GroundDrops())
	}
}

// A pickup whose outcome never came back is handed out again with the same
// request after the outcome wait; the late duplicate outcome answers the
// player and counts the pickup once.
func TestLostPickupOutcomeResubmitted(t *testing.T) {
	var reloads []port.CharacterID
	g := newGroundRig(t, withOutcomeWait, withQuests(&reloads))
	g.pl.Skills.Quests = port.QuestLog{Version: 1,
		Watches: []port.QuestWatch{{Kind: port.QuestCollect, Ref: "eq_lq_wpn_qm"}}}
	g.pl.Skills.QuestsLoaded = true
	g.restore(g.record(11))
	g.tick(pickupEnv("r1", "11"))
	sent := int64(g.at())
	g.ticksPast(sent + outcomeWait - 100)
	if len(g.pickups) != 1 {
		t.Fatalf("resubmitted before the outcome wait: %+v", g.pickups)
	}
	g.ticksPast(sent + 2*outcomeWait - 100)
	if len(g.pickups) != 2 || g.pickups[1].RequestID != "r1" || g.pickups[1].Drops[0] != 11 {
		t.Fatalf("lost pickup not resubmitted once: %+v", g.pickups)
	}
	g.fr.take()
	res := pickupResult("r1", "11", pb.AssetResult_ASSET_RESULT_SUCCESS, 0)
	res.Grants = []*pb.RewardGrant{{RefId: "eq_lq_wpn_qm", Amount: 1}}
	for _, q := range g.pickups {
		g.sc.PickupDone(zone.Tick{Seq: g.n, At: g.at()}, q, []scene.PickupOutcome{{DropID: 11, Result: res}})
	}
	g.tick()
	envs := g.fr.takeFor("c9")
	if r := assetResults(envs); len(r) != 1 || r[0].GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("player answered %d times: %v", len(r), r)
	}
	if len(reloads) != 1 {
		t.Fatalf("pickup counted %d times", len(reloads))
	}
	if g.sc.GroundDrops() != 0 {
		t.Fatalf("%d drops on the ground", g.sc.GroundDrops())
	}
	g.ticksPast(int64(g.at()) + 3*outcomeWait)
	if len(g.pickups) != 2 {
		t.Fatalf("answered pickup resubmitted: %d", len(g.pickups))
	}
}

// A ground expiry whose outcome never came back is asked again after the
// outcome wait, not on every tick.
func TestLostExpiryOutcomeAskedAgain(t *testing.T) {
	g := newGroundRig(t, withOutcomeWait)
	d := g.record(11)
	d.ExpiresAtUnixMs = int64(g.at()) + 500
	g.restore(d)
	g.ticksPast(d.ExpiresAtUnixMs)
	if len(g.expiries) != 1 {
		t.Fatalf("expiries %+v", g.expiries)
	}
	asked := int64(g.at())
	g.ticksPast(asked + outcomeWait - 100)
	if len(g.expiries) != 1 {
		t.Fatalf("asked again before the outcome wait: %d", len(g.expiries))
	}
	g.ticksPast(asked + outcomeWait + 100)
	if len(g.expiries) != 2 || g.expiries[1].DropID != 11 {
		t.Fatalf("lost expiry not asked again once: %+v", g.expiries)
	}
	for range 2 {
		g.sc.DropExpired(zone.Tick{Seq: g.n, At: g.at()}, 11, lootplan.ExpireResult{DropID: 11, State: lootplan.StateExpired}, nil)
	}
	g.tick()
	if g.sc.GroundDrops() != 0 {
		t.Fatalf("%d drops on the ground", g.sc.GroundDrops())
	}
}

// The loop asks for its live drops itself (LoadDrops) and asks again after
// the outcome wait while no answer came back; a drop placement lost on the
// way (DropsStale) makes it ask once more.
func TestLoopLoadsItsDropsUntilAnswered(t *testing.T) {
	var gens []uint64
	g := newGroundRig(t, withOutcomeWait, func(cfg *scene.Config) {
		cfg.LoadDrops = func(gen uint64) { gens = append(gens, gen) }
	})
	g.tick()
	if len(gens) != 1 {
		t.Fatalf("live drops asked %d times on the first tick", len(gens))
	}
	asked := int64(g.at())
	g.ticksPast(asked + outcomeWait + 100)
	if len(gens) != 2 || gens[1] != gens[0] {
		t.Fatalf("unanswered load not asked again once: %v", gens)
	}
	g.sc.DropsLoaded(zone.Tick{Seq: g.n, At: g.at()}, gens[1], []lootplan.GroundDropRecord{g.record(11)})
	g.ticksPast(int64(g.at()) + 2*outcomeWait)
	if len(gens) != 2 || g.sc.GroundDrops() != 1 {
		t.Fatalf("answered load asked again (%v) or drops %d", gens, g.sc.GroundDrops())
	}
	g.sc.DropsStale()
	g.tick()
	if len(gens) != 3 || gens[2] <= gens[1] {
		t.Fatalf("stale drops not reloaded: %v", gens)
	}
	g.sc.DropsLoaded(zone.Tick{Seq: g.n, At: g.at()}, gens[2], []lootplan.GroundDropRecord{g.record(11), g.record(12)})
	g.tick()
	if g.sc.GroundDrops() != 2 {
		t.Fatalf("%d drops after the reload", g.sc.GroundDrops())
	}
}
