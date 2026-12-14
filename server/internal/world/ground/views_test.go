package ground

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// sink collects what the views send.
type sink struct {
	up  map[uint64][]*pb.GroundDrop
	rem map[uint64][]*pb.GroundDropRemoved
}

func newSink() *sink {
	return &sink{up: map[uint64][]*pb.GroundDrop{}, rem: map[uint64][]*pb.GroundDropRemoved{}}
}

func (s *sink) Upsert(v Viewer, m *pb.GroundDrop) { s.up[v.Entity] = append(s.up[v.Entity], m) }
func (s *sink) Removed(v Viewer, m *pb.GroundDropRemoved) {
	s.rem[v.Entity] = append(s.rem[v.Entity], m)
}

var testShow = Show{Enter: 40_000, Leave: 44_000, WarningLeadMs: 30_000,
	OwnerEntity: func(c int64) uint64 {
		if c == ownerC {
			return 501
		}
		return 0
	}}

func step(v *Views, tb *Table, s *sink, viewers ...Viewer) {
	changed, removed := tb.TakeChanges()
	v.Update(tb, viewers, changed, removed, s)
}

// A drop appears to the players in view range when it lands, with the
// owner tag filled per observer (owned_by_you only for the owner), the
// absolute protection and ground expiries and the high value warning lead.
func TestSpawnReachesViewersInRange(t *testing.T) {
	tb, v, s := NewTable(), NewViews(testShow), newSink()
	d := drop(1, true)
	d.HighValue = true
	_ = tb.Plan(d)
	_ = tb.Commit(1, killed)
	owner := Viewer{Entity: 501, Character: ownerC, Pos: geom.Pt{X: 1000, Y: 2000}}
	near := Viewer{Entity: 502, Character: strangerC, Pos: geom.Pt{X: 30_000, Y: 1000}}
	far := Viewer{Entity: 503, Character: 7, Pos: geom.Pt{X: 100_000, Y: 1000}}
	step(v, tb, s, owner, near, far)
	if len(s.up[501]) != 1 || len(s.up[502]) != 1 || len(s.up[503]) != 0 {
		t.Fatalf("upserts %d/%d/%d", len(s.up[501]), len(s.up[502]), len(s.up[503]))
	}
	m := s.up[501][0]
	if m.GetDropId() != "1" || !m.GetOwnedByYou() || m.GetState() != pb.GroundDropState_GROUND_DROP_STATE_PROTECTED ||
		m.GetProtectedUntilUnixMs() != killed+10_000 || m.GetExpiresAtUnixMs() != killed+120_000 ||
		m.GetOwner().GetKind() != pb.GroundDropOwnerKind_GROUND_DROP_OWNER_KIND_ENTITY || m.GetOwner().GetEntityId() != 501 ||
		!m.GetHighValue() || m.GetExpiryWarningLeadMs() != 30_000 || m.GetKind() != pb.DropKind_DROP_KIND_EQUIPMENT {
		t.Fatalf("owner's drop %v", m)
	}
	if s.up[502][0].GetOwnedByYou() {
		t.Fatal("a stranger sees the drop as its own")
	}
}

// Turning public is sent to the current viewers; leaving view range is a
// removal OUT_OF_RANGE (the drop is still there), coming back an upsert.
func TestPublishAndViewRange(t *testing.T) {
	tb, v, s := NewTable(), NewViews(testShow), newSink()
	_ = tb.Plan(drop(1, true))
	_ = tb.Commit(1, killed)
	p := Viewer{Entity: 502, Character: strangerC, Pos: geom.Pt{X: 1000, Y: 1000}}
	step(v, tb, s, p)
	tb.Advance(killed + 10_000)
	step(v, tb, s, p)
	if len(s.up[502]) != 2 || s.up[502][1].GetState() != pb.GroundDropState_GROUND_DROP_STATE_PUBLIC {
		t.Fatalf("publish upserts %v", s.up[502])
	}
	p.Pos.X = 1000 + 43_000 // inside the leave radius: still seen
	step(v, tb, s, p)
	if len(s.rem[502]) != 0 {
		t.Fatal("left inside the leave radius")
	}
	p.Pos.X = 1000 + 45_000
	step(v, tb, s, p)
	if len(s.rem[502]) != 1 || s.rem[502][0].GetReason() != pb.GroundDropRemoveReason_GROUND_DROP_REMOVE_REASON_OUT_OF_RANGE {
		t.Fatalf("leave %v", s.rem[502])
	}
	p.Pos.X = 1000
	step(v, tb, s, p)
	if len(s.up[502]) != 3 {
		t.Fatalf("re-enter upserts %d", len(s.up[502]))
	}
}

// A picked or expired drop is removed for those who saw it, with the
// reason; nobody else hears of it.
func TestRemovalReachesSeersOnly(t *testing.T) {
	tb, v, s := NewTable(), NewViews(testShow), newSink()
	_ = tb.Plan(drop(1, false))
	_ = tb.Commit(1, killed)
	seer := Viewer{Entity: 502, Character: strangerC, Pos: geom.Pt{X: 1000, Y: 1000}}
	far := Viewer{Entity: 503, Character: 7, Pos: geom.Pt{X: 100_000, Y: 1000}}
	step(v, tb, s, seer, far)
	_ = tb.Close(1, lootplan.StateExpired, killed+120_000)
	step(v, tb, s, seer, far)
	if len(s.rem[502]) != 1 || s.rem[502][0].GetReason() != pb.GroundDropRemoveReason_GROUND_DROP_REMOVE_REASON_EXPIRED {
		t.Fatalf("seer removal %v", s.rem[502])
	}
	if len(s.rem[503]) != 0 {
		t.Fatal("removal sent to a player who never saw the drop")
	}
}

// The snapshot lists what the player sees now and records it as seen, so
// the next update does not send it again.
func TestSnapshotMarksSeen(t *testing.T) {
	tb, v, s := NewTable(), NewViews(testShow), newSink()
	_ = tb.Plan(drop(1, false))
	_ = tb.Commit(1, killed)
	tb.TakeChanges()
	p := Viewer{Entity: 502, Character: strangerC, Pos: geom.Pt{X: 1000, Y: 1000}}
	got := v.Snapshot(tb, p)
	if len(got) != 1 || got[0].GetDropId() != "1" {
		t.Fatalf("snapshot %v", got)
	}
	step(v, tb, s, p)
	if len(s.up[502]) != 0 {
		t.Fatal("snapshot drop sent again")
	}
}
