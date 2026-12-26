package world

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-A18b (总指挥 2026-12-26): an escort interrupted (escorter death,
// leaving the map, abandon, a server restart) starts again from the last
// checkpoint reached when the player talks to the NPC again. The point
// comes from the quest progress the book committed (the MECHANIC
// objective's count, QuestWatch.Progress): the copy appears at that
// checkpoint's marker, EscortStateChanged reports it as reached, and only
// the remaining legs are walked. Re-sent facts keep their fixed roots.

// escortProgress is a log whose escort objective has n checkpoints
// committed.
func escortProgress(v int64, n int64) port.QuestLog {
	return port.QuestLog{Version: v, Watches: []port.QuestWatch{{Kind: port.QuestMechanic, Ref: escMech, Progress: n}}}
}

// commitCP1 is the book having counted cp1: the log read next carries it.
func commitCP1(r *travelRig, f *fakeQuests) {
	f.set(escortProgress(10, 1))
	r.s.reloadQuests(9)
	r.settle(10)
}

// restartAtCP1 opens the NPC again from the start spot and checks the copy
// appears at cp1 reporting one checkpoint reached, then walks to the end
// with the roots counted once each.
func restartAtCP1(t *testing.T, r *travelRig, f *fakeQuests, conn port.ConnID) {
	t.Helper()
	r.placeAt(marshMap, 9, escStart)
	r.settle(2)
	r.dl.take(conn)
	r.openEscortNPC(9, conn)
	n := r.escortNPCs()
	if n.copy == 0 || n.at.Y != escCP1.Y || n.at.X < escCP1.X || n.at.X > escCP1.X+1000 { // a step or two walked since
		t.Fatalf("restarted copy %+v, want at cp1 %v", n, escCP1)
	}
	if got := r.escortLog(conn, 0); len(got.states) == 0 || got.states[0] != "FOLLOWING 1" {
		t.Fatalf("restart states %q, want FOLLOWING 1 first", got.states)
	}
	r.follow(40) // the final leg only: 8 m
	if r.escortNPCs().copy != 0 {
		t.Fatal("escort not finished after the final leg")
	}
	if got := escortRoots(t, f); !slices.Equal(distinct(got), []string{escRoot1, escRoot2}) {
		t.Fatalf("roots %v", got)
	}
}

func TestEscortRestartsFromLastCheckpointAfterDeath(t *testing.T) {
	r, f := escortRig(t)
	r.openEscortNPC(9, "c-9")
	r.follow(34)
	commitCP1(r, f)
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) { kill(sc, 9) })
	r.settle(3)
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) {
		if e, ok := sc.Entities().ByCharacter(9); ok {
			e.Alive, e.Life, e.Combat.HP = true, entity.LifeAlive, 1000
		}
	})
	restartAtCP1(t, r, f, "c-9")
}

func TestEscortRestartsFromLastCheckpointAfterLeavingTheMap(t *testing.T) {
	r, f := escortRig(t)
	r.openEscortNPC(9, "c-9")
	r.follow(34)
	commitCP1(r, f)
	if _, err := r.leave(9, "c-9", port.LeaveDisconnect); err != nil {
		t.Fatal(err)
	}
	if _, err := r.join(9, "c-9b"); err != nil {
		t.Fatal(err)
	}
	if !r.waitMap(9, marshMap, 100) {
		t.Fatalf("rejoined on %s", r.mapOf(9))
	}
	restartAtCP1(t, r, f, "c-9b")
}

func TestEscortRestartsFromLastCheckpointAfterAbandon(t *testing.T) {
	r, f := escortRig(t)
	r.openEscortNPC(9, "c-9")
	r.follow(34)
	commitCP1(r, f)
	r.placeAt(marshMap, 9, escFar)
	r.settle(140)
	if r.escortNPCs().copy != 0 {
		t.Fatal("escort not abandoned")
	}
	restartAtCP1(t, r, f, "c-9")
}

// A server restart: a fresh world whose book already holds cp1.
func TestEscortRestartsFromLastCheckpointAfterServerRestart(t *testing.T) {
	f := &fakeQuests{log: escortProgress(1, 1)}
	r := travelHarnessDeps(t, escortRows, func(d *Deps) { d.Quests = f })
	r.toMarsh()
	restartAtCP1(t, r, f, "c-9")
}
