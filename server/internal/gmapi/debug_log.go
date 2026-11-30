package gmapi

import (
	"context"
	"math/big"
	"net/http"
	"sync"

	"google.golang.org/protobuf/encoding/protojson"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// maxDPSWindowMs bounds one damage-per-second query (one bucket per second
// in the reply).
const maxDPSWindowMs = 3_600_000

// logBook keeps the most recent streamed combat log entries, deduplicated
// by event ID, so damage per second is computed from the same entries the
// GM saw (P1-S04: GetDamagePerSecond is gmapi's, not the world's).
type logBook struct {
	mu   sync.Mutex
	cap  int
	ring []bookEntry
	next int
	seen map[uint64]bool
}

type bookEntry struct {
	instance string
	e        *pb.CombatLogEntry
}

func newLogBook(capacity int) *logBook {
	return &logBook{cap: capacity, ring: make([]bookEntry, 0, capacity), seen: map[uint64]bool{}}
}

func (b *logBook) add(instance string, es []*pb.CombatLogEntry) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, e := range es {
		if b.seen[e.GetEventId()] {
			continue
		}
		b.seen[e.GetEventId()] = true
		be := bookEntry{instance: instance, e: e}
		if len(b.ring) < b.cap {
			b.ring = append(b.ring, be)
			continue
		}
		delete(b.seen, b.ring[b.next].e.GetEventId())
		b.ring[b.next] = be
		b.next = (b.next + 1) % b.cap
	}
}

// sum adds up hp_damage of the source's entries in [start, end) into
// per-second buckets.
func (b *logBook) sum(instance string, source uint64, start, end int64) (total int64, hits uint32, buckets []int64) {
	buckets = make([]int64, (end-start+999)/1000)
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, be := range b.ring {
		e := be.e
		if e.GetSourceEntityId() != source || (instance != "" && be.instance != instance) ||
			e.GetAtUnixMs() < start || e.GetAtUnixMs() >= end {
			continue
		}
		total += e.GetHpDamage()
		hits++
		buckets[(e.GetAtUnixMs()-start)/1000] += e.GetHpDamage()
	}
	return total, hits, buckets
}

// subscribeCombatLog streams the world's log entries, one protojson
// SubscribeCombatLogResponse per line, until the client disconnects.
func (s *DebugServer) subscribeCombatLog(ctx context.Context, w http.ResponseWriter, c *callCtx) error {
	req := &pb.SubscribeCombatLogRequest{}
	if err := protojson.Unmarshal(c.body, req); err != nil {
		e := invalid("request: %v", err)
		writeError(w, http.StatusBadRequest, e)
		return e
	}
	target, err := checkSubscribe(req)
	c.target = target
	if err != nil {
		writeError(w, statusOf(err), err)
		return err
	}
	s.sessions.stream(c.by, 1, s.cfg.Clock.Now())
	defer func() { s.sessions.stream(c.by, -1, s.cfg.Clock.Now()) }()
	started := false
	flusher, _ := w.(http.Flusher)
	err = s.cfg.World.SubscribeCombatLog(ctx, c.by, req, func(r *pb.SubscribeCombatLogResponse) error {
		s.book.add(req.GetMapInstanceId(), r.GetEntries())
		b, err := protojson.Marshal(r)
		if err != nil {
			return err
		}
		if !started {
			w.Header().Set("Content-Type", "application/x-ndjson")
			started = true
		}
		if _, err := w.Write(append(b, '\n')); err != nil {
			return err
		}
		if flusher != nil {
			flusher.Flush()
		}
		return nil
	})
	if err != nil && !started {
		writeError(w, statusOf(err), err)
		return err
	}
	if !started {
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.WriteHeader(http.StatusOK)
	}
	return nil
}

func checkSubscribe(r *pb.SubscribeCombatLogRequest) (string, error) {
	t, err := instanceText(r.GetMapInstanceId())
	if err != nil {
		return t, err
	}
	for _, f := range r.GetFilters() {
		if _, err := describeTarget(f); err != nil {
			return t, err
		}
	}
	return t, nil
}

// damagePerSecond sums the logged damage of one source over a window:
// total over the window length, floored to millionths, plus per-second
// buckets that add up to the total.
func (s *DebugServer) damagePerSecond(ctx context.Context, w http.ResponseWriter, c *callCtx) error {
	req := &pb.GetDamagePerSecondRequest{}
	if err := protojson.Unmarshal(c.body, req); err != nil {
		e := invalid("request: %v", err)
		writeError(w, http.StatusBadRequest, e)
		return e
	}
	target, err := describeTarget(req.GetSource())
	c.target = target
	start, end := req.GetWindowStartUnixMs(), req.GetWindowEndUnixMs()
	if err == nil && (end <= start || end-start > maxDPSWindowMs) {
		err = invalid("window must be 1..%d ms", maxDPSWindowMs)
	}
	var instance string
	var entity uint64
	if err == nil {
		instance, entity, err = s.resolve(ctx, c.by, req.GetSource())
	}
	if err != nil {
		writeError(w, statusOf(err), err)
		return err
	}
	total, hits, buckets := s.book.sum(instance, entity, start, end)
	writeProto(w, &pb.GetDamagePerSecondResponse{TotalHpDamage: total, WindowMs: end - start,
		DamagePerSecondMicro: perSecondMicro(total, end-start), PerSecondHpDamage: buckets, HitCount: hits})
	return nil
}

// resolve finds the source's entity: entity targets directly, character
// targets through the world's TargetResolver.
func (s *DebugServer) resolve(ctx context.Context, by port.GMCaller, t *pb.GmTarget) (string, uint64, error) {
	if e := t.GetEntity(); e != nil {
		return e.GetMapInstanceId(), e.GetEntityId(), nil
	}
	r, ok := s.cfg.World.(TargetResolver)
	if !ok {
		return "", 0, port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "world cannot resolve character targets yet")
	}
	return r.ResolveTarget(ctx, by, t)
}

// perSecondMicro is floor(total × 1000 × 10^6 / windowMs) without overflow.
func perSecondMicro(total, windowMs int64) int64 {
	n := new(big.Int).Mul(big.NewInt(total), big.NewInt(1_000_000_000))
	return n.Div(n, big.NewInt(windowMs)).Int64()
}
