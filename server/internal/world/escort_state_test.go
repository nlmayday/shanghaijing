package world

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-A18 protocol: the escort copy enters the escorter's view flagged
// ENTITY_FLAG_ESCORT; EscortStateChanged goes to the escorter alone, once
// per change of state, checkpoints reached or abandon countdown, and once
// at the end with its reason.

// escortLog is what conn received: the escort events, compacted to
// "STATE reached abandon? END" strings, and the flags of every entered
// copy.
type escortLog struct {
	states []string
	flags  [][]pb.EntityFlag
}

func (r *travelRig) escortLog(conn port.ConnID, copyID uint64) escortLog {
	var out escortLog
	for _, env := range r.dl.take(conn) {
		u := env.GetWorldTickUpdate()
		for _, a := range u.GetEntered() {
			if copyID != 0 && a.GetRef().GetEntityId() == copyID {
				out.flags = append(out.flags, a.GetFlags())
			}
		}
		for _, ev := range u.GetEvents() {
			x := ev.GetEscortStateChanged()
			if x == nil {
				continue
			}
			if x.GetEscortId() != escID || x.GetMechanicEventId() != escMech || x.GetCheckpointCount() != 2 ||
				(copyID != 0 && x.GetEscortEntityId() != copyID) {
				r.t.Fatalf("escort event %v", x)
			}
			s := fmt.Sprintf("%s %d", strings.TrimPrefix(x.GetState().String(), "ESCORT_STATE_"), x.GetCheckpointsReached())
			if x.GetAbandonAtUnixMs() != 0 {
				s += " countdown"
			}
			if x.GetEndReason() != pb.EscortEnd_ESCORT_END_UNSPECIFIED {
				s += " " + strings.TrimPrefix(x.GetEndReason().String(), "ESCORT_END_")
			}
			out.states = append(out.states, s)
		}
	}
	return out
}

func wantStates(t *testing.T, got escortLog, want ...string) {
	t.Helper()
	if !slices.Equal(got.states, want) {
		t.Fatalf("escort states %q, want %q", got.states, want)
	}
}

func TestEscortCopyFlaggedAndSuccessStates(t *testing.T) {
	r, _ := escortRig(t)
	r.dl.take("c-9")
	r.openEscortNPC(9, "c-9")
	n := r.escortNPCs()
	r.follow(80)
	got := r.escortLog("c-9", uint64(n.copy))
	if len(got.flags) != 1 || !slices.Contains(got.flags[0], pb.EntityFlag_ENTITY_FLAG_ESCORT) {
		t.Fatalf("copy entered with flags %v", got.flags)
	}
	wantStates(t, got, "FOLLOWING 0", "FOLLOWING 1", "ENDED 2 SUCCESS")
}

func TestEscortWaitingStates(t *testing.T) {
	r, _ := escortRig(t)
	r.openEscortNPC(9, "c-9")
	r.placeAt(marshMap, 9, escFar)
	r.settle(30)
	r.follow(5)
	got := r.escortLog("c-9", 0)
	wantStates(t, got, "FOLLOWING 0", "FOLLOWING 0 countdown", "WAITING 0 countdown", "FOLLOWING 0")
}

func TestEscortEndReasons(t *testing.T) {
	r, _ := escortRig(t)
	r.openEscortNPC(9, "c-9")
	r.follow(34)
	r.placeAt(marshMap, 9, escFar)
	r.settle(140)
	wantStates(t, r.escortLog("c-9", 0), "FOLLOWING 0", "FOLLOWING 1", "FOLLOWING 1 countdown", "WAITING 1 countdown",
		"ENDED 1 ABANDONED_TOO_FAR")

	r.placeAt(marshMap, 9, escStart)
	r.settle(2)
	r.openEscortNPC(9, "c-9")
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) { kill(sc, 9) })
	r.settle(3)
	wantStates(t, r.escortLog("c-9", 0), "FOLLOWING 0", "ENDED 0 ESCORTER_DIED")

	r2, f := escortRig(t)
	r2.openEscortNPC(9, "c-9")
	f.set(port.QuestLog{Version: 2})
	r2.s.reloadQuests(9)
	r2.settle(20)
	wantStates(t, r2.escortLog("c-9", 0), "FOLLOWING 0", "ENDED 0 OBJECTIVE_GONE")
}

func TestEscortRecoveringState(t *testing.T) {
	r, _ := escortRig(t)
	r.openEscortNPC(9, "c-9")
	r.follow(36)
	n := r.escortNPCs()
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) {
		if e, ok := sc.Entities().Get(n.copy); ok {
			e.Action = entity.ActionLocked
		}
	})
	r.follow(30)
	got := r.escortLog("c-9", 0)
	if len(got.states) < 4 || !slices.Equal(got.states[:4], []string{"FOLLOWING 0", "FOLLOWING 1", "RECOVERING 1", "FOLLOWING 1"}) {
		t.Fatalf("escort states %q", got.states)
	}
}

// The other character gets no escort event.
func TestEscortStatesOnlyToTheEscorter(t *testing.T) {
	r, _ := escortRig(t)
	r.store.rows[10] = port.CharacterState{Character: 10, Map: marshMap, PosXMM: int32(escStart.X), PosYMM: int32(escStart.Y) + 500,
		HP: 1000, MP: 1000, SnapshotUnixMs: 1}
	if _, err := r.join(10, "c-10"); err != nil {
		t.Fatal(err)
	}
	r.settle(3)
	r.openEscortNPC(9, "c-9")
	r.settle(5)
	if got := r.escortLog("c-10", 0); len(got.states) != 0 || len(got.flags) != 0 {
		t.Fatalf("other character got %+v", got)
	}
}
