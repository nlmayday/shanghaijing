package scene_test

import (
	"math"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Wall slide by projection (总指挥 2026-12-08, option B). The client here is
// the gate predictor of drift_wasd_test.go on the new rule: an integer
// micrometre position stepped every frame with geom.Slide (the rule the
// client predictor is being changed to; until it ships, the dev host's
// client still runs the old axis slide). The server must stay on its track
// for over 30 s of pushing against walls: no correction of any kind.

const (
	slideRunMs   = 35_000
	slideMapSize = 1_000_000_000
	slideGapMm   = 2000 // start this far below the wall
	// slideMaxApartMm bounds authority vs client at a tick: the latency
	// lead of one tick plus a frame (an authority that stops at the wall
	// and is only put back on the client's track by the next re-sent
	// direction falls about 0.8 m behind).
	slideMaxApartMm = 400
)

// polyMap is a map of blocker polygons (mm) judged like the baked map.
type polyMap struct {
	size  geom.Pt
	polys [][]geom.Pt
}

func (m polyMap) Size() geom.Pt { return m.size }

func (m polyMap) Standable(p geom.Pt) bool {
	if p.X < 0 || p.Y < 0 || p.X > m.size.X || p.Y > m.size.Y {
		return false
	}
	for _, poly := range m.polys {
		if geom.InsideOrOn(poly, p) {
			return false
		}
	}
	return true
}

func (m polyMap) SegmentBlocked(a, b geom.Pt) bool {
	if !m.Standable(a) || !m.Standable(b) {
		return true
	}
	for _, s := range m.WallsNear(geom.Pt{}, geom.Pt{}, nil) {
		if geom.SegmentsTouch(a, b, s.A, s.B) {
			return true
		}
	}
	return false
}

func (m polyMap) WallsNear(_, _ geom.Pt, buf []geom.Seg) []geom.Seg {
	for _, poly := range m.polys {
		for k, p := range poly {
			buf = append(buf, geom.Seg{A: p, B: poly[(k+1)%len(poly)]})
		}
	}
	return buf
}

// slideClient is the gate predictor on the projection rule.
type slideClient struct {
	gateClient
	terr   polyMap
	px, py int64 // µm
}

func (c *slideClient) reported() *pb.Vec2 {
	p := geom.ToMM(geom.Pt{X: c.px, Y: c.py}, geom.SlideUnit)
	return &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)}
}

func (c *slideClient) send(now num.Millis) *pb.Envelope {
	env := c.gateClient.send(now)
	if mi := env.GetMoveIntent(); mi != nil {
		mi.ReportedPosition = c.reported()
	} else {
		env.GetMoveStop().ReportedPosition = c.reported()
	}
	return env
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
	d := float64(wasdSpeed) * float64(dt) // µm
	from := geom.Pt{X: c.px, Y: c.py}
	to := geom.Pt{X: c.px + int64(math.Round(c.ux*d)), Y: c.py + int64(math.Round(c.uy*d))}
	p := geom.Slide(from, to, c.terr.size, c.terr.WallsNear(geom.Pt{}, geom.Pt{}, nil))
	c.px, c.py = p.X, p.Y
	if !c.dirty && now-c.lastSend >= wasdReportMs {
		out = append(out, c.send(now))
	}
	return out
}

// slideCase is a map, a start (mm) and the keys held over time.
type slideCase struct {
	name  string
	terr  polyMap
	start geom.Pt
	keys  []gateKey
}

