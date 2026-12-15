package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// P2-B09b (ISS-308, 总指挥裁决，待设计复核): a breakthrough is refused before
// the kernel runs anything while the character is dead (WORLD_ENTITY_DEAD)
// or in combat (WORLD_IN_COMBAT), through the state requirements the NPC
// services use; otherwise it goes through.
func TestBreakthroughStatePrecheck(t *testing.T) {
	g := newGrowthRig(t)
	r := g.gearRig
	env := func(req string) *pb.Envelope {
		ac := &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_REALM_BREAKTHROUGH,
			Body: &pb.AssetCommand_RealmBreakthrough{RealmBreakthrough: &pb.RealmBreakthrough{TargetNode: 5}}}
		return &pb.Envelope{RequestId: req, Payload: &pb.Envelope_AssetCommand{AssetCommand: ac}}
	}
	cases := []struct {
		req   string
		set   func()
		reset func()
		want  pb.ErrorCode
	}{
		{"combat", func() { r.pl.Combat.State = entity.CombatState{Active: true, Since: r.at(), Last: r.at()} },
			func() { r.pl.Combat.State = entity.CombatState{} }, pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT},
		{"dead", func() { r.pl.Alive = false }, func() { r.pl.Alive = true }, pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD},
		{"idle", func() {}, func() {}, pb.ErrorCode_ERROR_CODE_UNSPECIFIED},
	}
	for _, c := range cases {
		c.set()
		r.tick(env(c.req))
		got, _ := r.k.last()
		c.reset()
		if got.RequestID != c.req || got.Refused != c.want {
			t.Fatalf("%s: kernel got %s refused %v, want %v", c.req, got.RequestID, got.Refused, c.want)
		}
	}
}
