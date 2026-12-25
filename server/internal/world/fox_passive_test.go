package world

import (
	"context"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Bot pacing run 2026-12-26 (docs/reports/chapter1-pacing-2026-12-26.md,
// finding 4) and controller ruling 2026-12-26: the tutorial foxes respawn
// every 5 s next to where they died, pulled a player who killed one and
// stood still, and kept them in combat so tutorial step 3 (equip) was
// refused with WORLD_IN_COMBAT. The tutorial fox m101_tut is passive: it
// never pulls (aggro radius 0 in its template) and only fights back when
// hit. On the formal w01 wiring: a player standing among the foxes is not
// attacked unprovoked; after killing one and stopping, it leaves combat
// within the PVE out-of-combat window without walking away, while the
// pool respawns around it.

// foxBites counts the bites of tutorial foxes on me in the frames sent to c1.
func foxBites(h *harness, me entity.ID) (n int) {
	for _, f := range h.dl.take("c1") {
		for _, e := range f.GetWorldTickUpdate().GetEvents() {
			if d := e.GetDamageDealt(); d != nil && d.GetTargetEntityId() == uint64(me) && isFox(h, entity.ID(d.GetSourceEntityId())) {
				n++
			}
		}
	}
	return n
}

// besideFox teleports the player within a step of the tutorial fox
// nearest foxFight (a passive fox does not come to the player) and
// returns that fox and the player's entity.
func besideFox(h *harness) (target, me entity.ID) {
	h.t.Helper()
	var at geom.Pt
	h.onLoop(char, func(zone.Tick) {
		me = h.player().ID
		best := int64(1 << 62)
		for _, f := range tutorialFoxes(h) {
			if d := geom.Dist2(f.Move.Pos(), foxFight); d < best {
				best, target, at = d, f.ID, f.Move.Pos()
			}
		}
	})
	if target == 0 {
		h.t.Fatal("no tutorial fox on the map")
	}
	for _, off := range []geom.Pt{{X: 1200}, {X: -1200}, {Y: 1200}, {Y: -1200}} {
		_, err := await(h, func() (*pb.TeleportResponse, error) {
			return h.s.Teleport(context.Background(), gmA, &pb.TeleportRequest{Target: charTarget(char),
				Position: &pb.Vec2{XMm: int32(at.X + off.X), YMm: int32(at.Y + off.Y)}})
		})
		if err == nil {
			return target, me
		}
	}
	h.t.Fatalf("no standable spot beside the fox at %v", at)
	return 0, 0
}

func TestTutorialFoxesArePassive(t *testing.T) {
	h := newGMHarness(t)
	h.steps(20) // the tutorial pool fills
	target, me := besideFox(h)
	near := 0
	h.onLoop(char, func(zone.Tick) {
		p := h.player().Move.Pos()
		for _, f := range tutorialFoxes(h) {
			if geom.Dist2(f.Move.Pos(), p) <= 8000*8000 { // inside m101's 8 m aggro radius
				near++
			}
		}
	})
	if near < 2 {
		t.Fatalf("%d tutorial foxes within 8 m of the player, want the pool around it", near)
	}
	h.dl.take("c1")

	// Five seconds standing among the foxes: nobody pulls.
	for range 100 {
		h.step()
		if n := foxBites(h, me); n > 0 {
			t.Fatalf("a fox bit a player that never attacked (%d bites)", n)
		}
		h.onLoop(char, func(zone.Tick) {
			if p := h.player(); p.Combat.State.Active {
				t.Fatal("the player is in combat without attacking")
			}
			for _, f := range tutorialFoxes(h) {
				if f.Mob.State == entity.MobChase {
					t.Fatalf("fox %d chases a player that never attacked", f.ID)
				}
			}
		})
	}

	// Kill the nearest fox, then stop; it fought back meanwhile.
	deliver := func(env *pb.Envelope) {
		if err := h.s.Deliver(port.Command{Character: char, Conn: "c1", Envelope: env}); err != nil {
			t.Fatal(err)
		}
	}
	deliver(&pb.Envelope{RequestId: "auto", Payload: &pb.Envelope_AutoAttack{AutoAttack: &pb.AutoAttack{On: true, TargetEntityId: uint64(target)}}})
	bitten, dead := 0, false
	for i := 0; i < 1200 && !dead; i++ { // at most 60 s
		h.step()
		bitten += foxBites(h, me)
		h.onLoop(char, func(zone.Tick) {
			e, ok := h.s.instances["w01"].sc.Entities().Get(target)
			dead = !ok || !e.Alive
		})
	}
	if !dead {
		t.Fatal("the fox never died")
	}
	if bitten == 0 {
		t.Fatal("the attacked fox never fought back")
	}
	deliver(&pb.Envelope{RequestId: "stop", Payload: &pb.Envelope_AutoAttack{AutoAttack: &pb.AutoAttack{On: false}}})

	// Stand still: out of combat within the window, never bitten again,
	// while the pool respawns (5 s) around the player.
	window := h.rt.session.PVE
	var stand geom.Pt
	var lastEvent, killedAt, combatEnd num.Millis
	h.onLoop(char, func(tk zone.Tick) {
		p := h.player()
		stand, killedAt, lastEvent = p.Move.Pos(), tk.At, p.Combat.State.Last
	})
	for range 300 { // 15 s: covers the window and two respawn delays
		h.step()
		if n := foxBites(h, me); n > 0 {
			t.Fatalf("a fox bit the standing player after the kill (%d bites)", n)
		}
		h.onLoop(char, func(tk zone.Tick) {
			p := h.player()
			if p.Move.Pos() != stand {
				t.Fatalf("the player moved from %v to %v", stand, p.Move.Pos())
			}
			if p.Combat.State.Active {
				lastEvent = p.Combat.State.Last
			} else if combatEnd == 0 {
				combatEnd = tk.At
			}
		})
	}
	if combatEnd == 0 || combatEnd > lastEvent+window+100 { // onLoop runs a tick after the step
		t.Fatalf("player left combat at %d, last combat event %d, window %d (killed at %d)", combatEnd, lastEvent, window, killedAt)
	}
	if lastEvent > killedAt {
		t.Fatalf("a combat event at %d after the kill at %d", lastEvent, killedAt)
	}
	alive := 0
	h.onLoop(char, func(zone.Tick) { alive = len(tutorialFoxes(h)) })
	if alive < 4 {
		t.Fatalf("%d tutorial foxes alive after the respawn delay, want the pool's 4", alive)
	}
}