func bigBox(x0, y0, x1, y1 int64) []geom.Pt {
	return []geom.Pt{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
}

func slideCases() []slideCase {
	o := int64(wasdOriginMm)
	size := geom.Pt{X: slideMapSize, Y: slideMapSize}
	face := o + slideGapMm
	long := polyMap{size, [][]geom.Pt{bigBox(o-500_000, face, o+500_000, face+10_000)}}
	at := geom.Pt{X: o, Y: o}
	return []slideCase{
		{"NE along a long wall", long, at, []gateKey{{1, 45_000}}},
		{"NW along a long wall", long, at, []gateKey{{1, 135_000}}},
		{"shallow 20° along a long wall", long, at, []gateKey{{1, 20_000}}},
		{"steep 80° along a long wall", long, at, []gateKey{{1, 80_000}}},
		{"NE then NW every 3 s", long, at, zigzag(45_000, 135_000, 3000)},
		{"outer corner", polyMap{size, [][]geom.Pt{bigBox(o-500_000, face, o+40_000, face+10_000)}}, at, []gateKey{{1, 45_000}}},
		{"inner corner", polyMap{size, [][]geom.Pt{
			bigBox(o-500_000, face, o+40_000, face+10_000), bigBox(o+30_000, o-500_000, o+40_000, face+10_000),
		}}, at, []gateKey{{1, 45_000}}},
		// A 30° wall above, pushed north: slides up-right along it.
		{"30° wall pushed north", polyMap{size, [][]geom.Pt{{
			{X: o - 200_000, Y: face - 115_470}, {X: o + 200_000, Y: face + 115_470}, {X: o - 200_000, Y: face + 400_000},
		}}}, at, []gateKey{{1, 90_000}}},
		// A 60° wall to the upper left, pushed north-west.
		{"60° wall pushed north-west", polyMap{size, [][]geom.Pt{{
			{X: o - slideGapMm - 115_470, Y: o - 200_000}, {X: o - slideGapMm + 115_470, Y: o + 200_000}, {X: o - 400_000, Y: o + 200_000},
		}}}, at, []gateKey{{1, 135_000}}},
		// w01 blk_qh_1 (data/maps/w01/map.yaml): the gently slanted east face
		// of the west cliff, (18, 62) m to (20, 100) m, pushed south-west;
		// past its foot the walk reaches the map's west edge and slides on.
		{"w01 west cliff east face", polyMap{geom.Pt{X: 220_000, Y: 220_000}, [][]geom.Pt{{
			{X: 6000, Y: 60_000}, {X: 18_000, Y: 62_000}, {X: 20_000, Y: 100_000}, {X: 6000, Y: 104_000},
		}}}, geom.Pt{X: 21_000, Y: 96_000}, []gateKey{{1, 225_000}}},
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
	r.pl.Move.Place(sc.start)
	rng := xorshift(seed)
	c := &slideClient{gateClient: gateClient{angle: wasdIdleAngle, lastSend: -wasdGateMs}, terr: sc.terr,
		px: sc.start.X * geom.SlideUnit, py: sc.start.Y * geom.SlideUnit}
	keys := sc.keys
	up := &link{rng: &rng}
	var ups []inFlight[*pb.Envelope]
	var downs []inFlight[geom.Pt]
	nextFrame, worst := num.Millis(0), 0.0
	apart := func() float64 {
		p := r.pl.Move.Pos()
		return math.Hypot(float64(c.px)/1000-float64(p.X), float64(c.py)/1000-float64(p.Y))
	}
	for now := num.Millis(1); now <= slideRunMs; now++ {
		for len(downs) > 0 && downs[0].at <= now {
			c.px, c.py = downs[0].msg.X*geom.SlideUnit, downs[0].msg.Y*geom.SlideUnit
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
				t.Fatalf("%s seed %#x t=%d ms: correction %v, authority %v, client %d,%d µm (%.3f m apart)",
					sc.name, seed, now, rep.Check.Reason, r.pl.Move.Pos(), c.px, c.py, apart()/1000)
			}
		}
		worst = max(worst, apart())
	}
	t.Logf("%s seed %#x: client %d,%d µm authority %v, at most %.3f m apart", sc.name, seed, c.px, c.py, r.pl.Move.Pos(), worst/1000)
	if worst > slideMaxApartMm {
		t.Errorf("%s seed %#x: authority up to %.3f m from the client", sc.name, seed, worst/1000)
	}
}
