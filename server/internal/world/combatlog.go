package world

import (
	"context"
	"sync"
	"sync/atomic"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// logBuffer is one subscriber's queue of combat log entries (engineering
// size): a slow subscriber loses entries, counted, and never slows the
// loop.
const logBuffer = 1024

// logHub fans one instance's settlements out to combat log subscribers
// (P1-D07). The loop publishes; subscribers read outside the loop.
type logHub struct {
	mu   sync.Mutex
	subs map[*logSub]struct{}
	n    atomic.Int32
	seq  uint64 // loop only: combat log event IDs of this instance
	// details keeps a test range's recent settlement details (P1-A20,
	// detail.go); nil on open maps.
	details *detailRing
}

type logSub struct {
	ch      chan *pb.CombatLogEntry
	filter  map[uint64]bool // empty: every entity
	dropped atomic.Int64
}

func newLogHub() *logHub { return &logHub{subs: map[*logSub]struct{}{}} }

// publisher is the scene's CombatLog output: nothing is built while no one
// subscribes.
func (h *logHub) publisher() func(zone.Tick, *resolve.Detail, bool) {
	return func(t zone.Tick, d *resolve.Detail, marked bool) {
		h.seq++
		if h.details != nil {
			h.details.put(hitDetail(h.seq, t, h.details.params, d, marked))
		}
		if h.n.Load() == 0 {
			return
		}
		e := logEntry(h.seq, t, d, marked)
		h.mu.Lock()
		defer h.mu.Unlock()
		for s := range h.subs {
			if len(s.filter) > 0 && !s.filter[e.GetSourceEntityId()] && !s.filter[e.GetTargetEntityId()] {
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

func (h *logHub) add(filter map[uint64]bool) *logSub {
	s := &logSub{ch: make(chan *pb.CombatLogEntry, logBuffer), filter: filter}
	h.mu.Lock()
	h.subs[s] = struct{}{}
	h.mu.Unlock()
	h.n.Add(1)
	return s
}

func (h *logHub) remove(s *logSub) {
	h.mu.Lock()
	delete(h.subs, s)
	h.mu.Unlock()
	h.n.Add(-1)
}

// logEntry is one settlement as a CombatLogEntry: the steps of
// combat_rules.step_order with their values, and what reproduces it.
func logEntry(id uint64, t zone.Tick, d *resolve.Detail, marked bool) *pb.CombatLogEntry {
	h := &d.Hit
	e := &pb.CombatLogEntry{EventId: id, RootEventId: d.EventID, Tick: t.Seq, AtUnixMs: int64(t.At),
		SourceEntityId: uint64(d.Attacker), TargetEntityId: uint64(d.Target), SkillId: string(d.Skill),
		AttackSample: int64(h.AttackSample), Critical: h.Critical, ShieldAbsorbed: d.Applied.Shielded, HpDamage: d.Applied.HPDamage,
		FormulaVersion: h.FormulaVersion, ConfigHash: h.ConfigHash, Seed: d.RNGEvent<<16 | d.HitSeq, TestMarked: marked, Forced: d.Forced}
	prev := 0.0
	for i, st := range h.Steps {
		step := &pb.CombatLogStep{Stage: string(st.Step), ValueAfter: st.Value}
		if i > 0 && prev != 0 {
			step.FactorFp = int64(st.Value / prev * 10_000)
		}
		switch st.Step {
		case combat.StepSkillCoefficient:
			e.CoefficientFp = step.FactorFp
		case combat.StepCrit:
			e.CritMultiplierFp = step.FactorFp
		case combat.StepDefense:
			e.DefenseMultiplierFp = step.FactorFp
		}
		e.Steps = append(e.Steps, step)
		prev = st.Value
	}
	return e
}

// SubscribeCombatLog streams the instance's settlements (filtered by
// entities when filters are given) to sink outside the loop until ctx ends
// or sink fails (gmapi.WorldDebugger).
func (s *Service) SubscribeCombatLog(ctx context.Context, by port.GMCaller, req *pb.SubscribeCombatLogRequest, sink func(*pb.SubscribeCombatLogResponse) error) error {
	if by.SessionID == "" {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "combat details need a GM session (P1-A20)")
	}
	in, ok := s.instanceByID(port.MapInstanceID(req.GetMapInstanceId()))
	if !ok {
		return unavailable(req.GetMapInstanceId())
	}
	if in.rng != nil && in.rng.owner != by.SessionID {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "%s belongs to another GM session", in.id)
	}
	filter := map[uint64]bool{}
	for _, f := range req.GetFilters() {
		_, id, err := s.ResolveTarget(ctx, by, f)
		if err != nil {
			return err
		}
		filter[id] = true
	}
	sub := in.logs.add(filter)
	defer in.logs.remove(sub)
	for {
		select {
		case <-ctx.Done():
			return nil
		case e := <-sub.ch:
			batch := []*pb.CombatLogEntry{e}
			for more := true; more; {
				select {
				case x := <-sub.ch:
					batch = append(batch, x)
				default:
					more = false
				}
			}
			if err := sink(&pb.SubscribeCombatLogResponse{Entries: batch}); err != nil {
				return err
			}
		}
	}
}
