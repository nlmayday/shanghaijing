package world

import (
	"context"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// GM 工坊页装备部分（P2-D09，测试先行）：GM 在地图循环外提交穿戴后，世界马上重读身上装备并在角色所在循环应用，
// 返回前已生效；面板在世界里时从循环读（与 AttributesSync 同口径），不在世界里时按库里的节点与穿戴用同一聚合器重算。

// whileStepping runs fn on its own goroutine and steps the loops until it
// returns (the call blocks on a loop answer).
func whileStepping[T any](r *travelRig, fn func() T) T {
	done := make(chan T, 1)
	go func() { done <- fn() }()
	for {
		select {
		case v := <-done:
			return v
		default:
			r.settle(1)
		}
	}
}

type panelOut struct {
	stats   []*pb.StatEntry
	inWorld bool
	err     error
}

func TestGMGearPanelInWorld(t *testing.T) {
	f := &fakeEquipment{gear: port.Gear{Version: 4}}
	r := gearRig(t, f)
	got := whileStepping(r, func() panelOut {
		s, in, err := r.s.GearPanel(context.Background(), 9, "qmj")
		return panelOut{s, in, err}
	})
	if got.err != nil || !got.inWorld {
		t.Fatalf("panel in world: %v %v", got.inWorld, got.err)
	}
	e, _ := r.playerOn(cityMap, 9)
	if len(got.stats) != len(attr.AllStats()) {
		t.Fatalf("%d stats, want %d", len(got.stats), len(attr.AllStats()))
	}
	for i, st := range got.stats {
		if st.GetStatId() != string(attr.AllStats()[i]) || st.GetValue() != e.Stats.Values[i] {
			t.Errorf("stat %d = %v, loop has %d", i, st, e.Stats.Values[i])
		}
	}
}

func TestGMReloadGearAppliedBeforeReturn(t *testing.T) {
	f := &fakeEquipment{gear: port.Gear{Version: 4}}
	r := gearRig(t, f)
	f.set(port.Gear{Version: 6})
	type out struct {
		ok  bool
		err error
	}
	got := whileStepping(r, func() out {
		ok, err := r.s.ReloadGear(context.Background(), 9)
		return out{ok, err}
	})
	if got.err != nil || !got.ok {
		t.Fatalf("reload: %v %v", got.ok, got.err)
	}
	if e, _ := r.playerOn(cityMap, 9); e.Skills.Gear.Version != 6 {
		t.Fatalf("gear version %d after the reload returned, want 6", e.Skills.Gear.Version)
	}
	// A character in no map: nothing to reload, not an error.
	if ok, err := r.s.ReloadGear(context.Background(), 77); ok || err != nil {
		t.Fatalf("reload of a character in no map: %v %v", ok, err)
	}
}

// A character in no map gets the panel recomputed from its stored node and
// gear: the bare body of its class has HP and attack.
func TestGMGearPanelOffline(t *testing.T) {
	f := &fakeEquipment{gear: port.Gear{Version: 1}}
	r := gearRig(t, f)
	stats, inWorld, err := r.s.GearPanel(context.Background(), 77, "qmj")
	if err != nil || inWorld {
		t.Fatalf("offline panel: %v %v", inWorld, err)
	}
	vals := map[string]int64{}
	for _, s := range stats {
		vals[s.GetStatId()] = s.GetValue()
	}
	if vals[string(attr.StatHPMax)] <= 0 || vals[string(attr.StatAtkMin)] <= 0 {
		t.Fatalf("offline panel %v", vals)
	}
	if _, _, err := r.s.GearPanel(context.Background(), 77, "no_such_class"); err == nil {
		t.Error("offline panel of an unknown class answered")
	}
}
