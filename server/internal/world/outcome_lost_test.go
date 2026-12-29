package world

import (
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// fillTasks fills in's task queue until zone.Exec refuses (WORLD_BUSY).
func fillTasks(t *testing.T, in *instance) {
	t.Helper()
	for range 1 << 20 {
		if in.z.Exec(func(zone.Tick) {}) != nil {
			return
		}
	}
	t.Fatal("task queue never filled")
}

// ISS-394: a settlement outcome the full task queue refuses is counted as
// a lost asset outcome (the loop's book resubmits the plan after
// asset_tx.loop_outcome_timeout_ms: loot and scene tests); a lost
// presentation notice is counted apart.
func TestLostOutcomesCounted(t *testing.T) {
	f := &fakeKills{answer: func(int) (lootplan.SettleResult, error) { return lootplan.SettleResult{DeathEvent: 77}, nil }}
	r, _ := killRig(t, f)
	in := r.s.instances[cityMap]
	fillTasks(t, in)
	r.s.settleKill(in, testPlan)
	r.s.compareItem(in, scene.CompareRequest{Character: 9})
	m := r.s.Metrics()
	if m.AssetOutcomesLost != 1 || m.NoticesLost != 1 {
		t.Fatalf("metrics %+v", m)
	}
}

// A tutorial drop placement the full task queue refuses marks the map's
// drops stale: the loop asks for its live drops again on its next tick.
func TestLostDropPlacementReloads(t *testing.T) {
	asked := make(chan port.MapInstanceID, 1024)
	r := groundHarness(t, &fakeGround{asked: asked})
	cur, in := r.s.instances[cityMap], r.s.instances[marshMap]
	r.awaitDropsLoaded(marshMap)
	drain(asked)
	fillTasks(t, in)
	r.s.placeTutorialDrop(t.Context(), cur, &lootplan.GroundDropRecord{DropID: 1, MapInstance: string(in.id)})
	if m := r.s.Metrics(); m.AssetOutcomesLost != 1 {
		t.Fatalf("metrics %+v", m)
	}
	r.step()                                 // runs the queued no-ops, then the death phase asks again
	deadline := time.After(10 * time.Second) // a hang bound, not a timing assumption
	for {
		select {
		case got := <-asked:
			if got == in.id {
				return
			}
		case <-deadline:
			t.Fatal("live drops not asked again")
		}
	}
}

// awaitDropsLoaded steps the loops until map m's live drops are loaded.
func (h *harness) awaitDropsLoaded(m port.MapID) {
	h.t.Helper()
	for range 2000 {
		loading := true
		h.onMap(m, func(_ zone.Tick, sc *scene.Scene) { loading = sc.DropsLoading() })
		if !loading {
			return
		}
	}
	h.t.Fatalf("live drops of %s never loaded", m)
}

func drain(c chan port.MapInstanceID) {
	for {
		select {
		case <-c:
		default:
			return
		}
	}
}

// The runtime binds asset_tx.loop_outcome_timeout_ms into the open maps'
// ground rules, above the worst case of one out-of-loop send with its
// resends.
func TestRuntimeBindsOutcomeWait(t *testing.T) {
	r := handoffHarness(t)
	if r.rt.outcomeWait <= 0 || r.rt.ground == nil || r.rt.ground.OutcomeWait != int64(r.rt.outcomeWait) {
		t.Fatalf("outcome wait %d, ground %+v", r.rt.outcomeWait, r.rt.ground)
	}
	worst := num.Millis(r.rt.relocRetries+1)*r.rt.handoffWait + num.Millis(r.rt.relocRetries)*r.rt.relocBackoff
	if r.rt.outcomeWait <= worst {
		t.Fatalf("outcome wait %d not above a send's worst case %d", r.rt.outcomeWait, worst)
	}
}
