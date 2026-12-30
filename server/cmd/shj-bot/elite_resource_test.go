package main

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-D11 (P2-A10 dev-host recheck): the server sends the bot two kinds of
// ResourceSync for itself (world_combat.proto): the private one with MP,
// and the bar update everyone who sees it gets, which carries HP and shield
// only (MP fields 0). The bar update must not wipe the bot's MP, or "wait
// for MP to refill" sees 0/0 and is skipped.
func TestEliteClientKeepsMPOnBarUpdate(t *testing.T) {
	c := &eliteClient{me: 7}
	sync := func(r *pb.ResourceSync) {
		c.onEvent(&pb.WorldEvent{Event: &pb.WorldEvent_ResourceSync{ResourceSync: r}})
	}
	sync(&pb.ResourceSync{EntityId: 7, Hp: 900, HpMax: 1000, Mp: 120, MpMax: 300})
	sync(&pb.ResourceSync{EntityId: 7, Hp: 850, HpMax: 1000})
	if c.hp != 850 || c.hpMax != 1000 {
		t.Errorf("hp %d/%d, want 850/1000 from the bar update", c.hp, c.hpMax)
	}
	if c.mp != 120 || c.mpMax != 300 {
		t.Errorf("mp %d/%d after a bar update, want 120/300 kept", c.mp, c.mpMax)
	}
	sync(&pb.ResourceSync{EntityId: 7, Hp: 850, HpMax: 1000, Mp: 300, MpMax: 300})
	if c.mp != 300 {
		t.Errorf("mp %d after a private sync, want 300", c.mp)
	}
}
