package world

import (
	"errors"
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/hit"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/escort"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-A18 on the assembled world (travel harness, test_marsh): an escort
// from configuration rows (test values, not formal data). A character
// whose objective waits for the escort's mechanic event opens the escort
// NPC's menu next to it; a personal copy of the NPC (seen by the escorter
// only; the others keep seeing the NPC at its stand) walks the route
// npc_marsh_escort_stand (12, 10) → esc_marsh_cp1 (20, 10) → esc_marsh_cp2
// (28, 10) at 5 m/s. Each checkpoint reached hands out the escort's
// MECHANIC fact rooted per character, map, escort and checkpoint, together
// with the checkpoints reached before (a replay the quest book counts
// once).

const (
	escMech = "mech_test_marsh_escort"
	escID   = "esc_test_marsh"
	escNPC  = "npc_test_escort"
)

var (
	escStand  = geom.Pt{X: 12_000, Y: 10_000}
	escCP1    = geom.Pt{X: 20_000, Y: 10_000}
	escStart  = geom.Pt{X: 12_000, Y: 12_000} // within start_radius_m 4 of the stand
	escFollow = geom.Pt{X: 20_000, Y: 13_000} // within escort_radius_m 12 of the whole route
	escFar    = geom.Pt{X: 20_000, Y: 45_000}
)

func escortRows(src fixtureSource) {
	src.extra["npc/npcs"] = append(src.extra["npc/npcs"], map[string]any{
		"id": escNPC, "display_name_key": "loc.npc.test_escort.name", "npc_id": escNPC, "region": "qingqiu",
		"map_id": "test_marsh", "stand_marker_id": "npc_marsh_escort_stand", "faction": "NEUTRAL", "service_ids": []any{},
		"risk_state": "SAFE", "visual_id": "CHR_FXCOURIER_BODY_SPRITE_V001", "status": "active"})
	src.extra["quest/escorts"] = append(src.extra["quest/escorts"], map[string]any{
		"id": escID, "escort_id": escID, "map_id": "test_marsh", "npc_id": escNPC, "status": "active",
		"checkpoint_marker_ids": []any{"esc_marsh_cp1", "esc_marsh_cp2"}, "mechanic_event_id": escMech,
		"move_speed_mm_s": int64(5000), "escort_radius_m": 12.0, "start_radius_m": 4.0,
		"wait_after_ms": int64(1000), "abandon_after_ms": int64(6000), "stuck_window_ms": int64(1000),
		"stuck_min_move_m": 0.5})
}

// escortRig is the travel harness with the escort rows, character 9 on
// test_marsh next to the escort NPC, its log watching the escort's event.
func escortRig(t *testing.T) (*travelRig, *fakeQuests) {
	t.Helper()
	f := &fakeQuests{log: mechWatch(escMech)}
	r := travelHarnessDeps(t, escortRows, func(d *Deps) { d.Quests = f })
	r.toMarsh()
	r.placeAt(marshMap, 9, escStart)
	r.settle(2)
	return r, f
}

// escortNPCs are the stand NPC and the escort copy (0 when none) on
// test_marsh, with the copy's position and whom it is for.
type escortNPCs struct {
	stand, copy        entity.ID
	standHidden, owner entity.ID
	at                 geom.Pt
}

func (r *travelRig) escortNPCs() escortNPCs {
	var out escortNPCs
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) {
		for _, e := range sc.Entities().All() {
			if e.Kind != entity.NPC || e.Profile.NPCID != escNPC {
				continue
			}
			if e.OnlyFor == 0 {
				out.stand, out.standHidden = e.ID, e.HiddenFrom
				continue
			}
			out.copy, out.owner, out.at = e.ID, e.OnlyFor, e.Move.Pos()
		}
	})
	return out
}

// openEscortNPC sends character c's NpcServiceOpen for the stand NPC.
func (r *travelRig) openEscortNPC(c port.CharacterID, conn port.ConnID) {
	r.t.Helper()
	n := r.escortNPCs()
	if n.stand == 0 {
		r.t.Fatal("escort NPC not on test_marsh")
	}
	if err := r.s.Deliver(port.Command{Character: c, Conn: conn, Envelope: &pb.Envelope{RequestId: "open",
		Payload: &pb.Envelope_NpcServiceOpen{NpcServiceOpen: &pb.NpcServiceOpen{NpcEntityId: uint64(n.stand)}}}}); err != nil {
		r.t.Fatal(err)
	}
	r.settle(2)
}

// follow keeps character 9 at escFollow for n steps.
func (r *travelRig) follow(n int) {
	r.placeAt(marshMap, 9, escFollow)
	r.settle(n)
}

func escortRoots(t *testing.T, f *fakeQuests) []string {
	t.Helper()
	_, recs := f.state()
	var roots []string
	for _, ev := range recs {
		if ev.Kind != port.QuestMechanic || ev.Ref != escMech || ev.MapID != "test_marsh" || ev.Character != 9 {
			t.Fatalf("unexpected quest record %+v", ev)
		}
		roots = append(roots, ev.RootEventID)
	}
	return roots
}

