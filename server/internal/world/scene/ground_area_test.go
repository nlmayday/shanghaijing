package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-C12 持续地面区域状态 (总指挥 2026-12-26): every ground area is shown to
// the players who can see its origin (the view's leave radius, as ground
// warnings) as GroundArea with a stance relative to each of them, upserted
// on spawning and on entering view, removed EXPIRED at its end,
// OUT_OF_RANGE when it leaves view and CANCELLED when it ends early: its
// caster leaving the map or logging off ends it (end_on_caster_leave,
// default true), the caster's death does not (end_on_caster_death, default
// false). Snapshots carry the areas the player sees.

func init() {
	areaRows = append(areaRows,
		healRow("t_heal_death", "HEAL", map[string]any{"duration_ms": int64(5000), "tick_interval_ms": int64(1000),
			"coefficient_fp": int64(10_000), "end_on_caster_death": true}),
		healRow("t_heal_stay", "HEAL", map[string]any{"duration_ms": int64(5000), "tick_interval_ms": int64(1000),
			"coefficient_fp": int64(10_000), "end_on_caster_leave": false}),
	)
}

// areaNews are the ground area upserts and removals each connection got.
type areaNews struct {
	up  map[port.ConnID][]*pb.GroundArea
	rm  map[port.ConnID][]*pb.GroundAreaRemoved
	all int
}

func takeAreaNews(r *castRig) areaNews {
	n := areaNews{up: map[port.ConnID][]*pb.GroundArea{}, rm: map[port.ConnID][]*pb.GroundAreaRemoved{}}
	for i, env := range r.fr.list {
		for _, ev := range env.GetWorldTickUpdate().GetEvents() {
			if a := ev.GetGroundAreaUpsert(); a != nil {
				n.up[r.fr.conns[i]] = append(n.up[r.fr.conns[i]], a)
				n.all++
			}
			if x := ev.GetGroundAreaRemoved(); x != nil {
				n.rm[r.fr.conns[i]] = append(n.rm[r.fr.conns[i]], x)
				n.all++
			}
		}
	}
	r.fr.take()
	return n
}

// untilRemoved ticks up to n times and returns the first removal of area id
// sent to c.
func untilRemoved(r *castRig, c port.ConnID, id uint64, n int) *pb.GroundAreaRemoved {
	for range n {
		r.tick()
		for _, x := range takeAreaNews(r).rm[c] {
			if x.GetAreaId() == id {
				return x
			}
		}
	}
	return nil
}

func (r *castRig) spawnID(t testing.TB, owner *entity.Entity, spec scene.AreaSpec) (uint64, zone.Tick) {
	t.Helper()
	tk := r.next()
	id, err := r.sc.SpawnArea(tk, owner, spec)
	if err != nil {
		t.Fatalf("spawn %s: %v", spec.Effect, err)
	}
	return id, tk
}

func TestGroundAreaUpsertToViewersInRange(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	farPl := r.player(t, geom.Pt{X: start + 60_000, Y: start}) // beyond the 44 m leave radius
	farPl.Conn = "c7"
	r.tick()
	r.fr.take()
	at := r.pl.Move.Pos()
	id, tk := r.spawnID(t, r.pl, scene.AreaSpec{Effect: "t_field", Skill: "qmj_q2", Shape: circle(at, 3000)})
	r.tick()
	n := takeAreaNews(r)
	if len(n.up["c7"]) != 0 || len(n.up["c9"]) != 1 || len(n.up["c8"]) != 1 {
		t.Fatalf("upserts by connection %v, want one each for c9 and c8, none for c7", n.up)
	}
	a := n.up["c9"][0]
	if a.GetAreaId() != id || a.GetCasterEntityId() != uint64(r.pl.ID) || a.GetSkillId() != "qmj_q2" ||
		a.GetEffectId() != "t_field" || a.GetKind() != pb.GroundAreaKind_GROUND_AREA_KIND_DAMAGE ||
		a.GetStartedAtUnixMs() != int64(tk.At) || a.GetExpiresAtUnixMs() != int64(tk.At+5000) ||
		a.GetTickIntervalMs() != 1000 {
		t.Fatalf("area %v", a)
	}
	if sh := a.GetShape(); sh.GetKind() != pb.ShapeKind_SHAPE_KIND_CIRCLE || sh.GetRadiusMm() != 3000 ||
		int64(sh.GetOrigin().GetXMm()) != at.X || int64(sh.GetOrigin().GetYMm()) != at.Y {
		t.Fatalf("area shape %v", sh)
	}
	r.ticks(5)
	if n := takeAreaNews(r); n.all != 0 {
		t.Fatalf("idle ticks resent %v %v", n.up, n.rm)
	}
}

