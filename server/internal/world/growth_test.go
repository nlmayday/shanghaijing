package world

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// 境界成长（P2-B09）：进世界前同步读一次修为与节点，角色按读到的节点进入（面板、技能书都按它）；
// 读不到拒绝进入（UNAVAILABLE）；修为入账或突破提交后循环外重读，较新版本投回角色当前所在的循环。

type fakeGrowth struct {
	mu    sync.Mutex
	p     port.Progress
	err   error
	reads int
}

func (f *fakeGrowth) Progress(context.Context, port.CharacterID) (port.Progress, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	return f.p, f.err
}

func (f *fakeGrowth) set(p port.Progress) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.p = p
}

func (f *fakeGrowth) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads
}

func TestGrowthReadOnJoinAndReload(t *testing.T) {
	f := &fakeGrowth{p: port.Progress{Version: 3, Node: 2, Cultivation: 5, Required: 1500}}
	r := travelHarnessDeps(t, nil, func(d *Deps) { d.Growth = f })
	if f.count() != 1 {
		t.Fatalf("progress read %d times on join", f.count())
	}
	e, ok := r.playerOn(cityMap, 9)
	if !ok || e.Skills.Node != 2 || !e.Skills.ProgressLoaded || e.Skills.Progress.Version != 3 {
		t.Fatalf("joined at node %d, progress %+v", e.Skills.Node, e.Skills.Progress)
	}
	if an := e.Attrs.Anchors(); an.Node != 2 {
		t.Fatalf("anchors of node %d", an.Node)
	}
	// Unlocks are split by skills.class_owner; the joined qmj character's
	// next unlocks are node 3's qmj skills only.
	own := r.rt.unlocks["qmj"][3]
	if len(own) == 0 || len(r.rt.unlocks["zyw"][3]) == 0 {
		t.Fatalf("runtime unlocks by class %v", r.rt.unlocks)
	}
	for _, id := range own {
		if !strings.HasPrefix(id, "qmj_") {
			t.Fatalf("qmj unlocks hold %q", id)
		}
	}
	if !slices.Equal(e.Skills.NextUnlocks, own) {
		t.Fatalf("next unlocks at node 2: %v, want %v", e.Skills.NextUnlocks, own)
	}
	f.set(port.Progress{Version: 5, Node: 4, Cultivation: 0, Required: 3500})
	r.s.reloadProgress(9, scene.GrowthCause{})
	for range 50 {
		r.settle(1)
		if e, _ = r.playerOn(cityMap, 9); e.Skills.Node == 4 {
			break
		}
	}
	if e.Skills.Node != 4 || e.Skills.Progress.Version != 5 {
		t.Fatalf("reloaded node %d version %d, want 4 and 5", e.Skills.Node, e.Skills.Progress.Version)
	}
}

func TestGrowthJoinRefusedWithoutProgress(t *testing.T) {
	f := &fakeGrowth{err: port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "db down")}
	src, maps := handoffFixture(t)
	rt, err := Assemble(src, Options{Maps: maps})
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, clk: newFakeClock(), store: newMemStore(), dl: &frames{}, ev: &events{}, rt: rt}
	h.s, err = NewService(Deps{Clock: h.clk, Downlink: h.dl, Store: h.store, Telemetry: h.ev, Runtime: rt, Growth: f})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.join(9, "c-9"); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Fatalf("join without the progress: %v, want UNAVAILABLE", err)
	}
}
