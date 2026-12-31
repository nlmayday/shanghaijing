package main

import (
	"strings"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// safeLeft is a stand-in for the map's safe zones: x <= 10000 mm.
func safeLeft(p geom.Pt) bool { return p.X <= 10000 }

func rejectFixture() (*worldState, castCtx) {
	s := targetFixture()
	s.pos = geom.Pt{X: 50000, Y: 50000}
	s.entities[21].pos = geom.Pt{X: 52000, Y: 50000}
	return s, castCtx{target: 21, path: castPathActor, skill: "S", rangeMm: 3000,
		self: s.pos, tgt: s.entities[21].pos, tgtKnown: true}
}

func TestClassifyReject(t *testing.T) {
	cases := map[string]struct {
		mut  func(s *worldState, c *castCtx)
		safe func(geom.Pt) bool
		want string
	}{
		"left view":     {func(s *worldState, _ *castCtx) { delete(s.entities, 21) }, safeLeft, rejectNotInView},
		"unknown id":    {func(_ *worldState, c *castCtx) { c.target = 999 }, safeLeft, rejectNotInView},
		"dead flag":     {func(s *worldState, _ *castCtx) { s.entities[21].alive = false }, safeLeft, rejectDead},
		"zero hp":       {func(s *worldState, _ *castCtx) { s.entities[21].hp = 0 }, safeLeft, rejectDead},
		"target safe":   {func(s *worldState, _ *castCtx) { s.entities[21].pos = geom.Pt{X: 9000, Y: 1} }, safeLeft, rejectTargetSafe},
		"self safe":     {func(s *worldState, _ *castCtx) { s.pos = geom.Pt{X: 9000, Y: 1} }, safeLeft, rejectSelfSafe},
		"already drop":  {func(s *worldState, _ *castCtx) { s.dropTarget(21) }, safeLeft, rejectRefusedBefore},
		"nothing found": {func(*worldState, *castCtx) {}, safeLeft, rejectOther},
		"no map":        {func(s *worldState, _ *castCtx) { s.entities[21].pos = geom.Pt{X: 9000, Y: 1} }, nil, rejectOther},
	}
	for name, tc := range cases {
		s, c := rejectFixture()
		tc.mut(s, &c)
		if got := classifyReject(c, s, tc.safe); got != tc.want {
			t.Errorf("%s: class %q, want %q", name, got, tc.want)
		}
	}
}

func TestRangeBucket(t *testing.T) {
	c := castCtx{rangeMm: 3000, tgtKnown: true, self: geom.Pt{}}
	for dist, want := range map[int64]string{2999: bucketInRange, 3000: bucketInRange, 3500: bucketUpTo125, 4000: bucketUpTo150, 9000: bucketOver150} {
		c.tgt = geom.Pt{X: dist}
		if got := rangeBucket(c); got != want {
			t.Errorf("dist %d: %q, want %q", dist, got, want)
		}
	}
	if got := rangeBucket(castCtx{rangeMm: 0, tgtKnown: true}); got != bucketNoRange {
		t.Errorf("no range: %q", got)
	}
	if got := rangeBucket(castCtx{rangeMm: 3000}); got != bucketNoRange {
		t.Errorf("unknown target: %q", got)
	}
}

// A refused cast is counted by code and class, by code and send path, and
// OUT_OF_RANGE also by distance bucket; the target is still dropped for
// INVALID_TARGET.
func TestHandleErrorCountsRejection(t *testing.T) {
	st, c := rejectFixture()
	st.entities[21].pos = geom.Pt{X: 9000, Y: 1}
	c.tgt = geom.Pt{X: 56000, Y: 50000} // at send time it was 6 m away, range 3 m
	s := &session{st: *st, stats: newStats(), pendingCast: map[uint32]time.Time{}, castReq: map[string]uint32{}, safeZone: safeLeft}
	s.noteCast("r1", c)
	s.handleError(&pb.ErrorReply{Code: pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET}, inbound{env: &pb.Envelope{RequestId: "r1"}, at: time.Now()})
	s.noteCast("r2", c)
	s.handleError(&pb.ErrorReply{Code: pb.ErrorCode_ERROR_CODE_SKILL_OUT_OF_RANGE}, inbound{env: &pb.Envelope{RequestId: "r2"}, at: time.Now()})
	got := s.stats.counters
	for k, want := range map[string]int64{
		"castrej.class.SKILL_INVALID_TARGET." + rejectTargetSafe:  1,
		"castrej.path.SKILL_INVALID_TARGET." + castPathActor:      1,
		"castrej.class.SKILL_OUT_OF_RANGE." + rejectRefusedBefore: 1, // r1 dropped the target first
		"castrej.path.SKILL_OUT_OF_RANGE." + castPathActor:        1,
		"castrej.dist." + bucketOver150:                           1,
	} {
		if got[k] != want {
			t.Errorf("counter %s = %d, want %d (all %v)", k, got[k], want, got)
		}
	}
}

func TestRenderRejectSection(t *testing.T) {
	run := p2Run()
	run.Total.Counters["castrej.class.SKILL_INVALID_TARGET."+rejectDead] = 30
	run.Total.Counters["castrej.class.SKILL_INVALID_TARGET."+rejectTargetSafe] = 10
	run.Total.Counters["castrej.path.SKILL_INVALID_TARGET."+castPathActor] = 40
	run.Total.Counters["castrej.class.SKILL_OUT_OF_RANGE."+rejectNotInView] = 5
	run.Total.Counters["castrej.path.SKILL_OUT_OF_RANGE."+castPathAuto] = 5
	run.Total.Counters["castrej.dist."+bucketOver150] = 5
	r := buildP2Report(run)
	if r.CastReject["SKILL_INVALID_TARGET"][rejectDead] != 30 || r.CastRejectDist[bucketOver150] != 5 || r.CastRejectPath["SKILL_OUT_OF_RANGE"][castPathAuto] != 5 {
		t.Fatalf("report %+v", r)
	}
	md := renderP2Report(r)
	for _, want := range []string{"## 拒绝原因分类", "SKILL_INVALID_TARGET", "| dead | 30 |", "| in_safe_zone | 10 |", "| not_in_view | 5 |",
		"| actor.cast | 40 |", "| auto-attack | 5 |", "距离"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
}