// Stance per viewer: an ally's heal area is FRIENDLY, an ally's damage area
// NEUTRAL, an enemy's damage area HOSTILE, an enemy's heal area NEUTRAL.
func TestGroundAreaStanceByKindAndOwner(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	at := r.pl.Move.Pos()
	mech := &scene.GroundWarning{Reason: pb.GroundWarningReason_GROUND_WARNING_REASON_MECHANIC, Lead: 600}
	heal, _ := r.spawnID(t, r.peer, scene.AreaSpec{Effect: "t_heal_field", Skill: "bcd_h1", Shape: circle(at, 1000)})
	dmg, _ := r.spawnID(t, r.peer, scene.AreaSpec{Effect: "t_field", Skill: "qmj_q2", Shape: circle(at, 1000)})
	mobDmg, _ := r.spawnID(t, r.dummy, scene.AreaSpec{Effect: "t_field", Shape: circle(at, 1000), Warning: mech})
	mobHeal, _ := r.spawnID(t, r.dummy, scene.AreaSpec{Effect: "t_heal_field", Shape: circle(at, 1000)})
	r.tick()
	got := map[uint64]pb.GroundAreaStance{}
	for _, a := range takeAreaNews(r).up["c9"] {
		got[a.GetAreaId()] = a.GetStance()
	}
	want := map[uint64]pb.GroundAreaStance{
		heal: pb.GroundAreaStance_GROUND_AREA_STANCE_FRIENDLY, dmg: pb.GroundAreaStance_GROUND_AREA_STANCE_NEUTRAL,
		mobDmg: pb.GroundAreaStance_GROUND_AREA_STANCE_HOSTILE, mobHeal: pb.GroundAreaStance_GROUND_AREA_STANCE_NEUTRAL,
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("area %d stance %v, want %v (all %v)", id, got[id], w, got)
		}
	}
}

func TestGroundAreaRemovedExpired(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	id, tk := r.spawnID(t, r.pl, scene.AreaSpec{Effect: "t_field", Skill: "qmj_q2", Shape: circle(r.pl.Move.Pos(), 1000)})
	r.tick()
	takeAreaNews(r)
	x := untilRemoved(r, "c9", id, 120)
	if x == nil || x.GetReason() != pb.GroundAreaRemoveReason_GROUND_AREA_REMOVE_REASON_EXPIRED {
		t.Fatalf("removal %v, want EXPIRED", x)
	}
	if r.at() < tk.At+5000 {
		t.Fatalf("removed at %d before its expiry %d", r.at(), tk.At+5000)
	}
}

func TestGroundAreaOutOfRangeAndBack(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	at := r.pl.Move.Pos()
	id, _ := r.spawnID(t, r.peer, scene.AreaSpec{Effect: "t_heal_field", Skill: "bcd_h1", Shape: circle(at, 1000)})
	r.tick()
	takeAreaNews(r)
	r.pl.Move.Place(geom.Pt{X: start + 50_000, Y: start})
	r.tick()
	n := takeAreaNews(r)
	if len(n.rm["c9"]) != 1 || n.rm["c9"][0].GetAreaId() != id ||
		n.rm["c9"][0].GetReason() != pb.GroundAreaRemoveReason_GROUND_AREA_REMOVE_REASON_OUT_OF_RANGE {
		t.Fatalf("walked away: removals %v, want OUT_OF_RANGE", n.rm["c9"])
	}
	if len(n.rm["c8"]) != 0 {
		t.Fatalf("the caster nearby lost it: %v", n.rm["c8"])
	}
	r.pl.Move.Place(at)
	r.tick()
	if n := takeAreaNews(r); len(n.up["c9"]) != 1 || n.up["c9"][0].GetAreaId() != id {
		t.Fatalf("walked back: upserts %v", n.up["c9"])
	}
}

// The caster leaving the map (logging off, a map change) cancels its areas
// unless the row says otherwise.
func TestGroundAreaCancelledWhenCasterLeaves(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	at := r.pl.Move.Pos()
	id, _ := r.spawnID(t, r.peer, scene.AreaSpec{Effect: "t_heal_field", Skill: "bcd_h1", Shape: circle(at, 1000)})
	stay, _ := r.spawnID(t, r.peer, scene.AreaSpec{Effect: "t_heal_stay", Skill: "bcd_h1", Shape: circle(at, 1000)})
	r.tick()
	takeAreaNews(r)
	if _, ok := r.sc.Leave(r.next(), 8, "c8", false); !ok {
		t.Fatal("peer could not leave")
	}
	r.tick()
	n := takeAreaNews(r)
	var got []*pb.GroundAreaRemoved
	for _, x := range n.rm["c9"] {
		if x.GetAreaId() == stay {
			t.Fatalf("end_on_caster_leave false cancelled: %v", x)
		}
		got = append(got, x)
	}
	if len(got) != 1 || got[0].GetAreaId() != id || got[0].GetReason() != pb.GroundAreaRemoveReason_GROUND_AREA_REMOVE_REASON_CANCELLED {
		t.Fatalf("removals %v, want area %d CANCELLED", got, id)
	}
}

