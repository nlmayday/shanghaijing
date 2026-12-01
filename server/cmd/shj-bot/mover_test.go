package main

import (
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Direction mode must stay under the gateway MOVE bucket (20/s): walking a
// zig-zag at the think rate, any one second of simulated time carries at most
// 15 move messages (changes at corners plus the slow resend of an unchanged
// direction).
func TestDirectionMoveStaysUnderGatewayRate(t *testing.T) {
	s := offlineSession()
	s.noProbe = true
	s.st.speed = 5000
	s.st.pos = geom.Pt{X: 0, Y: 0}
	mv := mover{direction: true, moving: true, goal: geom.Pt{X: 3000, Y: 0}}
	for i := 1; i <= 8; i++ {
		x := int64(i) * 3000
		y := int64(0)
		if i%2 == 0 {
			y = 3000
		}
		mv.segs = append(mv.segs, []geom.Pt{{X: x, Y: y}})
	}
	base := time.Unix(1_000_000, 0)
	var sentAt []time.Duration
	drain := func(at time.Duration) {
		for {
			select {
			case <-s.c.out:
				sentAt = append(sentAt, at)
			default:
				return
			}
		}
	}
	mv.begin(s, base)
	drain(0)
	for at := thinkEvery; at <= 20*time.Second && mv.moving; at += thinkEvery {
		mv.advance(s, base.Add(at))
		drain(at)
	}
	if len(sentAt) < 5 {
		t.Fatalf("only %d messages: the walk did not run", len(sentAt))
	}
	for i := range sentAt {
		n := 0
		for _, at := range sentAt[i:] {
			if at-sentAt[i] < time.Second {
				n++
			}
		}
		if n > 15 {
			t.Fatalf("%d move messages within 1 s from %v", n, sentAt[i])
		}
	}
}

// An unchanged direction is resent no sooner than directionResend.
func TestDirectionResendInterval(t *testing.T) {
	s := offlineSession()
	s.noProbe = true
	s.st.speed = 5000
	mv := mover{direction: true, moving: true, segs: [][]geom.Pt{{{X: 100_000, Y: 0}}}}
	base := time.Unix(1_000_000, 0)
	mv.begin(s, base)
	<-s.c.out
	for at := thinkEvery; at < directionResend; at += thinkEvery {
		mv.advance(s, base.Add(at))
		select {
		case <-s.c.out:
			t.Fatalf("resent after %v, before %v", at, directionResend)
		default:
		}
	}
	mv.advance(s, base.Add(directionResend))
	select {
	case <-s.c.out:
	default:
		t.Fatalf("no resend at %v", directionResend)
	}
}
