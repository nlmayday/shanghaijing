package world

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// ISS-273②：深泽区的减速与另一来源的较弱减速各留一份；离开深泽区只移除
// 区域那份，另一来源的减速保留原到期时间。
func TestLeavingTheMarshKeepsAWeakerSlowOfAnotherSource(t *testing.T) {
	r := handoffHarness(t)
	r.placeAt(cityMap, 9, cityGate)
	if !r.waitMap(9, marshMap, 400) {
		t.Fatal("no handoff")
	}
	r.placeAt(marshMap, 9, geom.Pt{X: 30_000, Y: 30_000})
	r.settle(2)
	var expires num.Millis
	r.onMap(marshMap, func(tk zone.Tick, sc *scene.Scene) {
		e, _ := sc.Entities().ByCharacter(9)
		// The test range status tool: a slow of magnitude 0, weaker than
		// the marsh's 15%.
		if err := sc.ApplyStatus(tk, e, e, "slow", 1, 60_000); err != nil {
			t.Error(err)
		}
		expires = tk.At + 60_000
	})
	r.placeAt(marshMap, 9, marshArrival)
	r.settle(2)
	e, _ := r.playerOn(marshMap, 9)
	var slows, zone int
	for _, x := range e.Combat.Effects {
		if x.Status != "slow" {
			continue
		}
		slows++
		if x.Effect == "test_marsh_slow" {
			zone++
		} else if x.ExpiresAt != expires {
			t.Fatalf("the other slow expires at %d, want %d", x.ExpiresAt, expires)
		}
	}
	if slows != 1 || zone != 0 || len(e.Combat.Held) != 0 {
		t.Fatalf("after leaving the marsh: effects %+v held %+v", e.Combat.Effects, e.Combat.Held)
	}
}
