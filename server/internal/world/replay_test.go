package world

import (
	"context"
	"encoding/json"
	"runtime"
	"sync"
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Recording and replaying a range fight (architecture §7 确定性与重放,
// P1-A20).

// eventSink collects a range's combat event stream.
type eventSink struct {
	mu  sync.Mutex
	got []*pb.CombatEventEntry
}

func (s *eventSink) take() []*pb.CombatEventEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*pb.CombatEventEntry(nil), s.got...)
}

// subscribe streams the range's events into a sink until the test ends.
func subscribe(t *testing.T, h *harness, id string) *eventSink {
	t.Helper()
	sink := &eventSink{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- h.s.SubscribeCombatEvents(ctx, gmA, &pb.SubscribeCombatEventsRequest{MapInstanceId: id}, func(r *pb.SubscribeCombatEventsResponse) error {
			sink.mu.Lock()
			sink.got = append(sink.got, r.GetEvents()...)
			sink.mu.Unlock()
			return nil
		})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("event subscription: %v", err)
		}
	})
	for i := 0; i < 100 && !h.s.eventsWatched(id); i++ {
		h.step()
	}
	return sink
}

// A fight's input record (commands, GM operations, the joining character's
// state, config hash, seed) exported from a range replays offline to the
// same settlements and the same events, one by one.
func TestRangeReplay(t *testing.T) {
	h := newRangeHarness(t)
	f := &rangeFight{h: h, id: h.mustRange(gmA)}
	sink := subscribe(t, h, f.id)
	if _, err := f.setRandom(gmA, f.id, &pb.SetRangeRandomRequest{FixedSeed: 99}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.teleport(gmA, char, f.id, inRng); err != nil {
		t.Fatal(err)
	}
	f.dummy = f.placeDummy(t, 1000)
	if _, err := await(h, func() (*pb.SpawnMonsterResponse, error) {
		return h.s.SpawnMonster(context.Background(), gmA, &pb.SpawnMonsterRequest{MapInstanceId: f.id, TemplateId: "m101", Count: 1,
			Position: &pb.Vec2{XMm: inRng.GetXMm(), YMm: inRng.GetYMm() + 3000}})
	}); err != nil {
		t.Fatal(err)
	}
	f.cast(t, "qmj_a0", 25)
	if _, err := f.setRandom(gmA, f.id, &pb.SetRangeRandomRequest{}); err != nil {
		t.Fatal(err)
	}
	f.cast(t, "qmj_a0", 25)
	f.cast(t, "qmj_a1", 40)
	live, err := f.details(t, gmA, 0)
	if err != nil || len(live.GetDetails()) < 3 {
		t.Fatalf("live details %v %v", live, err)
	}
	exp, err := await(h, func() (*pb.ExportRangeRecordResponse, error) {
		return h.s.ExportRangeRecord(context.Background(), gmA, &pb.ExportRangeRecordRequest{MapInstanceId: f.id})
	})
	if err != nil || exp.GetTruncated() || exp.GetInputs() == 0 || exp.GetConfigHash() == "" {
		t.Fatalf("export %v %v", exp, err)
	}
	rep, err := h.s.ReplayRangeRecord(context.Background(), gmA, &pb.ReplayRangeRecordRequest{Record: exp.GetRecord()})
	if err != nil || rep.GetConfigMismatch() {
		t.Fatalf("replay %v %v", rep, err)
	}
	sameDetails(t, live.GetDetails(), rep.GetDetails())
	// The subscription delivers outside the loop: let it catch up.
	for i := 0; i < 1_000_000 && len(sink.take()) < len(rep.GetEvents()); i++ {
		runtime.Gosched()
	}
	sameEvents(t, sink.take(), rep.GetEvents())

	var raw map[string]any
	if err := json.Unmarshal(exp.GetRecord(), &raw); err != nil {
		t.Fatal(err)
	}
	inputs := raw["inputs"].([]any)
	var noCast []any // the record without its last skill command replays differently
	for i, x := range inputs {
		if x.(map[string]any)["op"] == opCommand && i == lastCommand(inputs) {
			continue
		}
		noCast = append(noCast, x)
	}
	raw["inputs"] = noCast
	shorter, _ := json.Marshal(raw)
	if rep, err := h.s.ReplayRangeRecord(context.Background(), gmA, &pb.ReplayRangeRecordRequest{Record: shorter}); err != nil ||
		len(rep.GetDetails()) >= len(live.GetDetails()) {
		t.Fatalf("record without the last cast: %d settlements (live %d), %v", len(rep.GetDetails()), len(live.GetDetails()), err)
	}
	raw["inputs"] = inputs
	raw["config_hash"] = "other"
	tampered, _ := json.Marshal(raw)
	if rep, err := h.s.ReplayRangeRecord(context.Background(), gmA, &pb.ReplayRangeRecordRequest{Record: tampered}); err != nil || !rep.GetConfigMismatch() {
		t.Fatalf("other config hash: %v %v", rep, err)
	}
	if _, err := h.s.ReplayRangeRecord(context.Background(), port.GMCaller{}, &pb.ReplayRangeRecordRequest{Record: exp.GetRecord()}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("replay without a GM session: %v", err)
	}
	if _, err := await(h, func() (*pb.ExportRangeRecordResponse, error) {
		return h.s.ExportRangeRecord(context.Background(), gmA, &pb.ExportRangeRecordRequest{MapInstanceId: "w01#1"})
	}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_RANGE_ONLY {
		t.Fatalf("export of an open map: %v", err)
	}
}

// lastCommand is the index of the last command input.
func lastCommand(inputs []any) int {
	last := -1
	for i, x := range inputs {
		if x.(map[string]any)["op"] == opCommand {
			last = i
		}
	}
	return last
}

func sameDetails(t *testing.T, live, rep []*pb.SettlementDetail) {
	t.Helper()
	if len(live) != len(rep) {
		t.Fatalf("%d live settlements, %d replayed", len(live), len(rep))
	}
	for i := range live {
		if !proto.Equal(live[i], rep[i]) {
			t.Fatalf("settlement %d differs:\n live %v\n replay %v", i, live[i], rep[i])
		}
	}
}

func sameEvents(t *testing.T, live, rep []*pb.CombatEventEntry) {
	t.Helper()
	if len(live) == 0 || len(live) != len(rep) {
		t.Fatalf("%d live events, %d replayed", len(live), len(rep))
	}
	for i := range live {
		if !proto.Equal(live[i], rep[i]) {
			t.Fatalf("event %d differs:\n live %v\n replay %v", i, live[i], rep[i])
		}
	}
}
