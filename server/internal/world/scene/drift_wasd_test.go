package scene_test

import (
	"math"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// DRIFT 4.4 m (docs/tasks/P2/C.md, e2e p1/2-solo 第 6 步“WASD 来回走 20
// 秒”): the e2e walks with walkTo — hold the keys toward the target 300 ms,
// release them one by one, read the position, press again — between two
// points 55 m apart. The client is modelled after the P1-C06 predictor
// (web/src/world/predict/predictor.ts, predict-config.json): float
// position stepped every frame at the effective speed, input changes only
// noted and sent at the next frame through a 70 ms send gate (changes inside
// the gate merge into the final state), the current direction re-sent every
// 200 ms, snapped to every correction. The server must stay on the
// client's track: no DRIFT, and the authority never far from the client.

const (
	wasdSteerMs    = 300 // e2e STEER_MS
	wasdFrameMs    = 16  // render frame
	wasdGateMs     = 70  // minSendGapMs
	wasdReportMs   = 200 // reportIntervalMs
	wasdMaxStepMs  = 100 // maxStepMs
	wasdLegMm      = 55_000
	wasdArriveMm   = 2000 // walkTo arriveM
	wasdRunMs      = 60_000
	wasdSpeed      = 5000 // the rig's MOVE_SPEED
	wasdMaxLeadMm  = 600  // authority vs client at a tick, beyond latency
	wasdOneWayMs   = 15
	wasdJitterMs   = 20
	wasdOriginMm   = 300_000_000
	wasdIdleAngle  = -1
	wasdMdegPerRad = 180_000 / math.Pi
)

// gateClient is the predictor: position in float millimetres.
type gateClient struct {
	x, y           float64
	angle          int64 // wasdIdleAngle when idle
	ux, uy         float64
	dirty, moving  bool // a change not yet sent; the server last got a move
	lastSend, last num.Millis
	seq            uint32
}

func (c *gateClient) press(angle int64) {
	if c.angle == angle {
		return
	}
	c.angle = angle
	c.uy, c.ux = math.Sincos(float64(angle) / wasdMdegPerRad)
	c.dirty = true
}

func (c *gateClient) release() {
	if c.angle != wasdIdleAngle {
		c.dirty = true
	}
	c.angle = wasdIdleAngle
}

func (c *gateClient) reported() *pb.Vec2 {
	return &pb.Vec2{XMm: int32(math.Round(c.x)), YMm: int32(math.Round(c.y))}
}

func (c *gateClient) send(now num.Millis) *pb.Envelope {
	c.seq++
	c.lastSend, c.dirty = now, false
	if c.angle == wasdIdleAngle {
		c.moving = false
		return &pb.Envelope{Payload: &pb.Envelope_MoveStop{MoveStop: &pb.MoveStop{Seq: c.seq, ReportedPosition: c.reported()}}}
	}
	c.moving = true
	return &pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: c.seq,
		Mode: &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: uint32(c.angle)}}, ReportedPosition: c.reported()}}}
}

// frame is the predictor's tick: flush through the gate, step, re-send.
func (c *gateClient) frame(now num.Millis) []*pb.Envelope {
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
	d := float64(wasdSpeed) * float64(dt) / 1000
	c.x, c.y = c.x+c.ux*d, c.y+c.uy*d
	if !c.dirty && now-c.lastSend >= wasdReportMs {
		out = append(out, c.send(now))
	}
	return out
}

// gateDriver is walkTo: keys toward the target (screen-to-world as in
// e2e keysToward), pressed and released one CDP call apart.
type gateDriver struct {
	rng    *xorshift
	target float64 // y of the current end
	ends   [2]float64
	leg    int
	events []gateKey
}

type gateKey struct {
	at    num.Millis
	angle int64 // wasdIdleAngle: all keys up
}

