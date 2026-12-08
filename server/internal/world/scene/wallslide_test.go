package scene_test

import (
	"math"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Wall slide (总指挥 2026-12-08, user feedback): the client predictor slides
// along a blocker it walks into diagonally (web/src/world/predict/step.ts
// walkDirection); the server used to stop at the first blocked step, so a
// long diagonal push against a wall split the two and ended in a DRIFT
// pull-back. The client here is the gate predictor of drift_wasd_test.go
// stepping every frame with a port of walkDirection; the server must stay
// on its track for over 30 s of pushing: no correction of any kind.

const (
	slideRunMs    = 35_000
	slideBisect   = 10 // step.ts BISECT_ROUNDS
	slideMapSize  = 1_000_000_000
	slideWallGapM = 2000 // start this far below the wall's face
	// slideMaxApartMm bounds authority vs client at a tick: the latency
	// lead of one tick plus a frame (an authority that stops at the wall
	// and is only put back on the client's track by the next re-sent
	// direction falls about 0.8 m behind).
	slideMaxApartMm = 400
)

// boxMap is a map of axis-aligned blocker boxes judged like the baked map:
// the boundary blocks (data/maps/README.md §4.5, bake-map.ts).
type boxMap [][2]geom.Pt

func (b boxMap) Size() geom.Pt { return geom.Pt{X: slideMapSize, Y: slideMapSize} }

func (b boxMap) poly(i int) []geom.Pt {
	lo, hi := b[i][0], b[i][1]
	return []geom.Pt{lo, {X: hi.X, Y: lo.Y}, hi, {X: lo.X, Y: hi.Y}}
}

func (b boxMap) Standable(p geom.Pt) bool {
	for i := range b {
		if geom.InsideOrOn(b.poly(i), p) {
			return false
		}
	}
	return true
}

func (b boxMap) SegmentBlocked(a, c geom.Pt) bool {
	if !b.Standable(a) || !b.Standable(c) {
		return true
	}
	for i := range b {
		poly := b.poly(i)
		for k, p := range poly {
			if geom.SegmentsTouch(a, c, p, poly[(k+1)%len(poly)]) {
				return true
			}
		}
	}
	return false
}

// jsRound is Math.round for the positive coordinates used here.
func jsRound(v float64) int64 { return int64(math.Floor(v + 0.5)) }

// clear is step.ts stepClear.
func (b boxMap) clear(ax, ay, bx, by float64) bool {
	a, c := geom.Pt{X: jsRound(ax), Y: jsRound(ay)}, geom.Pt{X: jsRound(bx), Y: jsRound(by)}
	return a == c || !b.SegmentBlocked(a, c)
}

// clientWalk is step.ts walkDirection, line for line.
func (b boxMap) clientWalk(fx, fy, dx, dy, dist float64) (float64, float64) {
	tx, ty := fx+dx*dist, fy+dy*dist
	if b.clear(fx, fy, tx, ty) {
		return tx, ty
	}
	lo, hi := 0.0, 1.0
	for range slideBisect {
		mid := (lo + hi) / 2
		if b.clear(fx, fy, fx+dx*dist*mid, fy+dy*dist*mid) {
			lo = mid
		} else {
			hi = mid
		}
	}
	rx, ry := fx+dx*dist*lo, fy+dy*dist*lo
	if math.Hypot(rx-fx, ry-fy) >= 1 {
		return rx, ry
	}
	if tx != fx && b.clear(fx, fy, tx, fy) {
		return tx, fy
	}
	if ty != fy && b.clear(fx, fy, fx, ty) {
		return fx, ty
	}
	return fx, fy
}

// slideClient is the gate predictor stepping with walkDirection.
type slideClient struct {
	gateClient
	terr boxMap
}

func (c *slideClient) frame(now num.Millis) []*pb.Envelope {
	var out []*pb.Envelope
	if c.dirty && now-c.lastSend >= wasdGateMs {
		if c.angle != wasdIdleAngle || c.moving {
			out = append(out, c.send(now))
		} else {
			c.dirty = false
		}
	}
	dt := min(now-c.last, wasdMaxStepMs)
	c.last = now
	if c.angle == wasdIdleAngle {
		return out
	}
	c.x, c.y = c.terr.clientWalk(c.x, c.y, c.ux, c.uy, float64(wasdSpeed)*float64(dt)/1000)
	if !c.dirty && now-c.lastSend >= wasdReportMs {
		out = append(out, c.send(now))
	}
	return out
}

// slideCase is a map and the keys held over time (angle from at on).
type slideCase struct {
	name string
	terr boxMap
	keys []gateKey
}

func slideCases() []slideCase {
	o := int64(wasdOriginMm)
	face := o + slideWallGapM
	long := boxMap{{{X: o - 500_000, Y: face}, {X: o + 500_000, Y: face + 10_000}}}
	return []slideCase{
		{"NE along a long wall", long, []gateKey{{1, 45_000}}},
		{"NW along a long wall", long, []gateKey{{1, 135_000}}},
		{"shallow 20° along a long wall", long, []gateKey{{1, 20_000}}},
		{"steep 80° along a long wall", long, []gateKey{{1, 80_000}}},
		{"NE then NW every 3 s", long, zigzag(45_000, 135_000, 3000)},
		// A wall ending 40 m east: the push rounds its outer corner and
		// walks on diagonally.
		{"outer corner", boxMap{{{X: o - 500_000, Y: face}, {X: o + 40_000, Y: face + 10_000}}}, []gateKey{{1, 45_000}}},
		// The wall above and a wall 30 m east: an inner corner, pinned.
		{"inner corner", boxMap{
			{{X: o - 500_000, Y: face}, {X: o + 40_000, Y: face + 10_000}},
			{{X: o + 30_000, Y: o - 500_000}, {X: o + 40_000, Y: face + 10_000}},
		}, []gateKey{{1, 45_000}}},
	}
}

func zigzag(a, b int64, everyMs num.Millis) []gateKey {
	var keys []gateKey
	for at, k := num.Millis(1), 0; at < slideRunMs; at, k = at+everyMs, k+1 {
		keys = append(keys, gateKey{at, []int64{a, b}[k%2]})
	}
	return keys
}

func TestWallSlideLongPushNoDrift(t *testing.T) {
	for _, c := range slideCases() {
		for _, seed := range []uint64{0x9e3779b97f4a7c15, 0x5eed, 0xabcdef01} {
			runWallSlide(t, c, seed)
		}
	}
}

func runWallSlide(t *testing.T, sc slideCase, seed uint64) {
	r := newRig(t, sc.terr)
	origin := geom.Pt{X: wasdOriginMm, Y: wasdOriginMm}
	r.pl.Move.Place(origin)
	rng := xorshift(seed)
	c := &slideClient{gateClient: gateClient{x: float64(origin.X), y: float64(origin.Y), angle: wasdIdleAngle, lastSend: -wasdGateMs}, terr: sc.terr}
	keys := sc.keys
	up := &link{rng: &rng}
	var ups []inFlight[*pb.Envelope]
	var downs []inFlight[geom.Pt]
	nextFrame, worst := num.Millis(0), 0.0
	for now := num.Millis(1); now <= slideRunMs; now++ {
		for len(downs) > 0 && downs[0].at <= now {
			c.x, c.y = float64(downs[0].msg.X), float64(downs[0].msg.Y)
			downs = downs[1:]
		}
		for len(keys) > 0 && keys[0].at <= now {
			c.press(keys[0].angle)
			keys = keys[1:]
		}
		if now >= nextFrame {
			nextFrame = now + wasdFrameMs
			for _, m := range c.frame(now) {
				ups = append(ups, inFlight[*pb.Envelope]{at: up.dueIn(now, wasdOneWayMs+num.Millis(rng.below(wasdJitterMs))), msg: m})
			}
		}
		if now%tickMs != 0 {
			continue
		}
		var batch []*pb.Envelope
		for len(ups) > 0 && ups[0].at <= now {
			batch = append(batch, ups[0].msg)
			ups = ups[1:]
		}
		for _, rep := range r.tick(batch...) {
			if rep.Check.Reason != 0 {
				p := r.pl.Move.Pos()
				t.Fatalf("%s seed %#x t=%d ms: correction %v, authority %v, client %.0f,%.0f (%.3f m apart)",
					sc.name, seed, now, rep.Check.Reason, p, c.x, c.y, math.Hypot(c.x-float64(p.X), c.y-float64(p.Y))/1000)
			}
		}
		p := r.pl.Move.Pos()
		worst = max(worst, math.Hypot(c.x-float64(p.X), c.y-float64(p.Y)))
	}
	p := r.pl.Move.Pos()
	t.Logf("%s seed %#x: client %.0f,%.0f authority %v, at most %.3f m apart", sc.name, seed, c.x, c.y, p, worst/1000)
	if worst > slideMaxApartMm {
		t.Errorf("%s seed %#x: authority up to %.3f m from the client", sc.name, seed, worst/1000)
	}
}
