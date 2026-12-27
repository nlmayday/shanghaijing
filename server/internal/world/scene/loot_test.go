package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/death"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// lootRig is the death rig with a kill settlement book: m101 drops by the
// rare profile, plans submitted are captured, settled ones hooked.
type lootRig struct {
	*castRig
	plans   []lootplan.Plan
	settled []loot.Settled
	book    *loot.Book
}

func newLootRig(t *testing.T) *lootRig {
	t.Helper()
	return newLootRigWith(t, map[string]string{"m101": "rare"}, loot.NewPlanner)
}

// newLootRigWith is the loot rig with monsters as the template → loot
// profile map and planner building the book's planner.
func newLootRigWith(t *testing.T, monsters map[string]string, planner func(loot.Rules) loot.Planner) *lootRig {
	t.Helper()
	return newLootRigCfg(t, monsters, planner, nil)
}

// newLootRigCfg is newLootRigWith with patch applied to the scene
// configuration (nil: none).
func newLootRigCfg(t *testing.T, monsters map[string]string, planner func(loot.Rules) loot.Planner, patch func(*scene.Config)) *lootRig {
	t.Helper()
	bk, b, _ := combatKit(t)
	rules, err := loot.RulesFrom(formalCombat.snap)
	if err != nil {
		t.Fatal(err)
	}
	rules.Monsters = monsters
	res, err := resolve.New(resolve.Config{Combat: b.Combat.Params, Attr: b.Attr.Params})
	if err != nil {
		t.Fatal(err)
	}
	lr := &lootRig{book: loot.NewBook(planner(rules), id.NewSequence(1000), 5000)}
	rs := testSession
	cfg := scene.Config{MapID: "w01", Region: "qingqiu", Resolver: res, Session: &rs, Respawn: &death.Rules{Restore: 5000},
		Skills:        cast.New(bk, cast.Config{}),
		Loot:          lr.book,
		SettleKill:    func(p lootplan.Plan) { lr.plans = append(lr.plans, p) },
		OnKillSettled: func(_ zone.Tick, s loot.Settled) { lr.settled = append(lr.settled, s) }}
	if patch != nil {
		patch(&cfg)
	}
	lr.castRig = newCastRigOn(t, respawnFlat{spots: []mapdata.Spot{nearSpot}}, cast.Config{}, cfg)
	lr.dummy.Template = "m101"
	for _, e := range []*entity.Entity{lr.pl, lr.dummy, lr.peer} {
		setStat(e, attr.StatAtkMin, 100)
		setStat(e, attr.StatAtkMax, 100)
		setStat(e, attr.StatCritMult, 15000)
		e.Attrs.SetAnchors(attr.NodeAnchors{Node: 1, K: 100})
	}
	return lr
}

// killDummy lets the player strike the one-HP dummy until it dies.
func (r *lootRig) killDummy(t *testing.T) {
	t.Helper()
	r.dummy.Combat.HP = 1
	r.tick(r.submit("qmj_a0", r.dummy.ID))
	for range 20 {
		r.tick()
	}
	if r.dummy.Alive {
		t.Fatal("dummy survived")
	}
}

// A monster death in the loop gives exactly one plan, submitted out of the
// loop through SettleKill, owned by the effective first attacker.
func TestMonsterDeathSubmitsOnePlan(t *testing.T) {
	r := newLootRig(t)
	r.killDummy(t)
	if len(r.plans) != 1 {
		t.Fatalf("%d plans submitted", len(r.plans))
	}
	p := r.plans[0]
	if p.Attribution.Owner != (lootplan.Owner{Kind: lootplan.OwnerCharacter, CharacterID: 9}) ||
		p.Source.MonsterTemplateID != "m101" || p.Source.MonsterEntityID != uint64(r.dummy.ID) ||
		p.Source.MapID != "w01" || p.Source.Region != "qingqiu" || p.Source.LootProfileID != "rare" {
		t.Fatalf("plan %+v %+v", p.Attribution, p.Source)
	}
	for range 10 {
		r.tick()
	}
	if len(r.plans) != 1 {
		t.Fatalf("plan resubmitted without an outcome: %d", len(r.plans))
	}
}

// Committed: the roll events go out with the owner's account test mark and
// the A13 hook receives the settlement. Refused: the plan is cancelled,
// nothing announced. Unknown: the same plan is resubmitted.
func TestKillSettledOutcomes(t *testing.T) {
	r := newLootRig(t)
	r.pl.Profile.TestAccount = true
	r.killDummy(t)
	p := r.plans[0]
	tk := zone.Tick{Seq: 999, At: r.at()}

	r.sc.KillSettled(tk, p.DeathEvent, lootplan.SettleResult{}, port.Errorf(pb.ErrorCode_ERROR_CODE_INTERNAL, "timeout?"))
	if len(r.settled) != 0 || len(r.ev.named(loot.EventRollStarted)) != 0 {
		t.Fatal("a refused settlement was announced")
	}

	r2 := newLootRig(t)
	r2.pl.Profile.TestAccount = true
	r2.killDummy(t)
	p2 := r2.plans[0]
	r2.sc.KillSettled(tk, p2.DeathEvent, lootplan.SettleResult{}, errUnknown{})
	r2.tick()
	if len(r2.plans) != 2 || r2.plans[1].PlanHash != p2.PlanHash {
		t.Fatalf("unknown outcome: %d plans", len(r2.plans))
	}
	r2.sc.KillSettled(tk, p2.DeathEvent, lootplan.SettleResult{DeathEvent: p2.DeathEvent}, nil)
	if len(r2.settled) != 1 || !r2.settled[0].Committed() || r2.settled[0].Plan.PlanHash != p2.PlanHash {
		t.Fatalf("hook got %+v", r2.settled)
	}
	started, resolved := r2.ev.named(loot.EventRollStarted), r2.ev.named(loot.EventRollResolved)
	if len(started) != len(p2.Rolls) || len(resolved) != len(p2.Rolls) || len(started) == 0 {
		t.Fatalf("roll events %d/%d for %d draws", len(started), len(resolved), len(p2.Rolls))
	}
	for _, ev := range append(started, resolved...) {
		if !ev.TestMarked || ev.ServerTick != tk.Seq {
			t.Fatalf("roll event %+v", ev)
		}
	}
	r2.sc.KillSettled(tk, p2.DeathEvent, lootplan.SettleResult{}, nil)
	if len(r2.settled) != 1 {
		t.Fatal("a settled death was announced twice")
	}
}

type errUnknown struct{}

func (errUnknown) Error() string { return "outcome unknown" }
