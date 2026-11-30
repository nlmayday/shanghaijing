package move_test

import (
	"math"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

const tickMs = 50

// field is a square map with one axis-aligned blocker box; only the box's
// interior is blocked.
type field struct {
	size  geom.Pt
	block [2]geom.Pt // axis-aligned box, interior blocked
}

func (f field) Size() geom.Pt { return f.size }

func (f field) inside(p geom.Pt) bool {
	return p.X > f.block[0].X && p.X < f.block[1].X && p.Y > f.block[0].Y && p.Y < f.block[1].Y
}

func (f field) Standable(p geom.Pt) bool { return !f.inside(p) }

// SegmentBlocked samples the segment every 10 mm (enough for the test box).
func (f field) SegmentBlocked(a, b geom.Pt) bool {
	d := geom.Sub(b, a)
	n := max(abs(d.X), abs(d.Y))/10 + 1
	for i := int64(0); i <= n; i++ {
		if f.inside(geom.Pt{X: a.X + d.X*i/n, Y: a.Y + d.Y*i/n}) {
			return true
		}
	}
	return false
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

var open = field{size: geom.Pt{X: 2_000_000, Y: 2_000_000}, block: [2]geom.Pt{{X: 40_000, Y: 0}, {X: 50_000, Y: 100_000}}}

// speedOf is the authoritative speed of a panel: MOVE_SPEED × (1 +
// MOVE_SPEED_BONUS) through attr.EffectiveMoveSpeed, never a client value.
func speedOf(t *testing.T, base, bonusBPS int64) int64 {
	t.Helper()
	var s attr.Snapshot
	i, _ := attr.StatMoveSpeed.Index()
	j, _ := attr.StatMoveSpeedBonus.Index()
	s.Values[i], s.Values[j] = base, bonusBPS
	return attr.EffectiveMoveSpeed(s)
}

// run steps m for ms milliseconds in ticks of tickMs from start.
func run(m *move.Mover, start num.Millis, ms int64, speed int64, lock move.Lock) num.Millis {
	at := start
	for el := int64(0); el < ms; el += tickMs {
		at += tickMs
		m.Step(at, speed, open, lock)
	}
	return at
}

// P1-A03 测试先行 1: walking one second at the authoritative speed moves
// speed × time millimetres (distance exact in µm, axes rounded half away
// from zero to whole millimetres).
func TestWalkOneSecondAtAuthoritativeSpeed(t *testing.T) {
	speed := speedOf(t, 5000, 1000) // 5000 × 110% = 5500 mm/s
	if speed != 5500 {
		t.Fatalf("speed %d", speed)
	}
	cases := []struct {
		name  string
		start func(m *move.Mover) move.Result
		want  geom.Pt
	}{
		{"east", func(m *move.Mover) move.Result { return m.Direction(1, 0, move.Free) }, geom.Pt{X: 10_000 + 5500, Y: 10_000}},
		{"north", func(m *move.Mover) move.Result { return m.Direction(1, 90_000, move.Free) }, geom.Pt{X: 10_000, Y: 10_000 + 5500}},
		// 3-4-5 leg of 11 m: after 5.5 m the point is (3300, 4400) from start.
		{"path 3-4-5", func(m *move.Mover) move.Result {
			return m.Path(1, []geom.Pt{{X: 16_600, Y: 18_800}}, open, move.Free)
		}, geom.Pt{X: 13_300, Y: 14_400}},
	}
	for _, c := range cases {
		m := move.NewMover(geom.Pt{X: 10_000, Y: 10_000}, 0, 0)
		if r := c.start(&m); r.Outcome != move.Accepted || r.LastAccepted != 1 {
			t.Fatalf("%s: %+v", c.name, r)
		}
		run(&m, 0, 1000, speed, move.Free)
		if m.Pos() != c.want {
			t.Errorf("%s: after 1 s at %v, want %v", c.name, m.Pos(), c.want)
		}
	}
	// The path ends exactly on its waypoint and stops there.
	m := move.NewMover(geom.Pt{X: 10_000, Y: 10_000}, 0, 0)
	m.Path(1, []geom.Pt{{X: 13_000, Y: 14_000}}, open, move.Free)
	run(&m, 0, 1000, speed, move.Free)
	if m.Pos() != (geom.Pt{X: 13_000, Y: 14_000}) || m.Moving() {
		t.Fatalf("path end %v moving=%v", m.Pos(), m.Moving())
	}
}

// P1-A03 测试先行 2: an intent whose sequence number is not newer than one
// already seen is dropped.
func TestStaleSequenceDropped(t *testing.T) {
	m := move.NewMover(geom.Pt{X: 10_000, Y: 10_000}, 0, 0)
	if r := m.Direction(5, 0, move.Free); r.Outcome != move.Accepted {
		t.Fatalf("seq 5: %+v", r)
	}
	for _, seq := range []uint32{3, 5} {
		if r := m.Direction(seq, 180_000, move.Free); r.Outcome != move.Stale || r.LastAccepted != 5 {
			t.Fatalf("seq %d: %+v, want stale", seq, r)
		}
		if r := m.Stop(seq, 0); r.Outcome != move.Stale {
			t.Fatalf("stop seq %d: %+v", seq, r)
		}
	}
	if m.Facing() != 0 || !m.Moving() {
		t.Fatalf("stale intent took effect: facing %d moving %v", m.Facing(), m.Moving())
	}
	if r := m.Stop(6, 45_000); r.Outcome != move.Accepted || r.LastAccepted != 6 || m.Moving() || m.Facing() != 45_000 {
		t.Fatalf("stop 6: %+v moving %v facing %d", r, m.Moving(), m.Facing())
	}
	m.ResetSeq()
	if r := m.Direction(1, 0, move.Free); r.Outcome != move.Accepted {
		t.Fatalf("after reset: %+v", r)
	}
}

// P1-A03 测试先行 3: during a windup or an action lock, intents are rejected
// with the reason; a lock also halts a motion in progress.
func TestLockedIntentsRejected(t *testing.T) {
	cases := []struct {
		lock   move.Lock
		reason pb.CorrectionReason
	}{
		{move.Casting, pb.CorrectionReason_CORRECTION_REASON_ACTION_LOCKED},
		{move.Locked, pb.CorrectionReason_CORRECTION_REASON_ACTION_LOCKED},
		{move.Dead, pb.CorrectionReason_CORRECTION_REASON_DEAD},
	}
	start := geom.Pt{X: 10_000, Y: 10_000}
	for _, c := range cases {
		m := move.NewMover(start, 0, 0)
		r := m.Direction(1, 0, c.lock)
		if r.Outcome != move.Rejected || r.Reason != c.reason || r.LastAccepted != 0 {
			t.Errorf("lock %d direction: %+v", c.lock, r)
		}
		r = m.Path(2, []geom.Pt{{X: 12_000, Y: 10_000}}, open, c.lock)
		if r.Outcome != move.Rejected || r.Reason != c.reason {
			t.Errorf("lock %d path: %+v", c.lock, r)
		}
		run(&m, 0, 500, 5000, move.Free)
		if m.Pos() != start {
			t.Errorf("lock %d: rejected intent moved to %v", c.lock, m.Pos())
		}
	}
	m := move.NewMover(start, 0, 0)
	m.Direction(1, 0, move.Free)
	at := run(&m, 0, 200, 5000, move.Free)
	run(&m, at, 200, 5000, move.Casting)
	if m.Moving() || m.Pos() != (geom.Pt{X: 11_000, Y: 10_000}) {
		t.Fatalf("lock during walk: at %v moving %v", m.Pos(), m.Moving())
	}
}

// P1-A03 测试先行 4: a polyline is checked segment by segment; from the
// first invalid segment on it is rejected, the valid prefix is walked.
func TestPathRejectsFromInvalidSegment(t *testing.T) {
	start := geom.Pt{X: 10_000, Y: 10_000}
	wps := []geom.Pt{{X: 20_000, Y: 10_000}, {X: 30_000, Y: 10_000}, {X: 45_000, Y: 10_000}, {X: 60_000, Y: 10_000}}
	m := move.NewMover(start, 0, 0)
	r := m.Path(1, wps, open, move.Free)
	if r.Outcome != move.Partial || r.RejectedFrom != 2 || r.Reason != pb.CorrectionReason_CORRECTION_REASON_BLOCKED || r.LastAccepted != 1 {
		t.Fatalf("partial: %+v", r)
	}
	run(&m, 0, 10_000, 5000, move.Free)
	if m.Pos() != wps[1] || m.Moving() {
		t.Fatalf("walked to %v (moving %v), want the last valid waypoint %v", m.Pos(), m.Moving(), wps[1])
	}
	// Crossing the blocker without stopping in it is also invalid.
	m = move.NewMover(start, 0, 0)
	if r := m.Path(1, []geom.Pt{{X: 60_000, Y: 10_000}}, open, move.Free); r.Outcome != move.Rejected || r.Reason != pb.CorrectionReason_CORRECTION_REASON_BLOCKED {
		t.Fatalf("through wall: %+v", r)
	}
	if m.Moving() {
		t.Fatal("rejected path moves")
	}
	m = move.NewMover(start, 0, 0)
	r = m.Path(1, []geom.Pt{{X: 12_000, Y: 10_000}, {X: -1, Y: 10_000}}, open, move.Free)
	if r.Outcome != move.Partial || r.RejectedFrom != 1 || r.Reason != pb.CorrectionReason_CORRECTION_REASON_OUT_OF_BOUNDS {
		t.Fatalf("out of bounds: %+v", r)
	}
}

// A direction input cancels a polyline in progress (04_ux/01 §6.1).
func TestDirectionCancelsPath(t *testing.T) {
	m := move.NewMover(geom.Pt{X: 10_000, Y: 10_000}, 0, 0)
	m.Path(1, []geom.Pt{{X: 30_000, Y: 10_000}}, open, move.Free)
	at := run(&m, 0, 1000, 5000, move.Free)
	m.Direction(2, 90_000, move.Free)
	run(&m, at, 1000, 5000, move.Free)
	if m.Pos() != (geom.Pt{X: 15_000, Y: 15_000}) {
		t.Fatalf("at %v, want (15000, 15000)", m.Pos())
	}
}

// A direction walk that would enter a blocker stops before it.
func TestDirectionStopsAtBlocker(t *testing.T) {
	m := move.NewMover(geom.Pt{X: 38_000, Y: 10_000}, 0, 0)
	m.Direction(1, 0, move.Free)
	run(&m, 0, 2000, 5000, move.Free)
	if m.Moving() || m.Pos().X > 40_000 {
		t.Fatalf("at %v moving %v", m.Pos(), m.Moving())
	}
}

// 完成标准: no drift. 1000 polyline segments, and 1000 repeated direction
// intents, stay within 1 mm of the analytic position.
func TestNoDriftOverThousandSegments(t *testing.T) {
	const speed = 5300
	wps := make([]geom.Pt, 1000)
	p := geom.Pt{X: 100_000, Y: 100_000}
	for i := range wps {
		// zig-zag legs with irrational lengths: (1237, ±611) mm
		dy := int64(611)
		if i%2 == 1 {
			dy = -611
		}
		p = geom.Pt{X: p.X + 1237, Y: p.Y + dy}
		wps[i] = p
	}
	m := move.NewMover(geom.Pt{X: 100_000, Y: 100_000}, 0, 0)
	m.Path(1, wps, open, move.Free)
	legLen := math.Hypot(1237, 611)
	const ms = 260_000 // 260 s × 5.3 m/s = 1378 m ≈ 998.9 legs, before the end
	run(&m, 0, ms, speed, move.Free)
	dist := float64(speed) * ms / 1000
	k := int(dist / legLen)
	frac := dist - float64(k)*legLen
	from := geom.Pt{X: 100_000, Y: 100_000}
	if k > 0 {
		from = wps[k-1]
	}
	to := wps[k]
	wantX := float64(from.X) + float64(to.X-from.X)*frac/legLen
	wantY := float64(from.Y) + float64(to.Y-from.Y)*frac/legLen
	if dx, dy := float64(m.Pos().X)-wantX, float64(m.Pos().Y)-wantY; math.Hypot(dx, dy) > 1 {
		t.Fatalf("path after %d legs at %v, analytic (%.2f, %.2f)", k, m.Pos(), wantX, wantY)
	}

	d := move.NewMover(geom.Pt{X: 100_000, Y: 100_000}, 0, 0)
	const angle = 30_000 // 30°
	at := num.Millis(0)
	for seq := uint32(1); seq <= 1000; seq++ {
		if r := d.Direction(seq, angle, move.Free); r.Outcome != move.Accepted {
			t.Fatalf("seq %d: %+v", seq, r)
		}
		at = run(&d, at, tickMs, speed, move.Free)
	}
	total := float64(speed) * 1000 * tickMs / 1000
	wantX = 100_000 + total*math.Cos(math.Pi/6)
	wantY = 100_000 + total*math.Sin(math.Pi/6)
	if dx, dy := float64(d.Pos().X)-wantX, float64(d.Pos().Y)-wantY; math.Hypot(dx, dy) > 1 {
		t.Fatalf("direction after 1000 intents at %v, analytic (%.2f, %.2f)", d.Pos(), wantX, wantY)
	}
}
