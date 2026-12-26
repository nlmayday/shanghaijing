package sync_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
)

// kindStance is a stand-in relation: same kind friendly, else hostile.
func kindStance(viewer, other *entity.Entity) pb.GroundAreaStance {
	if viewer.Kind == other.Kind {
		return pb.GroundAreaStance_GROUND_AREA_STANCE_FRIENDLY
	}
	return pb.GroundAreaStance_GROUND_AREA_STANCE_HOSTILE
}

func stanceWorld(t *testing.T, rel func(v, o *entity.Entity) pb.GroundAreaStance) *world {
	t.Helper()
	w := newWorld(t, testBudget)
	sy, err := wsync.New(wsync.Config{MapID: "w01", TickHz: 20, BudgetBytes: testBudget, Downlink: w.dl, Stance: rel})
	if err != nil {
		t.Fatal(err)
	}
	w.sy = sy
	return w
}

func appearanceOf(list []*pb.EntityAppearance, id entity.ID) *pb.EntityAppearance {
	for _, a := range list {
		if a.GetRef().GetEntityId() == uint64(id) {
			return a
		}
	}
	return nil
}

// P2-C12: EntityAppearance.stance is relative to each viewer, in the
// snapshot and on entering view; the same entity reads differently to two
// viewers in the same tick.
func TestAppearanceStancePerViewer(t *testing.T) {
	w := stanceWorld(t, kindStance)
	p1 := w.add(entity.Player, 1, 100_000, 100_000)
	p2 := w.add(entity.Player, 2, 101_000, 100_000)
	mob := w.add(entity.Monster, 0, 102_000, 100_000)
	w.step(append(see(w, p1, p2, mob), see(w, p2, p1, mob)...), nil, nil)
	snap := w.dl.take("c1")[0].GetWorldSnapshot()
	if a := appearanceOf(snap.GetVisible(), mob.ID); a.GetStance() != pb.GroundAreaStance_GROUND_AREA_STANCE_HOSTILE {
		t.Fatalf("p1 sees the monster as %v", a.GetStance())
	}
	if a := appearanceOf(snap.GetVisible(), p2.ID); a.GetStance() != pb.GroundAreaStance_GROUND_AREA_STANCE_FRIENDLY {
		t.Fatalf("p1 sees p2 as %v", a.GetStance())
	}
	w.dl.take("c2")
	// A second monster entering view carries the stance too.
	mob2 := w.add(entity.Monster, 0, 103_000, 100_000)
	w.v[aoi.ID(p1.ID)] = append(w.v[aoi.ID(p1.ID)], aoi.ID(mob2.ID))
	w.v[aoi.ID(p2.ID)] = append(w.v[aoi.ID(p2.ID)], aoi.ID(mob2.ID))
	w.step([]aoi.Event{{Observer: aoi.ID(p1.ID), Target: aoi.ID(mob2.ID), Enter: true},
		{Observer: aoi.ID(p2.ID), Target: aoi.ID(mob2.ID), Enter: true}}, nil, nil)
	a := appearanceOf(update(t, w.dl.take("c1")[0]).GetEntered(), mob2.ID)
	if a.GetStance() != pb.GroundAreaStance_GROUND_AREA_STANCE_HOSTILE {
		t.Fatalf("entered stance %v", a.GetStance())
	}
}

// Two viewers with different relations to one entity get different stances
// in the same tick (the shared appearance is per stance).
func TestAppearanceStanceDiffersByViewer(t *testing.T) {
	// p1 is hostile to the target, p2 friendly: decided by the viewer ID.
	var p1ID entity.ID
	rel := func(v, o *entity.Entity) pb.GroundAreaStance {
		if v.ID == p1ID {
			return pb.GroundAreaStance_GROUND_AREA_STANCE_HOSTILE
		}
		return pb.GroundAreaStance_GROUND_AREA_STANCE_FRIENDLY
	}
	w := stanceWorld(t, rel)
	p1 := w.add(entity.Player, 1, 100_000, 100_000)
	p1ID = p1.ID
	p2 := w.add(entity.Player, 2, 101_000, 100_000)
	tgt := w.add(entity.Player, 3, 102_000, 100_000)
	tgt.Conn = ""
	w.step(append(see(w, p1, tgt), see(w, p2, tgt)...), nil, nil)
	s1 := appearanceOf(w.dl.take("c1")[0].GetWorldSnapshot().GetVisible(), tgt.ID)
	s2 := appearanceOf(w.dl.take("c2")[0].GetWorldSnapshot().GetVisible(), tgt.ID)
	if s1.GetStance() != pb.GroundAreaStance_GROUND_AREA_STANCE_HOSTILE ||
		s2.GetStance() != pb.GroundAreaStance_GROUND_AREA_STANCE_FRIENDLY {
		t.Fatalf("stances %v / %v, want HOSTILE / FRIENDLY", s1.GetStance(), s2.GetStance())
	}
}

// A relation change (party join or leave today; attack modes, red name and
// guild later) resends the affected entities' appearances, with the new
// stance, to the viewers that see them, and a changed viewer gets every
// entity it sees again.
func TestRelationChangeResendsAppearance(t *testing.T) {
	friendly := false
	rel := func(v, o *entity.Entity) pb.GroundAreaStance {
		if friendly {
			return pb.GroundAreaStance_GROUND_AREA_STANCE_FRIENDLY
		}
		return pb.GroundAreaStance_GROUND_AREA_STANCE_NEUTRAL
	}
	w := stanceWorld(t, rel)
	p1 := w.add(entity.Player, 1, 100_000, 100_000)
	p2 := w.add(entity.Player, 2, 101_000, 100_000)
	w.step(append(see(w, p1, p2), see(w, p2, p1)...), nil, nil)
	w.dl.take("c1")
	w.dl.take("c2")
	w.step(nil, nil, nil)
	if f := w.dl.take("c1"); len(f) != 0 {
		t.Fatalf("idle tick sent %v", f)
	}
	friendly = true // p2 joins p1's party
	w.sy.RelationChanged(p2.ID)
	w.step(nil, nil, nil)
	f1, f2 := w.dl.take("c1"), w.dl.take("c2")
	if len(f1) != 1 || appearanceOf(update(t, f1[0]).GetEntered(), p2.ID).GetStance() != pb.GroundAreaStance_GROUND_AREA_STANCE_FRIENDLY {
		t.Fatalf("p1 frames %v, want p2 re-entered FRIENDLY", f1)
	}
	if len(f2) != 1 || appearanceOf(update(t, f2[0]).GetEntered(), p1.ID).GetStance() != pb.GroundAreaStance_GROUND_AREA_STANCE_FRIENDLY {
		t.Fatalf("p2 frames %v, want p1 re-entered FRIENDLY", f2)
	}
	w.step(nil, nil, nil)
	if f := w.dl.take("c1"); len(f) != 0 {
		t.Fatalf("resend repeated: %v", f)
	}
}
