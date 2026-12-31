package world

import (
	"context"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Controller ruling 2026-12-31 ②: SetAttributes on an entity built on a
// base panel (a monster, a dummy) adds its GM sources on the combat layer,
// so it succeeds and stays additive: HP_MAX becomes base + value. Ending
// the session restores the base.
func TestGMSetAttributesOnMonster(t *testing.T) {
	h := newGMHarness(t)
	res, err := await(h, func() (*pb.SpawnMonsterResponse, error) {
		return h.s.SpawnMonster(context.Background(), gmA, &pb.SpawnMonsterRequest{MapInstanceId: "w01#1", TemplateId: "m101", Count: 1,
			Position: &pb.Vec2{XMm: 26_000, YMm: 26_000}})
	})
	if err != nil || len(res.GetEntityIds()) != 1 {
		t.Fatalf("spawn %v %v", res, err)
	}
	id := res.GetEntityIds()[0]
	var base int64
	h.onLoop(char, func(zone.Tick) {
		e, _ := h.s.instances["w01"].sc.Entities().Get(entity.ID(id))
		base, _ = e.Stats.Get(attr.StatHPMax)
	})
	got, err := await(h, func() (*pb.SetAttributesResponse, error) {
		return h.s.SetAttributes(context.Background(), gmA, &pb.SetAttributesRequest{Target: entityTarget(id),
			Overrides: []*pb.StatEntry{{StatId: string(attr.StatHPMax), Value: 1000}}})
	})
	if err != nil || statOf(got.GetStats(), attr.StatHPMax) != base+1000 {
		t.Fatalf("set on monster %v %v (base %d)", got, err, base)
	}
	if err := h.endSession(gmA); err != nil {
		t.Fatal(err)
	}
	h.onLoop(char, func(zone.Tick) {
		e, _ := h.s.instances["w01"].sc.Entities().Get(entity.ID(id))
		if hp, _ := e.Stats.Get(attr.StatHPMax); hp != base {
			t.Errorf("after session end HP_MAX %d, base %d", hp, base)
		}
	})
}
