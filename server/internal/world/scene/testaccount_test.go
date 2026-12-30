package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// P2-B17 他方请求（DEC-2026-151①）：测试账号（entity.Profile.TestAccount，来自 port.Profile.IsTest）
// 的施法、伤害埋点都带测试标记；同一场景里正式账号的不带（cast_test 的 cast_submitted 断言）。
// A real account's events never carry the mark (总指挥 2026-12-30, P1-D09).
func TestSceneTestAccountEventsAreTestMarked(t *testing.T) {
	for _, test := range []bool{true, false} {
		r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01"})
		r.pl.Profile.TestAccount = test
		r.tick(r.submit("qmj_s1", r.dummy.ID))
		for range 14 { // 650 ms windup, then the hit
			r.tick()
		}
		for _, name := range []string{"combat.skill.cast_submitted", "combat.skill.resolved"} {
			evs := r.ev.named(name)
			if len(evs) == 0 {
				t.Fatalf("no %s", name)
			}
			for _, ev := range evs {
				if ev.TestMarked != test {
					t.Errorf("test account %v: %s test mark %v", test, name, ev.TestMarked)
				}
			}
		}
		for _, ev := range r.ev.list {
			if !test && ev.TestMarked {
				t.Errorf("real account: %s is test-marked", ev.Name)
			}
		}
	}
}

// 伤害结算：测试账号打出的 combat.damage.applied 带测试标记，正式账号的不带。
func TestSceneTestAccountDamageIsTestMarked(t *testing.T) {
	for _, test := range []bool{true, false} {
		r, _ := newDamageRig(t)
		r.pl.Profile.TestAccount = test
		r.tick(r.submit("qmj_a0", r.dummy.ID))
		r.ticks(5)
		tm := r.ev.named("combat.damage.applied")
		if len(tm) != 1 || tm[0].TestMarked != test {
			t.Fatalf("test account %v: combat.damage.applied %+v", test, tm)
		}
	}
}
