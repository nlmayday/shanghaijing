package zone_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Loop tasks (join, leave, GM commands, P1-A16) run on the loop at the
// start of the next tick, before that tick's commands, in arrival order; a
// full task queue is WORLD_BUSY and never blocks.
func TestExecRunsOnLoopBeforeCommands(t *testing.T) {
	clk := clock.NewFake(epoch)
	rec := &recorder{}
	z, err := zone.New(zone.Config{TickHz: 20, QueueCap: 2}, clk, rec)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	if err := z.Post(port.Command{Character: 1, Envelope: &pb.Envelope{}}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "b"} {
		if err := z.Exec(func(tk zone.Tick) {
			order = append(order, name)
			if len(rec.cmds) != 0 || tk.Seq != 1 {
				t.Errorf("task %s: tick %d after %d commands", name, tk.Seq, len(rec.cmds))
			}
		}); err != nil {
			t.Fatal(err)
		}
	}
	if code := port.CodeOf(z.Exec(func(zone.Tick) {})); code != pb.ErrorCode_ERROR_CODE_WORLD_BUSY {
		t.Fatalf("full task queue: %v", code)
	}
	clk.Advance(z.Interval())
	z.Pump()
	if len(order) != 2 || order[0] != "a" || order[1] != "b" || len(rec.cmds) != 1 {
		t.Fatalf("order %v, commands %d", order, len(rec.cmds))
	}
}
