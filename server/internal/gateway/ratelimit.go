package gateway

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Command classes of anti_cheat_rules.rate_buckets the gateway enforces in
// P1 (05_technology/01 §8.2). The payload class of each upstream message
// (common.proto PayloadClass) picks the bucket; payloads without a bucket
// (control, other world commands) count only toward net.ws_max_msgs_per_s.
const (
	classMove      = "MOVE"
	classCast      = "CAST"
	classPickup    = "PICKUP"    // P2-B03: PickupRequest
	classInventory = "INVENTORY" // P2-B03: AssetCommand (bag, warehouse, equip and the other asset commands)
)

// bucketOf picks the command-class bucket of an upstream envelope. Asset
// result queries and view requests are reads and use no bucket; they count
// only toward net.ws_max_msgs_per_s.
func bucketOf(env *pb.Envelope, class pb.PayloadClass) (string, bool) {
	switch env.GetPayload().(type) {
	case *pb.Envelope_AssetCommand:
		return classInventory, true
	case *pb.Envelope_PickupRequest:
		return classPickup, true
	}
	b, ok := payloadBucket[class]
	return b, ok
}

// assetClass reports whether a bucket holds asset commands, whose repeated
// request_id is answered by idempotency and not counted (05_technology/01 §8.2).
func assetClass(bucket string) bool { return bucket == classPickup || bucket == classInventory }

// seenRequests remembers the last admitted request_ids of one asset class,
// as many as the class's burst: a client retry is at most that far back.
type seenRequests struct {
	ids  map[string]struct{}
	ring []string
	next int
}

func newSeenRequests(size int64) *seenRequests {
	return &seenRequests{ids: map[string]struct{}{}, ring: make([]string, size)}
}

func (s *seenRequests) has(id string) bool {
	_, ok := s.ids[id]
	return ok
}

func (s *seenRequests) add(id string) {
	if id == "" || s.has(id) || len(s.ring) == 0 {
		return
	}
	delete(s.ids, s.ring[s.next])
	s.ring[s.next] = id
	s.ids[id] = struct{}{}
	s.next = (s.next + 1) % len(s.ring)
}

// Over-limit actions of a rate bucket (anti_cheat_rules.rate_buckets.action).
const (
	actionDrop   = "DROP"   // discard silently
	actionReject = "REJECT" // answer RATE_LIMITED with the request_id
)

// payloadBucket maps a payload class to its command class.
var payloadBucket = map[pb.PayloadClass]string{
	pb.PayloadClass_PAYLOAD_CLASS_MOVE:  classMove,
	pb.PayloadClass_PAYLOAD_CLASS_SKILL: classCast,
}

// milli is the token scale: buckets count thousandths of a token so a rate
// in tokens per second refills exactly per elapsed millisecond, integers only.
const milli = 1000

// tokenBucket is a token bucket of capacity burst refilled at rate tokens
// per second, linearly per millisecond. Not safe for concurrent use: each
// connection's read goroutine owns its buckets.
type tokenBucket struct {
	rate   int64 // tokens per second
	cap    int64 // burst × milli
	tokens int64 // milli-tokens
	lastMs int64
	primed bool
}

func newTokenBucket(ratePerSec, burst int64) tokenBucket {
	return tokenBucket{rate: ratePerSec, cap: burst * milli}
}

// allow takes one token at nowMs and reports whether one was available. A
// fresh bucket is full; time going backwards refills nothing.
func (b *tokenBucket) allow(nowMs int64) bool {
	if !b.primed {
		b.tokens, b.lastMs, b.primed = b.cap, nowMs, true
	} else if nowMs > b.lastMs {
		b.tokens += (nowMs - b.lastMs) * b.rate
		if b.tokens > b.cap {
			b.tokens = b.cap
		}
		b.lastMs = nowMs
	}
	if b.tokens < milli {
		return false
	}
	b.tokens -= milli
	return true
}

// violationWindow counts rate-limit hits over a sliding window
// (anti_cheat_rules.rate_violation_window): it trips when count hits fall
// within window_ms. It keeps the last count hit times in a ring.
type violationWindow struct {
	windowMs int64
	ring     []int64
	next     int
	filled   int
}

func newViolationWindow(w bind.SpeedWindow) violationWindow {
	return violationWindow{windowMs: int64(w.Window), ring: make([]int64, w.RejectCount)}
}

// hit records one hit at nowMs. It returns the number of hits in the
// window ending now (window_count of security.rate.limited) and whether
// the configured count has been reached.
func (v *violationWindow) hit(nowMs int64) (inWindow int64, tripped bool) {
	v.ring[v.next] = nowMs
	v.next = (v.next + 1) % len(v.ring)
	if v.filled < len(v.ring) {
		v.filled++
	}
	for i := 0; i < v.filled; i++ {
		if nowMs-v.ring[i] < v.windowMs {
			inWindow++
		}
	}
	return inWindow, inWindow >= int64(len(v.ring))
}

// limitSpec is one configured bucket.
type limitSpec struct {
	rate, burst int64
	action      string
}

// rateRules are the gateway's checked anti_cheat_rules subset.
type rateRules struct {
	buckets   map[string]limitSpec // by command class
	violation bind.SpeedWindow
}

// newRateRules validates the buckets the gateway uses: MOVE, CAST, PICKUP
// and INVENTORY must be configured with a positive rate and burst and a DROP or REJECT action,
// and the violation window must be positive.
func newRateRules(ac bind.AntiCheat) (rateRules, error) {
	r := rateRules{buckets: map[string]limitSpec{}, violation: ac.RateViolation}
	for _, b := range ac.RateBuckets {
		if b.RatePerSec <= 0 || b.Burst <= 0 || (b.Action != actionDrop && b.Action != actionReject) {
			return rateRules{}, fmt.Errorf("gateway: rate bucket %s rate %d burst %d action %q", b.CommandClass, b.RatePerSec, b.Burst, b.Action)
		}
		r.buckets[b.CommandClass] = limitSpec{rate: b.RatePerSec, burst: b.Burst, action: b.Action}
	}
	for _, c := range []string{classMove, classCast, classPickup, classInventory} {
		if _, ok := r.buckets[c]; !ok {
			return rateRules{}, fmt.Errorf("gateway: anti_cheat_rules.rate_buckets has no %s bucket", c)
		}
	}
	if ac.RateViolation.Window <= 0 || ac.RateViolation.RejectCount <= 0 {
		return rateRules{}, fmt.Errorf("gateway: rate_violation_window %d ms count %d", ac.RateViolation.Window, ac.RateViolation.RejectCount)
	}
	return r, nil
}

// connLimits is one connection's rate state. A connection is bound to one
// character and the online lease keeps one connection per character, so
// these are the per-character buckets of §8.2.
type connLimits struct {
	total     tokenBucket // net.ws_max_msgs_per_s, burst equal to the rate
	buckets   map[string]*tokenBucket
	specs     map[string]limitSpec
	violation violationWindow
	seen      map[string]*seenRequests // admitted request_ids of the asset classes
}

func newConnLimits(r rateRules, maxMsgsPerSec int64) *connLimits {
	l := &connLimits{total: newTokenBucket(maxMsgsPerSec, maxMsgsPerSec), buckets: map[string]*tokenBucket{},
		specs: r.buckets, violation: newViolationWindow(r.violation), seen: map[string]*seenRequests{}}
	for c, s := range r.buckets {
		b := newTokenBucket(s.rate, s.burst)
		l.buckets[c] = &b
		if assetClass(c) {
			l.seen[c] = newSeenRequests(s.burst)
		}
	}
	return l
}
