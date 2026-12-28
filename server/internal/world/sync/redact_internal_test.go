package sync

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

type nopDownlink struct{}

func (nopDownlink) Send(port.ConnID, port.Outbound) error        { return nil }
func (nopDownlink) Disconnect(port.ConnID, pb.ErrorCode, string) {}

// redactBench is a syncer, an observer seeing entities 1..40, a cast at
// entity target and a resolution hitting 2..9 (ISS-366).
func redactBench(b testing.TB, target uint64) (*Syncer, viewer, []Event) {
	b.Helper()
	s, err := New(Config{MapID: "w01", TickHz: 20, BudgetBytes: 2048, Downlink: nopDownlink{}})
	if err != nil {
		b.Fatal(err)
	}
	vis := make([]aoi.ID, 0, 40)
	for id := aoi.ID(1); id <= 40; id++ {
		vis = append(vis, id)
	}
	v := viewer{ent: &entity.Entity{ID: 100}, vis: vis, on: true}
	evs := []Event{
		{Subject: 1, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_CastStarted{CastStarted: &pb.CastStarted{
			CasterEntityId: 1, TargetEntityId: target, Warning: &pb.WarningShape{TargetEntityId: target}}}}},
		{Subject: 1, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_SkillResolved{SkillResolved: &pb.SkillResolved{
			CasterEntityId: 1, HitEntityIds: []uint64{2, 3, 4, 5, 6, 7, 8, target}}}}},
		{Subject: 1, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_DamageDealt{DamageDealt: &pb.DamageDealt{
			SourceEntityId: target, TargetEntityId: 1}}}},
	}
	s.sizeEvents(evs)
	return s, v, evs
}

func benchEventFor(b *testing.B, target uint64) {
	s, v, evs := redactBench(b, target)
	for i, ev := range evs { // first use builds the tick's copies
		s.eventFor(i, ev, v)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		for i, ev := range evs {
			s.eventFor(i, ev, v)
		}
	}
}

// BenchmarkEventForSeen is the steady state: the observer sees every
// entity the events name, they go out shared. 0 allocs/op.
func BenchmarkEventForSeen(b *testing.B) { benchEventFor(b, 9) }

// BenchmarkEventForHidden: the observer cannot see the target; after the
// tick's first observer built the copies, the others share them. 0
// allocs/op.
func BenchmarkEventForHidden(b *testing.B) { benchEventFor(b, 77) }

// The steady state allocates nothing per observer, and neither does a
// redacted copy once built this tick.
func TestEventForAllocs(t *testing.T) {
	for _, target := range []uint64{9, 77} {
		r := testing.Benchmark(func(b *testing.B) { benchEventFor(b, target) })
		if a := r.AllocsPerOp(); a != 0 {
			t.Errorf("target %d: %d allocs/op, want 0", target, a)
		}
	}
}

// One copy per message and mask per tick, shared by the observers with
// that mask; the next tick starts afresh.
func TestRedactedCopyShared(t *testing.T) {
	s, v, evs := redactBench(t, 77)
	m1, _ := s.eventFor(0, evs[0], v)
	other := viewer{ent: &entity.Entity{ID: 101}, vis: v.vis, on: true}
	m2, _ := s.eventFor(0, evs[0], other)
	if m1 == evs[0].Msg || m1 != m2 {
		t.Fatalf("copies %p %p of shared %p: want one shared copy", m1, m2, evs[0].Msg)
	}
	if m1.GetCastStarted().GetTargetEntityId() != 0 || evs[0].Msg.GetCastStarted().GetTargetEntityId() != 77 {
		t.Fatal("copy not redacted or source patched")
	}
	s.resetVariants()
	if m3, _ := s.eventFor(0, evs[0], v); m3 == m1 {
		t.Fatal("copy reused across ticks")
	}
}
