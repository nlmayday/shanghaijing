package world

import (
	"context"
	"sync"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// 任务（P2-B13）：进世界前同步读一次任务日志，读不到拒绝进入（UNAVAILABLE）；任务变化提交后循环外重读，
// 较新版本投回角色所在的循环；界碑激活后在循环外记一次“发现地标”事件，推进了就重读。

type fakeQuests struct {
	mu      sync.Mutex
	log     port.QuestLog
	err     error
	reads   int
	records []port.QuestEvent
}

func (f *fakeQuests) QuestLog(context.Context, port.CharacterID) (port.QuestLog, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	return f.log, f.err
}

func (f *fakeQuests) RecordQuestEvent(_ context.Context, ev port.QuestEvent) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.records = append(f.records, ev)
	return true, nil
}

func (f *fakeQuests) set(l port.QuestLog) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = l
}

func (f *fakeQuests) state() (int, []port.QuestEvent) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads, append([]port.QuestEvent(nil), f.records...)
}

func logOf(v int64, ids ...string) port.QuestLog {
	l := port.QuestLog{Version: v}
	for _, id := range ids {
		l.Tracks = append(l.Tracks, &pb.QuestTrack{QuestId: id, State: pb.QuestState_QUEST_STATE_ACTIVE})
	}
	return l
}

func TestQuestsReadOnJoinAndReload(t *testing.T) {
	f := &fakeQuests{log: logOf(2, "mq101")}
	r := travelHarnessDeps(t, nil, func(d *Deps) { d.Quests = f })
	if reads, _ := f.state(); reads != 1 {
		t.Fatalf("log read %d times on join", reads)
	}
	e, ok := r.playerOn(cityMap, 9)
	if !ok || !e.Skills.QuestsLoaded || e.Skills.Quests.Version != 2 || len(e.Skills.Quests.Tracks) != 1 {
		t.Fatalf("joined with log %+v", e.Skills.Quests)
	}
	f.set(logOf(5, "mq101", "sq103"))
	r.s.reloadQuests(9)
	for range 50 {
		r.settle(1)
		if e, _ = r.playerOn(cityMap, 9); e.Skills.Quests.Version == 5 {
			break
		}
	}
	if e.Skills.Quests.Version != 5 || len(e.Skills.Quests.Tracks) != 2 {
		t.Fatalf("reloaded log %+v", e.Skills.Quests)
	}
}

func TestQuestsJoinRefusedWithoutLog(t *testing.T) {
	f := &fakeQuests{err: port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "db down")}
	src, maps := handoffFixture(t)
	rt, err := Assemble(src, Options{Maps: maps})
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, clk: newFakeClock(), store: newMemStore(), dl: &frames{}, ev: &events{}, rt: rt}
	h.s, err = NewService(Deps{Clock: h.clk, Downlink: h.dl, Store: h.store, Telemetry: h.ev, Runtime: rt, Quests: f})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.join(9, "c-9"); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Fatalf("join without the quest log: %v, want UNAVAILABLE", err)
	}
}

// A waystone activation is a landmark discovery: the world records it for
// the exploration objectives under the activation's request ID (the
// discovery's root event) and reads the log again.
func TestWaystoneDiscoveryCountsForQuests(t *testing.T) {
	f := &fakeQuests{log: logOf(1)}
	r := travelHarnessDeps(t, nil, func(d *Deps) { d.Quests = f })
	r.toMarsh()
	r.placeAt(marshMap, 9, geom.Pt{X: 24_000, Y: 50_000})
	r.send(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: 10,
		Mode:             &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: 0}},
		ReportedPosition: &pb.Vec2{XMm: 24_000, YMm: 50_000}}}}) // from where it was put (arrival_claim.go)
	var recs []port.QuestEvent
	reads := 0
	for range 80 {
		r.settle(1)
		if reads, recs = f.state(); len(recs) > 0 && reads > 1 {
			break
		}
	}
	ways := r.ways.list()
	if len(ways) != 1 || len(recs) != 1 {
		t.Fatalf("activations %+v, quest records %+v", ways, recs)
	}
	if ev := recs[0]; ev.Character != 9 || ev.Kind != port.QuestVisitLandmark || ev.Ref != "lm_marsh_camp" ||
		ev.MapID != string(marshMap) || ev.RootEventID != ways[0].RequestID {
		t.Fatalf("quest record %+v", ev)
	}
	if reads < 2 {
		t.Fatalf("log not read again after the discovery counted (%d reads)", reads)
	}
}

// ISS-362: once the discovery is in, walking out of the landmark and back
// in during the same stay records the visit again through the book (the
// accept trigger, P2-B20), under the discovery's root event, only while
// the loaded log has a TRIGGERABLE quest on that landmark.
func TestLandmarkReEntryRecordsTheVisitForATriggerableQuest(t *testing.T) {
	for _, triggerable := range []bool{true, false} {
		l := logOf(1)
		if triggerable {
			l.Triggers = []port.QuestWatch{{Kind: port.QuestVisitLandmark, Ref: "lm_marsh_camp"}}
		}
		f := &fakeQuests{log: l}
		r := travelHarnessDeps(t, nil, func(d *Deps) { d.Quests = f })
		r.toMarsh()
		r.placeAt(marshMap, 9, geom.Pt{X: 24_000, Y: 50_000})
		r.steer(10, 0, func(p geom.Pt) bool { return p.X > 34_000 })       // in (the discovery) and out east
		r.steer(20, 180_000, func(p geom.Pt) bool { return p.X < 30_000 }) // back in
		r.send(&pb.Envelope{Payload: &pb.Envelope_MoveStop{MoveStop: &pb.MoveStop{Seq: 30}}})
		want := 1
		if triggerable {
			want = 2
		}
		for range 80 {
			r.settle(1)
			if _, recs := f.state(); len(recs) >= want {
				break
			}
		}
		r.settle(20)
		_, recs := f.state()
		ways := r.ways.list()
		if len(ways) != 1 || len(recs) != want {
			t.Fatalf("triggerable %v: activations %+v, quest records %+v (want %d)", triggerable, ways, recs, want)
		}
		for _, ev := range recs {
			if ev.Kind != port.QuestVisitLandmark || ev.Ref != "lm_marsh_camp" || ev.RootEventID != ways[0].RequestID {
				t.Fatalf("quest record %+v, want the discovery's root %q", ev, ways[0].RequestID)
			}
		}
	}
}

// steer walks character 9 on marsh toward angle from where it is until
// done holds for its position (at most 200 ticks).
func (r *travelRig) steer(seq, angle uint32, done func(geom.Pt) bool) {
	r.t.Helper()
	e, _ := r.playerOn(marshMap, 9)
	p := e.Move.Pos()
	r.send(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: seq,
		Mode:             &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: angle}},
		ReportedPosition: &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)}}}})
	for range 200 {
		r.settle(1)
		if e, _ = r.playerOn(marshMap, 9); done(e.Move.Pos()) {
			return
		}
	}
	r.t.Fatalf("steer %d: stopped at %v", angle, e.Move.Pos())
}
