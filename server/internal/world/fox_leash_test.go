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

// Frontend playtest 2026-12-25 (build 256e91f3): tutorial step 3 sends a
// new character from the tutorial foxes to 青丘驿 to equip a weapon. The
// report: three m101_tut followed the player to the camp NPCs, kept biting
// and the player never left combat. These tests pin the leash and safe-zone
// rules on the formal w01 wiring; the screenshot shows the character never
// entered the camp (TestTutorialFoxPlaytestSpotIsOutsideTheSafeZone).

// foxFight is where the player stands to pull the tutorial foxes: outside
// the camp's safe zone, inside their 8 m aggro radius.
var foxFight = geom.Pt{X: 33_000, Y: 9_000}

// yiRest is lm_qh_yi_rest (27, 28), the step-3 destination inside the camp.
var yiRest = geom.Pt{X: 27_000, Y: 28_000}

func tutorialFoxes(h *harness) []*entity.Entity {
	var out []*entity.Entity
	for _, e := range h.s.instances["w01"].sc.Entities().All() {
		if e.Kind == entity.Monster && e.Alive && e.Template == "m101_tut" {
			out = append(out, e)
		}
	}
	return out
}

// A new character fights the tutorial foxes (auto attack on one), then
// walks to lm_qh_yi_rest at its own speed along the navmesh (re-sending its
// path every 200 ms like the client; walking ends the auto attack) and
// stands there. Every fox gives up and goes home in a
// bounded time, none bites the player once it stands in the safe zone or
// beyond the fox's chase distance, and the player leaves combat within the
// PVE out-of-combat window of the last hit.
func TestTutorialFoxesGiveUpWhenThePlayerWalksToTheCamp(t *testing.T) {
	h := newGMHarness(t)
	h.steps(20) // the tutorial pool fills
	if _, err := await(h, func() (*pb.TeleportResponse, error) {
		return h.s.Teleport(context.Background(), gmA, &pb.TeleportRequest{Target: charTarget(char),
			Position: &pb.Vec2{XMm: int32(foxFight.X), YMm: int32(foxFight.Y)}})
	}); err != nil {
		t.Fatal(err)
	}
	var target, me entity.ID
	h.onLoop(char, func(zone.Tick) {
		me = h.player().ID
		best := int64(1 << 62)
		for _, f := range tutorialFoxes(h) {
			if d := geom.Dist2(f.Move.Pos(), foxFight); d < best {
				best, target = d, f.ID
			}
		}
	})
	if target == 0 {
		t.Fatal("no tutorial fox on the map")
	}
	deliver := func(env *pb.Envelope) {
		if err := h.s.Deliver(port.Command{Character: char, Conn: "c1", Envelope: env}); err != nil {
			t.Fatal(err)
		}
	}
	deliver(&pb.Envelope{RequestId: "auto", Payload: &pb.Envelope_AutoAttack{AutoAttack: &pb.AutoAttack{On: true, TargetEntityId: uint64(target)}}})
	bitten := 0
	countBites := func() (n int) {
		for _, f := range h.dl.take("c1") {
			for _, e := range f.GetWorldTickUpdate().GetEvents() {
				if d := e.GetDamageDealt(); d != nil && d.GetTargetEntityId() == uint64(me) && isFox(h, entity.ID(d.GetSourceEntityId())) {
					n++
				}
			}
		}
		return n
	}
	h.dl.take("c1")
	for range 40 { // two seconds of fighting
		h.step()
		bitten += countBites()
	}
	var engaged int
	var pos geom.Pt
	h.onLoop(char, func(zone.Tick) {
		pos = h.player().Move.Pos()
		for _, f := range tutorialFoxes(h) {
			if f.Mob.State == entity.MobChase {
				engaged++
			}
		}
	})
	if bitten == 0 || engaged == 0 {
		t.Fatalf("not the reported scene: %d bites, %d foxes chasing", bitten, engaged)
	}

	// Walk to lm_qh_yi_rest on the navmesh, re-sending the path every 200 ms.
	wps, err := h.rt.maps["w01"].finder().Path(pos, yiRest, nil)
	if err != nil || len(wps) < 2 {
		t.Fatalf("no path from %v to %v: %v", pos, yiRest, err)
	}
	var seq uint32 = 100
	next := 1
	sendPath := func(from geom.Pt) {
		seq++
		mp := &pb.MovePath{}
		for next < len(wps)-1 && geom.Dist2(from, wps[next]) < 100*100 {
			next++
		}
		for _, w := range wps[next:] {
			mp.Waypoints = append(mp.Waypoints, &pb.Vec2{XMm: int32(w.X), YMm: int32(w.Y)})
		}
		deliver(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: seq,
			Mode: &pb.MoveIntent_Path{Path: mp}, ReportedPosition: &pb.Vec2{XMm: int32(from.X), YMm: int32(from.Y)}}}})
	}
	sendPath(pos)
	walk := num.Millis(0)
	h.onLoop(char, func(tk zone.Tick) { walk = tk.At })
	homes := map[entity.ID]geom.Pt{}
	var leash num.Millimetres
	h.onLoop(char, func(zone.Tick) {
		for _, f := range tutorialFoxes(h) {
			homes[f.ID], leash = f.Home.Pos, f.Mob.Leash
		}
	})
	window := h.rt.session.PVE
	var lastFoxHit, lastEvent, arrived, gaveUp, atHome, combatEnd num.Millis
	for i := 0; i < 1200 && (arrived == 0 || atHome == 0 || combatEnd == 0); i++ { // at most 60 s
		h.step()
		var at num.Millis
		var safe, active, moving bool
		var hp int64
		chasing, away := 0, 0
		h.onLoop(char, func(tk zone.Tick) {
			at = tk.At
			p := h.player()
			pos, active, moving, hp = p.Move.Pos(), p.Combat.State.Active, p.Move.Moving(), p.Combat.HP
			if active {
				lastEvent = p.Combat.State.Last
			}
			safe = h.s.instances["w01"].sc.InSafeZone(pos)
			for _, f := range tutorialFoxes(h) {
				if f.Mob.State == entity.MobChase {
					chasing++
				}
				if f.Mob.State != entity.MobIdle || f.Move.Pos() != f.Home.Pos {
					away++
				}
			}
		})
		if hp <= 0 {
			t.Fatalf("player died at %v", pos)
		}
		if moving && i%4 == 0 {
			sendPath(pos)
		}
		if countBites() > 0 {
			lastFoxHit = at
			beyond := true
			for _, home := range homes {
				beyond = beyond && !within(home, pos, leash)
			}
			if safe || beyond {
				t.Fatalf("%d ms into the walk: a fox bit the player at %v (safe zone %v, beyond every chase distance %v)", at-walk, pos, safe, beyond)
			}
		}
		if arrived == 0 && !moving && geom.Dist2(pos, yiRest) < 1000*1000 {
			arrived = at
		}
		if gaveUp == 0 && chasing == 0 {
			gaveUp = at
		}
		if atHome == 0 && away == 0 {
			atHome = at
		}
		if combatEnd == 0 && !active {
			combatEnd = at
		}
	}
	switch {
	case arrived == 0:
		t.Fatalf("the player never reached lm_qh_yi_rest; at %v", pos)
	case gaveUp == 0 || gaveUp-walk > foxGiveUpBound:
		t.Fatalf("foxes still chasing %d ms into the walk (bound %d)", gaveUp-walk, foxGiveUpBound)
	case atHome == 0 || atHome-walk > foxHomeBound:
		t.Fatalf("foxes not idle at home %d ms into the walk (bound %d)", atHome-walk, foxHomeBound)
	case combatEnd == 0 || combatEnd > lastEvent+window+100: // onLoop runs a tick after the step
		t.Fatalf("player left combat at %d, last combat event %d, window %d", combatEnd, lastEvent, window)
	}
	t.Logf("into the walk: foxes gave up after %d ms, all idle at home after %d ms, player arrived after %d ms and left combat after %d ms "+
		"(last fox bite %d ms, last combat event %d ms, window %d ms)",
		gaveUp-walk, atHome-walk, arrived-walk, combatEnd-walk, lastFoxHit-walk, lastEvent-walk, window)
}

