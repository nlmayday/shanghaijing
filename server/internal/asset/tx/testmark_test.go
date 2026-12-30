package tx

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// A handler that runs only for test accounts marks its command's events
// (总指挥 2026-12-30, P2-B17 / P2-D09: GM quest jumps go through the shared
// quest paths, whose events must still carry the test mark). Unmarked work
// leaves the events as the handler built them.
func TestMarkTestFlagsEveryEventOfTheCommand(t *testing.T) {
	marked := &Work{Cmd: Command{Account: 5}}
	marked.MarkTest()
	if ev := fill(marked, telemetry.Event{Name: "quest.instance.accepted"}); !ev.TestMarked || ev.Account != 5 {
		t.Errorf("marked work: test %v account %d, want true 5", ev.TestMarked, ev.Account)
	}
	plain := &Work{Cmd: Command{Account: 5}}
	if ev := fill(plain, telemetry.Event{Name: "quest.instance.accepted"}); ev.TestMarked {
		t.Error("unmarked work test-marked an event")
	}
	if ev := fill(plain, telemetry.Event{Name: "x", TestMarked: true}); !ev.TestMarked {
		t.Error("fill cleared a handler's own test mark")
	}
}
