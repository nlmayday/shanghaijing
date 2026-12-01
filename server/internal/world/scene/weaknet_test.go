package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// SEC-004: an honest client on a 300 ms one-way link with 8% loss (a lost
// TCP segment is retransmitted one round trip later and holds back
// everything behind it, so one way stays within lag_threshold_ms) walks for
// 10 minutes of fake time. Like the P1-C06 predictor it moves with the same
// mover, sends a direction or stop with its predicted position when its
// input changes, re-sends the current direction every tick while walking,
// and snaps to every correction when it arrives. No non-LAG rejection and
// no signal may result. Seeds: weaknet_seeds_*_test.go (more outside -race).

const (
	oneWayMs     = 300
	lossPermille = 80
	retransmitMs = 2 * oneWayMs
	clientStepMs = 10
	tickMs       = 50
	runMs        = 10 * 60 * 1000
)

// xorshift is the test's deterministic random source (no math/rand in
// world code, AGENTS.md §4).
type xorshift uint64

func (x *xorshift) next() uint64 {
	*x ^= *x << 13
	*x ^= *x >> 7
	*x ^= *x << 17
	return uint64(*x)
}

func (x *xorshift) below(n uint64) uint64 { return x.next() % n }

// link delivers in order, each message no earlier than the one before it.
type link struct {
	rng  *xorshift
	last num.Millis
}

func (l *link) due(sent num.Millis) num.Millis {
	d := sent + oneWayMs
	if l.rng.below(1000) < lossPermille {
		d += retransmitMs
	}
	l.last = max(l.last, d)
	return l.last
}

type inFlight[T any] struct {
	at  num.Millis
	msg T
}

type client struct {
	mv       move.Mover
	walking  bool
	facing   uint32
	seq      uint32
	local    uint32 // the predictor's own intent sequence
	next     num.Millis
	lastSend num.Millis
}

type weakRun struct {
	corrections, lag, nonLag int
}

func TestWeakNetworkTenMinutesSEC004(t *testing.T) {
	for _, seed := range weakSeeds {
		res := runWeakNetwork(t, seed)
		t.Logf("seed %#x, 10 min: %d corrections, %d LAG, %d non-LAG rejections", seed, res.corrections, res.lag, res.nonLag)
	}
}

func runWeakNetwork(t *testing.T, seed uint64) weakRun {
	r := newRig(t, flat{})
	r.pl.Move.Place(geom.Pt{X: 500_000_000, Y: 500_000_000}) // far from the edges for any 10-minute walk
	rng := xorshift(seed)
	up, down := &link{rng: &rng}, &link{rng: &rng}
	c := &client{mv: move.NewMover(r.pl.Move.Pos(), 0, 0), next: 500}
	var ups []inFlight[*pb.Envelope]
	var downs []inFlight[geom.Pt]
	var res weakRun
	for now := num.Millis(clientStepMs); now <= runMs; now += clientStepMs {
		c.mv.Step(now, 5000, flat{}, move.Free)
		for len(downs) > 0 && downs[0].at <= now {
			c.apply(downs[0].msg)
			downs = downs[1:]
		}
		if msg := c.send(now, &rng); msg != nil {
			ups = append(ups, inFlight[*pb.Envelope]{at: up.due(now), msg: msg})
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
			res.count(t, seed, now, rep.Check)
			if rep.Check.Reason != 0 {
				downs = append(downs, inFlight[geom.Pt]{at: down.due(now), msg: r.pl.Move.Pos()})
			}
		}
	}
	// Lag-compensation records (DEC-2026-130①, LAG_COMP) are expected on a
	// slow link; no window signal may result.
	if sig := windowSignals(r.ev); len(sig) != 0 || len(r.dl.disconnects) != 0 {
		t.Fatalf("seed %#x: signals %d disconnects %d", seed, len(sig), len(r.dl.disconnects))
	}
	// Every compensation stays within the configured rewind limit
	// (anti_cheat_rules.lag_threshold_ms, DEC-2026-130①).
	limit := int64(guardRules(t).Lag)
	for _, e := range r.ev.named("security.cheat.signal") {
		if field(e, "signal_types").Str == "LAG_COMP" && field(e, "rewind_ms").Int > limit {
			t.Fatalf("seed %#x: LAG_COMP rewind %d ms above the %d ms limit", seed, field(e, "rewind_ms").Int, limit)
		}
	}
	return res
}

func (w *weakRun) count(t *testing.T, seed uint64, now num.Millis, v move.Verdict) {
	switch {
	case v.Rejected && v.Reason == pb.CorrectionReason_CORRECTION_REASON_LAG:
		w.lag++
	case v.Rejected:
		w.nonLag++
		t.Errorf("seed %#x t=%d ms: non-LAG rejection %+v", seed, now, v)
	}
	if v.Reason != 0 {
		w.corrections++
	}
}

// send returns the message the client sends now, if any: a new input when
// one is due (a new direction 80%, a stop 20%), else the current direction
// again once per tick while walking.
func (c *client) send(now num.Millis, rng *xorshift) *pb.Envelope {
	switch {
	case now >= c.next:
		c.next = now + num.Millis(300+rng.below(2700))
		c.walking = rng.below(10) >= 2
		c.local++
		if !c.walking {
			c.mv.Stop(c.local, c.facing)
			return c.message(now)
		}
		c.facing = uint32(rng.below(move.MaxFacing))
		c.mv.Direction(c.local, c.facing, move.Free)
		return c.message(now)
	case c.walking && now-c.lastSend >= tickMs:
		return c.message(now)
	}
	return nil
}

func (c *client) message(now num.Millis) *pb.Envelope {
	c.seq++
	c.lastSend = now
	at := c.mv.Pos()
	rep := &pb.Vec2{XMm: int32(at.X), YMm: int32(at.Y)}
	if !c.walking {
		return &pb.Envelope{Payload: &pb.Envelope_MoveStop{MoveStop: &pb.MoveStop{Seq: c.seq,
			ReportedPosition: rep, Facing: &pb.Direction{AngleMdeg: c.facing}}}}
	}
	return &pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: c.seq,
		Mode: &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: c.facing}}, ReportedPosition: rep}}}
}

// apply snaps the prediction to a correction and keeps the current input.
func (c *client) apply(at geom.Pt) {
	c.mv.Place(at)
	if c.walking {
		c.local++
		c.mv.Direction(c.local, c.facing, move.Free)
	}
}

// windowSignals are the cheat signals other than lag-compensation records.
func windowSignals(ev *events) []telemetry.Event {
	var out []telemetry.Event
	for _, e := range ev.named("security.cheat.signal") {
		if field(e, "signal_types").Str != "LAG_COMP" {
			out = append(out, e)
		}
	}
	return out
}