// foxGiveUpBound and foxHomeBound bound, from the moment the player starts
// walking, the time until no fox chases and until every fox stands idle at
// home (the camp's safe zone is a few metres from the fox point; a fox
// walks home at 3 m/s from at most its 20 m chase distance).
const (
	foxGiveUpBound num.Millis = 5_000
	foxHomeBound   num.Millis = 15_000
)

// The playtest screenshot (tutorial-diag-3-9) puts the character near
// (29.2, 7.1), just south of the camp's south gap: outside the camp's safe
// zone and inside every tutorial fox's aggro radius. The walkthrough script
// stayed there clearing foxes (respawned every 5 s) instead of walking into
// the camp, so being fought there is the rules working, not a leash bug.
func TestTutorialFoxPlaytestSpotIsOutsideTheSafeZone(t *testing.T) {
	_, w01 := formalWorld(t)
	spot := geom.Pt{X: 29_200, Y: 7_100}
	if w01.InSafeZone(spot) {
		t.Fatalf("%v is in the safe zone", spot)
	}
	mk, ok := w01.Marker("lm_qh_yi_rest")
	if ok && !w01.InSafeZone(mk.Center) {
		t.Fatalf("lm_qh_yi_rest %v is outside the safe zone", mk.Center)
	}
	if !w01.InSafeZone(yiRest) {
		t.Fatalf("%v is outside the safe zone", yiRest)
	}
}

func isFox(h *harness, id entity.ID) bool {
	e, ok := h.s.instances["w01"].sc.Entities().Get(id)
	return ok && e.Template == "m101_tut"
}

// within: distance at most r.
func within(a, b geom.Pt, r num.Millimetres) bool {
	return geom.Dist2(a, b) <= int64(r)*int64(r)
}