func distinct(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)
	return slices.Compact(out)
}

const (
	escRoot1 = "escort:9:test_marsh:esc_test_marsh:1"
	escRoot2 = "escort:9:test_marsh:esc_test_marsh:2"
)

func TestEscortWalksTheRouteAndSucceedsAtTheEnd(t *testing.T) {
	r, f := escortRig(t)
	r.openEscortNPC(9, "c-9")
	n := r.escortNPCs()
	if n.copy == 0 || n.owner == 0 || n.standHidden != n.owner {
		t.Fatalf("escort not started: %+v", n)
	}
	r.follow(40) // 8 m at 5 m/s is 32 steps
	if got := escortRoots(t, f); !slices.Equal(got, []string{escRoot1}) {
		t.Fatalf("after cp1: roots %v", got)
	}
	r.follow(40)
	got := escortRoots(t, f)
	if !slices.Equal(distinct(got), []string{escRoot1, escRoot2}) {
		t.Fatalf("after the end: roots %v", got)
	}
	if n := r.escortNPCs(); n.copy != 0 || n.standHidden != 0 {
		t.Fatalf("escort still on the map after success: %+v", n)
	}
}

func TestEscortNeedsTheObjective(t *testing.T) {
	r, f := escortRig(t)
	f.set(port.QuestLog{Version: 2})
	r.s.reloadQuests(9)
	r.settle(20)
	r.openEscortNPC(9, "c-9")
	if n := r.escortNPCs(); n.copy != 0 {
		t.Fatalf("escort started without the objective: %+v", n)
	}
}

func TestEscortStartsOnlyNextToTheNPC(t *testing.T) {
	r, _ := escortRig(t)
	r.placeAt(marshMap, 9, geom.Pt{X: 12_000, Y: 18_000}) // 8 m away: beyond start_radius_m
	r.settle(2)
	r.openEscortNPC(9, "c-9")
	if n := r.escortNPCs(); n.copy != 0 {
		t.Fatalf("escort started from afar: %+v", n)
	}
}

// Outside the escort radius for wait_after_ms the escort stops and waits;
// back inside it walks on.
func TestEscortWaitsForTheEscorter(t *testing.T) {
	r, f := escortRig(t)
	r.openEscortNPC(9, "c-9")
	r.placeAt(marshMap, 9, escFar)
	r.settle(25)
	a := r.escortNPCs().at
	r.settle(20)
	b := r.escortNPCs()
	if b.copy == 0 || a != b.at || a.X >= escCP1.X {
		t.Fatalf("escort did not wait: %v then %+v", a, b)
	}
	if got := escortRoots(t, f); len(got) != 0 {
		t.Fatalf("waiting handed out %v", got)
	}
	r.follow(60)
	if got := escortRoots(t, f); !slices.Contains(got, escRoot1) {
		t.Fatalf("resumed escort: roots %v", got)
	}
}

// Away longer than abandon_after_ms ends the escort; the escorter's death
// ends it too. Both keep the checkpoints reached and allow a restart.
func TestEscortAbandonedAndEscorterDeathEnd(t *testing.T) {
	r, f := escortRig(t)
	r.openEscortNPC(9, "c-9")
	r.follow(34) // cp1 reached; waiting starts 5 m short of cp2
	r.placeAt(marshMap, 9, escFar)
	r.settle(140) // 7 s
	if n := r.escortNPCs(); n.copy != 0 || n.standHidden != 0 {
		t.Fatalf("abandoned escort still on: %+v", n)
	}
	r.placeAt(marshMap, 9, escStart)
	r.settle(2)
	r.openEscortNPC(9, "c-9")
	if n := r.escortNPCs(); n.copy == 0 {
		t.Fatalf("restart refused: %+v", n)
	}
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) { kill(sc, 9) })
	r.settle(3)
	if n := r.escortNPCs(); n.copy != 0 {
		t.Fatalf("escort on after the escorter died: %+v", n)
	}
	if got := escortRoots(t, f); !slices.Equal(distinct(got), []string{escRoot1}) {
		t.Fatalf("roots %v", got)
	}
}

// A disconnect (leaving the map) ends the escort: the copy leaves and the
// stand NPC is back for everyone; the checkpoints reached stay counted
// (the book's). This fake book never commits a count, so the rejoined
// escort starts again from the stand (with a committed count it resumes at
// the last checkpoint, P2-A18b, escort_restart_test.go); reaching cp1 again hands out
// the same root (counted once).
func TestEscortEndsOnDisconnectAndRestarts(t *testing.T) {
	r, f := escortRig(t)
	r.openEscortNPC(9, "c-9")
	r.follow(40)
	if _, err := r.leave(9, "c-9", port.LeaveDisconnect); err != nil {
		t.Fatal(err)
	}
	r.settle(3)
	if n := r.escortNPCs(); n.copy != 0 || n.standHidden != 0 {
		t.Fatalf("escort on after a disconnect: %+v", n)
	}
	if _, err := r.join(9, "c-9b"); err != nil {
		t.Fatal(err)
	}
	if !r.waitMap(9, marshMap, 100) {
		t.Fatalf("rejoined on %s", r.mapOf(9))
	}
	r.placeAt(marshMap, 9, escStart)
	r.settle(3)
	r.openEscortNPC(9, "c-9b")
	n := r.escortNPCs()
	if n.copy == 0 || n.at.X > escStand.X+1000 {
		t.Fatalf("restart: %+v", n)
	}
	r.follow(90)
	got := escortRoots(t, f)
	if !slices.Equal(distinct(got), []string{escRoot1, escRoot2}) {
		t.Fatalf("roots after the restart %v", got)
	}
	if r.escortNPCs().copy != 0 {
		t.Fatal("escort on after success")
	}
}