// The caster's death leaves its areas (default), unless the row sets
// end_on_caster_death.
func TestGroundAreaCasterDeath(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	at := r.pl.Move.Pos()
	keep, _ := r.spawnID(t, r.dummy, scene.AreaSpec{Effect: "t_heal_field", Shape: circle(at, 1000)})
	ends, _ := r.spawnID(t, r.dummy, scene.AreaSpec{Effect: "t_heal_death", Shape: circle(at, 1000)})
	r.tick()
	takeAreaNews(r)
	r.dummy.Combat.HP = 1
	r.tick(r.submit("qmj_s1", r.dummy.ID))
	var rm []*pb.GroundAreaRemoved
	for range 20 {
		r.tick()
		rm = append(rm, takeAreaNews(r).rm["c9"]...)
		if !r.dummy.Alive && len(rm) > 0 {
			break
		}
	}
	if r.dummy.Alive {
		t.Fatal("dummy did not die")
	}
	r.tick()
	rm = append(rm, takeAreaNews(r).rm["c9"]...)
	if len(rm) != 1 || rm[0].GetAreaId() != ends || rm[0].GetReason() != pb.GroundAreaRemoveReason_GROUND_AREA_REMOVE_REASON_CANCELLED {
		t.Fatalf("removals after the caster died %v, want only area %d CANCELLED (area %d stays)", rm, ends, keep)
	}
	if x := untilRemoved(r, "c9", keep, 120); x == nil || x.GetReason() != pb.GroundAreaRemoveReason_GROUND_AREA_REMOVE_REASON_EXPIRED {
		t.Fatalf("kept area removal %v, want EXPIRED", x)
	}
}

func TestGroundAreaInSnapshot(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	id, _ := r.spawnID(t, r.dummy, scene.AreaSpec{Effect: "t_heal_field", Shape: circle(r.pl.Move.Pos(), 1000)})
	r.tick()
	takeAreaNews(r)
	snap := r.sc.Snapshot(r.pl, pb.SnapshotReason_SNAPSHOT_REASON_RESUME)
	if len(snap.GetGroundAreas()) != 1 || snap.GetGroundAreas()[0].GetAreaId() != id ||
		snap.GetGroundAreas()[0].GetStance() != pb.GroundAreaStance_GROUND_AREA_STANCE_NEUTRAL {
		t.Fatalf("snapshot areas %v", snap.GetGroundAreas())
	}
	r.tick()
	if n := takeAreaNews(r); len(n.up["c9"]) != 0 {
		t.Fatalf("snapshot area upserted again: %v", n.up["c9"])
	}
}

// 风缚场 (wly_f1) spawns two engine areas, damage and slow, sharing the
// cast's root event; its caster leaving cancels both and lifts the slow.
func TestGroundAreaWindFieldTwoAreasOneRoot(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	r.sc.SetLoadout(r.pl, entity.Loadout{Class: "wly", Manual: "wly_feng", Node: 5, Basic: "wly_a0", Bar: []build.SkillID{"wly_f1"}})
	env := r.submit("wly_f1", 0)
	p := r.dummy.Move.Pos()
	env.GetSkillSubmit().TargetPosition = &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)}
	r.tick(env)
	var ups []*pb.GroundArea
	for range 15 {
		r.tick()
		ups = append(ups, takeAreaNews(r).up["c8"]...)
	}
	if len(ups) != 2 {
		t.Fatalf("onlooker got %d areas, want damage and slow", len(ups))
	}
	kinds := map[pb.GroundAreaKind]bool{ups[0].GetKind(): true, ups[1].GetKind(): true}
	if !kinds[pb.GroundAreaKind_GROUND_AREA_KIND_DAMAGE] || !kinds[pb.GroundAreaKind_GROUND_AREA_KIND_SLOW] ||
		ups[0].GetRootEventId() == 0 || ups[0].GetRootEventId() != ups[1].GetRootEventId() ||
		ups[0].GetSkillId() != "wly_f1" || ups[0].GetAreaId() == ups[1].GetAreaId() {
		t.Fatalf("areas %v", ups)
	}
	for _, a := range ups {
		if a.GetKind() == pb.GroundAreaKind_GROUND_AREA_KIND_SLOW && a.GetTickIntervalMs() != 0 {
			t.Errorf("slow area tick interval %d, want 0", a.GetTickIntervalMs())
		}
	}
	if ccOf(r.dummy, "slow") == nil {
		t.Fatal("dummy not slowed")
	}
	if _, ok := r.sc.Leave(r.next(), 9, "c9", false); !ok {
		t.Fatal("caster could not leave")
	}
	r.tick()
	n := takeAreaNews(r)
	if len(n.rm["c8"]) != 2 {
		t.Fatalf("onlooker removals %v, want both", n.rm["c8"])
	}
	for _, x := range n.rm["c8"] {
		if x.GetReason() != pb.GroundAreaRemoveReason_GROUND_AREA_REMOVE_REASON_CANCELLED {
			t.Fatalf("removal %v, want CANCELLED", x)
		}
	}
	if ccOf(r.dummy, "slow") != nil {
		t.Fatal("slow kept after its area was cancelled")
	}
}