// plan schedules one walkTo step from now: the angle after the first key
// down, then the combination, held, then released one key at a time.
func (d *gateDriver) plan(now num.Millis, c *gateClient) {
	if math.Abs(d.target-c.y) <= wasdArriveMm {
		d.leg++
		d.target = d.ends[d.leg%2]
	}
	// W+A is world +y (90°), S+D world −y (270°); the first key alone is
	// A (135°) or D (315°), the second left alone W (45°) or S (225°).
	first, both, second := int64(135_000), int64(90_000), int64(45_000)
	if d.target < c.y {
		first, both, second = 315_000, 270_000, 225_000
	}
	cdp := func() num.Millis { return num.Millis(1 + d.rng.below(4)) }
	t := now + cdp()
	d.events = append(d.events, gateKey{t, first})
	t += cdp()
	d.events = append(d.events, gateKey{t, both})
	t += wasdSteerMs + cdp()
	d.events = append(d.events, gateKey{t, second})
	t += cdp()
	d.events = append(d.events, gateKey{t, wasdIdleAngle})
}

// due applies the key events up to now and reports whether the step is
// over (all keys up and the position read again).
func (d *gateDriver) due(now num.Millis, c *gateClient) bool {
	for len(d.events) > 0 && d.events[0].at <= now {
		if a := d.events[0].angle; a == wasdIdleAngle {
			c.release()
		} else {
			c.press(a)
		}
		d.events = d.events[1:]
	}
	return len(d.events) == 0
}

// dueIn delivers a message sent at sent after delay, in order.
func (l *link) dueIn(sent, delay num.Millis) num.Millis {
	l.last = max(l.last, sent+delay)
	return l.last
}

func TestWASDBackAndForthNoDrift(t *testing.T) {
	for _, seed := range []uint64{0x9e3779b97f4a7c15, 0xdeadbeefcafe, 0x1234567, 0xabcdef01, 0x5eed} {
		runWASD(t, seed)
	}
}

func runWASD(t *testing.T, seed uint64) {
	r := newRig(t, flat{})
	origin := geom.Pt{X: wasdOriginMm, Y: wasdOriginMm}
	r.pl.Move.Place(origin)
	rng := xorshift(seed)
	c := &gateClient{x: float64(origin.X), y: float64(origin.Y), angle: wasdIdleAngle, lastSend: -wasdGateMs}
	d := &gateDriver{rng: &rng, ends: [2]float64{float64(origin.Y + wasdLegMm), float64(origin.Y)}}
	d.target = d.ends[0]
	up := &link{rng: &rng}
	var ups []inFlight[*pb.Envelope]
	var downs []inFlight[geom.Pt]
	nextStep, nextFrame := num.Millis(10), num.Millis(0)
	worst := 0.0
	for now := num.Millis(1); now <= wasdRunMs; now++ {
		for len(downs) > 0 && downs[0].at <= now {
			c.x, c.y = float64(downs[0].msg.X), float64(downs[0].msg.Y)
			downs = downs[1:]
		}
		if now >= nextStep && d.due(now, c) {
			d.plan(now+num.Millis(5+rng.below(40)), c) // read position, onStep
			nextStep = now + 1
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
			if rep.Check.Reason == pb.CorrectionReason_CORRECTION_REASON_DRIFT {
				p := r.pl.Move.Pos()
				t.Fatalf("seed %#x t=%d ms: DRIFT, authority %v, client %.0f,%.0f (%.3f m apart)",
					seed, now, p, c.x, c.y, math.Hypot(c.x-float64(p.X), c.y-float64(p.Y))/1000)
			}
			if rep.Check.Reason != 0 {
				downs = append(downs, inFlight[geom.Pt]{at: now + wasdOneWayMs, msg: r.pl.Move.Pos()})
			}
		}
		p := r.pl.Move.Pos()
		worst = max(worst, math.Hypot(c.x-float64(p.X), c.y-float64(p.Y)))
	}
	t.Logf("seed %#x: authority at most %.3f m from the client", seed, worst/1000)
	if worst > wasdMaxLeadMm+wasdSpeed*(wasdOneWayMs+wasdJitterMs+tickMs+wasdGateMs)/1000 {
		t.Errorf("seed %#x: authority up to %.3f m from the client", seed, worst/1000)
	}
}
