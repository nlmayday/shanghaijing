package calc

import (
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

// branchStreams fixes the draws of one ResolveHit so the workbench can show
// each branch of the settlement (normal or crit, blocked or not) through the
// formula library itself: U is the attack sample, crit and block decide the
// two chance rolls.
type branchStreams struct {
	u           float64
	crit, block bool
}

func (b branchStreams) Combat(eventID, seq uint64, tag string) rng.Stream {
	return &branchStream{b: b, audit: rng.Audit{Algorithm: "branch", Purpose: rng.Combat, EventID: eventID, Seq: seq, Tag: tag}}
}
func (b branchStreams) Loot(eventID, seq uint64) rng.Stream {
	return &branchStream{b: b, audit: rng.Audit{Algorithm: "branch", Purpose: rng.Loot, EventID: eventID, Seq: seq}}
}
func (b branchStreams) Gen(eventID, seq uint64) rng.Stream {
	return &branchStream{b: b, audit: rng.Audit{Algorithm: "branch", Purpose: rng.Gen, EventID: eventID, Seq: seq}}
}

type branchStream struct {
	b     branchStreams
	audit rng.Audit
}

func (s *branchStream) draw()                 { s.audit.Draws++ }
func (s *branchStream) Uint64() uint64        { s.draw(); return 0 }
func (s *branchStream) Uint64N(uint64) uint64 { s.draw(); return 0 }
func (s *branchStream) IntN(int) int          { s.draw(); return 0 }
func (s *branchStream) Float64() float64      { s.draw(); return s.b.u }
func (s *branchStream) Audit() rng.Audit      { return s.audit }
func (s *branchStream) WeightedPick([]uint64) (int, error) {
	s.draw()
	return 0, nil
}
func (s *branchStream) Chance(_, _ uint64) bool {
	s.draw()
	switch s.audit.Tag {
	case combat.TagCrit:
		return s.b.crit
	case combat.TagBlock:
		return s.b.block
	}
	return false
}

// recordingStreams wraps the platform streams and remembers the attack
// sample U drawn by the seeded roll.
type recordingStreams struct {
	inner contract.Streams
	u     float64
}

func (r *recordingStreams) Combat(eventID, seq uint64, tag string) rng.Stream {
	s := r.inner.Combat(eventID, seq, tag)
	if tag == combat.TagAttack {
		return &recordingStream{Stream: s, rec: r}
	}
	return s
}
func (r *recordingStreams) Loot(eventID, seq uint64) rng.Stream { return r.inner.Loot(eventID, seq) }
func (r *recordingStreams) Gen(eventID, seq uint64) rng.Stream  { return r.inner.Gen(eventID, seq) }

type recordingStream struct {
	rng.Stream
	rec *recordingStreams
}

func (s *recordingStream) Float64() float64 {
	u := s.Stream.Float64()
	s.rec.u = u
	return u
}
