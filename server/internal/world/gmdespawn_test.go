package world

import (
	"context"
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

func (h *harness) despawn(id uint64) (*pb.DespawnEntityResponse, error) {
	return await(h, func() (*pb.DespawnEntityResponse, error) {
		return h.s.DespawnEntity(context.Background(), gmA, &pb.DespawnEntityRequest{MapInstanceId: "w01#1", EntityId: id})
	})
}

// ISS-411①: DespawnEntity removes a GM-spawned monster from its map loop
// (no death); a natural pool monster and a player are PERMISSION_DENIED,
// an unknown entity WORLD_NOT_IN_MAP, and the refused ones stay.
func TestGMDespawnEntity(t *testing.T) {
	h := newGMHarness(t)
	res, err := await(h, func() (*pb.SpawnMonsterResponse, error) {
		return h.s.SpawnMonster(context.Background(), gmA, &pb.SpawnMonsterRequest{MapInstanceId: "w01#1", TemplateId: "m101", Count: 1,
			Position: &pb.Vec2{XMm: 26_000, YMm: 26_000}})
	})
	if err != nil || len(res.GetEntityIds()) != 1 {
		t.Fatalf("spawn %v %v", res, err)
	}
	id := res.GetEntityIds()[0]
	got, err := h.despawn(id)
	if err != nil || got.GetEntityId() != id || got.GetTemplateId() != "m101" {
		t.Fatalf("despawn %v %v", got, err)
	}
	var natural, player entity.ID
	h.onLoop(char, func(zone.Tick) {
		ents := h.s.instances["w01"].sc.Entities()
		if _, ok := ents.Get(entity.ID(id)); ok {
			t.Error("despawned monster still on the map")
		}
		for _, e := range ents.All() {
			if e.Kind == entity.Monster && e.Home.Pool != "" && e.Alive && natural == 0 {
				natural = e.ID
			}
		}
		player = h.player().ID
	})
	if natural == 0 {
		t.Fatal("no natural monster on w01")
	}
	for _, c := range []struct {
		id   uint64
		want pb.ErrorCode
	}{
		{uint64(natural), pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED},
		{uint64(player), pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED},
		{id, pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP},
		{987_654_321, pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP},
	} {
		if _, err := h.despawn(c.id); port.CodeOf(err) != c.want {
			t.Errorf("despawn %d: %v, want %v", c.id, err, c.want)
		}
	}
	h.onLoop(char, func(zone.Tick) {
		ents := h.s.instances["w01"].sc.Entities()
		for _, x := range []entity.ID{natural, player} {
			if _, ok := ents.Get(x); !ok {
				t.Errorf("refused despawn removed %d", x)
			}
		}
	})
	if _, err := await(h, func() (*pb.DespawnEntityResponse, error) {
		return h.s.DespawnEntity(context.Background(), gmA, &pb.DespawnEntityRequest{MapInstanceId: "nope#1", EntityId: id})
	}); port.CodeOf(err) == 0 {
		t.Error("unknown instance accepted")
	}
}

// ISS-411③: a GM-spawned monster is no pool's: it does not count toward
// the region boss pool's alive limit, and neither its death nor its
// despawn starts the boss respawn window or owes a replacement.
func TestGMSpawnedOutsidePools(t *testing.T) {
	rt := formalRuntime(t, Options{})
	i := slices.IndexFunc(rt.maps["w01"].pools, func(q spawn.Pool) bool { return q.ID == "qingqiu_region_boss" })
	if i < 0 {
		t.Fatal("w01 has no region boss pool")
	}
	p := rt.maps["w01"].pools[i]
	s, err := spawn.New(spawn.Config{Pools: []spawn.Pool{p}, Templates: rt.tpls, Space: rt.maps["w01"].in.Map, Builder: rt.factory,
		Placement: rt.place, Seed: 5})
	if err != nil {
		t.Fatal(err)
	}
	ents := entity.NewTable()
	s.Step(0, ents)
	before, _ := s.Stats(p.ID)
	rev, windows := s.BossRevision(), s.BossWindows(nil)
	if before.Alive != 1 || before.Pending != 0 {
		t.Fatalf("pool after the first step %+v", before)
	}
	var gm []*entity.Entity
	for k := range 2 {
		e, err := rt.factory.Monster(rt.tpls["m108"], geom.Pt{X: 184_000 + int64(k)*2000, Y: 170_000})
		if err != nil {
			t.Fatal(err)
		}
		e.Alive, e.GMSpawned = true, true
		added, err := ents.Add(e)
		if err != nil {
			t.Fatal(err)
		}
		gm = append(gm, added)
	}
	check := func(when string, now int64) {
		t.Helper()
		s.Step(num.Millis(now), ents)
		st, _ := s.Stats(p.ID)
		if st != before || s.BossRevision() != rev || !slices.Equal(s.BossWindows(nil), windows) {
			t.Fatalf("%s: stats %+v rev %d windows %+v, want %+v rev %d windows %+v", when, st, s.BossRevision(),
				s.BossWindows(nil), before, rev, windows)
		}
	}
	check("two GM bosses alive", 1000)
	gm[0].Alive = false // died (the death phase removes it)
	ents.Remove(gm[0].ID)
	check("a GM boss died", 2000)
	ents.Remove(gm[1].ID) // despawned
	check("a GM boss despawned", 3000)
}
