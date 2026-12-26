package world

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// 功法与装配（P2-A09）：进世界前同步读一次已提交的功法、技能栏与切换记录放进出战配置，读不到拒绝进入
// （UNAVAILABLE）；没有行时用门派第一条功法、技能栏照旧自动填；换装配或切功法提交后循环外重读，较新的版本
// 投回角色当前所在的循环。

type fakeLoadouts struct {
	mu    sync.Mutex
	saved port.SavedLoadout
	err   error
	reads int
}

func (f *fakeLoadouts) Loadout(_ context.Context, _ port.CharacterID) (port.SavedLoadout, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	return f.saved, f.err
}

func (f *fakeLoadouts) set(s port.SavedLoadout) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saved = s
}

func (f *fakeLoadouts) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads
}

func TestLoadoutRestoredOnJoinAndReloaded(t *testing.T) {
	until := time.UnixMilli(epoch.UnixMilli() + 600_000)
	f := &fakeLoadouts{saved: port.SavedLoadout{Version: 3, Found: true, Manual: "qmj_qing",
		Bar: []build.SkillID{"", "qmj_a1"}, Switch: realm.SwitchState{TrialUsed: true, CooldownUntil: until}}}
	r := travelHarnessDeps(t, nil, func(d *Deps) { d.Loadouts = f })
	if f.count() != 1 {
		t.Fatalf("loadout read %d times on join", f.count())
	}
	e, ok := r.playerOn(cityMap, 9)
	if !ok || e.Skills.Manual != "qmj_qing" || !slices.Equal(e.Skills.Bar, []build.SkillID{"", "qmj_a1"}) ||
		e.Skills.LoadoutVersion != 3 || !e.Skills.Switch.TrialUsed {
		t.Fatalf("joined loadout %+v", e.Skills)
	}
	if v := e.SkillView; v.GetManualId() != "qmj_qing" || !slices.Equal(v.GetEquippedSkillIds(), []string{"", "qmj_a1"}) ||
		v.GetManualSwitch().GetReadyAtUnixMs() != until.UnixMilli() {
		t.Fatalf("join view %v", v)
	}
	f.set(port.SavedLoadout{Version: 4, Found: true, Manual: "qmj_sha", Bar: []build.SkillID{"qmj_a1"}})
	r.s.reloadLoadout(9)
	for range 50 {
		r.settle(1)
		if e, _ = r.playerOn(cityMap, 9); e.Skills.LoadoutVersion == 4 {
			break
		}
	}
	if e.Skills.Manual != "qmj_sha" || !slices.Equal(e.Skills.Bar, []build.SkillID{"qmj_a1"}) {
		t.Fatalf("reloaded loadout %+v", e.Skills)
	}
}

// No row: the class's first manual and the bar filled as before.
func TestLoadoutDefaultsFillTheBar(t *testing.T) {
	f := &fakeLoadouts{saved: port.SavedLoadout{Manual: "qmj_sha"}}
	r := travelHarnessDeps(t, nil, func(d *Deps) { d.Loadouts = f })
	e, ok := r.playerOn(cityMap, 9)
	if !ok || e.Skills.Manual != "qmj_sha" || len(e.Skills.Bar) == 0 || e.Skills.LoadoutSaved {
		t.Fatalf("joined loadout %+v", e.Skills)
	}
}

func TestLoadoutJoinRefusedWithoutRead(t *testing.T) {
	f := &fakeLoadouts{err: port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "db down")}
	src, maps := handoffFixture(t)
	rt, err := Assemble(src, Options{Maps: maps})
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, clk: newFakeClock(), store: newMemStore(), dl: &frames{}, ev: &events{}, rt: rt}
	h.s, err = NewService(Deps{Clock: h.clk, Downlink: h.dl, Store: h.store, Telemetry: h.ev, Runtime: rt, Loadouts: f})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.join(9, "c-9"); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Fatalf("join without the loadout: %v, want UNAVAILABLE", err)
	}
}

// The runtime reads switch_rule.precondition: the formal manuals ask for a
// safe zone and no combat.
func TestAssembleBindsSwitchPrecondition(t *testing.T) {
	src, maps := handoffFixture(t)
	rt, err := Assemble(src, Options{Maps: maps})
	if err != nil {
		t.Fatal(err)
	}
	if !rt.switchPre.safeZone || !rt.switchPre.outOfCombat {
		t.Fatalf("switch precondition %+v", rt.switchPre)
	}
	lc := rt.loadoutConfig(nil)
	if !lc.SafeZone || !lc.OutOfCombat || lc.Currency != "spirit_stone" || lc.Realm.Cultivation.Switch.Minutes == 0 {
		t.Fatalf("loadout config %+v", lc)
	}
}
