package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-A20: a personal quest unit (the dummy monster, OnlyFor the player)
// dies without a kill settlement (no drops, no cultivation, no spirit
// stones; 03_content/08 §2 SQ105 无掉落) and hands its owner one KILL fact
// of its template; another player's skill at it is refused and takes no
// HP.
func TestPersonalUnitDeathSettlesNoKill(t *testing.T) {
	var facts []scene.QuestFact
	r := newLootRigCfg(t, map[string]string{"m101": "rare"}, loot.NewPlanner, func(c *scene.Config) {
		c.Quests = &scene.QuestConfig{Record: func(f scene.QuestFact) { facts = append(facts, f) }}
	})
	r.sc.QuestsLoaded(zone.Tick{Seq: r.n, At: r.at()}, 9, port.QuestLog{Version: 1,
		Watches: []port.QuestWatch{{Kind: port.QuestKill, Ref: "m101"}}}, nil)
	r.dummy.OnlyFor = r.pl.ID
	r.tick()

	r.sc.SetLoadout(r.peer, entity.Loadout{Class: "qmj", Manual: "qmj_sha", Node: 3, Basic: "qmj_a0", Bar: []build.SkillID{"qmj_a1"}})
	r.peer.Move.Place(geom.Pt{X: r.dummy.Move.Pos().X, Y: r.dummy.Move.Pos().Y + 1000})
	peerStrikes := func() {
		r.sc.Command(zone.Tick{Seq: r.n, At: r.at()}, &port.Command{Character: 8, Conn: "c8",
			Envelope: r.submit("qmj_a0", r.dummy.ID)})
		for range 20 {
			r.tick()
		}
	}
	hp := r.dummy.Combat.HP
	peerStrikes()
	if r.dummy.Combat.HP != hp {
		t.Fatalf("another player hit the personal unit: HP %d → %d", hp, r.dummy.Combat.HP)
	}
	r.dummy.OnlyFor = r.peer.ID // control: its own unit it does hit
	peerStrikes()
	if r.dummy.Combat.HP >= hp {
		t.Fatal("the peer's strike did not land on its own unit either")
	}
	r.dummy.OnlyFor = r.pl.ID

	r.killDummy(t)
	for range 10 {
		r.tick()
	}
	if len(r.plans) != 0 {
		t.Fatalf("%d kill settlements for a personal unit", len(r.plans))
	}
	if len(facts) != 1 || facts[0].Kind != port.QuestKill || facts[0].Ref != "m101" || facts[0].Character != 9 ||
		facts[0].Map != "w01" {
		t.Fatalf("quest facts %+v", facts)
	}
}
