package world

import (
	"context"
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// ISS-408 后续（总指挥裁定 2026-12-31，测试先行）：GM 改节点在地图循环外提交后，世界向角色所在循环投递
// 重读命令（与 ReloadGear 同一方式）：循环外读进度与装配，在循环里应用，并重读容器视图（容量）；在线
// 测试号降节点后技能栏不再带已锁住的技能、放它被拒，玩家收到技能同步。世界从不写装配，只能把较新的
// 版本装进内存，旧快照晚到也不会把旧装配装回来。

type realmReloadRig struct {
	*travelRig
	growth   *fakeGrowth
	loadouts *fakeLoadouts
	locked   build.SkillID
}

// newRealmReloadRig joins character 9 at node 3 with a node-3 skill on its
// saved bar.
func newRealmReloadRig(t *testing.T) *realmReloadRig {
	t.Helper()
	g := &fakeGrowth{p: port.Progress{Version: 3, Node: 3, Required: 2000}}
	l := &fakeLoadouts{}
	r := travelHarnessDeps(t, nil, func(d *Deps) { d.Growth, d.Loadouts = g, l })
	own := r.rt.unlocks["qmj"][3]
	if len(own) == 0 {
		t.Fatal("no qmj skill unlocks at node 3")
	}
	rig := &realmReloadRig{travelRig: r, growth: g, loadouts: l, locked: build.SkillID(own[0])}
	l.set(port.SavedLoadout{Version: 3, Found: true, Manual: "qmj_qing", Bar: []build.SkillID{"qmj_a1", rig.locked}})
	r.s.reloadLoadout(9)
	for range 50 {
		r.settle(1)
		if e, _ := r.playerOn(cityMap, 9); e.Skills.LoadoutVersion == 3 {
			break
		}
	}
	if e, _ := r.playerOn(cityMap, 9); e.Skills.Node != 3 || !slices.Contains(e.Skills.Bar, rig.locked) {
		t.Fatalf("set-up: node %d bar %v, want node 3 with %s", e.Skills.Node, e.Skills.Bar, rig.locked)
	}
	r.dl.take("c-9")
	return rig
}

type reloadOut struct {
	ok  bool
	err error
}

func (r *realmReloadRig) reload() reloadOut {
	return whileStepping(r.travelRig, func() reloadOut {
		ok, err := r.s.ReloadRealm(context.Background(), 9)
		return reloadOut{ok, err}
	})
}

// lowerTo1 commits what GM_SET_REALM_NODE leaves in the stores at node 1:
// a newer progress and the bar refitted (rules/skill.FitBar) without the
// locked skill.
func (r *realmReloadRig) lowerTo1() {
	r.growth.set(port.Progress{Version: 4, Node: 1, Required: 1000})
	r.loadouts.set(port.SavedLoadout{Version: 4, Found: true, Manual: "qmj_sha", Bar: []build.SkillID{"qmj_a1"}})
}

func selfSkills(list []*pb.Envelope) []*pb.SelfSkillsChanged {
	var out []*pb.SelfSkillsChanged
	for _, env := range list {
		for _, ev := range env.GetWorldTickUpdate().GetEvents() {
			if v := ev.GetSelfSkillsChanged(); v != nil {
				out = append(out, v)
			}
		}
	}
	return out
}

func TestGMNodeReloadLocksTheSkillOfAnOnlineCharacter(t *testing.T) {
	r := newRealmReloadRig(t)
	views := r.kernel.viewCount()
	r.lowerTo1()
	if got := r.reload(); got.err != nil || !got.ok {
		t.Fatalf("reload: %v %v", got.ok, got.err)
	}
	e, _ := r.playerOn(cityMap, 9)
	if e.Skills.Node != 1 || e.Skills.Progress.Version != 4 {
		t.Fatalf("node %d version %d after the reload returned, want 1 and 4", e.Skills.Node, e.Skills.Progress.Version)
	}
	if e.Skills.Manual != "qmj_sha" || e.Skills.LoadoutVersion != 4 || slices.Contains(e.Skills.Bar, r.locked) {
		t.Fatalf("loadout after the reload: manual %s version %d bar %v", e.Skills.Manual, e.Skills.LoadoutVersion, e.Skills.Bar)
	}
	r.settle(2)
	ch := selfSkills(r.dl.take("c-9"))
	if len(ch) == 0 {
		t.Fatal("no SelfSkillsChanged after the reload")
	}
	last := ch[len(ch)-1]
	if slices.Contains(last.GetEquippedSkillIds(), string(r.locked)) || slices.Contains(last.GetUnlockedSkillIds(), string(r.locked)) ||
		last.GetManualId() != "qmj_sha" {
		t.Fatalf("last skill sync %v still carries %s", last, r.locked)
	}
	// The capacity view (containers) is reloaded through the asset kernel.
	if r.kernel.viewCount() <= views {
		t.Fatal("container view not reloaded")
	}
	r.kernel.mu.Lock()
	v := r.kernel.views[len(r.kernel.views)-1]
	r.kernel.mu.Unlock()
	if !slices.Contains(v.View.GetKinds(), pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS) {
		t.Fatalf("view reloaded %v, want CONTAINERS", v.View.GetKinds())
	}
	r.send(&pb.Envelope{RequestId: "s-1", Payload: &pb.Envelope_SkillSubmit{SkillSubmit: &pb.SkillSubmit{CastSeq: 1,
		SkillId: string(r.locked), Facing: &pb.Direction{}}}})
	r.settle(4)
	if codes := errorCodes(r.dl.take("c-9")); len(codes) != 1 || codes[0] != pb.ErrorCode_ERROR_CODE_SKILL_NOT_UNLOCKED {
		t.Fatalf("cast of the locked skill: %v, want SKILL_NOT_UNLOCKED", codes)
	}
	// A character in no map: nothing to reload, not an error.
	if got := whileStepping(r.travelRig, func() reloadOut {
		ok, err := r.s.ReloadRealm(context.Background(), 77)
		return reloadOut{ok, err}
	}); got.ok || got.err != nil {
		t.Fatalf("reload of a character in no map: %v %v", got.ok, got.err)
	}
}

// The world never writes the loadout (only SKILL_LOADOUT_SET, MANUAL_SWITCH
// and GM_SET_REALM_NODE do, in the asset kernel); what it can do wrong is
// put an older snapshot back into memory. A read from before the GM set
// arriving after the reload changes nothing.
func TestGMNodeReloadIsNotUndoneByAnOlderSnapshot(t *testing.T) {
	r := newRealmReloadRig(t)
	r.lowerTo1()
	if got := r.reload(); got.err != nil || !got.ok {
		t.Fatalf("reload: %v %v", got.ok, got.err)
	}
	old := port.SavedLoadout{Version: 3, Found: true, Manual: "qmj_qing", Bar: []build.SkillID{"qmj_a1", r.locked}}
	r.onMap(cityMap, func(t zone.Tick, sc *scene.Scene) {
		sc.LoadoutLoaded(t, 9, old, nil)
		sc.ProgressLoaded(t, 9, port.Progress{Version: 3, Node: 3, Required: 2000}, scene.GrowthCause{}, nil)
	})
	e, _ := r.playerOn(cityMap, 9)
	if e.Skills.Node != 1 || e.Skills.LoadoutVersion != 4 || slices.Contains(e.Skills.Bar, r.locked) {
		t.Fatalf("older snapshots put back node %d version %d bar %v", e.Skills.Node, e.Skills.LoadoutVersion, e.Skills.Bar)
	}
}

// A character with no saved loadout plays the default bar the world filled
// at its old node; the kernel starts it from the default of the stored
// node (ISS-351), so the reload refills it at the new node.
func TestGMNodeReloadRefillsADefaultBar(t *testing.T) {
	g := &fakeGrowth{p: port.Progress{Version: 3, Node: 3, Required: 2000}}
	l := &fakeLoadouts{}
	r := travelHarnessDeps(t, nil, func(d *Deps) { d.Growth, d.Loadouts = g, l })
	locked := map[build.SkillID]bool{}
	for _, id := range r.rt.unlocks["qmj"][3] {
		locked[build.SkillID(id)] = true
	}
	before, _ := r.playerOn(cityMap, 9)
	if before.Skills.LoadoutSaved || len(before.Skills.Bar) == 0 {
		t.Fatalf("set-up: default bar %v saved %v", before.Skills.Bar, before.Skills.LoadoutSaved)
	}
	g.set(port.Progress{Version: 4, Node: 1, Required: 1000})
	got := whileStepping(r, func() reloadOut {
		ok, err := r.s.ReloadRealm(context.Background(), 9)
		return reloadOut{ok, err}
	})
	if got.err != nil || !got.ok {
		t.Fatalf("reload: %v %v", got.ok, got.err)
	}
	e, _ := r.playerOn(cityMap, 9)
	for _, id := range e.Skills.Bar {
		if locked[id] {
			t.Fatalf("default bar at node 1 %v holds node-3 skill %s", e.Skills.Bar, id)
		}
	}
	if e.Skills.LoadoutSaved {
		t.Fatal("refilled default bar marked saved")
	}
}