// The escort stuck (no progress for stuck_window_ms) goes back to the last
// checkpoint reached and goes on; it is not a failure.
func TestEscortStuckGoesBackToTheLastCheckpoint(t *testing.T) {
	r, f := escortRig(t)
	r.openEscortNPC(9, "c-9")
	r.follow(36) // cp1 reached, a little beyond
	n := r.escortNPCs()
	if n.at.X <= escCP1.X {
		t.Fatalf("not past cp1: %+v", n)
	}
	setLock := func(a entity.Action) {
		r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) {
			if e, ok := sc.Entities().Get(n.copy); ok {
				e.Action = a
			}
		})
	}
	setLock(entity.ActionLocked)
	r.follow(30)
	if s := r.escortNPCs(); s.copy != n.copy || s.at != escCP1 {
		t.Fatalf("stuck escort at %+v, want back at cp1 %v", s, escCP1)
	}
	setLock(entity.ActionFree)
	r.follow(60)
	if got := escortRoots(t, f); !slices.Equal(distinct(got), []string{escRoot1, escRoot2}) {
		t.Fatalf("roots %v", got)
	}
}

// The escort is personal: a second character with the same objective
// cannot start it meanwhile, sees the NPC at its stand and not the copy;
// the escorter sees the copy and not the stand NPC. The copy is nobody's
// target.
func TestEscortIsPersonal(t *testing.T) {
	r, _ := escortRig(t)
	r.store.rows[10] = port.CharacterState{Character: 10, Map: marshMap, PosXMM: int32(escStart.X), PosYMM: int32(escStart.Y) + 500,
		HP: 1000, MP: 1000, SnapshotUnixMs: 1}
	if _, err := r.join(10, "c-10"); err != nil {
		t.Fatal(err)
	}
	r.placeAt(marshMap, 10, geom.Pt{X: escStart.X, Y: escStart.Y + 500})
	r.settle(3)
	r.openEscortNPC(9, "c-9")
	first := r.escortNPCs()
	r.openEscortNPC(10, "c-10")
	r.settle(3)
	var copies int
	var seen9, seen10 []aoi.ID
	var hostile bool
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) {
		for _, e := range sc.Entities().All() {
			if e.Kind == entity.NPC && e.OnlyFor != 0 {
				copies++
			}
		}
		p9, _ := sc.Entities().ByCharacter(9)
		p10, _ := sc.Entities().ByCharacter(10)
		seen9, seen10 = slices.Clone(sc.Visible(p9)), slices.Clone(sc.Visible(p10))
		if c, ok := sc.Entities().Get(first.copy); ok {
			hostile = hit.Hostile(p9, c) || hit.Hostile(p10, c)
		}
	})
	if copies != 1 || first.copy == 0 {
		t.Fatalf("%d escort copies (first %+v)", copies, first)
	}
	has := func(v []aoi.ID, id entity.ID) bool { return slices.Contains(v, aoi.ID(id)) }
	if !has(seen9, first.copy) || has(seen9, first.stand) {
		t.Fatalf("escorter sees %v (copy %d, stand %d)", seen9, first.copy, first.stand)
	}
	if has(seen10, first.copy) || !has(seen10, first.stand) {
		t.Fatalf("other character sees %v (copy %d, stand %d)", seen10, first.copy, first.stand)
	}
	if hostile {
		t.Fatal("the escort copy is attackable")
	}
}

// Assembly refuses an escort naming a checkpoint that is not a marker of
// its map, or an NPC that does not stand on it.
func TestAssembleRejectsBadEscort(t *testing.T) {
	for name, mutate := range map[string]func(map[string]any){
		"checkpoint": func(r map[string]any) { r["checkpoint_marker_ids"] = []any{"esc_marsh_cp1", "esc_missing"} },
		"npc":        func(r map[string]any) { r["npc_id"] = "npc_hf_courier" },
	} {
		src, maps := handoffFixture(t)
		escortRows(src)
		mutate(src.extra["quest/escorts"][0])
		if _, err := Assemble(src, Options{Maps: maps}); !errors.Is(err, escort.ErrConfig) {
			t.Errorf("%s: Assemble %v, want escort.ErrConfig", name, err)
		}
	}
}
