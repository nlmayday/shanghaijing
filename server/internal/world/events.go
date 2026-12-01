package world

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// The combat event stream of a test range (TR-19, P1-A20): effects applied
// and removed, damage and module events in kernel order, numbered from the
// range's start. The loop publishes; a GM session's subscription reads
// outside the loop through a bounded queue (a slow reader loses events,
// counted, and never slows the loop). Nothing is built while nobody
// listens.

// eventBuffer is one subscriber's queue (engineering size).
const eventBuffer = 1024

type eventHub struct {
	mu   sync.Mutex
	subs map[*eventSub]struct{}
	n    atomic.Int32
	seq  uint64 // loop only
}

type eventSub struct {
	ch      chan *pb.CombatEventEntry
	names   []string // empty: every event
	dropped atomic.Int64
}

func newEventHub() *eventHub { return &eventHub{subs: map[*eventSub]struct{}{}} }

// eventEntry is ev as a stream entry.
func eventEntry(seq uint64, at num.Millis, ev api.Event) *pb.CombatEventEntry {
	return &pb.CombatEventEntry{Seq: seq, AtUnixMs: int64(at), Name: ev.Name, SubjectEntityId: uint64(ev.Subject),
		SkillId: string(ev.Ref.Skill), EffectId: string(ev.Ref.Effect), StatusId: string(ev.Status), Stacks: int32(ev.Stacks)}
}

// publisher is the scene's Events output.
func (h *eventHub) publisher() func(num.Millis, api.Event) {
	return func(at num.Millis, ev api.Event) {
		h.seq++
		if h.n.Load() == 0 {
			return
		}
		e := eventEntry(h.seq, at, ev)
		h.mu.Lock()
		defer h.mu.Unlock()
		for s := range h.subs {
			if len(s.names) > 0 && !slices.Contains(s.names, e.GetName()) {
				continue
			}
			select {
			case s.ch <- e:
			default:
				s.dropped.Add(1)
			}
		}
	}
}

func (h *eventHub) add(names []string) *eventSub {
	s := &eventSub{ch: make(chan *pb.CombatEventEntry, eventBuffer), names: names}
	h.mu.Lock()
	h.subs[s] = struct{}{}
	h.mu.Unlock()
	h.n.Add(1)
	return s
}

func (h *eventHub) remove(s *eventSub) {
	h.mu.Lock()
	delete(h.subs, s)
	h.mu.Unlock()
	h.n.Add(-1)
}

// SubscribeCombatEvents streams the caller's range's combat events to sink
// outside the loop until ctx ends or sink fails.
func (s *Service) SubscribeCombatEvents(ctx context.Context, by port.GMCaller, req *pb.SubscribeCombatEventsRequest, sink func(*pb.SubscribeCombatEventsResponse) error) error {
	in, err := s.rangeOf(by, req.GetMapInstanceId())
	if err != nil {
		return err
	}
	sub := in.events.add(slices.Clone(req.GetNames()))
	defer in.events.remove(sub)
	for {
		select {
		case <-ctx.Done():
			return nil
		case e := <-sub.ch:
			batch := []*pb.CombatEventEntry{e}
			for more := true; more; {
				select {
				case x := <-sub.ch:
					batch = append(batch, x)
				default:
					more = false
				}
			}
			if err := sink(&pb.SubscribeCombatEventsResponse{Events: batch, Dropped: sub.dropped.Load()}); err != nil {
				return err
			}
		}
	}
}

// eventsWatched reports whether a range's event stream has a subscriber.
func (s *Service) eventsWatched(id string) bool {
	in, ok := s.instanceByID(port.MapInstanceID(id))
	return ok && in.events != nil && in.events.n.Load() > 0
}
