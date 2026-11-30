package world

import (
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

type countStepper struct{ cmds []port.CharacterID }

func (c *countStepper) Command(_ zone.Tick, cmd *port.Command) {
	c.cmds = append(c.cmds, cmd.Character)
}
func (*countStepper) Phase(zone.Tick, zone.Phase) {}

// Deliver routes by character to the bound map loop: unbound characters get
// WORLD_NOT_IN_MAP, a full queue WORLD_BUSY, and neither blocks (P1-S04,
// gateway.CommandRouter; P1-A01).
func TestDeliverRoutesToMapLoop(t *testing.T) {
	clk := clock.NewFake(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))
	st := &countStepper{}
	z, err := zone.New(zone.Config{TickHz: 20, QueueCap: 1}, clk, st)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewService(Deps{Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	if code := port.CodeOf(s.Deliver(port.Command{Character: 5})); code != pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP {
		t.Fatalf("unbound: %v", code)
	}
	s.bindCharacter(5, z)
	if err := s.Deliver(port.Command{Character: 5}); err != nil {
		t.Fatalf("bound: %v", err)
	}
	if code := port.CodeOf(s.Deliver(port.Command{Character: 5})); code != pb.ErrorCode_ERROR_CODE_WORLD_BUSY {
		t.Fatalf("full: %v", code)
	}
	clk.Advance(z.Interval())
	z.Pump()
	if len(st.cmds) != 1 || st.cmds[0] != 5 {
		t.Fatalf("loop saw %v", st.cmds)
	}
	s.unbindCharacter(5, z)
	if code := port.CodeOf(s.Deliver(port.Command{Character: 5})); code != pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP {
		t.Fatalf("after unbind: %v", code)
	}
}
