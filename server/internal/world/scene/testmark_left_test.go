package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// ISS-285（总指挥 2026-12-10）：测试标记以账号或角色为准，不依赖角色是否还在本图。测试账号先打中
// 怪（掉落归属它）后离开地图，怪被别人打死时，掉落的 loot.roll.* 仍带测试标记；正式账号不带。
func TestKillOwnedByDepartedTestAccountKeepsTheMark(t *testing.T) {
	for _, test := range []bool{true, false} {
		r := newLootRig(t)
		r.pl.Profile.TestAccount = test
		r.tick(r.submit("qmj_a0", r.dummy.ID))
		r.ticks(20)
		if !r.dummy.Alive || r.dummy.Combat.HP >= 1_000_000 {
			t.Fatalf("first hit: alive %v hp %d", r.dummy.Alive, r.dummy.Combat.HP)
		}
		r.n++
		if _, ok := r.sc.Leave(zone.Tick{Seq: r.n, At: r.at()}, 9, "c9", false); !ok {
			t.Fatal("first hitter did not leave")
		}
		r.peer.Move = move.NewMover(geom.Pt{X: start, Y: start}, 0, r.at())
		r.sc.SetLoadout(r.peer, entity.Loadout{Class: "qmj", Manual: "qmj_sha", Node: 3, Basic: "qmj_a0",
			Bar: []build.SkillID{"qmj_a1"}})
		r.dummy.Combat.HP = 1
		r.n++
		tk := zone.Tick{Seq: r.n, At: r.at()}
		r.sc.Command(tk, &port.Command{Character: 8, Conn: "c8", Envelope: r.submit("qmj_a0", r.dummy.ID)})
		for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
			r.sc.Phase(tk, p)
		}
		r.ticks(20)
		if r.dummy.Alive || len(r.plans) != 1 {
			t.Fatalf("kill: alive %v, %d plans", r.dummy.Alive, len(r.plans))
		}
		p := r.plans[0]
		if p.Attribution.Owner.CharacterID != 9 {
			t.Fatalf("owner %+v, want the departed first hitter", p.Attribution.Owner)
		}
		r.sc.KillSettled(zone.Tick{Seq: r.n, At: r.at()}, p.DeathEvent, lootplan.SettleResult{DeathEvent: p.DeathEvent}, nil)
		evs := r.ev.named(loot.EventRollStarted)
		if len(evs) == 0 {
			t.Fatal("no roll events")
		}
		for _, ev := range evs {
			if ev.TestMarked != test {
				t.Fatalf("test account %v: roll event %+v", test, ev)
			}
		}
	}
}
