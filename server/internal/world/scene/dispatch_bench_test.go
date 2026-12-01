package scene

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

type benchFlat struct{}

func (benchFlat) Size() geom.Pt                    { return geom.Pt{X: 1_000_000, Y: 1_000_000} }
func (benchFlat) Standable(geom.Pt) bool           { return true }
func (benchFlat) SegmentBlocked(_, _ geom.Pt) bool { return false }

// noop is a behaviour whose hit timing does nothing: dispatching to it
// measures the kernel's own cost (context, recover guard, cast view).
type noop struct{ api.BaseSkill }

func (noop) OnHit(api.Context, api.Cast, api.EntityID) error { return nil }

func dispatchScene(tb testing.TB) (*Scene, *entity.Entity, *frame) {
	tb.Helper()
	s, err := New(benchFlat{}, Config{})
	if err != nil {
		tb.Fatal(err)
	}
	e, err := s.ents.Add(entity.Entity{Kind: entity.Player, Character: 1, Alive: true, Move: move.NewMover(geom.Pt{X: 1000, Y: 1000}, 0, 0)})
	if err != nil {
		tb.Fatal(err)
	}
	c := &entity.Casting{Active: true, Skill: "qmj_a1", Root: 1, Hits: []entity.ID{2}}
	return s, e, &frame{cast: c}
}

// One hook dispatch (P1-A17 完成标准: at most 200 ns over the hook itself,
// no allocation).
func BenchmarkBehaviorDispatch(b *testing.B) {
	s, e, fr := dispatchScene(b)
	var bh api.SkillBehavior = noop{}
	t := zone.Tick{Seq: 1, At: 50}
	b.ReportAllocs()
	for b.Loop() {
		ctx := s.acquire(t, e, fr)
		if err := callHit(bh, ctx, fr.apiCast(e.ID), 2); err != nil {
			b.Fatal(err)
		}
		s.release()
	}
}

func TestBehaviorDispatchAllocs(t *testing.T) {
	s, e, fr := dispatchScene(t)
	var bh api.SkillBehavior = noop{}
	tk := zone.Tick{Seq: 1, At: 50}
	n := testing.AllocsPerRun(100, func() {
		ctx := s.acquire(tk, e, fr)
		_ = callHit(bh, ctx, fr.apiCast(e.ID), 2)
		s.release()
	})
	if n != 0 {
		t.Fatalf("dispatch allocates %v times", n)
	}
}
