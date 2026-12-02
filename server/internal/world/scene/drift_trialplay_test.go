package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// trialUplinkMs is the one-way client → server delay of the reproduction.
const trialUplinkMs = 100

// wasdClient is an honest WASD client: it predicts with the same mover at
// the authoritative speed and sends its direction with its predicted
// position every tick.
type wasdClient struct {
	mv     move.Mover
	facing uint32
	seq    uint32
	local  uint32
}

func (c *wasdClient) intent() *pb.Envelope {
	c.seq++
	at := c.mv.Pos()
	return &pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: c.seq,
		Mode:             &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: c.facing}},
		ReportedPosition: &pb.Vec2{XMm: int32(at.X), YMm: int32(at.Y)}}}}
}

func (c *wasdClient) turn(facing uint32) {
	c.facing = facing
	c.local++
	c.mv.Direction(c.local, facing, move.Free)
}

// Trial play on a3ae9dbe: walking with WASD while a monster chases and
// bites gave a 5.4 m DRIFT pull-back. A player walking a square for 10 s
// (slower than the monster, so it keeps biting) gets no correction, and the
// authority stays with the track its intents give (the client's
// prediction): the monster neither pushes the player nor stops its motion.
func TestWalkingPlayerBittenNoDriftTrialPlay(t *testing.T) {
	rules := formalAIRules
	r := newAIRig(t, aiOpts{rules: &rules, guard: true, speed: 5000})
	setStat(r.pl, attr.StatMoveSpeed, 2500)
	r.place(r.pl, -3000, 0) // inside the aggro radius
	r.tick()
	speed := r.pl.Speed()
	c := &wasdClient{mv: move.NewMover(r.pl.Move.Pos(), 0, r.at())}
	mark := len(r.log)
	var worst int64
	var ups []inFlight[*pb.Envelope]
	for i := range 200 { // 10 s of 50 ms ticks
		now := r.at()
		if i%20 == 0 {
			c.turn(uint32((i/20)%4) * 90_000)
		}
		ups = append(ups, inFlight[*pb.Envelope]{at: now + trialUplinkMs, msg: c.intent()})
		next := now + tickMs
		for at := now + clientStepMs; at <= next; at += clientStepMs {
			c.mv.Step(at, speed, flat{}, move.Free)
		}
		var batch []*pb.Envelope
		for len(ups) > 0 && ups[0].at <= next {
			batch = append(batch, ups[0].msg)
			ups = ups[1:]
		}
		r.tick(batch...)
		for _, rep := range r.sc.Reports() {
			if rep.Check.Reason != 0 {
				t.Fatalf("t=%d ms: correction %v (deviation %d mm) while walking and bitten",
					r.at(), rep.Check.Reason, rep.Check.Actual)
			}
		}
		if i > trialUplinkMs/tickMs { // the first intent is still on its way
			worst = max(worst, isqrt(geom.Dist2(c.mv.Pos(), r.pl.Move.Pos())))
		}
	}
	if hits := len(r.damageBy(r.mob.ID, mark)); hits < 3 {
		t.Fatalf("the monster bit the walking player %d times: not the reported scene", hits)
	}
	// One tick of walking: the test client starts its first leg from idle
	// within the tick, the server at the tick; it stays that, never grows.
	if lim := speed * tickMs / 1000; worst > lim {
		t.Fatalf("authority left the intent track by %d mm while bitten (one tick is %d mm)", worst, lim)
	}
}
